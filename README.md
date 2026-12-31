<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset=".github/banner/en-light.webp">
    <img alt="Kiln" src=".github/banner/en-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  Headless 3D modeling, rendering and animation for agents, built on <a href="https://github.com/nsgo-dev/nsgo-game">NSGo Game</a>.
</p>

<p align="center">
  <img src="docs/images/pelican.gif" alt="A pelican pedalling a bicycle, rendered by kiln">
</p>

An agent writes a scene as an NSGo Game scene file and its motion as a timeline cutscene. Kiln renders frames, GIFs or MP4s without a window, on the GPU when there is one or bit-exact on the CPU, and reports findings with file, line and suggested fixes so the agent can iterate in a closed loop.

## Features

- **Headless rendering**: Rasterize with MSAA, HDR and OpenEXR AOVs, shading modes, overlays, panoramas and motion blur, preview million-triangle models with `-fast`, or path trace with denoising.
- **Line-accurate diagnostics**: Catch wrong units, floating parts, out-of-reach IK, open loops and game-asset budget violations before rendering.
- **Declarative modeling**: Build watertight SDF sculpts from `*.sculpt.yaml`, parametric parts from `*.cad.yaml` and hybrid assets from `*.assembly.yaml`.
- **Reference fitting**: Compare silhouettes against a `*.reference.yaml` or reference images, and fit sculpt or CAD parameters to them.
- **Asset pipeline**: Bake lightmaps and PBR maps, synthesize procedural textures, run mesh modifiers and LODs, import or export glTF, FBX, OBJ, STL, PLY, 3MF, Collada, USD and Alembic caches, import Blender files, and export STEP.
- **Rigging and animation**: Auto-rig humanoids and creatures, generate locomotion, combat and traversal clips, retarget motion capture and edit clips.
- **2D scenes and game sprites**: Render NSGo Game 2D scenes, and bake 3D assets into spritesheets with TexturePacker atlases, optionally as pixel art.
- **Free asset libraries**: Search and download CC0, CC-BY and public-domain models, materials and HDRIs with their licence and credit.
- **Embeddable Go library and NSGo component**: Check, build and render assets in-process with `pkg/kiln`, or embed interactive 3D models in NSGo interfaces with `pkg/modelview`.

## Install

