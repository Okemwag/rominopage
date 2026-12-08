variable "project_id" {
  type = string
}

variable "region" {
  type    = string
  default = "africa-south1"
}

variable "app_domain" {
  type = string
}

variable "api_domain" {
  type = string
}

variable "master_authorized_networks" {
  type    = list(object({ cidr = string, name = string }))
  default = []
}

variable "alert_email" {
  type    = string
  default = ""
}
