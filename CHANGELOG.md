<p align="center"><img src="assets/logo-dark.png" alt="Tricks" width="300"></p>

# Changelog

All notable changes to Tricks. Tricks was built phase by phase, each
phase tested on real Windows before the next began. Phases 1 and 2
shipped together, which is why five tags cover the first six
phases; v0.1.0 completed all seven, and v0.2.0 renames Glim to Tricks.

## v0.11.0 — TUI utility props and copy-in components (library 1.3.33)

One planned batch, one Tricks release. The tui library version
rose by one patch per component during the batch (1.3.23 to
1.3.33; history in libs/tui/docs/components.md). The surface
syntax is the owner-approved system: Tailwind-style utility
props plus shadcn-style copy-in components.

- Utility props, one system, any order:
  `sidebar --right w-30 py-2 px-3 bg-[#111111]`. Size
  `w-<pct>`/`w-full`/`h-<lines>`/`h-full`, spacing
  `p/px/py/m/mx/my-N`, colours `bg-`/`text-`/`border-` by name
  or `[#hex]`, `border`/`border-rounded`/`border-double`/
  `border-thick`, `variant-dark`/`variant-light`/
  `variant-minimal`, flags `--left`/`--right`/`--center`/
  `--bold`/`--dim`, `accent-[#hex]` for prompt/message/chat,
  `dot-green` for sidebar items. Duplicate prop family,
  unknown prop (listing what the component takes), bad values
  (width 1-100, 6-digit hex, spacing >= 0) and props outside
  component lines are strict errors with a Fix. Old primitives
  keep their old tails unchanged (`box width 30 bg blue`);
  mixing old tails and utility props on one line is an error.
- Copy-in components: `tiki add @tui/sidebar` copies the
  component source into `components/sidebar.trx`; you own and
  edit it, `use sidebar` loads it. Numbered presets too
  (`tiki add @tui/sidebar-01`, `use sidebar-01`). Refuses to
  overwrite without `--force`. Bundled offline (the installer
  ships `components/`) and fetched from the registry's new
  components section with checksum verification. The copied
  file is a `component` declaration with `prop` defaults and
  default content; a usage prop overrides a default of the
  same family, default content applies when the usage writes
  none. Official sources: sidebar, prompt, message, card,
  statusbar plus presets sidebar-01/02, prompt-01/02,
  message-01, card-01/02, statusbar-01.
- `sidebar`/`section`/`item` (1.3.24, props/defaults 1.3.29):
  full-height side panel, built-in padding (`px-2 py-1`) and
  section spacing, right-aligned item values, status dots,
  live words, variant/border/text styling.
- `prompt`/`meta` (1.3.25, 1.3.30): the OpenCode input box —
  accent bar, inner padding, dim placeholder that disappears
  on typing, optional meta line inside, `h-`/`accent-`/`bg-`
  props, enter submits, shift+enter/alt+enter newline where
  the terminal reports it.
- `chat` (1.3.26) kept for scrolling message lists (`user: `
  dark accent-bar blocks, `ai: ` plain padded, follow-bottom
  scrolling), now with utility props.
- `message` (1.3.31, new): one message, `variant-user` dark
  accent block or `variant-ai` plain padded; supersedes the
  chat prefix convention for single messages.
- `card` (1.3.32, new): `title`/`content`/`footer` panel,
  `variant-dark`/`variant-light`/`variant-minimal`, built-in
  spacing and padding, footer pins at a fixed height.
- `statusbar` (1.3.33): left/right pinned apart, muted,
  padded, pinned to the bottom row at the top level.
- Input placeholder behaviour (1.3.28): `input "Add a todo"`
  words are a dim placeholder while empty, replaced by typed
  text (before: a staying `label: ` prefix); `textarea` the
  same inside its body. `confirm` keeps its question label.
- Borderless-box exactness is unchanged: title/text/log inside
  `no border` cards get no forced padding. Example:
  examples/tui-chat rewritten in utility syntax with copied
  preset components, cookbook recipe updated.

## v0.10.0 — TUI feature batch (library 1.3.22)

One planned batch, one Tricks release. The tui library version
rose by one patch per feature during the batch (1.3.1 to
1.3.22; history in libs/tui/docs/components.md):

- Components: `choose` menu, `checkboxes`, `textarea`,
  `tabs`/`tab`, `modal ... when`, `toast`, `form`, `log`,
  `divider`, `spacer`, `badge`.
- List search with `/`, table sorting with `s`, progress
  percent text, live title/text/footer/status/badge.
- Styling, Bubble Tea / Lip Gloss grade: hex colours
  (`in #ff8800`, `bg #171717`), box `padding`/`margin`,
  `align left|center|right`, `border rounded|double|thick`,
  `theme dark|light|plain`, consistent focus ring.
