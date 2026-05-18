package coder

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/os/gcache"
	_ "github.com/mattn/go-sqlite3"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/fake"
)

func TestWorkspaceLabels(t *testing.T) {
	labels := workspaceLabels(workspaceRuntime{KubeName: "radarr", AppType: "radarr"})
	if got := labels["app.kubernetes.io/name"]; got != "radarr" {
		t.Fatalf("workspaceLabels(radarr) name = %q, want radarr", got)
	}
	if got := labels["app.kubernetes.io/instance"]; got != "radarr" {
		t.Fatalf("workspaceLabels(radarr) instance = %q, want radarr", got)
	}
	if got := labels["app.kubernetes.io/managed-by"]; got != "coder-portal" {
		t.Fatalf("workspaceLabels(radarr) managed-by = %q, want coder-portal", got)
	}
}

func TestWorkspaceSelectorLabels(t *testing.T) {
	labels := workspaceSelectorLabels("radarr")
	if got := labels["app.kubernetes.io/instance"]; got != "radarr" {
		t.Fatalf("workspaceSelectorLabels(radarr) instance = %q, want radarr", got)
	}
	if got := labels["app.kubernetes.io/managed-by"]; got != "coder-portal" {
		t.Fatalf("workspaceSelectorLabels(radarr) managed-by = %q, want coder-portal", got)
	}
}

func TestWorkspaceContainerName(t *testing.T) {
	if got := workspaceContainerName("radarr"); got != "radarr" {
		t.Fatalf("workspaceContainerName(radarr) = %q, want radarr", got)
	}
	if got := workspaceContainerName("coder-server"); got != "code-server" {
		t.Fatalf("workspaceContainerName(coder-server) = %q, want code-server", got)
	}
}

func TestWorkspaceEnvVarsBookstack(t *testing.T) {
	runtime := workspaceRuntime{Name: "bookstack", KubeName: "bookstack", Namespace: "code", AppType: "bookstack", Owner: "admin"}
	env := workspaceEnvVars(runtime)
	values := map[string]string{}
	for _, item := range env {
		values[item.Name] = item.Value
	}

	if values["APP_KEY"] == "" {
		t.Fatal("expected APP_KEY for bookstack")
	}
	if values["APP_LANG"] != "zh_CN" {
		t.Fatalf("APP_LANG = %q, want zh_CN", values["APP_LANG"])
	}
	if values["APP_PROXIES"] != "*" {
		t.Fatalf("APP_PROXIES = %q, want *", values["APP_PROXIES"])
	}
	if values["DB_HOST"] != "bookstack-db" {
		t.Fatalf("DB_HOST = %q, want bookstack-db", values["DB_HOST"])
	}
	if values["DB_DATABASE"] != "bookstack" {
		t.Fatalf("DB_DATABASE = %q, want bookstack", values["DB_DATABASE"])
	}
	if values["DB_USERNAME"] != "bookstack" {
		t.Fatalf("DB_USERNAME = %q, want bookstack", values["DB_USERNAME"])
	}
}

func TestWorkspaceEnvVarsChangedetectionBaseURL(t *testing.T) {
	runtime := workspaceRuntime{Name: "cd", KubeName: "cd", Namespace: "code", AppType: "changedetection.io", Owner: "admin"}
	env := workspaceEnvVars(runtime)
	values := map[string]string{}
	for _, item := range env {
		values[item.Name] = item.Value
	}

	if values["BASE_URL"] != "/coder/open/cd" {
		t.Fatalf("BASE_URL = %q, want reverse proxy URL without trailing slash", values["BASE_URL"])
	}
}

