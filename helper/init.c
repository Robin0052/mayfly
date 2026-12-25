/*
 * mayfly-init: tiny static PID-1 shim that hardens a sandbox before exec.
 *
 * The Go daemon clones this process with user, mount, PID, network, IPC and
 * UTS namespaces already created. This helper then:
 *   1. makes the mount tree private and assembles a minimal root filesystem
 *      (read-only Alpine rootfs, tmpfs /tmp + /run + /dev, rw /work);
 *   2. mounts a fresh procfs, pivots into the new root and detaches the host;
 *   3. applies rlimits, drops all capabilities and sets no_new_privs;
 *   4. installs a seccomp-bpf filter (kills dangerous syscalls, restricts
 *      sockets to AF_UNIX, rejects namespace-creating clone flags);
 *   5. reports READY on fd 4, waits for a GO byte on fd 3 (the parent uses
 *      this window to arm cgroups), reports EXEC, and execs the payload.
 *
 * Control protocol: write "R" then read "G" then write "X". Any setup error
 * is printed to stderr and exits 125 before READY so the parent can classify
 * it as an internal error rather than a payload failure.
 */
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <linux/audit.h>
#include <linux/capability.h>
#include <linux/filter.h>
#include <linux/sched.h>
#include <linux/seccomp.h>
#include <sched.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mount.h>
#include <sys/prctl.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

#ifndef SECCOMP_RET_KILL_PROCESS
#define SECCOMP_RET_KILL_PROCESS 0x80000000U
#endif

#ifndef CLONE_NEWTIME
#define CLONE_NEWTIME 0x00000080
#endif

#define FD_CTL_R 3
#define FD_READY_W 4
#define MAX_PATH_LEN 4096

static void msg(const char *what)
{
	dprintf(2, "mayfly-init: %s: %s\n", what, strerror(errno));
}

static void die(const char *what)
{
	msg(what);
	_exit(125);
}

static void usage_die(const char *why)
{
	dprintf(2, "mayfly-init: %s\n", why);
	_exit(125);
}

static ssize_t read_full(int fd, void *buf, size_t n)
{
	char *p = buf;
	size_t done = 0;
	while (done < n) {
		ssize_t r = read(fd, p + done, n - done);
		if (r < 0) {
			if (errno == EINTR)
				continue;
			return -1;
		}
		if (r == 0)
			break;
		done += (size_t)r;
	}
	return (ssize_t)done;
}

static void write_full(int fd, const void *buf, size_t n)
{
	const char *p = buf;
	size_t done = 0;
	while (done < n) {
		ssize_t r = write(fd, p + done, n - done);
		if (r < 0) {
			if (errno == EINTR)
				continue;
			return;
		}
		done += (size_t)r;
	}
}

/* ------------------------------------------------------------------ */
/* seccomp-bpf filter                                                  */
/* ------------------------------------------------------------------ */

#if defined(__x86_64__)
#define MAYFLY_AUDIT_ARCH AUDIT_ARCH_X86_64
#elif defined(__aarch64__)
#define MAYFLY_AUDIT_ARCH AUDIT_ARCH_AARCH64
#else
#error "mayfly-init: unsupported architecture"
#endif

#define MAX_FILTER_INSNS 512
static struct sock_filter filter[MAX_FILTER_INSNS];
static size_t filter_len;

static void emit(struct sock_filter insn)
{
	if (filter_len >= MAX_FILTER_INSNS) {
		usage_die("seccomp filter overflow");
	}
	filter[filter_len++] = insn;
}

static void emit_stmt(unsigned short code, uint32_t k)
{
	struct sock_filter s = BPF_STMT(code, k);
	emit(s);
}

static void emit_jump(unsigned short code, uint32_t k, uint8_t jt, uint8_t jf)
{
	struct sock_filter s = BPF_JUMP(code, k, jt, jf);
	emit(s);
}

/*
 * Syscalls that are killed on sight. This is defense in depth on top of the
 * namespaces, read-only root, dropped capabilities and no_new_privs: even if
 * a namespace or mount bug appeared, these primitives never reach the kernel
 * from untrusted code. Returning a signal makes policy violations obvious
 * (status=blocked, signal=SIGSYS) in the structured result.
 */
