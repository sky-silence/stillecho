package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	gatewayUIDHeader   = "X-Trim-Userid"
	gatewayUIDBits     = 32
	gatewayReservedUID = 1<<gatewayUIDBits - 1
	httpsDefaultPort   = "443"
	tcpPortBits        = 16
)

var gatewayPrefixPattern = regexp.MustCompile(`^/app/[A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*$`)

// NewGateway 构建仅供受控 Unix Socket 使用的飞牛入口，身份 Header 必须由系统网关认证并覆盖。
func NewGateway(store repository, validate func([]byte, int, int) error, opts Options, prefix, machineID string) (http.Handler, error) {
	if !gatewayPrefixPattern.MatchString(prefix) {
		return nil, errors.New("飞牛应用前缀必须是 /app/ 下的稳定应用路径")
	}
	if machineID == "" || strings.TrimSpace(machineID) != machineID || strings.IndexFunc(machineID, unicode.IsControl) >= 0 {
		return nil, errors.New("缺少有效的飞牛设备实例标识")
	}
	checkOrigin := validGatewayOrigin
	if opts.ExternalOrigin != "" {
		origin, ok := parseExternalOrigin(opts.ExternalOrigin)
		if !ok {
			return nil, errors.New("飞牛外部来源必须是有效且不含路径、查询或用户信息的 HTTPS Origin")
		}
		checkOrigin = origin.accepts
	}
	opts.Member = func(r *http.Request) string { return gatewayMember(machineID, r) }
	s := &server{store: store, validate: validate, options: opts}
	handler := s.routes(prefix)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.owner(r) == "" {
			writeError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "请通过飞牛账号登录应用。")
			return
		}
		if !checkOrigin(r) {
			writeError(w, http.StatusForbidden, "INVALID_ORIGIN", "请使用同源 HTTPS 应用入口。")
			return
		}
		if !gatewayPathAllowed(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == prefix && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			target := url.URL{Path: prefix + "/", RawQuery: r.URL.RawQuery}
			http.Redirect(w, r, target.String(), http.StatusPermanentRedirect)
			return
		}
		handler.ServeHTTP(w, r)
	}), nil
}

func gatewayMember(machineID string, r *http.Request) string {
	values := r.Header.Values(gatewayUIDHeader)
	if len(values) != 1 {
		return ""
	}
	uid, err := strconv.ParseUint(values[0], 10, gatewayUIDBits)
	if err != nil || uid == 0 || uid == gatewayReservedUID || strconv.FormatUint(uid, 10) != values[0] {
		return ""
	}
	// 版本前缀与 NUL 分隔固定成员映射，用户名和管理员状态不参与记录归属。
	digest := sha256.Sum256([]byte("fnos-v1\x00" + machineID + "\x00" + values[0]))
	return "fnos:" + hex.EncodeToString(digest[:])
}

func gatewayPathAllowed(requestPath, prefix string) bool {
	if requestPath != prefix && !strings.HasPrefix(requestPath, prefix+"/") {
		return false
	}
	// 在 ServeMux 的路径清理重定向前拒绝目录穿越和重复分隔符。
	return path.Clean(requestPath) == strings.TrimSuffix(requestPath, "/")
}

func validGatewayOrigin(r *http.Request) bool {
	host, ok := httpsAuthority(r.Host)
	if !ok {
		return false
	}
	values := r.Header.Values("Origin")
	if len(values) == 0 {
		return r.Method == http.MethodGet || r.Method == http.MethodHead
	}
	if len(values) != 1 || strings.ContainsAny(values[0], "?#") {
		return false
	}
	origin, err := url.Parse(values[0])
	if err != nil || origin.Scheme != "https" || origin.Path != "" || origin.User != nil || origin.Opaque != "" {
		return false
	}
	originHost, ok := httpsAuthority(origin.Host)
	return ok && originHost == host
}

func httpsAuthority(authority string) (string, bool) {
	if authority == "" || strings.ContainsAny(authority, "/?#@\\") || strings.HasSuffix(authority, ":") {
		return "", false
	}
	parsed, err := url.Parse("https://" + authority)
	if err != nil || parsed.Host != authority || parsed.Hostname() == "" || parsed.User != nil {
		return "", false
	}
	port := parsed.Port()
	if port == "" {
		port = httpsDefaultPort
	}
	value, err := strconv.ParseUint(port, 10, tcpPortBits)
	if err != nil || value == 0 {
		return "", false
	}
	return net.JoinHostPort(strings.ToLower(parsed.Hostname()), strconv.FormatUint(value, 10)), true
}