func TestWorkspaceEnvVarsNextcloud(t *testing.T) {
	runtime := workspaceRuntime{Name: "nncc", KubeName: "nncc", Namespace: "code", AppType: "nextcloud", Owner: "admin"}
	env := workspaceEnvVars(runtime)
	values := map[string]string{}
	for _, item := range env {
		values[item.Name] = item.Value
	}

	if got := values["NEBULA_NEXTCLOUD_ADMIN_USER"]; got != "admin" {
		t.Fatalf("NEBULA_NEXTCLOUD_ADMIN_USER = %q, want admin", got)
	}
	if got := values["NEBULA_NEXTCLOUD_ADMIN_PASSWORD"]; got != "__REPLACE_WITH_NEXTCLOUD_ADMIN_PASSWORD__" {
		t.Fatalf("NEBULA_NEXTCLOUD_ADMIN_PASSWORD = %q, want placeholder", got)
	}
	if got := values["NEBULA_NEXTCLOUD_WEBROOT"]; got != "/coder/open/nncc" {
		t.Fatalf("NEBULA_NEXTCLOUD_WEBROOT = %q, want /coder/open/nncc", got)
	}
	if got := values["NEBULA_NEXTCLOUD_TRUSTED_DOMAINS"]; got != "localhost,127.0.0.1,::1" {
		t.Fatalf("NEBULA_NEXTCLOUD_TRUSTED_DOMAINS = %q, want localhost,127.0.0.1,::1", got)
	}
	if got := values["NEBULA_NEXTCLOUD_TRUSTED_PROXIES"]; got != "127.0.0.1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1" {
		t.Fatalf("NEBULA_NEXTCLOUD_TRUSTED_PROXIES = %q, want internal proxy CIDRs", got)
	}
}

func TestWorkspaceEnvVarsNextcloudTrustedDomainsOverride(t *testing.T) {
	previous := os.Getenv("NEBULA_WORKSPACE_NEXTCLOUD_TRUSTED_DOMAINS")
	if err := os.Setenv("NEBULA_WORKSPACE_NEXTCLOUD_TRUSTED_DOMAINS", "workspace.example.com, localhost"); err != nil {
		t.Fatalf("Setenv() error = %v", err)
	}
	defer func() {
		_ = os.Setenv("NEBULA_WORKSPACE_NEXTCLOUD_TRUSTED_DOMAINS", previous)
	}()

	runtime := workspaceRuntime{Name: "nncc", KubeName: "nncc", Namespace: "code", AppType: "nextcloud", Owner: "admin"}
	env := workspaceEnvVars(runtime)
	values := map[string]string{}
	for _, item := range env {
		values[item.Name] = item.Value
	}

	if got := values["NEBULA_NEXTCLOUD_TRUSTED_DOMAINS"]; got != "localhost,127.0.0.1,::1,workspace.example.com" {
		t.Fatalf("NEBULA_NEXTCLOUD_TRUSTED_DOMAINS = %q, want merged extra trusted domains", got)
	}
}

func TestBuildWorkspaceDeploymentNextcloudMountsData(t *testing.T) {
	runtime := workspaceRuntime{Name: "nncc", KubeName: "nncc", Namespace: "code", AppType: "nextcloud", Owner: "admin", Image: "lscr.io/linuxserver/nextcloud:33.0.2-ls425", CPU: "2", Memory: "4Gi", Disk: "20Gi"}
	deployment := buildWorkspaceDeployment(runtime)
	container := deployment.Spec.Template.Spec.Containers[0]

	foundMount := false
	for _, mount := range container.VolumeMounts {
		if mount.Name == "data" && mount.MountPath == "/data" {
			foundMount = true
			break
		}
	}
	if !foundMount {
		t.Fatal("expected nextcloud deployment to mount /data")
	}

	foundVolume := false
	for _, volume := range deployment.Spec.Template.Spec.Volumes {
		if volume.Name == "data" && volume.EmptyDir != nil {
			foundVolume = true
			break
		}
	}
	if !foundVolume {
		t.Fatal("expected nextcloud deployment to provision data volume")
	}
}

func TestWorkspaceBootstrapScriptNextcloudAutoInstalls(t *testing.T) {
	runtime := workspaceRuntime{Name: "nncc", KubeName: "nncc", Namespace: "code", AppType: "nextcloud", Owner: "admin", Bootstrap: "#!/bin/sh\nset -e\n"}
	got := workspaceBootstrapScript(runtime)
	checks := []string{
		"occ maintenance:install --database sqlite --database-name nextcloud --admin-user admin --admin-pass admin --data-dir /data",
		`occ config:system:set overwritewebroot --value="/coder/open/nncc"`,
		`occ config:system:set htaccess.RewriteBase --value="/coder/open/nncc"`,
		"occ maintenance:update:htaccess || true",
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("workspaceBootstrapScript(nextcloud) missing %q in %q", want, got)
		}
	}
}

