# Tricks v1.1 Language Specification & Design Blueprint

> **Tagline:** *Write it like you say it.*  
> **Target Runtime (v1):** Transpiles to idiomatic Go (`go 1.22+`)  
> **Audience:** Product owner, language designers, AI coding agents, and the compiler/transpiler engineering team.

---

## 1. Vision & Design Philosophy

Tricks is a human-first programming language that gives beginners and builders the speed, safety, and concurrency of Go with very few symbols, no boilerplate, and no intimidating syntax.

Every valid Tricks program should be short and easy to read out loud — while remaining **100% deterministic and unambiguous** for a traditional parser and transpiler to convert into Go.

### The 5 Laws of Tricks

1. **Words for actions, symbols for math:** Use `= != > < >= <= + - * /` for values, and words for logic and actions (`and`, `or`, `not`, `if`, `for`). No `{}`, `;`, `=>`, `->`, `::`, `&&`, `||`, or `===`.
2. **Indentation defines structure:** Blocks use 4 spaces. No colons on block headers.
3. **Zero boilerplate:** `say "Hello"` is a complete program.
4. **Inferred types with optional clarity:** Write type words only when you want them.
5. **Friendly errors, Go performance:** Errors point to the `.trx` line in plain English.

**One canonical way:** each idea has one short form. The formal grammar — lexical rules, EBNF, operator precedence, the exact shapes of English-like phrases, and the forms that are deliberately rejected — lives in [`docs/grammar.md`](grammar.md). Where this spec and the grammar disagree, the grammar and the compiler win.

### Allowed Punctuation

| Symbol | Purpose |
| :--- | :--- |
| `=` | Assign at the start of a line, pair a key with a value in a map, otherwise compare |
| `!=` `>` `<` `>=` `<=` | Comparisons |
| `+` `-` `*` `/` | Math |
| `"..."` | Text |
| `[...]` | Lists, positions, and interpolation inside text |
| `.` | Decimals, fields, and properties (`user.Name`, `tasks.length`) |
| `,` | Separating items and inputs |

---

## 2. File Structure & Lexical Rules

- **File extension:** `.trx` (e.g., `main.trx`, `users.trx`).
- **Encoding:** UTF-8.
- **Indentation:** 4 spaces per nesting level. Tabs are rejected with a helpful message suggesting 4 spaces.
- **Case sensitivity:** Names are case-sensitive, so `Title` and `title` are different. Group names and their fields start with a **capital** letter (`Todo`, `Title`). Variables, tasks, and keywords start with a **small** letter (`title`, `greet`, `if`). The compiler reports a name that breaks this rule. Built-in properties such as `length` and `last` stay small.
- **Comments:** a comment starts with `--` and runs to the end of
  the line. There are no multi-line comments. Because `--` always
  starts a comment, `5--3` reads as `5` plus a comment; write
  `5 - -3` for double negation.

```tricks
-- This is a comment
age = 16  -- trailing comments work too
```

### Basic Values (Literals)

| Concept | Tricks Syntax | Underlying Go Type |
| :--- | :--- | :--- |
| Text | `"Hello world"` | `string` |
| Whole number | `42`, `0`, `-7` | `int` |
| Decimal number | `3.14`, `99.95` | `float64` |
| Boolean | `yes`, `no` (`true`, `false` accepted as aliases) | `bool` |
| Empty value | `nothing` | `nil` / zero value |
| List | `["apple", "banana", "cherry"]` | `[]T` |
| Empty list | `[] of text` | `[]string` |
| Map (key-value) | `["name" = "Ali", "age" = 25]` | `map[K]V` |

### Text Interpolation

Embed any variable or property directly inside double quotes using square brackets `[...]`:

```tricks
name = "Sara"
age = 28
say "Hello [name], next year you will be [age + 1]."
```

---

## 3. Core Syntax Library (Complete Language Reference)

### 3.1 Variables & Constants

```tricks
count = 0               -- first use creates
count = count + 1       -- later use changes
add 5 to count
subtract 2 from count
keep max_users = 100    -- constant

price as decimal = 19.99   -- optional type
```

Assigning to a name from an outer block changes it; a new name is local to its block. To catch typos, the compiler rejects a variable that is never read.

---

### 3.2 Input & Output

```tricks
say "Hello from Tricks"
user_name = ask "What is your name? "
say "Nice to meet you, [user_name]"
```

---

### 3.3 Math, Comparisons & Logic

| Kind | Tricks |
| :--- | :--- |
| Math | `+` `-` `*` `/`, `a mod b` (there is no power operator) |
| Compare | `=` `!=` `>` `<` `>=` `<=` |
| Logic | `and` `or` `not` |
| Checks | `x is empty`, `x is not empty`, `list contains x` |

```tricks
if age >= 18 and active
    say "Access granted"
```

Operator precedence, tightest first (full rules in
[`docs/grammar.md`](grammar.md) section 3):

| Level | Operators |
| :--- | :--- |
| 1 | `[index]`, `.field`, `.method`, call inputs |
| 2 | unary `-` |
| 3 | `*` `/` `mod` |
| 4 | `+` `-` |
| 5 | `=` `!=` `>` `<` `>=` `<=` `contains` `is [not] empty` |
| 6 | `not` (looser than comparison: `not age = 16` is `not (age = 16)`) |
| 7 | `and` |
| 8 | `or` |
| 9 | `or else` |

