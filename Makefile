# SPDX-License-Identifier: Apache-2.0

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
IMAGE   ?= kubeshrink:dev
# golangci-lint and govulncheck are pinned, each in its own module under tools/,
# so neither changes the other's dependencies or KubeShrink's. Dependabot
# proposes updates.
GOLANGCI_LINT := go tool -modfile=tools/golangci-lint/go.mod golangci-lint
GOVULNCHECK   := go tool -modfile=tools/govulncheck/go.mod govulncheck
ACTIONLINT    := go tool -modfile=tools/actionlint/go.mod actionlint
# zizmor is a Python tool, run here through uv; CI runs the same version through
# zizmor-action. Set ZIZMOR=zizmor to use an installed copy.
ZIZMOR_VERSION := 1.33.1
ZIZMOR         ?= uvx zizmor@$(ZIZMOR_VERSION)
# Trivy runs from its official image, pinned by digest (bump it by hand;
# Dependabot does not read Makefiles). Its vulnerability database is cached in
# a Docker volume and refreshed when a newer one is published.
TRIVY_IMAGE ?= aquasec/trivy:0.76.2@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb
TRIVY_RUN   := docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v kubeshrink-trivy-cache:/root/.cache/trivy

.PHONY: all build plugin test lint vuln fmt example chart image clean

all: lint test build

build: ## Build bin/kubeshrink with version info
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kubeshrink ./cmd/kubeshrink

plugin: build ## Also produce bin/kubectl-shrink so `kubectl shrink` works when it is on PATH
	cp bin/kubeshrink bin/kubectl-shrink

test: ## Run unit tests with the race detector
	go test -race ./...

.PHONY: goldens
goldens: ## Rewrite the golden files after an intended output change, then review the diff
	go test ./cmd/kubeshrink -run TestGolden -update

lint: ## Run golangci-lint, at the version pinned in tools/golangci-lint
	$(GOLANGCI_LINT) run

vuln: ## Check dependencies for known vulnerabilities, with the govulncheck pinned in tools/govulncheck
	$(GOVULNCHECK) ./...

.PHONY: lint-workflows actionlint zizmor
lint-workflows: actionlint zizmor ## Lint .github/workflows with actionlint and zizmor

actionlint: ## Lint the workflows with the actionlint pinned in tools/actionlint
	$(ACTIONLINT)

zizmor: ## Audit the workflows for security problems with zizmor (needs uv, or ZIZMOR=zizmor)
	$(ZIZMOR) .github/workflows

fmt:
	gofmt -s -w .

example: build ## Explain the synthetic weekend example
	./bin/kubeshrink explain nodes -f examples/weekend-scale-down

# Any well-formed digest, to check how the chart renders a pinned image.
CHART_TEST_DIGEST := sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
# The released image, and the release the chart installs by default.
RELEASE_IMAGE     := ghcr.io/atiasadir/kubeshrink
CHART_APP_VERSION := $(shell awk -F': *' '$$1 == "appVersion" { gsub(/"/, "", $$2); print $$2 }' charts/kubeshrink/Chart.yaml)

chart: ## Lint the Helm chart, render it with each monitor and check the image reference
	helm lint --strict charts/kubeshrink
	helm template kubeshrink charts/kubeshrink > /dev/null
	helm template kubeshrink charts/kubeshrink --set serviceMonitor.enabled=true > /dev/null
	helm template kubeshrink charts/kubeshrink --set podMonitor.enabled=true > /dev/null
	helm template kubeshrink charts/kubeshrink | grep -q 'image: "$(RELEASE_IMAGE):$(CHART_APP_VERSION)"'
	helm template kubeshrink charts/kubeshrink --set image.digest=$(CHART_TEST_DIGEST) | grep -q 'image: "$(RELEASE_IMAGE)@$(CHART_TEST_DIGEST)"'
	helm template kubeshrink charts/kubeshrink --set image.tag=v1 --set image.digest=$(CHART_TEST_DIGEST) | grep -q 'image: "$(RELEASE_IMAGE):v1@$(CHART_TEST_DIGEST)"'
	helm template kubeshrink charts/kubeshrink --set image.repository=kubeshrink --set image.tag=dev | grep -q 'image: "kubeshrink:dev"'
	! helm template kubeshrink charts/kubeshrink --set image.digest=latest > /dev/null 2>&1

.PHONY: release-check
release-check: ## Fail unless the chart's appVersion is VERSION without its v (the release workflow runs this first)
	@if [ "$(CHART_APP_VERSION)" != "$(VERSION:v%=%)" ]; then \
		echo 'charts/kubeshrink/Chart.yaml: appVersion is "$(CHART_APP_VERSION)", but the release is $(VERSION). Set appVersion to "$(VERSION:v%=%)" so the chart installs this release by default.' >&2; \
		exit 1; \
	fi
	@echo 'appVersion $(CHART_APP_VERSION) matches $(VERSION)'

image: ## Build the container image locally; nothing is pushed
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE) .

.PHONY: scan sbom
scan: ## Scan the local image: list every finding, fail on fixable HIGH or CRITICAL ones
	$(TRIVY_RUN) $(TRIVY_IMAGE) image --no-progress $(IMAGE)
	$(TRIVY_RUN) $(TRIVY_IMAGE) image --no-progress --quiet --exit-code 1 --severity HIGH,CRITICAL --ignore-unfixed $(IMAGE)

sbom: ## Write a CycloneDX SBOM of the local image to dist/kubeshrink.cdx.json
	mkdir -p dist
	$(TRIVY_RUN) -v $(CURDIR)/dist:/out $(TRIVY_IMAGE) image --no-progress --quiet --format cyclonedx --output /out/kubeshrink.cdx.json $(IMAGE)

# End-to-end tests run on a throwaway kind cluster that exists only for the run.
KIND           ?= go run sigs.k8s.io/kind@v0.33.0
E2E_CLUSTER    ?= kubeshrink-e2e
E2E_NODE_IMAGE ?= kindest/node:v1.35.8@sha256:07b2536e30b803ed61d1677a79df6115f798ce64c80f9e22f6ed45afd09323c0

.PHONY: e2e
e2e: ## Test the CLI and the chart on a throwaway kind cluster (needs Docker, kubectl and helm)
	$(MAKE) image IMAGE=kubeshrink:e2e
	KIND="$(KIND)" E2E_CLUSTER=$(E2E_CLUSTER) E2E_NODE_IMAGE=$(E2E_NODE_IMAGE) test/e2e/run.sh

clean:
	rm -rf bin dist
