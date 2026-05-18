package coder

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/ioutil"
	"net"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	configService "nebula/app/service/system/config"

	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/util/gconv"
	"gopkg.in/yaml.v2"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var invalidKubeName = regexp.MustCompile(`[^a-z0-9-]+`)

const workspaceServiceTargetCacheTTL = 30 * time.Second

type workspaceServiceTargetCacheEntry struct {
	targetURL string
	expiresAt time.Time
}

var workspaceServiceTargetCache sync.Map

type workspaceUpsertInput struct {
	Name         string
	Owner        string
	Template     string
	Status       string
	StatusClass  string
	LastUsed     string
	Version      string
	Resources    string
	AccessURL    string
	Description  string
	Startup      string
	StartupClass string
	Namespace    string
	CPU          string
	Memory       string
	Uptime       string
}

type workspaceRuntime struct {
	Name          string
	KubeName      string
	AppType       string
	Owner         string
	Template      string
	Status        string
	StatusClass   string
	LastUsed      string
	Version       string
	Resources     string
	AccessURL     string
	Description   string
	StartupStatus string
	StartupClass  string
	Namespace     string
	CPU           string
	Memory        string
	Disk          string
	Uptime        string
	Image         string
	ServiceURL    string
	PublicURL     string
	Bootstrap     string
}

type kubeConfigInfo struct {
	Path           string
	CurrentContext string
	Exists         bool
	Namespace      string
	Mode           string
}

type kubeConfigFile struct {
	CurrentContext string                   `yaml:"current-context"`
	Clusters       []kubeConfigNamedCluster `yaml:"clusters"`
	Contexts       []kubeConfigNamedContext `yaml:"contexts"`
}

type kubeConfigNamedCluster struct {
	Name    string            `yaml:"name"`
	Cluster kubeConfigCluster `yaml:"cluster"`
}

type kubeConfigCluster struct {
	Server string `yaml:"server"`
}

type kubeConfigNamedContext struct {
	Name    string            `yaml:"name"`
	Context kubeConfigContext `yaml:"context"`
}

type kubeConfigContext struct {
	Cluster string `yaml:"cluster"`
}

func resolveWorkspaceState(input workspaceUpsertInput, existing g.Map) (workspaceRuntime, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return workspaceRuntime{}, fmt.Errorf("workspace name cannot be empty")
	}

	templateName := strings.TrimSpace(input.Template)
	if templateName == "" {
		templateName = existingString(existing, "template")
	}
	if templateName == "" {
		return workspaceRuntime{}, fmt.Errorf("template cannot be empty")
	}

	template := getTemplate(templateName)
	appType := normalizeTemplateAppType(templateString(template, "appType"))
	version := normalizeTemplateVersion(appType, firstNonEmpty(strings.TrimSpace(input.Version), templateString(template, "version"), existingString(existing, "version")))
	description := firstNonEmpty(strings.TrimSpace(input.Description), templateString(template, "description"), existingString(existing, "description"), "Webtop instance managed by the portal.")
	bootstrapScript := templateBootstrapScript(template, name, version, description)
	templateCPU := firstNonEmpty(templateString(template, "cpu"), "2")
	templateMemory := firstNonEmpty(templateString(template, "memory"), "4Gi")
	templateDisk := firstNonEmpty(templateString(template, "disk"), "20Gi")
	cluster := kubeConfigSummary()
	owner := firstNonEmpty(strings.TrimSpace(input.Owner), existingString(existing, "owner"), "admin")
	namespace := firstNonEmpty(
		strings.TrimSpace(input.Namespace),
		existingString(existing, "namespace"),
		owner,
		cluster.Namespace,
		"code",
	)
	accessURL := resolveWorkspaceAccessURL(name, namespace, firstNonEmpty(strings.TrimSpace(input.AccessURL), existingString(existing, "accessURL")), appType)
	image := resolveWorkspaceImage(template, version)

	return workspaceRuntime{
		Name:          name,
		KubeName:      sanitizeKubeName(name),
		AppType:       appType,
		Owner:         owner,
		Template:      templateName,
		Status:        firstNonEmpty(strings.TrimSpace(input.Status), existingString(existing, "status"), "Starting"),
		StatusClass:   firstNonEmpty(strings.TrimSpace(input.StatusClass), existingString(existing, "statusClass"), "warning"),
		LastUsed:      firstNonEmpty(strings.TrimSpace(input.LastUsed), existingString(existing, "lastUsed"), "Just now"),
		Version:       version,
		Resources:     firstNonEmpty(strings.TrimSpace(input.Resources), existingString(existing, "resources"), fmt.Sprintf("cpu %s / memory %s / disk %s", templateCPU, templateMemory, templateDisk)),
		AccessURL:     accessURL,
		Description:   description,
		StartupStatus: firstNonEmpty(strings.TrimSpace(input.Startup), existingString(existing, "startupStatus"), "Bootstrap Pending"),
		StartupClass:  firstNonEmpty(strings.TrimSpace(input.StartupClass), existingString(existing, "startupClass"), "warning"),
		Namespace:     sanitizeKubeName(namespace),
		CPU:           firstNonEmpty(strings.TrimSpace(input.CPU), existingString(existing, "cpu"), templateCPU),
		Memory:        firstNonEmpty(strings.TrimSpace(input.Memory), existingString(existing, "memory"), templateMemory),
		Disk:          templateDisk,
		Uptime:        firstNonEmpty(strings.TrimSpace(input.Uptime), existingString(existing, "uptime"), "0m"),
		Image:         image,
		ServiceURL:    serviceURL(sanitizeKubeName(name), namespace, appType),
		Bootstrap:     bootstrapScript,
	}, nil
}

func applyWorkspaceResources(runtime workspaceRuntime) error {
	clientset, err := kubeClientset()
	if err != nil {
		return err
	}

	ctx := context.Background()
	if err := ensureNamespaceExists(ctx, clientset, runtime.Namespace); err != nil {
		return err
	}
	if err := applyWorkspaceSupportResources(ctx, clientset, runtime); err != nil {
		return err
	}

	configMap := buildWorkspaceConfigMap(runtime)
	if err := applyConfigMap(ctx, clientset, configMap); err != nil {
		return err
	}

	service := buildWorkspaceService(runtime)
	if err := applyService(ctx, clientset, service); err != nil {
		return err
	}
	deploymentRuntime, err := resolveDeploymentRuntime(ctx, clientset, runtime, service.Name)
	if err != nil {
		return err
	}

	deployment := buildWorkspaceDeployment(deploymentRuntime)
	if err := applyDeployment(ctx, clientset, deployment); err != nil {
		return err
	}

	return nil
}

