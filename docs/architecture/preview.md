# Interactive preview app

`apps/preview` (`kiln-preview`) is a native desktop viewer built with NSGo and the shared `apps/kiln/pkg/modelview` component. It lets a human inspect a model or scene in real time right after an agent generates or updates it, replacing manual turnaround sheets (`kiln views`) during interactive modeling loops while keeping the CLI and `pkg/kiln` strictly headless.

## Boundaries

- `cmd/kiln`, `internal/cli`, `pkg/kiln` and `pkg/previewipc` remain headless with no dependency on `pkg/modelview` or NSGo desktop/UI packages.
- `apps/preview` is a separate Go application under `apps/` that imports `apps/kiln/pkg/kiln` for asset loading and diagnostics and delegates 3D viewport rendering, GPU/software fallback and pointer camera gestures to `apps/kiln/pkg/modelview`.
- `kiln preview <path>` bridges the two: it talks to a running `kiln-preview` instance over a per-user local endpoint to switch or reload the active asset, or spawns `kiln-preview` when none is running. The protocol lives in `apps/kiln/pkg/previewipc`, which imports only the standard library, so the CLI speaks it without any UI code.
- `kiln views` stays intact for headless agent workflows and automated image generation.

## Scope (v1)

- **Supported inputs**: `.glb`, `.gltf`, `.obj`, `.stl`, `*.scene.yaml`, `*.sculpt.yaml`, `*.cad.yaml`, `*.assembly.yaml`, plus optional `-anim <cutscene.yaml>`.
- **Viewport and camera**: auto-framed view with default studio lighting, orbit/pan/zoom/reset controls, 7 preset views (front, back, left, right, top, 3/4, bottom), perspective/orthographic toggle, and continuous turntable auto-spin.
- **Minimal controls**: shading mode switch (`Lit`, `Clay`, `MatCap`, `Wireframe`, `Normal`, `Unlit`, `UV`, `Face`, `AO`, `Weights`), overlays (ground grid, wireframe-on-shaded, bounds AABB, skeleton/bones, colliders, stats HUD), studio lighting toggle, PNG screenshot capture, and a playback bar (multi-clip switcher, frame-stepping, playback speed) shown only when an animation is loaded.
- **Live reload**: debounced file watching that reloads in the background, preserves the current camera pose, and keeps the last valid frame visible with a concise error banner when a save fails to compile.
- **Single-instance reuse**: repeated `kiln preview` invocations reuse the active window by default.
- **Render device**: `-device auto` (the default of both `kiln preview` and `kiln-preview`) renders in the GPU view and falls back to the software renderer, writing why to `kiln-preview.log`; `-device gpu` exits at launch when `gpu.NewHardwareRenderer` finds no GPU and later shows a GPU failure in the error banner instead of falling back; `-device cpu` renders only in software. `kiln preview` passes its `-device` to the `kiln-preview` it launches; a reused window keeps the device it was launched with.

## Single-instance endpoint

- **Protocol**: one line of JSON each way. `kiln preview` sends `{"version":1,"action":"open","path":…,"anim":…}` with absolute paths; the window answers `{"version":1,"ok":…,"error":…,"pid":…}` and closes the connection. Opening the asset already shown reloads it and keeps the camera; another asset replaces it and is framed from the 3/4 view, keeping projection, shading and grid. Either way the window comes to the front (`desktop.OrderFront`). A load that fails shows in the error banner over the last asset that loaded.
- **Endpoint**: a directory per user, `$KILN_PREVIEW_DIR` when set. On macOS and Linux it is `$XDG_RUNTIME_DIR/kiln`, else `kiln-<uid>` in the temporary directory, created 0700 and refused when it is a symlink, someone else's or open to others; the endpoint is the Unix socket `preview.sock` in it. On Windows it is `kiln\preview` in `%LocalAppData%`, and the endpoint is a loopback TCP port on a random port, named in `preview-endpoint.json` together with a random 256-bit token the server checks on every request and the server's process ID.
- **One server**: the server holds an exclusive lock on `preview.lock` in the endpoint directory for its whole life (`flock` on Unix, a file opened without sharing on Windows). Two instances started together race for the lock and only one wins; the other forwards its asset to the winner, retrying for up to three seconds while the winner is still starting, and exits. The operating system drops the lock when its holder exits or crashes.
- **Stale endpoints**: a server that takes the lock knows no other serves there. On Unix it still dials a socket it finds and removes it only when nothing answers; on Windows it replaces the endpoint file without probing, since the port may have gone to another program. Clients treat a missing endpoint, a refused connection or an unreadable endpoint file as no instance.
- **Launching**: `kiln preview` looks for `kiln-preview` beside the `kiln` binary, then on `PATH`, and starts it detached (a new session on Unix, no console on Windows) with its output in `kiln-preview.log` in the endpoint directory. A `kiln-preview` that exits with a failure within 1.5 seconds, such as one that cannot load the asset, makes `kiln preview` fail with the end of that log. `-new-window` skips the endpoint, and the new window serves it only when no other does.
- **Bringing the window forward**: Windows lets a background process take the foreground only when the foreground process allows it, so the client calls `AllowSetForegroundWindow` for the server's process ID before sending. NSGo's own single-instance handoff (an app ID with `nsgo.InstanceKey`) is disabled with a key per process: it carries no cutscene and would swallow `-new-window`.

## Non-goals

- Scene, mesh, or material editing, undo/redo, outliner trees, or property inspector panels.
- Offline path tracing or image/video batch export (handled by `kiln`).
- `.app` bundle signing, file-type associations, or desktop GUI CI jobs.
