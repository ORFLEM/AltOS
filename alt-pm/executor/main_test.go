package main

import (
	"strings"
	"testing"
)

func TestPolicy(t *testing.T) {
	r := Request{Protocol: "1", Operation: "install", Root: "/mnt/root", Cache: "/mnt/cache", Tools: "/opt/tools", Arch: "x86_64", Repository: "https://example.org", Packages: []string{"bash"}}
	p := Policy{Request: r}
	if e := validate(r, p); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Request){func(x *Request) { x.Root = "/etc" }, func(x *Request) { x.Tools = "/tmp/tools" }, func(x *Request) { x.Repository = "https://evil" }, func(x *Request) { x.Packages = []string{"evil"} }, func(x *Request) { x.Packages = []string{"bash", "bash"} }, func(x *Request) { x.Operation = "sync" }} {
		x := r
		change(&x)
		if validate(x, p) == nil {
			t.Fatal("accepted unauthorized request")
		}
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
