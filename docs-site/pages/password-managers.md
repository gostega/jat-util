# Send through a password manager

> Let 1Password or Bitwarden carry the bundle, instead of moving a file yourself.

```sh
jat migrate send --transport vault       # on the old machine
jat migrate receive --transport vault    # on the new one
```

The first time, jat sets things up as it goes: which password manager, its command-line tool, signing in, and which vault is yours. Bitwarden needs a Premium account, because the bundle is stored as an attachment.

## When Bitwarden asks for your password

jat starts Bitwarden's own program, and that program asks for your password. jat says so first, and draws a line around the part that belongs to Bitwarden.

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
