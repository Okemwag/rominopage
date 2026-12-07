# ADR 0006: The API contract is generated from the handlers

Status: Accepted

## Context

SPEC §6 makes `contracts/openapi.yaml` the API contract, and the definition of done requires it to match every endpoint. The file was hand-written for milestone 1 (17 operations). Phase 1 added about 140 more, and keeping hand-written request and response schemas in step with Go structs and `validate` tags would drift.

## Decision

`backend/tools/openapigen` type-checks `./internal/...` and writes `contracts/openapi.yaml`:

- Routes come from the `PublicRoutes`, `UserRoutes` and `TenantRoutes` methods (prefixes `/v1` and `/v1/organizations/{organization_id}`).
- Request bodies come from `kit.Decode[T]`, a package-local `decode[T]` or `validation.DecodeJSON`. Multipart fields come from `FormValue`/`FormFile`.
- Responses come from `kit.Reply`, `kit.List`, `respond.Data`, `respond.List` and `WriteHeader`, including same-package helpers that take the `ResponseWriter`.
- Query parameters come from `url.Values.Get`, `kit.QueryID`, `kit.QueryInt` and `kit.Page`.
- Schemas come from the Go types. Field names and optionality come from `json` tags. Required fields, lengths, bounds, enums and formats come from `validate` tags. Money is a digit string (`money.Minor`) and pointers are nullable in responses.

Human text and shared components live in `contracts/openapi.overlay.yaml`: info, security schemes, problem and meta schemas, the unversioned probes, and per-operation summaries and extra parameters. It is deep-merged over the generated operations. The overlay must not describe an operation that no handler registers; the generator fails if it does.

`make openapi` regenerates the contract. `make openapi-check` (run in CI) fails when the committed file is stale and then lints it with Redocly. The intentional lint exceptions are in `.redocly.lint-ignore.yaml`: the probes have no 4xx responses, there is no license yet, and the server is the localhost URL.

## Consequences

- The contract cannot silently drift from the code. A handler change shows up as a contract diff in review.
- The contract is code-first, not design-first. A new endpoint's shape is reviewed in its Go types and the generated diff.
- Error responses are generic: `401`, `404`, `409` (bodies with `expected_version`), `422`, `429` and `default`, all problem details. Operation-specific errors (for example the 409 on a duplicate contact) are documented in the overlay as they matter to clients.
- Handlers that write responses in ways the generator doesn't recognize get a bare response. Keep handlers on the `kit` and `respond` helpers.
