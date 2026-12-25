# Mayfly benchmark report

**Result: FAIL** — cold-start target: p99 ≤ 50 ms

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-23T09:54:56Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `unix:///mnt/host/wsl/mayfly-bench1.sock` |
| Command | `/mnt/host/wsl/mayfly-bin bench --socket /mnt/host/wsl/mayfly-bench1.sock --quiet --json-out /mnt/host/wsl/bench1.json --md-out /mnt/host/wsl/bench1.md --note "Dev harness run"` |
| Report schema | `mayfly.bench.v1` |

## Environment

| Item | Value |
|---|---|
| Host | DESKTOP-E7OTNU3 (linux/amd64) |
| OS | Docker Desktop |
| Kernel | `6.18.58.1-microsoft-standard-WSL2` |
| Virtualization | WSL2 (shared-kernel Linux VM on Windows) |
| CPU | Intel(R) Core(TM) i5-5200U CPU @ 2.20GHz (4 logical CPUs) |
| Memory | 3.78 GiB |
| Daemon | Mayfly 0.1.0, engine `mayfly-ns-seccomp`, max concurrency 512 |
| Enforcement | `cgroupv2` (root `/sys/fs/cgroup/mayfly`) |
| Rootfs | `/mnt/host/wsl/mayfly/rootfs` (Alpine 3.25.1, python3 3.14.11-r0, bash 5.3.9-r2) |
| Helper SHA-256 | `3a44b0c00fd0a984002843af71209fc3e59f0ee7775eef6ddb7b2c06fa4686a4` |
| Benchmark toolchain | Go go1.27.5 |

## Cold start (isolated, sequential)

`ColdStartUS` is measured inside the daemon from dispatch (after queue acquisition) until the helper has finished namespace, mount and seccomp setup, the cgroup is armed, and the parent is about to release the payload (`G`). It excludes HTTP transport, queue wait and payload execution. Each sample was checked for `status=ok`, exit code 0, exact stdout, matching expected-stdout diff and complete isolation metadata.

| Series | n | mean | p50 | p95 | p99 | max | p99 ≤ 50 ms |
|---|---:|---:|---:|---:|---:|---:|---|
| Bash cold start (payload ready; 100/100 ok) | 100 | 23.16 | 20.96 | 36.23 | 40.95 | 54.59 | PASS |
| Python cold start (payload ready; 100/100 ok) | 100 | 12.01 | 7.37 | 35.63 | 45.87 | 50.93 | PASS |
| **Combined cold start** | 200 | 17.58 | 17.59 | 36.05 | 45.87 | 54.59 | PASS |
| Combined server total (dispatch → cleanup) | 200 | 59.29 | 47.60 | 123.15 | 169.09 | 199.53 | — |
| Combined client RTT (full HTTP round trip) | 200 | 60.60 | 48.32 | 125.91 | 169.77 | 200.30 | — |

All samples in milliseconds. Cold-start target met: **true** (with 200/200 successful samples).

### Cold-start histogram (ms)

Exact bucket counts over the same raw samples; bucket `[lo, hi)` includes `lo` and excludes `hi`.

| Bucket (ms) | Bash | Python | Combined |
|---|---:|---:|---:|
| [0, 1) | 0 | 0 | 0 |
| [1, 2) | 0 | 0 | 0 |
| [2, 3) | 0 | 0 | 0 |
| [3, 4) | 0 | 1 | 1 |
| [4, 5) | 0 | 11 | 11 |
| [5, 7.5) | 0 | 39 | 39 |
| [7.5, 10) | 0 | 16 | 16 |
| [10, 12.5) | 1 | 8 | 9 |
| [12.5, 15) | 6 | 2 | 8 |
| [15, 17.5) | 12 | 3 | 15 |
| [17.5, 20) | 23 | 3 | 26 |
| [20, 22.5) | 16 | 2 | 18 |
| [22.5, 25) | 10 | 1 | 11 |
| [25, 27.5) | 9 | 2 | 11 |
| [27.5, 30) | 8 | 2 | 10 |
| [30, 32.5) | 3 | 3 | 6 |
| [32.5, 35) | 4 | 1 | 5 |
| [35, 37.5) | 4 | 2 | 6 |
| [37.5, 40) | 1 | 2 | 3 |
| [40, 45) | 2 | 0 | 2 |
| [45, 50) | 0 | 1 | 1 |
| [50, 60) | 1 | 1 | 2 |
| [60, 75) | 0 | 0 | 0 |
| [75, 100) | 0 | 0 | 0 |
| [100, 150) | 0 | 0 | 0 |
| [150, 200) | 0 | 0 | 0 |
| [200, 300) | 0 | 0 | 0 |
| [300, 500) | 0 | 0 | 0 |
| [500, 1000) | 0 | 0 | 0 |
| >= 1000 | 0 | 0 | 0 |

