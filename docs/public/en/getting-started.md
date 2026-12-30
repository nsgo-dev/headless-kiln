---
title: Get started
description: Install kiln and its agent skill, render the pelican example, preview it in a window and connect an agent over MCP.
group: Get started
order: 10
---

Kiln requires the Go version in [`apps/kiln/go.mod`](../../../apps/kiln/go.mod). From a clone of the repository:

```sh
cd apps/kiln
go install ./cmd/kiln
```

## Install the agent skill

Claude Code, Codex and similar agents only load skills from their own skills directories, so a `kiln` on the PATH alone does not teach them the Kiln workflow. Install the skill for both:

```sh
kiln skill -install claude,codex
```

- It writes the skill as a directory named `kiln` in `~/.claude/skills` and `~/.codex/skills`, or under `$CLAUDE_CONFIG_DIR` and `$CODEX_HOME` when they are set, and prints the files it wrote.
- `agents` installs it in `~/.agents/skills`, and a path installs it in that skills directory.
- Re-run it after upgrading Kiln: it replaces the earlier copy as a whole, so the skill always matches the commands of the binary on the PATH. It refuses to replace a `kiln` directory that is not a Kiln skill.
- `kiln skill` prints the same `SKILL.md` without installing it. It names a recipe for each kind of task: `kiln skill character` prints that recipe, and `kiln skill character/hero.sculpt.yaml > hero.sculpt.yaml` copies one of its finished example files to start from.

## Install the preview window

`kiln preview` shows models and scenes in `kiln-preview`, a desktop viewer built with NSGo that needs a display. Install it next to `kiln`, from the same clone:

```sh
cd apps/preview
go install ./cmd/kiln-preview
```

## Render the pelican

From `apps/kiln`, check the example, read its tracked joints, then render a still and a GIF:

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

- `check` and `inspect` finish well under a second; `check` exits 1 on errors.
- Render time scales with both triangles and pixels, so set a `triangles` budget on high-poly sculpts before rendering often.
- With `-device cpu`, output is bit-exact within one `GOARCH`, recorded alongside frame hashes in `manifest.json`.
- Run `kiln help` for the core commands of each purpose and `kiln help -search "<task>"` for the commands that fit a task, in English or Chinese; run `kiln help <command>` for examples and the usual flags, `kiln help <command> shadows` for those of a topic, and `kiln help <command> -full` or the [Command reference](cli-reference.md) for every flag. [The pelican example](../../../apps/kiln/examples/pelican/README.md) walks through the scene.

## Look at it in a window

For a person to look at what an agent just wrote, `kiln preview` opens it in the `kiln-preview` window, or switches the window that is already open to it and brings it to the front. The window reloads the asset whenever its files change; `-new-window` opens another window instead.

```sh
kiln preview examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml
```

## Connect an agent over MCP

For an agent without a shell, add `kiln mcp` to the client's MCP configuration:

```json
{
  "mcpServers": {
    "kiln": { "command": "kiln", "args": ["mcp"] }
  }
}
```

- It serves `check`, `inspect`, `build`, `render`, `views` and `compare`, the author, look and compare loop; every other command is CLI-only.
- Each tool takes a file `path` or inline YAML `text`, with `dir` as the working directory relative paths resolve against, and any other flags of the command in `args`. `views` and `compare` take a `path` but no `text`.
- Each tool returns the command's `-json` document; `render`, `views` and `compare` can also return the PNG, and `build` its preview.
- The agent skill `kiln skill` prints is the prompt `kiln-workflow` and the resource `kiln://skill/SKILL.md`, which the server's instructions tell agents to read before authoring a model; its recipes and their example files are the resources under `kiln://skill/recipes/`.
- Each format's `kiln spec` and `kiln schema` are resources at `kiln://spec/<format>` and `kiln://schema/<format>`.

## Next

Read [Authoring scenes](authoring.md) to write your own scenes, sculpts and animations, or [the introduction](index.md#the-go-library) to use Kiln from Go.
