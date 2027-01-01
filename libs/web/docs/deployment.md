# Deployment

## One binary

```text
tricks build
```

Produces `build/<name>` (`.exe` on Windows): a standalone
program with the web library compiled in. Copy it to a server
and run it; no Tricks install needed there.

## Port from the environment

```tricks
use web
use env

get "/"
    give "Hello!"

port_text = get setting "PORT" or else "8080"
port = number from port_text or else 8080
start port
```

Most hosts set `PORT`; this reads it, defaulting to 8080.

## Working directory

`tricks run <folder>` runs the program inside the project
folder, so relative paths like `index.html` and `account.json`
resolve next to your `.trx` files. A built binary resolves
relative paths against wherever it is launched from — launch
it from its data folder, or use absolute paths.

## Not included yet

No database, auth, sessions, TLS termination or crypto in the
library yet. Put a reverse proxy in front for HTTPS, keep
state in memory or JSON files, and treat this as a sharp tool
for APIs and small services — honestly, not a production bank.