Comparisons do not chain: `1 < 2 < 3` and `x = y = z` are errors;
write `if 1 < x and x < 3`. The `=` sign assigns only at the start
of a statement (or pairs a map key with its value); everywhere
else it compares, so `if x = 5` never assigns.

---

### 3.4 Decisions

```tricks
if score >= 90
    say "Grade A"
else if score >= 75
    say "Grade B"
else
    say "Keep practicing"

if stock = 0 then say "Sold out"    -- one-line form, no else

check role
    when "admin" then say "Full access"
    when "editor" then say "Can edit content"
    else say "Unknown role"
```

---

### 3.5 Loops

```tricks
repeat 3
    say "Hello"

for n in 1 to 5             -- inclusive
    say "Number [n]"

for fruit in fruits
    say "I like [fruit]"

while tries < 3
    add 1 to tries
```

Loop controls are `stop` (break) and `skip` (continue).

---

### 3.6 Lists & Maps

Positions stay **1-based**: `tasks[1]` is the first item.

```tricks
tasks = ["Buy milk", "Write docs"]
add "Ship v1" to tasks
remove "Buy milk" from tasks
say tasks[1]
say tasks.last
say tasks.length

capitals = ["Pakistan" = "Islamabad", "Japan" = "Tokyo"]
capitals["France"] = "Paris"
remove "Japan" from capitals
for country, city in capitals
    say "[city] is in [country]"
```

---

### 3.7 Tasks (Functions)

```tricks
to greet name
    say "Hello, [name]"

greet "Zain"

to total_of first number, second number returns number
    give first + second

total = total_of 10, 25

to divide a decimal, b decimal
    if b = 0 then fail "Cannot divide by zero"
    give a / b
```

Types and `returns` are optional when they can be inferred. A call takes every comma-separated value after it, so store the result of an inner multi-input call in a variable first. Built-in keywords such as `add` cannot be task names.

---

### 3.8 Groups (Structs)

```tricks
a User has
    Id number
    Name text
    Email text
    IsAdmin = no

ali = User Id 1, Name "Ali", Email "ali@example.com"
say ali.Name
ali.Email = "ali.new@example.com"

to User.describe
    give "[Name] ([Email])"

say ali.describe
```

---

### 3.9 Error Handling

```tricks
try
    content = read file "config.txt"
    say content
catch problem
    say "Could not read file: [problem]"

-- one line: use a fallback value if it fails
config = read file "config.txt" or else ""

to check_age age
    if age < 0 then fail "Age cannot be negative"
    give age
```

---

### 3.10 Concurrency

```tricks
background
    wait 2 seconds
    say "Finished background job"

try
    together            -- runs all, waits for all
        fetch "https://api.example.com/users"
        fetch "https://api.example.com/orders"
catch problem
    say "Request failed: [problem]"

inbox = channel of text
background
    send "Report ready" to inbox
message = receive from inbox
```

---

### 3.11 Strict Types & Edge Cases

A variable keeps the type it was first given. Every rule marked **write** is reported while typing. **Run** rules depend on live data, so they are checked while the program runs.

| Case | Rule | When |
| :--- | :--- | :--- |
| `age = 5` then `age = "five"` | Error: type cannot change | write |
| `"5" + 1` | Error: no automatic conversion. Use `number from "5"` | write |
| Whole and decimal variables mixed | Error: convert with `decimal from x`. Plain numbers like `2` adapt | write |
| `7 / 2` | `/` always gives a decimal (`3.5`). Use `round` for a whole number | write |
| `if name` when `name` is text | Error: conditions must be yes or no | write |
| `x = nothing` on a typed variable | Error: use a default value | write |
| Unknown field, task, or wrong input count | Error, with the closest name suggested | write |
| Changing a `keep` value | Error | write |
| `stop` or `skip` outside a loop | Error | write |
| A task returns a value on only some paths | Error | write |
| `[]` with no type, or mixed list items | Error | write |
| Divide by zero, `mod` by zero | Error if the divisor is a literal `0`, otherwise a failure | write / run |
| `tasks[0]` | Error: positions start at 1 | write |
| Position past the end, `.first` or `.last` of an empty list | Failure | run |
| Missing map key | Failure, unless `or else` gives a fallback | run |
| `number from "abc"` | Failure | run |
| Bad request body | Route responds with status 400 | run |
| `for n in 5 to 1` | Runs zero times | run |

**Failures must be handled.** A call that can fail must be inside `try`, have `or else`, or be inside a task, which passes the failure to its caller. Otherwise it is a **write** error. The caller then follows the same rule. In a route, an unhandled run failure returns status 500 without stopping the server.

```tricks
age = number from ask "Age? " or else 0
```

**Text:** write `\[` for a literal bracket. In route paths, `[id]` names a path value. `give html` escapes inserted values.

---

## 4. Standard Library (`use <module>`)

Users opt into built-in capabilities with one readable line at the top of a file: `use <module>`.

### 4.1 `use web` (HTTP Server)

