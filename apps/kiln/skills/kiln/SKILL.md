---
name: kiln
description: Make, check, review, rig, animate and export 3D models and scenes with the kiln command line, headless and without a GPU. Use when a task asks for a 3D model, character, prop, hard-surface part, game asset, turntable, sprite sheet or glTF/.glb file, or when it gives concept art to model from.
---

# Kiln

Kiln builds 3D models from YAML files you write, renders them to PNG so you can look at what you made, and reports line-accurate diagnostics so you can fix it. Every step below is a `kiln` command you run in a shell and read the output of.

## Rules

- Learn a command from the command itself: start from `kiln help`, which lists the core commands of each step; for anything else run `kiln help -search "<task in your own words, in English>"`, which ranks the commands and generators that fit the task and notes the words nothing matched, to try again in others; then run `kiln <command> -h` for its flags before its first use. `kiln help -all` lists every command but is too long to read whole. A name that is gone, merged into another command or mistyped fails with exit code 2 and says what to run instead; with `-json` that is `replacement`, or `suggestions` when it is a guess. Before writing a YAML file, run `kiln spec <format>` for its language reference (`kiln spec` lists the formats). Do not guess keys or flags from memory or copy them from old examples.
- Pass `-json` when you read a result programmatically: stdout then carries exactly one JSON document, also on failure. Exit code 0 is success, 1 a failure or an error diagnostic, 2 a wrong call.
- Work from cheap to expensive: `kiln check` and `kiln inspect` take well under a second; renders take seconds to a minute, more for big meshes and sizes. Keep renders small while iterating.
- Look at every PNG you produce. A model is done only when you have seen it from every side and it matches what was asked.
- Give `-o`: most commands, nearly every generator among them, do not run without it. It names a file or, for a command that writes a set of files, a directory, as `kiln <command> -h` says. The commands that run without it write to `out/` or, as `kiln import`, `kiln clip` and `kiln retarget` do, beside their input. Read the written path from the command's output. Keep intermediate files in the working directory, not `/tmp`.

## Workflow

### 1. Author or import

