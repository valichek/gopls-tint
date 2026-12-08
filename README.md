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

## What the patch changes

| Change | Why |
|---|---|
| An `exported` modifier on exported functions, methods, types, fields, constants and variables | Themes match token types and modifiers, not names, so they can't see capitalization |
| A `receiver` modifier on method receivers | Receivers and parameters get different colors |
| A `scoped` modifier on variables declared in a nested block (`if`, `for`, `switch`, `{}`) | Short-lived variables get their own color |
| `static` on package-level constants, as gopls already does for package-level variables | Package constants and local constants get different colors |
| `shadowing` on every use of a shadowing variable, not only on its declaration | The color follows the variable |
| No token for the blank identifier `_` | It keeps the editor's text color |
| An import path is one `string` token; an alias stays a `namespace` | `"fmt"` is colored as the string it is |
| Every modifier is sent, even ones the editor didn't list | Zed lists only the standard modifiers, so it would get none of the above |

The patch is `gopls/0001-semantic-token-modifiers.patch`.

## Upstream

The goal is to need no patch:

- `exported`: discussed in [golang/go#51154](https://github.com/golang/go/issues/51154).
- `receiver`, `scoped` and `static` on constants: not proposed yet.
- `shadowing` on uses: a possible follow-up to [golang/go#75368](https://github.com/golang/go/issues/75368).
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
