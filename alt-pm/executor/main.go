// Linux privileged executor. Policy is installed by an administrator, never supplied by the caller.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

const policyPath = "/etc/altos-executor/policy.json"

type Configure struct {
	Hostname string `json:"hostname"`
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
}
type Finalize struct {
	Output  string `json:"output"`
	Publish string `json:"publish"`
}
type Request struct {
	Protocol   string   `json:"protocol"`
	Operation  string   `json:"operation"`
	Root       string   `json:"root"`
	Cache      string   `json:"cache"`
	Tools      string   `json:"tools"`
	Arch       string   `json:"arch"`
	Repository string   `json:"repository"`
	Packages   []string `json:"packages"`
	// Init is metadata selected by the plan: the executor passes it to the
	// backend, which only records it in the stratum description.
	Init      string     `json:"init,omitempty"`
	Configure *Configure `json:"configure,omitempty"`
	Finalize  *Finalize  `json:"finalize,omitempty"`
	Stratum   string     `json:"stratum,omitempty"`
}
type Policy struct {
	Request Request `json:"request"`
	Runner  string  `json:"runner"`
	Backend string  `json:"backend"`
}

func decode(r io.Reader, dst any) error {
	b, e := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if e != nil {
		return e
	}
	if len(b) > 1<<20 {
		return fmt.Errorf("input too large")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(dst); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}
func trusted(p string, dir bool) error {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" {
		return fmt.Errorf("invalid path %q", p)
	}
	for q := p; ; q = filepath.Dir(q) {
		s, e := os.Lstat(q)
		if e != nil {
			return e
		}
		st, ok := s.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || s.Mode().Perm()&022 != 0 || s.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("untrusted path %s", q)
		}
		if q == p {
			if dir && !s.IsDir() || !dir && (!s.Mode().IsRegular() || st.Nlink != 1) {
				return fmt.Errorf("invalid type %s", q)
			}
		} else if !s.IsDir() {
			return fmt.Errorf("invalid ancestor %s", q)
		}
		if q == "/" {
			break
		}
	}
	return nil
}
func tree(p string) error {
	return filepath.WalkDir(p, func(q string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		return trusted(q, d.IsDir())
	})
}

// Finalize paths are administrator-approved in the policy, so the executor may
// create them. They must never point back into the staging rootfs.
func prepareFinalize(r Request) error {
	f := r.Finalize
	if f == nil {
		return nil
	}
	for _, d := range []string{f.Output, f.Publish} {
		if !filepath.IsAbs(d) || filepath.Clean(d) != d || d == "/" {
			return fmt.Errorf("invalid finalize path %q", d)
		}
		if d == r.Root || strings.HasPrefix(d, r.Root+string(os.PathSeparator)) {
			return fmt.Errorf("finalize path inside staging root: %s", d)
		}
		if e := os.MkdirAll(d, 0755); e != nil {
			return e
		}
		if e := trusted(d, true); e != nil {
			return e
		}
	}
	return nil
}
func sameConfigure(x, y *Configure) bool {
	if x == nil || y == nil {
		return x == y
	}
	return x.Hostname == y.Hostname && x.Locale == y.Locale && x.Timezone == y.Timezone
}
func sameFinalize(x, y *Finalize) bool {
	if x == nil || y == nil {
		return x == y
	}
	return x.Output == y.Output && x.Publish == y.Publish
}

