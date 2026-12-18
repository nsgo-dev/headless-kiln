# Hop: a 2D scene

A coin rolls along a row of grass blocks in one second. The scene is `hop.scene.yaml`, a version 3 NSGo Game scene file with no 3D content: two layers of sprites in a 64x36 virtual viewport over a sky `backgroundColor`. The sprites come from `tiles.json`, a TexturePacker JSON Hash atlas whose `meta.image` is the 16x8 `tiles.png`, and the motion is the timeline cutscene `hop.cutscene.yaml`, one actor track that walks the coin from x=4 to x=52.

## Run it

From `apps/kiln` (the output lands in the repository's ignored `out/`):

```sh
go run ./cmd/kiln check   examples/hop/hop.scene.yaml -anim examples/hop/hop.cutscene.yaml
go run ./cmd/kiln inspect examples/hop/hop.scene.yaml -anim examples/hop/hop.cutscene.yaml -fps 4 -track coin -json
go run ./cmd/kiln render  examples/hop/hop.scene.yaml -anim examples/hop/hop.cutscene.yaml -t 0.5 -size 256x144 -o ../../out/hop.png
go run ./cmd/kiln frames  examples/hop/hop.scene.yaml -anim examples/hop/hop.cutscene.yaml -size 256x144 -gif -o ../../out/hop
```

Kiln draws the scene the way an NSGo Game build does, through `sceneformat.Build` and `BuiltScene.Draw`, and rasterizes the drawing on the CPU with NSGo Game's deterministic canvas rasterizer. The virtual viewport is scaled to fit `-size`, so 256x144 is the 64x36 scene at four times, every texel a crisp 4x4 block. The example's tests in `internal/cli/clitests9/scene2d_test.go` hold `check` clean, follow the coin with `inspect -track`, and compare a 64x36 frame with a golden.
