# ADR 0001: Modular monolith and process split

Status: accepted.

One Go module contains business domains under backend/internal as they are built. API and River worker are separate processes sharing contracts, migrations and PostgreSQL. Next.js lives in web/. Redis is omitted until a measured use case exists (ADR 0004). A scheduler process runs the outbox dispatcher. The local S3 API is Adobe S3Mock for contract testing; a real S3-compatible provider will be selected and tested when attachments are built.

Authenticated SSE streams and provider adapters will be added with their domain phases. No microservices, Kafka or Kubernetes are introduced. This keeps transactions local and operations simple while letting API and worker scale independently.
