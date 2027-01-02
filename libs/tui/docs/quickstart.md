# TUI quickstart

`tui` is an Official Tricks library for full-screen terminal
apps. Install it with one simple command:

```text
tiki install tui
```

Or scaffold a project:

```text
tricks new todo-tui --template tui
cd todo-tui
tiki install tui
tricks run
```

## Hello screen

```tricks
use tui

screen "Hello"
    title "Hello from Tricks!"
    text "This is a terminal screen, written like you say it."
    footer "q quit"

start screen
```

One `screen` block holds the components, `start screen` runs it
until the user quits with `q` or `esc`. The terminal is restored
cleanly on exit. The screen name is optional (`screen` alone
works) and never displayed — `title` is the visible heading,
and `footer` is optional too.

## Todo app

```tricks
use tui

todos = [] of text
new_todo = ""

screen "Todo"
    title "My Todos"
    list todos
    input "Add a todo" into new_todo
    footer "enter add - q quit"

on key "enter"
    add new_todo to todos
    new_todo = ""

start screen
```

State is plain Tricks values. Change a value in a handler and
the screen redraws by itself.

## Keys

- `tab` / `shift+tab` move focus between interactive
  components (list, input, confirm, table).
- `up` / `down` move in a list or table.
- `enter` selects a list item, submits an input or confirm.
- `q` quits (when not typing in an input), `esc` and `ctrl+c`
  always quit.

See [components](components.md), [events](events.md),
[layout](layout.md), [styling](styling.md) and
[examples](examples.md).
