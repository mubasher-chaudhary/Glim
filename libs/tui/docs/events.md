# TUI events

Event handlers are top-level blocks after the screen.

## on key

```tricks
on key "enter"
    add new_todo to todos
    new_todo = ""

on key "d"
    remove chosen from todos
```

Key names: `"enter"`, `"esc"`, `"q"`, `"up"`, `"down"`,
`"tab"`, `"space"`, `"backspace"`, or any single character.
One handler per key; duplicates are a compile error.

While an `input` is focused, printable characters type into it
and do not fire `on key`. Special keys (enter, tab, esc,
arrows) still fire. `on key "enter"` runs after the input value
is synced, so the handler sees what the user typed.

`q` quits when no input is focused; `esc` and `ctrl+c` always
quit. An `on key "q"` handler runs first, then the app quits.

## on select

```tricks
on select index, item
    chosen = item
```

Fires when `enter` is pressed on a list (or table). `index` is
the 1-based position, like every Tricks list position, and
`item` is the selected text. The two names are yours to
choose. Only one `on select` per program.

## on submit

```tricks
on submit value
    if value = "yes"
        percent = 0
```

Fires when an input or confirm is submitted with `enter`.
`value` is text: the typed text, or `"yes"`/`"no"` from a
confirm. Only one `on submit` per program.

## Handler rules

Handlers change state; the screen redraws itself. Inside a
handler, `say` and `ask` are compile errors (they would corrupt
the screen), and `give`/`fail` have no caller. Use `try`/`catch`
inside the handler for failures, and show results with a live
`list`, `table` or `progress` component.

## Keys and mouse (tui 1.3.22)

`?` opens the help overlay (esc closes). `/` searches a focused
list, `s` sorts a focused table, space toggles checkboxes,
left/right switch tabs, esc closes help, then modal, then a
list filter, then quits. Mouse click focuses/selects, scroll
wheel scrolls list/table/log.

## Prompt, message and chat keys (tui 1.3.33)

`prompt` is a typing component like `input`: it starts focused
when it is the first typing component, letters type into it
(and do not fire `on key`), `enter` submits — `on submit`
receives the text and `on key "enter"` sees the synced
variable, so the chat example appends the message and clears
the variable in `on key "enter"`. `shift+enter` or
`alt+enter` inserts a new line instead of submitting, where
the terminal reports those keys (some terminals send plain
enter for shift+enter; then it submits). Arrows, home/end,
backspace/delete and ctrl+u edit as in `textarea`. The
placeholder is dim while the prompt is empty and disappears
as soon as you type; clearing the variable brings it back.

`chat` is focusable for scrolling: tab to it, then up/down
(or k/j), pgup/pgdown, home/end, or the mouse wheel. It
follows the bottom as messages arrive until you scroll up.
`message` is display-only: one `variant-user` accent block or
`variant-ai` plain message, live with its variable, no keys.

`input` and `textarea` words are a dim placeholder while the
field is empty; typed text replaces them.
