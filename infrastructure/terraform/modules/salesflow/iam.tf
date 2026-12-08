# One Google service account per workload, bound to its Kubernetes service
# account (namespace salesflow) through GKE Workload Identity. Each may only
# connect to Cloud SQL; secrets reach pods through External Secrets.
resource "google_service_account" "workload" {
  for_each     = toset(local.workloads)
  project      = var.project_id
  account_id   = "${local.name}-${each.value}"
  display_name = "SalesFlow ${each.value}"
}

resource "google_project_iam_member" "workload_sql" {
  for_each = toset(local.workloads)
  project  = var.project_id
  role     = "roles/cloudsql.client"
  member   = google_service_account.workload[each.value].member
}

resource "google_service_account_iam_member" "workload_wi" {
  for_each           = toset(local.workloads)
  service_account_id = google_service_account.workload[each.value].name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[salesflow/${each.value}]"

  depends_on = [google_container_cluster.this]
}

# GitHub Actions → Google Cloud without keys (Workload Identity Federation).
# Only this repository's workflows can authenticate at all, and only runs on
# main may impersonate the release account (push images).
resource "google_iam_workload_identity_pool" "github" {
  project                   = var.project_id
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"

  depends_on = [google_project_service.apis]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  project                            = var.project_id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github"
  display_name                       = "GitHub OIDC"
  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
    "attribute.ref"        = "assertion.ref"
    "attribute.repo_ref"   = "assertion.repository + '@' + assertion.ref"
    # e.g. "owner/repo/.github/workflows/release.yml@refs/heads/main"
    "attribute.workflow" = "assertion.job_workflow_ref"
  }
  attribute_condition = "assertion.repository == '${var.github_repository}'"
  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

resource "google_service_account" "github_release" {
  project      = var.project_id
  account_id   = "github-release"
  display_name = "GitHub release workflow (push images)"
}

resource "google_service_account_iam_member" "github_release_wif" {
  service_account_id = google_service_account.github_release.name
  role               = "roles/iam.workloadIdentityUser"
  # Only release.yml on main, not every workflow that runs on main.
  member = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.workflow/${var.github_repository}/.github/workflows/release.yml@refs/heads/main"
}

resource "google_artifact_registry_repository_iam_member" "github_release" {
  project    = var.project_id
  location   = var.region
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.github_release.member
}

# The nightly scan reads the deployed digests (no write).
resource "google_service_account" "github_scan" {
  project      = var.project_id
  account_id   = "github-scan"
  display_name = "GitHub security workflow (read images)"
}

resource "google_service_account_iam_member" "github_scan_wif" {
  service_account_id = google_service_account.github_scan.name
  role               = "roles/iam.workloadIdentityUser"
  # Only security.yml on main.
  member = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.workflow/${var.github_repository}/.github/workflows/security.yml@refs/heads/main"
}

resource "google_artifact_registry_repository_iam_member" "github_scan" {
  project    = var.project_id
  location   = var.region
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.reader"
  member     = google_service_account.github_scan.member
}

# The one-off database bootstrap Job (Ansible, playbooks/database.yml) runs
# in its own namespace with the migrate identity (Cloud SQL client only).
resource "google_service_account_iam_member" "db_bootstrap_wi" {
  service_account_id = google_service_account.workload["migrate"].name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[salesflow-bootstrap/db-bootstrap]"

  depends_on = [google_container_cluster.this]
}
