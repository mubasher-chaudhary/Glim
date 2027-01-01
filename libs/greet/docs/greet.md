# greet — reference

Version 1.0.0. Pure Tricks; no dependencies.

Install: `tricks tiki install greet`, then `use greet` at the
top of any file that calls it. Names from the library join your
program's scope, so a task or group in your project with the
same name is a compile error naming both files.

## Tasks

### greet name

Returns a greeting text: `greet "Ali"` gives
"Assalam-o-Alaikum, Ali!".

### greet_person person

Takes a `Person` group value. Uses the title when there is one:
"Assalam-o-Alaikum, Dr. Fatima!". An empty title gives the plain
greeting.

### farewell name

Returns a farewell text: "Allah Hafiz, Ali. See you soon!".

## Groups

### Person

Fields: `Name` (text), `Title` (text, may be empty).
Build one with `Person Name "Fatima", Title "Dr."`.

## Constants

### default_greeting

The greeting word every task starts with:
"Assalam-o-Alaikum". It is a `keep` constant; read it, do not
assign to it.
