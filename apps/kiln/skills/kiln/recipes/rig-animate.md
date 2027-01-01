# Rig and animate: a mesh you were given, or more clips for your own

From a bare .glb, .obj, .fbx or .stl to a rigged character with clips, a weapon in the hand and an engine file. 6 to 10 calls, about a second each.

Files: `rig-animate/arms.pose.yaml` (lowers the arms).

## 1. Stand it up

```sh
kiln inspect in.glb && kiln render in.glb -view front -look-at 0,1,0 -ortho-scale 2 -size 1000x1000 -o front.png
```

`bounds` must read like a person: metres, feet at y = 0, tallest along Y, and in the picture the face looks at you. Otherwise fix it first and look again; `kiln rig` refuses a giant or lying figure and prints the command:

```sh
kiln pivot in.obj -axis-convert z-up-to-y-up -units cm-to-m -o in.glb   # leave out the flag you do not need; -rotate-y 180 when it shows its back; -fit-height 1.8 when the size is plain wrong
```

The picture is also your ruler: with these flags it is 500 px per metre, x = (px - 500) / 500, y = 2 - py / 500. The character's left is +X, right in the picture. Much over 60,000 triangles? Decimate now, before the rig (`kiln skill fix-optimise`).

## 2. Rig, look at the weights

```sh
kiln rig in.glb -o rig.glb -preview weights.png -view front -size 700x700
```

A skirt, dress, coat or robe over the thighs gets chains by itself and swings with the legs. Add `-chains hair,skirt` for long hair or a short skirt, `-fingers` when it will hold something or make gestures.

Look at `weights.png`: every limb its own colours, left and right different, hands free of the leg or skirt colour, chest not in the head's colour. Something wrong, or landmarks reported as estimated: read the joints off `front.png` and give them, both sides: `-landmark neck=0,1.48,0 -landmark head=0,1.54,0 -landmark chest=0,1.2,0 -landmark shoulder.L=.34,1.43,0 -landmark elbow.L=.36,1.2,0 -landmark wrist.L=.36,.88,0 -landmark shoulder.R=-.34,1.43,0 ...` (also hips, spine, handTip, hip, knee, ankle, toe, crotch, armpit).

**Robot, armour, mannequin, anything made of separate hard parts:** the same call. `kiln rig` binds each solid part to one bone, puts the joints at the joint balls and lists the parts by number under their bones. `kiln rigcheck rig.glb` bends every joint and fails a part that shears. A part on the wrong bone: `-bind 9=LeftUpperLeg`, or by node or material name, `-bind Pauldron=LeftUpperArm`. Parts that still bend: `-rigid on`; a clothed body taken for a machine: `-rigid off`.

**Animals, insects, wings:** templates and gaits are in `kiln skill creature`; steps 1, 5 and 6 here hold for them too.

## 3. Clips

A mesh modelled with its arms about 45 degrees out would walk around like that. Lower them first; a T-pose needs nothing, and an arm should end about 15 degrees from the body:

```sh
kiln skill rig-animate/arms.pose.yaml > arms.pose.yaml
kiln pose apply -pose arms.pose.yaml -bake-rest rig.glb -o rig.glb
for c in idle walk run attack jump; do kiln clip $c rig.glb -o rig.glb; done
```

Also `hit death cast block dodge crouch wave cheer talk sit strafe_l strafe_r climb interact pickup_ground stun knockdown getup guard swim crawl carry push turn start stop`. Walk and run move the body forward; `-in-place` keeps it on the spot, for engines that move it themselves. Useful: `-stride 0.6`, `-travel-speed 1.4`, `-intensity 1.3` (actions), `-duration`, `-side left`, `-name`. Attack over a walk: `kiln clip layer rig.glb -clip walk -overlay attack -mask upper_body -name walk_attack -o rig.glb`.

Clips from elsewhere, Mixamo .fbx or .bvh included: `kiln retarget -from dance.fbx -to rig.glb -ik feet -o rig.glb`.

