# production. State bucket created once by hand (docs/runbooks/bootstrap.md):
#   gcloud storage buckets create gs://salesflow-production-tfstate --location=africa-south1 \
#     --uniform-bucket-level-access --public-access-prevention && \
#   gcloud storage buckets update gs://salesflow-production-tfstate --versioning
terraform {
  required_version = ">= 1.9"
  backend "gcs" {
    bucket = "salesflow-production-tfstate"
    prefix = "salesflow"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}

provider "google-beta" {
  project = var.project_id
  region  = var.region
}

module "salesflow" {
  source = "../../modules/salesflow"

  project_id                 = var.project_id
  environment                = "production"
  region                     = var.region
  app_domain                 = var.app_domain
  api_domain                 = var.api_domain
  master_authorized_networks = var.master_authorized_networks
  alert_email                = var.alert_email

  db_high_availability     = true
  db_backup_retention_days = 30
  node_min_count           = 1
  node_max_count           = 4
  waf_enforce              = false
}

output "salesflow" {
  value = module.salesflow
}
