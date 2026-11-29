package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

type moduleDef struct {
	Definition
	Source, Pos string
}

func EvaluateModules(entry string, lib map[string]LibFunc) ([]IREntry, error) {
	defs := map[string][]moduleDef{}
	state := map[string]int{}
	var load func(string) error
	load = func(file string) error {
		a, e := filepath.Abs(file)
		if e != nil {
			return e
		}
		a, e = filepath.EvalSymlinks(a)
		if e != nil {
			return e
		}
		if state[a] == 1 {
			return fmt.Errorf("import cycle: %s", a)
		}
		if state[a] == 2 {
			return nil
		}
		state[a] = 1
		data, e := os.ReadFile(a)
		if e != nil {
			return e
		}
		l := Lexer{src: string(data), line: 1, col: 1}
		t, es := l.Tokenize()
		if len(es) > 0 {
			return fmt.Errorf("%s: %v", a, es)
		}
		p := Parser{toks: t, vars: map[string]bool{}}
		m, e := p.ParseModule()
		if e != nil || len(p.errs) > 0 {
			return fmt.Errorf("%s: %v %v", a, e, p.errs)
		}
		var walk func(string, []*Node) error
		walk = func(prefix string, ns []*Node) error {
			for _, n := range ns {
				key := joinPath(prefix, n.Dotted)
				if n.Type == "let" {
					continue
				}
				if n.Type == "section" {
					if e := walk(key, n.Body.Attrs); e != nil {
						return e
					}
					continue
				}
				if n.Type != "assign" {
					return fmt.Errorf("%s:%s: unsupported declaration", a, n.Pos)
				}
				if key == "imports" {
					if n.Body.Type != "list" {
						return fmt.Errorf("imports must be a list")
					}
					for _, i := range n.Body.Items {
						if i.Type != "path" && i.Type != "string" {
							return fmt.Errorf("invalid import at %s:%s", a, i.Pos)
						}
						if len(i.Parts) > 0 {
							return fmt.Errorf("interpolated import unsupported")
						}
						s := i.Value
						if !filepath.IsAbs(s) {
							s = filepath.Join(filepath.Dir(a), s)
						}
						if e := load(s); e != nil {
							return e
						}
					}
					continue
				}
				if n.Body.Type == "set" {
					if e := walk(key, n.Body.Attrs); e != nil {
						return e
					}
					continue
				}
				d, e := evalNode(a, n.Body, lib)
				if e != nil {
					return fmt.Errorf("%s:%s %s: %w", a, n.Pos, key, e)
				}
				defs[key] = append(defs[key], moduleDef{d, a, n.Pos})
			}
			return nil
		}
		if e := walk("", m.Attrs); e != nil {
			return e
		}
		state[a] = 2
		return nil
	}
	if e := load(entry); e != nil {
		return nil, e
	}
	keys := []string{}
	for k := range defs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []IREntry{}
	for _, k := range keys {
		for i := strings.LastIndex(k, "."); i >= 0; i = strings.LastIndex(k[:i], ".") {
			if _, ok := defs[k[:i]]; ok {
				return nil, fmt.Errorf("parent/child conflict: %s and %s", k[:i], k)
			}
		}
		ds := defs[k]
		sort.SliceStable(ds, func(i, j int) bool {
			if ds[i].Priority != ds[j].Priority {
				return ds[i].Priority > ds[j].Priority
			}
			return ds[i].Source < ds[j].Source
		})
		w := ds[0]
		merge := false
		for _, d := range ds {
			if d.Priority == w.Priority && d.Merge {
				merge = true
			}
		}
		for _, d := range ds[1:] {
			if d.Priority != w.Priority {
				break
			}
			if merge {
				v, e := mergeValues(w.Value, d.Value)
				if e != nil {
					return nil, fmt.Errorf("%s: %w", k, e)
				}
				w.Value = v
			} else if !reflect.DeepEqual(w.Value, d.Value) {
				return nil, fmt.Errorf("conflict %s: %s:%s and %s:%s", k, w.Source, w.Pos, d.Source, d.Pos)
			}
		}
		out = append(out, IREntry{Path: k, Value: w.Value, Pos: w.Source + ":" + w.Pos})
	}
	return out, nil
}
func evalNode(file string, n *Node, lib map[string]LibFunc) (Definition, error) {
	d := Definition{}
	if n == nil {
		return d, fmt.Errorf("missing value")
	}
	switch n.Type {
	case "lambda":
		f, ok := lib[n.Target]
		if !ok {
			return d, fmt.Errorf("unknown function %s", n.Target)
		}
		v, e := evalNode(file, n.Body, lib)
		if e != nil {
			return d, e
		}
		return f(file, v)
	case "path":
		s := n.Value
		if n.PathKind == "rel" {
			s = filepath.Join(filepath.Dir(file), s)
		}
		if n.PathKind == "home" {
			return d, fmt.Errorf("home paths require explicit environment")
		}
		d.Value = s
	case "string":
		if len(n.Parts) > 0 && strings.Contains(n.Value, "${") {
			return d, fmt.Errorf("interpolation not supported in eval")
		}
		d.Value = n.Value
	case "number", "word", "color":
		d.Value = irValue(n)
	case "var":
		return d, fmt.Errorf("unbound variable %s", n.Name)
	case "with":
		v, e := evalNode(file, n.Body, lib)
		if e != nil {
			return d, e
		}
		d.Value = map[string]any{"$with": n.Target, "value": v.Value}
	case "list":
		a := []any{}
		for _, i := range n.Items {
			v, e := evalNode(file, i, lib)
			if e != nil {
				return d, e
			}
			if v.Priority != 0 || v.Merge {
				return d, fmt.Errorf("modifier inside list")
			}
			a = append(a, v.Value)
		}
		d.Value = a
	case "record", "set":
		m := map[string]any{}
		ns := n.Attrs
		if n.Type == "record" {
			ns = n.Pairs
		}
		for _, i := range ns {
			k := i.Dotted
			if k == "" {
				k = i.Name
			}
			if _, ok := m[k]; ok {
				return d, fmt.Errorf("duplicate key %s", k)
			}
			v, e := evalNode(file, i.Body, lib)
			if e != nil {
				return d, e
			}
			if v.Priority != 0 || v.Merge {
				return d, fmt.Errorf("nested modifier unsupported")
			}
			m[k] = v.Value
		}
		d.Value = m
	default:
		return d, fmt.Errorf("unsupported node %s", n.Type)
	}
	return d, nil
}
