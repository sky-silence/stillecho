package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stillecho/internal/library"
)

const testID = "0123456789abcdef0123456789abcdef"

type testStore struct {
	root    string
	owner   string
	content string
	saved   bool
}

func (s *testStore) NewStage() (string, error) { return os.MkdirTemp(s.root, "upload-") }

func (s *testStore) Save(ctx context.Context, owner, key string, meta library.Metadata, stage string, files map[string]library.Asset) (library.Record, bool, error) {
	if len(files) != 3 || files["target"].Size != 3 || len(files["cover"].SHA256) != 64 {
		return library.Record{}, false, os.ErrInvalid
	}
	for _, name := range []string{"cover.jpg", "video.mp4", "target.mind"} {
		if _, err := os.Stat(filepath.Join(stage, name)); err != nil {
			return library.Record{}, false, err
		}
	}
	created := !s.saved
	s.saved = true
	return library.Record{ID: testID, Metadata: meta}, created, nil
}

func (s *testStore) List(ctx context.Context, owner string) ([]library.Record, error) {
	if owner != s.owner {
		return nil, nil
	}
	return []library.Record{{ID: testID}}, nil
}

func (s *testStore) Get(ctx context.Context, owner, id string) (library.Record, error) {
	if owner != s.owner || id != testID {
		return library.Record{}, library.ErrNotFound
	}
	return library.Record{ID: id}, nil
}

func (s *testStore) Register(ctx context.Context, owner, id string) (library.Record, error) {
	record, err := s.Get(ctx, owner, id)
	if err == nil {
		now := time.Unix(1, 0).UTC()
		record.RegisteredAt = &now
	}
	return record, err
}

func (s *testStore) Media(ctx context.Context, owner, id, role string) (library.Media, error) {
	if _, err := s.Get(ctx, owner, id); err != nil {
		return library.Media{}, err
	}
	return library.Media{Path: filepath.Join(s.root, "media"), Size: int64(len(s.content))}, nil
}

func testHandler(t *testing.T) (http.Handler, *testStore) {
	t.Helper()
	s := &testStore{root: t.TempDir(), owner: "local-dev", content: "abcd"}
	if err := os.WriteFile(filepath.Join(s.root, "media"), []byte(s.content), 0600); err != nil {
		t.Fatal(err)
	}
	validate := func(data []byte, width, height int) error {
		if string(data) != "abc" || width != 2 || height != 3 {
			return os.ErrInvalid
		}
		return nil
	}
	return New(s, validate, Options{Address: "127.0.0.1:8090", Member: func(r *http.Request) string {
		if r.Header.Get("Test-Member") != "" {
			return r.Header.Get("Test-Member")
		}
		return "local-dev"
	}}), s
}

func uploadRequest(t *testing.T) *http.Request {
	t.Helper()
	var body, cover bytes.Buffer
	if err := jpeg.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 3)), nil); err != nil {
		t.Fatal(err)
	}
	writer := multipart.NewWriter(&body)
	for name, content := range map[string]string{"cover": cover.String(), "video": "\x00\x00\x00\x14ftypisom\x00\x00\x00\x00iso2", "target": "abc", "metadata": `{"width":2,"height":3,"engineVersion":"1.2.5","targetFormatVersion":2}`} {
		if err := writer.WriteField(name, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "http://localhost:8090/api/v1/records", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Idempotency-Key", "save-1")
	r.Header.Set("Origin", "http://localhost:8090")
	return r
}

func TestSaveAndReplay(t *testing.T) {
	h, s := testHandler(t)
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, uploadRequest(t))
		if w.Code != status {
			t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body)
		}
		var body struct{ Media map[string]string }
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil || body.Media["video"] != "api/v1/records/"+testID+"/video" {
			t.Fatalf("media response: %+v, %v", body, err)
		}
	}
	entries, err := os.ReadDir(s.root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("stage cleanup: %v %v", entries, err)
	}
}

func TestRejectInvalidHostOriginAndHeader(t *testing.T) {
	h, _ := testHandler(t)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		r := httptest.NewRequest(method, "http://wrong.example:8090/api/v1/records", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("invalid Host received %d", w.Code)
		}
	}
	r := uploadRequest(t)
	r.Host = "127.0.0.1:8090"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-alias Origin received %d", w.Code)
	}
	r = uploadRequest(t)
	r.Header.Del("Idempotency-Key")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing idempotency key received %d", w.Code)
	}
}

func TestRejectWrongUploadMediaTypeAndDeclaredLength(t *testing.T) {
	h, _ := testHandler(t)
	for _, tc := range []struct {
		prepare func(*http.Request)
		status  int
	}{
		{func(r *http.Request) {
			r.Header.Set("Content-Type", strings.Replace(r.Header.Get("Content-Type"), "form-data", "mixed", 1))
		}, 400},
		{func(r *http.Request) { r.ContentLength = maxBody + 1 }, 413},
	} {
		r := uploadRequest(t)
		tc.prepare(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("status %d, want %d", w.Code, tc.status)
		}
	}
}

func TestBrokenUploadsLeaveNoStage(t *testing.T) {
	h, store := testHandler(t)
	for _, tc := range []struct {
		change func([]byte) []byte
		status int
	}{
		{func(data []byte) []byte { return data[:len(data)-18] }, 400},
		{func(data []byte) []byte {
			return bytes.Replace(data, []byte("ftypisom"), []byte("textisom"), 1)
		}, 422},
	} {
		request := uploadRequest(t)
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Fatal(err)
		}
		request.Body = io.NopCloser(bytes.NewReader(tc.change(body)))
		writer := httptest.NewRecorder()
		h.ServeHTTP(writer, request)
		if writer.Code != tc.status {
			t.Fatalf("status %d, want %d: %s", writer.Code, tc.status, writer.Body)
		}
	}
	entries, err := os.ReadDir(store.root)
	if err != nil || len(entries) != 1 || store.saved {
		t.Fatalf("failed upload left data: %v %v", entries, err)
	}
}

func TestRangeAuthorizationAndIntegrity(t *testing.T) {
	h, s := testHandler(t)
	url := "http://127.0.0.1:8090/api/v1/records/" + testID + "/video"
	for _, tc := range []struct {
		method, member, bytes string
		status                int
	}{{"GET", "", "bytes=1-2", 206}, {"GET", "", "bytes=10-11", 416}, {"HEAD", "", "", 200}, {"GET", "other", "bytes=1-2", 404}, {"HEAD", "other", "", 404}} {
		r := httptest.NewRequest(tc.method, url, nil)
		if tc.bytes != "" {
			r.Header.Set("Range", tc.bytes)
		}
		r.Header.Set("Test-Member", tc.member)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || w.Code == 206 && (w.Body.String() != "bc" || w.Header().Get("Content-Range") != "bytes 1-2/4") {
			t.Fatalf("%+v: status=%d body=%q", tc, w.Code, w.Body)
		}
	}
	if err := os.Truncate(filepath.Join(s.root, "media"), 1); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, url, nil)
	r.Header.Set("Range", "bytes=1-2")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || !strings.Contains(w.Body.String(), "MEDIA_UNAVAILABLE") {
		t.Fatalf("invalid file received %d: %s", w.Code, w.Body)
	}
}
