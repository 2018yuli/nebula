#!/usr/bin/env bash
set -euo pipefail

# Pinned LinuxServer image tags selected on 2026-04-15.
# Override REGISTRY if you want to pull from a different mirror, for example:
#   REGISTRY=ghcr.io/linuxserver ./scripts/pull-linuxserver-images.sh

REGISTRY="${REGISTRY:-lscr.io/linuxserver}"

images=(
  "webtop:ubuntu-kde-34303aca-ls95"
  "code-server:4.115.0-ls332"
  "papermerge:v2.1.5-ls61"
  "joplin:v3.5.13-ls43"
  "radarr:6.1.1.10360-ls299"
  "changedetection.io:0.54.9-ls283"
  "calibre-web:0.6.26-ls378"
  "mstream:v6.2.0-ls227"
  "ubooquity:3.1.0-ls84"
  "nextcloud:33.0.2-ls425"
  "libreoffice:25.8.1.1-r5-ls188"
  "bookstack:v26.03.3-ls256"
  "piper:2.2.2-ls105"
  "faster-whisper:gpu-v3.1.0-ls36"
  "weixin:962ea5cb-ls21"
  "grav:1.7.49.5-ls243"
  "pairdrop:v1.11.2-ls135"
)

for image in "${images[@]}"; do
  echo "Pulling ${REGISTRY}/${image}"
  docker pull "${REGISTRY}/${image}"
done
