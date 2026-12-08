.PHONY: infra up down migrate sqlc sqlc-check openapi openapi-check test-go test-db lint-go typecheck test-web dev-api dev-worker dev-scheduler dev-web \
	sec images lint-docker k8s-validate tf-validate ansible-lint lint-actions platform sonar

PG          ?= localhost:55432
DB          ?= salesflow
MIGRATOR_URL   ?= postgres://salesflow_migrator:migrator_local_only@$(PG)/$(DB)?sslmode=disable
APP_URL        ?= postgres://salesflow_app:app_local_only@$(PG)/$(DB)?sslmode=disable
DISPATCHER_URL ?= postgres://salesflow_dispatcher:dispatcher_local_only@$(PG)/$(DB)?sslmode=disable
TEST_DB     ?= $(DB)_test
SQLC        ?= ./.bin/sqlc

infra:
	docker compose up -d postgres s3mock

up:
	docker compose up -d --build

down:
	docker compose down

migrate:
	cd backend && DATABASE_URL='$(MIGRATOR_URL)' go run ./cmd/migrate up

sqlc:
	cd backend && $(SQLC) generate

sqlc-check: sqlc
	git diff --exit-code -- backend/db/generated

openapi:
	cd backend && go run ./tools/openapigen
	cd web && pnpm api:types

openapi-check:
	cd backend && go run ./tools/openapigen -check
	cd web && pnpm exec openapi-typescript ../contracts/openapi.yaml -o src/lib/api/schema.d.ts --check
	npx --yes @redocly/cli@1.34.4 lint contracts/openapi.yaml

lint-go:
	cd backend && test -z "$$(gofmt -l .)" && go vet ./...

test-go:
	cd backend && go test ./...

test-db:
	cd backend && \
	TEST_MIGRATOR_DATABASE_URL='postgres://salesflow_migrator:migrator_local_only@$(PG)/$(TEST_DB)?sslmode=disable' \
	TEST_APP_DATABASE_URL='postgres://salesflow_app:app_local_only@$(PG)/$(TEST_DB)?sslmode=disable' \
	TEST_DISPATCHER_DATABASE_URL='postgres://salesflow_dispatcher:dispatcher_local_only@$(PG)/$(TEST_DB)?sslmode=disable' \
	go test -count=1 ./tests/integration/...

typecheck:
	cd web && pnpm exec tsc --noEmit

test-web:
	cd web && pnpm test

# Live reload: air rebuilds and restarts the binary when .go or .sql files
# change (install: go install github.com/air-verse/air@latest). Without air,
# the targets fall back to a plain go run.
live = if command -v air >/dev/null; then \
	air -build.cmd "go build -o .air/$(1) ./cmd/$(1)" -build.entrypoint ".air/$(1)" \
	    -build.include_ext "go,sql" -build.exclude_dir ".air,.bin,tests,tools,db/generated/.cache" -build.delay 300 -tmp_dir .air; \
	else go run ./cmd/$(1); fi

dev-api:
	cd backend && DATABASE_URL='$(APP_URL)' sh -c '$(call live,api)'

dev-worker:
	cd backend && DATABASE_URL='$(APP_URL)' sh -c '$(call live,worker)'

dev-scheduler:
	cd backend && DATABASE_URL='$(DISPATCHER_URL)' sh -c '$(call live,scheduler)'

dev-web:
	cd web && pnpm dev

# ---------------------------------------------------------------------------
# DevSecOps gates (devsecops skill). Docker only: nothing to install.
TRIVY ?= aquasec/trivy:0.77.0

sec:  ## secrets in history (gitleaks) + dependencies, secrets and IaC (Trivy)
	docker run --rm -v "$(CURDIR):/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.0 git /repo --config /repo/.gitleaks.toml --redact --no-banner
	docker run --rm -v "$(CURDIR):/repo:ro" -v trivy-cache:/root/.cache -w /repo $(TRIVY) fs --config trivy.yaml --ignorefile .trivyignore.yaml .

lint-docker:
	for f in backend/Dockerfile web/Dockerfile; do \
	  docker run --rm -i -v "$(CURDIR)/.hadolint.yaml:/.config/hadolint.yaml:ro" hadolint/hadolint:v2.16.1 hadolint - < $$f || exit 1; \
	done

images: lint-docker  ## build both images and gate them with Trivy
	docker build -t salesflow-backend:local backend
	docker build -t salesflow-web:local web
	for i in backend web; do \
	  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v "$(CURDIR):/repo:ro" -v trivy-cache:/root/.cache -w /repo $(TRIVY) image \
	    --ignorefile .trivyignore.yaml --scanners vuln,secret --ignore-unfixed --severity HIGH,CRITICAL --exit-code 1 salesflow-$$i:local || exit 1; \
	done

k8s-validate:  ## kustomize + kubeconform + Kyverno + Trivy, and the Argo CD apps
	./infrastructure/scripts/validate-k8s.sh
	./infrastructure/scripts/validate-argocd.sh

tf-validate:
	./infrastructure/scripts/validate-terraform.sh

ansible-lint:
	./infrastructure/scripts/validate-ansible.sh

lint-actions:
	docker run --rm -v "$(CURDIR):/repo" -w /repo rhysd/actionlint:1.7.12

platform: k8s-validate tf-validate ansible-lint lint-actions

# SonarQube analysis (local server: infrastructure/sonarqube/compose.yaml).
SONAR_HOST_URL ?= http://localhost:9000
sonar:
	cd backend && go test -coverprofile=coverage.out -json ./... > test-report.json
	cd web && pnpm test:coverage
	docker run --rm --network host -e SONAR_HOST_URL=$(SONAR_HOST_URL) -e SONAR_TOKEN -v "$(CURDIR):/usr/src" sonarsource/sonar-scanner-cli:11