## Live concurrent load

| Metric | Value |
|---|---|
| Requests | 500 (250 Bash, 250 Python, mode `mixed`) |
| Concurrency | 500 requested, 500 workers |
| Validation | 324/500 passed (status, exit code, stdout, stderr, stdout/stderr unified diffs, `/work` artifact diff, isolation metadata) |
| Wall time | 32348.756 s |
| Throughput | 10.0 successful evaluations / s |

Every load request read a seeded `/work/data.txt`, printed a language-tagged line to stdout and a warning line to stderr (both checked against expected-output unified diffs) and wrote `/work/result.txt` (checked as an added artifact with SHA-256 and unified diff). All 500 requests were released simultaneously through a barrier.

### Latency under load (ms)

| Series | n | mean | p50 | p90 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Queue wait (server) | 500 | 3.22 | 0.03 | 0.11 | 0.16 | 139.72 | 483.17 |
| Cold start (dispatch → payload ready, server) | 500 | 7727.45 | 3724.52 | 20363.55 | 22977.24 | 28571.24 | 30598.33 |
| Exec hand-off (G → EXEC marker, server) | 500 | 895.11 | 148.86 | 1601.74 | 6582.21 | 10880.82 | 14849.97 |
| Payload lifetime (dispatch → exit, server) | 500 | 6105.94 | 6034.70 | 12675.05 | 15409.99 | 19846.76 | 23555.12 |
| Server total (queue + run + cleanup) | 500 | 15417.17 | 13205.27 | 30009.74 | 30940.00 | 31808.47 | 32300.91 |
| Client RTT (HTTP + queue + run + cleanup) | 500 | 24382.20 | 26964.38 | 31918.10 | 32047.06 | 32257.40 | 32336.56 |

Server total and client RTT include queue wait; cold start does not.

### Load failures (first 8 of 176)

- request 1 (python, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 2 (bash, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 5 (python, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 7 (python, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 8 (bash, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 18 (bash, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 21 (python, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"
- request 30 (bash, status `timeout`): status=timeout error="wall-clock timeout after 5000 ms"

## Warmup

10 untimed warmup requests before measurement: 10 succeeded, 0 failed.

## Failures

- load request 1 (python, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 2 (bash, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 5 (python, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 7 (python, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 8 (bash, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 18 (bash, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 21 (python, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load request 30 (bash, timeout): status=timeout error="wall-clock timeout after 5000 ms"
- load phase: 176 of 500 requests failed validation

## Notes and honest caveats

- ColdStartUS is measured inside the running daemon: from dispatch after queue acquisition until the helper reports READY and the cgroup is armed, immediately before the payload is released. It excludes HTTP transport, queue wait and payload execution.
- Concurrent load numbers are server-side timings plus client-observed round trips for 500 live code evaluations; queue wait and HTTP/scheduling overhead are included in client RTT and server total, and excluded from cold start.
- Percentiles are exact nearest-rank values over the raw samples in this report; histograms are exact bucket counts over the same samples.
- The reported host is a WSL2 Linux VM sharing the Windows kernel; it is not bare-metal Linux. The cgroup/enforcement mode actually in use is recorded under environment.enforcement.
- Dev harness run
