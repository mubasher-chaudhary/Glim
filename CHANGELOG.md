<p align="center"><img src="assets/logo-dark.png" alt="Glim" width="300"></p>

# Changelog

All notable changes to Glim. Glim was built phase by phase, each
phase tested on real Windows before the next began. Phases 1 and 2
shipped together, which is why five tags cover the first six
phases; v0.1.0 completes all seven.

## v0.1.0 — Phase 7: Release

- Branding everywhere: fox logo and icon assets in `assets/`
  (light/dark lockups, app icons, multi-size `.ico`, social
  preview), README header, installer icon and wizard images,
  VS Code extension icon, docs site logo and favicon.
- `glim upgrade [--check]`: checks GitHub for the newest release;
  on Windows downloads and starts the installer.
- `glim doctor`: plain-words install self-check (version, Go,
  PATH, cache) for new users and bug reports.
- Uninstall polish: PATH entry removed, optional cache-folder
  cleanup prompt, branded uninstall entry; a pre-existing system
  Go is never touched.
- Docs site: `docs/index.html`, a single-page dark-brand tour
  (install, language, web, CLI, editor, FAQ) ready for GitHub
  Pages, plus `docs/code-signing.md`.
- Code signing preparation: the release workflow signs
  `glim.exe` and the installer when certificate secrets exist and
  skips cleanly otherwise; the `.vsix` ships as a release asset.
  Signing itself still needs a paid certificate, so SmartScreen
  warns for now.

## v0.0.5 — Phase 6: Editor tools

- `glim format [--check]`: canonical 4-space formatting,
  idempotent, comments and strings preserved, refuses files that
  do not parse.
- `glim lsp`: language server with live diagnostics (same checker
  and friendly messages as `glim check`), completion, hover,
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
- Multiple files per program, `glim.info`, and the project
  commands `glim new`, `glim build` (standalone `.exe`) and
  `glim test`. File-based to-do app example.

## v0.0.2 — Phase 3: Core language

- Strict type checker with line-and-fix errors, decisions
  (`if`/`else`, `check`/`when`), loops (`repeat`, `for`, `while`),
  1-based lists and maps.
- `glim check` and `glim show-go`.

## v0.0.1 — Phases 1+2: Install and first run

- Per-user Windows installer (Inno Setup): PATH setup, Go
  check-or-download, no admin needed. `glim -v` / `glim --version`.
- Lexer, parser and Go generator for `say`, variables and math;
  `glim run` with compile-cache reuse so repeat runs are fast.
