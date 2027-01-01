package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type nvimToken struct {
	Line      int
	Text      string
	Type      string
	Modifiers string
	Color     string
}

// need skips the test on a machine without the program, but not in ci, where a skip would hide a broken setup
func need(t *testing.T, program string) {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
}

func drawnTokens(t *testing.T, files []string) map[string][]nvimToken {
	t.Helper()
	out := filepath.Join(t.TempDir(), "tokens.json")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "nvim", "--headless", "--clean", "-S", "nvim/gopls-tint.lua",
		"-S", "gen/testdata/nvim_tokens.lua")
	cmd.Env = append(os.Environ(), "TOKENS_OUT="+out, "TOKENS_FILES="+strings.Join(files, "\n"))
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("nvim: %v\n%s", err, log)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	var tokens map[string][]nvimToken
	err = json.Unmarshal(data, &tokens)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

func TestNvimDrawsVSCodeColors(t *testing.T) {
	need(t, "nvim")
	need(t, "gopls-tint")
	err := os.Chdir("..")
	if err != nil {
		t.Fatal(err)
	}

	palette, _, err := readPalette("palette.json")
	if err != nil {
		t.Fatal(err)
	}
	var colors []string
	for _, c := range palette {
		colors = append(colors, c)
	}

	files, err := filepath.Glob("samples/*/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}

	drawn := drawnTokens(t, files)
	for _, file := range files {
		sample, err := readTour(file + ".golden")
		if err != nil {
			t.Fatal(err)
		}

		var want []nvimToken
		for i, line := range sample.lines {
			for _, tok := range line {
				if tok.tokenType != "" {
					slices.Sort(tok.modifiers)
					want = append(want, nvimToken{Line: i + 1, Text: tok.text, Type: tok.tokenType,
						Modifiers: strings.Join(tok.modifiers, " ")})
				}
			}
		}

		got := drawn[file]
		if len(got) != len(want) {
			t.Errorf("%s: nvim has %d tokens, the golden %d", file, len(got), len(want))
			continue
		}
		for i, w := range want {
			g := got[i]
			color := g.Color
			g.Color = ""
			if g != w {
				t.Errorf("%s: nvim has token %+v, the golden %+v", file, g, w)
				continue
			}

			rule, err := vscodeMatch(w.Type, strings.Fields(w.Modifiers))
			switch {
			case err != nil && slices.Contains(colors, color):
				t.Errorf("%s:%d: %s %s has no rule but is drawn %s", file, w.Line, w.Type, w.Text, color)
			case err == nil && color != palette[rule.role]:
				t.Errorf("%s:%d: %s [%s] %s is drawn %s, vs code has %s %s", file, w.Line, w.Type, w.Modifiers, w.Text,
					color, rule.role, palette[rule.role])
			}
		}
		t.Logf("%s: %d tokens", file, len(got))
	}
}
