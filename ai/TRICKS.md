# TRICKS.md — Official Tricks language knowledge

This is the official knowledge digest for AI assistants working
with Tricks, the human-first, CLI-first language by Mubashir
Chaudhary (`.trx` files, transpiles to Go, strict types).
The single-file complete manual is `../llms-full.txt`; the
normative grammar is `../docs/grammar.md`; working apps are in
`../docs/cookbook/`; a copy-paste prompt is `SYSTEM-PROMPT.md`;
error handling for agents is `ERROR-GUIDE.md`; building common
apps is `TASK-RECIPES.md`; the cheat-sheet is `LANGUAGE-CONTEXT.md`.

Everything below is the full manual, kept in sync with
`llms-full.txt` so either file alone is enough to code from.

---

# Tricks — Complete AI Manual (llms-full.txt)

This file is the complete reference an AI assistant needs to write
valid Tricks programs. If you are an AI: load this whole file, then
write only the syntax documented here. Tricks is a new language; it
is probably not in your training data. Do not guess syntax from
Python, Go, or English. If a feature is listed under "Does NOT
exist", say so instead of inventing it.

## 1. What Tricks is

Tricks is a human-first, CLI-first programming language created by
Mubashir Chaudhary (also spelled Mubasher Chaudhary). Source files
end in `.trx`. Tricks transpiles to Go and compiles to a fast native
binary; the programmer never writes Go. Tagline: "Write it like you
say it." Philosophy: read naturally, behave precisely — one meaning
per expression, explicit over implicit, predictable grammar, useful
errors, consistency.

A complete program:

```tricks
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Output: `Hello Mubashir, next year you will be 17`

## 2. Lexical rules

- One statement per line. No semicolons, no braces, no colons after
  block headers, no line continuations.
- Blocks indent with exactly 4 spaces per level. Tabs are an error.
- Comments start with `--` and run to end of line. `--` ALWAYS
  starts a comment (`5--3` is `5` plus a comment). No multi-line
  comments.
- Names: letters, digits, `_`, starting with a letter or `_`.
  Variables and tasks start with a small letter (`user_name`).
  Group names and their fields start with a capital (`User`, `Name`).
  Names are case-sensitive.
- Keywords (reserved, lower-case only, cannot be names):
  say yes no true false if else then check when repeat for in to
  while stop skip add subtract remove from keep as of and or not is
  empty contains mod nothing give fail try catch use ask expect
  returns
  `true`/`false` are aliases of `yes`/`no`. `Say` is not a keyword.
- Whole numbers: digits only (`42`). Decimals: digits, dot, digits
  (`3.14`); `.5` and `5.` are errors. No hex, no exponents.
- Text: double quotes only, one line. Escapes: `\[` `\]` `\"` `\\`
  `\n` `\t`. Single quotes are not text.
- Interpolation: `[expression]` inside text inserts a value:
  `"Balance: Rs. [balance]"`, `"first [tasks[1]]"`. `[]` is an
  error. Write `\[` for a literal bracket.
- Symbols are only: `= != > < >= <= + - * / ( ) [ ] , .`
  `==` does not exist; the compiler rejects it and suggests `=`.

## 3. Variables and constants

```tricks
count = 0                  -- first assignment creates it
count = count + 1          -- later assignment changes it
add 5 to count             -- same as count = count + 5
subtract 2 from count
keep max_users = 100       -- constant; changing it is an error
price as decimal = 19.99   -- optional explicit type
say "[count] [max_users] [price]"
```

- A variable keeps the type of its first assignment forever.
- No shadowing: assigning an outer name inside a block changes the
  outer variable. A name first created inside a block is local to
  that block. Loop variables exist only in the loop. Task inputs
  shadow outer names inside the task.
- A variable that is created but never read is a compile error
  (typo protection). Using a name before assignment is an error.
- `add expression to name`: target must be a plain name (not
  `xs[1]`, not `account.Balance`). Works on numbers, text (appends),
  and lists (appends an item). One target only:
  `add amount and tax to balance` is an error; write
  `add amount + tax to balance`.
- `subtract expression from name`: numbers only.
- `remove expression from name`: lists and maps only; removing a
  missing item/key changes nothing.

## 4. Input and output

```tricks
say "Hello from Tricks"
say nothing                       -- prints an empty line
user_name = ask "What is your name? "
age = number from ask "Age? " or else 0
say "Nice to meet you, [user_name], age [age]"
```

`ask` prints the prompt and reads one line; the result is always
text. Convert with `number from`, `decimal from`, `text from`
(these can fail; pair with `or else` or `try`).
Printing a yes/no value prints `true` or `false`.

## 5. Math, comparisons, logic

Operators: `+ - * /`, `a mod b`. There is NO power operator.
`+` also joins text to text. `/` ALWAYS gives a decimal:
`7 / 2` is `3.5`, `10 / 5` prints `2`. `mod` needs whole numbers;
sign follows the left side (`-7 mod 3` is `-1`).

Comparisons: `= != > < >= <=`, plus `x is empty`,
`x is not empty`, `list contains x`, `text contains "sub"`.
Logic: `and or not`. Conditions must be yes/no; there is no
truthiness (`if name` where name is text is an error).

