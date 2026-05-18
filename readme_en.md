# Nebula

Nebula is a Kubernetes-oriented workspace management project based on GoFrame.
This public repository is a sanitized release intended for technical review,
secondary development, and controlled self-hosted deployment.

## Public Release Note

This public release has removed or replaced sensitive and deployment-specific
features, including private configuration, fixed credentials, proprietary
reverse-proxy integrations, bundled VSIX artifacts, and environment-specific
network settings.

I maintain a separate personal version for day-to-day use. Because I work
full-time, my available time is limited; this public version will receive
selected updates when they can be reviewed, cleaned up, and merged safely.

## Deployment Notice

This project is not a one-click application. A successful deployment requires
professional experience with Kubernetes, Docker image registries, Linux system
administration, Go build tooling, RBAC, persistent volumes, service exposure,
and security configuration.

Before deploying, review and replace all placeholders in `config/`,
`deploy/nebula.yaml`, and related package files. In particular:

- provide a real kubeconfig outside version control;
- set a private image registry reachable by your Kubernetes nodes;
- replace the JWT signing key with your own generated key;
- set safe credentials for workspace components such as Nextcloud;
- review RBAC permissions before using the manifest in a shared cluster.

See [deploy.md](deploy.md) for a step-by-step deployment guide.

## Core Technologies and Components

The project uses the following major components:

| Area | Component |
| --- | --- |
| Web framework | GoFrame v1.11.4 |
| Frontend foundation | RuoYi v4.1.0 |
| Excel export | tealeg/xlsx v1.0.5 |
| API documentation | swaggo/swag v1.6.5 |
| Captcha | base64Captcha v1.2.2 |
| Server metrics | gopsutil v2.19.12+incompatible |
| Deployment target | Kubernetes |
| Runtime packaging | Docker |

## Built-In Maintenance Commands

The repository includes several commands and scripts that act as built-in
maintenance helpers. They are provided as practical backups for common build,
packaging, deployment, and image-management tasks; review them before running in
your own environment.

### Make Targets

| Command | Purpose |
| --- | --- |
| `make build` | Build the Nebula binary for `GOOS`/`GOARCH` into `bin/`. |
| `make init-sqlite` | Regenerate or validate the SQLite seed database through the schema import test. |
| `make package` | Clean and rebuild `deploy/package`, including binary, config, static assets, templates, documents, and seed data. |
| `make docker-build` | Run `make package`, then build the Nebula Docker image from `deploy/Dockerfile`. |
| `make deploy` | Apply `deploy/nebula.yaml` to the current Kubernetes context. |
| `make test` | Run the full Go test suite. |
| `make clean` | Remove the generated `deploy/package` directory. |

Common examples:

```sh
make package
IMAGE=YOUR_REGISTRY_IP:5000/nebula:v1 make docker-build
make test
```

### Deployment Scripts

| Script | Purpose |
| --- | --- |
| `deploy/doBuild.sh` | Build and push a Docker image to a user-provided private registry IP. |
| `deploy/doDeploy.sh` | Package, build, push, update the manifest image, apply the manifest, and wait for rollout when `kubectl` is available. |
| `deploy/doSend.sh` | Push an already-built image to a user-provided private registry IP. |
| `deploy/code-server/buildImage.sh` | Build the code-server workspace image. |
| `nextcloud/buildImage.sh` | Build the Nextcloud workspace image. |
| `scripts/pull-linuxserver-images.sh` | Pull upstream LinuxServer images used by workspace components. |
| `scripts/pulling.sh` | Helper script for pulling image dependencies. |

These scripts assume you understand the target registry, image names, image
tags, and Kubernetes context being used. Do not run them against a production
cluster without reviewing the generated manifest and image targets.

## Repository Notes

- Real kubeconfig files are intentionally not committed. See
  [config/README.md](config/README.md).
- The code-server VSIX extension is intentionally not committed. See
  [code-server/download.md](code-server/download.md).
- Public package files may contain placeholders by design. Replace them before
  deployment.
- Static demonstration pages and private reverse-proxy integrations have been
  removed from this release.

## Acknowledgements

This project thanks `yjgo` for providing the base framework:
[https://gitee.com/yunjieg/yjgo](https://gitee.com/yunjieg/yjgo)

Additional thanks to:

- GoFrame: [https://github.com/gogf/gf](https://github.com/gogf/gf)
- RuoYi: [https://github.com/yangzongzhuan/RuoYi](https://github.com/yangzongzhuan/RuoYi)
- tealeg/xlsx: [https://github.com/tealeg/xlsx](https://github.com/tealeg/xlsx)
- swaggo/swag: [https://github.com/swaggo/swag](https://github.com/swaggo/swag)
