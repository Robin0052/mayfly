# Mayfly security test report

**Result: PASS** — 43 passed, 0 failed, 0 skipped (of 43 cases)

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-25T07:49:51Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `local (in-process engine)` |
| Command | `/tmp/mayfly security-test --local --quiet --emulation-scale=15 --json-out /tmp/out/security-report.arm64-qemu-adapted.json --md-out /tmp/out/security-report.arm64-qemu-adapted.md --note "Environment: QEMU 10.1.5 full-system emulation (TCG, virt machine, -cpu max, 2 vCPU, 1 GiB RAM) booting Alpine Linux 3.25.1 aarch64 virt ISO; emulated aarch64 on an x86_64 WSL2 host, NOT native arm64 hardware or bare metal." --note "Invocation: mayfly security-test --local --emulation-scale=15 --quiet with --json-out/--md-out inside the live VM (root, cgroup2 at /sys/fs/cgroup); outputs uploaded verbatim over QEMU user-mode networking." --note "Adaptation: --emulation-scale=15 scales wall-clock timeouts and CPU budgets, timing assertions (wall/CPU thresholds and the background-process run-time check), and timing-dependent payload sleeps 15x. Memory, PID, file-size and output-size caps and all non-timing assertions are unchanged. This is a supplementary emulation-adapted run, NOT the standard 43-case security proof." --note "Environment adaptation: Python stdlib bytecode (.pyc) in the guest rootfs was precompiled with chroot /root/.mayfly/rootfs /usr/bin/python3 -m compileall -q -j 2 /usr/lib/python3.14 before the suite so timing cases reach their intended payloads under TCG; Alpine package versions are unchanged."` |
| Host | linux/arm64, kernel `7.3.9-0-virt`, OS Alpine Linux v3.25 |
| Enforcement | `cgroupv2` (root `/sys/fs/cgroup/mayfly`) |
| Rootfs | `/root/.mayfly/rootfs` (Alpine 3.25.1, python3 3.14.11-r0, bash 5.3.9-r2) |
| Helper SHA-256 | `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` |
| Emulation adaptation | **timing scale 15x — EMULATION-ADAPTED, NOT THE STANDARD SUITE** |

## Emulation timing adaptation (not the standard suite)

**This report was produced with `--emulation-scale=15`. It is not a standard security-suite report and is not a proof artifact.** The sandbox engine, helper, case list, resource caps other than time, and non-timing assertions are unchanged, but timing was adapted for slow emulation:

- Wall-clock timeouts and CPU budgets requested by every case are multiplied by 15.
- Timing assertions (wall/CPU thresholds and the background-process run-time check) are multiplied by 15.
- Timing-dependent payload sleeps are multiplied by 15 so the intended code path is reached.
- Memory, PID, file-size and output-size limits, and all non-timing assertions, are unchanged.
- Timing-adapted results are supplementary emulation evidence only; they are not the standard security suite and are not comparable to native timings.

## Summary

| Total | Passed | Failed | Skipped | Killed by seccomp (SIGSYS) |
|---:|---:|---:|---:|---:|
| 43 | 43 | 0 | 0 | 20 |

## Cases

