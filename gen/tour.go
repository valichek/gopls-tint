package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	bright   = "#DFE1E5"
	prose    = "#8B8F94"
	goTerm   = "#C9CCD1"
	lineNo   = "#606366"
	card     = "#313335"
	border   = "#3C3F41"
	pillFill = "#232425"
)

type note struct {
	line string
	text string
}

// what tour.svg says beside a line: *name* marks a name, `term` a go term or modifier
var tourNotes = []note{
	{`"fmt"`, "import path: one `string` token (patch)"},
	{"type Store interface", "*Store* exported interface · *Get* exported method · *ID*, *Counter* type references"},
	{"type store interface", "*store* interface · *get* method"},
	{"type Counter struct", "*Counter* exported struct"},
	{"Name  string", "*Name* exported field"},
	{"count int", "*count* field"},
	{"type counter struct", "*counter* struct · *n* field"},
	{"type ID string", "*ID* type definition: exported, but only structs and interfaces have exported colors"},
	{"const Limit", "*Limit* exported package constant (`static` on constants: patch)"},
	{"const limit", "*limit* package constant"},
	{"const max", "*max* package constant that shadows the built-in `max`: `shadowing` wins over the constant colors"},
	{"var Registry", "*Registry* exported package variable"},
	{"var registry", "*registry* package variable (`static`)"},
	{"func (c *Counter) Add", "*c* receiver (patch) · *Add* exported method · *words* parameter"},
	{"const step", "*step* local constant: `readonly`, no `static`"},
	{"added := 0", "*added* declared at the function's top level, so not `blockLocal`"},
	{"for _, w := range", "*w* declared by the `for`, so `blockLocal`: it ends with the loop"},
	{"if w := strings", "the inner *w* shadows the loop's *w*: `shadowing` on its declaration and its use; " +
		"*TrimSpace(w)* still reads the loop's *w*, so that one is only `blockLocal`"},
	{"added += step", "*added*, *step* function level, same colors as above"},
	{"c.count = min(", "*min* is this file's own (below) and shadows the built-in, so every use is `shadowing`; " +
		"functions keep their color"},
	{"return len(words)", "*len* built-in (`defaultLibrary`)"},
	{"func Print", "*Print* exported function · *c* plain parameter · *fmt* package · " +
		"*Println* exported function of another package"},
	{"func total", "*total* function · *limit*, *registry* package level"},
	{"func min(", "*min* declared: `definition` and `shadowing`, it hides the built-in"},
	{"if a < b", "*a*, *b* parameters; this `if` declares nothing, so nothing is `blockLocal`"},
}

type tour struct {
	golden []string
	src    []string
	lines  [][]token
}

func readTour(path string) (tour, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return tour{}, err
	}

	var t tour
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		toks := lineTokens(l)
		var src strings.Builder
		for _, tok := range toks {
			src.WriteString(tok.text)
		}
		t.golden = append(t.golden, l)
		t.src = append(t.src, src.String())
		t.lines = append(t.lines, toks)
	}
	return t, nil
}

func (t tour) find(needle string) (int, error) {
	var found []int
	for i, l := range t.src {
		if strings.Contains(l, needle) {
			found = append(found, i)
		}
	}
	if len(found) != 1 {
		return 0, fmt.Errorf("%q is on %d lines of samples/tour, want 1", needle, len(found))
	}
	return found[0], nil
}

// named finds the first token called name on the line with needle
func (t tour) named(needle, name string) (int, int, error) {
	i, err := t.find(needle)
	if err != nil {
		return 0, 0, err
	}

	k := slices.IndexFunc(t.lines[i], func(tok token) bool { return tok.tokenType != "" && tok.text == name })
	if k < 0 {
		return 0, 0, fmt.Errorf("no %s token on the line with %q", name, needle)
	}
	return i, k, nil
}

