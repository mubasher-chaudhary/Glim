<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.png">
    <img src="assets/logo-light.png" alt="Tricks" width="360">
  </picture>
</p>

<p align="center"><strong>Write it like you say it.</strong></p>

<p align="center">
  <a href="https://github.com/mubasher-chaudhary/Tricks/releases">Releases</a> ·
  <a href="docs/index.html">Documentation</a> ·
  <a href="docs/spec-v1.1.md">Language spec</a> ·
  <a href="examples">Examples</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

Tricks is a human-first, CLI-first programming language. Write CLI
apps in simple English; Tricks compiles them to fast native programs
(Go under the hood). No braces, no semicolons, no boilerplate.

Tricks was formerly named Glim (renamed in v0.2.0); `.glim` files are
now `.trx` files.

```tricks
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Output:

```text
Hello Mubashir, next year you will be 17
```

## Status

Tricks was built phase by phase, each phase shipping as its own
version with a GitHub release and tested on real Windows before the
next began. All seven phases are complete; v0.1.0 was the first complete
release, and **v0.2.0** renames the language to Tricks and starts
the CLI-first chapter.

| Phase | What | Status |
| :--- | :--- | :--- |
| 1. Install | Windows installer, PATH setup, Go check-or-download, `tricks -v` | v0.0.1 |
| 2. First run | Lexer, parser, Go generator for `say`, variables and math; `tricks run` | v0.0.1 |
| 3. Core language | Strict type checker, decisions, loops, lists, maps; `tricks check`, `tricks show-go` | v0.0.2 |
| 4. Full programs | Tasks, groups, failures, multiple files, standard modules; `tricks new`, `build`, `test` | v0.0.3 |
| 5. Web and concurrency | `use web`, `needs`, `background`, `together`, channels | v0.0.4 |
| 6. Editor tools | `tricks format`, `tricks lsp`, VS Code extension | v0.0.5 |
| 7. Release | Upgrade and uninstall, code signing preparation, docs, branding | v0.1.0 |

The full language design lives in [docs/spec-v1.1.md](docs/spec-v1.1.md).

## Install (Windows)

1. Download `tricks-setup-<version>-windows-amd64.exe` from the
   [latest release](https://github.com/mubasher-chaudhary/Tricks/releases).
2. Run it. Tricks installs per-user (no admin needed) and adds itself
   to your PATH.
3. The installer checks for Go: if Go is already installed it is
   left alone, otherwise the installer downloads Go for you, because
   `tricks run` compiles your program with Go under the hood.
4. Open a new terminal and check:

```powershell
tricks -v
tricks --version
```

## Run your first program

Save this as `main.trx`:

```tricks
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Then:

```powershell
tricks run main.trx
```

The first run compiles your program with Go and caches it. Running
the same unchanged program again reuses the compiled program, so
repeat runs are fast.

## Phase 3: decisions, loops, lists and maps

```tricks
score = 80
if score >= 50
    say "Pass with [score]"
else
    say "Keep practicing"

tasks = ["Buy milk", "Write docs"]
add "Ship Tricks" to tasks
for task in tasks
    say "Task: [task]"

capitals = ["Pakistan" = "Islamabad"]
say capitals["Pakistan"]
```

Lists are 1-based: `tasks[1]` is the first item. Types are strict —
a variable keeps the type it was first given, and mistakes are
reported with the line and a fix:

```powershell
tricks check main.trx     # check types without running
tricks show-go main.trx   # print the Go code Tricks generates
```

See [examples/phase3.trx](examples/phase3.trx) for a full tour.

## Phase 4: full programs

Tasks (`to`), groups (`a ... has`), methods, failures (`fail`,
`try`/`catch`, `or else`), `ask`, conversions (`number from x`)
and `expect` checks:

```tricks
a User has
    Name text
    Email text
    IsAdmin = no

to User.describe
    give "[Name] ([Email])"

to divide a decimal, b decimal
    if b = 0 then fail "Cannot divide by zero"
    give a / b

ali = User Name "Ali", Email "ali@example.com"
say ali.describe
safe = divide 10.0, 2.0 or else 0.0
say safe
```

A call that can fail must be handled — inside `try`, with
`or else`, or inside a task, which passes the failure to its
caller. The checker reports an unhandled failure before the
program runs.

The **Standard Library** ships with Tricks by default —
`files`, `json`, `http`, `time`, `math`, `env`, `text`,
`uuid` — opt-in with one `use` line per file, never installed
(see [docs/stdlib.md](docs/stdlib.md)). Big frameworks are
**Official Libraries**, installed with Tiki when wanted —
`web` and `tui` today (`tiki install web` / `tiki install
tui`, simple, no flags), `cli` as a planned phase:

