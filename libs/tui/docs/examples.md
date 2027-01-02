# TUI examples

Complete working examples live in the Tricks repository under
`examples/`. Each needs the library once:

```text
tiki install tui
```

- `examples/hello-tui` — the smallest screen: title, text,
  footer, q to quit.
- `examples/tui-todo` — list + input, enter adds, arrows
  choose, d deletes the selected item, q quits.
- `examples/tui-dashboard` — boxes in a row, progress,
  spinner, table, confirm.
- `examples/tui-sidebar` — exact borderless-card sidebar.
- `examples/tui-form` — form fields, textarea, toast.
- `examples/tui-tabs` — tabs, choose, checkboxes, log, modal.
- `examples/tui-chat` — OpenCode-style chat app: chat, prompt
  with meta line, sidebar with sections/items, statusbar.

Run one with:

```text
tricks run examples/tui-todo
```

Or scaffold your own:

```text
tricks new todo-tui --template tui
cd todo-tui
tiki install tui
tricks run
```
