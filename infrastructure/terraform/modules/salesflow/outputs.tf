output "cluster_name" {
  value = google_container_cluster.this.name
}

output "cloudsql_connection_name" {
  description = "Set as CSQL_PROXY_INSTANCE_CONNECTION_NAME in the overlay."
  value       = google_sql_database_instance.this.connection_name
}

output "attachments_bucket" {
  description = "Set as S3_BUCKET in the overlay."
  value       = google_storage_bucket.attachments.name
}

output "image_repository" {
  value = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

output "gateway_ip" {
  description = "Point the app and API DNS A records here."
  value       = google_compute_global_address.gateway.address
}

output "github_workload_identity_provider" {
  description = "GitHub variable GCP_WORKLOAD_IDENTITY_PROVIDER."
  value       = google_iam_workload_identity_pool_provider.github.name
}

output "github_release_service_account" {
  description = "GitHub variable GCP_RELEASE_SERVICE_ACCOUNT."
  value       = google_service_account.github_release.email
}

output "github_scan_service_account" {
  description = "GitHub variable GCP_SCAN_SERVICE_ACCOUNT."
  value       = google_service_account.github_scan.email
}

output "storage_service_account" {
  description = "Create the HMAC key for this account (docs/runbooks/secrets.md)."
  value       = google_service_account.storage.email
}

output "loki_bucket" {
  description = "Cloud Storage bucket for Loki (k8s overlay: platform monitoring values)."
  value       = google_storage_bucket.logs.name
}

output "loki_service_account" {
  description = "Google service account for Loki's Kubernetes service account (monitoring/loki)."
  value       = google_service_account.loki.email
}
