#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

REGISTRY_PORT="${REGISTRY_PORT:-5000}"
BASE_IMAGE="${BASE_IMAGE:-lscr.io/linuxserver/code-server:4.115.0-ls332}"
IMAGE_REPOSITORY="${IMAGE_REPOSITORY:-nebula-code-server}"
IMAGE_TAG="${IMAGE_TAG:-4.115.0-ls332}"

log() {
  printf '[%s] %s\n' "$(date '+%F %T')" "$*"
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "missing required command: $1" >&2
    exit 1
  fi
}

prompt_registry_ip() {
  if [ -n "${REGISTRY_IP:-}" ]; then
    printf '%s\n' "${REGISTRY_IP}"
    return
  fi
  local value
  read -r -p "Target private registry IP: " value
  value="${value//[[:space:]]/}"
  if [ -z "${value}" ]; then
    echo "target private registry IP is required" >&2
    exit 1
  fi
  printf '%s\n' "${value}"
}

require_cmd docker

REGISTRY_IP="$(prompt_registry_ip)"
REGISTRY="${REGISTRY:-${REGISTRY_IP}:${REGISTRY_PORT}}"
IMAGE_NAME="${IMAGE_NAME:-${REGISTRY}/${IMAGE_REPOSITORY}:${IMAGE_TAG}}"

log "Building ${IMAGE_NAME}"
docker build \
  --build-arg BASE_IMAGE="${BASE_IMAGE}" \
  -t "${IMAGE_NAME}" \
  "${REPO_DIR}/code-server"

log "Pushing ${IMAGE_NAME}"
docker push "${IMAGE_NAME}"

log "Image pushed: ${IMAGE_NAME}"
