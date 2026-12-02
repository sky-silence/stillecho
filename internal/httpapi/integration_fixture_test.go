package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"stillecho/internal/library"
	"stillecho/internal/mindtarget"
)

const (
	integrationAddress = "http://localhost:8090"
	integrationOwner   = "member-a"
	integrationOther   = "member-b"
	integrationEdge    = 64
	concurrentCalls    = 8
)

type integrationAPI struct {
	handler http.Handler
	store   *library.Store
	root    string
}

type integrationPair struct {
	cover, video, target []byte
}

func newIntegrationAPI(t *testing.T) integrationAPI {
	t.Helper()
	root := t.TempDir()
	store, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	handler := New(store, mindtarget.Validate, Options{Address: "127.0.0.1:8090", Member: func(r *http.Request) string {
		return r.Header.Get("Test-Member")
	}})
	return integrationAPI{handler: handler, store: store, root: root}
}

func validIntegrationPair(t *testing.T) integrationPair {
	t.Helper()
	var cover bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, integrationEdge, integrationEdge))
	picture.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := jpeg.Encode(&cover, picture, nil); err != nil {
		t.Fatal(err)
	}
	video, err := os.ReadFile(filepath.Join("..", "..", "web", "tests", "fixtures", "two-colors.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	target := integrationTarget()
	if err := mindtarget.Validate(target, integrationEdge, integrationEdge); err != nil {
		t.Fatalf("测试目标结构无效: %v", err)
	}
	return integrationPair{cover: cover.Bytes(), video: video, target: target}
}

func pairBody(t *testing.T, pair integrationPair) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, file := range []struct {
		role string
		data []byte
	}{{"cover", pair.cover}, {"video", pair.video}, {"target", pair.target}} {
		part, err := writer.CreateFormFile(file.role, file.role)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	meta := library.Metadata{Width: integrationEdge, Height: integrationEdge, EngineVersion: engineVersion, TargetFormatVersion: targetFormat}
	encoded, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("metadata", string(encoded)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func pairRequest(t *testing.T, pair integrationPair, owner, key string) *http.Request {
	t.Helper()
	body, contentType := pairBody(t, pair)
	request := integrationRequest(http.MethodPost, apiBase, owner, bytes.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Idempotency-Key", key)
	return request
}

func integrationRequest(method, path, owner string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, integrationAddress+path, body)
	request.Header.Set("Test-Member", owner)
	request.Header.Set("Origin", integrationAddress)
	return request
}

func parallelHTTP(handler http.Handler, requests []*http.Request) []*httptest.ResponseRecorder {
	responses := make([]*httptest.ResponseRecorder, len(requests))
	start := make(chan struct{})
	var group sync.WaitGroup
	for index, request := range requests {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			responses[index] = httptest.NewRecorder()
			handler.ServeHTTP(responses[index], request)
		}()
	}
	close(start)
	group.Wait()
	return responses
}

func responseRecord(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) library.Record {
	t.Helper()
	if response.Code != expectedStatus {
		t.Fatalf("HTTP %d，应为 %d，响应 %s", response.Code, expectedStatus, response.Body)
	}
	var record library.Record
	if err := json.Unmarshal(response.Body.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	return record
}

func assertIntegrationState(t *testing.T, api integrationAPI, expectedRecords int) {
	t.Helper()
	uri := url.URL{Scheme: "file", Path: filepath.Join(api.root, "library.sqlite3"), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for table, count := range map[string]int{"records": expectedRecords, "record_files": expectedRecords * len(uploadFiles)} {
		var actual int
		if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM "+table).Scan(&actual); err != nil || actual != count {
			t.Fatalf("%s 实际 %d，期望 %d，错误 %v", table, actual, count, err)
		}
	}
	for directory, expected := range map[string]int{"staging": 0, "quarantine": 0, "records": expectedRecords} {
		entries, err := os.ReadDir(filepath.Join(api.root, directory))
		if err != nil || len(entries) != expected {
			t.Fatalf("%s 实际 %d，期望 %d，错误 %v", directory, len(entries), expected, err)
		}
	}
}

// 确定性编码只用于构造合法测试输入，实际识别由 Chrome 端到端用例覆盖。
func integrationTarget() []byte {
	descriptors := make([]any, 21)
	for index := range descriptors {
		descriptors[index] = float64(index)
	}
	point := map[string]any{"x": float64(12), "y": float64(13), "angle": float64(0), "scale": float64(1), "maxima": true, "descriptors": descriptors}
	cluster := func(indexes []any) map[string]any {
		return map[string]any{"rootNode": map[string]any{"leaf": true, "centerPointIndex": nil, "pointIndexes": indexes}}
	}
	frame := map[string]any{"width": float64(integrationEdge), "height": float64(integrationEdge), "scale": float64(1),
		"maximaPoints": []any{point}, "minimaPoints": []any{},
		"maximaPointsCluster": cluster([]any{float64(0)}), "minimaPointsCluster": cluster([]any{})}
	tracking := func(size int) map[string]any {
		return map[string]any{"width": float64(size), "height": float64(size), "scale": float64(size) / integrationEdge,
			"data": make([]byte, size*size), "points": []any{map[string]any{"x": float64(16), "y": float64(16)}}}
	}
	doc := map[string]any{"v": float64(targetFormat), "dataList": []any{map[string]any{
		"targetImage":  map[string]any{"width": float64(integrationEdge), "height": float64(integrationEdge)},
		"trackingData": []any{tracking(256), tracking(128)}, "matchingData": []any{frame}}}}
	var buffer bytes.Buffer
	writeIntegrationPack(&buffer, doc)
	return buffer.Bytes()
}

func writeIntegrationPack(buffer *bytes.Buffer, value any) {
	switch value := value.(type) {
	case nil:
		buffer.WriteByte(0xc0)
	case bool:
		code := byte(0xc2)
		if value {
			code++
		}
		buffer.WriteByte(code)
	case float64:
		buffer.WriteByte(0xcb)
		_ = binary.Write(buffer, binary.BigEndian, value)
	case string:
		writePackLength(buffer, 0xdb, len(value))
		buffer.WriteString(value)
	case []byte:
		writePackLength(buffer, 0xc6, len(value))
		buffer.Write(value)
	case []any:
		writePackLength(buffer, 0xdd, len(value))
		for _, item := range value {
			writeIntegrationPack(buffer, item)
		}
	case map[string]any:
		writePackLength(buffer, 0xdf, len(value))
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			writeIntegrationPack(buffer, key)
			writeIntegrationPack(buffer, value[key])
		}
	default:
		panic("测试编码类型未定义")
	}
}

func writePackLength(buffer *bytes.Buffer, code byte, length int) {
	buffer.WriteByte(code)
	_ = binary.Write(buffer, binary.BigEndian, uint32(length))
}
