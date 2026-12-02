package main

import (
	"io"
	"testing"
)

func TestParseOptionsKeepsLocalDefaults(t *testing.T) {
	opts, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.listen != defaultListen || opts.dataDir != defaultData || opts.webDir != defaultWeb || opts.fnosSocket != "" {
		t.Fatalf("本机缺省参数发生变化，%+v", opts)
	}
}

func TestParseOptionsAcceptsGatewayPaths(t *testing.T) {
	opts, err := parseOptions([]string{"-fnos-socket", "/tmp/app.sock", "-data-dir", "/tmp/data", "-web-dir", "/tmp/web"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.fnosSocket != "/tmp/app.sock" || opts.dataDir != "/tmp/data" || opts.webDir != "/tmp/web" {
		t.Fatalf("飞牛参数解析失败，%+v", opts)
	}
}

func TestParseOptionsAcceptsConfiguredGatewayOrigin(t *testing.T) {
	const origin = "https://192.168.31.30:5667"
	opts, err := parseOptions([]string{"-fnos-socket", "/tmp/app.sock", "-fnos-origin", origin}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.fnosOrigin != origin {
		t.Fatalf("飞牛外部来源解析失败，%+v", opts)
	}
}

func TestParseOptionsRejectsOriginOutsideGateway(t *testing.T) {
	for _, args := range [][]string{
		{"-fnos-origin", "https://nas.test"},
		{"-listen", "127.0.0.1:8090", "-fnos-origin", "https://nas.test"},
		{"-fnos-socket", "/tmp/app.sock", "-fnos-origin", ""},
		{"-fnos-socket", "/tmp/app.sock", "-fnos-origin", "  "},
	} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Fatalf("应拒绝来源参数 %v", args)
		}
	}
}

func TestParseOptionsRejectsAmbiguousLaunch(t *testing.T) {
	for _, args := range [][]string{
		{"-listen", "127.0.0.1:8090", "-fnos-socket", "/tmp/app.sock"},
		{"-fnos-socket", ""},
		{"-fnos-socket", "relative.sock"},
		{"unexpected"},
	} {
		t.Run(args[0]+args[len(args)-1], func(t *testing.T) {
			if _, err := parseOptions(args, io.Discard); err == nil {
				t.Fatalf("应拒绝启动参数 %v", args)
			}
		})
	}
}
