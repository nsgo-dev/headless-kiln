# Creature: animals and invented beings, any number of limbs, wings, shells, horns

One `*.sculpt.yaml` holds body, painted markings, hard parts and, for unusual bodies, the joints. About 6 calls. Good for any organic shape: leave the animation out for a statue, a stump or food.

## Files

- `creature/fox.sculpt.yaml`: four-legged mammal, 0.8 m at the ears; joints found by `kiln rig`. Start here for dog, cat, bear, horse, deer.
- `creature/drake.sculpt.yaml`: winged dragon with scales, horns, claws, back plates and its own joints. For anything with wings and legs.
- `creature/crab.sculpt.yaml`: six legs, claws, eye stalks, spiral shell. For insects, spiders, crabs, snails.
- `creature/tortoise.sculpt.yaml`: heavy legs, beak, its own joints and a mossy shell of stone plates laid by `cover`. For anything plated or scaled.
- `creature/octopus.sculpt.yaml`: eight limbs all round, with their joints; `creature/limbs.py` rewrites the joints for other limbs.
- `creature/lantern.sculpt.yaml`: a thing come alive, lit from inside: paper lantern of lobed panels with bamboo ribs, ornament bands, tassel, painted face, arms and legs; `creature/lantern.tween.yaml` is its idle clip. For lamps, teapots, pumpkins, mushrooms, cushions with a face.

Take the closest, read it, make every edit you already know of, and shape it on drafts of a few seconds:

```sh
kiln skill creature/drake.sculpt.yaml > drake.sculpt.yaml
kiln views drake.sculpt.yaml -draft -o draft.png
```

When the silhouette is right from all six sides, build it with its maps and look, with an `-at` on the head, x,y,z,radius:

```sh
kiln review drake.sculpt.yaml -glb drake.glb -device auto -o look.png -at 0,1.12,.85,.3
```

For half the time while you still change things, `-maps 1024`. The maps carry markings, scales and fur. A base, a cage or a rider is a file of its own in the same call. Then animate; each clip is added to the same file.

**Mammal**; `-gait canter` exists too:

```sh
kiln rig fox.glb -template quadruped -o fox-rig.glb -preview weights.png -view 60,10 >/dev/null
kiln clip idle,walk,trot fox-rig.glb -o fox-rig.glb
kiln clip quadruped -gait gallop -travel-speed 4 fox-rig.glb -o fox-rig.glb
kiln frames fox-rig.glb -clip walk -fps 10 -orbit 50,12,2.2 -size 360x300 -o frames 2>/dev/null
```

**Six or eight legs**: `-template hexapod` or `spider`, then `kiln clip idle,tripod crab-rig.glb -o crab-rig.glb` (eight legs: `tetrapod`; both also `wave`, slower). Templates `bird` with the gaits `flap`, `glide` and `serpent` with `undulate` work the same way.

