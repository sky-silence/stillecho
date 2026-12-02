package httpapi

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxHostnameLength = 253
	maxDNSLabelLength = 63
)

var hostnameLabelPattern = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?$`)

type externalOrigin struct {
	host string
	port string
}

func parseExternalOrigin(value string) (externalOrigin, bool) {
	if !strings.HasPrefix(value, "https://") || strings.ContainsAny(value, "?#") {
		return externalOrigin{}, false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Path != "" || parsed.User != nil || parsed.Opaque != "" {
		return externalOrigin{}, false
	}
	origin, ok := parseExternalAuthority(parsed.Host)
	if origin.port == "" {
		origin.port = httpsDefaultPort
	}
	return origin, ok
}

func (origin externalOrigin) accepts(request *http.Request) bool {
	upstream, ok := parseExternalAuthority(request.Host)
	if !ok || upstream.host != origin.host || (upstream.port != "" && upstream.port != origin.port) {
		return false
	}
	values := request.Header.Values("Origin")
	if len(values) == 0 {
		return request.Method == http.MethodGet || request.Method == http.MethodHead
	}
	if len(values) != 1 {
		return false
	}
	// 外部来源来自启动配置，只有上游 Host 可以省略转发时丢失的端口。
	actual, ok := parseExternalOrigin(values[0])
	return ok && actual == origin
}

func parseExternalAuthority(value string) (externalOrigin, bool) {
	if value == "" || strings.ContainsAny(value, "/?#@\\%") || strings.HasSuffix(value, ":") {
		return externalOrigin{}, false
	}
	parsed, err := url.Parse("https://" + value)
	if err != nil || parsed.Host != value || parsed.User != nil {
		return externalOrigin{}, false
	}
	host := strings.ToLower(parsed.Hostname())
	if strings.HasPrefix(value, "[") {
		address, err := netip.ParseAddr(host)
		if err != nil || !address.Is6() || address.Zone() != "" {
			return externalOrigin{}, false
		}
		host = address.String()
	} else if !validExternalHostname(host) {
		return externalOrigin{}, false
	}
	port := parsed.Port()
	if port != "" {
		number, err := strconv.ParseUint(port, 10, tcpPortBits)
		if err != nil || number == 0 {
			return externalOrigin{}, false
		}
		port = strconv.FormatUint(number, 10)
	}
	return externalOrigin{host: host, port: port}, true
}

func validExternalHostname(host string) bool {
	if len(host) == 0 || len(host) > maxHostnameLength {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(label) > maxDNSLabelLength || !hostnameLabelPattern.MatchString(label) {
			return false
		}
	}
	return true
}
