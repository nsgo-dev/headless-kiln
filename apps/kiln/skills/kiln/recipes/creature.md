# Creature: animals and invented beings

One `*.sculpt.yaml` holds body, markings, hard parts and, for unusual bodies, the joints. About 6 calls.

## Files

- `creature/fox.sculpt.yaml`: furry four-legged mammal, 0.8 m; joints found by `kiln rig`. For dog, cat, bear, horse, deer.
- `creature/drake.sculpt.yaml`: winged dragon: scales that run along the body, belly plates, horns, its own joints. For lizards too.
- `creature/jay.sculpt.yaml`: songbird on a branch, wings folded in layers of feathers. For any bird, standing or flying.
- `creature/crab.sculpt.yaml`: six jointed legs, claws, eye stalks, spiral shell with growth rings (`whorl`, `growth`). For insects, spiders, crabs, snails.
- `creature/tortoise.sculpt.yaml`: heavy legs, beak, its own joints, a mossy shell of stone plates. For anything plated.
- `creature/octopus.sculpt.yaml`: eight arms all round that curl, with suckers and bones. For anything with tentacles.
- `creature/lantern.sculpt.yaml`: a thing come alive: paper lantern with ribs, ornament, face, arms and legs, lit inside; `creature/lantern.tween.yaml` is its idle clip. For lamps, teapots.

Take the closest, make every edit you know of, and shape it on previews of a few seconds, with an `-at` on the head, x,y,z,radius:

```sh
kiln skill creature/drake.sculpt.yaml > drake.sculpt.yaml
kiln review drake.sculpt.yaml -o look.png -at 0,1.12,.85,.3
```

Silhouette right, build it:

```sh
kiln review drake.sculpt.yaml -glb drake.glb -o look.png
```

A base or rider is its own file in the same call. Each clip is added to the same file.

**Mammal**, also `-gait canter`:

```sh
kiln rig fox.glb -template quadruped -o fox-rig.glb -preview weights.png -view 60,10 >/dev/null
kiln clip idle,walk,trot fox-rig.glb -o fox-rig.glb
kiln clip quadruped -gait gallop -travel-speed 4 fox-rig.glb -o fox-rig.glb
kiln review fox-rig.glb -o look.png
```

**Six or eight legs**: `kiln rig crab.glb -template hexapod -rigid on -o crab-rig.glb` (or `spider`; `-rigid on`: a shell stays whole), then `kiln clip idle,tripod crab-rig.glb -o crab-rig.glb` (eight: `tetrapod`; both also `wave`, slower). Snake: `-template serpent`, `undulate`.

**Bird that flies** and folds its wings to stand: spread them, no branch:

```sh
sed '/perch/d; s/fold: 1/fold: 0/' jay.sculpt.yaml > fly.sculpt.yaml
kiln sculpt fly.sculpt.yaml -o fly.glb && kiln rig fly.glb -template bird -o fly.glb
kiln clip idle,take-off,flap,glide,land fly.glb -o fly.glb
```