// block is the lines from the one with start to the closing brace at its indentation
func (t tour) block(start string) ([2]int, error) {
	i, err := t.find(start)
	if err != nil {
		return [2]int{}, err
	}

	indent := strings.Repeat("\t", len(t.src[i])-len(strings.TrimLeft(t.src[i], "\t")))
	for j := i + 1; j < len(t.src); j++ {
		if t.src[j] == indent+"}" {
			return [2]int{i, j}, nil
		}
	}
	return [2]int{}, fmt.Errorf("no closing brace for %q", start)
}

func writeTour(palette map[string]string, roles []string) error {
	t, err := readTour(filepath.Join("samples", "tour", "tour.go.golden"))
	if err != nil {
		return err
	}

	draw := []struct {
		name string
		svg  func(map[string]string, []string, tour) (string, error)
	}{
		{"tour", tourPreview},
		{"flow", flowPreview},
		{"sends", sendsPreview},
		{"fields", fieldsPreview},
		{"rules", rulesPreview},
	}
	for _, d := range draw {
		var svg string
		svg, err = d.svg(palette, roles, t)
		if err != nil {
			return fmt.Errorf("preview/%s.svg: %w", d.name, err)
		}

		err = os.WriteFile(filepath.Join("preview", d.name+".svg"), []byte(svg), 0o644)
		if err != nil {
			return err
		}
	}
	return nil
}

type styledRune struct {
	r     rune
	color string
	bold  bool
}

func markup(s string) []styledRune {
	var (
		out        []styledRune
		name, term bool
	)
	for _, r := range s {
		switch r {
		case '*':
			name = !name
		case '`':
			term = !term
		default:
			switch {
			case name:
				out = append(out, styledRune{r, bright, true})
			case term:
				out = append(out, styledRune{r, goTerm, false})
			default:
				out = append(out, styledRune{r, prose, false})
			}
		}
	}
	return out
}

// wrap breaks styled text into lines of at most width columns, at spaces
func wrap(text []styledRune, width int) [][]span {
	var (
		lines      [][]styledRune
		line, word []styledRune
	)
	flush := func() {
		if len(word) == 0 {
			return
		}
		if len(line) > 0 && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = nil
		}
		if len(line) > 0 {
			line = append(line, styledRune{' ', prose, false})
		}
		line = append(line, word...)
		word = nil
	}
	for _, r := range text {
		if r.r == ' ' {
			flush()
			continue
		}
		word = append(word, r)
	}
	flush()
	if len(line) > 0 {
		lines = append(lines, line)
	}

	out := make([][]span, len(lines))
	for i, l := range lines {
		for _, r := range l {
			if n := len(out[i]); n > 0 && out[i][n-1].color == r.color && out[i][n-1].bold == r.bold {
				out[i][n-1].text += string(r.r)
				continue
			}
			out[i] = append(out[i], span{string(r.r), r.color, r.bold})
		}
	}
	return out
}

func textLine(b *strings.Builder, x float64, baseline int, spans []span) {
	fmt.Fprintf(b, `<text y="%d">`, baseline)
	writeWords(b, x, spans)
	b.WriteString("</text>\n")
}

func spansLen(spans []span) int {
	n := 0
	for _, s := range spans {
		n += len([]rune(s.text))
	}
	return n
}

// codeRow colors one source line without its indentation; cols[k] is the column where token k starts
func codeRow(palette map[string]string, toks []token) ([]span, []int) {
	spans := make([]span, 0, len(toks))
	cols := make([]int, len(toks))
	col, lead := 0, true
	for k, tok := range toks {
		text := tok.text
		if lead {
			text = strings.TrimLeft(text, "\t")
			lead = text == ""
		}
		color := base["text"]
		if tok.tokenType != "" {
			color = tokenColor(palette, tok.tokenType, tok.modifiers)
		}
		cols[k] = col
		spans = append(spans, span{text: text, color: color})
		col += len([]rune(text))
	}
	return spans, cols
}

