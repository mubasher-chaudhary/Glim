# uuid — reference

Version 1.0.0. Native Go library; no dependencies. The Go
package uses only the standard library (`crypto/rand`).

Install: `tricks tiki install uuid --allow-native`, then
`use uuid` at the top of any file that calls it. The
`--allow-native` flag is required because this library is Go
code that runs with your program; `tricks.lock` records that
consent. Names from the library join your program's scope, so
a task in your project with the same name is a compile error
naming both files.

## Tasks

### new_uuid

Returns a new random version 4 UUID as text:
`new_uuid` gives something like
`"3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f"`. Every call is
different, from the operating system's random source.

### is_uuid value

Takes text, returns yes/no: `is_uuid id` is `yes` when the
text is a UUID in the standard 8-4-4-4-12 hexadecimal form
(either letter case), and `no` otherwise. It never fails.

### normalize_uuid value

Takes text, returns the same UUID in lower case. It **can
fail** when the text is not a UUID, so handle it like any
fallible task:

```tricks
clean = normalize_uuid typed or else "not a uuid"
```

## Trust

This is an official library, reviewed in the Tricks
repository. Its Go source is in `go/` — read it before
installing, as with any native library.
