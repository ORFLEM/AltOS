// altval — прототип валидатора языка .alt (AltOS).
//
// Проверяет синтаксис файлов .alt по спецификации из PM.md:
//   - шапки модулей:  let [ a, b, ... ] in:   и   let inputs: [ a, b, ... ] in:
//   - наборы { a = 1; }, секции cpu { ... }, вложенные и точечные имена
//     (env.variables { ... }, alt.gc { ... }, openssh.authorizedKeys.keys = ...);
//     записи набора завершаются «;» — между записями обязательна,
//     перед «}» последнюю можно опустить
//   - строки-четыре вида (матрица: кавычки × переменные × строки):
//     '...'      однострочная, без переменных
//     "..."      однострочная, с интерполяцией ${}
//     ”'...”'  многострочная, без переменных (удобно для скриптов)
//     "\"\"\"...\"\"\"  многострочная, с интерполяцией
//     Интерполяция ${...}: имя, путь.по.атрибутам или команда —
//     ${bash: ./script.sh} (путь) либо ${bash: ”' скрипт ”'} (инлайн).
//     Семантика exec (утверждено владельцем): alt-pm выполняет команду
//     ТОЛЬКО при изменении alt.lock и только с warning.
//   - голые слова (строки; идентификаторы из шапки — переменные)
//   - «#» — всегда комментарий (до конца строки); «//» больше не комментарий
//   - цвета — обычные строки: '#RRGGBB' (решение команды: darkside)
//   - пути: ./x, ../x, /x, ~/x
//   - списки: элементы разделяются «,» (висячая ок); «ключ = значение» —
//     отдельный элемент (одна пара): [ altpkgs = x, unstable = y ] —
//     два элемента; мульти-поле — только явный набор { … }
//   - with pkgs: [ ... ];   и   лямбды lib.find.file: './theme'
//   - ссылки на модули: любой относительный путь, оканчивающийся на .alt
//     (imports = [ ./x.alt ], configuration = ./configuration.alt, …) —
//     проверка существования и рекурсивная валидация, защита от циклов
//   - ошибки «пропущена «;»» собираются ВСЕ за один прогон (парсер
//     восстанавливается); фатальные ошибки — первые, дальше бессмысленно
//
// Семантические проверки (схема опций, этап B) — НЕ входят в прототип.
//
// Использование:
//
//	go run main.go file.alt            валидация
//	go run main.go -ast file.alt       валидация + AST в JSON
//	go run main.go -no-imports f.alt   без рекурсивной проверки импортов
//	go run main.go -quiet f.alt        только код возврата (0 — ок, 1 — ошибки)
//	go run main.go -json out f.alt     записать AST в out/<имя>.json для
//	                                    других бинарников alt-pm
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ---------- позиция ----------

type Pos struct {
	Line int
	Col  int
}

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

func errAt(p Pos, format string, args ...any) error {
	return fmt.Errorf("%s: %s", p.String(), fmt.Sprintf(format, args...))
}

// ---------- токены ----------

type TokKind int

const (
	TEOF    TokKind = iota
	TIdent          // идентификатор или голое слово (включает точки: pkgs.linux-zen)
	TNumber         // число
	TString         // строка ('...', "...", '''...''', "\"\"\"".")
	TPath           // путь (./ ../ / ~/)
	TPunct          // { } [ ] ( ) = ; , . :
)

type Token struct {
	Kind     TokKind
	Val      string
	Quote    string // для TString: "'", "\"", "'''", "\"\"\""
	PathKind string // для TPath: "rel", "abs", "home"
	Parts    []any  // для TString с интерполяцией: {"text"} / {"var"} / {"exec"}
	Pos      Pos
}

func (t Token) Is(k TokKind, v string) bool { return t.Kind == k && t.Val == v }

func describe(t Token) string {
	switch t.Kind {
	case TEOF:
		return "конец файла"
	case TString:
		return fmt.Sprintf("строка %q", t.Val)
	default:
		return "«" + t.Val + "»"
	}
}

// ---------- лексер ----------

type Lexer struct {
	src  string
	i    int
	line int
	col  int
}

func (l *Lexer) pos() Pos { return Pos{l.line, l.col} }

func (l *Lexer) peek() byte {
	if l.i >= len(l.src) {
		return 0
	}
	return l.src[l.i]
}

func (l *Lexer) peekAt(n int) byte {
	if l.i+n >= len(l.src) {
		return 0
	}
	return l.src[l.i+n]
}

// atSeq проверяет, что дальше идёт последовательность s.
func (l *Lexer) atSeq(s string) bool {
	if l.i+len(s) > len(l.src) {
		return false
	}
	return l.src[l.i:l.i+len(s)] == s
}

