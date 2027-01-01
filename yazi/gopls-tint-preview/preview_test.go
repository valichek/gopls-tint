//go:build unix

package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	goplstint "github.com/valichek/gopls-tint"
)

var (
	ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")
	mark = regexp.MustCompile(`/\*⇒(\d+),(\w+),\[([^\]]*)\]\*/`)
)

func newPainter(t *testing.T) painter {
	t.Helper()
	rules, err := goplstint.Rules()
	if err != nil {
		t.Fatal(err)
	}
	return painter{rules}
}

func colored(color, text string) string {
	var b strings.Builder
	writeColored(&b, color, text)
	return b.String()
}

func TestPaint(t *testing.T) {
	p := newPainter(t)
	tests := []struct {
		name     string
		testFunc func(t *testing.T)
	}{
		{"columns count utf-16 units", func(t *testing.T) {
			got := p.paint("é😀 x\n", []token{{line: 0, start: 4, length: 1, tokenType: "number"}})
			want := colored(base["text"], "é😀 ") + colored(base["number"], "x")
			if len(got) != 1 || got[0] != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}},
		{"the file's own escape codes are dropped", func(t *testing.T) {
			got := p.paint("// \x1b[31mred\x07\r\n", []token{{length: 11, tokenType: "comment"}})
			if want := "// [31mred"; ansi.ReplaceAllString(got[0], "") != want {
				t.Errorf("got %q, want %q", got[0], want)
			}
		}},
		{"a token past the end of its line is cut", func(t *testing.T) {
			got := p.paint("ab\ncd", []token{{start: 1, length: 9, tokenType: "keyword"}, {line: 1, length: 2}})
			if len(got) != 2 || got[0] != colored(base["text"], "a")+colored(base["keyword"], "b") {
				t.Errorf("got %q", got)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, tc.testFunc)
	}
}

func TestLineRanges(t *testing.T) {
	tests := []struct {
		name     string
		testFunc func(t *testing.T)
	}{
		{"one range for a small file", func(t *testing.T) { checkRanges(t, "a\nb\n", 100, [][2]int{{0, 2}}) }},
		{"no newline at the end", func(t *testing.T) { checkRanges(t, "a\nb", 100, [][2]int{{0, 2}}) }},
		{"split at line ends", func(t *testing.T) { checkRanges(t, "aa\nbb\ncc\n", 6, [][2]int{{0, 2}, {2, 3}}) }},
		{"a line over the limit stays whole", func(t *testing.T) {
			checkRanges(t, "a\nbbbbbbbb\nc\n", 4, [][2]int{{0, 1}, {1, 2}, {2, 3}})
		}},
		{"empty", func(t *testing.T) { checkRanges(t, "", 4, nil) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, tc.testFunc)
	}
}

func checkRanges(t *testing.T, src string, limit int, want [][2]int) {
	t.Helper()
	if got := lineRanges(src, limit); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// goldenLines paints a file from its `gopls-tint semtok` golden, without going through lsp
func goldenLines(p painter, golden string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(golden, "\n"), "\n") {
		var b strings.Builder
		for line != "" {
			loc := mark.FindStringSubmatchIndex(line)
			if loc == nil {
				writeColored(&b, base["text"], line)
				break
			}
			writeColored(&b, base["text"], line[:loc[0]])
			n, _ := strconv.Atoi(line[loc[2]:loc[3]])
			rest := line[loc[1]:]
			end := byteOffset(rest, n)
			writeColored(&b, p.color(token{
				tokenType: line[loc[4]:loc[5]], modifiers: strings.Fields(line[loc[6]:loc[7]]),
			}), rest[:end])
			line = rest[end:]
		}
		out = append(out, b.String())
	}
	return out
}

func startTestGopls(t *testing.T, root string) *gopls {
	t.Helper()
	if _, err := exec.LookPath("gopls-tint"); err != nil {
		t.Skip("gopls-tint is not in PATH, run gopls/install.sh")
	}
	g, err := startGopls(root, true, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.stop)
	return g
}

func TestSamplesMatchGoldens(t *testing.T) {
	samples, err := filepath.Abs("../../samples")
	if err != nil {
		t.Fatal(err)
	}
	g := startTestGopls(t, samples)
	p := newPainter(t)
	goldens, _ := filepath.Glob(filepath.Join(samples, "*", "*.go.golden"))
	if len(goldens) == 0 {
		t.Fatal("no goldens")
	}
	for _, golden := range goldens {
		path := strings.TrimSuffix(golden, ".golden")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		tokens, err := g.tokens(context.Background(), path, string(src))
		if err != nil {
			t.Fatal(err)
		}

		got := p.paint(string(src), tokens)
		if plain := ansi.ReplaceAllString(strings.Join(got, "\n"), ""); plain != strings.TrimRight(string(src), "\n") {
			t.Errorf("%s: the text changed", filepath.Base(path))
		}
		if !slices.Equal(got, goldenLines(p, string(want))) {
			t.Errorf("%s: colors differ from the golden", filepath.Base(path))
		}
	}
}

func TestRangesMatchWholeFile(t *testing.T) {
	samples, err := filepath.Abs("../../samples")
	if err != nil {
		t.Fatal(err)
	}
	g := startTestGopls(t, samples)
	path := filepath.Join(samples, "tour", "tour.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	whole, err := g.tokens(context.Background(), path, string(data))
	if err != nil {
		t.Fatal(err)
	}
	padding := strings.Repeat("// "+strings.Repeat("x", 97)+"\n", 2000)
	large, err := g.tokens(context.Background(), path, string(data)+padding)
	if err != nil {
		t.Fatal(err)
	}
	if len(large) != len(whole)+2000 {
		t.Fatalf("got %d tokens, want %d", len(large), len(whole)+2000)
	}
	for i := range whole {
		if large[i].line != whole[i].line || large[i].start != whole[i].start || large[i].tokenType != whole[i].tokenType {
			t.Fatalf("token %d: got %v, want %v", i, large[i], whole[i])
		}
	}
}

func TestRefreshSeesOtherFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	use := "package m\n\nvar V = Thing\n"
	write("go.mod", "module m\n\ngo 1.22\n")
	write("use.go", use)
	write("def.go", "package m\n\nconst Thing = 1\n")
	g := startTestGopls(t, dir)

	kind := func() []string {
		tokens, err := g.tokens(context.Background(), filepath.Join(dir, "use.go"), use)
		if err != nil {
			t.Fatal(err)
		}
		return tokens[len(tokens)-1].modifiers
	}
	if !slices.Contains(kind(), "readonly") {
		t.Fatalf("a constant isn't readonly: %v", kind())
	}

	write("def.go", "package m\n\nvar Thing = 1 + 1\n")
	g.scanned = time.Time{}
	changed, err := g.refresh()
	if err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	if slices.Contains(kind(), "readonly") {
		t.Error("still colored as a constant after def.go changed")
	}
}

func TestIdleReposClose(t *testing.T) {
	samples, err := filepath.Abs("../../samples")
	if err != nil {
		t.Fatal(err)
	}
	g := startTestGopls(t, samples)
	s := &server{repos: map[string]*repo{}}
	s.repo(samples).gopls.Store(g)

	if s.sweep(time.Now().Add(idleLimit/2)) || !g.alive() {
		t.Fatal("closed too early")
	}
	if !s.sweep(time.Now().Add(idleLimit + time.Second)) {
		t.Error("the helper stays although nothing is open")
	}
	select {
	case <-g.done:
	case <-time.After(5 * time.Second):
		t.Error("gopls-tint still runs")
	}
}

func TestOnlyTheLastReposStayOpen(t *testing.T) {
	s := &server{repos: map[string]*repo{}}
	first := s.repo("/a")
	for _, root := range []string{"/b", "/c", "/d"} {
		s.repo(root)
	}
	if _, ok := s.repos["/a"]; ok || len(s.repos) != maxRepos || !first.closed.Load() {
		t.Errorf("open repos: %d, the oldest closed: %v", len(s.repos), first.closed.Load())
	}
}