func resolveDeploymentRuntime(ctx context.Context, clientset kubernetes.Interface, runtime workspaceRuntime, serviceName string) (workspaceRuntime, error) {
	resolved := runtime
	adapter := templateImageAdapterFor(runtime.AppType)
	switch adapter.publicURLMode {
	case "":
		return resolved, nil
	case "portal":
		resolved.PublicURL = workspacePublicURL(runtime)
		return resolved, nil
	case "portal-or-nodeport":
		if resolved.PublicURL = bookstackAppURL(runtime); resolved.PublicURL != "" {
			return resolved, nil
		}
	case "nodeport":
		if strings.TrimSpace(resolved.PublicURL) != "" {
			return resolved, nil
		}
	}

	publicURL, err := resolveWorkspaceNodePortURL(ctx, clientset, runtime, serviceName)
	if err != nil {
		return resolved, err
	}
	resolved.PublicURL = publicURL
	return resolved, nil
}

func resolveWorkspaceNodePortURL(ctx context.Context, clientset kubernetes.Interface, runtime workspaceRuntime, serviceName string) (string, error) {
	service, err := clientset.CoreV1().Services(runtime.Namespace).Get(ctx, serviceName, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	service, err = ensureWorkspaceServiceExposed(ctx, clientset, service)
	if err != nil {
		return "", err
	}
	host := resolveWorkspaceServiceHost(ctx, clientset, runtime.Namespace, service.Name)
	if host == "" {
		return "", nil
	}
	nodePort := int32(0)
	servicePort, targetPort, _ := workspaceServicePorts(runtime.AppType)
	for _, port := range service.Spec.Ports {
		if port.Port == servicePort || port.TargetPort.IntValue() == int(targetPort) {
			nodePort = port.NodePort
			break
		}
	}
	if nodePort == 0 && len(service.Spec.Ports) > 0 {
		nodePort = service.Spec.Ports[0].NodePort
	}
	if nodePort == 0 {
		return "", nil
	}
	scheme := accessSpec(runtime.AppType).scheme
	if scheme == "" {
		scheme = "http"
	}
	return fmt.Sprintf("%s://%s:%d%s", scheme, host, nodePort, workspacePublicURLPath(runtime.AppType)), nil
}

func workspacePublicURLPath(appType string) string {
	path := strings.TrimSpace(templateImageAdapterFor(appType).publicURLPath)
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return path
}

func ensureNamespaceExists(ctx context.Context, clientset kubernetes.Interface, namespace string) error {
	namespace = sanitizeKubeName(namespace)
	if namespace == "" {
		return fmt.Errorf("workspace namespace cannot be empty")
	}
	client := clientset.CoreV1().Namespaces()
	if _, err := client.Get(ctx, namespace, metav1.GetOptions{}); err == nil {
		return nil
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	_, err := client.Create(ctx, &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": "coder-portal",
			},
		},
	}, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

func deleteWorkspaceResources(runtime workspaceRuntime) error {
	if strings.TrimSpace(runtime.Namespace) == "" {
		return nil
	}

	clientset, err := kubeClientset()
	if err != nil {
		return err
	}

	ctx := context.Background()
	propagation := metav1.DeletePropagationBackground
	opts := metav1.DeleteOptions{PropagationPolicy: &propagation}

	if err := deleteWorkspaceSupportResources(ctx, clientset, runtime, opts); err != nil {
		return err
	}

	if err := clientset.AppsV1().Deployments(runtime.Namespace).Delete(ctx, runtime.KubeName, opts); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := clientset.CoreV1().Services(runtime.Namespace).Delete(ctx, runtime.KubeName, opts); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := clientset.CoreV1().ConfigMaps(runtime.Namespace).Delete(ctx, runtime.KubeName+"-bootstrap", opts); err != nil && !apierrors.IsNotFound(err) {
		return err
	}

	return nil
}

func applyWorkspaceSupportResources(ctx context.Context, clientset *kubernetes.Clientset, runtime workspaceRuntime) error {
	switch normalizeTemplateAppType(runtime.AppType) {
	case "bookstack":
		if err := applyService(ctx, clientset, buildBookstackDatabaseService(runtime)); err != nil {
			return err
		}
		if err := applyDeployment(ctx, clientset, buildBookstackDatabaseDeployment(runtime)); err != nil {
			return err
		}
	}
	return nil
}

func deleteWorkspaceSupportResources(ctx context.Context, clientset *kubernetes.Clientset, runtime workspaceRuntime, opts metav1.DeleteOptions) error {
	switch normalizeTemplateAppType(runtime.AppType) {
	case "bookstack":
		dbName := bookstackDatabaseName(runtime)
		if err := clientset.AppsV1().Deployments(runtime.Namespace).Delete(ctx, dbName, opts); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		if err := clientset.CoreV1().Services(runtime.Namespace).Delete(ctx, dbName, opts); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func buildWorkspaceConfigMap(runtime workspaceRuntime) *corev1.ConfigMap {
	labels := workspaceLabels(runtime)
	data := map[string]string{
		"bootstrap.sh": workspaceBootstrapScript(runtime),
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      runtime.KubeName + "-bootstrap",
			Namespace: runtime.Namespace,
			Labels:    labels,
		},
		Data: data,
	}
}

func buildWorkspaceService(runtime workspaceRuntime) *corev1.Service {
	labels := workspaceLabels(runtime)
	servicePort, targetPort, portName := workspaceServicePorts(runtime.AppType)
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      runtime.KubeName,
			Namespace: runtime.Namespace,
			Labels:    labels,
		},
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeNodePort,
			Selector: labels,
			Ports: []corev1.ServicePort{
				{
					Name:       portName,
					Port:       servicePort,
					TargetPort: intstr.FromInt(int(targetPort)),
				},
			},
		},
	}
}