- Start from a template with `kiln init` when the task fits one (character, prop, scene, sculpt, skinned, cad, assembly).
- Organic shapes (creatures, characters, rocks): write a `*.sculpt.yaml` (`kiln spec sculpt`) and build it with `kiln sculpt`, holding it to [Sculpt quality](#sculpt-quality).
- Hard-surface and mechanical parts: write a `*.cad.yaml` (`kiln spec cad`) and build it with `kiln cad`; `kiln draw` gives a dimensioned drawing to check measurements.
- Combine sculpted and CAD parts with procedural materials in a `*.assembly.yaml` (`kiln spec assembly`), built with `kiln assemble`.
- Existing models: `kiln import` turns a .glb, .gltf, .obj, .stl, binary .fbx, USD .usda/.usdz, Collada .dae, Alembic .abc cache (moving points as a morph-target clip), Blender .blend file (meshes, Principled materials, armatures, shape keys, mirror, array, weld, edge split, displace and the simple deform, cast, smooth, hook, lattice and warp modifiers, actions, cameras, lights and collection instances; `-pose current` poses it at the saved frame and `import` loops its active actions in a cutscene; no Blender needed), MagicaVoxel .vox, .ply mesh, Quake/TrenchBroom .map level or VRM .vrm avatar into a ready-to-render scene, `kiln convert` turns an .fbx, .usda, .usdz, .dae, .abc, .blend, .vox, .ply, .map or .vrm into a .glb for a scene's `model:`, `kiln export scene.yaml -o level.map` writes convex meshes back as TrenchBroom brushes, and every command that takes a model file (`render`, `rig`, `retarget -from`, `bvh`, `vrm`, `mesh` and the rest) reads any of these but a .vrm directly, the `anim*` clip tools among them, `lighting` and `camera` writing it as `<model>.glb` beside their scene; some others take only the kinds their usage line names, such as the .glb, .gltf, .obj or .stl of `weld` and `meshdecimate`, or the .glb of `clip` and `retarget -to`, which add clips to the file they are given, and of `ragdoll`; `kiln convert` writes the .glb for them; `kiln gsplat` cleans 3D Gaussian splat captures (.ply, .splat) and meshes them with `-mesh`; `kiln assets` searches free model, material and HDRI libraries and downloads with the licence. Repair, decimate, unwrap or make LODs with `kiln mesh`. Fix part of an existing mesh with brush strokes (draw, clay, inflate, crease, grab, flatten, smooth, pinch) with `kiln meshsculpt`.
- Stock props, vehicles, buildings, places and materials: `kiln gen -search "<words>"` finds one of kiln's procedural generators, or the command that makes a sound, a UI skin or 2D art: `kiln gen mesh <kind>` makes one model, `kiln gen kit <kind>` the pieces or the whole of a themed place such as a tavern or a dungeon, most with a `-scene`, and `kiln gen tex <kind>` a texture. `kiln gen mesh <kind> -h` shows its flags, `-hd` rounds the curves and bevels the edges of a model that is seen up close, and `-o <model.glb>`, or for a texture `-o <x.png>`, names the output (a kind that makes PBR maps writes x_normal.png and the others beside it, or albedo.png, normal.png and so on in `-o <folder>`); tools that change a model or image stay commands of their own, such as `kiln meshclean` and `kiln texblur`.
- Materials and textures: `kiln texture -auto model.glb -o textured.glb` gives every flat-coloured material of a model, such as one from `kiln gen mesh` or `kiln cad`, the wood grain, metal, stone, cloth or other detail its name calls for, so name materials after what they are (`oak`, `iron`, `leather`); `kiln gen tex <kind>` has the most materials and styles, as loose maps; `kiln texture` synthesises tileable PBR maps with a `*.material.yaml`, layers materials and puts them on a model; `kiln material` previews a material on a shader ball.

### 2. Check

Run `kiln check <file>` after every edit and fix every error before rendering. On a model its last line names what it did not check, with the flags that do; before shipping, add the ones the asset needs. `kiln check -budget <mobile|desktop|hero> <file>` holds a game asset to a triangle, material and texture budget; `kiln inspect` reports counts, bounds, clearances and wall thickness.

### 3. Review from every side

- `kiln views <file>` renders front, right, back, left, top and iso on one labelled sheet. Read it after every meaningful change; one angle hides most mistakes.
- `kiln render` makes a single shot, `kiln uv` shows the UV layout and its problems, `kiln scopes` measures exposure, and `kiln texdiff` compares two renders.

### 4. Match concept pictures

When the task comes with concept art or a turnaround sheet:

- `kiln reference <image>` keys out the background, splits the views and scales them to the real height you give, writing a `*.reference.yaml`.
- `kiln reference -perspective <photo>` solves the camera of a photo or perspective drawing from `-lines` along two or three of the model's axes (with `-origin` and `-scale`) or from six or more `-point` correspondences, so compare, fit and project see the model through it.
- `kiln compare <model> <file.reference.yaml>` measures each view's silhouette overlap (IoU) and names the parts that stick out or fall short. Fix the largest regions first.
- `kiln fit` searches the numbers you choose (or, for a sculpt, those `kiln compare -suggest` proposes) to close the silhouettes, writing a fitted copy. Review the copy with `kiln views` before keeping it.

### 5. Project and bake

Carry detail and colour onto the shipping mesh: `kiln bakemaps` projects a high-poly model's detail and materials onto a low-poly one as PBR maps. `kiln multires <cage> -target <high-poly>` keeps that detail instead as subdivision displacement levels over the low-poly cage, rebuilds any level, and with `-vdm` bakes a vector displacement map. `kiln project <model> <file.reference.yaml>` paints the concept views' colours onto the model's UVs and writes a textured .glb; review it with `kiln views`.

### 6. Rig

`kiln rig <model>` fits a humanoid (T-, A- or I-pose), quadruped, bird, serpent, hexapod or spider skeleton to an unskinned mesh and weights it. Add `-chains` for loose hair or a skirt, and `-preview <file.png>` to render the weights (`kiln rig knight.glb -preview weights.png`); look at it before animating. A sculpt can also carry its own bones (`kiln spec sculpt`).

### 7. Animate

- `kiln clip` adds a walk, run, idle, attack or jump to a humanoid rig, a walk, trot, canter, gallop or idle to a quadruped rig (`kiln clip quadruped -gait trot`), an undulation, tripod, tetrapod or wave gait, flap, glide or hop to a serpent, hexapod, spider or bird rig (`kiln clip creature`), or plays one clip over another (`kiln clip layer`). `kiln animspeed`, `animreverse`, `animtrim`, `animmirror`, `animloop` and `animconcat` (join) edit any clip by name or 0-based index.
- `kiln retarget` carries clips from another humanoid or a BVH motion capture onto the rig.
- Timeline cutscenes (`kiln spec cutscene`) play clips and move objects; check them with `kiln check -anim <file.cutscene.yaml> <scene>` and look at the motion with `kiln frames`, or at its shots with `kiln storyboard`. `kiln frames <model.glb> -clip walk` shows one of a model's own clips without a cutscene; `kiln inspect <model.glb>` lists them.

### 8. Export

`kiln export <scene or model>` writes .glb (with each `-anim` cutscene as a named clip), .fbx (skins, blend shapes and each clip as an animation stack, for Unity and Unreal), .obj, .stl, .3mf, .step, or .usda and .usdz (with one clip, picked by `-clip`, as UsdSkel and transform time samples). A model file exports alone with its rig and clips, as in `kiln export knight.glb -o knight.fbx`; of a scene, `-only <object id>` leaves out the rest. `kiln convert` goes the other way, turning any model file into a .glb. Check an export with `kiln check` and `kiln views` too; neither reads .step.

### 9. Present

`kiln turntable` orbits the model to frames, a GIF or an MP4; `kiln sprite` bakes it, with `-clip` playing one of its clips, into a multi-direction sprite sheet and atlas for 2D games.

## Sculpt quality

A few dozen ellipsoids and capsules at a low resolution make a toy, not a game-ready creature. Before the first sculpt, read the [Crisp edges](https://nsgo.dev/kiln/docs/authoring/#crisp-edges), [Blend groups](https://nsgo.dev/kiln/docs/authoring/#blend-groups), [Surface detail](https://nsgo.dev/kiln/docs/authoring/#surface-detail) and [Common mistakes](https://nsgo.dev/kiln/docs/authoring/#common-mistakes) sections of the [authoring guide](https://nsgo.dev/kiln/docs/authoring/#sculpt-files).

- Concept first: when the task gives no concept art, make one with `kiln gen turnaround <prompt...>` or, from a `*.character.yaml`, `kiln character -until views <file.character.yaml>`, then key it with `kiln reference` and work through step 4. A sculpt is done only when `kiln compare` finds its silhouettes close to every view, not when it first looks like the subject.
- Density: the [Deathwing example](https://github.com/nsgo-dev/headless-kiln/tree/main/apps/kiln/examples/deathwing) shows what a finished creature takes: `resolution: 156`, 189 primitives, 18 of them sharp, 6 `surface: separate` groups, detail layers and 2048-texel maps. Read it, and [hard-surface.sculpt.yaml](https://github.com/nsgo-dev/headless-kiln/blob/main/apps/kiln/examples/sculpt/hard-surface.sculpt.yaml) for crisp machined parts, before deciding a model is dense enough.
- Resolution: a voxel is the sculpt's longest side divided by `resolution:`, and the finest feature must span at least two of them (`kiln sculpt` warns `sculpt-thin-feature` otherwise). Sculpt high and bring the mesh to budget with `kiln sculpt -target-tris 20000 -normal-map 2048 -orm-map 2048`, giving the maps a size since `auto` bakes a normal map only for a `layer: normal` detail layer and an ORM map only with `curvatureRoughness`, or with `kiln bakemaps` onto a low-poly mesh, rather than sculpting at the budget's resolution.
- Crisp edges: give horns, claws, plates and teeth `sharp: true` with `k: 0`; `sharp` alone keeps a smooth join smooth. `-smooth` rounds every crease no sharp primitive holds, so mark every hard edge sharp or build a hard-edged creature with `kiln sculpt -smooth 0`.
- Separate shells: put overlapping plates, scales, feathers and wing membranes in a group with `surface: separate` (and `shells: member` for one shell each), or they weld into one slab.
- Colour seams: a smooth union also blends colour and material over its `k`, which smears seams; set a small `colorBlend: 0.005` (or `colorBlend: 0` for a crisp edge) where materials meet, and once the mesh is decimated bake the colours with `kiln sculpt -color-texture 1024`, since vertex colours smear across large triangles.
- Surface detail: put `detail:` layers (`type: cracks`, `type: fbm`, `type: ridged`, `type: voronoi`, `type: stripes`) on large surfaces for stone cracks, scales, bark and fabric, with `layer: normal` to carry a layer in the baked normal map alone when the triangle budget is tight.
- Budget: run `kiln check -budget desktop <file>` (or `mobile`, `web`, `vr`, `nsgo`, `console`, `hero`) before export and fix whatever is over; `-fix -o <fixed.glb>` repairs what its game-readiness checks can.
