# Nebula

Nebula 是一个面向 Kubernetes 的工作空间管理项目，基于 GoFrame 构建。
本公开仓库是经过脱敏处理的版本，主要用于技术评估、二次开发和受控的自托管部署。

English documentation: [readme_en.md](readme_en.md)

## 公开版本说明

本公开版本已经移除或替换了敏感信息和强环境绑定功能，包括私有配置、固定凭据、专有反向代理集成、打包的 VSIX 文件，以及与个人部署环境相关的网络配置。

我个人仍维护一个日常使用版本。由于白天有全职工作，可投入到公开版本上的时间和精力有限；后续会在完成审查、清理和适配后，将适合公开的功能逐步合并回来。

## 部署提示

本项目不是一键部署应用。成功部署需要较高的专业经验，包括 Kubernetes、Docker 镜像仓库、Linux 系统管理、Go 构建工具、RBAC、持久化存储、服务暴露以及安全配置等方面的能力。

部署前请审查并替换 `config/`、`deploy/nebula.yaml` 以及相关打包文件中的所有占位符。尤其需要注意：

- 真实 kubeconfig 应放在版本控制之外；
- 私有镜像仓库必须能被 Kubernetes 节点访问；
- JWT 签名密钥必须替换为自行生成的密钥；
- Nextcloud 等工作空间组件必须设置安全凭据；
- 在共享集群中使用前，应仔细审查 RBAC 权限。

详细部署流程请参考 [deploy.md](deploy.md)。

## 核心技术及组件

项目主要使用以下组件：

| 领域 | 组件 |
| --- | --- |
| Web 框架 | GoFrame v1.11.4 |
| 前端基础 | RuoYi v4.1.0 |
| Excel 导出 | tealeg/xlsx v1.0.5 |
| API 文档 | swaggo/swag v1.6.5 |
| 图形验证码 | base64Captcha v1.2.2 |
| 服务器监控 | gopsutil v2.19.12+incompatible |
| 部署目标 | Kubernetes |
| 运行时打包 | Docker |

## 内置维护命令

仓库内置了一些常用维护命令和脚本，用于构建、打包、部署以及镜像管理。这些功能可以作为常见运维操作的备用工具，但在自己的环境中执行前，请先阅读脚本内容并确认目标镜像仓库、镜像标签和 Kubernetes 上下文。

### Make 目标

| 命令 | 用途 |
| --- | --- |
| `make build` | 根据 `GOOS`/`GOARCH` 构建 Nebula 二进制文件，并输出到 `bin/`。 |
| `make init-sqlite` | 通过 schema 导入测试重新生成或校验 SQLite 种子数据库。 |
| `make package` | 清理并重新生成 `deploy/package`，包含二进制文件、配置、静态资源、模板、文档和种子数据。 |
| `make docker-build` | 执行 `make package`，然后基于 `deploy/Dockerfile` 构建 Nebula Docker 镜像。 |
| `make deploy` | 将 `deploy/nebula.yaml` 应用到当前 Kubernetes 上下文。 |
| `make test` | 运行完整 Go 测试套件。 |
| `make clean` | 删除生成的 `deploy/package` 目录。 |

常用示例：

```sh
make package
IMAGE=YOUR_REGISTRY_IP:5000/nebula:v1 make docker-build
make test
```

### 部署脚本

| 脚本 | 用途 |
| --- | --- |
| `deploy/doBuild.sh` | 构建 Docker 镜像，并推送到用户指定 IP 的私有镜像仓库。 |
| `deploy/doDeploy.sh` | 执行打包、构建、推送、更新 manifest 镜像、应用 manifest，并在可用时等待 Kubernetes rollout 完成。 |
| `deploy/doSend.sh` | 将已经构建好的镜像推送到用户指定 IP 的私有镜像仓库。 |
| `deploy/code-server/buildImage.sh` | 构建 code-server 工作空间镜像。 |
| `nextcloud/buildImage.sh` | 构建 Nextcloud 工作空间镜像。 |
| `scripts/pull-linuxserver-images.sh` | 拉取工作空间组件依赖的上游 LinuxServer 镜像。 |
| `scripts/pulling.sh` | 镜像依赖拉取辅助脚本。 |

这些脚本默认面向熟悉目标环境的维护者。不要在未审查生成 manifest 和镜像目标的情况下，直接对生产集群执行。

## 仓库说明

- 真实 kubeconfig 不会提交到仓库。请参考 [config/README.md](config/README.md)。
- code-server 所需 VSIX 扩展不会提交到仓库。请参考 [code-server/download.md](code-server/download.md)。
- 公开版本的打包文件可能会包含占位符，这是有意设计；部署前必须替换。
- 静态演示页面和私有反向代理集成已从本公开版本中移除。

## 鸣谢

本项目感谢 `yjgo` 提供的基础框架：
[https://gitee.com/yunjieg/yjgo](https://gitee.com/yunjieg/yjgo)

同时感谢以下开源项目：

- GoFrame: [https://github.com/gogf/gf](https://github.com/gogf/gf)
- RuoYi: [https://github.com/yangzongzhuan/RuoYi](https://github.com/yangzongzhuan/RuoYi)
- tealeg/xlsx: [https://github.com/tealeg/xlsx](https://github.com/tealeg/xlsx)
- swaggo/swag: [https://github.com/swaggo/swag](https://github.com/swaggo/swag)
