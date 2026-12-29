# Release a repo

> Write the release notes from your commits, then tag and push in one step.

This works in any GitHub repo, not only jat's own. It needs `git` and `gh`.

## Say what changed as you commit

Add these lines to the last paragraph of a commit message:

```text
Changelog: added
Release-Note: Search now finds artists as well as song titles.
Upgrade: nothing to do
```

- `Changelog` is `added`, `changed`, `fixed`, `removed` or `security`. A commit without it is left out of the notes.
- `Release-Note` is the sentence people will read.
- `Upgrade` says what someone must do when they update.

A blank line between these and any `Co-Authored-By` line hides them from git. jat warns you when that happens, and `--yes` won't release until you deal with it.

## See the notes

```output
home: repo
dir: tunes
run: jat changelog
```

This only prints. It changes nothing.

## Release it

`jat release --show` prints the version, the notes and what would be pushed, and does none of it.

`jat release minor`, from an up-to-date `main`, shows the notes and asks before doing anything. Then it saves them to `CHANGELOG.md`, tags the release and pushes both together.

- **Something missing:** if the notes are incomplete, they open in your editor first. In VS Code or another editor with its own window, save the file and close its tab to carry on. If something is still missing, press `b` to pick another editor.
- **Wrong number:** if you ask for a patch but the notes add a feature, jat suggests the next minor version instead.
- **`--yes`** skips the questions. It stops if a commit was left out of the notes, but only warns about anything else, so check `jat release --show` first.
