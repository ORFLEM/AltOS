// resolve_test.go — проверка резолвера страт, пакетников, PID 1, libc, конфликтов и сборки BuildPlan.
package main

import (
	"strings"
	"testing"
)

func mustIR(t *testing.T, src string) []IREntry {
	t.Helper()
	errs, mod := parseString(src)
	if len(errs) > 0 {
		t.Fatalf("ошибка парсинга: %v", errs)
	}
	return EmitIR(mod)
}

func TestResolveSuccessAndRunitPlan(t *testing.T) {
	stratasIR := mustIR(t, `{
		stratas.arch.manager = "pacman";
		stratas.arch.abi.os = "linux";
		stratas.arch.abi.libc = "gnu";
		stratas.nix.manager = "nix";
		stratas.nix.abi.os = "linux";
		stratas.nix.abi.libc = "gnu";
		managers.pacman = "arch";
		managers.nix = "nix";
	}`)

	hwIR := mustIR(t, `{
		target.abi.os = "linux";
		target.abi.libc = "gnu";
		boot.pid1.type = "runit";
		boot.pid1.generator = "./generators/runit.gen";
		boot.pid1.serviceDir = "/etc/sv";
		boot.pid1.activeDir = "/run/altos/service";
	}`)

	cfgIR := mustIR(t, `{
		env.packages {
			with pacman: [ firefox, helix ];
			with nix: [ foot ];
		};
		services.sshd.enable = true;
		services.sshd.port = 2222;
		services.custom.my-svc {
			enable = true;
			script = /etc/altos/my-svc.sh;
			restart = "always";
		};
	}`)

	plan, errs := Resolve(stratasIR, hwIR, cfgIR)
	if len(errs) > 0 {
		t.Fatalf("неожиданные ошибки Resolve: %v", errs)
	}
	if plan.Pid1.Type != "runit" {
		t.Fatalf("ожидался pid1.type=runit, получено %q", plan.Pid1.Type)
	}
	if plan.Paths.StratasDir != "/alt/stratas" {
		t.Fatalf("ожидался paths.stratasDir=/alt/stratas, получено %q", plan.Paths.StratasDir)
	}
	if len(plan.PackagesByMgr["pacman"]) != 2 || plan.PackagesByMgr["pacman"][0] != "firefox" {
		t.Fatalf("неверные пакеты pacman: %#v", plan.PackagesByMgr["pacman"])
	}
	if len(plan.PackagesByMgr["nix"]) != 1 || plan.PackagesByMgr["nix"][0] != "foot" {
		t.Fatalf("неверные пакеты nix: %#v", plan.PackagesByMgr["nix"])
	}
	if len(plan.Services) != 2 {
		t.Fatalf("ожидалось 2 сервиса (my-svc, sshd), получено %d: %#v", len(plan.Services), plan.Services)
	}
}

func TestResolveUnknownPackageManagerError(t *testing.T) {
	stratasIR := mustIR(t, `{
		stratas.nix.manager = "nix";
		managers.nix = "nix";
	}`)

	hwIR := mustIR(t, `{
		boot.pid1.type = "runit";
		boot.pid1.generator = "./generators/runit.gen";
	}`)

	cfgIR := mustIR(t, `{
		env.packages {
			with pacman: [ firefox ];
		};
	}`)

	plan, errs := Resolve(stratasIR, hwIR, cfgIR)
	if plan != nil {
		t.Fatalf("ожидался nil план при ошибке, получен %#v", plan)
	}
	if len(errs) == 0 {
		t.Fatal("ожидалась ошибка для неизвестного пакетника 'pacman'")
	}

	found := false
	for _, e := range errs {
		if strings.Contains(e.Error(), "pacman") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ошибка не упоминает пакетник 'pacman': %v", errs)
	}
}

func TestResolveLibcMismatchAndConflict(t *testing.T) {
	stratasIR := mustIR(t, `{
		stratas.alpine.manager = "apk";
		stratas.alpine.abi.os = "linux";
		stratas.alpine.abi.libc = "musl";
		managers.apk = "alpine";
	}`)

	hwIR := mustIR(t, `{
		target.abi.os = "linux";
		target.abi.libc = "gnu";
		boot.pid1.type = "runit";
		boot.pid1.generator = "./generators/runit.gen";
	}`)

	cfgIR := mustIR(t, `{
		env.packages {
			with apk: [ curl ];
		};
		services.sshd.enable = true;
		services.sshd.enable = false;
	}`)

	plan, errs := Resolve(stratasIR, hwIR, cfgIR)
	if plan != nil {
		t.Fatalf("ожидался nil план при ошибках валидации, получен %#v", plan)
	}
	joined := strings.Join(func() []string {
		out := make([]string, len(errs))
		for i, e := range errs {
			out[i] = e.Error()
		}
		return out
	}(), "\n")

	if !strings.Contains(joined, "libc=musl") || !strings.Contains(joined, "target.abi.libc=gnu") {
		t.Fatalf("ожидалась ошибка несовместимости libc, получено:\n%s", joined)
	}
	if !strings.Contains(joined, "конфликт значений") {
		t.Fatalf("ожидалась ошибка конфликта значений services.sshd.enable, получено:\n%s", joined)
	}
}

