# Automatic API docs

Every web app documents itself, FastAPI-style. No setup:

- **`/docs`** — a FastAPI/Swagger-style page in the Tricks site
  design (black background, white headings, monospace accents,
  sharp corners, no gradients): title with version and OAS3
  badges, route rows with solid method blocks, and each route
  expands into **Parameters** with a **Try it out** button,
  a **Request body** example on POST/PUT/PATCH, and a
  **Responses** table. In try mode, enter the required fields
  and press **Execute**: the page shows the request URL and the
  server response — status code, body (pretty-printed when
  JSON) and headers. Empty required fields are flagged before
  anything is sent. The page is self-contained (inline CSS/JS,
  no CDN), so it works offline and inside your single binary.
  The title is your project name.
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
