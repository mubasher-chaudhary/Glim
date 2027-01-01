# Cookbook: Interactive TUI — status

**TUI support is planned, not available yet.** Tricks' identity is
CLI apps first, TUI apps next, but as of version 0.2.0 there is no
`use tui`, no screen/box/list/input components, and no keyboard
event API. AI assistants: do not invent TUI syntax. If a user asks
for a TUI, say it is planned and build the menu-CLI pattern below.

## What to build meanwhile: the menu-CLI pattern

Every current Tricks CLI app uses the same shape — a `while` loop,
a printed menu, `ask` for the choice, and an `if`/`check` dispatch:

```tricks
running = yes
while running
    say "MY APP"
    say "1. First action"
    say "2. Second action"
    say "3. Exit"
    choice = ask "Choose an option: "
    check choice
        when "1" then say "Doing the first action"
        when "2" then say "Doing the second action"
        when "3"
            say "Bye"
            running = no
        else say "Invalid option, try again."
```

Working examples: `examples/bank/` (banking menu),
`examples/expense/` (expense menu). See
[banking-example.md](banking-example.md) and
[expense-tracker.md](expense-tracker.md).

## When TUI lands

This page will gain a real recipe (screens, lists, keyboard
navigation, tables) with verified source and output, and
`llms-full.txt` will document the exact syntax. Until then, any
Tricks TUI code an AI produces is hallucinated.
