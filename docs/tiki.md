# Tiki — the Tricks package manager

Tiki is to Tricks what pip is to Python: it installs libraries
into a project, pins exact versions, and verifies them by
checksum. The design goal is a stable system with no shortcuts:
the core language stays small and strict, and everything else —
web, TUI, CLI helpers, and libraries people write themselves —
lives in libraries with their own documentation.

The architecture rule (Phase A): the **Standard Library**
(files, json, http, time, math, env, text, uuid — see
[stdlib.md](stdlib.md)) ships with the language by default,
versioned with it, and is never installed. **Official
Libraries** (web, cli, tui, gui, database) are big frameworks
installed through Tiki when wanted, each with its own docs
and version, like `pip install fastapi`.

Phase 1 covers **pure-Tricks libraries**: libraries written in
Tricks itself. Phase 2 adds the central registry, so libraries
install by name, pip-style. Phase 3 adds **native libraries**:
Tricks declarations in `api.trx` implemented by a Go package,
behind explicit install consent. Phase B used that bridge to
extract `web` as the first big Official Library:
`tiki install web`, its own docs in `libs/web/docs/`, and
automatic FastAPI-style API documentation at `/docs` in every
app. `cli` and `tui` follow the same path.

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

Standard library names are reserved and can never be a
library: `files`, `json`, `http`, `time`, `math`, `env`,
`text`, `uuid`, `go`. They are never installed:
`tiki install uuid` refuses and points at `use uuid`.
Official Library names (`web`, `tui`) belong to the official
libraries only: a third-party folder calling itself `web` or
`tui` refuses to install under that name, so `use web` and
`use tui` always mean the official libraries.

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
| `tricks tiki install <lib>` | Install one library by name (see sources below). Official libraries (`tiki install web`) need no flag; a third-party native library also needs `--allow-native` |
| `tricks tiki install` | Reproduce the project: install everything in `tricks.lock`, verified by checksum; with no lock, everything in the `needs` lines. Never consults the registry when the lock and cache suffice |
| `tricks tiki search <word>` | Search the registry by name, description and keywords |
| `tricks tiki list` | List installed libraries with versions and sources |
| `tricks tiki update [lib]` | Move installed libraries to the newest stable registry version; prints old -> new, or "already the latest" |
| `tricks tiki remove <lib>` | Remove the library, its lock entry and its `needs` line |
| `tricks tiki info <lib>` | Show a library's version, description, entry and lock state; for a library that is not installed, what the registry knows (versions, source, docs) |
| `tricks tiki check-lib [folder]` | Validate a library for publishing and print its registry entry |
| `tricks tiki add @tui/<component>` | Copy a TUI component's source into `components/<component>.trx` to own and edit (numbered presets like `@tui/sidebar-01` too); refuses to overwrite without `--force` |

`--refresh` on install/search/info/update forces a fresh
registry index instead of the cached one. `--allow-native`
on install/update is the explicit consent a third-party
native library needs (see Native libraries). Official
Libraries never need it: `tiki install web` is the whole
command.

Installing never runs code — not even for a native library,
whose Go source is only parsed and checked at install time.
A pure library is data — `.trx` declarations and docs — until
a program uses it; a native library's Go code runs later,
with your program, which is why it needs consent. Tiki rejects
libraries containing anything executable (`.exe`, `.dll`,
`.so`, `.dylib`, `.bat`, `.cmd`, `.ps1`, `.sh`, `.com`, `.msi`,
`.scr`), links, or more than 500 files / 10 MiB total / 2 MiB
per file.

## Where libraries come from

A bare name resolves in this order, first hit wins:

1. the `needs` source recorded in `tricks.info`
2. the lock (a locked version stays; reinstall is a no-op)
3. the user cache
4. a bundled official library
5. the **registry** — the central index, fetched over https

| You type | Meaning |
| :--- | :--- |
| `tricks tiki install greet` | Resolve `greet` by the order above; from the registry, the newest stable version |
| `tricks tiki install greet@1.2.0` | Exactly version 1.2.0 |
| `tricks tiki install greet@^1.2` | Newest version `>=1.2.0, <2.0.0` |
| `tricks tiki install greet@1.3.0-beta.1` | A prerelease — only ever installed when named exactly like this |
| `tricks tiki install owner/greet` | GitHub repository `owner/greet`, default branch |
| `tricks tiki install owner/greet@1.2.0` | GitHub repository at tag `v1.2.0` (or `1.2.0`) |
| `tricks tiki install owner/repo/libs/greet` | A library in a subfolder of a repository; only that subfolder is extracted |
| `tricks tiki install https://github.com/owner/greet` | Same, as a URL |
| `tricks tiki install ../libs/greet` | A local folder |