func box(b *strings.Builder, x float64, baseline, chars int) {
	fmt.Fprintf(b, `<rect x="%.1f" y="%d" width="%.1f" height="17" rx="3" fill="none" `+
		`stroke="#FFFFFF" stroke-opacity=".7"/>`+"\n",
		x-2, baseline-13, float64(chars)*charWidth+4)
}

func swatch(b *strings.Builder, x float64, baseline int, color string) {
	fmt.Fprintf(b, `<rect x="%.1f" y="%d" width="11" height="11" rx="2" fill="%s"/>`+"\n", x, baseline-10, color)
}

type chipState int

const (
	chipPlain chipState = iota
	chipUsed
	chipUnused
)

// modClass tells where a modifier comes from: the lsp standard, gopls itself, the gopls-tint patch or the type's shape
func modClass(mod string, modifiers []string) string {
	switch {
	case patchModifier(mod, modifiers):
		return "patch"
	case mod == "shadowing":
		return "gopls"
	case slices.Contains([]string{"definition", "readonly", "static", "defaultLibrary", "declaration", "deprecated"}, mod):
		return "standard"
	}
	return "shape"
}

// patchModifier reports whether the gopls-tint patch, not gopls itself, puts mod on this token
func patchModifier(mod string, modifiers []string) bool {
	switch mod {
	case "exported", "receiver", "blockLocal":
		return true
	case "static":
		return slices.Contains(modifiers, "readonly")
	case "shadowing":
		return !slices.Contains(modifiers, "definition")
	}
	return false
}

// chipStyle gives a modifier's text color and, when it has one, its background color and opacity
func chipStyle(class string, state chipState) (string, string, float64) {
	switch {
	case class == "patch" && state != chipUnused:
		return "#FFD88F", "#F0C27A", .14
	case class == "patch":
		return "#B39560", "", 0
	case class == "gopls" && state != chipUnused:
		return "#59FEBE", "#59FEBE", .1
	case class == "gopls":
		return "#3FAF86", "", 0
	case state == chipUsed:
		return "#E6E8EB", "#FFFFFF", .08
	case state == chipUnused || class == "shape":
		return "#6F7378", "", 0
	}
	return "#A4A8AD", "#FFFFFF", .05
}

func chipsLen(tok token) int {
	n := len(tok.tokenType)
	for _, m := range tok.modifiers {
		n += 1 + len(m)
	}
	return n
}

// writeChips draws a token type and its modifiers, each modifier colored by where it comes from
func writeChips(b *strings.Builder, x float64, baseline int, tok token, state func(string) chipState) {
	spans := []span{{text: tok.tokenType + " ", color: bright}}
	col := len(tok.tokenType) + 1
	for _, m := range tok.modifiers {
		fg, bg, opacity := chipStyle(modClass(m, tok.modifiers), state(m))
		if bg != "" {
			fmt.Fprintf(b, `<rect x="%.1f" y="%d" width="%.1f" height="16" rx="3" fill="%s" fill-opacity="%.2f"/>`+"\n",
				x+float64(col)*charWidth-2.5, baseline-12, float64(len(m))*charWidth+5, bg, opacity)
		}
		spans = append(spans, span{text: m + " ", color: fg})
		col += len(m) + 1
	}
	textLine(b, x, baseline, spans)
}

type legendItem struct {
	mod   string
	class string
	text  string
}

func writeLegend(b *strings.Builder, x float64, baseline int, state chipState, items []legendItem) {
	var spans []span
	col := 0
	for _, it := range items {
		fg, bg, opacity := chipStyle(it.class, state)
		if bg != "" {
			fmt.Fprintf(b, `<rect x="%.1f" y="%d" width="%.1f" height="16" rx="3" fill="%s" fill-opacity="%.2f"/>`+"\n",
				x+float64(col)*charWidth-2.5, baseline-12, float64(len(it.mod))*charWidth+5, bg, opacity)
		}
		text := " " + it.text + "   "
		spans = append(spans, span{text: it.mod, color: fg}, span{text: text, color: prose})
		col += len(it.mod) + len(text)
	}
	textLine(b, x, baseline, spans)
}

