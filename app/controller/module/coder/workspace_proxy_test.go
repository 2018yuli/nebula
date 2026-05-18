package coder

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
)

func TestJoinURLPath(t *testing.T) {
	cases := []struct {
		base   string
		suffix string
		want   string
	}{
		{base: "", suffix: "/", want: "/"},
		{base: "/", suffix: "/", want: "/"},
		{base: "/base", suffix: "/app", want: "/base/app"},
		{base: "/base/", suffix: "/app", want: "/base/app"},
		{base: "/base", suffix: "app", want: "/base/app"},
	}

	for _, tc := range cases {
		if got := joinURLPath(tc.base, tc.suffix); got != tc.want {
			t.Fatalf("joinURLPath(%q, %q) = %q, want %q", tc.base, tc.suffix, got, tc.want)
		}
	}
}

func TestProxyTransportIsShared(t *testing.T) {
	if got := proxyTransport(); got != workspaceSharedProxyTransport {
		t.Fatal("proxyTransport() should return the shared transport instance")
	}
}

func TestRewriteProxyLocation(t *testing.T) {
	target, err := url.Parse("http://test1.code.svc.cluster.local")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}

	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Location", "http://test1.code.svc.cluster.local/login")
	rewriteProxyLocation(resp, target, "/coder/open/test1", "")
	if got := resp.Header.Get("Location"); got != "/coder/open/test1/login" {
		t.Fatalf("unexpected rewritten location: %q", got)
	}
}

func TestRewriteProxyLocationDoesNotDoublePrefix(t *testing.T) {
	target, err := url.Parse("http://test1.code.svc.cluster.local")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}

	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Location", "/coder/open/bookstack/login")
	rewriteProxyLocation(resp, target, "/coder/open/bookstack", "bookstack")
	if got := resp.Header.Get("Location"); got != "/coder/open/bookstack/login" {
		t.Fatalf("unexpected rewritten location: %q", got)
	}
}

func TestRewriteBookstackProxyLocationRewritesAbsoluteBackendURL(t *testing.T) {
	target, err := url.Parse("http://192.0.2.11:30160")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}

	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Location", "http://192.0.2.10:30484/login")
	rewriteProxyLocation(resp, target, "/coder/open/bookstack", "bookstack")
	if got := resp.Header.Get("Location"); got != "/coder/open/bookstack/login" {
		t.Fatalf("unexpected rewritten location: %q", got)
	}
}

func TestNormalizeProxyLocationRepeatedRelativePrefix(t *testing.T) {
	got := normalizeProxyLocation("coder/open/bookstack/coder/open/bookstack/login", "/coder/open/bookstack")
	if got != "/coder/open/bookstack/login" {
		t.Fatalf("normalizeProxyLocation() = %q, want /coder/open/bookstack/login", got)
	}
}

func TestNormalizeWorkspaceUpstreamPathRepeatedPrefix(t *testing.T) {
	got := normalizeWorkspaceUpstreamPath("/coder/open/bookstack/coder/open/bookstack/coder/open/bookstack/search", "/coder/open/bookstack")
	if got != "/search" {
		t.Fatalf("normalizeWorkspaceUpstreamPath() = %q, want /search", got)
	}
}

func TestCanonicalWorkspaceUpstreamPathCodeServer(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{path: "", want: "/"},
		{path: "/index", want: "/"},
		{path: "/index.html", want: "/"},
		{path: "/static/out.js", want: "/static/out.js"},
	}

	for _, tc := range cases {
		got := canonicalWorkspaceUpstreamPath(tc.path, "code-server")
		if got != tc.want {
			t.Fatalf("canonicalWorkspaceUpstreamPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestCanonicalWorkspaceUpstreamPathNonCodeServer(t *testing.T) {
	if got := canonicalWorkspaceUpstreamPath("/index", "bookstack"); got != "/index" {
		t.Fatalf("canonicalWorkspaceUpstreamPath() for non-code-server = %q, want /index", got)
	}
}

func TestRewriteProxyCookies(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Add("Set-Cookie", "session=abc; Path=/; HttpOnly")
	resp.Header.Add("Set-Cookie", "theme=dark; HttpOnly")

	rewriteProxyCookies(resp, "/coder/open/test1", "")

	values := resp.Header.Values("Set-Cookie")
	if len(values) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(values))
	}
	if values[0] != "session=abc; Path=/coder/open/test1/; HttpOnly" {
		t.Fatalf("unexpected first cookie: %q", values[0])
	}
	if values[1] != "theme=dark; HttpOnly; Path=/coder/open/test1/" {
		t.Fatalf("unexpected second cookie: %q", values[1])
	}
}

