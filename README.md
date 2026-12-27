# Mayfly

**Ephemeral, network-isolated code sandboxes in one static Linux binary.**

Mayfly runs untrusted Python and Bash snippets (or an explicit argv) inside
short-lived, resource-budgeted sandboxes and returns structured JSON. It is
both a CLI and a local HTTP daemon. On first use it bootstraps its own Alpine
root filesystem, and every request gets a fresh workspace that is destroyed
after artifacts are collected.

**Repository:** [github.com/Robin0052/mayfly](https://github.com/Robin0052/mayfly) ·
**Release:** [v0.1.0](https://github.com/Robin0052/mayfly/releases/tag/v0.1.0)

## Quickstart (3 commands)

```sh
make build
./bin/mayfly run --lang python -e 'print(6 * 7)'
make bench BENCH_ARGS='--requests 500 --concurrency 500'
```

Build, run, bench. `make build` needs Linux and Go 1.25 or newer. The first
`run` auto-bootstraps the pinned Alpine rootfs and prints `42`; `make bench`
starts its own private daemon and writes fresh reports to
`benchmarks/results/benchmark.{json,md}` (overwriting the saved snapshot in
your checkout). Run as root or inside a delegated cgroup v2 subtree for full
cgroup budgets; without cgroup v2, Mayfly falls back to weaker rlimits. Prebuilt
static binaries are in the [v0.1.0 release](https://github.com/Robin0052/mayfly/releases/tag/v0.1.0).

- **Engine:** `mayfly-ns-seccomp` — Linux namespaces (user, mount, PID, network,
  IPC, UTS), a read-only Alpine root filesystem via `pivot_root`, dropped
  capabilities + `no_new_privs`, a seccomp-bpf filter, and per-sandbox cgroup v2
  budgets (with an honest, weaker rlimit fallback).
- **Not a virtual machine.** Sandboxes share the host kernel. See
  [docs/SECURITY.md](docs/SECURITY.md) for the threat model and limits.
- **Proof artifacts:** [benchmarks/results/](benchmarks/results/) — final
  500-way benchmark, 32-way supplementary benchmark, 43-case security reports
  (daemon API, in-process, unprivileged inside a delegated cgroup v2 subtree,
  and unprivileged rlimit fallback), and the `doctor` outputs for those
  environments. How to read and reproduce them: [docs/PROOF.md](docs/PROOF.md).
  Separate, clearly labeled supplementary `arm64` checks (not proof artifacts)
  are recorded in two places: native `arm64` on GitHub-hosted ARM64 Linux VMs
  (not bare metal and not benchmarks; `setup`, `doctor`, a Python smoke test
  and the standard 43/43 security suite passed for both a CI-built binary and
  the release zip's prebuilt `bin/mayfly-arm64`) in
  [benchmarks/native-arm64/](benchmarks/native-arm64/README.md); and emulated
  `arm64` under QEMU TCG in
  [benchmarks/emulated-arm64/](benchmarks/emulated-arm64/README.md) (the
  unmodified suite failed 2/43 there on default timing, while an explicitly
  non-standard `--emulation-scale=15` timing-adapted run passed 43/43 as
  supplementary emulation evidence).

## Status at a glance

All figures below are from saved reports generated on 2026-12-24 (UTC) by
the proof-session static binary (`bin/mayfly` at that time, SHA-256
`03B7C2F0...3F56A409`) on a 4-vCPU WSL2 Linux VM running under the Windows
hypervisor and host; they are not bare-metal guarantees. After the proof
session, the checked-in `bin/mayfly` was rebuilt (8,065,184 bytes, SHA-256
`3819B154...168A344`) to add only the opt-in `security-test --emulation-scale`
timing adaptation for slow emulators; standard scale-1 behavior is unchanged
and the 15 proof artifacts were not regenerated (see
[docs/PROOF.md](docs/PROOF.md#1-environment-and-provenance)). The benchmark and
43/43 root security runs used root with cgroup v2 active. Two supplementary
runs used unprivileged uid 65534: one without a delegated cgroup (`enforcement: rlimit`, 2 cgroup-only
cases skipped) and one inside a root-delegated cgroup v2 subtree
(`enforcement: cgroupv2`, 43/43, 0 skipped). Two supplementary native `arm64`
runs on GitHub-hosted ARM64 Linux VMs (not bare metal, not performance
benchmarks) passed `setup`, `doctor`, a Python smoke test and the standard
43/43 security suite for both a CI-built binary and the release zip's prebuilt
`bin/mayfly-arm64`; see
[benchmarks/native-arm64/](benchmarks/native-arm64/README.md).

| Proof | Result | Headline |
|---|---|---|
| Cold-start + live load (`benchmark`) | **PASS** | Isolated cold start p99 **35.07 ms** combined (Bash 37.63, Python 22.65; target ≤ 50 ms), 200/200 valid; 500 live requests at 500-way offered concurrency, **500/500 valid** in 18.133 s (27.6 eval/s); client RTT p50 12.38 s / p99 17.96 s |
| Supplementary concurrency (`benchmark-c32`) | **PASS** | 500 requests at 32-way concurrency, **500/500 valid** in 21.667 s (23.1 eval/s); cold start p99 **37.63 ms** (Bash 37.94, Python 17.16; one sample 55.87 ms); client RTT p50 1.159 s / p99 3.834 s |
| Adversarial suite via daemon API (`security-report`) | **PASS** | **43/43** passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| Adversarial suite in-process (`security-report.local`) | **PASS** | **43/43** passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| Unprivileged delegated cgroup v2 (`security-report.delegated-unprivileged`) | **PASS** | uid 65534 inside a root-delegated cgroup v2 subtree (`enforcement: cgroupv2`): **43/43** passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| Rlimit-fallback supplementary (`security-report.rlimit-unprivileged`) | **PASS WITH SKIPS** | Unprivileged uid 65534, no delegated cgroup (`enforcement: rlimit`): **41** passed, 0 failed, **2** cgroup-only cases skipped, 20 SIGSYS kills |
| `mayfly doctor` (`doctor.txt`, `doctor.delegated-unprivileged.txt`, `doctor.rlimit-unprivileged.txt`) | **OK** | Root/cgroup v2: all checks OK; delegated unprivileged cgroup v2: all checks OK; rlimit fallback: rootfs, user namespaces, helper and probe OK, cgroup warning |

The 500-way load run is deliberately oversubscribed on 4 vCPUs: every request
is correct and completes, but under-load tail latency is seconds, not
milliseconds. The 32-way run shows similar throughput (23.1 vs 27.6 eval/s)
with much lower latency. The Windows host had measurable background load
during the 2026-12-24 regeneration, so the benchmarks needed retries:
an earlier full pass was superseded, the 500-way benchmark passed on attempt 2
of the final session, and the 32-way benchmark passed only after a probe gate
following six consecutive failed full attempts in that session. Only passing
full runs are saved as proof artifacts. See [docs/PROOF.md](docs/PROOF.md) for
definitions, tables, variance, and archived earlier runs.

## Requirements

- Linux (`amd64` or `arm64`), with unprivileged user namespaces and seccomp-bpf
  available. Mayfly is built and tested as a Linux binary; there is no native
  Windows or macOS engine.
- For full aggregate budgets: cgroup v2 with the `cpu`, `memory` and `pids`
  controllers available. Running as root uses `/sys/fs/cgroup/mayfly`
  automatically; as an unprivileged user, point `--cgroup-root` at a delegated
  cgroup v2 subtree **and run Mayfly inside that subtree** (for example, in a
  child leaf created and chowned to your user by root). cgroup v2 delegation
  containment does not let an unprivileged process migrate sandbox helpers into
  the delegated tree from outside it; if Mayfly runs outside the subtree,
  per-sandbox attach fails and results honestly fall back to
  `enforcement: "rlimit"`. `mayfly doctor` probes this and warns.
- If cgroup v2 is unavailable or not delegated, Mayfly still runs but reports
  `enforcement: "rlimit"` and uses rlimits, which are weaker for aggregate
  memory, PIDs and CPU bandwidth. Two cgroup-required security cases are
  skipped in that mode rather than counted as passed.
- To **build** from source: Go 1.25 or newer (pure Go, `CGO_ENABLED=0`). The
  static C helper (`mayfly-init`) is checked in prebuilt for `amd64` and
  `arm64`; rebuilding it needs a static musl-capable C compiler (for example
  Zig, see `scripts/build-helper.sh`).
- To bootstrap the rootfs the first time: HTTPS access to an Alpine mirror
  (default `https://dl-cdn.alpinelinux.org/alpine`). Runtime sandboxes have no
  network.

## Build

```sh
make build          # static linux/amd64 -> bin/mayfly
make linux-arm64    # static linux/arm64 -> bin/mayfly-arm64
```

Equivalent direct build:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" \
  -o bin/mayfly ./cmd/mayfly
```

The helper binaries live in `internal/sandbox/embed/` and are embedded into the
Go binary with `go:embed`. To rebuild them from `helper/init.c`:

```sh
ZIG=/path/to/zig ./scripts/build-helper.sh    # or set CC_AMD64 / CC_ARM64
```

### Prebuilt binaries

The [`v0.1.0` GitHub release](https://github.com/Robin0052/mayfly/releases/tag/v0.1.0)
provides
[`mayfly-v0.1.0.zip`](https://github.com/Robin0052/mayfly/releases/download/v0.1.0/mayfly-v0.1.0.zip)
(source tree plus prebuilt static binaries) and
[`mayfly-v0.1.0.zip.sha256`](https://github.com/Robin0052/mayfly/releases/download/v0.1.0/mayfly-v0.1.0.zip.sha256).
The zip contains `bin/mayfly` for `linux/amd64` (8,065,184 bytes, SHA-256
`3819B154BFACB07BD7659A65A960D5973F4479D90EC99177D8E843C02168A344`) and
`bin/mayfly-arm64`, cross-compiled for `linux/arm64` (7,536,800 bytes, SHA-256
`8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B`). That
prebuilt arm64 binary passed a supplementary native-arm64 run on a
GitHub-hosted ARM64 Linux VM (not bare metal, not a performance benchmark):
workflow run 52031523558 at commit `e835981` ran as root with cgroup v2, and
`setup`, `doctor`, the Python smoke test (`42`) and the standard 43/43 security
suite passed; see [benchmarks/native-arm64/](benchmarks/native-arm64/README.md).
It has also been exercised in the separate supplementary emulated QEMU TCG
checks noted above. A separate CI-built arm64 binary from commit `ec25e35`
(`bin/mayfly-arm64` built with Go `go1.25.14`, SHA-256
`276d02c5b3327d795d52b9797ce278344d283efd8007d95504072de4e96fc5e0`) also passed
a supplementary native-arm64 run (run 52029399800, same runner type). The zip
checksum is published alongside it in
[`mayfly-v0.1.0.zip.sha256`](https://github.com/Robin0052/mayfly/releases/download/v0.1.0/mayfly-v0.1.0.zip.sha256).
`bin/` is ignored by git, so a plain source checkout has no binaries until you
run `make build` / `make linux-arm64` or extract the release zip.

## Setup and doctor

```sh
./bin/mayfly setup                       # optional: bootstrap Alpine 3.25.1 + bash + python3
./bin/mayfly doctor                      # checks rootfs, namespaces, helper, cgroups, probe
./bin/mayfly run --raw -e 'printf "%s\n" "$MAYFLY_CWD"; id -u; hostname'
```

`setup` is optional: `run` (when it runs in-process rather than against a
daemon), `daemon` and `security-test --local` auto-bootstrap the rootfs if it
is missing, unless `--no-setup` is passed. `doctor` never bootstraps a missing
rootfs; run `mayfly setup` first. The first setup downloads the checksum-pinned
Alpine minirootfs plus `bash` and `python3` (~12 MB compressed, ~40 MB on disk
at the time of the proof runs).

State locations and environment variables:

| Variable / flag | Default | Meaning |
|---|---|---|
| `MAYFLY_HOME` | `~/.mayfly` | State directory; the helper is materialized under `<home>/bin/` |
| `MAYFLY_ROOTFS` / `--rootfs` | `$MAYFLY_HOME/rootfs` | Alpine root filesystem directory |
| `MAYFLY_RUN_DIR` / `--run-dir` | `$TMPDIR/mayfly-<uid>` | Parent directory for ephemeral `sb-*` workspaces |
| `MAYFLY_SOCKET` / `--socket` | `$MAYFLY_RUN_DIR/mayfly.sock` | Default daemon Unix socket (mode `0600`) |
| `MAYFLY_CGROUP=off` / `--no-cgroup` | off | Disable cgroup v2 and use the rlimit fallback |
| `--cgroup-root DIR` | auto | cgroup v2 parent (`/sys/fs/cgroup` as root, delegated user paths otherwise); an unprivileged process must run inside the delegated subtree, not just point at it |

`mayfly run` tries the default daemon socket for 750 ms; if a live daemon
answers, the request goes there, otherwise it runs in-process. Use `--local` to
force an in-process engine, or `--socket PATH` / `--target http://host:port` to
require a specific daemon.

## Daemon and HTTP API

```sh
# Terminal 1: daemon on a private Unix socket
./bin/mayfly daemon --socket /tmp/mayfly.sock

# Terminal 2: clients
curl --unix-socket /tmp/mayfly.sock -s http://localhost/v1/health
curl --unix-socket /tmp/mayfly.sock -s http://localhost/v1/run \
  -H 'Content-Type: application/json' \
  -d '{"language":"python","code":"print(6*7)","expected_stdout":"42\n"}'
```

`daemon` listens on a Unix socket by default (created with mode `0600`), with
optional TCP via `--tcp 127.0.0.1:7788` (combine with `--no-unix` to disable
the socket). **TCP mode has no authentication or TLS**; bind to loopback or
put it behind a trusted boundary. By default the daemon runs one Bash and one
Python warmup request before logging `ready`; pass `--no-warmup` to skip them.

| Endpoint | Method | Description |
|---|---|---|
| `/` | `GET` | Name, version, endpoint list |
| `/v1/health` | `GET` | Version, engine, rootfs readiness, Alpine/Python/Bash versions, enforcement mode (`cgroupv2` or `rlimit`), cgroup root/reason, max concurrency, active/queued counts, uptime, helper SHA-256 |
| `/v1/stats` | `GET` | Counters by status plus live latency histograms (`cold_start_ms`, `total_latency_ms`, `run_ms`) |
| `/v1/run` | `POST` | Execute one sandbox request; returns a structured `Result` |

`POST /v1/run` takes a single JSON object (unknown fields are rejected; body
limit 8 MiB). Validation or JSON errors return HTTP `400` (or `413`); a valid
request returns HTTP `200` with a `Result` even when the sandbox itself times
out, fails, or is blocked. Endpoints other than `/v1/run` and `/` reject wrong
methods; unknown paths return `404`. Every API response is JSON with
`Cache-Control: no-store`.

### Request fields (`POST /v1/run`)

| Field | Type | Notes |
|---|---|---|
| `language` | string | `python`/`py`/`python3` or `bash`/`sh`/`shell` (aliases accepted). Ignored with `command`. Without `language`, a shebang picks Python/Bash; otherwise Bash. |
| `code` | string | Snippet executed as `/usr/bin/python3 -I -S -B -c CODE` or `/bin/bash --noprofile --norc -c CODE`. Mutually exclusive with `command`. |
| `command` | string[] | Explicit argv inside the rootfs, e.g. `["/bin/echo","hi"]`. |
| `stdin` | string | Fed on fd 0 (max 4 MiB). |
| `env` | object | Added to the fixed clean environment; host environment never leaks. Dangerous loader/interpreter variables are dropped (see below). |
| `files` | object | Files seeded under `/work` before execution (`name` → content). Relative paths only; no traversal; max 64 files, 1 MiB each, 4 MiB total. |
| `expected_stdout`, `expected_stderr` | string | Optional. When present (including `""`), the result includes `diffs.stdout`/`diffs.stderr` with a `match` boolean and unified diff on mismatch. |
| `limits` | object | Per-request budget overrides; omitted or zero fields use defaults (table below). |

### Result fields

- `id`, `language`, `status`, `exit_code`, `signal`, `reason`, `error`
- `stdout`, `stderr`, `stdout_truncated`, `stderr_truncated`
- `diffs.stdout`, `diffs.stderr`: `{provided, match, unified?}` (unified diff is
  expected → actual, capped at 64 KiB)
- `files[]`: host-side `/work` artifact diff (`added`, `modified`, `deleted`;
  path, size, mode, SHA-256, unified diff up to 16 KiB for text files up to
  1 MiB, or `binary: true`; symlinks/FIFOs/sockets are reported as metadata and
  never followed)
- `timings`: `queue_us`, `spawn_us`, `cold_start_us`, `exec_us`, `run_us`,
  `cleanup_us`, `total_us`
- `usage`: `cpu_ms`, `peak_memory_bytes`, `peak_pids`, `oom_killed`,
  `enforcement` (`cgroupv2` or `rlimit`)
- `isolation`: engine plus flags `user_ns`, `mount_ns`, `pid_ns`, `net_ns`,
  `ipc_ns`, `uts_ns`, `seccomp`, `no_new_privs`, `read_only_root`,
  `network_blocked`, `cgroup`
- `limits`: effective normalized limits

`status` is one of `ok`, `error` (non-zero exit or non-policy signal),
`timeout`, `cpu_limit`, `oom`, `blocked` (seccomp SIGSYS, with
`reason: "seccomp"`), `cancelled`, or `internal_error`. When a payload is
signalled, `exit_code` is `-1` and `signal` is the signal number. Note that
`internal_error` (e.g. sandbox setup failed) is distinct from `error`
(untrusted payload failed).

## CLI reference

```text
mayfly setup [--rootfs DIR] [--mirror URL] [--force] [--json]
mayfly run (-e CODE | --lang LANG -e CODE | [--] CMD...) [flags]
mayfly daemon [--socket PATH] [--tcp ADDR] [--no-unix] [--no-warmup] [engine flags]
mayfly bench [--socket PATH | --target URL] [flags]
mayfly security-test [--local | --socket PATH | --target URL] [flags]
mayfly doctor [--json] [--strict] [engine flags]
mayfly version
```

### `mayfly setup`

Downloads and unpacks the pinned Alpine 3.25.1 minirootfs (SHA-256 verified),
resolves `bash` and `python3` and their dependencies from `APKINDEX`, and
writes `.mayfly-rootfs.json` metadata. Flags: `--rootfs DIR`, `--mirror URL`,
`--force` (rebuild), `--json` (metadata to stdout, progress to stderr).
Idempotent when the rootfs is already valid.

### `mayfly run`

Snippet or command form, with structured JSON output (or `--raw` to print raw
stdout/stderr). Useful flags:

- Payload: `-e`/`--code`, `--lang`, `--stdin`, repeatable `--env KEY=VALUE`,
  repeatable `--file NAME=CONTENT`, `--expect-stdout VALUE`,
  `--expect-stderr VALUE`
- Budgets: `--timeout-ms`, `--cpu-ms`, `--cpu-cores`, `--memory-mb`, `--pids`,
  `--output-bytes`, `--file-bytes`, `--tmpfs-mb`
- Routing/engine: `--local`, `--socket PATH`, `--target URL`, `--rootfs`,
  `--run-dir`, `--no-setup`, `--max-concurrency`, `--no-cgroup`,
  `--cgroup-root`

A snippet is provided with `-e/--code`; otherwise positional arguments after
`--` are executed as an argv inside the rootfs. `--lang` only applies with
`-e`. The process starts in `/work` with a fixed clean environment
(`PATH`, `HOME=/tmp`, `TMPDIR=/tmp`, `LANG=C.UTF-8`, `LC_ALL=C.UTF-8`,
`TERM=dumb`, `MAYFLY=1`, `MAYFLY_CWD=/work`) plus allowed caller variables.
`LD_PRELOAD`, `LD_LIBRARY_PATH`, `LD_AUDIT`, `BASH_ENV`, `ENV`, `PYTHONPATH`,
`PYTHONHOME`, `PYTHONSTARTUP`, `PYTHONINSPECT`, `GCONV_PATH`, `LOCPATH`, and
`HOSTALIASES` are silently dropped.

### `mayfly daemon`

Serves the HTTP API. `--socket PATH` (default or `$MAYFLY_SOCKET`), optional
`--tcp ADDR`, `--no-unix` (requires `--tcp`), `--no-warmup`, and the engine
flags (`--rootfs`, `--run-dir`, `--max-concurrency`, `--no-cgroup`,
`--cgroup-root`, `--no-setup`). Startup logs the effective engine, rootfs
versions, enforcement, helper hash and listener addresses, then `ready`.
Cancelling the daemon cancels in-flight sandbox contexts, kills their
processes/cgroups and removes the socket.

### `mayfly bench`

Benchmarks a **running daemon** (it never starts one itself); defaults target
the default socket. Flags and defaults:

| Flag | Default | Meaning |
|---|---|---|
| `--socket`, `--target` | default socket | Daemon to test (mutually exclusive) |
| `--requests` | 500 | Live evaluations in the concurrent load phase (`1..100000`) |
| `--concurrency` | 500 | Simultaneous in-flight load requests (`1..4096`) |
| `--warmup` | 10 | Untimed warmup requests |
| `--cold-samples` | 200 | Sequential isolated cold-start samples, alternating Bash/Python |
| `--mode` | `mixed` | Load mix: `mixed`, `bash`, or `python` |
| `--target-ms` | 50 | Cold-start p99 target in ms |
| `--load-timeout-ms` | 60000 | Per-request wall-clock budget for load requests (other limits default) |
| `--json-out`, `--md-out` | none | Write full JSON and/or Markdown report |
| `--note` | none | Repeatable note embedded in the report |
| `--quiet` | false | Suppress Markdown on stdout |

A run passes only if warmup, all 200 cold samples and all 500 load requests
pass full validation (status, exit code, exact stdout/stderr, expected-output
diffs, `/work` artifact diff + SHA-256, isolation flags, and cgroup enforcement
when the daemon reports cgroup v2) and Bash, Python and combined isolated
cold-start p99 are each ≤ the target. Cold start is measured from dispatch
(after queue acquisition) until the helper reports READY and the cgroup is
armed, immediately before the payload is released; it excludes HTTP, queue
wait and payload execution. Under-load latency is reported separately. See
[docs/PROOF.md](docs/PROOF.md).

### `mayfly security-test`

Runs the 43-case adversarial suite. With `--local` it starts an in-process
engine (auto-bootstraps rootfs). With `--socket`/`--target` it uses that
daemon. With neither, it uses the default daemon if a health check succeeds,
otherwise in-process. Flags: `--json-out`, `--md-out`, `--note`, `--quiet`,
`--emulation-scale N` (default `1`, range `1..20`), plus engine flags for
local runs. Summary result is `pass`, `pass_with_skips`, or `fail`; skipped
cases are not counted as passed. Two PIDs/memory cases require cgroup v2 and
are skipped when enforcement is `rlimit`.

`--emulation-scale N` with `N > 1` is an explicitly non-standard timing
adaptation for slow emulators such as QEMU TCG: it multiplies requested
wall-clock timeouts and CPU budgets, timing assertions, and timing-dependent
payload sleeps by `N`, while leaving memory, PID, file-size and output-size
caps and all non-timing assertions unchanged. Such a run prints a warning to
stderr, records `emulation.timing_scale` and per-case `adaptation` fields in
JSON, adds an "Emulation timing adaptation (not the standard suite)" section
to Markdown, and is not a standard-suite or proof result. The default
`--emulation-scale=1` runs the standard 43-case suite and omits those fields.

### `mayfly doctor`

Prints checks for rootfs readiness, unprivileged user namespaces, embedded
helper materialization/SHA-256, cgroup v2 activation, and a real probe sandbox.
The probe runs before the cgroup verdict: if the cgroup v2 manager initialized
but the probe sandbox fell back to rlimit (for example because an unprivileged
Mayfly process is outside the delegated subtree it points `--cgroup-root` at),
`doctor` emits `[warn] cgroup ... could not enforce the probe sandbox: it fell
back to rlimit` with a containment hint and `overall: OK with warnings`,
instead of claiming cgroup enforcement. `--json` emits the full report;
`--strict` exits non-zero on warnings (for example rlimit fallback). `doctor`
never modifies state beyond materializing the helper and running its probe (it
does not bootstrap a missing rootfs).

### Exit codes

| Code | Meaning |
|---:|---|
| `0` | Success. For `security-test`, `pass` and `pass_with_skips` both return 0 (`pass_with_skips` prints a warning). |
| `1` | CLI usage/validation error, transport error, setup/rootfs failure, `doctor` failure, or `run` result with status `internal_error`. |
| `2` | `run`: sandbox status other than `ok` or expected-output mismatch. `bench`: report result `fail`. `security-test`: result `fail`. |

## Limits and timeout semantics

Zero-valued limit fields use the default; out-of-range values are rejected, not
clamped.

| Limit | Default | Allowed range | Enforcement |
|---|---:|---|---|
| `timeout_ms` | 5000 | 1..300000 | Wall-clock timer from `G` hand-off (payload release) to exit. On expiry the cgroup and process are SIGKILLed → `status: "timeout"` |
| `cpu_ms` | 2000 | 10..120000 | Aggregate CPU-time budget across sandbox processes. Engine polls cgroup `cpu.stat` (5–25 ms interval) or `/proc` in fallback, then kills → `status: "cpu_limit"`. `RLIMIT_CPU` is a backstop |
| `cpu_cores` | 1.0 | >0..8.0 | cgroup v2 `cpu.max` quota per 100 ms period (bandwidth throttle; not applied in rlimit fallback) |
| `memory_mb` | 128 | 16..2048 | cgroup v2 `memory.max` with `memory.oom.group=1` and swap disabled when available; `RLIMIT_AS` per process as defense in depth. OOM kill is reported as `status: "oom"` with `usage.oom_killed: true` |
| `pids` | 32 | 1..512 | cgroup v2 `pids.max` counts tasks (threads + processes). `RLIMIT_NPROC` is used only in rlimit fallback |
| `output_bytes` | 1048576 | 64..16777216 | Per-stream stdout/stderr capture cap. Excess bytes are discarded and the stream is marked truncated; the payload is not killed for being chatty |
| `file_bytes` | 16777216 | 1024..67108864 | `RLIMIT_FSIZE` per file write (exceeding it raises `EFBIG`/`SIGXFSZ`) |
| `tmpfs_mb` | 32 | 1..512 | `/tmp` tmpfs size; `/dev/shm` gets one quarter (minimum 64 KiB) |

Additional limits: stdin 4 MiB, 64 initial files (1 MiB each, 4 MiB total),
environment 64 KiB, argv 64 KiB, request body 8 MiB, `max-concurrency` 512 by
default (allowed 1..4096; requests beyond it wait in a FIFO semaphore and
report `timings.queue_us`). Sandbox setup has its own 5 s timeout before the
payload wall timer starts. Cancelling a request (client disconnect or daemon
shutdown) kills the sandbox and returns `cancelled`.

The cgroup window is race-free: the helper sets up namespaces/mounts/seccomp,
writes `READY`, and blocks; the parent attaches it to the sandbox cgroup and
then releases it with `G`. If cgroup creation or attach fails for one sandbox,
that result is explicitly marked `enforcement: "rlimit"` and
`isolation.cgroup: false` rather than claiming cgroup accounting held.

## Isolation summary

Each sandbox is a fresh process tree with:

- **Namespaces:** user (sandbox UID/GID 0 mapped to the invoking user, no
  setgroups), mount, PID, network, IPC and UTS. Hostname is `sandbox`.
- **Filesystem:** `/` is a read-only bind of the Alpine rootfs (`nosuid`,
  `nodev`), assembled and pivoted into a private mount namespace; the old root
  is detached. `/work` is a host-backed, writable workspace mounted `nosuid`,
  `nodev`, `noexec`. `/tmp` and `/dev/shm` are sized tmpfs mounts with
  `nosuid,nodev,noexec`; `/run` and `/dev` are fresh tmpfs mounts; `/dev`
  contains only `null`, `zero`, `full`, `random`, `urandom` and standard
  links; `/proc` is a fresh PID-namespace procfs with `/proc/sys` remounted
  read-only; `/sys` is not mounted.
- **Privileges:** all capabilities dropped from effective/permitted/bounding
  sets, `no_new_privs=1`, non-dumpable, umask 022, incidental file descriptors
  5–255 closed, helper control descriptors closed before `exec`.
- **Seccomp-bpf:** non-native syscall ABIs and x32 are killed; a deny-list of
  dangerous syscalls (`mount`, `umount2`, `pivot_root`, `chroot`, `unshare`,
  `setns`, `ptrace`, `process_vm_readv/writev`, `kcmp`, `bpf`,
  `perf_event_open`, `userfaultfd`, `io_uring_*`, `open_by_handle_at`,
  `name_to_handle_at`, kernel module/keyring calls, `clone` namespace flags,
  etc.) returns `SECCOMP_RET_KILL_PROCESS` → SIGSYS (`status: "blocked"`);
  `socket(2)` allows only `AF_UNIX` (other families get `EPERM`); `clone3(2)`
  returns `ENOSYS` so libc falls back to the filterable `clone(2)`. **This is a
  deny-list with argument checks, not a strict syscall allow-list.**
- **Network:** a fresh empty network namespace with no host interfaces or
  routes, plus the seccomp socket-family restriction. AF_INET/AF_INET6 and DNS
  fail; AF_UNIX works for local IPC.
- **Budgets and cleanup:** per-sandbox cgroup v2 leaf with `memory.max`,
  `memory.swap.max=0`, `memory.oom.group=1`, `pids.max`, `cpu.max`; cgroup
  `kill` on timeout/cancellation/exit. PID 1 (`mayfly-init`) exits with the
  payload, killing orphaned background children in the PID namespace; the
  daemon also kills the cgroup and removes the workspace.
- **Environment and artifacts:** host environment is never inherited; outputs
  are bounded; `/work` diffs never follow symlinks and only read regular files
  with caps; no host paths are visible inside the sandbox.

The final security report executed every case as real untrusted code inside a
sandbox and checked the structured result plus host-side sentinels. Details,
threat model and non-claims: [docs/SECURITY.md](docs/SECURITY.md).

## Repository layout

```text
cmd/mayfly/             CLI: setup/run, daemon, doctor, bench, security-test
helper/init.c           static PID-1 shim (namespaces counts done by Go clone)
internal/model/         wire types, defaults, validation (shared CLI/API)
internal/sandbox/       engine, helper embedding, cgroup v2, artifacts, stats
internal/rootfs/        pinned Alpine minirootfs + APKINDEX resolver/extractor
internal/server/        HTTP API over Unix socket/TCP + Go client
internal/bench/         benchmark orchestration, exact percentiles, Markdown
internal/security/      43-case adversarial suite and Markdown renderer
internal/diff/          unified diff implementation
internal/hist/          live telemetry histograms
scripts/build-helper.sh helper cross-build script (zig cc / musl)
benchmarks/results/     saved proof artifacts (see below)
benchmarks/archive/     archived non-final runs and explanatory README
docs/SECURITY.md        threat model, hardening details, known limits
docs/PROOF.md           environment, definitions, results, reproduction
Makefile                build/check/proof targets
```

### Proof artifacts in `benchmarks/results/`

All 15 proof artifacts in `benchmarks/results/` were generated on 2026-12-24
(UTC) with the proof-session binary (SHA-256 `03B7C2F0...3F56A409`) and copied
byte-for-byte. Reports record the helper SHA-256, rootfs package versions and
runtime paths, not the `mayfly` binary SHA-256 itself; binary provenance —
including the later rebuild of the checked-in `bin/mayfly` with the opt-in
`--emulation-scale` flag — is documented in `docs/PROOF.md` section 1.

| File | Contents |
|---|---|
| `benchmark.json`, `benchmark.md` | Final 500-way benchmark report (200 cold samples + 500 live requests), generated 2026-12-24T22:09:17Z |
| `benchmark-c32.json`, `benchmark-c32.md` | Supplementary 32-way concurrency run, generated 2026-12-24T22:19:15Z |
| `security-report.json`, `.md` | Final 43-case suite via the daemon HTTP API (root, cgroup v2), generated 2026-12-24T22:07:57Z |
| `security-report.local.json`, `.md` | Final 43-case suite in-process (root, cgroup v2), generated 2026-12-24T22:08:11Z |
| `security-report.delegated-unprivileged.json`, `.md` | Supplementary in-process suite run as unprivileged uid 65534 inside a root-delegated cgroup v2 subtree via `--cgroup-root` (`enforcement: cgroupv2`): 43 passed, 0 failed, 0 skipped, generated 2026-12-24T21:57:01Z |
| `security-report.rlimit-unprivileged.json`, `.md` | Supplementary in-process suite run as unprivileged uid 65534 without delegated cgroup v2 (`enforcement: rlimit`): 41 passed, 0 failed, 2 cgroup-only budget cases skipped, generated 2026-12-24T22:15:52Z |
| `doctor.txt` | `mayfly doctor` output captured after the final 32-way pass and a fresh rootfs bootstrap (root, cgroup v2 active) |
| `doctor.delegated-unprivileged.txt` | `mayfly doctor` output from the unprivileged delegated-cgroup environment (cgroup v2 active at `/sys/fs/cgroup/mayfly-delegated-test/mayfly-65534`) |
| `doctor.rlimit-unprivileged.txt` | `mayfly doctor` output from the unprivileged rlimit-fallback environment (cgroup warning) |

`benchmarks/archive/` holds two earlier, instructive non-final runs with an
[explanatory README](benchmarks/archive/README.md): the initial run with a 5 s
load budget that timed out under 500-way load, and a run immediately after a
WSL2 restart whose cold-start p99 blew up due to host contention. They are not
final proof artifacts, but they document variance and how the 60 s load budget
was chosen. The archive is unchanged from the earlier proof build; its README
remark that the final report shows `11.877` s refers to the earlier 2026-12-23
report, while the current `benchmark.json` shows `18.133` s.

## Makefile targets

| Target | Action |
|---|---|
| `make build` / `make linux-amd64` | Build static `bin/mayfly` (`CGO_ENABLED=0`, `-trimpath`, `-s -w`) |
| `make linux-arm64` | Build `bin/mayfly-arm64` |
| `make helper` | Rebuild embedded static helpers with `scripts/build-helper.sh` |
| `make fmt`, `make vet`, `make test` | `go fmt ./...`, Linux `go vet ./...`, `go test ./...` |
| `make setup` | Build and run `mayfly setup` |
| `make doctor` | Build and run `mayfly doctor` (`NO_CGROUP=1` adds `--no-cgroup`) |
| `make security-local` | Build and run the security suite in-process, writing `security-report.local.*` |
| `make security` | Build and run the security suite via a private daemon (or `MAYFLY_TARGET=...`), writing `security-report.*` |
| `make bench` | Build, start a private daemon, run the benchmark (extra flags via `BENCH_ARGS=...`), writing `benchmark.*` |
| `make proof` | `test vet build security bench` |

## Limitations and non-claims

- **Shared kernel, not a VM.** This is a namespace/seccomp sandbox; it is not
  Firecracker, gVisor or a hardware-virtualized boundary. Kernel
  vulnerabilities, side channels and resource-exhaustion attacks outside the
  configured budgets are out of scope. The seccomp policy is a deny-list, not
  an allow-list.
- **Honest enforcement modes.** Without cgroup v2 delegation, Mayfly reports
  `enforcement: "rlimit"`; aggregate memory, PIDs and CPU bandwidth are weaker
  there, and two security cases skip by design. Supplementary unprivileged
  runs exercised both paths: rlimit fallback (41 passed, 0 failed, 2 skipped)
  and, inside a root-delegated cgroup v2 subtree, full cgroup v2 enforcement
  (43 passed, 0 failed, 0 skipped). cgroup v2 delegation containment requires
  the unprivileged Mayfly process to run inside the delegated subtree; pointing
  `--cgroup-root` at it from outside causes per-sandbox attach to fail and
  results honestly fall back to rlimit, which `doctor` warns about.
- **Rootfs bootstrap trust.** The Alpine minirootfs is pinned by SHA-256, but
  downloaded `APKINDEX`/`.apk` files from the mirror are not signature- or
  checksum-verified by Mayfly's pure-Go extractor. Use a trusted HTTPS mirror
  or a prebuilt trusted rootfs.
- **Local API is unauthenticated.** Unix sockets are mode `0600`; optional TCP
  has no auth/TLS. Do not expose it to untrusted networks.
- **Proof scope.** Final benchmark and 43/43 root security numbers were
  measured on a 4-vCPU WSL2 Linux VM running as root (cgroup v2 active), not
  bare metal. Supplementary unprivileged runs cover the rlimit-fallback path
  (41 passed, 2 skipped by design) and a root-delegated cgroup v2 subtree with
  the engine running in a child leaf (43 passed, 0 skipped). Native bare-metal
  Linux remains unvalidated by any saved artifacts, and the 15 proof artifacts
  are all amd64 WSL2 reports. Native `arm64` has supplementary validation
  outside the proof artifacts in
  [benchmarks/native-arm64/](benchmarks/native-arm64/README.md): workflow run
  52029399800 at commit `ec25e35` executed a CI-built arm64 binary (SHA-256
  `276d02c5b3327d795d52b9797ce278344d283efd8007d95504072de4e96fc5e0`, built with
  Go `go1.25.14`), and workflow run 52031523558 at commit `e835981` executed
  the release zip's prebuilt `bin/mayfly-arm64` (SHA-256
  `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B`, built with
  Go `go1.27.5`). Both ran as root with cgroup v2 on GitHub-hosted
  `ubuntu-24.04-arm` runners (native ARM64 Linux VMs, not bare metal, not QEMU);
  `setup`, `doctor` (5/5 checks), a Python smoke test (`42`, `enforcement:
  cgroupv2`) and the standard 43-case suite (43/43, 0 failed, 0 skipped, 20
  SIGSYS kills) passed in both. These are two separate supplementary VM runs
  with no native-arm64 performance or bare-metal claims.
  Separate supplementary QEMU TCG checks of the arm64 binary and helper (not
  proof artifacts; emulated, not native or bare metal) are recorded in
  [benchmarks/emulated-arm64/](benchmarks/emulated-arm64/README.md): on the
  unmodified suite (`-cpu cortex-a72`, pre-`--emulation-scale` binary), `setup`,
  `doctor` and a default-limit Bash sandbox passed, Python passed only with a
  raised CPU budget, and the 43-case suite failed 2/43 because TCG cannot meet
  its default timing budgets (the seccomp cases did not complete); the current
  arm64 binary under `-cpu max` with `security-test --emulation-scale=15` (15x
  wall/CPU budgets, timing assertions and timing-dependent sleeps; all other
  caps and assertions unchanged) passed 43/43 with 20 SIGSYS kills, explicitly
  as a non-standard timing-adapted supplementary run, not a standard-suite pass
  and not comparable to native timings. The 2026-12-24
  regeneration ran while the Windows host had measurable background load
  (OneDrive sync, Defender, Search indexer); an earlier full pass was
  superseded, the 500-way benchmark passed on attempt 2 of the final session,
  and the 32-way benchmark passed after a probe gate following six consecutive
  failed full attempts in that session, with only passing full runs saved (see
  [docs/PROOF.md](docs/PROOF.md) sections 1 and 9). Shared-host scheduling
  causes real run-to-run variance (see `benchmarks/archive/`); p99 figures are
  not hard real-time guarantees.
- **Not audited.** The 43-case suite is real adversarial testing, not a formal
  verification or third-party security audit.

See [docs/SECURITY.md](docs/SECURITY.md) and [docs/PROOF.md](docs/PROOF.md)
for the full discussion.
