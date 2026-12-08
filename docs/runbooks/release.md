# Release, promote and roll back

## Normal flow
1. Merge to `main`. CI runs all the gates.
2. **Release** (`.github/workflows/release.yml`):
   - Builds both images once, pushes them to staging's Artifact Registry and gates them with Trivy.
   - Signs them (cosign keyless) and attests the SBOMs.
   - Commits the digests into `infrastructure/k8s/overlays/staging`.
3. **Argo CD (staging)** syncs automatically:
   - The migrate Job runs as a Sync-phase hook (wave 0), before the workloads roll.
   - Then scheduler and worker, then api, then web.
4. **Check staging:** the smoke flows, Argo CD healthy, uptime checks green, no new errors in Cloud Logging.
5. **Promote:**
   - Run *Release* manually with `promote: true`. A reviewer approves the `production` environment.
   - The job verifies the signatures, copies the images (with signatures and SBOMs) to production's registry and opens a PR moving the production overlay.
6. Merge the PR, then sync `salesflow-production` in Argo CD (manual by design) and watch the rollout.

## Roll back
- **The app:** revert the deploy commit (staging) or the promotion PR (production), then sync. Migrations are backward compatible (expand → migrate → contract), so the previous version runs on the new schema.
- **Emergency:** Argo CD *History and rollback* to the previous revision, then make the git revert straight away. Otherwise the next sync re-applies git.
- **Never** `kubectl set image`. Kyverno rejects unsigned or tag-only images anyway.

## A gate failed
- **Trivy:** upgrade the dependency or base image. A narrow suppression with a reason and expiry is allowed only if the issue isn't exploitable in our use (security-scanning skill).
- **Kyverno denied the rollout:** an image isn't signed by the release workflow on `main`, or isn't a digest. Fix the pipeline, not the policy.
- **Migration Job failed:** the sync stops before any app pod changes. Read the Job logs (`kubectl -n salesflow logs job/migrate -c migrate`), fix forward with a new migration, and release again.

## Branch protection and the release app
- Release runs only after **CI** succeeds on a push to `main` (`workflow_run`), and builds the exact commit CI tested.
- `main` is protected by a ruleset (PR review, required CI checks). The **only** bypass actor is the `salesflow-release` GitHub App. Its private key is the `RELEASE_APP_PRIVATE_KEY` secret of the `staging` environment (app ID in the `RELEASE_APP_ID` variable), and that environment is limited to `main`. `GITHUB_TOKEN` stays read-only, so another workflow can't push to `main`.
- The app needs only *Contents: read and write* on this repository.
- Deploy commits (`deploy(staging): <sha>`) touch only `overlays/staging/kustomization.yaml`. CI runs on them, but Release skips them, so there's no loop.
