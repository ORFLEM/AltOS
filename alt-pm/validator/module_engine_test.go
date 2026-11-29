package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModules(t *testing.T) {
	for _, c := range []struct {
		name, root, child string
		want              any
		fail              bool
	}{
		{"priority", `{ imports = [./b.alt]; x = lib.mk.force: 'yes'; }`, `{ x = lib.mk.default: 'no'; }`, "yes", false},
		{"conflict", `{ imports = [./b.alt]; x = 'yes'; }`, `{ x = 'no'; }`, nil, true},
		{"cycle", `{ imports = [./b.alt]; }`, `{ imports = [./a.alt]; }`, nil, true},
		{"merge", `{ imports = [./b.alt]; x = lib.mk.merge: [a]; }`, `{ x = [b]; }`, []any{"a", "b"}, false},
		{"unknown", `{ x = lib.nope: a; }`, `{}`, nil, true},
		{"dedup", `{ imports = [./b.alt, ./b.alt]; }`, `{ x = a; }`, "a", false},
		{"file", `{ x = lib.find.file: './b.alt'; }`, `{}`, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			for n, s := range map[string]string{"a.alt": c.root, "b.alt": c.child} {
				if e := os.WriteFile(filepath.Join(d, n), []byte(s), 0600); e != nil {
					t.Fatal(e)
				}
			}
			ir, e := EvaluateModules(filepath.Join(d, "a.alt"), StandardLib())
			if (e != nil) != c.fail {
				t.Fatalf("unexpected error %v", e)
			}
			if c.fail {
				return
			}
			if c.name == "file" {
				c.want = filepath.Join(d, "b.alt")
			}
			if len(ir) != 1 || !reflect.DeepEqual(ir[0].Value, c.want) {
				t.Fatalf("%#v", ir)
			}
		})
	}
}
