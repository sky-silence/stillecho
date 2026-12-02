package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIntegrationConcurrentDifferentContent(t *testing.T) {
	api := newIntegrationAPI(t)
	first := validIntegrationPair(t)
	second := first
	second.video = bytes.Clone(first.video)
	// 只改变真实 MP4 的主品牌，视频轨道和兼容品牌完整保留。
	copy(second.video[8:12], "isom")
	requests := []*http.Request{
		pairRequest(t, first, integrationOwner, "competing-key"),
		pairRequest(t, second, integrationOwner, "competing-key"),
	}
	responses := parallelHTTP(api.handler, requests)
	statuses := make(map[int]int)
	for index, response := range responses {
		statuses[response.Code]++
		if response.Code == http.StatusCreated {
			winner := responseRecord(t, response, http.StatusCreated)
			retry := httptest.NewRecorder()
			api.handler.ServeHTTP(retry, pairRequest(t, []integrationPair{first, second}[index], integrationOwner, "competing-key"))
			if responseRecord(t, retry, http.StatusOK).ID != winner.ID {
				t.Fatal("同键成功重放未复用获胜记录")
			}
		} else if !bytes.Contains(response.Body.Bytes(), []byte("IDEMPOTENCY_CONFLICT")) {
			t.Fatalf("冲突响应不符: %s", response.Body)
		}
	}
	if statuses[http.StatusCreated] != 1 || statuses[http.StatusConflict] != 1 {
		t.Fatalf("异内容并发状态不符: %v", statuses)
	}
	assertIntegrationState(t, api, 1)
}

func TestIntegrationConcurrentSameContent(t *testing.T) {
	api := newIntegrationAPI(t)
	pair := validIntegrationPair(t)
	requests := make([]*http.Request, concurrentCalls)
	for index := range requests {
		requests[index] = pairRequest(t, pair, integrationOwner, "same-key")
	}
	var recordID string
	created := 0
	for _, response := range parallelHTTP(api.handler, requests) {
		if response.Code == http.StatusCreated {
			created++
		} else if response.Code != http.StatusOK {
			t.Fatalf("并发重放失败: %d %s", response.Code, response.Body)
		}
		record := responseRecord(t, response, response.Code)
		if recordID != "" && record.ID != recordID {
			t.Fatal("同键并发产生多个记录")
		}
		recordID = record.ID
	}
	if created != 1 {
		t.Fatalf("首次创建次数为 %d", created)
	}
	assertIntegrationState(t, api, 1)
}

func TestIntegrationConcurrentRegistration(t *testing.T) {
	api := newIntegrationAPI(t)
	writer := httptest.NewRecorder()
	api.handler.ServeHTTP(writer, pairRequest(t, validIntegrationPair(t), integrationOwner, "register"))
	record := responseRecord(t, writer, http.StatusCreated)
	if record.RegisteredAt != nil {
		t.Fatal("刚保存的记录已被登记")
	}
	requests := make([]*http.Request, concurrentCalls)
	for index := range requests {
		requests[index] = integrationRequest(http.MethodPut, apiBase+"/"+record.ID+"/registration", integrationOwner, nil)
	}
	var first string
	for _, response := range parallelHTTP(api.handler, requests) {
		registered := responseRecord(t, response, http.StatusOK)
		if registered.RegisteredAt == nil {
			t.Fatal("登记成功但时间为空")
		}
		actual := registered.RegisteredAt.String()
		if first != "" && first != actual {
			t.Fatal("并发登记改写了首次时间")
		}
		first = actual
	}
	assertIntegrationState(t, api, 1)
}

func TestIntegrationRealISOMVideo(t *testing.T) {
	api := newIntegrationAPI(t)
	pair := validIntegrationPair(t)
	if string(pair.video[8:12]) != "mp42" {
		t.Fatal("夹具主品牌变化，请重新核对真实视频")
	}
	copy(pair.video[8:12], "isom")
	w := httptest.NewRecorder()
	api.handler.ServeHTTP(w, pairRequest(t, pair, integrationOwner, "isom"))
	record := responseRecord(t, w, http.StatusCreated)
	r := integrationRequest(http.MethodGet, apiBase+"/"+record.ID+"/video", integrationOwner, nil)
	w = httptest.NewRecorder()
	api.handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), pair.video) {
		t.Fatalf("真实 isom 视频读回不符: %d", w.Code)
	}
	assertIntegrationState(t, api, 1)
}

func TestIntegrationMemberIsolation(t *testing.T) {
	api := newIntegrationAPI(t)
	w := httptest.NewRecorder()
	pair := validIntegrationPair(t)
	api.handler.ServeHTTP(w, pairRequest(t, pair, integrationOwner, "owned"))
	record := responseRecord(t, w, http.StatusCreated)
	base := apiBase + "/" + record.ID
	for _, role := range []string{"cover", "video", "target"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			request := integrationRequest(method, base+"/"+role, integrationOther, nil)
			request.Header.Set("Range", "bytes=0-3")
			assertHTTPStatus(t, api.handler, request, http.StatusNotFound)
		}
	}
	assertHTTPStatus(t, api.handler, integrationRequest(http.MethodGet, base, integrationOther, nil), http.StatusNotFound)
	assertHTTPStatus(t, api.handler, integrationRequest(http.MethodPut, base+"/registration", integrationOther, nil), http.StatusNotFound)
	assertMemberList(t, api.handler, integrationOther, 0)
	assertMemberList(t, api.handler, integrationOwner, 1)
	w = httptest.NewRecorder()
	api.handler.ServeHTTP(w, integrationRequest(http.MethodGet, base, integrationOwner, nil))
	if responseRecord(t, w, http.StatusOK).RegisteredAt != nil {
		t.Fatal("未授权的登记请求更改了记录")
	}
	assertOwnerRange(t, api.handler, base, pair.video)
	assertIntegrationState(t, api, 1)
}

func assertHTTPStatus(t *testing.T, handler http.Handler, request *http.Request, expected int) {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, request)
	if w.Code != expected {
		t.Fatalf("%s %s 得到 %d，应为 %d: %s", request.Method, request.URL, w.Code, expected, w.Body)
	}
}

func assertMemberList(t *testing.T, handler http.Handler, owner string, count int) {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, integrationRequest(http.MethodGet, apiBase, owner, nil))
	var result struct{ Items []json.RawMessage }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || len(result.Items) != count {
		t.Fatalf("成员列表错误: %d %s %v", w.Code, w.Body, err)
	}
}

func assertOwnerRange(t *testing.T, handler http.Handler, path string, video []byte) {
	t.Helper()
	request := integrationRequest(http.MethodGet, path+"/video", integrationOwner, nil)
	request.Header.Set("Range", "bytes=0-3")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, request)
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), video[:4]) {
		t.Fatalf("拥有者分段读取失败: %d %s", w.Code, w.Body)
	}
}
