---
name: ansible
description: Ansible in SalesFlow — bootstrapping the GKE cluster (Argo CD and the root app), the Cloud SQL roles and extensions, and hardened Compute Engine VMs (SonarQube, bastion) — with role layout, idempotency, Vault, dynamic GCP inventory and ansible-lint. Use when changing infrastructure/ansible or any one-time/bootstrap operation.
---

# Ansible

Terraform creates Google Cloud resources; Argo CD runs everything inside the cluster after bootstrap. Ansible does the steps in between and the hosts outside Kubernetes.

## Layout
```
infrastructure/ansible/
  ansible.cfg
  requirements.yml                collections pinned (google.cloud, kubernetes.core, community.general, community.postgresql, ansible.posix, community.docker)
  inventories/{staging,production}/
    gcp.yml                       google.cloud.gcp_compute dynamic inventory (labels → groups)
    group_vars/all/main.yml       non-secret vars
    group_vars/all/vault.yml      ansible-vault encrypted, committed (CI rejects a plaintext one)
  playbooks/
    site.yml                      everything in order
    cluster.yml                   Argo CD (Helm, pinned) + root app
    database.yml                  Cloud SQL: roles (roles.sql), extensions and grants (database.sql) in a one-off in-cluster Job with the Cloud SQL Auth Proxy
    sonarqube.yml                 hardened VM + SonarQube + its Postgres, TLS via Caddy
  roles/
    hardening/  docker/  sonarqube/  argocd_bootstrap/  db_bootstrap/
```

## Rules
1. Idempotent: running twice changes nothing the second time (`changed_when`, `creates`, modules over `shell`). CI runs `ansible-lint` with the `production` profile.
2. Fully qualified module names (`ansible.builtin.copy`), named tasks, `become` only where needed.
3. Secrets: in `vault.yml` encrypted with `ansible-vault`, password from a file outside the repo or `ANSIBLE_VAULT_PASSWORD_FILE`; prefer reading from Secret Manager at run time (`google.cloud.gcp_secret_manager` lookup). `no_log: true` on tasks that touch them.
4. Hosts are reached through IAP TCP forwarding (`gcloud compute ssh --tunnel-through-iap`), never public SSH.
5. VM hardening (`hardening` role): unattended security upgrades, SSH key-only (OS Login), no root login, ufw default deny, fail2ban, auditd, sysctl network hardening, time sync, journald retention.
6. `--check --diff` before applying to production.

## Run
```bash
cd infrastructure/ansible
ansible-galaxy collection install -r requirements.yml
ansible-playbook -i inventories/staging playbooks/site.yml --check --diff
make ansible-lint   # infrastructure/scripts/validate-ansible.sh
```
Role variables are prefixed with the role name (`argocd_bootstrap_*`, `db_bootstrap_*`).