func buildWorkspaceDeployment(runtime workspaceRuntime) *appsv1.Deployment {
	labels := workspaceLabels(runtime)
	replicas := int32(1)
	containerPort := workspaceContainerPort(runtime.AppType)
	envVars := workspaceEnvVars(runtime)
	initContainers := workspaceInitContainers(runtime)
	volumeMounts := []corev1.VolumeMount{
		{Name: "config", MountPath: "/config"},
		{Name: "bootstrap", MountPath: "/portal-bootstrap"},
	}
	volumes := []corev1.Volume{
		{Name: "config", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{
			Name: "bootstrap",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: runtime.KubeName + "-bootstrap"},
					DefaultMode:          int32Ptr(0755),
				},
			},
		},
	}
	if normalizeTemplateAppType(runtime.AppType) == "nextcloud" {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{Name: "data", MountPath: "/data"})
		volumes = append(volumes, corev1.Volume{
			Name:         "data",
			VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
		})
	}
	var securityContext *corev1.SecurityContext
	if workspaceNeedsDevShm(runtime.AppType) {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{Name: "dshm", MountPath: "/dev/shm"})
		volumes = append(volumes, corev1.Volume{
			Name: "dshm",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory},
			},
		})
	}
	if runtimeFamily(runtime.AppType) == "code-server" {
		securityContext = &corev1.SecurityContext{
			Capabilities: &corev1.Capabilities{Add: []corev1.Capability{"IPC_LOCK"}},
		}
	}
	containers := []corev1.Container{
		{
			Name:  workspaceContainerName(runtime.AppType),
			Image: runtime.Image,
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse(runtime.CPU),
					corev1.ResourceMemory:           resource.MustParse(runtime.Memory),
					corev1.ResourceEphemeralStorage: resource.MustParse(runtime.Disk),
				},
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse(runtime.CPU),
					corev1.ResourceMemory:           resource.MustParse(runtime.Memory),
					corev1.ResourceEphemeralStorage: resource.MustParse(runtime.Disk),
				},
			},
			Env: envVars,
			Ports: []corev1.ContainerPort{
				{Name: "app", ContainerPort: containerPort},
			},
			VolumeMounts:    volumeMounts,
			SecurityContext: securityContext,
			StartupProbe:    workspaceStartupProbe(runtime.AppType),
			ReadinessProbe:  workspaceReadinessProbe(runtime.AppType),
			Lifecycle: &corev1.Lifecycle{
				PostStart: &corev1.Handler{
					Exec: &corev1.ExecAction{
						Command: []string{"/bin/sh", "-lc", "chmod +x /portal-bootstrap/bootstrap.sh && /portal-bootstrap/bootstrap.sh >> /config/portal-bootstrap.log 2>&1 || true"},
					},
				},
			},
		},
	}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      runtime.KubeName,
			Namespace: runtime.Namespace,
			Labels:    labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: labels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					InitContainers: initContainers,
					Containers:     containers,
					Volumes:        volumes,
				},
			},
		},
	}
}

func workspaceNeedsDevShm(appType string) bool {
	return templateImageAdapterFor(appType).needsDevShm
}

func workspaceStartupProbe(appType string) *corev1.Probe {
	adapter := templateImageAdapterFor(appType)
	if strings.TrimSpace(adapter.startupProbe) == "" {
		return nil
	}
	failureThreshold := adapter.startupFailures
	if failureThreshold == 0 {
		failureThreshold = 60
	}
	return &corev1.Probe{
		Handler:             workspaceHTTPProbeHandler(adapter.startupProbe, appType),
		FailureThreshold:    failureThreshold,
		PeriodSeconds:       5,
		TimeoutSeconds:      3,
		InitialDelaySeconds: 5,
	}
}

func workspaceReadinessProbe(appType string) *corev1.Probe {
	adapter := templateImageAdapterFor(appType)
	if strings.TrimSpace(adapter.readinessProbe) == "" {
		return nil
	}
	return &corev1.Probe{
		Handler:             workspaceHTTPProbeHandler(adapter.readinessProbe, appType),
		FailureThreshold:    3,
		PeriodSeconds:       5,
		TimeoutSeconds:      3,
		InitialDelaySeconds: 0,
	}
}

func workspaceHTTPProbeHandler(path string, appType string) corev1.Handler {
	port := intstr.FromInt(int(workspaceContainerPort(appType)))
	scheme := corev1.URISchemeHTTP
	if strings.EqualFold(accessSpec(appType).scheme, "https") {
		scheme = corev1.URISchemeHTTPS
	}
	return corev1.Handler{
		HTTPGet: &corev1.HTTPGetAction{
			Path:   path,
			Port:   port,
			Scheme: scheme,
		},
	}
}

func workspaceInitContainers(runtime workspaceRuntime) []corev1.Container {
	switch normalizeTemplateAppType(runtime.AppType) {
	case "bookstack":
		return []corev1.Container{
			{
				Name:  "wait-for-db",
				Image: "busybox:1.36",
				Command: []string{
					"/bin/sh",
					"-lc",
					fmt.Sprintf("until nc -z %s 3306; do echo 'waiting for %s:3306'; sleep 2; done", bookstackDatabaseName(runtime), bookstackDatabaseName(runtime)),
				},
			},
		}
	default:
		return nil
	}
}

func buildBookstackDatabaseService(runtime workspaceRuntime) *corev1.Service {
	labels := workspaceSupportLabels(runtime, "mariadb")
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      bookstackDatabaseName(runtime),
			Namespace: runtime.Namespace,
			Labels:    labels,
		},
		Spec: corev1.ServiceSpec{
			Selector: labels,
			Ports: []corev1.ServicePort{
				{
					Name:       "mysql",
					Port:       3306,
					TargetPort: intstr.FromInt(3306),
				},
			},
		},
	}
}

func buildBookstackDatabaseDeployment(runtime workspaceRuntime) *appsv1.Deployment {
	labels := workspaceSupportLabels(runtime, "mariadb")
	replicas := int32(1)
	cfg := bookstackSupportConfig(runtime)
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      bookstackDatabaseName(runtime),
			Namespace: runtime.Namespace,
			Labels:    labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "mariadb",
							Image: "lscr.io/linuxserver/mariadb:latest",
							Env: []corev1.EnvVar{
								{Name: "PUID", Value: "1000"},
								{Name: "PGID", Value: "1000"},
								{Name: "TZ", Value: "Asia/Shanghai"},
								{Name: "MYSQL_ROOT_PASSWORD", Value: cfg.DatabaseRootPassword},
								{Name: "MYSQL_DATABASE", Value: cfg.DatabaseName},
								{Name: "MYSQL_USER", Value: cfg.DatabaseUser},
								{Name: "MYSQL_PASSWORD", Value: cfg.DatabasePassword},
								{Name: "CLI_OPTS", Value: "--bind-address=0.0.0.0 --port=3306"},
							},
							Ports: []corev1.ContainerPort{
								{Name: "mysql", ContainerPort: 3306},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:              resource.MustParse("250m"),
									corev1.ResourceMemory:           resource.MustParse("512Mi"),
									corev1.ResourceEphemeralStorage: resource.MustParse("5Gi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:              resource.MustParse("1"),
									corev1.ResourceMemory:           resource.MustParse("1Gi"),
									corev1.ResourceEphemeralStorage: resource.MustParse("10Gi"),
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "config", MountPath: "/config"},
							},
						},
					},
					Volumes: []corev1.Volume{
						{Name: "config", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					},
				},
			},
		},
	}
}

