# Move to a new machine

> Choose what leaves the old one, see what would change on the new one, then apply it.

## On the old machine

Run `jat migrate send`. You get one file to carry across however you like.

```scene choosing-what-leaves
home: old
run: jat migrate send --transport file
size: 110x18
@ nothing selected means cancel | Nothing is written until you confirm, so looking is always safe.
@ Ghostty terminal config | Only settings jat knows about are listed. It never sweeps your home folder.
@ without any keys | This machine has a private key too, so it is not offered. Keys need `--include-secrets`, and are never ticked for you.
@ → preview | `→` shows what is in a file before you choose it.
```

## On the new machine

Copy the file over and run `jat migrate receive`. Each item is compared with what is already there.

```scene what-would-change
home: new
run: jat migrate receive Downloads/jat-migrate-7f3a.tar.gz
size: 120x26
keys: down right
@ from old-laptop as sam | Which machine the bundle came from, who made it, and when.
@ ghostty absent · 1 new | Not on this machine yet. It would be added.
@ differs · 1 over | Different here. Ticked means yours is replaced, and a copy of it kept beside the new one.
@ identical · 1 same | Already the same, so it is not ticked.
@ editor = nano | The preview marks what you would lose with `-` and gain with `+`. Here you would lose your editor setting.
```

Lines this machine needs for itself stay in your shell's startup files: the ones `jat install` and `fnm` added, and any block marked `# >>> name` … `# <<< name`. jat tells you which it kept.

To take one file and nothing else, name it:

```sh
jat migrate receive jat-migrate-7f3a.tar.gz --only .bash_aliases
```

Changed your mind? The old file is still there, named `.gitconfig.pre-jat-` and the bundle's key. When you are happy, `jat migrate cleanup` lists the copies and asks before deleting any.