func TestTemplateBootstrapScriptPrefersConfiguredInitScript(t *testing.T) {
	template := g.Map{
		"initScript": "mkdir -p /config/workspace\necho configured > /config/workspace/template.txt",
	}

	got := templateBootstrapScript(template, "code3", "4.115.0-ls332", "generated description")
	checks := []string{
		"#!/bin/sh\nset -e\n",
		"echo configured > /config/workspace/template.txt",
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Fatalf("templateBootstrapScript() missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "portal bootstrap completed") {
		t.Fatalf("templateBootstrapScript() used generated bootstrap instead of configured script: %q", got)
	}
}

func TestTemplateBootstrapScriptFallsBackToGeneratedScript(t *testing.T) {
	got := templateBootstrapScript(g.Map{}, "code3", "4.115.0-ls332", "generated description")
	if !strings.Contains(got, "portal bootstrap completed") {
		t.Fatalf("templateBootstrapScript() did not use generated fallback: %q", got)
	}
}

func TestResolveWorkspaceImageKeepsTaggedOverride(t *testing.T) {
	template := g.Map{
		"appType":   "nextcloud",
		"imageRepo": "registry.local/nebula-nextcloud:33.0.2-ls425",
	}
	if got := resolveWorkspaceImage(template, "33.0.2-ls425"); got != "registry.local/nebula-nextcloud:33.0.2-ls425" {
		t.Fatalf("resolveWorkspaceImage(tagged) = %q, want tagged override unchanged", got)
	}
}

func TestResolveWorkspaceAccessURLPrefersProxyForPortalApps(t *testing.T) {
	if got := resolveWorkspaceAccessURL("cd", "code", "http://192.0.2.11:31433/", "changedetection.io"); got != "/coder/open/cd/" {
		t.Fatalf("resolveWorkspaceAccessURL() = %q, want reverse proxy path", got)
	}
	if got := resolveWorkspaceAccessURL("calibre", "code", "http://192.0.2.11:31434/", "calibre-web"); got != "/coder/open/calibre/" {
		t.Fatalf("resolveWorkspaceAccessURL() = %q, want reverse proxy path", got)
	}
	if got := resolveWorkspaceAccessURL("music", "code", "http://192.0.2.11:31435/", "mstream"); got != "/coder/open/music/" {
		t.Fatalf("resolveWorkspaceAccessURL() = %q, want reverse proxy path", got)
	}
}

func TestWorkspacePublicURLPrefersProxyPathForPortalApps(t *testing.T) {
	runtime := workspaceRuntime{Name: "cd", KubeName: "cd", Namespace: "code", AppType: "changedetection.io"}
	if got := workspacePublicURL(runtime); got != "/coder/open/cd/" {
		t.Fatalf("workspacePublicURL() = %q, want reverse proxy path", got)
	}
}

func TestBuildBookstackDatabaseResources(t *testing.T) {
	runtime := workspaceRuntime{Name: "bookstack", KubeName: "bookstack", Namespace: "code", AppType: "bookstack", Owner: "admin"}

	service := buildBookstackDatabaseService(runtime)
	if service.Name != "bookstack-db" {
		t.Fatalf("db service name = %q, want bookstack-db", service.Name)
	}
	if got := service.Spec.Ports[0].Port; got != 3306 {
		t.Fatalf("db service port = %d, want 3306", got)
	}

	deployment := buildBookstackDatabaseDeployment(runtime)
	if deployment.Name != "bookstack-db" {
		t.Fatalf("db deployment name = %q, want bookstack-db", deployment.Name)
	}
	if got := deployment.Spec.Template.Spec.Containers[0].Ports[0].ContainerPort; got != 3306 {
		t.Fatalf("db container port = %d, want 3306", got)
	}
	env := map[string]string{}
	for _, item := range deployment.Spec.Template.Spec.Containers[0].Env {
		env[item.Name] = item.Value
	}
	if got := env["CLI_OPTS"]; got != "--bind-address=0.0.0.0 --port=3306" {
		t.Fatalf("CLI_OPTS = %q, want explicit bind on 0.0.0.0:3306", got)
	}
}

func TestApplyDeploymentRecreatesWhenSelectorChanges(t *testing.T) {
	clientset := fake.NewSimpleClientset(&appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nextcloud",
			Namespace: "code",
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": "nextcloud",
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": "nextcloud",
					},
				},
			},
		},
	})
	desired := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nextcloud",
			Namespace: "code",
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/instance":   "nextcloud",
					"app.kubernetes.io/managed-by": "coder-portal",
					"app.kubernetes.io/name":       "nextcloud",
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app.kubernetes.io/instance":   "nextcloud",
						"app.kubernetes.io/managed-by": "coder-portal",
						"app.kubernetes.io/name":       "nextcloud",
					},
				},
			},
		},
	}

	if err := applyDeployment(context.Background(), clientset, desired); err != nil {
		t.Fatalf("applyDeployment() error = %v", err)
	}

	got, err := clientset.AppsV1().Deployments("code").Get(context.Background(), "nextcloud", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get deployment after recreate: %v", err)
	}
	if !reflect.DeepEqual(got.Spec.Selector, desired.Spec.Selector) {
		t.Fatalf("selector after recreate = %#v, want %#v", got.Spec.Selector, desired.Spec.Selector)
	}
}