```tricks
use web

get "/"
    give "Hello from Tricks"

get "/users/[id]"
    give ["id" = param "id", "status" = "found"]

post "/users"
    give body as map, status 201

put "/users/[id]"
    user_id = param "id"
    give "Updated user [user_id]"

delete "/users/[id]"
    give "Deleted"

start 8080
```

Routes use `get`, `post`, `put`, `patch`, and `delete`.

**Required inputs:** `needs` reads values from the query string. If one is missing, empty, or the wrong type, the route replies with status 400 and does not run. Inputs are text unless a type is given.

```tricks
post "/users" needs name, age number
    give ["name" = name, "age" = age], status 201
```

**Web errors:** `fail 404 "Not found"` stops the route and replies with that status and message. It also works in a task called by a route.

**Responses:** `give value` (text is sent as plain text, everything else as JSON), `give json value` (forces JSON), `give html "<h1>Hi</h1>"`, `give ..., status 404`, `redirect "/login"`, `serve folder "public" at "/static"`, `before every request`.

**Request helpers:** `param "id"`, `query "search"`, `header "Authorization"`, `body as map`, `body as User`.

---

### 4.2 Other Built-In Modules (v1)

| Module | Key Phrases | Go Backing Package |
| :--- | :--- | :--- |
| `use files` | `read file "..."`, `write "..." to file "..."`, `append "..." to file "..."`, `file "..." exists`, `delete file "..."` | `os`, `path/filepath` |
| `use json` | `turn X into json`, `read json X as User` | `encoding/json` |
| `use http` | `fetch "..."`, `send X to url "..."` | `net/http` |
| `use time` | `now`, `today`, `wait 2 seconds`, `format time now as "2006-01-02"` | `time` |
| `use math` | `round 3.7`, `square root of 16`, `random between 1 and 10` | `math`, `math/rand` |
| `use env` | `get setting "PORT" or else "8080"` | `os.Getenv` |
| `use text` | `uppercase of s`, `lowercase of s`, `trim s`, `split s by ","`, `join list with ", "` | `strings` |
| `use uuid` | `new_uuid`, `is_uuid value`, `normalize_uuid value` (can fail) | `crypto/rand` |
| `use go` | Escape hatch for raw Go imports when needed (`use go "database/sql"`) | Native Go |

---

## 5. Project Structure & CLI Workflow

### Recommended Project Layout

```text
my-app/
├── tricks.info          # Project name, version, and settings
├── main.trx          # Entry point
├── routes/            # Optional organized files
│   └── users.trx
├── public/            # Static web files (optional)
└── build/             # Generated Go code & compiled binary (auto-created)
```

### `tricks.info` Example

```tricks
name "my-app"
version "1.0.0"
tricks "1"
entry "main.trx"
```

### CLI Commands

| Command | What It Does |
| :--- | :--- |
| `tricks -v`, `tricks --version` | Prints the Tricks version, e.g. `tricks 0.0.1` |
| `tricks new my-app` | Creates a starter project with `main.trx` and `tricks.info` |
| `tricks run main.trx` | Transpiles to temporary Go code and runs it immediately |
| `tricks build` | Transpiles to Go and compiles a standalone fast binary in `build/` |
| `tricks show-go main.trx` | Prints the generated Go code (great for learning or debugging) |
| `tricks check` | Checks syntax and types without running |
| `tricks lsp` | Language server that shows errors in the editor while you type |
| `tricks format` | Auto-formats `.trx` files to consistent 4-space indentation |
| `tricks test` | Runs all files ending in `_test.trx` |

---

## 6. Transpiler Blueprint for the Engineering Team

This section is the contract between the language design and the team/AI building the Tricks → Go transpiler.

### 6.1 Compiler Pipeline

```text
.trx source
   ↓  1. Lexer (emits INDENT / DEDENT tokens, English keyword tokens, [expr] interpolation tokens)
   ↓  2. Parser (recursive-descent, builds Tricks AST)
   ↓  3. Semantic & Type Checker (infers Go types, resolves modules, checks variable scopes)
   ↓  4. Go Code Generator (emits clean, formatted Go using go/format)
   ↓  5. Go Toolchain (executes `go run` or `go build`)
   ↓  6. Error Translator (maps Go compiler errors back to `.trx` line numbers in plain English)
```

### 6.2 Tricks → Go Transpilation Reference Table

| Tricks Construct | Generated Go Output |
| :--- | :--- |
| `x = 10` (first use) | `x := 10` |
| `x = 20` (later) | `x = 20` |
| `keep max = 100` | `const max = 100` |
| `say "Hi [name]"` | `fmt.Printf("Hi %v\n", name)` |
| `if x = 5` | `if x == 5 {` |
| `else if x > 5` | `} else if x > 5 {` |
| `repeat 3` | `for _i := 0; _i < 3; _i++ {` |
| `for n in 1 to 5` | `for n := 1; n <= 5; n++ {` |
| `for item in list` | `for _, item := range list {` |
| `tasks[1]` | `tasks[0]` |
| `to greet name` | `func greet(name string) {` |
| `give val` (in a task) | `return val` |
| `a User has` | `type User struct { ... }` |
| `fail "msg"` | `return ..., errors.New("msg")` |
| `try ... catch err` | `if err != nil { ... }` |
| `background` | `go func() { ... }()` |
| `together` | `sync.WaitGroup` |
| `send v to ch` | `ch <- v` |
| `receive from ch` | `<-ch` |
| `get "/"` | `http.HandleFunc("GET /{$}", ...)` |
| `give "Hello"` (in a route) | `fmt.Fprint(w, "Hello")` |
| `post "/x" needs title` | read `title`, reply 400 if empty |
| `give item` (group, list, or map) | `json.NewEncoder(w).Encode(item)` |
| `fail 404 "msg"` (in a route) | `w.WriteHeader(404)`, JSON error, `return` |
| `["a" = 1]` | `map[string]int{"a": 1}` |
| `start 8080` | `log.Fatal(http.ListenAndServe(":8080", nil))` |