func TestIsWebSocketRequest(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://localhost/coder/open/test1/websockify", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	if !isWebSocketRequest(req) {
		t.Fatal("expected websocket request to be detected")
	}
}

func TestApplyForwardedHeaders(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "http://portal.local/coder/open/radarr/", nil)
	rawReq.Host = "portal.local:8199"
	rawReq.RemoteAddr = "10.0.0.8:54321"
	rawReq.Header.Set("X-Forwarded-For", "1.1.1.1")

	gfReq := &ghttp.Request{Request: rawReq}
	upstreamReq, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:30235/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}
	upstreamReq.Header.Set("X-Forwarded-For", "1.1.1.1")

	applyForwardedHeaders(upstreamReq, gfReq, "/coder/open/radarr")

	if upstreamReq.Host != "127.0.0.1:30235" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local:8199" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Port"); got != "8199" {
		t.Fatalf("unexpected forwarded port: %q", got)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Prefix"); got != "/coder/open/radarr" {
		t.Fatalf("unexpected forwarded prefix: %q", got)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-For"); got != "1.1.1.1, 10.0.0.8" {
		t.Fatalf("unexpected forwarded for: %q", got)
	}
}

func TestApplyProxyRequestHeadersCodeServerDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/ce/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31493/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/ce", "/", "code-server")

	if upstreamReq.Host != "192.0.2.11:31493" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestApplyProxyRequestHeadersBookstackDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/bs/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31651/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/bs", "/", "bookstack")

	if upstreamReq.Host != "192.0.2.11:31651" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Script-Name"); got != "/coder/open/bs" {
		t.Fatalf("unexpected script name: %q", got)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestApplyProxyRequestHeadersPapermergeDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/pm/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31609/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/pm", "/", "papermerge")

	if upstreamReq.Host != "192.0.2.11:31609" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Script-Name"); got != "" {
		t.Fatalf("papermerge should not set script name, got %q", got)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestApplyProxyRequestHeadersChangedetectionDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/cd/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31433/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/cd", "/", "changedetection.io")

	if upstreamReq.Host != "192.0.2.11:31433" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestApplyProxyRequestHeadersCalibreDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/calibre/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31434/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/calibre", "/", "calibre-web")

	if upstreamReq.Host != "192.0.2.11:31434" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestApplyProxyRequestHeadersMstreamDoesNotPreserveHost(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "https://portal.local/coder/open/music/", nil)
	rawReq.Host = "portal.local"
	gfReq := &ghttp.Request{Request: rawReq}

	upstreamReq, err := http.NewRequest(http.MethodGet, "http://192.0.2.11:31435/", nil)
	if err != nil {
		t.Fatalf("new upstream request: %v", err)
	}

	applyProxyRequestHeaders(upstreamReq, gfReq, "/coder/open/music", "/", "mstream")

	if upstreamReq.Host != "192.0.2.11:31435" {
		t.Fatalf("unexpected host: %q", upstreamReq.Host)
	}
	if got := upstreamReq.Header.Get("X-Forwarded-Host"); got != "portal.local" {
		t.Fatalf("unexpected forwarded host: %q", got)
	}
}

func TestRewriteProxyHTML(t *testing.T) {
	input := []byte(`<!doctype html><link href="/Content/styles.css"><script>window.Radarr = { urlBase: '' };</script><script src="/index.js"></script><meta content="/favicon.ico">`)
	got := string(rewriteProxyHTML(input, "/coder/open/test2", "radarr"))
	checks := []string{
		`href="/coder/open/test2/Content/styles.css"`,
		`urlBase: '/coder/open/test2'`,
		`src="/coder/open/test2/index.js"`,
		`content="/coder/open/test2/favicon.ico"`,
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten html missing %q in %q", want, got)
		}
	}
}

func TestWorkspaceProxyAdaptersCoverBuiltinTemplateApps(t *testing.T) {
	for _, appType := range coderService.BuiltinTemplateAppTypes() {
		adapter := proxyAdapterFor(appType)
		if adapter.name == "" || adapter.name == "default" {
			t.Fatalf("proxyAdapterFor(%q) returned default adapter, want explicit adapter", appType)
		}
	}
}

