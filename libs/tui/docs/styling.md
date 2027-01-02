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

## Utility props (tui 1.3.33)

One styling system for components, Tailwind-style, in any
order:

```tricks
sidebar --right w-30 py-2 px-3 bg-[#111111]
    section "Context"
    item "Figma" value "Connected" dot-green
prompt "Ask anything..." into message accent-[#5c8aff] bg-[#171717] h-5 px-3
    meta "Build · tricks-1 · ~/todo-tui"
card variant-dark p-2 border-rounded
    title "Revenue"
    content "$1,240" --bold
    footer "vs last month"
message reply variant-ai px-2
statusbar left "~/todo-tui" right "ctrl+p commands" bg-[#111111] px-2
```

| Family | Props | Meaning |
|---|---|---|
| Size | `w-<pct>` `w-full` `h-<lines>` `h-full` | width percent 1-100, height in lines |
| Spacing | `p-N` `px-N` `py-N` `m-N` `mx-N` `my-N` | padding inside the background, margin outside; N >= 0 |
| Colour | `bg-<name>` `bg-[#hex]` `text-<name>` `text-[#hex]` `border-<color>` `border-[#hex]` | background, text and border colour |
| Border | `border` `border-rounded` `border-double` `border-thick` | border kind (`border` alone is normal) |
| Variant | `variant-dark` `variant-light` `variant-minimal` | panel look; message takes `variant-user`/`variant-ai` |
| Flags | `--left` `--right` `--center` `--bold` `--dim` | side/alignment and text style |
| Accent | `accent-<name>` `accent-[#hex]` | prompt/message/chat accent bar |
| Dot | `dot-<name>` `dot-[#hex]` | sidebar item status dot |

Rules, all compile errors with a Fix:

- One prop per family per line: `w-30 w-40`, `px-2 px-3` and
  `--left --right` are errors. `p-2 px-3` is fine (`px` wins
  horizontally, `py` vertically; same for `m`/`mx`/`my`), and
  a border kind plus `border-<color>` combine:
  `border-rounded border-[#333333]`.
- Unknown props are errors listing the props that component
  takes. Values are validated: `w-` runs 1-100, hex is
  exactly 6 digits, spacing is never negative.
- Props only live in component prop position. `x = w-30` and
  `x = --right` are errors; subtraction keeps its spaces
  (`a - b`, and `a-b` still subtracts).
- Which props a component takes depends on the component
  (a statusbar has no `h-`, a section only takes
  `text-`/`--bold`/`--dim`/`--center`); the error lists them.

Padding sits inside the background, margin outside it.
Variants supply defaults only: explicit `bg-`/`text-`/
`border-`/padding props override them. `variant-dark` is a
near-black panel, `variant-light` near-white with black text,
`variant-minimal` no panel and no border. High-level
components carry proper defaults (sidebar `px-2 py-1`,
prompt/chat/statusbar/message `px-2`, card `px-2 py-1`), and
copy-in components (`tiki add @tui/sidebar`, components.md)
carry their defaults in your project's `components/` folder.

Old primitives keep their old tails, unchanged — `box width
30 bg blue`, `text "hi" in red bold`, `sidebar right width 30
bg #111111` all still work. Mixing old tails and utility
props on one line is an error: pick one system per line.

`input`/`textarea`/`prompt` words are a dim placeholder
while empty, replaced by typed text.
