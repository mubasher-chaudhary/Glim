# Tricks error guide (for AI assistants and humans)

## How to read a Tricks error

```text
Oops — problem in main.trx on line 2:
    if 1 < x < 3
             ^
Comparisons cannot be chained together like this.
Fix: Compare one pair at a time and join them with and, like: if 1 < x and x < 3
```

Four parts: **Where** (file, line, the line itself, caret under the
problem), **What** (plain-words description), **Fix** (concrete
correction). Only the first error is reported; fix it and re-run
`tricks check` to see the next.

## Write errors vs run failures

- **Write errors** are compile-time: syntax, types, unknown names,
  wrong argument counts, literal divide-by-zero, literal index 0,
  unhandled failures. The program does not run.
- **Run failures** depend on live data: variable divide-by-zero,
  out-of-range index, missing map key, `number from "abc"`, missing
  file, failed request, `fail "message"`. They must be handled with
  `try`/`catch`, `or else`, or by a task passing them to its
  caller. In a web route an unhandled failure replies 500.

## Common errors: cause and fix

| Symptom | Cause | Fix |
| :--- | :--- | :--- |
| `==` rejected | Comparison is single `=` | `if x = 5` |
| Comparisons cannot be chained | `1 < x < 3` | `if 1 < x and x < 3` |
| Type cannot change | `age = 5` then `age = "five"` | New variable, or convert explicitly |
| No automatic conversion | `"5" + 1` | `n = number from "5" or else 0` |
| Whole/decimal variables mixed | `whole_var + decimal_var` | `decimal from whole_var` |
| Condition must be yes/no | `if name` (text) | `if name is not empty` |
| Positions start at 1 | `tasks[0]` | `tasks[1]` |
| Empty list needs a type | `xs = []` | `xs = [] of text` |
| Mixed list items | `[1, "two"]` | One type per list |
| Lists/maps cannot be compared | `if xs = ys` | Compare `xs.length = ys.length` |
| Unknown name, closest suggested | Typo | Use the suggested name or declare it first |
| Variable never read | Created but unused (typo guard) | Use it or remove it |
| Changing a keep value | `keep max = 1` then `max = 2` / `add 1 to max` | Use a normal variable |
| stop/skip outside a loop | Misplaced loop control | Move inside the loop |
| Wrong number of inputs | Call args mismatch | Match the task declaration |
| Missing use line | `read file` without `use files` | Add `use files` at top of the file |
| Unhandled failure | `read file "x"` bare at top level | `try`/`catch` or `or else ""` |
| Tabs / indentation | Tab or not 4 spaces per level | Exactly 4 spaces per block level |
| Keyword as name | `add = 5` | Rename the variable |
| Capitalised keyword | `Say "hi"` | Keywords are lower-case |
| Empty interpolation | `say "[]"` | Put an expression inside, or `\[` for a literal |
| add target not a plain name | `add 2 to xs[1]` | `xs[1] = xs[1] + 2` |
| Duplicate task/group | Same name declared twice | Rename one |
| Route needs value missing (400) | Query value absent/empty/wrong type | Supply `?name=value` with the right type |

## Debugging steps

1. `tricks check <target>` — type/syntax errors without running.
2. Read the Fix line first; it usually contains the exact rewrite.
3. `tricks show-go <target>` — see the generated Go when behaviour
   surprises you (debugging aid; never edit the Go).
4. `tricks test <folder>` — run `*_test.trx` expect checks.
5. `tricks doctor` — install problems (version, Go, PATH, cache).
6. For run failures, wrap the smallest failing expression in
   `try`/`catch problem` and `say problem` to see the message.

## Rules for AI assistants fixing Tricks errors

- Apply the Fix line literally before inventing alternatives.
- Never "fix" an error by switching to Python/Go syntax.
- If the error says a feature or phrase shape does not exist,
  rewrite using `llms-full.txt` patterns; do not retry variations.
- After each fix, re-run `tricks check`; report the new first
  error if one appears.
