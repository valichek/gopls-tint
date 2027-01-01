# gopls-tint in yazi

Shows Go files in [yazi](https://yazi-rs.github.io)'s preview in the colors of `palette.json`. A file opens in yazi's own
colors and changes to these when gopls has answered.

`gopls-tint-preview` keeps gopls running in a helper between files. The first file of a repository takes as long as
gopls needs to load it, a few seconds; the others take a fraction of a second. The helper keeps the last three
repositories open, 0.5 to 1.5 GB each for large ones, and closes one after 10 minutes without use. It never downloads
modules. A change in a module outside the repository, such as a `replace` target, shows after the repository was closed.

## Install

1. Build `gopls-tint` with `./gopls/install.sh`, then run `./yazi/install.sh`. It builds `gopls-tint-preview` next to it and
   links the plugin into `~/.config/yazi/plugins`.

2. Add to `~/.config/yazi/yazi.toml`:

   ```toml
   [plugin]
   prepend_previewers = [
   	{ url = "*.go", run = "gopls-tint" },
   ]
   ```

3. Optional, Darcula colors for the other languages, in `~/.config/yazi/theme.toml`:

   ```toml
   [mgr]
   syntect_theme = "<this repo>/yazi/darcula.tmTheme"
   ```

4. Optional, line numbers. Install [bat](https://github.com/sharkdp/bat) and run `./yazi/install.sh` again, which also gives
   bat the Darcula colors. Then use these previewers in `yazi.toml` instead of the one above:

   ```toml
   [plugin]
   prepend_previewers = [
   	{ url = "*.go", run = "gopls-tint --numbers" },
   	{ mime = "text/*", run = "numbered-code" },
   	{ mime = "application/{json,mbox,javascript,wine-extension-ini}", run = "numbered-code" },
   ]
   ```

   Without bat, or when it fails, code shows without numbers. After a bat update that breaks its theme cache, run
   `bat cache --build`. JSON on a single line keeps yazi's own preview, which lays it out.

After a change in `palette.json`, run `go run ./gen` and `./yazi/install.sh`.

## When something is wrong

Without colors yazi shows its own. The reason is in `gopls-tint/preview.log` in the user cache directory
(`~/Library/Caches` on macOS, `~/.cache` on Linux). `gopls-tint-preview stop` ends the helper; the next preview starts it.

## Remove

Run `gopls-tint-preview stop`, delete `gopls-tint-preview`, `gopls-tint.yazi` and `numbered-code.yazi` in
`~/.config/yazi/plugins` and `darcula.tmTheme` in bat's `themes` directory, and take the lines
above out of yazi's config.