```tricks
use files
use json
use env
use text

port = get setting "PORT" or else "8080"
content = read file "config.txt" or else ""
say uppercase of content
```

Each file lists the modules it uses. `now` and `today` are
time values:
`format time now as "2006-01-02"` writes one as text.

### Projects: multiple files, new, build, test

```powershell
tricks new my-app     # starter folder: main.trx + tricks.info
cd my-app
tricks run            # run the project in this folder
tricks build          # standalone program in build\ (build/my-app.exe on Windows)
tricks test           # run every *_test.trx file
```

A program is an entry file (`main.trx`, or the entry named in
`tricks.info`) plus the sibling `.trx` files in the same folder.
Tasks, groups, methods and `keep` constants may live in any
file; the statements that run belong in the entry file. Test
files end in `_test.trx`, hold `expect` checks, and run with
the project's declaration files available (the entry file itself
is left out, so tests do not run the program).

`tricks run`, `check`, `show-go` and `build` accept a `.trx` file
or a project folder. A named file that is not `main.trx` or the
`tricks.info` entry runs on its own, so standalone examples can
share a folder.

See [examples/todo](examples/todo) for a full program: a `Todo`
group and tasks in `todos.trx`, the scripted run in
`main.trx`, saving and loading `todos.json` with `use files`
and `use json`, plus `todo_test.trx`:

```powershell
tricks run examples/todo
tricks build examples/todo
tricks test examples/todo
```

## Web servers: the official web library

`web` is an Official Library, FastAPI-style. Install it once
per project — simple command, no flags — then `use web` turns
routes into a real HTTP server (Go's `net/http` under the
hood), with automatic API documentation at `/docs`. The
smallest server, in [examples/hello-web](examples/hello-web)
(or `tricks new my-api --template web`):

```tricks
use web

get "/"
    give "Hello from Tricks!"

get "/hello/[name]"
    name = param "name"
    give "Hello [name]!"

start 8080
```

```powershell
cd examples/hello-web
tiki install web
tricks run
# open http://localhost:8080/ and http://localhost:8080/hello/Mubashir
# API docs: http://localhost:8080/docs
```

Routes are `get`, `post`, `put`, `patch` and `delete` with a
path; `[name]` in the path is read back with `param "name"`.
Inside a route, `give` answers the request: text is sent as
plain text, anything else as json, `give json value` forces
json, `give html "<h1>Hi [name]</h1>"` sends a page with
interpolated values escaped, and `give item, status 201` sets
the status code. `fail 404 "Not found"` answers with that
status and a json error, `redirect "/login"` sends the browser
elsewhere, and a failure nobody handles answers 500 without
stopping the server.

`needs` declares inputs the route requires, read from the
query string and converted for you. A missing or wrong-typed
input answers 400 before your route runs:

```tricks
post "/todos" needs title, age number, score decimal, active yes-no
    give ["title" = title, "age" = age], status 201
```

`query "search"`, `header "Authorization"`, `body as map` and
`body as User` read the rest of the request (a body that is
not the json shape you asked for answers 400).
`before every request` runs a block before every route — log
in checks live there — and
`serve folder "public" at "/static"` serves static files.

Requests run at the same time, so Tricks guards top-level values
that routes share with a lock in the generated Go. The full
example is [examples/todo-api](examples/todo-api): the spec's
Todo API plus a root route and `GET /todos/[id]` with
`fail 404` for a missing id. Concurrent posts cannot lose a
todo or reuse an id:

```powershell
tricks run examples/todo-api
curl http://localhost:8080/
curl -X POST "http://localhost:8080/todos?title=Buy+milk"
curl http://localhost:8080/todos
curl http://localhost:8080/todos/1
```

Set the `PORT` setting to listen somewhere other than 8080.

### background, together and channels

```tricks
inbox = channel of text

background
    send "ready" to inbox

say receive from inbox

total = 0
together
    add 1 to total
    add 2 to total
say total
```

`background` runs its block alongside the main flow; a failure
there is reported in plain words and stops only that block.
`together` runs each statement in its block at the same time
and waits for all of them; the first branch failure is handed
to the surrounding `try`, task or route. Channels are typed
(`channel of text`, `channel of Todo`) and unbuffered, like
Go's: a `send` waits until a `receive` takes the value, which
keeps ordering explicit.

Shared values are locked for you, and `tricks check` warns when
a `background` or `together` block changes a shared value, so
you know ordering is your program's job (a channel makes it
explicit). `tricks test` also builds test programs with Go's
race detector when the machine supports it (it needs a C
compiler); where it cannot, it prints a note and runs the
tests without it, so a plain Windows install keeps working.

## Phase 6: editor tools

