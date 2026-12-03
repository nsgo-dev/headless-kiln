# Architecture

## Layout

| Path | What it holds |
| --- | --- |
| `apps/kiln` | The Kiln command line: a Go module (`github.com/nsgo-dev/kiln-app/apps/kiln`) that depends on NSGo Game (`github.com/nsgo-dev/game`) and NSGo (`github.com/nsgo-dev/nsgo`) at pinned commits, and on `go.yaml.in/yaml/v3` for the animation sidecar. |
| `apps/kiln/cmd/kiln` | `main`: `os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))`. |
| `apps/kiln/examples/pelican` | The demo scene, its sidecar and materials; its tests are in `internal/cli/examples_test.go`. |
| `docs` | [authoring.md](docs/authoring.md), the generated [cli-reference.md](docs/cli-reference.md) and the README's images. |
| `.github/workflows` | CI (`ci.yml`): `go vet` and `go test` of `apps/kiln` on macOS, Windows and Linux for every push to `main` and every pull request. |

## Packages

All under `apps/kiln/internal`. `cli` imports the other five; `scene` and `anim` import `diag` and upstream; `render` imports only upstream; `media` imports only the standard library. There are no cycles, and an interface appears only where a test replaces something (`app.lookPath` for ffmpeg).

| Package | What it does |
| --- | --- |
| `diag` | `Diagnostic`, the one finding every stage reports (severity, stable code, stage, file, line, column, field path, object, frame ranges, message, fix, suggested move), the code constants, `FromLoadErr`, and a fully deterministic `Sort`. |
| `scene` | `Load`: schema (NSGo Game's `SceneSchema`), parse (`sceneformat.ParseWith`), kiln's document lints, `Resolve` of instanced scenes, the `-camera` override, and `scenemodel.Build` with skip-and-retry so one run reports every object that fails. `Inspect` measures the built scene at its current pose: counts, bounds, camera, lights, islands of touching parts, and the framing, floating-part and shadow checks. Object ids map to `loaderr` paths, so every finding carries a line. |
| `anim` | The `*.anim.yaml` sidecar: a strict decode (`Parse`), validation against the scene (`Compile` into a `Rig`), `Rig.Pose(t)`, a pure function of time that rebuilds every animated node from its rest pose (spins, keyed channels, then two-bone IK), and `Sweep`, which poses every frame on the CPU for the IK, seam and pivot checks and the tracks `inspect -track` reports. |
| `render` | `Session`: one `gpu.NewSoftwareRenderer` and one `scenemodel.Renderer` per scene, rendering frames one after another through `PrepareScene` and `RecordScene`, with integer supersampling, the empty-render guard and a new device every 16 frames. `Compare` and `PixelHash` serve the goldens and the manifest. |
| `media` | PNG frames, the GIF (one median-cut palette for the clip, no dithering, only changed rectangles after the first frame), the contact sheet with a built-in 3x5 digit font, `manifest.json`, and the MP4 through an external ffmpeg. Every file is written to a temporary name and renamed into place. |
| `cli` | The command table (`render`, `frames`, `inspect`, `check`, `schema`, `help`), shared flags, exit codes and the one-JSON-document promise of `-json`. Its tests also generate `docs/cli-reference.md` and run every YAML snippet and command line of the documentation. |

A frame goes through the packages in this order: `scene.Load` builds the scene once, `anim.Compile` records each animated node's rest pose, then for each frame n `Rig.Pose((n-1)/fps)` writes the nodes' local transforms, `Session.Frame` renders through the scene's active camera, and `media` writes the PNG and its manifest entry. The scene is built once per command; only `Node.Local` changes between frames.

## Rendering

Kiln renders without a window or GPU through NSGo's pure-Go software GPU device (`gpu.NewSoftwareRenderer`), drawing scenes that NSGo Game builds from scene files (`scenemodel.Build`, `scenemodel.NewRenderer`). Upstream does not offer this as a command yet: [nsgo-dev/nsgo-game#3075](https://github.com/nsgo-dev/nsgo-game/issues/3075) proposes `game render`, and Kiln keeps its own render path until it lands.

The software device rasterizes each draw on every core since [nsgo-dev/nsgo#3076](https://github.com/nsgo-dev/nsgo/pull/3076), the pinned NSGo commit, which fixed [nsgo-dev/nsgo#3067](https://github.com/nsgo-dev/nsgo/issues/3067), so a single frame already uses the whole machine and `kiln frames` renders frames one after another rather than in parallel. A frame costs about 8 us per pixel on 12 cores.

Pixels are exact within one architecture (GOARCH) and differ slightly across architectures, because arm64 fuses multiply-adds that amd64 rounds separately. The tests therefore hold poses to 1e-4 everywhere, keep pixel goldens tiny (at most 64x36) and compare them with a tolerance (each channel within 3, at most 0.5% of pixels off), and check exact pixels only within one run: the same frame twice, a recycled device, and `-only` against the whole clip.

## Upstream workarounds

| Upstream gap | Kiln's workaround |
| --- | --- |
| No headless render command ([nsgo-dev/nsgo-game#3075](https://github.com/nsgo-dev/nsgo-game/issues/3075)). | `render.Session` drives the software GPU and `scenemodel.Renderer` itself. |
| The software device keeps every submitted frame and debug event, so memory grows with each frame ([nsgo-dev/nsgo#3084](https://github.com/nsgo-dev/nsgo/issues/3084)). | `Session` closes and recreates the device every 16 frames, keeping the built scene. |
| The software device is documented as deterministic without saying that holds only within one GOARCH ([nsgo-dev/nsgo#3085](https://github.com/nsgo-dev/nsgo/issues/3085)). | `manifest.json` and `render -json` record `goarch`; goldens follow the policy above. |
| `scenemodel.RendererOptions` has no sample count, and a pipeline drawn into a multisampled pass is dropped with `LastError` still nil ([nsgo-dev/nsgo-game#3083](https://github.com/nsgo-dev/nsgo-game/issues/3083), [nsgo-dev/nsgo#3086](https://github.com/nsgo-dev/nsgo/issues/3086)). | Integer supersampling (`-ss`) instead of MSAA, and the empty-render guard: a frame with no visible items, or with every pixel the clear color, is an error. |
| The directional shadow map is fixed at 512 px over the whole scene's bounds, and the scene's light shadow settings are not read ([nsgo-dev/nsgo-game#3084](https://github.com/nsgo-dev/nsgo-game/issues/3084)), and the fitted shadow width is not exported ([nsgo-dev/nsgo-game#3100](https://github.com/nsgo-dev/nsgo-game/issues/3100)). | The `coarse-shadow` check and the `unrendered-field` lint. |
| In a 3D cutscene timeline, animation tracks are never evaluated, and `move3d` keys position and yaw only ([nsgo-dev/nsgo-game#3085](https://github.com/nsgo-dev/nsgo-game/issues/3085), [nsgo-dev/nsgo-game#3086](https://github.com/nsgo-dev/nsgo-game/issues/3086)). | Kiln's own animation sidecar and `Rig`. |
| `game check` rejects a CSG primitive outside a combiner, which `sceneformat.Validate` accepts and `scenemodel.Build` renders ([nsgo-dev/nsgo-game#3087](https://github.com/nsgo-dev/nsgo-game/issues/3087)). | The one-child union convention and the `csg-standalone` lint. |
| A combiner's first child's op is ignored silently, and `csg` together with `mesh` passes validation while the mesh is dropped ([nsgo-dev/nsgo-game#3088](https://github.com/nsgo-dev/nsgo-game/issues/3088), [nsgo-dev/nsgo-game#3089](https://github.com/nsgo-dev/nsgo-game/issues/3089)). | The `csg-first-op-ignored` and `csg-mesh-conflict` lints. |
| Some CSG rules (spin points at x ≥ 0, valid polygons) are checked only at build time, and build errors are plain strings without a position ([nsgo-dev/nsgo-game#3090](https://github.com/nsgo-dev/nsgo-game/issues/3090)). | `spin-negative-x` and `polygon-winding` lint before the build; `scene.Load` reads the object id from the error's pinned prefix (`scenemodel: layer %q object %q: `, held by a test), places it on its line, removes the object and builds again. |
| `Built.CSGColliders` are baked in world space at build time and go stale when nodes move. | `scene.Inspect` recomputes world bounds at the current pose and never reads them. |
| The MCP 3D node and camera serialization is unexported, and `physics3d` has no closest-points query for separated shapes ([nsgo-dev/nsgo-game#3092](https://github.com/nsgo-dev/nsgo-game/issues/3092), [nsgo-dev/nsgo-game#3094](https://github.com/nsgo-dev/nsgo-game/issues/3094)). | `scene.Inspect` walks the nodes itself, and islands come from bounding boxes grown by 1 mm. |
| `gametest` has no tolerance-based golden assertion ([nsgo-dev/nsgo-game#3097](https://github.com/nsgo-dev/nsgo-game/issues/3097)). | `render.Compare`, with the same policy as NSGo Game's own 3D goldens. |
| A CSG boolean with a convex solid of more than about 256 faces, including the default sphere, fails with a complexity limit ([nsgo-dev/nsgo-game#3098](https://github.com/nsgo-dev/nsgo-game/issues/3098)). | The pelican keeps spheres in booleans at 16x8; the build failure is reported as `csg-failed` on its line and the rest of the scene still builds. |
| `loaderr` names the last value on a line, not the key, for YAML unknown-field and type errors ([nsgo-dev/nsgo-game#3099](https://github.com/nsgo-dev/nsgo-game/issues/3099)). | The anim decoder re-walks the YAML and places the finding on the key named in the error. |
