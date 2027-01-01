# Agent eval

Can a fresh coding agent finish real 3D tasks with kiln, given nothing but the kiln binary and a copy of `SKILL.md`? This eval answers that end to end. It is independent of `TestHelpSearchEval`, which only ranks `kiln help -search` results: the tasks here describe outcomes in a user's words, and the scoring looks at the files the agent made.

## Run it

Build a kiln binary for this machine, then, from the repository root:

```sh
python3 eval/agent/run.py --kiln /path/to/kiln                   # all 46 tasks, 3 at a time, Claude Code
python3 eval/agent/run.py --kiln /path/to/kiln --only '0[1-4]-*'  # some tasks
python3 eval/agent/run.py --kiln /path/to/kiln --agent codex      # Codex instead of Claude Code
python3 eval/agent/run.py --kiln /path/to/kiln --rescore <run-id> # checks, judge and summary again, no agent
python3 eval/agent/run.py --kiln /path/to/kiln --rescore <run-id> --keep-judge  # summary only
```

To run the same tasks with Blender, see [Against Blender](#against-blender).

Python 3 standard library only. `--model`, `--judge-model` (default `sonnet`), `--jobs`, `--timeout` (seconds per task, default 900), `--max-turns` (80), `--max-task-usd` (3) and `--max-run-usd` (60, stops starting tasks once the run's projected agent cost is over it) tune a run; `--no-judge` skips the judge.

Each run writes to `~/worktrees/kiln-agent-eval-runs/<run-id>/` (`--runs-dir` moves it):

- `<task>/`: the agent's working directory, which starts with `SKILL.md` and the task's `inputs/` only.
- `_records/<task>/`: `agent.jsonl` (the agent's event stream), `kiln.jsonl` (every kiln call), `views/` (the judge's renders), `judge/` and `result.json`.
- `_fixtures/`: the task inputs, built fresh by kiln (and `fixtures.py` for the broken OBJ files) or copied from the repository (a concept sheet and `.blend` test files) at the start of the run.
- `results.json` and `summary.md`.

## What a task is

`tasks.json` holds the fixtures and 46 tasks across props, hard-surface parts held to exact dimensions, characters modelled from concept art or rigged, animated and exported, terrain and level block-outs, PBR textures, repairing broken input, decimation and LODs, sprite sheets and turntables, scene assembly, converting `.blend` files, diagnosing a model, comparing two versions, and original designs that no generator makes. Each task has a prompt, the files it must produce, machine checks and a rubric. The agent sees the prompt followed by "Use the kiln CLI described in SKILL.md."

Machine checks (`type`): `exists`, `kiln_check` (`kiln check` exits 0, with optional `args` such as `-budget mobile`), `stat` (a fact about a model within `min`/`max`, `ranges` or `equals`), `ratio` (a fact relative to an input), `image` (PNG, JPEG or GIF size, count and GIF frames) and `mentions` (a text output names given words or a fact about an input). Facts come from `kiln inspect -features -json` (`triangles`, `vertices`, `materials`, `bones`, `height`, `size_x`, `size_z`, `max_extent`, `min_y`, `watertight`, `shells`) and from the glTF JSON (`animations`, `skins`, `images`).

Tasks with `held_out` test what the skill does not teach. An example or hint about their subject would turn them into a memory test, as the living room, the lantern spirit, the six-legged beast and the herbalist have become, so `held_out` lists words that no file of the skill may hold, and `TestEvalHeldOut` enforces it. Improve kiln and the skill for the kind of thing that went wrong, never for the task; when one of these subjects has to be taught, replace the task first. A task whose faults were studied to improve kiln says afterwards only that they are fixed: from 2027-01-02 that holds for 35 to 40, and 41 to 46 measure new subjects.

## Task changes

Changes to a task's checks, which make its results differ from runs before them:

- 2026-12-23, `23-mobile-budget`: the mobile LOD is held to kiln's own mobile budget, the limits `kiln check -budget mobile` holds it to, instead of a fixed 5,000 triangles.
- 2026-12-23, `25-goblin-from-concept`: the model needs at least 2 materials instead of 3, since a character can carry its colours in fewer; whether the colours match the concept is left to the judge.

## What is measured

- The agent runs as `claude -p` with `--dangerously-skip-permissions`, no user settings, MCP servers or skills, a turn cap, a per-task dollar cap and a timeout; `kiln` on its `PATH` is a wrapper (`kiln_wrapper.py`) that logs every call's arguments, exit code, time and output tails before passing them through, so the kiln usage figures are the same for every agent.
- Per task: machine checks, a judge score, kiln calls, failed calls (exit code not 0, except `kiln check` reporting a diagnostic such as an exceeded budget on a sound file, counted as a finding instead), usage errors (exit 2), retries of a failed command, `kiln help`/`-h`/`spec` calls, `help -search` and `gen -search` queries, undefined flags tried, moved/merged/prefer hints shown, shell commands that ran the agent's own scripts (a sign kiln lacked something) or touched `/tmp` (shared between parallel tasks, so a source of cross-talk), turns, tokens, cost and wall time.
- The judge is `claude -p --model sonnet` with only the Read tool. It sees the task, rubric, machine check results, file listing, text outputs, ground truth about the inputs and a six-view sheet the harness renders on the CPU of each output model, and returns `{score 0-5, reasons}`. A task with no output file scores 0 without a judge call.
- A task passes when every machine check passes and the judge scores 3 or more. `summary.md` reports the pass rate, machine pass rate, mean judge score, median kiln errors per task, the commands that fail most with an example, undefined flags, tasks that hit a moved/merged hint and help-search use.

## Against Blender

```sh
python3 eval/agent/run.py --kiln /path/to/kiln --compare --only '03-*'          # kiln and Blender side by side
python3 eval/agent/run.py --kiln /path/to/kiln --compare --run-id <run-id>      # go on with a run: finished tasks are not run again
python3 eval/agent/run.py --kiln /path/to/kiln --compare --rescore <run-id>     # checks, judge and summary again
python3 eval/agent/run.py --kiln /path/to/kiln --tool blender                   # the Blender arm alone
```

It needs Blender 5.x (`--blender`, by default the one in `/Applications`), and `ffmpeg` to show the judge a GIF's frames. `--jobs` counts tasks, and each runs two agents, so it defaults to 1. `--max-run-usd` counts the judge too here, and no pair starts that could go over it. No task starts with less than `--min-free-gb` (6) of free disk space.

- **Two arms.** Each task goes to two fresh agents at the same time, with the same model, limits and prompt but for the tool named in its last line. One gets kiln and kiln's skill; the other gets `blender` and `blender-skill/`: a `SKILL.md` and `bk.py`, a library of tested bpy helpers. `blender` is the same logging wrapper and adds `-b --factory-startup --disable-autoexec` when they are absent. Both arms run without memory, subagents and messages to other sessions.
- **A fence round each arm.** An agent works in `/tmp/job-<random>/`, so its path does not say that it is in a comparison, and its folder is moved into the run when it ends. On macOS `sandbox-exec` keeps it from opening the other tool, kiln's sources, examples and rubrics, other tools' skills, earlier transcripts, this run and the other arm's folder. API keys other than the agent's own are taken out of its environment, since kiln can have a paid service draw or model with a key it finds, and `tripo`, `yldm` and the like are not found. A call that reaches for any of these is reported.
- **Cut off by the service.** When an API error ends an agent, or the two arms were answered by different models, both arms start again, up to three times; after that the task is left out, and running the same `--run-id` again retries it.
- **Neutral checks.** `neutral.py` reads the files without either tool. `kiln_check` becomes `engine`: the file loads, is not empty, holds valid indices and skin weights, and an animation in it moves the mesh. A required animation has to move the mesh, a `.step` has to hold a sound solid, whose flat and curved surfaces are counted for the judge, and a mobile budget is written out in the prompt and checked as numbers (`budget`). A task's `compare` block in `tasks.json` replaces wording that names kiln. It also replaces the whole of `25-goblin-from-concept` with `25-herbalist-from-concept`, since kiln's public repository holds a finished model of that goblin beside the example its skill points to. FBX and compressed files are first rewritten by Blender, whichever arm made them.
- **Blind, paired judging.** `judge_render.py` renders both results in Blender (Cycles) with the same light and views: a 1024x768 picture, six 512x448 views and four moments of up to three clips from two sides, those that the task names first. A model is shown in the pose its file holds, and the backs of single-sided faces are left out, as an engine leaves them out, with their share told to the judge. The judge works in a neutrally named folder and sees the results as "first" and "second", with tool names removed from texts and image metadata, scores each 0 to 5 and names the better one and by how much. It is asked twice with the order swapped; a preference counts when the two answers do not contradict each other. `summary.md` says how often they did.
- **Recorded per arm:** pass, score, preference, wall time, time inside the tool and in the model, turns, output tokens, cost, tool calls, failed calls (for Blender a Python traceback too, since Blender exits 0 after one) and time-outs. Results are in `_records/<task>.json`, `results.json` and `summary.md`; the judge's prompts and pictures are in `_judge/<task>/`.

Work and records are split by arm: `<arm>/<task>/` and `_records/<arm>/<task>/`. `basisu` on `PATH` is needed to show the judge a model with KTX2 textures.

## Trusting the judge

The judge can be wrong, especially on small renders: spot-check its verdicts against the images in `_records/<task>/views/` before trusting a change in the mean score.
