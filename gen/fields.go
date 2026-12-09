package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

type fieldExample struct {
	role string
	line string
	name string
}

// one name per role in samples/tour/tour.go: text that finds its line, then the name on that line
var fieldExamples = []fieldExample{
	{"exportedFunction", "func Print", "Print"},
	{"function", "func total", "total"},
	{"receiver", "func (c *Counter) Add", "c"},
	{"parameter", "func (c *Counter) Add", "words"},
	{"localVariable", "added := 0", "added"},
	{"scopedVariable", "for _, w := range", "w"},
	{"shadowingVariable", "if w := strings", "w"},
	{"packageVariable", "var registry", "registry"},
	{"exportedPackageVariable", "var Registry", "Registry"},
	{"constant", "const step", "step"},
	{"packageConstant", "const limit", "limit"},
	{"exportedPackageConstant", "const Limit", "Limit"},
	{"exportedInterface", "type Store interface", "Store"},
	{"interface", "type store interface", "store"},
	{"exportedStruct", "type Counter struct", "Counter"},
	{"struct", "type counter struct", "counter"},
	{"typeDefinition", "type ID string", "ID"},
	{"typeReference", "func Print", "Counter"},
	{"exportedField", "Name  string", "Name"},
	{"field", "count int", "count"},
	{"builtin", "return len(words)", "len"},
	{"string", `"fmt"`, `"fmt"`},
	{"package", "fmt.Println", "fmt"},
}

type fieldRow struct {
	role   string
	line   int
	tok    token
	vscode vscodeRule
	zed    int
}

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