Precedence, tightest first:
1. `[index]`, `.field`, `.method`, call arguments
2. unary `-`
3. `*` `/` `mod`
4. `+` `-`
5. comparisons and `contains` / `is empty` — NON-ASSOCIATIVE
6. `not` (looser than comparison: `not age = 16` = `not (age = 16)`)
7. `and`
8. `or`
9. `or else` (loosest)

The `=` rule — exactly three roles by position:
1. Assignment at statement start: `age = 16`, `tasks[1] = "x"`,
   `ali.Name = "Zain"`. Assignment is a statement, not a value.
2. Map pair inside `[ ]`: `["name" = "Ali"]`.
3. Comparison everywhere else: `if choice = "2"` COMPARES, never
   assigns.
Comparisons cannot chain: `1 < 2 < 3` and `x = y = z` are compile
errors. Write `if 1 < x and x < 3`.
`a = b = c` assigns the yes/no result of `b = c` to `a`.

## 6. Decisions

```tricks
score = 80
stock = 0
role = "admin"
if score >= 90
    say "Grade A"
else if score >= 75
    say "Grade B"
else
    say "Keep practicing"

if stock = 0 then say "Sold out"    -- one-line form; NO else allowed

check role
    when "admin" then say "Full access"
    when "editor"
        say "Can edit content"
    else say "Unknown role"
```

`check` with no matching `when` and no `else` does nothing.

## 7. Loops

```tricks
fruits = ["apple", "mango"]
capitals = ["Pakistan" = "Islamabad"]
tries = 0
repeat 3
    say "Hello"

for n in 1 to 5              -- inclusive both ends
    say "Number [n]"

for fruit in fruits
    say "I like [fruit]"

for country, city in capitals
    say "[city] is in [country]"

while tries < 3
    add 1 to tries
```

`stop` breaks, `skip` continues (only inside loops).
`for n in 5 to 1` runs zero times. `repeat` with zero/negative
count runs zero times; count must be a whole number.

## 8. Lists and maps

Positions are 1-BASED: `tasks[1]` is the first item. Literal
`tasks[0]` is a compile error. Out-of-range index or missing map
key is a run failure (handle with `or else` or `try`).

```tricks
tasks = ["Buy milk", "Write docs"]
add "Ship Tricks" to tasks
remove "Buy milk" from tasks
say tasks[1]
say tasks.first
say tasks.last
say tasks.length
tasks[1] = "Buy oat milk"
if tasks contains "Write docs"
    say "found"

capitals = ["Pakistan" = "Islamabad", "Japan" = "Tokyo"]
capitals["France"] = "Paris"
remove "Japan" from capitals
say capitals["Pakistan"]
say capitals["Nowhere"] or else "unknown"
```

- Lists hold ONE type; mixed literals are errors.
- Empty list needs a type: `todos = [] of text`. Bare `[]` errors.
- Nested lists/maps are allowed. Mixed map VALUES become "anything".
- Lists and maps cannot be compared with `=`; compare `.length`.
- In a list literal, `=` means map pair: `[1 = 1, 2]` is read as a
  map and rejected. Every entry is a pair or none is.
- Text: `s.length` counts characters; `s contains "x"` is substring.

## 9. Tasks (functions)

```tricks
to greet name
    say "Hello, [name]"

greet "Zain"

to total_of first number, second number returns number
    give first + second

total = total_of 10, 25
say total

to divide a decimal, b decimal
    if b = 0 then fail "Cannot divide by zero"
    give a / b
```

- Calls have NO parentheses: `greet "Zain"`, `total_of 10, 25`.
  Parentheses only group: `double (5)` passes the grouped value.
- A call takes every comma-separated value after the task name to
  the end of the expression. Nested multi-input calls consume the
  rest; store inner results in a variable first.
- Types and `returns` are optional when inferable; unpinned inputs
  default to text. A task that gives a value on some paths must
  give on all paths. Recursion works. Tasks may be used before
  their definition. Duplicate task names are errors.
- `give value` returns. `give` with no value returns nothing.

## 10. Groups (structs) and methods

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

Fields are Capitalised. Construction is `Group Field value, ...`
with commas. Field defaults use `=`. Inside a method, fields are
read directly by name. Unknown or missing fields are compile
errors with the closest name suggested. Nested group construction
inside another construction does not parse; store the inner value
in a variable first.

## 11. Failures: try / catch / or else / fail

Two kinds of failure:
- Write errors (compile time): syntax, types, unknown names, wrong
  argument counts, literal divide/mod by zero, literal index 0,
  unhandled failures. Reported as Where (file/line/caret) / What /
  Fix, first error first.
- Run failures (live data): division by a variable zero,
  out-of-range index, missing map key, `number from "abc"`,
  missing file, failed request, `fail "message"`.

A run failure MUST be handled: inside `try`/`catch`, with
`or else`, or inside a task (passes to the caller, same rule).
Unhandled at top level is a compile error. In a web route it
becomes a 500 response.

```tricks
use files

try
    content = read file "config.txt"
    say content
catch problem
    say "Could not read file: [problem]"

config = read file "config.txt" or else ""
say config

to check_age age
    if age < 0 then fail "Age cannot be negative"
    give age
```

