---
name: kiln
description: Make, check, review, rig, animate and export 3D models and scenes with the kiln command line, headless and without a GPU. Use when a task asks for a 3D model, character, creature, prop, hard-surface part, room or level, game asset, texture, turntable, sprite sheet or glTF/.glb file, when it gives concept art or a photo to model from, or when a model must be repaired, shrunk, converted, rigged or animated.
---

# Kiln

You write a YAML file, `kiln` builds a model from it and renders a PNG, you look at the picture and change the file. Each kind of task has a recipe with the exact commands, finished example files and the mistakes that really happen; with it an asset takes about 10 calls.

## The loop

1. **Read the recipe that fits and its closest example in one call**, `kiln skill hard-surface hard-surface/lamp`, and follow them instead of help pages.

| Task | Recipe | Examples |
|---|---|---|
| person, hero, knight, dwarf | `character` | hero, dwarf, coat, knight |
| animal, monster, insect, statue, organic shape | `creature` | fox, drake, crab, octopus |
| gadget, weapon, furniture, machine part, exact sizes | `hard-surface` | radio, blaster, nightstand, lamp, bracket |
| room, landscape, level, light | `scene` | study, camp |
| match a drawing, turnaround sheet or photo | `concept`, with one of the above | |
| rig a given mesh, clips, weapon in the hand | `rig-animate` | |
| repair, fewer triangles, LODs, UVs, bake, budget, convert, report | `fix-optimise` | |
| tileable material, sprite sheet | `texture-2d` | wood, wall, plate, lava |
| product shot, turntable, icon | `present` | |

2. **Copy the example, never start from nothing**: `kiln skill character/hero > hero.sculpt.yaml`, with every edit you already know of in one go.
3. **Shape it on drafts**: `kiln views thing.sculpt.yaml -draft -o draft.png`, also for a `.cad.yaml` or `.assembly.yaml`, shows six sides and the findings within seconds, without maps or a .glb; `-ref sheet.reference.yaml` puts the drawing beside it. Build the real file once the shape is right.
4. **Build and render in one call**, joined with `&&`: after an error the old .glb is still there, and you would judge the previous version. What did not change comes from a cache.
5. **Look at every picture you make**, several at a time: `kiln texsheet a.png b.png -cols 2 -o sheet.png` puts them on one sheet, also for a before and after picture. Name what is wrong, fix all of it, build again. Two or three rounds are enough; done means seen from every side and like what was asked.
6. **Before you hand it in**: `kiln review thing.glb -o review.png` puts a large picture, all sides and close-ups on one sheet and lists what still makes the model look unfinished, worst first, each with the command or key that fixes it. Then run `kiln check` on the file you deliver and fix its errors; its last line names what it did not check and the flags that do.

In an installed skill the recipes are `recipes/<recipe>.md` beside this file, their examples in `recipes/<recipe>/`. Over MCP they are the resources `kiln://skill/recipes/<recipe>.md`.

No recipe fits (sound, water, terrain, UI, a film with camera moves)? `kiln help -search "<task in English>"` ranks all commands and `kiln gen -search "<thing>"` the 1,100 generators of finished models, places and textures.

## What holds everywhere

- **Axes**: metres, +Y up, the front faces +Z, +X is the subject's own left and on the right of a front view; a model stands on y = 0.
- **Camera**: `-orbit azimuth,elevation,metres`: 0 is the front, 90 the +X side, 180 the back; without the metres it fits the model. `-look-at x,y,z` is what it aims at. `kiln views` gives six sides at once. 400 to 800 pixels are enough while you work; a slow command that has `-device auto` runs on the GPU with it.
- **Clips**: `kiln frames` writes `contact.png`, all frames on one sheet; read only that.
- **Flags and keys**: never guess them. Help pages are long: `kiln render -h 2>&1 | grep -A2 -- '-orbit'`. YAML keys beyond the example: `kiln spec sculpt`, `cad` or `texture` (6 KB each), `kiln spec scene | grep -A3 <word>`.
- **A name that is gone** fails with exit code 2 and says what to run instead. Exit code 1 is a failure or an error in the file, with its line and a fix.
- `-json` prints one JSON document, to read a result in a script. Give `-o` on every command and work in the project's directory, not in `/tmp`.
- **Warnings to ignore** when the picture is fine: sliver triangles, a coplanar overlap of a few mm².

## Sculpts (`*.sculpt.yaml`)

For characters and creatures alike:

- Radians. `mirror: x` at the top makes the right side; a single part off the middle needs `mirror: false`.
- The file you deliver is built with `kiln sculpt`, which bakes fine paint into a colour texture by itself; `-color-texture 4096` is for extreme close-ups. A draft has no texture, so its face is a smear.
- **No material stays one flat colour**: `surface:` names what it is made of (`skin hide scaly-hide horn bone bark wood moss leather cloth stone cracked-stone mossy-stone metal painted-metal rusty-metal`) and kiln draws colour, roughness and relief; `color` still sets the hue. `coats: [moss, dust]` lays wear over it, `surfaceScale` and `surfaceRelief` change size and depth. It shows in the built file, not in a draft. Polished metal: only `metallic: 1, roughness: .3`.
- Painted lines (`op: paint` tubes for mouth, brow, lash) are laid on the surface when written within about 1 cm of it on a person-sized figure. `sculpt-paint-unused` and `sculpt-paint-gap` name what does not show: move its points nearer. `snap: false` keeps a line where it is written, for a seam that runs under a belt.
- `k` is how far a part melts into the rest; `sharp: true` with `k: 0` keeps a hard edge. A group with `surface: separate` never melts into the body: hair, cloth, wings, horns, eyes.
- `colorBlend: .004` keeps colour borders clean.
- A detail needs two grid cells, and a cell is the longest side divided by `resolution`: `sculpt-thin-feature` means raise the group's `resolution` or the thickness, not the triangles.