func TestProxyAdapterForCodeServerAliases(t *testing.T) {
	for _, appType := range []string{"code-server", "coder-server", "vscode", "nebula-code-server"} {
		adapter := proxyAdapterFor(appType)
		if adapter.name != "code-server" {
			t.Fatalf("proxyAdapterFor(%q) = %q, want code-server", appType, adapter.name)
		}
	}
}

func TestProxyChangedetectionAdapterPreservesHostAndRewritesHTML(t *testing.T) {
	adapter := proxyAdapterFor("changedetection.io")
	if adapter.preserveHost {
		t.Fatal("changedetection adapter should not preserve the portal host")
	}
	if adapter.rewriteLocation == nil || adapter.rewriteHTML == nil {
		t.Fatal("changedetection adapter should rewrite location and html content")
	}
}

func TestProxyCalibreAdapterDoesNotPreserveHost(t *testing.T) {
	adapter := proxyAdapterFor("calibre-web")
	if adapter.preserveHost {
		t.Fatal("calibre adapter should not preserve the portal host")
	}
	if adapter.rewriteLocation == nil || adapter.rewriteHTML == nil {
		t.Fatal("calibre adapter should rewrite location and html content")
	}
}

func TestProxyMstreamAdapterDoesNotPreserveHost(t *testing.T) {
	adapter := proxyAdapterFor("mstream")
	if adapter.preserveHost {
		t.Fatal("mstream adapter should not preserve the portal host")
	}
	if adapter.rewriteLocation == nil || adapter.rewriteHTML == nil {
		t.Fatal("mstream adapter should rewrite location and html content")
	}
}

func TestProxyCodeServerAdapterSkipsJavaScriptRewrite(t *testing.T) {
	adapter := proxyAdapterFor("code-server")
	if !adapter.skipJavaScriptBody {
		t.Fatal("code-server adapter should skip javascript body rewriting")
	}
}

func TestRewriteProxyHTMLDoesNotDoublePrefix(t *testing.T) {
	input := []byte(`<!doctype html><link href="/coder/open/test3/dist/styles.css"><script src="/coder/open/test3/dist/app.js"></script><img src="/coder/open/test3/logo.png"><form action="/coder/open/test3/login"></form>`)
	got := string(rewriteProxyHTML(input, "/coder/open/test3", "bookstack"))
	checks := []string{
		`href="/coder/open/test3/dist/styles.css"`,
		`src="/coder/open/test3/dist/app.js"`,
		`src="/coder/open/test3/logo.png"`,
		`action="/coder/open/test3/login"`,
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten html missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, `/coder/open/test3/coder/open/test3/`) {
		t.Fatalf("html was double-prefixed: %q", got)
	}
}

func TestRewriteProxyHTMLBookstackRelativePrefixToAbsolute(t *testing.T) {
	input := []byte(`<!doctype html><meta name="base-url" content="coder/open/bookstack"><link rel="manifest" href="coder/open/bookstack/manifest.json"><img src="coder/open/bookstack/logo.png"><form action="coder/open/bookstack/login"></form>`)
	got := string(rewriteProxyHTML(input, "/coder/open/bookstack", "bookstack"))
	checks := []string{
		`content="/coder/open/bookstack"`,
		`href="/coder/open/bookstack/manifest.json"`,
		`src="/coder/open/bookstack/logo.png"`,
		`action="/coder/open/bookstack/login"`,
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten bookstack html missing %q in %q", want, got)
		}
	}
}

func TestRewriteProxyHTMLBookstackAbsoluteBackendURLToProxy(t *testing.T) {
	input := []byte(`<!doctype html><a href="http://192.0.2.10:30484/login">login</a><form action="http://192.0.2.10:30484/search"></form>`)
	got := string(rewriteProxyHTML(input, "/coder/open/bookstack", "bookstack"))
	checks := []string{
		`href="/coder/open/bookstack/login"`,
		`action="/coder/open/bookstack/search"`,
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten bookstack html missing %q in %q", want, got)
		}
	}
}

