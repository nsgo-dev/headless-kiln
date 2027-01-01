# Character: a stylised person, sculpted, coloured, rigged, animated

One `*.sculpt.yaml` holds body, painted face, clothes and hair. About 7 calls. No human skeleton: `kiln skill creature`. A concept sheet to match: also `kiln skill concept`.

## Files

- `character/hero.sculpt.yaml`: adventurer, 1.61 m, 5 heads tall: anime face, layered hair, tunic, belt, boots, bare hands.
- `character/dwarf.sculpt.yaml`: stocky smith, 1.3 m with helmet: beard, moustache, horned helmet, apron with straps, rolled sleeves.
- `character/coat.sculpt.yaml`: the hero in a closed knee-length coat with sleeves, cuffs, hem and buttons.
- `character/knight.sculpt.yaml`: plate armour, 1.7 m: visored helmet with plume, layered arm and leg plates, tassets, tabard with a cross front and back, hands closed round a grip. Its sword, `character/shield.sculpt.yaml` and walk are below.
- `character/gnome.sculpt.yaml`: toy gnome, 1 m, in 69 lines: spotted mushroom cap, pointed beard, stitched belt, strap and satchel, worn boots. `character/gnome.sh` rigs it, with no landmark.
- `character/badger.sculpt.yaml`: stout toy animal on feet without legs, .72 m, in 21 lines, with a waistcoat of one line.

Take the one that is closer, read it, make every edit you already know of, and shape it on drafts of a few seconds:

```sh
kiln skill character/hero.sculpt.yaml > hero.sculpt.yaml
kiln views hero.sculpt.yaml -draft -o draft.png
```

A draft shows the eyes but blurs other small paint: leave the mouth for the built file. When proportions, hair and clothes are right, build it with its colours:

```sh
kiln review hero.sculpt.yaml -glb hero.glb -device auto -o look.png -at 'orbit=15,4 look=0,1.4,0 zoom=5'
```

Aim `look` at the middle of your head. When the shape is right:

```sh
kiln rig hero.glb -chains hair,skirt -o hero-rig.glb -preview weights.png -view front >/dev/null
kiln clip run,attack,walk,idle,jump hero-rig.glb -o hero-rig.glb
kiln check hero-rig.glb && kiln review hero-rig.glb -o look.png
```

In `weights.png` upper arm, forearm and hand have a colour each, none of a leg or the skirt. If one is off, or a landmark is reported as estimated, give it: `-landmark elbow.L=.31,.925,0 -landmark elbow.R=-.31,.925,0`, likewise neck, head, shoulder, wrist, handTip. A point t metres along the frame `arm` lies at x + .66 t, y - .75 t. `look.png` has a row for each of the first three clips. A weapon and other clips: `kiln skill rig-animate`.

## Another character

