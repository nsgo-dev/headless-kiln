# Pelican on a bicycle

![A pelican pedalling a red bicycle](../../../../docs/images/pelican.gif)

A pelican pedals a bicycle in a 2 second loop: 24 frames at the default 12 fps. The scene is `pelican.scene.yaml`, an NSGo Game scene file, and the motion is the NSGo Game timeline cutscene `pelican.cutscene.yaml`, which plays the animation files `spin.animation.yaml` and `ride.animation.yaml` and solves the legs with ik tracks.

## Run it

From `apps/kiln` (the output lands in the repository's ignored `out/`):

```sh
go run ./cmd/kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
go run ./cmd/kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
go run ./cmd/kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -only 1,7,13,19 -size 320x180 -o ../../out/pelican-keys
go run ./cmd/kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif -o ../../out/pelican
```

`check` sweeps every frame on the CPU in well under a second and prints only a `coarse-shadow` info: the thin spokes are narrower than four shadow-map texels. The last command renders 24 frames at 960x540 internally (480x270 with 2x supersampling), about 2-3 s a frame on a 12-core machine, and writes `anim.gif`, `contact.png`, the frames and `manifest.json`.

## How it is built

The bicycle faces +X with its right side towards +Z, so the wheels and the crank turn about local Z.

- `bike` holds the frame tubes, each a CSG cylinder in a one-child `csg: {op: union}` combiner, turned into the XY plane with `rotZ` (radians).
- `wheel_rear` and `wheel_front` are unscaled pivots at the axles. Each holds a tire and a rim (tori stood upright with `rotX: 1.5708`), a hub, four spokes and a yellow reflector that shows the turn.
- `crank` is a pivot at the bottom bracket with a chainring, two arms and the pivots `pedal_r` and `pedal_l` at the arm tips. Each pedal pivot holds a pedal and an empty `pedal_*_foot` 25 mm above it, the target the foot reaches for.
- `pelican` sits on the seat. The body, wings, neck parts, skull and eyes are scaled primitive meshes on leaves; the tail and beak are extruded polygons; the pouch is the one real boolean, an egg minus a wider egg set higher.
- Each leg is a chain of unscaled joints `hip_*` → `knee_*` → `ankle_*` with the thigh, shin and webbed foot as leaves, so IK can turn the joints without shearing anything.

The cutscene animates it:

- `spin.animation.yaml` turns `crank` by -4π radians over the 2 s, two turns at -360°/s; `pedal_r` and `pedal_l` turn by +4π, which cancels the crank's turn, so the pedals stay level.
- The wheels turn the same -4π. That is 30° a frame, less than half the 90° between spokes, so they read as turning forward rather than backward, and two whole turns, so the reflector closes the loop.
- `ride.animation.yaml`, a 1 s animation with `loop: true`, bobs `pelican` 15 mm and sways `head` ±4°, twice in the loop.
- The ik tracks `leg_r` and `leg_l` put each ankle on its pedal's foot target, with the knee bending towards a pole in front of and above it, in the leg's plane.

Every track ends where it starts, a whole number of turns or cycles into the 2 s loop, so `check -loop` finds no seam. The example's tests in `internal/cli/examples_test.go` hold `check` clean, keep each ankle within 1 mm of its pedal and each pedal level at every frame, and compare world poses (at 1e-4) and two 64x36 frames with goldens.