var modLegend = [][]legendItem{
	{{"readonly", "standard", "standard LSP modifier"}, {"number", "shape", "shape of the type"}},
	{{"shadowing", "gopls", "gopls's own, on declarations"}, {"exported", "patch", "added by the gopls-tint patch"}},
}

func writeModLegend(b *strings.Builder, x float64, baseline int, state chipState) {
	for i, items := range modLegend {
		writeLegend(b, x, baseline+i*lineHeight, state, items)
	}
}

func usedBy(mods []string) func(string) chipState {
	return func(m string) chipState {
		if slices.Contains(mods, m) {
			return chipUsed
		}
		return chipUnused
	}
}

func plain(string) chipState { return chipPlain }

func tourPreview(palette map[string]string, _ []string, t tour) (string, error) {
	const noteCols, numCols = 64, 3
	notes := map[int][][]span{}
	for _, n := range tourNotes {
		i, err := t.find(n.line)
		if err != nil {
			return "", err
		}
		notes[i] = wrap(markup(n.text), noteCols)
	}

	loop, err := t.block("for _, w := range")
	if err != nil {
		return "", err
	}

	inner, err := t.block("if w := strings")
	if err != nil {
		return "", err
	}

	codeCols := 0
	for _, l := range t.src {
		codeCols = max(codeCols, len([]rune(strings.ReplaceAll(l, "\t", "    "))))
	}

	xBand := float64(padX) + float64(numCols+1)*charWidth
	xCode := xBand + 18
	xNote := xCode + float64(codeCols+3)*charWidth
	width := int(xNote+noteCols*charWidth) + padX
	body := 0
	for i := range t.src {
		body += max(1, len(notes[i])) * lineHeight
	}
	legend := [][]span{
		wrap(markup("the `for` block: names declared in it are `blockLocal`"), 90)[0],
		wrap(markup("where the inner *w* is in scope and hides the loop's *w*"), 90)[0],
	}
	top := titleH + padY
	height := top + body + padY + len(legend)*lineHeight + padY

	var b strings.Builder
	frame(&b, width, height, "samples/tour/tour.go: a name for every color")
	fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%d" y2="%d" stroke="%s"/>`+"\n",
		xNote-1.5*charWidth, xNote-1.5*charWidth, top, top+body, border)
	y := top
	for i, l := range t.golden {
		h := max(1, len(notes[i])) * lineHeight
		for k, band := range [][2]int{loop, inner} {
			if i >= band[0] && i <= band[1] {
				color := []string{palette["blockLocalVariable"], palette["shadowingVariable"]}[k]
				fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="5" height="%d" fill="%s" fill-opacity=".7"/>`+"\n",
					xBand+float64(k)*7, y, h, color)
			}
		}
		baseline := y + lineHeight - 5
		textLine(&b, padX, baseline, []span{{text: fmt.Sprintf("%*d", numCols, i+1), color: lineNo}})
		textLine(&b, xCode, baseline, tokenSpans(palette, strings.ReplaceAll(l, "\t", "    ")))
		for k, nl := range notes[i] {
			textLine(&b, xNote, baseline+k*lineHeight, nl)
		}
		y += h
	}

	for k, l := range legend {
		baseline := top + body + padY + (k+1)*lineHeight - 5
		color := []string{palette["blockLocalVariable"], palette["shadowingVariable"]}[k]
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="5" height="14" fill="%s"/>`+"\n", padX, baseline-11, color)
		textLine(&b, padX+12, baseline, l)
	}
	b.WriteString("</svg>\n")
	return b.String(), nil
}

func pillWidth(tok token) float64 {
	return float64(len([]rune(tok.text))+1+chipsLen(tok))*charWidth + 12
}

