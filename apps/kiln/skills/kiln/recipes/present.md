# Present: product shot, turntable, icon

A finished model as a picture or a film, 2 to 4 calls. Sprite sheets for 2D games: `kiln skill texture-2d`.

## Product shot

Files: `present/shot.scene.yaml` (three softboxes and a camera) and `present/backdrop.cad.yaml` (a bowl-shaped backdrop, so no horizon shows).

```sh
for f in shot.scene.yaml backdrop.cad.yaml; do kiln skill present/$f > $f; done
kiln cad backdrop.cad.yaml -o backdrop.glb
kiln render shot.scene.yaml -orbit 30,12,2.6 -look-at 0,.5,0 -size 800x700 -o try.png
kiln render shot.scene.yaml -orbit 30,12,2.6 -look-at 0,.5,0 -size 800x700 -renderer pathtrace -spp 32 -denoise -device auto -o shot.png
```

In `shot.scene.yaml` set `model` and its scale: 1 divided by the longest side in metres, so that it fits the lights; do not scale the lights. Aim `-look-at` at half the scaled height: these numbers suit a standing thing; a low wide one needs about `-orbit 30,20,2 -look-at 0,.3,0`. Find angle and distance with `try.png`, a second each; its grey, blotchy ground goes away in the path-traced picture, which takes 3 to 10 seconds on a GPU with ray queries, where `-spp 256` costs 5 more and removes the last blotches. On the CPU (`-json` says `"device": "cpu"`) it takes 15 to 60 seconds, and minutes at twice the size or `-spp`, so make it once. The backdrop's colour is `paper` in `backdrop.cad.yaml`.

**A rigged character** would stand there in its rest pose. Take a calm moment of a clip first, such as a step of the walk, and set `pose.glb` as the `model`:

```sh
kiln animpose hero-rig.glb -clip walk -t 0.4 -mode rest -strip-anims -o pose.glb
```

## Turntable

```sh
kiln turntable hero.glb -frames 36 -fps 18 -size 480x480 -studio -gif -mp4 -o turn 2>/dev/null
```

It writes `anim.gif`, `anim.mp4`, the frames and `contact.png`; look at `contact.png` only. `-transparent` gives cut-out frames, `-elevation 15` looks down.

## Icon

`kiln icon item.glb -size 256 -o icon.png`: transparent background, framed for an inventory.

## What goes wrong

- Speckles or dashes on fine wood grain in the path-traced picture: raise `-spp`, or deliver the plain render.
- The product is small or cut off: its scale is not 1 / longest side, or the distance, the last number of `-orbit`.
- Dark splinters at a shoulder or hip in the path-traced picture only: the pose stretches the skin there; take a calmer pose.

Stop at the first picture in which every material reads and nothing is cut off.
