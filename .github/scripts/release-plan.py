#!/usr/bin/env python3
"""Plans a Kiln release from the changelog.d fragments in the working tree.

Usage: release-plan.py <bump> <version> <out-dir>

bump is auto, patch, minor or major; version, when not empty, is the exact X.Y.Z to release and overrides bump. The script reads every changelog.d/*.md fragment, merges their sections in Keep a Changelog order, and picks the next version above the highest vX.Y.Z tag: with bump auto, minor when the fragments add, change, deprecate or remove anything and patch when they only fix, or, from 1.0.0 on, major when they remove something. It writes into out-dir:

- version: the version without the leading v, or nothing when there are no fragments;
- fragments: the fragment paths released, one per line;
- notes.md: the release notes.

It fails on a fragment with no section heading, a section Keep a Changelog does not define, or text outside a bullet, so a malformed fragment stops the release instead of vanishing from the notes.
"""

import pathlib
import re
import subprocess
import sys

SECTIONS = ["Added", "Changed", "Deprecated", "Removed", "Fixed", "Security"]
# GitHub refuses release bodies above 125000 characters.
MAX_BODY = 120000


def fail(msg):
    print(f"release-plan: {msg}", file=sys.stderr)
    sys.exit(1)


def parse_fragment(path):
    sections = {}
    current = None
    for n, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if not line.strip():
            continue
        m = re.fullmatch(r"### (\w+)\s*", line)
        if m:
            current = m.group(1)
            if current not in SECTIONS:
                fail(f"{path}:{n}: unknown section {current!r}, want one of {', '.join(SECTIONS)}")
            sections.setdefault(current, [])
            continue
        if current is None:
            fail(f"{path}:{n}: text before the first ### section heading")
        if line.startswith("- "):
            sections[current].append(line)
        elif line.startswith((" ", "\t")) and sections[current]:
            # A wrapped bullet: keep it on the bullet's line.
            sections[current][-1] += " " + line.strip()
        else:
            fail(f"{path}:{n}: text outside a bullet")
    if not any(sections.values()):
        fail(f"{path}: no bullets")
    return sections


def latest_version():
    tags = subprocess.run(["git", "tag", "--list", "v[0-9]*"], check=True, capture_output=True, text=True).stdout.split()
    versions = []
    for t in tags:
        m = re.fullmatch(r"v(\d+)\.(\d+)\.(\d+)", t)
        if m:
            versions.append(tuple(int(x) for x in m.groups()))
    return max(versions, default=(0, 0, 0))


def main():
    if len(sys.argv) != 4:
        fail("usage: release-plan.py <bump> <version> <out-dir>")
    bump, explicit, out = sys.argv[1], sys.argv[2].strip().removeprefix("v"), pathlib.Path(sys.argv[3])
    out.mkdir(parents=True, exist_ok=True)

    paths = sorted(p for p in pathlib.Path("changelog.d").glob("*.md") if p.name != "README.md")
    merged = {s: [] for s in SECTIONS}
    for p in paths:
        for s, bullets in parse_fragment(p).items():
            merged[s].extend(bullets)
    if not paths:
        (out / "version").write_text("")
        (out / "fragments").write_text("")
        (out / "notes.md").write_text("")
        print("No changelog.d fragments: nothing to release.")
        return

    current = latest_version()
    if explicit:
        if not re.fullmatch(r"\d+\.\d+\.\d+", explicit):
            fail(f"version {explicit!r} is not X.Y.Z")
        new = tuple(int(x) for x in explicit.split("."))
        if new <= current:
            fail(f"version {explicit} is not above the latest release v{'.'.join(map(str, current))}")
    else:
        if bump == "auto":
            if current[0] >= 1 and merged["Removed"]:
                bump = "major"
            elif merged["Added"] or merged["Changed"] or merged["Deprecated"] or merged["Removed"]:
                bump = "minor"
            else:
                bump = "patch"
        major, minor, patch = current
        if bump == "major":
            new = (major + 1, 0, 0)
        elif bump == "minor":
            new = (major, minor + 1, 0)
        elif bump == "patch":
            new = (major, minor, patch + 1)
        else:
            fail(f"bump {bump!r} is not auto, patch, minor or major")
    version = ".".join(map(str, new))

    body = [
        "## Install",
        "",
        "Download `kiln` for your system below. `kiln-preview`, the desktop viewer `kiln preview` opens, is a separate archive: unpack it next to `kiln` or onto your `PATH`. `checksums.txt` lists their SHA-256 sums. Or install `kiln` with Go:",
        "",
        "```sh",
        f"go install github.com/nsgo-dev/headless-kiln/apps/kiln/cmd/kiln@v{version}",
        "```",
        "",
        "Then run `kiln skill -install claude,codex` so the agent skill matches the binary.",
        "",
    ]
    for s in SECTIONS:
        if merged[s]:
            body += [f"## {s}", "", *merged[s], ""]
    notes = "\n".join(body)
    if len(notes) > MAX_BODY:
        # The full notes still ship as an asset; the body keeps the install section and points at them.
        (out / "RELEASE-NOTES.md").write_text(notes)
        notes = "\n".join(body[:10]) + "\n## Changes\n\nThis release's notes are longer than a GitHub Release allows: see `RELEASE-NOTES.md` among the assets.\n"

    (out / "version").write_text(version)
    (out / "fragments").write_text("".join(f"{p}\n" for p in paths))
    (out / "notes.md").write_text(notes)
    counts = ", ".join(f"{len(merged[s])} {s.lower()}" for s in SECTIONS if merged[s])
    print(f"v{version} from {len(paths)} fragments ({counts}), after v{'.'.join(map(str, current))}")


if __name__ == "__main__":
    main()
