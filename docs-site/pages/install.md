# Install your tools

> Pick tools from a menu. jat knows how each one is installed on your system.

Run `jat install` for the menu.

```scene choosing-tools
home: new
run: jat install
size: 120x32
keys: down down down down down down down down down down down down down down space
@ 3 of 42 selected | One press of `space`, three tools ticked: backlog.md needs node, and node needs fnm.
@ Runtimes 3 Other 5 | Tools are in groups. `tab` moves between them, and typing filters the list.
@ bash installed | Already here. This is checked each time, not remembered.
@ npm install -g backlog.md | The command it will run. The branches on the left show what each tool needs.
@ enter confirm · esc/ctrl+c cancel | `enter` starts straight away, printing each command as it runs. `esc` leaves with nothing changed.
```

## Name a tool

```sh
jat install gnupg
```

This installs that one tool, and anything it needs that isn't here yet. On a new machine, `jat install node` installs `fnm` and then Node.

If a new terminal needs a line in your shell's startup file to find the tool, jat adds it and shows you the line. Node, pnpm, Ruby and Screen Cam are also asked for their version, so a tick means they run.

## See the plan without running it

Add `--show` to any install. It prints what would run and changes nothing.

```output
run: jat install ruby --show
```

`verify` is the tool's own site, so you can check the command before you trust it.

## Everything at once

`jat install --all` installs every tool jat knows that is not here yet. Look first with `jat install --all --show`.