func sendsPreview(palette map[string]string, _ []string, t tour) (string, error) {
	const width, pillH, rowH, lineGap = 980, 22, 26, 6
	type pill struct {
		x   float64
		row int
		tok token
	}
	type sent struct {
		n     int
		pills []pill
		rows  int
	}

	xPills := float64(padX) + 4*charWidth
	var lines []sent
	body := 0
	for i, toks := range t.lines {
		l := sent{n: i + 1}
		x := xPills
		for _, tok := range toks {
			if tok.tokenType == "" {
				continue
			}
			w := pillWidth(tok)
			if x > xPills && x+w > width-padX {
				l.rows++
				x = xPills
			}
			l.pills = append(l.pills, pill{x, l.rows, tok})
			x += w + 6
		}
		if len(l.pills) == 0 {
			continue
		}
		l.rows++
		lines = append(lines, l)
		body += l.rows*rowH + lineGap
	}

	top := titleH + padY
	height := top + body + padY + (len(modLegend)+1)*lineHeight + padY
	var b strings.Builder
	frame(&b, width, height, "what gopls-tint sends for tour.go: each token's text, type and modifiers")
	y := top
	for _, l := range lines {
		textLine(&b, padX, y+15, []span{{text: fmt.Sprintf("%3d", l.n), color: lineNo}})
		for _, p := range l.pills {
			pt := y + p.row*rowH
			quiet := p.tok.tokenType == "keyword" || p.tok.tokenType == "operator"
			if quiet {
				b.WriteString(`<g opacity=".45">` + "\n")
			}
			fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="%d" rx="5" fill="%s" stroke="#36383B"/>`+"\n",
				p.x, pt, pillWidth(p.tok), pillH, pillFill)
			color := tokenColor(palette, p.tok.tokenType, p.tok.modifiers)
			textLine(&b, p.x+6, pt+15, []span{{text: p.tok.text, color: color, bold: true}})
			writeChips(&b, p.x+6+float64(len([]rune(p.tok.text))+1)*charWidth, pt+15, p.tok, plain)
			if quiet {
				b.WriteString("</g>\n")
			}
		}
		y += l.rows*rowH + lineGap
	}

	baseline := top + body + padY + lineHeight - 5
	writeModLegend(&b, padX, baseline, chipPlain)
	textLine(&b, padX, baseline+len(modLegend)*lineHeight, wrap(markup("dimmed: keywords and operators, "+
		"which gopls sends too but the palette leaves to the theme"), 120)[0])
	b.WriteString("</svg>\n")
	return b.String(), nil
}

func flowPreview(palette map[string]string, _ []string, t tour) (string, error) {
	const name, role = "Limit", "exportedPackageConstant"
	i, k, err := t.named("c.count = min(", name)
	if err != nil {
		return "", err
	}

	tok := t.lines[i][k]
	vs, err := vscodeMatch(tok.tokenType, tok.modifiers)
	if err != nil {
		return "", err
	}

	z, ok := zedMatch(tok.tokenType, tok.modifiers)
	if vs.role != role || !ok || zedRules[z].role != role {
		return "", fmt.Errorf("%s on line %d should be %s in both editors", name, i+1, role)
	}

	const labelCols, contentCols, cardPad, arrowH = 24, 72, 8, 24
	steps := []struct {
		label string
		lines int
	}{
		{fmt.Sprintf("Go source, line %d", i+1), 2},
		{"gopls sends", 2},
		{"editor rule", 3},
		{"color", 2},
	}
	inner := float64(labelCols+contentCols) * charWidth
	width := padX*2 + 28 + int(inner)
	top := titleH + padY
	height := top + padY + (len(steps)-1)*arrowH
	for _, s := range steps {
		height += s.lines*lineHeight + 2*cardPad
	}

	var b strings.Builder
	frame(&b, width, height, "how a name gets its color")
	xl := float64(padX) + 14
	xc := xl + labelCols*charWidth
	used := slices.Concat(strings.Split(vs.selector, ".")[1:], zedRules[z].modifiers)
	y := top
	for s, step := range steps {
		h := step.lines*lineHeight + 2*cardPad
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="8" fill="%s" stroke="%s"/>`+"\n",
			padX, y, width-2*padX, h, card, border)
		first := y + cardPad + lineHeight - 5
		textLine(&b, xl, first, []span{{text: fmt.Sprintf("%d", s+1), color: bright, bold: true},
			{text: "  " + step.label, color: prose}})

		var caption string
		switch s {
		case 0:
			spans, cols := codeRow(palette, t.lines[i])
			box(&b, xc+float64(cols[k])*charWidth, first, len(name))
			textLine(&b, xc, first, spans)
			caption = "*Limit* is an exported package-level constant"
		case 1:
			writeChips(&b, xc, first, tok, usedBy(used))
			caption = "a type and modifiers, no colors; bright: the ones the winning rules use"
		case 2:
			textLine(&b, xc, first, []span{{text: "VS Code ", color: prose}, {text: vs.selector + ":go", color: bright}})
			textLine(&b, xc, first+lineHeight, []span{{text: fmt.Sprintf("Zed     #%d ", z+1), color: prose},
				{text: ruleText(zedRules[z]), color: bright}})
			caption = "VS Code: the most specific rule wins · Zed and Neovim: the first matching rule wins"
		case 3:
			swatch(&b, xc, first, palette[role])
			textLine(&b, xc+2*charWidth, first, []span{{text: role, color: palette[role], bold: true},
				{text: "  " + palette[role], color: prose}})
			caption = "role and color from `palette.json`"
		}
		textLine(&b, xc, first+(step.lines-1)*lineHeight, wrap(markup(caption), contentCols)[0])

		y += h
		if s < len(steps)-1 {
			x := xl + charWidth/2
			fmt.Fprintf(&b, `<path d="M%.1f %dV%d M%.1f %d L%.1f %d L%.1f %d" stroke="%s" stroke-width="1.5" fill="none"/>`+"\n",
				x, y+4, y+arrowH-4, x-4, y+arrowH-9, x, y+arrowH-4, x+4, y+arrowH-9, lineNo)
			y += arrowH
		}
	}
	b.WriteString("</svg>\n")
	return b.String(), nil
}

