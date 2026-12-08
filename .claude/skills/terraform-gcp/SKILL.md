---
name: terraform-gcp
description: Terraform for SalesFlow's Google Cloud resources — project services, VPC, regional GKE Standard cluster, Cloud SQL, Cloud Storage, Artifact Registry, Secret Manager, Workload Identity (pods and GitHub), Cloud Armor, KMS. Use when changing infrastructure/terraform or anything that creates, changes or grants access to Google Cloud resources.
---

# Terraform on Google Cloud

Layout: `infrastructure/terraform/modules/salesflow` (everything one environment needs) and `infrastructure/terraform/environments/{staging,production}` (a backend block, provider and one module call with that environment's variables). State lives in a versioned, uniform-access GCS bucket per environment (`<project>-tfstate`), created once by hand (see the runbook) because Terraform can't create its own backend.

## What the module creates
- APIs: container, sqladmin, servicenetworking, artifactregistry, secretmanager, iamcredentials, cloudkms, compute, monitoring, logging.
- Network: a custom VPC, one subnet with secondary ranges for pods and services, Cloud NAT for egress (private nodes have no public IPs), private service access for Cloud SQL, a proxy-only subnet for the regional/global L7 load balancer.
- GKE Standard, regional, private nodes, Dataplane V2 (enforces NetworkPolicy), Workload Identity, Shielded Nodes with secure boot, Binary Authorization disabled (Kyverno verifies signatures), release channel `REGULAR`, master authorized networks, application-layer secrets encryption with a KMS key, a node pool on COS_CONTAINERD with autoscaling and auto-repair/upgrade and a dedicated least-privilege node service account.
- Cloud SQL PostgreSQL 16: private IP only, `require_ssl`/ENCRYPTED_ONLY, regional HA in production, PITR + 7–30 days backups, `cloudsql.iam_authentication` on, query insights, maintenance window at night (Africa/Nairobi), deletion protection, CMEK.
- Cloud Storage bucket for attachments: uniform access, public access prevention enforced, versioning with a 30-day noncurrent cleanup, CMEK.
- Artifact Registry Docker repo with immutable tags and vulnerability scanning; cleanup policy keeping the last 30 untagged digests.
- Secret Manager secrets (empty containers: values are added out of band, never in Terraform state).
- Service accounts and Workload Identity bindings: `salesflow-api`, `salesflow-worker`, `salesflow-scheduler`, `salesflow-migrate` (each only `cloudsql.client` + its secrets), `external-secrets` (secretAccessor on the SalesFlow secrets only), `github-release` via Workload Identity Federation limited to `repository == "Okemwag/rominopage"` and `ref == refs/heads/main` (Artifact Registry writer only).
- Cloud Armor policy: OWASP CRS preconfigured rules (sqli, xss, lfi, rce, scanner detection) in preview first, a per-IP rate limit, and an allow rule for Meta webhook paths before the rate limit.

## Rules
1. No secret values in `.tf`, `.tfvars` or state. Create the secret resource; the value goes in with `gcloud secrets versions add`.
2. Every resource gets labels `app=salesflow`, `env=<env>`, `managed_by=terraform`.
3. `deletion_protection = true` on Cloud SQL and the GKE cluster in production; `prevent_destroy` on the bucket.
4. Least-privilege IAM: grant on the resource (bucket, secret, repo), not on the project, whenever the resource supports IAM. No primitive roles (`owner`, `editor`, `viewer`).
5. Pin provider versions (`~>`) and commit `.terraform.lock.hcl`.
6. Region is a variable (default `africa-south1`) — DEC-05.

## Checks
```bash
make tf-validate    # infrastructure/scripts/validate-terraform.sh: fmt -check, init -backend=false, validate (each env), Trivy
```
CI only formats, validates and scans (no cloud identity). Plans and applies are run by an operator following `docs/runbooks/bootstrap.md`.
