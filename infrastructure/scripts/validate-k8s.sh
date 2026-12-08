#!/usr/bin/env bash
# Renders each overlay and validates it, using only Docker:
#   1. kustomize build
#   2. kubeconform -strict against Kubernetes 1.33 and the CRD catalog
#      (Gateway API, GKE policies, External Secrets, Kyverno)
#   3. Kyverno policies (all but signature verification, which needs the
#      real signed images and runs at admission in the cluster)
#   4. Trivy misconfiguration scan of the rendered manifests
#   5. the monitoring namespace: its overlays plus the Prometheus, Loki,
#      Alloy and Falco charts rendered with the values in infrastructure/argocd/platform
# Images tagged "unreleased" get a placeholder digest first, so the digest
# rule is checked on the shape the release workflow produces.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
chmod 755 "$out"

KUSTOMIZE=registry.k8s.io/kustomize/kustomize:v5.7.1@sha256:937e7832dc0b09288b1398399dadb97382a27bbc35bee8fdcac47c7de4fff14d
KUBECONFORM=ghcr.io/yannh/kubeconform:v0.7.0@sha256:85dbef6b4b312b99133decc9c6fc9495e9fc5f92293d4ff3b7e1b30f5611823c
KYVERNO=ghcr.io/kyverno/kyverno-cli:v1.20.0@sha256:bd2b8b7c9d550ecf04e0bacaf351adce2f82ce67fd3f291075edcee7f8ab4ab4
HELM=alpine/helm:3.19.0@sha256:aef9b56f64e866207d9591d0abd8f6d767b36aadd12edf68f8a719716d9d29c9
TRIVY=aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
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

echo "== monitoring"
mkdir -p "$out/monitoring"
for env in staging production; do
  docker run --rm -v "$root/infrastructure/k8s:/k8s:ro" "$KUSTOMIZE" build "/k8s/monitoring/overlays/$env" > "$out/monitoring/config-$env.yaml"
done
# Render each chart exactly as Argo CD would (chart, version, values).
python3 - "$root/infrastructure/argocd/platform" "$out/monitoring" <<'PY'
import sys, yaml
src_dir, dst = sys.argv[1:]
for app in ("monitoring", "loki", "alloy", "falco"):
    spec = yaml.safe_load(open(f"{src_dir}/{app}.yaml"))["spec"]["source"]
    yaml.safe_dump(spec["helm"]["valuesObject"], open(f"{dst}/{app}-values.yaml", "w"))
    open(f"{dst}/{app}.args", "w").write(" ".join([spec["helm"]["releaseName"], spec["chart"], "--repo", spec["repoURL"], "--version", spec["targetRevision"]]))
PY
chmod -R a+rwX "$out/monitoring"
for app in monitoring loki alloy falco; do
  # shellcheck disable=SC2046
  ns=monitoring; [ "$app" = falco ] && ns=falco
  docker run --rm -u "$(id -u)" -e HOME=/tmp -v "$out/monitoring:/m" "$HELM" template $(cat "$out/monitoring/$app.args") \
    -n "$ns" -f "/m/$app-values.yaml" --kube-version 1.33.0 --skip-tests > "$out/monitoring/chart-$app.yaml"
done
chmod -R a+rX "$out/monitoring"
docker run --rm -v "$out/monitoring:/m:ro" "$KUBECONFORM" -strict -summary -kubernetes-version 1.33.0 \
  -schema-location default \
  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
  -skip CustomResourceDefinition \
  /m/config-staging.yaml /m/config-production.yaml /m/chart-monitoring.yaml /m/chart-loki.yaml /m/chart-alloy.yaml /m/chart-falco.yaml

echo "== trivy config"
docker run --rm -v "$out:/out:ro" -v "$root/trivy.yaml:/trivy.yaml:ro" -v "$root/.trivyignore.yaml:/.trivyignore.yaml:ro" \
  -v trivy-cache:/root/.cache "$TRIVY" config --config /trivy.yaml --ignorefile /.trivyignore.yaml /out
