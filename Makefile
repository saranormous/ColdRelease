GO ?= go
PYTHON ?= python3
ANSIBLE_PLAYBOOK ?= ansible-playbook
OUT ?= inventory-demo
ARCH ?= $(shell $(GO) env GOARCH)
DIST ?= dist
RELEASE_VERSION ?=

.PHONY: build test vet race drill inventory-demo inventory-check check-publisher check-fleet check-node check-model package provider-starter check

build:
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -o bin/coldrelease ./cmd/coldrelease
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -o bin/coldrelease-inventory ./cmd/coldrelease-inventory

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

race:
	$(GO) test -race ./...

drill:
	GO="$(GO)" ./scripts/drill.sh

inventory-demo:
	GO="$(GO)" ./scripts/inventory-demo.sh "$(OUT)"

inventory-check:
	@work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
		GO="$(GO)" ./scripts/inventory-demo.sh "$$work/report"

check-publisher: build
	$(PYTHON) scripts/check-publisher.py --verifier bin/coldrelease --starter examples/provider

check-fleet: build
	$(PYTHON) scripts/check-fleet.py --go "$(GO)" --ansible "$(ANSIBLE_PLAYBOOK)" --verifier bin/coldrelease

check-node: build
	@work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
		CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -o "$$work/drill-fixtures" ./cmd/drill-fixtures && \
		./scripts/check-node.sh "$(CURDIR)/bin/coldrelease" "$$work/drill-fixtures"

check-model:
	@test -r "$(TLC_JAR)" || { echo "Set TLC_JAR to the path of tla2tools.jar" >&2; exit 1; }
	@work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
		java -Djava.rmi.server.hostname=127.0.0.1 -XX:+UseParallelGC -cp "$(TLC_JAR)" \
		tlc2.TLC -workers 2 -metadir "$$work" -config formal/Recovery.cfg formal/Recovery.tla

package:
	GO="$(GO)" RELEASE_VERSION="$(RELEASE_VERSION)" ./scripts/package.sh "$(ARCH)" "$(DIST)"

provider-starter:
	./scripts/package-provider-starter.sh "$(DIST)"

check: vet race drill inventory-check check-node
