# Agent eval

Can a fresh coding agent finish real 3D tasks with kiln, given nothing but the kiln binary and a copy of `SKILL.md`? This eval answers that end to end. It is independent of `TestHelpSearchEval`, which only ranks `kiln help -search` results: the tasks here describe outcomes in a user's words, and the scoring looks at the files the agent made.

## Run it

Build a kiln binary for this machine, then, from the repository root:

```sh
python3 eval/agent/run.py --kiln /path/to/kiln                   # all 34 tasks, 3 at a time, Claude Code
python3 eval/agent/run.py --kiln /path/to/kiln --only '0[1-4]-*'  # some tasks
python3 eval/agent/run.py --kiln /path/to/kiln --agent codex      # Codex instead of Claude Code
python3 eval/agent/run.py --kiln /path/to/kiln --rescore <run-id> # checks, judge and summary again, no agent
python3 eval/agent/run.py --kiln /path/to/kiln --rescore <run-id> --keep-judge  # summary only
```

Python 3 standard library only. `--model`, `--judge-model` (default `sonnet`), `--jobs`, `--timeout` (seconds per task, default 900), `--max-turns` (80), `--max-task-usd` (3) and `--max-run-usd` (60, stops starting tasks once the run's projected agent cost is over it) tune a run; `--no-judge` skips the judge.

Each run writes to `~/worktrees/kiln-agent-eval-runs/<run-id>/` (`--runs-dir` moves it):

- `<task>/`: the agent's working directory, which starts with `SKILL.md` and the task's `inputs/` only.
- `_records/<task>/`: `agent.jsonl` (the agent's event stream), `kiln.jsonl` (every kiln call), `views/` (the judge's renders), `judge/` and `result.json`.
- `_fixtures/`: the task inputs, built fresh by kiln (and `fixtures.py` for the broken OBJ files) or copied from the repository (a concept sheet and `.blend` test files) at the start of the run.
- `results.json` and `summary.md`.

## What a task is

`tasks.json` holds the fixtures and 34 tasks across props, hard-surface parts held to exact dimensions, characters modelled from concept art or rigged, animated and exported, terrain and level block-outs, PBR textures, repairing broken input, decimation and LODs, sprite sheets and turntables, scene assembly, converting `.blend` files, diagnosing a model, comparing two versions, and original designs that no generator makes. Each task has a prompt, the files it must produce, machine checks and a rubric. The agent sees the prompt followed by "Use the kiln CLI described in SKILL.md."

Machine checks (`type`): `exists`, `kiln_check` (`kiln check` exits 0, with optional `args` such as `-budget mobile`), `stat` (a fact about a model within `min`/`max`, `ranges` or `equals`), `ratio` (a fact relative to an input), `image` (PNG, JPEG or GIF size, count and GIF frames) and `mentions` (a text output names given words or a fact about an input). Facts come from `kiln inspect -features -json` (`triangles`, `vertices`, `materials`, `bones`, `height`, `size_x`, `size_z`, `max_extent`, `min_y`, `watertight`, `shells`) and from the glTF JSON (`animations`, `skins`, `images`).

## Task changes

Changes to a task's checks, which make its results differ from runs before them:

- 2026-12-23, `23-mobile-budget`: the mobile LOD is held to kiln's own mobile budget, the limits `kiln check -budget mobile` holds it to, instead of a fixed 5,000 triangles.
- 2026-12-23, `25-goblin-from-concept`: the model needs at least 2 materials instead of 3, since a character can carry its colours in fewer; whether the colours match the concept is left to the judge.

## What is measured

- The agent runs as `claude -p` with `--dangerously-skip-permissions`, no user settings, MCP servers or skills, a turn cap, a per-task dollar cap and a timeout; `kiln` on its `PATH` is a wrapper (`kiln_wrapper.py`) that logs every call's arguments, exit code, time and output tails before passing them through, so the kiln usage figures are the same for every agent.
- Per task: machine checks, a judge score, kiln calls, failed calls (exit code not 0, except `kiln check` reporting a diagnostic such as an exceeded budget on a sound file, counted as a finding instead), usage errors (exit 2), retries of a failed command, `kiln help`/`-h`/`spec` calls, `help -search` and `gen -search` queries, undefined flags tried, moved/merged/prefer hints shown, shell commands that ran the agent's own scripts (a sign kiln lacked something) or touched `/tmp` (shared between parallel tasks, so a source of cross-talk), turns, tokens, cost and wall time.
- The judge is `claude -p --model sonnet` with only the Read tool. It sees the task, rubric, machine check results, file listing, text outputs, ground truth about the inputs and a six-view sheet the harness renders on the CPU of each output model, and returns `{score 0-5, reasons}`. A task with no output file scores 0 without a judge call.
- A task passes when every machine check passes and the judge scores 3 or more. `summary.md` reports the pass rate, machine pass rate, mean judge score, median kiln errors per task, the commands that fail most with an example, undefined flags, tasks that hit a moved/merged hint and help-search use.

The judge can be wrong, especially on small renders: spot-check its verdicts against the images in `_records/<task>/views/` before trusting a change in the mean score.
