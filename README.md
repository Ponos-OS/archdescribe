# archdescribe

Reads a repository, discovers what happens when each entry point is called (`POST /orders -> INSERT orders -> PUBLISH OrderPlaced`) and writes it as architecture diagrams. The code is the source; comments only enrich what the tool already found. Deterministic, no LLM.

Two stages: `extract` writes language-neutral JSON files (the extracted files), `generate` reads them and writes every configured output. The first format is `c4`, a [LikeC4](https://likec4.dev) project.

| Command    | What it does                                                                   |
| ---------- | ------------------------------------------------------------------------------ |
| `extract`  | Source files to the extracted files                                            |
| `generate` | Extracted files to every configured output; `--format c4` writes only that one |
| `check`    | Validates the `archdescribe` comments and lists unresolved calls               |
| `version`  | Prints the tool version and the supported formats                              |

Every command reads `archdescribe.yaml` (`--config` names another file) and rejects an invalid one, reporting every problem with its line. `extract` and `check` validate the configuration and then stop: no language parser exists yet.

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
