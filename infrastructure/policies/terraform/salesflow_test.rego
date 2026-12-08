package main

import rego.v1

file(resource) := [{"path": "test.tf", "contents": {"resource": resource}}]

good_bucket := {"public_access_prevention": "enforced", "uniform_bucket_level_access": true, "encryption": [{"default_kms_key_name": "k"}]}

test_good_bucket_passes if {
	count(deny) == 0 with input as file({"google_storage_bucket": {"b": [good_bucket]}})
}

test_public_bucket_denied if {
	b := object.union(good_bucket, {"public_access_prevention": "inherited"})
	count(deny) == 1 with input as file({"google_storage_bucket": {"b": [b]}})
}

test_bucket_without_cmek_denied if {
	b := object.remove(good_bucket, ["encryption"])
	count(deny) == 1 with input as file({"google_storage_bucket": {"b": [b]}})
}

test_all_users_denied if {
	count(deny) == 1 with input as file({"google_storage_bucket_iam_member": {"x": [{"member": "allUsers"}]}})
}

test_public_sql_denied if {
	db := {"encryption_key_name": "k", "settings": [{"ip_configuration": [{"ipv4_enabled": true, "ssl_mode": "ENCRYPTED_ONLY"}], "backup_configuration": [{"point_in_time_recovery_enabled": true}]}]}
	count(deny) == 1 with input as file({"google_sql_database_instance": {"db": [db]}})
}

test_sa_key_denied if {
	count(deny) == 1 with input as file({"google_service_account_key": {"k": [{}]}})
}

test_open_ssh_denied if {
	fw := {"direction": "INGRESS", "source_ranges": ["0.0.0.0/0"], "allow": [{"protocol": "tcp", "ports": ["22"]}]}
	count(deny) == 1 with input as file({"google_compute_firewall": {"ssh": [fw]}})
}
