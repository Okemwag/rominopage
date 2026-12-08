#!/usr/bin/env bash
# ansible-lint (production profile) and a syntax check of every playbook,
# with the pinned collections. Docker only.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
IMAGE=ghcr.io/ansible/community-ansible-dev-tools:v26.11.1@sha256:27fa715288df50a6b77e498848f2dbc156c55110f7fdcc50335963d61a79c84f
docker run --rm -u "$(id -u)" -e HOME=/tmp -e ANSIBLE_COLLECTIONS_PATH=/work/.collections \
  -v "$root/infrastructure/ansible:/work" -w /work --entrypoint sh "$IMAGE" -c '
    set -e
    ansible-galaxy collection install -r requirements.yml -p .collections >/dev/null
    ansible-lint playbooks roles
    for p in playbooks/*.yml; do ansible-playbook --syntax-check -i localhost, "$p" >/dev/null; done
    echo "syntax ok"'
