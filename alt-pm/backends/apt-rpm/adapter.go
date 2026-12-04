// APT-RPM adapter: one JSON request and response per line. Logs go to stderr.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

type Request struct {
	Protocol   string     `json:"protocol"`
	Operation  string     `json:"operation"`
	Root       string     `json:"root"`
	Cache      string     `json:"cache"`
	Tools      string     `json:"tools"`
	Arch       string     `json:"arch"`
	Repository string     `json:"repository"`
	Packages   []string   `json:"packages"`
	Configure  *Configure `json:"configure,omitempty"`
}

// Configure carries the rootfs settings that cannot be expressed as packages.
// It is applied once, after the install transaction, and is idempotent.
type Configure struct {
	Hostname string `json:"hostname"`
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
}
type Response struct {
	Protocol string `json:"protocol"`
	OK       bool   `json:"ok"`
	Output   string `json:"output,omitempty"`
	Error    string `json:"error,omitempty"`
}

// The toolroot is an operator-provisioned flat copy of apt-rpm, rpm and the
// apt methods with all their shared libraries. Nothing is read from the host
// package manager configuration.
const (
	toolroot    = "apt-rpm"
	trustDir    = "apt-rpm-trust"
	aptboxTmpl  = "aptbox-template"
	keysName    = "keys.asc"
	checksums   = "SHA256SUMS"
	methodsPath = "lib64/apt/methods"
)

func cleanPath(p string, root bool) error {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return fmt.Errorf("invalid path %q", p)
	}
	if root && p == "/" {
		return fmt.Errorf("invalid path %q", p)
	}
	if strings.ContainsAny(p, "\"\\\x00\r\n") {
		return fmt.Errorf("invalid path %q", p)
	}
	return nil
}

// The repository is the branch root: apt appends the architecture and the
// "classic" component. Package trust is independent of transport and comes
// from the operator-provisioned key bundle.
func validateRepository(repo string) (string, error) {
	if repo == "" || strings.ContainsAny(repo, "\x00\r\n\t \"'\\#?") {
		return "", fmt.Errorf("invalid repository")
	}
	repo = strings.TrimSuffix(repo, "/")
	if repo == "" {
		return "", fmt.Errorf("invalid repository")
	}
	if filepath.IsAbs(repo) {
		if filepath.Clean(repo) != repo {
			return "", fmt.Errorf("invalid local repository")
		}
		return "file:" + repo, nil
	}
	u, err := url.Parse(repo)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.RawQuery != "" {
		return "", fmt.Errorf("repository must be an HTTP(S)/FTP URL or an absolute local path: %q", repo)
	}
	switch u.Scheme {
	case "http", "https", "ftp":
		return repo, nil
	}
	return "", fmt.Errorf("unsupported repository scheme %q", u.Scheme)
}

var (
	hostnamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	localePattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_@.-]*\.UTF-8$`)
	timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)
)

// Configure is a projection of the build plan: the adapter validates and
// applies it. Empty fields are rejected instead of silently defaulting.
func validateConfigure(r Request) error {
	c := r.Configure
	if c == nil {
		return nil
	}
	if r.Operation != "install" {
		return fmt.Errorf("configure requires install")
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
	return nil
}

// Services are derived from the requested packages, so the plan does not need
// ALT-specific unit names. Unit existence is checked after the transaction.
func serviceUnits(packages []string) []string {
	var units []string
	seen := map[string]bool{}
	add := func(u string) {
		if !seen[u] {
			seen[u] = true
			units = append(units, u)
		}
	}
	for _, p := range packages {
		switch p {
		case "openssh-server":
			add("sshd.service")
		case "NetworkManager":
			add("NetworkManager.service")
		}
	}
	return units
}

// The trust bundle is provisioned by the operator from independently verified
// ALT keys. SHA256SUMS pins the exact armored key bytes.
func trustedKeys(tools string) ([]string, error) {
	dir := filepath.Join(tools, trustDir)
	manifest, err := os.ReadFile(filepath.Join(dir, checksums))
	if err != nil {
		return nil, fmt.Errorf("trusted APT-RPM key bundle required: %w", err)
	}
	var paths []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(manifest), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !regexp.MustCompile(`^[a-fA-F0-9]{64}$`).MatchString(fields[0]) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.asc$`).MatchString(fields[1]) {
			return nil, fmt.Errorf("invalid trust manifest entry")
		}
		name := fields[1]
		if seen[name] {
			return nil, fmt.Errorf("duplicate key %s", name)
		}
		seen[name] = true
		path := filepath.Join(dir, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid key file %s", name)
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != strings.ToLower(fields[0]) {
			return nil, fmt.Errorf("key hash mismatch: %s", name)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return nil, fmt.Errorf("empty key file %s", name)
		}
		paths = append(paths, path)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("empty trust bundle")
	}
	return paths, nil
}

