<p align="center"><img src="https://raw.githubusercontent.com/mubasher-chaudhary/Tricks/main/assets/logo-dark.png" alt="Tricks" width="300"></p>

# Tricks for VS Code

Write it like you say it — with errors while you type.

This extension gives `.trx` files:

- Syntax highlighting (keywords, routes, groups, strings with
  `[interpolation]`, comments)
- **Errors while typing** from `tricks lsp`: the same friendly
  What/Fix messages as `tricks check`, on the right line, across
  every file of a project
- Completion for keywords, snippets (route, group, task, loops,
  try/catch), your tasks, groups and variables, and fields after
  a dot
- Hover for task signatures, group fields and variable types
- Formatting with `tricks format` (Shift+Alt+F)
- Quick fixes: add a missing `use web` line, wrap an unhandled
  failure in try/catch

## Install

You need Tricks installed first (the extension runs `tricks lsp`).
Then install the packaged extension:

```powershell
code --install-extension tricks-vscode-0.2.0.vsix
```

Open any `.trx` file and start typing — make a type mistake and
watch it appear before you save.

If `tricks` is not on your PATH, set `tricks.path` in VS Code
settings to the full path of `tricks.exe`. The command
**Tricks: Restart Language Server** restarts `tricks lsp` after
upgrading Tricks.

## Build the .vsix from source

No npm dependencies. From this folder:

```powershell
python build-vsix.py
```

That writes `tricks-vscode-<version>.vsix` beside this README.