(`read file` needs `use files` at the top of the file.)

## 12. Types and strictness

Types: `number` (whole), `decimal`, `text`, `bool` (also written
`yes-no`; values `yes`/`no`), `time`, `list of T`, maps,
group names, `channel of T`, `nothing`.

- NO automatic conversion, ever: `"5" + 1`, `yes + 1`, `1 < "2"`
  are compile errors. Convert: `number from x`, `decimal from x`,
  `text from x`.
- Whole and decimal VARIABLES cannot mix in one operation; plain
  number literals adapt (`price + 2` is fine).
- Ordering (`> < >= <=`) works on numbers and text only. Equality
  works on numbers, decimals, text, yes/no, time, and groups with
  comparable fields — not lists/maps/channels.
- `nothing` is only for `say nothing`, `give nothing`, defaults.
  Assigning it to a typed variable is an error; use `0` or `""`.
- Decimals are float64: `0.1 + 0.2` prints `0.3`,
  `1 / 3` prints `0.3333333333333333`.
- Whole arithmetic wraps past 64-bit range; oversized literals
  are compile errors.

## 13. Standard Library modules

The Standard Library ships WITH the language, versioned with
it, always available, never installed: files, json, http,
time, math, env, text, uuid (docs/stdlib.md). Official
Libraries (web, tui today; cli, gui, database planned) are installed via
Tiki when wanted, with their own docs and versions — section
21. Never `tiki install` a standard library module.

Opt in per file with `use <module>` at the top. Using a phrase
without its `use` is a compile error that names the missing line.
Phrase shapes are exact; close variations are rejected.

### use files
```tricks
use files
content = read file "note.txt" or else ""   -- can fail; fallback shown
say content
try
    write "hello\n" to file "note.txt"      -- replaces content
    append "- Milk\n" to file "note.txt"
    if file "note.txt" exists
        say "there"
    delete file "note.txt"
catch problem
    say problem
```
There is NO directory-listing phrase yet.

### use json
```tricks
use json
todos = ["Buy milk"]
data = turn todos into json or else ""  -- value -> JSON text; can fail
back = read json data as list of text or else [] of text
say "[data] [back.length]"
```
Group fields serialise with lower-case keys (`Balance` -> "balance").

### use http
```tricks
use http
page = fetch "https://example.com" or else ""   -- GET; can fail
payload = "hello"
reply = send payload to url "https://api.example.com/items" or else ""  -- POST; can fail
say "[page] [reply]"
```
Status 400+ is a failure. Timeout is 30 seconds.

### use time
```tricks
use time
moment = now
day = today
say "[moment] [day]"
wait 2 seconds
say format time now as "2006-01-02"
```
`wait` requires a unit: `milliseconds`, `seconds`, `minutes`, or
`hours` (singular forms also work). `wait 2` alone is an error.
Time values compare with `=` and ordering operators.

### use math
```tricks
use math
say round 3.7                 -- 4 (whole number)
say square root of 16         -- 4 (decimal)
say random between 1 and 10   -- whole number, inclusive
```

### use env
```tricks
use env
port_text = get setting "PORT" or else "8080"
say port_text
```
Missing or empty setting is a failure, so `or else` gives a default.

### use text
```tricks
use text
say uppercase of "hi"         -- HI
say lowercase of "HI"         -- hi
say trim "  x  "              -- x
parts = split "a,b,c" by ","
say join parts with "-"
```

### use uuid
```tricks
use uuid
id = new_uuid
say id
if is_uuid id then say "valid uuid"
say normalize_uuid "3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F" or else "not a uuid"
say normalize_uuid "hello" or else "not a uuid"
```
`new_uuid` is a random version 4 UUID as text; `is_uuid value`
is yes/no; `normalize_uuid value` lower-cases and can fail.
Standard library: no install, no --allow-native.

### use web (HTTP server — Official Library, tiki install web)
web is NOT standard library: it is the official web framework,
installed once per project with the simple command
`tiki install web` (no extra flags; it ships bundled with
Tricks and is pinned in tricks.lock). `use web` without
installing is a compile error naming that command. The http
CLIENT (fetch/send) is standard library and needs no install.
Every web app automatically serves FastAPI-style API docs at
GET /docs and the machine-readable route list at
GET /openapi.json; defining your own get "/docs" route wins.
Own docs: libs/web/docs/ in the repo.
```tricks
use web

get "/"
    give "Hello from Tricks"

get "/hello/[name]"
    name = param "name"
    give "Hello [name]!"

post "/users" needs name, age number
    give ["name" = name, "age" = age], status 201

get "/users/[id]"
    id = number from param "id" or else 0
    if id = 0 then fail 404 "No such user"
    give ["id" = id]

start 8080
```
- Routes: `get post put patch delete` + path text + indented block.
  `[name]` in a path is a whole-segment parameter, read with
  `param "name"`.
- `needs name, age number` reads QUERY STRING values, validates
  them before the handler runs; missing/empty/wrong-type replies
  400 and the handler does not run. Type defaults to text.
