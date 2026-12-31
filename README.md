# Glim — Write it like you say it.

Glim is a human-first programming language that transpiles to Go.
Simple English in, fast native programs out. No braces, no semicolons,
no boilerplate.

```glim
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Output:

```text
Hello Mubashir, next year you will be 17
```

## Status

Glim is being built phase by phase. Each phase ships as its own
version with a GitHub release, and the next phase starts only after
the current one is tested on real Windows.

| Phase | What | Status |
| :--- | :--- | :--- |
| 1. Install | Windows installer, PATH setup, Go check-or-download, `glim -v` | v0.0.1 |
| 2. First run | Lexer, parser, Go generator for `say`, variables and math; `glim run` | v0.0.1 |
| 3. Core language | Strict type checker, decisions, loops, lists, maps; `glim check`, `glim show-go` | Planned |
| 4. Full programs | Tasks, groups, failures, multiple files, standard modules; `glim new`, `build`, `test` | Planned |
| 5. Web and concurrency | `use web`, `needs`, `background`, `together`, channels | Planned |
| 6. Editor tools | `glim format`, `glim lsp`, VS Code extension | Planned |
| 7. Release | Upgrade and uninstall, code signing, docs | Planned |

The full language design lives in [docs/spec-v1.1.md](docs/spec-v1.1.md).

## Install (Windows)

1. Download `glim-setup-<version>-windows-amd64.exe` from the
   [latest release](https://github.com/mubasher-chaudhary/Glim/releases).
2. Run it. Glim installs per-user (no admin needed) and adds itself
   to your PATH.
3. The installer checks for Go: if Go is already installed it is
   left alone, otherwise the installer downloads Go for you, because
   `glim run` compiles your program with Go under the hood.
4. Open a new terminal and check:

```powershell
glim -v
glim --version
```

## Run your first program

Save this as `main.glim`:

```glim
name = "Mubashir"
age = 16
say "Hello [name], next year you will be [age + 1]"
```

Then:

```powershell
glim run main.glim
```

The first run compiles your program with Go and caches it. Running
the same unchanged program again reuses the compiled program, so
repeat runs are fast.

## Build from source

Glim itself is written in Go (1.22+):

```powershell
go test ./...
go build -o glim.exe ./cmd/glim
```

## License

Apache-2.0. See [LICENSE](LICENSE).
