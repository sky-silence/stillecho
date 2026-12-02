package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"stillecho/internal/library"
	"stillecho/internal/mindtarget"
)

const (
	externalTestHost   = "192.168.31.30"
	externalTestOrigin = "https://192.168.31.30:5667"
)

func externalRequest(method, path string) *http.Request {
	request := gatewayRequest(method, path, gatewayTestUID)
	request.Host = externalTestHost
	request.Header.Set("Origin", externalTestOrigin)
	return request
}

func configuredGateway(t *testing.T, origin, webDir string) (http.Handler, integrationAPI) {
	t.Helper()
	api := newIntegrationAPI(t)
	handler, err := NewGateway(api.store, mindtarget.Validate, Options{ExternalOrigin: origin, WebDir: webDir}, gatewayTestPrefix, gatewayTestDevice)
	if err != nil {
		t.Fatal(err)
	}
	return handler, api
}

func TestGatewayRejectsInvalidExternalOrigin(t *testing.T) {
	for _, origin := range []string{
		"http://192.168.31.30:5667", "https://", "https://nas.test/", "https://nas.test/app",
		"https://nas.test?", "https://nas.test#", "https://user@nas.test", "https://@nas.test",
		"https://nas.test:", "https://nas.test:0", "https://nas.test:65536",
		"https://nas.test:abc", "https://nas.test:80:443", "https://nas.test https://other.test",
		" https://nas.test", "https://nas.test\n", "https://[not-ip]", "https://::1",
		"https://[::1]extra", "https://[fe80::1%25eth0]", "https://bad_host.test",
		"https://-bad.test", "https://bad..test", "https://nas.test\\other",
	} {
		t.Run(origin, func(t *testing.T) {
			if _, err := NewGateway(nil, nil, Options{ExternalOrigin: origin}, gatewayTestPrefix, gatewayTestDevice); err == nil {
				t.Fatalf("应拒绝无效外部来源 %q", origin)
			}
		})
	}
}

func TestGatewayConfiguredOriginServesStaticFilesWithStrippedHostPort(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"index.html":     "<script src=\"./assets/app.js\"></script>",
		"assets/app.js":  "document.body.textContent = 'StillEcho'",
		"assets/app.css": "body { color: black; }",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler, _ := configuredGateway(t, externalTestOrigin, root)
	for path, body := range map[string]string{"/": files["index.html"], "/assets/app.js": files["assets/app.js"], "/assets/app.css": files["assets/app.css"]} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, externalRequest(http.MethodGet, gatewayTestPrefix+path))
		if response.Code != http.StatusOK || response.Body.String() != body {
			t.Fatalf("资源 %s 得到 %d %s", path, response.Code, response.Body)
		}
	}
}

func TestGatewayConfiguredOriginEnforcesHostAndOrigin(t *testing.T) {
	handler, _ := configuredGateway(t, externalTestOrigin, "")
	for _, tc := range []struct {
		name, method, host string
		origins            []string
		status             int
	}{
		{"缺省端口", "GET", externalTestHost, []string{externalTestOrigin}, 308},
		{"正确显式端口", "GET", "192.168.31.30:5667", []string{externalTestOrigin}, 308},
		{"无 Origin 读", "GET", externalTestHost, nil, 308},
		{"无 Origin HEAD", "HEAD", externalTestHost, nil, 308},
		{"无 Origin 写", "POST", externalTestHost, nil, 403},
		{"错误 Host", "GET", "other.test", []string{externalTestOrigin}, 403},
		{"无 Origin 错误 Host", "GET", "other.test", nil, 403},
		{"Host 显式默认端口", "GET", "192.168.31.30:443", []string{externalTestOrigin}, 403},
		{"Host 错误端口", "GET", "192.168.31.30:5666", []string{externalTestOrigin}, 403},
		{"Host 尾冒号", "GET", "192.168.31.30:", []string{externalTestOrigin}, 403},
		{"缺失 Host", "GET", "", []string{externalTestOrigin}, 403},
		{"HTTP Origin", "GET", externalTestHost, []string{"http://192.168.31.30:5667"}, 403},
		{"Origin 缺端口", "GET", externalTestHost, []string{"https://192.168.31.30"}, 403},
		{"Origin 错误端口", "GET", externalTestHost, []string{"https://192.168.31.30:5666"}, 403},
		{"Origin 错误主机", "GET", externalTestHost, []string{"https://other.test:5667"}, 403},
		{"Origin 路径", "GET", externalTestHost, []string{externalTestOrigin + "/"}, 403},
		{"Origin 空值", "GET", externalTestHost, []string{""}, 403},
		{"重复 Origin", "GET", externalTestHost, []string{externalTestOrigin, externalTestOrigin}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := externalRequest(tc.method, gatewayTestPrefix)
			request.Host = tc.host
			request.Header["Origin"] = tc.origins
			request.Header.Set("X-Forwarded-Host", "192.168.31.30:5667")
			request.Header.Set("X-Forwarded-Proto", "https")
			assertHTTPStatus(t, handler, request, tc.status)
		})
	}
}