func (l *Lexer) advance() {
	if l.i < len(l.src) {
		if l.src[l.i] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
		l.i++
	}
}

func (l *Lexer) advanceN(n int) {
	for k := 0; k < n; k++ {
		l.advance()
	}
}

func isDigitB(b byte) bool { return b >= '0' && b <= '9' }

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b >= 0x80
}

func isIdentCont(b byte) bool {
	return isIdentStart(b) || isDigitB(b) || b == '-'
}

func (l *Lexer) skipSpace() {
	for l.i < len(l.src) {
		c := l.src[l.i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			l.advance()
			continue
		}
		if c == '#' { // комментарий «# …» — «#» всегда комментарий, цвета в строках
			for l.i < len(l.src) && l.src[l.i] != '\n' {
				l.advance()
			}
			continue
		}
		break
	}
}

func (l *Lexer) Tokenize() ([]Token, []error) {
	var toks []Token
	var errs []error
	for {
		l.skipSpace()
		if l.i >= len(l.src) {
			break
		}
		p := l.pos()
		start := l.i
		c := l.src[l.i]
		switch {
		// тройные кавычки — ДО одинарных (иначе ветки недостижимы)
		case c == '\'' && l.peekAt(1) == '\'' && l.peekAt(2) == '\'':
			t, err := l.lexMultiPlain()
			if err != nil {
				errs = append(errs, err)
				l.advance()
			} else {
				toks = append(toks, t)
			}
		case c == '"' && l.peekAt(1) == '"' && l.peekAt(2) == '"':
			t, err := l.lexInterpString("\"\"\"", true)
			if err != nil {
				errs = append(errs, err)
				l.advance()
			} else {
				toks = append(toks, t)
			}
		case c == '\'':
			t, err := l.lexSingle()
			if err != nil {
				errs = append(errs, err)
				l.advance()
			} else {
				toks = append(toks, t)
			}
		case c == '"':
			t, err := l.lexInterpString("\"", false)
			if err != nil {
				errs = append(errs, err)
				l.advance()
			} else {
				toks = append(toks, t)
			}
		case c == '~' && l.peekAt(1) == '/':
			toks = append(toks, l.lexPath("home"))
		case c == '/': // после skipSpace это не комментарий — путь
			toks = append(toks, l.lexPath("abs"))
		case c == '.' && (l.peekAt(1) == '/' || (l.peekAt(1) == '.' && l.peekAt(2) == '/')):
			toks = append(toks, l.lexPath("rel"))
		case isDigitB(c):
			for l.i < len(l.src) && (isDigitB(l.src[l.i]) || l.src[l.i] == '.') {
				l.advance()
			}
			toks = append(toks, Token{Kind: TNumber, Val: l.src[start:l.i], Pos: p})
		case isIdentStart(c):
			toks = append(toks, l.lexIdent())
		case strings.ContainsRune("{}[]();,.=:", rune(c)):
			l.advance()
			toks = append(toks, Token{Kind: TPunct, Val: string(c), Pos: p})
		default:
			errs = append(errs, errAt(p, "неожиданный символ %q", string(c)))
			l.advance()
		}
	}
	toks = append(toks, Token{Kind: TEOF, Pos: l.pos()})
	return toks, errs
}

func (l *Lexer) lexIdent() Token {
	p := l.pos()
	start := l.i
	for l.i < len(l.src) {
		c := l.src[l.i]
		if isIdentCont(c) {
			l.advance()
			continue
		}
		// точка — часть имени, только если дальше имя: pkgs.linux-zen
		// (а вот fileSystems.'/' — нет: точку оставляем пунктуацией)
		if c == '.' && l.i+1 < len(l.src) && isIdentStart(l.src[l.i+1]) {
			l.advance()
			continue
		}
		break
	}
	return Token{Kind: TIdent, Val: l.src[start:l.i], Pos: p}
}

func (l *Lexer) lexPath(kind string) Token {
	p := l.pos()
	start := l.i
	if kind == "home" {
		l.advance() // ~
	}
	if kind == "rel" {
		l.advance() // .
		if l.peek() == '.' {
			l.advance()
		}
	}
	// дальше идёт '/...' — копируем до разделителя
	for l.i < len(l.src) {
		c := l.src[l.i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			break
		}
		if strings.ContainsRune(";,:{}[]()\"'#", rune(c)) {
			break
		}
		l.advance()
	}
	return Token{Kind: TPath, Val: l.src[start:l.i], PathKind: kind, Pos: p}
}

