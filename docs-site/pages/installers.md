# Your own installers

> Teach jat a tool it doesn't know, or change how it installs one it does.

Save an installer, then point a tool at it:

```sh
jat install add-installer claude-script --method curlscript \
    --command "curl -fsSL https://claude.ai/install.sh | bash" \
    --docs https://code.claude.com/docs
jat install set-default claude claude-script
```

Now `jat install claude` runs that command, and so does the menu. Adding an installer changes nothing until a tool uses it.

- **A new tool:** `set-default` with a name jat doesn't know adds it to the list.
- **Just this once:** name another method, as in `jat install claude --manual`.
- **Go back:** `jat install unset-default claude`.
- **See yours:** `jat install list-installers`.

They are kept in `~/.jat/config.json`, on this machine only.
