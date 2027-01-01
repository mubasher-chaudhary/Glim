# Cookbook: Web APIs (Todo REST API)

A JSON REST API with validation, status codes, and safe shared
state. Source: `examples/todo-api/`. Smallest server:
`examples/hello-web/`.

## Folder structure

```text
examples/todo-api/
  tricks.info
  main.trx
```

## Complete source

```tricks
-- The Todo API from the Tricks spec (section 6.3), plus a root
-- route and a get-one route. Run it with:
--     tricks run examples/todo-api
-- Then, in another terminal:
--     curl http://localhost:8080/
--     curl -X POST "http://localhost:8080/todos?title=Buy+milk"
--     curl http://localhost:8080/todos
--     curl http://localhost:8080/todos/1
-- Requests run at the same time, so Tricks guards the shared
-- todos and next_id values with a lock in the generated Go:
-- concurrent posts cannot lose a todo or reuse an id.
-- Set the PORT setting to listen somewhere other than 8080.
use web
use env

a Todo has
    Id number
    Title text
    Done = no

todos = [] of Todo
next_id = 1

get "/"
    give "Todo API is running. Try GET /todos, or POST /todos?title=Buy+milk"

get "/todos"
    give todos

post "/todos" needs title
    item = Todo Id next_id, Title title
    add item to todos
    add 1 to next_id
    give item, status 201

get "/todos/[id]"
    id = number from param "id" or else 0
    for todo in todos
        if todo.Id = id then give todo
    fail 404 "No todo with id [id]"

port_text = get setting "PORT" or else "8080"
port = number from port_text or else 8080
start port
```

## Constructs used

- `use web` routes: `get "/todos"`, `post "/todos" needs title`,
  `get "/todos/[id]"` with `param "id"`.
- `needs` validates query values before the handler; missing or
  wrong-type input replies 400 automatically.
- Responses: `give todos` (JSON), `give item, status 201`,
  `fail 404 "No todo with id [id]"`.
- Shared state (`todos`, `next_id`) is lock-guarded automatically;
  the whole route body runs under one lock, so concurrent posts
  cannot lose a todo or reuse an id.
- To serve an HTML page at `/`, read it in the route and
  `give html page` (with an `or else` fallback). Never
  `serve folder "."` — that would expose data files and source.
- Group fields serialise to lower-case JSON keys (`Balance` ->
  "balance"); match those keys in the frontend.
- Port from environment: `get setting "PORT" or else "8080"` then
  `number from port_text or else 8080`, one `start port`.

## Run it

```text
tricks run examples/todo-api
```

Then, in another terminal:

```text
curl http://localhost:8080/
curl -X POST "http://localhost:8080/todos?title=Buy+milk"
curl http://localhost:8080/todos
curl http://localhost:8080/todos/1
curl http://localhost:8080/todos/99
```

## Expected output

```text
Todo API is running. Try GET /todos, or POST /todos?title=Buy+milk
{"id":1,"title":"Buy milk","done":false}        (status 201)
[{"id":1,"title":"Buy milk","done":false}]
{"id":1,"title":"Buy milk","done":false}
{"error":"No todo with id 99"}                  (status 404)
```

## Tests

```text
tricks check examples/todo-api
tricks check examples/hello-web
```

## Common mistakes

- Reading `needs` values from the body: `needs` reads the QUERY
  string. Use `body as map` / `body as User` for request bodies.
- Forgetting the single `start port`, or declaring duplicate routes
  (compile error).
- `param "id"` is text: convert with `number from param "id" or else 0`.
- Expecting auth/sessions/database: not in the standard library
  yet; keep state in memory or JSON files.
