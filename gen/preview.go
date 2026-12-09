package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	fontFamily = `'JetBrains Mono', Menlo, Consolas, 'DejaVu Sans Mono', monospace`
	fontSize   = 13
	lineHeight = 20
	charWidth  = 7.8
	padX       = 18
	padY       = 14
	titleH     = 30
)

// darcula's own colors, which the previews need for what palette.json doesn't set
var base = map[string]string{
	"background": "#2B2B2B",
	"title":      "#3C3F41",
	"text":       "#A9B7C6",
	"keyword":    "#CC7832",
	"number":     "#6897BB",
	"comment":    "#808080",
}

var tokenMark = regexp.MustCompile(`/\*⇒(\d+),(\w+),\[([^\]]*)\]\*/`)

type span struct {
	text  string
	color string
	bold  bool
}

func writePreviews(palette map[string]string, roles []string) error {
	var (
		goldens []string
		err     error
	)
	goldens, err = filepath.Glob("samples/*/*.go.golden")
	if err != nil {
		return err
	}

	for _, golden := range goldens {
		var data []byte
		data, err = os.ReadFile(golden)
		if err != nil {
			return err
		}

		if filepath.Base(filepath.Dir(golden)) == "tour" {
			continue
		}

		name := strings.TrimSuffix(filepath.Base(golden), ".golden")
		svg := codePreview(palette, name, string(data))
		err = os.WriteFile(filepath.Join("preview", strings.TrimSuffix(name, ".go")+".svg"), []byte(svg), 0o644)
		if err != nil {
			return err
		}
	}

	err = os.WriteFile(filepath.Join("preview", "palette.svg"), []byte(palettePreview(palette, roles)), 0o644)
	if err != nil {
		return err
	}

	return writeTour(palette, roles)
}

func codePreview(palette map[string]string, name, golden string) string {
	lines := strings.Split(strings.TrimRight(golden, "\n"), "\n")
	rows := make([][]span, len(lines))
	cols := 0
	for i, line := range lines {
		rows[i] = tokenSpans(palette, strings.ReplaceAll(line, "\t", "    "))
		width := 0
		for _, s := range rows[i] {
			width += len([]rune(s.text))
		}
		cols = max(cols, width)
	}

	width := padX*2 + int(float64(cols)*charWidth)
	height := titleH + padY*2 + len(rows)*lineHeight
	var b strings.Builder
	frame(&b, width, height, name)
	for i, row := range rows {
		fmt.Fprintf(&b, `<text y="%d">`, titleH+padY+(i+1)*lineHeight-5)
		writeWords(&b, padX, row)
		b.WriteString("</text>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// writeWords places every word at its own column, so no renderer can collapse indentation or alignment
func writeWords(b *strings.Builder, x float64, row []span) {
	col := 0
	for _, s := range row {
		runes := []rune(s.text)
		for i := 0; i < len(runes); {
			if runes[i] == ' ' {
				i++
				continue
			}
			j := i
			for j < len(runes) && runes[j] != ' ' {
				j++
			}
			weight := ""
			if s.bold {
				weight = ` font-weight="bold"`
			}
			fmt.Fprintf(b, `<tspan x="%.1f" textLength="%.1f" lengthAdjust="spacingAndGlyphs" fill="%s"%s>%s</tspan>`,
				x+float64(col+i)*charWidth, float64(j-i)*charWidth, s.color, weight, html.EscapeString(string(runes[i:j])))
			i = j
		}
		col += len(runes)
	}
}

type token struct {
	text      string
	tokenType string
	modifiers []string
}

// lineTokens splits one line of `gopls semtok` output into tokens; the source text between them has no type
func lineTokens(line string) []token {
	var tokens []token
	for line != "" {
		loc := tokenMark.FindStringSubmatchIndex(line)
		if loc == nil {
			tokens = append(tokens, token{text: line})
			break
		}
		if loc[0] > 0 {
			tokens = append(tokens, token{text: line[:loc[0]]})
		}

		n, _ := strconv.Atoi(line[loc[2]:loc[3]])
		rest := []rune(line[loc[1]:])
		n = min(n, len(rest))
		tokens = append(tokens, token{string(rest[:n]), line[loc[4]:loc[5]], strings.Fields(line[loc[6]:loc[7]])})
		line = string(rest[n:])
	}
	return tokens
}

// tokenSpans splits one line of `gopls semtok` output into colored runs of source text
func tokenSpans(palette map[string]string, line string) []span {
	var spans []span
	for _, t := range lineTokens(line) {
		color := base["text"]
		if t.tokenType != "" {
			color = tokenColor(palette, t.tokenType, t.modifiers)
		}
		spans = append(spans, span{text: t.text, color: color})
	}
	return spans
}

// zedMatch picks a rule the way zed does: the first one whose token type matches and whose modifiers the token has
func zedMatch(tokenType string, modifiers []string) (int, bool) {
	for i, r := range zedRules {
		if r.tokenType == tokenType && hasAll(modifiers, r.modifiers) {
			return i, true
		}
	}
	return 0, false
}

func hasAll(modifiers, want []string) bool {
	return !slices.ContainsFunc(want, func(m string) bool { return !slices.Contains(modifiers, m) })
}

func tokenColor(palette map[string]string, tokenType string, modifiers []string) string {
	if color, ok := base[tokenType]; ok {
		return color
	}
	if i, ok := zedMatch(tokenType, modifiers); ok {
		return palette[zedRules[i].role]
	}
	return base["text"]
}

func palettePreview(palette map[string]string, roles []string) string {
	const columns, columnWidth = 2, 300
	perColumn := (len(roles) + columns - 1) / columns
	width := padX*2 + columns*columnWidth
	height := padY*2 + perColumn*lineHeight
	var b strings.Builder
	svgOpen(&b, width, height)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="8" fill="%s"/>`+"\n", width, height, base["background"])
	for i, role := range roles {
		x := padX + (i/perColumn)*columnWidth
		y := padY + (i%perColumn+1)*lineHeight - 5
		fmt.Fprintf(&b, `<text x="%d" y="%d"><tspan fill="%s">%s</tspan><tspan x="%d" fill="%s">%s</tspan></text>`+"\n",
			x, y, palette[role], role, x+200, base["comment"], palette[role])
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// frame draws the window every preview sits in: background, title bar and title
func frame(b *strings.Builder, width, height int, title string) {
	svgOpen(b, width, height)
	fmt.Fprintf(b, `<rect width="%d" height="%d" rx="8" fill="%s"/>`+"\n", width, height, base["background"])
	fmt.Fprintf(b, `<path d="M8 0H%d a8 8 0 0 1 8 8V%dH0V8a8 8 0 0 1 8-8z" fill="%s"/>`+"\n",
		width-8, titleH, base["title"])
	fmt.Fprintf(b, `<text x="%d" y="20" fill="%s">%s</text>`+"\n", padX, base["comment"], html.EscapeString(title))
}

func svgOpen(b *strings.Builder, width, height int) {
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" `+
		`font-family="%s" font-size="%d" style="font-variant-ligatures: none" xml:space="preserve">`+"\n",
		width, height, width, height,
		html.EscapeString(fontFamily), fontSize)
}
