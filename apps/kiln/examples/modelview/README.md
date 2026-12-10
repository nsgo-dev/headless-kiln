# Embeddable `pkg/modelview` example

Run from `apps/kiln`:

```sh
go run ./examples/modelview
go run ./examples/modelview -mode canvas
go run ./examples/modelview -mode grid
```

- **Formats (`-mode formats`)**: CAD (`dial.cad.yaml`), sculpt (`clay_bird.sculpt.yaml`), assembly (`totem.assembly.yaml`), and `.glb` (`goggles.glb`) composited transparently over coloured rounded cards, resting as still images with no GPU surfaces until dragged or spun (`-spin`).
- **Scaled & Clipped (`-mode canvas`)**: Resting still models (wired to `DisplayScaleFunc` up to `3×`) and live spinning `gpu.View` models inside a scaled and panned parent with rounded clipped corners (`Overflow: core.Hidden`).
- **20 Models (`-mode grid`)**: Twenty resting models in a scrollable grid holding zero GPU surfaces.
