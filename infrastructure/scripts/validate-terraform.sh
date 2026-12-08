#!/usr/bin/env bash
# terraform fmt + validate for each environment (no backend, no cloud
# credentials), the organisation policies (OPA/conftest,
# infrastructure/policies/terraform), then Trivy misconfiguration scan.
# Docker only.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
TF=hashicorp/terraform:1.17.3@sha256:6d6999dfef9c3b8c2e2b34bd13cd8c5f856b17565933d505c62add4893891a0f
CONFTEST=openpolicyagent/conftest:v0.71.1@sha256:0e77cdf7c1fcde035f3c579e4aaa6664ee2a8be5777eaa9af9f520cdd02280c0
TRIVY=aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
tf() { docker run --rm -u "$(id -u)" -e HOME=/tmp -e TF_IN_AUTOMATION=1 -v "$root/infrastructure/terraform:/tf" -w "/tf/$1" "$TF" "${@:2}"; }

tf . fmt -recursive -check -diff
for env in staging production; do
  echo "== $env"
  tf "environments/$env" init -backend=false -input=false -lockfile=readonly >/dev/null
  tf "environments/$env" validate -no-color
done
echo "== policy as code (OPA)"
docker run --rm -v "$root/infrastructure:/i:ro" -w /i "$CONFTEST" verify --policy policies/terraform
docker run --rm -v "$root/infrastructure:/i:ro" -w /i/terraform "$CONFTEST" test \
  --parser hcl2 --combine --policy /i/policies/terraform modules/salesflow
echo "== trivy config"
docker run --rm -v "$root:/repo:ro" -v trivy-cache:/root/.cache -w /repo "$TRIVY" config \
  --config trivy.yaml --ignorefile .trivyignore.yaml --skip-dirs '**/.terraform' --quiet infrastructure/terraform
