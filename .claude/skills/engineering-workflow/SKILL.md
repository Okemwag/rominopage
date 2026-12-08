---
name: engineering-workflow
description: How to plan, build, test and finish any SalesFlow feature or milestone. Use at the start of every feature, bug fix or refactor, and before declaring any work complete.
---

# Engineering workflow

SalesFlow is governed by `docs/product/SPEC.md` (cite SPEC §n; source specs B§n and A§n) and `docs/BACKLOG.md` (epics E01–E35). Decisions live in `docs/adr/` as ADRs.

## Before writing code
1. Find the backlog row (or add one) and the spec sections it implements. Quote the § numbers in your plan.
2. List dependencies: tables, permissions, events, provider approvals, earlier phases. If a dependency is missing, build it first or stop and say so.
3. Decide the smallest slice that is testable end to end (migration → query → service → handler → UI → test).
4. If you are about to diverge from the spec or an ADR, write a new ADR in `docs/adr/` first and say why.
5. If the change adds or alters a trust boundary (public endpoint, webhook, integration, permission, personal-data table, file handling, outbound HTTP, pipeline or infrastructure), run the 15-minute STRIDE session and update `docs/security/threat-model.md`. Turn each new mitigation into a test or a policy.
6. Run `make hooks` once per clone so the pre-commit checks run locally.

## While building
- Write the failing test first when the behavior is clear: red, then green, then refactor.
- Debug by evidence. Reproduce → read the actual error or log → form one hypothesis → test it → fix the root cause. Never stack speculative fixes.
- Keep changes scoped to the task. Do not reformat or rename unrelated code.
- Never commit secrets. Local-only credentials are suffixed `_local_only` or `_ci_only`.
- Mocks and placeholders must be labeled as such in code and in the backlog status ("Scaffold only").

## Definition of done
All of these, run and passing, with output read:
```bash
make lint-go test-go test-db sqlc-check
cd web && pnpm typecheck && pnpm lint && pnpm test && pnpm test:e2e
```
Plus:
- New tenant data has a two-tenant isolation test (see `database-design`).
- Concurrency-sensitive operations (assignment, conversion, payments, stage moves) have a concurrency or idempotency test.
- OpenAPI (`contracts/openapi.yaml`) matches every new or changed endpoint and passes `npx @redocly/cli lint`.
- `docs/BACKLOG.md` row updated with its proof and honest status. External integrations are "Done" only after a real sandbox flow.
- Run the `feature-review` skill and resolve its blocking findings.

## Reporting
State what was verified and how. If a check was skipped or failed, say so with the output. Do not claim "done" for untested paths.
