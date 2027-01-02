# Tricks Formal Grammar

This document is the normative grammar of Tricks. It describes
exactly what the compiler accepts — no more, no less. If this
document and the compiler disagree, that is a bug in one of them;
the conformance tests in `internal/parser/conformance_test.go` and
`internal/checker/conformance_test.go` pin the behaviour down.

## Design principles

Tricks should **read naturally, but behave precisely**.

1. **One meaning per expression.** The same syntax never has two
   interpretations. Where English would be ambiguous, Tricks picks
   one reading and rejects the rest with a clear error.
2. **Explicit over implicit.** Values are never converted silently.
   `"5" + 1` is an error; `number from "5"` is the conversion.
3. **Predictable grammar.** Every valid program follows the rules
   below. English-like phrases have exact shapes (section 6); close
   variations are rejected, not guessed.
4. **Useful errors.** Every rejection names the line, says what is
   wrong in plain words, and gives a fix.
5. **Consistency.** Similar operations follow similar rules:
   comparisons do not chain, blocks always indent 4 spaces, types
   never change after first assignment.

English-like syntax ends at the parser. Inside the compiler
everything is a structured tree with proven types; the Go backend
only ever sees unambiguous operations.

## 1. Lexical rules

- **Files** end in `.trx`, are UTF-8, and one statement goes on one
  line. There are no semicolons and no line continuations.
- **Indentation** defines blocks: exactly **4 spaces per level**.
  A block is one level deeper than its header line, never two.
  Tabs are rejected with a fix message. Blank lines and
  comment-only lines do not affect indentation. Dedenting must land
  exactly on an enclosing level.
- **Comments** start with `--` and run to the end of the line.
  `--` always starts a comment, so `5--3` is `5` followed by a
  comment, and `say --5` is `say` with no value. Write `5 - -3` for
  double negation. There are no multi-line comments.
- **Identifiers** start with a letter or `_`, then letters, digits
  and `_` (`user_name`, `x1`, `_x`). Names are case-sensitive.
  Variables and tasks start with a small letter; group names and
  their fields start with a capital letter. Built-in properties
  (`length`, `first`, `last`) stay small.
- **Keywords** (reserved; they cannot be variable or task names):
  `say yes no true false if else then check when repeat for in to
  while stop skip add subtract remove from keep as of and or not is
  empty contains mod nothing give fail try catch use ask expect
  returns`. Keywords are lower-case only: `Say` and `Yes` are not
  keywords. `true`/`false` are aliases of `yes`/`no`.
- **Contextual words** are ordinary names that gain meaning only in
  specific positions: `a`, `has`, `number`, `decimal`, `text`,
  `bool`, `time`, `list`, `channel`, `json`, `html`, `status`,
  module names (`web`, `files`, ...), and the phrase words of
  section 6 (`read`, `fetch`, `round`, ...). A variable may be
  called `a` or `number`; it may not be called `add`.
- **Whole numbers** are digits only (`42`, `007` reads as 7), in the
  range up to 9223372036854775807; larger literals are a compile
  error. There is no exponent or hex form. A leading `-` is the
  unary minus operator, not part of the literal.
- **Decimals** are digits, one dot, digits (`3.14`). `.5` and `5.`
  are errors. Decimals are approximate (Go `float64`); `0.1 + 0.2`
  prints `0.3`, `1 / 3` prints `0.3333333333333333`.
- **Text** is double-quoted, on one line. Escapes: `\[` `\]` `\"`
  `\\` `\n` `\t`; any other escape is an error. Single quotes are
  not text.
- **Interpolation:** `[expression]` inside text inserts a value.
  The brackets must contain exactly one expression; `[]` is an
  error. Indexing inside interpolation nests correctly:
  `"first [tasks[1]]"`. Write `\[` for a literal bracket.
- **Symbols** are only: `= != > < >= <= + - * / ( ) [ ] , .`
  `==` is rejected with a fix pointing at `=`. `!` alone, `;`,
  `:`, `{`, `}` and friends are errors.

## 2. Grammar (EBNF)

