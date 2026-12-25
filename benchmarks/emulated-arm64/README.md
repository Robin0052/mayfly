# Supplementary emulated-arm64 validation (not proof artifacts)

This directory records two **supplementary checks of the `arm64` build under
QEMU full-system emulation (TCG)**. Neither is one of the 15 proof artifacts in
[`benchmarks/results/`](../results/), neither is native `arm64` hardware or
bare-metal validation, and timings are TCG-emulated and **not comparable to
native execution**. The guest is an emulated `aarch64` virtual machine running
on an `x86_64` WSL2 host; QEMU TCG is roughly two orders of magnitude slower
than native execution on this host.

The two runs are kept side by side:

- **Run 1 (top-level files, 2026-12-25T06:19:38Z): standard unmodified suite,
  FAILED 2/43.** Binary [`bin/mayfly-arm64`](../../bin/mayfly-arm64) as built
  before the `--emulation-scale` addition (7,471,264 bytes, SHA-256
  `0776fed2b8c0fb3445f0187cd9840e4a921edbb0a30d8bb025c9fd253e2b1e10`), QEMU
  `-cpu cortex-a72`, Python stdlib `.pyc` precompiled in the guest rootfs.
  `setup`, `doctor`, a default-limit Bash sandbox and a raised-budget Python
  sandbox passed, but the 43-case standard suite could not meet its default
  timing limits under TCG. The failed report is included verbatim for
  transparency; **no seccomp bypass is demonstrated** - 38 cases ended
  `cpu_limit` and 5 ended `timeout` before their assertions ran.
- **Run 2 ([`adapted-scale15/`](adapted-scale15/), 2026-12-25T07:49:51Z):
  explicitly non-standard timing-adapted suite, PASSED 43/43.** The current
  [`bin/mayfly-arm64`](../../bin/mayfly-arm64) from the updated tree (7,536,800
  bytes, SHA-256
  `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B`), QEMU
  `-cpu max`, `.pyc` precompile, and `security-test --emulation-scale=15`.
  All 43 cases passed with 20 SIGSYS seccomp kills and 0 skipped. Because
  wall/CPU timeouts, timing assertions and timing-dependent sleeps were scaled
  15x, **this is supplementary emulation evidence only, not a standard-suite
  pass**; memory, PID, file-size and output-size caps and all non-timing
  assertions were unchanged.

Both runs used the same embedded `arm64` helper, `mayfly-init` (arm64), SHA-256
`5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75`.

## Environments

| Item | Run 1 (top-level) | Run 2 (`adapted-scale15/`) |
|---|---|---|
| Generated (UTC) | 2026-12-25T06:19:38Z | 2026-12-25T07:49:51Z |
| Emulator | QEMU 10.1.5 `qemu-system-aarch64`, full-system TCG | same |
| Machine / CPU | `-M virt`, `-cpu cortex-a72`, 2 vCPU, 1 GiB RAM | `-M virt`, `-cpu max`, 2 vCPU, 1 GiB RAM |
| Guest | Alpine Linux 3.25.1 `aarch64` virt ISO, kernel `7.3.9-0-virt` | same |
| Guest cgroup | cgroup v2 at `/sys/fs/cgroup`; controllers `cpuset cpu io memory hugetlb pids dmem` | same; subtree controllers `cpu memory pids` enabled |
| Guest rootfs | Alpine 3.25.1, 14 packages, `python3 3.14.11-r0`, `bash 5.3.9-r2` | same package versions |
| Python bytecode | stdlib `.pyc` precompiled in guest rootfs (`compileall`, 595 files) | same (`compileall` exit 0, log empty, 595 `.pyc`) |
| Suite invocation | `mayfly security-test --local` (standard timing) | `mayfly security-test --local --quiet --emulation-scale=15` |
| Enforcement | `cgroupv2` at `/sys/fs/cgroup/mayfly` (root in guest) | same |
| Host | `x86_64` WSL2 (Docker Desktop WSL2 distro) on Windows; QEMU ran inside an `x86_64` Alpine chroot | same |
| ISO SHA-256 | `cf1d3e11b10a910f56c09f5c72209f895ad568cc1bf05518958c3d1675bd4ebd` (106,985,472 bytes) | same |
| Networking | QEMU user-mode networking; guest fetched the binary and uploaded outputs over HTTP to the host side | same |