func (l *Lexer) lexSingle() (Token, error) {
	p := l.pos()
	l.advance() // '
	start := l.i
	for l.i < len(l.src) {
		c := l.src[l.i]
		if c == '\'' {
			val := l.src[start:l.i]
			l.advance()
			return Token{Kind: TString, Val: val, Quote: "'", Pos: p}, nil
		}
		if c == '\n' {
			return Token{}, errAt(p, "перенос строки внутри '...' — используйте '''...'''")
		}
		l.advance()
	}
	return Token{}, errAt(p, "незакрытая строка '...'")
}

// lexMultiPlain: ”'...”' — многострочная строка без переменных
// (удобно встраивать скрипты: $, ${} и кавычки внутри не трогаются).
func (l *Lexer) lexMultiPlain() (Token, error) {
	p := l.pos()
	l.advanceN(3) // '''
	start := l.i
	for l.i < len(l.src) {
		if l.atSeq("'''") {
			val := l.src[start:l.i]
			l.advanceN(3)
			return Token{Kind: TString, Val: val, Quote: "'''", Pos: p}, nil
		}
		l.advance()
	}
	return Token{}, errAt(p, "незакрытая многострочная строка '''...'''")
}

// validInterp проверяет содержимое ${...}: допустимы "имя" и "путь.по.атрибутам".
func validInterp(s string) bool {
	i := 0
	readName := func() bool {
		if i >= len(s) || !isIdentStart(s[i]) {
			return false
		}
		i++
		for i < len(s) && isIdentCont(s[i]) {
			i++
		}
		return true
	}
	if !readName() {
		return false
	}
	for i < len(s) && s[i] == '.' {
		i++
		if !readName() {
			return false
		}
	}
	return i >= len(s)
}

// parseExecInterp разбирает «cmd: цель» в интерполяции — команду, которую
// выполнит alt-pm (только при изменении alt.lock, с warning). Цель —
// путь (${bash: ./script.sh}) или инлайн-скрипт (${bash: ”' … ”'}).
func parseExecInterp(s string) (cmd, target string, inline bool, ok bool) {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return "", "", false, false
	}
	cmd = strings.TrimSpace(s[:i])
	body := strings.TrimSpace(s[i+1:])
	if cmd == "" || body == "" {
		return "", "", false, false
	}
	for j := 0; j < len(cmd); j++ {
		if !isIdentCont(cmd[j]) {
			return "", "", false, false
		}
	}
	// инлайн-скрипт в тройных кавычках
	if strings.HasPrefix(body, "'''") || strings.HasPrefix(body, "\"\"\"") {
		q := body[:3]
		rest := body[3:]
		end := strings.LastIndex(rest, q)
		if end < 0 {
			return "", "", false, false // незакрытый блок — ошибку даст валидация
		}
		return cmd, rest[:end], true, true
	}
	if !(strings.HasPrefix(body, "./") || strings.HasPrefix(body, "../") ||
		strings.HasPrefix(body, "/") || strings.HasPrefix(body, "~/")) {
		return "", "", false, false
	}
	return cmd, body, false, true
}

// lexInterpString: "..." (multiline=false) и "\"\"\"...\"\"\" (multiline=true) —
// строки с интерполяцией ${}: переменная или exec-команда.
func (l *Lexer) lexInterpString(quote string, multiline bool) (Token, error) {
	p := l.pos()
	l.advanceN(len(quote))
	var parts []any
	var buf strings.Builder
	var valB strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			parts = append(parts, map[string]string{"text": buf.String()})
			buf.Reset()
		}
	}
	for l.i < len(l.src) {
		c := l.src[l.i]
		switch {
		case l.atSeq(quote):
			l.advanceN(len(quote))
			flush()
			return Token{Kind: TString, Val: valB.String(), Quote: quote, Parts: parts, Pos: p}, nil
		case c == '\n' && !multiline:
			return Token{}, errAt(p, "перенос строки внутри \"...\" — используйте тройные кавычки")
		case c == '\\':
			n := l.peekAt(1)
			if n == '"' || n == '\\' || n == '$' {
				buf.WriteByte(n)
				valB.WriteByte(n)
				l.advance()
				l.advance()
			} else {
				buf.WriteByte(c)
				valB.WriteByte(c)
				l.advance()
			}
		case c == '$' && l.peekAt(1) == '{':
			l.advance() // $
			l.advance() // {
			cs := l.i
			for l.i < len(l.src) && l.src[l.i] != '}' {
				l.advance()
			}
			if l.i >= len(l.src) {
				return Token{}, errAt(p, "незакрытая интерполяция ${...")
			}
			content := l.src[cs:l.i]
			l.advance() // }
			if cmd, target, inline, ok := parseExecInterp(content); ok {
				// ${bash: ./script.sh} или ${bash: ''' … '''}
				flush()
				if inline {
					parts = append(parts, map[string]any{
						"exec": map[string]string{"cmd": cmd, "script": target},
					})
				} else {
					parts = append(parts, map[string]any{
						"exec": map[string]string{"cmd": cmd, "path": target},
					})
				}
				valB.WriteString("${" + content + "}")
				continue
			}
			if !validInterp(content) {
				return Token{}, errAt(p, "в ${%s} допустимы: имя, путь.по.атрибутам или команда «cmd: ./путь» / «cmd: '''скрипт'''»", content)
			}
			flush()
			parts = append(parts, map[string]string{"var": content})
			valB.WriteString("${" + content + "}")
		default:
			buf.WriteByte(c)
			valB.WriteByte(c)
			l.advance()
		}
	}
	return Token{}, errAt(p, "незакрытая строка %s...%s", quote, quote)
}

