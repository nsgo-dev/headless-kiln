# Rendering and determinism

Kiln renders headless without a window. By default (`-device auto`) it rasterizes on NSGo's headless hardware renderer where there is a GPU, and otherwise, or with `-device cpu`, on NSGo's software GPU device. Offline path tracing (`-renderer pathtrace`) uses NSGo Game's `lightbake.RenderCamera`, on the CPU or on a GPU with ray queries, where one compute shader traces whole paths. The path tracer's `-denoise` is `denoisenet`: a small network with embedded weights that reads what `lightbake.PassDenoise` records with the picture (the diffuse light and the rest, how noisy each is, and the colors, normals and distances of the first surface that is not a mirror) and gives each pixel its own filter kernels at five sizes. It runs in Go under `-device cpu` and as compute shaders under `gpu` or `auto`, on the path tracer's GPU or one opened for the denoiser alone, within float32 rounding of each other. `denoisenet/train` holds the scripts and the recipe the weights come from. The older `-denoise-filter regression` and `atrous` live in `renderlookdev`, guided by rasterized buffers.

A path-traced frame is traced and shaded either all on the GPU or all on the CPU:

- `rendercore.OpenPathTracer` opens `NewComputeRenderer`'s device for `-device auto` and `gpu`. Where it has no ray queries both trace on the CPU and say why; only a machine with no GPU at all fails `gpu`.
- `CameraRenderOptions.HardwareWholePaths` keeps a scene the shader cannot draw off the device. NSGo Game's other paths trace on the GPU and shade on the CPU, with a round trip per bounce, and took longer than the CPU alone on the scene measured.
- `CameraImage.FallbackReason` names the first thing the shader lacks. `Common.PathFallback` records it and leaves the rest of the run on the CPU, so a clip changes device at most once and its manifest gives the reason.
- `Common.Tracer` keeps the meshes, textures and structure for rays from one trace to the next, and a studio frame is three traces or more, so trace through it rather than calling `RenderCamera`. What a pose moves is built again.
- The shader draws its own random numbers, so GPU pixels differ from the CPU's while their mean and noise agree. `TestPathTraceGPUMatchesCPU` holds the means together, and pixel goldens stay on `cpu`.

`-caustics` has NSGo Game build its photon map on the CPU before tracing, seeded from `-seed` in a fixed chunk order, so the map does not depend on the worker count and `cpu` frames stay bit-exact.

## Render devices

- `render.Options.Device` is `auto`, `gpu` or `cpu`; `render.Session` resolves it once and reports it in `DeviceInfo` and every frame's `Stats`. Its renderers and offscreen targets all live on that one device.
  - `auto` is the default of `pkg/kiln` sessions and of every CLI command but `sprite` and `batch`, whose output ships as assets.
  - An empty value means `cpu`, so renders without a `-device` flag, such as `compare`, stay on the CPU.
- `gpu.NewHardwareRenderer` and `gpu.NewComputeRenderer` return `ErrUnsupported` unless the program links one of NSGo's platform backends, and `pkg/kiln/gpu` is the only package that links one.
  - `cmd/kiln`, `internal/render`'s tests and library programs that want the GPU blank-import it; `pkg/kiln` does not, so importing the library never links a GPU.
  - `kiln-preview` needs none, since its NSGo window links a backend and its software renderer pins `cpu`.
  - `internal/cli`'s tests link none, and their `TestMain` stops if one gets linked, because tests that leave `-device` at `auto` rely on running without a GPU.
  - `OpenRayQueryDevice` and `OpenPathTracer` open `rendercore.NewComputeRenderer`: Vulkan on Windows and Linux, where `NewHardwareRenderer`'s device has no ray queries. That device draws nothing, so the fragment-shader ray traversals need `NewHardwareRenderer`; so do kiln's compute solvers, since `liquidsim`'s dam break sloshes on far longer on Vulkan than on the CPU or OpenGL.
  - Hardware render tests skip when the constructor fails, and tests replace both constructors to simulate a machine without a GPU.
- With no hardware GPU, `gpu` fails with `render.ErrNoHardwareGPU` and `auto` falls back to the software GPU, recording why in `DeviceInfo.Fallback`.
  - Both fall back for what the hardware renderer cannot draw: frames over its texture limit, missing MSAA, depth or float targets, and the shading modes kiln draws with its own CPU rasterizers.
  - The CLI records `-fast` and 2D scenes as CPU renders, and path tracing as the device that traced it.
