# Architecture

## Layout

| Path | What it holds |
| --- | --- |
| `apps/kiln` | The Kiln command line: a Go module (`github.com/nsgo-dev/kiln-app/apps/kiln`) that depends on NSGo Game (`github.com/nsgo-dev/game`) and NSGo (`github.com/nsgo-dev/nsgo`) at pinned commits, and on `go.yaml.in/yaml/v3` to walk YAML documents for the lints and for placing findings on their keys. |
| `apps/kiln/cmd/kiln` | `main`: `os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))`. |
| `apps/kiln/examples/pelican` | The demo scene, its cutscene, animation files and materials; its tests are in `internal/cli/examples_test.go`. |
| `docs` | [authoring.md](docs/authoring.md), the generated [cli-reference.md](docs/cli-reference.md) and the README's images. |
| `.github/workflows` | CI (`ci.yml`): `go vet` and `go test` of `apps/kiln` on macOS, Windows and Linux for every push to `main` and every pull request. |

## Packages

All under `apps/kiln/internal`. `cli` imports the other five; `scene` and `anim` import `diag` and upstream; `render` imports only upstream; `media` imports only the standard library. There are no cycles, and an interface appears only where a test replaces something (`app.lookPath` for ffmpeg).

| Package | What it does |
| --- | --- |
| `diag` | `Diagnostic`, the one finding every stage reports (severity, stable code, stage, file, line, column, field path, object, frame ranges, message, fix, suggested move), the code constants, `FromLoadErr`, and a fully deterministic `Sort`. |
| `scene` | `Load`: schema (NSGo Game's `SceneSchema`), parse (`sceneformat.ParseWith`), kiln's document and material-file lints, `Resolve` of instanced scenes, the `-camera` override, `scenemodel.BuildWith` (auto-loading `<scene>.lightmaps.yaml` sidecars) with skip-and-retry so one run reports every object that fails, and glTF dropped-content checks. `BakeProbes` bakes unbaked `reflectionProbe` and `lightProbeGrid` objects at the authored pose into a content-addressed disk cache under `<user cache dir>/kiln/probes`. `Inspect` measures the built scene at its current pose: counts, bounds, camera, lights, baked lightmaps, islands of touching parts, and the framing, floating-part and shadow checks. Object ids map to `loaderr` paths, so every finding carries a line. |
| `anim` | Timeline cutscenes: `Load` parses a `*.cutscene.yaml` and the `*.animation.yaml` files it plays with NSGo Game's `cutscene` and `resource` packages, checks every track against the built scene so each problem is a finding on its line, and binds a `cutscene.TimelinePlayer` to the scene in a `Clip`. `Clip.Pose(t)` is the player's `Seek` (plus `Built.SeekTime(t)` for smoke domains), a pure function of time; `Clip.Camera(t)` is the cutscene camera while a camera track holds the view; `SampleGLTFAnimation` samples the clip for `kiln export`. `Sweep` poses every frame on the CPU for the IK, seam and pivot checks and the tracks `inspect -track` and `-motion-path` use. |
| `render` | `Session`: one software device (`gpu.NewSoftwareRendererWithConfig`) and one `scenemodel.Renderer` per scene, rendering frames one after another through direct, HDR `PostTarget` (bloom, SSR, DOF, fog volumes, smoke domains, tone mapping), transparent RGBA, or linear `RGBA16Float` (`-format png16`) paths, with MSAA (1 or 4 samples), integer supersampling, CPU FXAA (`-fxaa`), fog-volume shadow sampling (`-fog-shadow-samples`), diagnostic shading (`-shading`), 360° equirectangular cube-face resampling (`-panorama equirect`), sub-frame motion-blur accumulation (`-motion-blur`/`-shutter`) and the empty-render guard. `PixelHash` / `PixelHash64` serve the manifest; the pixel goldens use NSGo Game's `gametest.AssertGoldenTolerant`. |
| `media` | 8-bit and 16-bit PNG frames, pure-integer motion-path overlays (`DrawMotionPaths`), the GIF (one median-cut palette for the clip, no dithering, only changed rectangles after the first frame), the contact sheet with a built-in 3x5 digit font, `manifest.json`, and the MP4 through an external ffmpeg. Every file is written to a temporary name and renamed into place. |
| `cli` | The command table (`render`, `frames`, `bake`, `export`, `inspect`, `check`, `schema`, `help`), shared flags, offline path-tracer dispatch (`-renderer pathtrace` via `lightbake.RenderCameraImage`), exit codes and the one-JSON-document promise of `-json`. Its tests also generate `docs/cli-reference.md` and run every YAML snippet and command line of the documentation. |

A frame goes through the packages in this order: `scene.Load` builds the scene once (auto-loading any `<scene>.lightmaps.yaml` sidecar), `anim.Load` binds the cutscene to it, `anim.Sweep` optionally collects `-motion-path` trajectories and restores rest pose, `scene.BakeProbes` optionally bakes unbaked reflection/light probes at rest pose, then for each frame n `Clip.Pose((n-1)/fps)` sets the animated objects (or N sub-frame poses under `-motion-blur`), `Session` renders through the cutscene camera when a camera track holds the view and through the scene's active camera otherwise (or `lightbake.RenderCameraImage` under `-renderer pathtrace`), `media.DrawMotionPaths` draws any overlay at output resolution, and `media` writes the PNG and its manifest entry. The scene is built once per command; the player rebuilds only the nodes it moves.

## Rendering

Kiln renders without a window or GPU through NSGo's pure-Go software GPU device (`gpu.NewSoftwareRenderer`), drawing scenes that NSGo Game builds from scene files (`scenemodel.BuildWith`, `scenemodel.NewRenderer`), or through NSGo Game's CPU path tracer (`lightbake.RenderCameraImage`) under `-renderer pathtrace`. Although NSGo Game now offers `scenemodel.NewImageRenderer`, Kiln keeps its own `render.Session` to drive `scenemodel.Renderer` directly for 16-bit linear `RGBA16Float` output (`-format png16`), transparent RGBA backgrounds (`-transparent`), CPU FXAA, 6-face panorama resampling, fog-volume shadow-sample tuning and per-frame empty-render/culling stats.

The software device rasterizes each draw on every core since [nsgo-dev/nsgo#3076](https://github.com/nsgo-dev/nsgo/pull/3076), which fixed [nsgo-dev/nsgo#3067](https://github.com/nsgo-dev/nsgo/issues/3067), so a single frame already uses the whole machine and `kiln frames` renders frames one after another rather than in parallel. A frame costs about 8 us per pixel on 12 cores.

Pixels are exact within one architecture (GOARCH) and differ slightly across architectures, because arm64 fuses multiply-adds that amd64 rounds separately, as NSGo documents for the software device ([nsgo-dev/nsgo#3103](https://github.com/nsgo-dev/nsgo/pull/3103)); `manifest.json` and `render -json` record `goarch` for that reason. The tests therefore hold poses to 1e-4 everywhere, keep pixel goldens tiny (at most 64x36) and compare them with a tolerance (`gametest.AssertGoldenTolerant`, each channel within 3, at most 0.5% of pixels off), and check exact pixels only within one run: the same frame twice, a recycled device, and `-only` against the whole clip.

## Upstream workarounds

| Upstream gap | Kiln's workaround |
| --- | --- |
| `scenemodel.ImageRenderer` does not expose 16-bit linear `RGBA16Float` readback, transparent background passes, CPU FXAA, or per-frame culling stats needed for `empty-render` and `inspect -render`. | `render.Session` drives the software GPU and `scenemodel.Renderer` itself over one built scene. |
| A light's `shadow.softness` and `shadow.cascades` are not read ([nsgo-dev/nsgo-game#3084](https://github.com/nsgo-dev/nsgo-game/issues/3084)). | The `unrendered-field` lint flags softness and cascades. |
| `scenemodel.Build` names the object it was building only in its message, not as a field path. Model, material and CSG errors carry a `sceneformat.FieldError` to the field at fault ([nsgo-dev/nsgo-game#3146](https://github.com/nsgo-dev/nsgo-game/issues/3146)). | `scene.Load` reads the object id from the error's pinned prefix (`scenemodel: layer %q object %q: `, held by a test), follows a `FieldError`'s path to the object and field (for an error without one it still parses the file a material or model error names), places the finding on its line, removes the object and builds again. |
| `Built.CSGColliders` are baked in world space at build time and go stale when nodes move. | `scene.Inspect` recomputes world bounds at the current pose and never reads them. |
