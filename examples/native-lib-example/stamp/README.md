# stamp (example native library)

The reference example for writing a native (Go-backed) Tiki
library, by Mubashir Chaudhary. `api.trx` declares the tasks
and the Go package in `go/` implements them.

This is an **example**, not an official library: it is not in
the Tiki registry and does not ship bundled with Tricks. Copy
this folder to start your own native library. (UUIDs are
standard library now — `use uuid`, no install. Stamp ids use
the same 8-4-4-4-12 shape so the example stays realistic.)

## Try it

From a project folder, install this folder by path:

```text
tricks tiki install <path-to-this-folder> --allow-native
```

## Use

```tricks
use stamp

id = new_stamp
say id
if is_stamp id then say "valid stamp"
say normalize_stamp "3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F" or else "not a stamp"
```

Full reference: [docs/stamp.md](docs/stamp.md). The native
library author guide is in `docs/tiki.md` in the Tricks repo.