```ebnf
program        = { statement newline } ;
block          = newline indent { statement newline } dedent ;
               (* a block holds at least one statement *)

statement      = say | assignment | index-assign | field-assign
               | if | check | repeat | for | while | stop | skip
               | add | subtract | remove
               | task-decl | native-decl | group-decl | give | fail | try
               | use | expect | route | start | serve | before
               | screen | handler | start-screen
               | background | together | redirect | send
               | expression-statement ;

say            = "say" expression ;
assignment     = [ "keep" ] name [ "as" type ] "=" expression ;
index-assign   = name "[" expression "]" "=" expression ;
field-assign   = expression "." Field "=" expression ;
if             = "if" expression block
                 { "else" "if" expression block }
                 [ "else" block ]
               | "if" expression "then" statement ;   (* no else *)
check          = "check" expression newline indent
                 { "when" expression ( "then" statement | block ) }
                 [ "else" ( statement | block ) ] dedent ;
repeat         = "repeat" expression block ;
for            = "for" name "in" expression "to" expression block
               | "for" name [ "," name ] "in" expression block ;
while          = "while" expression block ;
stop           = "stop" ;
skip           = "skip" ;
add            = "add" expression "to" name ;
subtract       = "subtract" expression "from" name ;
remove         = "remove" expression "from" name ;

task-decl      = "to" name [ inputs ] [ "returns" type ] block
               | "to" Group "." name [ inputs ] [ "returns" type ] block ;
native-decl    = "native" "to" name [ typed-inputs ]
                 "returns" ( type | "nothing" ) [ "can" "fail" ]
               | "native" "to" Group "." name [ typed-inputs ]
                 "returns" ( type | "nothing" ) [ "can" "fail" ] ;
               (* legal ONLY in a native Tiki library's api.trx;
                  no block follows; every type is written out;
                  "can fail" = the Go implementation returns a
                  trailing error. See docs/tiki.md *)
inputs         = input { "," input } ;
input          = name [ type ] ;
group-decl     = "a" Group "has" newline indent
                 { Field [ type ] [ "=" expression ] newline } dedent ;
give           = "give" [ ("json" | "html") expression
                        | expression [ "," "status" whole ]
                        | "status" whole ] ;
fail           = "fail" [ whole ] expression ;
try            = "try" block "catch" [ name ] block ;
use            = "use" module [ plain-text ] ;
expect         = "expect" expression ;

route          = ("get"|"post"|"put"|"patch"|"delete") plain-text
                 { "needs" need { "," need } } block ;
need           = name [ type ] ;   (* text when the type is left out *)
start          = "start" expression ;
serve          = "serve" "folder" expression "at" plain-text ;
screen         = "screen" [ plain-text ] newline indent
                 { component } dedent ;
                 (* Official tui library only: use tui after
                    tiki install tui. Exactly one screen. The
                    name is optional and never displayed. *)
component      = [ "theme" ("dark"|"light"|"plain") ]
                   (* first line in screen only, once *)
               | ("title"|"text"|"footer"|"status"|"badge")
                   expression [ align-tail ] [ style-tail ]
               | "spinner" expression [ style-tail ]
               | "divider" [ style-tail ]
               | "spacer" [ whole ]
               | "box" expression [ "width" whole ]
                   [ "height" ( whole | "full" ) ]
                   [ "padding" whole ] [ "margin" whole ]
                   [ align-tail ]
                   [ "border" ("normal"|"rounded"|"double"|"thick") ]
                   [ style-tail ] [ "bg" color ]
                   [ "no" "border" ] block-components
                   (* tails in this strict order. height full
                      fills the available height. no border:
                      borderless card, empty title, no padding,
                      bg fills edge to edge. *)
               | ("row"|"column") block-components
               | "list" expression
               | "choose" expression "into" name
               | "checkboxes" expression "into" name
               | "log" expression
               | "input" expression "into" name
               | "textarea" expression "into" name
               | "confirm" expression "into" name
               | "table" plain-text { "," plain-text }
                   "from" expression
               | "progress" expression "value" expression
               | "tabs" block-of-tabs
               | "form" expression block-of-fields
               | "modal" expression "when" name block-components
               | "toast" name
                   (* modal/toast top level in screen only *)
               | "sidebar" ( props | [ "left" | "right" ]
                   [ "width" whole ] [ "bg" color ] )
                   [ block-of-sidebar-lines ]
                   (* full height, built-in padding; default
                      side right. The block may be omitted when
                      a copied sidebar declaration supplies
                      default content. *)
               | "section" expression [ props ]
                   (* inside sidebar only *)
               | "item" expression [ "value" expression ]
                   ( props | [ "dot" color ] )
                   (* inside sidebar only *)
               | "prompt" [ expression ] ( props | old-prompt-tails )
                   "into" name [ block-of-meta ]
                   (* placeholder optional when a copied prompt
                      declaration supplies one; h-<3-12> is the
                      minimum total lines. Props and "into" may
                      come in any order. *)
               | "meta" expression [ props ]
                   (* inside prompt only, once *)
               | "chat" expression ( props | [ "accent" color ]
                   [ "bg" color ] )
               | "message" expression props
                   (* variant-user | variant-ai *)
               | "card" props [ block-of-card-lines ]
                   (* title/content/footer; block optional with
                      a copied card declaration *)
               | "content" expression [ props ]
                   (* inside card only *)
               | "statusbar" { props | "left" expression
                   | "right" expression }
                   (* sides and props in any order; at least one
                      side, counting copied defaults *) ;
props          = { prop } ;
                   (* utility props, any order, one per family.
                      Only in component prop position; a prop
                      token anywhere else is an error. Mixing
                      props with old tails on one line is an
                      error. Which families a component takes
                      is checked per component; unknown props
                      list the available ones. *)
prop           = "--" ("left"|"right"|"center"|"bold"|"dim")
               | ("w"|"h") "-" ( whole | "full" )
                   (* w: 1-100 percent *)
               | ("p"|"px"|"py"|"m"|"mx"|"my") "-" whole
               | ("bg"|"text"|"accent"|"dot") "-"
                   ( color-name | "[" hex-color "]" )
               | "border" [ "-" ("normal"|"rounded"|"double"
                   |"thick"|color-name) | "-[" hex-color "]" ]
               | "variant" "-" ("dark"|"light"|"minimal"
                   |"user"|"ai") ;
                   (* variant-user/ai: message only; the others
                      everywhere a variant fits *)
component-decl = "component"
                   ("sidebar"|"prompt"|"message"|"card"
                   |"statusbar") newline indent
                   { "prop" props newline
                   | default-content-line }
                   dedent ;
                   (* a copy-in component declaration, normally
                      in components/<name>.trx loaded by
                      use <name> or use <name>-01. Top level
                      only, use tui in its file, one declaration
                      per kind. Default content: section/item
                      (sidebar), placeholder/meta (prompt),
                      title/content/footer (card), left/right
                      (statusbar), none (message). A usage prop
                      overrides a default of the same family;
                      default content applies when the usage
                      writes none. *)
align-tail     = "align" ("left"|"center"|"right") ;
style-tail     = "in" color { "bold" | "dim" | "underline" } ;
color          = name | hex-color ;
hex-color      = "#" hexdigit hexdigit hexdigit
                 hexdigit hexdigit hexdigit ;
handler        = "on" "key" plain-text block
               | "on" "select" name "," name block
               | "on" "submit" name block ;
start-screen   = "start" "screen" ;
before         = "before" "every" "request" block ;
background     = "background" block ;
together       = "together" block ;
redirect       = "redirect" expression ;
send           = "send" expression "to" name ;
expression-statement = expression ;
               (* in practice a call, a module phrase, ask,
                  or receive; the checker rejects the rest *)

type           = "number" | "decimal" | "text" | "bool" | "yes-no"
               | "time" | Group
               | "list" "of" type | "channel" "of" type
               | "map" "of" type "to" type ;

expression     = or-else ;
or-else        = or-expr [ "or" "else" or-expr ] ;
or-expr        = and-expr { "or" and-expr } ;
and-expr       = comparison { "and" comparison } ;
comparison     = additive [ comp-op additive
                          | "is" [ "not" ] "empty"
                          | "contains" additive ] ;
               (* at most ONE comparison: chaining is an error *)
comp-op        = "=" | "!=" | ">" | "<" | ">=" | "<=" ;
additive       = multiplicative { ("+" | "-") multiplicative } ;
multiplicative = unary { ("*" | "/" | "mod") unary } ;
unary          = "-" unary | "not" comparison | postfix ;
postfix        = primary { "[" expression "]"
                         | "." name [ call-args ] } ;
primary        = whole | decimal | text | "yes" | "no" | "nothing"
               | name [ call-args ]              (* call or variable *)
               | Group { Field primary-ish
                         { "," Field primary-ish } }
               | "(" expression ")"
               | list | map | empty-list
               | "ask" unary
               | ("number" | "decimal" | "text") "from" unary
               | module-phrase | web-phrase ;
call-args      = argument { "," argument } ;
argument       = or-expr ;   (* stops at comma and at "or else" *)
list           = "[" [ expression { "," expression } [ "," ] ] "]" ;
map            = "[" pair { "," pair } [ "," ] "]" ;
pair           = expression-no-equals "=" expression ;
empty-list     = "[" "]" "of" type ;
```