func TestResolveWorkspaceNodePortURL(t *testing.T) {
	cases := []struct {
		name     string
		appType  string
		port     int32
		nodePort int32
		want     string
	}{
		{name: "changedetection", appType: "changedetection.io", port: 5000, nodePort: 31433, want: "http://192.0.2.11:31433/"},
		{name: "calibre", appType: "calibre-web", port: 8083, nodePort: 31434, want: "http://192.0.2.11:31434/"},
		{name: "mstream", appType: "mstream", port: 3000, nodePort: 31435, want: "http://192.0.2.11:31435/"},
		{name: "ubooquity", appType: "ubooquity", port: 2202, nodePort: 31436, want: "http://192.0.2.11:31436/ubooquity/"},
	}

	for _, tc := range cases {
		clientset := fake.NewSimpleClientset(
			&corev1.Service{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: "code"},
				Spec: corev1.ServiceSpec{
					Type: corev1.ServiceTypeNodePort,
					Ports: []corev1.ServicePort{
						{Name: "http", Port: tc.port, TargetPort: intstr.FromInt(int(tc.port)), NodePort: tc.nodePort},
					},
				},
			},
			&corev1.Endpoints{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: "code"},
				Subsets: []corev1.EndpointSubset{
					{
						Addresses: []corev1.EndpointAddress{
							{
								IP: "10.42.0.10",
								TargetRef: &corev1.ObjectReference{
									Kind: "Pod",
									Name: tc.name + "-pod",
								},
							},
						},
					},
				},
			},
			&corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name + "-pod", Namespace: "code"},
				Spec:       corev1.PodSpec{NodeName: "node-a"},
			},
			&corev1.Node{
				ObjectMeta: metav1.ObjectMeta{Name: "node-a"},
				Status: corev1.NodeStatus{
					Addresses: []corev1.NodeAddress{
						{Type: corev1.NodeInternalIP, Address: "192.0.2.11"},
					},
				},
			},
		)
		runtime := workspaceRuntime{Name: tc.name, KubeName: tc.name, Namespace: "code", AppType: tc.appType}

		got, err := resolveWorkspaceNodePortURL(context.Background(), clientset, runtime, tc.name)
		if err != nil {
			t.Fatalf("%s resolveWorkspaceNodePortURL() error = %v", tc.appType, err)
		}
		if got != tc.want {
			t.Fatalf("%s resolveWorkspaceNodePortURL() = %q, want %q", tc.appType, got, tc.want)
		}
	}
}

