---
name: supply-chain
description: Software supply chain security for SalesFlow — pinned dependencies and actions, Dependabot, SBOMs, SLSA provenance, cosign keyless signing with GitHub OIDC, Kyverno image verification on GKE, and OpenSSF Scorecard. Use when changing how images are built, signed, published or admitted, or when adding dependencies.
---

# Supply chain

## Build
- Built once in `release.yml` from a clean checkout of `main`, with `docker/build-push-action` (BuildKit), `provenance: mode=max` and `sbom: true`. The image is pushed to Artifact Registry; everything after refers to it by **digest**.
- An SPDX SBOM is also generated with Trivy and attached as a cosign attestation (`--type spdxjson`), and kept as a workflow artifact.

## Sign
- cosign keyless (Sigstore, Fulcio + Rekor) using the workflow's GitHub OIDC token: `cosign sign --yes <image>@<digest>`. The certificate identity is the release workflow: `https://github.com/Okemwag/rominopage/.github/workflows/release.yml@refs/heads/main`, issuer `https://token.actions.githubusercontent.com`.
- No signing keys to manage or leak.

## Admit
Kyverno `verify-images` ImageValidatingPolicy (CEL, Deny) on namespace `salesflow`: images must come from our Artifact Registry repo, be referenced by digest, and carry a valid signature with exactly that identity and issuer. Anything else (a manual `kubectl set image`, an unsigned hotfix) is rejected.

## Dependencies
- Go: `go.sum` committed, `GOFLAGS=-mod=readonly`, govulncheck in CI.
- Web: `pnpm install --frozen-lockfile`; new packages need a reason in the PR (maintenance, download count, license).
- Dependabot weekly for `gomod`, `npm`, `docker`, `github-actions`, `terraform`; grouped minor/patch updates; security updates immediately.
- Actions and base images pinned by SHA/digest.
- License policy: no AGPL/GPL in shipped code (Trivy license scan reports them).

## Verify by hand
```bash
cosign verify <region>-docker.pkg.dev/<project>/salesflow/backend@sha256:... \
  --certificate-identity https://github.com/Okemwag/rominopage/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
cosign verify-attestation --type spdxjson ... (same flags)
```
