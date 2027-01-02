# Rig and animate: a mesh you were given, or more clips for your own

From a bare .glb, .obj, .fbx or .stl to a rigged character with clips, a weapon in the hand and an engine file. A person or a sound rig needs one call:

```sh
kiln clip idle,walk,run,attack in.glb -equip sword.glb -sheet clips.png -o hero.glb
```

It rigs a model without bones, puts the weapon in the right hand by its handle and closes the fingers round it, makes every clip and writes `clips-idle.png`, `clips-walk.png` and so on. Read those pictures (step 5) and ship (step 6). Leave out `-equip` for empty hands. The steps between are for a mesh that stands wrong and for joints in the wrong place.

## 1. Stand it up

```sh
kiln inspect in.glb && kiln render in.glb -view front -look-at 0,1,0 -ortho-scale 2 -size 1000x1000 -o front.png
```

`bounds` must read like a person: metres, feet at y = 0, tallest along Y, and in the picture the face looks at you. Otherwise fix it first and look again; `kiln rig` refuses a giant or lying figure and prints the command:

```sh
kiln pivot in.obj -axis-convert z-up-to-y-up -units cm-to-m -o in.glb   # leave out the flag you do not need; -rotate-y 180 when it shows its back; -fit-height 1.8 when the size is plain wrong
```

The picture is also your ruler: with these flags it is 500 px per metre, x = (px - 500) / 500, y = 2 - py / 500. The character's left is +X, right in the picture. Much over 30,000 triangles (60,000 for a hero seen close)? Decimate now, before the rig (`kiln skill fix-optimise`).

## 2. Rig, look at the weights

```sh
kiln rig in.glb -o rig.glb -preview weights.png -view front -size 700x700
```

A skirt, dress, coat or robe over the thighs, and hair to the shoulders or longer, get chains by themselves and swing in every clip. Add `-chains hair,skirt` for shorter ones, `-fingers` when it will hold something or make gestures. The model has bones and clips already, but its long hair is stiff: one call lays guides down the locks and swings them in all of its clips, clear of the body:

```sh
kiln clip springs hero.glb -o hero.glb
```

Look at `weights.png`: every limb its own colours, left and right different, hands free of the leg or skirt colour, chest not in the head's colour. Something wrong, or landmarks reported as estimated: read the joints off `front.png` and give them, both sides: `-landmark neck=0,1.48,0 -landmark head=0,1.54,0 -landmark chest=0,1.2,0 -landmark shoulder.L=.34,1.43,0 -landmark elbow.L=.36,1.2,0 -landmark wrist.L=.36,.88,0 -landmark shoulder.R=-.34,1.43,0 ...` (also hips, spine, handTip, hip, knee, ankle, toe, crotch, armpit).

**Robot, armour, mannequin, anything made of separate hard parts:** the same call. `kiln rig` binds each solid part to one bone, puts the joints at the joint balls and lists the parts by number under their bones. A body dressed in separate shells (boots, belt, bag, plates) also stays together. `kiln rigcheck rig.glb` bends every joint and fails a part that shears, crumples or comes off. A part on the wrong bone: `-bind 9=LeftUpperLeg`, or by node or material name, `-bind Pauldron=LeftUpperArm`. Parts that still bend: `-rigid on`; a clothed body taken for a machine: `-rigid off`.

**Animals, insects, wings:** templates and gaits are in `kiln skill creature`; steps 1, 5 and 6 here hold for them too.

## 3. Clips

Several in one call, each added to the same file; the arms hang relaxed beside the body and its clothes whatever the modelled pose:

```sh
kiln clip idle,walk,run,attack,jump rig.glb -sheet clips.png -o rig.glb
```

Also `hit death cast block dodge crouch wave cheer talk sit strafe_l strafe_r climb interact pickup_ground stun knockdown getup guard swim crawl carry push turn start stop`. Walk and run move the body forward; `-in-place` keeps it on the spot, for engines that move it themselves. `wave` raises the hand beside the head, open with `-fingers`. One clip takes its own flags: `-cadence 115` steps a minute, `-stride .5` metres a cycle, `-travel-speed 1.4`, `-duration 2`, `-intensity 1.3`, `-side left`, `-name patrol`. Attack over a walk: `kiln clip layer rig.glb -clip walk -overlay attack -mask upper_body -name walk_attack -o rig.glb`.

