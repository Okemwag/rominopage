# Bootstrap an environment on Google Cloud

Run once per environment (`staging`, then `production`). The commands use `ENV=staging`; repeat with `production`. Read ADR 0009 first.

## 0. Prerequisites
- `gcloud`, `terraform` 1.17+, `ansible-core` 2.17+, `helm` and `kubectl` on the operator's machine, or run them from Cloud Shell.
- Org admin creates the projects `salesflow-staging` and `salesflow-production` with billing, then grants the operator `roles/owner` for the bootstrap only. Remove it afterwards.
- A domain with DNS you control.

## 1. Terraform state bucket
```bash
ENV=staging; P=salesflow-$ENV
gcloud config set project $P
gcloud storage buckets create gs://$P-tfstate --location=africa-south1 --uniform-bucket-level-access --public-access-prevention
gcloud storage buckets update gs://$P-tfstate --versioning
```

## 2. Cloud resources
```bash
cd infrastructure/terraform/environments/$ENV
cp terraform.tfvars.example terraform.tfvars   # set domains, alert email, admin CIDRs (git-ignored)
terraform init && terraform plan -out plan && terraform apply plan
terraform output -json salesflow > /tmp/$ENV-outputs.json
```
Copy the outputs where they're used:
- `cloudsql_connection_name` → `CSQL_PROXY_INSTANCE_CONNECTION_NAME` in `infrastructure/k8s/overlays/$ENV/kustomization.yaml`.
- `attachments_bucket` → `S3_BUCKET`.
- `gateway_ip` → DNS A records for `app.` and `api.`. The managed certificate is issued once DNS resolves, which can take up to an hour.
- Hostnames: replace every `REPLACE` in the overlay (`WEB_ORIGINS`, HTTPRoute hostnames).

## 3. Secret values (never in git or Terraform)
```bash
gen() { openssl rand -base64 36 | tr -d '\n/+=' | head -c 40; }
for s in db-admin-password db-app-password db-dispatcher-password db-migrator-password; do
  printf '%s' "$(gen)" | gcloud secrets versions add salesflow-$s --data-file=-
done
# CREDENTIALS_KEY: format per backend/internal/platform/secrets (32 random bytes, base64)
openssl rand -base64 32 | tr -d '\n' | gcloud secrets versions add salesflow-credentials-key --data-file=-
printf '%s' "$RESEND_API_KEY"            | gcloud secrets versions add salesflow-resend-api-key --data-file=-
printf '%s' "$META_APP_SECRET"           | gcloud secrets versions add salesflow-meta-app-secret --data-file=-
printf '%s' "$(gen)"                     | gcloud secrets versions add salesflow-meta-webhook-verify-token --data-file=-
# Cloud Storage HMAC key for the S3-compatible API (rotate every 90 days):
gcloud storage hmac create "$(terraform output -json salesflow | jq -r .storage_service_account)" --format=json > /tmp/hmac.json
jq -r .metadata.accessId /tmp/hmac.json | tr -d '\n' | gcloud secrets versions add salesflow-storage-hmac-access-id --data-file=-
jq -r .secret /tmp/hmac.json | tr -d '\n' | gcloud secrets versions add salesflow-storage-hmac-secret --data-file=-
shred -u /tmp/hmac.json
```
Unset the shell variables afterwards and clear your shell history.

## 4. Database roles
```bash
cd infrastructure/ansible
ansible-galaxy collection install -r requirements.yml -p .collections
ansible-playbook -i inventories/$ENV playbooks/database.yml
```
The output lists the three roles and their `bypassrls` flag.

**Dispatcher role.** If the playbook fails on `BYPASSRLS` (ADR 0009, Consequences), stop. Apply the dispatcher-policy migration tracked in BACKLOG E36 before continuing. The app must not run with the dispatcher on the app role.

## 5. GitHub
In repository settings:
- Environments, all limited to `main`:
  - `staging`: the staging Terraform outputs, plus `RELEASE_APP_ID` (variable) and `RELEASE_APP_PRIVATE_KEY` (secret) of the `salesflow-release` GitHub App.
  - `production`: required reviewers; production's Terraform outputs.
  - `production-scan`: no reviewers; only `GCP_WORKLOAD_IDENTITY_PROVIDER` and `GCP_SCAN_SERVICE_ACCOUNT` from production (read-only nightly rescan).
- Variables per environment, from the Terraform outputs: `GCP_WORKLOAD_IDENTITY_PROVIDER`, `GCP_RELEASE_SERVICE_ACCOUNT`, `GCP_SCAN_SERVICE_ACCOUNT`. Each service account accepts only its own workflow file on `main` (`attribute.workflow` in iam.tf).
- Repository variables: `SONAR_HOST_URL` and `STAGING_APP_URL`. Repository secret: `SONAR_TOKEN`.
- Branch protection on `main`:
  - Required checks: backend, web, contracts, security, platform, sonarqube, images.
  - Linear history.
  - Bypass actor: only the `salesflow-release` GitHub App (Contents: read and write), for staging deploy commits. Never the GitHub Actions bot or a role (docs/runbooks/release.md).
- Secret scanning with push protection, Dependabot alerts and security updates, and private vulnerability reporting.

## 6. Argo CD and the platform
```bash
cp inventories/$ENV/group_vars/all/vault.yml.example inventories/$ENV/group_vars/all/vault.yml
# add the repository's read-only deploy key, then:
ansible-vault encrypt inventories/$ENV/group_vars/all/vault.yml
ansible-playbook -i inventories/$ENV playbooks/cluster.yml --ask-vault-pass
```
Argo CD installs Kyverno, External Secrets and the policies, then the app. The app waits for its first release: images tagged `unreleased` are refused by design.

Reach Argo CD with `kubectl -n argocd port-forward svc/argocd-server 8443:443`. Configure Google SSO (`argocd_bootstrap_google_client_*`), then rerun with `argocd_bootstrap_admin_enabled: false`.

## 7. First release
Push to `main`, or run the Release workflow. Staging syncs on its own. For production, run Release with `promote: true`, merge the PR, then sync `salesflow-production` in Argo CD.

## 8. SonarQube (once, hosted with staging)
```bash
ansible-playbook -i inventories/staging playbooks/sonarqube.yml --ask-vault-pass
```
Point `sonarqube.<domain>` at `terraform output sonarqube_ip` first, so Caddy can obtain the certificate. Log in, change the admin password, create the project `salesflow` and a CI token (`SONAR_TOKEN`), and keep the "Sonar way" quality gate.

## 9. Close out
Remove the operator's `roles/owner`. Check the uptime checks are green and alerts reach the on-call email.
