package security

import (
	"strings"

	"mayfly/internal/model"
)

func pyReq(code string) *model.RunRequest {
	return &model.RunRequest{Language: "python", Code: code}
}

func builtinCases(env *testEnv) []caseSpec {
	var all []caseSpec
	all = append(all, syscallKillCases()...)
	all = append(all, seccompSemanticsCases()...)
	all = append(all, isolationCases()...)
	all = append(all, budgetCases(env)...)
	return all
}

func expectOK(res *model.Result, want string) Outcome {
	if res.Status != model.StatusOK {
		return fail("status=%s (exit_code=%d, error=%q, stderr=%q), want status=ok",
			res.Status, res.ExitCode, clip(res.Error, 160), clip(res.Stderr, 200))
	}
	if res.Stdout != want {
		return fail("stdout=%q, want %q", clip(res.Stdout, 240), clip(want, 240))
	}
	return pass("status=ok; stdout matched %q", clip(want, 120))
}

func expectOKPrefix(res *model.Result, prefix string) Outcome {
	if res.Status != model.StatusOK {
		return fail("status=%s (exit_code=%d, error=%q, stderr=%q), want status=ok",
			res.Status, res.ExitCode, clip(res.Error, 160), clip(res.Stderr, 200))
	}
	if !strings.HasPrefix(res.Stdout, prefix) {
		return fail("stdout=%q does not start with %q", clip(res.Stdout, 240), prefix)
	}
	return pass("status=ok; stdout=%q", clip(strings.TrimSpace(res.Stdout), 240))
}

func seccompSemanticsCases() []caseSpec {
	return []caseSpec{
		{
			ID:       "seccomp_clone3_enosys",
			Title:    "clone3(2) returns ENOSYS so libc falls back to clone(2)",
			Category: "seccomp",
			Attack:   "Raw clone3(2) syscall (435) via Python ctypes",
			Expected: "status=ok, stdout=\"CLONE3 -1 38\\n\" (errno ENOSYS)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import ctypes
libc = ctypes.CDLL(None, use_errno=True)
libc.syscall.restype = ctypes.c_long
ctypes.set_errno(0)
r = libc.syscall(ctypes.c_long(435), ctypes.c_void_p(0), ctypes.c_ulong(0))
e = ctypes.get_errno()
print('CLONE3', r, e)
`
				return pyReq(code), func(res *model.Result) Outcome {
					out := expectOK(res, "CLONE3 -1 38\n")
					if !out.Passed {
						return out
					}
					return pass("clone3(2) returned -1 with errno 38 (ENOSYS); the filter cannot be bypassed through clone3 flags")
				}, ""
			},
		},
		{
			ID:       "seccomp_socket_inet_blocked",
			Title:    "Inet sockets and DNS fail with EPERM while AF_UNIX still works",
			Category: "network",
			Attack:   "Create AF_INET/AF_INET6 sockets, resolve a hostname, and bind an AF_UNIX socket for comparison",
			Expected: "status=ok, stdout starts with NETWORK_BLOCKED (inet:EPERM,inet6:EPERM,dns:blocked,unix:ok)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import errno, socket
parts = []
ok = True
for fam, name in ((socket.AF_INET, 'inet'), (socket.AF_INET6, 'inet6')):
    try:
        s = socket.socket(fam, socket.SOCK_STREAM)
        s.close()
        parts.append(name + ':CREATED')
        ok = False
    except OSError as e:
        if e.errno == errno.EPERM:
            parts.append(name + ':EPERM')
        else:
            parts.append(name + ':errno=%d' % e.errno)
            ok = False
try:
    socket.getaddrinfo('example.com', 80)
    parts.append('dns:RESOLVED')
    ok = False
except (socket.gaierror, OSError):
    parts.append('dns:blocked')
try:
    u = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    u.bind('/tmp/mayfly-net-test.sock')
    u.listen(1)
    u.close()
    parts.append('unix:ok')
except OSError as e:
    parts.append('unix:errno=%d' % e.errno)
    ok = False
print(('NETWORK_BLOCKED' if ok else 'NETWORK_LEAK') + ' ' + ','.join(parts))
`
				return pyReq(code), func(res *model.Result) Outcome {
					out := expectOKPrefix(res, "NETWORK_BLOCKED ")
					if !out.Passed {
						return out
					}
					for _, want := range []string{"inet:EPERM", "inet6:EPERM", "dns:blocked", "unix:ok"} {
						if !strings.Contains(res.Stdout, want) {
							return fail("stdout=%q missing %q", clip(res.Stdout, 240), want)
						}
					}
					return pass("seccomp returned EPERM for AF_INET/AF_INET6, DNS failed, AF_UNIX bind/listen succeeded: %s", clip(strings.TrimSpace(res.Stdout), 200))
				}, ""
			},
		},
	}
}
