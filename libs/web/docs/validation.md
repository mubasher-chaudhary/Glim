# Validation

## needs: validated query inputs

```tricks
post "/users" needs name, age number, score decimal, active yes-no
    give ["name" = name, "age" = age]
```

`needs` reads QUERY STRING values and validates them before
the handler runs. Missing, empty or wrongly typed input answers
`400` with JSON like `{"error":"age must be a whole number"}`
and your route never runs. Types: text (default), `number`
(whole), `decimal`, `yes-no`. Inside the route each input is a
typed variable.

For decimal money, `needs amount decimal` accepts `12.50`;
`needs amount number` is whole units only.

## Request body

```tricks
a User has
    Name text
    Age number

post "/users"
    user = body as User
    give json user, status 201

post "/echo"
    give body as map
```

`body as User` / `body as map` decode the JSON body. A body
that is empty or not that JSON fails with status 400. Group
fields serialise to lower-case JSON keys (`Name` -> `"name"`).

## Query and headers

```tricks
get "/search"
    term = query "search"
    give term

get "/who"
    give header "Authorization"
```

`query "name"` and `header "Name"` give text, empty when
absent. Use `needs` when the value is required.
