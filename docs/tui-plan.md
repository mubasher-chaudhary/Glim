# TUI Official Library — Plan

Status: basic version built (v0.9.0, tui lib 1.0.0) — screen,
title, text, box, row/column, list, input, confirm, table,
footer/status, progress, spinner, events. Later phases below
(forms, modal, themes, mouse) remain planned. Install is
simple: `tiki install tui` (official library, no flags).
Standard Library stays built-in; TUI is an Official Library like
web. Backend under the hood: Bubble Tea (Go), hidden behind
Tricks syntax. The user never writes Go, never sees Bubble Tea
concepts unless they read the lib docs.

## Design principles

1. Simple, short, easy — like web. A hello TUI in <= 8 lines.
2. English phrases, strict rules. No ambiguity: every component
   has one shape, invalid use is a checker error with a Fix.
3. Components, not raw terminal control. Users compose boxes,
   lists, inputs, tables — they do not manage escape codes,
   alternate screen, or resize events by hand.
4. State is plain Tricks values. When state changes, the screen
   redraws. No manual render calls.
5. Keyboard first, mouse optional later. Every interactive
   component works with arrows + enter + esc + q.
6. AI-writable: complete manual in llms-full.txt, cookbook
   recipes, every example compile-checked.

## Syntax sketch (to confirm with owner before building)

```tricks
use tui

screen "Todo"
    title "My Todos"
    list todos
    input "Add a todo" into new_todo
    footer "enter add · q quit"

on key "enter"
    add new_todo to todos

start screen
```

Open syntax questions for owner:
- `screen` block vs `app` block naming.
- Event shape: `on key "enter"`, `on select item`, `on submit`.
- Layout words: `row`, `column`, `box`, sizes in percent or
  fixed lines.
- Styling words: `in red bold` (shared with cli lib) vs
  `style` block.

## Phases

### TUI Phase 1 — Screen and text
- `use tui`, screen block, title/text/footer, box, row/column
  layout, borders, colors/bold, resize handling, q/esc quit,
  alternate screen enter/exit cleanly on crash.
- Done-test: hello dashboard with title, two boxes side by
  side, footer; resize terminal, layout adapts; q exits and
  terminal is restored.

### TUI Phase 2 — Interactive components
- list (arrows, enter select, scroll), input (text entry,
  submit), confirm (yes/no), choose (single select menu),
  checkbox list (multi select).
- Events: on key, on select, on submit.
- Done-test: todo TUI — list + input, add with enter, delete
  with d, quit with q.

### TUI Phase 3 — Data components
- table (columns, rows, sorting by key, scroll), progress bar,
  spinner, status bar, tabs, scrollable text/log view.
- Done-test: system dashboard — table of tasks, progress bar
  updating in background, tabs switching with tab key.

### TUI Phase 4 — Forms and polish
- form component (multiple inputs, validation messages),
  modal/dialog, toast/notification, themes (dark default,
  plain sharp dev style like the website), mouse click support.
- Done-test: settings form app with validation + modal confirm.

### TUI Phase 5 — Templates and cookbook
- `tricks new --template tui`, cookbook recipes (todo,
  dashboard, file browser, chat UI, music player), docs site
  page, llms-full.txt complete TUI manual.
- Done-test: fresh template project runs; AI given only
  llms-full.txt writes a working todo TUI.

## Components list (target)

Layout: screen, box, row, column, divider, spacer.
Text: title, text, footer, status bar, badge.
Input: input, textarea, confirm, choose, checkbox list, form.
Data: list, table, progress, spinner, log view, tabs.
Overlay: modal, toast, help overlay (? key shows keybindings).

## Technical notes

- Native official library like web: libs/tui with api.trx +
  go/ package wrapping Bubble Tea + Lip Gloss. External Go
  dependencies: native libs currently allow stdlib-only
  imports — this must be extended for official libs with
  vendored/pinned deps, checksum-locked, no network at build.
  Decide vendoring approach in Phase 1 spike.
- Generated code registers components + event handlers with
  the lib runtime, like web routes. State locking rules reuse
  the web shared-state model.
- Windows first: Windows Terminal + legacy console behaviour,
  ANSI support detection, clean exit restoring terminal.
- Testing: headless render tests (render to string buffer,
  assert layout), key-event simulation tests, owner Windows
  test gates each phase.

## Risks

- Bubble Tea dependency vendoring size and build time.
- Terminal differences (Windows Terminal vs cmd vs PowerShell).
- Syntax design must stay strict; events are the hard part.
- Focus management when multiple inputs exist (Phase 4).
