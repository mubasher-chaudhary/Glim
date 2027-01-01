# uuid

UUIDs for Tricks programs, by Mubashir Chaudhary. This is an
official **native** library: `api.trx` declares the tasks and
the Go package in `go/` implements them, so installing it
needs explicit consent.

## Install

```text
tricks tiki install uuid --allow-native
```

## Use

```tricks
use uuid

id = new_uuid
say id
if is_uuid id then say "valid uuid"
say normalize_uuid "3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F" or else "not a uuid"
```

Output (the first line is a fresh random UUID every run):

```text
3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f
valid uuid
3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f
```

Full reference: [docs/uuid.md](docs/uuid.md).
