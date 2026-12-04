# Changelog

## Unreleased

- The repository layout: the Kiln command line in `apps/kiln`, with CI running `go vet` and `go test` on macOS, Windows and Linux.
- `kiln render`, `kiln frames`, `kiln inspect`, `kiln check` and `kiln schema`: render an NSGo Game scene file on the CPU to a PNG, or an animation to numbered frames with `manifest.json`, a contact sheet, a GIF and, with ffmpeg, an MP4; report the built scene as JSON; check a scene and its animation over every frame. Every command takes `-json` and then writes exactly one JSON document.
- The animation sidecar (`*.anim.yaml`): spins, keyed channels and two-bone IK, posed as a pure function of time.
- Diagnostics with stable codes, the file, line and column, and a fix: scene lints for units, axes, CSG and scaled parents; build failures that skip the object and go on; framing, floating parts and shadow resolution; IK reach, knee flips and loop seams over every frame.
- `-msaa` for `render`, `frames` and `inspect`: 4 samples smooth edges about as well as `-ss 2` for about 15% more time than one, and the default follows the scene's `environment.antialiasing`; `render -json`, `inspect -render` and `manifest.json` record the count as `msaa`.
- A long `kiln frames` run keeps one software device instead of replacing it every 16 frames, now that the device no longer keeps every submitted frame.
- NSGo Game now refuses `csg` together with other geometry and a spin profile left of its axis when the scene loads, so those are `parse` errors on their line and the `csg-mesh-conflict` and `spin-negative-x` lints are gone; a CSG primitive outside a combiner is valid, so `csg-standalone` is gone too. A CSG build error is placed on the field NSGo Game reports, such as a child's `csg.op`, instead of being read from its message. `environment.antialiasing` is reported as not drawn only for `fxaa`, and `csg-disjoint-union` measures a cylinder or cone with a `topRadius` by its wider end.
- Islands and `floating-part` measure parts by their convex hulls with NSGo Game's `physics3d.ClosestPoints`, so a part whose bounds overlap another's but which does not touch it floats, and the suggested move is the shortest one in any direction rather than along the axes.
- The pelican example in `apps/kiln/examples/pelican`, an authoring guide in `docs/authoring.md` and a command reference in `docs/cli-reference.md` generated from the command table.
