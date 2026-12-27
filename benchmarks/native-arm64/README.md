# Supplementary native-arm64 validation (not proof artifacts)

This directory records one **supplementary validation of the `arm64` build
executed natively on a GitHub-hosted ARM64 Linux VM**, run by the
[`native-arm64-supplementary` workflow](../../.github/workflows/native-arm64-supplementary.yml).
It is a native `aarch64` run (not QEMU emulation), but it is **not** one of
the 15 frozen proof artifacts in [`benchmarks/results/`](../results/), **not**
bare-metal validation, and **not** a performance benchmark. All 15 proof
artifacts remain the amd64 WSL2 + cgroup v2 reports described in
[`docs/PROOF.md`](../../docs/PROOF.md); nothing in `benchmarks/results/` or
`benchmarks/archive/` was changed for this run.

- **Workflow run:** [52029399800](https://github.com/Robin0052/mayfly/actions/runs/52029399800)
- **Commit / tree:** `ec25e35262a1fb77d25700659ab40065f340de6e`
- **Files here:** verbatim copies of the uploaded workflow artifact
  (`native-arm64-supplementary`), with no hand edits. `doctor.stderr` (0 bytes)
  and `security.log` (byte-identical to `security-report.md`) were omitted only
  to avoid duplicating files.

## Environment

| Item | Value |
|---|---|
| Runner | GitHub-hosted `ubuntu-24.04-arm` (`GitHub Actions 1000000034`), native ARM64 Linux VM |
| Hostname / uname | `runnervm0bzw9`; Linux `7.0.0-1020-azure` `aarch64` (Ubuntu `#21~24.04.2-Ubuntu SMP PREEMPT Tue Nov 10 01:19:17 UTC 2026`) |
| OS | Ubuntu 24.04.5 LTS (Noble Numbat) |
| CPU | ARM `Neoverse-N2`, 4 logical CPUs (1 socket, 4 cores, 1 thread/core) |
| cgroup | cgroup v2 mounted read-write (`cgroup2fs`, `nsdelegate,memory_recursiveprot`); Mayfly managed root `/sys/fs/cgroup/mayfly` (reported by `doctor`) |
| Toolchain | Go `go1.25.14 linux/arm64` (`actions/setup-go@v5` from `go.mod`) |
| Execution user | `root` via `sudo`, with `MAYFLY_HOME=/tmp/mayfly-home` |
| Rootfs | Alpine 3.25.1 `aarch64`; 14 packages (11.6 MB compressed); `python3 3.14.11-r0`, `bash 5.3.9-r2`; minirootfs SHA-256 `ec3045bc27d4fdb0a6f4405f7f8a71058477832225c03f853f062e949d442964` |
| Enforcement | `cgroupv2` (engine root `/sys/fs/cgroup/mayfly`) |

The workflow builds its own binary in the job:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" \
  -o bin/mayfly-arm64 ./cmd/mayfly
```

| Item | Value |
|---|---|
| Native-run binary | `bin/mayfly-arm64`, ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; SHA-256 `276d02c5b3327d795d52b9797ce278344d283efd8007d95504072de4e96fc5e0` |
| Embedded helper | `mayfly-init` (arm64), SHA-256 `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` |
| Version output | `mayfly 0.1.0 (engine mayfly-ns-seccomp, linux/arm64)` |

The native-run binary was built by CI with Go `go1.25.14`; it is **not** the
cross-compiled `bin/mayfly-arm64` shipped in the release zip (7,536,800 bytes,
SHA-256 `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B`,
built with Go `go1.27.5` and validated only under QEMU TCG). Binary provenance
for this run is `binary.sha256`, `environment.txt`, `version.txt` and the
workflow run above.

## Results

| Step | Result | Evidence |
|---|---|---|
| `setup` | **OK** | `setup.log`: Alpine 3.25.1 `aarch64` + 14 packages downloaded, unpacked and ready at `/tmp/mayfly-home/rootfs` |
| `doctor` | **OK** | `doctor.txt` / `doctor.json`: 5/5 checks `[ok  ]` (rootfs, user namespaces `max_user_namespaces=58304`, embedded arm64 helper, cgroup v2 enforcement active, probe sandbox with `enforcement=cgroupv2` and `cgroup=true`; probe cold_start 8.23 ms in `doctor.txt`, 8.55 ms in the separate `doctor.json` invocation); `overall: OK` |
| Python smoke (`run --local --lang python -e 'print(6 * 7)'`) | **OK** | `run-python.json`: `status=ok`, `exit_code=0`, `stdout="42\n"`, `stderr=""`, `cold_start_us=11292`, `total_us=29271`, `enforcement=cgroupv2`; `user_ns`, `mount_ns`, `pid_ns`, `net_ns`, `ipc_ns`, `uts_ns`, `seccomp`, `no_new_privs`, `read_only_root`, `network_blocked`, `cgroup` all `true` |
| Security suite (`security-test --local`, standard timing, no `--emulation-scale`) | **PASS 43/43** | `security-report.json` / `.md`: generated `2026-12-27T00:08:50Z`; 43 passed, 0 failed, 0 skipped, 20 SIGSYS seccomp kills; root, `enforcement: cgroupv2` |

The workflow artifact notes in `security-report.json` / `.md` state:
`Environment: GitHub-hosted ubuntu-24.04-arm runner (native ARM64 Linux VM, not
bare metal, not QEMU)` and `Invocation: mayfly security-test --local as root
with cgroup v2, from workflow native-arm64-supplementary.yml.`

`doctor.txt` prints `bare metal / unknown` in its header. That is the
environment probe's fallback label when virtualization detection is
unavailable on the GitHub-hosted runner; **it is not a bare-metal claim**. The
runner is a VM (see `environment.txt` and the report notes).

## Files

| File | Bytes | SHA-256 | Contents |
|---|---:|---|---|
| `environment.txt` | 3475 | `dc5fea20be6a922718a1c45ee4961b40fecc2e5de56332321825cacf13a8ae5c` | Run ID/commit, runner identity, uname, os-release, lscpu, Go version, cgroup mount, binary `file` output |
| `binary.sha256` | 83 | `c7f2a5e98246c9266553872c276f86a627a2d832189e5828d15b1ea8c1cd4ab9` | `sha256sum` of the CI-built `bin/mayfly-arm64` |
| `version.txt` | 53 | `148c07a73b32a45dcd188b994386368613a9e3e94c2604213868d93ebce0d6ac` | `./bin/mayfly-arm64 version` output |
| `setup.log` | 1162 | `9f567a2a2d98a8368f2283df6bb1c1311cf5a935c454b91f95130a01e77e8ed7` | Rootfs bootstrap log |
| `doctor.json` | 2412 | `99661a9f2734195cda0fe987acfd5258a27132a060ce86baeb012dff13d683f7` | Structured `doctor --json` output (`ok: true`) |
| `doctor.txt` | 684 | `5e64fa1e5269ff15ba95450e6c78c390802821e2aed64b8d3938374f43949407` | Human `doctor` output (separate invocation from `doctor.json`) |
| `run-python.json` | 1163 | `7f9e7c2598f570af4c943c6c91fb9d2c7548efa07db8e9f2b709542c1b3ce2a8` | Raw Python sandbox result JSON |
| `security-report.json` | 46271 | `4b836d482b621161df75b285a0bc8e14e874cae7f3823f0369ed7bd0bb95311c` | Machine-readable 43-case report |
| `security-report.md` | 19414 | `6024f1789508043790d4903a19a389f3f260f3ed8a6671f8196fbdcf75b7bed2` | Markdown 43-case report with all cases and notes |

## Reproduction

Trigger the workflow on `main` (needs no repository secrets beyond the default
`GITHUB_TOKEN` with `contents: read`):

```sh
gh workflow run native-arm64-supplementary.yml --ref main --repo Robin0052/mayfly
gh run watch --repo Robin0052/mayfly
gh run download <run-id> --repo Robin0052/mayfly --dir native-arm64-out
```

The workflow checks out the repository, sets up Go from `go.mod`, builds
`bin/mayfly-arm64` natively on `ubuntu-24.04-arm`, bootstraps the rootfs as
root with `MAYFLY_HOME=/tmp/mayfly-home`, runs `doctor` (JSON and text), runs
the Python smoke test, runs the standard 43-case in-process security suite as
root, and uploads the outputs as the `native-arm64-supplementary` artifact.

Run 52029020179 (commit `6db9bea1a72ffb4c9a4e2e60ac70707c870ee9a4`) failed at
the `doctor` step because `MAYFLY_HOME` was placed under the runner workspace
(`/home/runner/work/...`), which the sandboxed init could not traverse inside
its user namespace (`permission denied`). Commit `ec25e35` moved `MAYFLY_HOME`
to `/tmp/mayfly-home`; run 52029399800 then passed every step. Only the passing
run's artifact is stored here.

## Non-claims and scope

- **Not proof artifacts.** The 15 frozen artifacts in `benchmarks/results/`
  (amd64, 4-vCPU WSL2 Linux VM, root + cgroup v2; plus supplementary
  unprivileged rlimit and delegated-cgroup runs) are unchanged. This directory
  is supplementary evidence like `benchmarks/emulated-arm64/`, not a
  replacement or addition to the proof set.
- **Not bare metal.** The runner is a GitHub-hosted ARM64 Linux VM
  (Azure-hosted), not bare-metal hardware. The `bare metal / unknown` string in
  `doctor.txt` is a fallback probe label only.
- **Not QEMU and not a re-run of the emulated checks.** This is native ARM64
  execution on `Neoverse-N2`, distinct from the QEMU TCG runs in
  [`benchmarks/emulated-arm64/`](../emulated-arm64/README.md). It does not
  retroactively validate the older prebuilt binary or the `--emulation-scale=15`
  adapted run; this suite ran at standard scale 1.
- **No performance claim.** No benchmark was run, and no p50/p95/p99,
  throughput, throughput variance or ≤ 50 ms cold-start claim is made for
  native arm64. The `cold_start` values in `doctor` and `run-python.json` are
  single smoke-test observations, not a latency distribution.
- **Narrow coverage.** One GitHub-hosted ARM64 VM image (Ubuntu 24.04.5,
  kernel `7.0.0-1020-azure`) on one date, as root, cgroup v2 enforcement, with
  in-process `run --local` and `security-test --local` only. Native arm64 was
  not tested unprivileged (rlimit fallback or delegated cgroups), through the
  HTTP daemon path, across other ARM64 hardware, or via `make bench`. Passing
  the 43-case suite is adversarial testing, not a formal proof or third-party
  audit.
