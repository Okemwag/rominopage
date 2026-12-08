#!/usr/bin/env bash
# Renders each overlay and validates it, using only Docker:
#   1. kustomize build
#   2. kubeconform -strict against Kubernetes 1.33 and the CRD catalog
#      (Gateway API, GKE policies, External Secrets, Kyverno)
#   3. Kyverno policies (all but signature verification, which needs the
#      real signed images and runs at admission in the cluster)
#   4. Trivy misconfiguration scan of the rendered manifests
# Images tagged "unreleased" get a placeholder digest first, so the digest
# rule is checked on the shape the release workflow produces.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
chmod 755 "$out"

KUSTOMIZE=registry.k8s.io/kustomize/kustomize:v5.7.1
KUBECONFORM=ghcr.io/yannh/kubeconform:v0.7.0
KYVERNO=ghcr.io/kyverno/kyverno-cli:v1.20.0
TRIVY=aquasec/trivy:0.77.0
placeholder=sha256:0000000000000000000000000000000000000000000000000000000000000000

mkdir -p "$out/policies"
for f in "$root"/infrastructure/k8s/policies/*.yaml; do
  case $(basename "$f") in kustomization.yaml|verify-images.yaml) ;; *) cp "$f" "$out/policies/" ;; esac
done

for env in staging production; do
  echo "== $env"
  docker run --rm -v "$root/infrastructure/k8s:/k8s:ro" "$KUSTOMIZE" build "/k8s/overlays/$env" \
    | sed -E "s#(image: [^ ]+-docker\.pkg\.dev/[^ ]+):unreleased#\1@$placeholder#" > "$out/$env.yaml"
  chmod 644 "$out/$env.yaml"
  docker run --rm -v "$out:/out:ro" "$KUBECONFORM" -strict -summary -kubernetes-version 1.33.0 \
    -schema-location default \
    -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
    "/out/$env.yaml"
  docker run --rm -u "$(id -u)" -e HOME=/tmp -v "$out:/out:ro" "$KYVERNO" apply /out/policies --resource "/out/$env.yaml" --remove-color
done

echo "== policies (schema)"
cp "$root"/infrastructure/k8s/policies/verify-images.yaml "$out/policies-verify-images.yaml"
chmod 644 "$out"/policies-verify-images.yaml
docker run --rm -v "$out:/out:ro" "$KUBECONFORM" -strict -summary \
  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
  /out/policies /out/policies-verify-images.yaml

echo "== trivy config"
docker run --rm -v "$out:/out:ro" -v "$root/trivy.yaml:/trivy.yaml:ro" -v "$root/.trivyignore.yaml:/.trivyignore.yaml:ro" \
  -v trivy-cache:/root/.cache "$TRIVY" config --config /trivy.yaml --ignorefile /.trivyignore.yaml /out
