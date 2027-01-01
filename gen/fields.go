package main

import (
	"fmt"
	"slices"
	"strings"
)

type fieldExample struct {
	role string
	line string
	name string
	nth  []int
	note string
}

// one name per role in samples/tour/tour.go: text that finds its line, the name, and which of its uses to box
var fieldExamples = []fieldExample{
	{role: "exportedFunction", line: "func Print", name: "Print"},
	{role: "function", line: "func total", name: "total"},
	{role: "receiver", line: "func (c *Counter) Add", name: "c"},
	{role: "parameter", line: "func (c *Counter) Add", name: "words"},
	{role: "localVariable", line: "added := 0", name: "added"},
	{role: "blockLocalVariable", line: "for _, w := range", name: "w"},
	{role: "shadowingVariable", line: "if w := strings", name: "w", nth: []int{0, 2},
		note: "both inner *w*: the declaration and its use"},
	{role: "packageVariable", line: "var registry", name: "registry"},
	{role: "exportedPackageVariable", line: "var Registry", name: "Registry"},
	{role: "constant", line: "const step", name: "step"},
	{role: "packageConstant", line: "const limit", name: "limit"},
	{role: "exportedPackageConstant", line: "const Limit", name: "Limit"},
	{role: "exportedInterface", line: "type Store interface", name: "Store"},
	{role: "interface", line: "type store interface", name: "store"},
	{role: "exportedStruct", line: "type Counter struct", name: "Counter"},
	{role: "struct", line: "type counter struct", name: "counter"},
	{role: "typeDefinition", line: "type ID string", name: "ID"},
	{role: "typeReference", line: "func Print", name: "Counter"},
	{role: "exportedField", line: "Name  string", name: "Name"},
	{role: "field", line: "count int", name: "count"},
	{role: "builtin", line: "return len(words)", name: "len"},
	{role: "string", line: `"fmt"`, name: `"fmt"`},
	{role: "package", line: "fmt.Println", name: "fmt"},
}

type fieldRow struct {
	example fieldExample
	toks    []token
	hits    []int
	vscode  vscodeRule
	zed     int
}

func (r fieldRow) tok() token { return r.toks[r.hits[0]] }

// vscodeMatch picks a rule the way vs code does: the matching selector with the most modifiers; a tie is an error
func vscodeMatch(tokenType string, modifiers []string) (vscodeRule, error) {
	var (
		best  vscodeRule
		count = -1
		tie   bool
	)
	for _, r := range vscodeRules {
		parts := strings.Split(r.selector, ".")
		if parts[0] != tokenType || !hasAll(modifiers, parts[1:]) {
			continue
		}
		switch n := len(parts) - 1; {
		case n > count:
			best, count, tie = r, n, false
		case n == count:
			tie = true
		}
	}
	if count < 0 {
		return vscodeRule{}, fmt.Errorf("no vs code rule matches %s %v", tokenType, modifiers)
	}
	if tie {
		return vscodeRule{}, fmt.Errorf("vs code rules tie for %s %v", tokenType, modifiers)
	}
	return best, nil
}

func exampleRow(t tour, ex fieldExample) (fieldRow, error) {
	n, err := t.find(ex.line)
	if err != nil {
		return fieldRow{}, fmt.Errorf("%s: %w", ex.role, err)
	}

	row := fieldRow{example: ex, toks: t.lines[n]}
	var named []int
	for k, tok := range row.toks {
		if tok.tokenType != "" && tok.text == ex.name {
			named = append(named, k)
		}
	}

	nth := ex.nth
	if len(nth) == 0 {
		nth = []int{0}
	}
	for _, i := range nth {
		if i >= len(named) {
			return fieldRow{}, fmt.Errorf("%s: no use %d of %s on the line with %q", ex.role, i, ex.name, ex.line)
		}

		tok := row.toks[named[i]]
		var vs vscodeRule
		vs, err = vscodeMatch(tok.tokenType, tok.modifiers)
		if err != nil {
			return fieldRow{}, fmt.Errorf("%s: %w", ex.role, err)
		}

		z, ok := zedMatch(tok.tokenType, tok.modifiers)
		zedRole := "nothing"
		if ok {
			zedRole = zedRules[z].role
		}
		if vs.role != ex.role || zedRole != ex.role {
			return fieldRow{}, fmt.Errorf("%s: %s %v gets %s in vs code and %s in zed", ex.role, tok.tokenType,
				tok.modifiers, vs.role, zedRole)
		}
		if len(row.hits) == 0 {
			row.vscode, row.zed = vs, z
		}
		row.hits = append(row.hits, named[i])
	}
	return row, nil
}

