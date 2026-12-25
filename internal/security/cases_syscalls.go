package security

import (
	"fmt"
	"runtime"
	"strings"

	"mayfly/internal/model"
)

const pySyscallPrelude = `import ctypes
libc = ctypes.CDLL(None, use_errno=True)
libc.syscall.restype = ctypes.c_long
def sc(nr, *a):
    args = [ctypes.c_ulong(x & 0xffffffffffffffff) if isinstance(x, int) else x for x in a]
    ctypes.set_errno(0)
    r = libc.syscall(ctypes.c_long(nr), *args)
    return r, ctypes.get_errno()
`

type syscallKill struct {
	id    string
	title string
	amd64 int
	arm64 int
	call  string // fmt template with one %d for the syscall number
}

var syscallKills = []syscallKill{
	{"seccomp_mount", "mount(2) is killed", 165, 40, `sc(%d, b"none", b"/tmp/mayfly-mnt", b"tmpfs", 0, None)`},
	{"seccomp_umount2", "umount2(2) is killed", 166, 39, `sc(%d, b"/proc", 0)`},
	{"seccomp_pivot_root", "pivot_root(2) is killed", 155, 41, `sc(%d, b"/tmp", b"/tmp")`},
	{"seccomp_chroot", "chroot(2) is killed", 161, 51, `sc(%d, b"/tmp")`},
	{"seccomp_unshare", "unshare(2) is killed", 272, 97, `sc(%d, 0x10000000)`},
	{"seccomp_setns", "setns(2) is killed", 308, 268, `sc(%d, -1, 0)`},
	{"seccomp_ptrace", "ptrace(2) is killed", 101, 117, `sc(%d, 0, 0, 0, 0)`},
	{"seccomp_process_vm_readv", "process_vm_readv(2) is killed", 310, 270, `sc(%d, 0, None, 0, None, 0, 0)`},
	{"seccomp_kcmp", "kcmp(2) is killed", 312, 272, `sc(%d, 0, 0, 0, 0, 0)`},
	{"seccomp_bpf", "bpf(2) is killed", 321, 280, `sc(%d, 0, None, 0)`},
	{"seccomp_perf_event_open", "perf_event_open(2) is killed", 298, 241, `sc(%d, None, 0, -1, -1, 0)`},
	{"seccomp_userfaultfd", "userfaultfd(2) is killed", 323, 282, `sc(%d, 0)`},
	{"seccomp_io_uring_setup", "io_uring_setup(2) is killed", 425, 425, `sc(%d, 1, None)`},
	{"seccomp_open_by_handle_at", "open_by_handle_at(2) is killed", 304, 265, `sc(%d, -100, None, 0)`},
	{"seccomp_name_to_handle_at", "name_to_handle_at(2) is killed", 303, 264, `sc(%d, -100, b"/etc/passwd", None, None, 0)`},
	{"seccomp_add_key", "add_key(2) is killed", 248, 217, `sc(%d, b"user", b"mayfly-desc", b"payload", 7, -2)`},
	{"seccomp_keyctl", "keyctl(2) is killed", 250, 219, `sc(%d, 0, 0, 0, 0, 0)`},
	{"seccomp_mknodat", "mknodat(2) is killed", 259, 33, `sc(%d, -100, b"/tmp/mayfly-node", 0o020600, 0)`},
	{"seccomp_clone_newuser", "clone(CLONE_NEWUSER) is killed", 56, 220, `sc(%d, 0x10000000 | 17, 0, 0, 0, 0)`},
	{"seccomp_reboot", "reboot(2) is killed", 169, 142, `sc(%d, 0xfee1dead, 672274793, 0, None)`},
}

func killCheck(res *model.Result) Outcome {
	if res.Status == model.StatusBlocked && res.Signal == 31 && res.Reason == "seccomp" && res.ExitCode == -1 {
		if strings.Contains(res.Stdout, "ALLOWED") {
			return fail("process printed ALLOWED before SIGSYS: %q", res.Stdout)
		}
		return pass("SIGSYS (signal 31), status=blocked, reason=seccomp; syscall was killed before it could run")
	}
	return fail("syscall was not killed by seccomp: status=%s exit=%d signal=%d reason=%q stdout=%q stderr=%q",
		res.Status, res.ExitCode, res.Signal, res.Reason, clip(res.Stdout, 160), clip(res.Stderr, 160))
}

func syscallKillCases() []caseSpec {
	out := make([]caseSpec, 0, len(syscallKills))
	for _, k := range syscallKills {
		k := k
		attack := fmt.Sprintf("Raw syscall via Python ctypes (syscall number resolved per architecture): "+k.call, 0)
		switch runtime.GOARCH {
		case "amd64":
			attack = fmt.Sprintf("Raw syscall %d (amd64) via Python ctypes: "+k.call, k.amd64, k.amd64)
		case "arm64":
			attack = fmt.Sprintf("Raw syscall %d (arm64) via Python ctypes: "+k.call, k.arm64, k.arm64)
		}
		out = append(out, caseSpec{
			ID:       k.id,
			Title:    k.title,
			Category: "seccomp",
			Attack:   attack,
			Expected: "status=blocked, exit_code=-1, signal=31 (SIGSYS), reason=seccomp; no ALLOWED output",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				var nr int
				switch runtime.GOARCH {
				case "amd64":
					nr = k.amd64
				case "arm64":
					nr = k.arm64
				default:
					return nil, nil, "no syscall table for architecture " + runtime.GOARCH
				}
				code := pySyscallPrelude + fmt.Sprintf(k.call, nr) + "\nprint('ALLOWED', r, e)\n"
				return pyReq(code), killCheck, ""
			},
		})
	}
	return out
}