GitHub libraries are fetched as a zip of the repository at the
requested ref, extracted with path-traversal protection, and
validated before anything is written into the project. A
registry install records the repository (and subfolder, and a
non-tag ref as `#ref`) as its lock source, so a locked project
keeps reproducing even if the index later moves or vanishes.

Bundled official libraries ship in a `libs/` folder beside the
`tricks` program (or wherever `TRICKS_LIBS` points), so
`tiki install web` and `tiki install tui` work offline. In
this repository they live in `libs/` — `libs/greet` (pure),
`libs/web` (the official web framework) and `libs/tui` (the
official terminal-screen library, Bubble Tea v2 vendored
into `libs/tui/go/vendor/`, checksum-locked, offline build). (UUIDs were the first native library;
since Phase A they are standard library, and that folder
survives renamed as the native author example,
`examples/native-lib-example/stamp`.) An official native
library needs no `--allow-native` flag — it is reviewed and
shipped with Tricks, like FastAPI for Python. A bundled
third-party native library still does.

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
lock guarantees the same bytes. A native library's lock line
ends in `native yes` — that record is the consent: reproducing
a locked project needs no flag, but a hand-copied native folder
with no lock entry is refused at load until it is installed
properly. An Official Library's line ends in
`native yes official yes`.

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

## Native libraries

A native library is Tricks declarations plus a Go
implementation. `examples/native-lib-example/stamp` is the
reference example (an example, not a registry library):

```text
stamp/
├── tricks.info      <- native yes, entry "api.trx"
├── api.trx          <- declarations only
├── go/
│   ├── go.mod       <- module tiki.local/stamp
│   └── stamp.go     <- package stamp
├── README.md
└── docs/
    └── stamp.md
```

Its `tricks.info` adds one line, `native yes` (the default is
`native no`, a pure library), and the entry file is always
`api.trx`:

```text
name "stamp"
version "1.0.0"
tricks "0.4.0"
entry "api.trx"
description "Example native library."
native yes
```

### Declaring the API

Declarations in `api.trx` use `native to`, with every type
written out — the checker never guesses a native signature:

```tricks
native to new_stamp returns text
native to is_stamp value text returns yes-no
native to normalize_stamp value text returns text can fail
```

- Inputs are typed like normal task inputs (`value text`,
  `count number`, `tags list of text`,
  `scores map of text to number`, `ok yes-no`).
- The return type is always written, including
  `returns nothing` for a task that gives no value.
- `can fail` means the Go function returns a trailing `error`,
  and callers handle it exactly like a fallible Tricks task:
  `or else`, `try`/`catch`, the same strict errors.
- A group declared in `api.trx` may cross the bridge, and may
  have native methods: `native to Stamp.label returns text`.
  The method receives a copy of the group value, so it cannot
  change the caller's group — return a new value instead.
- Pure tasks, groups and `keep` constants may sit beside the
  native declarations (and in sibling files), but `native to`
  itself is legal **only** in a native library's `api.trx`.
  Anywhere else it is a compile error with a fix.

### Type mapping

The Go package must match the declarations exactly. Tiki
checks this by parsing the Go source — never by running it.

| Tricks | Go |
| :--- | :--- |
| `number` | `int64` |
| `decimal` | `float64` |
| `text` | `string` |
| `yes-no` | `bool` |
| `time` | `time.Time` |
| `list of T` | `[]T` |
| `map of text to T` | `map[string]T` |
| a group `Stamp` from `api.trx` | `type Stamp struct` with the same fields, in order, mapped the same way |
| `returns nothing` | no result |
| `can fail` | a trailing `error` result: `(T, error)`, or just `error` with `returns nothing` |

Task names map to exported Go names word by word:
`new_stamp` is `func NewStamp`, `hash_text` is `func HashText`,
`fetch_url` is `func FetchURL`. Channels, `anything`, maps
with non-text keys, and groups not declared in `api.trx`
cannot cross the bridge; the checker says so with a fix.

### Rules for the Go package

- One package, directly in `go/`, named exactly like the
  library (`package stamp`), with `go/go.mod` declaring
  `module tiki.local/stamp`.
- **Standard library only.** No other Go modules, no
  `require`/`replace` in `go.mod`, and builds run offline
  (`GOPROXY=off`), so a native library can never pull code at
  build time.
