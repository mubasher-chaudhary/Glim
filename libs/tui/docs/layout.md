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
- `box "Card" height 10` fixes a card at 10 lines total,
  border included; content pads inside or clips. Width comes
  before height when both are written:
  `box "Right" width 70 height 10`. Only box takes a size.
- `box "Title"` draws a thin border around its children; the
  border highlights when the box contains the focused
  component. `box "Left" in cyan bg blue` colours the border
  and heading cyan and fills the interior blue.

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
