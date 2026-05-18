#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

REGISTRY_PORT="${REGISTRY_PORT:-5000}"
IMAGE_REPOSITORY="${IMAGE_REPOSITORY:-nebula}"
IMAGE_TAG="${IMAGE_TAG:-$(date '+%Y%m%d%H%M%S')}"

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
require_cmd make

REGISTRY_IP="$(prompt_registry_ip)"
REGISTRY="${REGISTRY:-${REGISTRY_IP}:${REGISTRY_PORT}}"
IMAGE_NAME="${IMAGE_NAME:-${REGISTRY}/${IMAGE_REPOSITORY}:${IMAGE_TAG}}"

log "Packaging Nebula locally"
cd "${REPO_DIR}"
make package

log "Building ${IMAGE_NAME}"
docker build -f "${REPO_DIR}/deploy/Dockerfile" -t "${IMAGE_NAME}" "${REPO_DIR}/deploy"

log "Pushing ${IMAGE_NAME}"
docker push "${IMAGE_NAME}"

log "Updating deploy/nebula.yaml image to ${IMAGE_NAME}"
sed -i.bak "s#image: .*nebula.*#image: ${IMAGE_NAME}#" "${REPO_DIR}/deploy/nebula.yaml"
rm -f "${REPO_DIR}/deploy/nebula.yaml.bak"

if command -v kubectl >/dev/null 2>&1; then
  log "Applying Kubernetes manifest"
  kubectl apply -f "${REPO_DIR}/deploy/nebula.yaml"
  kubectl rollout restart deployment/nebula -n nebula
  kubectl rollout status deployment/nebula -n nebula --timeout=180s
else
  log "kubectl not found; image was pushed but manifest was not applied"
fi

log "Deployment image ready: ${IMAGE_NAME}"
