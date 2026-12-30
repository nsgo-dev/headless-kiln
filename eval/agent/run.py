#!/usr/bin/env python3
"""End-to-end agent eval for kiln: give a fresh coding agent a real task, a copy of SKILL.md and the kiln binary, then score what it produced. The same tasks can be given to an agent with Blender, alone or side by side with kiln.

Usage (from anywhere):

    python3 eval/agent/run.py --kiln /path/to/kiln [--only id,id] [--jobs 3] [--agent claude|codex]
    python3 eval/agent/run.py --kiln /path/to/kiln --rescore <run-id>   # checks, judge and summary again, no agent
    python3 eval/agent/run.py --kiln /path/to/kiln --compare [--only id,id]     # kiln against Blender, judged blind
    python3 eval/agent/run.py --kiln /path/to/kiln --tool blender               # the Blender arm alone

See README.md for what is measured.
"""

import argparse
import concurrent.futures
import datetime
import fnmatch
import glob
import json
import os
import re
import shutil
import signal
import statistics
import struct
import subprocess
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
SKILL_DIRS = {"kiln": os.path.join(REPO, "apps", "kiln", "skills", "kiln"), "blender": os.path.join(HERE, "blender-skill")}
sys.path.insert(0, HERE)
import fixtures  # noqa: E402

