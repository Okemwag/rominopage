---
name: containers
description: Rules for SalesFlow's Dockerfiles, images and compose stack — multi-stage builds, pinned bases, non-root, minimal runtime, labels, build cache, scanning with hadolint and Trivy. Use when changing backend/Dockerfile, web/Dockerfile, .dockerignore or compose.yaml.
---

# Containers

## Images
- `backend/Dockerfile`: one image, four binaries (`/app/api`, `/app/worker`, `/app/scheduler`, `/app/migrate`). Kubernetes picks the binary with `command`. Migrations are embedded, so no SQL files are copied.
- `web/Dockerfile`: Next.js `standalone` output on `node:22-alpine`, run as `node`.
- Published to Artifact Registry as `<region>-docker.pkg.dev/<project>/salesflow/backend` and `.../salesflow/web`, deployed by digest.

## Rules
1. Multi-stage: toolchains stay in build stages; the runtime stage has only the binary or standalone output, CA certificates and tzdata if needed.
2. Pin base images by tag **and** digest (`image:tag@sha256:...`). Dependabot (`docker` ecosystem) proposes bumps; Trivy blocks known-vulnerable bases.
3. Run as a numeric non-root user (`USER 65532:65532` backend, `node` = 1000 web). Nothing in the image needs root at runtime.
4. Work with a read-only root filesystem: write only to `/tmp` (an `emptyDir` in Kubernetes). Next.js cache goes to `/app/.next/cache` → mount an `emptyDir` there.
5. No secrets in `ARG`, `ENV` or layers; secrets come at runtime. Use `--mount=type=secret` if a build ever needs one.
6. `COPY` only what's needed; keep `.dockerignore` excluding `.git`, `node_modules`, `.env*`, tests output, local tooling.
7. OCI labels: `org.opencontainers.image.source`, `.revision`, `.created`, `.licenses` (the release workflow passes them through `docker/metadata-action`).
8. Reproducible Go builds: `CGO_ENABLED=0 -trimpath -ldflags="-s -w -buildid="`, `GOFLAGS=-mod=readonly`.
9. Use BuildKit cache mounts for `go mod download` / pnpm store, never cache into the final layer.
10. No `HEALTHCHECK` in images: Kubernetes probes `/healthz` (liveness) and `/readyz` (readiness) on the API; compose defines its own.

## compose.yaml
Local development only. Ports bind to `127.0.0.1`. Credentials are `_local_only`. SonarQube runs from `infrastructure/sonarqube/compose.yaml`, separate so the dev stack stays light.

## Checks
```bash
make lint-docker     # hadolint both Dockerfiles
make images          # docker build + trivy image --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1
docker compose config --quiet
```
