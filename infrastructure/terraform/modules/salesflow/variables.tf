variable "project_id" {
  description = "Google Cloud project for this environment (one project per environment)."
  type        = string
}

variable "environment" {
  description = "staging or production."
  type        = string
  validation {
    condition     = contains(["staging", "production"], var.environment)
    error_message = "environment must be staging or production."
  }
}

variable "region" {
  description = "Region for every regional resource. africa-south1 until the Kenya DPA cross-border assessment (DEC-05) says otherwise."
  type        = string
  default     = "africa-south1"
}

variable "app_domain" {
  description = "Hostname of the web app, e.g. app.example.com."
  type        = string
}

variable "api_domain" {
  description = "Hostname of the public API (webhooks, website forms, OAuth callbacks), e.g. api.example.com."
  type        = string
}

variable "github_repository" {
  description = "owner/name allowed to push images through Workload Identity Federation."
  type        = string
  default     = "Okemwag/rominopage"
}

variable "master_authorized_networks" {
  description = "CIDRs allowed to reach the GKE control plane (office, VPN, CI runners if needed)."
  type        = list(object({ cidr = string, name = string }))
  default     = []
}

variable "node_machine_type" {
  type    = string
  default = "e2-standard-4"
}

variable "node_min_count" {
  description = "Minimum nodes per zone."
  type        = number
  default     = 1
}

variable "node_max_count" {
  description = "Maximum nodes per zone."
  type        = number
  default     = 3
}

variable "db_tier" {
  type    = string
  default = "db-custom-2-7680"
}

variable "db_high_availability" {
  description = "Regional (HA) Cloud SQL. On in production."
  type        = bool
  default     = false
}

variable "db_backup_retention_days" {
  type    = number
  default = 7
}

variable "waf_enforce" {
  description = "true also blocks the noisier OWASP rules (XSS, scanner detection, protocol attack, session fixation); false keeps them in preview while false positives are tuned. SQLi, LFI, RFI, RCE and method enforcement always block."
  type        = bool
  default     = false
}

variable "alert_email" {
  description = "Email for monitoring alerts; empty disables the notification channel."
  type        = string
  default     = ""
}

variable "deletion_protection" {
  type    = bool
  default = true
}

variable "sonarqube_vm" {
  description = "Create the self-hosted SonarQube VM (one is enough: create it in one environment only)."
  type        = bool
  default     = false
}

variable "sonarqube_allowed_cidrs" {
  description = "Who may reach SonarQube over HTTPS (GitHub-hosted runners need the internet)."
  type        = list(string)
  default     = ["0.0.0.0/0"]
}

variable "registry_readers" {
  description = "Extra principals that may pull from this environment's registry (production's release account copies signed images out of staging)."
  type        = list(string)
  default     = []
}

variable "log_retention_days" {
  description = "Days Loki keeps logs (Cloud Logging keeps its own copy under its own retention)."
  type        = number
  default     = 31
}
