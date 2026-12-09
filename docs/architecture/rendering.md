# Rendering and determinism

Kiln renders headless on the CPU without a window or GPU, using NSGo's software GPU device (`gpu.NewSoftwareRendererWithConfig`) for rasterization and NSGo Game's `lightbake.RenderCameraImage` for offline path tracing (`-renderer pathtrace`).

## Why `render.Session` wraps `scenemodel.Renderer`

Although NSGo Game provides `scenemodel.NewImageRenderer`, Kiln maintains `render.Session` over a single software device and `scenemodel.Renderer` per scene. This boundary exposes capabilities not available through `ImageRenderer`:

- 16-bit linear `RGBA16Float` readback (`-format png16|hdr|exr`) and multi-layer OpenEXR AOV packing.
- Transparent RGBA backgrounds (`-transparent`) that keep sky IBL lighting.
- CPU FXAA (`-fxaa`), 6-face equirectangular panorama resampling and fog-volume shadow-sample tuning.
- Per-frame culling and draw statistics used by the `empty-render` guard and `inspect -render`.

## Concurrency and performance model

- NSGo's software device rasterizes each draw across all CPU cores ([nsgo-dev/nsgo#3076](https://github.com/nsgo-dev/nsgo/pull/3076), fixing [nsgo-dev/nsgo#3067](https://github.com/nsgo-dev/nsgo/issues/3067)). Vertex shading still runs serially per draw, though ([nsgo-dev/nsgo#3387](https://github.com/nsgo-dev/nsgo/issues/3387)), so a small frame of a dense mesh keeps about one core busy: one 64x64 cell of the 540,000-triangle pelican spends over 80% of its time in the vertex stage, and costs the same at 256x256.
- `kiln sprite` cells and `kiln frames` frames therefore render side by side (`cli/parallel.go`): up to `-workers` replicas of the scene, cutscene and `Session` (eight by default; `frames` only for frames up to 0.5 megapixels unless `-workers` is set) each render the next job and wait their turn to commit it, so writes, manifest entries, diagnostics and early stops happen in order exactly as in the serial loop, and each replica holds at most one result. Each replica holds the whole scene in memory (about 1.3 GB for the pelican). Scenes with smoke domains, whose rendering depends on the previous frame (`historyFree`), the path tracer, `-fast` (whose tile rasterizer already uses every core) and `-panorama` stay serial, and `-motion-blur` sub-frames run serially on each replica.
- Frame time scales with both triangle count and pixel count. High-poly sculpts should set a `triangles` budget before repeated full-quality rendering, or pass `-fast` during iterative modeling loops.
- `render.FastPreview` (`-fast`) bypasses the software GPU device, shadow maps, probe baking and post-processing with a pure-Go multi-core deferred visibility-buffer `32×32` tile rasterizer. It transforms each vertex once (including `Skin.JointMatrices` skinning), performs frustum, near-plane and backface culling, bins triangles in deterministic scene order across tiles, shades each visible pixel at most once (supporting `lit`, `clay`, `matcap`, `normal`, `silhouette`, `unlit`, `depth`, tangent-space normal maps and `-transparent`), and applies a lightweight screen-space ridge/valley cavity and depth-silhouette pass so 200k–1M triangle meshes preview in sub-second time while remaining bit-identical within each `GOARCH` regardless of worker scheduling.
- `Session` clears the renderer's LOD and visibility-range hysteresis history (`Renderer.ResetLODHistory`, `Renderer.ResetVisibility`) before every frame, sub-frame, stereo eye and pass, so a frame picks its LOD levels and visibility ranges from its own camera alone: frames render the same alone, in any order and on any replica, and a scene's `lodHysteresis` and visibility-range margins never change kiln's output.
- For `-motion-blur` on small raster frames (`render` and `frames`), `cli` keeps up to four scene/cutscene/`Session` replicas sharing baked probes, renders sub-frames in parallel and accumulates strictly in sub-frame index order so pixels match serial execution.
- Parallel sub-frames are disabled for `-all-cameras`, `-panorama`, path tracing and scenes with smoke domains. `SmokeDomain.SeekTime` advances simulation state incrementally from its prior pose, so out-of-order sub-frames on replicas would diverge.

## 2D scenes

- `scene.IsScene2DFile` routes a version 3 scene, or any scene with no 3D content (`SceneDoc.Has3D`, NSGo Game's own rule) that draws sprites, particles or tilemaps, to the 2D path; `render`, `frames`, `inspect` and `check` take it, and the other commands refuse it.
- `scene.Load2D` builds it with `sceneformat.Build` and NSGo Game's project resolver rooted at the nearest `game.yaml`, with the same skip-and-retry as 3D so each failing object becomes a diagnostic on its line; `anim` binds 2D timeline cutscenes through `cutscene.NewTimelinePlayer`.
- `render.Frame2D` scales the virtual viewport to fit `-size` (times `-ss`) and rasterizes `BuiltScene.Draw` with NSGo Game's deterministic canvas rasterizer (`softraster.RenderOps`, the one behind its golden tests), which samples sprites nearest. It keeps its own viewport fit rather than calling `sceneformat.RenderBuilt`, whose screenshot rasterizer (`softraster.Rasterize`) skips vertices and so `polygon2d` and `line2d` objects.

## Sprite sheets

- `kiln sprite -fit` (the default for orthographic sprites) measures the posed vertices of every frame along each direction's screen axes and places every direction's camera with `scene.PlaceOrthoCamera`, so the sheet shares one scale and one anchor pixel.
- `-pixel-art` shrinks, thresholds alpha, quantizes, dithers and outlines in `media` with integer arithmetic only, so its output depends only on the rendered cells.

## Determinism guarantees

- Within one `GOARCH`, identical scene, time and output size produce bit-identical pixels. `manifest.json` and `render -json` record `goarch` alongside frame hashes.
- Across architectures, arm64 fuses multiply-adds that amd64 rounds separately ([nsgo-dev/nsgo#3103](https://github.com/nsgo-dev/nsgo/pull/3103)), causing slight pixel differences.
- Cross-architecture tests hold poses to `1e-4` and keep pixel goldens at most `64x36`, compared via `gametest.AssertGoldenTolerant` (within 3 per channel, at most 0.5% off).
- Exact pixel equality is asserted only within one run (repeated frame, recycled device, `-only` vs full clip).
