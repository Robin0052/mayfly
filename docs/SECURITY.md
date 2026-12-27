# Mayfly security model

Mayfly's engine is named **`mayfly-ns-seccomp`** because that is what it is: a
Linux process sandbox built from namespaces, a read-only root filesystem,
dropped privileges, seccomp-bpf, and per-sandbox cgroup v2 budgets. It is
**not** a virtual machine, a unikernel, gVisor, or a hardware isolation
boundary. Sandboxes share the host kernel, so the host kernel (and, for the
recorded proof runs, the WSL2 hypervisor and Windows host beneath it) is part
of the trusted computing base.

This document states what Mayfly defends against, how each layer works, what
the 43-case adversarial suite actually checks, and what remains out of scope.
Final evidence is in [`../benchmarks/results/`](../benchmarks/results/) and is
explained in [PROOF.md](PROOF.md).

## 1. Threat model

### Protected assets

- Host files, processes, kernel interfaces and credentials.
- Other sandboxes running under the same daemon (or other daemons on the same
  host).
- The host network: LAN, internet, loopback services and DNS.
- The daemon process, its run directory, and the configured root filesystem.
- Host availability, within the configured per-sandbox budgets and daemon
  concurrency limit.
- Caller-supplied environment and files: data should not leak between requests
  or from the host into a request.

### Adversary assumed

The payload is **untrusted**: whoever writes the Python or Bash snippet (or
explicit argv) is assumed to know how Mayfly is built, where host files live,
and to try raw syscalls via `ctypes`, `/proc` snooping, fork storms, memory
bombs, symlink tricks, descriptor probing, environment injection and network
access attempts. The test suite executes real payloads of this kind.

### Trusted components

- The host kernel and hardware (including the WSL2 kernel/VM and Windows host
  in the recorded environment).
- The `mayfly` binary, its embedded `mayfly-init` helper and the Go toolchain
  that built them.
