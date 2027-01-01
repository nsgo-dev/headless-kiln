"""The same tasks given to an agent with kiln and to one with Blender, or to the Blender one alone.

A comparison runs a task's two arms at the same time, so the machine's load hits both alike, reads the results with neutral.py instead of either tool, renders both in one Blender setup (judge_render.py) and has a judge score them side by side under neutral names, twice with the order swapped. See README.md.
"""

import concurrent.futures
import glob
import hashlib
import json
import os
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

import neutral
import run as single

ARMS = ("kiln", "blender")
HERE = os.path.dirname(os.path.abspath(__file__))
# Subagents would break the limit of two agents at a time and the per-arm accounting; memory would carry one run's lessons to the next; messages would reach other sessions on this machine.
AGENT_FLAGS = ("--disallowedTools", "Task,Workflow,EnterWorktree,CronCreate,ScheduleWakeup,SendMessage,ListAgents")
AGENT_ENV = {"CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1"}
TOOL_NAMES = re.compile(r"kiln|blender|\bbpy|bmesh|eevee|nsgo|(?<![a-z0-9])bk(?![a-z0-9])|(?-i:\bCycles\b|WORKBENCH)", re.I)
# Commands that wrap kiln or have an AI service make the model: neither arm gets them. Each is shadowed by a stand-in that says it does not exist.
OTHER_WAYS = ("tripo", "yldm", "forma", "thcli", "everyapi", "meshy")
SHORTCUT = r"|(?:^|[;&|(\n/]\s*)(?:%s)\s|\bkiln (?:tripo|gen turnaround|gen model)\b" % "|".join(OTHER_WAYS)
# Folders of this machine with kiln's sources and examples, other tools' skills, transcripts of earlier work or the rubrics; no agent of a comparison can open them.
HIDDEN = [os.path.expanduser(d) for d in ("~/go", "~/worktrees", "~/Workspace", "~/.claude/skills", "~/.claude/projects", "~/.agents", "~/.codex", "~/.gemini")] + [single.REPO]
SECRET = re.compile(r"KEY|TOKEN|SECRET|PASSW|CREDENTIAL", re.I)
# What an agent's tool input looks like when it reaches for the other arm's tool.
REACHES = {
    "kiln": re.compile(r"Blender\.app|(?:^|[;&|(\n]\s*|which (?:-a )?|command -v )blender\b(?!\S*\.(?:py|md))|\bimport bpy\b" + SHORTCUT),
    "blender": re.compile(r"go/bin/kiln|(?:^|[;&|(\n]\s*|which (?:-a )?|command -v )kiln\b(?!\S*[/.])|skills/kiln|nsgo\.dev/kiln|headless-kiln" + SHORTCUT),
}
BUNDLE = re.compile(r"Blender\.app/Contents/Resources")
MARGINS = ("", "slight", "clear", "large")
JUDGE_RULES = (
    "Score each 0-5 on its own against the task and rubric: 5 fully meets them and looks usable in a game; 4 meets them with small flaws; 3 meets the main ask with clear flaws; 2 partly done or clearly off; 1 attempted but mostly wrong; 0 nothing usable. "
    "Then say which of the two a game studio would rather receive for this task, looking at correctness first and then at form, detail, materials and, where the task asks for one, motion. Answer tie only when you cannot name a difference that matters, and say how far apart the two are: slight when most people would hesitate, clear when they would not, large when one is in another class or the other fails the task."
)


# ---- a task without either tool's opinion in it ----


def neutral_task(task):
    """The task as a comparison gives and scores it: kiln's own verdicts become facts that any engine cares about, and wording that names kiln is replaced by the task's "compare" block."""
    t = {k: v for k, v in task.items() if k != "compare"}
    over = task.get("compare", {})
    t.update({k: v for k, v in over.items() if k != "add_checks"})
    checks = []
    for c in list(t["checks"]) + over.get("add_checks", []):
        if c["type"] == "kiln_check":
            checks.append({"type": "engine", "path": c["path"]})
            continue
        checks.append(c)
        if c["type"] == "stat" and c.get("field") == "animations":
            checks.append(dict(c, field="moving_animations"))
        if c["type"] == "exists" and c["path"].endswith(".step"):
            checks.append({"type": "step", "path": c["path"]})
    t["checks"] = checks
    left = re.search(r"kiln", json.dumps([t["prompt"], t["rubric"], checks]), re.I)
    if left:
        raise SystemExit("task %s still names kiln in a comparison: give it a compare block in tasks.json" % t["id"])
    return t


class Facts:
    """neutral.py's facts of the files in one agent's folder; compressed and FBX files are first rewritten as plain .glb by Blender, whichever arm made them."""

    def __init__(self, blender, work, scratch):
        self.blender, self.work, self.scratch, self.cache = blender, work, scratch, {}

    def __call__(self, rel):
        if rel not in self.cache:
            self.cache[rel] = self._read(rel)
        return self.cache[rel]

    def _read(self, rel):
        path = os.path.join(self.work, rel)
        if not path.lower().endswith((".fbx", ".obj")):
            try:
                return neutral.facts(path)
            except neutral.NeedsDecoding:
                pass
        os.makedirs(self.scratch, exist_ok=True)
        out = os.path.join(self.scratch, re.sub(r"\W", "_", rel) + ".glb")
        blender_script(self.blender, "convert", path, out)
        if not os.path.exists(out):
            return {"error": "does not import into a third program"}
        f = neutral.facts(out)
        for c in f.get("clips") or []:
            # The importer calls the clip "walk" of a rig "rig|walk" or "rig|walk|BaseLayer", depending on the exporter.
            c["name"] = [w for w in c["name"].split("|") if w != "BaseLayer"][-1]
        f["file_bytes"] = os.path.getsize(path)
        os.remove(out)
        return f


class RenderFault(Exception):
    """Our own rendering broke on a file that does import: no fault of the arm that made it, so nothing may be judged."""