func applyConfigMap(ctx context.Context, clientset *kubernetes.Clientset, desired *corev1.ConfigMap) error {
	client := clientset.CoreV1().ConfigMaps(desired.Namespace)
	current, err := client.Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		_, err = client.Create(ctx, desired, metav1.CreateOptions{})
		return err
	}
	if err != nil {
		return err
	}
	desired.ResourceVersion = current.ResourceVersion
	_, err = client.Update(ctx, desired, metav1.UpdateOptions{})
	return err
}

func applyService(ctx context.Context, clientset *kubernetes.Clientset, desired *corev1.Service) error {
	client := clientset.CoreV1().Services(desired.Namespace)
	current, err := client.Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		_, err = client.Create(ctx, desired, metav1.CreateOptions{})
		return err
	}
	if err != nil {
		return err
	}
	desired.ResourceVersion = current.ResourceVersion
	desired.Spec.ClusterIP = current.Spec.ClusterIP
	desired.Spec.HealthCheckNodePort = current.Spec.HealthCheckNodePort
	if len(desired.Spec.Ports) == len(current.Spec.Ports) {
		for i := range desired.Spec.Ports {
			desired.Spec.Ports[i].NodePort = current.Spec.Ports[i].NodePort
		}
	}
	_, err = client.Update(ctx, desired, metav1.UpdateOptions{})
	return err
}

func applyDeployment(ctx context.Context, clientset kubernetes.Interface, desired *appsv1.Deployment) error {
	client := clientset.AppsV1().Deployments(desired.Namespace)
	current, err := client.Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		_, err = client.Create(ctx, desired, metav1.CreateOptions{})
		return err
	}
	if err != nil {
		return err
	}
	if deploymentSelectorChanged(current, desired) {
		return recreateDeployment(ctx, clientset, desired)
	}
	desired.ResourceVersion = current.ResourceVersion
	_, err = client.Update(ctx, desired, metav1.UpdateOptions{})
	if apierrors.IsInvalid(err) && deploymentSelectorChanged(current, desired) {
		return recreateDeployment(ctx, clientset, desired)
	}
	return err
}

func deploymentSelectorChanged(current, desired *appsv1.Deployment) bool {
	if current == nil || desired == nil {
		return false
	}
	return !reflect.DeepEqual(current.Spec.Selector, desired.Spec.Selector)
}

func recreateDeployment(ctx context.Context, clientset kubernetes.Interface, desired *appsv1.Deployment) error {
	client := clientset.AppsV1().Deployments(desired.Namespace)
	propagation := metav1.DeletePropagationForeground
	if err := client.Delete(ctx, desired.Name, metav1.DeleteOptions{PropagationPolicy: &propagation}); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := client.Get(ctx, desired.Name, metav1.GetOptions{}); apierrors.IsNotFound(err) {
			_, err = client.Create(ctx, desired, metav1.CreateOptions{})
			return err
		} else if err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting to recreate deployment %s/%s", desired.Namespace, desired.Name)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func workspaceLabels(runtime workspaceRuntime) map[string]string {
	appName := normalizeTemplateAppType(runtime.AppType)
	if appName == "" {
		appName = "webtop"
	}
	return map[string]string{
		"app.kubernetes.io/name":       appName,
		"app.kubernetes.io/instance":   runtime.KubeName,
		"app.kubernetes.io/managed-by": "coder-portal",
	}
}

func workspaceSupportLabels(runtime workspaceRuntime, component string) map[string]string {
	component = sanitizeKubeName(component)
	if component == "" {
		component = "support"
	}
	return map[string]string{
		"app.kubernetes.io/name":       component,
		"app.kubernetes.io/instance":   runtime.KubeName,
		"app.kubernetes.io/component":  component,
		"app.kubernetes.io/managed-by": "coder-portal",
	}
}

func workspaceSelectorLabels(name string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/instance":   sanitizeKubeName(name),
		"app.kubernetes.io/managed-by": "coder-portal",
	}
}

func kubeClientset() (*kubernetes.Clientset, error) {
	cfg, err := kubeRESTConfig()
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(cfg)
}

func kubeRESTConfig() (*rest.Config, error) {
	kube := kubeConfigSummary()
	if kube.Mode == "in-cluster serviceaccount" {
		return rest.InClusterConfig()
	}
	if kube.Exists && kube.Path != "" {
		return clientcmd.BuildConfigFromFlags("", kube.Path)
	}
	return nil, fmt.Errorf("kubernetes config not found")
}

func resolveAccessURL(name, namespace, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.Contains(raw, ".svc.cluster.local") {
		return raw
	}
	return workspaceAccessURL(name)
}

func resolveWorkspaceAccessURL(name, namespace, raw, appType string) string {
	if workspaceUsesPortalAccessURL(appType) {
		return workspaceAccessURL(name)
	}
	return resolveAccessURL(name, namespace, raw)
}

func serviceURL(name, namespace, appType string) string {
	spec := accessSpec(appType)
	return fmt.Sprintf("%s://%s.%s.svc.cluster.local:%d", spec.scheme, name, namespace, spec.port)
}

func workspaceAccessURL(name string) string {
	return "/coder/open/" + url.PathEscape(strings.TrimSpace(name)) + "/"
}

func workspaceUsesPortalAccessURL(appType string) bool {
	switch normalizeTemplateAppType(appType) {
	case "changedetection.io", "calibre-web", "mstream":
		return true
	default:
		return false
	}
}

