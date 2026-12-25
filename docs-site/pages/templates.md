# Keep a template

> A template is a setup you can apply to any new machine, with nothing to send.

It holds config files and the steps to run, such as which tools to install. Make one from this machine, then apply it on another:

```sh
jat migrate send --to-template my-mac
jat migrate receive --template my-mac
```

## Compare two side by side

`jat template edit my-mac my-linux` shows two templates together, so you can bring things across.

```scene two-templates
home: tpl
run: jat template edit my-mac my-linux
size: 120x28
@ my-linux  for debian | Two templates, and the system each is for. Pink marks the side you are on.
@ ≠ .config/ghostty/config | Both have this file, but they differ. `=` means the same; `→` and `←` mean only one side has it.
@ ≠ font-size = 11 | The file under the cursor, lined up setting by setting.
@ ← gtk-titlebar = false | Only on the right. The dashes hold its place on the left.
@ shift+←/→ copy across | One key copies the item across. `enter` opens the file, so you can copy single lines.
```

## It asks before replacing anything

Copying onto a file that is already there, and different, stops and tells you what would be lost.

```scene asks-first
home: tpl
run: jat template edit my-mac my-linux
size: 120x28
keys: shift+right
@ (esc cancels) | Nothing has changed yet.
@ keep everything it has | `a` adds only the missing lines. The font size stays 11.
@ loses 2 | `r` replaces the file, and names every line that would go.
```

## Look before saving

Press `s` to see what would be saved. Nothing has been written until you press `enter` here.

```scene before-saving
home: tpl
run: jat template edit my-mac my-linux
size: 120x28
keys: shift+right a s
@ On this machine, if applied | `tab` shows the other view: what applying the template would do to this computer.
@ ■ my-mac | Copying takes nothing away from the template you copied from.
@ + right-click-action = paste | Added lines are marked `+`. Lines that would go are marked `-`.
@ enter save | `enter` saves. `esc` goes back with your changes still there.
```

## Apply one

`jat migrate receive --template my-linux` goes through the same choosing and previewing as [moving to a new machine](move.html).

```scene apply-a-template
home: tpl
run: jat migrate receive --template my-linux
size: 120x20
@ to do — jat install gh | A step, with the command it runs. Steps already done say so.
@ absent — 1 new | A config file, compared with what is here.
```

## Share one

Save it to a folder others can read, without your git name and email:

```sh
jat migrate send --to-template /srv/team/laptop --no-identity
```

They apply it with `jat migrate receive --template /srv/team/laptop`.

A template never holds secrets. One with a key in it is refused before anything is written.