Notes on the grammar as implemented:

- A call takes every comma-separated value after the task name, to
  the end of the expression. A nested call as an argument therefore
  consumes the rest: in `add_one double 5`, `double 5` is the single
  argument. Store an inner multi-input call in a variable first.
  Parentheses group an argument (`double (5)`), they are not call
  syntax.
- `ask` and conversions (`number from x`) take one unary operand:
  `number from ask "Age? " or else 0` converts the answer, then
  `or else` supplies the fallback.
- In a list literal, items are parsed with `=` meaning "map pair",
  so `[1 = 1, 2]` is read as a map and rejected for the unpaired
  `2`. Every entry is a pair (map) or none is (list).
- Group construction fields are `Field value` pairs separated by
  commas; a comma followed by a known group name starts the next
  value, which is what makes `[User Name "Ali", User Name "Zain"]`
  a list of two Users.

## 3. Operator precedence and associativity

Tightest binding first. All binary operators are left-associative
except comparisons, which do not associate at all (section 4).

| Level | Operators | Meaning |
| :--- | :--- | :--- |
| 1 (tightest) | `[index]`, `.field`, `.method args`, call args | postfix |
| 2 | unary `-` | negation (`- -x` is allowed; `--x` is a comment) |
| 3 | `*` `/` `mod` | multiplication, division (always decimal), remainder |
| 4 | `+` `-` | addition (text `+` text joins), subtraction |
| 5 | `=` `!=` `>` `<` `>=` `<=` `contains` `is [not] empty` | comparison — **non-associative** |
| 6 | `not` | binds looser than comparison: `not age = 16` is `not (age = 16)` |
| 7 | `and` | both sides must be yes/no |
| 8 | `or` | both sides must be yes/no |
| 9 (loosest) | `or else` | fallback for a value that can fail |