func rulesPreview(palette map[string]string, _ []string, t tour) (string, error) {
	const name = "max"
	i, k, err := t.named("const max", name)
	if err != nil {
		return "", err
	}

	tok := t.lines[i][k]
	vs, err := vscodeMatch(tok.tokenType, tok.modifiers)
	if err != nil {
		return "", err
	}

	z, ok := zedMatch(tok.tokenType, tok.modifiers)
	if !ok || zedRules[z].role != vs.role {
		return "", fmt.Errorf("%s on line %d gets different colors in vs code and zed", name, i+1)
	}

	type candidate struct {
		rule vscodeRule
		mods int
	}
	var cands []candidate
	for _, r := range vscodeRules {
		parts := strings.Split(r.selector, ".")
		if parts[0] == tok.tokenType && hasAll(tok.modifiers, parts[1:]) {
			cands = append(cands, candidate{r, len(parts) - 1})
		}
	}
	slices.SortStableFunc(cands, func(a, b candidate) int { return b.mods - a.mods })

	var zeds []int
	for j, r := range zedRules {
		if r.tokenType == tok.tokenType {
			zeds = append(zeds, j)
		}
	}

	titles := [2][2]string{
		{"VS Code: the most specific rule wins", "every rule that matches, most modifiers first"},
		{"Zed and Neovim: the first matching rule wins", fmt.Sprintf("the %s rules, tried from the top", tok.tokenType)},
	}
	if z > zeds[0] {
		titles[1][1] += "; crossed out: no match"
	}
	selCols := 0
	for _, c := range cands {
		selCols = max(selCols, len(c.rule.selector)+3)
	}
	leftCols := max(selCols+2+len("3 modifiers")+3, len(titles[0][1]))
	rightCols := len(titles[1][1])
	for _, j := range zeds {
		rightCols = max(rightCols, len(fmt.Sprintf("#%d ", j+1)+ruleText(zedRules[j]))+3)
	}

	const panelPad, itemH = 16, lineHeight + 4
	leftW := float64(leftCols)*charWidth + 2*panelPad
	rightW := float64(rightCols)*charWidth + 2*panelPad
	width := padX*2 + int(leftW+20+rightW)
	panelTop := titleH + padY + 2*lineHeight + 14
	itemsTop := panelTop + panelPad + 2*lineHeight + 6
	panelH := itemsTop - panelTop + max(len(cands), len(zeds))*itemH + panelPad
	height := panelTop + panelH + padY

	var b strings.Builder
	frame(&b, width, height, fmt.Sprintf("how each editor picks a rule: tour.go line %d", i+1))
	first := titleH + padY + lineHeight - 5
	spans, _ := codeRow(palette, t.lines[i])
	spans = append(spans, span{text: "   "})
	spans = append(spans, wrap(markup("*max* shadows the built-in `max`"), 60)[0]...)
	textLine(&b, padX, first, spans)
	textLine(&b, padX, first+lineHeight, []span{{text: "gopls sends", color: prose}})
	writeChips(&b, padX+12*charWidth, first+lineHeight, tok, plain)

	xs := [2]float64{padX, padX + leftW + 20}
	ws := [2]float64{leftW, rightW}
	for p := range 2 {
		fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="%d" rx="8" fill="%s" stroke="%s"/>`+"\n",
			xs[p], panelTop, ws[p], panelH, card, border)
		textLine(&b, xs[p]+panelPad, panelTop+panelPad+lineHeight-5, []span{{text: titles[p][0], color: bright, bold: true}})
		textLine(&b, xs[p]+panelPad, panelTop+panelPad+2*lineHeight-5, []span{{text: titles[p][1], color: prose}})
	}

	win := func(x, w float64, top int) {
		fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="%d" rx="5" fill="#FFFFFF" fill-opacity=".07" `+
			`stroke="#FFFFFF" stroke-opacity=".45"/>`+"\n", x+8, top, w-16, itemH-2)
	}
	x := xs[0] + panelPad
	for n, c := range cands {
		top := itemsTop + n*itemH
		color := base["text"]
		if c.rule == vs {
			win(xs[0], ws[0], top)
			color = bright
		}
		count := fmt.Sprintf("%d modifier", c.mods)
		if c.mods != 1 {
			count += "s"
		}
		textLine(&b, x, top+itemH-8, []span{{text: c.rule.selector + ":go", color: color, bold: c.rule == vs}})
		textLine(&b, x+float64(selCols+2)*charWidth, top+itemH-8, []span{{text: count, color: prose}})
		swatch(&b, x+float64(selCols+2+len("3 modifiers")+1)*charWidth, top+itemH-8, palette[c.rule.role])
	}

	x = xs[1] + panelPad
	for n, j := range zeds {
		top := itemsTop + n*itemH
		num := fmt.Sprintf("#%d ", j+1)
		rule := ruleText(zedRules[j])
		color := "#6B6F74"
		if j == z {
			win(xs[1], ws[1], top)
			color = bright
		}
		textLine(&b, x, top+itemH-8, []span{{text: num, color: prose}, {text: rule, color: color, bold: j == z}})
		if j < z {
			fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%d" y2="%d" stroke="#6B6F74"/>`+"\n",
				x+float64(len(num))*charWidth, x+float64(len(num)+len(rule))*charWidth, top+itemH-12, top+itemH-12)
		}
		swatch(&b, x+float64(rightCols-2)*charWidth, top+itemH-8, palette[zedRules[j].role])
	}
	b.WriteString("</svg>\n")
	return b.String(), nil
}
