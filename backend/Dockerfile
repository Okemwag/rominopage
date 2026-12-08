# syntax=docker/dockerfile:1.10
# One image, four binaries: api, worker, scheduler, migrate (Kubernetes picks
# one with `command`). Migrations are embedded in the binaries.
# Bases are pinned by digest; Dependabot proposes updates.
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-mod=readonly
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    for cmd in api worker scheduler migrate; do \
      go build -trimpath -ldflags="-s -w -buildid=" -o /out/$cmd ./cmd/$cmd || exit 1; \
    done

# Distroless: CA certificates and tzdata, no shell or package manager.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
WORKDIR /app
COPY --from=build /out/ /app/
USER 65532:65532
EXPOSE 8080
ENTRYPOINT []
CMD ["/app/api"]
