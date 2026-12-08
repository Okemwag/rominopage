# Organisation rules for SalesFlow's Google Cloud Terraform, checked with
# conftest (Open Policy Agent) on every PR, in `make tf-validate`.
# Input: every .tf file of a module, parsed as HCL and combined
# (conftest --combine), so a rule can see all resources at once.
package main

import rego.v1

# resources[type][name] = block, across all files.
resources[type][name] := block if {
	some file in input
	some type, byname in file.contents.resource
	some name, blocks in byname
	some block in blocks
}

# --- Storage ----------------------------------------------------------------

deny contains msg if {
	some name, b in resources.google_storage_bucket
	b.public_access_prevention != "enforced"
	msg := sprintf("google_storage_bucket.%s: set public_access_prevention = \"enforced\" (no public buckets)", [name])
}

deny contains msg if {
	some name, b in resources.google_storage_bucket
	not b.public_access_prevention
	msg := sprintf("google_storage_bucket.%s: set public_access_prevention = \"enforced\" (no public buckets)", [name])
}

deny contains msg if {
	some name, b in resources.google_storage_bucket
	b.uniform_bucket_level_access != true
	msg := sprintf("google_storage_bucket.%s: set uniform_bucket_level_access = true (no per-object ACLs)", [name])
}

deny contains msg if {
	some name, b in resources.google_storage_bucket
	not cmek(b)
	msg := sprintf("google_storage_bucket.%s: encrypt with a customer-managed key (encryption.default_kms_key_name)", [name])
}

cmek(b) if b.encryption[_].default_kms_key_name

# --- Nobody on the internet gets IAM ----------------------------------------

public_principals := {"allUsers", "allAuthenticatedUsers"}

deny contains msg if {
	some type, byname in resources
	endswith(type, "_iam_member")
	some name, b in byname
	b.member in public_principals
	msg := sprintf("%s.%s: grants to %s are forbidden", [type, name, b.member])
}

deny contains msg if {
	some type, byname in resources
	endswith(type, "_iam_binding")
	some name, b in byname
	some m in b.members
	m in public_principals
	msg := sprintf("%s.%s: grants to %s are forbidden", [type, name, m])
}

# --- Databases ---------------------------------------------------------------

deny contains msg if {
	some name, db in resources.google_sql_database_instance
	not db.encryption_key_name
	msg := sprintf("google_sql_database_instance.%s: encrypt with a customer-managed key (encryption_key_name)", [name])
}

deny contains msg if {
	some name, db in resources.google_sql_database_instance
	some s in db.settings
	some ip in s.ip_configuration
	ip.ipv4_enabled != false
	msg := sprintf("google_sql_database_instance.%s: no public IP (ip_configuration.ipv4_enabled = false)", [name])
}

deny contains msg if {
	some name, db in resources.google_sql_database_instance
	some s in db.settings
	some ip in s.ip_configuration
	ip.ssl_mode != "ENCRYPTED_ONLY"
	ip.ssl_mode != "TRUSTED_CLIENT_CERTIFICATE_REQUIRED"
	msg := sprintf("google_sql_database_instance.%s: require TLS (ssl_mode = \"ENCRYPTED_ONLY\")", [name])
}

deny contains msg if {
	some name, db in resources.google_sql_database_instance
	some s in db.settings
	some bk in s.backup_configuration
	bk.point_in_time_recovery_enabled != true
	msg := sprintf("google_sql_database_instance.%s: enable point-in-time recovery", [name])
}

# --- Kubernetes --------------------------------------------------------------

deny contains msg if {
	some name, c in resources.google_container_cluster
	not private_nodes(c)
	msg := sprintf("google_container_cluster.%s: nodes must be private (private_cluster_config.enable_private_nodes)", [name])
}

private_nodes(c) if c.private_cluster_config[_].enable_private_nodes == true

deny contains msg if {
	some name, c in resources.google_container_cluster
	not c.workload_identity_config
	msg := sprintf("google_container_cluster.%s: enable Workload Identity (no node service account keys in pods)", [name])
}

deny contains msg if {
	some name, c in resources.google_container_cluster
	not secrets_encrypted(c)
	msg := sprintf("google_container_cluster.%s: encrypt Kubernetes Secrets with Cloud KMS (database_encryption)", [name])
}

secrets_encrypted(c) if c.database_encryption[_].state == "ENCRYPTED"

# --- Identity ----------------------------------------------------------------

deny contains msg if {
	some name, _ in resources.google_service_account_key
	msg := sprintf("google_service_account_key.%s: no service account keys; use Workload Identity (pods) or Workload Identity Federation (CI)", [name])
}

# --- Network -----------------------------------------------------------------

deny contains msg if {
	some name, fw in resources.google_compute_firewall
	fw.direction == "INGRESS"
	"0.0.0.0/0" in fw.source_ranges
	some rule in fw.allow
	"22" in rule.ports
	msg := sprintf("google_compute_firewall.%s: SSH from the internet; use IAP (35.235.240.0/20)", [name])
}
