# AGENTS.md — working in the Tricks repository

You are an AI coding agent in the Tricks language repository.
Tricks is a human-first, CLI-first language (`.trx` files) that
transpiles to Go, created by Mubashir Chaudhary.

## Read first

1. `llms-full.txt` — the complete language manual. Load it before
   writing or reviewing any Tricks code. It is the source of truth
   for what syntax exists.
2. `docs/grammar.md` — normative grammar and strictness rules.
3. `docs/spec-v1.1.md` — design spec and phase notes.
4. `docs/cookbook/` — complete working example apps.

## Rules

- **Never invent syntax.** If a phrase is not in `llms-full.txt` or
  `docs/grammar.md`, it does not exist. Known non-features: no
  database/auth/crypto, no power operator, `use go` not implemented,
  no CLI command/flag framework yet, channels unbuffered.
  TUI exists as the Official `tui` library (`tiki install tui`,
  then `use tui`); web likewise (`tiki install web`).
- Tricks code style: 4-space indent, `--` comments, lower-case
  keywords, Capitalised group fields, 1-based indexing, single `=`
  for comparison, no call parentheses, no automatic conversion.
- Every `.trx` example you add or change must be verified:
  `tricks check <target>` passes, and runnable examples actually run
  (interactive ones with piped stdin). Persistence examples must run
  twice to prove save/load.
- Compiler changes (Go, in `internal/`) need tests. Run the full
  suite before finishing: `go test ./...` and `go vet ./...`.
  Do not break existing examples in `examples/`.
- Errors follow Where/What/Fix: file, line, caret, plain-words
  problem, concrete fix. Keep that style in any new diagnostic.
- Docs must never describe behaviour the compiler does not enforce.
  If spec and compiler disagree, that is a bug in one of them —
  flag it, fix the wrong side, add a test.
- New cookbook recipes go in `docs/cookbook/` with complete source
  (also under `examples/`), run commands, real captured output,
  and common mistakes.

## Layout

```text
cmd/tricks/        CLI entry point
internal/lexer/    tokens
internal/parser/   grammar -> AST
internal/checker/  strict types and rules
internal/codegen/  AST -> Go
internal/runner/   compile cache, projects, upgrade, doctor
internal/format/   tricks format
internal/lsp/      language server
editors/vscode/    VS Code extension
examples/          verified example programs
docs/              spec, grammar, cookbook, docs site
ai/                AI Knowledge Pack
llms.txt           AI entry point
llms-full.txt      complete AI manual (single file)
```

## Useful commands

```text
go build -o /tmp/tricks ./cmd/tricks
/tmp/tricks check examples/bank
printf '1\n5\n' | /tmp/tricks run examples/bank/main.trx
/tmp/tricks test examples/todo
go test ./...
```

Commit style: `area: short summary`, e.g.
`examples: TRICKS BANK CLI banking app`,
`strictness: formal grammar, ambiguity audit fixes`.
