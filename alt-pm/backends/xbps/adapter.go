// XBPS adapter: one JSON request and response per line. Logs go to stderr.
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
)

type Request struct {
	Protocol   string   `json:"protocol"`
	Operation  string   `json:"operation"`
	Root       string   `json:"root"`
	Cache      string   `json:"cache"`
	Tools      string   `json:"tools"`
	Arch       string   `json:"arch"`
	Repository string   `json:"repository"`
	Packages   []string `json:"packages"`
}
type Response struct {
	Protocol string `json:"protocol"`
	OK       bool   `json:"ok"`
	Output   string `json:"output,omitempty"`
	Error    string `json:"error,omitempty"`
}

// An explicitly configured HTTP URL opts into HTTP transport.
// Local repositories must use absolute filesystem paths.
// Package trust is independent of transport and must be established separately.
func validateRepository(repo string) error {
	if repo == "" || strings.ContainsAny(repo, "\x00\r\n") {
		return fmt.Errorf("invalid repository")
	}
	if filepath.IsAbs(repo) {
		return nil
	}
	u, err := url.Parse(repo)
	if err != nil || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return fmt.Errorf("repository must be an HTTP(S) URL or absolute local path: %q", repo)
	}
	return nil
}

// Trust bundle is provisioned by the operator from independently verified
// Void keys. SHA256SUMS pins exact plist bytes; it is itself a trusted input.
func bootstrap(r Request) error {
	bundle := filepath.Join(r.Tools, "xbps-trust")
	manifest, err := os.ReadFile(filepath.Join(bundle, "SHA256SUMS"))
	if err != nil {
		return fmt.Errorf("trusted XBPS key bundle required: %w", err)
	}
	keys := map[string][]byte{}
	for _, line := range strings.Split(string(manifest), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !regexp.MustCompile(`^[a-fA-F0-9]{64}$`).MatchString(fields[0]) || !regexp.MustCompile(`^[a-fA-F0-9:-]+\.plist$`).MatchString(fields[1]) {
			return fmt.Errorf("invalid trust manifest entry")
		}
		name := fields[1]
		if _, ok := keys[name]; ok {
			return fmt.Errorf("duplicate key %s", name)
		}
		path := filepath.Join(bundle, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("invalid key file %s", name)
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != strings.ToLower(fields[0]) {
			return fmt.Errorf("key hash mismatch: %s", name)
		}
		keys[name] = data
	}
	if len(keys) == 0 {
		return fmt.Errorf("empty trust bundle")
	}
	// Permit only trusted keys and the selected repository index on bootstrap retry.
	repoDir := "var/db/xbps/" + strings.NewReplacer(":", "_", "/", "_", ".", "_").Replace(r.Repository)
	err = filepath.WalkDir(r.Root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(r.Root, path)
		if e != nil {
			return e
		}
		switch rel {
		case ".", "var", "var/db", "var/db/xbps", "var/db/xbps/keys", "tmp", "var/tmp":
			if !d.IsDir() {
				return fmt.Errorf("expected directory: %s", rel)
			}
			return nil
		case "dev", "proc", "sys":
			if !d.IsDir() {
				return fmt.Errorf("expected directory: %s", rel)
			}
			return filepath.SkipDir
		}
		if rel == repoDir && d.IsDir() {
			return nil
		}
		if rel == repoDir+"/"+r.Arch+"-repodata" && d.Type().IsRegular() {
			return nil
		}
		if filepath.Dir(rel) == "var/db/xbps/keys" && d.Type().IsRegular() {
			if expected, ok := keys[filepath.Base(rel)]; ok {
				actual, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if !bytes.Equal(actual, expected) {
					return fmt.Errorf("existing key mismatch: %s", rel)
				}
				return nil
			}
		}
		return fmt.Errorf("unexpected XBPS bootstrap entry: %s", rel)
	})
	if err != nil {
		return err
	}
	dest := filepath.Join(r.Root, "var/db/xbps/keys")
	if err = os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	for name, data := range keys {
		path := filepath.Join(dest, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func run(r Request) (string, error) {
	if r.Protocol != "1" {
		return "", fmt.Errorf("unsupported protocol")
	}
	for _, p := range []string{r.Root, r.Cache, r.Tools} {
		if !filepath.IsAbs(p) || filepath.Clean(p) == "/" {
			return "", fmt.Errorf("invalid directory %q", p)
		}
	}
	root, e := filepath.EvalSymlinks(r.Root)
	if e != nil || root == "/" || root != filepath.Clean(r.Root) {
		return "", fmt.Errorf("invalid staging root")
	}
	st, e := os.Stat(root)
	if e != nil || !st.IsDir() {
		return "", fmt.Errorf("staging root must exist")
	}
	if r.Arch != "x86_64" && r.Arch != "x86_64-musl" {
		return "", fmt.Errorf("unsupported architecture")
	}
	for _, p := range r.Packages {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+_.-]*$`).MatchString(p) {
			return "", fmt.Errorf("invalid package %q", p)
		}
	}
	args := []string{"-r", root}
	tool := "xbps-install.static"
	switch r.Operation {
	case "inspect":
		tool = "xbps-query.static"
		args = append(args, "-l")
	case "sync", "install":
		if err := validateRepository(r.Repository); err != nil {
			return "", err
		}
		if err := bootstrap(r); err != nil {
			return "", err
		}
		args = append(args, "-c", r.Cache, "-i", "-R", r.Repository)
		if r.Operation == "sync" {
			args = append(args, "-S")
		} else {
			if len(r.Packages) == 0 {
				return "", nil
			}
			args = append(args, "-y")
			args = append(args, r.Packages...)
		}
	default:
		return "", fmt.Errorf("unsupported operation %q", r.Operation)
	}
	cmd := exec.Command(filepath.Join(r.Tools, tool), args...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "XBPS_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "XBPS_ARCH="+r.Arch)
	cmd.Stderr = os.Stderr
	if r.Operation == "inspect" {
		out, e := cmd.Output()
		return string(out), e
	}
	cmd.Stdout = os.Stderr
	if r.Operation == "install" {
		// Sync without -y and without interactive stdin before installation.
		syncCmd := exec.Command(filepath.Join(r.Tools, tool), "-r", root, "-c", r.Cache, "-i", "-R", r.Repository, "-S")
		syncCmd.Env = cmd.Env
		syncCmd.Stdout = os.Stderr
		syncCmd.Stderr = os.Stderr
		if err := syncCmd.Run(); err != nil {
			return "", fmt.Errorf("repository sync: %w", err)
		}
	}
	return "", cmd.Run()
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