- Mouse click focus/select and scroll wheel, `?` help
  overlay. Examples: tui-form, tui-tabs, sidebar in hex.

## v0.9.5 — TUI borderless cards and full height

- TUI library 1.3.0: `box "" width 25 height full bg gray
  no border` — a borderless card with no border characters,
  no title and no interior padding, so the background fills
  the whole rectangle edge to edge. `height full` fills the
  available height. Together they make a pure sidebar layout
  (dark gray 25 percent, black rest, full height, no gaps)
  in a few lines; `black` joins the colour list.
- Strict errors: `no border` only on box, last after `bg`;
  a non-empty title or an `in` colour with `no border` is a
  checker error; `width full` is rejected (only height can
  be full). New example: `examples/tui-sidebar/`.

## v0.9.4 — TUI exact widths, optional screen name, card colours

- TUI library 1.2.0: row widths are exact when every card has
  one — `box "Left" width 20` beside `box "Right" width 30`
  uses 50 percent and leaves the rest empty, instead of the
  last card taking all remaining space. Cards without a width
  still share the remainder equally.
- The screen name is optional (`screen` alone) and is never
  displayed; it is the app/window title only. Use `title` for
  a visible heading, or neither for none. `footer` was and
  stays optional.
- Cards take colours: `box "Left" width 20 in cyan bg blue`
  colours border and heading with `in`, fills the interior
  with `bg`. Order is size, then `in`, then `bg`, each
  optional; only box takes `bg`.

## v0.9.3 — TUI card width and height

- TUI library 1.1.0: cards take a size, width first, then
  height, each optional: `box "Left" width 30` beside
  `box "Right" width 70 height 10`. Width is a percent of the
  available width; cards without a width share the remainder
  equally, and a row with no widths still splits equally.
  Height is total card lines including the border; content
  pads inside the card or clips to fit. Invalid sizes (width
  outside 1-100, row widths over 100, height under 3, a
  non-number) are checker errors with a fix. Only box takes a
  size.

## v0.9.2 — TUI input visibility and layout fix

- TUI library 1.0.1: the first input now starts focused, so
  typing works immediately instead of going nowhere while an
  empty list held focus. Typed text is always bright white
  with a visible block cursor and a focus marker.
- Empty lists show "(nothing yet)" and components stack
  compactly from the top, footer pinned to the bottom. The
  tui template no longer adds blank todos on empty enter.
- `box` documented as the card component (bordered, titled,
  padded).

## v0.9.1 — TUI vendor bundle fix

- Installer now includes the vendored Bubble Tea dependencies
  for the TUI library (v0.9.0 installer missed them).

## v0.9.0 — TUI Official Library

- New Official Library `tui` 1.0.0: full-screen terminal apps
  in plain words. Simple install: `tiki install tui`, then
  `use tui`, one `screen` block, `start screen`.
- 10 components: screen, title, text, box, row/column layout,
  list, input, confirm, table, footer/status — plus progress
  bar and spinner. Events: `on key`, `on select`, `on submit`.
  Tab moves focus, arrows move, q/esc quit, terminal restored.
- Bubble Tea v2 under the hood, vendored into the library and
  checksum-locked: builds run fully offline, no network.
- `tricks new --template tui`, examples hello-tui, tui-todo
  and tui-dashboard, own docs in `libs/tui/docs/`.
- Native libraries may now vendor Go dependencies (validated,
  checksum-covered); library size caps raised for vendored
  trees. Installer Go pin raised to 1.24.2.

## v0.8.0 — Web docs UI: Swagger layout, Tricks design

- `/docs` rebuilt: FastAPI Swagger layout (title with version
  and OAS3 badges, method rows, Parameters with Try it out,
  Request body, Execute, Server response, Responses table)
  in the Tricks landing-page design (black, white, sharp,
  monospace).
- Web library 1.2.0.

## v0.7.2 — Tiki version constraint fix

- `tiki install web` now honours the exact version in
  `tricks.info`: a cached older library can no longer shadow
  the requested one, and the needs line is never rewritten
  silently.
- If only a non-matching version is available offline, install
  fails with a clear needed-vs-available message.

## v0.7.1 — Web docs UI redesign

- `/docs` redesigned in the plain sharp dev style: monospace,
  sharp corners, thin borders, no gradients or animations,
  dark mode.
- Try it out on every route: fill required fields, send the
  request, see request and response — FastAPI style.
- Web library 1.1.0.

## v0.7.0 — Phase B: Web Official Library

- `web` is now an Official Library: `tiki install web` (simple
  command, no flags), own docs, own version.
- FastAPI-style automatic `/docs` page and `/openapi.json` in
  every app.
- `tricks new --template web` scaffolds a hello API.
- Route syntax unchanged; existing programs only add the
  install step.

## v0.6.0 — Phase A: Standard Library

- `uuid` is Standard Library: `use uuid` works with no install.
  Built-in libraries cannot be installed or removed.
