# Tricks Standard Library

The Standard Library ships **with the language**: it is
versioned with Tricks itself, it is always available, and it is
never installed. Write one `use` line per file and the phrases
below work in any project or single file — no Tiki, no
download, no consent flag.

```tricks
use uuid
say new_uuid
```

That is the whole rule, the same one Python uses: small,
general things every program may need (files, JSON,
networking, collections, utilities) are standard library.
Big frameworks only some programs need are **Official
Libraries**, installed with Tiki when wanted — like
`pip install fastapi`. See [tiki.md](tiki.md).

| | Standard Library | Official Libraries |
|---|---|---|
| Ships | with Tricks, by default | separately, via `tiki install` |
| Version | the Tricks version | their own version, pinned in `tricks.lock` |
| Docs | this page + `llms-full.txt` | each library's own `docs/` |
| Examples | files, json, http, uuid | web, tui (cli, gui, database planned) |

`tiki install uuid` (or `files`, `json`, ...) therefore
refuses with a pointer here: there is nothing to install, just
write the `use` line. Standard library names are reserved — no
Tiki library may take one.

## Modules

Opt in per file with `use <module>` at the very top. Using a
phrase without its `use` line is a compile error that names
the missing line. Each file that uses a module needs its own
`use` line, including `*_test.trx` files. Phrase shapes are
exact; close variations are rejected.

Phrases marked **can fail** follow the usual failure rule:
handle them with `or else`, inside `try`/`catch`, or inside a
task, which passes the failure to its caller.

### use files

```tricks
use files
content = read file "note.txt" or else ""   -- can fail
say content
try
    write "hello\n" to file "note.txt"      -- replaces content; can fail
    append "- Milk\n" to file "note.txt"    -- can fail
    if file "note.txt" exists
        say "there"
    delete file "note.txt"                  -- can fail
catch problem
    say problem
```

There is no directory-listing phrase yet.

### use json

```tricks
use json
todos = ["Buy milk"]
data = turn todos into json or else ""  -- value -> JSON text; can fail
back = read json data as list of text or else [] of text
say "[data] [back.length]"
```

Group fields serialise with lower-case keys (`Balance` ->
`"balance"`); there are no custom key names yet.

### use http

```tricks
use http
page = fetch "https://example.com" or else ""   -- GET; can fail
payload = "hello"
reply = send payload to url "https://api.example.com/items" or else ""  -- POST; can fail
say "[page] [reply]"
```

Status 400+ is a failure carrying the status and the start of
the reply. Timeout is 30 seconds.

### use time

```tricks
use time
moment = now
day = today
say "[moment] [day]"
wait 2 seconds
say format time now as "2006-01-02"
```

`wait` requires a unit: `milliseconds`, `seconds`, `minutes`,
or `hours` (singular forms also work). `wait 2` alone is an
error. Time values compare with `=` and ordering operators.

### use math

```tricks
use math
say round 3.7                 -- 4 (whole number)
say square root of 16         -- 4 (decimal)
say random between 1 and 10   -- whole number, inclusive
```

`random between` with decimal ends gives a decimal. There is
no power operator.

### use env

```tricks
use env
port_text = get setting "PORT" or else "8080"
say port_text
```

A missing or empty setting is a failure, so `or else` gives a
default.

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
say id                        -- e.g. 3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f
if is_uuid id then say "valid uuid"
say normalize_uuid "3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F" or else "not a uuid"
say normalize_uuid "hello" or else "not a uuid"
```

- `new_uuid` — a new random version 4 UUID as text, from the
  operating system's random source. Never fails.
- `is_uuid value` — yes/no: is the text a UUID in the standard
  8-4-4-4-12 hexadecimal form (either letter case)? Never
  fails.
- `normalize_uuid value` — the same UUID in lower case.
  **Can fail** when the text is not a UUID.

UUIDs were the native-bridge proof library in Tiki Phase 3;
since Phase A they are standard library, like Python's `uuid`.
The old library folder survives as the native author example
at `examples/native-lib-example/stamp`.

## Core: no use line needed

Collections and everyday utilities are part of the language
itself:

```tricks
tasks = ["Buy milk", "Write docs"]
add "Ship Tricks" to tasks
remove "Buy milk" from tasks
say tasks[1]                  -- positions are 1-based
say tasks.first
say tasks.last
say tasks.length
if tasks contains "Write docs"
    say "found"
if tasks is empty
    say "nothing to do"

capitals = ["Pakistan" = "Islamabad", "Japan" = "Tokyo"]
capitals["France"] = "Paris"
remove "Japan" from capitals
say capitals["Nowhere"] or else "unknown"

name = ask "What is your name? "
age = number from ask "Age? " or else 0
say "[name] is [text from age]"
```

- Lists hold one type; empty lists need a type (`[] of text`).
- `s.length` counts characters; `s contains "x"` is substring.
- Conversions `number from`, `decimal from`, `text from` can
  fail; pair with `or else` or `try`.
- `expect` checks in `*_test.trx` files run with `tricks test`.
- Concurrency (`background`, `together`, channels) needs no
  `use` line; `wait` needs `use time`.

## Not standard library

- **web** — the Official web framework (Phase B). Install it
  once per project with the simple command `tiki install web`,
  then `use web`. Routes, validation, automatic `/docs` and
  `/openapi.json`. Own docs: `libs/web/docs/`. The http
  *client* above stays standard library.
- **tui** — the Official terminal-screen library. Install it
  once per project with the simple command `tiki install tui`,
  then `use tui`: screen, list, input, table, boxes and events
  in plain words. Own docs: `libs/tui/docs/`.
- **cli, gui, database** — planned Official Libraries,
  installed via Tiki with their own docs and versions. They
  do not exist yet; do not invent `use cli`.
- **go** — `use go` is recognised but not implemented.

Known standard-library gaps (Phase A2 candidates, not yet
built): sorting/reversing lists, map keys/values listing,
text `replace` / starts-with / ends-with, more math
(absolute, floor/ceiling, power, min/max), date parts and
parsing, directory listing. See the Phase A report.
