package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

type Definition struct {
	Value    any
	Priority int
	Merge    bool
}
type LibFunc func(string, Definition) (Definition, error)

func StandardLib() map[string]LibFunc {
	return map[string]LibFunc{
		"lib.mk.default": func(_ string, d Definition) (Definition, error) { d.Priority = -1; return d, nil },
		"lib.mk.force":   func(_ string, d Definition) (Definition, error) { d.Priority = 1; return d, nil },
		"lib.mk.merge": func(_ string, d Definition) (Definition, error) {
			switch d.Value.(type) {
			case []any, map[string]any:
				d.Merge = true
				return d, nil
			}
			return d, fmt.Errorf("merge requires list or object")
		},
		"lib.find.file": func(file string, d Definition) (Definition, error) {
			s, ok := d.Value.(string)
			if !ok {
				return d, fmt.Errorf("expected path")
			}
			if !filepath.IsAbs(s) {
				s = filepath.Join(filepath.Dir(file), s)
			}
			st, e := os.Stat(s)
			if e != nil {
				return d, e
			}
			if !st.Mode().IsRegular() {
				return d, fmt.Errorf("not a regular file: %s", s)
			}
			d.Value = s
			return d, nil
		},
	}
}
func mergeValues(a, b any) (any, error) {
	if reflect.DeepEqual(a, b) {
		return a, nil
	}
	switch x := a.(type) {
	case []any:
		if y, ok := b.([]any); ok {
			return append(append([]any{}, x...), y...), nil
		}
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			z := map[string]any{}
			for k, v := range x {
				z[k] = v
			}
			for k, v := range y {
				if old, ok := z[k]; ok {
					m, e := mergeValues(old, v)
					if e != nil {
						return nil, fmt.Errorf("%s: %w", k, e)
					}
					z[k] = m
				} else {
					z[k] = v
				}
			}
			return z, nil
		}
	}
	return nil, fmt.Errorf("incompatible values %v and %v", a, b)
}