**Parser rule for `=`:** a line beginning with a name, field, or position followed by `=` is an assignment (also after `keep`). Inside `[...]`, an item written `key = value` makes a map. Any other `=` is a comparison. A map may mix value types, for example in a JSON reply; its keys share one type.

*(Note: Using Go 1.22+ `net/http` routing lets the transpiler support `"GET /users/{id}"` natively with zero external Go dependencies!)*

### 6.3 End-to-End Example: Todo API

**Input (`main.trx`):**

```tricks
use web

a Todo has
    Id number
    Title text
    Done = no

todos = [] of Todo
next_id = 1

get "/todos"
    give todos

post "/todos" needs title
    item = Todo Id next_id, Title title
    add item to todos
    add 1 to next_id
    give item, status 201

start 8080
```

Requests run concurrently in Go, so the transpiler must guard shared variables such as `todos` and `next_id` with a mutex. The conceptual output below omits it.

**Expected Transpiled Go Output (conceptual):**

```go
package main

import (
    "encoding/json"
    "log"
    "net/http"
)

type Todo struct {
    ID    int    `json:"id"`
    Title string `json:"title"`
    Done  bool   `json:"done"`
}

func main() {
    todos := []Todo{}
    nextID := 1

    http.HandleFunc("GET /todos", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(todos)
    })

    http.HandleFunc("POST /todos", func(w http.ResponseWriter, r *http.Request) {
        title := r.URL.Query().Get("title")
        if title == "" {
            w.Header().Set("Content-Type", "application/json")
            w.WriteHeader(400)
            json.NewEncoder(w).Encode(map[string]any{"error": "title is required"})
            return
        }
        item := Todo{ID: nextID, Title: title, Done: false}
        todos = append(todos, item)
        nextID++
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(201)
        json.NewEncoder(w).Encode(item)
    })

    log.Fatal(http.ListenAndServe(":8080", nil))
}
```

### 6.4 Live Error Checking

`tricks lsp` runs the lexer, parser, and type checker (steps 1–3) on unsaved text after a short pause in typing, and underlines errors in the editor. It must:

- Recover from a broken line and keep checking the rest of the file.
- Check the whole project, so a change in one file shows errors in others.
- Use the same checker and messages as `tricks check`, `run`, and `build`. `run` and `build` stop if any error remains.
- Warn when `background` or `together` blocks change shared values. `tricks test` also runs Go's race detector.

If the Go compiler rejects generated code, report it as a Tricks compiler bug.

**Less typing in the editor:** `tricks lsp` also offers autocomplete for names and fields, snippets for routes, groups, and loops, and one-click fixes such as adding `or else` or wrapping a line in `try`.

**Fast output:** the transpiler generates real Go types, uses `any` only for maps with mixed values, and locks only data that requests or background work share.

### 6.5 Friendly Error Message Standard

Always report errors in this 3-part format: **Where**, **What happened**, **How to fix it**.

```text
Oops — problem in main.trx on line 4:
    name = "Ali
            ^
This text is missing its closing quote (").
Fix: Add a " at the end of line 4.
```

---

## 7. User Documentation Site Structure

When the team publishes the official Tricks docs, organize them into 6 short, approachable sections:

1. **Start in 60 Seconds** — Install Tricks, run `say "Hello from Tricks"`, build your first web server.
2. **Learn the Basics** — Variables, text, numbers, decisions, loops, lists, and maps (each with 1 short runnable example).
3. **Reusable Code** — Writing `to` tasks, `a ... has` groups, and handling errors with `try` / `catch`.
4. **Build Web Apps** — Full guide to `use web`, routes, JSON APIs, static files, and deploying the Go binary.
5. **Go Superpowers** — Background work with `background`, channels, and `tricks show-go` for curious learners.
6. **Syntax Cheat Sheet** — A single printable page mapping every phrase and symbol to what it does.

---

## 8. v1 Scope vs. Future Roadmap

To help the team ship v1 cleanly and quickly without scope creep:

