# Cookbook: File Manager Basics

Write a note, append lines, read it back, check existence, delete
it. Source: `examples/files/`.

> Honest limit: Tricks has no directory-listing phrase yet, so a
> full file browser is not currently possible. Everything below is
> the complete current `use files` surface.

## Folder structure

```text
examples/files/
  tricks.info
  main.trx
```

## Complete source

```tricks
-- File manager basics: write a note, append to it, read it
-- back, check it exists, then delete it.
use files

try
    write "Shopping list\n" to file "note.txt"
    append "- Milk\n" to file "note.txt"
    append "- Bread\n" to file "note.txt"
    if file "note.txt" exists
        say "note.txt exists. Its content:"
        content = read file "note.txt"
        say content
    delete file "note.txt"
    if file "note.txt" exists
        say "Still there?"
    else
        say "Deleted note.txt."
catch problem
    say "File problem: [problem]"
```

## Constructs used

- `use files` opt-in; exact phrases: `write expr to file path`,
  `append expr to file path`, `read file path`,
  `file path exists`, `delete file path`.
- All file operations can fail, so they sit inside
  `try`/`catch problem`. Single-expression fallback alternative:
  `content = read file "note.txt" or else ""`.
- `\n` escape inside text for newlines.

## Run it

```text
tricks run examples/files
```

## Verified output

```text
note.txt exists. Its content:
Shopping list
- Milk
- Bread

Deleted note.txt.
```

## Tests

```text
tricks check examples/files
tricks run examples/files
```

Run it twice: output is identical and no `note.txt` is left behind.

## Common mistakes

- Using file phrases without `use files` at the top of the file.
- Unhandled `read file` at top level (compile error): add `try`
  or `or else`.
- Expecting `write` to append: `write` replaces, `append` adds.
- Inventing a list-directory phrase: it does not exist yet.
