# Glim — Write it like you say it.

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

Glim is being built phase by phase. Each phase ships as its own
version with a GitHub release, and the next phase starts only after
the current one is tested on real Windows.

| Phase | What | Status |
| :--- | :--- | :--- |
| 1. Install | Windows installer, PATH setup, Go check-or-download, `glim -v` | v0.0.1 |
| 2. First run | Lexer, parser, Go generator for `say`, variables and math; `glim run` | v0.0.1 |
| 3. Core language | Strict type checker, decisions, loops, lists, maps; `glim check`, `glim show-go` | v0.0.2 |
| 4. Full programs | Tasks, groups, failures, multiple files, standard modules; `glim new`, `build`, `test` | v0.0.3 |
| 5. Web and concurrency | `use web`, `needs`, `background`, `together`, channels | Planned |
| 6. Editor tools | `glim format`, `glim lsp`, VS Code extension | Planned |
| 7. Release | Upgrade and uninstall, code signing, docs | Planned |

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
`files`, `json`, `http`, `time`, `math`, `env` and `text`
(`use web` arrives in Phase 5):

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

## Build from source

Glim itself is written in Go (1.22+):

```powershell
go test ./...
go build -o glim.exe ./cmd/glim
```

## License

Apache-2.0. See [LICENSE](LICENSE).
