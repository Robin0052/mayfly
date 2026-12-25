# Mayfly benchmark report

**Result: PASS** — cold-start target: p99 ≤ 50 ms

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-24T22:09:17Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `unix:///mnt/host/wsl/mayfly-final.sock` |
| Command | `/mnt/host/wsl/mayfly-bin bench --socket /mnt/host/wsl/mayfly-final.sock --quiet --json-out /mnt/host/wsl/final.json --md-out /mnt/host/wsl/final.md --note "Final proof run: private daemon on a Unix socket; 500 live evaluations at 500-way offered concurrency with a 60 s per-request wall-clock budget."` |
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
| Bash cold start (payload ready; 100/100 ok) | 100 | 21.58 | 20.57 | 32.35 | 37.63 | 41.91 | PASS |
| Python cold start (payload ready; 100/100 ok) | 100 | 6.79 | 6.02 | 10.12 | 22.65 | 31.75 | PASS |
| **Combined cold start** | 200 | 14.18 | 14.05 | 28.57 | 35.07 | 41.91 | PASS |
| Combined server total (dispatch → cleanup) | 200 | 50.40 | 46.66 | 89.37 | 95.50 | 98.83 | — |
| Combined client RTT (full HTTP round trip) | 200 | 51.48 | 49.98 | 90.41 | 97.80 | 99.74 | — |

All samples in milliseconds. Cold-start target met: **true** (with 200/200 successful samples).

### Cold-start histogram (ms)

Exact bucket counts over the same raw samples; bucket `[lo, hi)` includes `lo` and excludes `hi`.

| Bucket (ms) | Bash | Python | Combined |
|---|---:|---:|---:|
| [0, 1) | 0 | 0 | 0 |
| [1, 2) | 0 | 0 | 0 |
| [2, 3) | 0 | 0 | 0 |
| [3, 4) | 0 | 0 | 0 |
| [4, 5) | 0 | 6 | 6 |
| [5, 7.5) | 0 | 82 | 82 |
| [7.5, 10) | 0 | 6 | 6 |
| [10, 12.5) | 0 | 2 | 2 |
| [12.5, 15) | 11 | 0 | 11 |
| [15, 17.5) | 17 | 1 | 18 |
| [17.5, 20) | 18 | 1 | 19 |
| [20, 22.5) | 15 | 0 | 15 |
| [22.5, 25) | 15 | 1 | 16 |
| [25, 27.5) | 12 | 0 | 12 |
| [27.5, 30) | 4 | 0 | 4 |
| [30, 32.5) | 4 | 1 | 5 |
| [32.5, 35) | 1 | 0 | 1 |
| [35, 37.5) | 1 | 0 | 1 |
| [37.5, 40) | 1 | 0 | 1 |
| [40, 45) | 1 | 0 | 1 |
| [45, 50) | 0 | 0 | 0 |
| [50, 60) | 0 | 0 | 0 |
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
| Per-request load budget | wall-clock timeout 60000 ms (other limits are engine defaults) |
| Validation | 500/500 passed (status, exit code, stdout, stderr, stdout/stderr unified diffs, `/work` artifact diff, isolation metadata) |
| Wall time | 18.133 s |
| Throughput | 27.6 successful evaluations / s |

Every load request read a seeded `/work/data.txt`, printed a language-tagged line to stdout and a warning line to stderr (both checked against expected-output unified diffs) and wrote `/work/result.txt` (checked as an added artifact with SHA-256 and unified diff). All 500 requests were released simultaneously through a barrier.

### Latency under load (ms)

| Series | n | mean | p50 | p90 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Queue wait (server admission, semaphore) | 500 | 20.13 | 0.03 | 0.14 | 0.22 | 3.77 | 4588.62 |
| Cold start (dispatch → payload ready, server) | 500 | 3785.01 | 2060.28 | 9143.19 | 10834.99 | 15881.57 | 16064.84 |
| Exec hand-off (G → EXEC marker, server) | 500 | 340.04 | 85.16 | 505.74 | 705.59 | 5975.42 | 8028.30 |
| Payload lifetime (dispatch → exit, server) | 500 | 2976.65 | 2072.74 | 6599.43 | 7817.44 | 8903.89 | 12271.86 |
| Server total (queue + run + cleanup) | 500 | 7637.03 | 7119.84 | 14939.26 | 15783.02 | 16787.87 | 17293.89 |
| Client RTT (HTTP + queue + run + cleanup) | 500 | 11744.35 | 12378.30 | 16959.27 | 17172.79 | 17963.64 | 18116.70 |

Server total and client RTT include queue wait; cold start does not.

## Warmup

10 untimed warmup requests before measurement: 10 succeeded, 0 failed.

## Notes and honest caveats

- ColdStartUS is measured inside the running daemon: from dispatch after queue acquisition until the helper reports READY and the cgroup is armed, immediately before the payload is released. It excludes HTTP transport, queue wait and payload execution.
- The load phase sent 500 live code evaluations with 500-way offered concurrency; each request was given an explicit wall-clock budget of 60000 ms (recorded as config.load_timeout_ms), and every result was validated for status, exit code, exact stdout/stderr, matching expected-output diffs, the /work artifact diff and isolation metadata.
- Concurrent load numbers are server-side timings plus client-observed round trips; queue wait and HTTP/scheduling overhead are included in client RTT and server total, and excluded from cold start.
- Percentiles are exact nearest-rank values over the raw samples in this report; histograms are exact bucket counts over the same samples.
- The reported host is a WSL2 Linux VM sharing the Windows kernel; it is not bare-metal Linux. The cgroup/enforcement mode actually in use is recorded under environment.enforcement.
- Final proof run: private daemon on a Unix socket; 500 live evaluations at 500-way offered concurrency with a 60 s per-request wall-clock budget.
