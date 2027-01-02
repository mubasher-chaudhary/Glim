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

Colors: red, green, blue, yellow, magenta, cyan, white, gray.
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

Themes, custom borders and mouse support are planned for a
later phase; the component shapes will not change.