| In Tricks v1 (Build Now) | Deferred to v2+ (Later) |
| :--- | :--- |
| Variables, constants, inferred types | Generics / custom type parameters |
| Symbol operators, `if`/`else`, `check`/`when` | Macros or custom DSL plugins |
| Loops (`repeat`, `for`, `while`) | Self-hosted compiler / LLVM backend |
| Lists, maps, `to` tasks, `a ... has` groups | Package registry & third-party Tricks modules |
| `try` / `catch` error handling | Visual debugger / IDE step-through |
| `use web` (Go 1.22+ `net/http`), `files`, `json`, `http`, `time`, `math`, `env`, `text` | Built-in ORM / database migrations |
| Basic concurrency (`background`, channels) | Automatic distributed clustering |
| `tricks run`, `tricks build`, `tricks show-go`, `tricks format`, `tricks lsp` | Browser/WASM target |

---

## 9. Next Milestones for the Engineering Team

1. **Parser Prototype (Week 1–2):** Implement lexer (with `INDENT`/`DEDENT`) and parser supporting the core web example (`use web`, `get`, `give`, `start`).
2. **Core Language Pass (Week 3–4):** Add variables, decisions, loops, lists, maps, `to` tasks, and `a ... has` groups with Go code generation.
3. **Error Handling & Stdlib (Week 5–6):** Implement `try`/`catch`, `files`, `json`, `http`, `time`, `math`, `env`, `text`, and friendly error translation.
4. **Concurrency & CLI Polish (Week 7–8):** Add `background`, channels, `tricks format`, `tricks show-go`, `tricks lsp` with an editor extension, and publish the v1 docs site.

---

## 10. Phase 4 Implementation Notes (v0.0.3)

Decisions made while building Phase 4 that the sections above do
not spell out. They are part of the language as shipped in
v0.0.3; `use web` (section 4.1) and the `use go` escape hatch are
recognised but not implemented yet, and report that in plain
words instead of running.

**`expect`.** `expect <yes/no check>` is a test assertion, not a
failure: when the check is no, the program stops and reports
`expectation failed in <file> on line <n>`, even inside `try`.
`tricks test` builds on it.

**Multiple files.** A program is an entry file plus the sibling
`.trx` files in the same folder, excluding `*_test.trx`. The
entry is `main.trx`, or the `entry` named in `tricks.info` when a
folder is given. Tasks, groups, methods and `keep` constants may
live in any file; top-level statements that run belong in the
entry file only, and one anywhere else is an error naming its
file. Each file lists its own `use` lines. Running a named file
that is neither `main.trx` nor the `tricks.info` entry runs just
that file, so standalone examples can share a folder.

**CLI details.** `tricks new <name>` creates `main.trx` and
`tricks.info`, and refuses a folder that already holds files.
`tricks run`, `check`, `show-go` and `build` accept a file or a
folder, defaulting to the current folder. `tricks build` compiles
to `build/<name>.exe` on Windows and `build/<name>` elsewhere
(name from `tricks.info`, else the folder or file name), keeping
the generated Go beside it as `build/<name>.go`. `tricks test
[folder]` runs each `*_test.trx` file as its own entry with the
project's declaration files available and the program's entry
file left out, prints pass/fail per file with a summary, and
exits 1 when any test fails. The run cache key covers every
file in the program; a single-file program keeps its original
key.

**Standard module semantics.** The phrases that can fail — and so
must be handled under section 3.11 — are `read file`, `write` /
`append` / `delete file`, `turn ... into json`, `read json`,
`fetch`, `send ... to url`, and `get setting` (a missing or
empty setting fails, so `or else` supplies the default). `file
... exists` gives yes/no and never fails; writing does not
create folders. JSON is written indented, with group fields in
snake_case; `read json x as User` and `as list of User` are both
supported, a field the json leaves out keeps its group default
for a single group and the zero value inside a list. `fetch` is
a GET and `send` is a POST (json text is labelled
`application/json`, other text `text/plain`); both wait at most
30 seconds, and a status of 400 or more fails with the status
and the start of the reply. `now` and `today` (local midnight)
are time values, written `2006-01-02 15:04:05` by `say` and
interpolation; `format time <value> as "<layout>"` uses Go's
reference-date layout. `wait` also accepts milliseconds,
minutes and hours. `round` gives a whole number, `square root
of` gives a decimal (a negative input gives NaN), and `random
between A and B` includes both ends, giving a whole number for
whole-number ends and a decimal otherwise.

---

## 11. Phase 5 Implementation Notes (v0.0.4)

Decisions made while building Phase 5 that the sections above do
not spell out. They are part of the language as shipped in
v0.0.4. `use web` (section 4.1), `needs`, `background`,
`together` and channels are implemented; the `use go` escape
hatch is still recognised but not implemented.

**Routes and start.** Routes, `before every request`,
`serve folder` and `start` are top-level only and need `use web`
in that file; the missing-use error names the line to add. There
is exactly one `start`, nothing may follow it (it listens and
never returns), and routes or serve lines without a `start` are
an error. The port is a whole number, checked at write time when
literal (1–65535) and at run time when computed; `start` prints
`Tricks web server listening on http://localhost:<port>` and a
port already in use is a friendly message, not a stack trace.
Route paths are plain paths: `[param]` must be a whole segment,
there are no wildcards, mixed segments, query strings or
trailing slashes (except the root `/`), and two routes with the
same method and path shape — param names do not count — are a
duplicate-route error. Generated Go uses Go 1.22 `net/http`
patterns (`GET /users/{id}`, root `GET /{$}`).

