# gopls-tint

A Go color palette for VS Code, Zed and Neovim, built on gopls semantic tokens. It colors names by what they are:
exported and unexported functions, methods, types, fields, constants and variables, receivers, parameters,
variables declared in `if`, `for` and `switch`, shadowing variables, package names and strings.

gopls doesn't report everything the palette needs yet, so this repo includes a small gopls patch and a script that
builds the patched gopls as a separate `gopls-tint` binary, next to your regular gopls.

Status: preview. The patch applies to gopls v0.25.0 (see `gopls/VERSION`).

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

4. Neovim 0.11 or later: link the generated file into your config, from this repo's root:

   ```sh
   mkdir -p ~/.config/nvim/plugin
   ln -s "$PWD/nvim/gopls-tint.lua" ~/.config/nvim/plugin/gopls-tint.lua
   ```

   It finds `gopls-tint` on `PATH` or in `GOPATH/bin`. It sets gopls up but does not start it: LazyVim with its Go extra
   already does, a config without an LSP setup needs `vim.lsp.enable('gopls')` in `init.lua`. The colors stay when you
   change the colorscheme; they were picked for Darcula's dark background.

To go back to the regular gopls, remove `go.alternateTools` (VS Code), `lsp.gopls.binary` (Zed) or the link (Neovim).

## How colors are chosen

gopls sends each name as a token type plus a set of modifiers, and no colors. The editor picks a color with a rule that
matches the type and some of those modifiers. Every drawing in this section is gopls-tint's real output on one example
file, [`samples/tour/tour.go`](samples/tour/tour.go), and `go run ./gen` fails if VS Code and Zed would pick different
colors for any name in it.

