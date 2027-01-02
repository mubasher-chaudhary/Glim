# TUI layout

Layout is composition, not coordinates. You never manage
escape codes, alternate screen, or resize events.

- The screen name is optional and never displayed; use
  `title` for a heading, or neither for none.
- `footer` and `status` pin to the bottom and are optional.
- Everything else stacks top to bottom in order.
- `column` stacks its children vertically.
- `row` splits the available width equally between children,
  unless a card says otherwise: `box "Left" width 30` takes
  exactly 30 percent of the row. When every child has a
  width, leftover space stays empty on the right
  (`width 20` + `width 30` = 50 percent used). Children
  without a width share the remainder equally. One row's
  widths add up to at most 100.
- The frame always covers the full terminal (tui 1.3.23):
  every line is exactly the terminal width and there are
  exactly as many lines as terminal rows, with padding
  painted in the screen background (black on dark, white on
  light, unpainted on plain). Widths summing to 100 fill
  the row exactly at any terminal width — 25 + 75 on a
  101-column terminal is 25 + 76, never a dead column on
  the right. Widths below 100 keep their exact size and the
  remaining columns are painted, not left as terminal
  default. `height full` is exactly the available rows and
  `footer` pins to the last row, so there is no unpainted
  margin on the right or bottom. Resizing repaints the
  whole frame at the new size.
- `box "Card" height 10` fixes a card at 10 lines total,
  border included; content pads inside or clips. Width comes
  before height when both are written:
  `box "Right" width 70 height 10`. Only box takes a size.
- `box "Title"` draws a thin border around its children; the
  border highlights when the box contains the focused
  component. `box "Left" in cyan bg blue` colours the border
  and heading cyan and fills the interior blue.
- `height full` fills the available height. `no border`
  (last, after `bg`) removes border, title and padding, so
  `bg` fills the whole rectangle edge to edge. A row of
  borderless full-height cards starting at the top-left is a
  pure sidebar with no gaps:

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

```tricks
screen "Dashboard"
    title "System Dashboard"
    row
        box "Services"
            text "3 services"
        box "Load"
            progress "CPU" value percent
    table "Service", "State" from rows
    footer "q quit"
```

Resizing the terminal redraws the layout to fit. Long lists
and tables scroll so the selection stays visible. Very small
terminals truncate text instead of breaking.

## Padding, margin, alignment (tui 1.3.22)

`box "Card" padding 2 margin 1 align center` — padding is
space inside the border, margin space outside, align lines up
the card content left/center/right. `spacer 2` adds blank
lines, `divider` draws a full-width line.

## High-level layout (tui 1.3.33)

The OpenCode layout is composition of the high-level
components with utility props — no hand-tuned borderless
boxes. This is `examples/tui-chat/`, whose sidebar, prompt
and statusbar are copy-in components (`tiki add
@tui/sidebar-01` and friends; their defaults and default
content live in the project's `components/` folder):

```tricks
use tui
use sidebar-01
use prompt-01
use statusbar-01

screen
    theme dark
    row
        column
            chat messages accent-[#5c8aff] px-2
            prompt into message accent-[#5c8aff] bg-[#171717] h-5 px-3
        sidebar --right w-30 py-2 px-3 bg-[#111111]
    statusbar left path bg-[#111111] px-2
```

`chat` fills the height left by the prompt, so the prompt
pins above the `statusbar` (which pins to the last row at the
top level, like `footer`, margin props included); the
`sidebar` is full height at its `w-` percent and the column
shares what is left. Padding (`px-`/`py-`) sits inside each
panel's background, margin (`mx-`/`my-`) outside it, and the
row allocates the whole slot including margin. `w-full` takes
the full width, `h-full` the full height, `h-<lines>` a fixed
height (a card's footer pins to its bottom).

Defaults polish does not change exact layouts: `title`, `text`
and `log` inside a borderless box still get no forced padding,
so the pure sidebar of borderless cards above stays exact,
edge to edge.
