# stamp — reference

Version 1.0.0. Example native Go library; no dependencies.
The Go package uses only the standard library (`crypto/rand`).

Install by path with `--allow-native`, then `use stamp` at
the top of any file that calls it. The flag is required
because this library is Go code that runs with your program;
`tricks.lock` records that consent. Names from the library
join your program's scope, so a task in your project with the
same name is a compile error naming both files.

## Tasks

### new_stamp

Returns a new random stamp id as text, in the 8-4-4-4-12
hexadecimal shape: `new_stamp` gives something like
`"3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f"`. Every call is
different, from the operating system's random source.

### is_stamp value

Takes text, returns yes/no: `is_stamp id` is `yes` when the
text has the stamp shape (either letter case), and `no`
otherwise. It never fails.

### normalize_stamp value

Takes text, returns the same stamp in lower case. It **can
fail** when the text is not a stamp, so handle it like any
fallible task:

```tricks
clean = normalize_stamp typed or else "not a stamp"
```

## Trust

This is example code in the Tricks repository. Its Go source
is in `go/` — read it before installing, as with any native
library.
