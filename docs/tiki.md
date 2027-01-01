# Tiki — the Tricks package manager

Tiki is to Tricks what pip is to Python: it installs libraries
into a project, pins exact versions, and verifies them by
checksum. The design goal is a stable system with no shortcuts:
the core language stays small and strict, and everything else —
web, TUI, CLI helpers, and libraries people write themselves —
lives in libraries with their own documentation.

Phase 1 (this document) covers **pure-Tricks libraries**:
libraries written in Tricks itself. Phase 2 adds a central
registry. Phase 3 adds native Go-backed libraries, which is how
`web`, `tui` and `cli` become separate official libraries
instead of compiler built-ins.

## Using a library

```text
tricks new bank-app
cd bank-app
tricks tiki install greet
```

Then write `use greet` at the top of a file and call its tasks
like your own:

```tricks
use greet

say greet "Mubashir"
```

`use <lib>` loads the library's declarations (tasks, groups,
methods, `keep` constants) into your program's scope, exactly
like a sibling `.trx` file. There is no namespace prefix in
Phase 1, so names must not collide: if your project and a
library both define a task called `greet`, the compiler error
names both files and tells you to rename one.

Built-in module names are reserved and can never be a library:
`web`, `files`, `json`, `http`, `time`, `math`, `env`, `text`,
`go`. `use web` always means the built-in.

If a program uses a library that is not installed, every
command (`run`, `check`, `test`, `build`, the editor) fails
with the same friendly error:

```text
Oops — problem in main.trx on line 1:
    use greet
    ^
This program uses the library greet, but it is not installed in this project.
Fix: Install it with: tricks tiki install greet
```

## Commands

Tiki ships inside the `tricks` program as `tricks tiki ...`.
The standalone `tiki` command installed beside `tricks` is the
same tool; `tiki install greet` and `tricks tiki install greet`
are identical.

| Command | What it does |
| :--- | :--- |
| `tricks tiki install <lib>` | Install one library (see sources below) |
| `tricks tiki install` | Reproduce the project: install everything in `tricks.lock`, verified by checksum; with no lock, everything in the `needs` lines |
| `tricks tiki list` | List installed libraries with versions and sources |
| `tricks tiki remove <lib>` | Remove the library, its lock entry and its `needs` line |
| `tricks tiki info <lib>` | Show a library's version, description, entry and lock state |

Installing never runs code. A library is data — `.trx`
declarations and docs — until a program uses it. Tiki rejects
libraries containing anything executable (`.exe`, `.dll`,
`.so`, `.dylib`, `.bat`, `.cmd`, `.ps1`, `.sh`, `.com`, `.msi`,
`.scr`), links, or more than 500 files / 10 MiB total / 2 MiB
per file.

## Where libraries come from (Phase 1 sources)

| You type | Meaning |
| :--- | :--- |
| `tricks tiki install greet` | The `needs` source if recorded, else the user cache, else a bundled official library |
| `tricks tiki install greet@1.2.0` | Exactly version 1.2.0 |
| `tricks tiki install greet@^1.2` | Newest cached/bundled version `>=1.2.0, <2.0.0` |
| `tricks tiki install owner/greet` | GitHub repository `owner/greet`, default branch |
| `tricks tiki install owner/greet@1.2.0` | GitHub repository at tag `v1.2.0` (or `1.2.0`) |
| `tricks tiki install https://github.com/owner/greet` | Same, as a URL |
| `tricks tiki install ../libs/greet` | A local folder |

GitHub libraries are fetched as a zip of the repository at the
requested ref, extracted with path-traversal protection, and
validated before anything is written into the project.

Bundled official libraries ship in a `libs/` folder beside the
`tricks` program (or wherever `TRICKS_LIBS` points). In this
repository they live in `libs/` — `libs/greet` is the first.

## Project files

Installing writes three things, all inside the project so it is
self-contained and reproducible:

```text
bank-app/
├── main.trx
├── tricks.info      <- gains a needs line per library
├── tricks.lock      <- exact versions + SHA-256 checksums
└── tiki_libs/
    └── greet/       <- the installed library, byte for byte
```