// staging-run requires an empty root and pre-creates the mount points.
// The adapter adds everything apt-rpm and rpm scriptlets expect.
func prepareRoot(root string) error {
	dirs := []struct {
		rel  string
		perm os.FileMode
	}{
		{"dev", 0755}, {"proc", 0755}, {"sys", 0755}, {"tmp", 01777},
		{"var", 0755}, {"var/tmp", 01777}, {"var/lib/rpm", 0755},
		{"tmp/.private", 0711}, {"tmp/.private/root", 0700},
	}
	for _, d := range dirs {
		p := filepath.Join(root, d.rel)
		if err := os.MkdirAll(p, d.perm); err != nil {
			return err
		}
		if d.perm&os.ModePerm != 0755 {
			if err := os.Chmod(p, d.perm); err != nil {
				return err
			}
		}
	}
	return nil
}

// rpm's "filesystem" package owns /proc and /sys and chowns them during
// unpack. That is impossible on a mounted procfs/sysfs, the whole seed
// transaction fails and every following scriptlet dies with status 127.
// The mounts live in the adapters private namespace, so dropping them here
// is safe and leaves plain empty directories for the package. Scriptlets do
// not need /proc or /sys to run.
func releaseMountpoints(root string) {
	if os.Geteuid() != 0 {
		return
	}
	for _, d := range []string{"proc", "sys"} {
		p := filepath.Join(root, d)
		if err := syscall.Unmount(p, 0); err != nil && err != syscall.EINVAL && err != syscall.ENOENT {
			fmt.Fprintf(os.Stderr, "WARN: umount %s: %v\n", p, err)
		}
	}
}

func mkdev(major, minor uint64) uint64 {
	return (major&0xfff)<<8 | (minor & 0xff) | ((minor &^ 0xff) << 12)
}