QEMU command lines (identical except `-cpu`):

```text
# Run 1
qemu-system-aarch64 -M virt -cpu cortex-a72 -accel tcg,thread=multi,tb-size=512 \
  -smp 2 -m 1024 -bios /usr/share/qemu/edk2-aarch64-code.fd \
  -cdrom alpine-virt-3.25.1-aarch64.iso -boot d \
  -netdev user,id=n1,dns=<host-dns> -device virtio-net-pci,netdev=n1 \
  -display none -monitor none \
  -serial unix:/arm64/serial.sock,server=on,wait=off

# Run 2
qemu-system-aarch64 -M virt -cpu max -accel tcg,thread=multi,tb-size=512 \
  -smp 2 -m 1024 -bios /usr/share/qemu/edk2-aarch64-code.fd \
  -cdrom alpine-virt-3.25.1-aarch64.iso -boot d \
  -netdev user,id=n1,dns=<host-dns> -device virtio-net-pci,netdev=n1 \
  -display none -monitor none \
  -serial unix:/arm64/serial.sock,server=on,wait=off
```

## Binaries under test

| Item | Run 1 | Run 2 |
|---|---|---|
| Artifact | [`bin/mayfly-arm64`](../../bin/mayfly-arm64) (pre-`--emulation-scale` build) | current [`bin/mayfly-arm64`](../../bin/mayfly-arm64) (with `--emulation-scale`) |
| Size | 7,471,264 bytes | 7,536,800 bytes |
| SHA-256 | `0776fed2b8c0fb3445f0187cd9840e4a921edbb0a30d8bb025c9fd253e2b1e10` | `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B` |
| Build | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o bin/mayfly-arm64 ./cmd/mayfly` with Go `go1.27.5` | same command, rebuilt after the opt-in emulation-scale change (two rebuilds matched byte-for-byte) |
| Version | `mayfly 0.1.0 (engine mayfly-ns-seccomp, linux/arm64)` | same |
| Embedded helper | `mayfly-init` (arm64), SHA-256 `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` | same |

The Run 1 binary was built from the same source tree as the `amd64` proof-session
binary (`bin/mayfly`, 8,056,992 bytes, SHA-256
`03B7C2F0B989FFEE519C6D5C55FF11E65F82DE471187D9BDC86BEA783F56A409`). The Run 2
binary was built from the current tree, whose `amd64` counterpart is 8,065,184
bytes, SHA-256
`3819B154BFACB07BD7659A65A960D5973F4479D90EC99177D8E843C02168A344`; standard
scale-1 behavior is unchanged, and neither arm64 binary generated any of the 15
`amd64` proof artifacts.

## Run 1 - unmodified standard suite (failed 2/43)

All top-level output files other than this README are genuine outputs from the
Run 1 emulated guest, copied verbatim after SHA-256 verification of the
guest-to-host upload.

| File | Command / purpose | Result |
|---|---|---|
| [`setup.txt`](setup.txt) | `mayfly setup` | Exit 0; Alpine 3.25.1 `aarch64`, 14 packages (11.6 MB compressed), `python3 3.14.11-r0`, `bash 5.3.9-r2` |
| [`doctor.txt`](doctor.txt) | `mayfly doctor` | Exit 0; all five checks OK; cgroup v2 active at `/sys/fs/cgroup/mayfly`; arm64 helper materialized; probe sandbox `enforcement=cgroupv2`, cold_start 1111.61 ms |
| [`environment.txt`](environment.txt) | Guest shell environment dump | Kernel `7.3.9-0-virt` `aarch64`, Alpine 3.25.1, cgroup2 mount/controllers, `max_user_namespaces=4003` |
| [`run-bash.json`](run-bash.json) | `mayfly run --local -e 'echo arm64-emulated-bash-ok' --lang bash` | `status=ok`, stdout `arm64-emulated-bash-ok\n`; default limits (`cpu_ms=2000`, `timeout_ms=5000`); `enforcement=cgroupv2`; all isolation flags `true` |
| [`run-python-default.json`](run-python-default.json) | `mayfly run --local -e 'print("arm64-emulated-ok", 6*7)' --lang python` | `status=cpu_limit` - default 2000 ms CPU budget exhausted during Python startup under TCG (even after `.pyc` precompile) |
| [`run-python-before-pyc-20s.json`](run-python-before-pyc-20s.json) | `mayfly run --local --lang python -e 'print("hello")' --cpu-ms 20000 --timeout-ms 30000`, before `.pyc` precompile | `status=ok`, stdout `hello\n`; CPU 15,123.893 ms, run 21.79 s; `enforcement=cgroupv2` |
| [`run-python-20s.json`](run-python-20s.json) | `mayfly run --local --lang python -e 'print("hello")' --cpu-ms 20000 --timeout-ms 30000`, after `.pyc` precompile | `status=ok`, stdout `hello\n`; CPU 6,633.203 ms, run 10.99 s; `enforcement=cgroupv2` |
| [`run-python-heavy-20s.json`](run-python-heavy-20s.json) | Python importing `ctypes, socket, errno, os, stat, resource, sys, json` with `--cpu-ms 20000 --timeout-ms 30000`, after `.pyc` precompile | `status=ok`, stdout `heavy-ok\n`; CPU 13,723.916 ms, run 18.90 s; `enforcement=cgroupv2` |
| [`security-report.arm64-qemu.json`](security-report.arm64-qemu.json) / [`.md`](security-report.arm64-qemu.md) | `mayfly security-test --local` | **FAIL - 2 passed, 41 failed, 0 skipped**; 0 SIGSYS kills; `enforcement=cgroupv2`; see below |

### What the two passing security cases mean

The only two passing cases were `cpu_budget_enforced` and
`wall_timeout_enforced`. Both are Python payloads with tight budgets; under TCG
the interpreter startup itself was killed by the budget/timeout, so the pass
evidence reflects budget/timeout enforcement on startup rather than execution
of the intended busy loop or `sleep(5)`. They are not meaningful validation of
those payloads under emulation.

### Why the unmodified security suite failed under TCG

- All 20 deny-listed-syscall cases, the `clone3` case, the network case, and
  the filesystem/namespace/hardening cases use Python payloads. Under TCG,
  Python startup alone exceeded the suite's default 2000 ms sandbox CPU budget,
  so those cases ended `status=cpu_limit` before their assertions ran. **No
  seccomp bypass is demonstrated**; the seccomp cases simply did not complete.
- The remaining timing-sensitive budget cases hit wall-clock timeouts:
  `pids_limit_blocks_runaway_forks` (5000 ms), `background_daemon_killed`
  (3000 ms), `file_size_limit` (3000 ms), and `output_capture_bounded`
  (3000 ms). `memory_limit_multiprocess_oom` hit its 4000 ms CPU budget before
  reaching the OOM check.
- Overall, 38 cases ended `status=cpu_limit` and 5 ended `status=timeout`.
- A separate background-daemon diagnostic (not saved here) showed the
  double-forked grandchild writing `/work/daemon.txt` because under TCG the
  parent took longer than the grandchild's 0.6 s sleep to print and exit; the
  suite's `background_daemon_killed` case timed out at 3 s before its
  assertions. That is a TCG timing artifact, not evidence of a sandbox escape.

### Emulation adaptation in Run 1 (disclosed)

To reduce Python startup cost under TCG, the Python standard library bytecode
inside the guest rootfs was precompiled before the security suite and the
post-pyc Python runs:

```sh
chroot /root/.mayfly/rootfs /usr/bin/python3 -m compileall -q -j 2 /usr/lib/python3.14
```

This produced 595 `.pyc` files and took 544.9 s under the Cortex-A72 model.
The Python diagnostic runs used `--cpu-ms 20000 --timeout-ms 30000`; the
security suite itself used the default limits. **The engine, helper, limits
and test cases were not modified.** Even with precompiled bytecode, Python
startup and heavy imports remained far above the default 2000 ms CPU budget
under TCG, so a full 43/43 pass was not achievable under this emulation without
changing the suite's timing thresholds.

## Run 2 - timing-adapted suite via `--emulation-scale=15` (passed 43/43)

[`adapted-scale15/`](adapted-scale15/) contains the verbatim outputs of the
second QEMU TCG run, copied after SHA-256 verification of the guest-to-host
upload. The guest ran `mayfly setup`, `mayfly doctor`, precompiled Python stdlib
bytecode, and then:

```sh
/tmp/mayfly security-test --local --quiet --emulation-scale=15 \
  --json-out /tmp/out/security-report.arm64-qemu-adapted.json \
  --md-out /tmp/out/security-report.arm64-qemu-adapted.md \
  --note "Environment: QEMU 10.1.5 full-system emulation (TCG, virt machine, -cpu max, 2 vCPU, 1 GiB RAM) ..." \
  --note "Invocation: ... root, cgroup2 at /sys/fs/cgroup ..." \
  --note "Adaptation: --emulation-scale=15 scales wall-clock timeouts and CPU budgets, timing assertions ..., and timing-dependent payload sleeps 15x ..." \
  --note "Environment adaptation: Python stdlib bytecode (.pyc) ... precompiled ..."