static const int kill_syscalls[] = {
#ifdef SYS_mount
	SYS_mount,
#endif
#ifdef SYS_umount2
	SYS_umount2,
#endif
#ifdef SYS_pivot_root
	SYS_pivot_root,
#endif
#ifdef SYS_chroot
	SYS_chroot,
#endif
#ifdef SYS_unshare
	SYS_unshare,
#endif
#ifdef SYS_setns
	SYS_setns,
#endif
#ifdef SYS_ptrace
	SYS_ptrace,
#endif
#ifdef SYS_process_vm_readv
	SYS_process_vm_readv,
#endif
#ifdef SYS_process_vm_writev
	SYS_process_vm_writev,
#endif
#ifdef SYS_kcmp
	SYS_kcmp,
#endif
#ifdef SYS_bpf
	SYS_bpf,
#endif
#ifdef SYS_perf_event_open
	SYS_perf_event_open,
#endif
#ifdef SYS_userfaultfd
	SYS_userfaultfd,
#endif
#ifdef SYS_io_uring_setup
	SYS_io_uring_setup,
#endif
#ifdef SYS_io_uring_enter
	SYS_io_uring_enter,
#endif
#ifdef SYS_io_uring_register
	SYS_io_uring_register,
#endif
#ifdef SYS_open_by_handle_at
	SYS_open_by_handle_at,
#endif
#ifdef SYS_name_to_handle_at
	SYS_name_to_handle_at,
#endif
#ifdef SYS_init_module
	SYS_init_module,
#endif
#ifdef SYS_finit_module
	SYS_finit_module,
#endif
#ifdef SYS_delete_module
	SYS_delete_module,
#endif
#ifdef SYS_kexec_load
	SYS_kexec_load,
#endif
#ifdef SYS_kexec_file_load
	SYS_kexec_file_load,
#endif
#ifdef SYS_reboot
	SYS_reboot,
#endif
#ifdef SYS_swapon
	SYS_swapon,
#endif
#ifdef SYS_swapoff
	SYS_swapoff,
#endif
#ifdef SYS_acct
	SYS_acct,
#endif
#ifdef SYS_settimeofday
	SYS_settimeofday,
#endif
#ifdef SYS_clock_settime
	SYS_clock_settime,
#endif
#ifdef SYS_adjtimex
	SYS_adjtimex,
#endif
#ifdef SYS_clock_adjtime
	SYS_clock_adjtime,
#endif
#ifdef SYS_syslog
	SYS_syslog,
#endif
#ifdef SYS_vhangup
	SYS_vhangup,
#endif
#ifdef SYS_iopl
	SYS_iopl,
#endif
#ifdef SYS_ioperm
	SYS_ioperm,
#endif
#ifdef SYS_modify_ldt
	SYS_modify_ldt,
#endif
#ifdef SYS_lookup_dcookie
	SYS_lookup_dcookie,
#endif
#ifdef SYS_quotactl
	SYS_quotactl,
#endif
#ifdef SYS_nfsservctl
	SYS_nfsservctl,
#endif
#ifdef SYS_open_tree
	SYS_open_tree,
#endif
#ifdef SYS_move_mount
	SYS_move_mount,
#endif
#ifdef SYS_fsopen
	SYS_fsopen,
#endif
#ifdef SYS_fsconfig
	SYS_fsconfig,
#endif
#ifdef SYS_fsmount
	SYS_fsmount,
#endif
#ifdef SYS_fspick
	SYS_fspick,
#endif
#ifdef SYS_mount_setattr
	SYS_mount_setattr,
#endif
#ifdef SYS_pidfd_getfd
	SYS_pidfd_getfd,
#endif
#ifdef SYS_add_key
	SYS_add_key,
#endif
#ifdef SYS_request_key
	SYS_request_key,
#endif
#ifdef SYS_keyctl
	SYS_keyctl,
#endif
#ifdef SYS_fanotify_init
	SYS_fanotify_init,
#endif
#ifdef SYS_fanotify_mark
	SYS_fanotify_mark,
#endif
#ifdef SYS_mknod
	SYS_mknod,
#endif
#ifdef SYS_mknodat
	SYS_mknodat,
#endif
#ifdef SYS_uselib
	SYS_uselib,
#endif
#ifdef SYS_ustat
	SYS_ustat,
#endif
#ifdef SYS_sysfs
	SYS_sysfs,
#endif
#ifdef SYS__sysctl
	SYS__sysctl,
#endif
#ifdef SYS_afs_syscall
	SYS_afs_syscall,
#endif
#ifdef SYS_create_module
	SYS_create_module,
#endif
#ifdef SYS_get_kernel_syms
	SYS_get_kernel_syms,
#endif
#ifdef SYS_query_module
	SYS_query_module,
#endif
#ifdef SYS_sgetmask
	SYS_sgetmask,
#endif
#ifdef SYS_ssetmask
	SYS_ssetmask,
#endif
#ifdef SYS_stime
	SYS_stime,
#endif
#ifdef SYS_vm86
	SYS_vm86,
#endif
#ifdef SYS_vm86old
	SYS_vm86old,
#endif
#ifdef SYS_personality
	SYS_personality,
#endif
#ifdef SYS_setdomainname
	SYS_setdomainname,
#endif
};

