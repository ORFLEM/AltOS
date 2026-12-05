// gen_engine.go — универсальный генератор сервисов по файлу спецификации PID 1.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type SpecFileTemplate struct {
	RelPath  string
	Mode     string
	When     string // "", "has_log"
	Template string
}

type SpecSymlink struct {
	From string
	To   string
	When string // "", "enabled"
}

type InitSpec struct {
	Pid1Type   string
	Pid1Bin    string
	ServiceDir string
	ActiveDir  string
	LogDir     string
	Files      []SpecFileTemplate
	Symlinks   []SpecSymlink
}

type GeneratedArtifact struct {
	Kind    string // "file" | "symlink"
	Path    string // итоговый путь
	Target  string // для symlink: куда указывает ссылка
	Content string // для file: содержимое
	Perm    os.FileMode
}

// ParseInitSpec читает спецификацию PID 1 из плоского IR (полученного из *.spec.alt).
func ParseInitSpec(specIR []IREntry, pid1Override Pid1Spec) (*InitSpec, error) {
	spec := &InitSpec{
		ServiceDir: "/etc/sv",
		ActiveDir:  "/run/altos/service",
		LogDir:     "/var/log/runit",
	}

	for _, e := range specIR {
		switch e.Path {
		case "pid1.type":
			spec.Pid1Type, _ = e.Value.(string)
		case "pid1.bin":
			spec.Pid1Bin, _ = e.Value.(string)
		case "flags.service_dir":
			if v, ok := e.Value.(string); ok && v != "" {
				spec.ServiceDir = v
			}
		case "flags.active_dir":
			if v, ok := e.Value.(string); ok && v != "" {
				spec.ActiveDir = v
			}
		case "flags.log_dir":
			if v, ok := e.Value.(string); ok && v != "" {
				spec.LogDir = v
			}
		case "service_layout.files":
			items, ok := e.Value.([]any)
			if !ok {
				continue
			}
			for _, raw := range items {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				ft := SpecFileTemplate{
					RelPath:  strVal(m["rel_path"]),
					Mode:     firstNonEmpty(strVal(m["mode"]), "0755"),
					When:     strVal(m["when"]),
					Template: strVal(m["template"]),
				}
				if ft.RelPath != "" {
					spec.Files = append(spec.Files, ft)
				}
			}
		case "service_layout.symlinks":
			items, ok := e.Value.([]any)
			if !ok {
				continue
			}
			for _, raw := range items {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				sl := SpecSymlink{
					From: strVal(m["from"]),
					To:   strVal(m["to"]),
					When: firstNonEmpty(strVal(m["when"]), "enabled"),
				}
				if sl.From != "" && sl.To != "" {
					spec.Symlinks = append(spec.Symlinks, sl)
				}
			}
		}
	}

	// Флаги из hardware-conf.alt перекрывают значения по умолчанию из spec-файла
	if pid1Override.ServiceDir != "" {
		spec.ServiceDir = pid1Override.ServiceDir
	}
	if pid1Override.ActiveDir != "" {
		spec.ActiveDir = pid1Override.ActiveDir
	}
	if spec.Pid1Bin == "" {
		return nil, fmt.Errorf("в спецификации PID 1 не задан pid1.bin")
	}
	return spec, nil
}

// RenderServices генерирует список файлов и симлинков для всех сервисов из BuildPlan.
func RenderServices(spec *InitSpec, services []ServiceIR) ([]GeneratedArtifact, error) {
	var out []GeneratedArtifact

	for _, svc := range services {
		if svc.Name == "" {
			continue
		}
		vars := buildServiceVars(spec, svc)

		for _, ft := range spec.Files {
			if ft.When == "has_log" && !svc.Log {
				continue
			}
			perm, err := parseOctalMode(ft.Mode)
			if err != nil {
				return nil, fmt.Errorf("сервис %q: неверный mode %q: %w", svc.Name, ft.Mode, err)
			}
			rel := applyVars(ft.RelPath, vars)
			var fullPath string
			if strings.Contains(ft.RelPath, "{{.Name}}") {
				fullPath = filepath.Join(spec.ServiceDir, rel)
			} else {
				fullPath = filepath.Join(spec.ServiceDir, svc.Name, rel)
			}
			content := applyVars(ft.Template, vars)

			out = append(out, GeneratedArtifact{
				Kind:    "file",
				Path:    fullPath,
				Content: content,
				Perm:    perm,
			})
		}

		for _, sl := range spec.Symlinks {
			if sl.When == "enabled" && svc.Name == "" {
				continue
			}
			srcPath := applyVars(sl.From, vars)
			dstLink := applyVars(sl.To, vars)
			out = append(out, GeneratedArtifact{
				Kind:   "symlink",
				Path:   dstLink,
				Target: srcPath,
			})
		}
	}

	return out, nil
}

