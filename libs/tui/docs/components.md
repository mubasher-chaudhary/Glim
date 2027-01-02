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

The words are a **placeholder** (tui 1.3.28): dim while the
field is empty, gone as soon as text is typed — typed text
replaces them. Before 1.3.28 they were a `label: ` prefix that
stayed beside the typed text; `textarea` placeholders work the
same way (dim inside the body, no header label line). `confirm`
keeps its question label. For a big polished input box, use
`prompt` below.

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

## High-level components: sidebar, prompt, message, card, statusbar (tui 1.3.33)

These carry their own padding, spacing and muted secondary
text, so an OpenCode-style app is beautiful by default instead
of raw text at the screen edges. They are styled with utility
props (styling.md) and can be copied into your project and
owned (below). Complete app: `examples/tui-chat/`.

```tricks
sidebar --right w-30 py-2 px-3 bg-[#111111]
    section "Context"
    item "7,956 tokens"
    item "Figma" value "Connected" dot-green
```

### Copy-in components: tiki add @tui/sidebar

Like shadcn: the component source copies into your project
and is yours to edit.

```text
tiki add @tui/sidebar        -> components/sidebar.trx
tiki add @tui/sidebar-01     -> components/sidebar-01.trx (numbered preset)
```

Then `use sidebar` (or `use sidebar-01`) loads it. Adding
refuses to overwrite your copy without `--force`. Bundled
components copy offline; otherwise the registry's components
section is fetched and its checksum verified before writing.

The copied file is plain Tricks: a `component` declaration
with `prop` defaults and default content.

```tricks
use tui

component sidebar
    prop --right
    prop w-30
    prop py-2
    prop px-3
    prop bg-[#111111]
    section "Context"
    item "7,956 tokens"
    item "Figma" value "Connected" dot-green
```

Rules, strict like the rest of Tricks:

- Declaration kinds are `sidebar`, `prompt`, `message`,
  `card` and `statusbar` — one declaration per kind in a
  program (copying both `sidebar` and `sidebar-01` and using
  both is an error; pick one).
- A usage prop overrides a default of the same family:
  `sidebar w-25` keeps every other default.
- Default content is used when the usage writes none:
  sidebar sections, prompt placeholder/meta, card
  title/content/footer, statusbar sides (each side on its
  own). Writing your own sections in a usage replaces the
  copied defaults entirely — edit the copied file to change
  the preset itself.
- `--bold`/`--dim` defaults cannot be un-set at a usage;
  remove them from your copy.
- What you own is the defaults and default content. The
  component's internal rendering (divider, accent bar, value
  alignment) stays the library's, and you cannot declare a
  brand-new component kind.

Official sources and presets: `sidebar`, `sidebar-01` (right
info panel), `sidebar-02` (left nav), `prompt`, `prompt-01`
(chat), `prompt-02` (search), `message`, `message-01`,
`card`, `card-01` (stat), `card-02` (info), `statusbar`,
`statusbar-01`. The components also work without copying —
built-in defaults apply — copying is how you customise them.

### sidebar, section, item

```tricks
sidebar --right w-30 py-2 px-3 bg-[#111111]
    section "Context"
    item "7,956 tokens"
    item "32% used"
    section "MCP"
    item "Figma" value "Connected" dot-green
```

A full-height side panel. `--left`/`--right` chooses the side
(default right; the subtle divider sits on the edge facing
the content — place it in a `row` in the order you want it
drawn; a `border-*` prop wraps the whole panel instead),
`w-<pct>` is a percent like a box (no width shares what is
left), `bg-` fills the panel (default: near-black on dark,
near-white on light, nothing on plain; `variant-light` and
`variant-minimal` restyle it). Defaults: `px-2 py-1`, a blank
line before each `section`, bold section headings, muted item
text (`text-`, `--bold`, `--dim` restyle items; a section or
item line takes its own `text-`/`--bold`/`--dim`/`--center`).
An `item` with a `value` puts the label left and the value
right-aligned; `dot-green` (or `dot-[#22c55e]`) adds a status
dot before the value. Section, item and value words are live.
A sidebar holds only `section` and `item` lines.

### prompt, meta

```tricks
message = ""

screen
    prompt "Ask anything..." into message accent-[#5c8aff] bg-[#171717] h-5 px-3
        meta "Build · tricks-1 · ~/todo-tui"
```

