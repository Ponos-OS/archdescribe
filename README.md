# archdescribe

Reads a repository, discovers what happens when each entry point is called (`POST /orders -> INSERT orders -> PUBLISH OrderPlaced`) and writes it as architecture diagrams. The code is the source; comments only enrich what the tool already found. Deterministic, no LLM.

Two stages: `extract` writes language-neutral JSON files (the extracted files), `generate` reads them and writes every configured output. The first format is `c4`, a [LikeC4](https://likec4.dev) project.

| Command    | What it does                                                                   |
| ---------- | ------------------------------------------------------------------------------ |
| `extract`  | Source files to the extracted files                                            |
| `generate` | Extracted files to every configured output; `--format c4` writes only that one |
| `check`    | Validates the `archdescribe` comments and lists unresolved calls               |
| `version`  | Prints the tool version and the supported formats                              |

Every command reads `archdescribe.yaml` (`--config` names another file) and rejects an invalid one, reporting every problem with its line. `check` validates the configuration and then stops: the comment support is not built yet.

## Configuration

```yaml
version: 1

services:
  - name: orders-api
    root: services/orders-api
    language: python

extraction:
  dir: .archdescribe/extracted

outputs:
  - format: c4
    dir: architecture/generated
    options:
      project: shop

ignore:
  - "**/migrations/**"

unresolved: warn

detectors:
  rules: []
```

Paths are relative to the file. Directories the tool writes (`extraction.dir`, each output `dir`) are created. The `c4` format takes one option, `project`, the LikeC4 project name.

## Develop

```sh
task test             # unit tests
task lint:check       # golangci-lint and ast-grep, changes nothing
task lint             # the same, applying fixes and formatting
task test:integration # LIKEC4_BIN=<likec4> task test:integration
```

Dependencies point one way, which depguard enforces in `.golangci.yml`: `model` imports nothing of the tool, `emit` and `config` import only `model` and nothing else of the tool, and `cmd` goes through the root package. Registries are values built in `cmd/archdescribe`; nothing registers itself in `init`.

## Reading source files

`extract` finds the files of each service (skipping what a `.gitignore` from the configuration directory down leaves out, what `ignore` matches relative to the configuration directory, `.git` and symbolic links), reads them in parallel and writes, for each file, its symbols, imports, calls, decorators, comments and syntax errors into the service file. A file with a syntax error is reported on stderr with its line and still extracted as far as it could be read; it does not stop the run. Files are listed in path order and nothing depends on the order they finish in, so the same input gives byte-identical output. Calls and argument texts are cut at 512 bytes.

### The Python parser

Python is read with [gotreesitter](https://github.com/odvcencio/gotreesitter), a pure Go tree-sitter runtime that carries its grammars as data (Python, and the TypeScript and TSX grammars the next feature needs, are in it). It builds with `CGO_ENABLED=0`, so one static binary cross-compiles, and it is the only one of the bindings that was tried that does:

| Binding                                                                      | Result                                                                                                                                 |
| ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `github.com/odvcencio/gotreesitter` v0.59.0                                  | Chosen. No cgo. The 701 Python files under `backend/` (2.1 MB) parse without a syntax error in 1.5 s on one core; the binary is 20 MB. |
| `github.com/xo/transit` v0.7.11                                              | Pure Go as well, but it requires Go 1.27.1 and this tool is on 1.26.                                                                   |
| `github.com/tree-sitter/go-tree-sitter`, `github.com/smacker/go-tree-sitter` | Wrap the C runtime through cgo, which needs a C cross-toolchain per target.                                                            |

### Speed and memory

Measured on 16 cores. Nestral's `backend/nestral` and `backend/persistor` (498 files after `.gitignore`) take 0.6 s and 44 MB of resident memory.

Results are handed to the writer in path order and appended to the service file as they arrive, with at most twice as many files started ahead of the writer as there are workers, so memory depends on the number of workers and the largest file, not on the number of files. Copies of `backend/nestral` under one service root:

| Files |   Time | Max resident memory |
| ----: | -----: | ------------------: |
|   364 | 0.46 s |               41 MB |
| 1,456 |  1.4 s |               46 MB |
| 5,824 |  4.9 s |               49 MB |

Without streaming the same runs took 60, 132 and 402 MB.