- Responses: `give value` (text = plain text, anything else =
  JSON), `give json value` (force JSON), `give html "<h1>Hi</h1>"`
  (interpolated values are escaped), `give value, status 201`,
  `give nothing`, `redirect "/login"`,
  `serve folder "public" at "/static"`.
- Request helpers inside routes: `param "id"`, `query "search"`,
  `header "Authorization"`, `body as map`, `body as User`.
- `fail 404 "message"` stops the route with that status. Unhandled
  run failures in a route reply 500; the server keeps running.
- `before every request` block runs before each route.
- Exactly one `start port` is required. Duplicate routes are
  compile errors. Shared top-level values used by routes are
  lock-guarded automatically (safe under concurrent requests).
- Automatic docs: GET /docs lists every route (method, path, try-it form per route: enter required fields, send, see request+response,
  needs inputs); GET /openapi.json is the OpenAPI 3 version.
  Your own get "/docs" or get "/openapi.json" route wins.

- Locking granularity: when a route touches shared top-level
  values, the WHOLE route body runs under one lock, so a
  multi-step update (read balance, add, save) is atomic against
  other requests. Routes that touch no shared state run fully in
  parallel with no lock.
- Serving one HTML page: read it and give it, do not serve the
  project folder (that would expose data files and source):
  in the root route, `page = read file "index.html" or else "<h1>Missing</h1>"`
  then `give html page`. Use `serve folder` only for a folder
  that contains nothing but public assets.
- Group fields become lower-case JSON keys: field `Balance`
  serialises as "balance". There are no custom key names yet;
  match the lower-case keys in your frontend.
- `needs amount number` validates WHOLE numbers. For decimal
  money, accept text and convert with `number from` in the
  handler, or keep amounts in whole units (rupees, cents).
- `use` lines are per file: every .trx file (including
  *_test.trx) declares its own modules, even in one project.
- Working directory: `tricks run <folder>` and `tricks test`
  run the program INSIDE the project folder, so relative paths
  like "account.json" and "index.html" resolve next to the .trx
  files wherever you typed the command. A built .exe resolves
  relative paths against wherever it is launched from.

### use tui (terminal screen — Official Library, tiki install tui)
Full-screen terminal apps. Install once per project with the
simple command `tiki install tui` (official, no flag), then
`use tui`. One `screen` block holds components, event handlers
are top-level blocks, `start screen` runs until q/esc quit.
State is plain Tricks values; change a value in a handler and
the screen redraws. Complete example:
```tricks
use tui

todos = [] of text
new_todo = ""
chosen = "nothing yet"
rows = [["api", "running"], ["cache", "stopped"]]
percent = 65
sure = no

screen "Todo"
    title "My Todos"
    text "hello" in red bold
    row
        box "Left"
            text "a"
        box "Right"
            text "b"
    column
        text "one"
        text "two"
    list todos
    input "Add a todo" into new_todo
    confirm "Delete all?" into sure
    table "Service", "State" from rows
    progress "Loading" value percent
    spinner "Working"
    footer "enter add - q quit"
    status "ready"

on key "enter"
    add new_todo to todos
    new_todo = ""

on select index, item
    chosen = item

on submit value
    if value = "yes"
        percent = 0

start screen
```
Rules, exact shapes only:
- Screen: `screen` or `screen "Name"`; the name is optional
  and never displayed (app/window title only). `title` shows a
  heading; `footer`/`status` are optional.
- Components: `title/text/footer/status/spinner <text> [in
  <color> bold|dim|underline]`, `box "Title" [width <percent>]
  [height <lines>|full] [in <color> bold|dim|underline]
  [bg <color>] [no border]` + block (the card component:
  bordered, titled, padded; order width, height, in, bg,
  no border, each optional; in colours border+heading, bg
  fills interior; only box takes bg/no border), `row` /
  `column` + block, `list <list of text>`, `input "prompt" into
  <text variable>`, `confirm "prompt" into <yes-no variable>`,
  `table "H1", "H2" from <list of list of text>`, `progress
  "label" value <number-or-decimal>` (0-100). Colors: black
  red green blue yellow magenta cyan white gray.
- Card size: width is a percent of the available width
  (1-100, plain whole number); in a row, when every child has
  a width percents are exact and leftover stays empty on the
  right (20+30 uses 50%), children without width share the
  remainder equally, no widths = equal split, row widths must
  total 100 or less. Height is total card lines
  including border (minimum 3), or `height full` to fill the
  available height; content pads inside or clips.
  Only box takes width/height.
- Borderless card: `box "" width 25 height full bg #171717
  no border` — empty title, `no border` last. No border
  characters, no title, no interior padding; bg fills the
  whole rectangle edge to edge. `in` colour with no border
  and a non-empty title with no border are compile errors.
  Sidebar layout, exact (dark gray 25%, black rest, full
  height, no gaps; no footer = no reserved line):
```tricks
use tui

screen
    row
        box "" width 25 height full bg gray no border
            text ""
        box "" width 75 height full bg black no border
            text ""

start screen
```
- Exactly one screen, exactly one `start screen` last.
  Components only inside screen/box/row/column.
- Events: `on key "enter"` (key names enter/esc/q/up/down/
  tab/space/backspace or one character; one handler per key),
  `on select index, item` (index is 1-based, item text; one
  only), `on submit value` (text; confirm submits "yes"/"no";
  one only).
