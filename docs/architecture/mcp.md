# MCP server

`kiln mcp` serves kiln to agents as Model Context Protocol tools over stdin and stdout, using the official Go SDK (`github.com/modelcontextprotocol/go-sdk`). It adds no modeling or rendering logic of its own: each tool is a kiln command line, and its result is the JSON document that command writes with `-json`.

## Tool surface

- The server is for clients without a shell, such as Claude Desktop, ChatGPT and sandboxed IDE assistants; agents with a shell use the CLI, `kiln spec` and `-json` directly.
- Its tool list costs every session context, so it serves only the loop of authoring a file, looking at it and comparing it with references: `check`, `inspect`, `build`, `render`, `views` and `compare`.
  - `check` takes scenes, Kiln's model formats and imported models, so `-print`, `-min-wall` and `-min-clearance` reach models too.
  - `build` runs `cad`, `sculpt` or `assemble`, chosen by the file's suffix.
  - `TestMCPListTools` holds the list under a token budget that new tools fit rather than raise.
- Left out on purpose:
  - `fit`, because `compare` closes the reference loop alone: its regions name the part that is over or under and by how much.
  - `export`, because `build` already writes a model's mesh and `render` a scene's image.
  - `assets`, because it needs API keys only a person sets, and runs once per project rather than every turn.
- `views` and `compare` run on files already written, so their schemas leave out `text` and the output, which `-o` in `args` sets.
- Each format's `kiln spec` and `kiln schema` are resources named in the server's instructions rather than tools, so they cost nothing until read.
- The agent skill is the prompt `kiln-workflow` and, file by file from the embedded skill directory (`SKILL.md`, a recipe for each kind of task and the recipes' example files), resources under `kiln://skill/`, so agents that reach Kiln only through MCP get its workflow as well as its formats; the instructions name it first, and `TestMCPSkill` holds both to `kiln skill`.
- The schemas name only the inputs that change what a tool does: `path`, `text`, `dir`, the outputs and `image`. Every other flag passes through `args`, so new flags need no schema change.
- Results are the commands' `-json` documents without indentation, so diagnostics keep their file, line, column, field and fix.
  - A nonzero exit sets `isError`; `stderr` is added only when there is no document or the document points at it.
  - `render`, `views` and `compare` with `image` also return their PNG, and `build` its `preview`.

## Isolation

- Each call runs the kiln executable as its own process, started under the name `kiln` so that a program embedding the CLI through `pkg/kilncli` runs it as kiln, with `dir` as its working directory.
  - No call can change another's working directory, flags, in-memory caches or crash state, and a cancelled call kills its process.
  - Memory a large sculpt or render took returns to the system when the call ends; a process start is small next to the work itself.
- Inline `text` is written next to where `path` points, so relative asset paths inside it resolve as they would from that file, and removed after the call.
  - It takes `path`'s own name when no file has it, so default output names follow `path`; otherwise it takes a hidden temporary name that the result reports as `path`.
  - Without `dir` it goes into a new temporary directory, which stays only when outputs were written there; the result then names those files by absolute path, since the caller has no other way to find them.
- Tests run the server over the SDK's in-memory transport, with the test binary standing in for the kiln executable.
