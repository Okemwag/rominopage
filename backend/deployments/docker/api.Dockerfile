FROM golang:1.25-alpine AS build

WORKDIR /app
COPY . .
RUN go build -o api-server ./cmd/api-server

FROM alpine:3.20
WORKDIR /app
COPY --from=build /app/api-server /app/api-server
EXPOSE 8080
ENTRYPOINT ["/app/api-server"]

