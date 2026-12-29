# AGENTS.md

Instructions for coding agents (and humans) working in this repo. `CLAUDE.md`
is a symlink to this file.

## What this is

`jat` is a single-binary Go CLI: a general helper utility for installs,
configs and everyday machine housekeeping. Today it installs tools by a
per-profile default method, lists what it knows, carries a curated set of
config files between machines, updates itself and cuts its own releases. New
functions are added as subcommands; migration is one of them, not the point of
the tool. See `README.md` for the user view.

Subcommands live in `main.go`: `init`, `install`, `list`, `migrate` (`send`,
`receive`, `inspect`, `cleanup`), `template` (`list`, `edit`, `add-dir`,
`remove-dir`), `shell`, `vault`, `mac`
(`dock-clean`, `default`), `update`, `release`, `changelog`, `version`.

## Layout

`main.go` at the root is three lines; everything lives in `cli/` (package
`cli`), one file per concern, with unit tests beside the code they test —
Go only lets a test see a package's unexported names from the same
directory. `test/` holds black-box tests that build the binary and drive it
(real files in a scratch `$HOME`, a pseudo-terminal for the menus, a
stand-in `op` in `test/testdata/`).

| File (in `cli/`) | Holds |
|---|---|
| `root.go` | `Main()`: subcommand dispatch, profile detection, version stamp |
| `selfinstall.go` | `jat install --self`: a downloaded binary puts itself on PATH |
| `tools.go` | the tool table: group, install methods, dependencies (`Needs`), installed check (`Bin`/`App`, plus `Check` where presence is not enough) |
| `installers.go` | the user's layer over `tools.go`: their installers and per-tool defaults from config, and the `install` subcommands that edit them |
| `plan.go` | dependency graph, installed detection, install order, dry-run plan and the run itself |
| `reach.go` | where installers put tools that only a new terminal would find, so later steps of the same run find them |
| `configs.go` | the curated list of config paths `migrate` may carry |
| `blocks.go` | the lines in a shell startup file that belong to this machine, kept when another one lands on it |
| `identity.go` | taking your git name and email out of a template |
| `transfer.go` | bundle format, the serialiser, and the entry-name guard |
| `migrate.go` | the `migrate` wizard, `send`, and its transports (file, 1password) |
| `receive.go` | `migrate receive`: classify a bundle against disk, then write what was ticked |
| `cleanup.go` | backups of overwritten files, their log, and `migrate cleanup` (local backups and vault migrations) |
| `inspect.go` | `migrate inspect`: a bundle's contents on stdout, never file contents |
| `connector.go` | the `Connector` interface, the shared read gate `jatWrote`, and the title pattern |
| `onepassword.go` | the 1Password connector (`op`) and its allowlist |
| `bitwarden.go` | the Bitwarden connector (`bw`) and its allowlist |
| `vaultsetup.go` | the setup wizard's logic: what is true on this machine, what is next, and doing it. Its screen is always closed before a password manager prompts |
| `vaultsetupscreen.go` | that wizard's screen: steps on the left, the highlighted one explained on the right |
| `vault.go` | `jat vault set`, and the manager-neutral list/fetch/store flow |
| `picker.go` | the Bubble Tea multi/single-select picker used by migrate, with its preview pane |
| `ghostty.go` | which config files Ghostty reads and which one wins; where its macOS-only files land elsewhere |
| `highlight.go` | small per-format tokenizers for syntax colour in the pane; no library by design |
| `preview.go` | what the pane shows: diffs, file heads, trees — and never a Secret item's contents |
| `mac.go` | `jat mac`: macOS housekeeping (`dock-clean`, `default`), its commands through swappable `macExec` |
| `template.go` | templates: lookup (path → `~/.jat/templates` → folders from `add-dir` → built-in), `extends`/`when`/secret checks, the bundle a template becomes, `receive --template`, `send --to-template`, init's prompt |
| `templatemodel.go` | `jat template edit` without a screen: two templates in memory, what differs, copy/move/remove/share, writing them back |
| `templateedit.go` | the two-column screen over that model, its previews and the command |
| `prompt.go` | one line of typed text, full screen, for names |
| `templates/` | the built-in templates, embedded in the binary |
| `action.go` | a template's non-file steps; each kind is an existing jat command plus a "done?" check |
| `shell.go` | `jat shell`: make an installed shell the login shell (`/etc/shells`, `chsh`) |
| `update.go` | self-update from GitHub releases; asset naming |
| `updateapp.go` | `jat update <app>`: compares versions and checks the result; the app's own installer does the replacing. A tool joins by setting `Repo` in `tools.go` |
| `nextterminal.go` | after an install: the startup-file line a new terminal needs, and whether the tool starts |
| `release.go` | `jat release`: tag and publish the repo it runs in (from the remote URL, or `--repo`), from a clean, in-sync HEAD; version from its tags checked against its latest GitHub release |
| `releasenotes.go` | the CHANGELOG.md section on its way to the tag: draft, settle the gaps (editor, or `--yes`), commit, the tag message |
| `editor.go` | which editor to open and how to make it wait: one with its own window returns at once unless it is told to (`waitFlags`) |
| `paint.go` | colour for what `jat changelog` and `jat release` print, on a terminal only; never in what is committed or tagged |
| `changelog.go` | `jat changelog`, and the section built from commit trailers; where a section goes in CHANGELOG.md |