var (
	hostnamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	localePattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_@.-]*\.UTF-8$`)
	timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)
)

// configureRoot applies rootfs settings that cannot be expressed as packages.
// This is Core work: the package backend must not write hostname, locale,
// machine-id or init metadata, so userspace and PID 1 stay independent.
func configureRoot(root string, c *Configure) error {
	if c == nil {
		return nil
	}
	if !hostnamePattern.MatchString(c.Hostname) {
		return fmt.Errorf("invalid hostname %q", c.Hostname)
	}
	if !localePattern.MatchString(c.Locale) {
		return fmt.Errorf("invalid locale %q", c.Locale)
	}
	if !timezonePattern.MatchString(c.Timezone) || strings.Contains(c.Timezone, "..") {
		return fmt.Errorf("invalid timezone %q", c.Timezone)
	}
	tz := filepath.Join(root, "usr/share/zoneinfo", c.Timezone)
	if st, e := os.Stat(tz); e != nil || st.IsDir() {
		return fmt.Errorf("timezone %q is not installed in the root", c.Timezone)
	}
	etc := filepath.Join(root, "etc")
	if e := os.MkdirAll(etc, 0755); e != nil {
		return e
	}
	if e := os.WriteFile(filepath.Join(etc, "hostname"), []byte(c.Hostname+"\n"), 0644); e != nil {
		return e
	}
	if e := os.WriteFile(filepath.Join(etc, "locale.conf"), []byte("LANG="+c.Locale+"\n"), 0644); e != nil {
		return e
	}
	localtime := filepath.Join(etc, "localtime")
	if e := os.Remove(localtime); e != nil && !os.IsNotExist(e) {
		return e
	}
	if e := os.Symlink("/usr/share/zoneinfo/"+c.Timezone, localtime); e != nil {
		return e
	}
	// An empty machine-id makes every clone generate its own on first boot.
	if e := os.WriteFile(filepath.Join(etc, "machine-id"), nil, 0644); e != nil {
		return e
	}
	if e := os.Remove(filepath.Join(root, "var/lib/dbus/machine-id")); e != nil && !os.IsNotExist(e) {
		return e
	}
	// sshd generates host keys on first boot; shipping them would clone secrets.
	keys, e := filepath.Glob(filepath.Join(etc, "openssh/ssh_host_*"))
	if e != nil {
		return e
	}
	for _, k := range keys {
		if e := os.Remove(k); e != nil {
			return e
		}
	}
	return nil
}

func validate(r Request, p Policy) error {
	a := p.Request
	if (r.Operation != "install" && r.Operation != "finalize" && r.Operation != "inspect" && r.Operation != "sync") || (r.Operation == "finalize" && r.Finalize == nil) || r.Protocol != "1" || a.Protocol != r.Protocol || a.Operation != r.Operation || r.Root != a.Root || r.Cache != a.Cache || r.Tools != a.Tools || r.Arch != a.Arch || r.Repository != a.Repository || r.Stratum != a.Stratum || r.Init != a.Init || !sameConfigure(r.Configure, a.Configure) || !sameFinalize(r.Finalize, a.Finalize) {
		return fmt.Errorf("request outside administrator policy")
	}
	if r.Operation == "inspect" || r.Operation == "sync" {
		// These operations do not mutate packages by name; keep the fixed plan
		// package set for exact policy matching.
		if len(r.Packages) != len(a.Packages) {
			return fmt.Errorf("invalid package count")
		}
	} else if len(r.Packages) == 0 || len(r.Packages) > len(a.Packages) {
		return fmt.Errorf("invalid package count")
	}
	allowed := map[string]bool{}
	for _, v := range a.Packages {
		allowed[v] = true
	}
	for _, v := range r.Packages {
		if !allowed[v] {
			return fmt.Errorf("package not allowed: %s", v)
		}
		delete(allowed, v)
	}
	return nil
}
func run() error {
	if os.Geteuid() != 0 || len(os.Args) != 1 {
		return fmt.Errorf("executor requires root and no arguments")
	}
	syscall.Umask(022)
	if e := trusted(policyPath, false); e != nil {
		return e
	}
	f, e := os.Open(policyPath)
	if e != nil {
		return e
	}
	defer f.Close()
	var p Policy
	if e = decode(f, &p); e != nil {
		return e
	}
	var r Request
	if e = decode(os.Stdin, &r); e != nil {
		return e
	}
	if e = validate(r, p); e != nil {
		return e
	}
	// Serialize all requests for this fixed policy, without creating a caller-controlled lock file.
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return fmt.Errorf("executor busy: %w", e)
	}
	for _, q := range []string{r.Root, r.Cache, r.Tools} {
		if e = trusted(q, true); e != nil {
			return e
		}
	}
	for _, q := range []string{r.Cache, r.Tools} {
		if e = tree(q); e != nil {
			return e
		}
	}
	if e = prepareFinalize(r); e != nil {
		return e
	}
	for _, q := range []string{p.Runner, p.Backend} {
		if e = trusted(q, false); e != nil {
			return e
		}
		s, _ := os.Stat(q)
		if s.Mode().Perm()&0100 == 0 {
			return fmt.Errorf("not executable: %s", q)
		}
	}
	// The runner independently validates the root tree and mount targets.
	// Configure belongs to Core, so the package backend never receives it.
	backendRequest := r
	backendRequest.Configure = nil
	data, e := json.Marshal(backendRequest)
	if e != nil {
		return e
	}
	// The runner prepares a disposable, empty root. Finalize and inspect run
	// over an already existing rootfs, so the runner would reject them; the
	// backend is invoked directly after the executor has validated paths above.
	var cmd *exec.Cmd
	if r.Operation == "finalize" || r.Operation == "inspect" {
		cmd = exec.Command(p.Backend)
	} else {
		cmd = exec.Command(p.Runner, r.Root, r.Cache, r.Tools, p.Backend)
	}
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/run/current-system/sw/bin:/usr/bin:/usr/sbin:/bin:/sbin", "HOME=/root", "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "SSL_CA_CERT_FILE=/etc/ssl/certs/ca-certificates.crt", "SSL_CA_CERT_PATH=/etc/ssl/certs"}
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	cmd.Stderr = os.Stderr
	out, e := cmd.Output()
	if e != nil {
		return e
	}
	var resp struct {
		Protocol string `json:"protocol"`
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		Output   string `json:"output"`
	}
	if e = decode(bytes.NewReader(out), &resp); e != nil {
		return e
	}
	if resp.Protocol != "1" || !resp.OK {
		return fmt.Errorf("backend failed: %s", strings.TrimSpace(resp.Error))
	}
	// Rootfs configuration runs only after a successful install transaction
	// and only as Core work.
	if r.Operation == "install" {
		if e = configureRoot(r.Root, r.Configure); e != nil {
			return e
		}
	}
	_, e = os.Stdout.Write(out)
	return e
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
