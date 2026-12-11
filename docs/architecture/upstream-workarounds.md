# Upstream workarounds

Kiln tracks gaps in [NSGo](https://github.com/nsgo-dev/nsgo) and [NSGo Game](https://github.com/nsgo-dev/nsgo-game) here so workarounds can be removed once fixed upstream. Report new upstream bugs to those repositories and link the issue from every workaround.

| Upstream gap | Kiln workaround |
| --- | --- |
| [nsgo#3717](https://github.com/nsgo-dev/nsgo/issues/3717): NSGo's Direct3D 11 headless renderer accepts WARP (Microsoft Basic Render Driver) as hardware, and compiling the scene HLSL there takes over a minute per renderer ([nsgo#3718](https://github.com/nsgo-dev/nsgo/issues/3718)). | `hardwareRenderer` in `apps/kiln/internal/render/device.go` refuses that adapter, so `-device auto` falls back to the CPU and `-device gpu` fails. |
| [nsgo-game#3875](https://github.com/nsgo-dev/nsgo-game/issues/3875): anim3d's bone profiles and `GuessBoneMap` know only humanoid roles. | `autorig.QuadrupedBones` in `apps/kiln/internal/autorig/quadruped.go` names its legs and tail itself; quadruped rigs are skinned and exported, and retarget onto the spine alone. |
| [nsgo-game#3881](https://github.com/nsgo-dev/nsgo-game/issues/3881): `scenemodel` has no getter for morph target deltas, and `ExportGLB` writes the morph base instead of an edited `Part.Mesh`. | `captureMorphs` in `apps/kiln/internal/scene/mesh_morph.go` reads targets back through `Drawable.PosedMesh` and re-sets them after every mesh edit. |
| [nsgo-game#3887](https://github.com/nsgo-dev/nsgo-game/issues/3887): `lightbake.UnwrapMesh` uses absolute area and chart-extent floors, so millimetre-scale triangles each become a chart. | `unfoldUnwrapper` in `apps/kiln/internal/scene/mesh_unfold.go` scales its flattened mesh so triangles are about one unit across before unwrapping. |
| [nsgo-game#3871](https://github.com/nsgo-dev/nsgo-game/issues/3871): `sprite.Frame` and `sprite.AnimationFrame` cannot record that a frame draws flipped. | `kiln sprite -mirror` records `flipX` per frame in its own atlas and the TexturePacker JSON, and a game sets `Sprite.FlipX` from it. |
