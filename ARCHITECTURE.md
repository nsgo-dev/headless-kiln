# Kiln architecture

Kiln is a headless 3D modeling, rendering and animation CLI and Go library built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game) and [NSGo](https://github.com/nsgo-dev/nsgo). It loads NSGo Game scenes and cutscenes, builds procedural sculpts, CAD parts and assemblies, renders frames without a window, and emits line-accurate diagnostics so agents can iterate in a closed loop.

## Code map

The larger areas (`cad`, `render`, `anim`, `media`, `author`, `scene`, `cli`) are directories of topic subpackages named after their area (`cadcore`, `rendercore`, ...), so no directory lists more than 50 entries; a row covers all of an area's subpackages. `internal/cli`'s tests live in test-only `clitests<N>` packages with helpers in `clitest<N>`, run from `internal/cli` so `testdata` paths stay the same.

| Path | Responsibility |
| --- | --- |
| `apps/kiln/cmd/kiln` | CLI entry point, linking the hardware GPU backend. |
| `apps/kiln/pkg/kilncli` | The CLI for programs that link Kiln and serve as `kiln` themselves, plus the agent skill in `apps/kiln/skills`. |
| `apps/kiln/pkg/kiln` | Public library facade: check, describe, build, animate and render assets in-process. |
| `apps/kiln/pkg/modelview` | Public embeddable NSGo UI 3D model component and windowless still renderer. |
| `apps/kiln/pkg/previewipc` | Standard-library-only protocol and per-user endpoint shared by `kiln preview` and `kiln-preview`. |
| `apps/kiln/internal/cli` | Command table, the removed commands and what replaced them (`clicore.MergedCommands`), shared flags, the `-json` contract, `compare`/`fit`, `kiln mcp`, `kiln gen`'s catalog of procedural generators (`cligen`), whose `-hd` refines a generator's finished .glb with `authorsolidify.RefineBuilt`, and documentation tests. |
| `apps/kiln/internal/clikit` | What a command outside `internal/cli` needs: streams, the `-json` envelope, usage errors with the words other tools use, short and full help, and exit codes; `clireport` writes the checking commands' `-report` JUnit and SARIF files. |
| `apps/kiln/internal/meshgen/<letter>/mesh<prefix>` | The self-contained `mesh*` commands, split so no package compiles all of them: each package's `Generators`, which `kiln gen mesh <kind>` runs, and its `Tools`, which the command table lists. Mesh generators wind their faces outwards and drop triangles without an area with `authorwinding.FaceOutward` (or `WithArea` alone), turn their UVs so that a texture reads unmirrored and upright with `sceneuvupright.Mesh` and give open sheets a double-sided material; `clitests8` checks every kind and style for that, and holds parts that share a plane to a list that only gets shorter. |
| `apps/kiln/internal/animcmd`, `texgen`, `commands` | Other self-contained commands: animation edits, `tex*` texture generators and tools, split as in `meshgen`, and the rest, among them the `kiln gen kit` generators of themed sets and places. |
| `apps/kiln/internal/author` | Checking, spec and schema rendering, cancellable cached builds and `kiln ugc` platform rules, shared by `pkg/kiln` and `cli`. |
| `apps/kiln/internal/formspec` | Descriptions of Kiln's own file formats, rendered as `kiln schema` and `kiln spec`, and what to write for a wrong key or value. |
| `apps/kiln/internal/review` | The visual faults `kiln review` measures: edges, facets, reductions, grounds and materials. |
| `apps/kiln/internal/diag` | The `Diagnostic` type, stable codes, deterministic sorting and `Write`, the one way findings become text: grouped by kind, notes counted, everything with `-full`. |
| `apps/kiln/internal/scene` | Scene and model loading, lints, baking, sculpts, assemblies, modifiers, procedural textures, import and export. |
| `apps/kiln/internal/cad` | Double-precision polyhedral CAD kernel, selectors, modifiers, booleans and the `*.cad.yaml` compiler. |
| `apps/kiln/internal/anim` | Cutscene binding, pure-time posing, diagnostic sweeps, retargeting, procedural clips, clip edits, motion-warping windows, physics correction and baked simulations. |
| `apps/kiln/internal/render` | Headless `Session` over NSGo's software or hardware GPU, the fast tile rasterizer, AOVs, denoising and hashing. |
| `apps/kiln/internal/game2d/spritesheet` | Sprite sheet baking shared by `kiln sprite` and `kiln.BakeSprite`, including cutout rigs. |
| `apps/kiln/internal/media` | Image, video and texture encoding, texture synthesis from samples, overlays, scopes, diffs, silhouettes, `manifest.json`, `kiln audiopack`'s game audio prep and sound captions (`mediaaudioprep`), `kiln sfx`'s port of the sfxr synthesizer (`mediasfx`, with sfxr's MIT license beside it), `kiln rumble`'s haptics from sound (`mediarumble`), `kiln storyboard`'s shot splitting and storyboard sheets (`mediastoryboard`), `kiln enginesound`'s RPM engine loops (`mediaengine`), `kiln babble`'s dialogue voice babble timed to NSGo Game's typewriter (`mediababble`), `kiln music`'s seeded chiptune loops and adaptive levels with their NSGo Game music resource (`mediamusic`) and `kiln flashcheck`'s photosensitive flash and pattern analysis (`mediaflash`). |
| `apps/kiln/internal/assets`, `gen` | Free asset library clients and paid generative providers, with their caches and key store. |
| `apps/kiln/internal/collision`, `features`, `draw`, `meshrepair`, `expr`, `sdfmesh`, `parallel` | Shared engines behind colliders, feature recognition, drawings, repair, expressions, the sculpt mesher seam and parallel replicas. |
| `apps/kiln/internal/formats/*` | File formats read and written, such as Alembic, Aseprite, Blender `.blend` (read only), Collada, elevation grids, PLY, Quake `.map`, 3MF, USD and `.unitypackage`, and `gltfvalidate`, the strict glTF 2.0 validator behind `kiln gltfcheck`. |
| `apps/kiln/internal/game2d/*` | Sprites, tiles, 2D rigs, 2D UI, input prompt glyphs, mouse cursors, fonts, strokes, spline terrain, `kiln jumpcheck`'s platformer reachability search, `kiln aseprite import -states`' tag state machines (`spritestates`), `kiln bullets`' bullet patterns, stepped in NSGo Game's own bullet runtime (`danmaku`), `kiln matchset`'s match-3 tile art and level play-tests in NSGo Game's match3 terms (`match3art`), `kiln cropset`'s farming crop growth stages and soil tiles with their NSGo Game `farming.CropKind` data (`cropart`), `kiln movelist`'s fighting-game move lists in numpad notation as NSGo Game `fighting.MoveSet`s, recognized by its own `Recognizer` in tests, with command-list sheets (`movelist`), `kiln loottable`'s drop tables with rarity tiers and target percentages as NSGo Game loot documents, checked by Monte Carlo on its own `loot.Roller` against pity-adjusted expected rates (`loottable`), `kiln mergeset`'s merge-game tier ladders, generators and mergegame data (`mergeart`), `kiln abilityicons`' ability and status-effect icons with their cooldown, disabled, resource and duration states, written as an NSGo Game ability set and stats effects (`abilityart`), `kiln spriteframes`' flipbooks from frame runs, keyed, looped and anchored with NSGo Game's `pkg/tooling/spriteframes`, `kiln palettecheck`'s colour-blind palette check (`palettecheck`) over the colour vision, CIEDE2000 and WCAG contrast measures it shares with `localize` and `match3art` (`colora11y`), `kiln touchkit`'s on-screen touch controls and the NSGo Game touch layout that places them, checked by placing it with its own `TouchControls` (`touchkit`), `kiln texspritelight -preview`'s lit sprite previews, shaded by NSGo Game's `lights2d` (`spritelit`), and the 2D navmeshes `kiln tilemap` and `kiln spritephysics` write with `-navmesh`, baked by NSGo Game's `navbake` with island diagnostics and previews (`navmesh2d`). |
| `apps/kiln/internal/level/*` | Level layout and gameplay data, such as the project asset graph (`assetgraph`), `kiln link`'s linked models with per-instance overrides (`assetlink`, built by `assetlink/linkbuild`), navigation areas, spawns, acoustics, interiors, fantasy world maps, `kiln footprint`'s grid placement footprints in NSGo Game's `pkg/placement` terms (`footprint`), `kiln spawnwaves`' enemy wave schedules in NSGo Game's `pkg/spawn` format, stepped by its own spawn director (`spawnwaves`), `kiln vcams`' camera zones as NSGo Game `vcam`, confiner and `vcam_trigger` objects, stepped by its own vcam system (`vcams`), the NSGo Game grid maps and mesh libraries `kiln wfc` and `kiln tilemap3d` write with `-format gridmap` (`kitgridmap`), the World Partition cells `kiln export -level nsgo -partition` writes in NSGo Game's partition terms, streamed by its own `Streamer` in tests (`worldpartition`), the cover points and guard loops `kiln patrol -engine nsgo` writes for NSGo Game's AI, queried and walked by it in tests (`patrolnsgo`), `kiln rtsmap`'s walkable, buildable, cliff-level and vision-blocker grids with start and resource locations, written as an NSGo Game `rts.Map` and its `pkg/fog` snapshot (`rtsmap`), `kiln raceline`'s minimum-curvature racing lines with their speed profiles, checkpoint gates and NSGo Game `vehicle3d` ghost laps, driven through `vehicle3d.Race` in tests (`raceline`), `kiln gen kit ground`'s uneven ground with level pads under props (`groundpatch`), the land, painted ground, rocks, plants, far hills, water and sky that `kiln gen kit biome`, `gen kit island`, `kiln ecosystem` and terrain foliage are built of (`landscape`; its helper `landscape/landtest` checks that what stands on the ground touches it) and `kiln decals`' rule-placed projected decals as NSGo Game decal objects and Godot, Unity and Unreal decals (`decalset`). |
| `apps/kiln/internal/character/*` | Rigging, base bodies, faces, garments, hair, game fur (`furcoat`, the one-primitive coat of `kiln fur` and a sculpt's `fur`; `furshell`, its separate layers) and dismemberment. |
| `apps/kiln/internal/fx/*` | Lights, shaders, effects and simulations, and `kiln cues`' gameplay cue files in NSGo Game's `pkg/cues` format, whose flashes and shakes it checks on NSGo Game's own `cuefx` runner (`cuekit`). |
| Other `apps/kiln/internal/*` | Engines of one command each (such as `localize`, `physprop`, `framedata`); their package comments say which. |
| `apps/kiln/examples` | Reference scenes and sculpts exercised by CLI tests. |
| `apps/preview` | The `kiln-preview` desktop viewer, a module of its own embedding `pkg/modelview`. |
| `docs` | Reader docs in `public/<lang>/`, which nsgo.dev renders, and the architecture subjects. |
| `.github/workflows/ci.yml` | `go vet` and `go test` on macOS, Windows and Linux on `main`, at most every six hours (`main.yml` starts it); pull requests run Linux, there the tests their change can alter (`.github/scripts/affected.sh`), and macOS, Windows or Linux arm64 when `.github/scripts/desktop-scope.sh` finds a change that can behave differently there. |
| `.github/workflows/binary.yml` | Started by hand: a `kiln` of any branch for one system, as the run's artifact |
| `.github/workflows/caches.yml` | Deletes the build caches that a finished CI run on `main` replaced. |

## Boundaries

- Dependencies are acyclic. `cli` may import every internal package; `pkg/kiln` and `cli` share one check, spec and build implementation through `author`.
- `meshrepair`, `fx/motionvec`, `character/hairguide`, `character/autorig` (which adds `hairguide`), `game2d/parallax`, `game2d/rotsprite`, `game2d/colorcycle`, most of `formats` and `previewipc` import only the standard library, so any package may use them.
- A model's quads and n-gons are `render3d.Mesh.Faces`, nil for one of triangles, and `scene/mesh/meshfaces` is the one package that reads and rebuilds them. An edit that drops, moves or adds triangles updates them with its `Builder`, `Pick`, `Rejoin` or, where no corner moves, `Carry`, and leaves a mesh without polygons without; what an edit forgets, `Read` and the `.glb` exporter take for triangles.
- When a lower package needs a higher one, the caller passes a loader instead of importing it: `cad` reads mesh parts through `scene.LoadMeshTriangles`, and `spritesheet` loads scenes through its caller.
- Command engines such as `assets`, `gen`, `strokes` and `localize` never import `cli`; `cli` reaches other commands through the command table and generators through `cligen`'s catalog, not their packages.
- `pkg/kiln` never writes to `os.Stdout`/`os.Stderr` or calls `os.Exit`; errors and lints return as Go errors and `[]Diagnostic`.
- The CLI, `pkg/kiln` and `pkg/previewipc` stay headless and never import `pkg/modelview` or NSGo UI packages (enforced by `pkg/modelview/imports_test.go`).
  - `pkg/modelview` lives in the `apps/kiln` module so NSGo apps embed it without a `replace`.
  - `kiln preview` reaches `kiln-preview` only through `pkg/previewipc` and by launching the binary.
- Scenes remain standard NSGo Game YAML files.
- Kiln's own formats (`*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml` and the others `kiln spec` lists) decode strictly, declare their keys once, and generate `kiln spec` and `kiln schema` from those declarations.
- The CLI is Kiln's full surface; `kiln mcp` serves only the author, look and compare loop, since its tool list costs every session context.
- Interfaces appear only where a test needs substitution.
- `Clip.Pose(t)` is a pure function of time for every track kind except smoke domains, whose state depends on prior steps.
- Outputs are written to temporary files and renamed into place; `-json` always writes exactly one JSON document to stdout, including on failure.
- `-device cpu` pixels are bit-exact within one `GOARCH` (recorded in `manifest.json`) and bounded by tolerant goldens across architectures.

## Core flows

**Scene rendering and animation:** `scene.Load` validates, parses, lints and builds the scene once, loading any `<scene>.lightmaps.yaml` sidecar. `anim.Load` binds cutscenes to the built scene and `anim.Sweep` optionally checks every frame. Each frame poses the single built scene with `Clip.Pose(t)`, renders through `render.Session` or the path tracer, and writes outputs through `media`.

**Sculpting, CAD and reference fitting:** sculpts compile to a signed distance field and are polygonized by sparse brick extraction (see [Sculpt pipeline](docs/architecture/sculpt.md)); CAD files compile through `cad`. `kiln compare` measures silhouettes of any buildable asset against a `*.reference.yaml`, orthographic or through a perspective view's solved camera, or direct images, and `kiln fit` searches chosen parameters and splices the fitted values into a copy of the source. `kiln reference` turns a concept sheet into that reference file, and `-perspective` solves a photo's camera with `internal/scene/core/scenecamsolve`.

**Interactive preview:** `kiln preview` sends an open request to the per-user endpoint and launches `kiln-preview` when nothing answers. See [Interactive preview app](docs/architecture/preview.md).

## Data and state

- `<user cache dir>/kiln/probes` and `kiln/builds`: content-addressed caches of baked probes and of built models with the reports `kiln check`, `inspect` and `review` wrote of them, the steps of `review` and the surfaces of sculpts (LRU-bounded, keyed by the binary, `GOARCH`, flags and every input file); `kiln sculpt`, `cad` and `assemble` fill it when their flags leave the model as those commands build it, `views -draft` never touches it, and `-no-cache` bypasses it.
- `BuildOptions.CacheDir`: an optional caller-supplied build cache for `pkg/kiln`.
- `<user cache dir>/kiln/assets` and `kiln/gen`: library responses and downloads, and every paid generation result and pending job, so reruns never pay twice. API keys never enter either.
- `<user config dir>/kiln`: declined key setups, provider base URLs and sign-in state, and a mode 0600 key store used only where the OS keychain is unavailable.
- The preview endpoint directory (`$KILN_PREVIEW_DIR`, else a per-user runtime or cache directory) holds the socket or port file, the lock and the viewer's log.
- `.kiln-pipeline/<file>.json` beside a pipeline file records what `kiln pipeline build` last built, deciding what reruns.
- A `kiln link` output records in its `asset.extras.kilnLink` the hashes of the link's overrides and source it was built from, deciding what rebuilds.
- `<scene>.lightmaps.yaml` is written by `kiln bake` and loaded with its scene.
- `<model>.edgemarks.json` beside a model carries its edge creases, bevel weights and sharp marks, named by world-space end positions, from `kiln edgemark` through `kiln subdiv`, `kiln bevel` and `kiln edgesplit` (`internal/formats/edgemarks`), since glTF has no edge data; a `.blend` file's conversion writes it from the file's marks, and its UV seams as `<model>.seams.json` for `kiln uv -seams edges:<file>`.

## Verification

- `go vet ./...` and `go test ./...` in `apps/kiln` and `apps/preview`; CI runs them for `apps/kiln` on macOS, Windows and Linux.
- Asset library and generative provider tests replay recorded responses from `httptest` fakes and a mock keychain, so no test reaches a live or billed endpoint; `KILN_LIVE_ASSETS=1` adds a live smoke test.
- Tests hold format descriptions to their parsers, pixel determinism, pose and pixel goldens, diagnostic code coverage, the generated [command reference](docs/public/en/cli-reference.md) and every runnable snippet in the [authoring guide](docs/public/en/authoring.md) and the READMEs.

## Subjects

| Document | When to read |
| --- | --- |
| [Rendering and determinism](docs/architecture/rendering.md) | Changing `render.Session`, GPU usage, 2D scenes, sprite sheets, motion blur or golden tests. |
| [Sculpt pipeline](docs/architecture/sculpt.md) | Changing SDF compilation, extraction, shells, sharp features, detail layers or texture baking. |
| [Interactive preview app](docs/architecture/preview.md) | Changing `apps/preview`, `kiln preview` or live reload. |
| [MCP server](docs/architecture/mcp.md) | Changing `kiln mcp`, its tools or their schemas. |
| [Upstream workarounds](docs/architecture/upstream-workarounds.md) | Updating NSGo or NSGo Game, or changing GLB export, glTF skinning or build error mapping. |
