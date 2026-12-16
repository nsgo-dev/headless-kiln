# Kiln architecture

Kiln is a headless 3D modeling, rendering and animation CLI and Go library built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game) and [NSGo](https://github.com/nsgo-dev/nsgo). It loads NSGo Game scenes and cutscenes, builds procedural SDF sculpts, renders frames on the CPU without a window or GPU, and emits line-accurate diagnostics so agents can iterate in a closed loop.

## Code map

| Path | Responsibility |
| --- | --- |
| `apps/kiln/cmd/kiln` | CLI entry point: `pkg/kilncli.Main` and the hardware GPU backend. |
| `apps/kiln/pkg/kilncli` | Public entry to the CLI for programs that link Kiln and serve as `kiln` themselves: `Run` in-process, `Main`/`Dispatch` owning the process with kiln's GC target, `Link` keeping a `kiln` entry for agents' `PATH`, and `Skill`. |
| `apps/kiln/skills` | Agent skills embedded in the binary, printed by `kiln skill` and returned by `kilncli.Skill`. |
| `apps/kiln/pkg/kiln` | Public Go library facade wrapping `author`, `diag`, `scene`, `anim`, `render` and `spritesheet` to check, describe, build (with draft quality, cancellation, `fs.FS` confinement and bounded caching), animate and render assets in-process. |
| `apps/kiln/pkg/modelview` | Public embeddable NSGo UI 3D model component and windowless still renderer (`RenderStill`/`RenderSceneStill`) over `pkg/kiln`, with transparent compositing, still-at-rest / live-on-interaction transitions, background draft-to-full builds and off-thread CPU fallback. |
| `apps/kiln/pkg/previewipc` | Standard-library-only protocol and per-user endpoint shared by `kiln preview` and `kiln-preview`: open requests, the Unix socket or Windows loopback port, and the lock that keeps one server. |
| `apps/kiln/internal/formspec` | Standard-library-only descriptions of the `*.cad.yaml`, `*.sculpt.yaml`, `*.assembly.yaml`, `*.reference.yaml`, `*.texture.yaml` and `kiln batch` formats (and, from `gen`, `*.character.yaml`), rendered as the JSON Schema of `kiln schema` and the reference of `kiln spec`; `formspectest` holds them to the parsers. |
| `apps/kiln/internal/diag` | Shared `Diagnostic` type, stable diagnostic codes and deterministic sorting. |
| `apps/kiln/internal/cad` | Pure-Go double-precision watertight polyhedral CAD kernel, semantic selectors, hard-surface modifiers, BVH manifold booleans, spatial craftsmanship diagnostics, 3D-print process checks and `*.cad.yaml` compiler. |
| `apps/kiln/internal/expr` | The arithmetic expressions CAD, sculpt and assembly files take in place of numbers and `kiln driver` evaluates, and the seeded `rand`, `randint` and `jitter` keyed by where they are written. |
| `apps/kiln/internal/sdfmesh` | The seam through which `scene` registers its sculpt mesher and the `cad` remesh op calls it. |
| `apps/kiln/internal/meshrepair` | Standard-library-only repair of imported triangle meshes: tolerance welding, degenerate and duplicate removal, consistent and outward orientation and hole filling, shared by `kiln mesh -repair` and CAD `mesh` parts. |
| `apps/kiln/internal/autorig` | Standard-library-only humanoid and quadruped auto-rigging: voxelises a triangle mesh, finds landmarks from cross-sections and medial paths through the solid, and weights vertices by geodesic voxel binding, for `kiln rig` and an assembly part's `autoRig` through `scene.AutoRig`. |
| `apps/kiln/internal/collision` | Game collider fitting (hull, oriented box, capsule, per-bone hitboxes and deterministic voxel-guided convex decomposition capped at NSGo Game's hull limit) and voxel coverage and overshoot measurement of colliders against a mesh. |
| `apps/kiln/internal/features` | Deterministic feature recognition on welded triangle meshes in the file's units: planar regions, faceted or smooth cylindrical bores and bosses, mirror symmetry, and the CAD kernel's Euler characteristic and genus. |
| `apps/kiln/internal/draw` | Dimensioned SVG engineering drawings: third-angle views with silhouette and feature edges, ray-tested hidden lines, overall and feature dimensions and a title block. |
| `apps/kiln/internal/scene` | Scene/model loading, lints, probe baking, high-to-low PBR map baking, concept-image projection bakes with their tight UV chart packer, procedural PBR texture synthesis from layer stacks (the built-in presets among them), hybrid assembly, inspection, mesh modifiers, morph targets (procedural viseme and ARKit face presets among them), SDF sculpts, reference silhouettes and glTF/OBJ/STL/3MF, B-rep STEP assembly and binary FBX (skins, blend shapes and clips) export. |
| `apps/kiln/internal/anim` | Timeline cutscene loading, glTF node-path binding, pure-time posing, full-clip diagnostic sweeps, humanoid clip retargeting between rigs (from glTF clips or BVH motion capture), BVH export of skinned clips, procedural walk, run and idle clips with IK-planted, heel-to-toe rolling feet, attack and jump clips with clip events, mirror, reverse, retime and loop clip edits, hair and skirt springs simulated into clips, NSGo Game animation graphs checked against their models and played into clips, and Blender-style drivers and inverse kinematics chains baked into clips. |
| `apps/kiln/internal/render` | Headless `Session` over NSGo's software GPU or, with `-device gpu`/`auto`, its headless hardware renderer, pure-Go multi-core fast preview tile rasterizer (`FastPreview`), AOV passes, shading modes, denoising and pixel hashing. |
| `apps/kiln/internal/spritesheet` | Sprite sheet baking shared by `kiln sprite` and `kiln.BakeSprite`: subjects, clips, directions, mirrored frames, points and hitboxes, `-fit` framing, pixel art, packing, and the Kiln and TexturePacker atlases with the import sidecar. |
| `apps/kiln/internal/parallel` | Replicas of a scene rendering independent cells or frames side by side, committed in order. |
| `apps/kiln/internal/media` | PNG/EXR/HDR/GIF/MP4 encoding, contact sheets, overlays, scopes, pixel diff, silhouette comparison and `manifest.json`. |
| `apps/kiln/internal/assets` | Open asset library clients behind a small `Source` interface, licence filtering, cached and retried HTTP, checked atomic downloads with `kiln-asset.yaml` sidecars, and API keys in the environment, the OS keychain or a private file. |
| `apps/kiln/internal/gen` | Generative providers behind `kiln gen` and `kiln character`: OpenAI-compatible image generation and edits, Tencent Hunyuan 3D submit-and-poll jobs, provider keys and base URLs in the `assets` key store, a content-addressed cache of paid results and pending jobs, `<file>.gen.yaml` provenance with NSGo Game credits, and the `*.character.yaml` format and its prompts. |
| `apps/kiln/internal/author` | Shared checking, format spec/schema rendering, cancellable asset building (draft and full quality), `fs.FS` confinement, dependency tracking and bounded disk caching used by both `pkg/kiln` and `internal/cli`. |
| `apps/kiln/internal/cli` | Command dispatch, shared flags, `-json` contract, `compare`/`fit` orchestration, `kiln mcp` server and documentation tests; delegates `check`, `spec`, `schema` and asset building to `internal/author`. |
| `apps/kiln/examples` | Reference scenes and sculpts (`pelican`, `sculpt`) and the 2D scene `hop`, exercised by CLI tests. |
| `apps/preview` | Independent NSGo desktop viewer (`kiln-preview`) embedding `apps/kiln/pkg/modelview` with inspection controls, file watching and the preview endpoint so `kiln preview` reuses its window. |
| `docs` | Reader docs in `public/<lang>/` ([entry](docs/public/en/index.md)), which nsgo.dev renders, and internal architecture subjects. |
| `.github/workflows/ci.yml` | Runs `go vet` and `go test` in `apps/kiln` on macOS, Windows and Linux; a pull request skips macOS and Windows unless `.github/scripts/desktop-scope.sh` finds a change that can behave differently there. |

## Boundaries

- Dependencies are acyclic: `cli` imports all internal packages; `pkg/kiln` imports `author`, `diag`, `cad`, `scene`, `anim`, `render` and `spritesheet`; `author` imports `diag`, `formspec`, `cad`, `collision`, `scene`, `anim`, `gen` and upstream so `pkg/kiln` and `cli` share one check, spec and build implementation; `cad`, `scene` and `anim` import `diag`, `expr` and upstream, `cad` and `scene` also `formspec`, `sdfmesh` and `meshrepair`, which imports only the standard library, and `scene` also `autorig`, which does too; `cad` reads the files of `mesh` parts through a loader its caller passes (`scene.LoadMeshTriangles`), since it may not import `scene`; `features` imports `cad`, `collision` imports `cad` and NSGo Game's `physics3d`, and `draw` imports `features` and `cad`; `spritesheet` imports `scene`, `anim`, `render`, `media` and `parallel`, and loads scenes through a loader its caller passes, so `cli` and `pkg/kiln` keep their own loading; `render` imports only upstream; `media` imports only the standard library; `assets` imports no kiln package, and `cli` converts its downloads to `.glb` through `scene`; `gen` imports `assets`, `diag`, `formspec` and `importsidecar`, and `kiln character` reaches `rig`, `import` and `turntable` through the command table rather than their packages.
- `pkg/kiln` never writes to `os.Stdout`/`os.Stderr` or calls `os.Exit`; all errors and lints return as Go errors and `[]Diagnostic`.
- The CLI (`cmd/kiln`, `internal/cli`), `pkg/kiln` and `pkg/previewipc` stay headless: none of them may import `pkg/modelview` or any NSGo desktop/UI component package (enforced by `pkg/modelview/imports_test.go`). `pkg/modelview` is the public package in the `apps/kiln` module that imports NSGo UI (`core`, `gpu`) so external NSGo apps can embed 3D models without a `replace` directive. `kiln preview` still reaches `kiln-preview` only through `pkg/previewipc` (standard library only) and by launching the binary; `apps/preview` imports `pkg/kiln`, `pkg/modelview` and `pkg/previewipc`.
- Scenes remain standard NSGo Game YAML files. Only `*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml`, `*.reference.yaml`, `*.texture.yaml` and `*.character.yaml` are Kiln-specific formats, decoded strictly via `go.yaml.in/yaml/v3`. Their keys are declared once, as the Go structs the sculpt, assembly, reference, texture and character decoders read and as `formspec` tables the CAD parser checks keys and enums against, and `kiln spec` and `kiln schema` are generated from those, never written by hand. For NSGo Game's scene, material, animation and cutscene files they are NSGo Game's own published schemas, descriptions included.
- The CLI is Kiln's full surface; `kiln mcp` serves only the author, look and compare-to-reference loop to clients without a shell, since its tool list costs every session context. New capabilities are CLI-only unless they are part of that loop.
- Interfaces appear only where a test needs substitution (such as `app.lookPath` for `ffmpeg`).
- `Clip.Pose(t)` is a pure function of time for every track kind except smoke domains (`SmokeDomain.SeekTime`), whose simulation state depends on prior stepped poses.
- Output files are written to temporary files and atomically renamed into place; `-json` always writes exactly one JSON document to stdout, including on failure.
- Pixels rendered with `-device cpu` are bit-exact within one `GOARCH` (recorded in `manifest.json`) and bounded by tolerant goldens across architectures.

## Core flows

**Scene rendering and animation:** `scene.Load` validates, parses, lints and builds the scene once, auto-loading any `<scene>.lightmaps.yaml` sidecar. `anim.Load` binds cutscenes and glTF node paths to the built scene, `anim.Sweep` optionally checks every frame or collects `-motion-path` trajectories, and `scene.BakeProbes` bakes unbaked probes at rest pose. Each frame calls `Clip.Pose(t)` on the single built scene, renders via `render.Session` (or `lightbake.RenderCameraImage` for path tracing), applies overlays and writes outputs via `media`.

**Sculpting, CAD and reference fitting:** `scene.ParseSculpt` decodes `*.sculpt.yaml` strictly and `CompileSculpt` resolves local frames, poses, repeats and snaps before field evaluation. Sparse brick extraction polygonizes the main solid and any separate shells, applies modifiers, paints or bakes colour and normal textures, binds skins and exports. `kiln compare` evaluates exact orthographic silhouettes for scenes, sculpts, `*.cad.yaml` assemblies (via double-precision triangle rasterization), `*.assembly.yaml` recipes and standalone `.glb`/`.gltf`/`.obj`/`.stl` models against either `*.reference.yaml` or direct `-ref-*` images; `kiln fit` optimizes chosen `*.sculpt.yaml` or `*.cad.yaml` parameters and splices fitted values back into a copy of the source file; for a sculpt, `compare -suggest` and `fit -auto` derive those parameters from the regions' attributed primitives, and mirror-image regions of a mirrored sculpt share one attribution. `kiln reference` makes the reference file from a concept sheet: `media.KeyMask` keys the background by alpha or colour, column runs split the views, `media.DropSmallParts` drops labels, and one scale comes from a stated real height.

**Interactive preview:** `kiln preview` sends an open request to the per-user endpoint; with no answer (or with `-new-window`) it launches `kiln-preview` from beside the `kiln` binary or from `PATH`. `kiln-preview` claims the endpoint before loading its asset, or forwards its asset to the instance that holds it and exits. See [Interactive preview app](docs/architecture/preview.md).

## Data and state

- `<user cache dir>/kiln/probes`: content-addressed disk cache written and read by `scene.BakeProbes` for auto-baked reflection and light probes.
- `<user cache dir>/kiln/builds`: content-addressed, LRU-bounded (1 GiB) cache of the `.glb` and build diagnostics `internal/cli` reuses when `render`, `views`, `turntable`, `inspect` and `check -budget` take a model file, keyed by the kiln binary, `GOARCH`, the path, the `-param`/`-seed` flags and the bytes of the file and every file it references; `-no-cache` bypasses it.
- Caller-supplied `BuildOptions.CacheDir`: optional content-addressed LRU-bounded disk cache written and read by `internal/author` for built GLB assets, keyed by source and dependency contents, build options and quality.
- Preview endpoint directory (`$KILN_PREVIEW_DIR`, else `$XDG_RUNTIME_DIR/kiln` or `$TMPDIR/kiln-<uid>` on macOS and Linux, `<user cache dir>/kiln/preview` on Windows): the socket or port file, the lock file and the launched `kiln-preview`'s log.
- `<user cache dir>/kiln/assets`: asset search and metadata responses (24 hours), Objaverse shard indexes and downloaded files reused while their checksums hold. API keys never enter it.
- `<user cache dir>/kiln/gen`: every paid generation result keyed by the hash of its request, and the id of a submitted job until its result is in, so reruns and interrupted waits never pay twice. Keys never enter it.
- `<user config dir>/kiln`: `assets-state.yaml`, the libraries whose key setup the user declined, `gen.yaml`, the base URLs set with `kiln gen keys base`, and `credentials.yaml`, the plain-text key store (mode 0600) used only where the OS keychain (service `kiln`, generative providers as `gen-<provider>`) is unavailable.
- `<scene>.lightmaps.yaml`: static lightmap and probe sidecar written by `kiln bake` and auto-loaded by `scene.Load`.
- Rendered images, animations, meshes, atlases and `manifest.json` are written atomically to caller-chosen output paths by `media` and `cli`.

## Verification

- `kiln assets` tests replay recorded library responses from an `httptest` server (`internal/assets/assetstest`) and use go-keyring's mock keychain; `KILN_LIVE_ASSETS=1` adds a smoke test against the real libraries.
- `kiln gen` and `kiln character` tests script both providers with `httptest` fakes, job polling, multipart edits and uploads included, so no test reaches a billed endpoint.
- `go vet ./...` and `go test ./...` from `apps/kiln` verify builds and tests across macOS, Windows and Linux in CI on every push to main, and on pull requests that touch per-system code, the module graph or goldens.
- Tests enforce format descriptions that match their parsers' switches and accept every format file in the repository, same-run pixel determinism, cross-architecture pose goldens (`1e-4`), tolerant pixel goldens (`<= 64x36`), diagnostic code table coverage, generated [command reference](docs/public/en/cli-reference.md) parity with each command on exactly one page and every runnable snippet in the [authoring guide](docs/public/en/authoring.md) and the READMEs.

## Subjects

| Document | When to read |
| --- | --- |
| [Rendering and determinism](docs/architecture/rendering.md) | Changing `render.Session`, software GPU usage, NSGo Game 2D scenes, sprite sheets, parallel motion-blur sub-frames or golden tests. |
| [Sculpt pipeline](docs/architecture/sculpt.md) | Changing SDF compilation, sparse extraction, separate shells, sharp features, detail layers or texture baking. |
| [Interactive preview app](docs/architecture/preview.md) | Building or changing `apps/preview`, `kiln preview`, or live-reloading 3D desktop preview. |
| [MCP server](docs/architecture/mcp.md) | Changing `kiln mcp`, its tools or their schemas. |
| [Upstream workarounds](docs/architecture/upstream-workarounds.md) | Updating NSGo or NSGo Game dependencies, or changing GLB export, glTF skinning or build error mapping. |
