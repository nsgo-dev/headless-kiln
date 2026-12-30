# Present: product shot, turntable, icon

A finished model as a picture or a film, 2 to 4 calls. Sprite sheets for 2D games: `kiln skill texture-2d`.

## Product shot

Files: `present/shot.scene.yaml` (three softboxes and a camera) and `present/backdrop.cad.yaml` (a bowl-shaped backdrop, so no horizon shows).

```sh
for f in shot.scene.yaml backdrop.cad.yaml; do kiln skill present/$f > $f; done
kiln cad backdrop.cad.yaml -o backdrop.glb
kiln render shot.scene.yaml -frame-object product -orbit 30,15 -size 800x700 -o try.png
kiln render shot.scene.yaml -frame-object product -orbit 30,15 -size 800x700 -renderer pathtrace -spp 32 -denoise -o shot.png
```

In `shot.scene.yaml` set `model` and its scale: 1 divided by the longest side in metres, so that it fits the lights; do not scale the lights. Find the angle with `try.png`, a second each; the path-traced picture takes up to a minute, more at a larger size or `-spp`.

## Turntable

```sh
kiln turntable hero.glb -frames 36 -fps 18 -size 480x480 -studio -gif -mp4 -o turn 2>/dev/null
```

It writes `anim.gif`, `anim.mp4`, the frames and `contact.png`; look at `contact.png` only. `-transparent` gives cut-out frames, `-elevation 15` looks down.

## Icon

`kiln icon item.glb -size 256 -o icon.png`: transparent background, framed for an inventory.

## What goes wrong

- Speckles or dashes on fine wood grain in the path-traced picture: raise `-spp`, or deliver the plain render.
- The product is small or cut off: its scale is not 1 / longest side.

Stop at the first picture in which every material reads and nothing is cut off.
