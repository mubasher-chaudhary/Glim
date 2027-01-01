# Tricks language context card

Compact cheat-sheet. Full manual: `../llms-full.txt`. Normative
grammar: `../docs/grammar.md`.

**Identity:** human-first, CLI-first language by Mubashir Chaudhary;
`.trx` files; transpiles to Go; strict types; 4-space indent;
`--` comments; one statement per line.

**Keywords:** say yes no true false if else then check when repeat
for in to while stop skip add subtract remove from keep as of and
or not is empty contains mod nothing give fail try catch use ask
expect returns

**Types:** `number` (whole), `decimal`, `text`, `bool`/`yes-no`
(values `yes`/`no`, print as true/false), `time`, `list of T`,
maps `["k" = v]`, group names, `channel of T`, `nothing`.

| Area | Form |
| :--- | :--- |
| Variable | `count = 0` · constant `keep max = 100` · typed `price as decimal = 19.99` |
| Output/input | `say "Hi [name]"` · `name = ask "Name? "` |
| Convert | `number from x or else 0` · `decimal from x` · `text from x` |
| Math | `+ - * /` (`/` always decimal) · `a mod b` · no power |
| Compare | `= != > < >= <=` · `x is empty` · `list contains x` · never chain |
| Logic | `and` `or` `not` (conditions must be yes/no) |
| Decision | `if`/`else if`/`else` · `if c then stmt` (no else) · `check x`/`when v`/`else` |
| Loops | `repeat 3` · `for n in 1 to 5` · `for item in list` · `for k, v in map` · `while c` · `stop`/`skip` |
| List | `["a","b"]` · `[] of text` · `xs[1]` (1-based) · `.first` `.last` `.length` |
| Map | `["k" = "v"]` · `m["k"] = "v2"` · `m["x"] or else "d"` |
| Mutate | `add expr to name` · `subtract expr from name` · `remove expr from name` |
| Task | `to greet name` block · call `greet "Zain"` (no parens) · `give value` |
| Group | `a User has` + Capital fields · `User Id 1, Name "Ali"` · `ali.Name` |
| Method | `to User.describe` block · `ali.describe` |
| Failure | `try`/`catch problem` · `expr or else fallback` · `fail "msg"` |
| Test | `expect expr` in `*_test.trx`, run `tricks test` |

**Precedence** (tightest first): index/field/call · unary `-` ·
`* / mod` · `+ -` · comparisons/`contains`/`is empty`
(non-associative) · `not` · `and` · `or` · `or else`.

**Modules** (`use X` at top of file):
files: `read file p`, `write e to file p`, `append e to file p`,
`file p exists`, `delete file p` ·
json: `turn v into json`, `read json s as Type` ·
http: `fetch url`, `send e to url u` ·
time: `now`, `today`, `wait 2 seconds`, `format time now as "2006-01-02"` ·
math: `round x`, `square root of x`, `random between a and b` ·
env: `get setting "PORT" or else "8080"` ·
text: `uppercase of s`, `lowercase of s`, `trim s`, `split s by ","`,
`join list with ", "` ·
web: `get/post/put/patch/delete "/p/[id]"`, `needs a, b number`,
`param/query/header`, `body as map|Group`, `give v[, status N]`,
`give json v`, `give html s`, `redirect u`, `serve folder f at "/s"`,
`before every request`, `fail 404 "m"`, one `start port` ·
concurrency: `background`, `together`, `channel of T`,
`send v to ch`, `receive from ch` (unbuffered).

**Tool:** `tricks new/run/build/check/show-go/test/format/lsp/
doctor/upgrade`, `tricks -v`. Project: `tricks.info` + `main.trx`
(statements) + sibling `.trx` (declarations only).

**Never:** `==`, `;`, braces, call parens, single quotes, tabs,
truthiness, implicit conversion, chained comparisons, 0-based
index, database/auth/crypto, TUI (planned), CLI flag framework
(planned), `use go` (not implemented).