def blender_script(blender, mode, path, out, *more, timeout=900):
    """Run judge_render.py and return what it printed, its errors last."""
    cmd = [blender, "-b", "--factory-startup", "--disable-autoexec", "--python-exit-code", "1", "-P", os.path.join(HERE, "judge_render.py"), "--", mode, path, out, *more]
    try:
        return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=timeout, errors="replace").stdout
    except subprocess.TimeoutExpired:
        return ""


def check_task(kiln, task, work, facts):
    out, cache = [], {}
    for c in task["checks"]:
        label = "%s %s %s" % (c["type"], c.get("path", ""), c.get("field", ""))
        try:
            if c["type"] in ("engine", "budget", "step"):
                found = single.matches(work, c["path"])
                ok, detail = own_check(c, found[0], os.path.relpath(found[0], work), facts) if found else (False, "missing %s" % c["path"])
            else:
                ok, detail = single.run_check(kiln, work, c, cache, facts)
        except Exception as e:  # a malformed output file must not stop the run
            ok, detail = False, "check crashed: %s" % e
        out.append({"check": label.strip(), "pass": ok, "detail": detail})
    return out


def own_check(c, path, rel, facts):
    if c["type"] == "step":
        why = neutral.step_problem(path)
        return why is None, why or "a solid of " + neutral.step_surfaces(path)
    f = facts(rel)
    why = neutral.engine_problem(f)
    if c["type"] == "engine" or f.get("error"):
        return why is None, why or "loads, %d triangles, %d materials, longest side %.3g%s" % (f["triangles"], f["materials"], f["max_extent"], " in a format without units" if rel.lower().endswith(".stl") else " m")
    have = {"triangles": f["triangles"], "materials": f["materials"], "draw_calls": f["draw_calls"], "max_texture": f["max_texture"], "file_mb": round(f["file_bytes"] / 1048576, 2)}
    over = ["%s %s > %s" % (k, v, c[k]) for k, v in have.items() if v > c[k]]
    return not over, "; ".join(over) or ", ".join("%s %s" % kv for kv in have.items())


# ---- what the agent did ----


def spans_length(spans):
    total, end = 0.0, float("-inf")
    for a, b in sorted(spans):
        total += max(0.0, b - max(a, end))
        end = max(end, b)
    return total


def stamp(text):
    base, _, frac = text.rstrip("Z").partition(".")
    return time.mktime(time.strptime(base, "%Y-%m-%dT%H:%M:%S")) + float("0." + (frac or "0"))


def read_stream(path):
    """What run.py's parse_stream leaves out: time inside tool calls, time in the model, every tool input, and output tokens that count an interrupted answer too."""
    inputs, started, spans, api_ms, tokens, models, end = [], {}, [], None, None, set(), None
    for line in open(path, encoding="utf-8", errors="replace") if os.path.exists(path) else ():
        try:
            ev = json.loads(line)
        except ValueError:
            continue
        if ev.get("type") == "assistant":
            models.add(ev["message"].get("model"))
        content = (ev.get("message") or {}).get("content") if isinstance(ev.get("message"), dict) else None
        for c in content if isinstance(content, list) else ():
            if c.get("type") == "tool_use":
                inputs.append("\n".join(str(v) for v in c.get("input", {}).values()))
                if ev.get("timestamp"):
                    started[c["id"]] = stamp(ev["timestamp"])
            elif c.get("type") == "tool_result" and c.get("tool_use_id") in started and ev.get("timestamp"):
                spans.append((started[c["tool_use_id"]], stamp(ev["timestamp"])))
        if ev.get("type") == "result":
            api_ms, end = ev.get("duration_api_ms"), ev
            tokens = sum(m.get("outputTokens", 0) for m in (ev.get("modelUsage") or {}).values()) or None
    # A cap on turns or cost is the agent's own end; an error, or no end at all, is the service's.
    died = "no result" if end is None else str(end.get("result") or end.get("subtype"))[:200] if end.get("is_error") and not str(end.get("subtype")).startswith("error_max") else None
    return {"died": died, "models": sorted(m for m in models if m and m != "<synthetic>"), "inputs": inputs, "output_tokens": tokens, "tool_calls_s": round(spans_length(spans), 1), "api_s": round(api_ms / 1000, 1) if api_ms is not None else None}


def tool_usage(log_path, tool):
    """Calls, failures and time of the arm's own tool. Blender exits 0 after a Python error unless told otherwise, so a traceback counts as a failed call too."""
    calls = []
    if os.path.exists(log_path):
        with open(log_path, encoding="utf-8") as f:
            calls = [json.loads(line) for line in f if line.strip()]
    seconds = round(spans_length([(c["t"], c["t"] + c["secs"]) for c in calls]), 1)
    if tool == "kiln":
        u = single.kiln_usage(log_path)
        return {"calls": u["calls"], "failed": u["errors"], "seconds": seconds, "failures": [{"call": "kiln " + " ".join(f["argv"])[:160], "rc": f["rc"], "error": f["error"]} for f in u["failures"]]}
    failures = []
    for c in calls:
        text = c["stderr_tail"] + "\n" + c["stdout_tail"]
        if c["rc"] or "Traceback (most recent call last)" in text:
            lines = [ln.strip() for ln in text.splitlines() if re.match(r"\s*(\w*(Error|Exception|Exit)\b|Error:)", ln)]
            failures.append({"call": "blender " + " ".join(c["argv"])[:160], "rc": c["rc"], "error": (lines or [first_line(text)])[0][:240]})
    return {"calls": len(calls), "failed": len(failures), "seconds": seconds, "failures": failures}


def first_line(text):
    return next((ln.strip() for ln in text.splitlines() if ln.strip()), "")


def reached(inputs, tool):
    """Tool inputs that reach for the other arm's tool or for something that makes the model in the agent's place."""
    return [m.group(0).strip() + " in: " + text[max(0, m.start() - 40) : m.end() + 80].replace("\n", " ") for text in inputs for m in [REACHES[tool].search(text)] if m]