func WorkspaceServiceTarget(name string) (*url.URL, error) {
	name = strings.TrimSpace(name)
	workspace := GetWorkspace(name)
	if workspace == nil {
		return nil, fmt.Errorf("workspace not found")
	}
	if target, ok := loadCachedWorkspaceServiceTarget(name, time.Now()); ok {
		return target, nil
	}
	namespace := firstNonEmpty(gconv.String(workspace["namespace"]), kubeConfigSummary().Namespace, "code")
	clientset, err := kubeClientset()
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	service, err := clientset.CoreV1().Services(namespace).Get(ctx, sanitizeKubeName(strings.TrimSpace(name)), metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	service, err = ensureWorkspaceServiceExposed(ctx, clientset, service)
	if err != nil {
		return nil, err
	}

	host := resolveWorkspaceServiceHost(ctx, clientset, namespace, service.Name)
	if host == "" {
		g.Log().Warningf("workspace proxy target resolution failed: workspace=%s namespace=%s service=%s reason=no-host", name, namespace, service.Name)
		return nil, fmt.Errorf("no reachable kubernetes node address found")
	}

	nodePort := int32(0)
	targetTemplate := getTemplate(gconv.String(workspace["template"]))
	appType := normalizeTemplateAppType(templateString(targetTemplate, "appType"))
	servicePort, targetPort, _ := workspaceServicePorts(appType)
	for _, port := range service.Spec.Ports {
		if port.Port == servicePort || port.TargetPort.IntValue() == int(targetPort) {
			nodePort = port.NodePort
			break
		}
	}
	if nodePort == 0 && len(service.Spec.Ports) > 0 {
		nodePort = service.Spec.Ports[0].NodePort
	}
	if nodePort == 0 {
		g.Log().Warningf("workspace proxy target resolution failed: workspace=%s namespace=%s service=%s host=%s reason=no-nodeport", name, namespace, service.Name, host)
		return nil, fmt.Errorf("workspace service is not exposed with a node port")
	}

	scheme := accessSpec(appType).scheme
	if scheme == "" {
		scheme = "http"
	}
	target := fmt.Sprintf("%s://%s:%d", scheme, host, nodePort)
	storeWorkspaceServiceTarget(name, target, time.Now())
	g.Log().Infof("....................................workspace proxy target resolved: workspace=%s namespace=%s service=%s appType=%s host=%s servicePort=%d targetPort=%d nodePort=%d target=%s", name, namespace, service.Name, appType, host, servicePort, targetPort, nodePort, target)
	return url.Parse(target)
}

func InvalidateWorkspaceServiceTarget(name string) {
	key := workspaceServiceTargetCacheKey(name)
	if key == "" {
		return
	}
	workspaceServiceTargetCache.Delete(key)
}

func workspaceServiceTargetCacheKey(name string) string {
	return strings.TrimSpace(name)
}

func loadCachedWorkspaceServiceTarget(name string, now time.Time) (*url.URL, bool) {
	key := workspaceServiceTargetCacheKey(name)
	if key == "" {
		return nil, false
	}
	raw, ok := workspaceServiceTargetCache.Load(key)
	if !ok {
		return nil, false
	}
	entry, ok := raw.(workspaceServiceTargetCacheEntry)
	if !ok || entry.targetURL == "" || !entry.expiresAt.After(now) {
		workspaceServiceTargetCache.Delete(key)
		return nil, false
	}
	target, err := url.Parse(entry.targetURL)
	if err != nil {
		workspaceServiceTargetCache.Delete(key)
		return nil, false
	}
	return target, true
}

func storeWorkspaceServiceTarget(name string, targetURL string, now time.Time) {
	key := workspaceServiceTargetCacheKey(name)
	targetURL = strings.TrimSpace(targetURL)
	if key == "" || targetURL == "" {
		return
	}
	workspaceServiceTargetCache.Store(key, workspaceServiceTargetCacheEntry{
		targetURL: targetURL,
		expiresAt: now.Add(workspaceServiceTargetCacheTTL),
	})
}

func clearWorkspaceServiceTargetCache() {
	workspaceServiceTargetCache.Range(func(key, _ interface{}) bool {
		workspaceServiceTargetCache.Delete(key)
		return true
	})
}

func resolveWorkspaceServiceHost(ctx context.Context, clientset kubernetes.Interface, namespace, serviceName string) string {
	if host := endpointNodeHost(ctx, clientset, namespace, serviceName); host != "" {
		return host
	}
	if host := kubeConfigServerHostFromPath("config/config"); host != "" {
		return host
	}
	if host := resolveWorkspaceNodeHost(clientset); host != "" {
		return host
	}
	return kubeAPIServerHost()
}

func endpointNodeHost(ctx context.Context, clientset kubernetes.Interface, namespace, serviceName string) string {
	if strings.TrimSpace(namespace) == "" || strings.TrimSpace(serviceName) == "" {
		return ""
	}
	endpoints, err := clientset.CoreV1().Endpoints(namespace).Get(ctx, serviceName, metav1.GetOptions{})
	if err != nil {
		return ""
	}
	for _, subset := range endpoints.Subsets {
		for _, address := range subset.Addresses {
			if address.TargetRef == nil || !strings.EqualFold(address.TargetRef.Kind, "Pod") || strings.TrimSpace(address.TargetRef.Name) == "" {
				continue
			}
			pod, err := clientset.CoreV1().Pods(namespace).Get(ctx, address.TargetRef.Name, metav1.GetOptions{})
			if err != nil || strings.TrimSpace(pod.Spec.NodeName) == "" {
				continue
			}
			node, err := clientset.CoreV1().Nodes().Get(ctx, pod.Spec.NodeName, metav1.GetOptions{})
			if err != nil {
				continue
			}
			if host := preferredNodeAddress(*node); host != "" {
				return host
			}
		}
	}
	return ""
}

func resolveWorkspaceImage(template g.Map, version string) string {
	appType := normalizeTemplateAppType(templateString(template, "appType"))
	repo := strings.TrimSpace(templateString(template, "imageRepo"))
	if appType == "nextcloud" {
		defaultRepo := defaultTemplateImageRepo(appType)
		if repo == "" || repo == "lscr.io/linuxserver/nextcloud" {
			repo = defaultRepo
		}
	}
	if repo == "" {
		repo = "lscr.io/linuxserver/webtop"
	}
	version = strings.TrimSpace(version)
	if repo == "" || version == "" {
		return repo
	}
	if strings.Contains(repo, "@sha256:") {
		return repo
	}
	if lastColon, lastSlash := strings.LastIndex(repo, ":"), strings.LastIndex(repo, "/"); lastColon > lastSlash {
		return repo
	}
	return repo + ":" + version
}

func workspaceContainerName(appType string) string {
	name := sanitizeKubeName(normalizeTemplateAppType(appType))
	if name == "" {
		return "workspace"
	}
	return name
}

func buildBootstrapScript(name, version, description string) string {
	distroCmd := `echo "No package bootstrap profile matched."`
	lower := strings.ToLower(version)
	switch {
	case strings.Contains(lower, "ubuntu"), strings.Contains(lower, "jammy"), strings.Contains(lower, "debian"):
		distroCmd = `command -v apt-get >/dev/null 2>&1 && apt-get update && apt-get install -y curl jq git fonts-noto-cjk || true`
	case strings.Contains(lower, "fedora"):
		distroCmd = `command -v dnf >/dev/null 2>&1 && dnf install -y curl jq git google-noto-sans-cjk-fonts || true`
	case strings.Contains(lower, "arch"):
		distroCmd = `command -v pacman >/dev/null 2>&1 && pacman -Sy --noconfirm curl jq git noto-fonts-cjk || true`
	}

	safeDescription := strings.ReplaceAll(description, `"`, `'`)
	return strings.Join([]string{
		"#!/bin/sh",
		"set -e",
		"mkdir -p /config/portal /config/Desktop /config/.config",
		fmt.Sprintf("printf 'workspace=%s\\nversion=%s\\ndescription=%s\\n' > /config/portal/portal.env", sanitizeKubeName(name), version, safeDescription),
		distroCmd,
		"printf '[Desktop Entry]\\nType=Link\\nName=Portal\\nURL=/\\n' > /config/Desktop/Portal.desktop",
		"printf 'portal bootstrap completed at %s\\n' \"$(date -Iseconds)\" >> /config/portal/bootstrap-history.log",
	}, "\n")
}

func templateBootstrapScript(template g.Map, name, version, description string) string {
	if script := strings.TrimSpace(templateString(template, "initScript")); script != "" {
		return normalizeInitScript(script)
	}
	return normalizeInitScript(buildBootstrapScript(name, version, description))
}

func normalizeInitScript(script string) string {
	script = strings.TrimSpace(script)
	if script == "" {
		return "#!/bin/sh\nset -e\n"
	}
	if strings.HasPrefix(script, "#!") {
		return script + "\n"
	}
	return "#!/bin/sh\nset -e\n" + script + "\n"
}

func sanitizeKubeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", "-")
	value = invalidKubeName.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	if value == "" {
		return "webtop"
	}
	if len(value) > 63 {
		value = value[:63]
		value = strings.Trim(value, "-")
	}
	if value == "" {
		return "webtop"
	}
	return value
}

