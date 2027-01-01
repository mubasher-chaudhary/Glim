<p align="center"><img src="assets/logo-dark.png" alt="Tricks" width="300"></p>

# Changelog

All notable changes to Tricks. Tricks was built phase by phase, each
phase tested on real Windows before the next began. Phases 1 and 2
shipped together, which is why five tags cover the first six
phases; v0.1.0 completed all seven, and v0.2.0 renames Glim to Tricks.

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
