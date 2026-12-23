# jat

> Set up a new machine the way you like it, and move your settings between machines.

jat is one small program for macOS and Linux. It installs the tools you use, carries your config files from one computer to another, and can show you what would change before it changes anything.

Every screen in these docs is a real run. Each numbered circle has a matching note, and tapping a note's number finds its circle.

## Install it

```sh
curl -fsSL -o jat https://github.com/gostega/jat-util/releases/latest/download/jat-linux-amd64
chmod +x jat
./jat install --self
```

That is for Linux on an Intel or AMD machine. For others, change the end of the address: `jat-linux-arm64`, `jat-darwin-arm64` (a Mac with Apple silicon) or `jat-darwin-amd64` (an Intel Mac).

`install --self` puts jat on your PATH. If your shell needs a new line for that, it asks before adding it. Open a new terminal afterwards.

## Keep it up to date

```sh
jat update --check    # what you have, and what is latest
jat update            # replace it with the latest release
```

## What do you want to do?

- [Install your tools](install.html): pick from a menu, see what needs what.
- [Move to a new machine](move.html): choose what leaves, see what would change, then apply it.
- [Keep a template](templates.html): one setup to rebuild from, or two to compare side by side.
- [Send through a password manager](password-managers.html): 1Password, Bitwarden, or a Bitwarden Send link.
- [Release a repo](release.html): notes written from your commits, then a tag.
