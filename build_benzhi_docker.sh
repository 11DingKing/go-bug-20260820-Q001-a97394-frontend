#!/usr/bin/env bash
set -euo pipefail
image=${1:?image required}
platform=${2:-linux/amd64}
docker build --platform "$platform" -f benzhi.Dockerfile -t "$image" .
