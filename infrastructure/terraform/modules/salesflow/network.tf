resource "google_compute_network" "vpc" {
  project                 = var.project_id
  name                    = local.name
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"

  depends_on = [google_project_service.apis]
}

resource "google_compute_subnetwork" "nodes" {
  project                  = var.project_id
  name                     = "${local.name}-nodes"
  region                   = var.region
  network                  = google_compute_network.vpc.id
  ip_cidr_range            = "10.10.0.0/20"
  private_ip_google_access = true

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = "10.20.0.0/14"
  }
  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = "10.30.0.0/20"
  }

  log_config {
    aggregation_interval = "INTERVAL_5_SEC"
    flow_sampling        = 0.5
    metadata             = "INCLUDE_ALL_METADATA"
  }
}

# Private nodes reach Meta, Resend and Google APIs through Cloud NAT.
resource "google_compute_router" "nat" {
  project = var.project_id
  name    = "${local.name}-nat"
  region  = var.region
  network = google_compute_network.vpc.id
}

resource "google_compute_router_nat" "nat" {
  project                            = var.project_id
  name                               = "${local.name}-nat"
  router                             = google_compute_router.nat.name
  region                             = var.region
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"

  log_config {
    enable = true
    filter = "ERRORS_ONLY"
  }
}

# Private service access for Cloud SQL's private IP.
resource "google_compute_global_address" "private_services" {
  project      = var.project_id
  name         = "${local.name}-private-services"
  purpose      = "VPC_PEERING"
  address_type = "INTERNAL"
  # Fixed so the backend-egress NetworkPolicy can allow 3307 to Cloud SQL
  # only (infrastructure/k8s/base/network-policies.yaml).
  address       = "10.40.0.0"
  prefix_length = 20
  network       = google_compute_network.vpc.id
}

resource "google_service_networking_connection" "private_services" {
  network                 = google_compute_network.vpc.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.private_services.name]
}

# Health checks and the load balancer reach pods directly (container-native
# load balancing). Everything else inbound is denied by default.
resource "google_compute_firewall" "lb_health_checks" {
  project       = var.project_id
  name          = "${local.name}-allow-lb"
  network       = google_compute_network.vpc.id
  direction     = "INGRESS"
  source_ranges = ["35.191.0.0/16", "130.211.0.0/22"]

  allow {
    protocol = "tcp"
    ports    = ["3000", "8080"]
  }
}

# Public address of the Gateway (referenced as NamedAddress salesflow-ip).
resource "google_compute_global_address" "gateway" {
  project = var.project_id
  name    = "${local.name}-ip"
}