func TestBuildWorkspaceDeploymentBookstackInitContainer(t *testing.T) {
	runtime := workspaceRuntime{Name: "test2", KubeName: "test2", Namespace: "code", AppType: "bookstack", Owner: "admin", Image: "lscr.io/linuxserver/bookstack:v26.03.3-ls256", CPU: "2", Memory: "4Gi", Disk: "20Gi"}
	deployment := buildWorkspaceDeployment(runtime)

	if len(deployment.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("expected 1 init container, got %d", len(deployment.Spec.Template.Spec.InitContainers))
	}
	init := deployment.Spec.Template.Spec.InitContainers[0]
	if init.Name != "wait-for-db" {
		t.Fatalf("init container name = %q, want wait-for-db", init.Name)
	}
	if init.Image != "busybox:1.36" {
		t.Fatalf("init container image = %q, want busybox:1.36", init.Image)
	}
}

func TestBuildWorkspaceDeploymentBookstackProbes(t *testing.T) {
	runtime := workspaceRuntime{Name: "bs", KubeName: "bs", Namespace: "admin", AppType: "bookstack", Owner: "admin", Image: "lscr.io/linuxserver/bookstack:v26.03.3-ls256", CPU: "2", Memory: "4Gi", Disk: "20Gi"}
	deployment := buildWorkspaceDeployment(runtime)
	container := deployment.Spec.Template.Spec.Containers[0]

	if container.StartupProbe == nil {
		t.Fatal("expected bookstack startup probe")
	}
	if container.ReadinessProbe == nil {
		t.Fatal("expected bookstack readiness probe")
	}
	if container.StartupProbe.HTTPGet == nil || container.StartupProbe.HTTPGet.Path != "/login" {
		t.Fatalf("unexpected startup probe: %#v", container.StartupProbe.HTTPGet)
	}
	if container.ReadinessProbe.HTTPGet == nil || container.ReadinessProbe.HTTPGet.Path != "/login" {
		t.Fatalf("unexpected readiness probe: %#v", container.ReadinessProbe.HTTPGet)
	}
	if container.StartupProbe.FailureThreshold != 60 {
		t.Fatalf("unexpected startup probe failure threshold: %d", container.StartupProbe.FailureThreshold)
	}
}

func TestBookstackAppURLWithoutPortalBase(t *testing.T) {
	runtime := workspaceRuntime{Name: "bookstack", KubeName: "bookstack", Namespace: "code", AppType: "bookstack"}
	if got := bookstackAppURL(runtime); got != "" {
		t.Fatalf("bookstackAppURL() = %q, want empty", got)
	}
}

func TestBookstackAppURLIgnoresExampleDotCom(t *testing.T) {
	gcache.Set("sys.resource.url", "https://example.com", 0)
	defer gcache.Remove("sys.resource.url")

	runtime := workspaceRuntime{Name: "bookstack", KubeName: "bookstack", Namespace: "code", AppType: "bookstack"}
	if got := bookstackAppURL(runtime); got != "" {
		t.Fatalf("bookstackAppURL() = %q, want empty for placeholder host", got)
	}
}

func TestBookstackAppURLUsesRuntimePublicURL(t *testing.T) {
	runtime := workspaceRuntime{
		Name:      "bookss",
		KubeName:  "bookss",
		Namespace: "admin",
		AppType:   "bookstack",
		PublicURL: "http://192.0.2.11:30160",
	}
	if got := bookstackAppURL(runtime); got != "http://192.0.2.11:30160" {
		t.Fatalf("bookstackAppURL() = %q, want runtime public url", got)
	}
}

