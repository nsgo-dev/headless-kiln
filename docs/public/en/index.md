---
title: Introduction
description: What Kiln is, the ways to use it and where to start.
group: Get started
order: 1
---

Kiln is headless 3D modeling, rendering and animation for agents, built on [NSGo Game](https://github.com/nsgo-dev/nsgo-game). An agent writes a scene as an NSGo Game scene file and its motion as a timeline cutscene. Kiln renders frames, GIFs or MP4s with no window, and reports findings with file, line and suggested fixes so the agent can iterate in a closed loop.

![A pelican pedalling a bicycle, rendered by kiln](../../images/pelican.gif)

## What it does

- **Render headlessly**: rasterize with antialiasing, HDR and OpenEXR AOVs, overlays, panoramas and motion blur, preview 200k–1M triangle models with the multi-core `-fast` rasterizer, or path trace offline with denoising.
- **Diagnose by line**: catch wrong units, floating parts, out-of-reach IK, open loops and game-asset budget violations before rendering.
- **Sculpt and model**: extract watertight meshes from `*.sculpt.yaml` SDF sculpts, build parametric `*.cad.yaml` parts and hybrid `*.assembly.yaml` assets.
- **Compare and fit**: measure silhouettes against reference images and fit sculpt or CAD parameters with a bounded, deterministic search.
- **Build game assets**: bake lightmaps, PBR maps and spritesheets, synthesize procedural textures, auto-rig humanoid, quadruped, bird, serpent, hexapod and spider meshes, generate clips for humanoid and quadruped rigs, import `.glb`, `.obj`, `.stl`, `.ply`, `.fbx`, USD `.usda`, `.usdc` and `.usdz`, Collada `.dae`, Alembic `.abc` caches, `.3mf`, Blender `.blend` and MagicaVoxel `.vox`, and export all of them but `.blend` and `.vox`, plus `.step`, with voxelized models written as `.vox` or as NSGo Game voxel worlds.
- **Draw 2D scenes**: render NSGo Game 2D scenes and bake 3D assets into sprite atlases NSGo Game loads directly.
- **Find and make assets**: download free models, materials and HDRIs with their licence and credit, or generate concept images and 3D models.

Render commands default to `-device auto`, which renders on the machine's GPU when there is one. `sprite` and `batch`, whose output ships as game assets, default to `-device cpu`, which is bit-exact within one `GOARCH`.

## The kiln command

The `kiln` command is the main way in, for agents and people alike. Every command but `mcp`, `schema` and `spec` accepts `-json` and prints exactly one JSON document to stdout, also on failure. `kiln preview` opens what an agent wrote in a desktop window for a person to look at, and `kiln mcp` serves the core loop to an agent without a shell. [Get started](getting-started.md) installs it and runs a first render.

## The Go library

[`pkg/kiln`](../../../apps/kiln/pkg/kiln) embeds Kiln's renderer in a Go program:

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

- It never writes to `os.Stdout` or `os.Stderr` or calls `os.Exit`, and returns structured `[]kiln.Diagnostic` findings.
- `kiln.Check`, `kiln.Spec`, `kiln.Schema` and `kiln.Build` run the CLI's authoring loop in-process, from disk or an `fs.FS`, with cancellation, draft quality, dependency tracking and an optional bounded cache.
- Poses stay deterministic across repeated or out-of-order `Cutscene.Seek(t)` calls.
- Sessions render on the GPU when the machine has one and the program links a GPU backend with `import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"` (NSGo apps link one already), and on the CPU otherwise; set `Device: kiln.DeviceCPU` for bit-exact pixels.
- [`pkg/kilncli`](../../../apps/kiln/pkg/kilncli) lets a program that links Kiln be the `kiln` command itself instead of shipping the executable, and carries the agent skill that teaches the workflow.

## The NSGo component

[`pkg/modelview`](../../../apps/kiln/pkg/modelview) embeds any Kiln source in an NSGo interface as an interactive, transparent 3D model. It shows a still render while the model rests, creating no GPU surface until it spins or is dragged, builds a draft and then the full asset in the background, falls back to the CPU off the UI thread, and renders windowless stills with `RenderStill`. [`examples/modelview`](../../../apps/kiln/examples/modelview) shows it in an app.

## Where to start

1. [Get started](getting-started.md): install Kiln, render the pelican example and connect an agent.
2. [Authoring scenes](authoring.md): the files kiln reads, their conventions, animation, determinism and every diagnostic code.
3. [Free 3D assets](assets.md): search and download library assets with their licences.
4. [Generated assets](generate.md): concept images, turnarounds and 3D models from generative providers.
5. [Vertex animation textures](vat.md): skinned, morph and rigid-body animation baked for game shaders.
6. [Octahedral impostors](impostors.md): models baked into impostor atlases and the shaders that draw them.
7. [Interiors](interiors.md): room atlases and tagged windows that put a room behind every window of a building, and walkable floorplans with rooms, doorways and stairs.
8. [Texture synthesis](texture-synthesis.md): seamless tiles of any size grown from a sample with their PBR maps, and the data and shaders of stochastic tiling.
9. [Sprite shapes](spriteshape.md): 2D spline terrain with a tiled fill, edge sprites chosen by slope, corners and colliders.
10. [3D levels from tile maps](tilemap3d.md): Tiled and LDtk maps built into chunked 3D levels with blocks, ramps, sprites, kit pieces, colliders and object nodes.
11. [Command reference](cli-reference.md): every command and flag.

The examples [`pelican`](../../../apps/kiln/examples/pelican/README.md) and [`hop`](../../../apps/kiln/examples/hop/README.md), a small 2D scene, walk through complete scenes. Kiln is open source under the [Apache-2.0 License](../../../LICENSE).
