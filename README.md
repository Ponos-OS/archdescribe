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

resolve:
  depth: 8

detectors:
  disable: []
  rules:
    - name: publisher
      call: shop.queues.Publisher.send
      kind: broker.publish
      target: 0
      system: RabbitMQ
```

`resolve.depth` (1 to 50, default 8) is how many imports, re-exports, aliases and base classes one lookup follows before it gives up and reports why. Paths are relative to the file. Directories the tool writes (`extraction.dir`, each output `dir`) are created. The `c4` format takes one option, `project`, the LikeC4 project name.

## Develop

```sh
task test             # unit tests
task lint:check       # golangci-lint and ast-grep, changes nothing
task lint             # the same, applying fixes and formatting
task test:integration # LIKEC4_BIN=<likec4> task test:integration
```

Dependencies point one way, which depguard enforces in `.golangci.yml`: `model` imports nothing of the tool, `emit` and `config` import only `model` and nothing else of the tool, and `cmd` goes through the root package. Registries are values built in `cmd/archdescribe`; nothing registers itself in `init`.

## Reading source files

`extract` finds the files of each service (skipping what a `.gitignore` from the configuration directory down leaves out, what `ignore` matches relative to the configuration directory, `.git` and symbolic links), reads them in parallel and writes, for each file, its symbols, imports, calls, constants, loops over names, decorators, comments and syntax errors into the service file, after the entry points the detectors found in them. A file with a syntax error is reported on stderr with its line and still extracted as far as it could be read; it does not stop the run. Files are listed in path order and nothing depends on the order they finish in, so the same input gives byte-identical output. Calls and argument texts are cut at 512 bytes.

### The Python parser

Python is read with [gotreesitter](https://github.com/odvcencio/gotreesitter), a pure Go tree-sitter runtime that carries its grammars as data (Python, and the TypeScript and TSX grammars the next feature needs, are in it). It builds with `CGO_ENABLED=0`, so one static binary cross-compiles, and it is the only one of the bindings that was tried that does:

| Binding                                                                      | Result                                                                                                                                 |
| ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `github.com/odvcencio/gotreesitter` v0.59.0                                  | Chosen. No cgo. The 701 Python files under `backend/` (2.1 MB) parse without a syntax error in 1.5 s on one core; the binary is 20 MB. |
| `github.com/xo/transit` v0.7.11                                              | Pure Go as well, but it requires Go 1.27.1 and this tool is on 1.26.                                                                   |
| `github.com/tree-sitter/go-tree-sitter`, `github.com/smacker/go-tree-sitter` | Wrap the C runtime through cgo, which needs a C cross-toolchain per target.                                                            |

### Speed and memory

Measured on 16 cores, on copies of Nestral's `backend/nestral/src` under one service root, from reading the files to writing the service file:

| Files |   Time | Max resident memory |
| ----: | -----: | ------------------: |
|   495 | 0.65 s |               55 MB |
| 1,980 |  2.0 s |              106 MB |
| 7,920 |  7.1 s |              341 MB |

Memory grows with the number of files of one service, about 40 KB a file. Reading alone would not: files are parsed in parallel and handed on in path order with at most twice as many started ahead as there are workers, and that is how they used to be written, which kept a run at 41 to 49 MB from 364 to 5,824 files. Finding entry points binds names across the whole service (imports, base classes, constants), so the facts of one service are held until detection is done, then written. Services are processed one after the other, so the cost is that of the largest service.

## Resolving calls

`internal/resolve` binds the calls and argument texts of one service to the symbols and constants defined in it. It works on the extracted facts only (symbols, imports, calls, constants) and knows no language: what differs between languages comes from a `resolve.Conventions` that the language's package implements (how a file is named in an import, what the receiver is called inside a method, which methods are abstract, how a literal is written). The Python one is `lang/python/conventions.go`.

- **Names.** A name is looked up in its own file, then through its imports (aliases, named imports, relative imports, wildcard imports, and re-exports through a package), then through the base classes for the receiver (`self.x`) and for `Class.x`.
- **Abstract bases.** A call to a method binds to the method and to every override in a subclass found in the project, since the class of a receiver is not known. An abstract method is left out when it has an implementation, and is reported unresolved when it has none.
- **Constants.** An argument that is a literal, or a name assigned a literal at module level or in a class body (directly, through other constants, or imported), resolves to that literal.
- **Unresolved, with a reason:** a receiver whose class is not known (`self.broker.publish`, a parameter), a name from outside the project, a name assigned more than once, a value computed or read at run time (a call, an f-string, `settings.queue`), and a chain longer than `resolve.depth`. Cycles end the same way.

Not read yet: type annotations of parameters and attributes, which is what would bind `broker.publish` when `broker` is an argument, and attributes kept on `self`.

### Python conventions

- A file is importable by its path (`src/app/orders.py` as `src.app.orders`) and, when the directories above it each hold an `__init__.py`, by the name below the first directory that does not (`app.orders`). Matching more loosely would mistake `import json` for a project file.
- A leading dot in an import is the package of the importing file, each further dot the package above it.
- The receiver is `self` or `cls`. A method is abstract when it is marked `abstractmethod` or its class is a `Protocol`.
- A literal is a plain quoted string or digits; f-strings and bytes are not, and escape sequences are kept as written.

## Detectors

A detector recognizes entry points or operations in the facts of one service. Built-in detectors are Go packages, one per framework (`internal/detect/fastapi`), built into a `detect.Registry` in `cmd/archdescribe` and passed down; nothing registers itself. `archdescribe detectors` lists every detector in effect with where it comes from (`built-in`, or `configuration` with the line of the rule) and which are switched off.

- **FastAPI.** The apps (`FastAPI()`) and routers (`APIRouter()`) of a service are the variables assigned from those calls, found whether they are at module level or inside a function, and also through a function declared to return one. A route is a function decorated with `get`, `post`, `put`, `patch`, `delete`, `options`, `head` or `trace` on one of them. Its path is the path in the decorator, behind the `prefix` of its router and of each `include_router` that leads from an app to it, including routers included in a loop over a list of names. A router that no app includes has no entry points. The summary is the `summary` of the decorator, or the first line of the docstring. A route with `include_in_schema=False` is kept, marked `hidden`. A path or prefix that is not a literal is listed as unresolved, with the reason, and its route is left out.
- **Rules.** A rule in `detectors.rules` makes every call to `call` an operation of `kind`, with the table, queue, key or URL read from argument `target` (a position, or the name of a keyword argument) and an optional `system`. `call` is the name an import can use for the function (`shop.queues.Publisher.send`) or the dotted name of a library function as imported (`redis.asyncio.Redis.get`). A target that is not a literal or a constant is listed as unresolved. Rules are matched on the facts, and what they find joins the flows when entry points are linked to their operations.
- **Switching off.** `detectors.disable` names built-in detectors that must not run, such as a framework that is imported but not served.

Instances are followed one step: a variable assigned once from a call to a class of the project (`publisher = Publisher()`, also inside a function) is an instance of that class, so `publisher.send` binds to `Publisher.send`.

The route set of Nestral and of Persistor equals the one in their committed `openapi.json` files; `make integration_test` checks it.
