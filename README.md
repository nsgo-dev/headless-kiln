# Kiln

**English** | [简体中文](README.zh-CN.md)

Headless 3D modeling, rendering and animation for agents, built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game).

![A pelican pedalling a bicycle, rendered by kiln](docs/images/pelican.gif)

An agent writes a scene as an NSGo Game scene file and its motion as an NSGo Game timeline cutscene with the animation files it plays. Kiln renders them to PNG frames, a GIF or an MP4 on the CPU, with no window or GPU, and reports what it built and what looks wrong, with the file, line and a suggested fix, so the agent can render, look and fix in a loop.

## Commands

- `kiln init` scaffolds a game asset project: a ready-to-render `character`, `prop` or `scene` template with materials (and looping animations for `character`), or a `sculpt` template holding a `*.sculpt.yaml` for `kiln sculpt`.
- `kiln check` loads the scene and the cutscene, poses every frame on the CPU, and prints every finding: wrong units, parts that float or fall outside the view, IK targets out of reach, a loop that does not close, plus optional game-asset budget gates (`-budget mobile|desktop|hero`, `-max-tris`, `-max-materials`, `-max-bones`, `-require-uv`, `-require-watertight`, `-require-grounded`). It exits 1 on any error.
- `kiln inspect` reports what was built as JSON: counts (vertices, triangles, skins), bounds, the camera, lights, baked lightmaps, groups of touching parts, pixel raycast picks (`-pick`), object distance measurements (`-measure`), skins with their joints and weight checks (`-skins`), mesh topology & 3D-printability audits (`-topology`), visibility filters (`-isolate`/`-hide`), IK reach, root motion and peak track speeds.
- `kiln render` renders one still (or every camera via `-all-cameras`), posed at any time or frame of the animation, with optional FXAA, color management overrides (`-exposure`, `-tonemap`, `-gamma`, `falsecolor`), render regions (`-region`), multi-pass AOVs (`-passes` including `ao`, packed into single-file multi-layer OpenEXR under `-format exr`), transparent/16-bit PNG, backdrop compositing (`-bg-color`, `-bg-image`), linear HDR/OpenEXR output, clay/face-orientation/UV-checker/MatCap/AO shading, viewport overlays (`-wireframe`, `-grid`, `-bounds`, `-skeleton`, `-gizmos`, `-guides`, `-stamp`), visibility overrides (`-isolate`, `-hide`), 3-point studio lookdev lighting (`-studio`), stereoscopic 3D (`-stereo`), free orbit/look-at/focal-length cameras (`-orbit`, `-cam-pos`, `-look-at`, `-focal-length`), motion blur, 360° equirectangular panorama, motion-path overlays, standard viewpoints (`-view`, `-frame-object`), or offline CPU path tracing with edge-stopping denoising (`-denoise`).
- `kiln frames` renders the animation's frames with a contact sheet and a manifest of pixel hashes, and optionally a GIF and, with ffmpeg, an MP4.
- `kiln views` renders a labelled multi-angle turnaround sheet (`front`, `right`, `back`, `left`, `top`, `iso`) of a scene or target object.
- `kiln turntable` orbits a camera 360° around a scene or target object into frames, a contact sheet, `manifest.json` and optional looping GIF or MP4 without a cutscene.
- `kiln sprite` bakes a static or animated 3D asset from 1/2/4/8/16 evenly spaced directions into a transparent spritesheet PNG and engine-ready JSON atlas (with frame rects, ground-anchor pivots and alpha trim boxes).
- `kiln material` renders a standalone Blender-style shader ball preview (`sphere`, `box`, `torus`, `cylinder`, `capsule`, `plane`) of any `*.material.yaml` under 3-point studio lighting.
- `kiln batch` runs a YAML render queue across cameras, viewpoints, shading modes, lighting overrides or poses while reusing loaded scenes.
- `kiln bake` bakes static lightmaps and light probes to `<scene>.lightmaps.yaml` beside the scene, which `render`, `frames`, `inspect` and `check` load automatically.
- `kiln import` imports external `.glb`, `.gltf`, `.obj` or `.stl` models into a ready-to-render `*.scene.yaml` with auto-framing, grounding, scale normalization and optional preview render.
- `kiln mesh` applies geometry modifiers (Loop subdivision, QEM decimation, one-click `-lods` chains with `lods.json`, `-mirror`, Taubin `-smooth`, `-taper`, `-twist`, `-bend`, auto-UV unwrapping, center, ground, scale normalization) and exports to `.glb`, keeping skins, vertex colours and PBR maps, or to `.obj` or `.stl`, warning about what those drop.
- `kiln sculpt` extracts a watertight organic 3D mesh from a declarative SDF/metaball smooth-blend `*.sculpt.yaml` file ([format](docs/authoring.md); with rotatable primitives, swept spline tubes and flat ribbons, also written as one line with a thickness profile and lens or ellipse cross-sections for crisp leaves, feathers, horns and blades, blend groups that fold parts into their own smooth field or extract them as separate shells at their own resolution, so layered thin parts stay distinct surfaces, per-primitive materials and smoothly blended colours with crisp colour edges independent of the shape blend, baked per texel into a base-colour texture (by default for skinned meshes), paint primitives that colour the surface inside a shape without moving it, surface snapping that roots primitives and tube points on, or floats them a set distance off, the blended solid built before them, patterned repeats that expand one primitive into a graded, fanned and colour-fading row of copies, nested local frames that let a limb, wing or wheel be written in its own coordinates and named poses that turn them, sharp primitives whose creases and corners stay crisp, surface detail layers of fbm, ridged or stripe patterns, optionally masked to a region, that move the meshed surface or are baked per texel into a tangent-space normal map, optional bones with smooth automatic weights for a skinned `.glb` that cutscenes can pose, detail down to millimetres at resolutions up to 1024 with a triangle budget, optional smoothing, decimation, auto-UV unwrapping, grounding and a MatCap preview that draws the normal map) and exports to `.glb`, `.obj` or `.stl`.
- `kiln export` exports a built 3D scene (all objects or `-only` selection, rest pose or `-t`/`-frame` posed, glTF skins & full PBR maps, and multiple named `-anim name=file.cutscene.yaml` clips) to `.glb`, `.obj` or binary `.stl`.
- `kiln uv` exports a 2D `[0,1]` UV wireframe layout PNG and audits UV coverage, overlaps, out-of-bounds and zero-area UV triangles.
- `kiln scopes` measures image exposure, luminance percentiles, highlight/black clipping, saturation and dynamic range for PNG, EXR and HDR images, with an optional RGB/luminance histogram chart.
- `kiln diff` compares two PNG renders pixel-by-pixel with metrics (`MAE`, `PSNR`, diff bounding box) and an optional labelled `A | B | DIFF` visual heatmap.
- `kiln compare` measures a scene or sculpt against orthographic reference images declared in a `*.reference.yaml` file ([format](docs/authoring.md)): at the reference's own scale and anchor, without auto-framing, it reports each view's IoU, area, extents, per-edge overshoot in metres and the over and under regions with their depth and the scene object or sculpt primitives they belong to, and writes a labelled overlay sheet.
- `kiln fit` fits the numbers of a sculpt you name (positions, radii, sizes, rotations, tube points), each within a range you give, to the silhouettes of the same reference file by a deterministic bounded search, writes them back into a copy of the file with every other byte kept, and reports the patch with each view's IoU before and after.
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

