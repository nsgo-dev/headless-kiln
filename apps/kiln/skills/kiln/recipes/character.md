# Character: a stylised person, sculpted, coloured, rigged, animated

One `*.sculpt.yaml` holds body, painted face, clothes and hair. No human skeleton: `kiln skill creature`. A concept sheet to match: also `kiln skill concept`.

## Files

- `character/hero.sculpt.yaml`: adventurer, 1.61 m, 5 heads tall: anime face, layered hair, tunic, belt, boots, bare hands.
- `character/dwarf.sculpt.yaml`: smith, 1.3 m: beard, moustache, horned helmet, apron with straps, rolled sleeves.
- `character/coat.sculpt.yaml`: the hero in a closed knee-length coat with sleeves, cuffs, hem and buttons.
- `character/knight.sculpt.yaml`: plate armour, 1.7 m: visored helmet with plume, layered plates, tabard with a cross, hands closed round a grip. Its sword and `character/shield.sculpt.yaml` are below.
- `character/gnome.sculpt.yaml`: toy gnome, 1 m: spotted mushroom cap, pointed beard, stitched belt, satchel, boots. `character/gnome.sh` rigs it.
- `character/badger.sculpt.yaml`: stout toy animal on feet without legs, .72 m, in 21 lines, with a waistcoat of one line.

Take the one that is closer, make every edit you already know of, and shape it on previews of a few seconds:

```sh
kiln skill character/hero.sculpt.yaml > hero.sculpt.yaml
kiln review hero.sculpt.yaml -o look.png -at 'orbit=15,4 look=0,1.4,0 zoom=5'
```

Aim `look` at the middle of your head. When the shape is right, build it in full, rig it and make its clips:

```sh
kiln review hero.sculpt.yaml -glb hero.glb -o look.png
kiln rig hero.glb -chains hair,skirt -o hero-rig.glb -preview weights.png -view front >/dev/null
kiln clip run,attack,walk,idle,jump hero-rig.glb -o hero-rig.glb
kiln check hero-rig.glb && kiln review hero-rig.glb -o look.png
```

In `weights.png` upper arm, forearm and hand have a colour each, none of a leg or skirt. If one is off, or a landmark is reported as estimated, give it: `-landmark elbow.L=.31,.925,0 -landmark elbow.R=-.31,.925,0`, likewise neck, head, shoulder, wrist, handTip. `look.png` shows each clip at its most different moments, the text says whether it loops and its steps a minute. A moment from close by: `-at 'clip=walk t=0.3 on=knee'`. A weapon: add `-equip sword.glb` to the call.

Clip flags, one call for clips that share them: `-cadence 115` steps a minute, `-stride .5` metres a cycle, `-in-place`, `-duration 2`, `-intensity 1.3`, `-side left`, `-style overhead` (attack), `-name patrol`. Words for clips: idle guard walk run jump attack hit death cast block dodge crouch wave cheer talk sit sleep climb carry push swim strafe_l interact pickup_ground.

**A motion of your own**: keys in a `bow.tween.yaml`, then `kiln clip tween hero-rig.glb -spec bow.tween.yaml -o hero-rig.glb`. The bones of `kiln rig` turn in degrees about the model's own axes from the pose it was modelled in: x -60 swings LeftUpperArm or LeftUpperLeg forward, LeftLowerArm x -90 bends the elbow, LeftLowerLeg x 60 the knee, Head x 20 nods and y 30 looks to its left; from an A-pose LeftUpperArm z -40 hangs the arm, z 45 levels it and z 120 raises it, RightUpperArm the other sign. End on the keys of t 0 to loop.

## Another character

