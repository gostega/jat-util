# The docs site

The pages are Markdown in `pages/`. Their pictures are recorded from the jat in this repository each time the site is built, so they can't fall behind it.

```sh
make docs                          # from the repo root: builds docs-site/_site
cd docs-site && go test ./...      # builds it too, and checks the links
```

This is a separate Go module, so what it needs never becomes a dependency of jat.

## Record a screen

A `scene` block runs a command in a terminal, presses keys and draws what is showing, with a numbered circle for each `@` line:

````
```scene asks-first
home: tpl
run: jat template edit my-mac my-linux
size: 120x28
keys: shift+right
@ keep everything it has | `a` adds only the missing lines.
```
````

| Line | What it is |
|---|---|
| the name after `scene` | shown above the figure, and its address on the page; use it once per page |
| `home` | which folder in `homes/` to start from (`new` if left out) |
| `dir` | a folder inside that home to run in |
| `run` | the command |
| `size` | columns x rows |
| `keys` | keys to press in turn: `up down left right shift+left shift+right enter esc tab space`, or plain text |
| `@ words \| note` | a circle beside those words, and its note |

**A circle's words must be on the screen exactly once.** If a change to jat moves them, the circle follows. If it removes them, or they now appear twice, the build stops, prints the screen and names the page. Fix the page, not just the words: the note may no longer be true either.

An `output` block takes `home`, `dir` and `run`, and shows what the command prints.

## The made-up machine

Everything runs as Sam, whose files are in `homes/`. All of it is invented, and must stay that way: this site is public.

- `homes/<name>/setup.sh` runs before the command, if there is one. `repo` uses it to make a git repo.
- `homes/<name>/without` names tools that machine doesn't have, such as `bw`.
- `homes/<name>/bundle.json` asks for a bundle made from another home.
- `stand-ins/` holds pretend versions for tools a page needs but shouldn't really run, such as Bitwarden's `bw`.
- PATH holds only jat, those and a few basics (`record.go` lists them), so a page never shows what is installed on the machine that built it.

The build fails if a page shows this machine's name, user or home folder.

## Going live

`.github/workflows/pages.yml` publishes the site when a release is tagged, so it matches the version people download. Run it by hand from the Actions tab to publish `main` sooner. `version.json` on the live site says which commit is up.
