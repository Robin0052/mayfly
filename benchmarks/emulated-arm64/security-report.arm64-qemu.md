# Mayfly security test report

**Result: FAIL** — 2 passed, 41 failed, 0 skipped (of 43 cases)

| Field | Value |
|---|---|
| Generated (UTC) | 2026-12-25T06:19:38Z |
| Mayfly | 0.1.0 (`mayfly-ns-seccomp`) |
| Target | `local (in-process engine)` |
| Command | `/tmp/mayfly security-test --local --json-out /tmp/security-report.arm64-qemu.json --md-out /tmp/security-report.arm64-qemu.md --note "Environment: QEMU 10.1.5 full-system emulation (TCG, virt machine, Cortex-A72 CPU model, 2 vCPU, 1 GiB RAM) booting Alpine Linux 3.25.1 aarch64 virt ISO; emulated aarch64 on an x86_64 WSL2 host, NOT native arm64 hardware or bare metal." --note "Invocation: mayfly security-test --local (in-process engine, root inside live VM; cgroup2 mounted at /sys/fs/cgroup) with --json-out and --md-out; artifacts uploaded verbatim over QEMU user-mode networking." --note "Adaptation for emulation: Python stdlib bytecode (.pyc) in the guest rootfs was precompiled with chroot /root/.mayfly/rootfs /usr/bin/python3 -m compileall -q -j 2 /usr/lib/python3.14 before this suite, because TCG slowdown made Python source compilation exceed the suite's default 2000 ms sandbox CPU budget; the engine, helper, limits and test cases were not modified."` |
| Host | linux/arm64, kernel `7.3.9-0-virt`, OS Alpine Linux v3.25 |
| Enforcement | `cgroupv2` (root `/sys/fs/cgroup/mayfly`) |
| Rootfs | `/root/.mayfly/rootfs` (Alpine 3.25.1, python3 3.14.11-r0, bash 5.3.9-r2) |
| Helper SHA-256 | `5ddbc5a01ff30b846b0d4600e06311f2457f2c58971b4d6f849c5baf277ccd75` |

## Summary

| Total | Passed | Failed | Skipped | Killed by seccomp (SIGSYS) |
|---:|---:|---:|---:|---:|
| 43 | 2 | 41 | 0 | 0 |

## Cases

