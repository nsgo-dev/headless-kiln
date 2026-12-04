# Kiln

Kiln is a headless 3D modeling, rendering and animation tool for agents, built on NSGo Game: an agent writes a scene as text, Kiln renders it to images or frame sequences without a window or GPU, and reports what it built so the agent can check its work. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code.

## Principles

- Keep each app under `apps/`: the Kiln command line and its packages are the Go module in `apps/kiln`; run Go commands there.
- A website, when there is one, lives in `apps/website`, built with TanStack Start and Bun. Build web front ends with the TanStack stack, never Astro.
- Keep documentation at the repository root.
- Scenes are NSGo Game scene files. Kiln adds rendering, animation and diagnostics around them and does not fork the format.
- Output is deterministic: the same scene, time and size give the same pixels on every machine of one architecture (GOARCH), which `manifest.json` records. Across architectures the software GPU's fused multiply-adds change some pixels, so pose goldens, compared at 1e-4, carry the cross-architecture guarantee, and pixel goldens stay tiny (at most 64x36) and tolerant (`gametest.AssertGoldenTolerant` with each channel within 3 and at most 0.5% of pixels off).
- Report problems in NSGo to [nsgo-dev/nsgo](https://github.com/nsgo-dev/nsgo/issues) and in NSGo Game to [nsgo-dev/nsgo-game](https://github.com/nsgo-dev/nsgo-game/issues), and link the issue from any workaround here.

## Verification

From `apps/kiln`, run `go vet ./...` and `go test ./...`. CI runs the same on macOS, Windows and Linux, so a render test must hold on all three.

## Documentation

- Update a document only when a fact its reader needs changes, and repair what you touch instead of appending to it.
- Record user-visible changes in [CHANGELOG.md](CHANGELOG.md).
- Keep `README.md` and `README.zh-CN.md` equivalent; everything else, including code comments, is English.
