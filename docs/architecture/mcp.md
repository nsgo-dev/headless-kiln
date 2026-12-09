# MCP server

`kiln mcp` serves kiln to agents as Model Context Protocol tools over stdin and stdout, using the official Go SDK (`github.com/modelcontextprotocol/go-sdk`). It adds no modeling or rendering logic of its own: each tool is a kiln command line, and its result is the JSON document that command writes with `-json`.

## Tool surface

- Every token of a tool list costs the calling agent context on every turn, so the server exposes nine tools with one hand-written schema each instead of one tool per command: `check` (`kiln check` on a scene, a `*.cad.yaml`, `*.sculpt.yaml` or `*.assembly.yaml` model or an imported model, so `-print`, `-min-wall` and `-min-clearance` reach models too), `inspect`, `build` (the `cad`, `sculpt` and `assemble` commands, chosen by the file's suffix), `render`, `views`, `compare`, `fit`, `export` and `assets` (`kiln assets` search, get, thumb and sources, which take no file, so its schema has only `dir` and `args`). `views`, `compare`, `fit` and `export` run on files already written by then, so their schemas leave out `text` and the output, which `-o` in `args` sets. `TestMCPListTools` holds the list under a token budget.
- Each format's `kiln spec` and `kiln schema` are resources (`kiln://spec/<format>`, `kiln://schema/<format>`) named in the server's instructions rather than tools, so they cost an agent nothing until it reads one.
- The schemas name only the inputs that change what a tool does: `path`, `text`, `dir`, the outputs and `image`. Every other flag of the underlying command passes through `args`, so new flags need no schema change and cost no tokens until used.
- `assets` never prompts and cannot set, list or remove API keys: each call's process runs with `KILN_MCP=1`, under which `kiln assets` refuses its key commands and reports a missing key as a `needsKey` entry naming the command a person runs.
- Results are the commands' `-json` documents with the indentation removed, so diagnostics keep their file, line, column, field and fix. A nonzero exit sets `isError`; `stderr` is added only when there is no document or the document points at it, since otherwise it restates the document's error. `render`, `views` and `compare` with `image` also return their PNG, and `build` returns its `preview`.

## Isolation

- Each call runs the kiln executable as a process of its own, with `dir` as its working directory. No call can change another's working directory, flags, caches in memory or crash state, a cancelled call kills its process, and memory a large sculpt or render took goes back to the system when the call ends. A process start is small next to the work of any of these commands.
- Inline `text` is written next to where `path` points, so relative asset paths inside it resolve as they would from that file, and removed after the call. It takes `path`'s own name when no file has it, so default output names follow `path`, and otherwise a hidden temporary name that the server rewrites to `path` in the result. Without `dir` it goes into a new temporary directory, which stays only when outputs were written there.
- Tests run the server over the SDK's in-memory transport, with the test binary standing in for the kiln executable.
