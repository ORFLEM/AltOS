// ir.go — эмиттер IR (промежуточного представления) для .alt.
//
// IR v0: плоская карта «точечный путь опции → значение» — контракт
// между парсером и потребителями (модульная система, этап B;
// вычислитель конфигурации; сборщик системы).
//
// Правила сведения:
//   - секция a.b.c { … }          → префикс пути a.b.c
//   - присваивание a.b.c = v      → путь a.b.c, значение v
//   - шапка let [ x, y ] in:      → entry "_header" = [x, y]
//   - привязка let t: [ x ] in:   → entry "_let.<путь>.t" = [x]
//   - строки/числа/пути/слова     → скаляр (строкой; типы — на этапе B)
//   - переменная из шапки         → {"$var": "имя"}
//   - список                      → массив; запись в списке → объект
//   - with pkgs: [ … ]            → {"$with": "pkgs", "value": [ … ]}
//   - лямбда lib.f: './x'         → {"$lambda": "lib.f", "value": "./x"}
//
// Позиции (строка:колонка) сохраняются — семантике на этапе B
// понадобится указывать место ошибки в исходнике.
package main

// IR v0 не эмитит позиции: поле Pos в IREntry оставлено для
// семантического уровня (этап B), где ошибки ссылаются на исходник.

// IREntry — одна строка плоской карты.
type IREntry struct {
	Path  string `json:"path"`
	Value any    `json:"value"`
	Pos   string `json:"pos,omitempty"`
}

// EmitIR сводит AST модуля в плоскую карту записей[cite: 5].
func EmitIR(mod *Node) []IREntry {
	var out []IREntry
	if mod.Header != nil {
		if mod.Header.Name != "" {
			out = append(out, IREntry{
				Path:  "_let." + mod.Header.Name,
				Value: mod.Header.Names,
				Pos:   mod.Header.Pos,
			})
		} else {
			out = append(out, IREntry{
				Path:  "_header",
				Value: mod.Header.Names,
				Pos:   mod.Header.Pos,
			})
		}
	}
	return append(out, flattenEntries("", mod.Attrs)...)
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// flattenEntries сводит записи набора в entries с учётом префикса[cite: 5].
func flattenEntries(prefix string, entries []*Node) []IREntry {
	var out []IREntry
	for _, e := range entries {
		switch e.Type {
		case "assign":
			pos := e.Pos
			if pos == "" && e.Body != nil {
				pos = e.Body.Pos
			}
			out = append(out, IREntry{
				Path:  joinPath(prefix, e.Dotted),
				Value: irValue(e.Body),
				Pos:   pos,
			})
		case "section":
			if e.Body != nil {
				out = append(out, flattenEntries(joinPath(prefix, e.Dotted), e.Body.Attrs)...)
			}
		case "let":
			name := e.Name
			if name == "" {
				name = "args"
			}
			out = append(out, IREntry{
				Path:  "_let." + joinPath(prefix, name),
				Value: e.Names,
				Pos:   e.Pos,
			})
		default:
			pos := e.Pos
			if pos == "" && e.Body != nil {
				pos = e.Body.Pos
			}
			out = append(out, IREntry{
				Path:  joinPath(prefix, "$expr"),
				Value: irValue(e),
				Pos:   pos,
			})
		}
	}
	return out
}

// irValue сводит значение в примитивы: string/[]any/map[string]any.
func irValue(n *Node) any {
	if n == nil {
		return nil
	}
	switch n.Type {
	case "string", "number", "path", "color":
		return n.Value
	case "word":
		return n.Name
	case "var":
		return map[string]any{"$var": n.Name}
	case "list":
		arr := []any{}
		for _, it := range n.Items {
			arr = append(arr, irValue(it))
		}
		return arr
	case "record":
		m := map[string]any{}
		for _, pr := range n.Pairs {
			m[pr.Name] = irValue(pr.Body)
		}
		return m
	case "set":
		// вложенный набор как значение: сводим его записи в объект
		m := map[string]any{}
		for _, e := range flattenEntries("", n.Attrs) {
			m[e.Path] = e.Value
		}
		return m
	case "with":
		return map[string]any{"$with": n.Target, "value": irValue(n.Body)}
	case "lambda":
		return map[string]any{"$lambda": n.Target, "value": irValue(n.Body)}
	}
	return nil
}
