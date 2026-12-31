# Copyright Netboot Authors
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
# http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

SHELL := /bin/bash

# From the tag when there is one, so that it can always be told which build is running. The
# VERSION file is what the next release will be called: release.yml makes a tag of it.
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS      := -s -w -X main.Version=$(VERSION)
DOCKER_IMAGE ?= gonetboot/netboot

# How much of the code the tests have to go through. It only ever goes up.
COVERAGE_FLOOR ?= 97.0

# The Go that go.mod asks for. golangci-lint is built with one release, and cannot read the
# standard library of a newer one.
GO_TOOLCHAIN := go$(shell awk '/^go /{print $$2; exit}' go.mod)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-16s\033[0m %s\n", $$1, $$2}'

# ---- build --------------------------------------------------------------------------------

# What goes into the server when that is compiled has to be there first.
.PHONY: build
build: ui winpe build-bin ## Build the server with all that goes into it

.PHONY: ui
ui: frontend/node_modules/.package-lock.json ## Build only the interface
	cd frontend && npm run build

frontend/node_modules/.package-lock.json: frontend/package-lock.json
	cd frontend && npm ci

# It would have the commit in it, and be another file after each of them.
.PHONY: winpe
winpe: ## Build only what Windows PE fetches files with
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/winpe/netboot-fetch-x86_64.exe ./cmd/netboot-fetch
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/winpe/netboot-fetch-aarch64.exe ./cmd/netboot-fetch

.PHONY: build-bin
build-bin: ## Build only the server, with what goes into it as it was last built
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o build/bin/netboot .

.PHONY: build-for-tests
build-for-tests: ## Build only what the tests in a browser use: a server that answers only this computer, and providers to sign in with
	go build -o build/bin/netboot-for-tests ./testsupport/server
	go build -o build/bin/providers-for-tests ./testsupport/providers

.PHONY: run
run: ui winpe ## Build what goes into the server and run it
	go run -ldflags "$(LDFLAGS)" .

.PHONY: docker-build
docker-build: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(DOCKER_IMAGE):$(VERSION) .

.PHONY: dist
dist: ui winpe ## Build the files of a release into dist, as GitHub does
	scripts/dist.sh

# For a server that cannot fetch it, or while there is none to fetch: docker load --input FILE
.PHONY: dist-image
dist-image: ## Build the container image of a release into dist as well, for PCs and for Arm
	@mkdir -p dist
	set -o pipefail; version=$$(cat VERSION); for arch in amd64 arm64; do \
		docker build --platform linux/$$arch --build-arg VERSION=v$$version --tag $(DOCKER_IMAGE):$$version \
			--output type=docker,dest=- . | gzip > dist/netboot-v$$version-image-$$arch.tar.gz || exit 1; done
	cd dist && sha256sum ./*.tar.gz $$(ls ./*.zip 2>/dev/null) > sha256sums.txt

.PHONY: clean
clean: ## Remove what was built
	rm -rf build/bin dist coverage.out
	find build/spa build/winpe -mindepth 1 ! -name .gitkeep -delete

# ---- the list of systems ------------------------------------------------------------------

# It is changed where it is published, and this is a copy (CONTRIBUTING.md).
.PHONY: catalogue
catalogue: ## Take over the newest list of the systems that Netboot can get
	curl --fail --silent --show-error --output services/catalogue/catalogue.yaml \
		https://raw.githubusercontent.com/gonetboot/manifest/HEAD/v1/catalogue.yaml

# ---- test ---------------------------------------------------------------------------------

.PHONY: test
test: ## Run the server's tests, on SQLite
	go test -race -shuffle=on ./...

.PHONY: up
up: ## Start PostgreSQL, MySQL and MariaDB for the tests
	docker compose --profile dev up --detach --wait dev-postgres dev-mysql dev-mariadb

.PHONY: up-galera
up-galera: ## Start a node of a MariaDB Galera cluster for them
	docker compose --profile galera up --detach --wait dev-galera

.PHONY: down
down: ## Stop them again, which empties them
	docker compose --profile dev --profile galera stop dev-postgres dev-mysql dev-mariadb dev-galera

# Every test has a database of its own, so no engine has to wait for another.
.PHONY: test-all
test-all: ## Run the server's tests on every engine, side by side
	@$(MAKE) --no-print-directory -j 4 test-sqlite test-postgres test-mysql test-mariadb

RACE = -race
.PHONY: test-sqlite test-postgres test-mysql test-mariadb
test-sqlite test-postgres test-mysql test-mariadb: test-%:
	@set -o pipefail; TEST_ENGINE=$* go test $(RACE) -shuffle=on ./... 2>&1 \
		| awk '!/no test files/ {print "$*: " $$0; fflush()}'

# Two parts of this program get in each other's way on every version alike, so nobody looks for
# that again here.
.PHONY: test-on
test-on: ENGINE = $(firstword $(subst :, ,$(DATABASE)))
test-on: ## Run them on another version of a server: make test-on DATABASE=mariadb:11.4
	@echo '{"services": {"dev-$(ENGINE)": {"image": "$(DATABASE)"}}}' \
		| docker compose --file docker-compose.yml --file - --profile dev up --detach --wait dev-$(ENGINE)
	@$(MAKE) --no-print-directory test-$(ENGINE) RACE=

# A cluster takes only what can be copied to its other nodes, and the numbers of its rows do not
# follow one another.
.PHONY: test-galera
test-galera: ## Run them on a node of a cluster: make up-galera test-galera
	@TEST_ENGINE_ADDR=127.0.0.1:56308 $(MAKE) --no-print-directory test-mariadb RACE=

# Of what is there only for tests, nothing is measured.
.PHONY: cover
cover: ## Say how much of the code the tests go through
	@set -o pipefail; go test -coverprofile=coverage.out \
		-coverpkg=$$(go list ./... | grep -vE '/testsupport|/apptest' | paste -s -d , -) ./... \
		| awk '!/^ok|no test files|coverage: 0.0%/'
	@go tool cover -func=coverage.out | awk '/^total:/ { print $$3 " of the code" }'

.PHONY: cover-check
cover-check: cover ## Fail if that is less than the floor
	@go tool cover -func=coverage.out | awk '/^total:/ && $$3 + 0 < $(COVERAGE_FLOOR) { \
		print "it has to be $(COVERAGE_FLOOR)%"; exit 1 }'

.PHONY: test-ui
test-ui: frontend/node_modules/.package-lock.json ## Run the interface's checks and tests
	cd frontend && npm run check

.PHONY: e2e
e2e: ui winpe build-for-tests ## Build everything and try it in Chromium, Firefox and WebKit
	cd frontend && npm run e2e

# Each machine takes 2 to 10 GB of memory, and one with another processor than this computer as
# much of that as it gets. RUN=TestInstall/debian has only some of them.
SIDE_BY_SIDE ?= 2
.PHONY: conformance
conformance: ## Boot and install real machines, those of which something is new: takes QEMU, Docker and time
	nice -n 15 go test -tags conformance -count=1 -v -timeout 24h -parallel $(SIDE_BY_SIDE) $(if $(RUN),-run '$(RUN)') ./conformance

.PHONY: lab-vm
lab-vm: ## Boot a virtual machine from the server that runs here, and watch it
	@scripts/lab-vm.sh

# ---- check --------------------------------------------------------------------------------

.PHONY: check
check: tidy lint check-license cover-check test-ui ## Everything that has to pass, but for the other engines

.PHONY: lint
lint: ## Run golangci-lint
	GOTOOLCHAIN=$(GO_TOOLCHAIN) golangci-lint run

.PHONY: fmt
fmt: ## Format the server's code
	GOTOOLCHAIN=$(GO_TOOLCHAIN) golangci-lint fmt

.PHONY: tidy
tidy: ## Fail if go.mod is not as go mod tidy would have it
	go mod tidy -diff

.PHONY: check-license
check-license: ## Fail if a Go file lacks the licence header
	@missing=$$(git ls-files --cached --others --exclude-standard '*.go' | while read -r f; do \
		[ ! -f "$$f" ] || head -n 1 "$$f" | grep -q '^// Copyright' || echo "$$f"; done); \
	[ -z "$$missing" ] || { echo "no licence header:"; echo "$$missing"; exit 1; }

.PHONY: govulncheck
govulncheck: ## Look for known holes in what this is built from
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# release.yml refuses to make a release that the changelog does not describe.
.PHONY: check-changelog
check-changelog: ## Fail if the changelog does not describe the version in VERSION
	@grep -Eq "^## $$(cat VERSION) / [0-9]{4}-[0-9]{2}-[0-9]{2}$$" CHANGELOG.md || { \
		echo "CHANGELOG.md has no '## $$(cat VERSION) / YYYY-MM-DD'"; exit 1; }