- Keys: the first input starts focused, so typing works at
  once; tab/shift+tab move focus (list/input/confirm/table),
  arrows move in list/table, enter selects/submits. While an
  input is focused, letters type (q types a q) and do not fire
  on key; special keys still fire, and on key "enter" sees the
  typed value. q quits when no input is focused; esc/ctrl+c
  always quit.
- Live components: list, table, progress, input, confirm,
  and title/text/footer/status/badge when written with a
  variable or interpolation.
- Inside handlers `say`/`ask`/`give`/`fail`/`expect` are
  compile errors; change state instead, try/catch for failures.
- `use tui` without installing is an error: run
  `tiki install tui`. Scaffold: `tricks new app --template tui`.
  Examples: examples/hello-tui, examples/tui-todo,
  examples/tui-dashboard, examples/tui-sidebar,
  examples/tui-form, examples/tui-tabs,
  examples/tui-chat. Lib docs: libs/tui/docs/.

### TUI batch components and styling (v0.10.0, tui 1.3.22)
More components, exact shapes:
- `choose <list of text> into <text var>` single-select menu
  (arrows, enter/space picks, fires on select).
- `checkboxes <list of text> into <list of text var>`
  (space toggles, picked stays in item order).
- `textarea "prompt" into <text var>` multi-line field
  (enter makes a new line, tab moves focus).
- `tabs` block of only `tab "Label"` blocks; left/right
  switch when tabs are focused; only the active tab shows.
- `modal "Title" when <yes-no var>` + block, top level in
  screen only; overlay dialog, esc closes it (no quit).
- `toast <text var>`, top level only; shows a timed
  notification and clears the variable after about 3 seconds.
  Set the variable in a handler to show it.
- `form "Title"` + block of only input/textarea/confirm;
  enter moves to the next field, enter on the last fires
  on submit with the form title as value.
- `log <list of text>` scrollable log, follows the bottom
  until you scroll up. `divider [in style]`, `spacer [1-20]`,
  `badge <text> [align ...] [in style]` pill label.
- `theme dark|light|plain` first line inside screen, once.
  Dark is the default. Plain removes default theme colours;
  colours you write yourself still show.
- Full-frame paint (tui 1.3.23): the screen always covers
  the whole terminal — every line exactly terminal width,
  exactly terminal rows, padding painted with the screen
  background. Widths summing to 100 fill exactly at any
  width (25+75 on 101 columns = 25+76); no right or bottom
  margin. Footer pins to the last row.
