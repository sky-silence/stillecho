package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"stillecho/internal/library"
	"stillecho/internal/mindtarget"
)

func saveGatewayPair(t *testing.T, handler http.Handler, pair integrationPair, uid, key string) library.Record {
	t.Helper()
	request := pairRequest(t, pair, "unused-local-member", key)
	request.URL, _ = url.Parse(gatewayTestOrigin + gatewayTestPrefix + apiBase)
	request.Host = request.URL.Host
	request.Header.Set("Origin", gatewayTestOrigin)
	request.Header.Set("X-Trim-Userid", uid)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return responseRecord(t, response, http.StatusCreated)
}

func TestGatewaySeparatesMembersAndDeviceInstances(t *testing.T) {
	handler, api := gatewayHandler(t, "")
	pair := validIntegrationPair(t)
	first := saveGatewayPair(t, handler, pair, gatewayTestUID, "same-key")
	second := saveGatewayPair(t, handler, pair, "1001", "same-key")
	if first.ID == second.ID {
		t.Fatal("不同成员共用了保存记录")
	}
	assertGatewayList(t, handler, gatewayTestUID, first.ID)
	assertGatewayList(t, handler, "1001", second.ID)
	for _, device := range []string{gatewayTestDevice, "device-b"} {
		reloaded, err := NewGateway(api.store, mindtarget.Validate, Options{Member: func(*http.Request) string { return "local-dev" }}, gatewayTestPrefix, device)
		if err != nil {
			t.Fatal(err)
		}
		if device == gatewayTestDevice {
			assertGatewayList(t, reloaded, gatewayTestUID, first.ID)
		} else {
			assertGatewayList(t, reloaded, gatewayTestUID)
		}
	}
	assertIntegrationState(t, api, 2)
}

func TestGatewayEnforcesRecordAndMediaOwnership(t *testing.T) {
	handler, api := gatewayHandler(t, "")
	pair := validIntegrationPair(t)
	record := saveGatewayPair(t, handler, pair, gatewayTestUID, "owned")
	base := gatewayTestPrefix + apiBase + "/" + record.ID
	assertGatewayCrossAccount(t, handler, base)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, gatewayRequest(http.MethodGet, base, gatewayTestUID))
	if responseRecord(t, response, http.StatusOK).RegisteredAt != nil {
		t.Fatal("跨账号请求修改了登记状态")
	}
	request := gatewayRequest(http.MethodPut, base+"/registration", gatewayTestUID)
	request.Header.Set("X-Trim-Username", "renamed-account")
	request.Header.Set("X-Trim-Isadmin", "false")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if responseRecord(t, response, http.StatusOK).RegisteredAt == nil {
		t.Fatal("本人登记失败")
	}
	request = gatewayRequest(http.MethodGet, base+"/video", gatewayTestUID)
	request.Header.Set("Range", "bytes=1-3")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	expectedRange := "bytes 1-3/" + strconv.Itoa(len(pair.video))
	if response.Code != http.StatusPartialContent || !bytes.Equal(response.Body.Bytes(), pair.video[1:4]) || response.Header().Get("Content-Range") != expectedRange {
		t.Fatalf("前缀下 Range 响应错误 %d %s", response.Code, response.Body)
	}
	assertIntegrationState(t, api, 1)
}

func TestGatewayMappingSurvivesStoreReopen(t *testing.T) {
	handler, api := gatewayHandler(t, "")
	record := saveGatewayPair(t, handler, validIntegrationPair(t), gatewayTestUID, "persistent-owner")
	if err := api.store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := library.Open(api.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Error(err)
		}
	})
	handler, err = NewGateway(reopened, mindtarget.Validate, Options{}, gatewayTestPrefix, gatewayTestDevice)
	if err != nil {
		t.Fatal(err)
	}
	assertGatewayList(t, handler, gatewayTestUID, record.ID)
	assertGatewayList(t, handler, "1001")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, gatewayRequest(http.MethodGet, gatewayTestPrefix+apiBase+"/"+record.ID, gatewayTestUID))
	var payload recordJSON
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"cover", "video", "target"} {
		if payload.Media[role] != "api/v1/records/"+record.ID+"/"+role {
			t.Fatalf("素材地址未保持应用相对路径 %s", payload.Media[role])
		}
	}
}

func assertGatewayCrossAccount(t *testing.T, handler http.Handler, base string) {
	t.Helper()
	for _, uid := range []string{"1001", ""} {
		status := http.StatusNotFound
		if uid == "" {
			status = http.StatusUnauthorized
		}
		for _, role := range []string{"cover", "video", "target"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				request := gatewayRequest(method, base+"/"+role, uid)
				request.Header.Set("Range", "bytes=0-3")
				request.Header.Set("X-Trim-Isadmin", "true")
				assertHTTPStatus(t, handler, request, status)
			}
		}
		assertHTTPStatus(t, handler, gatewayRequest(http.MethodGet, base, uid), status)
		assertHTTPStatus(t, handler, gatewayRequest(http.MethodPut, base+"/registration", uid), status)
	}
}