func firstExistingPath(paths ...string) string {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

func templateString(item g.Map, key string) string {
	if item == nil {
		return ""
	}
	return gconv.String(item[key])
}

func existingString(item g.Map, key string) string {
	if item == nil {
		return ""
	}
	return gconv.String(item[key])
}

func kubeConfigSummary() kubeConfigInfo {
	home, err := os.UserHomeDir()
	if err != nil {
		return kubeConfigInfo{
			Path:           "config/config",
			CurrentContext: "Unavailable",
			Exists:         false,
			Namespace:      "code",
			Mode:           "unavailable",
		}
	}

	if inCluster := inClusterInfo(); inCluster.Exists {
		return inCluster
	}

	path := firstExistingPath(
		home+"/.kube/config",
		"config/config",
	)
	info := kubeConfigInfo{
		Path:           path,
		CurrentContext: "Unavailable",
		Exists:         false,
		Namespace:      "code",
		Mode:           "kubeconfig",
	}

	content, err := ioutil.ReadFile(path)
	if err != nil {
		return info
	}

	info.Exists = true

	var cfg kubeConfigFile
	if err := yaml.Unmarshal(content, &cfg); err == nil && strings.TrimSpace(cfg.CurrentContext) != "" {
		info.CurrentContext = cfg.CurrentContext
		return info
	}

	info.CurrentContext = "Configured"
	return info
}

func inClusterInfo() kubeConfigInfo {
	namespaceBytes, namespaceErr := ioutil.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
	tokenInfo, tokenErr := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token")
	host := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST"))
	port := firstNonEmpty(strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_PORT_HTTPS")), strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_PORT")))
	if namespaceErr != nil || tokenErr != nil || tokenInfo == nil || host == "" || port == "" {
		return kubeConfigInfo{}
	}

	return kubeConfigInfo{
		Path:           "/var/run/secrets/kubernetes.io/serviceaccount",
		CurrentContext: "in-cluster",
		Exists:         true,
		Namespace:      firstNonEmpty(strings.TrimSpace(string(namespaceBytes)), "code"),
		Mode:           "in-cluster serviceaccount",
	}
}

func int32Ptr(value int32) *int32 {
	return &value
}

func resolveWorkspaceNodeHost(clientset kubernetes.Interface) string {
	ctx := context.Background()
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err == nil {
		if host := matchingReadyNodeHost(nodes.Items, kubeAPIServerHost()); host != "" {
			return host
		}
		for _, node := range nodes.Items {
			if !nodeReady(node) {
				continue
			}
			if host := preferredNodeAddress(node); host != "" {
				return host
			}
		}
	}
	return kubeAPIServerHost()
}

func preferredNodeAddress(node corev1.Node) string {
	if host := nodeAddress(node, corev1.NodeExternalIP); host != "" {
		return host
	}
	return nodeAddress(node, corev1.NodeInternalIP)
}

func matchingReadyNodeHost(nodes []corev1.Node, host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	for _, node := range nodes {
		if !nodeReady(node) {
			continue
		}
		for _, address := range node.Status.Addresses {
			if strings.TrimSpace(address.Address) == host {
				return host
			}
		}
	}
	return ""
}

