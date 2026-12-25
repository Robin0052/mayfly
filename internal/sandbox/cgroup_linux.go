//go:build linux

package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mayfly/internal/model"
)

// cgroupManager owns a private cgroup v2 subtree ("<base>/mayfly[-uid]") and
// creates one leaf cgroup per sandbox. It only activates when all three
// controllers (cpu, memory, pids) can actually be enabled; otherwise the
// engine reports rlimit fallback honestly instead of pretending to enforce
// aggregate budgets.
type cgroupManager struct {
	enabled bool
	base    string // cgroupfs parent, usually /sys/fs/cgroup
	root    string // directory whose children are per-sandbox cgroups
	reason  string
}

func newCgroupManager(configured string, disabled bool) *cgroupManager {
	m := &cgroupManager{}
	if disabled {
		m.reason = "disabled by --no-cgroup / MAYFLY_CGROUP=off"
		return m
	}
	const cgMount = "/sys/fs/cgroup"
	if _, err := os.Stat(filepath.Join(cgMount, "cgroup.controllers")); err != nil {
		m.reason = "cgroup v2 is not mounted at /sys/fs/cgroup"
		return m
	}
	uid := os.Geteuid()
	base := configured
	if base == "" {
		if uid == 0 {
			base = cgMount
		} else {
			// Common systemd user-delegation locations. They are used only if
			// they exist and are writable; otherwise we fall back cleanly.
			candidates := []string{
				fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service/app.slice", uid, uid),
				fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service", uid, uid),
				fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice", uid),
			}
			for _, c := range candidates {
				if fi, err := os.Stat(c); err == nil && fi.IsDir() {
					if f, err := os.OpenFile(filepath.Join(c, "cgroup.subtree_control"), os.O_WRONLY, 0); err == nil {
						f.Close()
						base = c
						break
					}
				}
			}
			if base == "" {
				m.reason = "cgroup v2 is not delegated to this user (run as root, set MAYFLY_CGROUP_ROOT/--cgroup-root, or accept rlimit fallback)"
				return m
			}
		}
	}
	base = filepath.Clean(base)
	if _, err := os.Stat(filepath.Join(base, "cgroup.controllers")); err != nil {
		m.reason = fmt.Sprintf("%s is not a cgroup v2 directory", base)
		return m
	}
	m.base = base
	rootName := "mayfly"
	if base != cgMount || uid != 0 {
		rootName = fmt.Sprintf("mayfly-%d", uid)
	}
	root := filepath.Join(base, rootName)

	if !cgroupEnableControllers(base) {
		// Not fatal yet: root may already have controllers enabled from a
		// previous run or systemd delegation.
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		m.reason = fmt.Sprintf("create cgroup root: %v", err)
		return m
	}
	_ = cgroupEnableControllers(root)

	probe := filepath.Join(root, fmt.Sprintf("probe-%d-%d", os.Getpid(), time.Now().UnixNano()))
	if err := os.Mkdir(probe, 0755); err != nil {
		m.reason = fmt.Sprintf("create probe cgroup: %v", err)
		return m
	}
	ok := true
	var missing []string
	for _, f := range []string{"cpu.max", "memory.max", "pids.max"} {
		if _, err := os.Stat(filepath.Join(probe, f)); err != nil {
			ok = false
			missing = append(missing, f)
		}
	}
	_ = os.Remove(probe)
	if !ok {
		m.reason = fmt.Sprintf("cgroup controllers cpu/memory/pids are not delegated (missing %s)", strings.Join(missing, ", "))
		return m
	}

	m.enabled = true
	m.root = root
	m.cleanupStale()
	return m
}

// cgroupEnableControllers asks cgroupfs to expose cpu, memory and pids to
// children of dir. Root cgroups and empty delegated directories allow this.
func cgroupEnableControllers(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "cgroup.controllers"))
	if err != nil {
		return false
	}
	have := " " + strings.Join(strings.Fields(string(b)), " ") + " "
	var want []string
	for _, c := range []string{"cpu", "memory", "pids"} {
		if strings.Contains(have, " "+c+" ") {
			want = append(want, "+"+c)
		}
	}
	if len(want) == 0 {
		return false
	}
	// Writing all desired controllers at once avoids transient partial state.
	if err := os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte(strings.Join(want, " ")), 0); err != nil {
		return false
	}
	return true
}

func (m *cgroupManager) cleanupStale() {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), "s-") || strings.HasPrefix(e.Name(), "probe-") {
			p := filepath.Join(m.root, e.Name())
			_ = os.WriteFile(filepath.Join(p, "cgroup.kill"), []byte("1"), 0)
			_ = os.Remove(p)
		}
	}
}

