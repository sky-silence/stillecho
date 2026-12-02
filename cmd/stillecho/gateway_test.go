package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func socketTestPath(t *testing.T) string {
	t.Helper()
	// macOS 的 Unix Socket 路径上限较短，使用紧凑的临时目录。
	dir, err := os.MkdirTemp("/tmp", "stillecho-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "app.sock")
}

func TestGatewaySocketPreservesOrdinaryFile(t *testing.T) {
	path := socketTestPath(t)
	if err := os.WriteFile(path, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	if listener, err := openGatewaySocket(path); err == nil {
		listener.Close()
		t.Fatal("不应覆盖普通文件")
	}
	if bytes, err := os.ReadFile(path); err != nil || string(bytes) != "keep me" {
		t.Fatalf("普通文件发生变化，%v", err)
	}
}

func TestGatewaySocketIsPrivateAndRefusesActiveSocket(t *testing.T) {
	path := socketTestPath(t)
	listener, err := openGatewaySocket(path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("socket 权限应为 0600，%v %v", info, err)
	}
	if second, err := openGatewaySocket(path); err == nil {
		second.Close()
		t.Fatal("不应接管正在使用的 socket")
	}
	if current, err := os.Lstat(path); err != nil || !os.SameFile(info, current) {
		t.Fatalf("活动 socket 发生变化，%v", err)
	}
}

func TestGatewaySocketRemovesRefusedStaleSocket(t *testing.T) {
	path := socketTestPath(t)
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	listener, err := openGatewaySocket(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("正常关闭后应清除 socket，%v", err)
	}
}

func TestGatewaySocketPreservesSymlinkAndTarget(t *testing.T) {
	path := socketTestPath(t)
	target := filepath.Join(filepath.Dir(path), "target")
	if err := os.WriteFile(target, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if listener, err := openGatewaySocket(path); err == nil {
		listener.Close()
		t.Fatal("不应接管符号链接")
	}
	if actual, err := os.Readlink(path); err != nil || actual != target {
		t.Fatalf("符号链接发生变化，%q %v", actual, err)
	}
}

func TestGatewaySocketRefusesForeignActiveListener(t *testing.T) {
	path := socketTestPath(t)
	active, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if listener, err := openGatewaySocket(path); err == nil {
		listener.Close()
		t.Fatal("不应接管其它进程正在使用的 socket")
	}
	if current, err := os.Lstat(path); err != nil || !os.SameFile(info, current) {
		t.Fatalf("其它监听的 socket 发生变化，%v", err)
	}
}

func TestGatewaySocketClosePreservesReplacement(t *testing.T) {
	path := socketTestPath(t)
	listener, err := openGatewaySocket(path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "replacement" {
		t.Fatalf("关闭监听删除了替换文件，%v", err)
	}
}

func TestGatewaySocketRefusesLockSymlink(t *testing.T) {
	path := socketTestPath(t)
	target := filepath.Join(filepath.Dir(path), "target")
	if err := os.WriteFile(target, []byte("lock target"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path+".lock"); err != nil {
		t.Fatal(err)
	}
	if listener, err := openGatewaySocket(path); err == nil {
		listener.Close()
		t.Fatal("不应沿符号链接获取运行锁")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "lock target" {
		t.Fatalf("锁目标文件发生变化，%v", err)
	}
}

func TestGatewaySocketLockCoversListenerLifetime(t *testing.T) {
	path := socketTestPath(t)
	listener, err := openGatewaySocket(path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if second, err := openGatewaySocket(path); err == nil {
		second.Close()
		t.Fatal("Socket 路径消失后仍应保护活动服务的运行锁")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := openGatewaySocket(path)
	if err != nil {
		t.Fatalf("正常关闭后应释放运行锁，%v", err)
	}
	defer restarted.Close()
}