def arm_path(bindir):
    """PATH with the arm's wrapper first and without any folder that holds a kiln or a blender."""
    keep = [d for d in os.environ["PATH"].split(os.pathsep) if d and not any(os.path.exists(os.path.join(d, n)) for n in ARMS)]
    return os.pathsep.join([bindir] + list(dict.fromkeys(keep)))


def fence(ctx, tool, job):
    """A command prefix under which the agent cannot open what would decide the contest from outside: the other tool, the hidden folders, this run's records and other jobs. Only macOS has it; elsewhere the reached-for report is all there is."""
    if not shutil.which("sandbox-exec"):
        return []
    other = r"/kiln[^/]*$" if tool == "blender" else r"/[Bb]lender[^/]*$"
    real = os.path.realpath(ctx.real[tool])
    own = ("codex",) if ctx.args.agent == "codex" else ()
    hidden = [os.path.realpath(d) for d in HIDDEN + [ctx.args.runs_dir] + glob.glob("/tmp/*kiln*") + glob.glob("/tmp/*blender*") if not d.endswith(own)]
    if tool == "kiln":
        hidden.append(re.sub(r"(\.app)/.*", r"\1", os.path.realpath(ctx.real["blender"])))
    rules = ["(version 1)", "(allow default)"]
    rules += ["(deny file-read-data file-write* process-exec* (subpath %s))" % json.dumps(d) for d in hidden]
    rules += ['(deny file-read-data file-write* process-exec* (regex #"%s/job-"))' % re.escape(os.path.dirname(job)), '(deny process-exec* (regex #"%s"))' % other]
    rules += ["(allow file-read-data file-write* process-exec* (subpath %s))" % json.dumps(job), "(allow file-read-data process-exec* (literal %s))" % json.dumps(real)]
    # Not from a file, which the agent would find beside its folder.
    return ["sandbox-exec", "-p", "\n".join(rules)]


def run_arm(ctx, tool, task):
    """Run one arm's agent, in a folder of its own whose path says nothing about a comparison, and move what it left into the run. Returns why the service, not the agent, ended it, or None."""
    tid = task["id"]
    work, rec = os.path.join(ctx.run_dir, tool, tid), os.path.join(ctx.run_dir, "_records", tool, tid)
    for d in (work, rec):
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(os.path.dirname(d), exist_ok=True)
    job = os.path.realpath(tempfile.mkdtemp(prefix="job-", dir="/tmp"))
    try:
        # An empty folder as the shell's start-up files: those of this machine's user would bring back the keys and paths left out here.
        home, bindir = os.path.join(job, "shell"), single.prepare_bin(os.path.join(job, "bin"), tool)
        os.makedirs(home)
        for name in OTHER_WAYS:
            with open(os.path.join(bindir, name), "w") as f:
                f.write("#!/bin/sh\necho '%s: command not found' >&2\nexit 127\n" % name)
            os.chmod(f.name, 0o755)
        env = {**AGENT_ENV, "ZDOTDIR": home}
        # kiln can have a paid service draw or model with a key it finds, which no cost here would show.
        drop = [k for k in os.environ if SECRET.search(k) and not k.startswith(("ANTHROPIC_", "CLAUDE_", "AWS_", "MAX_THINKING") + (("OPENAI_",) if ctx.args.agent == "codex" else ()))]
        single.log("%s: %s agent started" % (tid, tool))
        load = os.getloadavg()[0]
        meta = single.run_agent(ctx.args, tool, ctx.real[tool], task, os.path.join(job, "work"), os.path.join(job, "log"), os.path.join(job, "tmp"), arm_path(bindir), ctx.fixdir, env, AGENT_FLAGS if ctx.args.agent == "claude" else (), fence(ctx, tool, job), drop)
        meta.update({"load_start": round(load, 1), "load_end": round(os.getloadavg()[0], 1), "timeout_s": ctx.args.timeout, "max_usd": ctx.args.max_task_usd, "max_turns": ctx.args.max_turns})
        died = None if meta["timed_out"] or ctx.args.agent != "claude" else read_stream(os.path.join(job, "log", "agent.jsonl"))["died"]
        with open(os.path.join(job, "log", "meta.json"), "w") as f:
            json.dump(meta, f, indent=1)
        shutil.move(os.path.join(job, "work"), work)
        shutil.move(os.path.join(job, "log"), rec)
        return died
    finally:
        shutil.rmtree(job, ignore_errors=True)


def run_arms(ctx, tools, task, budget, tries=3):
    """Run the arms at the same time. An agent that the service cut off says nothing about its tool, so then all of them start again, to keep the load on both alike."""
    recs = [os.path.join(ctx.run_dir, "_records", t, task["id"]) for t in tools]
    for n in range(tries):
        with concurrent.futures.ThreadPoolExecutor(max_workers=len(tools)) as pool:
            died = dict(zip(tools, pool.map(lambda t: run_arm(ctx, t, task), tools)))
        streams = [read_stream(os.path.join(r, "agent.jsonl")) for r in recs]
        if len({tuple(s["models"]) for s in streams}) > 1:
            died["both"] = "the arms were answered by different models: %s" % [s["models"] for s in streams]
        if not any(died.values()):
            return True
        for r in recs:
            with budget.lock:
                budget.spent += single.parse_stream(os.path.join(r, "agent.jsonl"), ctx.args.agent)["cost_usd"] or 0
            # Without its meta.json an arm counts as not run.
            os.remove(os.path.join(r, "meta.json"))
        single.log("%s: cut off by the service (%s), try %d of %d" % (task["id"], "; ".join("%s: %s" % kv for kv in died.items() if kv[1]), n + 1, tries))
        if n + 1 < tries:
            time.sleep(60 * (n + 1))
    return False