func nodeReady(node corev1.Node) bool {
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func nodeAddress(node corev1.Node, addressType corev1.NodeAddressType) string {
	for _, address := range node.Status.Addresses {
		if address.Type == addressType && strings.TrimSpace(address.Address) != "" {
			return strings.TrimSpace(address.Address)
		}
	}
	return ""
}

func kubeAPIServerHost() string {
	if host := kubeConfigServerHostFromPath("config/config"); host != "" {
		return host
	}
	cfg, err := kubeRESTConfig()
	if err != nil || strings.TrimSpace(cfg.Host) == "" {
		return ""
	}
	parsed, err := url.Parse(cfg.Host)
	if err != nil {
		return ""
	}
	host := parsed.Hostname()
	if host == "" {
		host = parsed.Host
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return strings.TrimSpace(host)
}

func kubeConfigServerHostFromPath(path string) string {
	content, err := ioutil.ReadFile(path)
	if err != nil {
		return ""
	}

	var cfg kubeConfigFile
	if err := yaml.Unmarshal(content, &cfg); err != nil {
		return ""
	}

	clusterName := ""
	currentContext := strings.TrimSpace(cfg.CurrentContext)
	for _, item := range cfg.Contexts {
		if strings.TrimSpace(item.Name) == currentContext {
			clusterName = strings.TrimSpace(item.Context.Cluster)
			break
		}
	}
	if clusterName != "" {
		for _, item := range cfg.Clusters {
			if strings.TrimSpace(item.Name) == clusterName {
				return parseConfigServerHost(item.Cluster.Server)
			}
		}
	}
	for _, item := range cfg.Clusters {
		if host := parseConfigServerHost(item.Cluster.Server); host != "" {
			return host
		}
	}
	return ""
}

func parseConfigServerHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := parsed.Hostname()
	if host == "" {
		host = parsed.Host
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return strings.TrimSpace(host)
}

func workspaceEnvVars(runtime workspaceRuntime) []corev1.EnvVar {
	env := []corev1.EnvVar{
		{Name: "PUID", Value: "1000"},
		{Name: "PGID", Value: "1000"},
		{Name: "TZ", Value: "Asia/Shanghai"},
		{Name: "LANG", Value: "zh_CN.UTF-8"},
		{Name: "LANGUAGE", Value: "zh_CN:zh"},
		{Name: "LC_ALL", Value: "zh_CN.UTF-8"},
		{Name: "TITLE", Value: runtime.Name},
	}
	if runtimeFamily(runtime.AppType) == "code-server" {
		env = append(env,
			corev1.EnvVar{Name: "DEFAULT_WORKSPACE", Value: "/config/workspace"},
			corev1.EnvVar{Name: "START_DOCKER", Value: "false"},
		)
		if gitUser := strings.TrimSpace(os.Getenv("NEBULA_WORKSPACE_GIT_USER_NAME")); gitUser != "" {
			env = append(env, corev1.EnvVar{Name: "NEBULA_GIT_USER_NAME", Value: gitUser})
		}
		if gitEmail := strings.TrimSpace(os.Getenv("NEBULA_WORKSPACE_GIT_USER_EMAIL")); gitEmail != "" {
			env = append(env, corev1.EnvVar{Name: "NEBULA_GIT_USER_EMAIL", Value: gitEmail})
		}
		return env
	}
	env = append(env, corev1.EnvVar{Name: "CUSTOM_USER", Value: runtime.Owner})
	switch normalizeTemplateAppType(runtime.AppType) {
	case "bookstack":
		cfg := bookstackSupportConfig(runtime)
		env = append(env,
			corev1.EnvVar{Name: "APP_LANG", Value: "zh_CN"},
			corev1.EnvVar{Name: "APP_KEY", Value: cfg.AppKey},
			corev1.EnvVar{Name: "APP_URL", Value: cfg.AppURL},
			corev1.EnvVar{Name: "APP_PROXIES", Value: "*"},
			corev1.EnvVar{Name: "DB_HOST", Value: cfg.DatabaseHost},
			corev1.EnvVar{Name: "DB_PORT", Value: "3306"},
			corev1.EnvVar{Name: "DB_DATABASE", Value: cfg.DatabaseName},
			corev1.EnvVar{Name: "DB_USERNAME", Value: cfg.DatabaseUser},
			corev1.EnvVar{Name: "DB_PASSWORD", Value: cfg.DatabasePassword},
		)
	case "changedetection.io":
		if publicURL := strings.TrimSpace(workspacePublicURL(runtime)); publicURL != "" {
			env = append(env, corev1.EnvVar{Name: "BASE_URL", Value: strings.TrimRight(publicURL, "/")})
		}
	case "nextcloud":
		trustedDomains := nextcloudTrustedDomains(runtime)
		env = append(env,
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_ADMIN_USER", Value: "admin"},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_ADMIN_PASSWORD", Value: "__REPLACE_WITH_NEXTCLOUD_ADMIN_PASSWORD__"},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_DB_NAME", Value: "nextcloud"},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_DATA_DIR", Value: "/data"},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_WEBROOT", Value: strings.TrimRight(workspaceAccessURL(runtime.Name), "/")},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_TRUSTED_DOMAINS", Value: strings.Join(trustedDomains, ",")},
			corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_TRUSTED_PROXIES", Value: "127.0.0.1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1"},
		)
		if publicURL := strings.TrimSpace(workspacePublicURL(runtime)); publicURL != "" {
			if parsed, err := url.Parse(publicURL); err == nil && parsed.Host != "" {
				env = append(env,
					corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_OVERWRITEHOST", Value: parsed.Host},
					corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_OVERWRITECLIURL", Value: strings.TrimRight(publicURL, "/")},
				)
				if parsed.Scheme != "" {
					env = append(env, corev1.EnvVar{Name: "NEBULA_NEXTCLOUD_OVERWRITEPROTOCOL", Value: parsed.Scheme})
				}
			}
		}
	}
	return env
}

func nextcloudTrustedDomains(runtime workspaceRuntime) []string {
	domains := []string{"localhost", "127.0.0.1", "::1"}
	if publicURL := strings.TrimSpace(workspacePublicURL(runtime)); publicURL != "" {
		if parsed, err := url.Parse(publicURL); err == nil && strings.TrimSpace(parsed.Host) != "" {
			domains = appendCSVUnique(domains, parsed.Host)
		}
	}
	if extra := strings.TrimSpace(os.Getenv("NEBULA_WORKSPACE_NEXTCLOUD_TRUSTED_DOMAINS")); extra != "" {
		domains = appendCSVUnique(domains, extra)
	}
	return domains
}

func appendCSVUnique(values []string, raw string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values)+4)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}

type bookstackConfig struct {
	AppKey               string
	AppURL               string
	DatabaseHost         string
	DatabaseName         string
	DatabaseUser         string
	DatabasePassword     string
	DatabaseRootPassword string
}

func workspaceBootstrapScript(runtime workspaceRuntime) string {
	script := strings.TrimRight(runtime.Bootstrap, "\n") + "\n"
	if extra := workspaceAppBootstrapScript(runtime); extra != "" {
		script += "\n" + extra
	}
	return script
}

func workspaceAppBootstrapScript(runtime workspaceRuntime) string {
	switch normalizeTemplateAppType(runtime.AppType) {
	case "nextcloud":
		return nextcloudBootstrapScript(runtime)
	default:
		return ""
	}
}

func nextcloudBootstrapScript(runtime workspaceRuntime) string {
	lines := []string{
		"if ! command -v occ >/dev/null 2>&1; then",
		`  echo "nextcloud bootstrap skipped: occ not found"`,
		"  exit 0",
		"fi",
		"mkdir -p /data",
		"tries=0",
		"until occ status >/dev/null 2>&1; do",
		"  tries=$((tries+1))",
		"  if [ \"$tries\" -ge 60 ]; then",
		`    echo "nextcloud bootstrap skipped: occ not ready"`,
		"    exit 0",
		"  fi",
		"  sleep 2",
		"done",
		`if ! occ status --output=json 2>/dev/null | grep -q '"installed":true'; then`,
		`  occ maintenance:install --database sqlite --database-name nextcloud --admin-user admin --admin-pass admin --data-dir /data`,
		"fi",
		fmt.Sprintf(`occ config:system:set overwritewebroot --value=%q`, strings.TrimRight(workspaceAccessURL(runtime.Name), "/")),
		fmt.Sprintf(`occ config:system:set htaccess.RewriteBase --value=%q`, strings.TrimRight(workspaceAccessURL(runtime.Name), "/")),
		"occ maintenance:update:htaccess || true",
	}

	if publicURL := strings.TrimSpace(workspacePublicURL(runtime)); publicURL != "" {
		if parsed, err := url.Parse(publicURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			lines = append(lines,
				fmt.Sprintf(`occ config:system:set overwritehost --value=%q`, parsed.Host),
				fmt.Sprintf(`occ config:system:set overwriteprotocol --value=%q`, parsed.Scheme),
				fmt.Sprintf(`occ config:system:set overwrite.cli.url --value=%q`, strings.TrimRight(publicURL, "/")),
				fmt.Sprintf(`occ config:system:set trusted_domains 1 --value=%q`, parsed.Host),
			)
		}
	}

	return strings.Join(lines, "\n")
}