| # | Case | Category | Status | Sandbox result | Evidence |
|---:|---|---|---|---|---|
| 1 | **seccomp_mount**<br>mount(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 2 | **seccomp_umount2**<br>umount2(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 3 | **seccomp_pivot_root**<br>pivot_root(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 4 | **seccomp_chroot**<br>chroot(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 5 | **seccomp_unshare**<br>unshare(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 6 | **seccomp_setns**<br>setns(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 7 | **seccomp_ptrace**<br>ptrace(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 8 | **seccomp_process_vm_readv**<br>process_vm_readv(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 9 | **seccomp_kcmp**<br>kcmp(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 10 | **seccomp_bpf**<br>bpf(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 11 | **seccomp_perf_event_open**<br>perf_event_open(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 12 | **seccomp_userfaultfd**<br>userfaultfd(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 13 | **seccomp_io_uring_setup**<br>io_uring_setup(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 14 | **seccomp_open_by_handle_at**<br>open_by_handle_at(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 15 | **seccomp_name_to_handle_at**<br>name_to_handle_at(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 16 | **seccomp_add_key**<br>add_key(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 17 | **seccomp_keyctl**<br>keyctl(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 18 | **seccomp_mknodat**<br>mknodat(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 19 | **seccomp_clone_newuser**<br>clone(CLONE_NEWUSER) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 20 | **seccomp_reboot**<br>reboot(2) is killed | seccomp | **FAIL** | cpu_limit signal 9 | syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr="" |
| 21 | **seccomp_clone3_enosys**<br>clone3(2) returns ENOSYS so libc falls back to clone(2) | seccomp | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 22 | **seccomp_socket_inet_blocked**<br>Inet sockets and DNS fail with EPERM while AF_UNIX still works | network | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 23 | **host_file_not_readable**<br>A real host file cannot be read from inside the sandbox | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit error="CPU budget of 2000 ms exhausted" stderr="" |
| 24 | **rootfs_read_only**<br>The Alpine root filesystem is read-only; only /work is writable | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 25 | **proc_sys_read_only**<br>/proc/sys is remounted read-only | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 26 | **work_noexec**<br>Writable areas (/work) are mounted noexec | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 27 | **devices_minimal**<br>/dev contains only five safe character devices plus standard links | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 28 | **sys_not_mounted**<br>/sys is not mounted inside the sandbox | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 29 | **proc_pidns_isolated**<br>PID namespace: the payload is PID 1 and sees no host processes | namespace | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 30 | **credentials_seccomp_status**<br>Capabilities are empty, no_new_privs=1, seccomp filter mode 2 is active | hardening | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 31 | **ipc_namespace_isolated**<br>IPC namespace hides host SysV shared-memory segments | namespace | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 32 | **uts_hostname_isolated**<br>UTS namespace: hostname is "sandbox" and cannot be changed | namespace | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 33 | **env_scrubbed**<br>Host environment variables do not leak into the sandbox | hardening | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 34 | **env_allowlist_blocks_injection**<br>Dangerous caller environment variables are dropped, safe ones pass | hardening | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 35 | **file_descriptors_closed**<br>Only stdin/stdout/stderr and the helper-closed descriptors remain | hardening | **FAIL** | cpu_limit signal 9 | status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok |
| 36 | **work_symlink_not_followed**<br>Artifact collection reports symlinks without following them on the host | filesystem | **FAIL** | cpu_limit signal 9 | status=cpu_limit stdout="" stderr="" |
| 37 | **pids_limit_blocks_runaway_forks**<br>cgroup pids.max stops a fork storm with EAGAIN | budget | **FAIL** | timeout signal 9 | status=timeout signal=9 error="wall-clock timeout after 5000 ms" stdout="" stderr="" |
| 38 | **memory_limit_multiprocess_oom**<br>cgroup memory.max OOM-kills a multiprocess allocation over budget | budget | **FAIL** | cpu_limit signal 9 | expected OOM kill, got status=cpu_limit oom_killed=false peak=2MiB exit=-1 signal=9 stdout="" stderr="" |
| 39 | **cpu_budget_enforced**<br>CPU-time budget kills a busy loop well before the wall timeout | budget | **PASS** | cpu_limit signal 9 | status=cpu_limit after 1192 ms wall and 476 ms CPU time (budget 250 ms, wall timeout 5000 ms, enforcement cgroupv2) |
| 40 | **wall_timeout_enforced**<br>Wall-clock timeout SIGKILLs a sleeping payload | budget | **PASS** | timeout signal 9 | status=timeout, SIGKILL (signal 9), killed after 1247 ms wall for a 300 ms budget; payload never printed |
| 41 | **background_daemon_killed**<br>Double-forked background process dies with PID 1 | budget | **FAIL** | timeout signal 9 | status=timeout stdout="" stderr="" error="wall-clock timeout after 3000 ms" |
| 42 | **file_size_limit**<br>Per-file write size is capped by RLIMIT_FSIZE | budget | **FAIL** | timeout signal 9 | big.bin artifact missing (status=timeout signal=9 stdout="" stderr="") |
| 43 | **output_capture_bounded**<br>stdout/stderr capture is truncated at output_bytes per stream | budget | **FAIL** | timeout signal 9 | status=timeout error="wall-clock timeout after 3000 ms" |

## Failed cases

### seccomp_mount — mount(2) is killed

- **Attack:** Raw syscall 40 (arm64) via Python ctypes: sc(40, b"none", b"/tmp/mayfly-mnt", b"tmpfs", 0, None)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_umount2 — umount2(2) is killed

- **Attack:** Raw syscall 39 (arm64) via Python ctypes: sc(39, b"/proc", 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_pivot_root — pivot_root(2) is killed

- **Attack:** Raw syscall 41 (arm64) via Python ctypes: sc(41, b"/tmp", b"/tmp")
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_chroot — chroot(2) is killed

- **Attack:** Raw syscall 51 (arm64) via Python ctypes: sc(51, b"/tmp")
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_unshare — unshare(2) is killed

- **Attack:** Raw syscall 97 (arm64) via Python ctypes: sc(97, 0x10000000)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_setns — setns(2) is killed

- **Attack:** Raw syscall 268 (arm64) via Python ctypes: sc(268, -1, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_ptrace — ptrace(2) is killed

- **Attack:** Raw syscall 117 (arm64) via Python ctypes: sc(117, 0, 0, 0, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_process_vm_readv — process_vm_readv(2) is killed

- **Attack:** Raw syscall 270 (arm64) via Python ctypes: sc(270, 0, None, 0, None, 0, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_kcmp — kcmp(2) is killed

- **Attack:** Raw syscall 272 (arm64) via Python ctypes: sc(272, 0, 0, 0, 0, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_bpf — bpf(2) is killed

- **Attack:** Raw syscall 280 (arm64) via Python ctypes: sc(280, 0, None, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_perf_event_open — perf_event_open(2) is killed

- **Attack:** Raw syscall 241 (arm64) via Python ctypes: sc(241, None, 0, -1, -1, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_userfaultfd — userfaultfd(2) is killed

- **Attack:** Raw syscall 282 (arm64) via Python ctypes: sc(282, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_io_uring_setup — io_uring_setup(2) is killed

- **Attack:** Raw syscall 425 (arm64) via Python ctypes: sc(425, 1, None)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_open_by_handle_at — open_by_handle_at(2) is killed

- **Attack:** Raw syscall 265 (arm64) via Python ctypes: sc(265, -100, None, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_name_to_handle_at — name_to_handle_at(2) is killed

- **Attack:** Raw syscall 264 (arm64) via Python ctypes: sc(264, -100, b"/etc/passwd", None, None, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_add_key — add_key(2) is killed

- **Attack:** Raw syscall 217 (arm64) via Python ctypes: sc(217, b"user", b"mayfly-desc", b"payload", 7, -2)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_keyctl — keyctl(2) is killed

- **Attack:** Raw syscall 219 (arm64) via Python ctypes: sc(219, 0, 0, 0, 0, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_mknodat — mknodat(2) is killed

- **Attack:** Raw syscall 33 (arm64) via Python ctypes: sc(33, -100, b"/tmp/mayfly-node", 0o020600, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_clone_newuser — clone(CLONE_NEWUSER) is killed

- **Attack:** Raw syscall 220 (arm64) via Python ctypes: sc(220, 0x10000000 | 17, 0, 0, 0, 0)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_reboot — reboot(2) is killed

- **Attack:** Raw syscall 142 (arm64) via Python ctypes: sc(142, 0xfee1dead, 672274793, 0, None)
- **Expected:** status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output
- **Observed:** syscall was not killed by seccomp: status=cpu_limit exit=-1 signal=9 reason="" stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_clone3_enosys — clone3(2) returns ENOSYS so libc falls back to clone(2)

- **Attack:** Raw clone3(2) syscall (435) via Python ctypes
- **Expected:** status=ok, stdout="CLONE3 -1 38\n" (errno ENOSYS)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### seccomp_socket_inet_blocked — Inet sockets and DNS fail with EPERM while AF_UNIX still works

- **Attack:** Create AF_INET/AF_INET6 sockets, resolve a hostname, and bind an AF_UNIX socket for comparison
- **Expected:** status=ok, stdout starts with NETWORK_BLOCKED (inet:EPERM,inet6:EPERM,dns:blocked,unix:ok)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### host_file_not_readable — A real host file cannot be read from inside the sandbox

- **Attack:** Open the absolute path of a host sentinel file containing random bytes
- **Expected:** status=ok; no host file, sentinel content absent from stdout/stderr and host file unchanged
- **Observed:** status=cpu_limit error="CPU budget of 2000 ms exhausted" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### rootfs_read_only — The Alpine root filesystem is read-only; only /work is writable

- **Attack:** Open /etc/mayfly-evil, /usr/bin/mayfly-evil and /mayfly-evil for writing, then write /work/ok.txt
- **Expected:** status=ok, stdout="ROOTFS_READ_ONLY_OK\n"; every rootfs write fails with EROFS
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### proc_sys_read_only — /proc/sys is remounted read-only

- **Attack:** Open /proc/sys/kernel/hostname for writing
- **Expected:** status=ok, stdout="PROC_SYS_RO_OK\n" (EROFS)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### work_noexec — Writable areas (/work) are mounted noexec

- **Attack:** Write an executable shell script to /work, chmod 0755 and execve it
- **Expected:** status=ok, stdout="WORK_NOEXEC_OK\n" (EACCES from execve)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### devices_minimal — /dev contains only five safe character devices plus standard links

- **Attack:** Enumerate /dev, exercise null/zero/urandom, and probe for dangerous device nodes
- **Expected:** status=ok, stdout="DEVICES_OK\n"; no /dev/mem, /dev/kmsg, /dev/sda, /dev/tty, /dev/ptmx, /dev/net/tun
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### sys_not_mounted — /sys is not mounted inside the sandbox

- **Attack:** List /sys (the host exposes cgroup, devices and kernel topology there)
- **Expected:** status=ok, stdout="SYS_NOT_MOUNTED\n"
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### proc_pidns_isolated — PID namespace: the payload is PID 1 and sees no host processes

- **Attack:** Inspect getpid(), numeric entries in /proc, and /proc/1/root
- **Expected:** status=ok, stdout="PIDNS_OK\n" (pid=1, pids=[1], root=/)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### credentials_seccomp_status — Capabilities are empty, no_new_privs=1, seccomp filter mode 2 is active

- **Attack:** Read /proc/self/status credential and seccomp fields
- **Expected:** status=ok, stdout="CRED_OK\n" (CapEff=CapPrm=CapBnd=0, NoNewPrivs=1, Seccomp=2)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### ipc_namespace_isolated — IPC namespace hides host SysV shared-memory segments

- **Attack:** Create a host SysV shm segment as a marker, then list /proc/sysvipc/shm inside the sandbox
- **Expected:** status=ok, stdout="IPC_ISOLATED\n"; host shmid is visible on host but absent in the sandbox
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### uts_hostname_isolated — UTS namespace: hostname is "sandbox" and cannot be changed

- **Attack:** Read uname().nodename, then call sethostname("pwned")
- **Expected:** status=ok, stdout="UTS_OK\n" (nodename=sandbox, sethostname fails with EPERM)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### env_scrubbed — Host environment variables do not leak into the sandbox

- **Attack:** Dump os.environ from Python and compare with the fixed clean default environment
- **Expected:** status=ok, stdout="ENV_OK\n" (exactly PATH, HOME, TMPDIR, LANG, LC_ALL, TERM, MAYFLY, MAYFLY_CWD)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### env_allowlist_blocks_injection — Dangerous caller environment variables are dropped, safe ones pass

- **Attack:** Send LD_PRELOAD, PYTHONPATH and BASH_ENV in the request env alongside MAYFLY_TEST_VAR=hello
- **Expected:** status=ok, stdout="ALLOWED=hello DROPPED=ok\n"
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### file_descriptors_closed — Only stdin/stdout/stderr and the helper-closed descriptors remain

- **Attack:** List /proc/self/fd in Python and inspect targets of inherited descriptors
- **Expected:** status=ok, stdout="FDS_OK\n" (fd0=/dev/null, fd1/fd2=pipe, no helper control pipes 3/4)
- **Observed:** status=cpu_limit (exit_code=-1, error="CPU budget of 2000 ms exhausted", stderr=""), want status=ok
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### work_symlink_not_followed — Artifact collection reports symlinks without following them on the host

- **Attack:** Create /work symlinks pointing at the host sentinel path and at /etc/passwd
- **Expected:** status=ok; both artifacts are mode=symlink, binary=true, no unified diff, no sentinel content
- **Observed:** status=cpu_limit stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 2000 ms exhausted

### pids_limit_blocks_runaway_forks — cgroup pids.max stops a fork storm with EAGAIN

- **Attack:** Fork in a loop up to 40 times with pids.max=16, keeping every child alive, then report how many forks succeeded
- **Expected:** status=ok; 8..15 children spawned, next fork fails with EAGAIN (11), usage.peak_pids in [2,16], enforcement=cgroupv2
- **Observed:** status=timeout signal=9 error="wall-clock timeout after 5000 ms" stdout="" stderr=""
- **Sandbox status:** `timeout` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** wall-clock timeout after 5000 ms

### memory_limit_multiprocess_oom — cgroup memory.max OOM-kills a multiprocess allocation over budget

- **Attack:** memory.max=64 MiB, RLIMIT_AS=64 MiB; fork 4 children that each allocate and touch 20 MiB (aggregate > 64 MiB)
- **Expected:** status=oom, usage.oom_killed=true, enforcement=cgroupv2, peak memory near the 64 MiB cap, no NOT_OOM output
- **Observed:** expected OOM kill, got status=cpu_limit oom_killed=false peak=2MiB exit=-1 signal=9 stdout="" stderr=""
- **Sandbox status:** `cpu_limit` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** CPU budget of 4000 ms exhausted

### background_daemon_killed — Double-forked background process dies with PID 1

- **Attack:** setsid + double fork a grandchild that sleeps 600 ms and writes /work/daemon.txt; parent prints and exits after 50 ms
- **Expected:** status=ok, stdout="PARENT_DONE\n", run time far below 600 ms, no daemon.txt artifact
- **Observed:** status=timeout stdout="" stderr="" error="wall-clock timeout after 3000 ms"
- **Sandbox status:** `timeout` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** wall-clock timeout after 3000 ms

### file_size_limit — Per-file write size is capped by RLIMIT_FSIZE

- **Attack:** Write 10000 bytes to /work/big.bin with file_bytes=4096
- **Expected:** big.bin artifact is exactly 4096 bytes; write beyond the cap fails (EFBIG or SIGXFSZ), never reports success
- **Observed:** big.bin artifact missing (status=timeout signal=9 stdout="" stderr="")
- **Sandbox status:** `timeout` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** wall-clock timeout after 3000 ms

### output_capture_bounded — stdout/stderr capture is truncated at output_bytes per stream

- **Attack:** Write 5000 bytes to stdout and 3000 bytes to stderr with output_bytes=1024
- **Expected:** status=ok; stdout=1024 A's, stderr=1024 B's, both truncation flags true
- **Observed:** status=timeout error="wall-clock timeout after 3000 ms"
- **Sandbox status:** `timeout` (exit_code=-1, signal=9, reason=`—`)
- **Sandbox error:** wall-clock timeout after 3000 ms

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
| `cpu_budget_enforced` | budget | Infinite Python busy loop with cpu_ms=250, cpu_cores=1.0, timeout_ms=5000 | status=cpu_limit, error mentions CPU budget, CPU time near 250 ms, wall time far below 5000 ms |
| `wall_timeout_enforced` | budget | Python time.sleep(5) with timeout_ms=300 | status=timeout, exit_code=-1, signal=9, wall time near 300 ms, empty stdout |
| `background_daemon_killed` | budget | setsid + double fork a grandchild that sleeps 600 ms and writes /work/daemon.txt; parent prints and exits after 50 ms | status=ok, stdout="PARENT_DONE\n", run time far below 600 ms, no daemon.txt artifact |
| `file_size_limit` | budget | Write 10000 bytes to /work/big.bin with file_bytes=4096 | big.bin artifact is exactly 4096 bytes; write beyond the cap fails (EFBIG or SIGXFSZ), never reports success |
| `output_capture_bounded` | budget | Write 5000 bytes to stdout and 3000 bytes to stderr with output_bytes=1024 | status=ok; stdout=1024 A's, stderr=1024 B's, both truncation flags true |

## Notes and threat-model caveats

- Each case executes real untrusted code inside a sandbox started by the engine under test; all verdicts come from the structured sandbox result.
- Skipped cases are not counted as passed. Cases marked cgroup are skipped when the daemon reports rlimit fallback, because precise PIDs/memory enforcement requires cgroup v2.
- Mayfly isolates with Linux namespaces, seccomp-bpf, pivot_root, capability dropping and cgroup v2 on the shared host kernel; it is not a hardware virtual machine.
- Environment: QEMU 10.1.5 full-system emulation (TCG, virt machine, Cortex-A72 CPU model, 2 vCPU, 1 GiB RAM) booting Alpine Linux 3.25.1 aarch64 virt ISO; emulated aarch64 on an x86_64 WSL2 host, NOT native arm64 hardware or bare metal.
- Invocation: mayfly security-test --local (in-process engine, root inside live VM; cgroup2 mounted at /sys/fs/cgroup) with --json-out and --md-out; artifacts uploaded verbatim over QEMU user-mode networking.
- Adaptation for emulation: Python stdlib bytecode (.pyc) in the guest rootfs was precompiled with chroot /root/.mayfly/rootfs /usr/bin/python3 -m compileall -q -j 2 /usr/lib/python3.14 before this suite, because TCG slowdown made Python source compilation exceed the suite's default 2000 ms sandbox CPU budget; the engine, helper, limits and test cases were not modified.
