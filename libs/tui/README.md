# tui — the official Tricks TUI library

Full-screen terminal apps in plain words: lists, inputs, tables
and boxes, with keyboard focus handled for you.

```text
tiki install tui
```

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
start screen
```

```text
tricks run
```

`tui` is an **Official Library**: reviewed, shipped with Tricks,
and installed with the simple command above — no extra flags. It
is not part of the standard library, so each project installs it
once; `tricks.lock` pins the exact version.

## Pieces

- `title`, `text` — headings and wrapped plain text
- `footer`, `status bar` — pinned to the bottom of the screen
- `box`, `row`, `column` — bordered panels and layout
- `list` — selectable, scrolling list (up/down or k/j, enter
  selects)
- `input` — single-line text field bound to a variable
- `confirm` — yes/no prompt bound to a variable
- `table` — selectable, scrolling table with a header row
- `progress` — a bar for a 0–100 value
- `spinner` — animated while the app runs
- styled pieces — red, green, blue, yellow, magenta, cyan,
  white, gray, bold, dim, underline

## Keys

Tab and shift+tab move focus between interactive pieces.
Up/down (or k/j) move in a list or table, enter selects or
submits, typing edits the focused input, `q` quits unless you
are typing in an input, and esc or ctrl+c always quit.
`on key "..."` handlers run for any key name — `"enter"`,
`"esc"`, `"q"`, `"up"`, `"down"`, `"tab"`, `"space"`,
`"backspace"`, single characters, and so on. While you are
typing in an input, printable characters go into the input
instead of firing `on key` handlers; special keys like
`"enter"` still fire, so the todo example above works.

## Honest limits

Keyboard only — no mouse yet. One screen at a time. Under the
hood it is Bubble Tea, compiled into your single binary; the
dependencies are vendored in `go/vendor/` so builds work
offline.
