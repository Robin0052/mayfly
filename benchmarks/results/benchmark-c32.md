# Mayfly benchmark report

**Result: PASS** — cold-start target: p99 ≤ 50 ms

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-24T22:19:15Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `unix:///mnt/host/wsl/mayfly-final-c32.sock` |
| Command | `/mnt/host/wsl/mayfly-bin bench --socket /mnt/host/wsl/mayfly-final-c32.sock --quiet --json-out /mnt/host/wsl/final-c32.json --md-out /mnt/host/wsl/final-c32.md --requests 500 --concurrency 32 --cold-samples 200 --note "Supplementary run: 500 live evaluations at 32-way offered concurrency (sustainable on this 4-vCPU host) with a 60 s per-request wall-clock budget."` |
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
| Bash cold start (payload ready; 100/100 ok) | 100 | 20.47 | 19.41 | 33.66 | 37.94 | 55.87 | PASS |
| Python cold start (payload ready; 100/100 ok) | 100 | 5.29 | 4.71 | 6.53 | 17.16 | 20.07 | PASS |
| **Combined cold start** | 200 | 12.88 | 8.47 | 29.99 | 37.63 | 55.87 | PASS |
| Combined server total (dispatch → cleanup) | 200 | 38.24 | 44.39 | 58.36 | 91.06 | 100.97 | — |
| Combined client RTT (full HTTP round trip) | 200 | 39.15 | 45.24 | 59.25 | 91.94 | 101.91 | — |

All samples in milliseconds. Cold-start target met: **true** (with 200/200 successful samples).

### Cold-start histogram (ms)

Exact bucket counts over the same raw samples; bucket `[lo, hi)` includes `lo` and excludes `hi`.

| Bucket (ms) | Bash | Python | Combined |
|---|---:|---:|---:|
| [0, 1) | 0 | 0 | 0 |
| [1, 2) | 0 | 0 | 0 |
| [2, 3) | 0 | 0 | 0 |
| [3, 4) | 0 | 3 | 3 |
| [4, 5) | 2 | 59 | 61 |
| [5, 7.5) | 0 | 35 | 35 |
| [7.5, 10) | 0 | 1 | 1 |
| [10, 12.5) | 1 | 0 | 1 |
| [12.5, 15) | 22 | 0 | 22 |
| [15, 17.5) | 15 | 1 | 16 |
| [17.5, 20) | 13 | 0 | 13 |
| [20, 22.5) | 16 | 1 | 17 |
| [22.5, 25) | 11 | 0 | 11 |
| [25, 27.5) | 8 | 0 | 8 |
| [27.5, 30) | 2 | 0 | 2 |
| [30, 32.5) | 2 | 0 | 2 |
| [32.5, 35) | 3 | 0 | 3 |
| [35, 37.5) | 2 | 0 | 2 |
| [37.5, 40) | 2 | 0 | 2 |
| [40, 45) | 0 | 0 | 0 |
| [45, 50) | 0 | 0 | 0 |
| [50, 60) | 1 | 0 | 1 |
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
| Concurrency | 32 requested, 32 workers |
| Per-request load budget | wall-clock timeout 60000 ms (other limits are engine defaults) |
| Validation | 500/500 passed (status, exit code, stdout, stderr, stdout/stderr unified diffs, `/work` artifact diff, isolation metadata) |
| Wall time | 21.667 s |
| Throughput | 23.1 successful evaluations / s |

Every load request read a seeded `/work/data.txt`, printed a language-tagged line to stdout and a warning line to stderr (both checked against expected-output unified diffs) and wrote `/work/result.txt` (checked as an added artifact with SHA-256 and unified diff). All 500 requests were released simultaneously through a barrier.

### Latency under load (ms)

| Series | n | mean | p50 | p90 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Queue wait (server admission, semaphore) | 500 | 1.97 | 0.04 | 0.13 | 0.20 | 54.17 | 404.20 |
| Cold start (dispatch → payload ready, server) | 500 | 416.02 | 315.13 | 850.42 | 1109.94 | 1562.77 | 2680.32 |
| Exec hand-off (G → EXEC marker, server) | 500 | 80.64 | 50.08 | 180.10 | 229.98 | 410.08 | 1502.35 |
| Payload lifetime (dispatch → exit, server) | 500 | 714.05 | 569.00 | 1483.95 | 1710.54 | 2266.90 | 3156.05 |
| Server total (queue + run + cleanup) | 500 | 1249.77 | 1078.23 | 2272.14 | 2545.07 | 3572.31 | 4656.49 |
| Client RTT (HTTP + queue + run + cleanup) | 500 | 1374.87 | 1158.95 | 2438.77 | 2877.79 | 3834.26 | 4724.28 |

Server total and client RTT include queue wait; cold start does not.

## Warmup

10 untimed warmup requests before measurement: 10 succeeded, 0 failed.

## Notes and honest caveats

- ColdStartUS is measured inside the running daemon: from dispatch after queue acquisition until the helper reports READY and the cgroup is armed, immediately before the payload is released. It excludes HTTP transport, queue wait and payload execution.
- The load phase sent 500 live code evaluations with 32-way offered concurrency; each request was given an explicit wall-clock budget of 60000 ms (recorded as config.load_timeout_ms), and every result was validated for status, exit code, exact stdout/stderr, matching expected-output diffs, the /work artifact diff and isolation metadata.
- Concurrent load numbers are server-side timings plus client-observed round trips; queue wait and HTTP/scheduling overhead are included in client RTT and server total, and excluded from cold start.
- Percentiles are exact nearest-rank values over the raw samples in this report; histograms are exact bucket counts over the same samples.
- The reported host is a WSL2 Linux VM sharing the Windows kernel; it is not bare-metal Linux. The cgroup/enforcement mode actually in use is recorded under environment.enforcement.
- Supplementary run: 500 live evaluations at 32-way offered concurrency (sustainable on this 4-vCPU host) with a 60 s per-request wall-clock budget.
