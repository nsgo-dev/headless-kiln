# Simulate: fire, smoke, poured and splashing water

A simulation from a few flags or a small scene, 3 to 5 calls. Each takes about a minute, so start it in the background and make the rest meanwhile.

## Fire and smoke

`kiln smokesim` bakes the gas into a sheet of pictures, which a scene plays on a card that turns to the camera. The campfire, from files to copy from:

```sh
kiln skill simulate/fire.scene.yaml > fire.scene.yaml
kiln gen mesh campfire -radius 0.4 -hd -textured -o logs.glb
kiln gen mesh grid -width 12 -depth 12 -o ground.glb
kiln smokesim -type fire -loop -frames 48 -cell-size 384 -domain 1.1,2,1.1 -emitter box -emitter-size .56,.08,.56 -emitter-pos 0,.1,0 -turbulence .8 -flame-smoke 0 -flame-intensity 50 -o fire.png
kiln render fire.scene.yaml -size 800x800 -o look.png
```

- **Size**: the flames are as wide as the emitter at the foot, two to three times as high, and narrow upwards. Make it as wide as the wood, and the domain twice as wide and high enough that the flames end below its top, where the picture stops.
- **Height**: `-burn` is how fast the fuel goes. Without it the flames stand tall, at 2 they stay low.
- **Life**: `-turbulence` 0.3 is a calm torch, 0.8 a campfire, 1 and above a fire in the wind. Another `-seed` is another fire.
- **Glow**: `-flame-intensity` 50 is near white at the foot and orange above, 15 a low red fire. Keep the scene's `tonemapping: neutral`: `aces` turns the white heart yellow.
- **Detail**: licks and wisps finer than the grid come by themselves. For a close view raise `-cell-size` to 768, and `-resolution` to 96 (4 times slower) for smaller tongues.
- **Smoke**: `-type smoke` is smoke alone, `-type both` a smoking fire, `-burst 0.3` one puff or blast. Leave `-loop` out of a burst. `-smoke-color '#3a3632'` is soot.
- **In the scene**: `frames` is the sheet's columns and rows, `pixelSize` the domain's height in metres / the height of a frame in pixels, `y` half the domain's height above the gas's floor. Give the fire a warm point light with shadows in its middle: the light on what stands around it is what makes it real.
- For a game, `fire.json` beside the sheet is its atlas. `-normals`, `-motion-vectors` and `-sixway` bake the maps engines light and blend it with, and `-volume dir` writes the gas itself.

## Pour and splash

`kiln liquidsim` runs water in the box named `domain` of a scene, round every other solid, and writes a `.glb` with a mesh for each frame, its spray, foam and bubbles, and a clip. Water poured into a tumbler:

```sh
for f in tumbler.cad.yaml pour.scene.yaml; do kiln skill simulate/$f > $f; done
kiln cad tumbler.cad.yaml -o tumbler.glb
kiln liquidsim pour.scene.yaml -resolution 48 -frames 32 -inflow-frames 24 -velocity 0,-0.7,0 -scene -o pour.glb
```

The examples are `simulate/pour.scene.yaml` and `simulate/tumbler.cad.yaml`. Look at `pour.png`, six moments; then make the picture or film to hand in:

```sh
kiln frames pour.glb -clip liquidsim -fps 24 -only 22 -renderer pathtrace -size 800x800 -o still
kiln frames pour.glb -clip liquidsim -fps 24 -gif -size 480 -o film
```

- **Names decide**: `domain` is the box, `liquid*` what is full of water at the start, `inflow*` what water comes out of, all else is in its way. `-scene` keeps those things in the `.glb`.
- **A splash**: a `liquid-ball` sphere over a `liquid-pool` box. **A dam break**: a `liquid` box at one end of a long domain, with posts to break on.
- **The box** costs time by its volume: keep it close. Walls must be thicker than a cell, the longest side / `-resolution`.
- **How much**: a stream gives its area x its speed x the seconds of `-inflow-frames`. Here 0.02 x 0.02 m x 0.7 m/s x 1 s is 0.00028 cubic metres, 28 centilitres.
- **Other liquids**: `-viscosity 0.002` is honey; recolour the materials `liquid_water` and `liquid_foam`. `-foam 0` for a still, clean surface.
- `-resolution 128` shows sheets and crowns but takes some fifteen times as long: only once the coarse one is right.

## What goes wrong

- The flames or the smoke end in a straight edge: the domain is too low or too narrow.
- Flames stand in the air or sink into the ground: `y` in the scene is not half the domain's height, or `pixelSize` is off.
- A bright slab under the fire: the emitter shows; let logs, stones or a bowl hide it.
- Water misses the glass: the stream starts too far out, or moves sideways; `-velocity` is for every inflow.
- Nothing pours: the `inflow` stands outside the `domain`, or inside another solid.

Stop when the flames lick and part without a cut edge, or the water stays where it should and its surface catches the light.