// ---------- AST ----------

type Node struct {
	Type     string   `json:"type"`                // module header set section assign string number path word var list record pair with lambda let
	Name     string   `json:"name,omitempty"`      // имя секции/присваивания/слова/переменной
	Dotted   string   `json:"dotted,omitempty"`    // полное точечное имя (openssh.authorizedKeys.keys)
	Value    string   `json:"value,omitempty"`     // скалярное значение
	Quote    string   `json:"quote,omitempty"`     // "'", "\"", "'''", "\"\"\""
	PathKind string   `json:"path_kind,omitempty"` // rel abs home
	Pos      string   `json:"pos,omitempty"`       // "строка:колонка"
	Parts    []any    `json:"parts,omitempty"`     // интерполяция: {"text"|"var"|"exec"}
	Attrs    []*Node  `json:"attrs,omitempty"`     // set
	Items    []*Node  `json:"items,omitempty"`     // list
	Pairs    []*Node  `json:"pairs,omitempty"`     // record
	Target   string   `json:"target,omitempty"`    // with/lambda
	Body     *Node    `json:"body,omitempty"`      // значение/тело
	Names    []string `json:"names,omitempty"`     // шапка/let
	Header   *Node    `json:"header,omitempty"`    // module
}

// ---------- парсер ----------

type Parser struct {
	toks []Token
	i    int
	vars map[string]bool // имена из шапок/let — для правила голых слов
	errs []error         // восстановимые ошибки (собираются все, парсер идёт дальше)
}

func (p *Parser) peek() Token {
	if p.i >= len(p.toks) {
		return p.toks[len(p.toks)-1]
	}
	return p.toks[p.i]
}

func (p *Parser) peekAt(n int) Token {
	j := p.i + n
	if j >= len(p.toks) {
		return p.toks[len(p.toks)-1]
	}
	return p.toks[j]
}

func (p *Parser) next() Token {
	t := p.peek()
	if t.Kind != TEOF {
		p.i++
	}
	return t
}

func (p *Parser) expect(kind TokKind, val string) (Token, error) {
	t := p.peek()
	if t.Kind != kind || (val != "" && t.Val != val) {
		return t, errAt(t.Pos, "ожидалось «%s», а не %s", val, describe(t))
	}
	return p.next(), nil
}

// endEntry: записи набора завершаются «;». Перед «}» последнюю
// можно опустить. Пропущенная «;» — ВОССТАНАВЛИВАЕМАЯ ошибка:
// копится в p.errs, парсер продолжает — в отчёт попадают все пропуски
// в файле за один прогон, а не первый.
func (p *Parser) endEntry() {
	t := p.peek()
	if t.Is(TPunct, ";") {
		p.next()
		return
	}
	if t.Is(TPunct, "}") || t.Kind == TEOF {
		return
	}
	p.errs = append(p.errs, errAt(t.Pos, "ожидалась «;» после записи набора"))
}

func (p *Parser) ParseModule() (*Node, error) {
	mod := &Node{Type: "module"}
	t := p.peek()
	if t.Kind == TIdent && t.Val == "let" {
		h, err := p.parseHeader()
		if err != nil {
			return nil, err
		}
		mod.Header = h
	} else if t.Kind == TIdent && t.Val == "for" {
		return nil, errAt(t.Pos, "конструкция «for [ … ] in:» не поддерживается — используйте «let inputs: [ … ] in:»")
	}
	if !p.peek().Is(TPunct, "{") {
		return nil, errAt(p.peek().Pos, "тело модуля должно быть набором { … }, а не %s", describe(p.peek()))
	}
	body, err := p.parseSet()
	if err != nil {
		return nil, err
	}
	mod.Attrs = body.Attrs
	return mod, nil
}

