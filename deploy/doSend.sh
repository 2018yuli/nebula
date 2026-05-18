#!/usr/bin/env bash
set -euo pipefail

REGISTRY_PORT="${REGISTRY_PORT:-5000}"
IMAGE_NAME="${IMAGE_NAME:-nebula-code-server:4.115.0-ls332}"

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

if ! docker image inspect "${IMAGE_NAME}" >/dev/null 2>&1; then
  echo "local docker image not found: ${IMAGE_NAME}" >&2
  exit 1
fi

REGISTRY_IP="$(prompt_registry_ip)"
REGISTRY="${REGISTRY:-${REGISTRY_IP}:${REGISTRY_PORT}}"
REPOSITORY="${IMAGE_REPOSITORY:-${IMAGE_NAME%%:*}}"
TAG="${IMAGE_TAG:-${IMAGE_NAME##*:}}"
TARGET_IMAGE="${TARGET_IMAGE:-${REGISTRY}/${REPOSITORY}:${TAG}}"

log "Tagging ${IMAGE_NAME} as ${TARGET_IMAGE}"
docker tag "${IMAGE_NAME}" "${TARGET_IMAGE}"

log "Pushing ${TARGET_IMAGE}"
docker push "${TARGET_IMAGE}"

log "Image pushed: ${TARGET_IMAGE}"
