# Your shell, and Mac extras

> Change your login shell, tidy the Dock, and set Mac preferences.

## Change your login shell

Install the shell first, then look at what the change would run:

```output
run: jat shell zsh --show
```

Run it without `--show` to make the change. The system asks for your password, and new terminal windows use the new shell.

On a Mac, `jat install bash` gets a current version. The one that comes with macOS is a very old 3.2, and jat won't switch you to it.

## Tidy the Dock

```sh
jat mac dock-clean --show    # what would go, and what stays
jat mac dock-clean
```

This takes out the apps that come with macOS and keeps the ones you added. Your Dock is backed up first, and the command to undo it is printed at the end.

## Set a Mac preference

```sh
jat mac default com.example.app SomeKey -bool true --show
```

The same as `defaults write`, but it can show you first, and it does nothing when the setting is already right.