func TestKubeConfigSummaryPrefersKubeDir(t *testing.T) {
	tempHome := t.TempDir()
	kubeDir := filepath.Join(tempHome, ".kube")
	if err := os.MkdirAll(kubeDir, 0o755); err != nil {
		t.Fatalf("mkdir .kube: %v", err)
	}
	configPath := filepath.Join(kubeDir, "config")
	content := []byte("current-context: test-context\n")
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("write kube config: %v", err)
	}

	oldHome := os.Getenv("HOME")
	oldSvcHost := os.Getenv("KUBERNETES_SERVICE_HOST")
	oldSvcPort := os.Getenv("KUBERNETES_SERVICE_PORT")
	if err := os.Setenv("HOME", tempHome); err != nil {
		t.Fatalf("set HOME: %v", err)
	}
	_ = os.Unsetenv("KUBERNETES_SERVICE_HOST")
	_ = os.Unsetenv("KUBERNETES_SERVICE_PORT")
	defer func() {
		_ = os.Setenv("HOME", oldHome)
		if oldSvcHost != "" {
			_ = os.Setenv("KUBERNETES_SERVICE_HOST", oldSvcHost)
		} else {
			_ = os.Unsetenv("KUBERNETES_SERVICE_HOST")
		}
		if oldSvcPort != "" {
			_ = os.Setenv("KUBERNETES_SERVICE_PORT", oldSvcPort)
		} else {
			_ = os.Unsetenv("KUBERNETES_SERVICE_PORT")
		}
	}()

	info := kubeConfigSummary()
	if got := info.Path; got != configPath {
		t.Fatalf("kubeConfigSummary path = %q, want %q", got, configPath)
	}
	if got := info.CurrentContext; got != "test-context" {
		t.Fatalf("kubeConfigSummary current context = %q, want test-context", got)
	}
}

func TestKubeConfigServerHostFromPath(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config")
	content := []byte(`apiVersion: v1
clusters:
- cluster:
    server: https://192.0.2.10:6443
  name: kubernetes
contexts:
- context:
    cluster: kubernetes
  name: kubernetes-admin@kubernetes
current-context: kubernetes-admin@kubernetes
`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatalf("write kube config: %v", err)
	}
	if got := kubeConfigServerHostFromPath(configPath); got != "192.0.2.10" {
		t.Fatalf("kubeConfigServerHostFromPath() = %q, want 192.0.2.10", got)
	}
}

func TestResolveWorkspaceStateDefaultsNamespaceToOwner(t *testing.T) {
	ensureStorage()
	runtime, err := resolveWorkspaceState(workspaceUpsertInput{
		Name:     "code1",
		Owner:    "alice",
		Template: "coder-vscode",
	}, nil)
	if err != nil {
		t.Fatalf("resolveWorkspaceState: %v", err)
	}
	if got := runtime.Namespace; got != "alice" {
		t.Fatalf("runtime namespace = %q, want alice", got)
	}
}

func TestResolveWorkspaceStatePrefersExplicitNamespace(t *testing.T) {
	ensureStorage()
	runtime, err := resolveWorkspaceState(workspaceUpsertInput{
		Name:      "code1",
		Owner:     "alice",
		Template:  "coder-vscode",
		Namespace: "team-a",
	}, nil)
	if err != nil {
		t.Fatalf("resolveWorkspaceState: %v", err)
	}
	if got := runtime.Namespace; got != "team-a" {
		t.Fatalf("runtime namespace = %q, want team-a", got)
	}
}

func TestEnsureNamespaceExistsCreatesMissingNamespace(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	if err := ensureNamespaceExists(context.Background(), clientset, "alice"); err != nil {
		t.Fatalf("ensureNamespaceExists: %v", err)
	}
	ns, err := clientset.CoreV1().Namespaces().Get(context.Background(), "alice", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get namespace: %v", err)
	}
	if ns.Name != "alice" {
		t.Fatalf("namespace name = %q, want alice", ns.Name)
	}
	if got := ns.Labels["app.kubernetes.io/managed-by"]; got != "coder-portal" {
		t.Fatalf("namespace managed-by label = %q, want coder-portal", got)
	}
}

