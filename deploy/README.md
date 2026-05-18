# Nebula Deployment Package

Build the deploy package and image from the repository root:

```sh
make package
make docker-build IMAGE=nebula:v1
```

```sh
docker build -t nebula:v1 .
docker save -o nebula-v1.tar nebula:v1
```

`make package` stages the Nebula binary and runtime assets into `deploy/package/`. `make docker-build` uses `deploy/` as the Docker build context.

Deploy Nebula to Kubernetes:

```sh
kubectl apply -f deploy/nebula.yaml
```

The manifest creates the `nebula` namespace, RBAC for workspace management, a PVC for SQLite data, a single Nebula deployment, and a NodePort service exposing:

- `8199` for the admin portal
- `8089` for the API server

If your cluster pulls images from a registry, build and push with a registry tag, then update `image:` in `deploy/nebula.yaml`.

`code-server` and `nextcloud` are built as separate workspace images from `deploy/code-server/` and `deploy/nextcloud/`.

Build the custom code-server image with workspace packages already installed:

```sh
deploy/code-server/buildImage.sh
```

Or build it and push it to your private registry:

```sh
deploy/doBuild.sh
```

By default this creates `nebula-code-server:4.115.0-ls332` from `lscr.io/linuxserver/code-server:4.115.0-ls332` and installs `curl`, `jq`, `git`, and CJK fonts at image build time. To publish manually to a registry:

```sh
IMAGE_NAME=registry.example.com/nebula-code-server:4.115.0-ls332 deploy/code-server/buildImage.sh
docker push registry.example.com/nebula-code-server:4.115.0-ls332
```

Then set the workspace image in the Nebula deployment:

```yaml
NEBULA_WORKSPACE_CODE_SERVER_IMAGE=registry.example.com/nebula-code-server:4.115.0-ls332
```

The image also installs Python 3, pip, OpenJDK 21, Node.js/npm, Go, SSH tooling, sudo, and bash at build time. On first container startup it configures Git, creates `/config/.ssh/id_ed25519` when missing, copies the public key to `/config/workspace/id_ed25519.pub`, and writes pip/npm/Go/Rust mirror settings under `/config`.

Set these environment variables on the Nebula deployment if you want workspace Git identity values other than the defaults:

```yaml
NEBULA_WORKSPACE_GIT_USER_NAME=your_name
NEBULA_WORKSPACE_GIT_USER_EMAIL=your_email@example.com
```

`deploy/doBuild.sh`, `deploy/doDeploy.sh`, and `deploy/doSend.sh` prompt for the target private registry IP. You can also pass it non-interactively:

```sh
REGISTRY_IP=registry-ip \
REGISTRY_PORT=5000 \
IMAGE_NAME=nebula-code-server:4.115.0-ls332 \
deploy/doBuild.sh
```