The OpenCode input box: a left accent bar the full height of
the box, inner padding (`px-2` by default), the placeholder
dim while empty and gone once you type, and an optional
`meta` line inside the box at the bottom (the part before the
first ` · ` shows in the accent colour, the rest muted; meta
words are live, and a meta line takes `text-`/`--bold`/
`--center`). `accent-` colours the bar (default theme
accent), `bg-` fills the box, `h-<3-12>` sets the minimum
total lines (default 3: text, blank line, meta); the box
grows past it as text wraps, then scrolls. With a copied
prompt, `prompt into message` alone uses its placeholder and
meta. `enter` submits (`on submit`, and `on key "enter"` sees
the typed value); `shift+enter` or `alt+enter` makes a new
line where the terminal reports it. A prompt holds only one
`meta` line.

### message

```tricks
message reply variant-ai px-2
message draft variant-user accent-[#5c8aff] bg-[#171717] px-2 py-1
```

One chat message. `variant-user` is the dark accent-bar block
(`px-2 py-1` by default), `variant-ai` is plain padded text
(`px-2`). The words are live. `message` supersedes the chat
list's `user: `/`ai: ` prefix convention for single messages;
`chat` stays for a scrolling list of them.

### chat

```tricks
messages = ["user: build me a todo app", "ai: Sure — here is the plan."]

screen
    chat messages accent-[#5c8aff] px-2
```

A scrolling message list over a list of text. A message
starting `user: ` renders as a dark block with an accent bar
and padding, `ai: ` renders plain with padding, anything else
plain with the same padding. Messages word-wrap with a blank
line between them. The view fills the height it is given and
follows the bottom as messages arrive; tab to it and scroll
with arrows, pgup/pgdown, home/end or the mouse wheel.

### card, title, content, footer

```tricks
card variant-dark p-2 border-rounded
    title "Revenue"
    content "$1,240" --bold
    footer "vs last month"
```

A titled panel with built-in section spacing (a blank line
between title, content and footer). `variant-dark` (default)
is a near-black bordered panel, `variant-light` near-white
with black text, `variant-minimal` flush with no panel or
border (`px-1 py-0`; the others `px-2 py-1`). Explicit
`bg-`/`text-`/`border-`/padding props override the variant.
At most one `title` (first) and one `footer` (last); `content`
and `text` lines are the body, each taking its own
`text-`/`--bold`/`--dim`/`--center`. With a fixed `h-`, the
footer pins to the card's bottom.

### statusbar

```tricks
statusbar left "~/todo-tui" right "ctrl+p commands" bg-[#111111] px-2
statusbar left path bg-[#111111] px-2
```

One muted line, left side and right side pinned apart,
`px-2` padding by default, on a panel background. Either
side may be left out (a copied statusbar supplies defaults),
sides and props may come in any order, and both sides are
live. At the top level of the screen it pins to the bottom
row, like `footer` — margin props included.

Old tails (`sidebar right width 30 bg #111111`, `prompt ...
accent #5c8aff bg #171717`, `dot green`) still work on these
components and on the old primitives, unchanged. Mixing old
tails and utility props on one line is an error with a Fix:
pick one system per line. See styling.md for the full prop
list.

## Library version history (one patch per feature)

1.3.1 choose, 1.3.2 checkboxes, 1.3.3 textarea, 1.3.4 tabs,
1.3.5 modal, 1.3.6 toast, 1.3.7 form, 1.3.8 log, 1.3.9 divider,
1.3.10 spacer, 1.3.11 badge, 1.3.12 list search, 1.3.13 box
padding/margin, 1.3.14 alignment, 1.3.15 border styles,
1.3.16 themes, 1.3.17 hex colours, 1.3.18 focus ring,
1.3.19 mouse, 1.3.20 help overlay, 1.3.21 table sorting,
1.3.22 live title/text. Shipped together in Tricks v0.10.0.
1.3.23 full-frame paint (no right/bottom margin at any
terminal size; see layout.md). 1.3.24 sidebar/section/item,
1.3.25 prompt/meta, 1.3.26 chat, 1.3.27 statusbar, 1.3.28
input/textarea placeholder behaviour. Then the utility-prop
and copy-in rework, one patch per component: 1.3.29 sidebar
utility props and declaration defaults, 1.3.30 prompt,
1.3.31 message (new; chat kept for lists), 1.3.32 card (new),
1.3.33 statusbar, plus `tiki add @tui/...` copy-in components
with numbered presets. Shipped together in Tricks v0.11.0.
