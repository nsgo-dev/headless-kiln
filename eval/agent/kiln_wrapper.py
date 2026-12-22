#!/usr/bin/env python3
"""Stand-in for the kiln binary during an eval run.

The runner puts this script on the agent's PATH as `kiln`. It runs the real binary (KILN_EVAL_REAL) with the same arguments, passes stdin, stdout and stderr through, and appends one JSON line per call to KILN_EVAL_LOG: the arguments, exit code, wall time and the tails of both streams. The log is what the runner scores the agent's kiln usage from, so it is the same for every agent.
"""

import json
import os
import signal
import subprocess
import sys
import threading
import time

TAIL = 4096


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


def main():
    real = os.environ["KILN_EVAL_REAL"]
    log = os.environ.get("KILN_EVAL_LOG")
    start = time.time()
    child = subprocess.Popen([real] + sys.argv[1:], stdout=subprocess.PIPE, stderr=subprocess.PIPE)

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
