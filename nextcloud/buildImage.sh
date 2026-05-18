#!/bin/sh
set -eu

IMAGE_NAME="${IMAGE_NAME:-nebula-nextcloud:33.0.2-ls425}"
BASE_IMAGE="${BASE_IMAGE:-lscr.io/linuxserver/nextcloud:33.0.2-ls425}"
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname "$0")" && pwd)"

docker build \
  --build-arg BASE_IMAGE="${BASE_IMAGE}" \
  -t "${IMAGE_NAME}" \
  "${SCRIPT_DIR}"
