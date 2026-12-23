# Keys and other secrets

> Left behind unless you ask for them, and never ticked for you.

Private keys, tokens and saved logins are not offered when you run `jat migrate send`. To see them, ask:

```scene asking-for-secrets
home: old
run: jat migrate send --transport file --include-secrets
size: 110x20
@ 4 of 5 selected | Everything else is ticked. The secret is not.
@ private keys included | Marked `SECRET`, with what is inside. Press `space` on it to take it.
@ → preview | For a secret, the preview shows file names only, never what is in them.
```

A bundle with secrets in it is not encrypted. Anyone who gets the file can read them, so move it by a route you trust, and delete it afterwards.

To hide the file names as well, set this in `~/.jat/config.json`:

```json
"preview": {"hideSecretNames": true}
```