CLAUDE = os.path.expanduser("~/.local/bin/claude")
CODEX = os.path.expanduser("~/.npm-global/bin/codex")
BLENDER = "/Applications/Blender.app/Contents/MacOS/Blender" if sys.platform == "darwin" else shutil.which("blender") or "blender"
PROMPT_SUFFIX = "\n\nUse the %s CLI described in SKILL.md."
# Session variables of a parent Claude Code that must not leak into the agent or the judge; the gateway and auth settings stay.
STRIP_ENV_PREFIXES = (
    "CLAUDECODE",
    "CLAUDE_PID",
    "CLAUDE_EFFORT",
    "CLAUDE_CODE_ENTRYPOINT",
    "CLAUDE_CODE_EXECPATH",
    "CLAUDE_CODE_SESSION",
    "CLAUDE_CODE_CHILD",
    "CLAUDE_CODE_MESSAGING",
    "CLAUDE_CODE_STARTER",
)
ISOLATION = ["--setting-sources", "project", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence"]
HINT_RE = re.compile(r"moved to kiln [\w -]+|was merged into kiln \w+|\(prefer kiln [^)]+\)")
DIAG_RE = re.compile(r": error (budget-exceeded|pbr-|coplanar|clearance|wall-|skin-|rig-|anim-)")
TMP_RE = re.compile(r"(?<![\w.])/tmp\b")
SCRIPT_RE = re.compile(r"\b(python3?|node|perl|ruby)\b")
FLAG_RE = re.compile(r"flag provided but not defined: (-[\w.-]+)")
print_lock = threading.Lock()


def log(msg):
    with print_lock:
        print(time.strftime("%H:%M:%S"), msg, flush=True)


def clean_env(extra):
    env = {k: v for k, v in os.environ.items() if not k.startswith(STRIP_ENV_PREFIXES)}
    env.update(extra)
    return env


def run_group(cmd, cwd, env, timeout, stdout_path=None):
    """Run cmd in its own process group, killing the whole group on timeout and after it ends."""
    out = open(stdout_path, "wb") if stdout_path else subprocess.DEVNULL
    start = time.time()
    proc = subprocess.Popen(cmd, cwd=cwd, env=env, stdout=out, stderr=subprocess.STDOUT if stdout_path else subprocess.DEVNULL, stdin=subprocess.DEVNULL, start_new_session=True)
    timed_out = False
    try:
        rc = proc.wait(timeout=timeout)
    except subprocess.TimeoutExpired:
        timed_out = True
        # An interrupted Claude Code still reports its turns, tokens and cost.
        os.kill(proc.pid, signal.SIGINT)
        try:
            proc.wait(timeout=20)
        except subprocess.TimeoutExpired:
            pass
        _killpg(proc.pid, signal.SIGTERM)
        try:
            rc = proc.wait(timeout=20)
        except subprocess.TimeoutExpired:
            _killpg(proc.pid, signal.SIGKILL)
            rc = proc.wait()
    _killpg(proc.pid, signal.SIGKILL)
    if stdout_path:
        out.close()
    return rc, timed_out, time.time() - start


def _killpg(pid, sig):
    try:
        os.killpg(pid, sig)
    except (ProcessLookupError, PermissionError):
        pass


# ---- model facts ----


def kiln_json(kiln, args, cwd, timeout=300):
    try:
        p = subprocess.run([kiln] + args, cwd=cwd, capture_output=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        return None, "timeout"
    try:
        return json.loads(p.stdout), p.returncode
    except ValueError:
        return None, p.returncode


def inspect_facts(kiln, path, cwd):
    """Counts, bounds and topology of a model from kiln inspect -features -json, with animation and skin counts read from the glTF JSON."""
    doc, rc = kiln_json(kiln, ["inspect", "-features", "-json", path], cwd)
    if not doc or "scene" not in doc:
        return {"error": "inspect failed (%s)" % rc}
    asset = doc["scene"].get("asset", {})
    lo, hi = doc["scene"]["worldBounds"]["min"], doc["scene"]["worldBounds"]["max"]
    size = [hi[i] - lo[i] for i in range(3)]
    facts = {
        "triangles": asset.get("triangles"),
        "vertices": asset.get("vertices"),
        "materials": asset.get("materials"),
        "bones": asset.get("bones"),
        "textures": len(asset.get("textures") or []),
        "size_x": size[0],
        "height": size[1],
        "size_z": size[2],
        "max_extent": max(size),
        "min_y": lo[1],
    }
    parts = (doc.get("features") or {}).get("parts") or []
    if parts:
        facts["watertight"] = all(p.get("topology", {}).get("watertight") for p in parts)
        facts["shells"] = sum(p.get("topology", {}).get("shells", 0) for p in parts)
    facts.update(glb_info(os.path.join(cwd, path)))
    return facts


def glb_info(path):
    if not path.lower().endswith(".glb"):
        return {}
    try:
        with open(path, "rb") as f:
            magic, _version, _length = struct.unpack("<4sII", f.read(12))
            if magic != b"glTF":
                return {}
            chunk_len, _chunk_type = struct.unpack("<II", f.read(8))
            gltf = json.loads(f.read(chunk_len))
    except (OSError, ValueError, struct.error):
        return {}
    anims = gltf.get("animations") or []
    return {
        "animations": len(anims),
        "animation_names": [a.get("name", "") for a in anims],
        "skins": len(gltf.get("skins") or []),
        "images": len(gltf.get("images") or []),
    }


def image_size(path):
    with open(path, "rb") as f:
        head = f.read(32)
    if head[:8] == b"\x89PNG\r\n\x1a\n":
        return struct.unpack(">II", head[16:24])
    if head[:6] in (b"GIF87a", b"GIF89a"):
        return struct.unpack("<HH", head[6:10])
    if head[:2] == b"\xff\xd8":
        return _jpeg_size(path)
    return None


def _jpeg_size(path):
    with open(path, "rb") as f:
        data = f.read()
    i = 2
    while i < len(data) - 9:
        if data[i] != 0xFF:
            i += 1
            continue
        marker = data[i + 1]
        if marker in (0xC0, 0xC1, 0xC2):
            h, w = struct.unpack(">HH", data[i + 5 : i + 9])
            return w, h
        i += 2 + struct.unpack(">H", data[i + 2 : i + 4])[0]
    return None


def gif_frames(path):
    """Count image descriptors in a GIF by walking its blocks."""
    with open(path, "rb") as f:
        data = f.read()
    if data[:6] not in (b"GIF87a", b"GIF89a"):
        return 0
    i = 13
    if data[10] & 0x80:
        i += 3 * (2 ** ((data[10] & 7) + 1))
    frames = 0
    while i < len(data):
        b = data[i]
        if b == 0x3B:
            break
        if b == 0x21:
            i += 2
        elif b == 0x2C:
            frames += 1
            flags = data[i + 9]
            i += 10
            if flags & 0x80:
                i += 3 * (2 ** ((flags & 7) + 1))
            i += 1
        else:
            break
        while i < len(data) and data[i] != 0:
            i += data[i] + 1
        i += 1
    return frames


# ---- machine checks ----


def matches(work, pattern):
    return sorted(p for p in glob.glob(os.path.join(work, pattern)) if os.path.isfile(p))


def in_range(value, check):
    if value is None:
        return False
    ranges = check.get("ranges") or [[check.get("min", float("-inf")), check.get("max", float("inf"))]]
    return any(lo <= value <= hi for lo, hi in ranges)


def run_check(kiln, work, check, cache, facts=None):
    """Run one machine check. facts(path relative to work) reads a model's facts: kiln inspect unless a comparison passes a neutral reader."""
    facts = facts or (lambda rel: inspect_facts(kiln, rel, work))
    kind, path = check["type"], check.get("path", "")
    found = matches(work, path) if path else []
    if kind == "exists":
        return bool(found), "%d match" % len(found)
    if not found:
        return False, "missing %s" % path
    target = found[0]
    rel = os.path.relpath(target, work)
    if kind == "kiln_check":
        try:
            p = subprocess.run([kiln, "check"] + check.get("args", []) + [rel], cwd=work, capture_output=True, timeout=300)
        except subprocess.TimeoutExpired:
            return False, "kiln check timed out"
        errs = [line for line in p.stdout.decode("utf-8", "replace").splitlines() if " error " in line][:3]
        return p.returncode == 0, "exit %d %s" % (p.returncode, " | ".join(e[:160] for e in errs))
    if kind in ("stat", "ratio"):
        if rel not in cache:
            cache[rel] = facts(rel)
        value = cache[rel].get(check["field"])
        if kind == "ratio":
            ref = check["ref"]
            if ref not in cache:
                cache[ref] = facts(ref)
            base = cache[ref].get(check["field"])
            value = value / base if value is not None and base else None
        if isinstance(check.get("equals"), bool) or "equals" in check:
            return value == check["equals"], "%s=%s" % (check["field"], value)
        shown = round(value, 4) if isinstance(value, float) else value
        return in_range(value, check), "%s=%s" % (check["field"], shown)
    if kind == "image":
        ok_files = []
        for f in found:
            size = image_size(f)
            if not size:
                continue
            w, h = size
            if "width" in check and (w, h) != (check["width"], check["height"]):
                continue
            if w < check.get("min_side", 0) or h < check.get("min_side", 0):
                continue
            if check.get("min_frames") and gif_frames(f) < check["min_frames"]:
                continue
            ok_files.append(f)
        need = check.get("min_count", 1)
        return len(ok_files) >= need, "%d/%d images fit (need %d)" % (len(ok_files), len(found), need)
    if kind == "mentions":
        text = open(target, encoding="utf-8", errors="replace").read().lower()
        needles = list(check.get("words", []))
        if "fact" in check:
            src, field = check["fact"]
            if src not in cache:
                cache[src] = facts(src)
            needles.append(str(cache[src].get(field)))
        missing = [n for n in needles if not _mentions(text, n.lower())]
        return not missing, "missing %s" % missing if missing else "all mentioned"
    raise ValueError("unknown check type %s" % kind)


def _mentions(text, needle):
    if needle.isdigit():
        flat = re.sub(r"(?<=\d)[,_ ](?=\d{3}\b)", "", text)
        return re.search(r"(?<!\d)%s(?!\d)" % needle, flat) is not None
    return needle in text


# ---- agent ----


def agent_cmd(args, prompt, work):
    if args.agent == "codex":
        cmd = [CODEX, "exec", "--json", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check", "-C", work]
        if args.model:
            cmd += ["-m", args.model]
        return cmd + [prompt]
    cmd = [CLAUDE, "-p", prompt, "--output-format", "stream-json", "--verbose", "--dangerously-skip-permissions", "--max-turns", str(args.max_turns), "--max-budget-usd", str(args.max_task_usd)] + ISOLATION
    if args.model:
        cmd += ["--model", args.model]
    return cmd


def parse_stream(path, agent):
    stats = {"turns": None, "cost_usd": None, "tokens": {}, "tool_calls": {}, "tool_errors": 0, "bash_commands": [], "result_subtype": None, "final_text": "", "model": None}
    if not os.path.exists(path):
        return stats
    for line in open(path, encoding="utf-8", errors="replace"):
        try:
            ev = json.loads(line)
        except ValueError:
            continue
        if agent == "codex":
            if ev.get("type") == "turn.completed":
                for k, v in (ev.get("usage") or {}).items():
                    stats["tokens"][k] = stats["tokens"].get(k, 0) + v
                stats["turns"] = (stats["turns"] or 0) + 1
            item = ev.get("item") or {}
            if ev.get("type") == "item.completed" and item.get("type") == "command_execution":
                stats["bash_commands"].append(item.get("command", ""))
                stats["tool_calls"]["shell"] = stats["tool_calls"].get("shell", 0) + 1
                if item.get("exit_code") not in (0, None):
                    stats["tool_errors"] += 1
            if ev.get("type") == "item.completed" and item.get("type") == "agent_message":
                stats["final_text"] = item.get("text", "")
            continue
        t = ev.get("type")
        if t == "system" and ev.get("subtype") == "init":
            stats["model"] = ev.get("model")
        if t == "assistant":
            for c in ev.get("message", {}).get("content", []) or []:
                if c.get("type") == "tool_use":
                    stats["tool_calls"][c["name"]] = stats["tool_calls"].get(c["name"], 0) + 1
                    if c["name"] == "Bash":
                        stats["bash_commands"].append(c.get("input", {}).get("command", ""))
        elif t == "user":
            content = ev.get("message", {}).get("content", [])
            if isinstance(content, list):
                stats["tool_errors"] += sum(1 for c in content if isinstance(c, dict) and c.get("type") == "tool_result" and c.get("is_error"))
        elif t == "result":
            stats["turns"] = ev.get("num_turns")
            stats["cost_usd"] = ev.get("total_cost_usd")
            stats["tokens"] = ev.get("usage") or {}
            stats["result_subtype"] = ev.get("subtype")
            stats["final_text"] = ev.get("result") or ""
    return stats


def cmd_key(argv):
    words = [a for a in argv if not a.startswith("-")]
    if not words:
        return "(none)"
    if words[0] == "gen" and len(words) >= 3 and words[1] in ("mesh", "tex"):
        return " ".join(words[:3])
    return words[0]


def is_help(argv):
    return bool(argv) and (argv[0] == "help" or any(a in ("-h", "-help", "--help") for a in argv) or argv[0] == "spec" or (argv[0] == "gen" and "-search" in argv))


def first_error(entry):
    text = (entry["stderr_tail"] + "\n" + entry["stdout_tail"]).strip()
    lines = [ln.strip() for ln in text.splitlines() if ln.strip() and not ln.startswith(("usage:", "Run 'kiln"))]
    for ln in lines:
        if "error" in ln.lower() or "flag provided" in ln or "unknown" in ln.lower() or "invalid" in ln.lower():
            return ln[:240]
    return lines[0][:240] if lines else ""


def kiln_usage(log_path):
    calls = []
    if os.path.exists(log_path):
        calls = [json.loads(line) for line in open(log_path, encoding="utf-8") if line.strip()]
    failures, hints, searches, bad_flags = [], [], [], []
    retries = findings = 0
    for i, c in enumerate(calls):
        argv = c["argv"]
        if argv[:1] == ["help"] and "-search" in argv:
            idx = argv.index("-search")
            searches.append(" ".join(argv[idx + 1 :]))
        if argv[:1] == ["gen"] and "-search" in argv:
            idx = argv.index("-search")
            searches.append("gen: " + " ".join(argv[idx + 1 :]))
        for m in HINT_RE.findall(c["stdout_tail"] + c["stderr_tail"]):
            hints.append({"argv": argv, "hint": m})
        if c["rc"] == 1 and argv[:1] == ["check"] and not c["stderr_tail"].strip() and DIAG_RE.search(c["stdout_tail"]):
            # kiln check exits 1 when it finds an error in a well-formed file, such as an over-budget model: that is the command working, not the agent failing.
            findings += 1
        elif c["rc"] != 0:
            err = first_error(c)
            failures.append({"key": cmd_key(argv), "argv": argv, "rc": c["rc"], "error": err})
            bad_flags += FLAG_RE.findall(c["stderr_tail"] + c["stdout_tail"])
            nxt = calls[i + 1]["argv"] if i + 1 < len(calls) else None
            if nxt and cmd_key(nxt) == cmd_key(argv) and not is_help(nxt):
                retries += 1
    return {
        "calls": len(calls),
        "help_calls": sum(1 for c in calls if is_help(c["argv"])),
        "help_searches": searches,
        "failures": failures,
        "errors": len(failures),
        "check_findings": findings,
        "usage_errors": sum(1 for f in failures if f["rc"] == 2),
        "retries": retries,
        "bad_flags": bad_flags,
        "hints": hints,
        "commands": sorted({cmd_key(c["argv"]) for c in calls if not is_help(c["argv"])}),
    }


# ---- judge ----


def render_reviews(kiln, task, work, rec):
    shots = []
    review = task.get("review", {})
    vdir = os.path.join(rec, "views")
    os.makedirs(vdir, exist_ok=True)
    for pattern in review.get("models", []):
        for f in matches(work, pattern)[:3]:
            out = os.path.join(vdir, os.path.basename(f) + ".views.png")
            if not os.path.exists(out):
                subprocess.run([kiln, "views", os.path.relpath(f, work), "-device", "cpu", "-size", "256x192", "-o", out], cwd=work, capture_output=True, timeout=600)
            if os.path.exists(out):
                shots.append(out)
    for pattern in review.get("images", []):
        shots += matches(work, pattern)[:6]
    return shots


def judge(args, kiln, task, work, rec, checks, pictures=None, truth=None):
    """Have a model score one result. pictures and truth, given for a run without kiln, stand in for kiln's renders and its facts about the inputs."""
    shots = render_reviews(kiln, task, work, rec) if pictures is None else pictures
    texts = []
    for pattern in task.get("review", {}).get("texts", []):
        for f in matches(work, pattern)[:2]:
            texts.append("--- %s ---\n%s" % (os.path.relpath(f, work), open(f, encoding="utf-8", errors="replace").read()[:5000]))
    facts = list(truth or [])
    for spec in task.get("review", {}).get("facts", []) if truth is None else []:
        facts.append("%s: %s" % (spec, json.dumps(inspect_facts(kiln, spec, work))))
        try:
            p = subprocess.run([kiln, "check", spec], cwd=work, capture_output=True, timeout=300)
            facts.append("kiln check %s (exit %d):\n%s" % (spec, p.returncode, p.stdout.decode("utf-8", "replace")[:3000]))
        except subprocess.TimeoutExpired:
            pass
    listing = []
    for root, _dirs, files in os.walk(work):
        for name in files:
            full = os.path.join(root, name)
            listing.append("%s (%d bytes)" % (os.path.relpath(full, work), os.path.getsize(full)))
    prompt = "\n\n".join(
        [
            "You grade whether a coding agent finished a 3D asset task using %s. Judge the result, not the effort: only the deliverables the task names count, so do not open the agent's drafts and previews in other folders, which may show versions it later replaced."
            % ("the kiln command line" if pictures is None else "a 3D tool"),
            "TASK GIVEN TO THE AGENT:\n" + task["prompt"],
            "RUBRIC:\n" + task["rubric"],
            "MACHINE CHECKS (already run by the harness):\n" + "\n".join("- %s: %s (%s)" % (c["check"], "pass" if c["pass"] else "FAIL", c["detail"]) for c in checks),
            "FILES THE AGENT LEFT:\n" + "\n".join(sorted(listing)[:80]),
            ("GROUND TRUTH ABOUT THE INPUTS:\n" + "\n".join(facts)) if facts else "",
            ("TEXT OUTPUTS:\n" + "\n".join(texts)) if texts else "",
            ("IMAGES: open every one of these with the Read tool before scoring (a .views.png is a six-view turnaround rendered by the harness from the agent's model):\n" + "\n".join(shots)) if shots else "IMAGES: none could be rendered.",
            "Score 0-5: 5 fully meets the task and rubric and looks usable in a game; 4 meets it with small flaws; 3 meets the main ask with clear flaws; 2 partly done or clearly off; 1 attempted but mostly wrong; 0 nothing usable. Reply with only one JSON object and nothing else: {\"score\": <integer 0-5>, \"reasons\": \"<two to four sentences>\"}",
        ]
    )
    jdir = os.path.join(rec, "judge")
    os.makedirs(jdir, exist_ok=True)
    cmd = [CLAUDE, "-p", prompt, "--model", args.judge_model, "--output-format", "json", "--max-turns", "20", "--allowedTools", "Read", "--add-dir", work, "--add-dir", rec] + ISOLATION
    out_path = os.path.join(jdir, "judge.json")
    run_group(cmd, jdir, clean_env({"TMPDIR": jdir}), 600, out_path)
    try:
        doc = json.load(open(out_path))
    except ValueError:
        return {"score": None, "reasons": "judge output unreadable", "cost_usd": None, "images": shots}
    text = doc.get("result") or ""
    m = re.search(r"\{.*\}", text, re.S)
    verdict = {"score": None, "reasons": text[:500]}
    if m:
        try:
            verdict = json.loads(m.group(0))
        except ValueError:
            pass
    verdict["cost_usd"] = doc.get("total_cost_usd")
    verdict["images"] = shots
    return verdict


# ---- run ----


def build_fixtures(kiln, spec, dest):
    os.makedirs(dest, exist_ok=True)
    for name, steps in spec.items():
        for step in steps:
            if "kiln" in step:
                p = subprocess.run([kiln] + step["kiln"], cwd=dest, capture_output=True, timeout=600)
                if p.returncode not in (0,) and not step.get("allow_fail"):
                    raise SystemExit("fixture %s: kiln %s failed:\n%s" % (name, " ".join(step["kiln"]), p.stdout.decode()[-2000:] + p.stderr.decode()[-2000:]))
            elif "python" in step:
                fixtures.BUILDERS[step["python"]](os.path.join(dest, step["out"]))
            elif "move" in step:
                os.replace(os.path.join(dest, step["move"][0]), os.path.join(dest, step["move"][1]))
            elif "repo" in step:
                shutil.copy2(os.path.join(REPO, step["repo"]), os.path.join(dest, step["out"]))
    log("fixtures ready in %s" % dest)


def prepare_bin(bindir, tool):
    os.makedirs(bindir, exist_ok=True)
    wrapper = os.path.join(bindir, tool)
    with open(os.path.join(HERE, "kiln_wrapper.py"), encoding="utf-8") as src:
        # Without its description, which speaks of an eval and of both tools to an agent that opens it.
        body = src.read().split('"""', 2)[2]
    with open(wrapper, "w", encoding="utf-8") as f:
        f.write("#!%s -I\n%s" % (sys.executable, body))
    os.chmod(wrapper, 0o755)
    return bindir


def reap(log_path, real):
    """Stop the processes of the tested binary that a run started and left behind, and no other's: the machine may be running the same binary for someone else."""
    try:
        with open(log_path + ".pids", encoding="utf-8") as f:
            pids = [int(p) for p in f.read().split()]
    except OSError:
        return
    for pid in pids:
        cmd = subprocess.run(["ps", "-o", "command=", "-p", str(pid)], capture_output=True, text=True).stdout
        if cmd.startswith(real):
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass


def run_agent(args, tool, real, task, work, rec, tmp, path_env, fixdir, extra_env=None, extra_flags=(), prefix=(), drop=()):
    """Set up the agent's folder with the tool's skill and the task's inputs, run the agent on the task and record how it went."""
    for d in (work, rec, tmp):
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(d)
    for name in os.listdir(SKILL_DIRS[tool]):
        src = os.path.join(SKILL_DIRS[tool], name)
        if name != "__pycache__":
            (shutil.copytree if os.path.isdir(src) else shutil.copy2)(src, os.path.join(work, name))
    for dst, fixture in task.get("inputs", {}).items():
        os.makedirs(os.path.dirname(os.path.join(work, dst)), exist_ok=True)
        shutil.copy2(os.path.join(fixdir, fixture), os.path.join(work, dst))
    prompt = task["prompt"] + PROMPT_SUFFIX % tool
    log_path = os.path.join(rec, tool + ".jsonl")
    env = clean_env({"PATH": path_env, "TMPDIR": tmp, "TOOL_EVAL_REAL": real, "TOOL_EVAL_LOG": log_path, **(extra_env or {})})
    for name in drop:
        env.pop(name, None)
    try:
        rc, timed_out, wall = run_group(list(prefix) + agent_cmd(args, prompt, work) + list(extra_flags), work, env, args.timeout, os.path.join(rec, "agent.jsonl"))
    finally:
        reap(log_path, real)
    meta = {"rc": rc, "timed_out": timed_out, "wall_s": round(wall, 1), "agent": args.agent, "model": args.model or "default", "tool": tool, "prompt": prompt}
    json.dump(meta, open(os.path.join(rec, "meta.json"), "w"), indent=1)
    return meta


def run_task(args, kiln, task, run_dir, bindir, fixdir, budget):
    tid = task["id"]
    work = os.path.join(run_dir, tid)
    rec = os.path.join(run_dir, "_records", tid)
    tmp = os.path.join(run_dir, "_tmp", tid)
    result_path = os.path.join(rec, "result.json")
    if not args.rescore:
        if budget.stopped():
            log("%s skipped: projected cost over the cap" % tid)
            return None
        log("%s: agent started" % tid)
        run_agent(args, "kiln", kiln, task, work, rec, tmp, bindir + os.pathsep + os.environ["PATH"], fixdir)
    meta = json.load(open(os.path.join(rec, "meta.json")))
    stream = parse_stream(os.path.join(rec, "agent.jsonl"), meta["agent"])
    shell = stream["bash_commands"]
    usage = kiln_usage(os.path.join(rec, "kiln.jsonl"))
    cache, checks = {}, []
    for check in task["checks"]:
        try:
            ok, detail = run_check(kiln, work, check, cache)
        except Exception as e:  # a malformed output file must not stop the run
            ok, detail = False, "check crashed: %s" % e
        label = "%s %s %s" % (check["type"], check.get("path", ""), check.get("field", ""))
        checks.append({"check": label.strip(), "pass": ok, "detail": detail})
    machine_pass = all(c["pass"] for c in checks)
    any_output = any(matches(work, p) for p in task.get("outputs", []))
    if args.keep_judge and os.path.exists(result_path):
        verdict = json.load(open(result_path))["judge"]
    elif args.no_judge:
        verdict = {"score": None, "reasons": "judge disabled"}
    elif not any_output:
        verdict = {"score": 0, "reasons": "no expected output file was written", "cost_usd": 0}
    else:
        verdict = judge(args, kiln, task, work, rec, checks)
    result = {
        "id": tid,
        "category": task["category"],
        "machine_pass": machine_pass,
        "checks": checks,
        "judge": verdict,
        "pass": machine_pass and (verdict.get("score") or 0) >= 3,
        "agent": {k: stream[k] for k in ("model", "turns", "cost_usd", "tokens", "tool_calls", "tool_errors", "result_subtype")},
        "bash_commands": len(shell),
        # Signs the agent worked around kiln or outside its folder: its own scripts, and paths under /tmp, which parallel tasks share.
        "script_commands": sum(1 for c in shell if SCRIPT_RE.search(c)),
        "tmp_commands": sum(1 for c in shell if TMP_RE.search(c)),
        "kiln": usage,
        "wall_s": meta["wall_s"],
        "timed_out": meta["timed_out"],
        "final_text": stream["final_text"][-1500:],
    }
    json.dump(result, open(result_path, "w"), indent=1)
    budget.add(stream["cost_usd"] or 0)
    log("%s: machine %s, judge %s, kiln calls %d, errors %d, $%.2f, %ds" % (tid, "PASS" if machine_pass else "fail", verdict.get("score"), usage["calls"], usage["errors"], stream["cost_usd"] or 0, meta["wall_s"]))
    return result


class Budget:
    def __init__(self, total_tasks, cap):
        self.lock = threading.Lock()
        self.spent, self.done, self.total, self.cap = 0.0, 0, total_tasks, cap

    def add(self, usd):
        with self.lock:
            self.spent += usd
            self.done += 1

    def stopped(self):
        with self.lock:
            return self.done >= 3 and self.spent / self.done * self.total > self.cap


def summarize(run_dir, results, args):
    results = [r for r in results if r]
    n = len(results)
    scores = [r["judge"]["score"] for r in results if isinstance(r["judge"].get("score"), (int, float))]
    errors = [r["kiln"]["errors"] for r in results]
    agent_cost = sum(r["agent"]["cost_usd"] or 0 for r in results)
    judge_cost = sum(r["judge"].get("cost_usd") or 0 for r in results)
    fail_keys, fail_examples = {}, {}
    for r in results:
        for f in r["kiln"]["failures"]:
            fail_keys[f["key"]] = fail_keys.get(f["key"], 0) + 1
            fail_examples.setdefault(f["key"], "kiln %s -> %s" % (" ".join(f["argv"])[:120], f["error"]))
    flags = {}
    for r in results:
        for fl in r["kiln"]["bad_flags"]:
            flags[fl] = flags.get(fl, 0) + 1
    agg = {
        "run": os.path.basename(run_dir),
        "agent": args.agent,
        "model": args.model or next((r["agent"].get("model") for r in results if r["agent"].get("model")), "default"),
        "tasks": n,
        "pass_rate": sum(r["pass"] for r in results) / n if n else 0,
        "machine_pass_rate": sum(r["machine_pass"] for r in results) / n if n else 0,
        "mean_judge": statistics.mean(scores) if scores else None,
        "median_kiln_errors": statistics.median(errors) if errors else None,
        "kiln_calls": sum(r["kiln"]["calls"] for r in results),
        "kiln_errors": sum(errors),
        "usage_errors": sum(r["kiln"]["usage_errors"] for r in results),
        "retries": sum(r["kiln"]["retries"] for r in results),
        "check_findings": sum(r["kiln"].get("check_findings", 0) for r in results),
        "tasks_with_own_scripts": [r["id"] for r in results if r.get("script_commands")],
        "tasks_using_tmp": [r["id"] for r in results if r.get("tmp_commands")],
        "median_turns": statistics.median([r["agent"]["turns"] or 0 for r in results]) if results else None,
        "median_wall_s": statistics.median([r["wall_s"] for r in results]) if results else None,
        "agent_cost_usd": round(agent_cost, 2),
        "judge_cost_usd": round(judge_cost, 2),
        "top_failing_commands": sorted(fail_keys.items(), key=lambda kv: -kv[1])[:10],
        "top_bad_flags": sorted(flags.items(), key=lambda kv: -kv[1])[:10],
        "tasks_with_hints": {r["id"]: sorted({h["hint"] for h in r["kiln"]["hints"]}) for r in results if r["kiln"]["hints"]},
        "help_search": {"tasks_using": sum(1 for r in results if r["kiln"]["help_searches"]), "queries": sum(len(r["kiln"]["help_searches"]) for r in results)},
    }
    json.dump({"aggregate": agg, "results": results}, open(os.path.join(run_dir, "results.json"), "w"), indent=1)
    lines = [
        "# kiln agent eval: %s" % agg["run"],
        "",
        "Agent %s (%s), %d tasks. Pass = every machine check passes and the judge scores 3 or more." % (agg["agent"], agg["model"], n),
        "",
        "| Metric | Value |",
        "|---|---|",
        "| Pass rate | %.0f%% (%d/%d) |" % (100 * agg["pass_rate"], sum(r["pass"] for r in results), n),
        "| Machine checks pass rate | %.0f%% |" % (100 * agg["machine_pass_rate"]),
        "| Mean judge score (0-5) | %s |" % (("%.2f" % agg["mean_judge"]) if agg["mean_judge"] is not None else "-"),
        "| Median kiln errors per task | %s |" % agg["median_kiln_errors"],
        "| Kiln calls / failed / usage errors (exit 2) / retried | %d / %d / %d / %d |" % (agg["kiln_calls"], agg["kiln_errors"], agg["usage_errors"], agg["retries"]),
        "| kiln check findings (exit 1 on a sound file, not counted as errors) | %d |" % agg["check_findings"],
        "| Median turns / wall time per task | %s / %ss |" % (agg["median_turns"], agg["median_wall_s"]),
        "| Tasks using help or gen -search / queries | %d / %d |" % (agg["help_search"]["tasks_using"], agg["help_search"]["queries"]),
        "| Tasks that hit a moved/merged/prefer hint | %d |" % len(agg["tasks_with_hints"]),
        "| Tasks where the agent ran its own scripts (python, node, ...) | %d: %s |" % (len(agg["tasks_with_own_scripts"]), ", ".join(agg["tasks_with_own_scripts"]) or "-"),
        "| Tasks whose shell commands touched /tmp (shared between parallel tasks) | %d: %s |" % (len(agg["tasks_using_tmp"]), ", ".join(agg["tasks_using_tmp"]) or "-"),
        "| Agent cost / judge cost | $%.2f / $%.2f |" % (agg["agent_cost_usd"], agg["judge_cost_usd"]),
        "",
        "| Task | Category | Checks | Judge | Kiln calls | Errors | Help | Turns | Cost | Time |",
        "|---|---|---|---|---|---|---|---|---|---|",
    ]
    for r in sorted(results, key=lambda r: r["id"]):
        passed = sum(c["pass"] for c in r["checks"])
        lines.append(
            "| %s | %s | %d/%d | %s | %d | %d | %d | %s | $%.2f | %ds%s |"
            % (r["id"], r["category"], passed, len(r["checks"]), r["judge"].get("score"), r["kiln"]["calls"], r["kiln"]["errors"], r["kiln"]["help_calls"], r["agent"]["turns"], r["agent"]["cost_usd"] or 0, r["wall_s"], " (timeout)" if r["timed_out"] else "")
        )
    lines += ["", "## Top failing commands", ""]
    lines += ["- `%s` x%d, e.g. `%s`" % (k, v, fail_examples[k].replace("`", "'")) for k, v in agg["top_failing_commands"]] or ["- none"]
    lines += ["", "## Undefined flags tried", ""]
    lines += ["- `%s` x%d" % kv for kv in agg["top_bad_flags"]] or ["- none"]
    lines += ["", "## Moved/merged/prefer hints seen", ""]
    lines += ["- %s: %s" % (k, "; ".join(v)) for k, v in agg["tasks_with_hints"].items()] or ["- none"]
    lines += ["", "## Judge reasons", ""]
    lines += ["- %s (%s): %s" % (r["id"], r["judge"].get("score"), str(r["judge"].get("reasons", "")).replace("\n", " ")) for r in sorted(results, key=lambda r: r["id"])]
    open(os.path.join(run_dir, "summary.md"), "w").write("\n".join(lines) + "\n")
    return agg


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--kiln", required=True, help="kiln binary to test; it also builds the task inputs of a Blender run")
    ap.add_argument("--tool", choices=["kiln", "blender"], default="kiln", help="tool the agent gets")
    ap.add_argument("--compare", action="store_true", help="run every task with kiln and with Blender at the same time and judge the two results blind")
    ap.add_argument("--blender", default=BLENDER, help="Blender 5.x binary of the Blender arm and of a comparison's renders")
    ap.add_argument("--min-free-gb", type=float, default=6.0, help="with Blender: start no task with less free disk space than this")
    ap.add_argument("--tasks", default=os.path.join(HERE, "tasks.json"))
    ap.add_argument("--runs-dir", default=os.path.expanduser("~/worktrees/kiln-agent-eval-runs"))
    ap.add_argument("--run-id", default=None)
    ap.add_argument("--only", default="", help="comma-separated task ids or globs")
    ap.add_argument("--agent", choices=["claude", "codex"], default="claude")
    ap.add_argument("--model", default=None, help="agent model (default: the agent's own default)")
    ap.add_argument("--judge-model", default="sonnet")
    ap.add_argument("--no-judge", action="store_true")
    ap.add_argument("--jobs", type=int, default=None, help="tasks at a time (default 3; 1 with --compare, which runs two agents per task)")
    ap.add_argument("--timeout", type=int, default=900, help="seconds per task")
    ap.add_argument("--max-turns", type=int, default=80)
    ap.add_argument("--max-task-usd", type=float, default=3.0)
    ap.add_argument("--max-run-usd", type=float, default=60.0, help="stop starting tasks once the projected agent cost of the run exceeds this; with --compare, once the next task could take agents and judge over it")
    ap.add_argument("--keep-judge", action="store_true", help="with --rescore, reuse the earlier judge verdicts")
    ap.add_argument("--rescore", default=None, metavar="RUN_ID", help="re-run checks, judge and summary of an existing run without the agent")
    args = ap.parse_args()

    kiln = os.path.abspath(args.kiln)
    args.jobs = args.jobs or (1 if args.compare else 3)
    spec = json.load(open(args.tasks))
    tasks = spec["tasks"]
    if args.only:
        pats = args.only.split(",")
        tasks = [t for t in tasks if any(fnmatch.fnmatch(i, p) for i in (t["id"], t.get("compare", {}).get("id", "")) for p in pats)]
    run_id = args.rescore or args.run_id or datetime.datetime.now().strftime("%Y%m%d-%H%M%S") + "-" + args.agent + ("-compare" if args.compare else "-blender" if args.tool == "blender" else "")
    run_dir = os.path.join(args.runs_dir, run_id)
    os.makedirs(run_dir, exist_ok=True)
    fixdir = os.path.join(run_dir, "_fixtures")
    if args.compare or args.tool == "blender":
        import compare

        compare.run(args, kiln, spec, tasks, run_dir, fixdir)
        return
    bindir = os.path.join(run_dir, "_bin")
    if not args.rescore:
        prepare_bin(bindir, "kiln")
        build_fixtures(kiln, spec["fixtures"], fixdir)
    budget = Budget(len(tasks), args.max_run_usd)
    log("run %s: %d tasks, %d at a time" % (run_dir, len(tasks), args.jobs))
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as pool:
        results = list(pool.map(lambda t: run_task(args, kiln, t, run_dir, bindir, fixdir, budget), tasks))
    agg = summarize(run_dir, results, args)
    log("done: pass %.0f%%, mean judge %s, agent $%.2f, judge $%.2f -> %s" % (100 * agg["pass_rate"], agg["mean_judge"], agg["agent_cost_usd"], agg["judge_cost_usd"], os.path.join(run_dir, "summary.md")))


if __name__ == "__main__":
    main()