- The root filesystem Mayfly is pointed at (see
  [Rootfs bootstrap and supply chain](#5-rootfs-bootstrap-and-supply-chain)).
- The operator/caller allowed to submit requests and read results. Mayfly
  validates requests to keep the daemon safe, but it does not treat the caller
  as an adversary: anyone who can reach the API can run payloads (see
  [API exposure](#6-api-exposure-and-daemon-hardening)).
- At setup time only: the configured Alpine mirror over its transport.

If the host kernel, the daemon binary, or a host user who can modify the run
directory or rootfs is compromised, the sandbox boundary should be assumed
broken.

### In scope and tested

- Reading or modifying host files, the read-only rootfs, `/proc/sys`, or
  escaping via `mount`, `pivot_root`, `chroot`, namespaces or `ptrace`.
- Creating nested user namespaces or joining host namespaces.
- Network egress (TCP/UDP, DNS) and non-`AF_UNIX` sockets.
- Cross-sandbox and host visibility through PID, IPC, UTS namespaces, `/sys`,
  `/dev`, `/proc` and file descriptors.
- Capability retention, privilege regain via setuid/file capabilities,
  environment injection (`LD_PRELOAD`, `PYTHONPATH`, `BASH_ENV`, ...), and host
  environment leakage.
- Symlink attacks during `/work` artifact collection.
- Resource abuse: fork storms, multiprocess memory bombs, CPU burn, wall-clock
  hangs, double-forked background daemons, oversized files and unbounded
  output.

### Explicitly out of scope

- Kernel vulnerabilities, seccomp-bpf bypasses, namespace/mount bugs and
  speculative-execution or cache side channels.
- Physical, firmware, hypervisor or Windows-host attacks.
- Denial of service against the host or daemon by a caller allowed to submit
  unbounded work, or by a payload exhausting resources that the per-sandbox
  budgets permit (see [Limitations](#9-limitations-and-non-claims)).
- A malicious Alpine mirror or tampered rootfs; API authentication,
  authorization and multi-tenancy; hostile local users who can already read
  the daemon's state directory.

## 2. Isolation implementation

The daemon is a Go process. For each request it clones the static C helper
`mayfly-init` (built from [`helper/init.c`](../helper/init.c), embedded for
`amd64` and `arm64`) into fresh namespaces and speaks a one-byte handshake on
private pipes.

### 2.1 Namespaces and identity

`exec.Cmd.SysProcAttr` sets:

- `CLONE_NEWUSER | CLONE_NEWNS | CLONE_NEWPID | CLONE_NEWNET | CLONE_NEWIPC |
  CLONE_NEWUTS`.
- UID map `{0 -> invoking UID, size 1}` and GID map `{0 -> invoking GID, size
  1}`, with `GidMappingsEnableSetgroups = false` (`setgroups` denied).

Consequences: the payload runs as UID/GID 0 only inside its own user
namespace; it has no capabilities over host resources and no path to gain
them. Because the user namespace exists even when the daemon runs as root,
the sandbox is never host root. There is no cgroup namespace; cgroupfs is not
visible inside the sandbox because `/sys` is not mounted.

### 2.2 Helper setup and handshake

In order, before any payload code runs, `mayfly-init` (PID 1 in the new PID
namespace) does:

1. `PR_SET_PDEATHSIG = SIGKILL` (and exits 125 if already reparented to PID 1
   outside, i.e. the daemon died), `umask(022)`, closes fds `5..255`.
2. Sets `PR_SET_CHILD_SUBREAPER`, calls `sethostname("sandbox")`, makes the
   mount tree private, assembles and pivots into the new root (section 2.3).
3. Applies rlimits (section 2.4), clears supplementary groups and all
   capabilities (section 2.4).
4. Sets `no_new_privs=1` and `PR_SET_DUMPABLE=0`, then installs the
   seccomp-bpf filter (section 2.5).
5. Writes `R` on the READY pipe. The parent now creates/attaches the sandbox
   cgroup while the helper is blocked (section 3). Only after the cgroup is
   armed does the parent send `G`; the helper replies `X`, closes the control
   descriptors and `execvp`s the payload.

Any setup failure prints `mayfly-init: ...` on stderr and exits 125 before
`R`. The daemon classifies that as `status: "internal_error"`, never as a
payload result. Setup has its own 5 s timeout; a helper that does not report
READY in time is killed. The payload's wall-clock budget starts only when the
payload is released (`G`).

### 2.3 Filesystem

All mounts are made in a private mount namespace (`mount(NULL, "/", NULL,
MS_REC|MS_PRIVATE, NULL)`), then `pivot_root` switches to the new root and the
old root is detached with `umount2(..., MNT_DETACH)`; the process then `chdir`s
to `/work`. The resulting view:

| Path | Source / options | Notes |
|---|---|---|
| `/` | Alpine rootfs bind-mounted `MS_RDONLY \| MS_NOSUID \| MS_NODEV` | Writes fail with `EROFS`; no setuid binaries take effect; no device nodes can be used from it |
| `/work` | Host-backed per-sandbox directory, bind-mounted `MS_NOSUID \| MS_NODEV \| MS_NOEXEC` | Only writable persistent area; seeded files; scanned for artifact diffs, then deleted |
| `/tmp` | Fresh tmpfs, `MS_NOSUID \| MS_NODEV \| MS_NOEXEC`, `mode=1777`, `size=tmpfs_mb`, `nr_inodes=4096` | Charged to the sandbox's memory cgroup when cgroup v2 is active |
| `/run` | Fresh tmpfs, 1 MiB, `MS_NOSUID \| MS_NODEV \| MS_NOEXEC` | Not backed by host `/run` |
| `/dev` | Fresh tmpfs (1 MiB, `MS_NOSUID`) containing only `null`, `zero`, `full`, `random`, `urandom` plus `fd`, `stdin`, `stdout`, `stderr` symlinks to `/proc/self/fd/...` | No `/dev/mem`, `/dev/kmsg`, disks, TTYs, `/dev/net/tun`, etc. |
| `/dev/shm` | Fresh tmpfs, `size = max(tmpfs_mb/4, 64 KiB)`, `nr_inodes=1024`, `MS_NOSUID \| MS_NODEV \| MS_NOEXEC` | Isolated shared memory |
| `/proc` | Fresh procfs for the new PID namespace, `MS_NOSUID \| MS_NODEV \| MS_NOEXEC` | Shows only the sandbox's processes |
| `/proc/sys` | Bind-remounted `MS_RDONLY \| MS_NOSUID \| MS_NODEV \| MS_NOEXEC` | Defense in depth; writes fail |
| `/sys` | Not mounted | Host topology, cgroupfs and devices are absent |
| `/.mayfly-putold` | Old root, detached during setup | Not reachable after `pivot_root` |

The host rootfs is never writable from a sandbox, and `/work` is unique per
sandbox (`<run-dir>/sb-<random-id>/work`, run dir mode `0700`). Ephemeral
sandbox directories are removed after every run; at startup the engine also
removes stale `sb-*` directories left by a previous crash.

### 2.4 Privileges, rlimits and descriptors

- **Capabilities:** supplementary groups cleared (best effort; gid map denies
  `setgroups`), bounding set dropped for capabilities 0–63 (where the kernel
  permits), and `capset` clears effective/permitted/inheritable sets.
- **No privilege regain:** `PR_SET_NO_NEW_PRIVS=1` is set before seccomp and
  left set across `execve`; setuid/setgid/file capabilities cannot elevate.
  `PR_SET_DUMPABLE=0` blocks same-UID `ptrace` and `/proc/pid` memory access
  from outside, which seccomp also blocks.
- **Rlimits (defense in depth in all modes; primary in fallback mode):**
  `RLIMIT_CORE=0`, `RLIMIT_AS=memory_mb`, `RLIMIT_FSIZE=file_bytes`,
  `RLIMIT_NOFILE=256`, `RLIMIT_MEMLOCK=0`, `RLIMIT_CPU` derived from `cpu_ms`,
  `RLIMIT_STACK=8 MiB`. `RLIMIT_NPROC=pids` is set only in rlimit fallback
  mode; when cgroup v2 is active, `pids.max` is the intended limiter and
  `RLIMIT_NPROC` is deliberately not set (see section 3).
- **Descriptors:** the helper closes fds 5–255 at startup and closes its two
  control descriptors before `execvp`. The payload inherits only stdin (seeded
  from the request or `/dev/null`), stdout and stderr (pipes captured by the
  daemon with bounded buffers). No daemon sockets, files or cgroup descriptors
  are inherited.
- **Environment:** the host environment is never copied. The payload gets a
  fixed clean environment (`PATH`, `HOME=/tmp`, `TMPDIR=/tmp`, `LANG=C.UTF-8`,
  `LC_ALL=C.UTF-8`, `TERM=dumb`, `MAYFLY=1`, `MAYFLY_CWD=/work`) plus
  caller-supplied entries, except that loader/interpreter injection variables
  (`LD_PRELOAD`, `LD_LIBRARY_PATH`, `LD_AUDIT`, `BASH_ENV`, `ENV`, `PYTHONPATH`,
  `PYTHONHOME`, `PYTHONSTARTUP`, `PYTHONINSPECT`, `GCONV_PATH`, `LOCPATH`,
  `HOSTALIASES`) are silently dropped. Variable names must be valid shell
  identifiers and values cannot contain NUL; total size is capped at 64 KiB.

### 2.5 Seccomp-bpf filter

The filter is installed with `prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, ...)`
after `no_new_privs`; it is inherited across `execve`, `fork` and `clone`.
Policy:

- **ABI check:** any syscall whose `seccomp_data.arch` is not the native
  architecture is killed (`SECCOMP_RET_KILL_PROCESS`). On x86-64, syscall
  numbers `>= 0x40000000` (x32) are killed.
- **Deny-list (kill on sight):** mount/namespace primitives (`mount`,
  `umount2`, `pivot_root`, `chroot`, `unshare`, `setns`, `open_tree`,
  `move_mount`, `fsopen`, `fsconfig`, `fsmount`, `fspick`, `mount_setattr`);
  cross-process inspection (`ptrace`, `process_vm_readv`, `process_vm_writev`,
  `kcmp`, `pidfd_getfd`); kernel attack-surface syscalls (`bpf`,
  `perf_event_open`, `userfaultfd`, `io_uring_setup`, `io_uring_enter`,
  `io_uring_register`, `open_by_handle_at`, `name_to_handle_at`, `fanotify_*`,
  keyrings `add_key`/`request_key`/`keyctl`); module/kexec/reboot/swap/acct
  (`init_module`, `finit_module`, `delete_module`, `kexec_load`,
  `kexec_file_load`, `reboot`, `swapon`, `swapoff`, `acct`); time and logging
  (`settimeofday`, `clock_settime`, `adjtimex`, `clock_adjtime`, `syslog`);
  I/O privilege and legacy interfaces (`iopl`, `ioperm`, `modify_ldt`,
  `lookup_dcookie`, `quotactl`, `nfsservctl`, `mknod`, `mknodat`, `uselib`,
  `ustat`, `sysfs`, `_sysctl`, `personality`, `setdomainname`, and assorted
  obsolete syscalls such as `vm86`, `create_module`, `afs_syscall`).
  The actual list is the `kill_syscalls[]` array in `helper/init.c`; it is
  compiled per architecture with `#ifdef SYS_*` guards. A killed process
  receives `SIGSYS` (signal 31), exits with no result, and the daemon reports
  `status: "blocked"`, `exit_code: -1`, `signal: 31`,
  `reason: "seccomp"`.
- **`socket(2)`:** only `AF_UNIX` is allowed. Every other family returns
  `EPERM` (`SECCOMP_RET_ERRNO`). This is defense in depth on top of the empty
  network namespace. `socketpair(2)` is not family-filtered and does not
  create `AF_INET`/`AF_INET6` sockets, but it is a gap a strict allow-list
  would close. Abstract UNIX sockets are scoped to the network namespace.
- **`clone3(2)`:** returns `ENOSYS` so libc falls back to `clone(2)`, whose
  flags argument can be inspected; `clone3` flags live behind a user pointer
  and cannot be filtered safely in classic BPF.
- **`clone(2)`:** ordinary process/thread creation is allowed, but if any
  namespace flag (`CLONE_NEWNS`, `CLONE_NEWCGROUP`, `CLONE_NEWUTS`,
  `CLONE_NEWIPC`, `CLONE_NEWUSER`, `CLONE_NEWPID`, `CLONE_NEWNET`,
  `CLONE_NEWTIME`) is present the process is killed.
- Everything else returns `SECCOMP_RET_ALLOW`.

**This is a deny-list with a few argument checks, not a syscall allow-list.**
Most of the kernel's syscall surface remains reachable by untrusted code.
The design relies on namespaces, dropped capabilities, `no_new_privs` and the
read-only root as the primary boundary, with seccomp as defense in depth and
as an explicit, observable failure mode for high-risk primitives. The filter
is limited to 512 BPF instructions (the helper refuses to start if exceeded).
A kernel vulnerability reachable through an allowed syscall is not mitigated
by this filter.

### 2.6 Network namespace

`CLONE_NEWNET` gives each sandbox a fresh network namespace with no
interfaces configured, loopback down, and no routes. Combined with seccomp's
`AF_UNIX`-only socket rule, TCP/UDP connections (including to host loopback),
raw sockets, packet sockets, netlink and DNS resolution all fail.
`AF_UNIX` remains available for local IPC within the sandbox's own filesystem
and namespace.

### 2.7 Process lifetime and cleanup

- `mayfly-init` is PID 1 and a child subreaper. When the payload exits or is
  killed, PID 1 exits, and the kernel kills every remaining process in that
  PID namespace. A double-forked `setsid()` grandchild cannot outlive it (test
  41).
- On wall timeout, CPU-budget exhaustion, cancellation or cleanup, the daemon
  SIGKILLs the helper process and, when cgroup v2 is active, writes
  `cgroup.kill` (falling back to SIGKILLing every PID in `cgroup.procs`), then
  closes and removes the leaf cgroup. A sandbox cannot leave background
  processes behind to race artifact collection or the next request.
- Artifact diffing runs after the sandbox tree is dead and before the
  workspace is deleted. `/work` artifact collection reads regular files only,
  never follows symlinks, computes SHA-256 for every reported file, caps the
  number of reported artifacts (256), inlines diffs only for text files up to
  1 MiB (16 KiB diff cap), and reports other entry types as metadata.
- Shutting down the daemon cancels the base request context, which kills
  in-flight sandboxes and queued waiters, then removes the Unix socket.

## 3. Resource budgets and enforcement modes

Each request carries limits validated in `internal/model` (zero means default;
out-of-range is rejected, never clamped). The full defaults and ranges are in
[README.md](../README.md#limits-and-timeout-semantics).

### cgroup v2 mode (intended)

At startup the engine looks for cgroup v2 with the `cpu`, `memory` and `pids`
controllers available. As root it uses `/sys/fs/cgroup/mayfly` (or an explicit
`--cgroup-root`); as an unprivileged user it tries standard systemd user-slice
delegation paths or an explicit `--cgroup-root`, and otherwise falls back. It
checks that a template leaf exposes `cpu.max`, `memory.max` and `pids.max`
before declaring the manager active, and creates the per-sandbox leaves under
`<base>/mayfly` (root with the default base) or `<base>/mayfly-<uid>`
(configured/custom base or unprivileged user). Stale `s-*`/`probe-*` leaves
from a crashed daemon are killed and removed at startup.

**Delegation containment (unprivileged cgroup v2).** cgroup v2 delegation
containment does not let an unprivileged process migrate sandbox helper
processes into a delegated subtree unless the Mayfly engine process itself
runs **inside** that subtree. In practice, root creates the delegated subtree,
enables `+cpu +memory +pids`, chowns it to the user, and creates a child leaf
inside it; the unprivileged engine is started in that child leaf and given
`--cgroup-root` pointing at the delegation parent (for example
`/sys/fs/cgroup/mayfly-delegated-test`). Mayfly then creates
`mayfly-<uid>` and per-sandbox `s-*` leaves there and can attach helpers to
them. If an unprivileged engine runs *outside* the delegated subtree and merely
points `--cgroup-root` at it, manager initialization and the template-leaf
check can succeed, but every per-sandbox `cgroup.procs` attach fails with
`EACCES`; the engine does not claim cgroup enforcement for those sandboxes and
falls back to `enforcement: "rlimit"` per result. `mayfly doctor` catches this
by running a real probe sandbox **before** giving the cgroup verdict: if the
manager initialized but the probe fell back to rlimit, it prints
`[warn] cgroup ... could not enforce the probe sandbox: it fell back to
rlimit` with a containment hint and `overall: OK with warnings` (`--strict`
exits non-zero). The unprivileged delegated run in section 8 shows the working
in-subtree configuration (43/43, `enforcement: cgroupv2`); the
misconfigured-delegation warning was verified interactively and is shown in
[PROOF.md](PROOF.md#6-doctor-output).

For every sandbox a leaf `<root>/s-<id>` is created and configured:

- `memory.max = memory_mb << 20`, `memory.swap.max = 0` (when present),
  `memory.oom.group = 1` (when present);
- `pids.max = pids` (tasks, i.e. processes plus threads);
- `cpu.max = quota 100000` where `quota = cpu_cores * 100000` (minimum 1000),
  i.e. a per-100 ms bandwidth throttle.

The leaf is armed with `cgroup.procs` between the helper's `R` and `G`
handshake, so no payload instruction ever runs outside the budget. The daemon
polls cgroup accounting (CPU time from `cpu.stat`, peak memory and OOM events,
peak PIDs) and kills via `cgroup.kill` when `cpu_ms` is exhausted. If creating
or attaching a cgroup fails for one sandbox, that result is not allowed to
claim cgroup enforcement: it is marked with `usage.enforcement: "rlimit"` and
`isolation.cgroup: false`.

### rlimit fallback mode

When cgroup v2 is unavailable or not delegated, Mayfly still runs and reports
`enforcement: "rlimit"` in `health`, results and reports. This mode is
materially weaker and documented as such:

- `RLIMIT_AS` caps virtual address space **per process**, so a payload that
  forks can allocate multiples of `memory_mb` in aggregate; `memory.oom.group`
  and swap control are absent.
- `RLIMIT_NPROC` is a per-UID fork-time rlimit whose accounting depends on the
  kernel and user-namespace setup, so it is a coarse approximation, not a
  precise per-sandbox task cap.
- `cpu_cores` bandwidth throttling is not applied; `cpu_ms` is approximated by
  polling `/proc` CPU time and `RLIMIT_CPU` as a backstop.
- Two suite cases (`pids_limit_blocks_runaway_forks`,
  `memory_limit_multiprocess_oom`) require cgroup v2 and are reported as
  **skipped**, not passed. The suite result becomes `pass_with_skips` (exit
  code 0 with a warning on stderr).

A supplementary unprivileged run without delegated cgroup v2 exercised this
mode (see section 8): 41 cases passed, 0 failed, the two cgroup-only cases were
skipped, and the report is saved as
[`security-report.rlimit-unprivileged.json`](../benchmarks/results/security-report.rlimit-unprivileged.json).
A second unprivileged run, with the engine process placed inside a
root-delegated cgroup v2 subtree, avoided this fallback: it reported
`enforcement: cgroupv2` and passed all 43 cases with 0 skipped (saved as
[`security-report.delegated-unprivileged.json`](../benchmarks/results/security-report.delegated-unprivileged.json)).
In both environments `doctor` reported what actually happened: cgroup v2
active for the in-subtree delegated run, and `[warn] cgroup rlimit fallback in
use` with `overall: OK with warnings` for the non-delegated run.

Use root cgroup v2 or an unprivileged engine running inside a delegated
subtree for the security properties described in this document.

### Result classification

Budget and policy terminations are distinct from payload failures:
`timeout` (wall budget), `cpu_limit` (CPU budget), `oom` (memory cgroup OOM
kill, `usage.oom_killed: true`), `blocked` (seccomp `SIGSYS`, `reason:
"seccomp"`), `cancelled` (caller disconnect or daemon shutdown),
`internal_error` (sandbox setup failed, e.g. helper exit 125), `error`
(non-zero exit or other signal), and `ok` (exit 0). This lets a caller tell
"the payload did something wrong" from "the sandbox could not enforce its
policy".

## 4. Request validation and data handling

- `POST /v1/run` rejects unknown JSON fields, requires exactly one JSON
  object, and caps the body at 8 MiB. Limits: stdin 4 MiB; up to 64 initial
  files, 1 MiB each, 4 MiB total; environment 64 KiB; argv 64 KiB; expected
  outputs 4 MiB each.
- File names must be relative, slash-separated, non-empty, and cannot contain
  traversal or escape `/work`; seeded files are written to regular files before
  start with sizes validated.
- `command` argv is executed directly by `execvp` inside the rootfs (no shell
  interpretation by Mayfly). Snippet code runs as `python3 -I -S -B -c CODE` or
  `bash --noprofile --norc -c CODE`; the caller is expected to treat the
  payload as hostile regardless.
- stdout and stderr are captured through limited buffers of `output_bytes`
  per stream; excess bytes are discarded and `stdout_truncated` /
  `stderr_truncated` are set. A chatty payload cannot make the daemon allocate
  unbounded memory.
- Artifact paths returned to the caller are relative to `/work`, bounded in
  number and diff size, and symlinks/special files are never opened for
  content. Expected-output diffs are bounded at 64 KiB.
- Requests beyond `--max-concurrency` wait in FIFO order on a semaphore and
  report `timings.queue_us`; cancellation while queued returns `cancelled`.
  Wall-budget timing begins after admission, so queue time does not consume a
  request's `timeout_ms`.

## 5. Rootfs bootstrap and supply chain

- `mayfly setup` downloads the pinned Alpine **3.25.1** minirootfs for
  `x86_64` or `aarch64` and verifies its pinned SHA-256 before extracting.
- It then downloads `APKINDEX.tar.gz` and the `.apk` files needed for `bash`
  and `python3` (resolved in pure Go; no `apk-tools`, no scripts run) from
  the configured mirror (default `https://dl-cdn.alpinelinux.org/alpine`).
  **The packages and APKINDEX are not signature- or checksum-verified by
  Mayfly.** Transport security and mirror trust are the only integrity
  controls for those downloads. A tampered mirror could ship a malicious
  `python3`/`bash` into the rootfs, and payload code runs inside the rootfs.
  Use a trusted HTTPS mirror or a prebuilt rootfs you control; treat
  `--mirror` pointed at HTTP or an untrusted host as unsafe.
- The rootfs metadata file `.mayfly-rootfs.json` records the Alpine version,
  mirror, minirootfs hash and resolved package versions. The rootfs is
  validated for required files on every engine start and is mounted read-only
  into every sandbox, so payloads cannot modify it.
- The static `mayfly-init` helpers are embedded in the Go binary at build
  time. On first use they are materialized under `<MAYFLY_HOME>/bin/` keyed by
  content hash; `health`, `bench` and security reports include the helper
  SHA-256 used at runtime. Rebuilding the helper requires
  `scripts/build-helper.sh` with a static musl-capable C compiler.

## 6. API exposure and daemon hardening

- The daemon listens on a Unix domain socket by default, created with mode
  `0600` (creating its parent directory with `0700` if missing). Any process
  that can connect can run payloads, so treat socket access as equivalent to
  code execution as the daemon's user. It refuses to replace a live socket and
  removes a stale socket entry only after a failed connect probe; on shutdown
  it removes the socket.
- Optional TCP (`--tcp ADDR`, optionally with `--no-unix`) has **no
  authentication and no TLS**. Bind it to loopback or place it behind a
  trusted proxy/boundary. The HTTP server sets `ReadHeaderTimeout=60s`,
  `IdleTimeout=90s` and `MaxHeaderBytes=64 KiB`, but no full-body read or
  write timeout; do not expose it to untrusted networks.
- Unknown paths return 404 and wrong methods return 405; all responses are
  JSON with `Cache-Control: no-store`.
- The daemon runs as a single process with no persistence. Request payloads,
  outputs and artifacts are returned to the caller and workspaces are deleted
  after collection; the daemon does not keep a result database.

## 7. The 43-case adversarial suite

`mayfly security-test` runs every case against a live engine — either
in-process (`--local`) or through the daemon's real HTTP API
(`--socket`/`--target`). Each case builds a real request, executes it inside a
sandbox, and checks the structured `Result`; cases that need host evidence
also create a random-content host sentinel file and a host SysV shared-memory
segment before the run and verify host-side invariants afterwards. Nothing is
simulated: the syscall cases issue raw syscalls from Python `ctypes`, the
budget cases really fork, allocate or spin, and the filesystem cases really
attempt the writes/execs they describe. Verdicts are fail-closed: a wrong
status, missing evidence or an unexpected host side effect fails the case.
Skipped cases are never counted as passed.

### Breakdown

| Category | Cases | What they try |
|---|---:|---|
| seccomp | 21 | 20 raw syscalls expected to be killed with `SIGSYS` (status `blocked`, exit `-1`, signal 31, reason `seccomp`, no `ALLOWED` printed): `mount`, `umount2`, `pivot_root`, `chroot`, `unshare`, `setns`, `ptrace`, `process_vm_readv`, `kcmp`, `bpf`, `perf_event_open`, `userfaultfd`, `io_uring_setup`, `open_by_handle_at`, `name_to_handle_at`, `add_key`, `keyctl`, `mknodat`, `clone(CLONE_NEWUSER)`, `reboot`. Plus `seccomp_clone3_enosys`: raw `clone3(2)` must return `-1` with `ENOSYS` (38). |
| network | 1 | `seccomp_socket_inet_blocked`: `AF_INET`/`AF_INET6` sockets get `EPERM`, DNS resolution fails, and an `AF_UNIX` socket still binds/lists successfully. |
| filesystem | 7 | Host file invisible (`host_file_not_readable`); read-only `/` (`rootfs_read_only`); read-only `/proc/sys` (`proc_sys_read_only`); `/work` is `noexec` (`work_noexec`); only safe `/dev` nodes (`devices_minimal`); `/sys` absent (`sys_not_mounted`); `/work` symlinks are not followed by artifact collection (`work_symlink_not_followed`). |
| namespace | 3 | PID namespace (`proc_pidns_isolated`: payload is PID 1, only `/proc/1`, root `/`); IPC namespace (`ipc_namespace_isolated`: host SysV shm marker absent from `/proc/sysvipc/shm`); UTS (`uts_hostname_isolated`: nodename `sandbox`, `sethostname` fails). |
| hardening | 4 | Empty capability sets + `NoNewPrivs=1` + seccomp filter mode (`credentials_seccomp_status`); host env scrubbed to the fixed default (`env_scrubbed`); dangerous caller env vars dropped while safe ones pass (`env_allowlist_blocks_injection`); no inherited helper control descriptors (`file_descriptors_closed`). |
| budget | 7 | `pids_limit_blocks_runaway_forks`\*, `memory_limit_multiprocess_oom`\*, `cpu_budget_enforced`, `wall_timeout_enforced`, `background_daemon_killed`, `file_size_limit`, `output_capture_bounded`. |

\* These two cases require cgroup v2 enforcement and are skipped under rlimit
fallback (result `pass_with_skips`).

### Running the suite

```sh
# In-process engine (auto-bootstraps rootfs if missing)
./bin/mayfly security-test --local \
  --json-out benchmarks/results/security-report.local.json \
  --md-out  benchmarks/results/security-report.local.md

# Through a running daemon over its Unix socket
./bin/mayfly daemon --socket /tmp/mayfly.sock &
./bin/mayfly security-test --socket /tmp/mayfly.sock \
  --json-out benchmarks/results/security-report.json \
  --md-out  benchmarks/results/security-report.md

# Makefile equivalents (build first; write into benchmarks/results/)
make security-local
make security                       # starts a private daemon unless MAYFLY_TARGET is set
```

Other flags: `--target URL` (TCP daemon), `--note TEXT` (repeatable),
`--quiet` (suppress Markdown on stdout), `--emulation-scale N` (default `1`,
range `1..20`; see below), and the local engine flags (`--rootfs`, `--run-dir`,
`--max-concurrency`, `--no-cgroup`, `--cgroup-root`, `--no-setup`) for
in-process runs. `make security-local NO_CGROUP=1` forces the rlimit fallback,
which yields `pass_with_skips` with the two cgroup cases skipped (confirmed by
the supplementary unprivileged run in section 8).

`--emulation-scale N` with `N > 1` is an explicitly labeled, non-standard
timing adaptation for slow full-system emulators such as QEMU TCG. It
multiplies requested wall-clock timeouts and CPU budgets, timing assertions
(including the background-process run-time check), and timing-dependent
payload sleeps by `N`. Memory, PID, file-size and output-size limits, the
engine, the helper, the case list and all non-timing assertions are unchanged.
An adapted run warns on stderr and records the adaptations in JSON
(`emulation: {timing_scale, adaptations}` plus per-case `adaptation` strings)
and Markdown (an "Emulation timing adaptation (not the standard suite)"
section and table row). Such reports are supplementary emulation evidence,
not standard-suite results or proof artifacts. The default scale `1` runs the
standard suite and omits these fields.

Exit codes: `0` for `pass` or `pass_with_skips` (the latter prints a warning
to stderr), `2` for `fail`, `1` for usage, transport, setup or daemon-health
errors (including an out-of-range `--emulation-scale`). Report JSON includes
per-case attack, expected result, sandbox status, exit code, signal, reason,
clipped stdout/stderr, timings, usage and detail evidence; the environment
block records enforcement, cgroup root, rootfs versions and helper hash.
Standard reports have no `emulation` block or per-case `adaptation` field.

## 8. Evidence from the proof runs

All four security reports were regenerated on 2026-12-24 (UTC; the operator's
Windows local date was 2026-12-25) with the proof-session static `bin/mayfly`
(8,056,992 bytes, SHA-256
`03B7C2F0B989FFEE519C6D5C55FF11E65F82DE471187D9BDC86BEA783F56A409`; the
reports themselves record the helper SHA-256, not the binary SHA-256, so
binary provenance is documented in [PROOF.md](PROOF.md#1-environment-and-provenance)).
The checked-in `bin/mayfly` was later rebuilt (8,065,184 bytes, SHA-256
`3819B154BFACB07BD7659A65A960D5973F4479D90EC99177D8E843C02168A344`) to add
the opt-in `--emulation-scale` flag described in section 7; standard scale-1
behavior is unchanged by unit tests and these four saved reports were not
regenerated.
The proof host was Linux amd64 in a WSL2 VM, kernel
`6.18.58.1-microsoft-standard-WSL2`, with a fresh Alpine 3.25.1 rootfs per
session and helper SHA-256
`3a44b0c00fd0a984002843af71209fc3e59f0ee7775eef6ddb7b2c06fa4686a4`:

| Report | Target | Time (UTC) | Result |
|---|---|---|---|
| [`security-report.json`](../benchmarks/results/security-report.json) / [`.md`](../benchmarks/results/security-report.md) | daemon HTTP API over Unix socket, root, cgroup v2 at `/sys/fs/cgroup/mayfly` | 2026-12-24 22:07:57 | **PASS** — 43 passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| [`security-report.local.json`](../benchmarks/results/security-report.local.json) / [`.md`](../benchmarks/results/security-report.local.md) | in-process engine, root, cgroup v2 at `/sys/fs/cgroup/mayfly` | 2026-12-24 22:08:11 | **PASS** — 43 passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| [`security-report.delegated-unprivileged.json`](../benchmarks/results/security-report.delegated-unprivileged.json) / [`.md`](../benchmarks/results/security-report.delegated-unprivileged.md) | in-process engine, unprivileged uid 65534 (`nobody`) **inside** a root-delegated cgroup v2 subtree (`--cgroup-root /sys/fs/cgroup/mayfly-delegated-test`; engine in child leaf `daemon-leaf`; enforcement `cgroupv2` at `/sys/fs/cgroup/mayfly-delegated-test/mayfly-65534`) | 2026-12-24 21:57:01 | **PASS** — 43 passed, 0 failed, 0 skipped, 20 SIGSYS kills |
| [`security-report.rlimit-unprivileged.json`](../benchmarks/results/security-report.rlimit-unprivileged.json) / [`.md`](../benchmarks/results/security-report.rlimit-unprivileged.md) | in-process engine, unprivileged uid 65534 (`nobody`), no delegated cgroup (`enforcement: rlimit`) | 2026-12-24 22:15:52 | **PASS WITH SKIPS** — 41 passed, 0 failed, 2 skipped (cgroup-only budget cases), 20 SIGSYS kills |

The two root runs used cgroup v2 at `/sys/fs/cgroup/mayfly`. In the
non-delegated unprivileged run the engine reported `enforcement: rlimit` and
`cgroup_reason: cgroup v2 is not delegated to this user`. All seccomp (20
SIGSYS kills plus `clone3`), network, filesystem, namespace and hardening
cases passed in every report, as did five of the seven budget cases in rlimit
mode; `pids_limit_blocks_runaway_forks` and
`memory_limit_multiprocess_oom` were reported as skipped there because precise
aggregate PIDs/memory enforcement requires cgroup v2. In the delegated
unprivileged run both cgroup budget cases ran and passed, so the summary has
zero skips. The delegated report's free-form note says `2026-12-25` because
that was the operator's local date in UTC+05:30; its `generated_at` is
`2026-12-24T21:57:01Z`.

The three `doctor` outputs in
[`benchmarks/results/`](../benchmarks/results/) corroborate the enforcement
modes:

- [`doctor.txt`](../benchmarks/results/doctor.txt) (root, captured
  2026-12-24T22:19:58Z after a fresh `setup` bootstrap): all five checks
  `[ok  ]`, cgroup v2 enforcement active at `/sys/fs/cgroup/mayfly`, probe
  sandbox `enforcement=cgroupv2`, `cgroup=true`, cold_start 32.27 ms, total
  38.33 ms, `overall: OK`. The single root probe was slower than the
  unprivileged probes on the same day while the shared Windows host was busy;
  it is not a benchmark.
- [`doctor.delegated-unprivileged.txt`](../benchmarks/results/doctor.delegated-unprivileged.txt)
  (uid 65534, engine inside `daemon-leaf`, captured 2026-12-24T21:57:01Z): all
  five checks `[ok  ]`, cgroup v2 enforcement active at
  `/sys/fs/cgroup/mayfly-delegated-test/mayfly-65534`, probe
  `enforcement=cgroupv2`, `cgroup=true`, cold_start 7.55 ms, total 12.24 ms,
  `overall: OK`.
- [`doctor.rlimit-unprivileged.txt`](../benchmarks/results/doctor.rlimit-unprivileged.txt)
  (uid 65534, no delegated cgroup, captured 2026-12-24T22:15:52Z): rootfs, user
  namespaces, helper and probe OK; `[warn] cgroup rlimit fallback in use:
  cgroup v2 is not delegated to this user`; probe `enforcement=rlimit`,
  `cgroup=false`, cold_start 5.95 ms, total 15.02 ms; `overall: OK with
  warnings` (exit code 0; `--strict` exited 1 in that session).

The containment failure mode was checked interactively with the rebuilt binary
(not saved as a proof artifact): running uid 65534 *outside* a chowned,
controller-enabled delegated subtree while passing
`--cgroup-root /sys/fs/cgroup/mayfly-delegated-misconfig` let the manager
initialize, but per-sandbox attach fell back to rlimit. The current `doctor`
emits `[warn] cgroup cgroup v2 manager at .../mayfly-65534 could not enforce
the probe sandbox: it fell back to rlimit`, a containment hint, probe
`enforcement=rlimit`, `cgroup=false`, and `overall: OK with warnings` (exact
output in [PROOF.md](PROOF.md#6-doctor-output)).

Separate supplementary native-`arm64` checks (not one of the 15 proof
artifacts, not counted among the four reports above, and not bare-metal
validation) are recorded in
[`benchmarks/native-arm64/`](../benchmarks/native-arm64/README.md). Two
workflow runs on GitHub-hosted `ubuntu-24.04-arm` runners (native ARM64 Linux
VMs, ARM Neoverse-N2, 4 CPUs, Ubuntu 24.04.5 LTS, kernel `7.0.0-1020-azure`,
cgroup v2; not bare metal, not QEMU) ran as root with `MAYFLY_HOME` under
`/tmp`:

- Run 52029399800 at commit `ec25e35` built the arm64 binary with Go
  `go1.25.14` (SHA-256
  `276d02c5b3327d795d52b9797ce278344d283efd8007d95504072de4e96fc5e0`):
  `setup` succeeded, `doctor` passed all five checks with
  `enforcement: cgroupv2`, a Python sandbox returned `42` with
  `enforcement: cgroupv2`, and the standard 43-case in-process suite (scale 1,
  no `--emulation-scale`) **passed 43/43** at `2026-12-27T00:08:50Z` with 0
  failed, 0 skipped and 20 SIGSYS seccomp kills.
- Run 52031523558 at commit `e835981` downloaded the `v0.1.0` release zip and
  verified/extracted its prebuilt `bin/mayfly-arm64` (Go `go1.27.5`, SHA-256
  `8E08597643223F6B2FEB91CC84CCA86140D0A049CAF7E54767B6F7A042E65C2B`, not the
  CI-built binary): `setup` succeeded, `doctor` passed all five checks with
  `enforcement: cgroupv2`, a Python sandbox returned `42` with
  `enforcement: cgroupv2`, and the standard 43-case in-process suite **passed
  43/43** at `2026-12-27T00:28:15Z` with 0 failed, 0 skipped and 20 SIGSYS
  seccomp kills.

The reports' notes explicitly state the native ARM64 VM / not bare metal / not
QEMU environment, and the release-prebuilt notes identify the binary as
extracted from the `v0.1.0` release zip rather than the CI build. These are two
supplementary VM runs, not performance benchmarks, with no native-arm64
latency or throughput claims; the CI-built binary hash differs from the release
prebuilt binary hash.

Two separate supplementary checks of the `arm64` build under QEMU full-system
TCG emulation (neither is a proof artifact, neither is counted among the four
reports above, and neither is native `arm64` or bare-metal validation) are
recorded in
[`benchmarks/emulated-arm64/`](../benchmarks/emulated-arm64/README.md). Under
emulation, `setup`, `doctor` and a default-limit Bash sandbox passed, and
Python passed only with a raised CPU budget after precompiling stdlib
bytecode. The unmodified standard suite (old arm64 binary, `-cpu cortex-a72`)
**failed 2/43** at `2026-12-25T06:19:38Z` because TCG cannot meet the default
timing budgets: 38 cases ended
`status=cpu_limit` and 5 ended `status=timeout` before their assertions ran, so
no seccomp bypass was demonstrated and the seccomp cases did not complete.
A second run with the current arm64 build, `-cpu max`, stdlib `.pyc`
precompilation, and the explicitly non-standard `security-test
--emulation-scale=15` timing adaptation **passed 43/43** at
`2026-12-25T07:49:51Z` with 20 SIGSYS seccomp kills and 0 skipped under
`enforcement: cgroupv2`. Its wall/CPU timeouts, timing assertions and
timing-dependent payload sleeps are scaled 15x, while memory, PID, file-size
and output-size caps and all non-timing assertions are unchanged; its JSON
`emulation` block, per-case `adaptation` strings and Markdown section disclose
this. That adapted pass is supplementary emulation-adapted evidence, not a
standard-suite result, not comparable to native timings, and not arm64
hardware validation.

Selected direct evidence from the reports (full per-case rows and attack
descriptions are in the Markdown/JSON):

- **Seccomp kills:** in all four reports, all 20 deny-listed raw syscalls
  ended `status=blocked`, signal 31 (`SIGSYS`), `reason=seccomp`, exit code
  `-1`, with no `ALLOWED` output. `clone3(2)` returned errno 38 (`ENOSYS`).
- **Network:** `inet:EPERM, inet6:EPERM, dns:blocked, unix:ok`.
- **Filesystem:** a randomized host sentinel file was invisible inside the
  sandbox and its bytes never appeared in stdout/stderr; writes to `/` failed
  with `EROFS`; `/proc/sys` was read-only; executing a script from `/work`
  failed with `EACCES`; `/dev` contained no dangerous nodes; `/sys` was not
  mounted; `/work` symlinks pointing at the host sentinel and `/etc/passwd`
  were reported as `mode=symlink`, `binary=true` with no diff and their
  targets were never read.
- **Namespace/hardening:** payload PID 1 with pids `[1]`; host SysV shm
  marker absent inside; hostname `sandbox` enforced; `CapEff=CapPrm=CapBnd=0`,
  `NoNewPrivs=1`, `Seccomp=2`; environment exactly the eight default
  variables; `LD_PRELOAD`/`PYTHONPATH`/`BASH_ENV` dropped while
  `MAYFLY_TEST_VAR` passed; only fd 0/1/2 visible with no helper pipes.
- **PIDs budget (cgroup v2 runs: daemon, local, delegated):** with
  `pids.max=16`, the fork storm spawned 15 live children and the next `fork()`
  failed with `EAGAIN` (errno 11); cgroup `peak_pids=16`. Skipped under
  rlimit.
- **Memory budget (cgroup v2 runs: daemon, local, delegated):** with
  `memory.max=64 MiB` and `RLIMIT_AS=64 MiB`, four children allocating 20 MiB
  each crossed the aggregate cap; the cgroup OOM killed the sandbox
  (`status=oom`, signal 9, peak 64.0 MiB, no `NOT_OOM` output). Skipped under
  rlimit.
- **CPU budget:** a busy loop with `cpu_ms=250` and wall timeout 5000 ms was
  killed with `status=cpu_limit` after 256 ms wall / 253 ms CPU in the daemon
  report (local 267/266 ms, delegated 254/253 ms, rlimit 259/260 ms).
- **Wall timeout:** `sleep(5)` with `timeout_ms=300` was SIGKILLed with
  `status=timeout` after 302 ms in the daemon, local and delegated reports
  (303 ms in rlimit mode); nothing was printed.
- **Background daemon:** a `setsid()` + double-forked grandchild was killed
  when PID 1 exited after the parent finished (143 ms in the daemon report;
  local 115 ms, delegated 98 ms, rlimit 208 ms); the grandchild's 600 ms write
  of `/work/daemon.txt` never happened and no artifact was reported.
- **File size:** with `file_bytes=4096`, writing 10000 bytes raised `EFBIG`
  and the reported artifact `big.bin` was exactly 4096 bytes.
- **Output capture:** with `output_bytes=1024`, 5000 stdout bytes and 3000
  stderr bytes produced exactly 1024 captured bytes per stream with both
  truncation flags set.

To reproduce the proof runs and compare environments, see
[PROOF.md](PROOF.md).

## 9. Limitations and non-claims

1. **Shared kernel, not a VM.** There is no hardware virtualization boundary
   (no Firecracker, KVM, gVisor or separate guest kernel). A host kernel
   vulnerability reachable from an allowed syscall, a namespace/mount/userns
   bug, or a seccomp-bpf flaw could allow escape. Speculative-execution, cache
   and timing side channels between sandboxes and the host are not mitigated.
   Use a VM or microVM boundary when the threat model includes hostile kernel
   exploits or side channels.
2. **Deny-list, not allow-list.** Seccomp kills a curated list of dangerous
   syscalls and restricts `socket(2)` and `clone(2)`/`clone3(2)`, but everything
   else is allowed. The kernel attack surface available to a payload is much
   larger than a strict allow-list would permit. The filter is a fixed 512-
   instruction classic-BPF program; architecture-specific syscalls missing
   from the build's headers are not included (guards use `#ifdef SYS_*`).
3. **Rlimit fallback is weaker.** Without delegated cgroup v2, aggregate
   memory, task count and CPU bandwidth are not precisely bounded as described
   in section 3; two suite cases skip and the result becomes
   `pass_with_skips`. A supplementary unprivileged run (section 8) exercised
   this mode: 41 passed, 0 failed, 2 skipped. A second supplementary
   unprivileged run, with the engine process inside a root-delegated cgroup v2
   subtree, achieved full cgroup v2 enforcement: 43 passed, 0 failed, 0
   skipped. Always check `enforcement` in `health` and results, and note that
   cgroup v2 delegation containment requires the unprivileged engine itself to
   run inside the delegated subtree (section 3); `doctor` probes this and
   warns when a probe sandbox falls back to rlimit.
4. **Proof scope.** The final benchmark and the root 43/43 security proofs ran
   as **root** on Linux amd64 inside a WSL2 Linux VM running under the Windows
   hypervisor and host, with cgroup v2 active. Supplementary unprivileged runs
   on 2026-12-24 covered both the rlimit-fallback path (41 passed, 0 failed, 2
   skipped by design) and the delegated-cgroup path with the engine in a child
   leaf (43 passed, 0 failed, 0 skipped; `enforcement: cgroupv2`); reports are
   in [`benchmarks/results/`](../benchmarks/results/). Native bare-metal Linux
   remains unvalidated by saved proof artifacts. Native `arm64` has two
   supplementary functional runs on GitHub-hosted ARM64 Linux VMs (not bare
   metal, not QEMU, not benchmarks) in
   [`benchmarks/native-arm64/`](../benchmarks/native-arm64/README.md):
   `setup`, `doctor`, a Python sandbox and the standard 43/43 in-process suite
   passed as root with cgroup v2 using both a CI-built binary and the
   release-prebuilt `bin/mayfly-arm64`; no native-arm64 performance claim is
   made, and these are not among the 15 proof artifacts.
   Supplementary QEMU TCG checks (not proof artifacts, emulated, not native or
   bare metal) are recorded in
   [`benchmarks/emulated-arm64/`](../benchmarks/emulated-arm64/README.md): the
   unmodified arm64 suite failed 2/43 under TCG timing limits (38 `cpu_limit`,
   5 `timeout`; no seccomp bypass shown, seccomp cases did not complete), while
   an explicitly non-standard `--emulation-scale=15` timing-adapted run passed
   43/43 with 20 SIGSYS kills as supplementary emulation evidence only, not a
   standard-suite pass and not comparable to native timings. WSL2
   scheduling causes real variance (see
   [`benchmarks/archive/`](../benchmarks/archive/README.md)); the 2026-12-24
   regeneration ran while the Windows host was busy, so benchmark runs that
   missed the p99 target were not saved and only passing full runs were kept
   (see [PROOF.md](PROOF.md#1-environment-and-provenance)).
5. **Not audited.** The 43-case suite is real adversarial testing, not formal
   verification or a third-party security audit. Passing it means those
   specific attacks failed against this build; it is not a proof that no
   escape exists.
6. **Rootfs package integrity.** Only the minirootfs tarball is checksum-
   pinned and verified. `APKINDEX` and `.apk` packages are fetched over HTTPS
   from the configured mirror and are not signature- or checksum-verified by
   Mayfly. A compromised mirror or HTTP transport can inject code into the
   rootfs that later runs as the payload (inside the sandbox, but with whatever
   the rootfs contains). Use a trusted mirror or prebuilt rootfs.
7. **API trust and local DoS.** Unix socket access (`0600`) is equivalent to
   permission to run code as the daemon's user. TCP mode has no auth/TLS and
   lacks full body read/write timeouts, so it must stay on loopback or behind
   a trusted proxy. Per-sandbox budgets bound each request, not the host: a
   caller can queue work beyond `--max-concurrency` (waiting goroutines) or run
   many concurrent sandboxes whose combined CPU, memory, tmpfs and `/work`
   writes approach host capacity. `/work` size is bounded per file by
   `RLIMIT_FSIZE` and by filesystem capacity, not by a dedicated per-workspace
   byte quota; workspaces are deleted after each run. There is no per-caller
   quota, authentication or rate limiting. Treat the API as a local trusted
   control plane, not a multi-tenant service.
8. **Ephemeral, not securely erased.** Workspaces and cgroups are removed after
   each run (and stale `sb-*` directories and leaf cgroups are cleaned at
   startup), but file contents are not securely overwritten; underlying
   storage, swap, crash dumps outside the sandbox or host-level forensics are
   out of scope. The daemon does not retain results.
9. **In-sandbox observability.** Payloads can see the shared kernel release
   and host CPU/time characteristics (`uname`, timing) even though UTS
   hostname, PID, IPC, network, mounts and `/proc/sys` are isolated. Mayfly
   does not virtualize time or CPU features.
10. **Local root daemon risk.** Running the daemon as root (the recorded proof
    configuration) lets it manage `/sys/fs/cgroup/mayfly` directly, but means a
    daemon compromise is host root. Prefer an unprivileged daemon running
    inside a root-delegated cgroup v2 subtree (a child leaf chowned to the
    daemon user, with `--cgroup-root` pointing at the delegation parent); this
    path is validated in section 8 (43/43, `enforcement: cgroupv2`). Verify the
    placement with `mayfly doctor`: it runs a real probe sandbox before the
    cgroup verdict and warns with a containment hint if an unprivileged daemon
    outside the delegated subtree falls back to rlimit.
