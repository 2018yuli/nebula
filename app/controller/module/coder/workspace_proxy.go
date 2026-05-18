package coder

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/util/gconv"
	staticCacheMiddleware "nebula/app/service/middleware/staticcache"
	coderService "nebula/app/service/module/coder"
	userService "nebula/app/service/system/user"

	"github.com/gogf/gf/net/ghttp"
)

var webpackPublicPathPatterns = []*regexp.Regexp{
	regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*)\.p="/"`),
	regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*)\.p='/'`),
	regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*)\.p=""`),
	regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*)\.p=''`),
}

var htmlRootAttrPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(href|src|content|action)="([^"]*)"`),
	regexp.MustCompile(`(?i)(href|src|content|action)='([^']*)'`),
}

type workspaceProxyAdapter struct {
	name                string
	preserveHost        bool
	skipJavaScriptBody  bool
	applyRequestHeaders func(req *http.Request, r *ghttp.Request, proxyPrefix string, upstreamPath string)
	rewriteLocation     func(location string, target *url.URL, proxyPrefix string) string
	rewriteHTML         func(body string, proxyPrefix string) string
	normalizeCookiePath func(pathValue string, proxyPrefix string, workspaceName string) string
}

var workspaceProxyAdapters = map[string]workspaceProxyAdapter{
	"code-server":        proxyCodeServerAdapter(),
	"webtop":             proxyWebtopAdapter(),
	"joplin":             proxyJoplinAdapter(),
	"libreoffice":        proxyLibreOfficeAdapter(),
	"weixin":             proxyWeixinAdapter(),
	"papermerge":         proxyPapermergeAdapter(),
	"radarr":             proxyRadarrAdapter(),
	"changedetection.io": proxyChangedetectionAdapter(),
	"calibre-web":        proxyCalibreAdapter(),
	"mstream":            proxyMstreamAdapter(),
	"ubooquity":          proxyUbooquityAdapter(),
	"nextcloud":          proxyNextcloudAdapter(),
	"bookstack":          proxyBookstackAdapter(),
	"grav":               proxyGravAdapter(),
	"pairdrop":           proxyPairdropAdapter(),
	"piper":              proxyPiperAdapter(),
	"faster-whisper":     proxyFasterWhisperAdapter(),
}

var workspaceSharedProxyTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	DisableCompression:    true,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          100,
	MaxIdleConnsPerHost:   32,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
	TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true,
	},
}

// WorkspaceProxy is a self-contained reverse proxy mounted in the main project.
// It remains valid independently from any sample or reference code elsewhere in the repository.
func WorkspaceProxy(r *ghttp.Request) {
	name := strings.TrimSpace(r.GetRouterString("name"))
	if name == "" {
		r.Response.WriteStatus(http.StatusBadRequest, "workspace name is required")
		return
	}
	if !ensureWorkspaceProxyAuthorized(r) {
		return
	}
	if !ensureWorkspaceProxyAllowed(r, name) {
		return
	}

	target, err := coderService.WorkspaceServiceTarget(name)
	if err != nil {
		r.Response.WriteStatus(http.StatusNotFound, err.Error())
		return
	}

	requestPath := workspaceRequestPath(r)
	serveWorkspaceReverseProxyPath(r, name, workspaceAppType(name), target, upstreamPathForPrefix(requestPath, "/coder/open/"+name))
}

func WorkspaceProxyDynamicFallback(r *ghttp.Request) {
	if tryWorkspaceProxyDirect(r) {
		r.ExitAll()
		return
	}
	if tryWorkspaceProxyFallback(r) {
		r.ExitAll()
		return
	}
	r.Middleware.Next()
}

func WorkspaceProxyDynamicFallback404(r *ghttp.Request) {
	if tryWorkspaceProxyDirect(r) {
		r.ExitAll()
		return
	}
	if tryWorkspaceProxyFallback(r) {
		r.ExitAll()
	}
}

