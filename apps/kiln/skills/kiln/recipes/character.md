# Character: a stylised person, sculpted, coloured, rigged, animated

One `*.sculpt.yaml` holds body, painted face, clothes and hair. About 10 calls. No human skeleton: `kiln skill creature`. A concept sheet to match: also `kiln skill concept`.

## Files

- `character/hero.sculpt.yaml`: adventurer, 1.61 m, 5 heads tall: anime face, layered hair, tunic, belt, boots, bare hands.
- `character/dwarf.sculpt.yaml`: stocky smith, 1.3 m with helmet: beard, moustache, horned helmet, apron with straps, rolled sleeves.

Take the one that is closer, read it, make every edit you already know of, then build:

```sh
kiln skill character/hero.sculpt.yaml > hero.sculpt.yaml
kiln sculpt hero.sculpt.yaml -o hero.glb -color-texture 2048 -device auto && kiln views hero.glb -o views.png -size 400x520 && kiln render hero.glb -orbit 30,6,0.85 -look-at 0,1.4,0 -o face.png -size 640x640
```

Look at both pictures; aim `-look-at` at the middle of your head. When the shape is right:

```sh
kiln rig hero.glb -voxels 256 -chains hair,skirt -landmark neck=0,1.12,0 -landmark head=0,1.2,0 -landmark handTip.L=.53,.67,0 -landmark handTip.R=-.53,.67,0 -o hero-rig.glb -preview weights.png -view front >/dev/null
for c in idle walk run attack jump; do kiln clip $c hero-rig.glb -o hero-rig.glb; done
kiln frames hero-rig.glb -clip run -fps 8 -orbit 40,8,3.2 -size 300x400 -o frames 2>/dev/null
kiln check hero-rig.glb
```

Set the landmarks to your model: base of the neck, base of the skull, middle of the four fingertips; for the dwarf .84, .93 and .57,.39,0. In `weights.png` fingers must not carry a leg or skirt colour. Look at the contact sheet of run and of attack. More clips, a weapon in the hand, other animation: `kiln skill rig-animate`.

## Another character

- **Proportions**: the head frame's `pos` and `scale` carry head, face and hair (.85 realistic, 1 heroic, 1.5 chibi). For a child lower head frame, chest, waist, hips and legs and thicken the limbs. Resize the clothes' `wrap` with the body.
- **Arms** are drawn along +x in the frame `arm`; its `rot` z is -.85 for the A-pose, which rigs best, -1.34 hanging.
- **Hair**: its colour is the material plus the locks' `gradient` (root, tip). `around` is where locks start (0 front, 3.14 back), `length` how far they fall (.5 long; short is .28 with flare 0 and flick 0, .22 leaves the nape shaved), `count` and `width` how fine, `flick` turns tips out. Bald: drop the hair lines.
- **Hat or helmet**: drop the locks, which would grow over it, and shape the cap as in the dwarf, with its rim.
- **Clothes**: a panel wraps the body at `wrap: [[radius, y], ...]`; its `outline` is in metres round and down. Closed all round: half the outline's width above 3.2 x the largest radius. Trousers: drop the skirt.
- **Robe**: skirt `wrap: [[.115,.92],[.17,.8],[.2,.5],[.25,.12]]`, half width .85, v to .8. So that legs do not poke through when it walks, drop `thigh` and `bootTop` and thin `shin` to .03 and `bootLeg` to .04. After `kiln rig` and before the clips, `kiln skinbind mage.glb -rig mage-rig.glb -method heat -o mage-rig.glb`, or the robe breaks at the knee.
- **Beard**: the dwarf's `beard` line; with it drop `blush`, which would tint it. Thick brows or moustache: a tube in `group: hair` without `op: paint`.

## Good numbers

60k triangles, 8 materials, one 2048 texture, 2.5 MB. Low budget: `triangles: 20000` plus `-normal-map 2048`, the same size as the colour texture.

## What goes wrong

- Fingers stretch across the picture in a clip: they were weighted to hips or skirt. Keep the A-pose, hands clear of clothes, and check `handTip`.
- Skirt or belt open at the back: outline too narrow, see Clothes.
- Panel torn between the legs: `conform` follows each leg, leave it out below the waist.
- Dark patches in a skirt: the hips come through, widen `wrap` there.
- Eyes flat or missing: the painted ellipsoids must be long in z (.05) to reach the surface of a deeper or flatter face.

Stop when six views read as the character asked for, the face is clean close up, and run and attack show no stretching.
