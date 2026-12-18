# Pelican on a bicycle

![A brown pelican pedalling a teal city bike on a beach](../../../../docs/images/pelican.gif)

A pelican pedals a bicycle in a 2 second loop: 24 frames at the default 12 fps. The scene is `pelican.scene.yaml`, an NSGo Game scene file, and the motion is the NSGo Game timeline cutscene `pelican.cutscene.yaml`, which plays the animation files `spin.animation.yaml` and `ride.animation.yaml` and solves the legs with ik tracks.

## Run it

From `apps/kiln` (the output lands in the repository's ignored `out/`):

```sh
go run ./cmd/kiln sculpt  examples/pelican/models/head.sculpt.yaml -o examples/pelican/models/head.glb
go run ./cmd/kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
go run ./cmd/kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
go run ./cmd/kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -only 1,7,13,19 -size 320x180 -o ../../out/pelican-keys
go run ./cmd/kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif -o ../../out/pelican
```

`check` sweeps every frame on the CPU in well under a second and prints only a `coarse-shadow` info: the axles are narrower than four shadow-map texels. The last command renders 24 frames at 960x540 internally (480x270 with 2x supersampling), about 17 s a frame on four cores, and writes `anim.gif`, `contact.png`, the frames and `manifest.json`.

## How it is built

The bicycle faces +X with its right side towards +Z, so the wheels and the crank turn about local Z.

- The pelican is five sculpts in `models/`, smooth-blended SDF solids built by `kiln sculpt` into the committed `.glb` files the scene loads; rebuild a part as the first command above does for the head. `head` carries the long hooked bill, the lower jaw rami with the throat pouch hanging below them, and the eye; `body` the S-curved neck, the tapered body and the folded wings, whose coverts, secondaries and primaries are separate shells so each feather keeps its edge; `thigh` the feathered drumstick down to the heel, `shin` the bare scaled tarsus and `foot` the webbed foot.
- `bike` holds the frame tubes, each a CSG cylinder in a one-child `csg: {op: union}` combiner, turned into the XY plane with `rotZ` (radians), plus the sprung saddle, swept-back bars, chain and sprocket. It is scaled by 0.85, so a short-legged bird reaches the pedals; its wheels still stand on the ground.
- `wheel_rear` and `wheel_front` are unscaled pivots at the axles. Each holds a tyre with a gumwall, a rim and a hub (tori and cylinders stood upright with `rotX: 1.5708`), 16 spokes and a reflector that shows the turn.
- `crank` is a pivot at the bottom bracket with a chainring, two arms and the pivots `pedal_r` and `pedal_l` at the arm tips. Each pedal pivot holds a pedal and an empty `pedal_*_foot` behind its spindle, the target the ankle reaches for.
- `pelican` sits on the saddle, leaning to the bars. Each leg is a chain of unscaled joints `hip_*` → `knee_*` → `ankle_*` carrying the drumstick and tarsus, so IK can turn the joints without shearing anything; `knee_*` is the bird's heel, which bends backwards. The feet hang from `pelican` itself.

The cutscene animates it:

- `spin.animation.yaml` turns `crank` by -4π radians over the 2 s, two turns at -360°/s; `pedal_r` and `pedal_l` turn by +4π, which cancels the crank's turn, so the pedals stay level.
- The wheels turn the same -4π, two whole turns, so the reflector closes the loop.
- `ride.animation.yaml`, a 1 s animation with `loop: true`, bobs `pelican` 15 mm and sways `head` ±4°, twice in the loop.
- The ik tracks `leg_r` and `leg_l` put each ankle on its pedal's foot target, with the heel bending towards a pole behind and below the hip, in the leg's plane.
- The copy tracks `foot_r_on_pedal` and `foot_l_on_pedal` put each foot on the same target with the pedal's level rotation. A foot under the pedal pivot would make the pedal's geometry off its spin axis, and under the ankle the IK would tilt it with the shin.

Every track ends where it starts, a whole number of turns or cycles into the 2 s loop, so `check -loop` finds no seam. The example's tests in `internal/cli/clitests4/examples_test.go` hold `check` clean, keep each ankle within 1 mm of its pedal and each pedal level at every frame, and compare world poses (at 1e-4) and two 64x36 frames with goldens.
