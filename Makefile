# Scrinium developer commands. Run `make help` for a list.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
IMAGE   ?= localhost/scrinium:dev
# Podman, or Docker if there is only that.
ENGINE  ?= $(shell command -v podman >/dev/null 2>&1 && echo podman || echo docker)
export ENGINE
DATA    ?= ./.data
# Plain-HTTP cookies are for local development only.
DEV_ENV := SCRINIUM_DATA_DIR=$(DATA) SCRINIUM_LOG_LEVEL=debug SCRINIUM_INSECURE_COOKIES=1 SCRINIUM_SECRET_KEY_FILE=$(DATA)/secret.key SCRINIUM_DAV_URL=http://localhost:5232
LDFLAGS := -s -w -X main.version=$(VERSION)
# Not a "tool" in go.mod, which would add the modules that sqlc needs to those of
# Scrinium. TestSQLC reads the version here.
SQLC    := CGO_ENABLED=0 go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0

# The same for this one.
GOVULN  := CGO_ENABLED=0 go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Neither is this one of the packages in web/package.json. It brings Firefox and WebKit with it.
PLAYWRIGHT := playwright-core@1.66.1
# In a folder of its own, because npm would change the versions of the others.
BROWSERS   := web/node_modules/.browsers

.DEFAULT_GOAL := help
.PHONY: help deps web build run dev-api dev-web types sqlc locales test browsers test-browsers test-safari container services-up services-down rustical-user seed app-up app-down compose-test licenses audit demo pictures clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

deps: ## First-time setup: resolve Go modules and install frontend packages
	go mod tidy
	cd web && npm ci

web: ## Build the frontend into web/dist
	cd web && npm run build

build: web ## Build bin/scrinium with the frontend embedded
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/scrinium ./cmd/scrinium

# Encrypts mail passwords in the local database. Deployments keep the key
# apart from the data, see docs/install.md.
$(DATA)/secret.key:
	mkdir -p $(DATA)
	umask 077 && go run ./cmd/scrinium keygen > $@.tmp && mv $@.tmp $@

run: build $(DATA)/secret.key ## Build and run locally on :8080 with data in ./.data
	$(DEV_ENV) ./bin/scrinium

# qps is the code for a language that is none. It shows texts that are still in
# the code: everything else is in brackets.
dev-api: $(DATA)/secret.key locales ## Run the Go server on :8080 (terminal 1)
	mkdir -p $(DATA)/locales && cp web/locales/testdata/pseudo.json $(DATA)/locales/qps.json
	$(DEV_ENV) go run ./cmd/scrinium

dev-web: ## Run Vite with hot reload on :5173, proxying the API (terminal 2)
	cd web && npm run dev

types: ## Update what the frontend knows about the API and the texts
	go test ./internal/server -run TestAPI -count=1 -update-types

sqlc: ## Write the Go code for the queries in .sql files, after changing them or the schema
	$(SQLC) generate

licenses: ## Write the list of licences for "About Scrinium", after changing a dependency
	cd web && node scripts/licenses.mjs

audit: ## Look for known holes in the packages of the program and of the browser
	$(GOVULN) ./...
	cd web && npm audit --omit=dev

locales: ## Compare the languages with English, and write the pseudo-language
	cd web && npm run --silent locales

test: ## Run the Go and TypeScript tests and type checks
	go vet ./...
	go test ./...
	cd web && npm run typecheck && npm test

browsers: ## Get Firefox and WebKit, the engine of Safari, for the tests of the pages (600 MB)
	mkdir -p $(BROWSERS)
	npm install --prefix $(BROWSERS) --no-package-lock --no-audit --no-fund $(PLAYWRIGHT)
	node $(BROWSERS)/node_modules/playwright-core/cli.js install $(WITH_DEPS) firefox webkit

# On GitHub, failures are shown at the run, too.
REPORT  := $(if $(GITHUB_ACTIONS),--test-reporter=spec --test-reporter-destination=stdout --test-reporter=./scripts/onGitHub.mjs --test-reporter-destination=stdout)
ENGINES ?= webkit firefox
SHARD   ?= 1/1
test-browsers: ## Test the pages in these, too, after `make browsers`
	cd web && for engine in $(ENGINES); do echo "== $$engine" && SCRINIUM_TEST_ENGINE=$$engine node --test --test-isolation=none --test-force-exit $(REPORT) --test-shard=$(SHARD) scripts/screens/*.test.mjs || exit 1; done

test-safari: ## Test writing and the menu in Safari itself (on a Mac, after sudo safaridriver --enable). Nothing can drag there
	cd web && SCRINIUM_TEST_ENGINE=safari node --test --test-isolation=none --test-force-exit $(REPORT) $(addprefix scripts/screens/,$(addsuffix .test.mjs,editor images templates compose front menu))

container: ## Build the container image $(IMAGE)
	$(ENGINE) build -f Containerfile --build-arg VERSION=$(VERSION) -t $(IMAGE) .

services-up: ## Start the test servers: GreenMail and Dovecot (mail), Radicale and RustiCal (calendars, contacts)
	sh dev/services.sh up

services-down: ## Stop the test servers
	sh dev/services.sh down

rustical-user: ## Create the RustiCal dev user "dev" and print an app token for the tests
	@token=$$(sh dev/services.sh token) && echo "export SCRINIUM_TEST_RUSTICAL=$$token"

seed: ## Send test messages to alice@example.test
	sh dev/seed.sh

app-up: container services-up ## Run the built image next to the test servers on :8080
	sh dev/services.sh app

app-down: ## Stop the image that app-up has started, but not the test servers
	sh dev/services.sh app-down

compose-test: container ## Try deploy/compose.yaml from nothing to the first mail, with the built image
	sh dev/compose-test.sh $(IMAGE)

demo: ## Build the demo without a server into web/dist-demo, see docs/demo.md
	cd web && npm run build:demo

pictures: ## Take the pictures of the README again, and write its icons (needs Chrome)
	cd web && node scripts/pictures.mjs

clean: ## Remove build output and local data
	rm -rf bin $(DATA)
	cd web && node scripts/clean-dist.mjs
