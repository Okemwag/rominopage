#!/usr/bin/env bash
# terraform fmt + validate for each environment (no backend, no cloud
# credentials), then Trivy misconfiguration scan. Docker only.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
TF=hashicorp/terraform:1.17.3
TRIVY=aquasec/trivy:0.77.0
tf() { docker run --rm -u "$(id -u)" -e HOME=/tmp -e TF_IN_AUTOMATION=1 -v "$root/infrastructure/terraform:/tf" -w "/tf/$1" "$TF" "${@:2}"; }

tf . fmt -recursive -check -diff
for env in staging production; do
  echo "== $env"
  tf "environments/$env" init -backend=false -input=false -lockfile=readonly >/dev/null
  tf "environments/$env" validate -no-color
done
echo "== trivy config"
docker run --rm -v "$root:/repo:ro" -v trivy-cache:/root/.cache -w /repo "$TRIVY" config \
  --config trivy.yaml --ignorefile .trivyignore.yaml --skip-dirs '**/.terraform' --quiet infrastructure/terraform
