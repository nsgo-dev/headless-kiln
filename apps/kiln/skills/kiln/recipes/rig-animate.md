# Rig and animate: a mesh you were given, or more clips for your own

From a bare .glb, .obj, .fbx or .stl to a rigged character with clips, a weapon in the hand and an engine file. 8 to 12 calls, about a second each.

Files: `rig-animate/arms.pose.yaml` (lowers the arms), `rig-animate/hand.py` (adds finger bones).

## 1. Stand it up

```sh
kiln inspect in.glb && kiln render in.glb -view front -look-at 0,1,0 -ortho-scale 2 -size 1000x1000 -o front.png
```

`bounds` must read like a person: metres, feet at y = 0, tallest along Y, and in the picture the face looks at you. Otherwise fix it first and look again; a rig fitted to a lying or giant mesh is garbage:

```sh
kiln pivot in.obj -axis-convert z-up-to-y-up -units cm-to-m -o in.glb   # leave out the flag you do not need; -rotate-y 180 when it shows its back; -fit-height 1.8 when the size is plain wrong
```

The picture is also your ruler: with these flags it is 500 px per metre, x = (px - 500) / 500, y = 2 - py / 500. The character's left is +X, right in the picture. Much over 60,000 triangles? Decimate now, before the rig (`kiln skill fix-optimise`).

## 2. Rig, look at the weights

```sh
kiln rig in.glb -smooth-weights 4 -o rig.glb -preview weights.png -view front -size 700x700
```

Add `-chains hair,skirt` when there is long hair or a skirt: they then swing in every clip. `-smooth-weights 4` stops clothing from cracking open at the hips.

Look at `weights.png`: every limb its own colours, left and right different, hands free of the leg or skirt colour, chest not in the head's colour. Something wrong, many `landmarks estimated`, or a stout or thickly dressed figure, whose arm joints are taken for part of the body: read the joints off `front.png` and give them, both sides: `-landmark neck=0,1.48,0 -landmark head=0,1.54,0 -landmark chest=0,1.2,0 -landmark shoulder.L=.34,1.43,0 -landmark elbow.L=.36,1.2,0 -landmark wrist.L=.36,.88,0 -landmark shoulder.R=-.34,1.43,0 ...` (also hips, spine, handTip, hip, knee, ankle, toe, crotch, armpit).

**Robot, armour, mannequin, anything made of separate hard parts, or arms hanging against the body:** give the landmarks, then replace the weights. The skeleton stays, and parts stop shearing:

```sh
kiln skinbind in.glb -rig rig.glb -method bone-heat -o rig.glb
```

**Animals, insects, wings:** templates and gaits are in `kiln skill creature`; steps 1, 5 and 6 here hold for them too.

## 3. Clips

A mesh modelled with its arms about 45 degrees out would walk around like that. Lower them first; a T-pose needs nothing, and an arm should end about 15 degrees from the body:

```sh
kiln skill rig-animate/arms.pose.yaml > arms.pose.yaml
kiln pose apply -pose arms.pose.yaml -bake-rest rig.glb -o rig.glb
for c in idle walk run attack jump; do kiln clip $c rig.glb -o rig.glb; done
```

Also `hit death cast block dodge crouch wave cheer talk sit strafe_l strafe_r climb interact pickup_ground stun knockdown getup attack2 swim crawl carry push turn start stop`. Walk and run move the body forward; `-in-place` keeps it on the spot, for engines that move it themselves. Useful: `-stride 0.6`, `-travel-speed 1.4`, `-intensity 1.3` (actions), `-duration`, `-side left`, `-name`. Attack over a walk: `kiln clip layer rig.glb -clip walk -overlay attack -mask upper_body -name walk_attack -o rig.glb`.

Clips from elsewhere, Mixamo .fbx or .bvh included: `kiln retarget -from dance.fbx -to rig.glb -ik feet -o rig.glb`.

## 4. A weapon in the hand

`kiln rig` makes no finger bones, so a sword would stick through an open hand; `hand.py` adds them, 15 a hand. Give it the point between the fingertips of the +X hand, read off `front.png` (z from `inspect` or 0). The order matters: bones, weights, arms, then for each clip the clip and the grip, the weapon last. Drop the `pose apply` for a T-pose.

```sh
kiln skill rig-animate/hand.py > hand.py
kiln gen mesh sword -style broadsword -hd -o w.glb && kiln texture -auto w.glb -o w.glb   # or the weapon you were given
kiln socket w.glb -add socket_grip::0,0,0:0,90,0 -o sword.glb
kiln rig in.glb -o bones.glb && python3 hand.py bones.glb .532,.668,0
kiln skinbind in.glb -rig bones.glb -method bone-heat -o rig.glb && kiln pose apply -pose arms.pose.yaml -bake-rest rig.glb -o rig.glb
for c in idle walk run attack; do kiln clip $c rig.glb -o rig.glb && kiln grip rig.glb -prop sword.glb -clip $c -o grip.pose.yaml -glb t.glb >/dev/null && mv t.glb rig.glb; done
kiln socket rig.glb -attach sword.glb:RightHand -o armed.glb
```

`socket_grip` is where the hand closes, the shaft along the weapon's +Y; no weapon has the node by itself, and without it `grip` says `no contact`. `0,0,0` is its place, right for a weapon with its origin in the grip (`kiln inspect` shows y from below 0 to above); one that starts at y = 0 needs a height, such as `0,.12,0`. `0,90,0` turns an edge that looks along X, as on generated axes and swords, to the front. A weapon that lies differently: first `kiln pivot w.glb -rotate 0,0,90 -origin keep -o w.glb`.

Axe, hammer, club: `kiln clip attack2 -side right`, an overhead chop, instead of `attack`, a slash. In the wind-up of both a long shaft can brush the ear or hair of a big head for a few frames; that is not worth a script of your own, but say so. The hand is a mitten or a fist, or there are no fingers: leave out `hand.py` and `grip`, only `socket`. Shield: `-attach shield.glb:LeftLowerArm`; helmet: `:Head`, scaled to the head first with `kiln pivot -fit-height`; something on the back: `-add back:Chest:0,.1,-.15:0,0,140 -attach sword.glb:back`. This route drops `-chains`: choose fingers or swinging hair.

## 5. Look at the motion

```sh
kiln frames armed.glb -clip attack -fps 8 -orbit 330,10,3 -size 300x360 -o f1 2>/dev/null
kiln frames armed.glb -clip walk -fps 8 -orbit 90,5,3 -size 300x360 -o f2 2>/dev/null
kiln frames armed.glb -clip attack -only 5 -fps 8 -orbit 40,10,2.6 -size 1000x1000 -o f3 2>/dev/null
```

Read `f1/contact.png`, `f2/contact.png` and the single big frame `f3/frame-000005.png`. `-orbit 90` is the character's left side. `-gif` or `-mp4` for a preview file.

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

- `no contact` from `kiln grip`: the weapon lacks `socket_grip`, step 4.
- Skin stretched from the hand to the hip or thigh: hanging arms got the hip's weights: `skinbind` in step 2.
- Dark cracks or trousers through a skirt: `-smooth-weights 4`; still there: `-chains skirt`.
- A shoulder or elbow turns about the wrong place: landmarks.
- The hilt lies on the back of the hand: the thumb is not on +Z in the rest pose; the fingertip point was read wrong or the hands are turned palm forward.
- Blade through the leg: arms lower than 10 degrees; use a smaller angle in `arms.pose.yaml`.

Stop when one contact sheet per kind of clip and one big frame show nothing broken; do not polish further than that.
