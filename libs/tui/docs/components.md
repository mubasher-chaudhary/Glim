# TUI components

Components live inside `screen`, `box`, `row` or `column`
blocks. There are 10 core components plus progress and spinner.

## screen

```tricks
screen
    title "My Todos"
```

Exactly one screen per program, and exactly one `start screen`
after it. The screen name is optional — `screen` alone, or
`screen "Todo"` — and is never displayed on the screen; it is
the app name (terminal window title). Use a `title` component
for a visible heading, or leave both out for no heading.

## title, text, footer, status

```tricks
title "My Todos"
text "A line of text"
footer "enter add - q quit"
status "ready"
```

Each takes a text value. `footer` and `status` pin to the
bottom of the screen, and both are optional — leave them out
for no bottom line. Written with a variable or interpolation
they are live and redraw when the value changes.

## box, row, column

```tricks
row
    box "Left"
        text "a"
    box "Right"
        text "b"
column
    text "one"
    text "two"
```

`box` is the card component: it draws a thin border with a
title and one space of padding inside, like a card. `row`
splits the width equally between its children. `column` stacks
vertically. Components stack compactly from the top; `footer`
stays pinned to the bottom.

A card can take a size, width first, then height, each
optional:

```tricks
row
    box "Left" width 30
        text ""
    box "Right" width 70 height 10
        text ""
```

`width` is a percent of the available width (1 to 100). When
every card in a row has a width, percents are exact:
`width 20` beside `width 30` leaves the remaining 50 percent
empty on the right. Cards without a width share what is left
equally, and with no widths anywhere a row splits equally.
The widths in one row must add up to 100 or less. `height` is the total card height
in lines including the border (smallest 3: top border, one
content line, bottom border); content pads inside the card or
clips to fit. Only `box` takes width and height; other
components size themselves, so put them inside a sized box.

## list

```tricks
todos = ["Learn Tricks", "Build a TUI"]

screen "Todo"
    list todos
```

A list of text. Arrows move, long lists scroll, `enter` fires
`on select`. The list is live: add or remove items in a handler
and it redraws.

## input

```tricks
new_todo = ""

screen "Todo"
    input "Add a todo" into new_todo
```

Typing edits the text variable directly. `enter` fires
`on submit` (and `on key "enter"`). While an input is focused,
letters type instead of firing key handlers, so `q` types a q;
`esc` still quits.

## confirm

```tricks
sure = no

screen "Ask"
    confirm "Delete all?" into sure
```

A yes/no choice. Left/right, `y`/`n` or space change it,
`enter` submits `"yes"` or `"no"` to `on submit`.

## table

```tricks
rows = [["api", "running"], ["cache", "stopped"]]

screen "Dashboard"
    table "Service", "State" from rows
```

Headers are plain text, rows are a list of list of text.
Arrows move, long tables scroll.

## progress and spinner

```tricks
percent = 65

screen "Load"
    progress "CPU" value percent
    spinner "Working"
```

Progress value is 0 to 100 and is live. The spinner animates
while the screen runs.

## Styling tail

`title`, `text`, `footer`, `status` and `spinner` accept a
style tail: one color, then any of `bold`, `dim`, `underline`.

```tricks
text "2 running" in green bold
text "press q" in gray dim
```

A `box` card accepts the same `in` tail for its border and
heading, plus a `bg` background color that fills the card
interior. Order is size, then `in`, then `bg`; each part is
optional:

```tricks
row
    box "Left" width 20 in cyan bg blue
        text ""
    box "Right" width 30 bg gray
        text ""
```

Colors: black, red, green, blue, yellow, magenta, cyan, white, gray.
Only `box` takes `bg`.

## Borderless cards and full height (sidebar layout)

`height full` fills the available height instead of a fixed
number of lines. Adding `no border` at the very end removes
the border, the title and the interior padding, so the `bg`
colour fills the whole rectangle edge to edge. A borderless
card takes an empty title (`box ""`), and `in` colour cannot
combine with `no border` (there is no border to colour) —
both are compile errors with a Fix.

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

That is a pure sidebar: dark gray left quarter, black rest,
full height, no padding, no border, no title, no gaps. With
no `footer`, no line is reserved at the bottom. Content
inside a borderless card starts at the very edge.

## Batch components (tui 1.3.22)

```tricks
choose colours into colour
checkboxes options into picked
textarea "Notes" into notes
tabs
    tab "General"
        text "general settings"
    tab "Logs"
        log lines
modal "About" when show_about
    text "esc closes"
toast notice
form "Your details"
    input "Name" into name
    textarea "Notes" into notes
log lines
divider in gray
spacer 2
badge "NEW" in green
```

- `choose`: single-select menu, arrows + enter/space.
- `checkboxes`: space toggles, picked list stays in item order.
- `textarea`: multi-line, enter = new line, tab moves focus.
- `tabs`/`tab`: left/right switch when focused.
- `modal ... when`: overlay, esc closes without quitting.
- `toast`: set the text variable to show a timed notification;
  it clears itself after about 3 seconds.
- `form`: enter moves field to field; enter on the last field
  fires `on submit` with the form title.
- `log`: scrollable, follows the bottom until you scroll up.
- List search `/`, table sort `s`, mouse click/wheel, `?` help.
- title/text/footer/status/badge are live with variables.

## Library version history (one patch per feature)

1.3.1 choose, 1.3.2 checkboxes, 1.3.3 textarea, 1.3.4 tabs,
1.3.5 modal, 1.3.6 toast, 1.3.7 form, 1.3.8 log, 1.3.9 divider,
1.3.10 spacer, 1.3.11 badge, 1.3.12 list search, 1.3.13 box
padding/margin, 1.3.14 alignment, 1.3.15 border styles,
1.3.16 themes, 1.3.17 hex colours, 1.3.18 focus ring,
1.3.19 mouse, 1.3.20 help overlay, 1.3.21 table sorting,
1.3.22 live title/text. Shipped together in Tricks v0.10.0.
1.3.23 full-frame paint (no right/bottom margin at any
terminal size; see layout.md).
