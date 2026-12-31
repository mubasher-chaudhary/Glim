<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.png">
    <img src="assets/logo-light.png" alt="Glim" width="360">
  </picture>
</p>

<p align="center"><strong>Write it like you say it.</strong></p>

<p align="center">
  <a href="https://github.com/mubasher-chaudhary/Glim/releases">Releases</a> ·
  <a href="docs/index.html">Documentation</a> ·
  <a href="docs/spec-v1.1.md">Language spec</a> ·
  <a href="examples">Examples</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

Glim is a human-first programming language that transpiles to Go.
Simple English in, fast native programs out. No braces, no semicolons,
no boilerplate.

```glim
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Output:

```text
Hello Mubashir, next year you will be 17
```

## Status

Glim was built phase by phase, each phase shipping as its own
version with a GitHub release and tested on real Windows before the
next began. All seven phases are complete; **v0.1.0** is the first
complete release.

| Phase | What | Status |
| :--- | :--- | :--- |
| 1. Install | Windows installer, PATH setup, Go check-or-download, `glim -v` | v0.0.1 |
| 2. First run | Lexer, parser, Go generator for `say`, variables and math; `glim run` | v0.0.1 |
| 3. Core language | Strict type checker, decisions, loops, lists, maps; `glim check`, `glim show-go` | v0.0.2 |
| 4. Full programs | Tasks, groups, failures, multiple files, standard modules; `glim new`, `build`, `test` | v0.0.3 |
| 5. Web and concurrency | `use web`, `needs`, `background`, `together`, channels | v0.0.4 |
| 6. Editor tools | `glim format`, `glim lsp`, VS Code extension | v0.0.5 |
| 7. Release | Upgrade and uninstall, code signing preparation, docs, branding | v0.1.0 |

The full language design lives in [docs/spec-v1.1.md](docs/spec-v1.1.md).

## Install (Windows)

1. Download `glim-setup-<version>-windows-amd64.exe` from the
   [latest release](https://github.com/mubasher-chaudhary/Glim/releases).
2. Run it. Glim installs per-user (no admin needed) and adds itself
   to your PATH.
3. The installer checks for Go: if Go is already installed it is
   left alone, otherwise the installer downloads Go for you, because
   `glim run` compiles your program with Go under the hood.
4. Open a new terminal and check:

```powershell
glim -v
glim --version
```

## Run your first program

Save this as `main.glim`:

```glim
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Then:

```powershell
glim run main.glim
```

The first run compiles your program with Go and caches it. Running
the same unchanged program again reuses the compiled program, so
repeat runs are fast.

## Phase 3: decisions, loops, lists and maps

```glim
score = 80
if score >= 50
    say "Pass with [score]"
else
    say "Keep practicing"

tasks = ["Buy milk", "Write docs"]
add "Ship Glim" to tasks
for task in tasks
    say "Task: [task]"

capitals = ["Pakistan" = "Islamabad"]
say capitals["Pakistan"]
```

Lists are 1-based: `tasks[1]` is the first item. Types are strict —
a variable keeps the type it was first given, and mistakes are
reported with the line and a fix:

```powershell
glim check main.glim     # check types without running
glim show-go main.glim   # print the Go code Glim generates
```

See [examples/phase3.glim](examples/phase3.glim) for a full tour.

## Phase 4: full programs

Tasks (`to`), groups (`a ... has`), methods, failures (`fail`,
`try`/`catch`, `or else`), `ask`, conversions (`number from x`)
and `expect` checks:

```glim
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

Standard modules are opt-in with one `use` line per file:
`files`, `json`, `http`, `time`, `math`, `env`, `text` and
`web` (Phase 5, below):

```glim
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
glim new my-app     # starter folder: main.glim + glim.info
cd my-app
glim run            # run the project in this folder
glim build          # standalone program in build\ (build/my-app.exe on Windows)
glim test           # run every *_test.glim file
```

A program is an entry file (`main.glim`, or the entry named in
`glim.info`) plus the sibling `.glim` files in the same folder.
Tasks, groups, methods and `keep` constants may live in any
file; the statements that run belong in the entry file. Test
files end in `_test.glim`, hold `expect` checks, and run with
the project's declaration files available (the entry file itself
is left out, so tests do not run the program).

`glim run`, `check`, `show-go` and `build` accept a `.glim` file
or a project folder. A named file that is not `main.glim` or the
`glim.info` entry runs on its own, so standalone examples can
share a folder.

See [examples/todo](examples/todo) for a full program: a `Todo`
group and tasks in `todos.glim`, the scripted run in
`main.glim`, saving and loading `todos.json` with `use files`
and `use json`, plus `todo_test.glim`:

```powershell
glim run examples/todo
glim build examples/todo
glim test examples/todo
```

## Phase 5: web servers and concurrency

`use web` turns routes into a real HTTP server (Go's
`net/http`). The smallest server, in
[examples/hello-web](examples/hello-web):

```glim
use web

