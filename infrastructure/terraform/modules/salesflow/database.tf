# Cloud SQL for PostgreSQL 16 (pgvector and pg_trgm are supported
# extensions). Private IP only, TLS required, CMEK. Database roles are
# created with SQL by Ansible (playbooks/database.yml) from
# infrastructure/database/roles.sql, never with google_sql_user: users made
# through the API get cloudsqlsuperuser, and passwords would land in state.
resource "google_sql_database_instance" "this" {
  project             = var.project_id
  name                = local.name
  region              = var.region
  database_version    = "POSTGRES_16"
  encryption_key_name = google_kms_crypto_key.keys["cloudsql"].id
  deletion_protection = var.deletion_protection

  settings {
    tier                        = var.db_tier
    edition                     = "ENTERPRISE"
    availability_type           = var.db_high_availability ? "REGIONAL" : "ZONAL"
    disk_type                   = "PD_SSD"
    disk_autoresize             = true
    deletion_protection_enabled = var.deletion_protection
    user_labels                 = local.labels

    ip_configuration {
      ipv4_enabled                                  = false
      private_network                               = google_compute_network.vpc.id
      ssl_mode                                      = "ENCRYPTED_ONLY"
      enable_private_path_for_google_cloud_services = true
    }

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "23:00" # 02:00 Nairobi
      transaction_log_retention_days = 7
      backup_retention_settings {
        retained_backups = var.db_backup_retention_days
      }
    }

    maintenance_window {
      day          = 7 # Sunday
      hour         = 0 # 03:00 Nairobi
      update_track = "stable"
    }

    insights_config {
      query_insights_enabled  = true
      record_application_tags = false
      record_client_address   = false
    }

    database_flags {
      name  = "log_min_duration_statement"
      value = "500"
    }
    database_flags {
      name  = "log_lock_waits"
      value = "on"
    }
    database_flags {
      name  = "log_connections"
      value = "on"
    }
    database_flags {
      name  = "log_disconnections"
      value = "on"
    }
  }

  depends_on = [
    google_service_networking_connection.private_services,
    google_kms_crypto_key_iam_member.cloudsql,
  ]
}

resource "google_sql_database" "salesflow" {
  project  = var.project_id
  instance = google_sql_database_instance.this.name
  name     = "salesflow"
}