// ApplyArtifacts записывает сгенерированные файлы и симлинки в целевой корень (например, / или staging-дир).
func ApplyArtifacts(rootDir string, artifacts []GeneratedArtifact) error {
	for _, a := range artifacts {
		dst := filepath.Join(rootDir, strings.TrimPrefix(a.Path, "/"))
		switch a.Kind {
		case "file":
			if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, []byte(a.Content), a.Perm); err != nil {
				return err
			}
			if err := os.Chmod(dst, a.Perm); err != nil {
				return err
			}
		case "symlink":
			if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				return err
			}
			_ = os.Remove(dst)
			target := a.Target
			if rootDir != "" && rootDir != "/" {
				target = filepath.Join(rootDir, strings.TrimPrefix(a.Target, "/"))
			}
			if err := os.Symlink(target, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func buildServiceVars(spec *InitSpec, svc ServiceIR) map[string]string {
	envKeys := make([]string, 0, len(svc.Env))
	for k := range svc.Env {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)

	var envLines, unitEnv []string
	for _, k := range envKeys {
		v := svc.Env[k]
		envLines = append(envLines, "export "+k+"="+shellQuote(v))
		unitEnv = append(unitEnv, "Environment="+strconv.Quote(k+"="+v))
	}

	var depLines, afterUnits []string
	for _, dep := range svc.After {
		depLines = append(depLines, "sv check "+shellQuote(dep)+" >/dev/null || exit 1")
		switch dep {
		case "network":
			afterUnits = append(afterUnits, "network.target")
		default:
			afterUnits = append(afterUnits, dep+".service")
		}
	}

	onceGuard := ""
	if svc.Restart == "no" {
		onceGuard = "sv once .\n"
	}

	serviceType := "simple"
	restartPolicy := "on-failure"
	if svc.Restart == "no" {
		serviceType = "oneshot"
		restartPolicy = "no"
	} else if svc.Restart == "always" {
		restartPolicy = "always"
	}

	afterLine := ""
	if len(afterUnits) > 0 {
		afterLine = "After=" + strings.Join(afterUnits, " ") + "\n"
	}

	return map[string]string{
		"{{.Name}}":          svc.Name,
		"{{.Exec}}":          svc.Exec,
		"{{.ServiceDir}}":    spec.ServiceDir,
		"{{.ActiveDir}}":     spec.ActiveDir,
		"{{.LogDir}}":        spec.LogDir,
		"{{.ServiceType}}":   serviceType,
		"{{.RestartPolicy}}": restartPolicy,
		"{{.AfterUnits}}":    afterLine,
		"{{.Environment}}":   joinWithTrailingNewline(unitEnv),
		"{{.EnvExports}}":    joinWithTrailingNewline(envLines),
		"{{.AfterChecks}}":   joinWithTrailingNewline(depLines),
		"{{.OnceGuard}}":     onceGuard,
	}
}

func applyVars(tmpl string, vars map[string]string) string {
	res := tmpl
	for k, v := range vars {
		res = strings.ReplaceAll(res, k, v)
	}
	return res
}

func joinWithTrailingNewline(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func parseOctalMode(s string) (os.FileMode, error) {
	var mode uint32
	_, err := fmt.Sscanf(s, "%o", &mode)
	if err != nil {
		return 0, err
	}
	return os.FileMode(mode), nil
}

func strVal(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
