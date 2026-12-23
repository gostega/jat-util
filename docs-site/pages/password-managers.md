# Send through a password manager

> Let 1Password or Bitwarden carry the bundle, instead of moving a file yourself.

```sh
jat migrate send --transport vault       # on the old machine
jat migrate receive --transport vault    # on the new one
```

Bitwarden needs a Premium account, because the bundle is stored as an attachment.

## The first time

If something isn't ready on this machine, jat shows what's done, what's next and why. When everything is ready, you never see this screen.

```scene choose-a-manager
home: bare
run: jat migrate send --transport vault
size: 120x20
@ on this machine yet | Why this screen opened.
@ Choose a manager next | The steps, in order. The yellow dot is the one to do now.
@ Needs a Premium account | What each one needs, before you start.
@ Press esc. | Leaves without sending anything. You can still move the file yourself.
@ tab read about the other steps | Looks ahead without doing anything.
```

If its command-line tool is missing, jat shows the exact command before it runs it:

```scene install-its-tool
home: bare
run: jat migrate send --transport vault
size: 120x20
keys: enter
@ Choose a manager Bitwarden | Green steps are done. jat checks them each time, so a finished step is never asked for again.
@ Press enter to run: | Nothing is installed until you press enter.
@ y do it myself | Run it in another window instead. jat then checks that it worked.
```

## When Bitwarden asks for your password

jat starts Bitwarden's own program, and that program asks for your password. jat tells you before it happens:

```scene before-bitwarden-asks
home: signed-out
run: jat migrate send --transport vault
size: 120x20
@ email and master password | What you will be asked for.
@ asks, not jat. | It isn't jat asking, and jat never sees what you type.
@ /usr/local/bin/bw | The exact program, so you can check whose prompt it is.
@ kept until jat exits | All that jat receives. It is never saved.
@ y do it myself | Shows the two commands to run instead.
```

Then jat's screen closes, and it draws a line around the part that belongs to Bitwarden. If Bitwarden is only locked, you start here:

```scene bitwarden-asks
run: jat vault set --manager bitwarden
size: 100x18
@ asks next, not jat. | Said before the prompt appears.
@ program (/usr/local/bin/bw). | Exactly which program is asking.
@ never sees any of it. | jat gets back a temporary key, uses it for this run and never saves it.
@ export BW_SESSION=$(bw unlock --raw) | Prefer to do it yourself? Run this, then start jat again. It uses the key it finds.
@ [input is hidden] | Bitwarden's prompt. The line above it names the command that is running.
```

When Bitwarden is done, a second line says `back in jat`.

## What jat touches in your vault

- It opens only items it made itself, which carry its own name and mark.
- It uses your private vault. Shared vaults and organisations are refused.
- It has no way to look up your passwords: the commands for that are not ones it can run.

Change which vault it uses with `jat vault set`.

## With a Bitwarden Send link

This is the easiest way onto a brand-new machine, because the new machine needs no Bitwarden account or sign-in.

1. On the old machine, run `jat migrate send --transport file`.
2. Upload the bundle as a file Send in Bitwarden. File Sends need Premium.
3. On the new machine, run `jat migrate receive` and paste the link when asked.

You can also give the link straight away. Put quotes around it, because it contains a `#`:

```sh
jat migrate receive 'https://send.bitwarden.com/#...'
```
