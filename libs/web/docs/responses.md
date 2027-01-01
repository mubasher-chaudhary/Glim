# Responses

`give` answers the request and ends the route.

```tricks
get "/text"
    give "plain text"

get "/json"
    give ["ok" = yes]

get "/forced"
    give json "still json"

get "/page"
    name = query "name"
    give html "<h1>Hello [name]</h1>"

post "/todos" needs title
    give ["title" = title], status 201

delete "/todos/[id]"
    give status 204

get "/old"
    redirect "/"
```

- `give "text"` is plain text; `give` of anything else is JSON.
- `give json value` forces JSON, even for text.
- `give html "..."` sends a page; interpolated `[values]` are
  escaped, so user input cannot break out of the page.
- `, status 201` sets the status code. Default is 200, and a
  route that gives nothing answers 204.
- `redirect "/path"` answers 302 to that address.
