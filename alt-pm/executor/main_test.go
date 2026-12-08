package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicy(t *testing.T) {
	r := Request{Protocol: "1", Operation: "install", Root: "/mnt/root", Cache: "/mnt/cache", Tools: "/opt/tools", Arch: "x86_64", Repository: "https://example.org", Packages: []string{"bash"}}
	p := Policy{Request: r}
	if e := validate(r, p); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Request){func(x *Request) { x.Root = "/etc" }, func(x *Request) { x.Tools = "/tmp/tools" }, func(x *Request) { x.Repository = "https://evil" }, func(x *Request) { x.Packages = []string{"evil"} }, func(x *Request) { x.Packages = []string{"bash", "bash"} }, func(x *Request) { x.Operation = "sync" }, func(x *Request) { x.Init = "runit" }} {
		x := r
		change(&x)
		if validate(x, p) == nil {
			t.Fatal("accepted unauthorized request")
		}
	}
}
func TestPolicyInspectSync(t *testing.T) {
	base := Request{Protocol: "1", Operation: "inspect", Root: "/mnt/root", Cache: "/mnt/cache", Tools: "/opt/tools", Arch: "x86_64", Repository: "https://example.org", Packages: []string{"bash"}}
	p := Policy{Request: base}
	if e := validate(base, p); e != nil {
		t.Fatal(e)
	}
	sync := base
	sync.Operation = "sync"
	ps := Policy{Request: sync}
	if e := validate(sync, ps); e != nil {
		t.Fatal(e)
	}
	bad := base
	bad.Packages = []string{"bash", "bash"}
	if validate(bad, p) == nil {
		t.Fatal("accepted bad inspect package list")
	}
	bad2 := base
	bad2.Operation = "install"
	if validate(bad2, p) == nil {
		t.Fatal("inspect policy authorized install")
	}
}
func TestPolicyFinalize(t *testing.T) {
	r := Request{Protocol: "1", Operation: "finalize", Root: "/mnt/root", Cache: "/mnt/cache", Tools: "/opt/tools", Arch: "x86_64", Repository: "https://example.org", Packages: []string{"bash"}, Finalize: &Finalize{Output: "/mnt/cache/out", Publish: "/alt/stratas/test"}}
	p := Policy{Request: r}
	if e := validate(r, p); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Request){
		func(x *Request) { x.Finalize = nil },
		func(x *Request) { x.Finalize = &Finalize{Output: "/mnt/cache/other", Publish: "/alt/stratas/test"} },
		func(x *Request) { x.Finalize = &Finalize{Output: "/mnt/cache/out", Publish: "/alt/stratas/evil"} },
		func(x *Request) { x.Stratum = "evil" },
	} {
		x := r
		change(&x)
		if validate(x, p) == nil {
			t.Fatal("accepted unauthorized finalize request")
		}
	}
	install := Policy{Request: r}
	install.Request.Operation = "install"
	if validate(r, install) == nil {
		t.Fatal("install policy authorized a finalize operation")
	}
}

func TestDecode(t *testing.T) {
	for _, s := range []string{`{"unknown":1}`, `{} {}`, `{} junk`} {
		var r Request
		if decode(strings.NewReader(s), &r) == nil {
			t.Fatal("accepted", s)
		}
	}
}

func TestConfigureRoot(t *testing.T) {
	root := t.TempDir()
	if e := os.MkdirAll(filepath.Join(root, "usr/share/zoneinfo/Europe"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "usr/share/zoneinfo/Europe/Moscow"), nil, 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.MkdirAll(filepath.Join(root, "etc/openssh"), 0755); e != nil {
		t.Fatal(e)
	}
	hostKey := filepath.Join(root, "etc/openssh/ssh_host_rsa_key")
	if e := os.WriteFile(hostKey, []byte("secret"), 0600); e != nil {
		t.Fatal(e)
	}
	c := &Configure{Hostname: "altos", Locale: "ru_RU.UTF-8", Timezone: "Europe/Moscow"}
	if e := configureRoot(root, c); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/hostname")); string(b) != "altos\n" {
		t.Fatalf("hostname: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/locale.conf")); string(b) != "LANG=ru_RU.UTF-8\n" {
		t.Fatalf("locale.conf: %q", b)
	}
	if target, e := os.Readlink(filepath.Join(root, "etc/localtime")); e != nil || target != "/usr/share/zoneinfo/Europe/Moscow" {
		t.Fatalf("localtime: %q, %v", target, e)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/machine-id")); len(b) != 0 {
		t.Fatalf("machine-id must be empty, got %q", b)
	}
	if _, e := os.Lstat(hostKey); !os.IsNotExist(e) {
		t.Fatalf("ssh host key was not removed")
	}
}

func TestConfigureRootRejects(t *testing.T) {
	root := t.TempDir()
	for _, c := range []*Configure{
		{Hostname: "../bad", Locale: "ru_RU.UTF-8", Timezone: "Europe/Moscow"},
		{Hostname: "altos", Locale: "ru_RU", Timezone: "Europe/Moscow"},
		{Hostname: "altos", Locale: "ru_RU.UTF-8", Timezone: "../../etc"},
	} {
		if e := configureRoot(root, c); e == nil {
			t.Fatalf("accepted invalid configure: %#v", c)
		}
	}
}
