package coder

import (
	"os"
	"testing"

	"github.com/gogf/gf/frame/g"
)

func TestNormalizeTemplateAppType(t *testing.T) {
	cases := map[string]string{
		"vscode":             "code-server",
		"coder-server":       "code-server",
		"code-server":        "code-server",
		"nebula-code-server": "nebula-code-server",
		"papermerge":         "papermerge",
		"webtop":             "webtop",
		"":                   "webtop",
	}

	for input, want := range cases {
		if got := normalizeTemplateAppType(input); got != want {
			t.Fatalf("normalizeTemplateAppType(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeTemplateVersion(t *testing.T) {
	if got := normalizeTemplateVersion("code-server", ""); got != "4.115.0-ls332" {
		t.Fatalf("normalizeTemplateVersion(code-server, empty) = %q, want 4.115.0-ls332", got)
	}
	if got := normalizeTemplateVersion("vscode", ""); got != "4.115.0-ls332" {
		t.Fatalf("normalizeTemplateVersion(vscode, empty) = %q, want 4.115.0-ls332", got)
	}
	if got := normalizeTemplateVersion("nextcloud", ""); got != "33.0.2-ls425" {
		t.Fatalf("normalizeTemplateVersion(nextcloud, empty) = %q, want 33.0.2-ls425", got)
	}
	if got := normalizeTemplateVersion("webtop", "ubuntu-kde"); got != "ubuntu-kde" {
		t.Fatalf("normalizeTemplateVersion(webtop, ubuntu-kde) = %q, want ubuntu-kde", got)
	}
}

func TestDefaultTemplateImageRepoNextcloudOverride(t *testing.T) {
	const image = "registry.local/nebula-nextcloud"
	previous := os.Getenv("NEBULA_WORKSPACE_NEXTCLOUD_IMAGE")
	if err := os.Setenv("NEBULA_WORKSPACE_NEXTCLOUD_IMAGE", image); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	defer func() {
		_ = os.Setenv("NEBULA_WORKSPACE_NEXTCLOUD_IMAGE", previous)
	}()

	if got := defaultTemplateImageRepo("nextcloud"); got != image {
		t.Fatalf("defaultTemplateImageRepo(nextcloud) = %q, want %q", got, image)
	}
}

func TestDefaultTemplateImageRepoNebulaCodeServerOverride(t *testing.T) {
	const image = "registry.local/nebula-code-server"
	previous := os.Getenv("NEBULA_WORKSPACE_CODE_SERVER_IMAGE")
	if err := os.Setenv("NEBULA_WORKSPACE_CODE_SERVER_IMAGE", image); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	defer func() {
		_ = os.Setenv("NEBULA_WORKSPACE_CODE_SERVER_IMAGE", previous)
	}()

	if got := defaultTemplateImageRepo("nebula-code-server"); got != image {
		t.Fatalf("defaultTemplateImageRepo(nebula-code-server) = %q, want %q", got, image)
	}
}

func TestTemplateImageAdaptersCoverBuiltinKinds(t *testing.T) {
	cases := []struct {
		appType string
		version string
		family  string
		scheme  string
		port    int32
	}{
		{appType: "code-server", version: "4.115.0-ls332", family: "code-server", scheme: "http", port: 8443},
		{appType: "nebula-code-server", version: "4.115.0-ls332", family: "code-server", scheme: "http", port: 8443},
		{appType: "webtop", version: "ubuntu-kde-34303aca-ls95", family: "desktop", scheme: "https", port: 3001},
		{appType: "joplin", version: "v3.5.13-ls43", family: "desktop", scheme: "https", port: 3001},
		{appType: "libreoffice", version: "25.8.1.1-r5-ls188", family: "desktop", scheme: "https", port: 3001},
		{appType: "weixin", version: "962ea5cb-ls21", family: "desktop", scheme: "https", port: 3001},
		{appType: "papermerge", version: "v2.0.1-ls60", family: "web", scheme: "http", port: 8000},
		{appType: "radarr", version: "6.1.1.10360-ls299", family: "web", scheme: "http", port: 7878},
		{appType: "changedetection.io", version: "0.54.9-ls283", family: "web", scheme: "http", port: 5000},
		{appType: "calibre-web", version: "0.6.26-ls378", family: "web", scheme: "http", port: 8083},
		{appType: "mstream", version: "v6.2.0-ls227", family: "web", scheme: "http", port: 3000},
		{appType: "ubooquity", version: "3.1.0-ls84", family: "web", scheme: "http", port: 2202},
		{appType: "nextcloud", version: "33.0.2-ls425", family: "web", scheme: "https", port: 443},
		{appType: "bookstack", version: "v26.03.3-ls256", family: "web", scheme: "http", port: 80},
		{appType: "grav", version: "1.7.49.5-ls243", family: "web", scheme: "http", port: 80},
		{appType: "pairdrop", version: "v1.11.2-ls135", family: "web", scheme: "http", port: 3000},
		{appType: "piper", version: "2.2.2-ls105", family: "service", scheme: "http", port: 10200},
		{appType: "faster-whisper", version: "gpu-v3.1.0-ls36", family: "service", scheme: "http", port: 10300},
	}

	for _, tc := range cases {
		spec := accessSpec(tc.appType)
		if got := defaultTemplateVersion(tc.appType); got != tc.version {
			t.Fatalf("defaultTemplateVersion(%s) = %q, want %q", tc.appType, got, tc.version)
		}
		if spec.family != tc.family || spec.scheme != tc.scheme || spec.port != tc.port {
			t.Fatalf("accessSpec(%s) = (%s, %s, %d), want (%s, %s, %d)", tc.appType, spec.family, spec.scheme, spec.port, tc.family, tc.scheme, tc.port)
		}
	}
}

func TestTemplateImageAdaptersPortalProxyKinds(t *testing.T) {
	for _, appType := range []string{"changedetection.io", "calibre-web", "mstream"} {
		adapter := templateImageAdapterFor(appType)
		if adapter.publicURLMode != "portal" {
			t.Fatalf("%s publicURLMode = %q, want portal", appType, adapter.publicURLMode)
		}
		if adapter.directAccessURL {
			t.Fatalf("%s directAccessURL = true, want false", appType)
		}
	}
}

func TestTemplateImageAdaptersDirectNodePortKinds(t *testing.T) {
	for _, appType := range []string{"ubooquity"} {
		adapter := templateImageAdapterFor(appType)
		if adapter.publicURLMode != "nodeport" {
			t.Fatalf("%s publicURLMode = %q, want nodeport", appType, adapter.publicURLMode)
		}
		if !adapter.directAccessURL {
			t.Fatalf("%s directAccessURL = false, want true", appType)
		}
	}
}

func TestWorkspacePublicURLPath(t *testing.T) {
	if got := workspacePublicURLPath("ubooquity"); got != "/ubooquity/" {
		t.Fatalf("workspacePublicURLPath(ubooquity) = %q, want /ubooquity/", got)
	}
	if got := workspacePublicURLPath("calibre-web"); got != "/" {
		t.Fatalf("workspacePublicURLPath(calibre-web) = %q, want /", got)
	}
}

func TestWorkspaceServicePorts(t *testing.T) {
	servicePort, targetPort, portName := workspaceServicePorts("code-server")
	if servicePort != 8443 || targetPort != 8443 || portName != "http" {
		t.Fatalf("workspaceServicePorts(code-server) = (%d, %d, %q), want (8443, 8443, http)", servicePort, targetPort, portName)
	}

	servicePort, targetPort, portName = workspaceServicePorts("webtop")
	if servicePort != 3001 || targetPort != 3001 || portName != "https" {
		t.Fatalf("workspaceServicePorts(webtop) = (%d, %d, %q), want (3001, 3001, https)", servicePort, targetPort, portName)
	}

	servicePort, targetPort, portName = workspaceServicePorts("radarr")
	if servicePort != 7878 || targetPort != 7878 || portName != "http" {
		t.Fatalf("workspaceServicePorts(radarr) = (%d, %d, %q), want (7878, 7878, http)", servicePort, targetPort, portName)
	}

	servicePort, targetPort, portName = workspaceServicePorts("papermerge")
	if servicePort != 8000 || targetPort != 8000 || portName != "http" {
		t.Fatalf("workspaceServicePorts(papermerge) = (%d, %d, %q), want (8000, 8000, http)", servicePort, targetPort, portName)
	}

	servicePort, targetPort, portName = workspaceServicePorts("bookstack")
	if servicePort != 80 || targetPort != 80 || portName != "http" {
		t.Fatalf("workspaceServicePorts(bookstack) = (%d, %d, %q), want (80, 80, http)", servicePort, targetPort, portName)
	}

	servicePort, targetPort, portName = workspaceServicePorts("nextcloud")
	if servicePort != 443 || targetPort != 443 || portName != "https" {
		t.Fatalf("workspaceServicePorts(nextcloud) = (%d, %d, %q), want (443, 443, https)", servicePort, targetPort, portName)
	}
}

func TestLaunchMetadata(t *testing.T) {
	if got := launchLabel("radarr"); got != "打开 Radarr" {
		t.Fatalf("launchLabel(radarr) = %q, want 打开 Radarr", got)
	}
	if !canLaunchInBrowser("radarr") {
		t.Fatal("expected radarr to be browser-launchable")
	}
	if got := launchLabel("piper"); got != "连接 Piper 服务" {
		t.Fatalf("launchLabel(piper) = %q, want 连接 Piper 服务", got)
	}
	if canLaunchInBrowser("piper") {
		t.Fatal("expected piper to not be browser-launchable")
	}
}

func TestRuntimeFromWorkspaceRecord(t *testing.T) {
	runtime := runtimeFromWorkspaceRecord(g.Map{
		"name":      "test2",
		"namespace": "code",
		"appType":   "bookstack",
	})

	if runtime.Name != "test2" {
		t.Fatalf("runtime name = %q, want test2", runtime.Name)
	}
	if runtime.KubeName != "test2" {
		t.Fatalf("runtime kube name = %q, want test2", runtime.KubeName)
	}
	if runtime.Namespace != "code" {
		t.Fatalf("runtime namespace = %q, want code", runtime.Namespace)
	}
	if runtime.AppType != "bookstack" {
		t.Fatalf("runtime appType = %q, want bookstack", runtime.AppType)
	}
}
