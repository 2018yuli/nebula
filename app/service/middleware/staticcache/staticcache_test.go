package staticcache

import (
	"net/http"
	"testing"
	"time"
)

func TestApplyPublicCacheHeaders(t *testing.T) {
	header := make(http.Header)
	now := time.Date(2026, time.April, 26, 8, 0, 0, 0, time.UTC)

	ApplyPublicCacheHeaders(header, now)

	if got := header.Get("Cache-Control"); got != "public, max-age=2592000" {
		t.Fatalf("unexpected cache-control: %q", got)
	}
	if got := header.Get("Pragma"); got != "" {
		t.Fatalf("pragma should be cleared, got %q", got)
	}
	if got := header.Get("Expires"); got == "" || got == "0" {
		t.Fatalf("unexpected expires: %q", got)
	}
}

func TestIsStaticResourcePath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{path: "/resource/js/app.js", want: true},
		{path: "/resource/css/app.css", want: true},
		{path: "/resource/fonts/app.woff2", want: true},
		{path: "/index.html", want: false},
		{path: "/coder/open/workspace", want: false},
	}

	for _, tc := range cases {
		if got := IsStaticResourcePath(tc.path); got != tc.want {
			t.Fatalf("IsStaticResourcePath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
