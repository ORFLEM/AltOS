// Generic external backend loader; no package-manager-specific commands.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type BackendSpec struct {
	Name, Version, Protocol, Executable string
	Operations                          map[string]bool
	StagingRunner                       string
}

// BackendConfigure is rootfs configuration selected by the plan. It is Core
// work: the request carries it to the executor, which applies it and never
// forwards it to the package backend.
type BackendConfigure struct {
	Hostname string `json:"hostname"`
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
}
type BackendFinalize struct {
	Output  string `json:"output"`
	Publish string `json:"publish"`
}
type BackendRequest struct {
	Protocol   string   `json:"protocol"`
	Operation  string   `json:"operation"`
	Root       string   `json:"root"`
	Cache      string   `json:"cache"`
	Tools      string   `json:"tools"`
	Arch       string   `json:"arch"`
	Repository string   `json:"repository"`
	Packages   []string `json:"packages"`
	// Init is Core metadata for the stratum description. The package backend
	// must not treat it as an instruction to install or configure a PID 1.
	Init      string            `json:"init,omitempty"`
	Configure *BackendConfigure `json:"configure,omitempty"`
	Finalize  *BackendFinalize  `json:"finalize,omitempty"`
	Stratum   string            `json:"stratum,omitempty"`
}
type BackendResponse struct {
	Protocol string `json:"protocol"`
	OK       bool   `json:"ok"`
	Output   string `json:"output"`
	Error    string `json:"error"`
}

func LoadBackend(path string) (BackendSpec, error) {
	var b BackendSpec
	b.Operations = map[string]bool{}
	data, e := os.ReadFile(path)
	if e != nil {
		return b, e
	}
	l := Lexer{src: string(data), line: 1, col: 1}
	t, errs := l.Tokenize()
	if len(errs) > 0 {
		return b, errs[0]
	}
	p := Parser{toks: t, vars: map[string]bool{}}
	m, e := p.ParseModule()
	if e != nil {
		return b, e
	}
	if len(p.errs) > 0 {
		return b, p.errs[0]
	}
	seen := map[string]bool{}
	for _, v := range EmitIR(m) {
		if seen[v.Path] {
			return b, fmt.Errorf("duplicate %s", v.Path)
		}
		seen[v.Path] = true
		s, _ := v.Value.(string)
		switch v.Path {
		case "backend.name":
			b.Name = s
		case "backend.version":
			b.Version = s
		case "backend.protocol":
			b.Protocol = s
		case "backend.executable":
			b.Executable = s
		case "backend.operations":
			a, ok := v.Value.([]any)
			if !ok {
				return b, fmt.Errorf("operations must be list")
			}
			for _, x := range a {
				op, ok := x.(string)
				if !ok || op == "" {
					return b, fmt.Errorf("invalid operation")
				}
				b.Operations[op] = true
			}
		default:
			return b, fmt.Errorf("unknown field %s", v.Path)
		}
	}
	if b.Name == "" || b.Version == "" || b.Protocol != "1" || len(b.Operations) == 0 || !strings.HasPrefix(b.Executable, "./") || filepath.Base(b.Executable) != strings.TrimPrefix(b.Executable, "./") {
		return b, fmt.Errorf("invalid backend manifest")
	}
	b.Executable, e = filepath.Abs(filepath.Join(filepath.Dir(path), b.Executable))
	return b, e
}

// Caller must provide a trusted backend and a disposable staging root.
func (b BackendSpec) Run(ctx context.Context, r BackendRequest) (BackendResponse, error) {
	var out BackendResponse
	if !b.Operations[r.Operation] {
		return out, fmt.Errorf("unsupported operation %q", r.Operation)
	}
	r.Protocol = b.Protocol
	data, e := json.Marshal(r)
	if e != nil {
		return out, e
	}
	cmd := exec.CommandContext(ctx, b.Executable)
	// Configure is Core work and must never reach the package backend, even in
	// unprivileged mock mode where the backend is invoked directly.
	r.Configure = nil
	if b.StagingRunner != "" && r.Operation != "finalize" {
		runner, err := filepath.Abs(b.StagingRunner)
		if err != nil {
			return out, err
		}
		cmd = exec.CommandContext(ctx, runner, r.Root, r.Cache, r.Tools, b.Executable)
	}
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	cmd.Stderr = os.Stderr
	raw, e := cmd.Output()
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.Protocol != b.Protocol || !out.OK {
		return out, fmt.Errorf("backend failed: %s", out.Error)
	}
	return out, nil
}