Verified readings: `1 + 2 * 3` is 7; `10 - 4 - 3` is 3;
`20 / 5 / 2` is 2; `a or b and c` is `a or (b and c)`;
`not a and b` is `(not a) and b`; `total 1, 2 + 3` passes 1 and 5.

There is **no power operator**. `2 to the power of 8` is rejected.

## 4. The `=` rule

`=` has exactly three roles, decided by position, never by guessing:

1. **Assignment** — at the start of a statement after a name
   (`age = 16`, `keep max = 100`, `price as decimal = 19.99`), after
   an index or field (`tasks[1] = "x"`, `ali.Name = "Zain"`), and
   after a group field name in a declaration (`IsAdmin = no`).
   The first assignment creates the variable; later assignments
   change it. Assignment is a statement, not an expression: it
   produces no value and cannot appear inside a condition.
2. **Map pair** — inside `[ ]` at the top level of an entry:
   `["name" = "Ali"]`.
3. **Comparison** — everywhere else an expression is expected:
   `if choice = "2"`, `expect total = 35`, `say age = 16`.

Consequences, all deliberate:

- `if x = 5` **compares**; it never assigns. `x` is unchanged.
- `a = b = c` assigns the yes/no result of `b = c` to `a`. If `a`
  is a number this is a type error; if `a` is yes/no it works.
  Write it on two lines if that is not what you mean.
- Comparisons **cannot chain**: `1 < 2 < 3`, `x = y = z` and
  `1 < 2 = yes` are compile errors. Write
  `if 1 < x and x < 3`.
- `==` does not exist; the lexer rejects it and suggests `=`.

## 5. Types

Types: `number` (whole, Go `int`), `decimal` (Go `float64`),
`text`, `bool` (written `yes`/`no`, type name `bool` or `yes-no`),
`time`, `list of T`, `map K to V` (written as a literal), a group
name, `channel of T`, `nothing`, and `anything` for mixed map
values. Types are inferred; writing them is optional clarity.

Rules (enforced while writing, unless marked *run*):

- A variable keeps the type of its first assignment forever.
  Redeclaring the same name is just assignment; there is no
  shadowing — assigning a name from an inner block changes the
  outer variable. A name first created inside a block is local to
  that block. Loop variables exist only inside the loop. Task
  inputs shadow outer names inside the task.
- No automatic conversion, ever: `"5" + 1`, `yes + 1` and
  `1 < "2"` are errors. Convert explicitly with
  `number from x`, `decimal from x`, `text from x`.
- Whole and decimal **variables** cannot mix in one operation.
  Plain number literals adapt: `price + 2` and `x = 2` for a
  decimal `x` are fine; assigning a decimal value or variable to a
  whole-number variable is an error.
- `/` always gives a decimal (`7 / 2` is `3.5`, `10 / 5` is `2`).
  `mod` needs whole numbers and takes the sign of the left side
  (`-7 mod 3` is `-1`).
- Conditions (`if`, `while`, `and`, `or`, `not`) must be yes/no.
  There is no truthiness.