func exampleRow(role string, lines [][]token) (fieldRow, error) {
	i := slices.IndexFunc(fieldExamples, func(e fieldExample) bool { return e.role == role })
	if i < 0 {
		return fieldRow{}, fmt.Errorf("role %s has no example in samples/tour", role)
	}
	ex := fieldExamples[i]

	var found []int
	for n, toks := range lines {
		var text strings.Builder
		for _, t := range toks {
			text.WriteString(t.text)
		}
		if strings.Contains(text.String(), ex.line) {
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		return fieldRow{}, fmt.Errorf("%s: %q is on %d lines of samples/tour, want 1", role, ex.line, len(found))
	}

	n := found[0]
	k := slices.IndexFunc(lines[n], func(t token) bool { return t.tokenType != "" && t.text == ex.name })
	if k < 0 {
		return fieldRow{}, fmt.Errorf("%s: no %s token on the line with %q", role, ex.name, ex.line)
	}
	tok := lines[n][k]

	vs, err := vscodeMatch(tok.tokenType, tok.modifiers)
	if err != nil {
		return fieldRow{}, fmt.Errorf("%s: %w", role, err)
	}

	z, ok := zedMatch(tok.tokenType, tok.modifiers)
	if vs.role != role || !ok || zedRules[z].role != role {
		return fieldRow{}, fmt.Errorf("%s: %s %v gets %s in vs code and %s in zed", role, tok.tokenType, tok.modifiers,
			vs.role, zedRules[z].role)
	}
	return fieldRow{role, n + 1, tok, vs, z}, nil
}

// patchModifier reports whether the gopls-tint patch, not gopls itself, puts mod on this token
func patchModifier(mod string, modifiers []string) bool {
	switch mod {
	case "exported", "receiver", "scoped":
		return true
	case "static":
		return slices.Contains(modifiers, "readonly")
	case "shadowing":
		return !slices.Contains(modifiers, "definition")
	}
	return false
}

func fieldsPreview(palette map[string]string, roles []string, golden string) (string, error) {
	var (
		data []byte
		err  error
	)
	data, err = os.ReadFile(golden)
	if err != nil {
		return "", err
	}

	var lines [][]token
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		lines = append(lines, lineTokens(l))
	}

	rows := make([]fieldRow, 0, len(roles))
	for _, role := range roles {
		var row fieldRow
		row, err = exampleRow(role, lines)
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
	const (
		bright, dim, amber, dimAmber = "#DFE1E5", "#6F7378", "#FFD88F", "#9C8452"
		gap, rowH                    = 3, 2*lineHeight + 10
	)
	cols := []int{len("role"), len("example"), len("gopls sends"), len("editor rule")}
	for _, r := range rows {
		cols[0] = max(cols[0], 2+len(r.role))
		cols[1] = max(cols[1], len(r.tok.text), len(fmt.Sprintf("tour.go:%d", r.line)))
		cols[2] = max(cols[2], len(r.tok.tokenType+" "+strings.Join(r.tok.modifiers, " ")))
		zed := fmt.Sprintf("Zed     #%d ", r.zed+1) + ruleText(zedRules[r.zed])
		cols[3] = max(cols[3], len("VS Code "+r.vscode.selector+":go"), len(zed))
	}
	x := make([]float64, len(cols))
	chars := 0
	for i, c := range cols {
		x[i] = padX + float64(chars)*charWidth
		chars += c + gap
	}

	legend := []string{
		"bright: the modifiers the winning rule uses · amber: put there by the gopls-tint patch",
		"VS Code: the matching rule with the most modifiers wins · Zed: the first matching rule wins, #n is its place",
	}
	width := padX*2 + int(float64(max(chars-gap, len(legend[1])))*charWidth)
	top := titleH + padY + lineHeight
	height := top + len(rows)*rowH + padY + len(legend)*lineHeight + padY

	var b strings.Builder
	svgOpen(&b, width, height)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="8" fill="%s"/>`+"\n", width, height, base["background"])
	fmt.Fprintf(&b, `<path d="M8 0H%d a8 8 0 0 1 8 8V%dH0V8a8 8 0 0 1 8-8z" fill="%s"/>`+"\n",
		width-8, titleH, base["title"])
	fmt.Fprintf(&b, `<text x="%d" y="20" fill="%s">from gopls tokens to editor rules: samples/tour/tour.go</text>`+"\n",
		padX, base["comment"])
	fmt.Fprintf(&b, `<text y="%d">`, top-5)
	for i, h := range []string{"role", "example", "gopls sends", "editor rule"} {
		writeWords(&b, x[i], []span{{h, base["comment"]}})
	}
	b.WriteString("</text>\n")

	for i, r := range rows {
		y := top + i*rowH
		first, second := y+lineHeight+2, y+2*lineHeight+2
		fmt.Fprintf(&b, `<line x1="%d" x2="%d" y1="%d" y2="%d" stroke="%s"/>`+"\n", padX, width-padX, y, y, base["title"])
		color := palette[r.role]
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="11" height="11" rx="2" fill="%s"/>`+"\n", padX, first-10, color)

		used := slices.Concat(strings.Split(r.vscode.selector, ".")[1:], zedRules[r.zed].modifiers)
		sends := []span{{r.tok.tokenType + " ", bright}}
		for _, m := range r.tok.modifiers {
			c := dim
			switch patch := patchModifier(m, r.tok.modifiers); {
			case patch && slices.Contains(used, m):
				c = amber
			case patch:
				c = dimAmber
			case slices.Contains(used, m):
				c = bright
			}
			sends = append(sends, span{m + " ", c})
		}

		fmt.Fprintf(&b, `<text y="%d">`, first)
		writeWords(&b, x[0]+2*charWidth, []span{{r.role, color}})
		writeWords(&b, x[1], []span{{r.tok.text, tokenColor(palette, r.tok.tokenType, r.tok.modifiers)}})
		writeWords(&b, x[2], sends)
		writeWords(&b, x[3], []span{{"VS Code ", base["comment"]}, {r.vscode.selector + ":go", base["text"]}})
		b.WriteString("</text>\n")

		fmt.Fprintf(&b, `<text y="%d">`, second)
		writeWords(&b, x[0]+2*charWidth, []span{{palette[r.role], base["comment"]}})
		writeWords(&b, x[1], []span{{fmt.Sprintf("tour.go:%d", r.line), base["comment"]}})
		writeWords(&b, x[3], []span{{"Zed     ", base["comment"]}, {fmt.Sprintf("#%d ", r.zed+1), base["comment"]},
			{ruleText(zedRules[r.zed]), base["text"]}})
		b.WriteString("</text>\n")
	}

	for i, l := range legend {
		fmt.Fprintf(&b, `<text y="%d">`, top+len(rows)*rowH+padY+(i+1)*lineHeight-5)
		writeWords(&b, padX, []span{{l, base["comment"]}})
		b.WriteString("</text>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}