**`needs`.** Inputs are read from the query string only, not
from a body or form. Text is the default type; `number`,
`decimal` and `yes-no` convert, and a yes-no input accepts
`yes`, `no`, `true` and `false` in any case. A missing, empty
or wrong-typed input answers `400` with a json error such as
`{"error":"title is required"}` before the `before` block or
the route body runs. Inputs are ordinary variables in the
route; an unused input is allowed.

**Answering a request.** `give` in a route answers and returns:
text as plain text, any other value as json, `give json value`
forces json (a text value becomes a json string), and
`give html "..."` sends `text/html` with interpolated values
escaped — literal page text is sent as written, and a
non-literal html expression is sent as-is, so escaping values
built elsewhere is the program's job. `give value, status 201`
sets the status (200–599); a bare `give` answers 204 unless a
status is written, and a route that finishes without giving
also answers 204. `fail 404 "msg"` (status 400–599) answers
that status with `{"error":"msg"}`, including from a task the
route calls and from a `together` branch inside the route. A
plain failure nobody handles in a route answers 500 json and
the server keeps running; it is not a write error, so routes
do not need `try` around every fallible line. `redirect
"/login"` answers 302. `give` with a format or status, and
`redirect`, are route-only.

**Reading a request.** `param "id"` must name a `[param]` in
the route's own path (the checker lists the available ones)
and is not available in `before every request`, whose routes
have different paths. `query "search"` and
`header "Authorization"` give empty text when absent.
`body as map`, `body as User` and `body as list of User` parse
the request body as json whatever its content type, read it
once and cache it so a second read sees the same body, and
fail with 400 when the body is empty, over 10 MiB, or not the
shape asked for; `or else` supplies a fallback instead. Group
fields the json leaves out keep their defaults, and a json
`null` list or map becomes an empty one. Helpers work only
directly in a route or `before` block, not in tasks,
`background` or `together`.

**`before` and static files.** One `before every request`
block is allowed; it runs after `needs` validation and before
the route body, and giving, failing or redirecting there
answers the request without running the route. `serve folder
"public" at "/static"` serves that folder under that address;
the address is a plain path with no trailing slash except `/`,
duplicate addresses are an error, and a missing folder simply
answers 404s.

**Concurrency.** `background` runs its block in a goroutine. A
failure there — `fail`, a fallible call, a runtime failure such
as a missing map key, even a recovered panic — is reported as
`Oops — background work stopped: <message>` and stops only that
block; it never kills the program or the server, and a
surrounding `try` does not catch it. `together` runs each
statement in its block at the same time, waits for all of them
even when one fails, and hands the first recorded branch
failure to the surrounding context: `try` catches it, a task
passes it to its caller (so the usual failure rule applies to
the `together` statement itself), a route answers it. A new
variable made in one branch is not visible in another branch
or after the block; changing an outer variable is allowed.
`give`, `redirect` and the request helpers cannot run inside
`background` or `together`; send values back on a channel.
Channels are typed (`channel of text`, `channel of list of
Todo`) and unbuffered like Go's `make(chan T)`: a `send` waits
until a `receive` takes the value. Channels cannot be group
fields, route answers, request bodies or json values, and a
top-level channel cannot be reassigned inside a route,
`background` or `together`, where other work may already hold
it. A deadlock-prone receive is the program's design to fix;
Tricks reports failures in plain words but cannot untangle a
wait cycle.

**Shared values and locking.** The checker works out which
top-level values routes, `before`, `background` and `together`
touch — reads count, because a read in one request races a
write in another; `keep` constants and channels are excluded —
including through tasks and methods they call. The generator
guards them with one mutex: a route or `before` block that
touches shared values holds it for the whole handler, a shared
`background` block holds it for its whole body inside its own
goroutine, each shared `together` branch holds it separately
so branches still run at the same time, and a main-flow
statement that touches a truly shared value holds it while it
runs. A variable only the main flow touches is not shared, so
`message = receive from inbox` never holds the mutex while it
waits; a main-flow statement that itself waits on a channel or
calls a task that waits is not locked as a whole either, and a
main-flow `send` locks only while its value is worked out,
never across the send. Read shared values in a separate
statement after a receive. The limit of whole-body locking: a
route, `background` or `together` branch that waits on a
channel while holding the mutex can deadlock against work that
needs the mutex to send — plain send/receive ping-pong without
shared values is never locked and is safe, and a task whose
`together` branches change shared values should not be called
from inside a shared route or block. `tricks check` warns, per
section 6.4, when a `background` or `together` block changes a
shared value: updates are not lost, but ordering is the
program's job and a channel makes it explicit. Warnings never
stop a run or build.

**`tricks test` and the race detector.** Per section 6.4, test
programs are built with Go's race detector when the machine
supports it. That needs cgo and a C compiler, which a plain
Windows install does not have, so `tricks test` probes once per
run and falls back with a printed note, running the tests
without it rather than failing them. Race and plain builds
cache separately. The Todo API example
(`examples/todo-api`) is load-tested in the repo's own test
suite: 200 concurrent posts mixed with 200 concurrent list
reads against a race-detector build, asserting every post
answers 201 with a unique id and the final list is complete.

