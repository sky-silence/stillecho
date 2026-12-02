package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const streamBoundary = "stillecho-streaming-limit"

type countedInput struct {
	reader io.Reader
	bytes  int64
}

func (input *countedInput) Read(buffer []byte) (int, error) {
	count, err := input.reader.Read(buffer)
	input.bytes += int64(count)
	return count, err
}

type zeroInput struct{}

func (zeroInput) Read(buffer []byte) (int, error) {
	clear(buffer)
	return len(buffer), nil
}

func unknownLengthRequest(reader io.Reader, contentType, key string) *http.Request {
	request := integrationRequest(http.MethodPost, apiBase, integrationOwner, reader)
	request.ContentLength = -1
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Idempotency-Key", key)
	return request
}

func TestIntegrationUnknownLengthFieldLimit(t *testing.T) {
	api := newIntegrationAPI(t)
	limit := uploadFiles["target"].limit
	prefix := "--" + streamBoundary + "\r\nContent-Disposition: form-data; name=\"target\"; filename=\"target.mind\"\r\n\r\n"
	suffix := "\r\n--" + streamBoundary + "--\r\n"
	input := &countedInput{reader: io.MultiReader(strings.NewReader(prefix), io.LimitReader(zeroInput{}, limit+1), strings.NewReader(suffix))}
	request := unknownLengthRequest(input, "multipart/form-data; boundary="+streamBoundary, "field-limit")
	writer := httptest.NewRecorder()
	api.handler.ServeHTTP(writer, request)
	if writer.Code != http.StatusRequestEntityTooLarge || !strings.Contains(writer.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("实际字段超限结果 %d: %s", writer.Code, writer.Body)
	}
	if input.bytes <= limit {
		t.Fatalf("未实际读取超过字段限制: %d", input.bytes)
	}
	assertIntegrationState(t, api, 0)
}

func TestIntegrationUnknownLengthTotalBodyLimit(t *testing.T) {
	api := newIntegrationAPI(t)
	body, contentType := pairBody(t, validIntegrationPair(t))
	// 合法四个字段之后仍从流读取超限尾部，检查总量预算确实生效。
	input := &countedInput{reader: io.MultiReader(bytes.NewReader(body), io.LimitReader(zeroInput{}, maxBody))}
	request := unknownLengthRequest(input, contentType, "body-limit")
	w := httptest.NewRecorder()
	api.handler.ServeHTTP(w, request)
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("实际总量超限结果 %d: %s", w.Code, w.Body)
	}
	if input.bytes != maxBody+1 {
		t.Fatalf("实际流读取字节 %d，应在 %d 停止", input.bytes, maxBody+1)
	}
	assertIntegrationState(t, api, 0)
}

func TestIntegrationInvalidTargetAndInterruptedBody(t *testing.T) {
	for _, name := range []string{"invalid-target", "interrupted-body"} {
		t.Run(name, func(t *testing.T) {
			api := newIntegrationAPI(t)
			pair := validIntegrationPair(t)
			if name == "invalid-target" {
				pair.target = []byte("not a mind target")
			}
			body, contentType := pairBody(t, pair)
			status := http.StatusUnprocessableEntity
			if name == "interrupted-body" {
				body = body[:len(body)-20]
				status = http.StatusBadRequest
			}
			request := unknownLengthRequest(bytes.NewReader(body), contentType, name)
			assertHTTPStatus(t, api.handler, request, status)
			assertIntegrationState(t, api, 0)
		})
	}
}

func TestIntegrationInvalidIdempotencyKeys(t *testing.T) {
	api := newIntegrationAPI(t)
	body, contentType := pairBody(t, validIntegrationPair(t))
	cases := []struct {
		name   string
		values []string
	}{
		{"missing", nil},
		{"empty", []string{""}},
		{"too-long", []string{strings.Repeat("k", maxKeyLength+1)}},
		{"duplicate", []string{"one", "two"}},
		{"whitespace", []string{"key with spaces"}},
		{"non-ascii", []string{"照片键"}},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			input := &countedInput{reader: bytes.NewReader(body)}
			request := unknownLengthRequest(input, contentType, "placeholder")
			request.Header.Del("Idempotency-Key")
			for _, value := range scenario.values {
				request.Header.Add("Idempotency-Key", value)
			}
			assertHTTPStatus(t, api.handler, request, http.StatusBadRequest)
			if input.bytes != 0 {
				t.Fatalf("非法键请求接收了 %d 字节素材", input.bytes)
			}
			assertIntegrationState(t, api, 0)
		})
	}
}