func TestRewriteProxyBodyHTML(t *testing.T) {
	resp := &http.Response{
		Header: make(http.Header),
		Body:   io.NopCloser(strings.NewReader(`<!doctype html><script>window.Radarr = { urlBase: '' };</script><script src="/index.js"></script>`)),
	}
	resp.Header.Set("Content-Type", "text/html; charset=utf-8")

	if err := rewriteProxyBody(resp, "/coder/open/test2", "radarr"); err != nil {
		t.Fatalf("rewriteProxyBody: %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, `urlBase: '/coder/open/test2'`) {
		t.Fatalf("missing rewritten urlBase in %q", text)
	}
	if !strings.Contains(text, `src="/coder/open/test2/index.js"`) {
		t.Fatalf("missing rewritten src in %q", text)
	}
	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Fatalf("content-length should be removed after rewrite, got %q", got)
	}
	if resp.ContentLength != -1 {
		t.Fatalf("content length = %d, want -1 for chunked rewrite", resp.ContentLength)
	}
}

func TestRewriteProxyBodyHTMLGzip(t *testing.T) {
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err := zw.Write([]byte(`<!doctype html><script>window.Radarr = { urlBase: '' };</script><script src="/index.js"></script>`)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}

	resp := &http.Response{
		Header: make(http.Header),
		Body:   io.NopCloser(bytes.NewReader(compressed.Bytes())),
	}
	resp.Header.Set("Content-Type", "text/html; charset=utf-8")
	resp.Header.Set("Content-Encoding", "gzip")

	if err := rewriteProxyBody(resp, "/coder/open/test2", "radarr"); err != nil {
		t.Fatalf("rewriteProxyBody gzip: %v", err)
	}

	if got := resp.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("expected content-encoding removed, got %q", got)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, `urlBase: '/coder/open/test2'`) {
		t.Fatalf("missing rewritten urlBase in %q", text)
	}
	if !strings.Contains(text, `src="/coder/open/test2/index.js"`) {
		t.Fatalf("missing rewritten src in %q", text)
	}
	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Fatalf("content-length should be removed after gzip rewrite, got %q", got)
	}
	if resp.ContentLength != -1 {
		t.Fatalf("content length = %d, want -1 for chunked rewrite", resp.ContentLength)
	}
}

func TestRewriteProxyBodyHeadResponseSkipsBodyRewrite(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ignored")),
		Request:    httptest.NewRequest(http.MethodHead, "http://workspace.local/static/out.js", nil),
	}
	resp.Header.Set("Content-Type", "application/javascript")
	resp.Header.Set("Content-Length", "7")
	resp.Header.Set("Content-Encoding", "gzip")

	if err := rewriteProxyBody(resp, "/coder/open/test2", "code-server"); err != nil {
		t.Fatalf("rewriteProxyBody head: %v", err)
	}

	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Fatalf("content-length should be removed for HEAD, got %q", got)
	}
	if got := resp.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("content-encoding should be removed for HEAD, got %q", got)
	}
	if resp.ContentLength != 0 {
		t.Fatalf("content length = %d, want 0", resp.ContentLength)
	}
}

func TestRewriteProxyBodyNotModifiedSkipsBodyRewrite(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusNotModified,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ignored")),
		Request:    httptest.NewRequest(http.MethodGet, "http://workspace.local/static/out.js", nil),
	}
	resp.Header.Set("Content-Type", "application/javascript")
	resp.Header.Set("Content-Length", "7")

	if err := rewriteProxyBody(resp, "/coder/open/test2", "code-server"); err != nil {
		t.Fatalf("rewriteProxyBody 304: %v", err)
	}

	if got := resp.Header.Get("Content-Length"); got != "" {
		t.Fatalf("content-length should be removed for 304, got %q", got)
	}
	if resp.ContentLength != 0 {
		t.Fatalf("content length = %d, want 0", resp.ContentLength)
	}
}

