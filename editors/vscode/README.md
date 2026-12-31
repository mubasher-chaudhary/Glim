<p align="center"><img src="https://raw.githubusercontent.com/mubasher-chaudhary/Glim/main/assets/logo-dark.png" alt="Glim" width="300"></p>

# Glim for VS Code

Write it like you say it — with errors while you type.

This extension gives `.glim` files:

- Syntax highlighting (keywords, routes, groups, strings with
  `[interpolation]`, comments)
- **Errors while typing** from `glim lsp`: the same friendly
  What/Fix messages as `glim check`, on the right line, across
  every file of a project
- Completion for keywords, snippets (route, group, task, loops,
  try/catch), your tasks, groups and variables, and fields after
  a dot
- Hover for task signatures, group fields and variable types
- Formatting with `glim format` (Shift+Alt+F)
- Quick fixes: add a missing `use web` line, wrap an unhandled
  failure in try/catch

## Install

You need Glim installed first (the extension runs `glim lsp`).
Then install the packaged extension:

```powershell
code --install-extension glim-vscode-0.0.5.vsix
```

Open any `.glim` file and start typing — make a type mistake and
watch it appear before you save.

If `glim` is not on your PATH, set `glim.path` in VS Code
settings to the full path of `glim.exe`. The command
**Glim: Restart Language Server** restarts `glim lsp` after
upgrading Glim.

## Build the .vsix from source

No npm dependencies. From this folder:

```powershell
python build-vsix.py
```

That writes `glim-vscode-<version>.vsix` beside this README.