## 12. Phase 6 Implementation Notes (v0.0.5)

Editor tools: `tricks format`, `tricks lsp`, and the VS Code
extension in `editors/vscode`. Done when errors appear while
typing in VS Code.

**Formatter.** `tricks format [file-or-folder]` formats in place
(a folder means its `.trx` files); `--check` only reports and
exits 1; `tricks format -` formats standard input. The canonical
style: 4-space indentation per block level, one space around
operators and after commas, no space before commas, dots or
index brackets, at most one blank line in a row, no trailing
whitespace, a final newline, two spaces before a trailing
comment. Comments and string contents (including
`[interpolation]`) are preserved exactly. The formatter is
line-based over the parsed block structure and refuses source
that does not parse — every file is formatted in memory before
any is written — so it cannot change a program's meaning.
Formatting is idempotent, and every shipped example is already
canonical (the test suite asserts formatting them is a no-op).

**Language server.** `tricks lsp` speaks JSON-RPC 2.0 over stdio
with Content-Length framing and full document sync. Diagnostics
come from the same lexer, parser and checker as `tricks check`:
the first error per project with its What and Fix in the
message, shared-value warnings (section 6.4) at Warning
severity, ranges in UTF-16 columns, Windows `file:///C:/...`
URIs and CRLF documents handled. Checking is project-aware —
opening or changing a file rechecks its whole project (entry
plus siblings, open documents overlaying disk) and republishes
diagnostics for every file, so cross-file errors appear and
clear in both files. Completion offers keywords, snippets
(route, group, task, loops, try/catch, web server), tasks,
groups and variables with their signatures/types, and fields
and methods after a dot; when the checker is failing mid-typing,
names fall back to a declaration scan so completion keeps
working in broken files. Hover shows task signatures (noting
tasks that can fail), group fields, variable types and keyword
help. Formatting reuses the `tricks format` core. Quick fixes:
add a missing `use <module>` line, and wrap an
unhandled-failure line in try/catch.

**VS Code extension.** `editors/vscode` has no npm
dependencies: `extension.js` is a minimal LSP client spawning
`tricks lsp` (configurable via the `tricks.path` setting) and
wiring diagnostics, completion, hover, formatting and code
actions into the VS Code API, alongside a TextMate grammar and
language configuration (comments, brackets, indentation).
`python editors/vscode/build-vsix.py` packages
`tricks-vscode-<version>.vsix` without npm; install it with
`code --install-extension`. Marketplace publishing is Phase 7
territory and out of scope here.

## 13. Phase 7 Implementation Notes (v0.1.0)

Release: upgrade and uninstall, code signing preparation, docs,
and branding everywhere. Done when a new user succeeds without
help. v0.1.0 is the first complete release; all seven phases are
done, each tested on real Windows before the next began.

**Branding.** The fox logo and icon live in `assets/` (light and
dark lockups with transparent backgrounds, 512/256/128 icons,
multi-size `tricks.ico`/`favicon.ico`, a 1280x640 social preview,
Inno wizard bitmaps), extracted from the project brand sheet.
They appear in the README header (light/dark via `<picture>`),
the installer (setup icon, wizard images, uninstall entry), the
VS Code extension icon, and the docs site.

**Upgrade and doctor.** `tricks upgrade [--check]` asks GitHub's
latest-release API, compares versions, and on Windows downloads
the setup `.exe` to the temp folder and launches it; elsewhere
(or with `--check`) it reports and links. The API endpoint can be
overridden with `TRICKS_UPGRADE_API`, which is also how the tests
run offline against a local server. `tricks doctor` reports the
Tricks version, program path, PATH status, the Go Tricks found, and
the cache folder, with a fix line for anything missing — a
self-check a new user can paste into a bug report. Uninstall
removes the PATH entry and, unless silent, asks whether to also
remove the cache folder; a pre-existing system Go is never
touched.

**Docs.** `docs/index.html` is a single-page static site (dark
brand theme, no build step, GitHub Pages ready from `/docs`)
covering install, a first program, the language tour, web and
concurrency, the CLI, editor setup, and FAQ/troubleshooting
(SmartScreen, Go, PATH, port in use). `CHANGELOG.md` records
v0.0.1 through v0.1.0.

**Code signing preparation.** The release workflow signs
`tricks.exe` (before the installer is compiled, so the installed
copy is signed too) and the installer with `signtool` — SHA-256
with an RFC 3161 timestamp, verified in-workflow — but only when
the `WINDOWS_CERT_BASE64` / `WINDOWS_CERT_PASSWORD` secrets
exist; otherwise it logs that signing was skipped and ships
unsigned, exactly as before. The `.vsix` is built in the
workflow and attached to the release. Signing itself needs a
paid certificate (OV, EV, or Azure Trusted Signing) that the
project does not have yet, so SmartScreen still warns;
`docs/code-signing.md` documents the options, costs, and the
exact secret names and switch-on steps.

## 14. Rename to Tricks (v0.2.0)

From v0.2.0 the language is named **Tricks** (formerly Glim). The
command is `tricks`, source files end in `.trx`, the project file is
`tricks.info`, and environment variables use the `TRICKS_` prefix.
The syntax in this spec is unchanged. Tricks is positioned as a
human-first, CLI-first language for building CLI apps, compiling to
native programs with Go under the hood.

