# Deathwing

A Deathwing-inspired volcanic black dragon sculpted, rigged, textured and animated with Kiln. The character hovers in a seamless 2 second loop (48 frames at 24 fps) with phase-lagged multi-joint wingbeats, counter-phase hover bob, subtle predatory head sway, jaw breathing and dynamic tail undulation.

## Run it

From `apps/kiln`:

```sh
# Rebuild the skinned GLB meshes with 2048px baked color, normal and ORM/AO maps
go run ./cmd/kiln sculpt examples/deathwing/deathwing.sculpt.yaml -o examples/deathwing/deathwing.glb -color-texture 2048 -normal-map 2048 -orm-map 2048
go run ./cmd/kiln sculpt examples/deathwing/deathwing-magma-hot.sculpt.yaml -o examples/deathwing/deathwing-magma-hot.glb
go run ./cmd/kiln sculpt examples/deathwing/deathwing-magma-veins.sculpt.yaml -o examples/deathwing/deathwing-magma-veins.glb

# Validate scene, skeleton and loop seam
go run ./cmd/kiln check examples/deathwing/deathwing.scene.yaml -anim examples/deathwing/deathwing.cutscene.yaml -fps 24 -loop

# Compare silhouettes against the orthographic concept turnaround
go run ./cmd/kiln compare examples/deathwing/deathwing.glb examples/deathwing/refs/deathwing.reference.yaml -o ../../out/deathwing-compare.png

# Render hero still and looping animation (use -device gpu on machines with Metal/D3D11/EGL)
go run ./cmd/kiln render examples/deathwing/deathwing.scene.yaml -anim examples/deathwing/deathwing.cutscene.yaml -fps 24 -loop -frame 22 -device auto -size 1024x1024 -msaa 4 -o ../../out/deathwing-hero.png
go run ./cmd/kiln frames examples/deathwing/deathwing.scene.yaml -anim examples/deathwing/deathwing.cutscene.yaml -fps 24 -loop -device auto -size 600x600 -msaa 4 -gif -o ../../out/deathwing
```

## How it is built

- `refs/deathwing-concept.png` and `refs/deathwing-turnaround.png` are the concept illustration and orthographic front/left turnaround sheet linked by `refs/deathwing.reference.yaml`.
- `deathwing.sculpt.yaml` sculpts the dragon symmetrically (`mirror: x`) with a 29-bone rig (`root`, `chest`, `neck_1`, `neck_2`, `head`, `jaw`, 4-segment left/right wings, forelimbs, digitigrade hind legs and 4-segment tail). Separate high-resolution shells (`jaw_armor`, `chest_armor`, `throat_scales`, `wing_armor`, `horns_and_spikes`, `wing_membranes`) keep the bolted Elementium iron lower jaw, riveted chest cuirass, layered pauldrons, ribbed horns, dorsal spines and tattered wing membranes crisp without welding into the obsidian hide.
- `deathwing-magma-hot.sculpt.yaml` and `deathwing-magma-veins.sculpt.yaml` share the exact same 29-bone rig and separate two-temperature emissive lava layers (`materials/magma-hot.material.yaml` for the predator eyes, inner mouth furnace and central chest Y-rift; `materials/magma-veins.material.yaml` for the branching chest/belly cracks, throat grooves, wing membrane lightning veins and tail fissures).
- `deathwing.scene.yaml` stages the rig under dramatic cool ash-sky key/rim lighting, volcanic under-bounce and dynamic magma point lights.
- `deathwing.cutscene.yaml` plays `hover.animation.yaml` across all three rigged meshes and magma lights in lockstep over a periodic 2 second loop.
