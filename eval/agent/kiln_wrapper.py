#!/usr/bin/env python3
"""Stand-in for the tested binary during an eval run.

The runner puts this script on the agent's PATH as `kiln` or, in the Blender arm, as `blender`. It runs the real binary (TOOL_EVAL_REAL) with the same arguments, passes stdin, stdout and stderr through, and appends one JSON line per call to TOOL_EVAL_LOG: the arguments, exit code, wall time and the tails of both streams. The log is what the runner scores the agent's use of the tool from, so it is the same for every agent. As `blender` it first adds the flags of a headless, clean start when they are absent. TOOL_EVAL_LOG with .pids appended lists the processes started, so the runner can stop those that outlive the agent.
"""

import json
import os
import signal
import subprocess
import sys
import threading
import time

TAIL = 4096
BLENDER_FLAGS = (("-b", "--background"), ("--factory-startup",), ("--disable-autoexec", "-Y"))


def pump(src, dst, keep):
    while True:
        chunk = src.read1(65536) if hasattr(src, "read1") else src.read(65536)
        if not chunk:
            break
        dst.write(chunk)
        dst.flush()
        keep.append(chunk)
        total = sum(len(c) for c in keep)
        while keep and total - len(keep[0]) >= TAIL:
            total -= len(keep.pop(0))


def tail(chunks):
    data = b"".join(chunks)[-TAIL:]
    return data.decode("utf-8", "replace")


def with_defaults(argv):
    """Blender's arguments with -b --factory-startup --disable-autoexec put in front where the caller left them out."""
    own = argv[: argv.index("--")] if "--" in argv else argv
    return [names[0] for names in BLENDER_FLAGS if not any(n in own for n in names)] + argv


def main():
    real = os.environ["TOOL_EVAL_REAL"]
    log = os.environ.get("TOOL_EVAL_LOG")
    argv = with_defaults(sys.argv[1:]) if os.path.basename(sys.argv[0]) == "blender" else sys.argv[1:]
    start = time.time()
    child = subprocess.Popen([real] + argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if log:
        with open(log + ".pids", "a", encoding="utf-8") as f:
            f.write("%d\n" % child.pid)

    def forward(signum, _frame):
        child.send_signal(signum)

    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        signal.signal(sig, forward)
    out, err = [], []
    threads = [
        threading.Thread(target=pump, args=(child.stdout, sys.stdout.buffer, out)),
        threading.Thread(target=pump, args=(child.stderr, sys.stderr.buffer, err)),
    ]
    for t in threads:
        t.start()
    rc = child.wait()
    for t in threads:
        t.join()
    if log:
        entry = {
            "t": round(start, 3),
            "secs": round(time.time() - start, 3),
            "cwd": os.getcwd(),
            "argv": sys.argv[1:],
            "rc": rc,
            "stdout_tail": tail(out),
            "stderr_tail": tail(err),
        }
        with open(log, "a", encoding="utf-8") as f:
            f.write(json.dumps(entry) + "\n")
    sys.exit(rc if rc >= 0 else 128 - rc)


if __name__ == "__main__":
    main()
