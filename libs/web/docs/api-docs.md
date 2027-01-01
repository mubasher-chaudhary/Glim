# Automatic API docs

Every web app documents itself, FastAPI-style. No setup:

- **`/docs`** — a clean HTML page listing each route: method,
  path, path parameters and `needs` inputs with their types.
  GET routes with no inputs get a "try it" link. The page is
  self-contained (inline CSS, no CDN), so it works offline and
  inside your single binary. The title is your project name.
- **`/openapi.json`** — the same routes as an OpenAPI 3
  document for tools: paths, methods, query/path parameters
  with types.

Both are generated from the routes you actually registered,
so they can never drift from the code.

## Your own /docs wins

Define the route yourself and the automatic page steps aside —
no conflict error:

```tricks
get "/docs"
    give html "<h1>Our docs</h1>"
```

The same holds for `get "/openapi.json"`.