![How a name gets its color: source, gopls's token, the editor rule, the palette color](preview/flow.svg)

### The example file

It has a name for every color in the palette. The notes say why each name gets its color; the bands mark the `for`
block, whose names are `blockLocal`, and where the inner `w` hides the loop's `w`.

![tour.go in gopls-tint colors, with a note on each line](preview/tour.svg)

### What gopls sends for it

Every token, line by line: the text, its token type, then its modifiers. Keywords and operators are dimmed: gopls sends
them too, but the palette leaves them to the theme. The raw output is
[`samples/tour/tour.go.golden`](samples/tour/tour.go.golden), which CI compares with a fresh run of the patched gopls.

![Every token gopls-tint sends for tour.go](preview/sends.svg)

### Every color in the palette

One name per color: its line in the example, what gopls sends for it, and the rule that wins in each editor. Bright
modifiers are the ones the winning rule uses; the others are sent too but don't change the color.

![Every palette color with its example, gopls's token and the winning rules](preview/fields.svg)

### How each editor picks a rule

- **VS Code:** a rule matches when its type is the token's and all its modifiers are on the token. The match with the
  most modifiers wins. Two equally specific matches would be unpredictable, so the settings spell out combined rules
  such as `variable.readonly.static.shadowing`.
- **Zed:** rules are tried from the top, and the first one whose type matches and whose modifiers are all on the token
  wins, so the more specific rules come first. Zed's rules apply to every language, not only Go.
- **Neovim:** it has no rules of its own. It puts a highlight group on a token for its type and for each modifier, and
  those of the modifiers have equal priority, so groups can't decide between `shadowing` and `static`. The Lua file
  goes through Zed's list in the same order and puts the winner's group, such as `GoplsTintShadowingVariable`, above
  the others. `:Inspect` shows all groups under the cursor.

The same token in each editor: `const max = 3` in the example file shadows the built-in `max`.

![Which rules match const max in VS Code and in Zed and Neovim, and which one wins](preview/rules.svg)

### Every field in the editor configs

`vscode/settings.jsonc`:

| Field | What it does |
|---|---|
| `go.alternateTools.gopls` | Which gopls binary the Go extension starts: `gopls-tint` instead of the regular gopls |
| `gopls."ui.semanticTokens"` | Asks gopls to send semantic tokens |
| `editor.semanticTokenColorCustomizations` | Colors for semantic tokens, set per theme: `"[Darcula (IntelliJ)]"` |
| &nbsp;&nbsp;`enabled` | Turns semantic coloring on for that theme |
| &nbsp;&nbsp;`rules` | `type.modifier.modifier:go` → color; `:go` limits a rule to Go files |
| `editor.tokenColorCustomizations` | Colors for the grammar-based (TextMate) highlighting, also per theme |
| &nbsp;&nbsp;`textMateRules` | Used where there are no semantic tokens: hovers, and before gopls has started. `string.quoted.double.go` and `string.quoted.raw.go` get `string`, `variable.parameter.go` gets `parameter`, `variable.other.property.go` gets `field`, `entity.name.function.go` gets `exportedFunction` |

`zed/settings.jsonc`:

| Field | What it does |
|---|---|
| `lsp.gopls.binary.path` | Which gopls binary Zed starts: `gopls-tint` |
| `languages.Go.semantic_tokens` | `"combined"`: gopls's colors on top of Zed's tree-sitter highlighting |
| `global_lsp_settings.semantic_token_rules` | An ordered list; the first matching rule wins. It applies to every language, not only Go |
| &nbsp;&nbsp;`token_type` | The token type the rule matches: `variable`, `type`, `function`… |
| &nbsp;&nbsp;`token_modifiers` | Modifiers that must all be on the token; leave it out to match any |
| &nbsp;&nbsp;`foreground_color` | The color to use |

`nvim/gopls-tint.lua`:

| Part | What it does |
|---|---|
| `binary` | Which gopls binary Neovim starts: `gopls-tint` |
| `colors` | One highlight group per role: `GoplsTint` and the role's name |
| `links` | Used where there are no semantic tokens: hovers, and before gopls has started. The tree-sitter groups for strings, parameters, fields and functions get the colors VS Code's `textMateRules` have. Needs the tree-sitter parser for Go |
| `rules` | An ordered list of token type, modifiers and group; the first matching rule wins. Only for gopls in Go files |
| `listed` | The modifiers Neovim tells gopls it knows: the standard ones and gopls's own |
| `vim.lsp.config('gopls', …)` | The binary, `semanticTokens` and the modifiers above, merged with your own gopls settings |

The three files are generated by `go run ./gen` from `palette.json`: change a color there, not in the configs.

## What the patch changes

| Change | Why |
|---|---|
| An `exported` modifier on exported functions, methods, types, fields, constants and variables | Themes match token types and modifiers, not names, so they can't see capitalization |
| A `receiver` modifier on method receivers | Receivers and parameters get different colors |
| A `blockLocal` modifier on variables declared in a nested block (`if`, `for`, `switch`, `case`, `{}`), not on a function's or closure's top-level variables | Block-local variables get their own color |
| `static` on package-level constants, as gopls already does for package-level variables | Package constants and local constants get different colors |
| `shadowing` on every use of a shadowing name, not only on its declaration, which also carries `definition` | The color follows the variable |
| No token for the blank identifier `_` | It keeps the editor's text color |
| An import path is one `string` token; an alias stays a `namespace` | `"fmt"` is colored as the string it is |
| Every modifier is sent, even ones the editor didn't list | Zed lists only the standard modifiers, so it would get none of the above |

The patch is `gopls/0001-semantic-token-modifiers.patch`.

## Upstream

The goal is to need no patch:

- `receiver`, `static` on constants and `shadowing` on uses: accepted in
  [golang/go#83866](https://github.com/golang/go/issues/83866) and merged in December 2026 as
  [CL 873002](https://go.dev/cl/873002), [CL 873141](https://go.dev/cl/873141) and
  [CL 873003](https://go.dev/cl/873003), after gopls v0.25.0 was out. The patch has the same code for them, so it gets
  smaller with the first gopls release that includes them.
- `blockLocal`: proposed in the same issue, first under the name `scoped`; not agreed yet.
- `exported`: discussed in [golang/go#51154](https://github.com/golang/go/issues/51154).
- The import path as a string: kept in this patch only, because gopls marks the package name inside the path on
  purpose.
- Sending modifiers the editor didn't list: gopls sends only what the editor lists
  ([golang/go#80309](https://github.com/golang/go/issues/80309)), so this belongs in Zed, which would need to
  list gopls's modifiers the way vscode-go does.

## Changing colors

Edit `palette.json`, then run `go run ./gen` to regenerate the three editor configs and the previews. CI fails when they
are out of date.

![The palette: each role in its color](preview/palette.svg)

## Layout

- `palette.json`: role to color, the one place colors are set
- `gen/`: writes `vscode/settings.jsonc`, `zed/settings.jsonc`, `nvim/gopls-tint.lua` and `preview/` from
  `palette.json`; its test opens the samples in Neovim and compares each token's color with VS Code's rules
- `gopls/`: the patch, the gopls tag it applies to, and `install.sh`
- `samples/`: Go files with golden `gopls-tint semtok` output; `samples/check.sh` compares them, and
  `samples/check.sh -update` rewrites the goldens
- `.github/workflows/`: `check` (settings, build, samples, Neovim), `release` (binaries for a `v*` tag) and
  `gopls-watch` (weekly; opens an issue when a new gopls release is out, saying whether the patch still applies)

## Credits

Color scheme inspired by JetBrains' Colorful Darcula. gopls-tint is not affiliated with or endorsed by JetBrains.
JetBrains and GoLand are trademarks of JetBrains s.r.o. The base colors come from Darcula in intellij-community
(Apache License 2.0); the gopls patch is under the Go project's BSD-3-Clause license.

## License

MIT, see [LICENSE](LICENSE). The gopls patch is under BSD-3-Clause, see [NOTICE](NOTICE) and
[gopls/LICENSE](gopls/LICENSE).