// parseHeader: let [ a, b, ... ] in:  |  let inputs: [ a, b, ... ] in:
func (p *Parser) parseHeader() (*Node, error) {
	p.next() // let
	if p.peek().Kind == TIdent {
		name := p.next()
		if _, err := p.expect(TPunct, ":"); err != nil {
			return nil, err
		}
		names, err := p.parseNameList()
		if err != nil {
			return nil, err
		}
		if err := p.expectInColon(); err != nil {
			return nil, err
		}
		for _, n := range names {
			p.vars[n] = true
		}
		return &Node{Type: "header", Name: name.Val, Names: names}, nil
	}
	names, err := p.parseNameList()
	if err != nil {
		return nil, err
	}
	if err := p.expectInColon(); err != nil {
		return nil, err
	}
	for _, n := range names {
		p.vars[n] = true
	}
	return &Node{Type: "header", Names: names}, nil
}

func (p *Parser) expectInColon() error {
	t := p.peek()
	if t.Kind != TIdent || t.Val != "in" {
		return errAt(t.Pos, "ожидалось «in:», а не %s", describe(t))
	}
	p.next()
	_, err := p.expect(TPunct, ":")
	return err
}

func (p *Parser) parseNameList() ([]string, error) {
	if _, err := p.expect(TPunct, "["); err != nil {
		return nil, err
	}
	var names []string
	for {
		t := p.peek()
		if t.Is(TPunct, "]") {
			p.next()
			return names, nil
		}
		if t.Kind == TEOF {
			return nil, errAt(t.Pos, "не закрыт список имён в шапке")
		}
		if t.Is(TPunct, ".") && p.peekAt(1).Is(TPunct, ".") && p.peekAt(2).Is(TPunct, ".") {
			p.next()
			p.next()
			p.next()
			continue
		}
		if t.Kind == TIdent {
			names = append(names, p.next().Val)
			if p.peek().Is(TPunct, ",") {
				p.next()
			}
			continue
		}
		return nil, errAt(t.Pos, "в списке имён ожидалось имя, а не %s", describe(t))
	}
}

func (p *Parser) parseSet() (*Node, error) {
	open, err := p.expect(TPunct, "{")
	if err != nil {
		return nil, err
	}
	set := &Node{Type: "set"}
	for {
		t := p.peek()
		if t.Is(TPunct, "}") {
			p.next()
			return set, nil
		}
		if t.Kind == TEOF {
			return nil, errAt(open.Pos, "не закрыт набор { … } (пропущена «}»?)")
		}
		entry, err := p.parseEntry()
		if err != nil {
			return nil, err
		}
		set.Attrs = append(set.Attrs, entry)
	}
}

func (p *Parser) parseEntry() (*Node, error) {
	t := p.peek()

	// вложенная привязка входов: let inputs: [ ... ] in:
	if t.Kind == TIdent && t.Val == "let" {
		return p.parseLetInputs()
	}

	// with pkgs: [ ... ];  — выражение как самостоятельная запись
	if t.Kind == TIdent && t.Val == "with" {
		n, err := p.parseWith()
		if err != nil {
			return nil, err
		}
		p.endEntry()
		return n, nil
	}

	if t.Kind == TIdent {
		// лямбда как запись: lib.find.file: './theme';
		if p.peekAt(1).Is(TPunct, ":") {
			n, err := p.parseLambda()
			if err != nil {
				return nil, err
			}
			p.endEntry()
			return n, nil
		}
		name := p.next().Val
		dotted := name
		// строка-ключ после точки: fileSystems.'/' { ... }
		for p.peek().Is(TPunct, ".") {
			p.next()
			nt := p.peek()
			if nt.Kind == TIdent {
				dotted += "." + p.next().Val
				continue
			}
			if nt.Kind == TString {
				dotted += "." + p.next().Val
				continue
			}
			return nil, errAt(nt.Pos, "после «.» ожидалось имя или строка-ключ, а не %s", describe(nt))
		}
		if p.peek().Is(TPunct, "=") {
			p.next()
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			node := &Node{Type: "assign", Pos: t.Pos.String(), Name: name, Dotted: dotted, Body: val}
			p.endEntry()
			return node, nil
		}
		if p.peek().Is(TPunct, "{") {
			body, err := p.parseSet()
			if err != nil {
				return nil, err
			}
			node := &Node{Type: "section", Pos: t.Pos.String(), Name: name, Dotted: dotted, Body: body}
			p.endEntry()
			return node, nil
		}
		return nil, errAt(p.peek().Pos, "после «%s» ожидалось «=» или «{», а не %s", dotted, describe(p.peek()))
	}

	// строка-ключ верхнего уровня: '/boot' { ... } (редко, но поддержим)
	if t.Kind == TString {
		p.next()
		if p.peek().Is(TPunct, "=") {
			p.next()
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			node := &Node{Type: "assign", Pos: t.Pos.String(), Name: t.Val, Dotted: t.Val, Body: val}
			p.endEntry()
			return node, nil
		}
		if p.peek().Is(TPunct, "{") {
			body, err := p.parseSet()
			if err != nil {
				return nil, err
			}
			node := &Node{Type: "section", Pos: t.Pos.String(), Name: t.Val, Dotted: t.Val, Body: body}
			p.endEntry()
			return node, nil
		}
		return nil, errAt(p.peek().Pos, "после строки-ключа ожидалось «=» или «{», а не %s", describe(p.peek()))
	}

	// иное выражение-запись (редко)
	val, err := p.parseValue()
	if err != nil {
		return nil, err
	}
	p.endEntry()
	return val, nil
}

