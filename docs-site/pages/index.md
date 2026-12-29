# jat

> Set up a new machine the way you like it, and move your settings between machines.

jat is one small program for macOS and Linux. It installs the tools you use, carries your config files from one computer to another, and can show you what would change before it changes anything.

Every screen in these docs is a real run. Each numbered circle has a matching note, and tapping a note's number finds its circle.

## Install it

```sh
os=$(uname -s | tr A-Z a-z) arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fsSL -o jat "https://github.com/gostega/jat-util/releases/latest/download/jat-$os-$arch"
chmod +x jat
./jat install --self
```

The first line works out which download fits your machine. To pick it yourself, they are on the [releases page](https://github.com/gostega/jat-util/releases/latest).

`install --self` puts jat on your PATH. If your shell needs a new line for that, it asks before adding it. Open a new terminal afterwards.

## Keep it up to date

```sh
jat update --check    # what you have, and what is latest
jat update            # replace it with the latest release
```

If you built jat yourself, `jat update` puts the release back in its place.

`jat update screen-cam` does the same for [Screen Cam](https://github.com/gostega/screen-cam), an app jat can install on Linux. It runs the app's own installer, then checks that you have the new version.

## What do you want to do?

- [Install your tools](install.html): pick from a menu, see what needs what.
- [Move to a new machine](move.html): choose what leaves, see what would change, then apply it.
- [Keep a template](templates.html): one setup to rebuild from, or two to compare side by side.
- [Send through a password manager](password-managers.html): 1Password, Bitwarden, or a Bitwarden Send link.
- [Release a repo](release.html): notes written from your commits, then a tag.
