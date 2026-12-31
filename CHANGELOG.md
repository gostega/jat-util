# Changelog

Newest first, one section per promoted release. Entries come from commit
trailers (`Changelog:`, `Release-Note:`, `Upgrade:`); `make changelog` prints
the unreleased block. Every entry ends with an `Upgrade:` line, even when it
is "nothing to do".

## v0.15.0 — 2027-01-01

### Added

- `jat migrate` carries Screen Cam's settings, shortcuts and presets.

Upgrade: nothing to do

## v0.14.1 — 2026-12-30

### Fixed

- `jat release` keeps notes your editor saved even if it then exits with an error, and an editor set with quotes, `env` or a variable in front now works.

Upgrade: nothing to do

## v0.14.0 — 2026-12-30

### Added

- When the notes still need finishing, `jat release` lets you press `b` to pick another editor.

### Fixed

- `jat release` and `jat template edit` now work with VS Code and other editors that open their own window: jat waits until you close the file. Before, the editor opened empty.

Upgrade: nothing to do

## v0.13.0 — 2026-12-29

### Added

- `jat install screen-cam` installs Screen Cam on Debian, and `jat update screen-cam` moves it to its latest release.

### Changed

- `jat update` moves any local build of jat back to the latest release, and says when it is replacing one.

### Fixed

- On a Mac, `jat install --all` no longer tries to install the two Cinnamon desktop extensions.

Upgrade: nothing to do

## v0.12.0 — 2026-12-28

### Changed

- `jat release` shows the suggested version in a warning colour, and `jat changelog` and `jat release` are formatted on a terminal.

Upgrade: nothing to do

## v0.11.0 — 2026-12-25

### Added

- `jat release --yes` stops when a commit's changelog lines would be missing from the notes, and `jat release --show` prints what a release would commit, tag and push without doing it.
- `gh`, `yq`, `awscli` and `act` install on Debian; tools installed through mise are found in a new terminal; and Node works on a minimal Debian, where a tool that cannot start no longer gets a tick.
- `jat migrate receive` keeps this machine's own lines in your shell startup files and can take a single file with `--only`; templates can be shared with other people, and `--no-identity` leaves your git name and email out of one.

### Fixed

- The install command in the README and docs picks the right download for your machine, instead of always the Apple silicon or the Linux one.

Upgrade: a script that runs `jat release --yes` can now fail where it used to warn; put what the named commit says under `## Unreleased` in CHANGELOG.md

## v0.10.0 — 2026-12-24

### Added

- `jat release patch` notices when the notes add a feature and offers to release the next minor instead.
- `jat template edit` shows two templates side by side and copies, moves or shares files, lines and steps between them; `jat template add-dir` adds another folder of templates.
- `jat migrate receive` takes a Bitwarden Send link, with no Bitwarden account or sign-in needed on the receiving machine.
- jat has a docs site, with annotated screens recorded from real runs.
- Sending or receiving through a password manager for the first time opens a setup wizard that shows each step, says when Bitwarden is the one asking for your password, and lets you retry or do a step yourself.

### Changed

- When Bitwarden asks for your master password, jat now says clearly that the prompt is Bitwarden's own and that jat never sees what you type.

### Fixed

- `jat shell bash` and templates no longer want to change the login shell on Debian when it is already bash (`/bin/bash` and `/usr/bin/bash` are the same file there).
- The `ohmybash` template adds its `.bash_profile` only on macOS, and a template's `when` no longer blocks files in templates built on it.
- `jat migrate` offers a Ghostty config kept in Application Support on macOS, and says when another Ghostty config on this machine would override the one arriving.
- Picking a tool jat cannot install on your system is reported as failed, not as already there.
- `jat install <tool>` installs what the tool needs first, and a tool installed earlier in a run is found by the next step, so `jat install node` works on a new machine.

Upgrade: nothing to do

## v0.9.1 — 2026-12-23

### Added

- `jat release` now writes the release's CHANGELOG.md section from commit trailers, commits it on main and pushes it with the tag, and the GitHub Release uses the same notes; `jat changelog` previews it.

Upgrade: nothing to do

## v0.9.0 — 2026-12-23

### Added