func forwardedProto(r *ghttp.Request) string {
	if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		return proto
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func forwardedPort(r *ghttp.Request) string {
	if port := strings.TrimSpace(r.Header.Get("X-Forwarded-Port")); port != "" {
		return port
	}
	if _, port, err := net.SplitHostPort(strings.TrimSpace(r.Host)); err == nil && port != "" {
		return port
	}
	if forwardedProto(r) == "https" {
		return "443"
	}
	return "80"
}

func appendForwardedFor(existing, remoteAddr string) string {
	ip := strings.TrimSpace(remoteAddr)
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		ip = host
	}
	if ip == "" {
		return strings.TrimSpace(existing)
	}
	if strings.TrimSpace(existing) == "" {
		return ip
	}
	return strings.TrimSpace(existing) + ", " + ip
}

func applyForwardedHeaders(req *http.Request, r *ghttp.Request, proxyPrefix string) {
	if strings.TrimSpace(req.URL.Host) != "" {
		req.Host = req.URL.Host
	}
	req.Header.Set("X-Forwarded-Host", r.Host)
	req.Header.Set("X-Forwarded-Proto", forwardedProto(r))
	req.Header.Set("X-Forwarded-Port", forwardedPort(r))
	req.Header.Set("X-Forwarded-Server", r.Host)
	req.Header.Set("X-Forwarded-Prefix", proxyPrefix)
	req.Header.Set("X-Forwarded-Uri", r.Request.URL.RequestURI())
	req.Header.Set("X-Original-URI", r.Request.URL.RequestURI())
	req.Header.Set("X-Forwarded-For", appendForwardedFor(req.Header.Get("X-Forwarded-For"), r.Request.RemoteAddr))
}

func applyProxyRequestHeaders(req *http.Request, r *ghttp.Request, proxyPrefix string, upstreamPath string, appType string) {
	applyForwardedHeaders(req, r, proxyPrefix)
	if adapter := proxyAdapterFor(appType); adapter.preserveHost {
		req.Host = r.Host
	}
	if adapter := proxyAdapterFor(appType); adapter.applyRequestHeaders != nil {
		adapter.applyRequestHeaders(req, r, proxyPrefix, upstreamPath)
	}
}

func serveWorkspaceReverseProxy(r *ghttp.Request, name string, appType string, target *url.URL) {
	requestPath := workspaceRequestPath(r)
	serveWorkspaceReverseProxyPath(r, name, appType, target, upstreamPathForPrefix(requestPath, "/coder/open/"+name))
}

func serveWorkspaceReverseProxyPath(r *ghttp.Request, name string, appType string, target *url.URL, upstreamPath string) {
	proxyPrefix := "/coder/open/" + name
	if upstreamPath == "" {
		upstreamPath = "/"
	}
	if !strings.HasPrefix(upstreamPath, "/") {
		upstreamPath = "/" + upstreamPath
	}
	if strings.EqualFold(path.Clean(upstreamPath), ".") {
		upstreamPath = "/"
	}
	upstreamPath = canonicalWorkspaceUpstreamPath(upstreamPath, appType)
	upstreamPath = normalizeWorkspaceUpstreamPath(upstreamPath, proxyPrefix)
	if upstreamPath == "" {
		upstreamPath = "/"
	}
	if isWebSocketRequest(r.Request) {
		if err := proxyWorkspaceWebSocket(r, target, proxyPrefix, upstreamPath, appType); err != nil {
			coderService.InvalidateWorkspaceServiceTarget(name)
			http.Error(r.Response.Writer.RawWriter(), "workspace websocket proxy error: "+err.Error(), http.StatusBadGateway)
		}
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = proxyTransport()
	proxy.FlushInterval = -1
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.URL.Path = joinURLPath(target.Path, upstreamPath)
		req.URL.RawPath = ""
		applyProxyRequestHeaders(req, r, proxyPrefix, upstreamPath, appType)
		req.Header.Del("Accept-Encoding")
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		rewriteProxyLocation(resp, target, proxyPrefix, appType)
		rewriteProxyCookies(resp, proxyPrefix, appType)
		applyWorkspaceProxyCachePolicy(resp)
		if err := rewriteProxyBody(resp, proxyPrefix, appType); err != nil {
			return err
		}
		return nil
	}
	proxy.ErrorHandler = func(writer http.ResponseWriter, req *http.Request, proxyErr error) {
		coderService.InvalidateWorkspaceServiceTarget(name)
		http.Error(writer, "workspace upstream error: "+proxyErr.Error(), http.StatusBadGateway)
	}
	proxy.ServeHTTP(r.Response.Writer, r.Request)
}