`docs_test.go` fails when a reader-facing file (any Markdown, `examples/`,
`cli/templates/`; not this one) names something private. Leaks by shape are
checked everywhere; private terms come from a list outside the repo and that
half skips without it. Never copy those terms in here.
`cli/*_test.go` are the unit tests; `TestEveryToolResolvesSomewhere` fails if
a seeded tool cannot resolve on any profile, so dead table rows are caught.
`test/*_test.go` are the black-box tests; they take ~10 s because they drive
a pseudo-terminal and wait for it to settle. Both run under `make test` and
in CI. **Never let a test depend on which CLIs the machine has**: the
Bitwarden and 1Password code is exercised through swappable `bwExec` /
`opExec` (unit) or a stand-in binary on PATH (black-box), and a test that
reached the real lookup passed here and failed in CI once already. The
release tests do the same with a stand-in `gh` and a bare local remote.
**`go test ./test/...` can lie when cached**: TestMain builds the binary
with `go build`, which the test cache cannot see, so after a change under
`cli/` a plain `go test ./...` may report the black-box tests' last pass.
`make test` runs them with `-count=1`; do the same by hand.

`docs-site/` is the public docs, a separate Go module. Its screens are recorded
from this repo's jat, so **changing what a screen says can fail its build**;
fix the page and its notes in the same PR. `make docs` builds it, and
`docs-site/README.md` explains the format.

## Build, test, run

```sh
make build      # bin/jat, version stamped from git describe
make test       # go test; the black-box tests always run uncached (-count=1)
make vet
make install    # copies into ~/.local/bin via rename, safe while jat is running
```

Go version floor is whatever `go.mod` declares. CI (`.github/workflows/ci.yml`)
runs vet and test on PRs against `main` and on every push to `main`. The
release workflow (`.github/workflows/release.yml`) runs only when a `v*` tag
is pushed: vet and test, then cross-platform binaries published only for
non-`rc` tags.

## Rules that are easy to get wrong

- **Version is never a literal in source.** `cli.Version` and `cli.Commit` are
  set by `ldflags` (`-X github.com/gostega/jat-util/cli.Version=…`) from the
  Makefile and the release workflow. A binary reporting
  `dev` was built from source. `jat update` replaces any local build with the
  latest release, on purpose: it is the way back from one.
- **Release asset names are a contract.** `assetName()` in `update.go` must
  match what the workflow uploads. Change both or neither.
- **`configs.go` is a curated list, not a sweep.** Send only touches paths
  named there. Adding a path is a product decision; say why in the commit.
- **Transports carry the bundle; they do not change it.** New transports go in
  `migrate.go` behind the same serialiser and picker. Do not fork the format.
