# Routes

```tricks
use web

get "/"
    give "Hello!"

get "/hello/[name]"
    name = param "name"
    give "Hello [name]!"

post "/todos" needs title
    give ["title" = title], status 201

put "/todos/[id]" needs title
    give ["id" = param "id", "title" = title]

patch "/todos/[id]"
    give "patched"

delete "/todos/[id]"
    give status 204

start 8080
```

- Methods: `get`, `post`, `put`, `patch`, `delete`.
- `[name]` in a path is a whole-segment parameter, read inside
  the route with `param "name"` (always text; convert with
  `number from param "id" or else 0`).
- The same method + path twice is a compile error.
- Exactly one `start port`, after every route.

## Static files

```tricks
serve folder "public" at "/static"
```

Serves only that folder. Never `serve folder "."` — it would
expose data files and your source. To serve one HTML page at
`/`, read it in the route and `give html page`.

## Before every request

```tricks
before every request
    token = header "Authorization"
    if token is empty then fail 401 "Log in first"
```

Runs before each route, in its own scope. A `give`, `fail` or
`redirect` inside it answers the request instead.

## Shared state

Top-level values routes touch are lock-guarded automatically:
the whole route body runs under one lock, so a read-modify-write
across several lines is atomic against other requests. Routes
that touch no shared state run fully in parallel.
