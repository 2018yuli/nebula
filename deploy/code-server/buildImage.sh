#!/bin/sh
set -eu

IMAGE_NAME="${IMAGE_NAME:-nebula-code-server:4.115.0-ls332}"
BASE_IMAGE="${BASE_IMAGE:-lscr.io/linuxserver/code-server:4.115.0-ls332}"
CHATGPT_VSIX="${CHATGPT_VSIX:-openai.chatgpt-0.4.78.vsix}"
CODEX_CLI_PACKAGE="${CODEX_CLI_PACKAGE:-@openai/codex}"
MAVEN_VERSION="${MAVEN_VERSION:-3.9.9}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"
DOCKER_BUILD_PROXY="${DOCKER_BUILD_PROXY:-http://172.17.0.1:7890}"
DOCKER_BUILD_HTTP_PROXY="${DOCKER_BUILD_HTTP_PROXY:-${DOCKER_BUILD_PROXY}}"
DOCKER_BUILD_HTTPS_PROXY="${DOCKER_BUILD_HTTPS_PROXY:-${DOCKER_BUILD_PROXY}}"
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname "$0")" && pwd)"

docker build \
  --add-host=host.docker.internal:host-gateway \
  --build-arg BASE_IMAGE="${BASE_IMAGE}" \
  --build-arg CHATGPT_VSIX="${CHATGPT_VSIX}" \
  --build-arg CODEX_CLI_PACKAGE="${CODEX_CLI_PACKAGE}" \
  --build-arg MAVEN_VERSION="${MAVEN_VERSION}" \
  --build-arg NPM_REGISTRY="${NPM_REGISTRY}" \
  --build-arg HTTP_PROXY="${DOCKER_BUILD_HTTP_PROXY}" \
  --build-arg HTTPS_PROXY="${DOCKER_BUILD_HTTPS_PROXY}" \
  --build-arg http_proxy="${DOCKER_BUILD_HTTP_PROXY}" \
  --build-arg https_proxy="${DOCKER_BUILD_HTTPS_PROXY}" \
  -t "${IMAGE_NAME}" \
  "${SCRIPT_DIR}"