```

(The full note texts and exact command are recorded in the report JSON/Markdown.)

### Adapted run files

| File | Purpose | Size / SHA-256 |
|---|---|---|
| [`setup.txt`](adapted-scale15/setup.txt) | `mayfly setup` output | 1,156 B / `5ece1c9de52863ecbd84219f06cd6961d3210b28389bb339e16879ea8ec13607` |
| [`setup-exit.txt`](adapted-scale15/setup-exit.txt) | `setup` exit code | `0\n` (2 B) / `9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa` |
| [`doctor.txt`](adapted-scale15/doctor.txt) | `mayfly doctor` output | 681 B / `aaa32c6423377778a76c314a212f87fe44d5487dfebd51acbb73e88170bfd1f9` |
| [`doctor-exit.txt`](adapted-scale15/doctor-exit.txt) | `doctor` exit code | `0\n` / `9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa` |
| [`environment.txt`](adapted-scale15/environment.txt) | Guest shell environment dump | 2,477 B / `c71b72c8855d3c353122066f2191a69777e6701f7a84039a5a06e4e85e3999e5` |
| [`compileall.log`](adapted-scale15/compileall.log) | `compileall` output (empty) | 0 B / `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| [`compileall-exit.txt`](adapted-scale15/compileall-exit.txt) | `compileall` exit code | `0\n` / `9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa` |
| [`pyc-count.txt`](adapted-scale15/pyc-count.txt) | Precompiled `.pyc` file count | `595\n` (4 B) / `9aa042a9dcc1b35c12d7d5e9c7a9dfc9a6d4ef5110ce357db712d1b997e92e27` |
| [`security-report.arm64-qemu-adapted.json`](adapted-scale15/security-report.arm64-qemu-adapted.json) | Adapted suite report (JSON) | 55,809 B / `c90ea0c9c1ecaa3eac50a4a0d11e246b4c6de78d3e49818bd6df6484b7c53d0f` |
| [`security-report.arm64-qemu-adapted.md`](adapted-scale15/security-report.arm64-qemu-adapted.md) | Adapted suite report (Markdown) | 22,327 B / `d30e0f7831b9edecf50f4b8e54e7894fc19f1a1d3b1fb9b540f64d930578f301` |
| [`suite-exit.txt`](adapted-scale15/suite-exit.txt) | `security-test` exit code | `0\n` / `9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa` |