func TestResolveVoidRunitGlibcPrototype(t *testing.T) {
	stratasIR := mustIR(t, `
		stratas.void.manager = "xbps";
		stratas.void.abi.os = "linux";
		stratas.void.abi.libc = "gnu";
		stratas.void.localCache = "/alt/cache/xbps";
		managers.xbps = "void";
	`)

	hwIR := mustIR(t, `
		target.abi.os = "linux";
		target.abi.libc = "gnu";
		boot.pid1.type = "runit";
		boot.pid1.generator = "./generators/runit.spec.alt";
		boot.pid1.serviceDir = "/etc/sv";
		boot.pid1.activeDir = "/run/altos/service";
	`)

	cfgIR := mustIR(t, `
		env.packages {
			with xbps: [ base-void, runit, void-runit, openssh ];
		};
		services.sshd.enable = true;
		services.sshd.port = "22";
		services.custom.hello-alt {
			enable = true;
			script = "/etc/altos/hello.sh";
			restart = "always";
		};
	`)

	plan, errs := Resolve(stratasIR, hwIR, cfgIR)
	if len(errs) > 0 {
		t.Fatalf("ошибки Resolve для Void+runit+glibc: %v", errs)
	}
	if plan.TargetOS != "linux" || plan.TargetLibc != "gnu" {
		t.Fatalf("неверный ABI цели: os=%q libc=%q", plan.TargetOS, plan.TargetLibc)
	}
	if plan.Pid1.Type != "runit" {
		t.Fatalf("ожидался pid1.type=runit, получено %q", plan.Pid1.Type)
	}
	pkgs := plan.PackagesByMgr["xbps"]
	if len(pkgs) != 4 || pkgs[0] != "base-void" || pkgs[1] != "runit" {
		t.Fatalf("неожиданный список пакетов xbps: %#v", pkgs)
	}
	if len(plan.Services) != 2 {
		t.Fatalf("ожидалось 2 сервиса, получено %d: %#v", len(plan.Services), plan.Services)
	}
}

func TestResolveGeneralSettings(t *testing.T) {
	stratasIR := mustIR(t, `{
		stratas.test.manager = "apt-rpm";
		stratas.test.abi.os = "linux";
		stratas.test.abi.libc = "gnu";
		managers.apt-rpm = "test";
	}`)

	hwIR := mustIR(t, `{
		target.abi.os = "linux";
		target.abi.libc = "gnu";
		boot.pid1.type = "systemd";
		boot.pid1.generator = "./generators/systemd.gen";
	}`)

	cfgIR := mustIR(t, `{
		general.hostname = "alt-test";
		general.locale = "en_US.UTF-8";
		general.timezone = "UTC";
	}`)

	plan, errs := Resolve(stratasIR, hwIR, cfgIR)
	if len(errs) > 0 {
		t.Fatalf("неожиданные ошибки Resolve: %v", errs)
	}
	if plan.Hostname != "alt-test" || plan.Locale != "en_US.UTF-8" || plan.Timezone != "UTC" {
		t.Fatalf("неверные general-настройки: %q %q %q", plan.Hostname, plan.Locale, plan.Timezone)
	}
}

func TestResolveGeneralSettingsDefaults(t *testing.T) {
	stratasIR := mustIR(t, `{
		stratas.test.manager = "apt-rpm";
		stratas.test.abi.os = "linux";
		stratas.test.abi.libc = "gnu";
		managers.apt-rpm = "test";
	}`)

	hwIR := mustIR(t, `{
		target.abi.os = "linux";
		target.abi.libc = "gnu";
		boot.pid1.type = "systemd";
		boot.pid1.generator = "./generators/systemd.gen";
	}`)

	plan, errs := Resolve(stratasIR, hwIR, mustIR(t, `{}`))
	if len(errs) > 0 {
		t.Fatalf("неожиданные ошибки Resolve: %v", errs)
	}
	if plan.Hostname != "altos" || plan.Locale != "ru_RU.UTF-8" || plan.Timezone != "Europe/Moscow" {
		t.Fatalf("неверные значения по умолчанию: %q %q %q", plan.Hostname, plan.Locale, plan.Timezone)
	}
}