- `docs/stdlib.md` defines Standard Library vs Official
  Libraries.
- Native bridge example renamed to `stamp`.

## v0.5.1 — Windows checksum fix

- Pin LF line endings for library files so registry checksums
  match on Windows checkouts.

## v0.5.0 — Tiki Phase 3: Native bridge

- Native libraries: Tricks declarations in `api.trx`, Go
  implementation in `go/`, type-checked signatures.
- Third-party native libraries require explicit
  `--allow-native` consent; lock file records it.
- `uuid` proof library (moved to Standard Library in v0.6.0).

## v0.4.0 — Tiki Phase 2: Registry

- Registry index, `tiki search`, `tiki update`,
  `tiki check-lib` for publishing via pull request.
- Install by name, version selection (exact, caret, prerelease
  only when asked), offline registry cache.

## v0.3.0 — Tiki Phase 1: Package manager

- `tiki install/list/remove/info`, project-local `tiki_libs/`,
  `tricks.lock` with exact versions and SHA-256 checksums.
- Local folder, GitHub and bundled library sources; `greet`
  example library.
- `tricks run` executes inside the project folder.

## v0.2.0 — Renamed to Tricks, CLI-first

- The language is now **Tricks** (formerly Glim): the command is
  `tricks`, source files end in `.trx`, projects use `tricks.info`,
  and the installer, VS Code extension and docs carry the new name.
- Positioning: a human-first, CLI-first language for building CLI
  apps in simple English, compiling to fast native programs with Go
  under the hood.
- Uninstall the old Glim before installing Tricks; they install
  side by side otherwise.

## v0.1.0 — Phase 7: Release

- Branding everywhere: fox logo and icon assets in `assets/`
  (light/dark lockups, app icons, multi-size `.ico`, social
  preview), README header, installer icon and wizard images,
  VS Code extension icon, docs site logo and favicon.
- `tricks upgrade [--check]`: checks GitHub for the newest release;
  on Windows downloads and starts the installer.
- `tricks doctor`: plain-words install self-check (version, Go,
  PATH, cache) for new users and bug reports.
- Uninstall polish: PATH entry removed, optional cache-folder
  cleanup prompt, branded uninstall entry; a pre-existing system
  Go is never touched.
- Docs site: `docs/index.html`, a single-page dark-brand tour
  (install, language, web, CLI, editor, FAQ) ready for GitHub
  Pages, plus `docs/code-signing.md`.
- Code signing preparation: the release workflow signs
  `tricks.exe` and the installer when certificate secrets exist and
  skips cleanly otherwise; the `.vsix` ships as a release asset.
  Signing itself still needs a paid certificate, so SmartScreen
  warns for now.

## v0.0.5 — Phase 6: Editor tools

- `tricks format [--check]`: canonical 4-space formatting,
  idempotent, comments and strings preserved, refuses files that
  do not parse.
- `tricks lsp`: language server with live diagnostics (same checker
  and friendly messages as `tricks check`), completion, hover,
  formatting and quick fixes.
- VS Code extension in `editors/vscode` (no npm dependencies):
  syntax highlighting plus errors while typing. Install the
  packaged `.vsix` with `code --install-extension`.

## v0.0.4 — Phase 5: Web and concurrency

- `use web` routes (`get`/`post`/`put`/`patch`/`delete`),
  `needs` inputs with automatic 400 answers, `give` responses
  with status codes, `fail 404`, `param`/`query`/`header`/`body`,
  `before every request`, static folders, `start 8080`.
- `background`, `together` and typed channels, with shared
  values locked automatically in the generated Go.
- Todo API example, load-tested with 200 concurrent posts and
  reads against a race-detector build: no lost todos, no
  duplicate ids, no data races.

## v0.0.3 — Phase 4: Full programs

- Tasks (`to` … `give`), groups (`a User has`) with methods,
  failures (`fail`, `try`/`catch`, `or else`) that the checker
  requires you to handle, `ask`, and conversions.
- Standard modules: `files`, `json`, `http`, `time`, `math`,
  `env`, `text`.
- Multiple files per program, `tricks.info`, and the project
  commands `tricks new`, `tricks build` (standalone `.exe`) and
  `tricks test`. File-based to-do app example.

## v0.0.2 — Phase 3: Core language

- Strict type checker with line-and-fix errors, decisions
  (`if`/`else`, `check`/`when`), loops (`repeat`, `for`, `while`),
  1-based lists and maps.
- `tricks check` and `tricks show-go`.

## v0.0.1 — Phases 1+2: Install and first run

- Per-user Windows installer (Inno Setup): PATH setup, Go
  check-or-download, no admin needed. `tricks -v` / `tricks --version`.
- Lexer, parser and Go generator for `say`, variables and math;
  `tricks run` with compile-cache reuse so repeat runs are fast.