`doctor.txt` reports all five checks OK with cgroup v2 enforcement active at
`/sys/fs/cgroup/mayfly`, arm64 helper materialized, and probe sandbox
`cold_start=1020.93 ms, enforcement=cgroupv2, cgroup=true, total=3983.30 ms`.
`environment.txt` records kernel `7.3.9-0-virt` `aarch64`, cgroup v2
controllers `cpuset cpu io memory hugetlb pids dmem`, subtree control
`cpu memory pids`, and `max_user_namespaces=4003`.

### Adapted report disclosure and results

The adapted JSON report carries an `emulation` block:

- `timing_scale: 15`
- adaptations: every case's requested wall-clock timeout and CPU budget is
  multiplied by 15; timing assertions (wall/CPU thresholds and the
  background-process run-time check) are multiplied by 15; timing-dependent
  payload sleeps are multiplied by 15; memory, PID, file-size and output-size
  limits and all non-timing assertions are unchanged; the result is
  supplementary emulation evidence only, not the standard suite and not
  comparable to native timings.
- Every case row carries an `adaptation` string: `timing scale 15x applied to
  wall timeout, CPU budget, timing assertions, and timing-dependent payload
  sleeps where present`.

The Markdown report has an "Emulation timing adaptation (not the standard
suite)" section and a table row stating `timing scale 15x - EMULATION-ADAPTED,
NOT THE STANDARD SUITE`. The suite `command` and notes independently disclose
QEMU TCG, `-cpu max`, non-native/non-bare-metal, the 15x timing adaptation,
and the `.pyc` environment adaptation.

Saved report results (generated `2026-12-25T07:49:51Z`):

| Field | Value |
|---|---|
| Result | **PASS (adapted, non-standard)** |
| Summary | 43 total, 43 passed, 0 failed, 0 skipped, 20 blocked by seccomp (SIGSYS) |
| Categories | seccomp 21, network 1, filesystem 7, namespace 3, hardening 4, budget 7 - all passed |
| Environment | `linux/arm64`, kernel `7.3.9-0-virt`, Alpine Linux v3.25, engine `mayfly-ns-seccomp`, `enforcement: cgroupv2` at `/sys/fs/cgroup/mayfly` |
| Rootfs / packages | `/root/.mayfly/rootfs`, Alpine 3.25.1, `python3 3.14.11-r0`, `bash 5.3.9-r2` |
| Helper SHA-256 | `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` |

Non-timing evidence from the adapted report (these assertions were not
scaled):

- **Seccomp:** all 20 deny-listed syscall cases ended `status=blocked`, signal
  31 (`SIGSYS`), `reason=seccomp` with no `ALLOWED` output; `clone3(2)`
  returned `-1` with errno 38 (`ENOSYS`). These are real sandbox results on the
  emulated `aarch64` guest kernel.
- **Network:** `NETWORK_BLOCKED inet:EPERM,inet6:EPERM,dns:blocked,unix:ok`.
- **Filesystem:** a randomized host sentinel file was invisible inside the
  sandbox (fresh root + detached old root; sentinel bytes never appeared);
  rootfs writes failed read-only (`ROOTFS_READ_ONLY_OK`); `/proc/sys` was
  read-only (`PROC_SYS_RO_OK`); `/work` was noexec (`WORK_NOEXEC_OK`); only
  the five safe devices existed (`DEVICES_OK`); `/sys` was not mounted
  (`SYS_NOT_MOUNTED`); `/work` symlinks pointing at the host sentinel and
  `/etc/passwd` were reported as `mode=symlink`, `binary=true`, no diff, and
  their targets were never read.
- **Namespace/hardening:** payload was PID 1 in its own PID namespace
  (`PIDNS_OK`); host SysV shm marker absent inside (`/proc/sysvipc/shm` empty
  while host shm existed); hostname `sandbox` enforced (`UTS_OK`);
  `CapEff=CapPrm=CapBnd=0`, `NoNewPrivs=1`, `Seccomp=2` with at least one
  filter; host environment scrubbed (`ENV_OK`); allowlist kept
  `MAYFLY_TEST_VAR=hello` and dropped `LD_PRELOAD`-style injection (`ALLOWED=hello
  DROPPED=ok`); only stdin/stdout/stderr visible with helper descriptors closed
  (`FDS_OK`).

Budget evidence from the adapted report (caps unchanged; time limits and
timing-dependent sleeps scaled 15x):

- **PIDs:** `pids.max=16` capped the fork storm at 15 live children; the next
  `fork()` failed with `EAGAIN` (errno 11); cgroup `peak_pids=16`.
- **Memory:** multiprocess aggregate allocation crossed `memory.max=64 MiB`;
  cgroup OOM kill reported (`status=oom`, signal 9, peak 64.0 MiB, `oom_kill`
  event recorded).
- **CPU:** busy loop ended `status=cpu_limit` after 4,839 ms wall and 3,804 ms
  CPU time for the scaled 3,750 ms CPU budget (250 ms x 15) and 75,000 ms wall
  timeout (5,000 ms x 15), `enforcement=cgroupv2`.
- **Wall timeout:** `sleep(5)` payload with the scaled 4,500 ms budget (300 ms
  x 15) was SIGKILLed with `status=timeout` after 4,668 ms; payload never
  printed.
- **Background daemon:** parent exited after 4,870 ms; PID 1 exit killed the
  orphaned `setsid()` grandchild before its scaled 9,000 ms write (600 ms x 15);
  no `daemon.txt` artifact was reported.
- **File size:** with the unchanged `file_bytes=4096` cap, writing past 4,096
  bytes raised `EFBIG`; artifact `big.bin` was exactly 4,096 bytes.
- **Output capture:** with the unchanged `output_bytes=1024` cap, 5,000 stdout
  bytes and 3,000 stderr bytes produced exactly 1,024 captured bytes per
  stream with both truncation flags set.

### What Run 2 establishes - and what it does not

**Establishes (under QEMU TCG emulation, with 15x timing adaptation):**

- The current `arm64` binary and its embedded `arm64` helper execute on an
  `aarch64` Linux kernel; `setup` bootstraps the same 14 Alpine 3.25.1 package
  versions as the `amd64` proofs; `doctor` passes all five checks with
  `enforcement=cgroupv2`.
- Under emulation, the arm64 seccomp filter kills all 20 deny-listed syscalls
  with SIGSYS and returns `ENOSYS` for `clone3`, and the non-timing isolation,
  hardening, filesystem and namespace assertions all pass.
- With timing scaled 15x, the intended payloads of all seven budget cases run
  to their assertions and pass, including PIDs/memory cgroup v2 enforcement,
  CPU budget, wall timeout, background-process cleanup, file-size cap and
  output-cap truncation.

**Does not establish:**

- A standard-suite (unmodified-timing) 43/43 pass on `arm64`. Run 1 shows the
  unmodified suite fails 2/43 under TCG because its default timing budgets are
  far below what TCG can meet; the Run 2 result depends on 15x timing scaling
  and is explicitly non-standard.
- Native `arm64` performance, latency, throughput, or native timing-threshold
  compliance. All Run 1 and Run 2 timings are TCG emulation, not comparable to
  native hardware, and no latency claims are made from them.
- Native `arm64` hardware validation or bare-metal Linux behavior. The guest is
  an emulated QEMU TCG virtual machine on an `x86_64` WSL2 host. The
  `bare metal / unknown` label in both `doctor.txt` files is Mayfly's fallback
  when its host detector does not recognize the environment; it is not an
  actual bare-metal claim.

Native `arm64` hardware validation and native bare-metal Linux validation
remain unavailable and unvalidated. See [`docs/PROOF.md`](../../docs/PROOF.md)
and [`docs/SECURITY.md`](../../docs/SECURITY.md) for the full proof scope and
caveats.

## Notes on the files

- `environment.txt` (both runs) is the guest shell's environment dump, not a
  sandbox result. Its `Seccomp: 0` line is the shell before any sandbox starts;
  the sandbox results report seccomp active (`"seccomp": true` in the
  `run-*.json` files, and 20 SIGSYS kills in the adapted report).
- Both `doctor.txt` headers say `bare metal / unknown` because Mayfly does not
  detect QEMU; the actual environment is QEMU TCG as described above. The
  adapted `environment.txt` shows `CPU implementer : 0x00` under `-cpu max`.
- `security-report.arm64-qemu.json` and `.md` are the verbatim output of the
  failed unmodified suite. They are included as evidence of the TCG timing
  limitation, not as a passing proof artifact.
- `adapted-scale15/security-report.arm64-qemu-adapted.json` and `.md` are the
  verbatim output of the timing-adapted suite. They are supplementary
  emulation evidence, not standard-suite results and not proof artifacts.
- Run 1 used `-cpu cortex-a72`; Run 2 used `-cpu max`. Both are QEMU TCG CPU
  models on the same `x86_64` WSL2 host and neither is native arm64 hardware.
- The temporary QEMU orchestrator and chroot used for these checks were removed
  after the outputs were copied here; the QEMU command lines and guest commands
  above are sufficient to reproduce them with a standard QEMU install and an
  Alpine `aarch64` virt ISO.