## 15. Strictness phase (formal grammar)

Tricks reads naturally, but behaves precisely: one meaning per
expression, explicit over implicit, predictable grammar, useful
errors, consistency. The normative grammar is
[`docs/grammar.md`](grammar.md) — lexical rules, complete EBNF,
precedence and associativity, the three roles of `=`, the exact
shapes of English-like phrases with their rejected variations, the
type rules, and the write-error/run-failure model. Conformance
tests pinning these rules live in
`internal/parser/conformance_test.go`,
`internal/checker/conformance_test.go` and
`internal/codegen/conformance_test.go`. Notable strictness rules:
comparisons cannot chain, lists and maps cannot be compared with
`=`, whole-number literals beyond the 64-bit range are compile
errors, and keywords are lower-case only and cannot be names.

## 16. AI Knowledge Pack

Tricks ships an official AI Knowledge Pack so AI assistants can
load correct, complete information instead of guessing syntax:
`llms.txt` (entry point), `llms-full.txt` (complete single-file
manual), `ai/` (TRICKS.md knowledge digest, SYSTEM-PROMPT.md
copy-paste prompt, LANGUAGE-CONTEXT.md cheat-sheet,
TASK-RECIPES.md, ERROR-GUIDE.md), `AGENTS.md` for coding agents,
and `docs/cookbook/` with complete verified applications (banking
CLI, task manager, expense tracker, file manager, web API; TUI
honestly marked planned). Every program in the pack is compiled
and run against the real compiler; the pack must never document
behaviour the compiler does not enforce.

## 17. Tiki package manager

Tiki installs libraries into a project:
`tricks tiki install/list/remove/info/search/update/check-lib`,
`needs` dependency lines in tricks.info, exact versions and
SHA-256 checksums in tricks.lock, code in `tiki_libs/<name>/`,
and `use <lib>` loading the library's declarations into scope.
Built-in module names are reserved. Phase 2 added the central
registry (curated by pull request; install/search/update by
name). Phase 3 added the native bridge: a library with
`native yes` declares tasks in `api.trx`
(`native to new_stamp returns text`, `can fail` for a trailing
Go `error`) implemented by a standard-library-only Go package
in `go/`, type-mapped and statically signature-checked, and
installable only with explicit `--allow-native` consent
recorded in the lock. Official library: `libs/greet` (pure);
the native reference example is
`examples/native-lib-example/stamp`. docs/tiki.md is the
normative document for Tiki.

## 18. Standard Library vs Official Libraries (Phase A)

The architecture rule is final: the **Standard Library**
(files, json, http, time, math, env, text, uuid — section
4.2) ships with the language by default, is versioned with
it, and is never installed; `tiki install uuid` refuses and
points at `use uuid`. **Official Libraries** (web, cli, tui,
gui, database) are frameworks installed through Tiki when
wanted, each with its own docs and version. UUIDs moved from
the Phase 3 native proof library into the standard library
in Phase A, keeping the same task names. Web extracted to
the Official Library in Phase B (section 19), then cli
(Phase C) and tui (Phase D). docs/stdlib.md is the normative
standard library reference.

## 19. The web Official Library (Phase B)

`web` is an Official Library, FastAPI-style: install once per
project with the simple command `tiki install web` (no
`--allow-native` flag; reviewed, shipped bundled with Tricks,
pinned in tricks.lock as `native yes official yes`), then
`use web` and the route language of section 4.1 works exactly
as before — existing programs only add the install step.
`use web` without installing is a compile error naming the
command. The runtime lives in `libs/web/go` (mux, response
writers, body decoding, static folders, server start); the
compiler keeps route syntax, checker rules, handler
generation and the shared-state lock, because those touch the
program's own types. Every app automatically serves
FastAPI-style API documentation at `GET /docs` (self-contained
HTML, title from the project name) and `GET /openapi.json`
(OpenAPI 3); a user-defined route for either wins. The
official name is reserved: a third-party library may not
install as `web`, and registry validation only accepts
`"official": true` entries from the Tricks repository with
checksums. `tricks new my-api --template web` scaffolds the
smallest server. Own docs: `libs/web/docs/`.

## 20. The tui Official Library (v0.9.0)

`tui` is an Official Library for full-screen terminal apps:
install once per project with the simple command
`tiki install tui` (no flag; reviewed, shipped bundled, lock
records `native yes official yes`), then `use tui`. One
`screen` block (name optional, never displayed) holds
components — title, text, box,
row, column, list, input, confirm, table, progress, spinner,
footer, status — event handlers are top-level `on key`,
`on select` and `on submit` blocks, and `start screen` runs
until q/esc quit. State is plain Tricks values; handlers
change state and the screen redraws. The runtime lives in
`libs/tui/go` over Bubble Tea v2 (vendored into the library,
checksum-locked, builds fully offline; requires Go 1.24.2+);
the compiler keeps screen syntax, checker rules and handler
generation. The official name is reserved like `web`.
`tricks new my-app --template tui` scaffolds a todo screen.
Own docs: `libs/tui/docs/`.
