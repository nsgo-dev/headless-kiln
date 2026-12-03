# Changelog

## Unreleased

- The repository layout: the Kiln command line in `apps/kiln`, with CI running `go vet` and `go test` on macOS, Windows and Linux.
- `kiln render`, `kiln frames`, `kiln inspect`, `kiln check` and `kiln schema`: render an NSGo Game scene file on the CPU to a PNG, or an animation to numbered frames with `manifest.json`, a contact sheet, a GIF and, with ffmpeg, an MP4; report the built scene as JSON; check a scene and its animation over every frame. Every command takes `-json` and then writes exactly one JSON document.
- The animation sidecar (`*.anim.yaml`): spins, keyed channels and two-bone IK, posed as a pure function of time.
- Diagnostics with stable codes, the file, line and column, and a fix: scene lints for units, axes, CSG and scaled parents; build failures that skip the object and go on; framing, floating parts and shadow resolution; IK reach, knee flips and loop seams over every frame.
- The pelican example in `apps/kiln/examples/pelican`, an authoring guide in `docs/authoring.md` and a command reference in `docs/cli-reference.md` generated from the command table.
