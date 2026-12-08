#!/usr/bin/env bash
# Renders each cluster's Argo CD configuration and validates the
# Applications and AppProjects against their schemas. Docker only.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
chmod 755 "$out"
for env in staging production; do
  docker run --rm -v "$root/infrastructure:/i:ro" registry.k8s.io/kustomize/kustomize:v5.7.1 build "/i/argocd/clusters/$env" > "$out/$env.yaml"
done
cp "$root"/infrastructure/argocd/bootstrap/*.yaml "$out/"
chmod 644 "$out"/*.yaml
docker run --rm -v "$out:/out:ro" ghcr.io/yannh/kubeconform:v0.7.0 -strict -summary \
  -schema-location default \
  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
  /out
