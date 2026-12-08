// gen_engine_test.go — unit-тесты универсального генератора сервисов под runit и systemd.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleServices() []ServiceIR {
	return []ServiceIR{
		{
			Name:    "sshd",
			Exec:    "/usr/bin/sshd -D -p 2222",
			Env:     map[string]string{"SSH_OPTS": "-e"},
			After:   []string{"network"},
			Restart: "always",
			Log:     true,
		},
		{
			Name:    "oneshot-job",
			Exec:    "/bin/sh /etc/altos/job.sh",
			Restart: "no",
			Log:     false,
		},
	}
}

func TestRenderRunitFromSpecAndApply(t *testing.T) {
	specIR := mustIR(t, `{
		pid1.type = "runit";
		pid1.bin = "/sbin/runit";
		flags.service_dir = "/etc/sv";
		flags.active_dir = "/run/altos/service";
		flags.log_dir = "/var/log/runit";
		flags.default_mode = "0755";
		service_layout.files = [
			{
				rel_path = "run";
				mode = "0755";
				template = '''#!/bin/sh
exec 2>&1
{{.EnvExports}}{{.AfterChecks}}{{.OnceGuard}}exec {{.Exec}}
''';
			},
			{
				rel_path = "log/run";
				mode = "0755";
				when = "has_log";
				template = '''#!/bin/sh
mkdir -p {{.LogDir}}/{{.Name}}
exec svlogd -tt {{.LogDir}}/{{.Name}}
''';
			}
		];
		service_layout.symlinks = [
			{
				from = "{{.ServiceDir}}/{{.Name}}";
				to = "{{.ActiveDir}}/{{.Name}}";
				when = "enabled";
			}
		];
	}`)

	spec, err := ParseInitSpec(specIR, Pid1Spec{
		Type:       "runit",
		ServiceDir: "/etc/sv",
		ActiveDir:  "/run/altos/service",
	})
	if err != nil {
		t.Fatalf("ParseInitSpec runit: %v", err)
	}
	if spec.Pid1Bin != "/sbin/runit" {
		t.Fatalf("ожидался pid1.bin=/sbin/runit, получено %q", spec.Pid1Bin)
	}

	arts, err := RenderServices(spec, sampleServices())
	if err != nil {
		t.Fatalf("RenderServices runit: %v", err)
	}

	// sshd: run + log/run + symlink = 3; oneshot-job: run + symlink = 2 -> всего 5 артефактов
	if len(arts) != 5 {
		t.Fatalf("ожидалось 5 артефактов для runit, получено %d: %#v", len(arts), arts)
	}

	tmpRoot := t.TempDir()
	if err := ApplyArtifacts(tmpRoot, arts); err != nil {
		t.Fatalf("ApplyArtifacts: %v", err)
	}

	sshdRunPath := filepath.Join(tmpRoot, "etc/sv/sshd/run")
	sshdRunBytes, err := os.ReadFile(sshdRunPath)
	if err != nil {
		t.Fatalf("не удалось прочитать %s: %v", sshdRunPath, err)
	}
	sshdRun := string(sshdRunBytes)
	if !strings.Contains(sshdRun, "export SSH_OPTS=") || !strings.Contains(sshdRun, "exec /usr/bin/sshd -D -p 2222") {
		t.Fatalf("неожиданное содержимое sshd/run:\n%s", sshdRun)
	}

	info, err := os.Stat(sshdRunPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0111 == 0 {
		t.Fatalf("sshd/run должен быть исполняемым, права: %v", info.Mode())
	}

	// У oneshot-job log=false, поэтому log/run создаваться не должен
	if _, err := os.Stat(filepath.Join(tmpRoot, "etc/sv/oneshot-job/log/run")); !os.IsNotExist(err) {
		t.Fatalf("для oneshot-job (log=false) не должен создаваться log/run")
	}

	// У oneshot-job restart="no", должен быть sv once .
	oneshotRun, err := os.ReadFile(filepath.Join(tmpRoot, "etc/sv/oneshot-job/run"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(oneshotRun), "sv once .") {
		t.Fatalf("ожидался 'sv once .' для restart=no, получено:\n%s", string(oneshotRun))
	}

	// Проверяем симлинк активации: цель остаётся абсолютной, без staging-префикса
	linkPath := filepath.Join(tmpRoot, "run/altos/service/sshd")
	linkTarget, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatalf("ожидался симлинк %s: %v", linkPath, err)
	}
	if linkTarget != "/etc/sv/sshd" {
		t.Fatalf("цель симлинка должна быть абсолютной, получено %q", linkTarget)
	}
}

func TestRenderSystemdFromSpec(t *testing.T) {
	specIR := mustIR(t, `{
		pid1.type = "systemd";
		pid1.bin = "/lib/systemd/systemd";
		flags.service_dir = "/etc/systemd/system";
		flags.active_dir = "/etc/systemd/system/multi-user.target.wants";
		service_layout.files = [
			{
				rel_path = "{{.Name}}.service";
				mode = "0644";
				template = '''[Unit]
Description={{.Name}}

[Service]
{{.EnvExports}}ExecStart={{.Exec}}

[Install]
WantedBy=multi-user.target
''';
			}
		];
		service_layout.symlinks = [
			{
				from = "{{.ServiceDir}}/{{.Name}}.service";
				to = "{{.ActiveDir}}/{{.Name}}.service";
				when = "enabled";
			}
		];
	}`)

	spec, err := ParseInitSpec(specIR, Pid1Spec{Type: "systemd"})
	if err != nil {
		t.Fatalf("ParseInitSpec systemd: %v", err)
	}
	if spec.ServiceDir != "/etc/systemd/system" {
		t.Fatalf("ожидался service_dir=/etc/systemd/system, получено %q", spec.ServiceDir)
	}

	arts, err := RenderServices(spec, []ServiceIR{
		{
			Name:    "sshd",
			Exec:    "/usr/bin/sshd -D",
			Restart: "always",
		},
	})
	if err != nil {
		t.Fatalf("RenderServices systemd: %v", err)
	}
	if len(arts) != 2 {
		t.Fatalf("ожидалось 2 артефакта (.service + wants symlink), получено %d", len(arts))
	}

	foundUnit := false
	for _, a := range arts {
		if a.Kind == "file" && strings.HasSuffix(a.Path, "/etc/systemd/system/sshd.service") {
			foundUnit = true
			if !strings.Contains(a.Content, "ExecStart=/usr/bin/sshd -D") {
				t.Fatalf("неверный ExecStart в юните:\n%s", a.Content)
			}
			if a.Perm != 0644 {
				t.Fatalf("ожидались права 0644, получено %o", a.Perm)
			}
		}
	}
	if !foundUnit {
		t.Fatalf("не найден сгенерированный файл sshd.service в %#v", arts)
	}
}

func TestRenderSystemdGeneratorFile(t *testing.T) {
	ir, err := EvaluateModules("../example-etc/generators/systemd.gen", StandardLib())
	if err != nil {
		t.Fatalf("EvaluateModules systemd.gen: %v", err)
	}
	spec, err := ParseInitSpec(ir, Pid1Spec{Type: "systemd"})
	if err != nil {
		t.Fatalf("ParseInitSpec systemd.gen: %v", err)
	}
	if spec.Pid1Bin != "/lib/systemd/systemd" {
		t.Fatalf("ожидался pid1.bin=/lib/systemd/systemd, получено %q", spec.Pid1Bin)
	}
	if spec.ServiceDir != "/etc/systemd/system" {
		t.Fatalf("ожидался service_dir=/etc/systemd/system, получено %q", spec.ServiceDir)
	}

	arts, err := RenderServices(spec, []ServiceIR{
		{
			Name:    "sshd",
			Exec:    "/usr/bin/sshd -D",
			Env:     map[string]string{"SSH_OPTS": "-e"},
			After:   []string{"network"},
			Restart: "always",
		},
		{
			Name:    "seed",
			Exec:    "/bin/sh /etc/altos/seed.sh",
			Restart: "no",
		},
	})
	if err != nil {
		t.Fatalf("RenderServices systemd.gen: %v", err)
	}

	units := map[string]string{}
	for _, a := range arts {
		if a.Kind == "file" {
			units[filepath.Base(a.Path)] = a.Content
		}
	}
	sshd := units["sshd.service"]
	for _, want := range []string{
		"Type=simple",
		"Restart=always",
		"Environment=\"SSH_OPTS=-e\"",
		"After=network.target",
		"ExecStart=/usr/bin/sshd -D",
	} {
		if !strings.Contains(sshd, want) {
			t.Fatalf("в sshd.service нет %q:\n%s", want, sshd)
		}
	}
	seed := units["seed.service"]
	if !strings.Contains(seed, "Type=oneshot") || !strings.Contains(seed, "Restart=no") {
		t.Fatalf("неверный юнит для restart=no:\n%s", seed)
	}
	if strings.Contains(seed, "After=") {
		t.Fatalf("для сервиса без зависимостей не должно быть After=:\n%s", seed)
	}

	links := map[string]string{}
	for _, a := range arts {
		if a.Kind == "symlink" {
			links[filepath.Base(a.Path)] = a.Target
		}
	}
	if !strings.HasSuffix(links["sshd.service"], "/etc/systemd/system/sshd.service") {
		t.Fatalf("неверная цель wants-симлинка: %q", links["sshd.service"])
	}
}

func TestApplyArtifactsKeepsAbsoluteSymlinkTargets(t *testing.T) {
	root := t.TempDir()
	arts := []GeneratedArtifact{
		{Kind: "symlink", Path: "/sbin/init", Target: "/sbin/runit"},
	}
	if err := ApplyArtifacts(root, arts); err != nil {
		t.Fatalf("ApplyArtifacts: %v", err)
	}
	target, err := os.Readlink(filepath.Join(root, "sbin/init"))
	if err != nil || target != "/sbin/runit" {
		t.Fatalf("абсолютная цель симлинка должна остаться абсолютной: %q, %v", target, err)
	}
}

func TestRenderPid1OptionalLink(t *testing.T) {
	arts, err := RenderPid1(&InitSpec{Pid1Type: "runit", Pid1Bin: "/sbin/runit"})
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 0 {
		t.Fatalf("без pid1.link точка входа не создаётся: %#v", arts)
	}

	arts, err = RenderPid1(&InitSpec{Pid1Type: "runit", Pid1Bin: "/sbin/runit", Pid1Link: "/sbin/init"})
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 || arts[0].Kind != "symlink" || arts[0].Path != "/sbin/init" || arts[0].Target != "/sbin/runit" {
		t.Fatalf("неверная точка входа PID 1: %#v", arts)
	}
}

func TestParseInitSpecRejectsTypeMismatch(t *testing.T) {
	ir := mustIR(t, `{
		pid1.type = runit;
		pid1.bin = /sbin/runit;
	}`)
	if _, err := ParseInitSpec(ir, Pid1Spec{Type: "systemd"}); err == nil {
		t.Fatal("спецификация не должна подменять тип PID 1 из плана")
	}
}

func TestApplyInitFromPlan(t *testing.T) {
	gen, err := filepath.Abs("../example-etc/runit.gen")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	plan := &BuildPlan{
		Pid1: Pid1Spec{Type: "runit", Generator: gen},
		Services: []ServiceIR{
			{Name: "sshd", Exec: "/usr/bin/sshd -D", Restart: "always", Log: true},
		},
	}
	if err := ApplyInit(root, plan); err != nil {
		t.Fatalf("ApplyInit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/sv/sshd/run")); err != nil {
		t.Fatalf("не создан run-скрипт сервиса: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/sv/sshd/log/run")); err != nil {
		t.Fatalf("не создан log/run для сервиса с логом: %v", err)
	}
	target, err := os.Readlink(filepath.Join(root, "etc/runit/runsvdir/default/sshd"))
	if err != nil || target != "/etc/sv/sshd" {
		t.Fatalf("неверная активация сервиса: %q, %v", target, err)
	}
	target, err = os.Readlink(filepath.Join(root, "sbin/init"))
	if err != nil || target != "/sbin/runit" {
		t.Fatalf("неверная точка входа PID 1: %q, %v", target, err)
	}
}