Errors now appear while you type.

`tricks format` rewrites `.trx` files in the canonical style —
4-space indentation, consistent spacing, at most one blank line,
comments and string contents untouched:

```powershell
tricks format            # format the project folder in place
tricks format main.trx  # or one file
tricks format --check    # only report files that need formatting (exit 1)
```

It refuses files that do not parse, so formatting never changes
what a program means, and formatting twice changes nothing the
second time.

`tricks lsp` is a language server (JSON-RPC over stdio) speaking
the same checker as `tricks check`: diagnostics with the friendly
What/Fix messages, completion (keywords, snippets, your tasks,
groups, variables and fields after a dot), hover (task
signatures, group fields, variable types), formatting, and
quick fixes such as adding a missing `use web` line or wrapping
an unhandled failure in try/catch. Any LSP editor can run it;
the VS Code extension in
[editors/vscode](editors/vscode) wires it up with no npm
dependencies.

Install the extension from the packaged `.vsix` (Tricks itself
must be installed first, the extension runs `tricks lsp`):

```powershell
code --install-extension tricks-vscode-0.2.0.vsix
```

Then open a `.trx` file and make a type mistake — it is
underlined before you save. If `tricks` is not on your PATH, set
`tricks.path` in VS Code settings to the full path of `tricks.exe`.

## Phase 7: upgrade, doctor, docs and branding

Tricks now has a face: the fox logo lives in [assets](assets) and
shows up in this README, the installer, the VS Code extension and
the [docs site](docs/index.html) — a single-page tour with install
steps, the language, the CLI and troubleshooting, ready for
GitHub Pages from the `docs` folder.

Staying current and self-diagnosing:

```powershell
tricks upgrade --check   # is a newer Tricks out?
tricks upgrade           # download and start the newest installer
tricks doctor            # version, Go, PATH and cache, in plain words
```

Uninstalling removes Tricks from PATH and asks whether to also
remove its cache folder; a Go you installed yourself is never
touched. The installer is branded (icon, wizard images, publisher
info) and the release pipeline is prepared for code signing: it
signs `tricks.exe` and the installer automatically once certificate
secrets exist, and skips cleanly with a clear log line until then.
Signing needs a paid certificate Tricks does not have yet, so
SmartScreen still warns for now — see
[docs/code-signing.md](docs/code-signing.md) for the options and
the exact switch-on steps. Release history:
[CHANGELOG.md](CHANGELOG.md).

## Build from source

Tricks itself is written in Go (1.22+):

```powershell
go test ./...
go build -o tricks.exe ./cmd/tricks
```

## Libraries with Tiki

Tiki is the Tricks package manager. Install a library, then
`use` it like a built-in module:

```text
tricks tiki search greet
tricks tiki install greet
tricks tiki update
tricks tiki list
tricks tiki remove greet
```

```tricks
use greet

say greet "Mubashir"
```

Dependencies live as `needs` lines in `tricks.info`, exact
versions and checksums are pinned in `tricks.lock`, and code
installs into `tiki_libs/`. Libraries install by name from
the central registry (`registry/index.json`, curated by pull
request), or directly from local folders and GitHub. Design,
sources, the library format and the publish flow:
[docs/tiki.md](docs/tiki.md). Official libraries live in [libs/](libs): `greet` (pure;
see `examples/tiki-demo`) and `web`, the framework.

Libraries can also be **native**: Tricks declarations in
`api.trx` implemented by a Go package. Because that Go code
runs with your program, installing a third-party one needs
explicit consent (`--allow-native`). Official Libraries are
the exception — reviewed and shipped with Tricks, they install
simply: `tiki install web`. The reference example is
[examples/native-lib-example/stamp](examples/native-lib-example/stamp);
see the native author guide in [docs/tiki.md](docs/tiki.md).
Only install native libraries from sources you trust.

UUIDs need none of that — they are standard library:

```tricks
use uuid

say new_uuid
```

See `examples/uuid-demo`.

## For AI assistants

Tricks ships an official AI Knowledge Pack so ChatGPT, Claude, and
coding agents can write valid Tricks without guessing:

- [`llms.txt`](llms.txt) — entry point for AI systems
- [`llms-full.txt`](llms-full.txt) — complete single-file manual;
  an AI given only this file can write a working Tricks app
- [`ai/`](ai/) — language knowledge, copy-paste system prompt,
  context card, task recipes, error guide
- [`docs/cookbook/`](docs/cookbook/) — complete verified apps:
  banking CLI, task manager, expense tracker, file manager, web API
- [`AGENTS.md`](AGENTS.md) — instructions for AI coding agents in
  this repository


## License

Apache-2.0. See [LICENSE](LICENSE).