func canonicalWorkspaceUpstreamPath(upstreamPath, appType string) string {
	switch strings.ToLower(strings.TrimSpace(appType)) {
	case "code-server", "coder-server", "vscode", "nebula-code-server":
	default:
		return upstreamPath
	}
	upstreamPath = strings.TrimSpace(upstreamPath)
	switch upstreamPath {
	case "", "/index", "/index.html":
		return "/"
	default:
		return upstreamPath
	}
}

func upstreamPathForPrefix(requestPath, proxyPrefix string) string {
	upstreamPath := strings.TrimPrefix(requestPath, proxyPrefix)
	if upstreamPath == "" {
		return "/"
	}
	return upstreamPath
}

func normalizeWorkspaceUpstreamPath(upstreamPath, proxyPrefix string) string {
	for strings.HasPrefix(upstreamPath, "/coder/open/") {
		next := upstreamPathForPrefix(upstreamPath, proxyPrefix)
		if next == upstreamPath {
			break
		}
		upstreamPath = next
	}
	if upstreamPath == "" {
		return "/"
	}
	return upstreamPath
}

func proxyTransport() *http.Transport {
	return workspaceSharedProxyTransport
}

func proxyWorkspaceWebSocket(r *ghttp.Request, target *url.URL, proxyPrefix, upstreamPath string, appType string) error {
	upstreamConn, err := dialProxyTarget(target)
	if err != nil {
		return err
	}
	clientConn, clientBuf, err := r.Response.Writer.Hijack()
	if err != nil {
		_ = upstreamConn.Close()
		return err
	}

	req := r.Request.Clone(r.Request.Context())
	req.URL.Scheme = target.Scheme
	req.URL.Host = target.Host
	req.URL.Path = joinURLPath(target.Path, upstreamPath)
	req.URL.RawPath = ""
	req.RequestURI = req.URL.RequestURI()
	req.Header = req.Header.Clone()
	applyProxyRequestHeaders(req, r, proxyPrefix, upstreamPath, appType)

	if err := req.Write(upstreamConn); err != nil {
		_ = upstreamConn.Close()
		_ = clientConn.Close()
		return nil
	}

	errCh := make(chan error, 2)
	go proxyCopy(errCh, upstreamConn, clientBuf)
	go proxyCopy(errCh, clientConn, upstreamConn)

	<-errCh
	_ = upstreamConn.Close()
	_ = clientConn.Close()
	return nil
}

func dialProxyTarget(target *url.URL) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	switch strings.ToLower(target.Scheme) {
	case "https", "wss":
		return tls.DialWithDialer(dialer, "tcp", target.Host, &tls.Config{ServerName: target.Hostname(), InsecureSkipVerify: true})
	default:
		return dialer.Dial("tcp", target.Host)
	}
}

func proxyCopy(errCh chan<- error, dst io.WriteCloser, src io.Reader) {
	_, err := io.Copy(dst, src)
	errCh <- err
}

func isWebSocketRequest(req *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(req.Header.Get("Upgrade")), "websocket") &&
		strings.Contains(strings.ToLower(req.Header.Get("Connection")), "upgrade")
}

func joinURLPath(base, suffix string) string {
	bHas := strings.HasSuffix(base, "/")
	sHas := strings.HasPrefix(suffix, "/")
	switch {
	case bHas && sHas:
		return base + strings.TrimPrefix(suffix, "/")
	case !bHas && !sHas:
		return base + "/" + suffix
	default:
		return base + suffix
	}
}

func proxyAdapterFor(appType string) workspaceProxyAdapter {
	appType = normalizeWorkspaceProxyAppType(appType)
	if adapter, ok := workspaceProxyAdapters[appType]; ok {
		return adapter
	}
	return workspaceProxyAdapter{name: "default"}
}

