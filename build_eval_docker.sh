#!/usr/bin/env bash
set -e

IMAGE_NAME="${1:-talentcert-eval}"
DOCKER_PLATFORM="${2:-linux/amd64}"

docker build --network host --platform "$DOCKER_PLATFORM" -f eval.Dockerfile -t "$IMAGE_NAME" .
docker run --rm --platform "$DOCKER_PLATFORM" "$IMAGE_NAME" go build ./...
docker run --rm --platform "$DOCKER_PLATFORM" "$IMAGE_NAME" go test -timeout=300s -count=1 ./...
docker run --rm --platform "$DOCKER_PLATFORM" "$IMAGE_NAME" bash -lc 'cd web && npm run type-check && npm run build'

echo "Built image: $IMAGE_NAME (platform: $DOCKER_PLATFORM)"
