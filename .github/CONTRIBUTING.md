# Contributing

## Quick start

```sh
task list
```

Dependencies point one way, which depguard enforces in `.golangci.yml`: `model` imports nothing of the tool, `emit` and `config` import only `model` and nothing else of the tool, and `cmd` goes through the root package. Registries are values built in `cmd/archdescribe`; nothing registers itself in `init`.

## Releasing

Every push to `main` runs `.github/workflows/release.yml`. It lints first, and its `check_release` job decides whether anything is released. [svu](https://github.com/caarlos0/svu) reads the conventional commits since the last tag: `fix:` bumps the patch, `feat:` the minor, `!` or a `BREAKING CHANGE` footer the major; `docs:`, `chore:` and the like release nothing. Only when a bump is due does the `release` job run: it tags the commit, GoReleaser builds the binaries for linux and macOS (amd64, arm64) and windows (amd64) and writes the changelog of the GitHub release from the commit messages, and the binaries are kept as the `dist` artifact of the run.

Each registry has its own workflow that starts when `Release` ends and publishes only if that run left a `dist` artifact: `publish-pypi.yml` wraps the binaries into one wheel per platform with `packaging/pypi/build_wheels.py` and uploads them. A new registry is a new workflow of the same shape.

The version comes only from the tag, through `-ldflags` (`archdescribe.Version` has no default). A binary built without it refuses to run, and the release fails if the built binary does not report the version of the tag. The Taskfile passes `0.0.0-dev` to `task build` and the test tasks; a plain `go test ./...` fails for the same reason.

One-time setup: add `archdescribe` as a [pending trusted publisher](https://docs.pypi.org/trusted-publishers/creating-a-project-through-oidc/) on PyPI (repository `kasir-barati/archdescribe`, workflow `publish-pypi.yml`, environment `pypi`) and create the `pypi` environment in the repository settings. npm is planned in [PUBLISHING_NPM.md](PUBLISHING_NPM.md).

To try the release without publishing anything, from a commit with a tag behind it:

```sh
go run github.com/goreleaser/goreleaser/v2@v2.20.5 release --snapshot --clean
python3 packaging/pypi/build_wheels.py --version 0.0.0
```

## Design and code philosophy

- When you use an LLM model to developer a feature use another model to code review it with this message:
  - Be critical.
  - Look for corner cases and potential performance issues.
  - Look at the code and tests, do they make sense.
  - Do we have a better write the same code in a more readable and maintainable manner.
- Add the prompt you fed into LLM and the follow up discussions with it in the GitHub issue (for this you can create a markdown file when we finished working on a feature). This way we know what we have done.
- Prefer early returns over nested conditionals.
- Optimize for readability and maintainability.
- Avoid unnecessary abstractions.
- Use descriptive variable, function, and class names.
- Follow linting, formatting, and test conventions.

## Design notes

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
|   495 | 0.20 s |               61 MB |
| 1,980 | 0.67 s |              122 MB |
| 7,920 |  2.6 s |              354 MB |

Memory grows with the number of files of one service, about 40 KB a file. Reading alone would not: files are parsed in parallel and handed on in path order with at most twice as many started ahead as there are workers, and that is how they used to be written, which kept a run at 41 to 49 MB from 364 to 5,824 files. Reading the comments needs the facts of all the files of a service (a comment binds to the function or statement below it), so they are held until the service is written. Services are processed one after the other, so the cost is that of the largest service.

### Resolving calls

`internal/resolve` binds the calls and argument texts of one service to the symbols and constants defined in it. It works on the extracted facts only (symbols, imports, calls, constants) and knows no language: what differs between languages comes from a `resolve.Conventions` that the language's package implements (how a file is named in an import, what the receiver is called inside a method, which methods are abstract, how a literal is written). The Python one is `lang/python/conventions.go`.

- **Names.** A name is looked up in its own file, then through its imports (aliases, named imports, relative imports, wildcard imports, and re-exports through a package), then through the base classes for the receiver (`self.x`) and for `Class.x`.
- **Abstract bases.** A call to a method binds to the method and to every override in a subclass found in the project, since the class of a receiver is not known. An abstract method is left out when it has an implementation, and is reported unresolved when it has none.
- **Constants.** An argument that is a literal, or a name assigned a literal at module level or in a class body (directly, through other constants, or imported), resolves to that literal.
- **Unresolved, with a reason:** a receiver whose class is not known (`self.broker.publish`, a parameter), a name from outside the project, a name assigned more than once, a value computed or read at run time (a call, an f-string, `settings.queue`), and a chain longer than `resolve.depth`. Cycles end the same way.

It also reads the type annotations of parameters, fields and return values (a generator or an awaitable gives what it holds), what a class's constructor is given where the class is made (when every place gives the same type) and what a variable of a function was made from, so `self._broker.publish` reaches the broker class through its annotation and an abstract class reaches its implementations.

#### Python conventions

- A file is importable by its path (`src/app/orders.py` as `src.app.orders`) and, when the directories above it each hold an `__init__.py`, by the name below the first directory that does not (`app.orders`). Matching more loosely would mistake `import json` for a project file.
- A leading dot in an import is the package of the importing file, each further dot the package above it.
- The receiver is `self` or `cls`. A method is abstract when it is marked `abstractmethod` or its class is a `Protocol`.
- A literal is a plain quoted string or digits; f-strings and bytes are not, and escape sequences are kept as written.
