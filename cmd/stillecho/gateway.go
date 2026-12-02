package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const (
	socketMode        = 0600
	socketUmask       = 0077
	socketDialTimeout = 200 * time.Millisecond
)

var socketBindMutex sync.Mutex

type gatewayListener struct {
	*net.UnixListener
	lock     *os.File
	path     string
	info     os.FileInfo
	closeOne sync.Once
	closeErr error
}

func openGatewaySocket(path string) (net.Listener, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("Unix Socket 必须使用绝对路径")
	}
	lock, err := acquireSocketLock(path + ".lock")
	if err != nil {
		return nil, err
	}
	listener, err := bindGatewaySocket(path)
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, errors.Join(err, listener.Close(), lock.Close())
	}
	if info.Mode()&os.ModeSocket == 0 {
		return nil, errors.Join(fmt.Errorf("绑定后的 Socket 路径被替换"), listener.Close(), lock.Close())
	}
	if err := os.Chmod(path, socketMode); err != nil {
		return nil, errors.Join(err, listener.Close(), removeSameSocket(path, info), lock.Close())
	}
	return &gatewayListener{UnixListener: listener, lock: lock, path: path, info: info}, nil
}

func acquireSocketLock(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, socketMode)
	if err != nil {
		return nil, fmt.Errorf("打开 Socket 运行锁失败: %w", err)
	}
	info, err := lock.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Mode().Perm() != socketMode) {
		err = fmt.Errorf("Socket 运行锁必须是权限为 0600 的普通文件")
	}
	if err == nil && info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		err = fmt.Errorf("Socket 运行锁不属于当前运行用户")
	}
	if err == nil {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

func bindGatewaySocket(path string) (*net.UnixListener, error) {
	if err := removeStaleSocket(path); err != nil {
		return nil, err
	}
	// umask 是进程级设置，串行化绑定并在创建后恢复，防止短暂开放给其它用户。
	socketBindMutex.Lock()
	previous := syscall.Umask(socketUmask)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	syscall.Umask(previous)
	socketBindMutex.Unlock()
	if err != nil {
		return nil, err
	}
	listener.SetUnlinkOnClose(false)
	return listener, nil
}

func removeStaleSocket(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("Socket 路径已存在且不是 Unix Socket")
	}
	connection, err := net.DialTimeout("unix", path, socketDialTimeout)
	if err == nil {
		_ = connection.Close()
		return fmt.Errorf("Socket 已有服务监听")
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("无法确认 Socket 已失效: %w", err)
	}
	return removeSameSocket(path, info)
}

func removeSameSocket(path string, expected os.FileInfo) error {
	current, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if expected == nil || current.Mode()&os.ModeSocket == 0 || !os.SameFile(expected, current) {
		return nil
	}
	return os.Remove(path)
}

func (listener *gatewayListener) Close() error {
	listener.closeOne.Do(func() {
		listener.closeErr = errors.Join(listener.UnixListener.Close(), removeSameSocket(listener.path, listener.info), listener.lock.Close())
	})
	return listener.closeErr
}