/* Namespace-creation flags rejected in clone(2) (fits in 32 bits). */
#define MAYFLY_NS_FLAGS ((uint32_t)(CLONE_NEWNS | CLONE_NEWCGROUP | CLONE_NEWUTS | \
                                    CLONE_NEWIPC | CLONE_NEWUSER | CLONE_NEWPID |   \
                                    CLONE_NEWNET | CLONE_NEWTIME))

static void build_filter(void)
{
	filter_len = 0;

	/* Reject non-native ABIs (i386, x32, etc.). */
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, arch));
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, MAYFLY_AUDIT_ARCH, 1, 0);
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS);

	/* Load syscall number and reject x32 numbers on x86_64. */
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr));
	emit_jump(BPF_JMP | BPF_JGE | BPF_K, 0x40000000U, 0, 1);
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS);

	/* Kill-listed syscalls. */
	for (size_t i = 0; i < sizeof(kill_syscalls) / sizeof(kill_syscalls[0]); i++) {
		emit_jump(BPF_JMP | BPF_JEQ | BPF_K, (uint32_t)kill_syscalls[i], 0, 1);
		emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS);
	}

	/*
	 * socket(2): only AF_UNIX is allowed. This is defense in depth on top of
	 * the empty network namespace; AF_INET/AF_INET6/AF_PACKET/AF_NETLINK/
	 * AF_VSOCK and friends all fail with EPERM.
	 */
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr));
#ifdef SYS_socket
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, SYS_socket, 0, 4);
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, args[0]));
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, AF_UNIX, 1, 0);
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_ERRNO | (EPERM & SECCOMP_RET_DATA));
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_ALLOW);
#endif

	/*
	 * clone3(2): return ENOSYS so libc falls back to clone(2), whose flags
	 * argument we can inspect. clone3's flags live in a user pointer and can
	 * therefore not be filtered safely here.
	 */
#ifdef SYS_clone3
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr));
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, SYS_clone3, 0, 1);
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_ERRNO | (ENOSYS & SECCOMP_RET_DATA));
#endif

	/*
	 * clone(2): allow thread/process creation, but kill any attempt to create
	 * new namespaces (CLONE_NEWUSER and friends) to block nested userns
	 * exploits and container-escape tricks.
	 */
#ifdef SYS_clone
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr));
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, SYS_clone, 0, 4);
	emit_stmt(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, args[0]));
	emit_stmt(BPF_ALU | BPF_AND | BPF_K, MAYFLY_NS_FLAGS);
	emit_jump(BPF_JMP | BPF_JEQ | BPF_K, 0, 1, 0);
	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS);
#endif

	emit_stmt(BPF_RET | BPF_K, SECCOMP_RET_ALLOW);
}

static void install_seccomp(void)
{
	struct sock_fprog prog;
	build_filter();
	prog.len = (unsigned short)filter_len;
	prog.filter = filter;
	if (prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, &prog) != 0)
		die("seccomp");
}

/* ------------------------------------------------------------------ */
/* mount / filesystem setup                                            */
/* ------------------------------------------------------------------ */

