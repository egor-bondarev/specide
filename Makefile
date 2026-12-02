.PHONY: generate test fuzz build run bruno

# Local demo: serve this repository itself unless SPECIDE_REMOTE_URL is set.
SPECIDE_REMOTE_URL ?= $(CURDIR)
export SPECIDE_REMOTE_URL

generate:
	go generate ./...

test:
	go test -race ./...

fuzz:
	go test ./internal/pathguard -run '^$$' -fuzz FuzzCheck -fuzztime 30s

build:
	go build -o bin/specide ./cmd/specide

run: build
	./bin/specide serve

# Requires a running server (make run) and the Bruno CLI.
bruno:
	cd api/bruno && bru run --env local
