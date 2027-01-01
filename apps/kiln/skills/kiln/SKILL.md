---
name: kiln
description: Make, check, review, rig, animate and export 3D models and scenes with the kiln command line, headless and without a GPU. Use when a task asks for a 3D model, character, creature, prop, hard-surface part, room or level, game asset, texture, turntable, sprite sheet or glTF/.glb file, when it gives concept art or a photo to model from, or when a model must be repaired, shrunk, converted, rigged or animated.
---

# Kiln

You write a YAML file, `kiln` builds a model from it and renders a PNG, you look at the picture and change the file. Each kind of task has a recipe with the exact commands, finished example files and the mistakes that really happen.

## The loop

1. **Read everything in one call**: `kiln skill -start hard-surface/lamp` prints the recipe, its closest example and all keys of the file format. Follow them instead of help pages.

| Task | Recipe | Examples |
|---|---|---|
| person, hero, knight, dwarf | `character` | hero, dwarf, gnome, coat, knight |
| animal, monster, insect, statue, organic shape | `creature` | fox, drake, tortoise, crab, octopus, lantern |
| gadget, weapon, furniture, vase, machine part, exact sizes | `hard-surface` | radio, blaster, nightstand, lamp, bracket, jar |
| room, landscape, level, light | `scene` | study, camp, living |
| match a drawing, turnaround sheet or photo | `concept`, with one of the above | |
| rig a given mesh, clips, weapon in the hand | `rig-animate` | |
| repair, bend or recolour by formula, fewer triangles, LODs, UVs, bake, budget, convert, report | `fix-optimise` | |
| tileable material, sprite sheet | `texture-2d` | wood, wall, plate, lava |
| product shot, turntable, icon | `present` | vase |

2. **Write the file** from the example, never from nothing, with every edit you already know of in one go. Parts of different kinds are files of their own, each where it stands in the whole.
3. **Build and look in one call**, and read the picture in the same step:

```sh
kiln review lamp.cad.yaml bird.sculpt.yaml -glb thing.glb -o look.png -at shade -at 0,1.2,.1,.15
```

It builds and textures the files, joins them into `thing.glb`, checks it and draws one sheet: large, four sides, close-ups of each `-at` (a part, material, file or place x,y,z,radius) and a row per clip. What did not change comes from a cache. An error names the line and the fix; `thing.glb` is then the older one.

4. **List everything that is wrong**, in the picture and in the text, change all of it, and review again with `-at` on what you changed. Two or three rounds are enough; done means seen from every side and like what was asked.
5. **Hand in `thing.glb`** once the review reports no error. Rig and clips (`rig-animate`) come after the shape; then `kiln review rigged.glb -o look.png`.

A slow sculpt gets its first shape on drafts of seconds: `kiln views x.sculpt.yaml -draft -o draft.png`, with `-ref sheet.reference.yaml` beside the drawing.

In an installed skill the recipes are `recipes/<recipe>.md` beside this file, their examples in `recipes/<recipe>/`. Over MCP they are the resources `kiln://skill/recipes/<recipe>.md`.

No recipe fits (smoke, fire `smokesim`, water `liquidsim`, sound, UI, film)? `kiln help -search "<task in English>"` ranks all commands and `kiln gen -search "<thing>"` the 1,100 generators of finished models, places and textures.

## What holds everywhere

- **Axes**: metres, +Y up, the front faces +Z, +X is the subject's own left and on the right of a front view; a model stands on y = 0.
- **Camera**: `-orbit azimuth,elevation,metres`: 0 is the front, 90 the +X side, 180 the back; without the metres it fits the model. `-look-at x,y,z` is what it aims at. `kiln views` gives six sides at once. 400 to 800 pixels are enough while you work; a slow command that has `-device auto` runs on the GPU with it.
- **Clips**: `kiln frames` writes `contact.png`, all frames on one sheet; read only that.
- **Flags and keys**: never guess them. Help pages are long: `kiln render -h 2>&1 | grep -A2 -- '-orbit'`. YAML keys beyond the example: `kiln spec sculpt`, `cad` or `texture` (6 KB each), `kiln spec scene | grep -A3 <word>`.
- **A name that is gone** fails with exit code 2 and says what to run instead. Exit code 1 is a failure or an error in the file, with its line and a fix.
- `-json` prints one JSON document, to read a result in a script. Give `-o` on every command and work in the project's directory, not in `/tmp`.
- **Warnings to ignore** when the picture is fine: sliver triangles, a coplanar overlap of a few mm².

## Sculpts (`*.sculpt.yaml`)

- Radians. `mirror: x` at the top makes the right side; a single part off the middle needs `mirror: false`.
- `kiln review -glb` bakes colours and relief to maps of 2048 texels; `-maps 4096` is for extreme close-ups. A draft has no maps, so its face is a smear.
- **No material stays one flat colour**: `surface:` names what it is made of (`skin hide scaly-hide horn bone bark wood moss leather cloth stone cracked-stone mossy-stone metal painted-metal rusty-metal glaze`) and kiln draws colour, roughness and relief; `color` still sets the hue. `coats: [moss, dust]` lays wear over it, `surfaceScale` and `surfaceRelief` change size and depth. It shows in the built file, not in a draft. Polished metal: only `metallic: 1, roughness: .3`.
- Painted lines (`op: paint` tubes for mouth, brow, lash) are laid on the surface when written within about 1 cm of it on a person-sized figure. `sculpt-paint-unused` and `sculpt-paint-gap` name what does not show: move its points nearer. `snap: false` keeps a line where it is written, for a seam that runs under a belt.
- `k` is how far a part melts into the rest; `sharp: true` with `k: 0` keeps a hard edge. A group with `surface: separate` never melts into the body: hair, cloth, wings, horns, eyes.
- `colorBlend: .004` keeps colour borders clean.
- A detail needs two grid cells, and a cell is the longest side divided by `resolution`: `sculpt-thin-feature` means raise the group's `resolution` or the thickness, not the triangles.