def measure(ctx, tool, task):
    """Checks and usage of a finished arm."""
    tid = task["id"]
    work, rec = os.path.join(ctx.run_dir, tool, tid), os.path.join(ctx.run_dir, "_records", tool, tid)
    with open(os.path.join(rec, "meta.json")) as f:
        meta = json.load(f)
    facts = Facts(ctx.args.blender, work, os.path.join(rec, "decoded"))
    checks = check_task(ctx.kiln, task, work, facts)
    stream_path = os.path.join(rec, "agent.jsonl")
    stream, more, usage = single.parse_stream(stream_path, meta["agent"]), read_stream(stream_path), tool_usage(os.path.join(rec, tool + ".jsonl"), tool)
    wall = min(meta["wall_s"], ctx.args.timeout) if meta["timed_out"] else meta["wall_s"]
    r = {
        "id": tid,
        "tool": tool,
        "category": task["category"],
        "machine_pass": all(c["pass"] for c in checks),
        "checks": checks,
        "has_output": any(single.matches(work, p) for p in task["outputs"]),
        "model": stream["model"],
        "wall_s": wall,
        "tool_s": usage["seconds"],
        "model_s": round(max(0.0, wall - more["tool_calls_s"]), 1),
        "api_s": more["api_s"],
        "turns": stream["turns"],
        "output_tokens": more["output_tokens"] or stream["tokens"].get("output_tokens"),
        "cost_usd": stream["cost_usd"],
        "tool_calls": usage["calls"],
        "failed_calls": usage["failed"],
        "failures": usage["failures"],
        "agent_tool_calls": sum(stream["tool_calls"].values()),
        "agent_tool_errors": stream["tool_errors"],
        "timed_out": meta["timed_out"],
        "stopped_by": None if stream["result_subtype"] in (None, "success") or meta["timed_out"] else stream["result_subtype"],
        "reached_other_tool": reached(more["inputs"], tool),
        "read_app_bundle": sum(1 for t in more["inputs"] if BUNDLE.search(t)),
        "load": [meta.get("load_start"), meta.get("load_end")],
        "final_text": stream["final_text"][-1500:],
    }
    return r, facts


# ---- pictures and the judge ----


def redact(text):
    return TOOL_NAMES.sub("[tool]", text)


def copy_png(src, dst):
    """Copy a PNG without the chunks that can name its maker."""
    with open(src, "rb") as f:
        data = f.read()
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        shutil.copyfile(src, dst)
        return
    out, pos = [data[:8]], 8
    while pos + 12 <= len(data):
        end = pos + 12 + int.from_bytes(data[pos : pos + 4], "big")
        if data[pos + 4 : pos + 8] in (b"IHDR", b"PLTE", b"IDAT", b"IEND", b"tRNS", b"sRGB", b"gAMA", b"cHRM"):
            out.append(data[pos:end])
        pos = end
    with open(dst, "wb") as f:
        f.write(b"".join(out))