func TestGatewayConfiguredOriginCanonicalForms(t *testing.T) {
	for _, tc := range []struct{ config, host, origin string }{
		{"https://NAS.test", "nas.test", "https://nas.test:443"},
		{"https://nas.test:443", "NAS.test:443", "https://NAS.test"},
		{"https://[::1]:5667", "[::1]", "https://[::1]:5667"},
		{"https://[::1]", "[::1]:443", "https://[::1]"},
	} {
		handler, _ := configuredGateway(t, tc.config, "")
		request := externalRequest(http.MethodGet, gatewayTestPrefix)
		request.Host = tc.host
		request.Header.Set("Origin", tc.origin)
		assertHTTPStatus(t, handler, request, http.StatusPermanentRedirect)
	}
}

func TestGatewayConfiguredOriginPersistsAndProtectsRecords(t *testing.T) {
	handler, api := configuredGateway(t, externalTestOrigin, "")
	pair := validIntegrationPair(t)
	record := saveExternalPair(t, handler, pair)
	base := gatewayTestPrefix + apiBase + "/" + record.ID
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, externalRequest(http.MethodGet, base))
	if actual := responseRecord(t, response, http.StatusOK); actual.ID != record.ID {
		t.Fatal("重读记录不一致")
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, externalRequest(http.MethodPut, base+"/registration"))
	if responseRecord(t, response, http.StatusOK).RegisteredAt == nil {
		t.Fatal("登记未保存")
	}
	request := externalRequest(http.MethodGet, base+"/video")
	request.Header.Set("Range", "bytes=0-3")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusPartialContent || !bytes.Equal(response.Body.Bytes(), pair.video[:4]) {
		t.Fatal("授权视频 Range 返回错误")
	}
	for _, path := range []string{base, base + "/cover", base + "/video", base + "/target"} {
		request := externalRequest(http.MethodGet, path)
		request.Header.Set("X-Trim-Userid", "1001")
		assertHTTPStatus(t, handler, request, http.StatusNotFound)
		request.Header.Del("X-Trim-Userid")
		assertHTTPStatus(t, handler, request, http.StatusUnauthorized)
	}
	assertIntegrationState(t, api, 1)
}

func saveExternalPair(t *testing.T, handler http.Handler, pair integrationPair) library.Record {
	t.Helper()
	var record library.Record
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		request := pairRequest(t, pair, "unused-local-member", "external-origin")
		request.URL.Path = gatewayTestPrefix + apiBase
		request.Host = externalTestHost
		request.Header.Set("Origin", externalTestOrigin)
		request.Header.Set("X-Trim-Userid", gatewayTestUID)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		saved := responseRecord(t, response, status)
		if record.ID != "" && record.ID != saved.ID {
			t.Fatal("重试重复创建记录")
		}
		record = saved
	}
	return record
}

func TestGatewayConfiguredOriginRejectsUntrustedWritesBeforeSaving(t *testing.T) {
	handler, api := configuredGateway(t, externalTestOrigin, "")
	pair := validIntegrationPair(t)
	for _, origin := range []string{"", "null", "http://192.168.31.30:5667", "https://192.168.31.30:5666", "https://other.test:5667"} {
		request := pairRequest(t, pair, "unused-local-member", "must-not-save")
		request.URL.Path = gatewayTestPrefix + apiBase
		request.Host = externalTestHost
		request.Header.Set("Origin", origin)
		request.Header.Set("X-Trim-Userid", gatewayTestUID)
		request.Header.Set("Forwarded", "host=192.168.31.30:5667;proto=https")
		request.Header.Set("X-Forwarded-Host", "192.168.31.30:5667")
		request.Header.Set("X-Forwarded-Proto", "https")
		assertHTTPStatus(t, handler, request, http.StatusForbidden)
	}
	assertIntegrationState(t, api, 0)
}
