# Deployment Guide

This guide deploys Nebula to an existing Kubernetes cluster. It assumes you can
run `kubectl` against the target cluster and that the cluster can pull images
from a private registry.

## 1. Prepare local tools

Install these tools on the machine where you will build and deploy:

- Go
- Docker
- make
- kubectl

Verify cluster access:

```sh
kubectl get nodes
```

If you keep the kubeconfig in this repository, place the real file at
`config/config` and use it explicitly:

```sh
KUBECONFIG=./config/config kubectl get nodes
```

See `config/README.md` for details. Do not commit a real kubeconfig.

## 2. Prepare a private image registry

The deployment scripts push images to a registry identified by one IP address.
The default registry port is `5000`.

Set these values once for the commands below:

```sh
export REGISTRY_IP=YOUR_REGISTRY_IP
export REGISTRY_PORT=5000
export REGISTRY="${REGISTRY_IP}:${REGISTRY_PORT}"
```

Make sure Docker can push to the registry and Kubernetes nodes can pull from it.
If the registry is insecure HTTP, configure both Docker and the container runtime
on your Kubernetes nodes to trust that registry.

## 3. Build and push the workspace images

Nebula launches workspace Pods. The default manifest references these images:

- `nebula-code-server:4.115.0-ls332`
- `nebula-nextcloud:33.0.2-ls425`

### code-server

The code-server image expects a VSIX file, but the VSIX itself is not committed
to Git. Read `code-server/download.md`, download the extension, and place it at:

```sh
code-server/openai.chatgpt-0.4.78.vsix
```

Build and push the image:

```sh
REGISTRY_IP="${REGISTRY_IP}" \
REGISTRY_PORT="${REGISTRY_PORT}" \
IMAGE_REPOSITORY=nebula-code-server \
IMAGE_TAG=4.115.0-ls332 \
deploy/doBuild.sh
```

This pushes:

```sh
${REGISTRY}/nebula-code-server:4.115.0-ls332
```

### Nextcloud

Build and push the Nextcloud workspace image:

```sh
IMAGE_NAME="${REGISTRY}/nebula-nextcloud:33.0.2-ls425" \
nextcloud/buildImage.sh

docker push "${REGISTRY}/nebula-nextcloud:33.0.2-ls425"
```

## 4. Configure the Kubernetes manifest

Edit `deploy/nebula.yaml` before deploying.

Set the Nebula application image:

```yaml
image: YOUR_REGISTRY_IP:5000/nebula:YOUR_TAG
```

Set the workspace images:

```yaml
- name: NEBULA_WORKSPACE_CODE_SERVER_IMAGE
  value: "YOUR_REGISTRY_IP:5000/nebula-code-server:4.115.0-ls332"
- name: NEBULA_WORKSPACE_NEXTCLOUD_IMAGE
  value: "YOUR_REGISTRY_IP:5000/nebula-nextcloud:33.0.2-ls425"
```

Set workspace Git identity values for your environment:

```yaml
- name: NEBULA_WORKSPACE_GIT_USER_NAME
  value: "your_name"
- name: NEBULA_WORKSPACE_GIT_USER_EMAIL
  value: "your_email@example.com"
```

The manifest creates:

- Namespace `nebula`
- ServiceAccount `nebula`
- ClusterRole and ClusterRoleBinding for workspace management
- PVC `nebula-data`
- Deployment `nebula`
- NodePort Service `nebula`

Review the RBAC permissions before using this in a shared cluster.

## 5. Build and deploy Nebula

The easiest path is the deployment script:

```sh
REGISTRY_IP="${REGISTRY_IP}" \
REGISTRY_PORT="${REGISTRY_PORT}" \
IMAGE_REPOSITORY=nebula \
IMAGE_TAG="$(date '+%Y%m%d%H%M%S')" \
deploy/doDeploy.sh
```

The script:

1. Runs `make package`
2. Builds the Nebula Docker image from `deploy/Dockerfile`
3. Pushes the image to your private registry
4. Updates `deploy/nebula.yaml` with the new Nebula image
5. Applies `deploy/nebula.yaml` if `kubectl` is available
6. Waits for the `nebula` Deployment rollout

If you prefer to run the steps manually:

```sh
make package
docker build -f deploy/Dockerfile -t "${REGISTRY}/nebula:v1" deploy
docker push "${REGISTRY}/nebula:v1"
```

Then update `deploy/nebula.yaml` so the Nebula container uses that image:

```yaml
image: YOUR_REGISTRY_IP:5000/nebula:v1
```

Apply the manifest:

```sh
kubectl apply -f deploy/nebula.yaml
kubectl rollout status deployment/nebula -n nebula --timeout=180s
```

## 6. Verify the deployment

Check Pods and Services:

```sh
kubectl get pods -n nebula
kubectl get svc -n nebula
```

Read the application logs:

```sh
kubectl logs -n nebula deployment/nebula
```

For a quick local access check, use port-forwarding:

```sh
kubectl port-forward -n nebula svc/nebula 8199:8199
```

Open:

```text
http://localhost:8199
```

The Service is also configured as `NodePort`, so you can expose it through your
cluster's normal ingress, load balancer, or node access pattern.

## 7. Upgrade

Build and push a new Nebula image:

```sh
REGISTRY_IP="${REGISTRY_IP}" \
REGISTRY_PORT="${REGISTRY_PORT}" \
IMAGE_REPOSITORY=nebula \
IMAGE_TAG="$(date '+%Y%m%d%H%M%S')" \
deploy/doDeploy.sh
```

For workspace image changes, rebuild and push the affected workspace image, then
update the corresponding environment variable in `deploy/nebula.yaml` and apply
the manifest again:

```sh
kubectl apply -f deploy/nebula.yaml
kubectl rollout restart deployment/nebula -n nebula
```

## 8. Troubleshooting

If the Nebula Pod cannot pull images, verify that every image in
`deploy/nebula.yaml` uses a registry address reachable from Kubernetes nodes.

If `make package` fails, run the failing command directly:

```sh
go test ./tests -run TestImportSQLiteSchema -count=1
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o bin/linux_amd64/nebula .
```

If code-server image build fails with a missing VSIX file, follow
`code-server/download.md` and download the extension before rebuilding.

If the application starts but workspace creation fails, inspect Nebula logs and
confirm that the `nebula-workspace-manager` ClusterRoleBinding exists:

```sh
kubectl get clusterrolebinding nebula-workspace-manager
kubectl logs -n nebula deployment/nebula
```