- The hardware surface is single-sampled, so a multisampled direct frame renders into an offscreen target with a resolve texture for readback.
- One run never mixes devices: the CLI pins the device the first session chose, every replica and later `batch` job opens on it, and a session that opened elsewhere fails the run.
  - On the GPU, `frames` and `sprite` default to one replica and motion-blur sub-frames stay serial: replicas would queue on one GPU and still hold a whole scene each.
- GPU pixels differ from the software GPU's on a few triangle-edge pixels and depend on the GPU and driver, so goldens and determinism tests stay on `cpu`.

## Bake devices

`bakemaps -device` (default `cpu`, as for other commands whose output ships as a game asset) traces the bake's rays where `sceneassembly.BakeMapsOptions.Device` says, opening the hardware GPU through `rendercore.OpenRayQueryDevice`, or through `OpenPathDevice` where there are no ray queries.

- One texel's code runs on the CPU either way: its queries go through a `bakeTracer`, which on `cpu` traverses the float64 tree of `sculpt/raytree` directly, so `cpu` maps stay bit-exact.
- On the GPU, a fragment shader traverses a float32 copy of the BVH, one ray per fragment, with slack on boxes, ray intervals and barycentrics. Positions and ray origins are stored relative to the BVH's centre, so float32 error scales with the mesh's size rather than its distance from the origin. It returns only the triangle it picks.
  - The CPU intersects that triangle again in float64 and keeps the hit when it accepts it. Otherwise, or when the hit lies on an edge another triangle shares, or the shader flags another candidate within float32 precision of it (marked in the hit's alpha byte), it traverses the BVH itself, which also keeps the CPU's lower-index rule for duplicated faces.
  - A GPU hit can differ from the CPU's only where float32 error makes the shader miss the CPU's closest triangle, at a ray grazing it or its edge: it then reports the triangle behind it, or none. That stays under 0.1% of texels; `sceneassembly`'s tests link `pkg/kiln/gpu` to hold that and skip without a GPU.
- On a GPU with ray queries, a compute shader traces the same ray records against one BLAS per BVH instead (`bakemaps_rayquery.go`). Every candidate reaches the shader, which applies the facing test and flags ties as the fragment shader does, so the CPU checks its picks the same way; the tests run both traversals.
- Occlusion rays need no record of their own there: `bakemaps_gather.go` uploads one per texel sample, makes the hemisphere's directions in the shader and returns two bits a ray, met and undecided. The shader calls a hit only what its float32 error cannot move out of the triangle or the ray's interval; the CPU traces the undecided rays again.
- `BakeMaps` bakes an atlas in bands of `bakeBandTexels` texels (`bakemaps_atlas.go`). Each map's `atlasSink` keeps the rows a margin still reaches, so the images do not depend on the bands; the tests bake in bands of one row to hold that.
- The glossy and transmission maps trace paths (`bakemaps_lightpath.go`, `sculpt/lightpath`), all paths of a texel one surface at a time, so a lane hands over whole batches of rays. `kiln bake -passes` runs the same code over a scene's static objects, on the atlases of lightbake's sidecar.
- Up to eight worker goroutines take 8192 texels at a time. The rays that project them go to the GPU together, and plain occlusion is written when its records come back, so most texels never wait. One that needs more rays waits as a coroutine, up to 4096 to a worker; their stacks fall out of the cache meanwhile, which costs more processor time than the rays. The calling goroutine owns the device and runs one batch at a time.
- Without a GPU that has fragment storage buffers, or with a BVH too large to index in float32, `auto` bakes on the CPU and records why; `gpu` fails.
- `sceneassembly.AOTracer` lends the same traversal to the ambient-occlusion bakes outside `bakemaps`: `kiln cad -bake-ao` and `-vertex-ao` and `kiln vcolor`'s `ao` fields take `-device` (default `cpu`). Its `Each` runs one item (texel or vertex) per lane, so its CPU path keeps each item's rays and results bit for bit. `kiln vcolor` keeps its own `SurfaceBVH` on the CPU and builds a `BakeBVH` only for the GPU.

`kiln bake -device` (default `cpu` for the same reason) hands the hardware GPU from `rendercore.OpenRayQueryDevice` to NSGo Game's lightmap and probe bake as `lightbake.Options.Hardware`. That bake has only a ray query compute path, so a GPU without ray queries counts as none. lightbake still bakes scenes its shader cannot shade (a point or spot light with a radius, blended materials, `bake: mixed` lights and the like) on the CPU and gives the reason in `Stats.FallbackReason`, which `kiln bake` reports as `deviceFallback`.

`kiln liquidsim -device` (default `cpu`) runs `sceneboids.BakeLiquid`'s FLIP substeps in kiln's own compute shaders (`liquid_gpu_wgsl.go`) rather than NSGo Game's `gpufluid.GPULiquidDomain`, which seeds only spheres and boxes and has no per-step inflows, viscosity or CFL substeps on the GPU (nsgo-dev/nsgo-game#4032).
- On the CPU every loop runs in blocks of a fixed size (`parallelBlocks`), so sums round alike on any number of cores. `liquid_pressure.go` solves the pressure by conjugate gradients with an aggregation multigrid preconditioner, about ten iterations at any resolution.
- The shaders mirror the CPU step in float32: fixed-point atomic splatting, the same boundaries, viscosity and extrapolation, and the CPU's pressure system and density correction solved by Jacobi-preconditioned conjugate gradients. They still hold liquid to ceilings, whose films `loosen` lets fall on the CPU, and take steps of one cell where the CPU takes up to three on fine grids.
- The CPU keeps seeding, inflow refills from the GPU's cell counts, the exact mesh push-out of particles the GPU flags within a cell of an obstacle, and meshing, which reads the particles back once a frame.
- Obstacles that a clip moves run on the CPU only: `liquid_moving.go` rebuilds their distance field every substep, and `BakeLiquid` returns `ErrLiquidMovingGPU` for `-device auto` to fall back on.
- Spray, foam and bubbles (`liquid_foam.go`) follow each simulated frame and never act on the liquid: they read its particles, its faces' velocities and the level set `Surface` left, so they work on both devices.
- `liquid_slim.go` merges the surface's triangles to 15 % where that moves it less than 0.04 of a cell, and `liquid_glb.go` writes `KHR_mesh_quantization` attributes, which needs each frame's meshes on a node below the one the clip scales.
- `liquid_gpu_test.go` holds the GPU to the CPU's particle counts, within 10% of its surface volume and half a cell of its liquid's centre on the dam-break test; it skips without a GPU.

`kiln clothsim -device` (default `cpu`) runs `sceneclothproxy.SimulateCloth`'s frames on NSGo Game's `gpuxpbd.GPUSoftSim` (`cloth_gpu.go`) with kiln's distance constraints, tethers, inverse masses, pins, gravity, damping and floor.
- Each constraint's PBD stiffness k becomes the XPBD compliance that removes the same share k of its error in a substep, and the per-substep damping becomes GPUSoftSim's damping rate. Neither solver's stiffness alone holds a hanging sheet as its grid gets finer, since the rows nearest a pin hold up every row beyond them (a 64x64 curtain sagged 0.4 m below its rest hem on the GPU and 1.0 m on the CPU, #3115), so both also tie each free particle to the nearest pin of each of up to four groups of pins with a long-range tether (`cloth_tether.go`) 2% longer than their rest distance: the straight line on a flat preset sheet, or on an imported mesh, which may be curved, the shortest path along its edges. The CPU keeps cloth at its length by substeps rather than sweeps (`cloth_solve.go`): without `-substeps` it takes 0.4 per edge along the longest side, of one sweep each, in graph-coloured order, which stretches a sheet about 1.2% at any resolution, with bending kept at the stiffness it has at 4 substeps; `-substeps n` takes n of six sweeps. A tearing sheet's tethers give as far as `-tear-threshold`, so it can still tear. On the GPU the tethers on a shared pin take one colour batch, as GPUSoftSim's colouring lets constraints share a pinned particle. The tethers leave little room to what still differs: convergence (XPBD compliance against Gauss-Seidel sweeps of a stiffness), float32 and the floor's friction model. The particles are read back once a frame, and `collisionHits` counts the free particles resting on the floor at each frame's end.
- `gpuxpbd` adds only a constant acceleration to gravity, collides only with spheres and planes and takes its particles once, so `ClothGPUGap` keeps aerodynamic wind, mesh obstacles, pressure, self collision, tearing and `-body` on the CPU: `auto` records it as `deviceFallback` and `gpu` fails.
- `cloth_gpu_test.go` holds the GPU's vertices within 0.25% of the sheet's size of the CPU's on average and 1% at worst on a hanging curtain, a drape falling onto the floor and a looping banner; it skips without a GPU.

`kiln smokesim` steps its gas with its own solver (`smokesim/gas.go`): MacCormack advection with advection-reflection, exact pressure (`poisson.go`) and steps from the speed, each product rounded explicitly so every `GOARCH` computes the same bits. For the picture alone `smokesim/detail.go` carries the smoke and fuel on a grid twice as fine along the same flow, with curl-noise eddies as strong as its shear; its noise, like that of `-turbulence`, is the same only within a `GOARCH`. `-solver nsgo` steps it on NSGo Game's `fluid3d.Domain`, and with `-device gpu` on `gpufluid.GPUDomain` (`smokesim/gpu.go`), the same passes on the same staggered grid in float32.
- The Sim's own `fluid3d.Domain` stays on the CPU as an unstepped mirror. Before a step that emits, `ReadGrids` brings the GPU's grids back into it, Kiln's emitters set its density and heat as on the CPU, and `WriteGrid` sends both back; frames read the grids once more and render on the CPU. Emitting through `SourceMask` sources would skip the readback, but they add a seeded velocity jitter wherever vorticity is set, which the CPU path never adds.
- `ReadGrids` and `WriteGrid` reach velocity only at cell centres, so `SmokeGPUGap` keeps whatever uses the face velocities on the CPU: fire, whose fuel Kiln advects along them, motion vectors, which sample them, and an emitter's velocity and `-turbulence`, which blend the faces around it. The default `-turbulence 0.3` is one of them, so `-device gpu` needs `-turbulence 0`.
- `gpu_test.go` holds every voxel's density, temperature and velocity within 2e-5 of their peaks over 32 steps of an open plume and a closed, dissipating burst, and the colour within one level; an Apple M1 Max stays within 7.8e-6 and an AMD Radeon RX 6900 XT within 4.9e-6, with identical colours. It skips without a GPU.
- The readback is what limits the gain: at 64x128x64 cells an M1 Max takes about 6 ms to step, 8 ms to read back and 1.4 ms to write, and a 32-frame bake ran 1.3 to 2 times faster than `-device cpu` there; on a busy Ryzen 9 3900X with a discrete Radeon RX 6900 XT the readback took 28 ms and the same bakes ran 3 to 5 times slower, though `-resolution 64` was still 1.3 times faster.

## Why `render.Session` wraps `scenemodel.Renderer`

Kiln keeps `render.Session` over one device and a `scenemodel.Renderer` per scene rather than NSGo Game's `scenemodel.ImageRenderer`, which offers transparent backgrounds, FXAA, linear HDR readback and frame statistics ([nsgo-dev/nsgo-game#3673](https://github.com/nsgo-dev/nsgo-game/issues/3673)) but not what Kiln builds on them:

- Supersampling (`-ss`) averaged in float space, with outline widths scaled to match, and `-format png16` tone-mapped on the CPU on every path.
- Multi-layer OpenEXR AOV packing, equirectangular panorama resampling and fog-volume shadow-sample tuning.
- Transparent backgrounds that keep sky IBL lighting, and CPU FXAA independent of the scene's `environment.antialiasing`.
- LOD and visibility-range history cleared before every pass (see below), and the culling and draw statistics the `empty-render` guard and `inspect -render` read.

## HDR glare

- `-glare` sets `rendercore.Options.Glare`, which routes every format through the RGBA16Float target (`Options.FloatPath`), as `png16`, `hdr`, `exr` and false colour do.
- `Frame16` computes the glare on the CPU (`rendercore.ComputeGlare`) from the supersampled linear readback, before tone mapping and supersample averaging, so it is the same on every device; each output pixel depends only on the input, so its row bands run in parallel without changing a bit.
- `resolvePNG16` adds it to the linear colour before tone mapping; over the display-referred clear colour it adds what tone mapping makes of the glare on top of that colour's linear light, so a pixel without glare keeps the clear colour exactly. `resolveLinear` adds it to `hdr` and `exr`, weighted by coverage when transparent.
- A glared `png` gets the lens chain, screen effects, cavity and then FXAA of the 8-bit path through `finishLDR`; `png16` keeps skipping them.
- The blur and ray passes skip the terms that read only black pixels outside the bright rectangle, so their cost follows the highlights; the CLI refuses `-bg-color` and `-bg-image`, which composite after tone mapping and would clip the glare to coverage.

## Studio floor

A model file under the studio lights is drawn without a background, and `OutputFlags.ApplyPostOverlays` lays the paper and its shadow under it, so every renderer shows the same floor.

- `renderlookdev.GroundShadow` traces the key light and the room from a grid of floor texels once per pose, on the CPU on every device, and smooths the grain of its rays but not the shadow's edges; `ApplyStudioFloor` looks the shadow up for each pixel.
- `GroundShadow.Occlude` darkens the rasterizer's creases by rays from each visible pixel. The path tracer skips it, as it traces the room itself: `rendercore.TraceStudio` takes what the room behind the model adds out again. `scenecore7.StandOnPaper` makes the paper the lower half of that room, so metal reflects it and light bounces off it; the baked reflections show the softboxes as bright against the paper as in the other studios (`roomKey.panels`).
- The rasterizer lights the model with the baked room and directional lamps, which traced gloss shows as white points and sparks. So for the path tracer `scenecore7.TracedStudio` hangs them in the room as softboxes that lay the same light on matte surfaces, and blurs the room's panels. `-caustics` keeps the lamps, where its photons start.
- `scenecore7.StudioLookOf` measures the model's surfaces once for a run. White is brighter under the rig than a picture can hold, so a white model gets less exposure and a knee (`StudioExposure`; white fur, told by its surface for its size, loses less light), which `Session` applies on its float path and the path tracer in `OutputFlags.toneMap`; an explicit `-tonemap` turns it off. In the default studio, where the key gives about three times the light of the room, it also lifts a model that is darker than the picture could show, by half a stop, or a little more for white and metal; a model black nearly all over (`nearBlack`) gets more light from everything but the key. A sky of the scene cannot be exposed for the model, so there the lamps burn brighter instead. Polished metal gets a traced room with clean-edged panels, dark walls and a horizon (`drawRoom`) instead of the blurred one. An upright plate mirrors only the paper, so `hangCard` adds a soft gradient to what mirrors of it, less its nine lowest spherical harmonics, which keeps matte surfaces as they are; the path tracer hangs it only for metal, since it would show through glass.
- `scenecore8.ModelCamera` is the camera of a model file without one: the more upright the model, the lower it stands and the longer its lens, and `StageMargin` gives a tall one more of the frame.
- `OutputFlags.SetStage` finds the floor's height and the outline a clip's camera frames over all the poses of the run before the first frame, so neither moves from frame to frame.
- `scenecore7.PaperFor` picks one of three nearly grey sheets by how warm the surface is on average and by its shares that are as pale as oat, or glass; the limits leave room for a part or two painted anew. `-paper` replaces it in `NewStudioFloor`, before the paper joins the room, so the picture and the light agree. It is an error where no floor is drawn.
- A path-traced `kiln turntable` of a model file turns the model (`scenecore2.TurnModel`) and not the camera, since the softbox room does not turn: the highlights and the paper stand still. The engine builds its scene, BVH and textures afresh in each `lightbake.RenderCamera`, so a frame costs that much more than its samples.
- `mediacore.WriteDitheredGIF` picks between two palette colours per pixel by a blue-noise threshold fixed to the screen, in integers, so a pixel that does not change keeps its colour and every architecture writes the same bytes. It mixes no colours far apart in brightness, which would show as specks. `mediacore.WriteGIF`, for pixel art, takes the nearest colour.

## Concurrency and performance model

- NSGo's software device rasterizes each draw across all CPU cores and shades vertices in parallel, but small targets rasterize on one goroutine, so a small frame still keeps about one core busy.
- `kiln sprite` cells and `kiln frames` frames therefore render side by side (`internal/parallel`) on up to `-workers` replicas of the scene, cutscene and `Session`.
  - Each replica renders the next job and waits its turn to commit it, so writes, manifest entries, diagnostics and early stops happen in serial order.
  - Each replica holds the whole scene in memory (about 1.3 GB for the pelican), so `frames` uses replicas only for small frames unless `-workers` is set.
  - Smoke domains, whose rendering depends on the previous frame, the path tracer, `-fast` and `-panorama` stay serial.
- Frame time scales with both triangle count and pixel count. High-poly sculpts should set a `triangles` budget before repeated full-quality rendering, or pass `-fast` during iterative modeling loops.
- `render.FastPreview` (`-fast`) bypasses the software GPU, probe baking and post-processing with a pure-Go multi-core deferred tile rasterizer, so 200k–1M triangle meshes preview in under a second.
  - It bins triangles across tiles in deterministic scene order, so its output stays bit-identical within each `GOARCH` whatever the worker scheduling.
  - It shades only a subset of the full renderer's modes and materials; translucent layers, glass refraction and screen-space misses trade exactness for fixed per-ray budgets, so heavy glass and transparent overlap grow its memory and cost.
- `Session` clears the renderer's LOD and visibility-range hysteresis before every frame, sub-frame, stereo eye and pass.
  - A frame then picks its LOD levels from its own camera alone, so it renders the same alone, in any order and on any replica.
- `OutputFlags.FitDepthRange` fits the range of a depth picture or pass (`renderpasses.DepthFit`, a small G-buffer per view) over up to 32 times spread through the whole clip, not over the frames asked for, so frames of separate runs share a range; `Options.DepthNear` and `DepthFar` left at zero, as through `pkg/kiln`, still map the camera's planes.
- For `-motion-blur` on small frames, `cli` renders sub-frames on up to four replicas sharing baked probes and accumulates them in sub-frame order, so pixels match serial execution.
  - Parallel sub-frames are disabled for `-all-cameras`, `-panorama`, path tracing and smoke domains, which advance from their prior pose.

## 2D scenes

- `scene.IsScene2DFile` routes a version 3 scene, or one without 3D content that draws sprites, particles or tilemaps, to the 2D path; `render`, `frames`, `inspect` and `check` take it, and other commands refuse it.
- `scene.Load2D` builds it with NSGo Game's project resolver rooted at the nearest `game.yaml`, retrying past failing objects as in 3D so each becomes a diagnostic on its line.
  - It reads tileset and tile map images into bytes itself, because that resolver leaves them as URIs the rasterizer cannot load.
- `render.Frame2D` fits the virtual viewport to `-size` and rasterizes with NSGo Game's deterministic canvas rasterizer (`softraster.RenderOps`).
  - It keeps its own viewport fit rather than `sceneformat.RenderBuilt`, whose screenshot rasterizer skips vertices and so `polygon2d` and `line2d` objects.

## Sprite sheets

- `spritesheet.Bake` does the work of `kiln sprite` and `kiln.BakeSprite`; each passes its own scene loader, so the CLI keeps its model-file framing and the library its `LoadAsset`.
- `-fit` measures each subject's posed vertices over every frame of every clip, so a subject keeps one scale and one anchor pixel across clips; `-ppm shared` takes the subjects' smallest scale.
- Several clips pose one scene: a clip resets the one posed before it, so every cell depends only on its clip and frame.
- `-mirror` renders the directions from the front to the back and lists the others as `flipX` frames of their mirror images, which assumes left-right symmetry.
  - As in NSGo Game's `sprite.Frame`, a mirrored frame's other fields describe the stored, unmirrored picture, which loaders mirror with the frame.
- `-points` become Aseprite slices with a key on every frame, since `sprite.LoadAtlas` carries a key's point until the next key.
- `-pixel-art` processes cells in `media` with integer arithmetic only, so its output depends only on the rendered cells.

## Determinism guarantees

- These guarantees hold for `-device cpu`. A `gpu` run's `manifest.json` names `nsgo-hardware` as its renderer and records the device, backend and adapter, as a sprite atlas does whatever its device, since pixels then compare only on the same GPU and driver.
- Within one `GOARCH`, identical scene, time and output size produce bit-identical pixels. `manifest.json` and `render -json` record `goarch` alongside frame hashes.
- Across architectures, arm64 fuses multiply-adds that amd64 rounds separately ([nsgo-dev/nsgo#3103](https://github.com/nsgo-dev/nsgo/pull/3103)), causing slight pixel differences.
- Cross-architecture tests hold poses to `1e-4` and keep pixel goldens at most `64x36`, compared via `gametest.AssertGoldenTolerant` (within 3 per channel, at most 0.5% off).
- Exact pixel equality is asserted only within one run (repeated frame, recycled device, `-only` vs full clip).