func normalizeWorkspaceProxyAppType(appType string) string {
	appType = strings.ToLower(strings.TrimSpace(appType))
	switch appType {
	case "vscode", "coder-server", "nebula-code-server":
		return "code-server"
	default:
		return appType
	}
}

func proxyCodeServerAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:               "code-server",
		skipJavaScriptBody: true,
		rewriteLocation:    rewriteAppProxyLocation,
		rewriteHTML:        rewriteAbsoluteProxyHTML,
	}
}

func proxyWebtopAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("webtop")
}

func proxyJoplinAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("joplin")
}

func proxyLibreOfficeAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("libreoffice")
}

func proxyWeixinAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("weixin")
}

func proxyPapermergeAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:            "papermerge",
		rewriteLocation: rewriteAppProxyLocation,
		rewriteHTML:     rewriteAbsoluteProxyHTML,
	}
}

func proxyRadarrAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("radarr")
}

func proxyChangedetectionAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:            "changedetection.io",
		rewriteLocation: rewriteAppProxyLocation,
		rewriteHTML:     rewriteAbsoluteProxyHTML,
	}
}

func proxyCalibreAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:            "calibre-web",
		rewriteLocation: rewriteAppProxyLocation,
		rewriteHTML:     rewriteAbsoluteProxyHTML,
	}
}

func proxyMstreamAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:            "mstream",
		rewriteLocation: rewriteAppProxyLocation,
		rewriteHTML:     rewriteAbsoluteProxyHTML,
	}
}

func proxyUbooquityAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("ubooquity")
}

func proxyNextcloudAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("nextcloud")
}

func proxyBookstackAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:                "bookstack",
		applyRequestHeaders: applyScriptNameHeaders,
		rewriteLocation:     rewriteBookstackProxyLocation,
		rewriteHTML:         rewriteBookstackProxyHTML,
		normalizeCookiePath: func(pathValue string, proxyPrefix string, workspaceName string) string {
			if pathValue == "/"+workspaceName || pathValue == "/"+workspaceName+"/" {
				return proxyPrefix + "/"
			}
			return proxyPrefix + "/"
		},
	}
}

func proxyGravAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("grav")
}

func proxyPairdropAdapter() workspaceProxyAdapter {
	return proxyBrowserAdapter("pairdrop")
}

func proxyPiperAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{name: "piper"}
}

func proxyFasterWhisperAdapter() workspaceProxyAdapter {
	return workspaceProxyAdapter{name: "faster-whisper"}
}

func proxyBrowserAdapter(name string) workspaceProxyAdapter {
	return workspaceProxyAdapter{
		name:            name,
		preserveHost:    true,
		rewriteLocation: rewriteAppProxyLocation,
		rewriteHTML:     rewriteAbsoluteProxyHTML,
	}
}

func applyScriptNameHeaders(req *http.Request, _ *ghttp.Request, proxyPrefix string, _ string) {
	req.Header.Set("X-Script-Name", proxyPrefix)
	req.Header.Set("X-Forwarded-Script-Name", proxyPrefix)
}

func rewriteProxyLocation(resp *http.Response, target *url.URL, proxyPrefix string, appType string) {
	location := strings.TrimSpace(resp.Header.Get("Location"))
	if location == "" {
		return
	}
	if adapter := proxyAdapterFor(appType); adapter.rewriteLocation != nil {
		location = adapter.rewriteLocation(location, target, proxyPrefix)
		if location != "" {
			resp.Header.Set("Location", location)
		}
		return
	}
	parsed, err := url.Parse(location)
	if err != nil {
		return
	}
	if parsed.IsAbs() {
		if !strings.EqualFold(parsed.Host, target.Host) {
			return
		}
		location = parsed.RequestURI()
	}
	location = normalizeProxyLocation(location, proxyPrefix)
	if location != "" {
		resp.Header.Set("Location", location)
	}
}

