# Secret containers only. Values are added with `gcloud secrets versions add`
# (docs/runbooks/secrets.md) so they never appear in Terraform state.
locals {
  # secret id => workloads that read it (through External Secrets)
  secrets = {
    "salesflow-db-admin-password"         = [] # Ansible only (bootstrap)
    "salesflow-db-app-password"           = ["external-secrets"]
    "salesflow-db-dispatcher-password"    = ["external-secrets"]
    "salesflow-db-migrator-password"      = ["external-secrets"]
    "salesflow-credentials-key"           = ["external-secrets"]
    "salesflow-resend-api-key"            = ["external-secrets"]
    "salesflow-meta-app-secret"           = ["external-secrets"]
    "salesflow-meta-webhook-verify-token" = ["external-secrets"]
    "salesflow-storage-hmac-access-id"    = ["external-secrets"]
    "salesflow-storage-hmac-secret"       = ["external-secrets"]
    "salesflow-grafana-admin-password"    = ["external-secrets"] # monitoring namespace
  }
}

resource "google_secret_manager_secret" "this" {
  for_each  = local.secrets
  project   = var.project_id
  secret_id = each.key
  labels    = local.labels

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }

  depends_on = [google_project_service.apis]
}

# External Secrets Operator's identity: read access to exactly these secrets.
resource "google_service_account" "external_secrets" {
  project      = var.project_id
  account_id   = "external-secrets"
  display_name = "External Secrets Operator (GKE Workload Identity)"
}

resource "google_secret_manager_secret_iam_member" "external_secrets" {
  for_each  = { for id, readers in local.secrets : id => readers if contains(readers, "external-secrets") }
  project   = var.project_id
  secret_id = google_secret_manager_secret.this[each.key].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.external_secrets.member
}

resource "google_service_account_iam_member" "external_secrets_wi" {
  service_account_id = google_service_account.external_secrets.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[external-secrets/external-secrets]"

  depends_on = [google_container_cluster.this]
}
