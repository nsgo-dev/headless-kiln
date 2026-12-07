# Kiln

**English** | [简体中文](README.zh-CN.md)

Headless 3D modeling, rendering and animation for agents, built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game).

![A pelican pedalling a bicycle, rendered by kiln](docs/images/pelican.gif)

An agent writes a scene as an NSGo Game scene file and its motion as an NSGo Game timeline cutscene with the animation files it plays. Kiln renders them to PNG frames, a GIF or an MP4 on the CPU, with no window or GPU, and reports what it built and what looks wrong, with the file, line and a suggested fix, so the agent can render, look and fix in a loop.

## Commands

- `kiln check` loads the scene and the cutscene, poses every frame on the CPU, and prints every finding: wrong units, parts that float or fall outside the view, IK targets out of reach, a loop that does not close. It exits 1 on any error.
- `kiln inspect` reports what was built as JSON: counts, bounds, the camera, lights, baked lightmaps, groups of touching parts, IK reach over the clip and the world path of any object you track.
- `kiln render` renders one still, posed at any time or frame of the animation, with optional FXAA, transparent or 16-bit PNG output, motion blur, 360° equirectangular panorama, motion-path overlays, diagnostic shading passes (`lit`, `unlit`, `depth`, `normal`, `id`) or offline CPU path tracing.
- `kiln frames` renders the animation's frames with a contact sheet and a manifest of pixel hashes, and optionally a GIF and, with ffmpeg, an MP4.
- `kiln bake` bakes static lightmaps and light probes to `<scene>.lightmaps.yaml` beside the scene, which `render`, `frames`, `inspect` and `check` load automatically.
- `kiln export` exports a built 3D scene (and optional timeline cutscene) to a binary glTF 2.0 (`.glb`) file.
- `kiln schema` prints the JSON Schema of the scene format.

Every command takes `-json` and then writes exactly one JSON document to stdout, also on failure.

## Install

Kiln is a Go program; it needs the Go version in `apps/kiln/go.mod`. From a clone of this repository:

```sh
cd apps/kiln
go install ./cmd/kiln
```

## Try it

From `apps/kiln`, on the example above:

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

`check` and `inspect` take well under a second. Rendering uses every core and costs about 8 us per pixel on 12 cores: a 960x540 frame takes about 4 s, a 480x270 frame about 1 s, `-msaa 4` smooths edges for about 15% more, and `-ss 2` (2x supersampling) costs four times as much. The same scene, time and size give exactly the same pixels on every machine of one architecture; `manifest.json` records the architecture and a hash of each frame.

## Documentation

- [Authoring scenes for kiln](docs/authoring.md): units and axes, pivots, CSG, animation with timeline cutscenes, determinism and every diagnostic code.
- [Command reference](docs/cli-reference.md): every command and flag.
- [The pelican example](apps/kiln/examples/pelican/README.md): how the demo is built.
- [Architecture](ARCHITECTURE.md): the packages and the upstream workarounds.

## Development

The command line is the Go module in `apps/kiln`:

```sh
cd apps/kiln
go vet ./...
go test ./...
```

After changing a command or flag, regenerate the command reference with `go test ./internal/cli -run TestReference -update`.