func normalizeProxyLocation(location, proxyPrefix string) string {
	location = strings.TrimSpace(location)
	if location == "" {
		return ""
	}
	trimmedPrefix := strings.TrimPrefix(proxyPrefix, "/")
	for strings.HasPrefix(location, trimmedPrefix+"/"+trimmedPrefix+"/") {
		location = trimmedPrefix + "/" + strings.TrimPrefix(location, trimmedPrefix+"/"+trimmedPrefix+"/")
	}
	for strings.HasPrefix(location, proxyPrefix+proxyPrefix+"/") {
		location = proxyPrefix + "/" + strings.TrimPrefix(location, proxyPrefix+proxyPrefix+"/")
	}
	if strings.HasPrefix(location, trimmedPrefix+"/") {
		return "/" + location
	}
	if strings.HasPrefix(location, "/") {
		if location == proxyPrefix || strings.HasPrefix(location, proxyPrefix+"/") {
			return location
		}
		return proxyPrefix + location
	}
	return location
}

func rewriteProxyCookies(resp *http.Response, proxyPrefix string, appType string) {
	cookies := resp.Header.Values("Set-Cookie")
	if len(cookies) == 0 {
		return
	}
	resp.Header.Del("Set-Cookie")
	workspaceName := path.Base(strings.TrimSuffix(proxyPrefix, "/"))
	for _, cookie := range cookies {
		updated := cookie
		lower := strings.ToLower(updated)
		idx := strings.Index(lower, "path=")
		if idx >= 0 {
			end := strings.Index(updated[idx:], ";")
			if end >= 0 {
				end = idx + end
			} else {
				end = len(updated)
			}
			pathValue := strings.TrimSpace(updated[idx+5 : end])
			rewrittenPath := normalizeCookiePath(pathValue, proxyPrefix, workspaceName, appType)
			updated = updated[:idx] + "Path=" + rewrittenPath + updated[end:]
		} else {
			updated += "; Path=" + proxyPrefix + "/"
		}
		resp.Header.Add("Set-Cookie", updated)
	}
}

func rewriteProxyBody(resp *http.Response, proxyPrefix string, appType string) error {
	if !responseCanHaveBody(resp) {
		if resp != nil {
			resp.Header.Del("Content-Encoding")
			resp.Header.Del("Content-Length")
			resp.ContentLength = 0
		}
		return nil
	}
	contentType := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	adapter := proxyAdapterFor(appType)
	bodyReader := resp.Body
	if strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip") {
		gzipReader, err := gzip.NewReader(resp.Body)
		if err != nil {
			return err
		}
		defer gzipReader.Close()
		bodyReader = gzipReader
		resp.Header.Del("Content-Encoding")
	}

	body, err := io.ReadAll(bodyReader)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	updated := body
	switch {
	case strings.Contains(contentType, "text/html"):
		updated = rewriteProxyHTML(body, proxyPrefix, appType)
	case isInitializeJSONResponse(resp, contentType):
		updated = rewriteProxyInitializeJSON(body, proxyPrefix)
	case isJavaScriptContentType(contentType) && !adapter.skipJavaScriptBody:
		updated = rewriteProxyJavaScript(body, proxyPrefix)
	}

	resp.Body = io.NopCloser(bytes.NewReader(updated))
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	return nil
}

func responseCanHaveBody(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	if resp.Request != nil && strings.EqualFold(strings.TrimSpace(resp.Request.Method), http.MethodHead) {
		return false
	}
	switch {
	case resp.StatusCode >= 100 && resp.StatusCode < 200:
		return false
	case resp.StatusCode == http.StatusNoContent, resp.StatusCode == http.StatusNotModified:
		return false
	default:
		return true
	}
}

func applyWorkspaceProxyCachePolicy(resp *http.Response) {
	if isWorkspaceStaticResourceResponse(resp) {
		staticCacheMiddleware.ApplyPublicCacheHeaders(resp.Header, time.Now().UTC())
		return
	}
	resp.Header.Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	resp.Header.Set("Pragma", "no-cache")
	resp.Header.Set("Expires", "0")
	resp.Header.Del("ETag")
	resp.Header.Del("Last-Modified")
}