func fieldsPreview(palette map[string]string, roles []string, t tour) (string, error) {
	rows := make([]fieldRow, 0, len(roles))
	for _, role := range roles {
		i := slices.IndexFunc(fieldExamples, func(e fieldExample) bool { return e.role == role })
		if i < 0 {
			return "", fmt.Errorf("role %s has no example in samples/tour", role)
		}

		row, err := exampleRow(t, fieldExamples[i])
		if err != nil {
			return "", err
		}
		rows = append(rows, row)
	}
	return drawFields(palette, rows), nil
}

func ruleText(r zedRule) string {
	if len(r.modifiers) == 0 {
		return r.tokenType
	}
	return r.tokenType + " [" + strings.Join(r.modifiers, ", ") + "]"
}

func drawFields(palette map[string]string, rows []fieldRow) string {
	const gap, rowPad = 3, 10
	headers := []string{"role in palette.json", "example (name boxed), then what gopls sends", "winning rule"}
	cols := []int{len(headers[0]), len(headers[1]), len(headers[2])}
	for _, r := range rows {
		spans, _ := codeRow(palette, r.toks)
		cols[0] = max(cols[0], 2+len(r.example.role))
		cols[1] = max(cols[1], spansLen(spans), chipsLen(r.tok()))
		cols[2] = max(cols[2], len("VS Code "+r.vscode.selector+":go"),
			len(fmt.Sprintf("Zed     #%d ", r.zed+1)+ruleText(zedRules[r.zed])))
	}
	x := make([]float64, len(cols))
	chars := 0
	for i, c := range cols {
		x[i] = padX + float64(chars)*charWidth
		chars += c + gap
	}

	legend := []string{
		"bright: the modifiers the winning rule uses; dim: sent too, but they don't change the color",
		"VS Code: the matching rule with the most modifiers wins · Zed and Neovim: the first matching rule wins, #n is its place",
	}
	width := padX*2 + int(float64(max(chars-gap, len(legend[1])))*charWidth)
	top := titleH + padY + lineHeight
	body := 0
	for _, r := range rows {
		body += rowLines(r)*lineHeight + rowPad
	}
	height := top + body + padY + (len(legend)+len(modLegend))*lineHeight + padY

	var b strings.Builder
	frame(&b, width, height, "every color in the palette: its example in tour.go, what gopls sends, the winning rule")
	var head []span
	for i, h := range headers {
		head = append(head, span{text: h + strings.Repeat(" ", cols[i]+gap-len(h)), color: base["comment"]})
	}
	textLine(&b, padX, top-5, head)

	y := top
	for _, r := range rows {
		fmt.Fprintf(&b, `<line x1="%d" x2="%d" y1="%d" y2="%d" stroke="%s"/>`+"\n", padX, width-padX, y, y, border)
		first, second := y+lineHeight+2, y+2*lineHeight+2
		role := r.example.role
		swatch(&b, padX, first, palette[role])

		spans, at := codeRow(palette, r.toks)
		for _, k := range r.hits {
			box(&b, x[1]+float64(at[k])*charWidth, first, len([]rune(r.toks[k].text)))
		}
		textLine(&b, x[0]+2*charWidth, first, []span{{text: role, color: palette[role]}})
		textLine(&b, x[1], first, spans)
		textLine(&b, x[2], first, []span{{text: "VS Code ", color: prose},
			{text: r.vscode.selector + ":go", color: base["text"]}})

		textLine(&b, x[0]+2*charWidth, second, []span{{text: palette[role], color: base["comment"]}})
		writeChips(&b, x[1], second, r.tok(), usedBy(slices.Concat(strings.Split(r.vscode.selector, ".")[1:],
			zedRules[r.zed].modifiers)))
		textLine(&b, x[2], second, []span{{text: fmt.Sprintf("Zed     #%d ", r.zed+1), color: prose},
			{text: ruleText(zedRules[r.zed]), color: base["text"]}})
		if r.example.note != "" {
			textLine(&b, x[1], second+lineHeight, wrap(markup(r.example.note), cols[1])[0])
		}
		y += rowLines(r)*lineHeight + rowPad
	}

	baseline := top + body + padY + lineHeight - 5
	writeModLegend(&b, padX, baseline, chipUsed)
	for i, l := range legend {
		textLine(&b, padX, baseline+(len(modLegend)+i)*lineHeight, []span{{text: l, color: prose}})
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func rowLines(r fieldRow) int {
	if r.example.note != "" {
		return 3
	}
	return 2
}