// Device nodes are only needed when the adapter is not launched through
// staging-run; rpm scriptlets then use them. Creating them requires root.
func makeDevices(root string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	specs := [][3]uint64{
		{1, 3, 0666}, {1, 5, 0666}, {1, 7, 0666},
		{1, 8, 0666}, {1, 9, 0666}, {5, 0, 0666},
	}
	names := []string{"null", "zero", "full", "random", "urandom", "tty"}
	for i, s := range specs {
		p := filepath.Join(root, "dev", names[i])
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if err := syscall.Mknod(p, syscall.S_IFCHR|uint32(s[2]), int(mkdev(s[0], s[1]))); err != nil {
			return fmt.Errorf("device %s: %w", names[i], err)
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(src, p)
		if e != nil {
			return e
		}
		target := filepath.Join(dst, rel)
		info, e := d.Info()
		if e != nil {
			return e
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported aptbox template entry: %s", rel)
		}
		data, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

// The aptbox is a private copy of the ALT apt configuration: apt-rpm needs
// vendors.list.d and pkgpriorities, which are absent from an empty rootfs.
func buildAptbox(r Request, uri string) (string, error) {
	tmpl := filepath.Join(r.Tools, aptboxTmpl)
	if st, e := os.Stat(tmpl); e != nil || !st.IsDir() {
		return "", fmt.Errorf("aptbox template required: %s", tmpl)
	}
	box := filepath.Join(r.Cache, "aptbox")
	if e := os.RemoveAll(box); e != nil {
		return "", e
	}
	if e := copyTree(tmpl, box); e != nil {
		return "", e
	}
	// Only the repository selected by the request may be enabled.
	for _, dir := range []string{"sources.list.d"} {
		entries, e := os.ReadDir(filepath.Join(box, dir))
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
		for _, entry := range entries {
			if e := os.Remove(filepath.Join(box, dir, entry.Name())); e != nil {
				return "", e
			}
		}
	}
	sources := fmt.Sprintf("rpm %s %s classic\nrpm %s noarch classic\n", uri, r.Arch, uri)
	if e := os.WriteFile(filepath.Join(box, "sources.list"), []byte(sources), 0644); e != nil {
		return "", e
	}
	for _, d := range []string{"state/lists/partial", "archives/partial"} {
		if e := os.MkdirAll(filepath.Join(r.Cache, d), 0755); e != nil {
			return "", e
		}
	}
	conf := filepath.Join(r.Cache, "apt.conf")
	body := strings.Join([]string{
		fmt.Sprintf("RPM::RootDir \"%s\";", r.Root),
		fmt.Sprintf("Dir::Etc \"%s\";", box),
		fmt.Sprintf("Dir::State \"%s\";", filepath.Join(r.Cache, "state")),
		fmt.Sprintf("Dir::Cache \"%s\";", r.Cache),
		fmt.Sprintf("Dir::Bin::methods \"%s\";", filepath.Join(r.Tools, toolroot, methodsPath)),
		fmt.Sprintf("APT::Architecture \"%s\";", r.Arch),
		fmt.Sprintf("APT::Architectures { \"%s\"; \"noarch\"; };", r.Arch),
		`RPM::Allow-Duplicated { "^gpg-pubkey$"; };`,
		`RPM::Allow-Duplicated-Warning "false";`,
	}, "\n") + "\n"
	if e := os.WriteFile(conf, []byte(body), 0644); e != nil {
		return "", e
	}
	return conf, nil
}

type runner struct {
	bin string
	env []string
}

func newRunner(r Request) *runner {
	lib := filepath.Join(r.Tools, toolroot, "lib")
	lib64 := filepath.Join(r.Tools, toolroot, "lib64")
	// Tools found through the toolroot win; the inherited PATH only provides
	// ordinary host utilities (sh, coreutils) to the toolroot binaries.
	hostPath := os.Getenv("PATH")
	if hostPath == "" {
		hostPath = "/usr/bin:/bin:/usr/sbin:/sbin"
	}
	env := []string{
		"PATH=" + filepath.Join(r.Tools, toolroot, "bin") + ":" + hostPath,
		"HOME=/root",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"LD_LIBRARY_PATH=" + lib64 + ":" + lib,
		"RPM_CONFIGDIR=" + filepath.Join(r.Tools, toolroot, "lib/rpm"),
	}
	for _, k := range []string{"SSL_CA_CERT_FILE", "SSL_CA_CERT_PATH"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return &runner{bin: filepath.Join(r.Tools, toolroot, "bin"), env: env}
}

func (x *runner) run(tool string, args ...string) error {
	cmd := exec.Command(filepath.Join(x.bin, tool), args...)
	cmd.Env = x.env
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}

func (x *runner) output(tool string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(x.bin, tool), args...)
	cmd.Env = x.env
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", tool, err)
	}
	return string(out), nil
}

func install(r Request, conf string) error {
	phases := [][]string{{"basesystem"}}
	var rest []string
	for _, p := range r.Packages {
		switch p {
		case "basesystem":
		case "interactivesystem":
			phases = append(phases, []string{"interactivesystem"})
		default:
			rest = append(rest, p)
		}
	}
	if len(rest) > 0 {
		phases = append(phases, rest)
	}
	x := newRunner(r)
	for _, phase := range phases {
		args := append([]string{"-c", conf, "install", "-y"}, phase...)
		if err := x.run("apt-get", args...); err != nil {
			return err
		}
	}
	// The alt-os-release trigger needs the private tmp directories created
	// above; retry once if the first transaction still failed to create it.
	if _, err := os.Stat(filepath.Join(r.Root, "etc/os-release")); err != nil {
		fmt.Fprintln(os.Stderr, "WARN: os-release missing, reinstalling alt-os-release")
		if e := x.run("apt-get", "-c", conf, "install", "-y", "--reinstall", "alt-os-release"); e != nil {
			fmt.Fprintf(os.Stderr, "WARN: alt-os-release reinstall: %v\n", e)
		}
	}
	if _, err := os.Stat(filepath.Join(r.Root, "etc/os-release")); err != nil {
		return fmt.Errorf("/etc/os-release was not created")
	}
	return nil
}

// reconfigure turns a just-installed rootfs into a bootable stratum. It mirrors
// the manual steps from the build script and is safe to run twice.
func reconfigure(r Request) error {
	c := r.Configure
	if c == nil {
		return nil
	}
	root := r.Root
	tz := filepath.Join(root, "usr/share/zoneinfo", c.Timezone)
	if st, err := os.Stat(tz); err != nil || st.IsDir() {
		return fmt.Errorf("timezone %q is not installed in the root", c.Timezone)
	}
	etc := filepath.Join(root, "etc")
	if err := os.MkdirAll(etc, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(etc, "hostname"), []byte(c.Hostname+"\n"), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(etc, "locale.conf"), []byte("LANG="+c.Locale+"\n"), 0644); err != nil {
		return err
	}
	localtime := filepath.Join(etc, "localtime")
	if err := os.Remove(localtime); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Symlink("/usr/share/zoneinfo/"+c.Timezone, localtime); err != nil {
		return err
	}
	// An empty machine-id makes every clone generate its own on first boot.
	if err := os.WriteFile(filepath.Join(etc, "machine-id"), nil, 0644); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(root, "var/lib/dbus/machine-id")); err != nil && !os.IsNotExist(err) {
		return err
	}
	// sshd generates host keys on first boot; shipping them would clone secrets.
	keys, err := filepath.Glob(filepath.Join(etc, "openssh/ssh_host_*"))
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := os.Remove(k); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "sbin"), 0755); err != nil {
		return err
	}
	init := filepath.Join(root, "sbin/init")
	if _, err := os.Lstat(init); os.IsNotExist(err) {
		if err := os.Symlink("/lib/systemd/systemd", init); err != nil {
			return err
		}
	}
	units := serviceUnits(r.Packages)
	if len(units) == 0 {
		return nil
	}
	return enableServices(root, units)
}