func TestRewriteProxyBodyJavaScriptUnchanged(t *testing.T) {
	input := `a.p="/";b="/527-124e0afdd3dadbb9f546.js";`
	resp := &http.Response{
		Header: make(http.Header),
		Body:   io.NopCloser(strings.NewReader(input)),
	}
	resp.Header.Set("Content-Type", "application/javascript; charset=utf-8")

	if err := rewriteProxyBody(resp, "/coder/open/radarr2", "radarr"); err != nil {
		t.Fatalf("rewriteProxyBody js: %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if got := string(body); got != input {
		t.Fatalf("javascript body should remain unchanged, got %q want %q", got, input)
	}
}

func TestRewriteProxyBodyJavaScriptWebpackPublicPath(t *testing.T) {
	input := `var a={};function b(){}b.p="/";b.u=function(e){return e+".js"};var c="ChunkLoadError";`
	resp := &http.Response{
		Header: make(http.Header),
		Body:   io.NopCloser(strings.NewReader(input)),
	}
	resp.Header.Set("Content-Type", "application/javascript; charset=utf-8")

	if err := rewriteProxyBody(resp, "/coder/open/radarr2", "radarr"); err != nil {
		t.Fatalf("rewriteProxyBody js runtime: %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, `b.p="/coder/open/radarr2/"`) {
		t.Fatalf("missing rewritten public path in %q", text)
	}
	if strings.Contains(text, `b.p="/"`) {
		t.Fatalf("unexpected original public path in %q", text)
	}
}

func TestRewriteProxyBodyJavaScriptCodeServerUnchanged(t *testing.T) {
	input := `var a={};function b(){}b.p="/";b.u=function(e){return e+".js"};var c="ChunkLoadError";`
	resp := &http.Response{
		Header: make(http.Header),
		Body:   io.NopCloser(strings.NewReader(input)),
	}
	resp.Header.Set("Content-Type", "application/javascript; charset=utf-8")

	if err := rewriteProxyBody(resp, "/coder/open/code1", "code-server"); err != nil {
		t.Fatalf("rewriteProxyBody code-server js: %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if got := string(body); got != input {
		t.Fatalf("code-server javascript body should remain unchanged, got %q want %q", got, input)
	}
}

func TestRewriteProxyBodyInitializeJSON(t *testing.T) {
	input := `{"apiRoot":"/api/v3","urlBase":"","instanceName":"Radarr"}`
	req, err := http.NewRequest(http.MethodGet, "http://upstream/initialize.json", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp := &http.Response{
		Header:  make(http.Header),
		Body:    io.NopCloser(strings.NewReader(input)),
		Request: req,
	}
	resp.Header.Set("Content-Type", "application/json")

	if err := rewriteProxyBody(resp, "/coder/open/radarr2", "radarr"); err != nil {
		t.Fatalf("rewriteProxyBody initialize json: %v", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, `"urlBase":"/coder/open/radarr2"`) {
		t.Fatalf("missing rewritten urlBase in %q", text)
	}
	if !strings.Contains(text, `"apiRoot":"/coder/open/radarr2/api/v3"`) {
		t.Fatalf("missing rewritten apiRoot in %q", text)
	}
}

func TestApplyWorkspaceProxyCachePolicy(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Set("Cache-Control", "max-age=31536000, public")
	resp.Header.Set("Pragma", "cache")
	resp.Header.Set("Expires", "Fri, 17 Apr 2026 00:00:00 GMT")
	resp.Header.Set("ETag", "abc")
	resp.Header.Set("Last-Modified", "Thu, 16 Apr 2026 00:00:00 GMT")

	applyWorkspaceProxyCachePolicy(resp)

	if got := resp.Header.Get("Cache-Control"); got != "no-store, no-cache, must-revalidate, max-age=0" {
		t.Fatalf("unexpected cache-control: %q", got)
	}
	if got := resp.Header.Get("Pragma"); got != "no-cache" {
		t.Fatalf("unexpected pragma: %q", got)
	}
	if got := resp.Header.Get("Expires"); got != "0" {
		t.Fatalf("unexpected expires: %q", got)
	}
	if got := resp.Header.Get("ETag"); got != "" {
		t.Fatalf("etag should be removed, got %q", got)
	}
	if got := resp.Header.Get("Last-Modified"); got != "" {
		t.Fatalf("last-modified should be removed, got %q", got)
	}
}

func TestApplyWorkspaceProxyCachePolicyStaticResource(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://workspace.local/static/out.js", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp := &http.Response{
		Header:  make(http.Header),
		Request: req,
	}
	resp.Header.Set("Content-Type", "application/javascript")
	resp.Header.Set("Pragma", "no-cache")
	resp.Header.Set("ETag", "abc")

	applyWorkspaceProxyCachePolicy(resp)

	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=2592000" {
		t.Fatalf("unexpected cache-control: %q", got)
	}
	if got := resp.Header.Get("Pragma"); got != "" {
		t.Fatalf("pragma should be cleared for static resources, got %q", got)
	}
	if got := resp.Header.Get("Expires"); got == "" || got == "0" {
		t.Fatalf("unexpected expires: %q", got)
	}
	if got := resp.Header.Get("ETag"); got != "abc" {
		t.Fatalf("etag should be preserved for static resources, got %q", got)
	}
}

func TestRewriteProxyCookiesBookstackPath(t *testing.T) {
	resp := &http.Response{Header: make(http.Header)}
	resp.Header.Add("Set-Cookie", "bookstack_session=abc; Path=/bookstack/; HttpOnly")

	rewriteProxyCookies(resp, "/coder/open/bookstack", "bookstack")

	values := resp.Header.Values("Set-Cookie")
	if len(values) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(values))
	}
	if values[0] != "bookstack_session=abc; Path=/coder/open/bookstack/; HttpOnly" {
		t.Fatalf("unexpected cookie: %q", values[0])
	}
}

func TestWorkspaceNameFromReferer(t *testing.T) {
	name, ok := workspaceNameFromReferer("http://localhost:8199/coder/open/radarr2/")
	if !ok || name != "radarr2" {
		t.Fatalf("workspaceNameFromReferer root = (%q, %v), want (radarr2, true)", name, ok)
	}
	name, ok = workspaceNameFromReferer("http://localhost:8199/coder/open/radarr2/calendar")
	if !ok || name != "radarr2" {
		t.Fatalf("workspaceNameFromReferer path = (%q, %v), want (radarr2, true)", name, ok)
	}
	if _, ok := workspaceNameFromReferer("http://localhost:8199/login"); ok {
		t.Fatal("expected non-workspace referer to be rejected")
	}
}

func TestWorkspaceNameFromProxyPath(t *testing.T) {
	name, ok := workspaceNameFromProxyPath("/coder/open/pm/")
	if !ok || name != "pm" {
		t.Fatalf("workspaceNameFromProxyPath root = (%q, %v), want (pm, true)", name, ok)
	}
	name, ok = workspaceNameFromProxyPath("/coder/open/pm/accounts/login/")
	if !ok || name != "pm" {
		t.Fatalf("workspaceNameFromProxyPath nested = (%q, %v), want (pm, true)", name, ok)
	}
	if _, ok := workspaceNameFromProxyPath("/login"); ok {
		t.Fatal("expected non-workspace path to be rejected")
	}
}

func TestWorkspaceRequestPathUsesRequestURI(t *testing.T) {
	rawReq := httptest.NewRequest(http.MethodGet, "http://portal.local/coder/open/pm/accounts/login/?next=/", nil)
	rawReq.RequestURI = "/coder/open/pm/accounts/login/?next=/"
	gfReq := &ghttp.Request{Request: rawReq}

	if got := workspaceRequestPath(gfReq); got != "/coder/open/pm/accounts/login/" {
		t.Fatalf("workspaceRequestPath() = %q, want /coder/open/pm/accounts/login/", got)
	}
}

func TestShouldProxyWorkspaceFallback(t *testing.T) {
	cases := map[string]bool{
		"/527-124e0afdd3dadbb9f546.js":  true,
		"/640-2de4d02a466c7e2f3b22.css": true,
		"/Content/styles.css":           true,
		"/api/v3/system/status":         true,
		"/api/v1/index":                 false,
		"/coder/open/radarr2/":          false,
		"/login":                        false,
		"/":                             false,
	}
	for input, want := range cases {
		if got := shouldProxyWorkspaceFallback(input); got != want {
			t.Fatalf("shouldProxyWorkspaceFallback(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestShouldRedirectWorkspaceLogin(t *testing.T) {
	cases := []struct {
		name        string
		requestPath string
		accept      string
		want        bool
	}{
		{name: "workspace root", requestPath: "/coder/open/radarr/", accept: "text/html", want: true},
		{name: "workspace page without extension", requestPath: "/coder/open/bookstack/login", accept: "text/html,application/xhtml+xml", want: true},
		{name: "workspace api", requestPath: "/api/v3/system/status", accept: "*/*", want: false},
		{name: "workspace script", requestPath: "/527-124e0afdd3dadbb9f546.js", accept: "*/*", want: false},
		{name: "json accept", requestPath: "/coder/open/radarr/", accept: "application/json", want: false},
	}

	for _, tc := range cases {
		if got := shouldRedirectWorkspaceLogin(tc.requestPath, tc.accept); got != tc.want {
			t.Fatalf("%s: shouldRedirectWorkspaceLogin(%q, %q) = %v, want %v", tc.name, tc.requestPath, tc.accept, got, tc.want)
		}
	}
}
