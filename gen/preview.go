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

		name := strings.TrimSuffix(filepath.Base(golden), ".golden")
		svg := codePreview(palette, name, string(data))
		err = os.WriteFile(filepath.Join("preview", strings.TrimSuffix(name, ".go")+".svg"), []byte(svg), 0o644)
		if err != nil {
			return err
		}
	}

	return os.WriteFile(filepath.Join("preview", "palette.svg"), []byte(palettePreview(palette, roles)), 0o644)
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
	svgOpen(&b, width, height)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="8" fill="%s"/>`+"\n", width, height, base["background"])
	fmt.Fprintf(&b, `<path d="M8 0H%d a8 8 0 0 1 8 8V%dH0V8a8 8 0 0 1 8-8z" fill="%s"/>`+"\n",
		width-8, titleH, base["title"])
	fmt.Fprintf(&b, `<text x="%d" y="20" fill="%s">%s</text>`+"\n", padX, base["comment"], html.EscapeString(name))
	for i, row := range rows {
		fmt.Fprintf(&b, `<text y="%d">`, titleH+padY+(i+1)*lineHeight-5)
		writeWords(&b, row)
		b.WriteString("</text>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// writeWords places every word at its own column, so no renderer can collapse indentation or alignment
func writeWords(b *strings.Builder, row []span) {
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
			fmt.Fprintf(b, `<tspan x="%.1f" textLength="%.1f" lengthAdjust="spacingAndGlyphs" fill="%s">%s</tspan>`,
				padX+float64(col+i)*charWidth, float64(j-i)*charWidth, s.color, html.EscapeString(string(runes[i:j])))
			i = j
		}
		col += len(runes)
	}
}

// tokenSpans splits one line of `gopls semtok` output into colored runs of source text
func tokenSpans(palette map[string]string, line string) []span {
	var spans []span
	for line != "" {
		loc := tokenMark.FindStringSubmatchIndex(line)
		if loc == nil {
			spans = append(spans, span{line, base["text"]})
			break
		}
		if loc[0] > 0 {
			spans = append(spans, span{line[:loc[0]], base["text"]})
		}

		n, _ := strconv.Atoi(line[loc[2]:loc[3]])
		rest := []rune(line[loc[1]:])
		n = min(n, len(rest))
		color := tokenColor(palette, line[loc[4]:loc[5]], strings.Fields(line[loc[6]:loc[7]]))
		spans = append(spans, span{string(rest[:n]), color})
		line = string(rest[n:])
	}
	return spans
}

// tokenColor picks a color the way zed does: the first rule whose modifiers the token has
func tokenColor(palette map[string]string, tokenType string, modifiers []string) string {
	if color, ok := base[tokenType]; ok {
		return color
	}
	for _, r := range zedRules {
		if r.tokenType != tokenType {
			continue
		}
		if !slices.ContainsFunc(r.modifiers, func(m string) bool { return !slices.Contains(modifiers, m) }) {
			return palette[r.role]
		}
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

func svgOpen(b *strings.Builder, width, height int) {
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" `+
		`font-family="%s" font-size="%d" xml:space="preserve">`+"\n", width, height, width, height,
		html.EscapeString(fontFamily), fontSize)
}
