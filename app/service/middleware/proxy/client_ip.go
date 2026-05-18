package proxy

import (
	"net"
	"strings"

	"github.com/gogf/gf/net/ghttp"
)

func ForwardedClientIP(r *ghttp.Request) {
	if ip := forwardedClientIP(r); ip != "" {
		r.Header.Set("X-Real-IP", ip)
		if strings.TrimSpace(r.Header.Get("X-Forwarded-For")) == "" {
			r.Header.Set("X-Forwarded-For", ip)
		}
		r.Request.RemoteAddr = net.JoinHostPort(ip, "0")
	}
	r.Middleware.Next()
}

func forwardedClientIP(r *ghttp.Request) string {
	if r == nil {
		return ""
	}
	for _, raw := range []string{
		r.Header.Get("X-Real-IP"),
		r.Header.Get("X-Real-Ip"),
		r.Header.Get("X-Forwarded-For"),
	} {
		if ip := normalizeForwardedIP(raw); ip != "" {
			return ip
		}
	}
	return ""
}

func normalizeForwardedIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, ",") {
		raw = strings.TrimSpace(strings.Split(raw, ",")[0])
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		raw = host
	}
	raw = strings.Trim(raw, "[]")
	if net.ParseIP(raw) == nil {
		return ""
	}
	return raw
}
