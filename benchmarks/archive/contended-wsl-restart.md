# Mayfly benchmark report

**Result: FAIL** — cold-start target: p99 ≤ 50 ms

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-23T10:01:18Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `unix:///mnt/host/wsl/mayfly-bench2.sock` |
| Command | `/mnt/host/wsl/mayfly-bin bench --socket /mnt/host/wsl/mayfly-bench2.sock --quiet --json-out /mnt/host/wsl/bench2.json --md-out /mnt/host/wsl/bench2.md --note "Dev harness run"` |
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
| Bash cold start (payload ready; 100/100 ok) | 100 | 104.15 | 30.87 | 296.74 | 2030.36 | 2183.05 | FAIL |
| Python cold start (payload ready; 100/100 ok) | 100 | 65.15 | 15.79 | 344.45 | 910.16 | 951.04 | FAIL |
| **Combined cold start** | 200 | 84.65 | 26.15 | 342.95 | 951.04 | 2183.05 | FAIL |
| Combined server total (dispatch → cleanup) | 200 | 195.56 | 151.44 | 691.99 | 2035.54 | 2586.41 | — |
| Combined client RTT (full HTTP round trip) | 200 | 196.77 | 152.68 | 692.82 | 2036.34 | 2587.20 | — |

All samples in milliseconds. Cold-start target met: **false** (with 200/200 successful samples).

### Cold-start histogram (ms)

Exact bucket counts over the same raw samples; bucket `[lo, hi)` includes `lo` and excludes `hi`.

| Bucket (ms) | Bash | Python | Combined |
|---|---:|---:|---:|
| [0, 1) | 0 | 0 | 0 |
| [1, 2) | 0 | 0 | 0 |
| [2, 3) | 0 | 0 | 0 |
| [3, 4) | 0 | 0 | 0 |
| [4, 5) | 0 | 0 | 0 |
| [5, 7.5) | 0 | 38 | 38 |
| [7.5, 10) | 0 | 3 | 3 |
| [10, 12.5) | 0 | 1 | 1 |
| [12.5, 15) | 0 | 6 | 6 |
| [15, 17.5) | 3 | 12 | 15 |
| [17.5, 20) | 3 | 6 | 9 |
| [20, 22.5) | 10 | 5 | 15 |
| [22.5, 25) | 8 | 2 | 10 |
| [25, 27.5) | 14 | 0 | 14 |
| [27.5, 30) | 9 | 3 | 12 |
| [30, 32.5) | 6 | 3 | 9 |
| [32.5, 35) | 9 | 4 | 13 |
| [35, 37.5) | 5 | 0 | 5 |
| [37.5, 40) | 5 | 1 | 6 |
| [40, 45) | 4 | 1 | 5 |
| [45, 50) | 1 | 3 | 4 |
| [50, 60) | 7 | 1 | 8 |
| [60, 75) | 1 | 0 | 1 |
| [75, 100) | 1 | 0 | 1 |
| [100, 150) | 3 | 2 | 5 |
| [150, 200) | 3 | 0 | 3 |
| [200, 300) | 3 | 2 | 5 |
| [300, 500) | 1 | 3 | 4 |
| [500, 1000) | 2 | 4 | 6 |
| >= 1000 | 2 | 0 | 2 |

## Live concurrent load

| Metric | Value |
|---|---|
| Requests | 500 (250 Bash, 250 Python, mode `mixed`) |
| Concurrency | 500 requested, 500 workers |
| Per-request load budget | wall-clock timeout 60000 ms (other limits are engine defaults) |
| Validation | 500/500 passed (status, exit code, stdout, stderr, stdout/stderr unified diffs, `/work` artifact diff, isolation metadata) |
| Wall time | 35.467 s |
| Throughput | 14.1 successful evaluations / s |

Every load request read a seeded `/work/data.txt`, printed a language-tagged line to stdout and a warning line to stderr (both checked against expected-output unified diffs) and wrote `/work/result.txt` (checked as an added artifact with SHA-256 and unified diff). All 500 requests were released simultaneously through a barrier.

### Latency under load (ms)

| Series | n | mean | p50 | p90 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|---:|---:|
| Queue wait (server admission, semaphore) | 500 | 32.94 | 0.03 | 0.12 | 0.16 | 308.44 | 7026.03 |
| Cold start (dispatch → payload ready, server) | 500 | 3738.90 | 1640.20 | 11704.22 | 13490.14 | 15784.00 | 19585.58 |
| Exec hand-off (G → EXEC marker, server) | 500 | 432.46 | 123.17 | 626.34 | 1133.64 | 5980.34 | 12824.69 |
| Payload lifetime (dispatch → exit, server) | 500 | 4970.61 | 3317.57 | 12075.18 | 13381.48 | 20232.22 | 24408.44 |
| Server total (queue + run + cleanup) | 500 | 9646.77 | 7938.70 | 19406.81 | 22971.08 | 28063.73 | 30475.65 |
| Client RTT (HTTP + queue + run + cleanup) | 500 | 23417.44 | 22189.86 | 33954.52 | 34422.98 | 34898.74 | 35306.72 |

Server total and client RTT include queue wait; cold start does not.

## Warmup

10 untimed warmup requests before measurement: 10 succeeded, 0 failed.

## Failures

- cold-start target not met: p99 bash=2030.364ms python=910.158ms combined=951.039ms target=50.000ms (succeeded 200/200)

## Notes and honest caveats

- ColdStartUS is measured inside the running daemon: from dispatch after queue acquisition until the helper reports READY and the cgroup is armed, immediately before the payload is released. It excludes HTTP transport, queue wait and payload execution.
- The load phase sent 500 live code evaluations with 500-way offered concurrency; each request was given an explicit wall-clock budget of 60000 ms (recorded as config.load_timeout_ms), and every result was validated for status, exit code, exact stdout/stderr, matching expected-output diffs, the /work artifact diff and isolation metadata.
- Concurrent load numbers are server-side timings plus client-observed round trips; queue wait and HTTP/scheduling overhead are included in client RTT and server total, and excluded from cold start.
- Percentiles are exact nearest-rank values over the raw samples in this report; histograms are exact bucket counts over the same samples.
- The reported host is a WSL2 Linux VM sharing the Windows kernel; it is not bare-metal Linux. The cgroup/enforcement mode actually in use is recorded under environment.enforcement.
- Dev harness run