`tricks.info` records dependencies as `needs` lines:

```text
name "bank-app"
version "0.1.0"
tricks "0.2.0"
entry "main.trx"
needs greet "1.0.0"
needs helper "^1.2" from "owner/helper"
```

`tricks.lock` pins what was actually installed:

```text
-- tricks.lock — exact library versions and checksums.
-- Written by Tiki. Do not edit by hand; run tricks tiki install.
lib greet "1.0.0" from "bundled:greet" checksum "bc43b461090d49859932ca00fcacc2c23ccb4ea9d5c4a73587840250faafbd11"
```

Rules that keep installs stable:

- **No silent upgrades.** `tricks tiki install greet` when
  greet 1.0.0 is locked keeps 1.0.0. Only an explicit version
  (`greet@1.1.0`) changes the lock.
- **Reinstall is a no-op.** Already installed and checksum-clean
  means "already installed", no writes.
- **Checksum is law.** If an installed library's contents no
  longer match `tricks.lock` — edited, tampered, or a source
  that changed under the same version — that is a hard error
  naming the fix, never a silent update. This is checked at
  install time and every time the program is loaded.
- **User cache.** Every installed library is also kept in
  `<user cache>/Tricks/tiki/<name>/<version>-<checksum>/`, so
  reinstalls and new projects are fast and work offline.

Commit `tricks.info` and `tricks.lock`. `tiki_libs/` can be
committed or rebuilt with `tricks tiki install`; either way the
lock guarantees the same bytes.

## Writing a library

A library is a folder:

```text
greet/
├── tricks.info
├── greet.trx        <- entry: tasks, groups, keep constants
├── README.md
└── docs/
    └── greet.md     <- the library's own reference
```

Its `tricks.info`:

```text
name "greet"
version "1.0.0"
tricks "0.2.0"
entry "greet.trx"
description "Friendly greetings for CLI apps."
```

Rules:

- The name is small letters, numbers and `_`, starting with a
  letter, and never a reserved built-in name.
- The version is semantic: `x.y.z`. Breaking changes raise the
  major version; `^1.2` promises compatibility within 1.x.
- Library files hold declarations only (tasks, groups, methods,
  `keep` constants, `use` lines) — the same rule as sibling
  files. Top-level statements that run are an error.
- A library may `use` built-in modules and other installed
  libraries, and may declare its own `needs` lines; Tiki
  installs those too, with cycle detection.
- Every library ships its own docs, FastAPI-style: a README
  with install + first example, and a reference under `docs/`
  covering every public task, group and constant. AI assistants
  read these the same way people do.
- Publish by putting the folder in a GitHub repository (the
  repository root is the library root) and tagging releases
  `v1.0.0`, `v1.1.0`, …

`libs/greet` in this repository is the reference example, and
`examples/tiki-demo` is a project that uses it.

## Registry index format (Phase 2, designed now)

Phase 2 adds a central index so `tricks tiki install greet`
resolves without a source. The index is one JSON document,
additive to everything above:

```json
{
  "version": 1,
  "libraries": [
    {
      "name": "greet",
      "description": "Friendly greetings for CLI apps.",
      "repo": "mubashir/greet",
      "versions": ["1.0.0", "1.1.0"]
    }
  ]
}
```

Resolution order stays: `needs` source, lock, cache, bundled,
then registry. The lock file format does not change; a
registry install records the repository as its source, so a
locked project keeps reproducing even if the index moves.

## Roadmap

- **Phase 1 (done):** pure-Tricks libraries, local/GitHub/
  cache/bundled sources, `needs` + `tricks.lock`, checksums,
  `use <lib>`, official `libs/greet`.
- **Phase 2:** central registry index, search, publish flow,
  signed index.
- **Phase 3:** native Go-backed libraries behind an official
  bridge, so `web`, `tui` and `cli` ship as separate official
  libraries with their own docs and versions, and the compiler
  core stays small and strict.