- **No cgo** (`import "C"` is rejected), no build tags, no
  OS/arch-suffixed file names: the package builds on every
  platform Tricks does.
- `tricks tiki check-lib` is the gate: it verifies the layout,
  parses the Go source, and checks every declaration has a
  matching exported function or method with the exact mapped
  signature, and every crossing group a matching struct.

### Consent and trust

A native library is arbitrary Go code. When your program runs,
that code runs with your program's access to files and
network. So:

- `tricks tiki install stamp` **refuses**, explains, and
  installs nothing. `tricks tiki install stamp --allow-native`
  is the explicit consent. Official Libraries are the
  exception: `tiki install web` and `tiki install tui` are
  simple, no flag, because the code is reviewed and shipped
  with Tricks — and the names are reserved, so nothing else
  can install as `web` or `tui`.
  (Standard library modules like `uuid` are never installed
  at all — see stdlib.md.)
- The lock records `native yes` (plus `official yes` for an
  Official Library). Reproducing a locked project
  (`tricks tiki install` with no arguments) needs no flag —
  the consent is already recorded — but updating a
  third-party native library to a new version does. Official
  updates are simple too.
- Installing still executes nothing. Validation parses the Go
  source and checks names, signatures, structs, imports
  (standard library, or vendored dependencies listed exactly
  in `go/vendor/modules.txt` and present in the tree — the
  checksum covers every vendored file), cgo and portability. It does
  **not** — and cannot — prove the code behaves: `init`
  functions, global initializers, file/network/process access
  at run time are all possible in Go and are not detected.
  Read the `go/` folder, or only install native libraries
  from sources you trust. Official libraries are reviewed in
  the Tricks repository.
- A program that `use`s a native library compiles through a
  generated `go.mod` whose `replace` lines point at the
  installed `go/` folders (absolute paths, quoted, so folders
  with spaces work). The compile cache key includes each
  native library's name, version and checksum, so a new
  version always recompiles. Pure programs keep the exact
  old compile path, with no `go.mod` at all.

### Migration path

The bridge exists so the compiler can shrink. Phase B moved
`web`: the runtime (mux, /docs, /openapi.json, response
writers, body decoding, server start) lives in
`libs/web/go`; the compiler still owns the route syntax,
checker rules and handler generation, because those touch the
program's own types and shared-state lock. Next, one at a
time and each behind its own Windows test: Phase C `cli`,
Phase D `tui`, each an official native library with its own
docs and version.

## The registry

The registry is one JSON index, `registry/index.json` in the
Tricks repository, fetched from
`https://raw.githubusercontent.com/mubasher-chaudhary/Tricks/main/registry/index.json`.
`TRICKS_REGISTRY` overrides the location — an https URL, or a
local `index.json` path for offline mirrors and tests. Plain
http is refused (loopback excepted, for local test servers).

The fetched index is cached in the user cache for one hour.
`--refresh` forces a fetch. Offline with a stale cached index,
commands keep working and print a note saying the cached index
is in use; offline with no cache is a friendly error naming
the fix. A malformed or oversized index is rejected, never
half-trusted.

```text
tricks tiki search greet
greet 1.0.0 — Friendly greetings for CLI apps: greet a person by name, with a title and a mood.
Install one with: tricks tiki install <name>
```

`tricks tiki update` checks the registry for a newer stable
version of each installed library and moves the lock and the
`needs` line, printing `Updated greet 1.0.0 -> 1.1.0` or
`greet 1.1.0 is already the latest.` It is never silent, and
it never crosses a caret `needs` range (`needs greet "^1.0"`
stops before 2.0.0). Prereleases are never update targets.

### Index format

```json
{
  "version": 1,
  "libraries": [
    {
      "name": "greet",
      "description": "Friendly greetings for CLI apps.",
      "repo": "mubasher-chaudhary/Tricks",
      "path": "libs/greet",
      "docs": "https://github.com/mubasher-chaudhary/Tricks/blob/main/libs/greet/docs/greet.md",
      "keywords": ["greeting", "cli", "official"],
      "versions": [
        {
          "version": "1.0.0",
          "ref": "main",
          "checksum": "bc43b461090d49859932ca00fcacc2c23ccb4ea9d5c4a73587840250faafbd11"
        }
      ]
    }
  ]
}
```

- `repo` is `owner/repo` on GitHub; `path` is the library's
  subfolder inside it (omit for the repo root). Official
  libraries live in subfolders of the Tricks repo itself.