get "/"
    give "Hello from Glim!"

get "/hello/[name]"
    name = param "name"
    give "Hello [name]!"

start 8080
```

```powershell
glim run examples/hello-web
# open http://localhost:8080/ and http://localhost:8080/hello/Mubashir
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

```glim
post "/todos" needs title, age number, score decimal, active yes-no
    give ["title" = title, "age" = age], status 201
```

`query "search"`, `header "Authorization"`, `body as map` and
`body as User` read the rest of the request (a body that is
not the json shape you asked for answers 400).
`before every request` runs a block before every route — log
in checks live there — and
`serve folder "public" at "/static"` serves static files.

Requests run at the same time, so Glim guards top-level values
that routes share with a lock in the generated Go. The full
example is [examples/todo-api](examples/todo-api): the spec's
Todo API plus a root route and `GET /todos/[id]` with
`fail 404` for a missing id. Concurrent posts cannot lose a
todo or reuse an id:

```powershell
glim run examples/todo-api
curl http://localhost:8080/
curl -X POST "http://localhost:8080/todos?title=Buy+milk"
curl http://localhost:8080/todos
curl http://localhost:8080/todos/1
```

Set the `PORT` setting to listen somewhere other than 8080.

### background, together and channels

```glim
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

Shared values are locked for you, and `glim check` warns when
a `background` or `together` block changes a shared value, so
you know ordering is your program's job (a channel makes it
explicit). `glim test` also builds test programs with Go's
race detector when the machine supports it (it needs a C
compiler); where it cannot, it prints a note and runs the
tests without it, so a plain Windows install keeps working.

## Phase 6: editor tools

Errors now appear while you type.

`glim format` rewrites `.glim` files in the canonical style —
4-space indentation, consistent spacing, at most one blank line,
comments and string contents untouched:

```powershell
glim format            # format the project folder in place
glim format main.glim  # or one file
glim format --check    # only report files that need formatting (exit 1)
```

It refuses files that do not parse, so formatting never changes
what a program means, and formatting twice changes nothing the
second time.

`glim lsp` is a language server (JSON-RPC over stdio) speaking
the same checker as `glim check`: diagnostics with the friendly
What/Fix messages, completion (keywords, snippets, your tasks,
groups, variables and fields after a dot), hover (task
signatures, group fields, variable types), formatting, and
quick fixes such as adding a missing `use web` line or wrapping
an unhandled failure in try/catch. Any LSP editor can run it;
the VS Code extension in
[editors/vscode](editors/vscode) wires it up with no npm
dependencies.

Install the extension from the packaged `.vsix` (Glim itself
must be installed first, the extension runs `glim lsp`):

```powershell
code --install-extension glim-vscode-0.1.0.vsix
```

Then open a `.glim` file and make a type mistake — it is
underlined before you save. If `glim` is not on your PATH, set
`glim.path` in VS Code settings to the full path of `glim.exe`.

## Phase 7: upgrade, doctor, docs and branding

Glim now has a face: the fox logo lives in [assets](assets) and
shows up in this README, the installer, the VS Code extension and
the [docs site](docs/index.html) — a single-page tour with install
steps, the language, the CLI and troubleshooting, ready for
GitHub Pages from the `docs` folder.

Staying current and self-diagnosing:

```powershell
glim upgrade --check   # is a newer Glim out?
glim upgrade           # download and start the newest installer
glim doctor            # version, Go, PATH and cache, in plain words
```

Uninstalling removes Glim from PATH and asks whether to also
remove its cache folder; a Go you installed yourself is never
touched. The installer is branded (icon, wizard images, publisher
info) and the release pipeline is prepared for code signing: it
signs `glim.exe` and the installer automatically once certificate
secrets exist, and skips cleanly with a clear log line until then.
Signing needs a paid certificate Glim does not have yet, so
SmartScreen still warns for now — see
[docs/code-signing.md](docs/code-signing.md) for the options and
the exact switch-on steps. Release history:
[CHANGELOG.md](CHANGELOG.md).

## Build from source

Glim itself is written in Go (1.22+):

```powershell
go test ./...
go build -o glim.exe ./cmd/glim
```

## License

Apache-2.0. See [LICENSE](LICENSE).
