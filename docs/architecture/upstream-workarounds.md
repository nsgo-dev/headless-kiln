# Upstream workarounds

Kiln tracks gaps in [NSGo](https://github.com/nsgo-dev/nsgo) and [NSGo Game](https://github.com/nsgo-dev/nsgo-game) here so workarounds can be removed once fixed upstream. Report new upstream bugs to those repositories and link the issue from every workaround.

| Upstream gap | Kiln workaround |
| --- | --- |
| [nsgo#3717](https://github.com/nsgo-dev/nsgo/issues/3717): NSGo's Direct3D 11 headless renderer accepts WARP (Microsoft Basic Render Driver) as hardware, and compiling the scene HLSL there takes over a minute per renderer ([nsgo#3718](https://github.com/nsgo-dev/nsgo/issues/3718)). | `hardwareRenderer` in `apps/kiln/internal/render/device.go` refuses that adapter, so `-device auto` falls back to the CPU and `-device gpu` fails. |
| [nsgo-game#3875](https://github.com/nsgo-dev/nsgo-game/issues/3875): anim3d's quadruped and custom bone profiles and chain retargeting, in NSGo Game 0.5.3, are not used by `anim.Retarget` yet, which maps humanoid roles only. | `autorig.QuadrupedBones` carries the quadruped profile's roles and its Tail chain, but a quadruped rig retargets onto the spine alone. |
| [nsgo-game#4030](https://github.com/nsgo-dev/nsgo-game/issues/4030): `scenemodel` neither exports nor reloads application-specific (underscore-prefixed) vertex attributes. | `scene.SetVertexScalarAttributeGLB` patches them into the GLB after export. |
| [nsgo-game#4031](https://github.com/nsgo-dev/nsgo-game/issues/4031): `physics3d.NewHingeJoint` reuses A's local axis for B, so hinges between differently oriented bodies turn about the wrong axis. | Rigid body constraints and ragdoll bakes build `HingeJoint` literals with each body's local axis. |
| [nsgo-game#4032](https://github.com/nsgo-dev/nsgo-game/issues/4032): `fluid3d` simulates gas only, with no liquid, free surface or obstacles. | `kiln liquidsim` runs its own FLIP solver in `scene.BakeLiquid`. |
| [nsgo-game#4033](https://github.com/nsgo-dev/nsgo-game/issues/4033): `gltf.Load` rejects `KHR_animation_pointer` channels and `ExportGLB` cannot write them. | `kiln matanim` patches the channels into the GLB JSON, and other Kiln commands cannot load its output yet. |
