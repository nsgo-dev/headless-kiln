# Interactive preview app

`apps/preview` (`kiln-preview`) is a native desktop viewer built with NSGo and the shared `apps/kiln/pkg/modelview` component. It lets a person inspect a model or scene in real time right after an agent writes it, replacing turnaround sheets (`kiln views`) during interactive modeling loops while the CLI and `pkg/kiln` stay headless.

## Boundaries

- `cmd/kiln`, `internal/cli`, `pkg/kiln` and `pkg/previewipc` stay headless with no dependency on `pkg/modelview` or NSGo desktop and UI packages.
- `apps/preview` is a separate Go module that imports `pkg/kiln` for loading and diagnostics, and leaves the viewport, GPU or software fallback and camera gestures to `pkg/modelview`.
- `kiln preview <path>` bridges the two over a per-user local endpoint, switching or reloading the running window or launching one.
  - The protocol lives in `pkg/previewipc`, which imports only the standard library, so the CLI speaks it without UI code.
- `kiln views` stays for headless agent workflows and automated image generation.

## Scope

- **Inputs**: `.glb`, `.gltf`, `.obj`, `.stl`, `*.scene.yaml`, `*.sculpt.yaml`, `*.cad.yaml` and `*.assembly.yaml`, with an optional `-anim` cutscene.
- **Viewing**: auto-framing, studio lighting, orbit, pan and zoom, preset views, perspective or orthographic projection and turntable spin.
- **Controls**: shading modes, overlays, screenshots, and a playback bar shown only when an animation is loaded.
- **Live reload**: debounced file watching reloads in the background, keeps the camera, and keeps the last valid frame under an error banner when a save fails to compile.
- **Single instance**: repeated `kiln preview` calls reuse the open window.
- **Render device**: `kiln preview` passes its `-device` to the `kiln-preview` it launches; a reused window keeps the device it was launched with.
  - `auto` (the default) falls back to the software renderer and writes why to `kiln-preview.log`.
  - `gpu` exits at launch without a GPU and later shows GPU failures in the banner instead of falling back; `cpu` renders only in software.

## Single-instance endpoint

- **Protocol**: one line of JSON each way, with absolute paths; the window answers and closes the connection.
  - Opening the asset already shown reloads it and keeps the camera; another asset replaces it and is framed from the 3/4 view, keeping projection, shading and grid.
  - Either way the window comes to the front, and a failed load shows in the banner over the last asset that loaded.
- **Endpoint**: a directory per user, `$KILN_PREVIEW_DIR` when set.
  - On macOS and Linux it is `$XDG_RUNTIME_DIR/kiln` or `kiln-<uid>` in the temporary directory, created 0700 and refused when it is a symlink, someone else's or open to others; the endpoint is a Unix socket in it.
  - On Windows it is `kiln\preview` in `%LocalAppData%`, and the endpoint is a random loopback TCP port, named in a file with a random 256-bit token the server checks on every request.
- **One server**: the server holds an exclusive lock in the endpoint directory for its whole life, which the operating system drops when it exits or crashes.
  - Two instances started together race for the lock; the loser forwards its asset to the winner, retrying for up to three seconds, and exits.
- **Stale endpoints**: a server that takes the lock knows no other serves there.
  - On Unix it still dials a socket it finds and removes it only when nothing answers; on Windows it replaces the endpoint file without probing, since the port may belong to another program by now.
  - Clients treat a missing endpoint, a refused connection or an unreadable endpoint file as no instance.
- **Launching**: `kiln preview` looks for `kiln-preview` beside the `kiln` binary, then on `PATH`, and starts it detached with its output in `kiln-preview.log`.
  - A `kiln-preview` that fails within 1.5 seconds, such as one that cannot load the asset, makes `kiln preview` fail with the end of that log.
  - `-new-window` skips the endpoint, and the new window serves it only when no other does.
- **Bringing the window forward**: Windows lets a background process take the foreground only when the foreground process allows it, so the client calls `AllowSetForegroundWindow` for the server's process ID before sending.
  - NSGo's own single-instance handoff is disabled with a key per process: it carries no cutscene and would swallow `-new-window`.

## Non-goals

- Scene, mesh or material editing, undo, outliner trees or property inspector panels.
- Offline path tracing or image and video batch export, which `kiln` handles.
- `.app` bundle signing, file-type associations or desktop GUI CI jobs.
