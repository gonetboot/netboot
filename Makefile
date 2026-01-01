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

# The version comes from the tag when there is one and from the checkout
# otherwise, so a locally built binary is always identifiable. Released builds
# take it from the tag in release.yml instead. The VERSION file is what the
# next release will be called; tag.yml turns it into a tag on master.
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS       := -s -w -X main.Version=$(VERSION)
BINARY        := netboot
DOCKER_IMAGE  ?= gonetboot/netboot

# The coverage floor. Start where the suite actually is and raise it; a floor
# nobody can reach gets lowered, and a floor that is lowered once stops meaning
# anything.
COVERAGE_FLOOR ?= 70.0

# The Go release named in go.mod, as a toolchain name. golangci-lint is built
# against one Go release and cannot type-check the standard library of a newer
# one — it panics with a stack trace rather than reporting anything, which
# reads like a broken checkout rather than a mismatched linter. Pinning it to
# the version this module already asks for keeps `make lint` working on a
# machine whose default Go has moved on, and is what CI does by installing that
# version in the first place.
GO_TOOLCHAIN := go$(shell awk '/^go /{print $$2; exit}' go.mod)

# Development database ports are offset so they cannot collide with an engine
# already running on the machine.
export TEST_POSTGRES_DSN ?= postgres://netboot:netboot@127.0.0.1:55432/netboot?sslmode=disable&TimeZone=UTC
export TEST_MYSQL_DSN    ?= netboot:netboot@tcp(127.0.0.1:53306)/netboot?charset=utf8mb4&parseTime=True&loc=UTC
export TEST_MARIADB_DSN  ?= netboot:netboot@tcp(127.0.0.1:53307)/netboot?charset=utf8mb4&parseTime=True&loc=UTC

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-16s\033[0m %s\n", $$1, $$2}'

.PHONY: ui
ui: ## Build the Vue SPA into build/spa
	@if [ -d frontend ]; then \
		cd frontend && npm ci && npm run build; \
	else \
		echo ">> frontend/ does not exist yet; skipping"; \
	fi

.PHONY: ui-dev
ui-dev: ## Run the Vite dev server (proxies /api and /health to the Go server)
	cd frontend && npm run dev

# build depends on ui, and that ordering is the whole point of the target.
# //go:embed resolves at compile time, so building the binary before the SPA
# produces a server that compiles cleanly and serves a 404 on its front page.
.PHONY: build
build: ui build-bin ## Build the binary with the SPA embedded

.PHONY: build-bin
build-bin: ## Build the binary without rebuilding the SPA
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o build/bin/$(BINARY) .

.PHONY: run
run: ui ## Run the server from source, rebuilding the SPA first
	go run -ldflags "$(LDFLAGS)" .

.PHONY: run-bin
run-bin: ## Run the server from source without rebuilding the SPA
	go run -ldflags "$(LDFLAGS)" .

.PHONY: up
up: ## Start PostgreSQL, MySQL and MariaDB for the test suite
	docker compose --profile dev up -d

.PHONY: down
down: ## Stop the development databases
	docker compose --profile dev down -v

.PHONY: test
test: ## Run the suite (SQLite where a database is involved; needs nothing installed)
	go test -race -shuffle=on ./...

# -p 1 because the shared engines are one database: packages running in
# parallel would drop each other's tables between a create and a select.
.PHONY: test-all
test-all: test test-postgres test-mysql test-mariadb ## Run the suite against every supported engine

.PHONY: test-postgres
test-postgres: ## Run the suite against PostgreSQL
	TEST_DIALECT=postgres go test -race -shuffle=on -p 1 ./...

.PHONY: test-mysql
test-mysql: ## Run the suite against MySQL
	TEST_DIALECT=mysql go test -race -shuffle=on -p 1 ./...

.PHONY: test-mariadb
test-mariadb: ## Run the suite against MariaDB
	TEST_DIALECT=mariadb TEST_MYSQL_DSN="$(TEST_MARIADB_DSN)" go test -race -shuffle=on -p 1 ./...

# -coverpkg=./... so a package covered only by another package's tests is
# counted. Without it the api tests appear to cover nothing but api.
.PHONY: cover
cover: ## Run tests with a coverage report
	go test -coverpkg=./... -coverprofile=coverage.out -p 1 ./...
	@go tool cover -func=coverage.out | tail -1

.PHONY: cover-html
cover-html: cover ## Open the coverage report in a browser
	go tool cover -html=coverage.out

.PHONY: cover-check
cover-check: cover ## Fail if coverage has fallen below the floor
	@total=$$(go tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
	echo ">> coverage $$total% (floor $(COVERAGE_FLOOR)%)"; \
	awk -v t="$$total" -v f="$(COVERAGE_FLOOR)" 'BEGIN { exit (t+0 < f+0) }' || { \
		echo ">> coverage $$total% is below the floor of $(COVERAGE_FLOOR)%"; exit 1; }

.PHONY: lint
lint: ## Run golangci-lint
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo ">> golangci-lint is not installed: https://golangci-lint.run/welcome/install/"; exit 1; }
	GOTOOLCHAIN=$(GO_TOOLCHAIN) golangci-lint run

.PHONY: typecheck
typecheck: ## Type-check the frontend
	cd frontend && npm run typecheck

.PHONY: fmt
fmt: ## Format Go sources
	gofmt -w -s $$(find . -name '*.go' -not -path './build/spa/*')

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: tidy
tidy: ## Tidy go.mod and fail if it was not already tidy
	go mod tidy
	git diff --exit-code -- go.mod go.sum

# Only the first three lines are checked, which is what the header's copyright
# line occupies. Cheap, and enough to catch a file added without one.
.PHONY: check-license
check-license: ## Fail if any Go file is missing the licence header
	@missing=$$(for f in $$(find . -name '*.go' -not -path './build/spa/*' -not -path './.gocache/*'); do \
		awk 'NR<=3' $$f | grep -Eq '(Copyright|generated|GENERATED)' || echo $$f; \
	done); \
	if [ -n "$$missing" ]; then echo ">> missing licence header:"; echo "$$missing"; exit 1; fi
	@echo ">> licence headers present"

.PHONY: govulncheck
govulncheck: ## Report known vulnerabilities in the dependency tree
	@command -v govulncheck >/dev/null 2>&1 || go install golang.org/x/vuln/cmd/govulncheck@latest
	govulncheck ./...

# VERSION names the next release and CHANGELOG.md must describe it before
# develop is merged to master; tag.yml refuses to tag otherwise. Checking it here
# means the mismatch is found on the release pull request, not after the merge.
.PHONY: check-changelog
check-changelog: ## Fail if CHANGELOG.md has no release heading for VERSION
	@v=$$(cat VERSION); \
	grep -Eq "^## $$v / [0-9]{4}-[0-9]{2}-[0-9]{2}$$" CHANGELOG.md || { \
		echo ">> CHANGELOG.md has no '## $$v / YYYY-MM-DD' heading for VERSION $$v"; exit 1; }
	@echo ">> CHANGELOG.md describes $$(cat VERSION)"

.PHONY: check
check: fmt vet tidy check-license lint cover-check ## Everything CI runs, locally

.PHONY: docker-build
docker-build: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) -t $(DOCKER_IMAGE):$(VERSION) .

.PHONY: clean
clean: ## Remove build artefacts
	rm -rf build/bin dist stage coverage.out
	find build/spa -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true
