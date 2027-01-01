// Package goplstint holds the generated color rules for programs in this repo that draw colors themselves.
package goplstint

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed zed/settings.jsonc
var zedSettings string

// Rule colors a token whose type matches and that has all the modifiers; the first match wins, as in zed
type Rule struct {
	TokenType string   `json:"token_type"`
	Modifiers []string `json:"token_modifiers"`
	Color     string   `json:"foreground_color"`
}

// Rules reads the rules from the zed settings, which go run ./gen writes from palette.json
func Rules() ([]Rule, error) {
	var lines []string
	for _, line := range strings.Split(zedSettings, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}

	var settings struct {
		LSP struct {
			Rules []Rule `json:"semantic_token_rules"`
		} `json:"global_lsp_settings"`
	}
	err := json.Unmarshal([]byte(strings.Join(lines, "\n")), &settings)
	if err != nil {
		return nil, fmt.Errorf("zed/settings.jsonc: %w", err)
	}
	if len(settings.LSP.Rules) == 0 {
		return nil, fmt.Errorf("zed/settings.jsonc: no semantic token rules")
	}
	return settings.LSP.Rules, nil
}