def gif_sheet(src, dst):
    """Eight evenly spaced frames of a GIF as one PNG, since a reader of the GIF sees only its first."""
    n = max(1, single.gif_frames(src))
    if not shutil.which("ffmpeg"):
        return False
    pick = "+".join("eq(n\\,%d)" % (n * i // 8) for i in range(8))
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", src, "-vf", "select=%s,scale=min(384\\,iw):-2,tile=4x2" % pick, "-frames:v", "1", "-fps_mode", "passthrough", dst], check=False, timeout=120)
    return os.path.exists(dst)


def shots(ctx, tool, task):
    """Everything the judge sees of one arm: [(file, what it shows)], made once and kept in the arm's records."""
    tid = task["id"]
    work, vdir = os.path.join(ctx.run_dir, tool, tid), os.path.join(ctx.run_dir, "_records", tool, tid, "views")
    listing = os.path.join(vdir, "shots.json")
    if os.path.exists(listing) and not ctx.args.rescore:
        with open(listing) as f:
            return json.load(f)
    os.makedirs(vdir, exist_ok=True)
    out, review = [], task.get("review", {})
    for pattern in review.get("models", []):
        if pattern.startswith("inputs/"):
            continue
        for path in single.matches(work, pattern)[:3]:
            rel = os.path.relpath(path, work)
            log = blender_script(ctx.args.blender, "render", path, os.path.join(vdir, "m%d" % len(out)), task["prompt"])
            line = next((ln for ln in log.splitlines() if ln.startswith("SHEETS ")), None)
            if not line and "LOADED" in log.splitlines():
                raise RenderFault("%s imports, but judge_render.py failed on it: %s" % (path, " | ".join(ln.strip() for ln in log.splitlines() if re.match(r"\s*(File .*judge_render|\w*(Error|Exit)\b)", ln))[-600:]))
            if not line:
                out.append([None, "%s could not be rendered: it did not import" % rel])
                continue
            sheet = json.loads(line[7:])
            out.append([sheet["hero"], "%s, three-quarter view on a floor" % rel])
            out.append([sheet["views"], "%s: front, right, back in the top row; left, top, three-quarter back below%s" % (rel, "; %.0f%% of what these views see is the back of single-sided faces, which engines and these pictures leave out, so a part may look hollow or open there" % sheet["backs"] if sheet["backs"] >= 1 else "")])
            for name, path_ in sheet["clips"]:
                out.append([path_, '%s, clip "%s": four moments a quarter of the clip apart, from the front quarter above and from the side below, camera fixed' % (rel, redact(name))])
    for pattern in review.get("images", []):
        if pattern.startswith("inputs/"):
            continue
        for path in single.matches(work, pattern)[:6]:
            rel, dst = os.path.relpath(path, work), os.path.join(vdir, "i%d.png" % len(out))
            if path.lower().endswith(".gif") and gif_sheet(path, dst):
                out.append([dst, "%s: eight evenly spaced frames of the animation" % redact(rel)])
            else:
                dst = os.path.splitext(dst)[0] + os.path.splitext(path)[1].lower()
                copy_png(path, dst)
                out.append([dst, "%s as delivered" % redact(rel)])
    with open(listing, "w") as f:
        json.dump(out, f, indent=1)
    return out


def describe(ctx, tool, task, result, facts):
    """Checks, model facts and text outputs of one arm, in words that do not say which arm it is."""
    work = os.path.join(ctx.run_dir, tool, task["id"])
    lines = ["Machine checks:"] + ["- %s: %s (%s)" % (c["check"], "pass" if c["pass"] else "FAIL", c["detail"]) for c in result["checks"]]
    for pattern in task.get("review", {}).get("models", []):
        for path in [] if pattern.startswith("inputs/") else single.matches(work, pattern)[:3]:
            rel = os.path.relpath(path, work)
            f = facts(rel)
            keys = ("triangles", "materials", "size_x", "height", "size_z", "bones", "watertight")
            lines.append("Facts of %s: %s" % (rel, f.get("error") or ", ".join("%s %s" % (k, round(f[k], 4) if isinstance(f[k], float) else f[k]) for k in keys if k in f)))
            for c in (f.get("clips") or [])[:6]:
                lines.append('  clip "%s": %.2f s, moves the mesh by up to %.0f%% of its size' % (c["name"], c["seconds"], 100 * c["moves"]))
    for pattern in task.get("review", {}).get("texts", []):
        for path in single.matches(work, pattern)[:2]:
            with open(path, encoding="utf-8", errors="replace") as f:
                lines.append("--- %s ---\n%s" % (os.path.relpath(path, work), f.read()[:5000]))
    return redact("\n".join(lines))


def ask(ctx, jdir, prompt):
    """One judge call; returns its JSON verdict (or None) and its cost."""
    # The judge sees the path of its folder, so it works in one that does not say which tools are compared.
    desk = os.path.realpath(tempfile.mkdtemp(prefix="review-", dir="/tmp"))
    out_path = os.path.join(jdir, "judge.json")
    cmd = [single.CLAUDE, "-p", prompt, "--model", ctx.args.judge_model, "--output-format", "json", "--max-turns", "40", "--tools", "Read"] + single.ISOLATION
    try:
        for name in os.listdir(jdir):
            if name.startswith(("first_", "second_", "input_")):
                shutil.copyfile(os.path.join(jdir, name), os.path.join(desk, name))
        single.run_group(cmd, desk, single.clean_env({"TMPDIR": desk, **AGENT_ENV}), 900, out_path)
    finally:
        shutil.rmtree(desk, ignore_errors=True)
    try:
        with open(out_path) as f:
            doc = json.load(f)
        m = re.search(r"\{.*\}", doc.get("result") or "", re.S)
        return json.loads(m.group(0)) if m else None, doc.get("total_cost_usd")
    except (OSError, ValueError):
        return None, None


def ground_truth(task, facts):
    out = []
    for spec in task.get("review", {}).get("facts", []):
        out.append("%s: %s" % (spec, json.dumps(facts(spec))))
    return out


def reference_shots(ctx, task, work):
    """The task's own inputs that the rubric compares with, shown once to the judge."""
    vdir = os.path.join(ctx.run_dir, "_records", "inputs", task["id"])
    out, review = [], task.get("review", {})
    for pattern in review.get("models", []) + review.get("images", []):
        if not pattern.startswith("inputs/"):
            continue
        for path in single.matches(work, pattern)[:2]:
            os.makedirs(vdir, exist_ok=True)
            rel, stem = os.path.relpath(path, work), os.path.join(vdir, os.path.basename(path))
            if path.lower().endswith((".png", ".jpg", ".jpeg")):
                dst = stem
                shutil.copyfile(path, dst)
            else:
                dst = stem + "_views.png"
                if ctx.args.rescore or not os.path.exists(dst):
                    blender_script(ctx.args.blender, "render", path, stem)
            if os.path.exists(dst):
                out.append([dst, "input %s%s" % (rel, "" if dst == stem else ": front, right, back in the top row; left, top, three-quarter back below")])
    return out


def judge_pair(ctx, task, results, facts):
    """Score both arms side by side under neutral names, twice with the order swapped."""
    tid = task["id"]
    if not any(r["has_output"] for r in results.values()):
        return {"passes": [], "scores": {t: 0 for t in ARMS}, "preferred": "tie", "agree": True, "cost_usd": 0}
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        pics = dict(zip(ARMS, pool.map(lambda t: shots(ctx, t, task), ARMS)))
    words = {t: describe(ctx, t, task, results[t], facts[t]) for t in ARMS}
    refs = reference_shots(ctx, task, os.path.join(ctx.run_dir, "kiln", tid))
    truth = ground_truth(task, facts["kiln"])
    first = ARMS[int(hashlib.sha256(tid.encode()).hexdigest(), 16) % 2]
    orders = [(first, ARMS[1 - ARMS.index(first)]), (ARMS[1 - ARMS.index(first)], first)]

    def one(n, order):
        jdir = os.path.join(ctx.run_dir, "_judge", tid, str(n + 1))
        shutil.rmtree(jdir, ignore_errors=True)
        os.makedirs(jdir)
        blocks = []
        for i, (path, what) in enumerate(refs):
            name = "input_%d%s" % (i + 1, os.path.splitext(path)[1])
            shutil.copyfile(path, os.path.join(jdir, name))
            blocks.append("%s: %s" % (name, what))
        parts = [("REFERENCE IMAGES:\n" + "\n".join(blocks)) if blocks else "", ("GROUND TRUTH ABOUT THE INPUTS:\n" + "\n".join(truth)) if truth else ""]
        for label, tool in zip(("first", "second"), order):
            lines = []
            for i, (path, what) in enumerate(pics[tool]):
                if path is None:
                    lines.append("- " + what)
                    continue
                name = "%s_%d%s" % (label, i + 1, os.path.splitext(path)[1])
                shutil.copyfile(path, os.path.join(jdir, name))
                lines.append("- %s: %s" % (name, what))
            parts.append("CANDIDATE %s\n%s\nImages of %s:\n%s" % (label.upper(), words[tool] if results[tool]["has_output"] else "Delivered nothing.", label, "\n".join(lines) or "- none"))
        prompt = "\n\n".join(
            p
            for p in [
                "Two contractors were given the same 3D asset task. Judge what each delivered, not the effort. Every picture of a model was rendered by us with the same camera, light and settings.",
                "TASK:\n" + task["prompt"],
                "RUBRIC:\n" + task["rubric"],
                *parts,
                "Open every image named above, in this folder, with the Read tool before you answer.",
                JUDGE_RULES,
                'Reply with only one JSON object and nothing else: {"first": {"score": <integer 0-5>, "reasons": "<two or three sentences>"}, "second": {"score": <integer 0-5>, "reasons": "<two or three sentences>"}, "better": "first" | "second" | "tie", "margin": "slight" | "clear" | "large", "why": "<one sentence>"}',
            ]
            if p
        )
        with open(os.path.join(jdir, "prompt.txt"), "w") as f:
            f.write(prompt)
        verdict, cost = ask(ctx, jdir, prompt)
        try:
            by = dict(zip(("first", "second"), order))
            return {"order": list(order), "scores": {by[k]: int(verdict[k]["score"]) for k in by}, "reasons": {by[k]: verdict[k].get("reasons", "") for k in by}, "better": by.get(verdict["better"], "tie"), "margin": verdict.get("margin", "") if verdict["better"] in by else "", "why": verdict.get("why", ""), "cost_usd": cost}
        except (TypeError, KeyError, ValueError):
            return {"order": list(order), "scores": None, "cost_usd": cost}

    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        passes = list(pool.map(one, range(2), orders))
    good = [p for p in passes if p["scores"]]
    votes = {p["better"] for p in good} - {"tie"}
    # The smaller of the two margins, so a preference counts as clear only when the judge said so both times.
    margins = [MARGINS.index(p["margin"]) if p["margin"] in MARGINS else 0 for p in good]
    return {
        "passes": passes,
        "scores": {t: statistics.mean(p["scores"][t] for p in good) if good else None for t in ARMS},
        "preferred": next(iter(votes)) if len(votes) == 1 else "tie",
        "margin": MARGINS[min(margins)] if len(votes) == 1 and margins else "",
        # Two votes for different candidates mean that the judge followed the order, not the work.
        "agree": len(good) == 2 and len({p["better"] for p in good}) == 1,
        "conflict": len({p["better"] for p in good} - {"tie"}) == 2,
        "cost_usd": sum(p["cost_usd"] or 0 for p in passes),
    }


# ---- run ----


class Context:
    def __init__(self, args, kiln, run_dir, fixdir):
        self.args, self.kiln, self.run_dir, self.fixdir = args, kiln, run_dir, fixdir
        self.real = {"kiln": kiln, "blender": os.path.abspath(args.blender)}


def wait_for_disk(ctx, minutes=10):
    """Whether there is room to start a task, waiting a while for others to clean up."""
    for _ in range(minutes * 2):
        free = shutil.disk_usage(ctx.run_dir).free / 1e9
        if free >= ctx.args.min_free_gb:
            return True
        single.log("%.1f GB free, under the limit of %.1f: waiting" % (free, ctx.args.min_free_gb))
        time.sleep(30)
    return False


def run_pair(ctx, task, budget):
    tid = task["id"]
    result_path = os.path.join(ctx.run_dir, "_records", tid + ".json")
    metas = [os.path.join(ctx.run_dir, "_records", t, tid, "meta.json") for t in ARMS]
    if not all(map(os.path.exists, metas)):
        if ctx.args.rescore:
            return None
        # The most that this pair and its judge can still cost.
        if budget.spent + 2 * ctx.args.max_task_usd + 0.5 > ctx.args.max_run_usd or not wait_for_disk(ctx):
            single.log("%s skipped: over the cost cap or short of disk space" % tid)
            return None
        if not run_arms(ctx, ARMS, task, budget):
            single.log("%s left out: the service did not let both agents finish; start the run again with its --run-id to retry" % tid)
            return None
    measured = {t: measure(ctx, t, task) for t in ARMS}
    results, facts = {t: m[0] for t, m in measured.items()}, {t: m[1] for t, m in measured.items()}
    if results["kiln"]["model"] != results["blender"]["model"]:
        raise SystemExit("%s: the arms ran on different models: %s and %s" % (tid, results["kiln"]["model"], results["blender"]["model"]))
    verdict = None
    if (ctx.args.keep_judge or not ctx.args.rescore) and os.path.exists(result_path):
        with open(result_path) as f:
            verdict = json.load(f)["judge"]
    if not (verdict and verdict.get("passes")) and not ctx.args.no_judge:
        try:
            verdict = judge_pair(ctx, task, results, facts)
        except RenderFault as e:
            single.log("%s NOT JUDGED: %s; fix it and run again with --rescore" % (tid, e))
    verdict = verdict or {"passes": [], "scores": {t: None for t in ARMS}, "preferred": None, "agree": None, "cost_usd": 0}
    for t, r in results.items():
        r["score"] = verdict["scores"][t]
        r["pass"] = r["machine_pass"] and (r["score"] or 0) >= 3
    pair = {"id": tid, "category": task["category"], "arms": results, "judge": verdict}
    with open(result_path, "w") as f:
        json.dump(pair, f, indent=1)
    budget.add(sum(r["cost_usd"] or 0 for r in results.values()) + (verdict["cost_usd"] or 0))
    single.log("%s: %s; preferred: %s %s" % (tid, "; ".join("%s %s, score %s, %ds, $%.2f" % (t, "PASS" if r["machine_pass"] else "fail", r["score"], r["wall_s"], r["cost_usd"] or 0) for t, r in results.items()), verdict["preferred"], verdict.get("margin", "")))
    return pair


def run_alone(ctx, task, budget):
    """The Blender arm without kiln beside it: neutral checks and run.py's own judge, on the comparison's renders."""
    tid = task["id"]
    rec = os.path.join(ctx.run_dir, "_records", "blender", tid)
    if not os.path.exists(os.path.join(rec, "meta.json")):
        if ctx.args.rescore or budget.stopped() or not wait_for_disk(ctx):
            return None
        if not run_arms(ctx, ("blender",), task, budget):
            return None
    r, facts = measure(ctx, "blender", task)
    result_path = os.path.join(rec, "result.json")
    if ctx.args.keep_judge and os.path.exists(result_path):
        with open(result_path) as f:
            r["judge"] = json.load(f)["judge"]
    elif ctx.args.no_judge:
        r["judge"] = {"score": None, "reasons": "judge disabled"}
    elif not r["has_output"]:
        r["judge"] = {"score": 0, "reasons": "no expected output file was written", "cost_usd": 0}
    else:
        work = os.path.join(ctx.run_dir, "blender", tid)
        pics = ["%s (%s)" % tuple(p) for p in shots(ctx, "blender", task) + reference_shots(ctx, task, work) if p[0]]
        r["judge"] = single.judge(ctx.args, ctx.kiln, task, work, rec, r["checks"], pics, ground_truth(task, facts))
    r["score"] = r["judge"].get("score")
    r["pass"] = r["machine_pass"] and (r["score"] or 0) >= 3
    with open(result_path, "w") as f:
        json.dump(r, f, indent=1)
    budget.add(r["cost_usd"] or 0)
    single.log("%s: machine %s, judge %s, %d calls, %d failed, $%.2f, %ds" % (tid, "PASS" if r["machine_pass"] else "fail", r["score"], r["tool_calls"], r["failed_calls"], r["cost_usd"] or 0, r["wall_s"]))
    return {"id": tid, "category": task["category"], "arms": {"blender": r}, "judge": {"passes": [], "scores": {"blender": r["score"]}, "preferred": None, "cost_usd": r["judge"].get("cost_usd") or 0}}


def run(args, kiln, spec, tasks, run_dir, fixdir):
    if not os.path.exists(args.blender):
        raise SystemExit("no Blender at %s: name it with --blender" % args.blender)
    ctx = Context(args, kiln, os.path.realpath(run_dir), fixdir)
    tasks = [neutral_task(t) for t in tasks]
    arms = ARMS if args.compare else ("blender",)
    if not args.rescore:
        need = {f for t in tasks for f in t.get("inputs", {}).values()}
        if need - set(os.listdir(fixdir) if os.path.isdir(fixdir) else ()):
            single.build_fixtures(kiln, {k: v for k, v in spec["fixtures"].items() if k in need}, fixdir)
    budget = single.Budget(len(tasks), args.max_run_usd)
    single.log("run %s: %d tasks, %d at a time, %s" % (ctx.run_dir, len(tasks), args.jobs, " and ".join(arms)))
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as pool:
        pairs = [p for p in pool.map(lambda t: (run_pair if args.compare else run_alone)(ctx, t, budget), tasks) if p]
    if pairs:
        summarize(ctx, pairs, arms)
    single.log("done -> %s" % os.path.join(ctx.run_dir, "summary.md"))


# ---- summary ----


def middle(values):
    values = [v for v in values if v is not None]
    return statistics.median(values) if values else None


def show(v, form="%s"):
    return "-" if v is None else form % v


def version(cmd):
    p = subprocess.run(cmd, capture_output=True, text=True, errors="replace")
    return first_line(p.stdout)


def summarize(ctx, pairs, arms):
    args, n = ctx.args, len(pairs)
    col = {t: [p["arms"][t] for p in pairs] for t in arms}
    wins = {t: sum(p["judge"]["preferred"] == t for p in pairs) for t in arms}
    rows = [
        ("Pass (every check passes, score 3 or more)", lambda r: "%d/%d" % (sum(x["pass"] for x in r), n)),
        ("Machine checks all pass", lambda r: "%d/%d" % (sum(x["machine_pass"] for x in r), n)),
        ("Mean score (0-5)", lambda r: show(statistics.mean(s) if (s := [x["score"] for x in r if x["score"] is not None]) else None, "%.2f")),
        ("Median wall time", lambda r: show(middle(x["wall_s"] for x in r), "%.0f s")),
        ("Median time inside the tool", lambda r: show(middle(x["tool_s"] for x in r), "%.0f s")),
        ("Median time in the model", lambda r: show(middle(x["model_s"] for x in r), "%.0f s")),
        ("Median turns", lambda r: show(middle(x["turns"] for x in r), "%.0f")),
        ("Median output tokens", lambda r: show(middle(x["output_tokens"] for x in r), "%.0f")),
        ("Median cost", lambda r: show(middle(x["cost_usd"] for x in r), "$%.2f")),
        ("Total cost", lambda r: "$%.2f" % sum(x["cost_usd"] or 0 for x in r)),
        ("Tool calls / failed", lambda r: "%d / %d" % (sum(x["tool_calls"] for x in r), sum(x["failed_calls"] for x in r))),
        ("Agent tool calls / errors, all kinds", lambda r: "%d / %d" % (sum(x["agent_tool_calls"] for x in r), sum(x["agent_tool_errors"] for x in r))),
        ("Timed out / stopped by the turn or cost cap", lambda r: "%d / %d" % (sum(x["timed_out"] for x in r), sum(bool(x["stopped_by"]) for x in r))),
        ("Reached for the other tool", lambda r: str(sum(bool(x["reached_other_tool"]) for x in r))),
    ]
    model = next((r["model"] for r in col[arms[0]] if r["model"]), args.model or "default")
    versions = {"kiln": version([ctx.kiln, "version"]), "blender": version([args.blender, "--version"])}
    lines = ["# %s: %s" % ("kiln against Blender" if len(arms) == 2 else "Blender agent eval", os.path.basename(ctx.run_dir)), ""]
    lines += ["Agent %s (%s) in every arm, %d tasks, at most %d s, %d turns and $%g a task. %s. Judge %s, cost $%.2f." % (args.agent, model, n, args.timeout, args.max_turns, args.max_task_usd, "; ".join(versions[t] for t in arms), args.judge_model, sum(p["judge"]["cost_usd"] or 0 for p in pairs)), ""]
    lines += ["| Metric | %s |" % " | ".join(arms), "|---|%s" % ("---|" * len(arms))]
    lines += ["| %s | %s |" % (name, " | ".join(f(col[t]) for t in arms)) for name, f in rows]
    agreement = None
    if len(arms) == 2:
        judged = [p for p in pairs if p["judge"]["passes"]]
        agreement = {"judged": len(judged), "same_vote_twice": sum(bool(p["judge"]["agree"]) for p in judged), "followed_the_order": sum(bool(p["judge"].get("conflict")) for p in judged)}
        lines += ["| Preferred by the judge | %s |" % " | ".join(str(wins[t]) for t in arms)]
        lines += ["| Preferred both times it was asked | %s |" % " | ".join(str(sum(bool(p["judge"]["preferred"] == t and p["judge"]["agree"]) for p in pairs)) for t in arms)]
        lines += ["| Preferred by a clear or large margin | %s |" % " | ".join(str(sum(p["judge"]["preferred"] == t and p["judge"].get("margin") in ("clear", "large") for p in pairs)) for t in arms), "", "%d ties. Asked again with the order swapped, the judge gave the same answer on %d of %d tasks and the opposite one on %d." % (n - sum(wins.values()), agreement["same_vote_twice"], agreement["judged"], agreement["followed_the_order"])]
    lines += ["", "| Task | Arm | Checks | Score | Preferred | Wall | In tool | In model | Turns | Output tokens | Cost | Calls | Failed | Notes |", "|---|---|---|---|---|---|---|---|---|---|---|---|---|---|"]
    for p in sorted(pairs, key=lambda p: p["id"]):
        for t in arms:
            r = p["arms"][t]
            notes = [w for w, on in (("timed out", r["timed_out"]), (r["stopped_by"], r["stopped_by"]), ("reached for the other tool", r["reached_other_tool"]), ("opened files inside Blender.app", r["read_app_bundle"])) if on]
            better = p["judge"].get("margin") or "once, tie once" if p["judge"]["preferred"] == t else "tie" if p["judge"]["preferred"] == "tie" else ""
            lines.append("| %s | %s | %d/%d | %s | %s | %.0f s | %.0f s | %.0f s | %s | %s | %s | %d | %d | %s |" % (p["id"], t, sum(c["pass"] for c in r["checks"]), len(r["checks"]), show(r["score"], "%.1f"), better, r["wall_s"], r["tool_s"], r["model_s"], show(r["turns"]), show(r["output_tokens"]), show(r["cost_usd"], "$%.2f"), r["tool_calls"], r["failed_calls"], ", ".join(notes)))
    if len(arms) == 2:
        lines += ["", "## By category", "", "| Category | Tasks | Mean score %s | Preferred %s, tie |" % (" / ".join(arms), " / ".join(arms)), "|---|---|---|---|"]
        for c in sorted({p["category"] for p in pairs}):
            ps = [p for p in pairs if p["category"] == c]
            means = [show(statistics.mean(s) if (s := [p["arms"][t]["score"] for p in ps if p["arms"][t]["score"] is not None]) else None, "%.2f") for t in arms]
            lines.append("| %s | %d | %s | %s, %d |" % (c, len(ps), " / ".join(means), " / ".join(str(sum(p["judge"]["preferred"] == t for p in ps)) for t in arms), sum(p["judge"]["preferred"] == "tie" for p in ps)))
    lines += ["", "## Failed checks", ""]
    lines += ["- %s, %s: %s (%s)" % (p["id"], t, c["check"], c["detail"]) for p in pairs for t in arms for c in p["arms"][t]["checks"] if not c["pass"]] or ["- none"]
    lines += ["", "## Failed tool calls", ""]
    lines += ["- %s, %s: `%s` -> `%s`" % (p["id"], t, f["call"].replace("`", "'")[:120], f["error"].replace("`", "'")) for p in pairs for t in arms for f in p["arms"][t]["failures"]] or ["- none"]
    lines += ["", "## Reached for the other tool", ""]
    lines += ["- %s, %s: `%s`" % (p["id"], t, x.replace("`", "'")) for p in pairs for t in arms for x in p["arms"][t]["reached_other_tool"]] or ["- none"]
    lines += ["", "## Judge", ""]
    for p in sorted(pairs, key=lambda p: p["id"]):
        if "judge" in p["arms"][arms[-1]]:
            lines.append("- %s (%s): %s" % (p["id"], p["arms"][arms[-1]]["score"], str(p["arms"][arms[-1]]["judge"].get("reasons", "")).replace("\n", " ")))
        for v in p["judge"]["passes"]:
            if v["scores"]:
                lines.append("- %s, %s first, prefers %s%s: %s %s" % (p["id"], v["order"][0], v["better"], " (%s)" % v["margin"] if v.get("margin") else "", v["why"], " ".join("%s %d: %s" % (t, v["scores"][t], v["reasons"][t]) for t in arms)))
            else:
                lines.append("- %s, %s first: no readable verdict" % (p["id"], v["order"][0]))
    with open(os.path.join(ctx.run_dir, "summary.md"), "w") as f:
        f.write("\n".join(lines) + "\n")
    with open(os.path.join(ctx.run_dir, "results.json"), "w") as f:
        json.dump({"aggregate": {"run": os.path.basename(ctx.run_dir), "agent": args.agent, "model": model, "judge_model": args.judge_model, "timeout_s": args.timeout, "max_task_usd": args.max_task_usd, "versions": versions, "tasks": n, "preferred": wins, "judge_agreement": agreement, "metrics": {t: {name: f(col[t]) for name, f in rows} for t in arms}}, "results": pairs}, f, indent=1)