static void bind_dev(const char *newroot, const char *name)
{
	char src[MAX_PATH_LEN], dst[MAX_PATH_LEN];
	if (snprintf(src, sizeof(src), "/dev/%s", name) >= (int)sizeof(src) ||
	    snprintf(dst, sizeof(dst), "%s/dev/%s", newroot, name) >= (int)sizeof(dst))
		usage_die("device path too long");
	int fd = open(dst, O_CREAT | O_WRONLY | O_CLOEXEC, 0600);
	if (fd < 0)
		die("create /dev node");
	close(fd);
	if (mount(src, dst, NULL, MS_BIND, NULL) != 0)
		die("bind /dev node");
}

static void symlink_dev(const char *newroot, const char *name, const char *target)
{
	char dst[MAX_PATH_LEN];
	if (snprintf(dst, sizeof(dst), "%s/dev/%s", newroot, name) >= (int)sizeof(dst))
		usage_die("device link path too long");
	if (symlink(target, dst) != 0)
		die("symlink /dev entry");
}

static int bind_readonly(const char *src, const char *dst)
{
	if (mount(src, dst, NULL, MS_BIND | MS_REC, NULL) != 0)
		return -1;
	if (mount(NULL, dst, NULL,
	          MS_BIND | MS_REMOUNT | MS_RDONLY | MS_NOSUID | MS_NODEV, NULL) != 0)
		return -1;
	return 0;
}

static int bind_writable_exec_off(const char *src, const char *dst)
{
	if (mount(src, dst, NULL, MS_BIND | MS_REC, NULL) != 0)
		return -1;
	/* Writable scratch area, but never executable and never setuid. */
	if (mount(NULL, dst, NULL,
	          MS_BIND | MS_REMOUNT | MS_NOSUID | MS_NODEV | MS_NOEXEC, NULL) != 0)
		return -1;
	return 0;
}

/* ------------------------------------------------------------------ */
/* main                                                                */
/* ------------------------------------------------------------------ */

struct options {
	const char *rootfs;
	const char *newroot;
	const char *work;
	const char *hostname;
	unsigned long long tmp_bytes;
	unsigned long long fsize_bytes;
	unsigned long long as_bytes;
	long nofile;
	long nproc;
	long cpu_soft;
	long cpu_hard;
};

