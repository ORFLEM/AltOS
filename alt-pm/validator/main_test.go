// main_test.go — табличные тесты валидатора .alt и эмиттера IR.
// Корпус собран из чек-листа пограничных кейсов грамматики (PM.md §2).
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// parseString прогоняет исходник через лексер и парсер (без файлов).
// Фрагменты вида «x = 1;» автоматически оборачиваются в набор модуля;
// цельные модули (шапка let/for или тело «{ … }») — как есть.
// Возвращает все ошибки: лексера, восстановимые (p.errs), фатальную.
func parseString(src string) ([]error, *Node) {
	trimmed := strings.TrimSpace(src)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "let ") && !strings.HasPrefix(trimmed, "for ") {
		src = "{ " + src + " }"
	}
	lx := &Lexer{src: src, line: 1, col: 1}
	toks, lerrs := lx.Tokenize()
	if len(lerrs) > 0 {
		return lerrs, nil
	}
	p := &Parser{toks: toks, vars: map[string]bool{}}
	mod, err := p.ParseModule()
	all := append([]error{}, p.errs...)
	if err != nil {
		all = append(all, err)
	}
	return all, mod
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		src  string
		err  string // пусто — должен пройти; иначе подстрока в сообщении об ошибке
	}{
		// ── строки: матрица 2×2 ──
		{"single-ok", `x = 'ab';`, ""},
		{"single-newline", "x = 'a\nb';", "перенос строки"},
		{"double-ok", `x = "ab";`, ""},
		{"double-newline", "x = \"a\nb\";", "перенос строки"},
		{"multi-plain-ok", "x = '''a\nb''';", ""},
		{"multi-interp-ok", "x = \"\"\"a\n${user}b\"\"\";", ""},
		{"multi-plain-no-interp", "x = '''${user}''';", ""}, // plain не трогает ${}
		{"unterminated-single", "{ x = 'abc", "незакрытая"},
		{"unterminated-double", "{ x = \"abc", "незакрытая"},
		{"unterminated-multi-plain", "x = '''abc;", "незакрытая"},
		{"unterminated-multi-interp", "x = \"\"\"abc;", "незакрытая"},
		{"escape", `x = "a \" b \\ c \${lit}";`, ""},

		// ── интерполяция ──
		{"interp-name", `x = "${user}";`, ""},
		{"interp-dotted", `x = "${user.name.first}";`, ""},
		{"interp-empty", `x = "${}";`, "допустимы"},
		{"interp-space", `x = "${user name}";`, "допустимы"},
		{"interp-unterminated", "{ x = \"${user", "незакрытая интерполяция"},
		{"interp-exec-path", `x = "${bash: ./regen.sh}";`, ""},
		{"interp-exec-abs", `x = "${bash: /opt/x.sh}";`, ""},
		{"interp-exec-no-prefix", `x = "${bash: x.sh}";`, "допустимы"},
		{"interp-exec-inline", "x = \"${bash: '''\\n#!/bin/sh\\necho 1\\n'''}\";", ""},

		// ── комментарии и цвета ──
		{"comment-eol", "{ x = 5; # комментарий\n}", ""},
		{"color-is-string", `x = '#ff8800';`, ""},
		{"hash-in-single", `x = '#';`, ""},
		{"comment-swallows-value", "x = #FF00FF;", "неожиданный токен"},

		// ── пути и слова ──
		{"path-abs", `x = /etc/altos/x.sh;`, ""},
		{"path-home", `x = ~/Documents;`, ""},
		{"path-rel", `x = ./x.sh;`, ""},
		{"word-dash-dot", `x = multi-user.target;`, ""},
		{"garbage", `x = @;`, "неожиданный символ"},

		// ── наборы и секции ──
		{"dotted-section", `a.b.c { x = 1; };`, ""},
		{"string-key", `fileSystems.'/' { device = '/x'; };`, ""},
		{"nested-sections", `a { b { c = 1; }; };`, ""},
		{"empty-set", `x = {};`, ""},
		{"missing-semi", `{ a = 1 b = 2 c = 3 }`, "«;» после записи"},
		{"semi-ok", `{ a = 1; b = 2; }`, ""},
		{"semi-last-optional", `{ a = 1 }`, ""},

		// ── списки ──
		{"list-commas", `x = [ 'a', 'b', 5, ];`, ""},
		{"list-missing-comma", `x = [ 'a' 'b' ];`, "ожидалась «,»"},
		{"list-keyvals", `x = [ a = 1, b = 2 ];`, ""},
		{"list-sets", `x = [ { x = 1; }, { y = 2; } ];`, ""},
		{"list-empty", `x = [];`, ""},
		{"list-trailing-comma", `x = [ 'a', ];`, ""},

		// ── шапки ──
		{"header-args", `let [ a, b, ... ] in: { x = 1; }`, ""},
		{"header-inputs", `let inputs: [ a, b, ... ] in: { x = a; }`, ""},
		{"header-for-rejected", `for [ a ] in: { x = 1; }`, "for [ … ] in:"},
		{"body-not-set", `let [ a ] in: x = 1;`, "набором"},

		// ── with и лямбды ──
		{"with-value", `x = with pkgs: [ base, ];`, ""},
		{"with-entry", `env.packages { with pkgs: [ a, ]; };`, ""},
		{"lambda-assign", `theme = lib.find.file: './x';`, ""},
		{"lambda-in-list", `x = [ lib.key: "${bash: ./r.sh}" ];`, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs, _ := parseString(tc.src)
			if tc.err == "" {
				if len(errs) > 0 {
					t.Fatalf("ожидался успех, получено: %v", errs)
				}
				return
			}
			if len(errs) == 0 {
				t.Fatalf("ожидалась ошибка «%s», получен успех", tc.err)
			}
			found := false
			for _, e := range errs {
				if strings.Contains(e.Error(), tc.err) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("ошибка не содержит «%s»: %v", tc.err, errs)
			}
		})
	}
}