- **Proportions**: the head frame's `pos` and `scale` carry head, face and hair (.85 realistic, 1 heroic, 1.5 chibi). For a child lower head frame, chest, waist, hips and legs and thicken the limbs. Resize the clothes' `wrap` with the body.
- **Eyes**: the line `eyes` is both of them. `style` anime, cartoon, natural (grown up, `radius: .014`) or button (toy); `color` is the iris, `radius` half the height, `eye: {tilt: .15, look: [.2,0], irisSize: .9}` the expression. Without `op: paint` they are glossy domes that can `blink: true`.
- **Arms** are drawn along +x in the frame `arm`; its `rot` z is -.85 for the A-pose, which rigs best, -1.34 hanging. A sleeve or bare arm of one material is one `tube` through shoulder, elbow and wrist with a radius at each, `points: [{pos: [0,0,0], radius: .05}, ...]`: capsules blended into each other swell at the joints.
- **Hair**: coloured by the material plus the locks' `gradient` (root, tip). `around` is where locks start (0 front, 3.14 back), `length` how far they fall (.5 long, swings in clips; short is .28, flare 0, flick 0; .22 shaves the nape), `count` and `width` how fine, `flick` turns tips out. Bald: drop the hair lines.
- **Hat or helmet**: drop the locks, which would grow over it, and shape the cap as in the dwarf, with its rim. A wide brim hides the face: tilt it back and look from `-orbit 0,15`.
- **Straw, fringe, tassel**: thinner than two cells of its grid a strand comes out soft and fat: .013 m in the body's, .0036 in a .25 m group of its own with `resolution: 224`. Finer: `fur`, or cards, `kiln gen mesh haircard`.
- **Armour**: start from the knight, also for a robot. Plates are parts of their own in a `surface: separate, shells: member` group, so their edges stay crisp, each a bit wider than the one it covers. Polished steel is `metallic: 1, roughness: .3` without a `surface`, which would add blotches. Sight and breaths are cut with `op: subtract, k: 0, sharp: true` boxes in the visor's group, over a dark head. A plume is `strands`, not one fat tube.
- **Clothes**: one line each after the body, which cuts them to it, stout or slender: `{name: vest, shape: garment, style: waistcoat, color: '#a5342f', trim: {width: .012, color: '#e3b04a'}, cut: {buttons: 3, back: cloud}}`. `style`: waistcoat, jacket, shirt, robe, apron, skirt, trousers, cape. More in `cut`: `hem: .48` and `waist: .93` (heights), `flare`, `collar: stand`, `front: crossed`, `buttonStyle: knot`, `sleeves: .5`, `hemBand: wave`, `pockets: patch`. Inner ones first. A tabard or flag is a panel, `wrap: [[radius, y], ...]` and `outline` in metres round and down; all round it takes half a width above 3.2 x the largest radius.
- **Belt, strap, cuff, hem, sole**: one line each, `shape: band, on: <body>, pos: <a point of its plane>, rot, width, thickness, trim: {stitch: {}}`. `ornament: wave` (fret, scroll, cloud, petals...) gilds it. After its body, in its group with `k: 0`, it bends with it in every clip, without a `bone`. Stripes and bellows on a limb are bands too: paint smears at folds. Spots, buttons, studs: one line with `snap: {to: <body>, align: true}` and `repeat: {at: [[x, y, z, scale], ...]}`.
- **Gear in groups of its own** (`surface: separate`) moves by what its name and shape say, so call it `boots`, `gloves`, `belt`, `bag`, `cape`, `backpack`, `staff`, `plate`, sleeves in their shirt's group; the rig then needs no landmark.
- **Coat, robe**: in the hero one line instead of `skirt`, `style: jacket, cut: {hem: .48, waist: .93, flare: .12}` or `style: robe, cut: {waist: .93}`; the belt goes over it. Rig with `-chains hair,skirt`, which swings it clear of the legs; for a run drop `thigh` and `bootTop`.
- **Beard**: the dwarf's `beard` line; with it drop `blush`, which would tint it. A solid one of locks that ends in a point is `shape: beard, on: head, line: <from the ear to under the nose>, tips: [[0, y, z]]`, as in the gnome. Thick brows or moustache: a tube in `group: hair` without `op: paint`.

## Knight, armed and walking

Its colours stand in the two files' `materials`:

```sh
for f in character/knight.sculpt.yaml character/shield.sculpt.yaml; do kiln skill $f > $(basename $f); done
kiln sculpt knight.sculpt.yaml -color-texture 2048 -normal-map 2048 -device auto -o knight.glb && kiln sculpt shield.sculpt.yaml -o shield.glb
kiln gen mesh sword -style broadsword -hd -textured -o sword.glb
kiln rig knight.glb -o rig.glb -preview weights.png -view front >/dev/null
kiln socket rig.glb -add shield_arm:LeftLowerArm:.15,-.03,.03:0,65,25 -attach shield.glb:shield_arm -o armed.glb
kiln clip idle,walk,attack armed.glb -equip sword.glb -sheet clips.png -o armed.glb
```

Its fists are modelled closed, so no `-fingers`; `finger` and `thumb` from the hero open them. The shield's socket stands it upright outside the lowered forearm. More clips: `kiln skill rig-animate`.

A picture of the finished character, posed: `kiln skill present`.

## Good numbers

30k triangles with `-normal-map 2048`, as the colour texture, 8 materials, 2.5 MB. `triangles: 60000` only for a hero seen close; low budget 15000.

## What goes wrong

- Fingers stretch across the picture in a clip: they are fused with hips or skirt. Keep the A-pose, hands clear of clothes, and check the arm's landmarks.
- Panel open at the back: outline too narrow, see Clothes.
- Panel torn between the legs: `conform` follows each leg, leave it out below the waist.
- Dark patches in a skirt or coat: hips or thighs come through, widen it there.
- Mouth or brows missing: paint must be long in z (.05) to reach the surface of a deeper or flatter face.

Stop when six views read as the character asked for, the face is clean close up, and run and attack show no stretching.
