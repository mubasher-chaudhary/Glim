# web — the official Tricks web framework

Routes in plain words, automatic validation, and FastAPI-style
documentation at `/docs` for every app. Simple, short, easy:

```text
tiki install web
```

```tricks
use web

get "/"
    give "Hello!"

start 8080
```

```text
tricks run
```

Open http://localhost:8080/ — and http://localhost:8080/docs
for your API documentation, generated from your routes. The
machine-readable version is at http://localhost:8080/openapi.json.

`web` is an **Official Library**: reviewed, shipped with
Tricks, and installed with the simple command above — no extra
flags. It is not part of the standard library, so each project
installs it once; `tricks.lock` pins the exact version.

## Learn it in five minutes

- [Quickstart](docs/quickstart.md) — first app, project layout
- [Routes](docs/routes.md) — get/post/put/patch/delete, path
  parameters, static folders, before every request
- [Validation](docs/validation.md) — `needs` inputs, request
  bodies, query and headers
- [Responses](docs/responses.md) — `give` text/JSON/HTML,
  status codes, redirects
- [Errors](docs/errors.md) — `fail 404 "..."`, error JSON shape
- [API docs](docs/api-docs.md) — the automatic `/docs` page
  and `/openapi.json`
- [Deployment](docs/deployment.md) — build one binary, PORT,
  what is not included yet

## A slightly bigger taste

```tricks
use web

todos = [] of text

get "/todos"
    give todos

post "/todos" needs title
    add title to todos
    give ["title" = title], status 201

start 8080
```

Shared values (`todos`) are lock-guarded automatically: the
whole route body runs under one lock, so concurrent requests
cannot lose an update. You write no locks.

## Honest limits

No database, auth, sessions or crypto yet — keep state in
memory or JSON files (standard library `use files` + `use
json`). The server is Go's `net/http` under the hood, compiled
into your single binary.
