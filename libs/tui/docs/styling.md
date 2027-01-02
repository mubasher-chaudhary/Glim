# TUI styling

The default style is plain and sharp: thin borders, no
gradients, focus shown with an accent border and cursor.

Text components accept a style tail — one color first, then
any of `bold`, `dim`, `underline`:

```tricks
title "Dashboard" in white bold
text "2 running" in green bold
text "press q to quit" in gray dim
status "ready" in cyan
spinner "Working" in yellow
```

Colors: black, red, green, blue, yellow, magenta, cyan, white, gray.
Unknown style words and two colors are compile errors with a
Fix line, like every Tricks error.

Cards (`box`) take the same `in` tail for border and heading
color, plus a `bg` background that fills the card interior.
Order: size, then `in`, then `bg`, each optional:

```tricks
row
    box "Left" width 20 in cyan bg blue
        text "menu"
    box "Right" width 30 bg gray
        text "content"
```

`bg` alone works too: `box "Left" bg blue`. Only `box` takes
`bg`; text inside keeps its own style.

For a pure colour panel with no border, title or padding,
end the card with `no border` and give it an empty title.
The background then fills the whole rectangle edge to edge:

```tricks
box "" width 25 height full bg gray no border
    text ""
box "" width 75 height full bg black no border
    text ""
```

`height full` fills the available height. `in` colour does
not combine with `no border` — there is no border to colour.

Themes, custom borders and mouse support are planned for a
later phase; the component shapes will not change.

## Hex colours, borders, padding, themes (tui 1.3.22)

```tricks
screen
    theme dark
    title "Hi" align center in #ff8800 bold
    box "Card" padding 1 margin 1 align center border rounded in cyan bg #171717
        text "inside"
```

Hex is `#` plus exactly 6 hex digits, truecolor, anywhere a
colour fits (`in #ff8800`, `bg #171717`). Box tails in strict
order: width, height, padding, margin, align, border
(normal/rounded/double/thick), in, bg, no border. Themes:
`theme dark` (default), `theme light`, `theme plain` — first
line in screen. Plain removes default theme colours; colours
you write yourself still show. Focus is shown consistently:
accent marker/border on the focused component.