A motion of your own, keys in a `bow.tween.yaml`: `kiln clip tween rig.glb -spec bow.tween.yaml -o rig.glb`. The bones of `kiln rig` turn in degrees about the model's own axes from the pose it was modelled in: x -60 swings LeftUpperArm or LeftUpperLeg forward, LeftLowerArm x -90 bends the elbow, LeftLowerLeg x 60 the knee, Head x 20 nods and y 30 looks to its left; from an A-pose LeftUpperArm z -40 hangs the arm, z 45 levels and z 120 raises it, RightUpperArm with the other sign. End on the keys of t 0 to loop.

Clips from elsewhere, Mixamo .fbx or .bvh included: `kiln retarget -from dance.fbx -to rig.glb -ik feet -o rig.glb`.

## 4. A weapon in the hand

The weapon goes in with the first clips, since every clip carries it clear of the body and the ground and `attack` and `guard` plan the path of its blade:

```sh
kiln gen mesh sword -style broadsword -hd -textured -o sword.glb   # or the weapon you were given
kiln clip guard,attack,walk,run rig.glb -equip sword.glb -sheet armed.png -o armed.glb
```

`guard` is the idle of a fight. `-style slash|horizontal|backhand|overhead|thrust|combo` on `kiln clip attack` picks the strike; use `overhead` for an axe, hammer or club. A second weapon or a shield: another `-equip shield.glb:LeftHand`. A rig of your own needs finger bones (`kiln rig -fingers`), or the handle sticks through an open hand; a hand modelled as a fist does not.

The hand takes the weapon by its `socket_grip` node, which every weapon of `kiln gen` has, else by the handle its shape shows. Held at the wrong place: `kiln socket w.glb -add socket_grip::0,.12,0 -o w.glb`, +Y toward the blade. A weapon for a model that has its clips already: `kiln socket rig.glb -attach w.glb:RightHand -o armed.glb`, which closes the fingers round it in every clip. Shield strapped outside the forearm: `-add shield_arm:LeftLowerArm:.15,-.03,.03:0,65,25 -attach shield.glb:shield_arm`. Helmet: `kiln socket rig.glb -attach helmet.glb:Head`, scaled to the head first with `kiln pivot -fit-height`; something on the back: `-add back:Chest:0,.1,-.15:0,0,140 -attach sword.glb:back`.

## 5. Look at the motion

`-sheet clips.png` on any `kiln clip` call writes each clip's moments as labelled tiles from the side, the front and three quarters; for an attack its guard, wind-up, cut, hit and recovery. Read one for every kind of clip. The call's own line says how near the blade comes to the body and the ground. All clips on one sheet, with moments from close by, whether each loops and its steps a minute:

```sh
kiln review armed.glb -o look.png -at 'clip=attack t=40% on=right hand' -at 'clip=walk t=0.3 on=knee'
```

## 6. Ship

```sh
kiln check armed.glb
kiln export armed.glb -o armed.fbx -events-sidecar unity   # unreal, godot
```

The sidecar carries the clip events, such as footsteps and the moment of a hit, and which clips loop; `kiln clip import-settings armed.glb -engine unity` adds the humanoid avatar.

Send the .glb to Godot, the web and NSGo. For Unity and Unreal send the .fbx with the PNGs beside it.

## Good numbers

Plant error 0 m, walk 110 to 120 steps a minute, at most 4 influences, `kiln rigcheck armed.glb` OK (its warning about upper_chest and toes is normal; `painted_edge_stretched` is a stripe that smears at a fold: end it clear of there), under 128 bones.

## What goes wrong

- The hand holds the blade or the air beside the handle: give the weapon a `socket_grip`, step 4.
- Skin stretched from the hand to the hip or thigh, with a `skin-weight-bleed` warning: the hand is fused with the leg in the mesh; give the arm's landmarks, or part the two in the model.
- Trousers through a short skirt: `-chains skirt`.
- The hilt lies on the back of the hand: the thumb is not on +Z in the rest pose; the hands are turned palm forward.
- Blade through a leg or a coat in a clip from elsewhere: `kiln clip depenetrate armed.glb -clip dance -o armed.glb` moves the arm that holds it.

Stop when one sheet per kind of clip and one big frame show nothing broken.
