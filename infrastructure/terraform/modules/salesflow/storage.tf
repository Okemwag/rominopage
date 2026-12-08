# Message attachments. Reached through the S3-compatible XML API with an
# HMAC key of the salesflow-storage service account (created out of band,
# see docs/runbooks/secrets.md, so it never enters Terraform state).
resource "google_storage_bucket" "attachments" {
  project                     = var.project_id
  name                        = "${var.project_id}-attachments"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  labels                      = local.labels

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      days_since_noncurrent_time = 30
    }
    action {
      type = "Delete"
    }
  }

  encryption {
    default_kms_key_name = google_kms_crypto_key.keys["storage"].id
  }

  lifecycle {
    prevent_destroy = true
  }

  depends_on = [google_kms_crypto_key_iam_member.storage]
}

resource "google_service_account" "storage" {
  project      = var.project_id
  account_id   = "${local.name}-storage"
  display_name = "Attachments bucket (HMAC key holder)"
}

resource "google_storage_bucket_iam_member" "storage" {
  bucket = google_storage_bucket.attachments.name
  role   = "roles/storage.objectUser"
  member = google_service_account.storage.member
}
