//go:build unix

package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	goplstint "github.com/valichek/gopls-tint"
)

// darcula's own colors for what palette.json doesn't set, the same as in gen/preview.go
var base = map[string]string{
	"text":    "#A9B7C6",
	"keyword": "#CC7832",
	"number":  "#6897BB",
	"comment": "#808080",
}

const reset = "\x1b[0m"

// token is a colored run on one line; start and length count utf-16 units, as lsp does
type token struct {
	line, start, length int
	tokenType           string
	modifiers           []string
}

type painter struct {
	rules []goplstint.Rule
}

func (p painter) color(t token) string {
	if color, ok := base[t.tokenType]; ok {
		return color
	}
	for _, r := range p.rules {
		missing := func(m string) bool { return !slices.Contains(t.modifiers, m) }
		if r.TokenType == t.tokenType && !slices.ContainsFunc(r.Modifiers, missing) {
			return r.Color
		}
	}
	return base["text"]
}

// paint returns the lines of src with ansi colors; tabs stay as they are
func (p painter) paint(src string, tokens []token) []string {
	lines := splitLines(src)
	out := make([]string, len(lines))
	next := 0
	for i, line := range lines {
		var b strings.Builder
		pos, unit := 0, 0
		for ; next < len(tokens) && tokens[next].line == i; next++ {
			t := tokens[next]
			if t.start < unit {
				continue
			}
			from := pos + byteOffset(line[pos:], t.start-unit)
			to := from + byteOffset(line[from:], t.length)
			writeColored(&b, base["text"], line[pos:from])
			writeColored(&b, p.color(t), line[from:to])
			pos, unit = to, t.start+t.length
		}
		writeColored(&b, base["text"], line[pos:])
		out[i] = b.String()
	}
	return out
}

func splitLines(src string) []string {
	lines := strings.Split(src, "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// byteOffset turns a distance in utf-16 units into one in bytes
func byteOffset(s string, units int) int {
	for i, r := range s {
		if units <= 0 {
			return i
		}
		units--
		if r > 0xFFFF {
			units--
		}
	}
	return len(s)
}

func writeColored(b *strings.Builder, color, text string) {
	text = printable(text)
	if text == "" {
		return
	}
	rgb, _ := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 32)
	fmt.Fprintf(b, "\x1b[38;2;%d;%d;%dm%s%s", rgb>>16, rgb>>8&0xff, rgb&0xff, text, reset)
}

// printable drops control characters, so a file can't send escape codes of its own to the terminal
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, s)
}