Download the `kiln` archive for your system from [GitHub Releases](https://github.com/nsgo-dev/headless-kiln/releases); on a minimal Linux, `tar` needs the `xz-utils` package to unpack the `.tar.xz`. A release goes out every Monday when there are changes. Or install a release with Go, which needs the Go version in `apps/kiln/go.mod`:

```sh
go install github.com/nsgo-dev/headless-kiln/apps/kiln/cmd/kiln@latest
```

To build the current `main` instead, from a clone of this repository:

```sh
cd apps/kiln
go install ./cmd/kiln
```

Claude Code, Codex and similar agents only load skills from their own skills directories, so install the agent skill that teaches the Kiln workflow there, and re-run the command after every upgrade so the skill matches the binary:

```sh
kiln skill -install claude,codex
```

`agents` installs it in `~/.agents/skills`, and a path installs it in that skills directory.

`kiln preview` shows models and scenes in `kiln-preview`, a desktop viewer built with NSGo that needs a display. Download the `kiln-preview` archive of the same release and put the program next to `kiln` or on your `PATH`; when building from a clone, install it with:

```sh
cd apps/preview
go install ./cmd/kiln-preview
```

## Usage

From `apps/kiln`, run the pelican example:

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

Every command but `mcp`, `schema`, `skill` and `spec` accepts `-json` and prints exactly one JSON document to stdout, including on failure. Run `kiln help` for the core commands of each purpose, `kiln help -search "<task>"` for the commands that fit a task, `kiln help <command>` for its examples and usual flags, and `kiln help <command> -full` or the [Command reference](docs/public/en/cli-reference.md) for all flags. Findings are grouped and notes only counted; `-full`, which every command takes, lists them all.

| Command | Purpose |
| --- | --- |
| `init` | Scaffold a `character`, `prop`, `scene`, `sculpt`, `skinned`, `cad` or `assembly` project. |
| `check` | Validate scenes, animations, game-asset budgets, clearances, wall thickness and 3D printability for FDM, SLA or SLS; exits 1 on errors. |
| `inspect` | Emit JSON counts, bounds, islands, picks, clearances, contacts, sections, wall thickness, printability, skins, topology and recognised features (planes, bores, bosses, symmetry, genus) of scenes, sculpts, CAD models, assemblies and imported models. |
| `render`, `frames` | Render stills of scenes or model files, or sequences, with AOVs, overlays, path tracing, GIF or MP4. |
| `views`, `turntable`, `sprite` | Render turnaround sheets (in seconds with `views -draft` while you edit), 360° orbits or directional spritesheets with JSON atlases. |
| `material`, `texture`, `batch`, `bake`, `bakemaps`, `multires`, `project` | Preview standalone or procedural materials, synthesize procedural PBR maps from presets or layer stacks, run YAML render queues, bake lightmaps/probes, bake high-to-low PBR maps, keep sculpted detail as subdivision displacement levels and vector displacement maps over a low-poly cage, or paint concept images onto a model's UV atlas. |
| `assets` | Search free model, material and HDRI libraries, download assets with their licence and credit, and manage the API keys some libraries need. |
| `gen`, `character` | Make a mesh, a themed kit such as a tavern or a dungeon, or a texture with one of about 1,100 procedural generators (`kiln gen -search <words>` finds one, `kiln gen <family> <kind>` runs it), generate concept images and character turnarounds through an OpenAI-compatible images API and 3D models through Tencent Hunyuan 3D, or run a `*.character.yaml` from turnaround to model, scene and turntable. |
| `tripo` | Generate 3D models with Tripo from a prompt, an image or multiview images, and sign in to Tripo. |
| `import`, `convert`, `gsplat`, `mesh`, `export` | Import models, convert `.fbx`, `.usda`, `.usdc`, `.usdz`, `.dae`, `.abc`, `.3mf`, `.blend`, `.vox`, `.ply`, VRM `.vrm` avatars and Quake/TrenchBroom `.map` levels to `.glb`, clean Gaussian splat captures or mesh them, run mesh/LOD modifiers or export `.glb`, `.fbx`, `.dae`, `.obj`, `.stl`, `.ply`, `.3mf`, `.step`, `.usda`, `.usdc`, `.usdz`, `.abc` and brush `.map` levels. |
| `sculpt`, `cad`, `assemble` | Build organic `*.sculpt.yaml` meshes, parametric `*.cad.yaml` hard-surface parts or hybrid `*.assembly.yaml` assets. |
| `draw` | Write a dimensioned SVG engineering drawing: third-angle views with hidden lines, bore and boss callouts and a title block. |
| `uv`, `scopes`, `texdiff` | Audit UV layouts, inspect exposure/clipping histograms or diff two renders. |
| `reference`, `compare`, `fit` | Turn a concept sheet into reference masks and a `*.reference.yaml`, compare silhouettes against it or direct `-ref-*` images, and fit sculpt or CAD parameters. |
| `preview` | Show a model or scene in the `kiln-preview` desktop window, reusing the open window. |
| `mcp` | Serve `check`, `inspect`, `build`, `render`, `views` and `compare` as MCP tools over stdio. |
| `spec`, `schema` | Print an example and the keys (`kiln spec scene`, one part with `kiln spec scene light`, all with `-full`) or the JSON Schema of any YAML format kiln reads (`kiln spec` lists them), such as `cad`, `sculpt`, `assembly`, `texture` and `character` or NSGo Game's `scene`, `material` and `animation`. |

`check` and `inspect` finish well under a second. Render time scales with both triangles and pixels, so set a `triangles` budget on high-poly sculpts before rendering often. With `-device cpu`, output is bit-exact within one `GOARCH`, recorded alongside frame hashes in `manifest.json`.

For a person to look at what an agent just wrote, `kiln preview` opens it in the `kiln-preview` window, or switches the window that is already open to it and brings that window to the front; the window reloads the asset whenever its files change. `-new-window` opens another window instead.

```sh
kiln preview examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml
```

For an agent without a shell, add `kiln mcp` to the client's MCP configuration. It serves only the author, look and compare loop; every other command is CLI-only.

- Each tool takes a file `path` or inline YAML `text` (`views` and `compare` take only `path`), `dir` for relative paths and the command's other flags in `args`, and returns the command's `-json` document.
- `render`, `views` and `compare` can also return the PNG, and `build` its preview.
- The agent skill `kiln skill` prints is the prompt `kiln-workflow` and the resource `kiln://skill/SKILL.md`, which the server's instructions tell agents to read before authoring a model; its recipes and their example files are the resources under `kiln://skill/recipes/`.
- Each format's `kiln spec` and `kiln schema` are resources at `kiln://spec/<format>` and `kiln://schema/<format>`.

```json
{
  "mcpServers": {
    "kiln": { "command": "kiln", "args": ["mcp"] }
  }
}
```

## Go Library

Embed Kiln's headless renderer directly from Go by importing `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln`:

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

- `pkg/kiln` never writes to `os.Stdout`/`os.Stderr` or calls `os.Exit`, returns structured `[]kiln.Diagnostic` findings, and keeps poses deterministic across repeated or out-of-order `Cutscene.Seek(t)` calls.
- `kiln.Check`, `kiln.Spec`, `kiln.Schema` and `kiln.Build` (with `context.Context`, draft quality and an optional bounded `CacheDir`) run the same authoring loop in-process as the CLI.
- Sessions default to `kiln.DeviceAuto`, which renders on the GPU when the machine has one and the program links `import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"` (NSGo apps link one already); set `Device: kiln.DeviceCPU` for bit-exact pixels.
- `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview` embeds any Kiln source in an NSGo interface with transparent compositing, rendering a still at rest and live frames while spinning or dragged (see `apps/kiln/examples/modelview`).
- `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kilncli` lets a program that links Kiln serve as the `kiln` command, starting with `kilncli.Dispatch()` on the first line of `main`; the program links a GPU backend itself.

## Documentation

Read the docs at [nsgo.dev/kiln/docs](https://nsgo.dev/kiln/docs/); their source is [docs/public](docs/public/en/index.md).

- [Authoring scenes](docs/public/en/authoring.md): conventions, sculpt and reference formats, animation, determinism and diagnostic codes.
- [Command reference](docs/public/en/cli-reference.md): generated reference of every command and flag.
- [Free 3D assets](docs/public/en/assets.md): search, download and use library assets, their licences and API keys.
- [Generated assets](docs/public/en/generate.md): concept images, turnarounds and 3D models from generative providers, their cost, cache and provenance.
- [Vertex animation textures](docs/public/en/vat.md): soft and rigid VAT bundles, stacked clips, PNG and EXR formats, the shader decoding maths, and an NSGo Game player.
- [Octahedral impostors](docs/public/en/impostors.md): impostor atlases and the generated Unity, Unreal, Godot and WGSL shaders that draw them, and billboard clouds that need no shader.
- [Interiors](docs/public/en/interiors.md): furnished room atlases, facade windows tagged with a room each, the interior-mapping shader for Unreal, Unity and Godot, and walkable floorplans with their room graph.
- [Sprite shapes](docs/public/en/spriteshape.md): 2D spline terrain with a world-tiled fill, edge sprites by normal angle, corner sprites and colliders for NSGo Game, Godot and Unity.
- [3D levels from tile maps](docs/public/en/tilemap3d.md): Tiled and LDtk maps turned into chunked 3D levels of textured blocks, ramps, sprites and kit pieces, with merged colliders and the map's objects as scene nodes.
- [Texture synthesis](docs/public/en/texture-synthesis.md): seamless tiles of any size quilted from a sample with aligned PBR maps, and the stochastic tiling data and GLSL, Unity, Unreal, Godot and WGSL shaders that hide repetition.
- [The pelican example](apps/kiln/examples/pelican/README.md): walkthrough of the demo scene.
- [The hop example](apps/kiln/examples/hop/README.md): a small 2D scene with a sprite atlas and a timeline cutscene.
- [Architecture](ARCHITECTURE.md): package map, boundaries, core flows and design subjects.
- [Agent guide](AGENTS.md): repository rules and verification workflow.

## Development

The CLI and library live in `apps/kiln`, and the desktop viewer in `apps/preview`, a module of its own where the same commands apply:

```sh
cd apps/kiln
gofmt -l .
go vet ./...
go test ./...
```

After changing a command or flag, regenerate the [command reference](docs/public/en/cli-reference.md) pages, `docs/public/en/cli-reference*.md`, with `go test ./internal/cli/clitests8 -run TestReference -update`. See [ARCHITECTURE.md](ARCHITECTURE.md) and [AGENTS.md](AGENTS.md) before making changes.

## Sponsors

<a href="https://blacksmith.sh"><img src=".github/sponsors/blacksmith-powered-wob.png" alt="CI powered by Blacksmith" width="300"></a>
<a href="https://getmac.io"><img alt="Builds Powered by GetMac" src="https://getmac.io/badge.svg"></a>

## License

Licensed under the [Apache-2.0 License](LICENSE).