**Drake**, which brings its joints: the quadruped gaits as above on `drake.glb` (the tortoise's `idle` and `walk` too), then the wings, and one clip over another:

```sh
for g in flap glide; do kiln clip creature -gait $g drake.glb -o drake.glb; done
kiln clip layer drake.glb -clip gallop -overlay flap -mask LeftWingUpper,RightWingUpper -name takeoff -repeat 0 -o drake.glb
```

**Limbs all round**, or other chains of bones: `kiln clip idle,sway octopus.glb -o octopus.glb`. The bones follow a limb's points: `{name: a, parent: Body, along: arm0, count: 5}` under `bones` runs five along a tube.

**Thing come alive**: `kiln clip tween lantern.glb -spec lantern.tween.yaml -o lantern.glb`.

Nothing may stretch, feet stay on the ground; end with `kiln check` on the rigged file.

## Another creature

- **Silhouette first**: the points and radii of the `trunk` tube, tail to skull. A head 1/4 of the body and short thick legs look young, 1/7 and long thin ones old.
- **Head**: a short snout and a small dark nose make a bear or cat, a long one a wolf or horse. Ears: round, an ellipsoid [.048,.052,.025]; pointed, the fox's tube; both `k: .015`. `bone: Head` on all its parts when the file has joints.
- **Fur**: a material named `fur` grows short fur; `fur: .04` (m) is the file's own; a group's (a mane) or material's `fur` overrides it (`none`: skin). Eyes, nose, horns stay bare. White plush: `color: '#ffffff'`, `fur: {length: .02, clump: 0, comb: [0,0,0]}`; shaggy: `clump: .9`; sleek: `flat: 1`; tabby, wolf: `ticked: .5`. Slimy: `surface: skin`, `roughness: .3`, no `clearcoat`. Socks, mask, bib, tail tip: `op: paint` ellipsoids.
- **Legs**: `{shape: leg, style: cat, a: <shoulder or hip>, b: <ground>}`, foot and all: `paw` (a dog), `bear`, `cloven`, `hoof`, `hare`, `bird`, `lizard`. An insect's: the crab's four tubes, each thin where it leaves the one before, knee above the hip; `repeat: &fan` copies them. Claw: an ellipsoid and two tubes.
- **Another bird**: the `body` tube, head to tail; the legs, toes at y = 0: the joint you see is the heel and bends back; the wing's `pos`, the shoulder, and `length`. Each separate neck or thigh takes its own `plumage`. `style: plate` with a metal `material`: a robot bird.
- **Scales of a reptile**: a `plumage` with `style: scale` on each tube, as on the drake, small on face and legs; `count: 1`, `around: [2.15,4.13]`: the plates of a belly. Under them, and on toes, `surface: scaly-hide`; else `hide`, `horn`.
- **Plates**: one `panel` with `cover: {on: shell, size: .2, jitter: .2, colors: [...]}` lays them in overlapping rows, `thickness` a fifth of `size`. `surface: separate, shells: member` on their group keeps each apart. Rock: `surface: stone`, `surfaceRelief: .5`. Moss: `shape: layer, on: <the plates>` over the joints, its own group with `fur: {length: .036}`.
- **Suckers, spines in rows**: `repeat: {along: <tube>, count: 38}` of one written as it hangs at the tube's start.
- **Eyes**: one line after the head makes both: `{name: eyes, frame: head, shape: eye, style: cartoon, pos: [.05,.03,.1], radius: .025}`, `pos` near the surface, `radius` half the height. **Friendly creatures**: open `cartoon` eyes, `radius` a sixth of the head's height. `button` is a dark bead, `slit` a dragon's, snake's or cat's, `natural` an almond with lids; `color` is the iris, `eye: {blink: true}` adds the morph target `blink`, keyed as in `creature/lantern.tween.yaml`. Glowing: a sphere with an `emissive` material half out of a dark socket.
- **Glow from inside**: on the material `gradient: {axis: y, stops: [{t: 0, color: '#8a120c', strength: .1}, {t: .45, color: '#ffb04a', strength: 1.3}, {t: 1, color: '#8a120c', strength: .1}]}`, or `glow: {from: [x,y,z], radius: r, color: '#ff7a20', strength: 3}` for a lamp.
- **Panels and ribs**: `lobes: 16` on a sphere or tube makes a lantern or pumpkin; a tube with `ribs: <body>, radius: .0036, joints: 6` lays a bamboo rib in every groove.
- **Ornament**: `{op: paint, shape: band, on: <body>, material: gold, pos: <a point of its plane>, width: .034, thickness: .01, ornament: fret}` closes round any body: fret, wave, scroll, cloud, beads, petals, leaves, zigzag.
- **Old bronze**: `coats: [patina]`; its stone base `coats: [weather, {where: patina, from: bronze}]`.
- **Stone, wood or overgrown beings**: `surface: mossy-stone`, `cracked-stone` or `bark` on the body, `coats: [moss]` on what is old. A crack or rune that glows: a thin `op: paint` tube with an `emissive` material.
- **One arm unlike the other**: `mirror: false` on its parts; bones for both sides come from one side's with `mirror: true`.
- **Horns, claws, teeth**: group `hard`; for a blade's edge add `sharp: true, k: 0`.
- **Wing of skin**: the group's `deform` of type billow hangs it between `ribs`, the paths of the fingers from `pos`; move them with the fingers. The outline curves in from tip to tip.
- **Wings and legs without joints**: `kiln rig -template quadruped` finds wings that leave the back; the drake's commands work on them.

## Good numbers

40k to 80k triangles, 5 to 9 materials, 2048 maps, 5 to 20 MB; low budget `triangles: 15000`. Plant error 0 m in every gait.

## What goes wrong

- Wing full of holes: its cells are large. Raise the group's `resolution` (480 in the drake) or `thickness`.
- Shell moves with a leg: `-rigid on`, or a `bone:` on the part.
- A layered clip jumps at its end: both clips must last equally long; `-travel-speed` sets that of a gallop.
- A crease where a limb meets the body: start the limb inside the body, as thick there as the shoulder or haunch, or raise its `k`.
- A pale nose: end a painted mask before the nose, or repaint the nose after it.

Stop when six views read as the creature asked for and the face is clean close up.
