FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN for cmd in api worker scheduler migrate; do \
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/$cmd ./cmd/$cmd || exit 1; \
    done

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
WORKDIR /app
# Migrations are embedded in the binaries (backend/db/migrations.go).
COPY --from=build /out/ /app/
USER 65532:65532
CMD ["/app/api"]