**Drake**, which brings its joints: the quadruped gaits as above on `drake.glb` (the tortoise's `idle` and `walk` too), then the wings, and one clip over another:

```sh
for g in flap glide; do kiln clip creature -gait $g drake.glb -o drake.glb; done
kiln clip layer drake.glb -clip gallop -overlay flap -mask LeftWingUpper,RightWingUpper -name takeoff -repeat 0 -o drake.glb
```

**Limbs all round**, or any other chains of bones: `kiln clip idle,sway octopus.glb -o octopus.glb`. After a change of the number of limbs or their shape, `python3 limbs.py octopus.sculpt.yaml` before the build.

**Thing come alive**: `kiln clip tween lantern.glb -spec lantern.tween.yaml -o lantern.glb`; the clip names the file's bones.

In the contact sheet nothing may stretch and feet must stay on the ground; end with `kiln check` on the rigged file.

## Another creature

- **Silhouette first**: the points and radii of the `trunk` tube, tail to skull. Then head frame, legs, extras, colours. Short thick legs and a head 1/4 of the body look young; long thin legs and a head 1/7 grown up. Move joints with the limbs.
- **Head**: a short snout and a small dark nose make a bear or cat, a long one a wolf or horse. Ears: round, an ellipsoid [.048,.052,.025]; pointed, the fox's tube; both `k: .015`. `bone: Head` on every part of the head when the file has joints.
- **Fur**: the fox's `detail` on trunk and tail; scales, hide, horn: `surface: scaly-hide`, `hide`, `horn` on the material, as in the drake. Socks, mask, bib, tail tip: `op: paint` ellipsoids.
- **Leg of an insect**: one tube, hip, knee above the hip, foot at y = 0. Claw: palm ellipsoid and two curved tubes in one frame.
- **Plates, scales, feathers**: one `panel` with `cover: {on: shell, size: .2, jitter: .2, colors: [...]}` lays them in overlapping rows; `form: scale` or `feather`, on a tube they run along it. Rock wants `surface: stone`, `surfaceRelief: .5`, `coats: [{name: moss, amount: .5}]`: `mossy-stone` and `cracked-stone` draw cracks as wide as a plate's edge, which hide where one ends.
- **Eyes**: one line after the head makes both, highlights and all: `{name: eyes, frame: head, shape: eye, style: cartoon, pos: [.05,.03,.1], radius: .025}`, where `pos` is near the surface and `radius` half the height. `button` is a dark bead, `slit` a dragon's, snake's or cat's, `natural` an almond with lids; `color` is the iris, `eye: {blink: true}` adds the morph target `blink`, which a clip keys as `creature/lantern.tween.yaml` does. Keep it on a side of the head both eyes show from in front. Glowing: a sphere with an `emissive` material half out of a dark socket.
- **Glow from inside**: on the material `gradient: {axis: y, stops: [{t: 0, color: '#8a120c', strength: .1}, {t: .45, color: '#ffb04a', strength: 1.3}, {t: 1, color: '#8a120c', strength: .1}]}`, or `glow: {from: [x,y,z], radius: r, color: '#ff7a20', strength: 3}` for a lamp at a point. Never paint rings of brighter materials: they show as bands.
- **Panels and ribs**: `lobes: 16` on an ellipsoid, sphere or tube makes a lantern, pumpkin or melon; a tube with `ribs: <body>, radius: .0036, joints: 6` lays a bamboo rib in every groove; `edge: '#b01a10'` in the gradient above lets the panels glow from their middles.
- **Ornament**: `{op: paint, shape: band, on: <body>, material: gold, pos: <a point of its plane>, width: .034, thickness: .01, ornament: fret}` closes round any body in whole motifs: fret, wave, scroll, cloud, beads, petals, leaves, zigzag.
- **Spiral shell**: the crab's `whorl`, one sphere repeated round a pivot, ever smaller.
- **Patina between feathers**: `coats: [{color: '#4f8f78', where: cavity, amount: .4}]`.
- **Stone, wood or overgrown beings**: `surface: mossy-stone`, `cracked-stone` or `bark` on the body, `coats: [moss]` on what is old: it starts in the hollows and thins out, where a tube or band of moss reads as a scarf. A crack or rune that glows: a thin `op: paint` tube with an `emissive` material.
- **One arm unlike the other**: `mirror: false` on its parts; bones for both sides come from one side's with `mirror: true`.
- **Horns, claws, plates, teeth**: group `hard`; for an edge as sharp as a blade add `sharp: true, k: 0`.
- **Other number of limbs all round**: `repeat: {count: 8, rot: [0,5.498,0]}` where `rot` is (count - 1)/count of a turn; the same count and the limb's points go into `limbs.py` as `N` and `J`. `bone: Body` on the body parts.
- **Rig clips for wings and legs together**: `kiln rig -template quadruped` finds wings that leave the back and names them as the drake's joints, so the drake's commands work on it.

## Good numbers

40k to 50k triangles, 5 to 8 materials, 2048 maps, 5 to 20 MB; low budget `triangles: 15000`, the normal map keeps the scales. Plant error 0 m in every gait.

## What goes wrong

- Wing full of holes: one grid spans both wings, so its cells are large. Raise the group's `resolution` (480 in the drake) or `thickness`.
- Shell moves with a leg: give the part a `bone:` and write the joints as in the drake.
- A layered clip jumps at its end: both clips must last equally long; `-travel-speed` sets that of a gallop.
- A crease where a limb meets the body: start the limb inside the body, make it as thick there as the shoulder or haunch it leaves (a bear from the fox needs legs twice as thick), or raise its `k`.
- A pale nose: a painted mask colours everything it touches, in the order of the file; end it before the nose, or paint the nose again after it.

Stop when six views read as the creature asked for, the face is clean close up and the widest clip shows no stretching.
