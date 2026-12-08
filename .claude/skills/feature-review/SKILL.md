---
name: feature-review
description: Review a finished feature or diff with the SalesFlow specialist reviewer agents in parallel and consolidate their findings. Use after implementing any feature, before marking a backlog row done or opening a pull request.
---

# Feature review

1. Identify the change: `git diff --stat` against the base branch (or the files changed in this session) and the backlog row / spec sections it implements.
2. Choose reviewers by what changed:
   - Always: `spec-compliance-reviewer`, `security-tenancy-reviewer`.
   - `backend/**/*.go`: `go-backend-reviewer`.
   - `backend/db/**`, `infrastructure/database/**`: `database-reviewer`.
   - `web/**`: `frontend-ux-reviewer`.
   - Dockerfiles, `compose*.yaml`, `infrastructure/**` (except `database/`), `.github/**`: `devsecops-reviewer`.
3. Launch the chosen agents in parallel (one message, several Agent calls). Give each the list of changed files, the spec sections, and the backlog ID. Ask for findings only, ranked by severity, each with file:line, the concrete failure scenario and a suggested fix.
4. Consolidate: merge duplicates, drop findings the code clearly contradicts (verify by reading the cited lines), and classify each as **blocking** (correctness, security, tenant isolation, data loss, spec violation) or **non-blocking**.
5. Fix the blocking findings, re-run the definition-of-done checks from `engineering-workflow`, and report what was found, what was fixed and what was deferred (add deferred items to `docs/BACKLOG.md`).