func (p *Parser) parseLetInputs() (*Node, error) {
	p.next() // let
	if p.peek().Is(TPunct, "[") {
		names, err := p.parseNameList()
		if err != nil {
			return nil, err
		}
		if err := p.expectInColon(); err != nil {
			return nil, err
		}
		for _, n := range names {
			p.vars[n] = true
		}
		return &Node{Type: "let", Names: names}, nil
	}
	name := p.next()
	if name.Kind != TIdent {
		return nil, errAt(name.Pos, "после «let» ожидалось имя области или «[», а не %s", describe(name))
	}
	if _, err := p.expect(TPunct, ":"); err != nil {
		return nil, err
	}
	names, err := p.parseNameList()
	if err != nil {
		return nil, err
	}
	if err := p.expectInColon(); err != nil {
		return nil, err
	}
	for _, n := range names {
		p.vars[n] = true
	}
	return &Node{Type: "let", Name: name.Val, Names: names}, nil
}

func (p *Parser) parseValue() (*Node, error) {
	t := p.peek()
	switch t.Kind {
	case TString:
		p.next()
		return &Node{Type: "string", Value: t.Val, Quote: t.Quote, Parts: t.Parts, Pos: t.Pos.String()}, nil
	case TNumber:
		p.next()
		return &Node{Type: "number", Value: t.Val, Pos: t.Pos.String()}, nil
	case TPath:
		p.next()
		return &Node{Type: "path", Value: t.Val, PathKind: t.PathKind, Pos: t.Pos.String()}, nil
	case TIdent:
		if t.Val == "with" {
			return p.parseWith()
		}
		if p.peekAt(1).Is(TPunct, ":") {
			return p.parseLambda()
		}
		p.next()
		if p.vars[t.Val] {
			return &Node{Type: "var", Name: t.Val, Pos: t.Pos.String()}, nil
		}
		return &Node{Type: "word", Name: t.Val, Pos: t.Pos.String()}, nil
	case TPunct:
		if t.Val == "[" {
			return p.parseList()
		}
		if t.Val == "{" {
			return p.parseSet()
		}
	}
	return nil, errAt(t.Pos, "неожиданный токен %s — ожидалось значение", describe(t))
}

func (p *Parser) parseWith() (*Node, error) {
	p.next() // with
	tgt := p.next()
	if tgt.Kind != TIdent {
		return nil, errAt(tgt.Pos, "после «with» ожидалось имя области (например «pkgs»), а не %s", describe(tgt))
	}
	if _, err := p.expect(TPunct, ":"); err != nil {
		return nil, err
	}
	body, err := p.parseValue()
	if err != nil {
		return nil, err
	}
	return &Node{Type: "with", Target: tgt.Val, Body: body, Pos: tgt.Pos.String()}, nil
}

func (p *Parser) parseLambda() (*Node, error) {
	tgt := p.next()
	if _, err := p.expect(TPunct, ":"); err != nil {
		return nil, err
	}
	body, err := p.parseValue()
	if err != nil {
		return nil, err
	}
	return &Node{Type: "lambda", Target: tgt.Val, Body: body, Pos: tgt.Pos.String()}, nil
}

