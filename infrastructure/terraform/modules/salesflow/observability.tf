# Self-hosted observability (Prometheus, Grafana, Loki, Alloy in the
# monitoring namespace, deployed by Argo CD). Loki keeps logs in this bucket
# and reaches it with its own Workload Identity; nothing else may.

resource "google_storage_bucket" "logs" {
  project                     = var.project_id
  name                        = "${var.project_id}-loki"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  labels                      = local.labels

  # Loki's compactor enforces retention; this is the backstop.
  lifecycle_rule {
    condition {
      age = var.log_retention_days + 2
    }
    action {
      type = "Delete"
    }
  }

  encryption {
    default_kms_key_name = google_kms_crypto_key.keys["storage"].id
  }

  depends_on = [google_kms_crypto_key_iam_member.storage]
}

resource "google_service_account" "loki" {
  project      = var.project_id
  account_id   = "${local.name}-loki"
  display_name = "Loki (log storage)"
}

resource "google_storage_bucket_iam_member" "loki" {
  bucket = google_storage_bucket.logs.name
  role   = "roles/storage.objectUser"
  member = google_service_account.loki.member
}

resource "google_service_account_iam_member" "loki_wi" {
  service_account_id = google_service_account.loki.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[monitoring/loki]"
}
