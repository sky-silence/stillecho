package main

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const runtimeTestTimeout = 5 * time.Second

type readyLog struct {
	ready chan string
}

func (writer readyLog) Write(message []byte) (int, error) {
	if text := string(message); strings.HasPrefix(text, "listening ") {
		writer.ready <- strings.TrimSpace(strings.TrimPrefix(text, "listening "))
	}
	return len(message), nil
}

func startRuntime(t *testing.T, opts launchOptions) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() { done <- runOptions(ctx, log.New(readyLog{ready}, "", 0), opts) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("服务退出失败，%v", err)
			}
		case <-time.After(runtimeTestTimeout):
			t.Error("服务退出超时")
		}
	})
	select {
	case address := <-ready:
		return address
	case <-time.After(runtimeTestTimeout):
		t.Fatal("服务启动超时")
	}
	return ""
}

func TestGatewayRuntimeReadsDeviceIdentityAndAuthenticates(t *testing.T) {
	t.Setenv(fnosMachineIDEnv, "test-device-instance")
	socket := socketTestPath(t)
	opts := launchOptions{fnosSocket: socket, dataDir: filepath.Join(t.TempDir(), "data")}
	address := startRuntime(t, opts)
	if address != "unix://"+socket {
		t.Fatalf("网关就绪地址异常，%s", address)
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: runtimeTestTimeout}
	for _, test := range []struct {
		uid    string
		status int
	}{{"1000", http.StatusOK}, {"", http.StatusUnauthorized}} {
		request, err := http.NewRequest(http.MethodGet, "http://nas.example:5667"+fnosPrefix+"/api/v1/records", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Trim-Userid", test.uid)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != test.status {
			t.Fatalf("身份 %q 返回 %d，%s", test.uid, response.StatusCode, body)
		}
	}
}

func TestGatewayRuntimeRejectsMissingDeviceIdentityBeforeOpeningData(t *testing.T) {
	t.Setenv(fnosMachineIDEnv, "")
	opts := launchOptions{fnosSocket: socketTestPath(t), dataDir: filepath.Join(t.TempDir(), "new-data")}
	err := runOptions(context.Background(), log.New(io.Discard, "", 0), opts)
	if err == nil || !strings.Contains(err.Error(), fnosMachineIDEnv) {
		t.Fatalf("缺少设备标识应拒绝启动，%v", err)
	}
	if _, err := os.Stat(opts.dataDir); !os.IsNotExist(err) {
		t.Fatalf("拒绝启动时产生数据目录，%v", err)
	}
}

func TestGatewayRuntimeUsesConfiguredExternalOrigin(t *testing.T) {
	const trustedOrigin = "https://192.168.31.30:5667"
	t.Setenv(fnosMachineIDEnv, "origin-test-device")
	socket := socketTestPath(t)
	opts, err := parseOptions([]string{"-fnos-socket", socket, "-fnos-origin", trustedOrigin,
		"-data-dir", filepath.Join(t.TempDir(), "data")}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	startRuntime(t, opts)
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: runtimeTestTimeout}
	for _, test := range []struct {
		origin string
		status int
	}{{trustedOrigin, http.StatusOK}, {"https://192.168.31.30:443", http.StatusForbidden}} {
		request, err := http.NewRequest(http.MethodGet, "http://192.168.31.30"+fnosPrefix+"/api/v1/records", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Trim-Userid", "1000")
		request.Header.Set("Origin", test.origin)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != test.status {
			t.Fatalf("来源 %q 返回 %d，%s", test.origin, response.StatusCode, body)
		}
	}
}

func TestLocalRuntimeKeepsLoopbackEntry(t *testing.T) {
	opts := launchOptions{listen: "127.0.0.1:0", dataDir: filepath.Join(t.TempDir(), "data")}
	address := startRuntime(t, opts)
	client := &http.Client{Timeout: runtimeTestTimeout}
	response, err := client.Get(address + "/api/v1/records")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("本机入口返回 %d", response.StatusCode)
	}
}

func TestLocalRuntimeRejectsPublicBind(t *testing.T) {
	for _, address := range []string{"0.0.0.0:8090", "192.168.31.30:8090", "localhost:8090", "invalid"} {
		t.Run(address, func(t *testing.T) {
			err := run(context.Background(), log.New(io.Discard, "", 0), address, t.TempDir(), "")
			if err == nil {
				t.Fatalf("本机模式接受了监听地址 %s", address)
			}
		})
	}
}
