// resolve.go — этап B: семантическая проверка IR (stratas, ABI/libc, PID 1,
// повторные объявления и конфликты) и сборка BuildPlan под структуру /alt/*.
package main

import (
	"fmt"
	"sort"
	"strings"
)

type StratumSpec struct {
	Name       string   `json:"name"`
	Manager    string   `json:"manager"`
	OS         string   `json:"os"`
	Libc       string   `json:"libc"`
	Mirrors    []string `json:"mirrors,omitempty"`
	LocalCache string   `json:"localCache,omitempty"`
}

type Pid1Spec struct {
	Type       string `json:"type"`
	Generator  string `json:"generator"`
	ServiceDir string `json:"serviceDir"`
	ActiveDir  string `json:"activeDir"`
}

type ServiceIR struct {
	Name    string            `json:"name"`
	Exec    string            `json:"exec"`
	Script  string            `json:"script,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	After   []string          `json:"after,omitempty"`
	Restart string            `json:"restart"`
	Log     bool              `json:"log"`
}

type AltPaths struct {
	Root        string `json:"root"`
	StratasDir  string `json:"stratasDir"`
	ProfilesDir string `json:"profilesDir"`
	RuntimeDir  string `json:"runtimeDir"`
}

type BuildPlan struct {
	Paths         AltPaths               `json:"paths"`
	TargetArch    string                 `json:"targetArch,omitempty"`
	KernelVariant string                 `json:"kernelVariant,omitempty"`
	InitrdModules []string               `json:"initrdModules,omitempty"`
	TargetOS      string                 `json:"targetOs"`
	TargetLibc    string                 `json:"targetLibc"`
	Hostname      string                 `json:"hostname"`
	Locale        string                 `json:"locale"`
	Timezone      string                 `json:"timezone"`
	Pid1          Pid1Spec               `json:"pid1"`
	Strata        map[string]StratumSpec `json:"strata"`
	Managers      map[string]string      `json:"managers"`
	PackagesByMgr map[string][]string    `json:"packagesByMgr"`
	Services      []ServiceIR            `json:"services"`
}

func Resolve(stratasIR, hwIR, cfgIR []IREntry) (*BuildPlan, []error) {
	var errs []error
	addErr := func(pos, path, msg string) {
		if pos != "" {
			errs = append(errs, fmt.Errorf("%s (%s): %s", pos, path, msg))
		} else {
			errs = append(errs, fmt.Errorf("(%s): %s", path, msg))
		}
	}

	plan := &BuildPlan{
		Paths: AltPaths{
			Root:        "/alt",
			StratasDir:  "/alt/stratas",
			ProfilesDir: "/alt/profiles",
			RuntimeDir:  "/alt/runtime",
		},
		Hostname:      "altos",
		Locale:        "ru_RU.UTF-8",
		Timezone:      "Europe/Moscow",
		Strata:        map[string]StratumSpec{},
		Managers:      map[string]string{},
		PackagesByMgr: map[string][]string{},
		Services:      []ServiceIR{},
	}

	// Отслеживаем уже заданные ключи для выявления повторных объявлений и конфликтов.
	seenStrataField := map[string]any{}
	seenManagers := map[string]string{}
	seenHWField := map[string]any{}
	seenCfgField := map[string]any{}

	recordOnce := func(store map[string]any, key, pos string, val any) bool {
		prev, exists := store[key]
		if !exists {
			store[key] = val
			return true
		}
		if fmt.Sprintf("%#v", prev) == fmt.Sprintf("%#v", val) {
			addErr(pos, key, "повторное объявление опции")
		} else {
			addErr(pos, key, fmt.Sprintf("конфликт значений: уже задано %v, получено %v", prev, val))
		}
		return false
	}

	// 1. Парсим stratas.alt из плоского IR
	for _, e := range stratasIR {
		switch {
		case strings.HasPrefix(e.Path, "stratas.") && strings.HasSuffix(e.Path, ".manager"):
			sName := extractMiddle(e.Path, "stratas.", ".manager")
			mgr, ok := e.Value.(string)
			if !ok || mgr == "" {
				addErr(e.Pos, e.Path, "ожидалось непустое имя пакетного менеджера")
				continue
			}
			recordOnce(seenStrataField, e.Path, e.Pos, mgr)
			spec := plan.Strata[sName]
			spec.Name = sName
			spec.Manager = mgr
			plan.Strata[sName] = spec

		case strings.HasPrefix(e.Path, "stratas.") && strings.HasSuffix(e.Path, ".abi.os"):
			sName := extractMiddle(e.Path, "stratas.", ".abi.os")
			osVal, ok := e.Value.(string)
			if !ok || osVal == "" {
				addErr(e.Pos, e.Path, "ожидалась строка для abi.os")
				continue
			}
			recordOnce(seenStrataField, e.Path, e.Pos, osVal)
			spec := plan.Strata[sName]
			spec.Name = sName
			spec.OS = osVal
			plan.Strata[sName] = spec

		case strings.HasPrefix(e.Path, "stratas.") && strings.HasSuffix(e.Path, ".abi.libc"):
			sName := extractMiddle(e.Path, "stratas.", ".abi.libc")
			libcVal, ok := e.Value.(string)
			if !ok || libcVal == "" {
				addErr(e.Pos, e.Path, "ожидалась строка для abi.libc")
				continue
			}
			recordOnce(seenStrataField, e.Path, e.Pos, libcVal)
			spec := plan.Strata[sName]
			spec.Name = sName
			spec.Libc = libcVal
			plan.Strata[sName] = spec

		case strings.HasPrefix(e.Path, "stratas.") && strings.HasSuffix(e.Path, ".localCache"):
			sName := extractMiddle(e.Path, "stratas.", ".localCache")
			cacheVal, ok := e.Value.(string)
			if !ok || cacheVal == "" {
				addErr(e.Pos, e.Path, "ожидался путь для localCache")
				continue
			}
			recordOnce(seenStrataField, e.Path, e.Pos, cacheVal)
			spec := plan.Strata[sName]
			spec.Name = sName
			spec.LocalCache = cacheVal
			plan.Strata[sName] = spec

		case strings.HasPrefix(e.Path, "stratas.") && strings.HasSuffix(e.Path, ".mirrors"):
			name := extractMiddle(e.Path, "stratas.", ".mirrors")
			vals, ok := stringList(e.Value)
			if !ok || len(vals) == 0 {
				addErr(e.Pos, e.Path, "expected nonempty mirror list")
				continue
			}
			if !recordOnce(seenStrataField, e.Path, e.Pos, vals) {
				continue
			}
			spec := plan.Strata[name]
			spec.Name = name
			spec.Mirrors = vals
			plan.Strata[name] = spec
		case strings.HasPrefix(e.Path, "managers."):
			mgr := strings.TrimPrefix(e.Path, "managers.")
			sName, ok := e.Value.(string)
			if !ok || sName == "" {
				addErr(e.Pos, e.Path, "ожидалось имя страты для пакетника")
				continue
			}
			if prevStratum, exists := seenManagers[mgr]; exists {
				if prevStratum == sName {
					addErr(e.Pos, e.Path, fmt.Sprintf("повторное объявление пакетника %q", mgr))
				} else {
					addErr(e.Pos, e.Path, fmt.Sprintf("конфликт маппинга пакетника %q: уже привязан к %q, получено %q", mgr, prevStratum, sName))
				}
				continue
			}
			seenManagers[mgr] = sName
			plan.Managers[mgr] = sName
		}
	}

	// Проверяем, что каждый замапленный пакетник ссылается на существующую страту
	for mgr, sName := range plan.Managers {
		if _, exists := plan.Strata[sName]; !exists {
			addErr("", "managers."+mgr, fmt.Sprintf("пакетник %q ссылается на не объявленную страту %q", mgr, sName))
		}
	}

	// 2. Парсим hardware-conf.alt
	for _, e := range hwIR {
		switch e.Path {
		case "target.arch":
			plan.TargetArch, _ = e.Value.(string)
			if plan.TargetArch == "" {
				addErr(e.Pos, e.Path, "expected architecture")
			}
		case "boot.kernel.variant":
			plan.KernelVariant, _ = e.Value.(string)
			if plan.KernelVariant == "" {
				addErr(e.Pos, e.Path, "expected kernel variant")
			}
		case "boot.kernel.initrdModules":
			var ok bool
			plan.InitrdModules, ok = stringList(e.Value)
			if !ok {
				addErr(e.Pos, e.Path, "expected module list")
			}
		case "target.abi.os":
			if v, ok := e.Value.(string); ok {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.TargetOS = v
			}
		case "target.abi.libc":
			if v, ok := e.Value.(string); ok {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.TargetLibc = v
			}
		case "boot.pid1.type":
			if v, ok := e.Value.(string); ok {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.Pid1.Type = v
			}
		case "boot.pid1.generator":
			if v, ok := e.Value.(string); ok {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.Pid1.Generator = v
			}
		case "boot.pid1.serviceDir":
			if v, ok := e.Value.(string); ok && v != "" {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.Pid1.ServiceDir = v
			}
		case "boot.pid1.activeDir":
			if v, ok := e.Value.(string); ok && v != "" {
				recordOnce(seenHWField, e.Path, e.Pos, v)
				plan.Pid1.ActiveDir = v
			}
		}
	}

	if plan.Pid1.Type == "" {
		addErr("", "boot.pid1.type", "не задан тип PID 1")
	}
	if plan.Pid1.Generator == "" {
		addErr("", "boot.pid1.generator", fmt.Sprintf("не задан генератор сервисов для PID 1 %q", plan.Pid1.Type))
	}

	// 3. Проверяем пакеты и сервисы в configuration.alt
	customSvcMap := map[string]*ServiceIR{}
	sshdEnabled := false
	sshdPort := "22"

	for _, e := range cfgIR {
		collectManagerPackages(e.Path, e.Pos, e.Value, plan, &errs)

		switch {
		case e.Path == "general.hostname":
			if s, ok := toScalarStr(e.Value); ok && s != "" {
				recordOnce(seenCfgField, e.Path, e.Pos, s)
				plan.Hostname = s
			}
		case e.Path == "general.locale":
			if s, ok := toScalarStr(e.Value); ok && s != "" {
				recordOnce(seenCfgField, e.Path, e.Pos, s)
				plan.Locale = s
			}
		case e.Path == "general.timezone":
			if s, ok := toScalarStr(e.Value); ok && s != "" {
				recordOnce(seenCfgField, e.Path, e.Pos, s)
				plan.Timezone = s
			}
		case e.Path == "services.sshd.enable":
			if b, ok := toBool(e.Value); ok {
				recordOnce(seenCfgField, e.Path, e.Pos, b)
				sshdEnabled = b
			}
		case e.Path == "services.sshd.port":
			if s, ok := toScalarStr(e.Value); ok && s != "" {
				recordOnce(seenCfgField, e.Path, e.Pos, s)
				sshdPort = s
			}
		case strings.HasPrefix(e.Path, "services.custom."):
			rest := strings.TrimPrefix(e.Path, "services.custom.")
			parts := strings.SplitN(rest, ".", 2)
			if len(parts) == 2 {
				svcName, field := parts[0], parts[1]
				recordOnce(seenCfgField, e.Path, e.Pos, e.Value)
				svc := customSvcMap[svcName]
				if svc == nil {
					svc = &ServiceIR{
						Name:    svcName,
						Restart: "always",
						Log:     true,
					}
					customSvcMap[svcName] = svc
				}
				switch field {
				case "enable":
					if b, ok := toBool(e.Value); ok && !b {
						svc.Name = ""
					}
				case "script":
					if s, ok := toScalarStr(e.Value); ok {
						svc.Script = s
						svc.Exec = "/bin/sh " + shellQuote(s)
					}
				case "exec":
					if s, ok := toScalarStr(e.Value); ok {
						svc.Exec = s
					}
				case "restart":
					if s, ok := toScalarStr(e.Value); ok && s != "" {
						svc.Restart = s
					}
				}
			}
		}
	}

	if sshdEnabled {
		plan.Services = append(plan.Services, ServiceIR{
			Name:    "sshd",
			Exec:    "/usr/bin/sshd -D -p " + sshdPort,
			After:   []string{"network"},
			Restart: "always",
			Log:     true,
		})
	}

	var customNames []string
	for name, svc := range customSvcMap {
		if svc.Name != "" && svc.Exec != "" {
			customNames = append(customNames, name)
		}
	}
	sort.Strings(customNames)
	for _, name := range customNames {
		plan.Services = append(plan.Services, *customSvcMap[name])
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return plan, nil
}

// collectManagerPackages ищет конструкции {"$with": "<mgr>", "value": [...]}.
func collectManagerPackages(path, pos string, val any, plan *BuildPlan, errs *[]error) {
	switch v := val.(type) {
	case map[string]any:
		if rawWith, hasWith := v["$with"]; hasWith {
			mgr, _ := rawWith.(string)
			stratumName, ok := plan.Managers[mgr]
			if !ok {
				*errs = append(*errs, fmt.Errorf("%s (%s): неизвестный пакетник %q (нет в stratas.alt)", pos, path, mgr))
				return
			}
			stratum, sOk := plan.Strata[stratumName]
			if !sOk {
				*errs = append(*errs, fmt.Errorf("%s (%s): пакетник %q ссылается на несуществующую страту %q", pos, path, mgr, stratumName))
				return
			}
			if plan.TargetOS != "" && stratum.OS != "" && plan.TargetOS != stratum.OS {
				*errs = append(*errs, fmt.Errorf("%s (%s): страта %q (os=%s) несовместима с target.abi.os=%s", pos, path, stratumName, stratum.OS, plan.TargetOS))
				return
			}
			if plan.TargetLibc != "" && stratum.Libc != "" && plan.TargetLibc != stratum.Libc {
				*errs = append(*errs, fmt.Errorf("%s (%s): страта %q (libc=%s) несовместима с target.abi.libc=%s", pos, path, stratumName, stratum.Libc, plan.TargetLibc))
				return
			}
			if items, ok := v["value"].([]any); ok {
				for _, it := range items {
					if name, ok := toScalarStr(it); ok && name != "" {
						plan.PackagesByMgr[mgr] = append(plan.PackagesByMgr[mgr], name)
					}
				}
			}
			return
		}
		for _, child := range v {
			collectManagerPackages(path, pos, child, plan, errs)
		}
	case []any:
		for _, child := range v {
			collectManagerPackages(path, pos, child, plan, errs)
		}
	}
}

func extractMiddle(s, prefix, suffix string) string {
	inner := strings.TrimPrefix(s, prefix)
	return strings.TrimSuffix(inner, suffix)
}

func toScalarStr(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case map[string]any:
		if w, ok := x["$var"].(string); ok {
			return w, true
		}
	}
	return "", false
}

func toBool(v any) (bool, bool) {
	s, ok := toScalarStr(v)
	if !ok {
		return false, false
	}
	switch strings.ToLower(s) {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	}
	return false, false
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// ResolveUnified accepts evaluated configuration without filename conventions.
func ResolveUnified(ir []IREntry) (*BuildPlan, []error) { return Resolve(ir, ir, ir) }

func stringList(v any) ([]string, bool) {
	a, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, x := range a {
		s, ok := x.(string)
		if !ok || s == "" {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
