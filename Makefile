VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOLANGCI ?= golangci-lint

.PHONY: all build web go test test-go test-web lint fmt dev dev-env docker validate-tools smoke sqlc clean

all: build

build: web go

web:
	cd web && npm ci --no-audit --no-fund && npm run build

go:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ciganskatorba ./cmd/ciganskatorba

test: test-go test-web smoke

test-go:
	go test -race -count=1 ./...

test-web:
	cd web && npm test

smoke:
	tools/test/smoke.sh
	python3 -m unittest discover -s tools/test -p 'test_push_cookies.py'
	@if python3 -c 'import gallery_dl' 2>/dev/null; then \
		python3 -m unittest discover -s tools/test -p 'test_gallery_dl*.py'; \
	else echo "skipping gallery-dl config tests (pip install gallery-dl)"; fi

lint:
	@test -z "$$(gofmt -l $$(git ls-files '*.go'))" || (gofmt -l $$(git ls-files '*.go'); exit 1)
	$(GOLANGCI) run ./...
	cd web && npm run lint && npm run check
	shellcheck --severity=style tools/builtin/*/*.sh contrib/push-cookies/*.sh tools/test/*.sh

fmt:
	gofmt -w $$(git ls-files '*.go')
	cd web && npm run format

validate-tools:
	go run ./cmd/ciganskatorba validate-tools tools/builtin

# Local development: Go server on :8080 proxying the UI to the Vite dev server on :5173.
DEV_ENV = CT_PASSWORD=dev CT_CONFIG_DIR=$(CURDIR)/dev/config CT_DATA_DIR=$(CURDIR)/dev/data \
	CT_BUILTIN_TOOLS_DIR=$(CURDIR)/tools/builtin CT_WORK_DIR=$(CURDIR)/dev/work \
	CT_DEV_PROXY=http://localhost:5173 CT_LOG_LEVEL=debug CT_COOKIE_SECURE=false HOME=$(CURDIR)/dev/config/home

dev-env:
	mkdir -p dev/config dev/data/sample dev/work

dev: dev-env
	cd web && npm run dev -- --port 5173 & \
	if command -v air >/dev/null; then \
		$(DEV_ENV) air --build.cmd "go build -o ./dev/ciganskatorba ./cmd/ciganskatorba" --build.bin "./dev/ciganskatorba" --build.exclude_dir "web,dev,node_modules"; \
	else \
		$(DEV_ENV) go run ./cmd/ciganskatorba serve; \
	fi

sqlc:
	docker run --rm --user "$(shell id -u):$(shell id -g)" -v "$(CURDIR):/src:z" -w /src sqlc/sqlc:1.31.1 generate

docker:
	docker build -t ciganskatorba:dev --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) .

clean:
	rm -rf bin dev/work web/.svelte-kit
