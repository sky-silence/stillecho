package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"stillecho/internal/httpapi"
	"stillecho/internal/library"
	"stillecho/internal/mindtarget"
)

const (
	defaultListen     = "127.0.0.1:8090"
	defaultData       = ".local/data"
	defaultWeb        = "web/dist"
	headerTimeout     = 5 * time.Second
	connectionTimeout = 3 * time.Minute
	idleTimeout       = 30 * time.Second
	fnosPrefix        = "/app/stillecho-test"
	fnosMachineIDEnv  = "TRIM_SYS_MACHINE_ID"
)

type launchOptions struct {
	listen     string
	dataDir    string
	webDir     string
	fnosSocket string
	fnosOrigin string
}

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	opts, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		logger.Fatal(err)
	}
	if opts.fnosSocket != "" {
		// 进程启动时收紧后续新建文件权限。
		syscall.Umask(socketUmask)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runOptions(ctx, logger, opts); err != nil {
		logger.Fatal(err)
	}
}

func parseOptions(args []string, output io.Writer) (launchOptions, error) {
	var opts launchOptions
	flags := flag.NewFlagSet("stillecho", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.listen, "listen", defaultListen, "本机回环监听地址")
	flags.StringVar(&opts.dataDir, "data-dir", defaultData, "应用数据目录")
	flags.StringVar(&opts.webDir, "web-dir", defaultWeb, "网页构建目录")
	flags.StringVar(&opts.fnosSocket, "fnos-socket", "", "飞牛统一网关的绝对 Unix Socket 路径")
	flags.StringVar(&opts.fnosOrigin, "fnos-origin", "", "飞牛部署可信的外部 HTTPS Origin")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		return opts, fmt.Errorf("不接受位置参数")
	}
	var listenSet, socketSet, originSet bool
	flags.Visit(func(option *flag.Flag) {
		listenSet = listenSet || option.Name == "listen"
		socketSet = socketSet || option.Name == "fnos-socket"
		originSet = originSet || option.Name == "fnos-origin"
	})
	if socketSet && (listenSet || !filepath.IsAbs(opts.fnosSocket)) {
		return opts, fmt.Errorf("飞牛模式需指定绝对 -fnos-socket 路径，且不能同时指定 -listen")
	}
	if originSet && (!socketSet || strings.TrimSpace(opts.fnosOrigin) == "") {
		return opts, fmt.Errorf("-fnos-origin 需与 -fnos-socket 一起使用，且值不能为空")
	}
	return opts, nil
}

func runOptions(ctx context.Context, logger *log.Logger, opts launchOptions) error {
	if opts.fnosSocket != "" {
		return runGateway(ctx, logger, opts, os.Getenv(fnosMachineIDEnv))
	}
	return run(ctx, logger, opts.listen, opts.dataDir, opts.webDir)
}

func run(ctx context.Context, logger *log.Logger, listen, dataDir, webDir string) (err error) {
	host, _, err := net.SplitHostPort(listen)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("SE-001 只允许监听本机回环 IP")
	}
	store, err := library.Open(dataDir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	options := httpapi.Options{Address: listener.Addr().String(), WebDir: webDir, Logger: logger}
	return serve(ctx, logger, listener, httpapi.New(store, mindtarget.Validate, options), "http://"+listener.Addr().String())
}

func runGateway(ctx context.Context, logger *log.Logger, opts launchOptions, machineID string) (err error) {
	if machineID == "" {
		return fmt.Errorf("飞牛模式缺少 %s", fnosMachineIDEnv)
	}
	store, err := library.Open(opts.dataDir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	options := httpapi.Options{WebDir: opts.webDir, Logger: logger, ExternalOrigin: opts.fnosOrigin}
	handler, err := httpapi.NewGateway(store, mindtarget.Validate, options, fnosPrefix, machineID)
	if err != nil {
		return err
	}
	listener, err := openGatewaySocket(opts.fnosSocket)
	if err != nil {
		return err
	}
	defer listener.Close()
	return serve(ctx, logger, listener, handler, "unix://"+opts.fnosSocket)
}

func serve(ctx context.Context, logger *log.Logger, listener net.Listener, handler http.Handler, address string) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: headerTimeout, ReadTimeout: connectionTimeout,
		WriteTimeout: connectionTimeout, IdleTimeout: idleTimeout,
	}
	done := make(chan error, 1)
	logger.Printf("listening %s", address)
	go func() { done <- server.Serve(listener) }()
	var err error
	select {
	case <-ctx.Done():
		// 等待请求与独立的发布事务完成，再关闭资料库。
		if err := server.Shutdown(context.Background()); err != nil {
			return err
		}
		err = <-done
	case err = <-done:
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
