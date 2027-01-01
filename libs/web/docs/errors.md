# Errors

## fail with a status

```tricks
get "/todos/[id]"
    id = number from param "id" or else 0
    if id = 0 then fail 404 "No todo with id [id]"
    give ["id" = id]
```

`fail 404 "message"` answers that status with JSON:
`{"error":"No todo with id 0"}`. It also works from a task a
route calls — the status rides the failure to the response.

## Plain failures

A failure with no status (a task `fail "boom"`, a missing map
key) answers `500` with the same JSON shape, and the server
keeps running. Validation failures from `needs` and bad
request bodies answer `400` before your route runs.

## User error vs server error

Use `fail 400 "..."` for "the request was wrong" (not enough
balance, already exists), `fail 404` for "not there", and let
real bugs be 500s. Your domain tasks can `fail "message"` and
the route can translate, if you prefer keeping HTTP codes at
the edge:

```tricks
post "/withdraw" needs amount number
    try
        balance = withdraw amount
        give ["balance" = balance]
    catch problem
        fail 400 problem
```
