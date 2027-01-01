# Quickstart

## Install

In your project folder, once:

```text
tiki install web
```

That is the whole install. `web` is an Official Library, so
there is no extra flag. Tiki records it in `tricks.info`
(`needs web "1.0.0"`) and pins the exact version and checksum
in `tricks.lock`. Teammates reproduce it with `tiki install`
(no arguments).

No project yet? `tricks new my-api --template web` creates one
with the smallest server already written; then
`tiki install web` and `tricks run`.

## Hello, five lines

`main.trx`:

```tricks
use web

get "/"
    give "Hello!"

start 8080
```

```text
tricks run
```

```text
Tricks web server listening on http://localhost:8080
API docs at http://localhost:8080/docs
```

- http://localhost:8080/ answers `Hello!`
- http://localhost:8080/docs lists your routes
- http://localhost:8080/openapi.json is the same list for tools

## The shape of every app

1. `use web` at the very top of the file.
2. Routes: a method and path, with an indented body.
3. One `start port` line, last.

Forgetting the install is a friendly error, not a mystery:
`use web` without installing says exactly
`Install it with: tiki install web`.
