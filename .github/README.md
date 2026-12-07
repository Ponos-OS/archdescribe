<p align="center"><img src="./logo.svg" width="128" height="128" alt="archdescribe logo" /></p>

<h1 align="center">archdescribe</h1>

Reads a repository, discovers what happens when each entry point is called (`POST /orders -> INSERT orders -> PUBLISH OrderPlaced`) and writes it as architecture diagrams. The code gives the structure (which function calls which); short comments next to the code say what it does to other systems. The tool knows no library. Deterministic, no LLM.

Two stages: `extract` writes language-neutral JSON files (the extracted files), `generate` reads them and writes every configured output. The first format is `c4`, a [LikeC4](https://likec4.dev) project.

| Command    | What it does                                                                      |
| ---------- | --------------------------------------------------------------------------------- |
| `extract`  | Source files to the extracted files                                               |
| `generate` | Extracted files to every configured output; `--format c4` writes only that one    |
| `check`    | Reports what is wrong with the comments and the flows; exits non-zero             |
| `init`     | Writes a starter `archdescribe.yaml` with comments; never replaces a file         |
| `explain`  | Prints the flow of one entry point: calls entered, operations, what is unresolved |
| `version`  | Prints the tool version and the supported formats                                 |

Every command reads `archdescribe.yaml` (`--config` names another file) and rejects an invalid one, reporting every problem with its line.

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
  - '**/migrations/**'

unresolved: warn

resolve:
  depth: 8

check:
  watch:
    - sqlalchemy
    - redis
```

`check.watch` names the packages, as the code imports them, that talk to systems outside it (see `check` below). `resolve.depth` (1 to 50, default 8) is how many imports, re-exports, aliases and base classes one lookup follows before it gives up and reports why. Paths are relative to the file. Directories the tool writes (`extraction.dir`, each output `dir`) are created. The `c4` format takes one option, `project`, the LikeC4 project name.

## Reading source files

`extract` finds the files of each service (skipping what a `.gitignore` from the configuration directory down leaves out, what `ignore` matches relative to the configuration directory, `.git` and symbolic links), reads them in parallel and writes, for each file, its symbols, imports, calls, constants, decorators, comments and syntax errors into the service file, after the entry points its comments declare. A file with a syntax error is reported on stderr with its line and still extracted as far as it could be read; it does not stop the run. Files are listed in path order and nothing depends on the order they finish in, so the same input gives byte-identical output. Calls and argument texts are cut at 512 bytes.

## Comments

Short comments next to the code say what it does to other systems, and what starts a flow, routes included. They are written in the comment style of the language (`#` for Python), with the prefix `archdescribe`:

```python
class RedisCache:
    # <archdescribe:does cache.read="{key}" via="Redis" />
    async def get(self, key: str) -> str | None: ...


async def start_run(self, request: ResearchRequest) -> None:
    # <archdescribe:does broker.publish="ResearchRequests" via="RabbitMQ" payload="ResearchRequest" />
    await self._broker.publish(self._entry_queue, request.model_dump())


# <archdescribe:entry message="ResearchRequests" title="Research a profile" />
async def handle(self, request: ResearchRequest) -> None: ...
```

| Tag      | What it says                                                                                                                                                                                                                                                                                                 |
| -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `entry`  | The function below starts a flow: one of `http="POST /x"`, `message="Queue"`, `schedule="..."`, `command="name"`, and an optional `title`                                                                                                                                                                    |
| `does`   | What the code it covers does: one attribute named after the kind (`db.read`, `db.insert`, `db.update`, `db.delete`, `cache.read`, `cache.write`, `cache.delete`, `cache.invalidate`, `broker.publish`, `broker.consume`, `http.call`) whose value is the target, `via` the system, and an optional `payload` |
| `flow`   | Names and describes the flow of the entry point below (Markdown between the tags)                                                                                                                                                                                                                            |
| `step`   | Names and explains the code it surrounds                                                                                                                                                                                                                                                                     |
| `when`   | Gives a branch a readable condition                                                                                                                                                                                                                                                                          |
| `ignore` | Leaves the code it covers out of the flow                                                                                                                                                                                                                                                                    |

- **What a tag covers.** A tag alone on its line, or a pair closed in the same block of comments, is about the code right below it (one blank line is allowed): the function that starts there, or the statement. A pair whose closing tag comes after code covers what is between them, which must be in one function. The Markdown under an opening tag is its body, tidied (trailing spaces off, runs of blank lines reduced to one); attribute values have their whitespace reduced to a space.
- **Wrappers.** A `does` above a function describes what the function does to the outside, so the calls in its body to outside packages are covered by it and are not reported; its calls to other functions of the project are still followed. It can use `{name}` for a parameter of that function in its target. Every call to the function gives the value, so `RedisCache.get` shows the key each caller reads. Each `{name}` has to be a parameter, or `check` says so.
- **Extract.** `extract` writes each valid tag as a comment of the service file, each `does` as an operation (`origin: declared`, with the function it is in and the code it covers) and each `entry` as an entry point. A comment that is wrong is reported on stderr with its file and line and left out; the run goes on.
- **`check`.** Reads the files as `extract` does, writes nothing, and exits non-zero when a comment is wrong: an unknown tag, kind or attribute, a `does` without `via` or with two kinds, a repeated or empty attribute, an `entry` that is not above a function or has no start (or an `http` that is not `METHOD /path`), a tag that is never closed, closes nothing or closes in another function, a tag with no code to cover, a `{name}` that is not a parameter.

## Check

`check` reads the files and walks the flows as `extract` does, writes nothing, and exits non-zero when it finds an error. Every finding is `service: file:line: message`; warnings are printed with `warning:` and do not fail it.

Errors:

- a wrong comment (above);
- a call that a flow reaches into a `check.watch` package, no `does` or `ignore` covers, and the message names the flow it is in: add the comment, or remove the call;
- a queue that is published and not consumed, or consumed (by an entry point `message=` or a `broker.consume`) and not published, with the nearest other name suggested, so a typo shows as two findings. Queue names are compared as written: `Orders` and `orders` are two queues. A queue still written with a `{parameter}` is left alone, as it is listed as unresolved;
- an `http.call` whose `via` is a configured service that has no entry point with that method and path, with the nearest route suggested;
- two different names that would get the same element id in an output, naming both places.

Warnings:

- a system written in more than one way (`Immowelt`, `immowelt`, `IMMOWELT`): the names are one system whatever their case or spacing, shown as the first spelling in service, path and line order, and the other spellings are listed with their places;
- the calls that could not be resolved, one for each callee and reason, as errors instead when the configuration says `unresolved: error`.

## Flows

`extract` walks, for each entry point, the calls from its handler and writes the result as a flow of the service file:

- **The walk.** Every call that resolves to a function of the project is entered, in source order, through imports, base classes (an abstract method reaches its implementations) and protocols. A function already on the path is not entered again, and the walk stops 12 calls deep, saying so as unresolved. A function that leads to no operation is listed once.
- **Operations.** A `does` inside a function adds an operation where it is; a `does` on a function adds one at every call to it, before what its body calls. `{name}` in its target is the parameter `name`: it gets the literal, constant or f-string the caller passed (through as many callers as it takes), and a value that is computed or comes from configuration stays as `{name}` and is listed as unresolved with the reason. A call on a line a `does` or `ignore` covers is not entered, and a function with an `ignore` is not entered. An `http.call` keeps the `{name}`s of its route as written, so they are never filled in.
- **Branches.** An operation in an `if`, `elif` or `else` carries the condition as written, or the title of a `when` comment right above that arm; nested arms are joined with "and".
- **Unresolved.** A call that cannot be bound is listed once per callee and reason when it goes through something of the project or through a receiver whose type is not known. A builtin, a name from nowhere and a call into what the file imports from outside the project are not listed; the last is a finding of `check` when its package is watched.
- **Links.** `generate` ties a `broker.publish` of a queue to the entry point `message="queue"`, and an `http.call` to the entry point `METHOD /path` of the service named in `via`. The `c4` format draws the link as `navigateTo` the other view.

`archdescribe explain "POST /orders"` prints the calls entered with their depth and place, each operation with where its comment is and where it leads, and what is unresolved. Calling a class does not enter its constructor.

## License

Apache-2.0, see [LICENSE](../LICENSE).
