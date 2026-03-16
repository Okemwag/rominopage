FROM golang:1.25-alpine AS build

WORKDIR /app
COPY . .
RUN go build -o worker ./cmd/worker

FROM alpine:3.20
WORKDIR /app
COPY --from=build /app/worker /app/worker
ENTRYPOINT ["/app/worker"]

