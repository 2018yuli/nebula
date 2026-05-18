package staticcache

import (
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/net/ghttp"
)

const defaultStaticResourceCacheMaxAge = 30 * 24 * 60 * 60

// Middleware applies browser caching headers to static assets served from ServerRoot.
func Middleware(r *ghttp.Request) {
	if r != nil && r.Request != nil && isCacheableMethod(r.Request.Method) && IsStaticResourcePath(r.Request.URL.Path) {
		ApplyPublicCacheHeaders(r.Response.Header(), time.Now().UTC())
	}
	r.Middleware.Next()
}

func isCacheableMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead:
		return true
	default:
		return false
	}
}

func StaticResourceCacheMaxAge() int {
	maxAge := g.Cfg().GetInt("static.cache.maxAge", defaultStaticResourceCacheMaxAge)
	if maxAge < 0 {
		return 0
	}
	return maxAge
}

func ApplyPublicCacheHeaders(header http.Header, now time.Time) {
	if header == nil {
		return
	}

	maxAge := StaticResourceCacheMaxAge()
	header.Set("Cache-Control", fmt.Sprintf("public, max-age=%d", maxAge))
	header.Del("Pragma")
	header.Set("Expires", now.Add(time.Duration(maxAge)*time.Second).Format(http.TimeFormat))
}

func IsStaticResourcePath(requestPath string) bool {
	switch strings.ToLower(path.Ext(strings.TrimSpace(requestPath))) {
	case ".css", ".js", ".mjs", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".avif", ".bmp", ".woff", ".woff2", ".ttf", ".otf", ".eot", ".wasm":
		return true
	default:
		return false
	}
}
