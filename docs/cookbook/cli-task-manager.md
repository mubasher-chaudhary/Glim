# Cookbook: CLI Task Manager

Todos with add, mark-done, JSON save/load, split across files, with
tests. Source: `examples/todo/`.

## Folder structure

```text
examples/todo/
  tricks.info
  main.trx        (statements that run)
  todos.trx       (declarations: Todo group + tasks)
  todo_test.trx   (expect tests)
  todos.json      (created when run)
```

Sibling `.trx` files hold declarations only; top-level statements
live in the entry file. They are loaded automatically.

## Complete source: todos.trx

```tricks
-- The todo program's shared declarations: the Todo group and the
-- tasks that load, save and change todos. main.trx holds the
-- statements that run; this file only declares things, which is
-- how a multi-file Tricks program is organised.
use files
use json

keep todos_file = "todos.json"

a Todo has
    Id number
    Title text
    Done = no

-- load_todos_from reads todos from a json file. A file that is
-- not there yet means an empty list, not a failure; a file that
-- cannot be read or is not todo json fails, so the caller handles
-- it with try or or else.
to load_todos_from path text returns list of Todo
    if file path exists
        content = read file path
        give read json content as list of Todo
    give [] of Todo

to load_todos returns list of Todo
    give load_todos_from todos_file

-- save_todos_to writes todos as readable json. Writing can fail
-- (a missing folder, no permission), and that failure passes to
-- the caller.
to save_todos_to todos list of Todo, path text
    data = turn todos into json
    write data to file path

to save_todos todos list of Todo
    save_todos_to todos, todos_file

to add_todo todos list of Todo, title text returns list of Todo
    add Todo Id todos.length + 1, Title title to todos
    give todos

to mark_done todos list of Todo, position number returns list of Todo
    todo = todos[position]
    todo.Done = yes
    todos[position] = todo
    give todos

to describe todo Todo returns text
    status = "open"
    if todo.Done then status = "done"
    give "[todo.Id]. [todo.Title] ([status])"
```

## Complete source: main.trx

```tricks
-- A scripted todo run: add todos, save them to todos.json, load
-- them back, print them, mark the first one done, and save again.
-- Run it with: tricks run examples/todo
-- Build it with: tricks build examples/todo
-- Test it with: tricks test examples/todo
todos = [] of Todo
todos = add_todo todos, "Buy milk"
todos = add_todo todos, "Write Tricks docs"
todos = add_todo todos, "Ship Phase 4"

try
    save_todos todos
    loaded = load_todos
    say "Loaded [loaded.length] todos from todos.json:"
    for todo in loaded
        say describe todo
    loaded = mark_done loaded, 1
    save_todos loaded
    say "Marked the first todo done and saved again:"
    for todo in loaded
        say describe todo
catch problem
    say "Something went wrong: [problem]"
```

## Constructs used

- Group `Todo` with defaults (`Done = no`), list of groups
  `[] of Todo`, construction `Todo Id ..., Title ...`.
- Tasks returning updated lists (`give todos`) instead of mutating
  globals; method-style helper `describe todo`.
- Persistence: `file path exists` guard so a missing file means an
  empty list, `read json content as list of Todo`,
  `turn todos into json`, `write data to file path`.
- Failure handling: load/save can fail, so `main.trx` wraps them in
  `try`/`catch problem`.

## Run it

```text
tricks run examples/todo
tricks test examples/todo
tricks build examples/todo
```

## Verified output

```text
Loaded 3 todos from todos.json:
1. Buy milk (open)
2. Write Tricks docs (open)
3. Ship Phase 4 (open)
Marked the first todo done and saved again:
1. Buy milk (done)
2. Write Tricks docs (open)
3. Ship Phase 4 (open)
```

`tricks test examples/todo` passes (the test file uses its own
data file and deletes it afterwards).

## Tests (todo_test.trx)

```tricks
-- Tests for the todo declarations in todos.trx. Run them with:
-- tricks test examples/todo
-- The test uses its own data file and deletes it at the end, so
-- it never depends on todos.json and leaves nothing behind.
use files
use json

test_file = "todo_test_data.json"

todos = [] of Todo
todos = add_todo todos, "Test one"
todos = add_todo todos, "Test two"
expect todos.length = 2
expect todos[1].Title = "Test one"
expect todos[2].Done = no

data = turn todos into json or else ""
expect data contains "Test one"
back = read json data as list of Todo or else [] of Todo
expect back.length = 2
expect back[2].Title = "Test two"

try
    delete file "todo_test_missing.json" or else ""
    missing = load_todos_from "todo_test_missing.json"
    expect missing.length = 0
    save_todos_to todos, test_file
    loaded = load_todos_from test_file
    expect loaded.length = 2
    expect loaded[1].Title = "Test one"
    loaded = mark_done loaded, 2
    expect loaded[2].Done = yes
    delete file test_file
catch problem
    say problem
    expect problem is empty

say "todo tests passed"
```

## Common mistakes

- Putting top-level statements in a sibling declaration file.
- `todos = []` without a type: write `[] of Todo`.
- Indexing from 0: the first todo is `todos[1]`.
- Unhandled `read file`/`write ... to file`: wrap in `try` or
  `or else`.