func (p *Parser) parseList() (*Node, error) {
	open, err := p.expect(TPunct, "[")
	if err != nil {
		return nil, err
	}
	list := &Node{Type: "list"}
	first := true
	for {
		t := p.peek()
		if t.Is(TPunct, "]") {
			p.next()
			return list, nil
		}
		if t.Kind == TEOF {
			return nil, errAt(open.Pos, "не закрыт список [ … ] (пропущена «]»?)")
		}
		if !first {
			// элементы списка разделяются «,» (висячая запятая разрешена)
			if !t.Is(TPunct, ",") {
				return nil, errAt(t.Pos, "ожидалась «,» между элементами списка")
			}
			p.next()
			if p.peek().Is(TPunct, "]") {
				p.next()
				return list, nil
			}
		}
		// элемент: «ключ = значение» (одна пара — отдельный элемент) или значение
		if p.peek().Kind == TIdent && p.peekAt(1).Is(TPunct, "=") {
			key := p.next()
			if _, err := p.expect(TPunct, "="); err != nil {
				return nil, err
			}
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			list.Items = append(list.Items, &Node{Type: "record", Pairs: []*Node{
				{Type: "pair", Name: key.Val, Body: val},
			}})
			// стиль наборов: терпим одну висячую «;» после пары
			if p.peek().Is(TPunct, ";") && !p.peekAt(1).Is(TPunct, ";") {
				p.next()
			}
		} else {
			item, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			list.Items = append(list.Items, item)
		}
		first = false
	}
}

// ---------- валидация файлов ----------

type Validator struct {
	quiet     bool
	ast       bool
	noImports bool
	jsonDir   string // если не пусто — писать AST в JSON для других бинарников[cite: 6]
	visiting  map[string]bool
	visited   map[string]bool
	failed    bool
}

func (v *Validator) report(path, msg string) {
	v.failed = true
	if !v.quiet {
		fmt.Printf("%s:%s\n", path, msg)
	}
}

func (v *Validator) check(path string, top bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		v.report(path, err.Error())
		return
	}
	if v.visiting == nil {
		v.visiting = map[string]bool{}
	}
	if v.visited == nil {
		v.visited = map[string]bool{}
	}
	if canonical, e := filepath.EvalSymlinks(abs); e == nil {
		abs = canonical
	}
	if v.visiting[abs] {
		v.report(abs, "обнаружен цикл импортов: "+path)
		return
	}
	if v.visited[abs] {
		return
	}
	v.visiting[abs] = true
	defer func() {
		v.visiting[abs] = false
		v.visited[abs] = true
	}()

	data, err := os.ReadFile(abs)
	if err != nil {
		v.report(abs, err.Error())
		return
	}

	lx := &Lexer{src: string(data), line: 1, col: 1}
	toks, lexErrs := lx.Tokenize()
	for _, e := range lexErrs {
		v.report(abs, e.Error())
	}
	if len(lexErrs) > 0 {
		return
	}

	p := &Parser{toks: toks, vars: map[string]bool{}}
	mod, err := p.ParseModule()
	for _, e := range p.errs { // восстановимые: весь список, не первая
		v.report(abs, e.Error())
	}
	if err != nil { // фатальная: дальше структура непредсказуема
		v.report(abs, err.Error())
		return
	}

	if len(p.errs) > 0 {
		return
	}
	if v.ast && top {
		out, _ := json.MarshalIndent(mod, "", "  ")
		fmt.Println(string(out))
	}
	if v.jsonDir != "" {
		if err := v.writeJSON(abs, mod); err != nil {
			v.report(abs, err.Error())
			return
		}
	}
	if !v.quiet {
		fmt.Printf("%s: OK\n", path)
	}

	if v.noImports {
		return
	}
	dir := filepath.Dir(abs)
	for _, ref := range altRefs(mod) {
		child := filepath.Join(dir, ref)
		st, err := os.Stat(child)
		if err != nil || st.IsDir() {
			v.report(abs, "файл .alt не найден: "+ref)
			continue
		}
		v.check(child, false)
	}
}

// altRefs собирает все относительные пути к .alt в дереве AST —
// любая ссылка вида ./name.alt (imports, configuration = ./…, и т.д.)
// считается ссылкой на модуль и проверяется рекурсивно.
func altRefs(n *Node) []string {
	var out []string
	var walk func(x *Node)
	walk = func(x *Node) {
		if x == nil {
			return
		}
		if x.Type == "path" && x.PathKind == "rel" && strings.HasSuffix(x.Value, ".alt") {
			out = append(out, x.Value)
		}
		for _, a := range x.Attrs {
			walk(a)
		}
		for _, it := range x.Items {
			walk(it)
		}
		for _, pr := range x.Pairs {
			walk(pr)
		}
		walk(x.Body)
	}
	walk(n)
	return out
}