// Resolve the existing BuildPlan mapping without embedding backend names.
func BackendRequestFromPlan(plan *BuildPlan, manager, root, cache, tools, arch, repo string) (BackendRequest, error) {
	r, _, err := backendRequestFromPlan(plan, manager, root, cache, tools, arch, repo)
	return r, err
}

// OperationRequestFromPlan builds a request for a non-install backend operation
// (inspect or sync) using the same resolved paths and ABI as the install plan.
func OperationRequestFromPlan(plan *BuildPlan, manager, operation, root, cache, tools, arch, repo string) (BackendRequest, error) {
	r, _, err := backendRequestFromPlan(plan, manager, root, cache, tools, arch, repo)
	if err != nil {
		return r, err
	}
	switch operation {
	case "inspect":
		// inspect is read-only over an existing root; no install config needed.
		r.Operation = operation
		r.Configure = nil
	case "sync":
		// sync updates indexes in a disposable staging root via staging-run.
		r.Operation = operation
		r.Configure = nil
	default:
		return r, fmt.Errorf("unsupported backend operation %q", operation)
	}
	return r, nil
}

// FinalizeRequestFromPlan builds a finalize request: manifest, description,
// archive, checksum and publication over an already installed rootfs.
func FinalizeRequestFromPlan(plan *BuildPlan, manager, root, cache, tools, arch, repo, output, publish string) (BackendRequest, error) {
	r, name, err := backendRequestFromPlan(plan, manager, root, cache, tools, arch, repo)
	if err != nil {
		return r, err
	}
	if output == "" {
		output = filepath.Join(r.Cache, "out")
	}
	if publish == "" {
		publish = filepath.Join(plan.Paths.StratasDir, name)
	}
	for _, d := range []string{output, publish} {
		if !filepath.IsAbs(d) || filepath.Clean(d) == "/" || filepath.Clean(d) != d {
			return r, fmt.Errorf("absolute clean finalize paths required")
		}
	}
	r.Finalize = &BackendFinalize{Output: output, Publish: publish}
	r.Stratum = name
	// Packaging runs over an already installed rootfs; it must never trigger a
	// second install transaction.
	r.Operation = "finalize"
	return r, nil
}

func backendRequestFromPlan(plan *BuildPlan, manager, root, cache, tools, arch, repo string) (BackendRequest, string, error) {
	var r BackendRequest
	name, ok := plan.Managers[manager]
	if !ok {
		return r, "", fmt.Errorf("unknown manager %s", manager)
	}
	s, ok := plan.Strata[name]
	if !ok {
		return r, "", fmt.Errorf("unknown stratum %s", name)
	}
	if arch == "" {
		arch = plan.TargetArch
	}
	if cache == "" {
		cache = s.LocalCache
	}
	if repo == "" && len(s.Mirrors) > 0 {
		repo = s.Mirrors[0]
	}
	for _, d := range []string{root, cache, tools} {
		if !filepath.IsAbs(d) || filepath.Clean(d) == "/" {
			return r, "", fmt.Errorf("absolute non-root staging/cache/tools paths required")
		}
	}
	if arch == "" || repo == "" {
		return r, "", fmt.Errorf("architecture and repository required")
	}
	if plan.Hostname == "" || plan.Locale == "" || plan.Timezone == "" {
		return r, "", fmt.Errorf("hostname, locale and timezone required")
	}
	if s.OS != plan.TargetOS || s.Libc != plan.TargetLibc {
		return r, "", fmt.Errorf("ABI mismatch")
	}
	return BackendRequest{
		Protocol:   "1",
		Operation:  "install",
		Root:       root,
		Cache:      cache,
		Tools:      tools,
		Arch:       arch,
		Repository: repo,
		Packages:   append([]string(nil), plan.PackagesByMgr[manager]...),
		Init:       plan.Pid1.Type,
		Configure: &BackendConfigure{
			Hostname: plan.Hostname,
			Locale:   plan.Locale,
			Timezone: plan.Timezone,
		},
	}, name, nil
}
