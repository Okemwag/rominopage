# ADR 0005: Harmonized specification

Status: accepted (2026-12-05).

We hold two specifications:
- **A**, the first PRD/TSD (truncated in §58.5).
- **B**, the comprehensive PRD/TSD v1.0, §1–§50.

They agree on the architecture but differ in API shapes, naming, enum casing, queue names and roadmap. `docs/product/SPEC.md` merges them and is now the governing document. B takes precedence over A, and explicit owner decisions take precedence over both. SPEC §16 lists every conflict and its resolution.

Consequences applied in the code:
- Errors are problem details (`application/problem+json`), and list pagination lives in `meta`.
- Enum values are lowercase snake_case. Money is sent as minor-unit strings in JSON.
- Permission codes are `resource.action`, with a per-grant scope of `own`, `team` or `all`.
- Package names are singular, following B§12. `docs/adr` and `contracts/openapi.yaml` follow B's layout. `web/` stays at the root (ADR 0004).
- Queues follow SPEC §8. The outbox uses B's event envelope (`event_version`, `aggregate_version`, `data`, `occurred_at`).
- The roadmap is B's Phases 0–6 with epics E01–E35.
- The backend toolchain is pinned to a supported Go release (go1.27.4). The CI vulnerability gate (B§36.2) requires it.
