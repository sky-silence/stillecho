package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stillecho/internal/mindtarget"
)

const (
	gatewayTestPrefix = "/app/stillecho-test"
	gatewayTestOrigin = "https://nas.test:5667"
	gatewayTestDevice = "device-a"
	gatewayTestUID    = "1000"
)

func gatewayHandler(t *testing.T, webDir string) (http.Handler, integrationAPI) {
	t.Helper()
	api := newIntegrationAPI(t)
	handler, err := NewGateway(api.store, mindtarget.Validate, Options{WebDir: webDir}, gatewayTestPrefix, gatewayTestDevice)
	if err != nil {
		t.Fatal(err)
	}
	api.handler = handler
	return handler, api
}

func gatewayRequest(method, path, uid string) *http.Request {
	request := httptest.NewRequest(method, gatewayTestOrigin+path, nil)
	request.Header.Set("X-Trim-Userid", uid)
	request.Header.Set("Origin", gatewayTestOrigin)
	return request
}

func TestGatewayRejectsInvalidConfiguration(t *testing.T) {
	for _, prefix := range []string{"", "/", "/app", "/app/demo/", "/app/demo/..", "/app/demo%2fother", "/app/demo?x", "/other/demo"} {
		if _, err := NewGateway(nil, nil, Options{}, prefix, gatewayTestDevice); err == nil {
			t.Errorf("应拒绝前缀 %q", prefix)
		}
	}
	for _, device := range []string{"", " ", " device-a", "device-a\n", "device\x00a"} {
		if _, err := NewGateway(nil, nil, Options{}, gatewayTestPrefix, device); err == nil {
			t.Errorf("应拒绝设备实例 %q", device)
		}
	}
}

func TestGatewayRequiresValidIdentityForEveryRoute(t *testing.T) {
	handler, _ := gatewayHandler(t, "")
	paths := []string{gatewayTestPrefix, gatewayTestPrefix + "/", gatewayTestPrefix + "/assets/worker.js", gatewayTestPrefix + apiBase}
	for _, uid := range []string{"", "0", "-1", "+1000", "01000", " 1000", "1000 ", "1000,1001", "4294967295", "4294967296", "user-a"} {
		for _, path := range paths {
			assertHTTPStatus(t, handler, gatewayRequest(http.MethodGet, path, uid), http.StatusUnauthorized)
		}
	}
	request := gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase, gatewayTestUID)
	request.Header.Add("X-Trim-Userid", gatewayTestUID)
	assertHTTPStatus(t, handler, request, http.StatusUnauthorized)
	assertHTTPStatus(t, handler, gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase, gatewayTestUID), http.StatusOK)
}

func TestGatewayChecksExternalHTTPSOrigin(t *testing.T) {
	handler, _ := gatewayHandler(t, "")
	for _, origin := range []string{"", "null", "http://nas.test:5667", "https://other.test:5667", "https://nas.test", "https://nas.test:5667/", "https://nas.test:5667?", "https://nas.test:5667#", "https://a@nas.test:5667"} {
		request := gatewayRequest(http.MethodPut, gatewayTestPrefix+apiBase+"/"+testID+"/registration", gatewayTestUID)
		request.Header.Set("Origin", origin)
		assertHTTPStatus(t, handler, request, http.StatusForbidden)
	}
	request := gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase, gatewayTestUID)
	request.Header.Add("Origin", gatewayTestOrigin)
	assertHTTPStatus(t, handler, request, http.StatusForbidden)
	request.Header.Del("Origin")
	assertHTTPStatus(t, handler, request, http.StatusOK)
	request.Header.Set("Origin", "https://attacker.test")
	request.Header.Set("X-Forwarded-Host", "attacker.test")
	request.Header.Set("X-Forwarded-Proto", "https")
	assertHTTPStatus(t, handler, request, http.StatusForbidden)
}

func TestGatewayCanonicalizesHTTPSAuthority(t *testing.T) {
	handler, _ := gatewayHandler(t, "")
	for _, hosts := range [][2]string{{"NAS.test", "https://nas.test:443"}, {"nas.test:443", "https://nas.test"}, {"[::1]:443", "https://[::1]"}} {
		request := gatewayRequest(http.MethodPut, gatewayTestPrefix+apiBase+"/"+testID+"/registration", gatewayTestUID)
		request.Host = hosts[0]
		request.Header.Set("Origin", hosts[1])
		assertHTTPStatus(t, handler, request, http.StatusNotFound)
	}
	for _, host := range []string{"", "nas.test:", "nas.test:0", "nas.test:65536", "nas.test/path", "nas.test?", "a@nas.test", "nas.test#", "[not-an-ip]", "nas.test:80:443"} {
		request := gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase, gatewayTestUID)
		request.Host = host
		request.Header.Del("Origin")
		assertHTTPStatus(t, handler, request, http.StatusForbidden)
	}
}

func TestGatewayKeepsRedirectAndStaticAssetsInPrefix(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"index.html": "<script src=\"./assets/app.js\"></script>", "assets/app.js": "new Worker('./worker.js')", "assets/worker.js": "postMessage('ready')"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler, _ := gatewayHandler(t, root)
	request := gatewayRequest(http.MethodGet, gatewayTestPrefix+"?from=desktop", gatewayTestUID)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusPermanentRedirect || response.Header().Get("Location") != gatewayTestPrefix+"/?from=desktop" {
		t.Fatalf("入口重定向错误 %d %s", response.Code, response.Header().Get("Location"))
	}
	for path, content := range map[string]string{"/": "<script", "/assets/app.js": "new Worker", "/assets/worker.js": "postMessage"} {
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, gatewayRequest(http.MethodGet, gatewayTestPrefix+path, gatewayTestUID))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), content) {
			t.Fatalf("前缀下资源读取失败 %s %d %s", path, response.Code, response.Body)
		}
	}
	for _, path := range []string{apiBase, "/app/stillecho-test-other/", gatewayTestPrefix + "/../other", gatewayTestPrefix + "/%2e%2e/other", gatewayTestPrefix + "//assets/app.js"} {
		assertHTTPStatus(t, handler, gatewayRequest(http.MethodGet, path, gatewayTestUID), http.StatusNotFound)
	}
}

func assertGatewayList(t *testing.T, handler http.Handler, uid string, expectedIDs ...string) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase, uid))
	var payload struct{ Items []recordJSON }
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || response.Code != http.StatusOK || len(payload.Items) != len(expectedIDs) {
		t.Fatalf("网关成员列表异常 %d %s %v", response.Code, response.Body, err)
	}
	for index, id := range expectedIDs {
		if payload.Items[index].ID != id {
			t.Fatalf("记录归属错误，得到 %s，期望 %s", payload.Items[index].ID, id)
		}
	}
}
