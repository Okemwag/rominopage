# Cloud Armor in front of both backends (attached by GCPBackendPolicy
# "salesflow-edge"). OWASP CRS rules start in preview; enforce once tuned.
# Meta's webhooks carry customer message text, which trips SQLi/XSS rules,
# so they skip the WAF (they are signature-verified by the API).
locals {
  waf_rules = {
    1000 = "sqli-v33-stable"
    1001 = "xss-v33-stable"
    1002 = "lfi-v33-stable"
    1003 = "rfi-v33-stable"
    1004 = "rce-v33-stable"
    1005 = "methodenforcement-v33-stable"
    1006 = "scannerdetection-v33-stable"
    1007 = "protocolattack-v33-stable"
    1008 = "sessionfixation-v33-stable"
  }
}

resource "google_compute_security_policy" "edge" {
  project = var.project_id
  name    = "salesflow-edge"
  type    = "CLOUD_ARMOR"

  advanced_options_config {
    json_parsing = "STANDARD"
    log_level    = "VERBOSE"
  }

  adaptive_protection_config {
    layer_7_ddos_defense_config {
      enable = true
    }
  }

  dynamic "rule" {
    for_each = local.waf_rules
    content {
      priority    = rule.key
      action      = "deny(403)"
      preview     = !var.waf_enforce
      description = rule.value
      match {
        expr {
          expression = "evaluatePreconfiguredWaf('${rule.value}', {'sensitivity': 1}) && !request.path.startsWith('/v1/webhooks/')"
        }
      }
    }
  }

  # Per-client rate limit (webhooks excluded: Meta sends bursts).
  rule {
    priority    = 2000
    action      = "throttle"
    description = "Per-IP rate limit"
    match {
      expr {
        expression = "!request.path.startsWith('/v1/webhooks/')"
      }
    }
    rate_limit_options {
      conform_action = "allow"
      exceed_action  = "deny(429)"
      enforce_on_key = "IP"
      rate_limit_threshold {
        count        = 600
        interval_sec = 60
      }
    }
  }

  rule {
    priority    = 2147483647
    action      = "allow"
    description = "Default allow"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
  }

  depends_on = [google_project_service.apis]
}

# Google-managed certificates (load balancer authorization) in the map the
# Gateway names with networking.gke.io/certmap.
resource "google_certificate_manager_certificate" "this" {
  project = var.project_id
  name    = local.name
  scope   = "DEFAULT"
  labels  = local.labels
  managed {
    domains = [var.app_domain, var.api_domain]
  }

  depends_on = [google_project_service.apis]
}

resource "google_certificate_manager_certificate_map" "this" {
  project = var.project_id
  name    = local.name
  labels  = local.labels
}

resource "google_certificate_manager_certificate_map_entry" "hosts" {
  for_each     = toset([var.app_domain, var.api_domain])
  project      = var.project_id
  name         = replace(each.value, ".", "-")
  map          = google_certificate_manager_certificate_map.this.name
  certificates = [google_certificate_manager_certificate.this.id]
  hostname     = each.value
}
