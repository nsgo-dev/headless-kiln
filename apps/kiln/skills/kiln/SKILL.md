---
name: kiln
description: Make, check, review, rig, animate and export 3D models and scenes with the kiln command line, headless and without a GPU. Use when a task asks for a 3D model, character, creature, prop, hard-surface part, room or level, game asset, texture, turntable, sprite sheet or glTF/.glb file, when it gives concept art or a photo to model from, or when a model must be repaired, shrunk, converted, rigged or animated.
---

# Kiln

You write a YAML file, `kiln` builds and renders it, you look at the picture and change the file.

## The loop

1. **Read everything in one call**: `kiln skill -start hard-surface/lamp` prints the recipe, its closest example and all keys of the file format, for what moves those of a clip too.

| Task | Recipe | Examples |
|---|---|---|
| person, hero, knight, dwarf | `character` | hero, dwarf, gnome, coat, knight |
| animal, monster, insect, statue, organic shape | `creature` | fox, drake, tortoise, crab, octopus, lantern |
| gadget, weapon, furniture, bricks, roof, vase, running machine, exact sizes | `hard-surface` | radio, blaster, nightstand, lamp, bracket, bakehouse, clock, jar |
| room, landscape, level, light | `scene` | study, camp, living |
| match a drawing, turnaround sheet or photo | `concept`, with one of the above | |
| rig a given mesh, clips, weapon in the hand | `rig-animate` | |
| repair, bend or recolour by formula, fewer triangles, LODs, UVs, bake, budget, convert, report | `fix-optimise` | |
| tileable material, sprite sheet | `texture-2d` | wood, wall, plate, lava |
| product shot, turntable, icon | `present` | vase |

2. **Write the file** from the example, never from nothing, with every edit you already know of in one go. Parts of different kinds are files of their own, each where it stands in the whole. What makes it more than the list you were given goes in now, where it costs lines and not rounds:
   - what the eye goes to, and what it feels: a face with large open eyes that look at you, brows, mouth and blush, a lit window in a house;
   - small things that tell a story: who made, uses or inhabits it, what just happened there;
   - every side: walls finished inside and out, a back with its own detail;
   - something worn, leaning or unlike its twin, growth and dirt where they would be;
   - the light of the place in what glows.
3. **Build and look in one call**, and read the picture in the same step:

```sh
kiln review lamp.cad.yaml bird.sculpt.yaml -o look.png -at shade -at 0,1.2,.1,.15
```

It builds, textures and joins the files and draws one sheet: large, four sides, close-ups of each `-at` (a part, material, file or place x,y,z,radius) and the clips. Sculpts are built as a draft, in seconds.

4. **Repair**: list everything that is wrong, in the picture and in the text, change all of it in one edit, and review again with `-at` on what you changed.
5. **Judge it**, once a review shows no fault: two minutes that decide the result.
   - Review with `-at` on the face or main feature and on every place where two things join; follow the outline in the four sides.
   - Write down the three things a strict judge would mark down: sleepy eyes, a head like a plain ball, growth in lumps, a part in the air, a bare side, what `plainest` in the text names.
   - Fix all three in one edit, review the same places again, repair what that broke.
6. **Hand in**: the same call with `-glb thing.glb` builds in full and checks the mesh; read its text, its picture only if the text names something new. After an error `thing.glb` is the older one. Rig and clips come after the shape, by the recipe; `kiln review rigged.glb -o look.png` then shows every clip and says whether it loops, `-at 'clip=walk t=0.3 on=knee'` one moment from close by.

The recipes are `recipes/<recipe>.md` beside this file, over MCP `kiln://skill/recipes/<recipe>.md`.

No recipe fits (smoke, fire `smokesim`, water `liquidsim`, sound, UI, film)? `kiln help -search "<task in English>"` ranks all commands and `kiln gen -search "<thing>"` the 1,100 generators of finished models, places and textures.

## What holds everywhere

- **Axes**: metres, +Y up, the front faces +Z, +X is the subject's own left and on the right of a front view; a model stands on y = 0.
- **Camera**: `-orbit azimuth,elevation,metres`: 0 is the front, 90 the +X side, 180 the back; without the metres it fits the model. `-look-at x,y,z` is what it aims at. `kiln views` gives six sides at once.
- **Clips**: `kiln frames` writes `contact.png`, all frames on one sheet; read only that.
- **Flags and keys**: never guess them. Help pages are long: `kiln render -h 2>&1 | grep -A2 -- '-orbit'`. Keys of a scene: `kiln spec scene | grep -A3 <word>`.
- Give `-o` on every command and work in the project's directory, not in `/tmp`.
- **Warnings to ignore** when the picture is fine: sliver triangles, a coplanar overlap of a few mm².

## Sculpts (`*.sculpt.yaml`)

- Radians. `mirror: x` at the top makes the right side; a single part off the middle needs `mirror: false`.
- `kiln review -glb` bakes colours and relief to maps of 2048 texels; `-maps 4096` is for extreme close-ups.
- **No material stays one flat colour**: `surface:` names what it is made of (`skin hide scaly-hide horn bone bark wood moss leather cloth velvet stone cracked-stone mossy-stone metal painted-metal rusty-metal glaze`) and kiln draws colour, roughness and relief; `color` still sets the hue. `coats: [moss, dust]` lays wear over it, `surfaceScale` and `surfaceRelief` change size and depth. Polished metal: only `metallic: 1, roughness: .3`.
- Painted lines (`op: paint` tubes for mouth, brow, lash) are laid on the surface when written within about 1 cm of it on a person-sized figure. `sculpt-paint-unused` and `-gap`: move its points nearer.
- `k` is how far a part melts into the rest; `sharp: true` with `k: 0` keeps a hard edge. A group with `surface: separate` never melts into the body: hair, cloth, wings, horns, eyes.
- A detail needs two grid cells, each the longest side divided by `resolution`: `sculpt-thin-feature` means raise the group's `resolution` or the thickness, not the triangles.
