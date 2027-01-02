# Tricks Application Cookbook

Complete, working Tricks applications. Every program here is also
in `examples/` in this repository, was run with the real compiler,
and shows real captured output. AI assistants: use these as
patterns for combining Tricks syntax into applications; do not
invent syntax beyond `../../llms-full.txt`.

| Recipe | App | Key constructs |
| :--- | :--- | :--- |
| [Banking example](banking-example.md) | CLI bank: balance, deposit, withdraw, history, JSON saving | menu loop, `ask`, `number from`, lists, groups, files+json |
| [CLI task manager](cli-task-manager.md) | Todos with save/load and tests | groups, tasks, multi-file, `expect` tests |
| [Expense tracker](expense-tracker.md) | Expenses by category with totals, saved | list of groups, totals loop, JSON persistence |
| [File manager](file-manager.md) | Write/append/read/exists/delete a file | `use files`, `try`/`catch` |
| [Web APIs](web-apis.md) | Todo REST API | routes, `needs`, `param`, status codes, `fail 404` |
| [TUI](tui.md) | Todo screen and dashboard, Official tui library | screen, list, input, table, events |

Run any recipe from the repo root, e.g. `tricks run examples/bank`.