## 4. A weapon in the hand

The weapon goes in before the clips: `clip attack` and `guard` plan the path of its blade and keep it off the body. Rig with `-fingers`, 15 bones a hand, a mitten included, or the shaft sticks through an open hand; leave out `pose apply` for a T-pose.

```sh
kiln gen mesh sword -style broadsword -hd -textured -o sword.glb   # or the weapon you were given
kiln rig in.glb -fingers -o rig.glb && kiln pose apply -pose arms.pose.yaml -bake-rest rig.glb -o rig.glb
kiln socket rig.glb -attach sword.glb:RightHand -o armed.glb
for c in guard attack walk run; do kiln clip $c armed.glb -sheet $c.png -o armed.glb && kiln grip armed.glb -prop sword -clip $c -glb t.glb >/dev/null && mv t.glb armed.glb; done
```

`guard` is the idle of a fight. `-style slash|horizontal|backhand|overhead|thrust|combo` picks the strike; use `overhead` for an axe, hammer or club. `grip` closes the fingers round the handle; `-prop` is the weapon's file name.

The hand closes at the weapon's origin, the shaft along its +Y. Where the origin is not in the handle (`kiln inspect` shows y starting at 0), first `kiln socket w.glb -add socket_grip::0,.12,0 -o sword.glb`; a weapon that lies differently, `kiln pivot w.glb -rotate 0,0,90 -origin keep -o w.glb`. A hand modelled as a closed fist: leave out `-fingers` and `grip`. Shield: `-add shield_arm:LeftLowerArm:.15,-.03,.03:0,65,25 -attach shield.glb:shield_arm`, upright outside an arm lowered by `arms.pose.yaml`; helmet: `:Head`, scaled to the head first with `kiln pivot -fit-height`; something on the back: `-add back:Chest:0,.1,-.15:0,0,140 -attach sword.glb:back`.

## 5. Look at the motion

`-sheet attack.png` on any `kiln clip` call writes the clip's moments as labelled tiles from the side, the front and three quarters; for an attack its guard, wind-up, cut, hit and recovery. Read one for every kind of clip. The call's own line says how near the blade comes to the body and the ground. A closer look at the hand or the skirt:

```sh
kiln frames armed.glb -clip attack -only 5 -fps 8 -orbit 40,10,2.6 -size 1000x1000 -o f 2>/dev/null
```

`-orbit 90` is the character's left side. `-gif` or `-mp4` for a preview file.

## 6. Ship

```sh
kiln check armed.glb
kiln export armed.glb -o armed.fbx -events-sidecar unity   # unreal, godot
```

`kiln clip import-settings armed.glb -engine unity` writes more than the sidecar: which clips loop and the humanoid avatar; it marks every clip as looping, so set `loopTime` to 0 for an attack.

Send the .glb to Godot, the web and NSGo. For Unity and Unreal send the .fbx with the PNGs beside it; the sidecar carries the clip events, such as footsteps and the moment of a hit.

## Good numbers

Plant error 0 m, walk 110 to 140 steps a minute, at most 4 influences, `kiln rigcheck armed.glb` OK (its warning about upper_chest and toes is normal), under 128 bones.

## What goes wrong

- `no contact` from `kiln grip`: the handle does not run through the weapon's origin, step 4.
- Skin stretched from the hand to the hip or thigh, with a `skin-weight-bleed` warning: the hand is fused with the leg in the mesh; give the arm's landmarks, or part the two in the model.
- Trousers through a short skirt: `-chains skirt`.
- A shoulder or elbow turns about the wrong place: landmarks.
- The hilt lies on the back of the hand: the thumb is not on +Z in the rest pose; the hands are turned palm forward.
- Blade through the leg in a walk: arms lower than 10 degrees; use a smaller angle in `arms.pose.yaml`.

Stop when one sheet per kind of clip and one big frame show nothing broken; do not polish further than that.
