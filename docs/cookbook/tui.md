# Cookbook: Interactive TUI

TUI is an Official Library. Install it once per project with
the simple command:

```text
tiki install tui
```

Then `use tui`, one `screen` block of components, event
handlers, and `start screen`. Full reference:
`libs/tui/docs/` (quickstart, components, events, layout,
styling, examples).

## Recipe: todo screen

Complete source: `examples/tui-todo/`.

```tricks
use tui

todos = ["Learn Tricks", "Build a TUI"]
new_todo = ""
chosen = "nothing yet"

screen "Todo"
    title "My Todos"
    list todos
    input "Add a todo" into new_todo
    status "arrows choose, enter selects"
    footer "enter add - d delete - tab switch - q quit"

on key "enter"
    if new_todo != ""
        add new_todo to todos
        new_todo = ""

on key "d"
    remove chosen from todos

on select index, item
    chosen = item

start screen
```

Run it:

```text
tricks new todo-tui --template tui
cd todo-tui
tiki install tui
tricks run
```

Type a todo, press enter to add it. Tab moves focus to the
list, arrows choose, enter selects, `d` deletes the selected
item (when the input is not focused), `q` quits and the
terminal is restored.

## Recipe: dashboard

Complete source: `examples/tui-dashboard/` — boxes in a row,
progress, spinner, table and confirm. See that folder for the
full program.

## Recipe: two-card panel, exact widths, colours

```tricks
use tui

screen
    row
        box "Left" width 20 height 10 in cyan bg blue
            text ""
        box "Right" width 30 height 10
            text ""

start screen
```

No screen name, no title, no footer: nothing shows but the
cards. Widths are exact percents — 20 + 30 uses half the
terminal and the rest stays empty. A card without a width
shares what is left. `in cyan` colours border and heading,
`bg blue` fills the card interior.

## Recipe: sidebar layout

Complete source: `examples/tui-sidebar/`. Dark gray sidebar,
black rest, full height, no padding, no border, no title, no
gaps:

```tricks
use tui

screen
    row
        box "" width 25 height full bg gray no border
            text ""
        box "" width 75 height full bg black no border
            text ""

start screen
```

Run it:

```text
cd examples/tui-sidebar
tiki install tui
tricks run
```

`height full` fills the available height; `no border` removes
border, title and interior padding so `bg` fills each card
edge to edge. `q` or `esc` quits. Put a `list` inside the
left card to turn it into a menu.

## Common mistakes

- `use tui` without installing: run `tiki install tui` once in
  the project (simple command, no `--allow-native` flag —
  official library).
- `say` inside a handler: compile error. Change state; live
  components (`list`, `table`, `progress`) redraw themselves.
- Expecting `title`/`text`/`status` to update when a variable
  changes: they are evaluated once when the screen is built.
  Use a live component for changing values.
- Pressing `q` while typing in an input types the letter `q`.
  Tab away from the input first, or press `esc` to quit.
