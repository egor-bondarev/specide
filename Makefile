.PHONY: generate test test-go test-web fuzz web build run dev-web bruno spike e2e image e2e-image test-integration

# Local demo: serve this repository itself unless SPECIDE_REMOTE_URL is set.
SPECIDE_REMOTE_URL ?= $(CURDIR)
export SPECIDE_REMOTE_URL

generate:
	go generate ./...
	cd web && pnpm generate

test: test-go test-web

test-go:
	go test -race ./...

test-web:
	cd web && pnpm typecheck && pnpm test

# Push and pull against a real Gitea over SSH (testcontainers, needs Docker).
test-integration:
	go test -race -tags integration -run Gitea ./internal/gitservice/

fuzz:
	go test ./internal/pathguard -run '^$$' -fuzz FuzzCheck -fuzztime 30s

# Builds the frontend into internal/webui/dist, where go:embed picks it up.
web:
	cd web && pnpm install --frozen-lockfile && pnpm build

build: web
	go build -o bin/specide ./cmd/specide

run: build
	./bin/specide serve

# Frontend with hot reload on :5173; needs `make run` (or the binary) on :8080 for /api.
dev-web:
	cd web && pnpm dev

# Requires a running server (make run), the Bruno CLI, a user "dev" and its
# password in SPECIDE_PASSWORD.
bruno:
	cd api/bruno && bru run --env local

# Round-trip spike of WYSIWYG candidates; add real specs with SPIKE_CORPUS=dir1:dir2.
spike:
	cd web && pnpm spike

# Browser scenarios on a temporary remote, against the binary from `make build`.
e2e: build
	cd web && pnpm e2e

IMAGE ?= specide:dev

image:
	docker build --tag $(IMAGE) .

# The same scenarios against a container started from $(IMAGE).
e2e-image: image
	cd web && E2E_IMAGE=$(IMAGE) pnpm e2e