type sandboxCgroup struct {
	mgr  *cgroupManager
	path string
}

func (m *cgroupManager) create(id string, lim model.Limits) (*sandboxCgroup, error) {
	if m == nil || !m.enabled {
		return nil, fmt.Errorf("cgroup v2 is not enabled")
	}
	path := filepath.Join(m.root, "s-"+id)
	if err := os.Mkdir(path, 0755); err != nil {
		// A stale leaf from a crashed run may still exist; try once more after
		// killing it.
		_ = os.WriteFile(filepath.Join(path, "cgroup.kill"), []byte("1"), 0)
		_ = os.Remove(path)
		if err2 := os.Mkdir(path, 0755); err2 != nil {
			return nil, fmt.Errorf("create cgroup: %v", err2)
		}
	}
	fail := func(err error) (*sandboxCgroup, error) {
		_ = os.Remove(path)
		return nil, err
	}
	writes := []struct {
		file  string
		value string
		opt   bool
	}{
		{"memory.max", strconv.FormatInt(int64(lim.MemoryMB)<<20, 10), false},
		{"memory.swap.max", "0", true},
		{"memory.oom.group", "1", true},
		{"pids.max", strconv.Itoa(lim.Pids), false},
		{"cpu.max", fmt.Sprintf("%d 100000", cpuQuota(lim.CPUCores)), false},
	}
	for _, w := range writes {
		if err := os.WriteFile(filepath.Join(path, w.file), []byte(w.value), 0); err != nil {
			if w.opt && os.IsNotExist(err) {
				continue
			}
			if w.opt {
				continue
			}
			return fail(fmt.Errorf("configure %s: %w", w.file, err))
		}
	}
	return &sandboxCgroup{mgr: m, path: path}, nil
}

func cpuQuota(cores float64) int {
	q := int(cores * 100000)
	if q < 1000 {
		q = 1000
	}
	return q
}

func (c *sandboxCgroup) addPID(pid int) error {
	if c == nil {
		return nil
	}
	return os.WriteFile(filepath.Join(c.path, "cgroup.procs"), []byte(strconv.Itoa(pid)), 0)
}

func killPID(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

func (c *sandboxCgroup) kill() {
	if c == nil {
		return
	}
	if err := os.WriteFile(filepath.Join(c.path, "cgroup.kill"), []byte("1"), 0); err == nil {
		return
	}
	// Fallback for kernels without cgroup.kill: SIGKILL every listed task.
	b, err := os.ReadFile(filepath.Join(c.path, "cgroup.procs"))
	if err != nil {
		return
	}
	for _, f := range strings.Fields(string(b)) {
		if pid, err := strconv.Atoi(f); err == nil {
			_ = killPID(pid)
		}
	}
}

type cgroupUsage struct {
	CPUUS       int64
	PeakMemory  int64
	PeakPids    int
	OOMKilled   bool
	readFailed  bool
	readErrText string
}

func (c *sandboxCgroup) usage() cgroupUsage {
	var u cgroupUsage
	if c == nil {
		return u
	}
	if b, err := os.ReadFile(filepath.Join(c.path, "cpu.stat")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == "usage_usec" {
				u.CPUUS, _ = strconv.ParseInt(f[1], 10, 64)
			}
		}
	} else {
		u.readFailed = true
		u.readErrText = err.Error()
	}
	if b, err := os.ReadFile(filepath.Join(c.path, "memory.peak")); err == nil {
		u.PeakMemory, _ = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	}
	if b, err := os.ReadFile(filepath.Join(c.path, "pids.peak")); err == nil {
		u.PeakPids, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if b, err := os.ReadFile(filepath.Join(c.path, "memory.events")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && (f[0] == "oom_kill" || f[0] == "oom_group_kill") {
				if n, _ := strconv.Atoi(f[1]); n > 0 {
					u.OOMKilled = true
				}
			}
		}
	}
	return u
}

// close kills anything left in the leaf and removes it, retrying briefly while
// the kernel tears dying tasks down.
func (c *sandboxCgroup) close() error {
	if c == nil {
		return nil
	}
	c.kill()
	var err error
	for i := 0; i < 40; i++ {
		err = os.Remove(c.path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		c.kill()
		time.Sleep(5 * time.Millisecond)
	}
	return err
}

func (m *cgroupManager) closeRoot() {
	if m == nil || !m.enabled {
		return
	}
	_ = os.Remove(m.root) // only succeeds when empty
}