- Ordering (`> < >= <=`) works on numbers and text only.
  Equality works on numbers, decimals, text, yes/no, time and
  groups whose fields are all comparable. **Lists and maps cannot
  be compared with `=`**; compare `.length` or items instead.
- Lists hold one type; mixed literals are errors. `[]` alone is an
  error — write `[] of text`. Nested lists and maps are allowed.
- Positions are 1-based. Literal `tasks[0]` is a compile error;
  an out-of-range position or missing map key is a *run* failure
  with a plain-words message (catchable where failures are).
- `nothing` is only for `say nothing` (prints an empty line),
  `give nothing`, and defaults; assigning it to a typed variable
  is an error. Use a real default (`0`, `""`).
- `keep` values cannot be changed, including through `add`,
  `remove` and index assignment.
- A variable that is created but never read is an error (typo
  protection). Using a name before its first assignment is an
  error; tasks and groups may be used before their definition.
- Duplicate task or group names are errors. Wrong argument counts
  and unknown fields are errors with the closest name suggested.
- Whole-number arithmetic wraps past the 64-bit range instead of
  failing (Go `int` behaviour); literals beyond the range are
  compile errors (section 1).

## 6. English-like statement forms: exact shapes

These phrases are grammar, not free English. Each has one shape;
anything else is rejected.

| Form | Shape | Notes |
| :--- | :--- | :--- |
| add | `add expression to name` | number/text/list target; target is a plain name |
| subtract | `subtract expression from name` | numbers only |
| remove | `remove expression from name` | list or map; removing a missing item/key changes nothing |
| ask | `ask unary` | prompt value; result is text |
| conversion | `number from unary`, `decimal from unary`, `text from unary` | can fail |
| files | `read file arg`, `delete file arg`, `write expr to file arg`, `append expr to file arg`, `file arg exists` | needs `use files` |
| json | `read json arg [as type]`, `turn arg into json` | needs `use json` |
| http | `fetch arg`, `send expr to url arg` | needs `use http` |
| math | `round arg`, `square root of arg`, `random between expr and arg` | needs `use math` |
| text | `uppercase of arg`, `lowercase of arg`, `trim arg`, `split arg by arg`, `join arg with arg` | needs `use text` |
| env | `get setting arg` | needs `use env` |
| uuid | `new_uuid`, `is_uuid arg`, `normalize_uuid arg` | needs `use uuid`; normalize can fail |
| time | `now`, `today`, `wait expr [unit]`, `format time arg as arg` | needs `use time` |
| web | `param arg`, `query arg`, `header arg`, `body as map`, `body as Group` | routes only |
| channel | `channel of type`, `send expr to name`, `receive from name` | |

Rejected variations (verified):

- `add amount and tax to balance` — error: `and` joins yes/no
  values. Write `add amount + tax to balance`.
- `add amount to balance and history` — error: unexpected `and`
  after the line. One target per `add`; write two lines.
- `add 2 to xs[1]` — error: the target must be a plain name.
- `remove "l" from s` where `s` is text — error: `remove` works
  on lists and maps.
- `subtract 1 from xs` where `xs` is a list — error pointing at
  `remove`.
- `if yes then say "a" else say "b"` — the one-line `then` form
  has no `else`; use the block form.

## 7. Error model

Two kinds of failure, and the spec says which is which:

- **Write errors** (compile time): everything the checker can
  prove — syntax, types, unknown names, wrong argument counts,
  literal divide/mod by zero, literal index 0, unhandled failures.
  Reported as Where (file, line, caret) / What / Fix, one at a
  time, first error first.
- **Run failures**: things that depend on live data — division by
  a variable zero, out-of-range index, missing map key,
  `number from "abc"`, missing files, failed requests. A failure
  must be handled: inside `try`/`catch`, with `or else`, or inside
  a task (which passes it to the caller, who follows the same
  rule). An unhandled failure at top level is a write error; in a
  route it becomes a 500 response. `fail "message"` raises one;
  `fail 404 "message"` in a route sets the status.

Runtime behaviour fixed points: `for n in 5 to 1` runs zero times;
`repeat` with zero or negative count runs zero times; `repeat`
needs a whole number; `check` with no matching `when` and no
`else` does nothing; removing a missing list item or map key
changes nothing.

## 8. What Tricks deliberately does not have

No `==`, no `;`, no braces, no colons on block headers, no power
operator, no multi-line comments, no single-quoted text, no
truthiness, no implicit conversion, no chained comparisons, no
list/map equality, no assignment expressions. Each absence is a
decision: one canonical way to say each thing, so the grammar
stays predictable for people and for AI tools writing Tricks.