`check` and `inspect` take well under a second. Rendering uses every core, and a frame costs as much for the triangles it draws as for its pixels: the demo pelican, 16,000 triangles, takes a few seconds at 480x270, and a scene of sculpted meshes totalling 540,000 triangles about a minute, so give a sculpt a `triangles` budget before rendering it often. `-msaa 4` smooths edges for about 15% more, and `-ss 2` (2x supersampling) costs four times as much. The same scene, time and size give exactly the same pixels on every machine of one architecture; `manifest.json` records the architecture and a hash of each frame.

## Go Library

External Go applications can embed Kiln's headless 3D renderer directly by importing `github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln`:

```go
sc, ds, err := kiln.LoadModel("model.glb", kiln.ModelOptions{NormalizeSize: 2.0, StudioLighting: true})
// Or load a scene from disk / fs.FS:
// sc, ds, err := kiln.LoadScene("scene.yaml", kiln.SceneOptions{BakeProbes: true})
// cs, cds, err := kiln.LoadCutscene("clip.cutscene.yaml", sc, kiln.CutsceneOptions{FPS: 24, Loop: true})

sess, err := kiln.NewSession(sc, kiln.SessionOptions{
    Width:       640,
    Height:      360,
    Transparent: true, // alpha-premultiplied *image.RGBA with alpha-0 background
    MSAA:        4,
})
defer sess.Close()

bounds, _, _ := sc.Bounds("")
cam := kiln.OrbitCamera(bounds, 35, 20, 0, 40, 640.0/360.0)
img, stats, err := sess.Render(cam)
```

`pkg/kiln` never writes to `os.Stdout`/`os.Stderr` or calls `os.Exit`, returns structured `[]kiln.Diagnostic` findings, and keeps rendering deterministic across repeated or out-of-order `Cutscene.Seek(t)` calls.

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