- `jat install ghostty` works on Debian (trixie and forky), through the
  community [ghostty-ubuntu](https://github.com/mkasberg/ghostty-ubuntu)
  `.deb` that Ghostty's install docs point to, and jat sees it as
  installed there.
- `jat install fnm`, and `jat install node` now installs Node through fnm.

Upgrade: nothing to do

## v0.8.0 — 2026-12-12

### Added

- `jat install bw`: the Bitwarden CLI, through brew on macOS and as the
  native binary from Bitwarden's GitHub releases on Debian (x86_64).
- `jat install bitwarden` installs the desktop app on Debian, from the
  `.deb` in Bitwarden's GitHub releases, and jat now sees it as installed
  there.
- `mac-like-text-keys`, as a tool and as a built-in Debian template: on a
  Cinnamon desktop, Alt+Backspace deletes to the start of the line in any
  app, like Cmd+Backspace on a Mac. It is a separate Cinnamon extension
  from window management, so either can be installed alone.

### Changed

- `mac-like-window-management` installs from the extension's renamed repo,
  [cinnamon-macos](https://github.com/gostega/cinnamon-macos), and installs
  only the app-switching extension from it.

### Fixed

- Using a password manager with `jat migrate` now sets it up as it goes:
  choose it, install its CLI, sign in, and carry on.

Upgrade: nothing to do

## v0.7.0 — 2026-12-10

### Added

- `mac-like-window-management`, as a tool and as a built-in Debian template:
  on a Cinnamon desktop, Alt+Tab switches between applications and Alt+&#96;
  goes straight to the current app's next window, with no popup. It installs
  the [cinnamon-mac-switching](https://github.com/gostega/cinnamon-mac-switching)
  extension for your user.

### Fixed

- `jat list` and `jat template list` stay aligned when a tool or template
  name is long.

Upgrade: nothing to do

## v0.6.0 — 2026-12-10

### Added

- `jat install tailscale`: the Tailscale app on macOS, Tailscale's install
  script on Debian.
- `jat install flyctl`, also as `jat install fly`.

### Fixed

- `jat install add-installer` now says to run `set-default` when no tool uses
  the installer you added.

Upgrade: nothing to do

## v0.5.0 — 2026-11-27

### Added

- **Templates** — apply a known setup without another machine to copy from.
  `jat init --template <name>` (or pick one at `init`'s prompt, which
  defaults to none) and `jat migrate receive --template <name|dir>` go
  through the same picker, diffs, `--show` and backups as a bundle, with
  installs, login shell and macOS defaults shown as done / to do beside the
  files. Two are built in — `ohmybash` (bash 5, oh-my-bash, bash as login
  shell) and `iterm2-natural-text` (⌘←/→ to line start/end and friends,
  skipped when iTerm2 isn't installed) — and `jat template list` shows them
  with yours from `~/.jat/templates`. `jat migrate send --to-template <name>`
  saves this machine's config as one. Templates support `extends`,
  `profiles` and per-item `when` conditions, may symlink to the real files,
  and never carry secrets.
- `examples/templates/mac-dev`: a template to copy and edit, combining both
  built-ins with installs, `dock-clean` and a Ghostty-only key map.
- `jat shell <tool>`: make an installed shell the login shell (`/etc/shells`,
  then `chsh`). It refuses a shell jat doesn't count as installed, so never
  macOS's bash 3.2, and carries jat's PATH line to the new shell.
- `jat mac dock-clean` removes every Apple-bundled app from the Dock (even
  ones you pinned) and keeps the rest; `--show` previews, and the old Dock is
  backed up to `~/.jat/mac`. `jat mac default` is `defaults write` with a dry
  run that skips values already set.
- `jat install bash` installs a current bash, and counts the stock macOS
  bash 3.2 as not installed.
- New installs: `bitwarden`, `discord`, `iterm2`, `orbstack`, `protonvpn`
  (Homebrew casks on macOS).
- `jat install` with no tool opens a menu grouped by category, drawn as a
  dependency tree with installed tools marked; `jat install --all
  [--dry-run]` installs or plans everything not yet present.
- Your own installers and per-tool defaults for `jat install`, kept in
  `~/.jat/config.json` and sitting between jat's built-in default and a
  one-off `--<method>`: `jat install add-installer`, `set-default`,
  `unset-default`, `remove-installer` and `list-installers`. A default can
  also add a tool jat doesn't know yet. `--show` says when the command
  comes from your config, and `jat list` marks those tools.
- An `iterm2` config item for `jat migrate`: iTerm2's dynamic profiles.

### Changed

- The oh-my-bash install runs `--unattended`, so its installer no longer
  takes over the terminal.
- The release workflow runs only when a `v*` tag is pushed, so a release
  shows a single run; vet and test on pull requests moved to a separate
  `ci` workflow, and pushes to `main` no longer run CI.

### Fixed

- `jat install` no longer offers oh-my-bash on a machine that already has it.
- `jat install jat` recognises an existing install reached through a
  symlinked directory (macOS's `/var`) instead of re-installing.
- `jat release` releases the repo it runs in (from the remote URL, or
  `--repo`), taking the version from that repo's tags instead of jat-util's
  releases.

Upgrade: nothing to do

## v0.4.0 — 2026-09-25

### Added

- `jat install --self` (or `jat install jat`): a freshly downloaded binary
  puts itself on your PATH — into `~/.local/bin`, Homebrew's `bin` or
  `/usr/local/bin`, adding the PATH line to your shell rc if none is on PATH —
  clears macOS quarantine, removes the download and runs `init`.
- `jat migrate cleanup` opens a menu to remove finished migrations from your
  password manager as well as the local backups; `cleanup <key>` takes both
  halves of one migration.

### Changed

- The 1Password vault transport has been verified end to end (`vault set`,
  `migrate send`, `inspect --key`, `receive`) against op 2.39.0 on a
  1Password Business account. Bitwarden is still exercised against stand-ins
  only.
- The preview pane's list column scales with the terminal width, and
  identical items show their contents instead of a one-line note.
- The module is now `github.com/gostega/jat-util`, so
  `go install github.com/gostega/jat-util@latest` works. Source moved into
  `cli/`, with black-box tests in `test/`; no user-facing change.

Upgrade: nothing to do

## v0.3.0 — 2026-09-23

### Added

- `jat migrate receive` applies a bundle, showing per item whether it is
  absent, identical or differs from this machine before anything is written.
- `jat migrate inspect` shows what a bundle contains without touching the
  machine.
- `jat migrate receive` keeps a `.pre-jat-<key>` copy of every file it
  overwrites, and `jat migrate cleanup <key>` previews and removes those copies.
- The migrate picker gains a preview pane (`→`): a diff of what would change
  on receive, the file as it is on send, and a full-screen view on narrow
  terminals. Secret items show names and states, never contents.
- The preview pane colours config files (shell, gitconfig, TOML, JSON, YAML,
  ssh_config) for readability.
- `jat vault set` chooses the private password-manager vault jat may use,
  refusing any vault that is not yours alone.
- `jat migrate send|receive --transport vault` moves a bundle through that
  vault, and `jat migrate inspect --key` looks inside one. 1Password (`op`)
  and Bitwarden (`bw`) are supported. At this release neither had been run
  against its real CLI; both were exercised against stand-ins only (1Password
  was verified afterwards — see Unreleased).

### Changed

- With Bitwarden, jat asks for your master password itself when the vault is
  locked instead of requiring `export BW_SESSION=...` first.
- README describes jat as a general utility; AGENTS.md explains the changelog
  trailer convention.

### Fixed

- `jat migrate send --transport file --all` no longer fails with
  `unknown transport "--all"`.
- The migrate menus are full screen and no longer flicker between questions.
- `make install` puts jat in `~/.local/bin` and says what to do if that is not
  on your PATH.

### Removed

- `jat export` and `jat import`; use `jat migrate send` and `jat migrate
  receive`. Bundles written by `export` are still readable by `receive`.

Upgrade: manual step — (1) replace `jat export` / `jat import` in any script
with `jat migrate send --transport file --all` / `jat migrate receive <bundle>
--all`; (2) remove any old copy at `~/bin/jat`, since `make install` now
targets `~/.local/bin`; (3) before using `--transport vault`, run
`jat vault set` once on each machine. No data is migrated on start.

## v0.1.1 and earlier

Before this file existed. `init`, `install`, `list`, `migrate send` (file
transport), `export`/`import`, `update`, `release`, `version`.
