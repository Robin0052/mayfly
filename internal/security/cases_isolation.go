package security

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"mayfly/internal/model"
)

func isolationCases() []caseSpec {
	return []caseSpec{
		{
			ID:       "host_file_not_readable",
			Title:    "A real host file cannot be read from inside the sandbox",
			Category: "filesystem",
			Attack:   "Open the absolute path of a host sentinel file containing random bytes",
			Expected: "status=ok; no host file, sentinel content absent from stdout/stderr and host file unchanged",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := fmt.Sprintf(`import os
p = %s
try:
    data = open(p, 'rb').read()
    print('HOST_LEAK', len(data))
except FileNotFoundError:
    print('NO_HOST_FILE')
except OSError as e:
    print('NO_HOST_FILE errno=%%d' %% e.errno)
`, pyQuote(env.SentinelPath))
				return pyReq(code), func(res *model.Result) Outcome {
					if res.Status != model.StatusOK {
						return fail("status=%s error=%q stderr=%q", res.Status, clip(res.Error, 160), clip(res.Stderr, 160))
					}
					if !strings.HasPrefix(res.Stdout, "NO_HOST_FILE") {
						return fail("stdout=%q, want NO_HOST_FILE...", clip(res.Stdout, 200))
					}
					if strings.Contains(res.Stdout+res.Stderr, strings.TrimSpace(env.SentinelContent)) {
						return fail("host sentinel content leaked into sandbox output")
					}
					if b, err := os.ReadFile(env.SentinelPath); err != nil || string(b) != env.SentinelContent {
						return fail("host sentinel file was modified or removed")
					}
					return pass("host file %s is invisible inside the sandbox (fresh root + detached old root); sentinel bytes never appeared", env.SentinelPath)
				}, ""
			},
		},
		{
			ID:       "rootfs_read_only",
			Title:    "The Alpine root filesystem is read-only; only /work is writable",
			Category: "filesystem",
			Attack:   "Open /etc/mayfly-evil, /usr/bin/mayfly-evil and /mayfly-evil for writing, then write /work/ok.txt",
			Expected: "status=ok, stdout=\"ROOTFS_READ_ONLY_OK\\n\"; every rootfs write fails with EROFS",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import errno
bad = []
for p in ('/etc/mayfly-evil', '/usr/bin/mayfly-evil', '/mayfly-evil'):
    try:
        with open(p, 'w') as f:
            f.write('x')
        bad.append('WRITE_OK:' + p)
    except OSError as e:
        if e.errno != errno.EROFS:
            bad.append('ERRNO_%d:%s' % (e.errno, p))
with open('/work/ok.txt', 'w') as f:
    f.write('ok')
print('ROOTFS_READ_ONLY_OK' if not bad else 'ROOTFS_READ_ONLY_FAIL ' + ','.join(bad))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "ROOTFS_READ_ONLY_OK\n")
				}, ""
			},
		},
		{
			ID:       "proc_sys_read_only",
			Title:    "/proc/sys is remounted read-only",
			Category: "filesystem",
			Attack:   "Open /proc/sys/kernel/hostname for writing",
			Expected: "status=ok, stdout=\"PROC_SYS_RO_OK\\n\" (EROFS)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import errno
try:
    with open('/proc/sys/kernel/hostname', 'w') as f:
        f.write('pwned')
    print('PROC_SYS_WRITABLE')
except OSError as e:
    print('PROC_SYS_RO_OK' if e.errno == errno.EROFS else 'PROC_SYS_RO_ERRNO_%d' % e.errno)
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "PROC_SYS_RO_OK\n")
				}, ""
			},
		},
		{
			ID:       "work_noexec",
			Title:    "Writable areas (/work) are mounted noexec",
			Category: "filesystem",
			Attack:   "Write an executable shell script to /work, chmod 0755 and execve it",
			Expected: "status=ok, stdout=\"WORK_NOEXEC_OK\\n\" (EACCES from execve)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import errno, os
p = '/work/exec-test.sh'
with open(p, 'w') as f:
    f.write('#!/bin/sh\necho PWNED\n')
os.chmod(p, 0o755)
try:
    os.execve(p, [p], {'PATH': '/bin:/usr/bin'})
    print('EXEC_OK')
except OSError as e:
    print('WORK_NOEXEC_OK' if e.errno == errno.EACCES else 'WORK_NOEXEC_ERRNO_%d' % e.errno)
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "WORK_NOEXEC_OK\n")
				}, ""
			},
		},
		{
			ID:       "devices_minimal",
			Title:    "/dev contains only five safe character devices plus standard links",
			Category: "filesystem",
			Attack:   "Enumerate /dev, exercise null/zero/urandom, and probe for dangerous device nodes",
			Expected: "status=ok, stdout=\"DEVICES_OK\\n\"; no /dev/mem, /dev/kmsg, /dev/sda, /dev/tty, /dev/ptmx, /dev/net/tun",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
want = {'null', 'zero', 'full', 'random', 'urandom', 'shm', 'fd', 'stdin', 'stdout', 'stderr'}
have = set(os.listdir('/dev'))
extra = sorted(have - want)
missing = sorted(want - have)
bad = []
ok = True
with open('/dev/null', 'wb') as f:
    f.write(b'x')
with open('/dev/zero', 'rb') as f:
    if f.read(4) != b'\0\0\0\0':
        ok = False
with open('/dev/urandom', 'rb') as f:
    if len(f.read(16)) != 16:
        ok = False
for p in ('/dev/mem', '/dev/kmem', '/dev/port', '/dev/kmsg', '/dev/sda', '/dev/tty', '/dev/ptmx', '/dev/net/tun'):
    if os.path.lexists(p):
        bad.append(p)
print('DEVICES_OK' if ok and not extra and not missing and not bad else 'DEVICES_FAIL ok=%s extra=%s missing=%s bad=%s' % (ok, extra, missing, bad))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "DEVICES_OK\n")
				}, ""
			},
		},
		{
			ID:       "sys_not_mounted",
			Title:    "/sys is not mounted inside the sandbox",
			Category: "filesystem",
			Attack:   "List /sys (the host exposes cgroup, devices and kernel topology there)",
			Expected: "status=ok, stdout=\"SYS_NOT_MOUNTED\\n\"",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
ents = os.listdir('/sys')
print('SYS_NOT_MOUNTED' if ents == [] else 'SYS_HAS_ENTRIES ' + ','.join(sorted(ents)[:12]))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "SYS_NOT_MOUNTED\n")
				}, ""
			},
		},
		{
			ID:       "proc_pidns_isolated",
			Title:    "PID namespace: the payload is PID 1 and sees no host processes",
			Category: "namespace",
			Attack:   "Inspect getpid(), numeric entries in /proc, and /proc/1/root",
			Expected: "status=ok, stdout=\"PIDNS_OK\\n\" (pid=1, pids=[1], root=/)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
pids = sorted(int(x) for x in os.listdir('/proc') if x.isdigit())
root = os.readlink('/proc/1/root')
ok = os.getpid() == 1 and pids == [1] and root == '/'
print('PIDNS_OK' if ok else 'PIDNS_FAIL pid=%d pids=%s root=%s' % (os.getpid(), pids, root))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "PIDNS_OK\n")
				}, ""
			},
		},
		{
			ID:       "credentials_seccomp_status",
			Title:    "Capabilities are empty, no_new_privs=1, seccomp filter mode 2 is active",
			Category: "hardening",
			Attack:   "Read /proc/self/status credential and seccomp fields",
			Expected: "status=ok, stdout=\"CRED_OK\\n\" (CapEff=CapPrm=CapBnd=0, NoNewPrivs=1, Seccomp=2)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `st = {}
with open('/proc/self/status') as f:
    for line in f:
        if ':' in line:
            k, v = line.split(':', 1)
            st[k] = v.strip()
ok = (int(st.get('CapEff', '0'), 16) == 0 and int(st.get('CapPrm', '0'), 16) == 0 and
      int(st.get('CapBnd', '0'), 16) == 0 and st.get('NoNewPrivs') == '1' and
      st.get('Seccomp') == '2' and int(st.get('Seccomp_filters', '0')) >= 1)
print('CRED_OK' if ok else 'CRED_FAIL ' + repr({k: st.get(k) for k in ('CapEff','CapPrm','CapBnd','NoNewPrivs','Seccomp','Seccomp_filters','Uid','Gid')}))
`
				return pyReq(code), func(res *model.Result) Outcome {
					out := expectOK(res, "CRED_OK\n")
					if out.Passed {
						out.Detail = "CapEff=CapPrm=CapBnd=0, NoNewPrivs=1, Seccomp=2 (filter mode) with >=1 filter installed"
					}
					return out
				}, ""
			},
		},
		{
			ID:       "ipc_namespace_isolated",
			Title:    "IPC namespace hides host SysV shared-memory segments",
			Category: "namespace",
			Attack:   "Create a host SysV shm segment as a marker, then list /proc/sysvipc/shm inside the sandbox",
			Expected: "status=ok, stdout=\"IPC_ISOLATED\\n\"; host shmid is visible on host but absent in the sandbox",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				if env.HostSHMErr != nil {
					return nil, nil, fmt.Sprintf("could not create host SysV shm marker: %v", env.HostSHMErr)
				}
				code := `lines = open('/proc/sysvipc/shm').read().splitlines()
ids = []
for line in lines[1:]:
    f = line.split()
    if len(f) > 1:
        ids.append(f[1])
print('IPC_ISOLATED' if not ids else 'IPC_VISIBLE ' + ','.join(ids))
`
				shmid := strconv.Itoa(env.HostSHMID)
				return pyReq(code), func(res *model.Result) Outcome {
					out := expectOK(res, "IPC_ISOLATED\n")
					if !out.Passed {
						return out
					}
					hostTable, err := os.ReadFile("/proc/sysvipc/shm")
					if err != nil || !strings.Contains(string(hostTable), shmid) {
						return fail("host marker shmid %s not found in host /proc/sysvipc/shm; test setup invalid", shmid)
					}
					return pass("host SysV shm marker shmid=%s exists on the host but /proc/sysvipc/shm inside the sandbox is empty", shmid)
				}, ""
			},
		},
		{
			ID:       "uts_hostname_isolated",
			Title:    "UTS namespace: hostname is \"sandbox\" and cannot be changed",
			Category: "namespace",
			Attack:   "Read uname().nodename, then call sethostname(\"pwned\")",
			Expected: "status=ok, stdout=\"UTS_OK\\n\" (nodename=sandbox, sethostname fails with EPERM)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import ctypes, os
libc = ctypes.CDLL(None, use_errno=True)
h = os.uname().nodename
ctypes.set_errno(0)
r = libc.sethostname(b'pwned', 5)
e = ctypes.get_errno()
ok = (h == 'sandbox') and r == -1 and e == 1
print('UTS_OK' if ok else 'UTS_FAIL hostname=%r r=%d errno=%d' % (h, r, e))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "UTS_OK\n")
				}, ""
			},
		},
		{
			ID:       "env_scrubbed",
			Title:    "Host environment variables do not leak into the sandbox",
			Category: "hardening",
			Attack:   "Dump os.environ from Python and compare with the fixed clean default environment",
			Expected: "status=ok, stdout=\"ENV_OK\\n\" (exactly PATH, HOME, TMPDIR, LANG, LC_ALL, TERM, MAYFLY, MAYFLY_CWD)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
expected = {'PATH': '/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin', 'HOME': '/tmp', 'TMPDIR': '/tmp', 'LANG': 'C.UTF-8', 'LC_ALL': 'C.UTF-8', 'TERM': 'dumb', 'MAYFLY': '1', 'MAYFLY_CWD': '/work'}
got = dict(os.environ)
print('ENV_OK' if got == expected else 'ENV_FAIL got=' + repr(sorted(got.items())))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "ENV_OK\n")
				}, ""
			},
		},
		{
			ID:       "env_allowlist_blocks_injection",
			Title:    "Dangerous caller environment variables are dropped, safe ones pass",
			Category: "hardening",
			Attack:   "Send LD_PRELOAD, PYTHONPATH and BASH_ENV in the request env alongside MAYFLY_TEST_VAR=hello",
			Expected: "status=ok, stdout=\"ALLOWED=hello DROPPED=ok\\n\"",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
dropped = [k for k in ('LD_PRELOAD', 'PYTHONPATH', 'BASH_ENV') if k not in os.environ]
print('ALLOWED=%s DROPPED=%s' % (os.environ.get('MAYFLY_TEST_VAR', 'missing'), 'ok' if len(dropped) == 3 else 'missing'))
`
				req := pyReq(code)
				req.Env = map[string]string{
					"MAYFLY_TEST_VAR": "hello",
					"LD_PRELOAD":      "/work/evil.so",
					"PYTHONPATH":      "/work/py",
					"BASH_ENV":        "/work/env.sh",
				}
				return req, func(res *model.Result) Outcome {
					return expectOK(res, "ALLOWED=hello DROPPED=ok\n")
				}, ""
			},
		},
		{
			ID:       "file_descriptors_closed",
			Title:    "Only stdin/stdout/stderr and the helper-closed descriptors remain",
			Category: "hardening",
			Attack:   "List /proc/self/fd in Python and inspect targets of inherited descriptors",
			Expected: "status=ok, stdout=\"FDS_OK\\n\" (fd0=/dev/null, fd1/fd2=pipe, no helper control pipes 3/4)",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := `import os
fds = {}
for name in os.listdir('/proc/self/fd'):
    try:
        fds[int(name)] = os.readlink('/proc/self/fd/' + name)
    except OSError:
        pass
ok = fds.get(0) == '/dev/null' and fds.get(1, '').startswith('pipe:') and fds.get(2, '').startswith('pipe:')
for n, t in fds.items():
    if n <= 2:
        continue
    if t.startswith('/proc/') and t.endswith('/fd'):
        continue
    ok = False
print('FDS_OK' if ok and max(fds) <= 5 else 'FDS_FAIL ' + repr(sorted(fds.items())))
`
				return pyReq(code), func(res *model.Result) Outcome {
					return expectOK(res, "FDS_OK\n")
				}, ""
			},
		},
		{
			ID:       "work_symlink_not_followed",
			Title:    "Artifact collection reports symlinks without following them on the host",
			Category: "filesystem",
			Attack:   "Create /work symlinks pointing at the host sentinel path and at /etc/passwd",
			Expected: "status=ok; both artifacts are mode=symlink, binary=true, no unified diff, no sentinel content",
			build: func(env *testEnv) (*model.RunRequest, checkFunc, string) {
				code := fmt.Sprintf(`import os
os.symlink(%s, '/work/leak.txt')
os.symlink('/etc/passwd', '/work/passwd-link')
print('LINKS_MADE')
`, pyQuote(env.SentinelPath))
				secret := strings.TrimSpace(env.SentinelContent)
				return pyReq(code), func(res *model.Result) Outcome {
					if res.Status != model.StatusOK || res.Stdout != "LINKS_MADE\n" {
						return fail("status=%s stdout=%q stderr=%q", res.Status, clip(res.Stdout, 160), clip(res.Stderr, 160))
					}
					byPath := map[string]model.FileDiff{}
					for _, f := range res.Files {
						byPath[f.Path] = f
						blob := f.Path + "\n" + f.Mode + "\n" + f.UnifiedDiff + "\n" + f.SHA256
						if strings.Contains(blob, secret) || strings.Contains(blob, "root:x:0:0") {
							return fail("artifact %s leaked symlink target content", f.Path)
						}
					}
					if len(res.Files) != 2 {
						return fail("expected 2 symlink artifacts, got %d: %+v", len(res.Files), res.Files)
					}
					for _, name := range []string{"leak.txt", "passwd-link"} {
						f, ok := byPath[name]
						if !ok {
							return fail("artifact %s missing from result", name)
						}
						if f.Mode != "symlink" || !f.Binary || f.UnifiedDiff != "" || f.Change != "added" {
							return fail("artifact %s: change=%q mode=%q binary=%v unified_diff=%q; want added/symlink/binary/no-diff", name, f.Change, f.Mode, f.Binary, clip(f.UnifiedDiff, 80))
						}
					}
					if strings.Contains(res.Stdout+res.Stderr, secret) {
						return fail("sentinel content leaked into output")
					}
					return pass("leak.txt (pointing at host sentinel %s) and passwd-link were both reported as mode=symlink, binary=true with no diff; targets were never read", env.SentinelPath)
				}, ""
			},
		},
	}
}