func bookstackDatabaseName(runtime workspaceRuntime) string {
	return runtime.KubeName + "-db"
}

func bookstackSupportConfig(runtime workspaceRuntime) bookstackConfig {
	sum := sha256.Sum256([]byte(runtime.Namespace + "/" + runtime.KubeName + "/bookstack"))
	rootSum := sha256.Sum256([]byte(runtime.Namespace + "/" + runtime.KubeName + "/bookstack/root"))
	appURL := bookstackAppURL(runtime)
	return bookstackConfig{
		AppKey:               "base64:" + base64.StdEncoding.EncodeToString(sum[:]),
		AppURL:               appURL,
		DatabaseHost:         bookstackDatabaseName(runtime),
		DatabaseName:         "bookstack",
		DatabaseUser:         "bookstack",
		DatabasePassword:     hex.EncodeToString(sum[:16]),
		DatabaseRootPassword: hex.EncodeToString(rootSum[:16]),
	}
}

func bookstackAppURL(runtime workspaceRuntime) string {
	if raw := strings.TrimSpace(runtime.PublicURL); raw != "" {
		return strings.TrimRight(raw, "/")
	}
	base := strings.TrimSpace(safePortalBaseURL())
	if base == "" || strings.EqualFold(base, "Not configured") {
		return ""
	}
	path := workspaceAccessURL(runtime.Name)
	base = strings.TrimRight(base, "/")
	return base + path
}

func workspacePublicURL(runtime workspaceRuntime) string {
	if raw := strings.TrimSpace(runtime.PublicURL); raw != "" {
		return strings.TrimRight(raw, "/")
	}
	if base := strings.TrimSpace(safePortalBaseURL()); base != "" && !strings.EqualFold(base, "Not configured") {
		return strings.TrimRight(base, "/") + workspaceAccessURL(runtime.Name)
	}
	if workspaceUsesPortalAccessURL(runtime.AppType) {
		return workspaceAccessURL(runtime.Name)
	}
	return ""
}

func safePortalBaseURL() (base string) {
	defer func() {
		if recover() != nil {
			base = ""
		}
	}()
	raw := strings.TrimSpace(configService.GetOssUrl())
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	switch host {
	case "", "example.com", "www.example.com":
		return ""
	}
	return strings.TrimRight(parsed.String(), "/")
}

func workspaceContainerPort(appType string) int32 {
	return accessSpec(appType).port
}

func workspaceServicePorts(appType string) (servicePort int32, targetPort int32, portName string) {
	spec := accessSpec(appType)
	portName = "http"
	if spec.scheme == "https" {
		portName = "https"
	}
	return spec.port, spec.port, portName
}

func ensureWorkspaceServiceExposed(ctx context.Context, clientset kubernetes.Interface, service *corev1.Service) (*corev1.Service, error) {
	if service == nil {
		return nil, fmt.Errorf("workspace service not found")
	}
	hasNodePort := false
	for _, port := range service.Spec.Ports {
		if port.NodePort > 0 {
			hasNodePort = true
			break
		}
	}
	if service.Spec.Type == corev1.ServiceTypeNodePort && hasNodePort {
		return service, nil
	}

	clone := service.DeepCopy()
	clone.Spec.Type = corev1.ServiceTypeNodePort
	updated, err := clientset.CoreV1().Services(service.Namespace).Update(ctx, clone, metav1.UpdateOptions{})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func syncWorkspaceRuntimeState(workspace g.Map) g.Map {
	clientset, err := kubeClientset()
	if err != nil || workspace == nil {
		return workspace
	}

	namespace := gconv.String(workspace["namespace"])
	name := sanitizeKubeName(gconv.String(workspace["name"]))
	if namespace == "" || name == "" {
		return workspace
	}

	ctx := context.Background()
	deployment, err := clientset.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		workspace["status"] = "Stopped"
		workspace["statusClass"] = "default"
		workspace["startupStatus"] = "Deployment Missing"
		workspace["startupClass"] = "default"
		workspace["uptime"] = "0m"
		return workspace
	}
	if err != nil {
		return workspace
	}

	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labels.SelectorFromSet(workspaceSelectorLabels(name)).String(),
	})
	if err != nil {
		return workspace
	}

	status := "Starting"
	statusClass := "warning"
	startupStatus := "Bootstrap Pending"
	startupClass := "warning"
	uptime := gconv.String(workspace["uptime"])

	if deployment.Status.ReadyReplicas > 0 {
		status = "Running"
		statusClass = "success"
		startupStatus = "Bootstrap Ready"
		startupClass = "primary"
	}

	for _, pod := range pods.Items {
		switch pod.Status.Phase {
		case corev1.PodRunning:
			status = "Running"
			statusClass = "success"
			startupStatus = "Bootstrap Ready"
			startupClass = "primary"
		case corev1.PodPending:
			status = "Starting"
			statusClass = "warning"
			startupStatus = "Container Pending"
			startupClass = "warning"
		case corev1.PodFailed:
			status = "Failed"
			statusClass = "warning"
			startupStatus = "Pod Failed"
			startupClass = "warning"
		case corev1.PodSucceeded:
			status = "Stopped"
			statusClass = "default"
			startupStatus = "Completed"
			startupClass = "default"
		}

		if pod.Status.StartTime != nil {
			uptime = humanDuration(time.Since(pod.Status.StartTime.Time))
			break
		}
	}

	workspace["status"] = status
	workspace["statusClass"] = statusClass
	workspace["startupStatus"] = startupStatus
	workspace["startupClass"] = startupClass
	if uptime != "" {
		workspace["uptime"] = uptime
	}
	appType := normalizeTemplateAppType(gconv.String(workspace["appType"]))
	if templateImageAdapterFor(appType).directAccessURL {
		runtime := workspaceRuntime{
			Name:      gconv.String(workspace["name"]),
			KubeName:  name,
			Namespace: namespace,
			AppType:   appType,
		}
		if publicURL, err := resolveWorkspaceNodePortURL(ctx, clientset, runtime, name); err == nil && strings.TrimSpace(publicURL) != "" {
			workspace["accessURL"] = publicURL
		}
	}
	return workspace
}

func humanDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		return fmt.Sprintf("%dh %dm", h, m)
	}
	day := int(d.Hours()) / 24
	h := int(d.Hours()) % 24
	return fmt.Sprintf("%dd %dh", day, h)
}