- **The vault scope rules live in code, in `connector.go`.** Each password
  manager is a `Connector`; its CLI runs only through `runAllowed` and that
  connector's allowlist, and nothing that returns an item's field value is on
  it. Every read passes `jatWrote`: the configured vault, jat's title pattern,
  and a manager-native mark naming the same key. Do not add a title-search
  fallback, do not widen an allowlist without saying why in the commit, and
  add a manager by adding a connector, not by branching in `migrate.go`.
- **`jat release` writes the changelog; nothing else does.** It commits the
  section on main and pushes main and the tag with `--atomic`, so a tag never
  names a commit the remote lacks; any failure undoes the local commit and
  tag. The tag message is the notes (`--cleanup=verbatim`, or git strips
  `### Added` as a comment), and the release workflow publishes them as the
  Release body. Change the tag's shape and the workflow's "Notes from the
  tag" step together.
- **Prerelease tags (`-rcN`) build but never publish.** Cutting a release is a
  deliberate act; do not automate it away.
- **A Secret item's contents never reach a `Preview`.** `previewSecret` is the
  only builder such an item may pass through; it shows names and states, never
  bytes or diffs. `TestSecretItemsAreNeverPreviewed` guards it. Do not add a
  "just the first line" exception.
- **A template is a source, not a second engine.** It becomes a bundle and
  goes through receive's classify / back up / write path. Its actions are
  existing jat commands (`action.go` only adds a "done?" check); a new kind
  of step lands as a subcommand first, then as an action.
- **Built-in template names say what, never whose** (`ohmybash`, not
  `<someone>-mac`): the repo is public. Personal templates live in
  `~/.jat/templates`. `TestBuiltinTemplatesLoad` loads each one on every
  profile it claims.
- **The template editor asks the loader.** Its machine preview and its
  check before saving run the unsaved template through `loadTemplate` and
  receive's own comparison. Do not add a second opinion on what a template
  does. It never writes through a link: a shared file is changed only by
  separating it first (`o`).
- **Templates never carry secrets.** The loader refuses a file in a `Secret`
  config item; there is no flag that relaxes it.
- **`--show` must always be a faithful dry run.** Whatever `install` would
  execute, `--show` prints exactly that.

## Commits and releases

- Subject line: `<scope>: <description>` completing "applying this commit
  will …".
- Work on a branch; merge into `main` as whole, tested chunks. Release tags go
  on `main`.
- Semantic versioning: a new user-visible capability bumps the minor; fixes
  and purely cosmetic changes bump the patch.
- Push the working branch as work lands and open a pull request; James merges
  it. Check the outgoing commits for secrets and personal data first: this
  repo is public.
- Never force-push, push a tag, delete remotely or push to `main` unless asked.

### Changelog via git trailers

`CHANGELOG.md` is assembled from commit trailers, never harvested from the
whole log. A commit opts in by carrying trailers in its **final paragraph**
(the same block as `Co-Authored-By`; git only parses the last paragraph as
trailers, so a blank line above them silently turns them into prose):

| Trailer | Value | When |
|---|---|---|
| `Changelog:` | `added` · `changed` · `fixed` · `removed` · `security` | the commit changed something a user would notice |
| `Release-Note:` | one user-facing sentence | the subject is internal shorthand; this overrides it |
| `Upgrade:` | what a promotion must do | on the commit that causes it |

No `Changelog:` trailer, no changelog line. `jat changelog` (or `make
changelog`) prints what the next release's section will say, and `jat
release` writes it. Every release entry ends with an
`Upgrade:` line, even when it is `Upgrade: nothing to do`; a missing line means
the entry is unfinished, not that nothing changed. Second view without tooling:

```sh
git shortlog --group=trailer:changelog --format=reference <last-tag>..HEAD
```

## Local, uncommitted files

`CLAUDE.local.md` and `backlog/` are gitignored. They hold the maintainer's
personal instructions and task tracking, and are not part of the project.
