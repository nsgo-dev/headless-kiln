# Interactive preview app

`apps/preview` (`kiln-preview`) is a native desktop viewer built with NSGo and NSGo Game's hardware GPU 3D renderer. It lets a human inspect a model or scene in real time right after an agent generates or updates it, replacing manual turnaround sheets (`kiln views`) during interactive modeling loops while keeping `apps/kiln` strictly headless.

## Boundaries

- `apps/kiln` remains a headless CLI and Go library with no desktop windowing dependency.
- `apps/preview` is a separate Go application under `apps/` that imports `apps/kiln/pkg/kiln` for asset loading and diagnostics, and renders the resulting `*scenemodel.Built` directly in an NSGo GPU view (falling back to software rendering when hardware GPU is unavailable).
- `kiln preview <path>` bridges the two: it talks to a running `kiln-preview` instance over a per-user local endpoint to switch or reload the active asset, or spawns `kiln-preview` when none is running.
- `kiln views` stays intact for headless agent workflows and automated image generation.

## Scope (v1)

- **Supported inputs**: `.glb`, `.gltf`, `.obj`, `.stl`, `*.scene.yaml`, `*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml`, plus optional `-anim <cutscene.yaml>`.
- **Viewport and camera**: auto-framed view with default studio lighting, orbit/pan/zoom/reset controls, 6 preset views (front, back, left, right, top, 3/4) with keyboard shortcuts, and perspective/orthographic toggle.
- **Minimal controls**: shading mode switch (`Lit`, `Clay`, `Wireframe`, `Normal`), ground grid and studio lighting toggles, and a playback bar shown only when an animation is loaded.
- **Live reload**: debounced file watching that reloads in the background, preserves the current camera pose, and keeps the last valid frame visible with a concise error banner when a save fails to compile.
- **Single-instance reuse**: repeated `kiln preview` invocations reuse the active window by default.

## Non-goals

- Scene, mesh, or material editing, undo/redo, outliner trees, or property inspector panels.
- Offline path tracing or image/video batch export (handled by `kiln`).
- `.app` bundle signing, file-type associations, or desktop GUI CI jobs.