// enableServices uses the host systemctl in offline mode: the target units are
// read, but nothing from the target is executed. Host and stratum share p11.
func enableServices(root string, units []string) error {
	systemctl := filepath.Join(root, "usr/bin/systemctl")
	if st, err := os.Stat(systemctl); err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0100 == 0 {
		return fmt.Errorf("systemctl is required to enable services")
	}
	for _, u := range units {
		found := false
		for _, dir := range []string{"usr/lib/systemd/system", "lib/systemd/system", "etc/systemd/system"} {
			st, err := os.Stat(filepath.Join(root, dir, u))
			if err == nil && st.Mode().IsRegular() {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("service unit %s is not installed", u)
		}
	}
	cmd := exec.Command("systemctl", append([]string{"--root=" + root, "enable"}, units...)...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl enable: %w", err)
	}
	return nil
}

func run(r Request) (string, error) {
	if r.Protocol != "1" {
		return "", fmt.Errorf("unsupported protocol")
	}
	for _, p := range []string{r.Root, r.Cache, r.Tools} {
		if err := cleanPath(p, true); err != nil {
			return "", err
		}
	}
	if err := validateConfigure(r); err != nil {
		return "", err
	}
	root, e := filepath.EvalSymlinks(r.Root)
	if e != nil || root != filepath.Clean(r.Root) {
		return "", fmt.Errorf("invalid staging root")
	}
	st, e := os.Stat(root)
	if e != nil || !st.IsDir() {
		return "", fmt.Errorf("staging root must exist")
	}
	if r.Arch != "x86_64" {
		return "", fmt.Errorf("unsupported architecture")
	}
	if len(r.Packages) == 0 && r.Operation == "install" {
		return "", fmt.Errorf("no packages requested")
	}
	hasBase := false
	for _, p := range r.Packages {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+_.-]*$`).MatchString(p) {
			return "", fmt.Errorf("invalid package %q", p)
		}
		if p == "basesystem" {
			hasBase = true
		}
	}
	for _, tool := range []string{"apt-get", "rpm"} {
		p := filepath.Join(r.Tools, toolroot, "bin", tool)
		s, e := os.Stat(p)
		if e != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0100 == 0 {
			return "", fmt.Errorf("missing executable %s", p)
		}
	}
	switch r.Operation {
	case "inspect":
		x := newRunner(r)
		return x.output("rpm", "--root", root, "-qa")
	case "sync", "install":
		uri, err := validateRepository(r.Repository)
		if err != nil {
			return "", err
		}
		keys, err := trustedKeys(r.Tools)
		if err != nil {
			return "", err
		}
		if err := prepareRoot(root); err != nil {
			return "", err
		}
		releaseMountpoints(root)
		if err := makeDevices(root); err != nil {
			return "", err
		}
		x := newRunner(r)
		if err := os.MkdirAll(filepath.Join(root, "var/lib/rpm"), 0755); err != nil {
			return "", err
		}
		if err := x.run("rpm", "--root", root, "--initdb"); err != nil {
			return "", err
		}
		args := append([]string{"--root", root, "--import"}, keys...)
		if err := x.run("rpm", args...); err != nil {
			return "", err
		}
		conf, err := buildAptbox(r, uri)
		if err != nil {
			return "", err
		}
		if err := x.run("apt-get", "-c", conf, "update"); err != nil {
			return "", err
		}
		if r.Operation == "sync" {
			return "", nil
		}
		if !hasBase {
			return "", fmt.Errorf("basesystem must be requested first")
		}
		if err := install(r, conf); err != nil {
			return "", err
		}
		if err := reconfigure(r); err != nil {
			return "", err
		}
		return "", nil
	}
	return "", fmt.Errorf("unsupported operation %q", r.Operation)
}

func main() {
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(make([]byte, 4096), 4<<20)
	enc := json.NewEncoder(os.Stdout)
	for s.Scan() {
		var r Request
		resp := Response{Protocol: "1"}
		e := json.Unmarshal(s.Bytes(), &r)
		if e == nil {
			resp.Output, e = run(r)
		}
		resp.OK = e == nil
		if e != nil {
			resp.Error = e.Error()
		}
		if enc.Encode(resp) != nil {
			return
		}
	}
	if s.Err() != nil {
		fmt.Fprintln(os.Stderr, s.Err())
		os.Exit(1)
	}
}
