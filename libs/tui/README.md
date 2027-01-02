# tui — the official Tricks TUI library

Full-screen terminal apps in plain words: chat, prompt,
sidebar and statusbar for OpenCode-style apps, plus lists,
inputs, tables and boxes, with keyboard focus handled for you.
The high-level components carry their own padding and spacing,
so a screen built from them is beautiful by default — see
`examples/tui-chat/` in the Tricks repository.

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
- `sidebar`/`section`/`item` — full-height side panel with
  sections, right-aligned values and status dots
- `prompt`/`meta` — accent-bar input box with placeholder and
  a meta line inside; enter submits, shift+enter new line
- `message` — one message, `variant-user` accent block or
  `variant-ai` plain
- `chat` — message list (`user: ` blocks, `ai: ` plain)
- `card` — titled panel (`title`/`content`/`footer`,
  variant-dark/light/minimal)
- `statusbar` — left/right bottom line
- utility props style them all:
  `sidebar --right w-30 py-2 px-3 bg-[#111111]`
- copy-in components: `tiki add @tui/sidebar` copies the
  source into your project's `components/` to own and edit;
  `use sidebar` loads it (numbered presets like
  `@tui/sidebar-01` too)
- `input` — single-line text field; its words are a dim
  placeholder while empty, replaced by typed text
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

One screen at a time. Under the
hood it is Bubble Tea, compiled into your single binary; the
dependencies are vendored in `go/vendor/` so builds work
offline.