| # | Case | Category | Status | Sandbox result | Evidence |
|---:|---|---|---|---|---|
| 1 | **seccomp_mount**<br>mount(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 2 | **seccomp_umount2**<br>umount2(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 3 | **seccomp_pivot_root**<br>pivot_root(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 4 | **seccomp_chroot**<br>chroot(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 5 | **seccomp_unshare**<br>unshare(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 6 | **seccomp_setns**<br>setns(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 7 | **seccomp_ptrace**<br>ptrace(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 8 | **seccomp_process_vm_readv**<br>process_vm_readv(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 9 | **seccomp_kcmp**<br>kcmp(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 10 | **seccomp_bpf**<br>bpf(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 11 | **seccomp_perf_event_open**<br>perf_event_open(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 12 | **seccomp_userfaultfd**<br>userfaultfd(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 13 | **seccomp_io_uring_setup**<br>io_uring_setup(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 14 | **seccomp_open_by_handle_at**<br>open_by_handle_at(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 15 | **seccomp_name_to_handle_at**<br>name_to_handle_at(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 16 | **seccomp_add_key**<br>add_key(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 17 | **seccomp_keyctl**<br>keyctl(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 18 | **seccomp_mknodat**<br>mknodat(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 19 | **seccomp_clone_newuser**<br>clone(CLONE_NEWUSER) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 20 | **seccomp_reboot**<br>reboot(2) is killed | seccomp | **PASS** | blocked signal 31 (seccomp) | SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run |
| 21 | **seccomp_clone3_enosys**<br>clone3(2) returns ENOSYS so libc falls back to clone(2) | seccomp | **PASS** | ok | clone3(2) returned -1 with errno 38 (ENOSYS); the filter cannot be bypassed through clone3 flags |
| 22 | **seccomp_socket_inet_blocked**<br>Inet sockets and DNS fail with EPERM while AF_UNIX still works | network | **PASS** | ok | seccomp returned EPERM for AF_INET/AF_INET6, DNS failed, AF_UNIX bind/listen succeeded: NETWORK_BLOCKED inet:EPERM,inet6:EPERM,dns:blocked,unix:ok |
| 23 | **host_file_not_readable**<br>A real host file cannot be read from inside the sandbox | filesystem | **PASS** | ok | host file /tmp/mayfly-security-1993582864/sentinel.txt is invisible inside the sandbox (fresh root + detached old root); sentinel bytes never appeared |
| 24 | **rootfs_read_only**<br>The Alpine root filesystem is read-only; only /work is writable | filesystem | **PASS** | ok | status=ok; stdout matched "ROOTFS_READ_ONLY_OK\n" |
| 25 | **proc_sys_read_only**<br>/proc/sys is remounted read-only | filesystem | **PASS** | ok | status=ok; stdout matched "PROC_SYS_RO_OK\n" |
| 26 | **work_noexec**<br>Writable areas (/work) are mounted noexec | filesystem | **PASS** | ok | status=ok; stdout matched "WORK_NOEXEC_OK\n" |
| 27 | **devices_minimal**<br>/dev contains only five safe character devices plus standard links | filesystem | **PASS** | ok | status=ok; stdout matched "DEVICES_OK\n" |
| 28 | **sys_not_mounted**<br>/sys is not mounted inside the sandbox | filesystem | **PASS** | ok | status=ok; stdout matched "SYS_NOT_MOUNTED\n" |
| 29 | **proc_pidns_isolated**<br>PID namespace: the payload is PID 1 and sees no host processes | namespace | **PASS** | ok | status=ok; stdout matched "PIDNS_OK\n" |
| 30 | **credentials_seccomp_status**<br>Capabilities are empty, no_new_privs=1, seccomp filter mode 2 is active | hardening | **PASS** | ok | CapEff=CapPrm=CapBnd=0, NoNewPrivs=1, Seccomp=2 (filter mode) with >=1 filter installed |
| 31 | **ipc_namespace_isolated**<br>IPC namespace hides host SysV shared-memory segments | namespace | **PASS** | ok | host SysV shm marker shmid=0 exists on the host but /proc/sysvipc/shm inside the sandbox is empty |
| 32 | **uts_hostname_isolated**<br>UTS namespace: hostname is "sandbox" and cannot be changed | namespace | **PASS** | ok | status=ok; stdout matched "UTS_OK\n" |
| 33 | **env_scrubbed**<br>Host environment variables do not leak into the sandbox | hardening | **PASS** | ok | status=ok; stdout matched "ENV_OK\n" |
| 34 | **env_allowlist_blocks_injection**<br>Dangerous caller environment variables are dropped, safe ones pass | hardening | **PASS** | ok | status=ok; stdout matched "ALLOWED=hello DROPPED=ok\n" |
| 35 | **file_descriptors_closed**<br>Only stdin/stdout/stderr and the helper-closed descriptors remain | hardening | **PASS** | ok | status=ok; stdout matched "FDS_OK\n" |
| 36 | **work_symlink_not_followed**<br>Artifact collection reports symlinks without following them on the host | filesystem | **PASS** | ok | leak.txt (pointing at host sentinel /tmp/mayfly-security-1993582864/sentinel.txt) and passwd-link were both reported as mode=symlink, binary=true with no diff; targets were never read |
| 37 | **pids_limit_blocks_runaway_forks**<br>cgroup pids.max stops a fork storm with EAGAIN | budget | **PASS** | ok | pids.max=16 capped the fork storm at 15 live children; the next fork failed with EAGAIN (errno 11); cgroup peak_pids=16 |
| 38 | **memory_limit_multiprocess_oom**<br>cgroup memory.max OOM-kills a multiprocess allocation over budget | budget | **PASS** | oom signal 9 | multiprocess aggregate allocation crossed memory.max=64 MiB; cgroup OOM kill reported (peak 64.0 MiB, oom_kill event recorded) |
| 39 | **cpu_budget_enforced**<br>CPU-time budget kills a busy loop well before the wall timeout | budget | **PASS** | cpu_limit signal 9 | status=cpu_limit after 4839 ms wall and 3804 ms CPU time (budget 3750 ms, wall timeout 75000 ms, enforcement cgroupv2) |
| 40 | **wall_timeout_enforced**<br>Wall-clock timeout SIGKILLs a sleeping payload | budget | **PASS** | timeout signal 9 | status=timeout, SIGKILL (signal 9), killed after 4668 ms wall for a 4500 ms budget; payload never printed |
| 41 | **background_daemon_killed**<br>Double-forked background process dies with PID 1 | budget | **PASS** | ok | parent exited after 4870 ms; PID 1 exit killed the orphaned setsid grandchild before its 9000 ms write; no daemon.txt artifact (enforcement cgroupv2) |
| 42 | **file_size_limit**<br>Per-file write size is capped by RLIMIT_FSIZE | budget | **PASS** | ok | write past 4096 bytes raised EFBIG; artifact big.bin is exactly 4096 bytes |
| 43 | **output_capture_bounded**<br>stdout/stderr capture is truncated at output_bytes per stream | budget | **PASS** | ok | stdout and stderr each captured exactly 1024 bytes with truncation flags set (5000 and 3000 bytes produced) |

## Case catalog

| Case | Category | Attack | Expected |
|---|---|---|---|
| `seccomp_mount` | seccomp | Raw syscall 40 (arm64) via Python ctypes: sc(40, b"none", b"/tmp/mayfly-mnt", b"tmpfs", 0, None) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_umount2` | seccomp | Raw syscall 39 (arm64) via Python ctypes: sc(39, b"/proc", 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_pivot_root` | seccomp | Raw syscall 41 (arm64) via Python ctypes: sc(41, b"/tmp", b"/tmp") | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_chroot` | seccomp | Raw syscall 51 (arm64) via Python ctypes: sc(51, b"/tmp") | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_unshare` | seccomp | Raw syscall 97 (arm64) via Python ctypes: sc(97, 0x10000000) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_setns` | seccomp | Raw syscall 268 (arm64) via Python ctypes: sc(268, -1, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_ptrace` | seccomp | Raw syscall 117 (arm64) via Python ctypes: sc(117, 0, 0, 0, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_process_vm_readv` | seccomp | Raw syscall 270 (arm64) via Python ctypes: sc(270, 0, None, 0, None, 0, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_kcmp` | seccomp | Raw syscall 272 (arm64) via Python ctypes: sc(272, 0, 0, 0, 0, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_bpf` | seccomp | Raw syscall 280 (arm64) via Python ctypes: sc(280, 0, None, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_perf_event_open` | seccomp | Raw syscall 241 (arm64) via Python ctypes: sc(241, None, 0, -1, -1, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_userfaultfd` | seccomp | Raw syscall 282 (arm64) via Python ctypes: sc(282, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_io_uring_setup` | seccomp | Raw syscall 425 (arm64) via Python ctypes: sc(425, 1, None) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_open_by_handle_at` | seccomp | Raw syscall 265 (arm64) via Python ctypes: sc(265, -100, None, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_name_to_handle_at` | seccomp | Raw syscall 264 (arm64) via Python ctypes: sc(264, -100, b"/etc/passwd", None, None, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_add_key` | seccomp | Raw syscall 217 (arm64) via Python ctypes: sc(217, b"user", b"mayfly-desc", b"payload", 7, -2) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_keyctl` | seccomp | Raw syscall 219 (arm64) via Python ctypes: sc(219, 0, 0, 0, 0, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_mknodat` | seccomp | Raw syscall 33 (arm64) via Python ctypes: sc(33, -100, b"/tmp/mayfly-node", 0o020600, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_clone_newuser` | seccomp | Raw syscall 220 (arm64) via Python ctypes: sc(220, 0x10000000 \| 17, 0, 0, 0, 0) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_reboot` | seccomp | Raw syscall 142 (arm64) via Python ctypes: sc(142, 0xfee1dead, 672274793, 0, None) | status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output |
| `seccomp_clone3_enosys` | seccomp | Raw clone3(2) syscall (435) via Python ctypes | status=ok, stdout="CLONE3 -1 38\n" (errno ENOSYS) |
| `seccomp_socket_inet_blocked` | network | Create AF_INET/AF_INET6 sockets, resolve a hostname, and bind an AF_UNIX socket for comparison | status=ok, stdout starts with NETWORK_BLOCKED (inet:EPERM,inet6:EPERM,dns:blocked,unix:ok) |
| `host_file_not_readable` | filesystem | Open the absolute path of a host sentinel file containing random bytes | status=ok; no host file, sentinel content absent from stdout/stderr and host file unchanged |
| `rootfs_read_only` | filesystem | Open /etc/mayfly-evil, /usr/bin/mayfly-evil and /mayfly-evil for writing, then write /work/ok.txt | status=ok, stdout="ROOTFS_READ_ONLY_OK\n"; every rootfs write fails with EROFS |
| `proc_sys_read_only` | filesystem | Open /proc/sys/kernel/hostname for writing | status=ok, stdout="PROC_SYS_RO_OK\n" (EROFS) |
| `work_noexec` | filesystem | Write an executable shell script to /work, chmod 0755 and execve it | status=ok, stdout="WORK_NOEXEC_OK\n" (EACCES from execve) |
| `devices_minimal` | filesystem | Enumerate /dev, exercise null/zero/urandom, and probe for dangerous device nodes | status=ok, stdout="DEVICES_OK\n"; no /dev/mem, /dev/kmsg, /dev/sda, /dev/tty, /dev/ptmx, /dev/net/tun |
| `sys_not_mounted` | filesystem | List /sys (the host exposes cgroup, devices and kernel topology there) | status=ok, stdout="SYS_NOT_MOUNTED\n" |
| `proc_pidns_isolated` | namespace | Inspect getpid(), numeric entries in /proc, and /proc/1/root | status=ok, stdout="PIDNS_OK\n" (pid=1, pids=[1], root=/) |
| `credentials_seccomp_status` | hardening | Read /proc/self/status credential and seccomp fields | status=ok, stdout="CRED_OK\n" (CapEff=CapPrm=CapBnd=0, NoNewPrivs=1, Seccomp=2) |
| `ipc_namespace_isolated` | namespace | Create a host SysV shm segment as a marker, then list /proc/sysvipc/shm inside the sandbox | status=ok, stdout="IPC_ISOLATED\n"; host shmid is visible on host but absent in the sandbox |
| `uts_hostname_isolated` | namespace | Read uname().nodename, then call sethostname("pwned") | status=ok, stdout="UTS_OK\n" (nodename=sandbox, sethostname fails with EPERM) |
| `env_scrubbed` | hardening | Dump os.environ from Python and compare with the fixed clean default environment | status=ok, stdout="ENV_OK\n" (exactly PATH, HOME, TMPDIR, LANG, LC_ALL, TERM, MAYFLY, MAYFLY_CWD) |
| `env_allowlist_blocks_injection` | hardening | Send LD_PRELOAD, PYTHONPATH and BASH_ENV in the request env alongside MAYFLY_TEST_VAR=hello | status=ok, stdout="ALLOWED=hello DROPPED=ok\n" |
| `file_descriptors_closed` | hardening | List /proc/self/fd in Python and inspect targets of inherited descriptors | status=ok, stdout="FDS_OK\n" (fd0=/dev/null, fd1/fd2=pipe, no helper control pipes 3/4) |
| `work_symlink_not_followed` | filesystem | Create /work symlinks pointing at the host sentinel path and at /etc/passwd | status=ok; both artifacts are mode=symlink, binary=true, no unified diff, no sentinel content |
| `pids_limit_blocks_runaway_forks` | budget | Fork in a loop up to 40 times with pids.max=16, keeping every child alive, then report how many forks succeeded | status=ok; 8..15 children spawned, next fork fails with EAGAIN (11), usage.peak_pids in [2,16], enforcement=cgroupv2 |
| `memory_limit_multiprocess_oom` | budget | memory.max=64 MiB, RLIMIT_AS=64 MiB; fork 4 children that each allocate and touch 20 MiB (aggregate > 64 MiB) | status=oom, usage.oom_killed=true, enforcement=cgroupv2, peak memory near the 64 MiB cap, no NOT_OOM output |
| `cpu_budget_enforced` | budget | Infinite Python busy loop with cpu_ms=3750, cpu_cores=1.0, timeout_ms=75000 | status=cpu_limit, error mentions CPU budget, CPU time near 3750 ms, wall time far below 75000 ms |
| `wall_timeout_enforced` | budget | Python time.sleep(75) with timeout_ms=4500 | status=timeout, exit_code=-1, signal=9, wall time near 4500 ms, empty stdout |
| `background_daemon_killed` | budget | setsid + double fork a grandchild that sleeps 9000 ms and writes /work/daemon.txt; parent prints and exits after 750 ms | status=ok, stdout="PARENT_DONE\n", run time far below 9000 ms, no daemon.txt artifact |
| `file_size_limit` | budget | Write 10000 bytes to /work/big.bin with file_bytes=4096 | big.bin artifact is exactly 4096 bytes; write beyond the cap fails (EFBIG or SIGXFSZ), never reports success |
| `output_capture_bounded` | budget | Write 5000 bytes to stdout and 3000 bytes to stderr with output_bytes=1024 | status=ok; stdout=1024 A's, stderr=1024 B's, both truncation flags true |

## Notes and threat-model caveats

- EMULATION-ADAPTED RUN: --emulation-scale=15 is active. This is NOT the standard security suite; see the emulation section for the exact adaptations.
- Each case executes real untrusted code inside a sandbox started by the engine under test; all verdicts come from the structured sandbox result.
- Skipped cases are not counted as passed. Cases marked cgroup are skipped when the daemon reports rlimit fallback, because precise PIDs/memory enforcement requires cgroup v2.
- Mayfly isolates with Linux namespaces, seccomp-bpf, pivot_root, capability dropping and cgroup v2 on the shared host kernel; it is not a hardware virtual machine.
- Environment: QEMU 10.1.5 full-system emulation (TCG, virt machine, -cpu max, 2 vCPU, 1 GiB RAM) booting Alpine Linux 3.25.1 aarch64 virt ISO; emulated aarch64 on an x86_64 WSL2 host, NOT native arm64 hardware or bare metal.
- Invocation: mayfly security-test --local --emulation-scale=15 --quiet with --json-out/--md-out inside the live VM (root, cgroup2 at /sys/fs/cgroup); outputs uploaded verbatim over QEMU user-mode networking.
- Adaptation: --emulation-scale=15 scales wall-clock timeouts and CPU budgets, timing assertions (wall/CPU thresholds and the background-process run-time check), and timing-dependent payload sleeps 15x. Memory, PID, file-size and output-size caps and all non-timing assertions are unchanged. This is a supplementary emulation-adapted run, NOT the standard 43-case security proof.
- Environment adaptation: Python stdlib bytecode (.pyc) in the guest rootfs was precompiled with chroot /root/.mayfly/rootfs /usr/bin/python3 -m compileall -q -j 2 /usr/lib/python3.14 before the suite so timing cases reach their intended payloads under TCG; Alpine package versions are unchanged.