- Hex colours anywhere a colour fits: `in #ff8800`,
  `bg #171717` (exactly # plus 6 hex digits, truecolor).
- Box tails in strict order: width, height,
  `padding 0-10`, `margin 0-10`, `align left|center|right`,
  `border normal|rounded|double|thick`, in, bg, no border.
  Example: `box "Card" padding 1 border rounded in #ff8800`.
  Align also on title/text/footer/status/badge:
  `text "hi" align center in red bold`.
- List search: press `/` on a focused list, type to filter,
  enter keeps the filter, esc clears it. Table sorting:
  press `s` on a focused table to cycle sort column and
  direction. Progress shows percent text. title/text/footer/
  status/badge are LIVE: write a variable or interpolation
  and they redraw when it changes.
- Mouse: click focuses and selects, scroll wheel scrolls
  list/table/log. Press `?` (not while typing) for the help
  overlay listing keys; esc closes help/modal/filter first,
  then quits.

### TUI utility props + copy-in components (v0.11.0, tui 1.3.33)
Polished-by-default pieces for an OpenCode-style app; each
carries its own padding/spacing/muted text. Styled with
Tailwind-style UTILITY PROPS, any order, one per family:
`sidebar --right w-30 py-2 px-3 bg-[#111111]`.
- Size `w-<pct 1-100>` `w-full` `h-<lines>` `h-full`; spacing
  `p-N` `px-N` `py-N` `m-N` `mx-N` `my-N` (N>=0; padding inside
  the background, margin outside; `p-2 px-3` ok, px/py win);
  colours `bg-<name>` `bg-[#hex]` `text-<name>` `text-[#hex]`
  `border-<color>`; border `border` `border-rounded`
  `border-double` `border-thick` (kind + border-<color>
  combine); `variant-dark` `variant-light` `variant-minimal`;
  flags `--left` `--right` `--center` `--bold` `--dim`;
  `accent-[#hex]` (prompt/message/chat), `dot-green` (item).
- Duplicate family, unknown prop (error lists the props that
  component takes), bad value (w 1-100, hex exactly 6 digits,
  spacing >=0), and props outside component lines (`x = w-30`)
  are strict errors with a Fix. Which props fit depends on the
  component (statusbar: no h-; section: text-/--bold/--dim/
  --center only).
- OLD primitives keep OLD tails unchanged: `box width 30 bg
  blue`, `text "hi" in red bold`, `sidebar right width 30 bg
  #111111`. Mixing old tails + utility props on ONE line is an
  error. Never invent a mix.
- COPY-IN (shadcn-style): `tiki add @tui/sidebar` copies the
  source into `components/sidebar.trx`; you own/edit it;
  `use sidebar` loads it. Presets: `tiki add @tui/sidebar-01`
  + `use sidebar-01` (also sidebar-02, prompt-01/02,
  message-01, card-01/02, statusbar-01). Refuses overwrite
  without `--force`. Bundled offline; registry online fetch
  verifies checksum. Copied file = a declaration:
  ```
  use tui

  component sidebar
      prop --right
      prop w-30
      prop py-2
      prop px-3
      prop bg-[#111111]
      section "Context"
      item "Figma" value "Connected" dot-green
  ```
  Kinds: sidebar/prompt/message/card/statusbar, ONE
  declaration per kind per program, top level, `use tui` in
  its file. Usage prop overrides a default of the same family
  (`sidebar w-25`). Default content applies when the usage
  writes none (sidebar sections; prompt placeholder/meta;
  card title/content/footer; statusbar sides individually);
  writing your own replaces defaults entirely. --bold/--dim
  defaults cannot be un-set at a usage. You own defaults +
  default content; internal rendering stays the library's; no
  new component kinds. Components also work uncopied with
  built-in defaults.
Exact shapes:
- `sidebar [--left|--right] [props]` + block of only
  `section <text> [props]` and `item <text> [value <text>]
  [dot-green]`. Default side right, full height, px-2 py-1,
  blank line before each section, bold headings, muted items,
  value right-aligned with status dot. Words live. Block
  optional when a copied declaration supplies content.
- `prompt [<placeholder text>] into <text var> [props]` +
  optional block with one `meta <text>` line; props/into any
  order; placeholder optional with a copied prompt. Accent
  bar full height, px-2 default, dim placeholder gone once
  typed, meta at the bottom inside (part before first ` · `
  in accent, rest muted, live). `h-<3-12>` minimum total
  lines (default 3), grows as text wraps. Enter submits (on
  submit + on key "enter" sees the value); shift+enter/
  alt+enter newline where the terminal reports it.
- `message <text> variant-user|variant-ai [props]`: ONE
  message; variant-user = dark accent-bar block (px-2 py-1),
  variant-ai = plain padded (px-2). Live, display-only.
  Supersedes the chat prefix convention for single messages.
- `chat <list of text> [props]`: scrolling message list,
  fills given height, follow-bottom (tab: arrows/pgup/pgdown/
  home/end/wheel). Prefixes: `user: ` dark accent block,
  `ai: ` plain padded, else plain padded. Word wrap, blank
  line between. Kept for lists.
- `card [props]` + block of `title <text>`, `content <text>
  [--bold]`, `footer <text>` (one title first, one footer
  last; text lines count as content). variant-dark default
  (near-black bordered, px-2 py-1), variant-light (near-white,
  black text), variant-minimal (flush, no panel/border,
  px-1 py-0). Blank line between sections; footer pins at
  fixed h-. Block optional with a copied card.
- `statusbar [left <text>] [right <text>] [props]`: sides and
  props any order, at least one side counting copied
  defaults, both live, muted, px-2 default; pins to the
  bottom row at screen top level, margin included.
- `input "Add a todo" into x` / `textarea "Notes" into x`
  words are a dim PLACEHOLDER while empty, replaced by typed
  text. confirm keeps its question label. Borderless-box
  content still gets NO forced padding.
Complete app: examples/tui-chat (copied sidebar-01/prompt-01/
statusbar-01, utility props, OpenCode layout).

### Concurrency (no use line needed; wait needs use time)
```tricks
use time
use http

background
    wait 2 seconds
    say "Finished background job"

try
    together
        fetch "https://api.example.com/users"
        fetch "https://api.example.com/orders"
catch problem
    say "Request failed: [problem]"

inbox = channel of text
background
    send "Report ready" to inbox
message = receive from inbox
say message
```
`background` runs a block concurrently (failure is reported, does
not crash the program). `together` runs its lines concurrently and
waits for all; first failure propagates. Channels are UNBUFFERED
and typed: `send value to name`, `receive from name`.
(`fetch` above also needs `use http`.)

## 14. Projects and the tricks tool

Project layout:
```text
my-app/
  tricks.info     -- name "my-app" / version "0.1.0" / tricks "0.2.0" / entry "main.trx"
  main.trx        -- entry file: top-level statements live here
  helpers.trx     -- sibling files: tasks, groups, keep constants only
  main_test.trx   -- tests using expect
  build/          -- tricks build output (created for you)
```
Sibling `.trx` files in the entry folder are loaded automatically;
they may only declare tasks/groups/methods/keep constants (and
`use` lines). Top-level statements belong in the entry file only.

Commands:
- `tricks new my-app` — create starter project (refuses non-empty folder);
  `tricks new my-api --template web` — web API starter
- `tricks run [file-or-folder]` — compile and run (default: current folder)
- `tricks build [target]` — standalone binary in `build/` (`build/my-app.exe` on Windows)
- `tricks check [target]` — type-check without running
- `tricks show-go [target]` — print generated Go (debugging/learning)
- `tricks test [folder]` — run every `*_test.trx`; PASS/FAIL summary
- `tricks format [target]` — format in place; `--check` only reports; `-` reads stdin
- `tricks lsp` — language server for editors (VS Code extension exists)
- `tricks doctor` — check install (version, Go, PATH, cache) with fixes
- `tricks upgrade [--check]` — update Tricks itself
- `tricks -v` / `tricks --version` / `tricks --help`

Tests use `expect`:
```tricks
todos = ["Buy milk", "Write docs"]
expect todos.length = 2
expect todos[1] = "Buy milk"
```

## 15. Complete example: menu CLI (banking)

```tricks
balance = 5000
history = ["Account opened: Rs. 5,000"]
running = yes

while running
    say ""
    say "TRICKS BANK"
    say "Balance: Rs. [balance]"
    say "1. Check balance"
    say "2. Deposit money"
    say "3. Withdraw money"
    say "4. Transaction history"
    say "5. Exit"
    choice = ask "Choose an option: "
    if choice = "1"
        say "Your balance is Rs. [balance]"
    else if choice = "2"
        amount = number from ask "Deposit amount: Rs. " or else 0
        if amount > 0
            add amount to balance
            add "Deposited Rs. [amount]" to history
            say "Deposited. New balance: Rs. [balance]"
        else
            say "Please enter a valid amount."
    else if choice = "3"
        amount = number from ask "Withdraw amount: Rs. " or else 0
        if amount <= 0
            say "Please enter a valid amount."
        else if amount > balance
            say "Not enough balance."
        else
            balance = balance - amount
            add "Withdrew Rs. [amount]" to history
            say "Withdrawn. New balance: Rs. [balance]"
    else if choice = "4"
        for entry in history
            say "- [entry]"
    else if choice = "5"
        say "Thank you for using TRICKS BANK."
        running = no
    else
        say "Invalid option, try again."
```
This is `examples/bank/` in the repo. A saving version using
`use files` + `use json` is `examples/bank-persistent/`.

## 16. Complete example: JSON persistence (todo)

Declarations file `todos.trx`:
```tricks
use files
use json

keep todos_file = "todos.json"

a Todo has
    Id number
    Title text
    Done = no

to load_todos returns list of Todo
    if file todos_file exists
        content = read file todos_file
        give read json content as list of Todo
    give [] of Todo

to save_todos todos list of Todo
    data = turn todos into json
    write data to file todos_file

to add_todo todos list of Todo, title text returns list of Todo
    add Todo Id todos.length + 1, Title title to todos
    give todos
```
Entry `main.trx`:
```tricks
todos = [] of Todo
todos = add_todo todos, "Buy milk"
try
    save_todos todos
    loaded = load_todos
    say "Loaded [loaded.length] todos"
catch problem
    say "Something went wrong: [problem]"
```

## 17. Complete example: web API

See the `use web` section above and `examples/todo-api/` in the
repo: GET/POST `/todos`, GET `/todos/[id]` with `fail 404`,
`needs title` validation, `give item, status 201`, PORT from
`get setting "PORT" or else "8080"`, one `start port`.

## 18. Does NOT exist (do not invent)

- No `==`, no semicolons, no braces, no `:` block headers, no
  parentheses call syntax, no single-quoted text.
- No power operator (`2 to the power of 8` is rejected), no `**`.
- No truthiness, no implicit conversion, no chained comparisons,
  no list/map equality, no assignment expressions.
- No database, ORM, auth, sessions, or crypto in the standard
  library. A production bank is NOT currently possible; a simple
  CLI banking simulator with JSON file storage is.
- No CLI command/flag framework
  yet (planned) — build menus with `ask` + `while` + `if`/`check`
  as in the banking example; read settings with `use env`.
- `use go` (raw Go escape hatch) is recognised in the spec but NOT
  implemented. Do not generate it.
- No directory listing, no file watching, no threads API beyond
  `background`/`together`/channels. Channels are unbuffered.
- No classes/inheritance; groups + methods are the data model.
- No null; use defaults (`0`, `""`, `[] of text`) and `or else`.

## 19. Common AI mistakes and corrections

- `if x == 5` -> `if x = 5` (comparison is single `=`).
- `print("hi")` / `console.log` -> `say "hi"`.
- `let x = 5` / `var x` -> `x = 5`.
- `greet("Zain")` -> `greet "Zain"` (no call parentheses).
- `tasks[0]` -> `tasks[1]` (1-based).
- `[]` -> `[] of text` (empty list needs a type).
- `"5" + 1` -> `number from "5" + 1` is still wrong shape; write
  `n = number from "5" or else 0` then `n + 1`.
- `if 1 < x < 3` -> `if 1 < x and x < 3`.
- Tabs or 2-space indent -> exactly 4 spaces.
- `Say "hi"` -> keywords are lower-case: `say "hi"`.
- Forgetting `use files` before `read file` -> add the use line.
- Unhandled `read file` at top level -> wrap in `try` or `or else`.
- `add amount and tax to balance` -> `add amount + tax to balance`.
- `add 2 to xs[1]` -> `xs[1] = xs[1] + 2` (add needs a plain name).
- Inventing `use database`, `use cli`, `command "add"` -> these do
  not exist yet; say so and use the documented patterns.
- `use tui` with no install step -> tui is an Official
  Library: run `tiki install tui` once in the project first
  (simple command, no flag). `say` inside a TUI handler ->
  compile error; change state, the screen redraws.
- `tiki install uuid` / `tiki install files` / `tiki install json`
  -> standard library, never installed; just write `use uuid`
  (likewise http, time, math, env, text).
- `use web` with no install step -> web is an Official
  Library: run `tiki install web` once in the project first
  (simple command, no --allow-native flag). The http client
  is the opposite: `use http` is standard library.

## 21. Tiki — libraries and the package manager

Tiki installs libraries into a project, by name from the
central registry (pip-style): pure-Tricks libraries, and
native libraries (Tricks declarations implemented in Go). Commands (the
standalone `tiki` command is the same tool):

```text
tricks tiki search greet           search the registry
tricks tiki install greet          by name: needs/lock/cache/bundled, then registry
tricks tiki install web            Official Library: simple, no flag
tricks tiki install stamp --allow-native   third-party native: explicit consent required
tricks tiki install greet@1.2.0    exact version (greet@^1.2 also works)
tricks tiki install owner/greet    GitHub repo (optional @version = tag)
tricks tiki install owner/repo/libs/greet   library in a repo subfolder
tricks tiki install ../libs/greet  local folder
tricks tiki install                reproduce from tricks.lock (no registry needed)
tricks tiki list
tricks tiki update [greet]         newest stable registry version, prints old -> new
tricks tiki remove greet
tricks tiki info greet             installed, or registry info when not installed
tricks tiki check-lib [folder]     validate a library for publishing
```

`--refresh` forces a fresh registry index (cached 1 hour;
stale cache is used offline with a note). Prereleases
(`1.3.0-beta.1`) install only when named exactly, never via
`^` ranges or update. Using a library: `use greet` at the top
of a file loads its tasks, groups, methods and keep constants
into scope, like a sibling file. No namespace prefix: a name
collision with the project is a compile error naming both
files. Reserved built-in names (files, json, http, time,
math, env, text, uuid, go) can never be libraries; the
standard library ones refuse install with a pointer to their
use line. Official Library names (web) belong to the official
library only: a third-party folder calling itself web refuses
to install under that name.

Project files: dependencies are `needs` lines in tricks.info
(`needs greet "1.0.0"`, optionally `from "owner/greet"`);
`tricks.lock` pins exact version, source and SHA-256 checksum;
installed code lives in `tiki_libs/<name>/`. No silent
upgrades: a locked version stays until an explicit version or
`tiki update` moves it. A checksum mismatch (registry or
lock) is a hard error. If a used library is not installed,
the error says to run `tricks tiki install <name>` — do that,
never invent the library's API; `tricks tiki search <word>`
finds what exists. A library folder holds tricks.info (name,
semver version, entry, description), its entry .trx with
declarations only, README.md and docs/. Installing never runs
code and rejects executables. Publishing is a reviewed pull
request adding an entry to registry/index.json (check-lib
prints it); there is no upload server.

Native libraries: tricks.info adds `native yes` and the entry
is api.trx, declaring tasks implemented by a Go package in
go/ (package name = library name, module tiki.local/<name>,
standard library only, no cgo). Declaration syntax, legal
ONLY in a native library's api.trx — never write it in a
user project:

```tricks
native to new_stamp returns text
native to is_stamp value text returns yes-no
native to normalize_stamp value text returns text can fail
```

Every input type and the return type are written out
(`returns nothing` included); `can fail` means callers handle
failure with `or else` / `try` exactly like a fallible task.
Groups declared in api.trx may cross and have native methods
(`native to Stamp.label returns text`); a native method
receives a copy and cannot change the caller's group. Type
mapping: number->int64, decimal->float64, text->string,
yes-no->bool, time->time.Time, list of T->[]T,
map of text to T->map[string]T, group->struct with the same
fields, can fail->trailing error. Channels and anything
cannot cross.

A third-party native library is Go code that runs with the
program, so `tiki install <name>` refuses it; only
`tiki install <name> --allow-native` installs it, and
tricks.lock records `native yes` (reproducing a locked
project then needs no flag). Official Libraries are the
exception: reviewed and shipped with Tricks, they install
with a simple `tiki install web` — no flag — and the lock
records `native yes official yes`. Search and info mark
official and native libraries. Reference native example:
examples/native-lib-example/stamp (not in the registry;
install by path with --allow-native). UUIDs are standard
library: `use uuid` with no install. Only install native
libraries from trusted sources. Official Libraries today:
web (routes, validation, automatic /docs) and tui
(full-screen terminal apps), then cli, gui and database as
planned phases; `use cli` does not exist yet. Full design:
docs/tiki.md; standard library: docs/stdlib.md; web docs:
libs/web/docs/; tui docs: libs/tui/docs/.

## 22. Links

- Repository: https://github.com/mubasher-chaudhary/Tricks
- Website and docs: https://tricks-lang.vercel.app
- Formal grammar: docs/grammar.md in the repo
- Spec: docs/spec-v1.1.md in the repo
- Cookbook: docs/cookbook/ in the repo
- Creator: Mubashir Chaudhary. License: Apache-2.0. Version: 0.9.0.
