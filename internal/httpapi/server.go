package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"stillecho/internal/library"
)

const apiBase = "/api/v1/records"

type repository interface {
	NewStage() (string, error)
	Save(context.Context, string, string, library.Metadata, string, map[string]library.Asset) (library.Record, bool, error)
	List(context.Context, string) ([]library.Record, error)
	Get(context.Context, string, string) (library.Record, error)
	Register(context.Context, string, string) (library.Record, error)
	Media(context.Context, string, string, string) (library.Media, error)
}

// Options 配置实际监听地址、同源静态资源和服务端身份来源。
type Options struct {
	Address string
	WebDir  string
	Member  func(*http.Request) string
	Logger  *log.Logger
	// ExternalOrigin 由部署配置指定可信 HTTPS 来源，空值沿用网关 Host 同源校验。
	ExternalOrigin string
}

type server struct {
	store    repository
	validate func([]byte, int, int) error
	options  Options
}

type recordJSON struct {
	library.Record
	Media map[string]string `json:"media"`
}

// New 构建回环模式的同源处理器。
func New(store repository, validate func([]byte, int, int) error, opts Options) http.Handler {
	s := &server{store: store, validate: validate, options: opts}
	handler := s.routes("")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.validHost(r.Host) || !validOrigin(r) {
			writeError(w, 403, "INVALID_ORIGIN", "请使用本机应用入口。")
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func (s *server) routes(prefix string) http.Handler {
	mux := http.NewServeMux()
	base := prefix + apiBase
	mux.HandleFunc("POST "+base, s.create)
	mux.HandleFunc("GET "+base, s.list)
	mux.HandleFunc("GET "+base+"/{id}", s.get)
	mux.HandleFunc("PUT "+base+"/{id}/registration", s.register)
	mux.HandleFunc("GET "+base+"/{id}/{role}", s.media)
	if s.options.WebDir != "" {
		static := http.StripPrefix(prefix, http.FileServer(http.Dir(s.options.WebDir)))
		mux.Handle("GET "+prefix+"/{$}", static)
		mux.Handle("GET "+prefix+"/assets/", static)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.options.Logger != nil && strings.HasPrefix(r.URL.Path, base) {
			s.options.Logger.Printf("request %s %s", r.Method, r.URL.EscapedPath())
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *server) validHost(host string) bool {
	bind, expectedPort, err := net.SplitHostPort(s.options.Address)
	if err != nil {
		return false
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil && expectedPort == "80" {
		name, port = strings.Trim(host, "[]"), expectedPort
	}
	return port == expectedPort && (strings.EqualFold(name, "localhost") || name == bind)
}

func validOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	values := r.Header.Values("Origin")
	if len(values) == 0 {
		return true
	}
	if len(values) != 1 {
		return false
	}
	origin, err := url.Parse(values[0])
	return err == nil && origin.Scheme == "http" && strings.EqualFold(origin.Host, r.Host) &&
		origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" && origin.User == nil
}

func (s *server) owner(r *http.Request) string {
	if s.options.Member != nil {
		return s.options.Member(r)
	}
	return "local-dev"
}

func toJSON(record library.Record) recordJSON {
	base := strings.TrimPrefix(apiBase, "/") + "/" + record.ID + "/"
	return recordJSON{Record: record, Media: map[string]string{
		"cover": base + "cover", "video": base + "video", "target": base + "target",
	}}
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.List(r.Context(), s.owner(r))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	items := make([]recordJSON, 0, len(records))
	for _, record := range records {
		items = append(items, toJSON(record))
	}
	writeJSON(w, 200, struct {
		Items []recordJSON `json:"items"`
	}{Items: items})
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	record, err := s.store.Get(r.Context(), s.owner(r), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, 200, toJSON(record))
}

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var first [1]byte
	if n, err := io.ReadFull(r.Body, first[:]); n != 0 || !errors.Is(err, io.EOF) {
		writeError(w, 400, "INVALID_REQUEST", "打印登记无需提交请求体。")
		return
	}
	record, err := s.store.Register(r.Context(), s.owner(r), r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, 200, toJSON(record))
}

func (s *server) media(w http.ResponseWriter, r *http.Request) {
	role := r.PathValue("role")
	spec, ok := uploadFiles[role]
	if !ok {
		writeStoreError(w, library.ErrNotFound)
		return
	}
	media, err := s.store.Media(r.Context(), s.owner(r), r.PathValue("id"), role)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	file, err := os.Open(media.Path)
	if err != nil {
		writeStoreError(w, library.ErrMediaUnavailable)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != media.Size {
		writeStoreError(w, library.ErrMediaUnavailable)
		return
	}
	w.Header().Set("Content-Type", spec.contentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, spec.name, info.ModTime(), file)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrNotFound):
		writeError(w, 404, "RECORD_NOT_FOUND", "找不到这条照片记录。")
	case errors.Is(err, library.ErrConflict):
		writeError(w, 409, "IDEMPOTENCY_CONFLICT", "这次提交已用于另一组素材，请重新准备。")
	case errors.Is(err, library.ErrMediaUnavailable):
		writeError(w, 500, "MEDIA_UNAVAILABLE", "素材不完整，请检查应用数据目录。")
	default:
		writeError(w, 500, "STORAGE_ERROR", "保存或读取失败，请重试。")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]map[string]string{"error": {"code": code, "message": message}})
}
