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
terminal is restored. The input words are a dim placeholder
while the field is empty; typed text replaces them.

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
- Writing a plain literal heading and expecting it to change:
  write a variable or interpolation (`title greeting`) and it
  is live, redrawing when the value changes.
- Pressing `q` while typing in an input types the letter `q`.
  Tab away from the input first, or press `esc` to quit.

## Sidebar with hex colours

```tricks
use tui

screen
    row
        box "" width 25 height full bg #171717 no border
            text ""
        box "" width 75 height full bg #000000 no border
            text ""

start screen
```

Exact dark gray sidebar, pure black main area, no padding,
no border, full height. This is `examples/tui-sidebar/`.

## Form app and tabs dashboard

`examples/tui-form/` is a signup form: labeled inputs, a
textarea, enter moves to the next field, enter on the last
submits and a toast confirms. `examples/tui-tabs/` is a
settings dashboard with tabs, choose, checkboxes, a log view,
a rounded hex-coloured card and a modal (press `a`).

```text
cd examples/tui-form
tiki install tui
tricks run
```

## Recipe: chat app (OpenCode-style)

Complete source: `examples/tui-chat/`. The high-level
components — `chat`, `prompt`, `sidebar`, `statusbar` — carry
their own padding, spacing and muted text, styled with
utility props, so the layout is beautiful by default. The
sidebar, prompt and statusbar are copy-in components: their
source was copied into the project with
`tiki add @tui/sidebar-01`, `tiki add @tui/prompt-01` and
`tiki add @tui/statusbar-01`, lives in `components/` there,
and is owned and edited in the project. `use sidebar-01`
loads it; the sidebar sections, prompt placeholder/meta and
statusbar right side below come from those copied files,
while utility props on each line override their defaults.

```tricks
-- Chat TUI, OpenCode-style: chat + prompt on the left, a
-- sidebar on the right, a statusbar at the bottom.
-- The sidebar, prompt and statusbar are copy-in components:
-- their source lives in components/ in this project, copied
-- with tiki add @tui/sidebar-01 (and prompt-01, statusbar-01)
-- and owned here. Utility props on each line override the
-- copied defaults; the sidebar sections, the prompt
-- placeholder/meta and the statusbar right side come from
-- the copied files.
-- Install once: tiki install tui
-- Then: tricks run examples/tui-chat
-- Type a message, enter sends it, shift+enter makes a new
-- line, tab reaches the chat to scroll, esc quits.
use tui
use sidebar-01
use prompt-01
use statusbar-01

messages = ["user: build me a todo app", "ai: Sure — a list, a prompt and a sidebar. Type below and press enter.", "user: make it beautiful"]
message = ""
path = "~/todo-tui"

screen
    theme dark
    row
        column
            chat messages accent-[#5c8aff] px-2
            prompt into message accent-[#5c8aff] bg-[#171717] h-5 px-3
        sidebar --right w-30 py-2 px-3 bg-[#111111]
    statusbar left path bg-[#111111] px-2

on key "enter"
    if message != ""
        add "user: [message]" to messages
        add "ai: Got it — working on it." to messages
        message = ""

start screen
```

Run it:

```text
cd examples/tui-chat
tiki install tui
tricks run
```

Type a message and press enter: `on key "enter"` appends it
as a `user: ` message plus an `ai: ` reply and clears the
prompt. `shift+enter` makes a new line in the prompt where
the terminal reports it; the placeholder disappears as soon
as you type. Tab reaches the chat to scroll it (arrows,
pgup/pgdown, mouse wheel); it follows the bottom until you
scroll up. The sidebar sections and items are live — write a
variable instead of plain words and they redraw. Message
prefixes are the whole convention: `user: ` is a dark
accent-bar block, `ai: ` is plain padded text, anything else
is plain padded text. For a single message outside a list,
`message reply variant-ai px-2` supersedes the prefix.

Common mistakes: mixing old tails and utility props on one
line (`sidebar right width 30 px-3` is an error — pick one
system per line); repeating a prop family (`w-30 w-40`);
`use sidebar` before copying it in (the error names
`tiki add @tui/sidebar`); writing your own sidebar sections
in the usage and expecting the copied defaults too (yours
replace them — edit `components/sidebar-01.trx` to change
the preset).
