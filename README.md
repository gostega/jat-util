# jat-util

**Docs, with annotated screens: [gostega.github.io/jat-util](https://gostega.github.io/jat-util/)**

`jat` is one binary for setting up and looking after a machine, on macOS and
Linux. It installs tools, manages configs and templates, moves settings between
machines, and releases repos. Add `--show` to an `install`, `migrate`, `shell`
or `mac` command to see what it would do without doing it.

| Command | What it does | Guide |
|---|---|---|
| `jat init` | choose this machine's profile (`macos`, `debian`, ...), once | |
| `jat install`, `jat list` | install tools and what they need; list what jat knows | [Install](https://gostega.github.io/jat-util/install.html) |
| `jat migrate` `send`, `receive`, `inspect`, `cleanup` | move config between machines | [Move](https://gostega.github.io/jat-util/move.html) |
| `jat template` `list`, `edit`, `add-dir`, `remove-dir` | keep a setup to rebuild from | [Templates](https://gostega.github.io/jat-util/templates.html) |
| `jat vault` | choose the password manager that carries a bundle | [Password managers](https://gostega.github.io/jat-util/password-managers.html) |
| `jat shell`, `jat mac` `dock-clean`, `default` | login shell, Dock, macOS defaults | [Shell and Mac](https://gostega.github.io/jat-util/shell-and-mac.html) |
| `jat release`, `jat changelog` | release any GitHub repo, with notes from its commits | [Release](https://gostega.github.io/jat-util/release.html) |
| `jat update`, `jat version` | update jat, or an app it installed; what is installed | |

[Reference](https://gostega.github.io/jat-util/reference.html) has the full help and every tool jat knows.

## INSTALL

Prebuilt binaries for macOS and Linux are attached to each
[release](https://github.com/gostega/jat-util/releases); no account needed.
This picks the one for your machine and lets it install itself:

```sh
os=$(uname -s | tr A-Z a-z) arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fsSL -o jat "https://github.com/gostega/jat-util/releases/latest/download/jat-$os-$arch"
chmod +x jat
./jat install --self
```

Assets, to download by hand: `jat-darwin-arm64` (Apple silicon),
`jat-darwin-amd64` (Intel Mac), `jat-linux-amd64`, `jat-linux-arm64`.

`install --self` copies the binary into the first of `~/.local/bin`,
Homebrew's `bin` or `/usr/local/bin` that is on your PATH and writable. If
none is (a fresh Mac has `~/.local/bin` off PATH), it uses `~/.local/bin`
and offers to add the PATH line to your shell's rc file — `--yes` skips the
question, `--show` only says what it would do. It also clears macOS's
quarantine flag, removes the download, and runs `jat init` if this machine
has no config yet. Then open a new shell and `jat version`.

From source (needs Go, the version in `go.mod`):

```sh
git clone https://github.com/gostega/jat-util && cd jat-util
make install
```

## UPDATE

```sh
jat update --check                     # what is installed, what is latest
jat update                             # replace this binary with the latest release
```

`update` swaps the file in place by rename, so it is safe to run from the
binary being replaced. A build from source is replaced too, even one that is
ahead of the release, so this is also how to get back from a local build; jat
says when that is what it is doing, and `make install` puts the build back.
Release candidates (`-rcN` tags) are built by CI but never published, so
`update` never offers one.

```sh
jat update screen-cam --check          # the same questions about an app
jat update screen-cam                  # move it to its latest release
```

For an app, jat compares the installed version with the app's latest GitHub
release, runs the app's own installer when they differ, and checks that the
release is the version you now get. A local build is replaced here too. Today
this covers [Screen Cam](https://github.com/gostega/screen-cam); update
anything else with what installed it (`brew`, `apt`, `mise`, ...).

## INSTALLING TOOLS

```sh
jat install                  # menu: tick what you want, grouped by tab, with the dependency tree
jat install gh               # one tool by this profile's default method
jat install gh --curlscript  # …or a specific method
jat install --all            # everything jat knows that is not installed yet
jat install --all --dry-run  # the plan, in dependency order, running nothing (--preview, --show)
```

- The menu groups tools in tabs and draws what each one needs as a tree. Ticking
  a tool ticks what it needs. Tools already here are marked `installed`.
- Manual and App Store tools can be ticked; they are listed with their URLs
  at the end of the run instead of being executed.
- Naming one tool installs what it needs first: `jat install node` on a new
  machine installs `fnm`, then node. `--show` lists those steps too.
- When a tool needs a line in your shell's startup file before a new terminal
  can find it (anything from mise, or a binary in `~/.local/bin`), jat adds it
  and shows you the line. `--show` prints it too.
- Node, pnpm, Ruby and Screen Cam are asked for their version after installing,
  and one that does not answer is a failure, not a tick.
- Installs run parents first, stream each command's output, carry on past a
  failure, and skip anything that needed the failed tool.

## MAC

```sh
jat mac dock-clean --show              # what would go, what stays, the exact commands
jat mac dock-clean                     # take Apple's bundled apps out of the Dock
```

`dock-clean` removes only apps that ship with macOS (those under
`/System/Applications`, plus Safari); anything you pinned yourself stays. The
Dock is backed up to `~/.jat/mac/dock-<timestamp>.plist` first, and the undo
command is printed at the end.

```sh
jat mac default com.example.app SomeKey -bool true --show   # defaults write, with a dry run
```

`jat mac default` is `defaults write` that says what it would do, and does
nothing when the value is already set.

## SHELL

```sh
jat install bash        # bash 5 from Homebrew; macOS's own /bin/bash is 3.2 forever
jat shell bash --show   # what making it the login shell would run
jat shell bash          # add it to /etc/shells (sudo), then chsh — both ask for your password
```

`jat shell` only switches to a shell jat counts as installed, so on a Mac it
will not chsh you to the stock bash 3.2.

## RELEASING A REPO

`jat release` releases whatever GitHub repo it is run in, from a clean `main`
that matches the remote. It needs only jat, git and `gh`.

```sh
jat changelog                 # what the next release's notes will say; changes nothing
jat release                   # draft the CHANGELOG.md section, then tag and push
jat release minor             # patch if you don't say; or minor, or major
jat release --show            # what it would commit, tag and push; changes nothing
jat release patch --yes       # no questions; an unfinished section is written marked
jat release --no-changelog    # just the tag, as before
```

- The section comes from commit trailers, in the last paragraph of a message
  (the block with `Co-Authored-By`): `Changelog: added|changed|fixed|removed|security`
  lists the commit, `Release-Note:` replaces its subject, and `Upgrade:` says what
  a promotion must do. A commit without `Changelog:` is left out. A hand-written
  `## Unreleased` section in CHANGELOG.md is used instead, if there is one.
- jat shows the section, commits it on `main` as `CHANGELOG: cut vX.Y.Z`, and
  pushes `main` and the tag together: both land, or neither does and the local
  commit and tag are undone. The tag carries the notes, which jat's own release
  workflow uses as the GitHub Release text.
- When the trailers leave something unsaid (no `Changelog:` lines, or no
  `Upgrade:` line, or several that disagree), the section has `TODO(jat):` lines.
  On a terminal it opens in `$VISUAL` / `$EDITOR`, and nothing is released while
  one is left. With `--yes` it is written as it is, with a warning.
- An editor with its own window, like VS Code, works too: jat adds the flag that
  makes it wait (`code --wait`). Save the file, then close its tab to carry on.
  If the notes still are not finished, `b` lets you pick another editor.
- A patch release whose notes have an `### Added` section is a feature
  release, which semver numbers as the next minor. jat says so and offers to
  switch (Enter takes it, and renames the section). With `--yes` it only warns.
- Both commands use colour on a terminal, with yellow for warnings. Piped output,
  `CHANGELOG.md` and the tag have none, and `NO_COLOR=1` turns it off.
- A trailer separated from the last paragraph by a blank line is not a trailer
  to git; `jat changelog` and `jat release` name those commits. With `--yes`,
  `jat release` stops rather than release without what they say: put it under
  `## Unreleased` by hand.

## ABOUT

- OS-agnostic, opinionated per profile. Profile (`macos`, `debian`, ...) is
  chosen once at `jat init` and saved to config (~/.jat/config)
- Each tool has a default install method per profile — e.g. on `macos`,
  `jat install gh` defaults to brew.
- A few tools answer to a second name: `jat install fly` is
  `jat install flyctl`.
- Override the method per invocation: `jat install gh --curlscript` (also
  `--brew`, `--mise`, `--npm`, `--manual`, ...).
- `--show` prints the exact command that would run instead of running it.
  For `--curlscript` it also prints the official installer page URL, so the
  operator can verify the script hasn't changed before trusting it.
- [Add your own installers](https://gostega.github.io/jat-util/installers.html), or change a tool's default, without a jat release.
  They live in `~/.jat/config.json` and sit between the built-in default and
  `--<method>`:

  ```sh
  jat install add-installer claude-native --method curlscript \
      --command "curl -fsSL https://claude.ai/install.sh | bash" \
      --docs https://code.claude.com/docs/en/overview
  jat install set-default claude claude-native   # or a built-in method: set-default mise curlscript
  jat install claude                             # runs the script above
  jat install claude --manual                    # a one-off override still wins
  jat install list-installers                    # what you have configured
  jat install unset-default claude               # back to jat's default
  jat install remove-installer claude-native
  ```

  Adding an installer changes nothing until `set-default` points a tool at it.
  `set-default` also works for a tool jat doesn't know yet, which adds it.

## MOVING CONFIG BETWEEN MACHINES

```sh
# old machine: pick what leaves, get one bundle
jat migrate send                       # wizard; --transport file --all to script it
jat migrate send --show                # list what would be bundled, write nothing

# either machine: look before you leap
jat migrate inspect jat-migrate-7f3a.tar.gz [--files]

# new machine: see what it would do here, then apply what you tick
jat migrate receive jat-migrate-7f3a.tar.gz [--show] [--all]
jat migrate receive jat-migrate-7f3a.tar.gz --only .bash_aliases   # one file, no picker
jat migrate receive '<bitwarden-send-link>'   # or straight from a Send
```

- Only paths named in `configs.go` travel. [Secrets](https://gostega.github.io/jat-util/secrets.html) (keys, tokens) are left out
  unless `--include-secrets`, and are never ticked by default.
- `receive` compares each incoming file with the one on disk and marks every
  item `absent`, `identical` or `differs`. `identical` arrives unticked;
  `differs` means ticking it overwrites a file that changed on this machine.
- Lines in your shell's startup files that belong to this machine stay, moved to
  the end of the file that arrives: the ones `jat install` and `fnm` added, and
  any block marked `# >>> name` … `# <<< name` that the new file doesn't have.
  jat names each one it keeps. Anything else you added by hand is replaced.
- A bundle is treated as untrusted input: an entry that would land outside
  `$HOME` refuses the whole bundle before anything is written.
- In the picker, `→` previews the row under the cursor: a diff on receive, the
  file as it is here on send. Secret items show file names only, never contents;
  `"preview": {"hideSecretNames": true}` in `~/.jat/config.json` hides the names
  too.
- `inspect` never prints file contents.
- **Through a Bitwarden Send:** upload the bundle as a file Send (needs Premium),
  then give `receive` the link. The new machine needs the `bw` tool, which jat
  offers to install, but no account or sign-in. Quote the link, as it contains a
  `#`, or run plain `jat migrate receive` and paste it when asked, which keeps it
  out of your shell history. jat never prints or saves the link.
- A file `receive` overwrites is kept beside it as `<name>.pre-jat-<key>`.
  `jat migrate cleanup` opens a menu of everything that can be tidied — those
  backups, and migrations still sitting in your password manager — shows
  exactly what would go, and asks before deleting. `jat migrate cleanup <key>`
  takes one migration's backups and vault copy together; `--show` previews,
  `--yes` skips the question. `send` never bundles a backup.

### From a template instead of another machine

Lost the old machine, or setting up a first one? A **template** is a bundle
nobody had to send: files laid out as they sit under `$HOME`, plus the jat
steps to run (installs, login shell, macOS defaults). Receiving one goes
through the same picker, diffs and backups as a bundle.

```sh
jat template list                              # built-ins, and yours
jat init --template ohmybash                   # init, then apply it — or pick one at init's prompt
jat migrate receive --template iterm2-natural-text --show
jat migrate send --to-template my-mac          # save this machine's config as a template
jat template edit my-mac my-debian             # two templates side by side
jat template add-dir ~/dotfiles/templates      # another folder to find templates in
```

- **Built-in templates** ship inside the binary, so a rebuilt machine has
  them before anything is cloned:
  - `ohmybash` — bash 5, oh-my-bash, bash as your login shell and, on macOS
    only, a `.bash_profile` that puts Homebrew on PATH and loads `.bashrc`.
  - `iterm2-natural-text` — iTerm2 keys that edit text like a Mac app
    (⌘←/→ line start/end, ⌥←/→ by word, ⌘⌫ delete line), as a dynamic
    profile made the default. Skipped entirely when iTerm2 isn't installed.
  - `mac-like-window-management` (Debian, Cinnamon desktop) — Alt+Tab
    switches between apps and Alt+&#96; goes straight to the app's next window
    with no popup, via the app-switching extension from
    [cinnamon-macos](https://github.com/gostega/cinnamon-macos). Also
    `jat install mac-like-window-management`.
  - `mac-like-text-keys` (Debian, Cinnamon desktop) — Alt+Backspace deletes
    to the start of the line in any app, like ⌘⌫, via the text-keys
    extension from the same repo. Separate from window management, so
    either can be had alone. Also `jat install mac-like-text-keys`.
- **Examples to copy** are in [`examples/templates/`](examples/templates/):
  `mac-dev` combines both built-ins with installs, `dock-clean` and a
  Ghostty key map that only applies when Ghostty is installed.
- **Your own** live in `~/.jat/templates/<name>/` (a name there hides a
  built-in of the same name), in a folder added with `jat template add-dir`,
  or anywhere, passed as a path. A template is:

  ```
  my-mac/template.json     {"description": "...", "extends": ["ohmybash"],
                            "profiles": ["macos"],
                            "when": {"iterm2": {"app": "iTerm"}},
                            "actions": [{"do": "install", "tool": "iterm2"}]}
  my-mac/home/.gitconfig   files at their $HOME-relative paths
  ```

  `extends` applies other templates first (this one's files win); `when`
  keeps a config item's files out unless the condition holds (`app`, `bin`,
  `profile`), for this template and the ones it extends; actions are
  `install`, `login-shell`, `mac-dock-clean` and
  `mac-default`, each the same as running its jat command, and each shown as
  done or to do. Actions run before files, since an installer can create a
  file the template then replaces — and that file is backed up first.
- Every file must belong to a config item jat carries, and **templates never
  hold secrets**: a template with a key in it is refused before anything is
  written, and `send --to-template` will not take `--include-secrets`.
- Making one for someone else? `send --to-template <name> --no-identity` leaves
  your git name, email and signing key out. Without it, jat asks, or prints a
  note when it can't.
- A template saved outside your home directory is readable by everyone, so
  others can apply it. Files such as `.ssh/config` become private again on
  the machine they land on.
- `send --to-template` writes `template.json` only when it is missing, so the
  actions and conditions you added by hand survive a refresh.

#### Two templates side by side

`jat template edit [<left>] [<right>]` compares two templates. Copy
(`shift+→`, `shift+←`), move (`m`) or remove (`x`) files and steps, or open a
file with `enter` and do the same line by line. Leave a name out to choose one,
or to start a new template. Built-ins can be copied from, not changed.

- Copying onto a different file asks first: add the missing lines, or replace
  it, naming what would be lost.
- `l` shares a file: it goes to one shared folder and both templates link to
  it, so changing it once changes both. `o` gives a template its own copy again.
- `s` previews the change, then saves. Nothing is written before that, and a
  template that would not load is not saved. `?` lists every key.

### Through a password manager instead of a file

```sh
jat migrate send --transport vault     # first time: sets up the manager as it goes
jat vault set                          # or set it up (or change it) on its own
jat migrate receive --transport vault [--key 7f3a]
jat migrate inspect --key 7f3a
```

- 1Password (`op`) and Bitwarden (`bw`) are supported. On a terminal, the
  first send or receive opens a setup screen: choose the manager, install its
  CLI if it is missing, sign in, choose the vault. `y` shows the commands to do a
  step yourself. Without a terminal nothing is asked or installed.
- With one CLI installed that manager is used; `--manager 1password|bitwarden`
  on `jat vault set` picks the other. `--transport 1password` /
  `--transport bitwarden` also work, as spellings of `vault` that must match
  what was set.
- The bundle is the same bytes either way; the manager only carries it. In
  1Password it is a document titled `jat/migrate/<key>/<host>/<user>` and
  tagged `jat-migrate`; in Bitwarden it is the attachment on a secure note
  of that name in a `jat-migrate` folder (attachments need Premium).
- `jat vault set` refuses anything that is not your private vault: in
  1Password the vault's type must be PERSONAL (named Private on a personal
  account, Employee on a Business one); in Bitwarden, items owned by
  an organization are never touched.
- jat only ever opens items carrying both its title pattern and its own
  mark, and it cannot run `op item get`, `op read`, `bw get item` or
  `bw get password` at all.
- When Bitwarden is locked jat runs `bw unlock` for you, or `bw login` when you
  are not signed in. **The password
  prompt is Bitwarden's, not jat's**, and jat labels it so: what you type goes
  straight to `bw`. jat gets back a temporary session key and keeps it in memory
  for that one run. To do it yourself, export `BW_SESSION` first and jat uses it.
- `--key` matters only when more than one migration is waiting.
