# Evaluation build

The evaluation image preserves the Go toolchain and builds both the Go backend and React frontend inside the target-platform container.

```bash
./build_eval_docker.sh talentcert-eval linux/amd64
./build_eval_docker.sh talentcert-eval linux/arm64
```

Verify Go compilation and tests in each image:

```bash
docker run --rm --platform linux/amd64 talentcert-eval go build ./...
docker run --rm --platform linux/amd64 talentcert-eval go test -timeout=300s -count=1 ./...
docker run --rm --platform linux/arm64 talentcert-eval go build ./...
docker run --rm --platform linux/arm64 talentcert-eval go test -timeout=300s -count=1 ./...
```

Verify the frontend build in each target-platform image:

```bash
docker run --rm --platform linux/amd64 talentcert-eval bash -lc 'cd web && npm run type-check && npm run build'
docker run --rm --platform linux/arm64 talentcert-eval bash -lc 'cd web && npm run type-check && npm run build'
```

`eval.Dockerfile` uses the official fixed `golang:1.26.1-bookworm` image, sets `GOTOOLCHAIN=local`, downloads modules before source copy, installs Node and npm from the inherited official Debian repositories, and compiles all deliverables in the container. The build script accepts an image name and optional platform; the default platform is `linux/amd64`.