func TestResolveWorkspaceServiceHostPrefersEndpointNode(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "node1"},
			Status: corev1.NodeStatus{
				Addresses: []corev1.NodeAddress{
					{Type: corev1.NodeInternalIP, Address: "192.0.2.10"},
				},
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
			},
		},
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "kw3"},
			Status: corev1.NodeStatus{
				Addresses: []corev1.NodeAddress{
					{Type: corev1.NodeInternalIP, Address: "192.0.2.11"},
				},
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
			},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "book-abc", Namespace: "admin"},
			Spec:       corev1.PodSpec{NodeName: "kw3"},
		},
		&corev1.Endpoints{
			ObjectMeta: metav1.ObjectMeta{Name: "book", Namespace: "admin"},
			Subsets: []corev1.EndpointSubset{{
				Addresses: []corev1.EndpointAddress{{
					IP: "10.244.155.19",
					TargetRef: &corev1.ObjectReference{
						Kind:      "Pod",
						Namespace: "admin",
						Name:      "book-abc",
					},
				}},
				Ports: []corev1.EndpointPort{{Port: 80}},
			}},
		},
		&appsv1.Deployment{},
	)

	if got := resolveWorkspaceServiceHost(context.Background(), clientset, "admin", "book"); got != "192.0.2.11" {
		t.Fatalf("resolveWorkspaceServiceHost() = %q, want endpoint node ip 192.0.2.11", got)
	}
}

func TestMatchingReadyNodeHost(t *testing.T) {
	nodes := []corev1.Node{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
				Addresses: []corev1.NodeAddress{
					{Type: corev1.NodeInternalIP, Address: "192.0.2.10"},
					{Type: corev1.NodeExternalIP, Address: "203.0.113.10"},
				},
			},
		},
	}

	if got := matchingReadyNodeHost(nodes, "192.0.2.10"); got != "192.0.2.10" {
		t.Fatalf("matchingReadyNodeHost(internal) = %q, want 192.0.2.10", got)
	}
	if got := matchingReadyNodeHost(nodes, "203.0.113.10"); got != "203.0.113.10" {
		t.Fatalf("matchingReadyNodeHost(external) = %q, want 203.0.113.10", got)
	}
	if got := matchingReadyNodeHost(nodes, "10.0.0.1"); got != "" {
		t.Fatalf("matchingReadyNodeHost(unmatched) = %q, want empty", got)
	}
}

func TestPreferredNodeAddress(t *testing.T) {
	node := corev1.Node{
		Status: corev1.NodeStatus{
			Addresses: []corev1.NodeAddress{
				{Type: corev1.NodeInternalIP, Address: "192.0.2.11"},
				{Type: corev1.NodeExternalIP, Address: "203.0.113.10"},
			},
		},
	}
	if got := preferredNodeAddress(node); got != "203.0.113.10" {
		t.Fatalf("preferredNodeAddress(external) = %q, want 203.0.113.10", got)
	}

	node.Status.Addresses = []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.0.2.11"}}
	if got := preferredNodeAddress(node); got != "192.0.2.11" {
		t.Fatalf("preferredNodeAddress(internal) = %q, want 192.0.2.11", got)
	}
}

func TestWorkspaceServiceTargetCacheLifecycle(t *testing.T) {
	clearWorkspaceServiceTargetCache()
	defer clearWorkspaceServiceTargetCache()

	now := time.Now()
	storeWorkspaceServiceTarget("demo", "http://192.0.2.10:31081", now)

	target, ok := loadCachedWorkspaceServiceTarget("demo", now.Add(time.Second))
	if !ok {
		t.Fatal("expected cached workspace target")
	}
	if got := target.String(); got != "http://192.0.2.10:31081" {
		t.Fatalf("cached target = %q, want http://192.0.2.10:31081", got)
	}

	InvalidateWorkspaceServiceTarget("demo")
	if _, ok := loadCachedWorkspaceServiceTarget("demo", now.Add(time.Second)); ok {
		t.Fatal("expected cached workspace target to be invalidated")
	}
}

func TestWorkspaceServiceTargetCacheExpires(t *testing.T) {
	clearWorkspaceServiceTargetCache()
	defer clearWorkspaceServiceTargetCache()

	now := time.Now()
	storeWorkspaceServiceTarget("demo", "http://192.0.2.10:31081", now)

	if _, ok := loadCachedWorkspaceServiceTarget("demo", now.Add(workspaceServiceTargetCacheTTL+time.Second)); ok {
		t.Fatal("expected cached workspace target to expire")
	}
}