static void parse_args(int argc, char **argv, struct options *o, int *cmd_idx)
{
	memset(o, 0, sizeof(*o));
	o->hostname = "sandbox";
	o->nofile = 256;
	int i = 1;
	for (; i < argc; i++) {
		if (strcmp(argv[i], "--") == 0) {
			i++;
			break;
		}
		if (i + 1 >= argc)
			usage_die("missing value for option");
		const char *val = argv[++i];
		if (strcmp(argv[i - 1], "--rootfs") == 0)
			o->rootfs = val;
		else if (strcmp(argv[i - 1], "--newroot") == 0)
			o->newroot = val;
		else if (strcmp(argv[i - 1], "--work") == 0)
			o->work = val;
		else if (strcmp(argv[i - 1], "--hostname") == 0)
			o->hostname = val;
		else if (strcmp(argv[i - 1], "--tmp-bytes") == 0)
			o->tmp_bytes = strtoull(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--fsize-bytes") == 0)
			o->fsize_bytes = strtoull(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--as-bytes") == 0)
			o->as_bytes = strtoull(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--nofile") == 0)
			o->nofile = strtol(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--nproc") == 0)
			o->nproc = strtol(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--cpu-soft") == 0)
			o->cpu_soft = strtol(val, NULL, 10);
		else if (strcmp(argv[i - 1], "--cpu-hard") == 0)
			o->cpu_hard = strtol(val, NULL, 10);
		else
			usage_die("unknown option");
	}
	if (!o->rootfs || !o->newroot || !o->work || !o->tmp_bytes || i >= argc)
		usage_die("missing required arguments");
	if (o->fsize_bytes == 0 || o->as_bytes == 0 || o->cpu_soft <= 0 || o->cpu_hard < o->cpu_soft)
		usage_die("invalid limits");
	*cmd_idx = i;
}

static void set_limits(const struct options *o)
{
	struct rlimit rl;
	rl.rlim_cur = rl.rlim_max = 0;
	(void)setrlimit(RLIMIT_CORE, &rl);

	rl.rlim_cur = rl.rlim_max = (rlim_t)o->as_bytes;
	if (setrlimit(RLIMIT_AS, &rl) != 0)
		die("rlimit AS");

	rl.rlim_cur = (rlim_t)o->fsize_bytes;
	rl.rlim_max = (rlim_t)o->fsize_bytes;
	if (setrlimit(RLIMIT_FSIZE, &rl) != 0)
		die("rlimit FSIZE");

	rl.rlim_cur = rl.rlim_max = (rlim_t)o->nofile;
	if (setrlimit(RLIMIT_NOFILE, &rl) != 0)
		die("rlimit NOFILE");

	rl.rlim_cur = 0;
	rl.rlim_max = 0;
	if (setrlimit(RLIMIT_MEMLOCK, &rl) != 0)
		die("rlimit MEMLOCK");

	rl.rlim_cur = (rlim_t)o->cpu_soft;
	rl.rlim_max = (rlim_t)o->cpu_hard;
	if (setrlimit(RLIMIT_CPU, &rl) != 0)
		die("rlimit CPU");

	/* Only set when the parent is in rlimit fallback mode; this avoids
	 * surprising interactions when cgroup pids.max is the real limiter. */
	if (o->nproc > 0) {
		rl.rlim_cur = rl.rlim_max = (rlim_t)o->nproc;
		if (setrlimit(RLIMIT_NPROC, &rl) != 0)
			die("rlimit NPROC");
	}

	/* A modest stack is plenty and stops runaways from reserving address
	 * space that would otherwise starve the AS budget. */
	rl.rlim_cur = rl.rlim_max = 8ULL * 1024 * 1024;
	(void)setrlimit(RLIMIT_STACK, &rl);
}

static void drop_capabilities(void)
{
	/* Best effort: clear supplementary groups (fails harmlessly when
	 * gid_map was written with setgroups=deny). */
	(void)setgroups(0, NULL);

	/* Drop the bounding set as far as the kernel allows. */
	for (int cap = 0; cap <= 63; cap++)
		(void)prctl(PR_CAPBSET_DROP, cap, 0, 0, 0);

	struct __user_cap_header_struct hdr;
	struct __user_cap_data_struct data[2];
	memset(&hdr, 0, sizeof(hdr));
	memset(data, 0, sizeof(data));
	hdr.version = _LINUX_CAPABILITY_VERSION_3;
	hdr.pid = 0;
	if (syscall(SYS_capset, &hdr, data) != 0)
		die("capset");
}

static void setup_root(const struct options *o)
{
	/* PID 1 must not accumulate zombies from orphaned grandchildren. */
	(void)prctl(PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0);

	if (sethostname(o->hostname, strlen(o->hostname)) != 0)
		die("sethostname");

	/* Stop mount events from propagating back to the host namespace. */
	if (mount(NULL, "/", NULL, MS_REC | MS_PRIVATE, NULL) != 0)
		die("make mounts private");

	/* Read-only Alpine root filesystem. */
	if (bind_readonly(o->rootfs, o->newroot) != 0)
		die("bind rootfs read-only");

	char path[MAX_PATH_LEN];

	/* /work: host-backed scratch directory used for files and artifact diffs. */
	if (snprintf(path, sizeof(path), "%s/work", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (bind_writable_exec_off(o->work, path) != 0)
		die("bind /work");

	/* /tmp: sized, in-memory, non-executable. */
	if (snprintf(path, sizeof(path), "%s/tmp", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	char tmp_opts[128];
	snprintf(tmp_opts, sizeof(tmp_opts), "mode=1777,size=%llu,nr_inodes=4096",
	         o->tmp_bytes);
	if (mount("tmpfs", path, "tmpfs", MS_NOSUID | MS_NODEV | MS_NOEXEC, tmp_opts) != 0)
		die("mount /tmp");

	/* /run: tiny tmpfs, not backed by the host. */
	if (snprintf(path, sizeof(path), "%s/run", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (mount("tmpfs", path, "tmpfs", MS_NOSUID | MS_NODEV | MS_NOEXEC,
	          "mode=755,size=1048576") != 0)
		die("mount /run");

	/* /dev: fresh tmpfs containing only five safe character devices. */
	if (snprintf(path, sizeof(path), "%s/dev", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (mount("tmpfs", path, "tmpfs", MS_NOSUID, "mode=755,size=1048576") != 0)
		die("mount /dev");
	/* The /dev tmpfs starts empty, so create the /dev/shm mountpoint on it. */
	if (snprintf(path, sizeof(path), "%s/dev/shm", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (mkdir(path, 01777) != 0)
		die("mkdir /dev/shm");
	if (chmod(path, 01777) != 0)
		die("chmod /dev/shm");
	bind_dev(o->newroot, "null");
	bind_dev(o->newroot, "zero");
	bind_dev(o->newroot, "full");
	bind_dev(o->newroot, "random");
	bind_dev(o->newroot, "urandom");
	symlink_dev(o->newroot, "fd", "/proc/self/fd");
	symlink_dev(o->newroot, "stdin", "/proc/self/fd/0");
	symlink_dev(o->newroot, "stdout", "/proc/self/fd/1");
	symlink_dev(o->newroot, "stderr", "/proc/self/fd/2");

	/* /dev/shm: isolated SysV/POSIX shm scratch. */
	if (snprintf(path, sizeof(path), "%s/dev/shm", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	unsigned long long shm_bytes = o->tmp_bytes / 4;
	if (shm_bytes < 65536)
		shm_bytes = 65536;
	snprintf(tmp_opts, sizeof(tmp_opts), "mode=1777,size=%llu,nr_inodes=1024",
	         shm_bytes);
	if (mount("tmpfs", path, "tmpfs", MS_NOSUID | MS_NODEV | MS_NOEXEC, tmp_opts) != 0)
		die("mount /dev/shm");

	/* Fresh procfs for the new PID namespace. */
	if (snprintf(path, sizeof(path), "%s/proc", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (mount("proc", path, "proc", MS_NOSUID | MS_NODEV | MS_NOEXEC, NULL) != 0)
		die("mount /proc");

	/* Make /proc/sys read-only as defense in depth. */
	if (snprintf(path, sizeof(path), "%s/proc/sys", o->newroot) >= (int)sizeof(path))
		usage_die("path too long");
	if (mount(path, path, NULL, MS_BIND | MS_REC, NULL) != 0)
		die("bind /proc/sys");
	if (mount(NULL, path, NULL,
	          MS_BIND | MS_REMOUNT | MS_RDONLY | MS_NOSUID | MS_NODEV | MS_NOEXEC,
	          NULL) != 0)
		die("remount /proc/sys ro");

	/* Pivot into the new root and detach the old one completely. */
	if (chdir(o->newroot) != 0)
		die("chdir newroot");
	if (syscall(SYS_pivot_root, ".", ".mayfly-putold") != 0)
		die("pivot_root");
	if (chdir("/") != 0)
		die("chdir / after pivot");
	if (umount2("/.mayfly-putold", MNT_DETACH) != 0)
		die("detach old root");

	if (chdir("/work") != 0)
		die("chdir /work");
}

int main(int argc, char **argv)
{
	struct options o;
	int cmd_idx = 0;
	parse_args(argc, argv, &o, &cmd_idx);

	/* If the daemon disappears, take the whole sandbox down with it. */
	(void)prctl(PR_SET_PDEATHSIG, SIGKILL, 0, 0, 0);
	if (getppid() == 1)
		_exit(125);

	umask(022);

	/* Close any incidental fds above the control pipes so nothing from the
	 * daemon survives into untrusted code. */
	for (int fd = 5; fd < 256; fd++)
		(void)close(fd);

	setup_root(&o);
	set_limits(&o);
	drop_capabilities();

	if (prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0)
		die("no_new_privs");
	(void)prctl(PR_SET_DUMPABLE, 0, 0, 0, 0);

	/* Everything except the final exec is armed before READY is reported. */
	install_seccomp();

	char c = 'R';
	write_full(FD_READY_W, &c, 1);

	if (read_full(FD_CTL_R, &c, 1) != 1 || c != 'G')
		_exit(125);

	c = 'X';
	write_full(FD_READY_W, &c, 1);
	(void)close(FD_CTL_R);
	(void)close(FD_READY_W);

	execvp(argv[cmd_idx], &argv[cmd_idx]);
	die("execvp");
	return 125;
}
