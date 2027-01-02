# Tricks task recipes

How to build common applications in Tricks. Each recipe links a
cookbook entry with complete verified source. Read `../llms-full.txt`
for syntax; never invent phrases.

## "Build a CLI app with a menu"
Pattern: `while running` + `say` menu + `choice = ask "..."` +
`if`/`else if` chain (or `check choice`). Convert numeric input
with `number from ask "..." or else 0` and validate ranges.
There is no command/flag framework yet; settings come from
`use env` (`get setting "NAME" or else "default"`).
Recipes: [banking](../docs/cookbook/banking-example.md),
[expense tracker](../docs/cookbook/expense-tracker.md).

## "Save and load data"
Group + JSON file: `use files`, `use json`;
load: `if file "data.json" exists` then
`read json content as list of Todo or else [] of Todo`;
save: `turn value into json` then `write data to file "data.json"`
inside `try`/`catch`. JSON keys are lower-case field names.
Recipes: [task manager](../docs/cookbook/cli-task-manager.md),
[banking (saving version)](../docs/cookbook/banking-example.md).

## "Work with files"
`use files`: `read file p`, `write e to file p`,
`append e to file p`, `file p exists`, `delete file p`.
All can fail: `try`/`catch` or `or else`. No directory listing yet.
Recipe: [file manager](../docs/cookbook/file-manager.md).

## "Build a REST API"
First `tiki install web` in the project (Official Library,
simple command). Then `use web`: routes `get/post/put/patch/delete "/path/[id]"`,
`needs name, age number` for validated query input (400 on bad
input), `param "id"`, `body as map` / `body as User`,
`give value, status 201`, `fail 404 "message"`, one `start port`.
Shared state is lock-guarded automatically. API docs are
automatic at GET /docs (+ /openapi.json).
Recipe: [web APIs](../docs/cookbook/web-apis.md).

## "Call an external API"
`use http`: `page = fetch "https://..."` (GET),
`reply = send payload to url "https://..."` (POST); status 400+
and timeouts are failures — handle with `try` or `or else`.
Parse JSON replies with `use json` + `read json reply as Type`.

## "Do things at the same time"
`background` block for fire-and-forget, `together` block to run
lines concurrently and wait (first failure propagates),
`channel of text` + `send v to ch` + `receive from ch`
(unbuffered). `wait 2 seconds` needs `use time`.

## "Text, numbers, dates, settings"
`use text`: `uppercase of`, `lowercase of`, `trim`,
`split s by ","`, `join list with ", "`.
`use math`: `round x`, `square root of x`, `random between a and b`.
`use time`: `now`, `today`, `format time now as "2006-01-02"`.
`use env`: `get setting "PORT" or else "8080"`.
`use uuid`: `new_uuid`, `is_uuid value`,
`normalize_uuid value or else "not a uuid"` — standard
library, no install.

## "Structure a bigger program"
`tricks.info` + `main.trx` (statements) + sibling `.trx` files
(tasks/groups/methods/`keep` only, loaded automatically) +
`*_test.trx` with `expect`, run by `tricks test`.
Recipe: [task manager](../docs/cookbook/cli-task-manager.md).

## "Build a TUI"
Official Library: `tiki install tui` once per project, then
`use tui`, one `screen` block (title/list/input/table/box),
`on key`/`on select`/`on submit` handlers, `start screen`.
Recipe: [docs/cookbook/tui.md](../docs/cookbook/tui.md);
reference: libs/tui/docs/ and llms-full.txt use tui section.

## "Use a database / add login"
Not available yet — no database, auth, or crypto in the
standard library. Say so plainly; offer JSON file storage
instead.