- **Proportions**: the head frame's `pos` and `scale` carry head, face and hair (.85 realistic, 1 heroic, 1.5 chibi). For a child lower head frame, chest, waist, hips and legs and thicken the limbs.
- **Eyes**: the line `eyes` is both of them. `style` anime, cartoon, natural (grown up, `radius: .014`) or button (toy); `color` is the iris, `radius` half the height, `eye: {tilt: .15, look: [.2,0], irisSize: .9}` the expression. Without `op: paint` they are glossy domes that can `blink: true`.
- **Arms** are drawn along +x in the frame `arm`; its `rot` z is -.85 for the A-pose, which rigs best, -1.34 hanging. A sleeve or bare arm of one material is one `tube` through shoulder, elbow and wrist with a radius at each, `points: [{pos: [0,0,0], radius: .05}, ...]`.
- **Hands**: `hand` from wrist `a` to fingertip `b`, `style` glove, toon or mitten, `hand: {curl: 1}` a fist, `broad: 1.3` fat.
- **Hair**: coloured by the material plus the locks' `gradient` (root, tip). `around` is where locks start (0 front, 3.14 back), `length` how far they fall (.5 long, swings in clips; short is .28, flare 0, flick 0; .22 shaves the nape), `count` and `width` how fine, `flick` turns tips out.
- **Hat or helmet**: drop the locks and shape cap and rim as in the dwarf. A wide brim hides the face: tilt it back.
- **Straw, fringe, tassel**: thinner than two cells of its grid a strand comes out fat: .013 m in the body's, .0036 in a .25 m group of its own with `resolution: 224`. Finer: `fur`.
- **Armour**: start from the knight, also for a robot. Plates are parts of their own in a `surface: separate, shells: member` group, so their edges stay crisp, each wider than the one it covers.
- **Clothes**: one line each after the body: `{name: tunic, shape: garment, style: shirt, material: wool, folds: true, hem: {width: .018, material: gold}, cut: {hem: .62, flare: .25}}`. `style`: waistcoat, jacket, shirt, robe, apron, skirt, trousers, cape. `folds` gather at cuffs, elbows and the belt, a level `shape: band, on: tunic`; `hem` a strip over every edge. `cut` (`hem`: a height): `collar: stand`, `front: crossed`, `buttons: 3`, `sleeves: .5`, `hemBand: wave`, `pockets: patch`. Inner ones first. A tabard or flag is a panel, `folds` and `hem` too, `wrap: [[radius, y], ...]` and `outline` in metres round and down; all round, half a width over 3.2 x the largest radius.
- **Belt, strap, cuff, hem, sole**: one line each, `shape: band, on: <body>, pos: <a point of its plane>, rot, width, thickness, trim: {stitch: {}}`. `ornament: wave` (fret, scroll, cloud, petals...) gilds it. After its body, in its group with `k: 0`, it bends with it in every clip, without a `bone`. Stripes and bellows on a limb are bands too: paint smears at folds. Spots, buttons, studs: one line with `snap: {to: <body>, align: true}` and `repeat: {at: [[x, y, z, scale], ...]}`.
- **Gear in groups of its own** (`surface: separate`) moves by its name and shape, so call it `boots`, `gloves`, `belt`, `bag`, `cape`, `backpack`, `staff`, `plate`, sleeves in their shirt's group.
- **Coat, robe**: one line instead of the hero's `skirt`, `style: jacket, folds: true, cut: {hem: .48, flare: .12}` or `style: robe, folds: true`; the belt goes over it. `-chains hair,skirt` swings it clear of the legs; for a run drop `thigh` and `bootTop`.
- **Beard**: the dwarf's `beard` line; with it drop `blush`. A solid one of locks that ends in a point is `shape: beard, on: head, line: <from the ear to under the nose>, tips: [[0, y, z]]`, as in the gnome. Thick brows or moustache: a tube in `group: hair` without `op: paint`.

## Knight, armed and walking

```sh
for f in character/knight.sculpt.yaml character/shield.sculpt.yaml; do kiln skill $f > $(basename $f); done
kiln sculpt knight.sculpt.yaml -color-texture 2048 -normal-map 2048 -device auto -o knight.glb && kiln sculpt shield.sculpt.yaml -o shield.glb
kiln gen mesh sword -style broadsword -hd -textured -o sword.glb
kiln rig knight.glb -o rig.glb -preview weights.png -view front >/dev/null
kiln socket rig.glb -add shield_arm:LeftLowerArm:.15,-.03,.03:0,65,25 -attach shield.glb:shield_arm -o armed.glb
kiln clip idle,walk,attack armed.glb -equip sword.glb -sheet clips.png -o armed.glb
```

Its fists are modelled closed, so no `-fingers`; the hero's `hand` opens them. More on weapons: `kiln skill rig-animate`.

A picture of the finished character, posed: `kiln skill present`.

## Good numbers

30k triangles with `-normal-map 2048`, 8 materials, 2.5 MB. `triangles: 60000` only for a hero seen close; low budget 15000.

## What goes wrong

- Fingers stretch across the picture in a clip: they are fused with hips or skirt. Keep the A-pose, hands clear of clothes; check the arm's landmarks.
- Panel torn between the legs: `conform` follows each leg, leave it out below the waist.
- Dark patches in a skirt or coat: hips or thighs come through, widen it there.
- Mouth or brows missing: paint must be long in z (.05) to reach the surface of a deeper or flatter face.

Stop when the face is clean close up and run and attack show no stretching.
