# gopls-tint

A Go color palette for VS Code and Zed, built on gopls semantic tokens. It colors names by what they are:
exported and unexported functions, methods, types, fields, constants and variables, receivers, parameters,
variables declared in `if`, `for` and `switch`, shadowing variables, package names and strings.

gopls doesn't report everything the palette needs yet, so this repo includes a small gopls patch and a script that
builds the patched gopls as a separate `gopls-tint` binary, next to your regular gopls.

Status: preview. The patch applies to gopls v0.24.0 (see `gopls/VERSION`).

![invoice.go in gopls-tint colors](preview/invoice.svg)

![shadow.go in gopls-tint colors](preview/shadow.svg)

The previews are drawn by `go run ./gen` from the `gopls-tint semtok` output for the files in `samples/`, on Darcula's
background, so they show exactly the colors the generated rules assign.

## Install

You need Go and git.

1. Build the patched gopls:

   ```sh
   ./gopls/install.sh
   ```

   The script clones x/tools at the tag in `gopls/VERSION` into `~/.cache/gopls-tint`, applies the patch and writes
   `$(go env GOPATH)/bin/gopls-tint`. It prints the path to use in the next steps.

2. VS Code: install the Darcula Theme extension (`rafaelrenanpacheco.darcula-theme`) and select
   "Darcula (IntelliJ)". Merge `vscode/settings.jsonc` into your user settings and replace `<GOPATH>` with the
   path from step 1. The colors are scoped to that theme; to use them with another dark theme, rename the
   `[Darcula (IntelliJ)]` keys.

3. Zed: install the "Jetbrains Darcula theme by bronya0" extension, or use any dark theme. Merge
   `zed/settings.jsonc` into `~/.config/zed/settings.json` and replace `<GOPATH>`. Zed's semantic token rules
   have no language filter, so they also apply to other languages whose language servers send semantic tokens.

To go back to the regular gopls, remove `go.alternateTools` (VS Code) or `lsp.gopls.binary` (Zed).

## How colors are chosen

gopls sends every name as a token type with a set of modifiers. The editor colors it with a rule that matches the
type and some of those modifiers:

- VS Code takes the matching rule that names the most modifiers. Two equally specific matches would be ambiguous, so
  the settings spell out combined rules such as `variable.readonly.static.shadowing`.
- Zed takes the first matching rule in its list, so the more specific rules come first. Its rules apply to every
  language, not only Go.

`samples/tour/tour.go` has a name for every color, with a note on each line that has something to show.
[`samples/tour/tour.go.golden`](samples/tour/tour.go.golden) is what gopls-tint sends for it: every token with its
type and modifiers.

![tour.go in gopls-tint colors](preview/tour.svg)

For each color: the example name, what gopls sends for it, and the rule that wins in each editor. `go run ./gen` draws
this table and fails if VS Code and Zed would pick different colors for any row.

![From gopls tokens to editor rules](preview/fields.svg)

The settings that make it work:

| Setting | What it does |
|---|---|
| VS Code `go.alternateTools.gopls` | The gopls binary the Go extension starts: `gopls-tint` |
| VS Code `gopls."ui.semanticTokens"` | Asks gopls for semantic tokens |
| VS Code `editor.semanticTokenColorCustomizations` | Per theme: `rules` maps selectors such as `variable.scoped:go` to colors, `enabled` turns them on |
| VS Code `editor.tokenColorCustomizations` | Per theme: `textMateRules` color what has no semantic tokens, such as hovers and code before gopls starts |
| Zed `lsp.gopls.binary.path` | The gopls binary Zed starts |
| Zed `languages.Go.semantic_tokens` | `"combined"`: gopls's colors on top of Zed's tree-sitter highlighting |
| Zed `global_lsp_settings.semantic_token_rules` | The rules in order: `token_type`, `token_modifiers` (all must be on the token) and `foreground_color` |

## What the patch changes

| Change | Why |
|---|---|
| An `exported` modifier on exported functions, methods, types, fields, constants and variables | Themes match token types and modifiers, not names, so they can't see capitalization |
| A `receiver` modifier on method receivers | Receivers and parameters get different colors |
| A `scoped` modifier on variables declared in a nested block (`if`, `for`, `switch`, `{}`) | Short-lived variables get their own color |
| `static` on package-level constants, as gopls already does for package-level variables | Package constants and local constants get different colors |
| `shadowing` on every use of a shadowing name, not only on its declaration, which also carries `definition` | The color follows the variable |
| No token for the blank identifier `_` | It keeps the editor's text color |
| An import path is one `string` token; an alias stays a `namespace` | `"fmt"` is colored as the string it is |
| Every modifier is sent, even ones the editor didn't list | Zed lists only the standard modifiers, so it would get none of the above |

The patch is `gopls/0001-semantic-token-modifiers.patch`.

## Upstream

The goal is to need no patch:

- `exported`: discussed in [golang/go#51154](https://github.com/golang/go/issues/51154).
- `receiver`, `scoped` and `static` on constants: proposed in [golang/go#83866](https://github.com/golang/go/issues/83866).
- `shadowing` on uses: agreed in [golang/go#83866](https://github.com/golang/go/issues/83866), as a property of the
  shadowing name, so every use is marked and the declaration is the one that also has `definition`.
- The import path as a string: kept in this patch only, because gopls marks the package name inside the path on
  purpose.
- Sending modifiers the editor didn't list: gopls sends only what the editor lists
  ([golang/go#80309](https://github.com/golang/go/issues/80309)), so this belongs in Zed, which would need to
  list gopls's modifiers the way vscode-go does.

## Changing colors

Edit `palette.json`, then run `go run ./gen` to regenerate both settings files and the previews. CI fails when they
are out of date.

![The palette: each role in its color](preview/palette.svg)

## Layout

- `palette.json`: role to color, the one place colors are set
- `gen/`: writes `vscode/settings.jsonc`, `zed/settings.jsonc` and `preview/` from `palette.json`
- `gopls/`: the patch, the gopls tag it applies to, and `install.sh`
- `samples/`: Go files with golden `gopls-tint semtok` output; `samples/check.sh` compares them, and
  `samples/check.sh -update` rewrites the goldens
- `.github/workflows/`: `check` (settings, build, samples), `release` (binaries for a `v*` tag) and `gopls-watch`
  (weekly; opens an issue when a new gopls release is out, saying whether the patch still applies)

## Credits

Color scheme inspired by JetBrains' Colorful Darcula. gopls-tint is not affiliated with or endorsed by JetBrains.
JetBrains and GoLand are trademarks of JetBrains s.r.o. The base colors come from Darcula in intellij-community
(Apache License 2.0); the gopls patch is under the Go project's BSD-3-Clause license.

## License

MIT, see [LICENSE](LICENSE). The gopls patch is under BSD-3-Clause, see [NOTICE](NOTICE) and
[gopls/LICENSE](gopls/LICENSE).
