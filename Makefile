# Mayfly build and proof targets. The Go build is pure Go (CGO_ENABLED=0) and
# produces a single static Linux binary; the sandbox init helper is a separate
# static C binary embedded with go:embed (prebuilt binaries live in
# internal/sandbox/embed, see scripts/build-helper.sh to rebuild).

GO ?= go
GOFLAGS ?=
VERSION := $(shell sed -n 's/^const Version = "\(.*\)"/\1/p' internal/model/model.go)
LDFLAGS := -s -w
BIN := bin/mayfly
RESULTS := benchmarks/results
HOST_UID := $(shell id -u 2>/dev/null || echo 0)
RUN_DIR ?= /tmp/mayfly-$(HOST_UID)
HOME_DIR ?= $(HOME)/.mayfly
# Set to 1 on hosts where /sys/fs/cgroup is not delegated (falls back to rlimits).
NO_CGROUP ?=

.PHONY: all build helper test vet fmt linux-amd64 linux-arm64 clean doctor setup \
        security security-local bench proof

all: build

build: linux-amd64

linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/mayfly

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)-arm64 ./cmd/mayfly

helper:
	./scripts/build-helper.sh

fmt:
	$(GO) fmt ./...

vet:
	GOOS=linux $(GO) vet ./...

test:
	$(GO) test ./...

clean:
	rm -rf bin

# ---- zero-config local checks (run on Linux) --------------------------------

setup: build
	$(BIN) setup

doctor: build
	$(BIN) doctor $(if $(NO_CGROUP),--no-cgroup,)

# Run the adversarial suite against an in-process engine (auto-bootstraps the
# rootfs). Writes raw evidence to benchmarks/results.
security-local: build
	mkdir -p $(RESULTS)
	$(BIN) security-test --local $(if $(NO_CGROUP),--no-cgroup,) \
	  --json-out $(RESULTS)/security-report.local.json \
	  --md-out $(RESULTS)/security-report.local.md \
	  --note "Invocation: make security-local"

# Run the adversarial suite through the daemon API. Starts a private daemon on
# a temporary socket unless MAYFLY_TARGET is provided.
MAYFLY_TARGET ?=
security: build
	mkdir -p $(RESULTS)
	@set -eu; \
	if [ -n "$(MAYFLY_TARGET)" ]; then \
	  $(BIN) security-test --target "$(MAYFLY_TARGET)" \
	    --json-out $(RESULTS)/security-report.json \
	    --md-out $(RESULTS)/security-report.md \
	    --note "Invocation: make security MAYFLY_TARGET=$(MAYFLY_TARGET)"; \
	else \
	  sock="$$(mktemp -d)/mayfly.sock"; \
	  $(BIN) daemon --socket "$$sock" --no-warmup $(if $(NO_CGROUP),--no-cgroup,) >/dev/null 2>$$sock.log & pid=$$!; \
	  trap 'kill $$pid 2>/dev/null || true; wait $$pid 2>/dev/null || true' EXIT INT TERM; \
	  i=0; while [ $$i -lt 100 ]; do [ -S "$$sock" ] && break; sleep 0.1; i=$$((i+1)); done; \
	  $(BIN) security-test --socket "$$sock" \
	    --json-out $(RESULTS)/security-report.json \
	    --md-out $(RESULTS)/security-report.md \
	    --note "Invocation: make security (private daemon on a Unix socket)"; \
	fi

# Full performance proof: start a private daemon, run cold-start sampling and
# 500 concurrent live code evaluations, save JSON + Markdown evidence.
BENCH_ARGS ?=
bench: build
	mkdir -p $(RESULTS)
	@set -eu; \
	sock="$$(mktemp -d)/mayfly.sock"; \
	rd="$$(mktemp -d)"; \
	$(BIN) daemon --socket "$$sock" --run-dir "$$rd" $(if $(NO_CGROUP),--no-cgroup,) 2>$$rd/daemon.log & pid=$$!; \
	trap 'kill $$pid 2>/dev/null || true; wait $$pid 2>/dev/null || true' EXIT INT TERM; \
	i=0; while [ $$i -lt 200 ]; do [ -S "$$sock" ] && break; sleep 0.1; i=$$((i+1)); done; \
	cat $$rd/daemon.log >&2; \
	$(BIN) bench --socket "$$sock" $(BENCH_ARGS) \
	  --json-out $(RESULTS)/benchmark.json \
	  --md-out $(RESULTS)/benchmark.md \
	  --note "Invocation: make bench $(BENCH_ARGS)" >/dev/null; \
	rc=$$?; kill $$pid 2>/dev/null || true; wait $$pid 2>/dev/null || true; \
	echo "benchmark reports written to $(RESULTS)/benchmark.{json,md} (exit $$rc)"; \
	exit $$rc

proof: test vet build security bench
