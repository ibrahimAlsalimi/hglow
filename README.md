# hglow

Read HTML in the terminal, the way `glow` shows Markdown. Made for HTML mail in
[Kitty](https://sw.kovidgoyal.net/kitty/). The output is real text: you can
select it, search it and click its links.

## Install

You need Go 1.27 or newer.

```sh
cd hglow        # this directory
go install .
```

This puts `hglow` in `$(go env GOPATH)/bin`, usually `~/go/bin`. That directory
must be in your `PATH`.

Optional programs: `xdg-open` opens links, `wl-copy` or `xclip` copies them, and
`jq` is needed for `mg` below.

## Use

```sh
hglow mail.html             # print and exit
cat mail.html | hglow       # the same
hglow -p mail.html          # pager
```

| Flag | Meaning |
|---|---|
| `-p` | open the pager |
| `--width N` | wrap at N columns instead of the terminal width |
| `--images` | load remote images. **The sender can notice this** |
| `--theme dark\|light\|auto` | `auto` asks the terminal for its background color |
| `--no-color` | no colors, but keep bold and links. `NO_COLOR` does the same |

When the output is not a terminal, `hglow` prints plain text without escape
codes, 80 columns wide unless `--width` says otherwise.

### Keys in the pager

| Key | Action |
|---|---|
| `j` `k`, arrows | one line |
| `PgDn` `PgUp`, `Space` `b` | one page |
| `d` `u` | half a page |
| `g` `G` | start, end |
| `/`, then `n` `N` | search, next, previous |
| `Tab`, `Shift+Tab` | next, previous link. The status bar shows its full URL |
| `Enter` | open the link |
| `y` | copy its URL |
| `i` | load remote images; after that, hide or show images |
| `Esc` | clear the search and the selected link |
| `q` | quit |

Search ignores case, accents and Arabic vowel marks, and finds phrases that are
wrapped over two lines.

## Reading mail with Himalaya

Put this in `~/.bashrc` or `~/.zshrc`:

<!-- mg:begin (the tests run this block) -->
```sh
# mg ID [-m FOLDER]: read a mail with hglow and mark it as seen
mg() {
    local json
    json=$(himalaya message read --json --seen "$@") || {
        printf '%s\n' "$json" >&2
        return 1
    }
    printf '%s' "$json" | jq -r '
        if (.html // "") != "" then .html
        else "<div style=\"white-space:pre-wrap\">" + ((.text // "(empty message)") | @html) + "</div>"
        end' | hglow -p
}
```
<!-- mg:end -->

```sh
mg 42
mg 42 -m "Folders/Jobs"
```

If a mail has no HTML, `mg` shows its plain text. That also goes through
`hglow`, because the text may contain escape codes meant for your terminal.

## Safety

Mail is untrusted input.

- Scripts never run. Local files a mail refers to are never read.
- Control characters and escape sequences are removed from all text and URLs.
- **No network requests by default.** Remote images load only with `--images` or
  `i`, with at most 10 seconds, 10 MB and 25 megapixels per image and 100 images
  per mail. No cookies or referrer are sent, and private and local addresses are
  refused. With a proxy configured, name lookups happen at the proxy, so there
  only addresses written as numbers can be refused.
- Only `http`, `https` and `mailto` links can be opened. The URL is passed to
  `xdg-open` as an argument, never through a shell.
- If a link's text names another domain than its target, `⚠ goes to ...` appears
  next to it and the pager asks before opening it. Newsletters that count clicks
  trigger this too.

## What does not work

- **Arabic word order in Kitty.** `hglow` writes text in logical order. Kitty has
  no bidirectional text support: it draws each Arabic or Hebrew word correctly
  but puts the words of a line from left to right. Copied text is correct.
- **Attached images** (`cid:`) show only their description, because Himalaya's
  HTML does not contain them. SVG images and animations are not supported
  either; a GIF shows its first frame.
- **CSS** covers colors, bold, italic and so on, alignment, margins and hiding.
  Selectors are limited to tags, classes, ids, descendants and children. Media
  queries, dark-mode styles, floats, flexbox and grid are ignored, so columns
  made that way appear below each other.
- **White and light grey backgrounds** are left out on purpose, and gradients
  become their first color.
- **Table detection is a guess.** A layout table with short texts can end up in
  columns, and an unmarked data table with long texts is taken apart.
- **White text on white** is made readable, even if the sender hid it that way.
- **tmux** does not pass images through, so descriptions are shown there.
- Mail nested more than 512 elements deep is shown as simple text, and parts
  hidden by its styles may then be visible.

## Development

```sh
go vet ./...
go test ./...
go test . -update                                     # accept new golden files
go test . -fuzz FuzzClean -fuzzminimizetime 1x        # look for escaping bugs
```

The code is a pipeline in which each step knows only the result of the one
before:

| Package | Job |
|---|---|
| `sanitize` | clean text, check URLs, compare domains |
| `css` | declarations, selectors, colors, contrast |
| `doc` | HTML to a tree of blocks, without knowing the screen width |
| `layout` | blocks and a width to lines; tables |
| `render` | lines to escape codes; themes |
| `picture` | load images, Kitty graphics protocol |
| `terminal` | ask the terminal for its color and abilities |
| `pager` | the interactive viewer |

The mails in `testdata/` are made up.