func isWorkspaceStaticResourceResponse(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	contentType := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	switch {
	case strings.HasPrefix(contentType, "text/css"),
		strings.Contains(contentType, "javascript"),
		strings.HasPrefix(contentType, "image/"),
		strings.HasPrefix(contentType, "font/"),
		strings.Contains(contentType, "font-"),
		strings.Contains(contentType, "woff"),
		strings.Contains(contentType, "wasm"):
		return true
	}
	if resp.Request == nil || resp.Request.URL == nil {
		return false
	}
	return isWorkspaceStaticResourcePath(resp.Request.URL.Path)
}

func isWorkspaceStaticResourcePath(requestPath string) bool {
	return staticCacheMiddleware.IsStaticResourcePath(requestPath)
}

func rewriteProxyHTML(body []byte, proxyPrefix string, appType string) []byte {
	updated := string(body)
	for _, pattern := range htmlRootAttrPatterns {
		updated = pattern.ReplaceAllStringFunc(updated, func(match string) string {
			parts := pattern.FindStringSubmatch(match)
			if len(parts) != 3 {
				return match
			}
			attrName := parts[1]
			targetPath := parts[2]
			if !strings.HasPrefix(targetPath, "/") {
				return match
			}
			if strings.HasPrefix(targetPath, proxyPrefix+"/") || strings.TrimSpace(targetPath) == proxyPrefix {
				return match
			}
			quote := `"`
			if strings.Contains(match, `'`) {
				quote = `'`
			}
			return attrName + "=" + quote + proxyPrefix + targetPath + quote
		})
	}

	replacements := []struct {
		old string
		new string
	}{
		{`urlBase: ''`, `urlBase: '` + proxyPrefix + `'`},
		{`urlBase:''`, `urlBase:'` + proxyPrefix + `'`},
		{`urlBase: ""`, `urlBase: "` + proxyPrefix + `"`},
		{`urlBase:""`, `urlBase:"` + proxyPrefix + `"`},
	}
	for _, item := range replacements {
		updated = strings.ReplaceAll(updated, item.old, item.new)
	}
	updated = rewriteProxyHTMLByApp(updated, proxyPrefix, appType)
	return []byte(updated)
}

func rewriteProxyHTMLByApp(body string, proxyPrefix string, appType string) string {
	if adapter := proxyAdapterFor(appType); adapter.rewriteHTML != nil {
		return adapter.rewriteHTML(body, proxyPrefix)
	}
	return body
}

func rewriteBookstackProxyLocation(location string, target *url.URL, proxyPrefix string) string {
	return rewriteAppProxyLocation(location, target, proxyPrefix)
}

func rewriteBookstackProxyHTML(body string, proxyPrefix string) string {
	trimmedPrefix := strings.TrimPrefix(proxyPrefix, "/")
	replacements := []struct {
		old string
		new string
	}{
		{`="` + trimmedPrefix + `/`, `="/` + trimmedPrefix + `/`},
		{`='` + trimmedPrefix + `/`, `='/` + trimmedPrefix + `/`},
		{`content="` + trimmedPrefix + `"`, `content="/` + trimmedPrefix + `"`},
		{`content='` + trimmedPrefix + `'`, `content='/` + trimmedPrefix + `'`},
		{`url="` + trimmedPrefix + `/`, `url="/` + trimmedPrefix + `/`},
		{`url='` + trimmedPrefix + `/`, `url='/` + trimmedPrefix + `/`},
	}
	for _, item := range replacements {
		body = strings.ReplaceAll(body, item.old, item.new)
	}
	return rewriteAbsoluteProxyHTML(body, proxyPrefix)
}

func rewriteAppProxyLocation(location string, _ *url.URL, proxyPrefix string) string {
	location = strings.TrimSpace(location)
	if location == "" {
		return ""
	}
	parsed, err := url.Parse(location)
	if err == nil && parsed.IsAbs() {
		location = parsed.RequestURI()
	}
	return normalizeProxyLocation(location, proxyPrefix)
}

func rewriteAbsoluteProxyHTML(body string, proxyPrefix string) string {
	for _, pattern := range htmlRootAttrPatterns {
		body = pattern.ReplaceAllStringFunc(body, func(match string) string {
			parts := pattern.FindStringSubmatch(match)
			if len(parts) != 3 {
				return match
			}
			attrName := parts[1]
			targetValue := strings.TrimSpace(parts[2])
			parsed, err := url.Parse(targetValue)
			if err != nil || !parsed.IsAbs() {
				return match
			}
			quote := `"`
			if strings.Contains(match, `'`) {
				quote = `'`
			}
			return attrName + "=" + quote + normalizeProxyLocation(parsed.RequestURI(), proxyPrefix) + quote
		})
	}
	return body
}

