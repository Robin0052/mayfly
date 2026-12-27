# Supplementary native-arm64 validation (not proof artifacts)

This directory records two **supplementary validations of `arm64` builds
executed natively on GitHub-hosted ARM64 Linux VMs**, run by the
[`native-arm64-supplementary` workflow](../../.github/workflows/native-arm64-supplementary.yml).
Both are native `aarch64` runs (not QEMU emulation), but neither is one of the
15 frozen proof artifacts in [`benchmarks/results/`](../results/), neither is
bare-metal validation, and neither is a performance benchmark. All 15 proof
artifacts remain the amd64 WSL2 + cgroup v2 reports described in
[`docs/PROOF.md`](../../docs/PROOF.md); nothing in `benchmarks/results/` or
`benchmarks/archive/` was changed for these runs.

The two binary-provenance cases are stored separately:

- **CI-built binary (files at this level):** workflow run
  [52029399800](https://github.com/Robin0052/mayfly/actions/runs/52029399800)
  at commit `ec25e35262a1fb77d25700659ab40065f340de6e`; verbatim copies of the
  uploaded `native-arm64-supplementary` artifact, with no hand edits.
- **Release-prebuilt binary (`release-prebuilt/`):** workflow run
  [52031523558](https://github.com/Robin0052/mayfly/actions/runs/52031523558)
  at commit `e8359810de1cf8e94c413416e21618c16ee11250`; verbatim copies of the
  uploaded `native-arm64-release-prebuilt` artifact (job
  `release-prebuilt-arm64`), with no hand edits.

In both uploaded artifacts, `doctor.stderr` (0 bytes) and `security.log`
(byte-identical to `security-report.md`) were omitted only to avoid
duplicating files. Run 52031523558 also re-ran the source-built `native-arm64`
job successfully; the top-level files here remain the earlier run 52029399800
artifact to preserve the provenance recorded in the first validation.

## Environment

Both runs used a GitHub-hosted `ubuntu-24.04-arm` runner (native ARM64 Linux
VM). The recorded hostname, uname and CPU model are identical
(`runnervm0bzw9`, ARM `Neoverse-N2`, 4 logical CPUs), but each column is a
separate workflow run.

| Item | CI-built run 52029399800 | Release-prebuilt run 52031523558 |
|---|---|---|
| Runner | `ubuntu-24.04-arm` (`GitHub Actions 1000000034`) | `ubuntu-24.04-arm` (`GitHub Actions 1000000038`) |
| Hostname / uname | `runnervm0bzw9`; Linux `7.0.0-1020-azure` `aarch64` (Ubuntu `#21~24.04.2-Ubuntu SMP PREEMPT Tue Nov 10 01:19:17 UTC 2026`) | Same recorded hostname and uname |
| OS | Ubuntu 24.04.5 LTS (Noble Numbat) | Ubuntu 24.04.5 LTS (Noble Numbat) |
| CPU | ARM `Neoverse-N2`, 4 logical CPUs (1 socket, 4 cores, 1 thread/core) | ARM `Neoverse-N2`, 4 logical CPUs (1 socket, 4 cores, 1 thread/core) |
| cgroup | cgroup v2 mounted read-write (`cgroup2fs`, `nsdelegate,memory_recursiveprot`); Mayfly managed root `/sys/fs/cgroup/mayfly` | cgroup v2 mounted read-write (`cgroup2fs`, `nsdelegate,memory_recursiveprot`); Mayfly managed root `/sys/fs/cgroup/mayfly` |
| Binary source / toolchain | Built in CI with Go `go1.25.14 linux/arm64` (`actions/setup-go@v5` from `go.mod`) | Prebuilt `bin/mayfly-arm64` (built with Go `go1.27.5`) downloaded from the `v0.1.0` release zip; no Go setup in this job |
| Execution user / home | `root` via `sudo`, with `MAYFLY_HOME=/tmp/mayfly-home` | `root` via `sudo`, with `MAYFLY_HOME=/tmp/mayfly-home-release` |
| Rootfs | Alpine 3.25.1 `aarch64`; 14 packages (11.6 MB compressed); `python3 3.14.11-r0`, `bash 5.3.9-r2`; minirootfs SHA-256 `ec3045bc27d4fdb0a6f4405f7f8a71058477832225c03f853f062e949d442964` | Alpine 3.25.1 `aarch64`; 14 packages (11.6 MB compressed); `python3 3.14.11-r0`, `bash 5.3.9-r2`; minirootfs SHA-256 `ec3045bc27d4fdb0a6f4405f7f8a71058477832225c03f853f062e949d442964` |
| Enforcement | `cgroupv2` (engine root `/sys/fs/cgroup/mayfly`) | `cgroupv2` (engine root `/sys/fs/cgroup/mayfly`) |

### Binary provenance

The CI-built job built its own binary in the job:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" \
  -o bin/mayfly-arm64 ./cmd/mayfly
```

| Item | CI-built binary (run 52029399800) | Release-prebuilt binary (run 52031523558) |
|---|---|---|
| Binary | `bin/mayfly-arm64`, ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped | `bin/mayfly-arm64`, ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped |
| SHA-256 | `276d02c5b3327d795d52b9797ce278344d283efd8007d95504072de4e96fc5e0` | `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B` |
| Embedded helper | `mayfly-init` (arm64), SHA-256 `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` | `mayfly-init` (arm64), SHA-256 `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` |
| Version output | `mayfly 0.1.0 (engine mayfly-ns-seccomp, linux/arm64)` | `mayfly 0.1.0 (engine mayfly-ns-seccomp, linux/arm64)` |
| Provenance | Built from source at `ec25e35` with Go `go1.25.14` in job `native-arm64`; `binary.sha256`, `environment.txt`, `version.txt` | Extracted from `mayfly-v0.1.0.zip` (`mayfly-v0.1.0/bin/mayfly-arm64`); built with Go `go1.27.5`, 7,536,800 bytes; the job verified the expected SHA-256 before running (`release-prebuilt/binary.sha256`, `release-prebuilt/environment.txt`, `release-prebuilt/version.txt`) |

These are two distinct binaries: the CI-built `bin/mayfly-arm64` is not the
cross-compiled `bin/mayfly-arm64` shipped in the release zip. The
release-prebuilt job downloaded
`https://github.com/Robin0052/mayfly/releases/download/v0.1.0/mayfly-v0.1.0.zip`,
extracted its prebuilt `bin/mayfly-arm64`, and verified the checksum line
recorded in `release-prebuilt/binary.sha256`. The shipped prebuilt binary bytes
are preserved across release zip refreshes.

## Results

### CI-built binary (run 52029399800)

| Step | Result | Evidence |
|---|---|---|
| `setup` | **OK** | `setup.log`: Alpine 3.25.1 `aarch64` + 14 packages downloaded, unpacked and ready at `/tmp/mayfly-home/rootfs` |
| `doctor` | **OK** | `doctor.txt` / `doctor.json`: 5/5 checks `[ok  ]` (rootfs, user namespaces `max_user_namespaces=58304`, embedded arm64 helper, cgroup v2 enforcement active, probe sandbox with `enforcement=cgroupv2` and `cgroup=true`; probe cold_start 8.23 ms in `doctor.txt`, 8.55 ms in the separate `doctor.json` invocation); `overall: OK` |
| Python smoke (`run --local --lang python -e 'print(6 * 7)'`) | **OK** | `run-python.json`: `status=ok`, `exit_code=0`, `stdout="42\n"`, `stderr=""`, `cold_start_us=11292`, `total_us=29271`, `enforcement=cgroupv2`; `user_ns`, `mount_ns`, `pid_ns`, `net_ns`, `ipc_ns`, `uts_ns`, `seccomp`, `no_new_privs`, `read_only_root`, `network_blocked`, `cgroup` all `true` |
| Security suite (`security-test --local`, standard timing, no `--emulation-scale`) | **PASS 43/43** | `security-report.json` / `.md`: generated `2026-12-27T00:08:50Z`; 43 passed, 0 failed, 0 skipped, 20 SIGSYS seccomp kills; root, `enforcement: cgroupv2` |

The workflow artifact notes in `security-report.json` / `.md` for this run
state: `Environment: GitHub-hosted ubuntu-24.04-arm runner (native ARM64 Linux
VM, not bare metal, not QEMU)` and `Invocation: mayfly security-test --local
as root with cgroup v2, from workflow native-arm64-supplementary.yml.`

### Release-prebuilt binary (run 52031523558)

| Step | Result | Evidence |
|---|---|---|
| `setup` | **OK** | `release-prebuilt/setup.log`: Alpine 3.25.1 `aarch64` + 14 packages downloaded, unpacked and ready at `/tmp/mayfly-home-release/rootfs` |
| `doctor` | **OK** | `release-prebuilt/doctor.txt` / `doctor.json`: 5/5 checks `[ok  ]` (rootfs, user namespaces `max_user_namespaces=58304`, embedded arm64 helper, cgroup v2 enforcement active, probe sandbox with `enforcement=cgroupv2` and `cgroup=true`; probe cold_start 6.28 ms in `doctor.txt`, 11.38 ms in the separate `doctor.json` invocation); `overall: OK` |
| Python smoke (`run --local --lang python -e 'print(6 * 7)'`) | **OK** | `release-prebuilt/run-python.json`: `status=ok`, `exit_code=0`, `stdout="42\n"`, `stderr=""`, `cold_start_us=7438`, `total_us=24330`, `enforcement=cgroupv2`; `user_ns`, `mount_ns`, `pid_ns`, `net_ns`, `ipc_ns`, `uts_ns`, `seccomp`, `no_new_privs`, `read_only_root`, `network_blocked`, `cgroup` all `true` |
| Security suite (`security-test --local`, standard timing, no `--emulation-scale`) | **PASS 43/43** | `release-prebuilt/security-report.json` / `.md`: generated `2026-12-27T00:28:15Z`; 43 passed, 0 failed, 0 skipped, 20 SIGSYS seccomp kills; root, `enforcement: cgroupv2` |

The workflow artifact notes in `release-prebuilt/security-report.json` / `.md`
state: `Environment: GitHub-hosted ubuntu-24.04-arm runner (native ARM64 Linux
VM, not bare metal, not QEMU)`, `Binary: release-prebuilt bin/mayfly-arm64
extracted from v0.1.0 release zip (SHA-256
8e08597643223f6b2feb91cc84cca86140d0a049caf7e54767b6f7a042e65c2b), not the
CI-built binary`, and `Invocation: mayfly security-test --local as root with
cgroup v2, from workflow native-arm64-supplementary.yml job
release-prebuilt-arm64.`

Both `doctor.txt` files print `bare metal / unknown` in their headers. That is
the environment probe's fallback label when virtualization detection is
unavailable on the GitHub-hosted runner; **it is not a bare-metal claim**. The
runners are VMs (see each `environment.txt` and the report notes).

## Files

### Top-level (CI-built binary, run 52029399800)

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

### `release-prebuilt/` (release-prebuilt binary, run 52031523558)

| File | Bytes | SHA-256 | Contents |
|---|---:|---|---|
| `environment.txt` | 3720 | `b0654bec28f6cb486f0dc83237450d8bf53590fa5496e5f1e71a186ef5b50798` | Run ID/commit, runner identity, release asset URL, expected binary SHA-256, uname, os-release, lscpu, cgroup mount, binary `file` output |
| `binary.sha256` | 83 | `3f93faf76e5ac2c7eac643c49420e14ba93ed710a630edd6812a4c99f64da64b` | `sha256sum` checksum line for the release-prebuilt `bin/mayfly-arm64` |
| `version.txt` | 53 | `148c07a73b32a45dcd188b994386368613a9e3e94c2604213868d93ebce0d6ac` | `./bin/mayfly-arm64 version` output |
| `setup.log` | 1178 | `4e13c67602cb5e73a9ccd386199589673122a329ecad16a1d7d8e6b83ab90c93` | Rootfs bootstrap log |
| `doctor.json` | 2437 | `eac5f718614116fa61ab35306baaeb3c017d635cf31eb0a9c3144298c1c5cb9b` | Structured `doctor --json` output (`ok: true`) |
| `doctor.txt` | 691 | `cf0ac7cdad8543b594cad4bf3975a6322362025fa0928444442ae24448496fc6` | Human `doctor` output (separate invocation from `doctor.json`) |
| `run-python.json` | 1162 | `f87984d45b58461d1f3e6a4de26555a652bd5cbf2423a25ddb1a5ac90a4b6b4a` | Raw Python sandbox result JSON |
| `security-report.json` | 46736 | `9fc0e0700447adfc69ec3f0a8200d060114b2ed316a2850f614c433e53fa638e` | Machine-readable 43-case report |
| `security-report.md` | 19857 | `da22ec3499bf2579c2b5a5154efb74272a17eeb061a4e46c70507a7b295fe7ba` | Markdown 43-case report with all cases and notes |

## Reproduction

The workflow has two jobs on `workflow_dispatch` (needs no repository secrets
beyond the default `GITHUB_TOKEN` with `contents: read`):

```sh
gh workflow run native-arm64-supplementary.yml --ref main --repo Robin0052/mayfly
gh run watch --repo Robin0052/mayfly
gh run download <run-id> --repo Robin0052/mayfly --dir native-arm64-out
```

- **`native-arm64`:** checks out the repository, sets up Go from `go.mod`,
  builds `bin/mayfly-arm64` natively on `ubuntu-24.04-arm`, bootstraps the
  rootfs as root with `MAYFLY_HOME=/tmp/mayfly-home`, runs `doctor` (JSON and
  text), runs the Python smoke test, runs the standard 43-case in-process
  security suite as root, and uploads the `native-arm64-supplementary`
  artifact.
- **`release-prebuilt-arm64`:** checks out the repository, downloads the
  `v0.1.0` release zip, extracts `mayfly-v0.1.0/bin/mayfly-arm64` and verifies
  its SHA-256
  `8e08597643223f6b2feb91cc84cca86140d0a049caf7e54767b6f7a042e65c2b`, then
  bootstraps the rootfs as root with
  `MAYFLY_HOME=/tmp/mayfly-home-release`, runs `doctor` (JSON and text), runs
  the Python smoke test, runs the standard 43-case in-process security suite
  as root, and uploads the `native-arm64-release-prebuilt` artifact.

Run 52029020179 (commit `6db9bea1a72ffb4c9a4e2e60ac70707c870ee9a4`) failed at
the `doctor` step because `MAYFLY_HOME` was placed under the runner workspace
(`/home/runner/work/...`), which the sandboxed init could not traverse inside
its user namespace (`permission denied`). Commit `ec25e35` moved `MAYFLY_HOME`
to `/tmp/mayfly-home`; run 52029399800 then passed every step. An intermediate
passing run 52031396761 (commit `d54057b`) captured only `sha256sum`'s
`bin/mayfly-arm64: OK` line in `binary.sha256`; commit `e835981` fixed the
recording and run 52031523558 is the stored release-prebuilt artifact. Only
passing run artifacts are stored here.

## Non-claims and scope

- **Not proof artifacts.** The 15 frozen artifacts in `benchmarks/results/`
  (amd64, 4-vCPU WSL2 Linux VM, root + cgroup v2; plus supplementary
  unprivileged rlimit and delegated-cgroup runs) are unchanged. This directory
  (both the top-level CI-built set and `release-prebuilt/`) is supplementary
  evidence like `benchmarks/emulated-arm64/`, not a replacement for or addition
  to the proof set.
- **Not bare metal.** Both runners are GitHub-hosted ARM64 Linux VMs
  (Azure-hosted), not bare-metal hardware. The `bare metal / unknown` string in
  `doctor.txt` is a fallback probe label only.
- **Not QEMU and not a re-run of the emulated checks.** Both runs are native
  ARM64 execution on `Neoverse-N2`, distinct from the QEMU TCG runs in
  [`benchmarks/emulated-arm64/`](../emulated-arm64/README.md). The
  release-prebuilt binary had earlier been exercised under QEMU TCG with the
  explicitly non-standard `--emulation-scale=15` timing adaptation; these
  native runs used the unmodified standard scale-1 suite for both binary
  provenance cases. This does not retroactively turn the adapted emulation run
  into a standard-suite pass or validate other hardware.
- **No performance claim.** No benchmark was run, and no p50/p95/p99,
  throughput, throughput variance or ≤ 50 ms cold-start claim is made for
  native arm64. The `cold_start` values in `doctor` and `run-python.json` from
  both runs are single smoke-test observations, not a latency distribution.
- **Narrow coverage.** Two GitHub-hosted ARM64 VM runs (same runner type and
  recorded platform, separate run IDs; Ubuntu 24.04.5, kernel
  `7.0.0-1020-azure`) on one date (2026-12-27), as root, with cgroup v2
  enforcement, covering a CI-built binary and the release-prebuilt binary, with
  in-process `run --local` and `security-test --local` only. Native arm64 was
  not tested unprivileged (rlimit fallback or delegated cgroups), through the
  HTTP daemon path, across other ARM64 hardware, or via `make bench`. Passing
  the 43-case suite is adversarial testing, not a formal proof or third-party
  audit.
