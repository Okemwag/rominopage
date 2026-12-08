#!/usr/bin/env bash
# Renders each cluster's Argo CD configuration and validates the
# Applications and AppProjects against their schemas. Docker only.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
chmod 755 "$out"
for env in staging production; do
  docker run --rm -v "$root/infrastructure:/i:ro" registry.k8s.io/kustomize/kustomize:v5.7.1@sha256:937e7832dc0b09288b1398399dadb97382a27bbc35bee8fdcac47c7de4fff14d build "/i/argocd/clusters/$env" > "$out/$env.yaml"
done
cp "$root"/infrastructure/argocd/bootstrap/*.yaml "$out/"
chmod 644 "$out"/*.yaml
docker run --rm -v "$out:/out:ro" ghcr.io/yannh/kubeconform:v0.7.0@sha256:85dbef6b4b312b99133decc9c6fc9495e9fc5f92293d4ff3b7e1b30f5611823c -strict -summary \
  -schema-location default \
  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
  /out
