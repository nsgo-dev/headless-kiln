# Present: product shot, turntable, icon

A finished model as a picture or a film, 2 to 4 calls. Sprite sheets for 2D games: `kiln skill texture-2d`.

## Product shot

```sh
kiln render item.glb -orbit 30,15 -size 800x700 -o try.png
kiln render item.glb -orbit 30,15 -size 800x700 -renderer pathtrace -look high-contrast -json -o shot.png
```

A model file needs no scene and no light: it stands on seamless light grey paper under softboxes with one soft shadow, framed to fill the picture. Find the angle with `try.png`. The path-traced picture is denoised and takes a second or two on a GPU with ray queries; leave `-spp` and `-denoise` out. `-look high-contrast` makes the paper whiter and blacks and colours deeper; leave it out where dark parts lose their shape. With `"device": "cpu"` in the JSON the picture takes 20 to 60 seconds: make it once, or deliver the plain render, which has the same paper and shadow. `-transparent` cuts the model out, `-shadow-catcher -transparent` with its shadow.

**Paper of another colour, other lights, several things in one picture** need a scene: `present/shot.scene.yaml` (three softboxes and a camera) and `present/backdrop.cad.yaml` (a bowl-shaped backdrop whose colour is `paper`).

```sh
for f in shot.scene.yaml backdrop.cad.yaml; do kiln skill present/$f > $f; done
kiln cad backdrop.cad.yaml -o backdrop.glb
kiln render shot.scene.yaml -orbit 30,12,2.6 -look-at 0,.5,0 -size 800x700 -renderer pathtrace -spp 256 -denoise -device auto -o shot.png
```

Set `model` and its scale there: 1 divided by the longest side in metres, so that it fits the lights; do not scale the lights. Aim `-look-at` at half the scaled height; a low wide thing needs about `-orbit 30,20,2 -look-at 0,.3,0`.

**A rigged character** would stand there in its rest pose. Take a calm moment of a clip first, such as a step of the walk, and render `pose.glb`:

```sh
kiln animpose hero-rig.glb -clip walk -t 0.4 -mode rest -strip-anims -o pose.glb
```

## Turntable

```sh
kiln turntable hero.glb -frames 36 -fps 18 -size 480x480 -gif -mp4 -o turn 2>/dev/null
```

It writes `anim.gif`, `anim.mp4`, the frames and `contact.png`; look at `contact.png` only. `-transparent` gives cut-out frames, `-elevation 15` looks down.

## Icon

`kiln icon item.glb -size 256 -o icon.png`: transparent background, framed for an inventory.

## What goes wrong

- Speckles or dashes on fine wood grain in the path-traced picture: `-spp 1024`, or deliver the plain render.
- The product is small or cut off in a scene of your own: its scale is not 1 / longest side, or the distance, the last number of `-orbit`.
- Dark splinters at a shoulder or hip in the path-traced picture only: the pose stretches the skin there; take a calmer pose.

Stop at the first picture in which every material reads and nothing is cut off.