// TestMissingSemiCollectsAll: recovery — все пропущенные «;» списком.
func TestMissingSemiCollectsAll(t *testing.T) {
	errs, mod := parseString(`{ a = 1 b = 2 c = 3 }`)
	if mod == nil {
		t.Fatal("AST не собран при восстановимых ошибках")
	}
	if len(errs) != 2 {
		t.Fatalf("ожидалось 2 ошибки «;», получено %d: %v", len(errs), errs)
	}
}

// TestBareWordRule: имена из let inputs → var, прочие → word.
func TestBareWordRule(t *testing.T) {
	_, mod := parseString(`let inputs: [ altpkgs, ... ] in: { x = [ altpkgs, other ]; }`)
	if mod == nil {
		t.Fatal("парс не удался")
	}
	x := mod.Attrs[0].Body // list
	first := x.Items[0]    // var
	second := x.Items[1]   // word
	if first.Type != "var" || first.Name != "altpkgs" {
		t.Fatalf("altpkgs: ожидался var, получен %s", first.Type)
	}
	if second.Type != "word" || second.Name != "other" {
		t.Fatalf("other: ожидался word, получен %s", second.Type)
	}
}

// ── IR ──

func irJSON(t *testing.T, src string) string {
	t.Helper()
	errs, mod := parseString(src)
	if len(errs) > 0 {
		t.Fatalf("исходник не валиден: %v", errs)
	}
	entries := EmitIR(mod)
	for i := range entries {
		entries[i].Pos = ""
	}
	out, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestIREntries(t *testing.T) {
	got := irJSON(t, `general { hostname = 'myalt'; }; users.orflem { shell = bash; groups = [ 'wheel', 'audio' ]; };`)
	want := `[{"path":"general.hostname","value":"myalt"},` +
		`{"path":"users.orflem.shell","value":"bash"},` +
		`{"path":"users.orflem.groups","value":["wheel","audio"]}]`
	if got != want {
		t.Fatalf("IR не совпал:\n got: %s\nwant: %s", got, want)
	}
}

func TestIRHeaderAndWith(t *testing.T) {
	got := irJSON(t, "let inputs: [ altpkgs, ... ] in: { sources.pkgs = [ altpkgs = alt-stable, ]; packages = with pkgs: [ base, ]; }")
	want := `[{"path":"_let.inputs","value":["altpkgs"]},` +
		`{"path":"sources.pkgs","value":[{"altpkgs":"alt-stable"}]},` +
		`{"path":"packages","value":{"$with":"pkgs","value":["base"]}}]`
	if got != want {
		t.Fatalf("IR не совпал:\n got: %s\nwant: %s", got, want)
	}
}

func TestIRDotted(t *testing.T) {
	got := irJSON(t, `openssh.authorizedKeys.keys = [ 'k1', ]; OS.version = 'a0.0.5';`)
	want := `[{"path":"openssh.authorizedKeys.keys","value":["k1"]},` +
		`{"path":"OS.version","value":"a0.0.5"}]`
	if got != want {
		t.Fatalf("IR не совпал:\n got: %s\nwant: %s", got, want)
	}
}