func isJavaScriptContentType(contentType string) bool {
	return strings.Contains(contentType, "javascript") ||
		strings.Contains(contentType, "ecmascript") ||
		strings.Contains(contentType, "application/x-javascript") ||
		strings.Contains(contentType, "text/js")
}

func rewriteProxyJavaScript(body []byte, proxyPrefix string) []byte {
	text := string(body)
	if !strings.Contains(text, "ChunkLoadError") || !strings.Contains(text, ".p=") {
		return body
	}

	updated := text
	publicPath := proxyPrefix + "/"
	for _, pattern := range webpackPublicPathPatterns {
		updated = pattern.ReplaceAllString(updated, `${1}.p="`+publicPath+`"`)
	}
	return []byte(updated)
}

func isInitializeJSONResponse(resp *http.Response, contentType string) bool {
	if !strings.Contains(contentType, "application/json") {
		return false
	}
	if resp == nil || resp.Request == nil || resp.Request.URL == nil {
		return false
	}
	return path.Base(strings.TrimSpace(resp.Request.URL.Path)) == "initialize.json"
}

func rewriteProxyInitializeJSON(body []byte, proxyPrefix string) []byte {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}

	payload["urlBase"] = proxyPrefix
	if apiRoot, ok := payload["apiRoot"].(string); ok && strings.HasPrefix(apiRoot, "/") {
		payload["apiRoot"] = proxyPrefix + apiRoot
	}

	updated, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return updated
}

func normalizeCookiePath(pathValue string, proxyPrefix string, workspaceName string, appType string) string {
	pathValue = strings.TrimSpace(pathValue)
	if pathValue == "" {
		return proxyPrefix + "/"
	}
	if pathValue == proxyPrefix || strings.HasPrefix(pathValue, proxyPrefix+"/") {
		return pathValue
	}
	if pathValue == "/" {
		return proxyPrefix + "/"
	}
	switch strings.ToLower(strings.TrimSpace(appType)) {
	case "bookstack":
		if adapter := proxyAdapterFor(appType); adapter.normalizeCookiePath != nil {
			return adapter.normalizeCookiePath(pathValue, proxyPrefix, workspaceName)
		}
	}
	return proxyPrefix + "/"
}

func tryWorkspaceProxyFallback(r *ghttp.Request) bool {
	name, ok := workspaceNameFromReferer(r.Header.Get("Referer"))
	requestPath := workspaceRequestPath(r)
	if !ok || !shouldProxyWorkspaceFallback(requestPath) {
		return false
	}
	if !ensureWorkspaceProxyAuthorized(r) {
		return true
	}
	if !ensureWorkspaceProxyAllowed(r, name) {
		return true
	}

	target, err := coderService.WorkspaceServiceTarget(name)
	if err != nil {
		g.Log().Warningf("workspace proxy fallback skipped: path=%s referer=%s workspace=%s reason=target-error err=%v", requestPath, r.Header.Get("Referer"), name, err)
		return false
	}

	g.Log().Infof("workspace proxy fallback hit: workspace=%s path=%s referer=%s target=%s", name, requestPath, r.Header.Get("Referer"), target.String())
	r.Response.ClearBuffer()
	r.Response.Status = 0
	serveWorkspaceReverseProxyPath(r, name, workspaceAppType(name), target, requestPath)
	return true
}

func tryWorkspaceProxyDirect(r *ghttp.Request) bool {
	requestPath := workspaceRequestPath(r)
	name, ok := workspaceNameFromProxyPath(requestPath)
	if !ok {
		return false
	}
	if !ensureWorkspaceProxyAuthorized(r) {
		return true
	}
	if !ensureWorkspaceProxyAllowed(r, name) {
		return true
	}

	target, err := coderService.WorkspaceServiceTarget(name)
	if err != nil {
		g.Log().Warningf("workspace proxy direct skipped: path=%s workspace=%s reason=target-error err=%v", requestPath, name, err)
		return false
	}

	serveWorkspaceReverseProxyPath(r, name, workspaceAppType(name), target, upstreamPathForPrefix(requestPath, "/coder/open/"+name))
	return true
}

