# Optional SonarQube host, configured by Ansible (playbooks/sonarqube.yml).
# HTTPS only from the internet (Caddy, Let's Encrypt), SSH only through IAP
# with OS Login, no service account scopes beyond logging and metrics.
resource "google_service_account" "sonarqube" {
  count        = var.sonarqube_vm ? 1 : 0
  project      = var.project_id
  account_id   = "sonarqube-vm"
  display_name = "SonarQube VM"
}

resource "google_project_iam_member" "sonarqube" {
  for_each = var.sonarqube_vm ? toset(["roles/logging.logWriter", "roles/monitoring.metricWriter"]) : toset([])
  project  = var.project_id
  role     = each.value
  member   = google_service_account.sonarqube[0].member
}

resource "google_compute_address" "sonarqube" {
  count   = var.sonarqube_vm ? 1 : 0
  project = var.project_id
  name    = "sonarqube"
  region  = var.region
}

resource "google_compute_instance" "sonarqube" {
  count        = var.sonarqube_vm ? 1 : 0
  project      = var.project_id
  name         = "sonarqube"
  zone         = "${var.region}-a"
  machine_type = "e2-standard-2"
  labels       = merge(local.labels, { role = "sonarqube" })
  tags         = ["sonarqube"]

  boot_disk {
    initialize_params {
      image = "ubuntu-os-cloud/ubuntu-2404-lts-amd64"
      size  = 50
      type  = "pd-balanced"
    }
  }

  network_interface {
    subnetwork = google_compute_subnetwork.nodes.id
    access_config {
      nat_ip = google_compute_address.sonarqube[0].address
    }
  }

  service_account {
    email  = google_service_account.sonarqube[0].email
    scopes = ["https://www.googleapis.com/auth/logging.write", "https://www.googleapis.com/auth/monitoring.write"]
  }

  shielded_instance_config {
    enable_secure_boot          = true
    enable_vtpm                 = true
    enable_integrity_monitoring = true
  }

  metadata = {
    enable-oslogin         = "TRUE"
    block-project-ssh-keys = "TRUE"
  }

  deletion_protection = var.deletion_protection
}

resource "google_compute_firewall" "sonarqube_https" {
  count         = var.sonarqube_vm ? 1 : 0
  project       = var.project_id
  name          = "sonarqube-https"
  network       = google_compute_network.vpc.id
  direction     = "INGRESS"
  target_tags   = ["sonarqube"]
  source_ranges = var.sonarqube_allowed_cidrs

  allow {
    protocol = "tcp"
    ports    = ["80", "443"] # 80 only for the ACME challenge and redirect
  }
}

resource "google_compute_firewall" "iap_ssh" {
  count         = var.sonarqube_vm ? 1 : 0
  project       = var.project_id
  name          = "allow-iap-ssh"
  network       = google_compute_network.vpc.id
  direction     = "INGRESS"
  target_tags   = ["sonarqube"]
  source_ranges = ["35.235.240.0/20"] # Identity-Aware Proxy TCP forwarding

  allow {
    protocol = "tcp"
    ports    = ["22"]
  }
}

output "sonarqube_ip" {
  description = "Point the SonarQube DNS name here."
  value       = var.sonarqube_vm ? google_compute_address.sonarqube[0].address : null
}