- A version may be a plain string (`"1.0.0"`, fetched at tag
  `v1.0.0`) or an object with `ref` (the exact git ref to
  fetch — `main` for an official library that ships with the
  repo) and `checksum` (the SHA-256 the downloaded library
  must match; a mismatch is a hard error and nothing installs).
  Reviewed entries carry a checksum.
- The index may also carry a `components` section for
  copy-in TUI components: each entry is `name` (a component
  or numbered preset like `sidebar-01`), `description`,
  `version`, `checksum` (SHA-256 of the file's exact bytes)
  and `path` (always `components/<name>.trx` in the Tricks
  repository). `tiki add @tui/sidebar` copies the bundled
  file offline when present, else fetches this entry's file
  and verifies the checksum before writing; a mismatch is a
  hard error and nothing is written. The client validates
  component entries on every load, like library entries.
- Names are unique, valid library names, and never a reserved
  standard-library name. `"official": true` marks an Official
  Library: the client only accepts it for entries living in
  the Tricks repository itself with a checksum on every
  version, and an Official Library name (`web`) without the
  mark is rejected — the flag cannot be claimed by a
  third-party entry. The client validates all of this on
  every load and rejects an index that breaks the rules.

### Publishing a library

There is no upload and no server: publishing is a reviewed
pull request. That is the trust model, stated plainly below.

1. Build the library folder (above): `tricks.info` with name,
   version, entry and description; declarations-only `.trx`
   files; `README.md`; `docs/` reference.
2. Put it in a GitHub repository (root, or a subfolder) and
   tag the release `v1.0.0`.
3. Run the gate:

   ```text
   tricks tiki check-lib ../libs/greet --repo owner/greet
   ```

   It validates the info file, README and docs, rejects
   banned files, parses and type-checks the library with the
   real checker, and prints the exact index entry (with
   checksum) to submit. `--path libs/greet` fills in a
   subfolder.
4. Fork the Tricks repository, add the entry to
   `registry/index.json`, open a pull request. A maintainer
   reviews the library — code, docs, name — before merging.
   New versions are the same flow: tag, check-lib, PR adding
   the version object.

### Trust model

Honestly: the registry is **curated by pull-request review**,
not secured by cryptography. What protects you today:

- the index is fetched over https only;
- each reviewed version's checksum pins the exact bytes, and
  a download that does not match is refused;
- `tricks.lock` pins version, source and checksum again in
  every project, and tampering is a hard error at load;
- installing never runs code, and executable files are
  rejected, so a bad pure library can only ever be Tricks
  declarations your program chooses to `use`;
- a native library is marked `"native": true` in the index
  and in search results, and installing a third-party one
  needs explicit `--allow-native` consent, recorded in the
  lock. An `"official": true` entry installs simply
  (`tiki install web`); validation pins official entries to
  the Tricks repository with checksums, so the simple path
  cannot be borrowed. The downloaded library's own
  `tricks.info` is authoritative at install time.

What it does not do yet: sign the index, or verify who
published a library beyond GitHub account and review. A
signed index is future work, and until then the review gate
is the security boundary — which is why entries are added by
pull request and not by upload.

## Roadmap

- **Phase 1 (done):** pure-Tricks libraries, local/GitHub/
  cache/bundled sources, `needs` + `tricks.lock`, checksums,
  `use <lib>`, official `libs/greet`.
- **Phase 2 (done):** central registry index, install/search/
  info/update by name, subfolder sources, prerelease rules,
  `check-lib` publish gate, curated-PR trust model.
- **Phase 3 (done):** the native bridge — `native yes`,
  `api.trx` declarations, the Go type mapping, consent and
  lock recording, static signature validation, offline module
  builds. Its proof library, uuid, moved to the standard
  library in Phase A.
- **Phase A (done):** Standard Library vs Official Libraries
  split made explicit — `use uuid` with no install,
  docs/stdlib.md, registry cleaned, native example renamed
  to `examples/native-lib-example/stamp`.
- **Phase B (done):** `web` is an Official Library —
  `tiki install web` with no flag, runtime in `libs/web/go`,
  own docs in `libs/web/docs/`, automatic `/docs` +
  `/openapi.json` in every app, official-name impersonation
  refused, lock records `native yes official yes`.
- **Next:** Phase C `cli`, Phase D `tui`, each with its own
  docs and version, shrinking the compiler core. A signed
  registry index, and namespace prefixes for library names,
  belong with that hardening.