func workspaceRequestPath(r *ghttp.Request) string {
	if r != nil && r.Request != nil {
		if raw := strings.TrimSpace(r.Request.RequestURI); raw != "" {
			if parsed, err := url.ParseRequestURI(raw); err == nil && strings.TrimSpace(parsed.Path) != "" {
				return parsed.Path
			}
		}
		if path := strings.TrimSpace(r.Request.URL.Path); path != "" {
			return path
		}
	}
	return ""
}

func workspaceAppType(name string) string {
	workspace := coderService.GetWorkspace(name)
	if workspace == nil {
		return ""
	}
	return normalizeWorkspaceProxyAppType(gconv.String(workspace["appType"]))
}

func workspaceNameFromReferer(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	const prefix = "/coder/open/"
	if !strings.HasPrefix(parsed.Path, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(parsed.Path, prefix)
	if rest == "" {
		return "", false
	}
	name := rest
	if idx := strings.IndexByte(name, '/'); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	return name, true
}

func workspaceNameFromProxyPath(requestPath string) (string, bool) {
	requestPath = strings.TrimSpace(requestPath)
	const prefix = "/coder/open/"
	if !strings.HasPrefix(requestPath, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(requestPath, prefix)
	if rest == "" {
		return "", false
	}
	name := rest
	if idx := strings.IndexByte(name, '/'); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	return name, true
}

func shouldProxyWorkspaceFallback(requestPath string) bool {
	requestPath = strings.TrimSpace(requestPath)
	if requestPath == "" || requestPath == "/" {
		return false
	}
	if strings.HasPrefix(requestPath, "/coder/open/") {
		return false
	}
	if strings.HasPrefix(requestPath, "/api/") && !strings.HasPrefix(requestPath, "/api/v1/") {
		return true
	}
	if strings.HasPrefix(requestPath, "/Content/") {
		return true
	}
	base := path.Base(requestPath)
	if strings.Contains(base, ".") {
		return true
	}
	return false
}

func ensureWorkspaceProxyAuthorized(r *ghttp.Request) bool {
	if r == nil || userService.IsSignedIn(r.Session) {
		return true
	}

	applyWorkspaceUnauthorizedCachePolicy(r)
	if r.Request != nil && isWebSocketRequest(r.Request) {
		r.Response.WriteStatus(http.StatusUnauthorized, "login required")
		return false
	}

	requestPath := workspaceRequestPath(r)
	if shouldRedirectWorkspaceLogin(requestPath, r.Header.Get("Accept")) {
		r.Response.RedirectTo("/login", http.StatusFound)
		return false
	}

	r.Response.WriteStatus(http.StatusUnauthorized, "login required")
	return false
}

func ensureWorkspaceProxyAllowed(r *ghttp.Request, name string) bool {
	if r == nil || coderService.UserCanAccessWorkspace(name, r.Session) {
		return true
	}
	applyWorkspaceUnauthorizedCachePolicy(r)
	r.Response.WriteStatus(http.StatusForbidden, "workspace not found")
	return false
}

func applyWorkspaceUnauthorizedCachePolicy(r *ghttp.Request) {
	if r == nil || r.Response == nil {
		return
	}

	r.Response.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	r.Response.Header().Set("Pragma", "no-cache")
	r.Response.Header().Set("Expires", "0")
}

func shouldRedirectWorkspaceLogin(requestPath, accept string) bool {
	requestPath = strings.TrimSpace(requestPath)
	accept = strings.ToLower(strings.TrimSpace(accept))
	if strings.Contains(accept, "application/json") {
		return false
	}
	if strings.HasPrefix(requestPath, "/api/") || isWorkspaceStaticResourcePath(requestPath) {
		return false
	}
	base := path.Base(requestPath)
	return !strings.Contains(base, ".")
}