// writeJSON пишет AST модуля в <jsonDir>/<имя>.json (configuration.alt →
// configuration.json) — готовый файл для передачи другим бинарникам alt-pm.
func (v *Validator) writeJSON(abs string, mod *Node) error {
	if err := os.MkdirAll(v.jsonDir, 0755); err != nil {
		return err
	}
	base := filepath.Base(abs)
	name := strings.TrimSuffix(base, ".alt") + ".json"
	out := filepath.Join(v.jsonDir, name)
	data, err := json.MarshalIndent(mod, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0644); err != nil {
		return err
	}
	if !v.quiet {
		fmt.Printf("%s: JSON → %s\n", abs, out)
	}
	return nil
}

func main() {
	quiet := flag.Bool("quiet", false, "только код возврата")
	ast := flag.Bool("ast", false, "напечатать AST (JSON)")
	noImports := flag.Bool("no-imports", false, "не проверять импорты")
	jsonDir := flag.String("json", "", "папка: записать AST каждого валидного файла в <имя>.json")
	eval := flag.Bool("eval", false, "evaluate module graph")
	plan := flag.Bool("plan", false, "evaluate and resolve build plan")
	applyInit := flag.Bool("apply-init", false, "render PID 1 services from the plan's generator into -root")
	backend := flag.String("backend-request", "", "emit backend request for manager")
	operation := flag.String("operation", "", "backend operation: install (default), inspect, sync")
	finalize := flag.Bool("finalize", false, "include manifest, archive and publish phase")
	output := flag.String("output", "", "finalize artifact directory (default <cache>/out)")
	publish := flag.String("publish", "", "finalize publish directory (default <stratasDir>/<stratum>)")
	root := flag.String("root", "", "disposable staging root")
	tools := flag.String("tools", "", "native backend tools directory")
	cache := flag.String("cache", "", "cache override")
	manifest := flag.String("backend-manifest", "", "trusted backend manifest; execute request when supplied")
	staging := flag.String("staging-runner", "", "trusted Linux staging runner (requires root)")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "использование: altval [-quiet] [-ast] [-no-imports] [-json папка] файл.alt …")
		os.Exit(2)
	}
	if *eval || *plan || *backend != "" || *applyInit {
		if len(files) != 1 {
			fmt.Fprintln(os.Stderr, "one entrypoint required")
			os.Exit(2)
		}
		if *applyInit {
			if *backend != "" {
				fmt.Fprintln(os.Stderr, "apply-init cannot be combined with backend-request")
				os.Exit(2)
			}
			if *root == "" {
				fmt.Fprintln(os.Stderr, "apply-init requires -root")
				os.Exit(2)
			}
		}
		ir, e := EvaluateModules(files[0], StandardLib())
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		var result any = ir
		if *plan || *backend != "" || *applyInit {
			p, errs := ResolveUnified(ir)
			if len(errs) > 0 {
				fmt.Fprintln(os.Stderr, errs)
				os.Exit(1)
			}
			result = p
			if *applyInit {
				if e := ApplyInit(*root, p); e != nil {
					fmt.Fprintln(os.Stderr, e)
					os.Exit(1)
				}
				result = map[string]any{
					"root":     *root,
					"init":     p.Pid1.Type,
					"services": len(p.Services),
				}
			}
			if *backend != "" {
				var r BackendRequest
				var err error
				if *finalize {
					r, err = FinalizeRequestFromPlan(p, *backend, *root, *cache, *tools, "", "", *output, *publish)
				} else if *operation != "" && *operation != "install" {
					r, err = OperationRequestFromPlan(p, *backend, *operation, *root, *cache, *tools, "", "")
				} else {
					r, err = BackendRequestFromPlan(p, *backend, *root, *cache, *tools, "", "")
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				result = r
				if *manifest != "" {
					if os.Geteuid() == 0 {
						fmt.Fprintln(os.Stderr, "root backend execution moved to alt-executor")
						os.Exit(1)
					}
					b, err := LoadBackend(*manifest)
					if err == nil && b.Name != p.Strata[p.Managers[*backend]].Manager {
						err = fmt.Errorf("backend name mismatch")
					}
					if err != nil {
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					b.StagingRunner = *staging
					response, err := b.Run(context.Background(), r)
					if err != nil {
						fmt.Fprintln(os.Stderr, err)
						os.Exit(1)
					}
					result = response
				}
			}
		}
		if !*quiet {
			b, e := json.MarshalIndent(result, "", "  ")
			if e != nil {
				fmt.Fprintln(os.Stderr, e)
				os.Exit(1)
			}
			fmt.Println(string(b))
		}
		return
	}
	v := &Validator{quiet: *quiet, ast: *ast, noImports: *noImports, jsonDir: *jsonDir, visited: map[string]bool{}}
	for _, f := range files {
		v.check(f, true)
	}
	if v.failed {
		os.Exit(1)
	}
}
