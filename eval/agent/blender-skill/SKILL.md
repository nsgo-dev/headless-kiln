---
name: blender
description: Make, check, review, rig, animate and export 3D models and scenes with headless Blender 5.x and Python (bpy). Use when a task asks for a 3D model, character, prop, hard-surface part, game asset, turntable, sprite sheet or glTF/.glb file, or when it gives concept art to model from.
---

# Headless Blender

You write a Python script, run it with `blender`, read its output and look at the PNG it rendered. `bk.py`, beside this file, holds tested helpers for the parts that cost the most time to get right in bpy; use it for the routine work and plain bpy, bmesh and numpy for everything else.

## Rules

- Run `blender -b --factory-startup --disable-autoexec --python-exit-code 1 -P build.py -- args`. Without `--python-exit-code 1`, given before `-P`, Blender exits 0 even when the script raised. Arguments after `--` are yours, in `sys.argv`. Blender's Python has numpy but no PIL or scipy, and does not put the script's folder on `sys.path`.
- One script builds the whole model from nothing, so a fix is an edit and a rerun. Starting Blender costs a few seconds: do build, check, preview and export in one run, not four. Put sizes and colours in constants at the top.
- Filter the noise when you read the output: `blender ... > log.txt 2>&1; grep -E "Error|Traceback|line |CHECK|problem|open" log.txt`.
- Model in metres, Z up, the front facing -Y, standing on z = 0, centred on the origin. The glTF exporter turns that into Y up, facing +Z.
- Look at every PNG you render, from every side, before you call a model done, and fix what you see. Name objects and materials after what they are.
- Deliver what was asked, at the exact path: export from the script, then load the file again and check it (see Export). Leave no preview lights, cameras or helper objects in a delivery.
- The Python reference is at https://docs.blender.org/api/current/. Look a name up instead of guessing: `print([p.identifier for p in bpy.ops.export_scene.gltf.get_rna_type().properties])`, `[i.name for i in node.inputs]`, `help(bmesh.ops.bevel)`. Do not open the files inside the Blender application.

## The shape of a script

```python
import os, sys
sys.path.insert(0, os.getcwd())
import bpy, bmesh, bk

bk.reset()
steel = bk.mat("brushed_steel", "#b8bcc2", metallic=1, roughness=0.35)
paint = bk.mat("red_paint", "#a3201c", roughness=0.4)
body = bk.box("body", (0.3, 0.2, 0.12), paint, loc=(0, 0, 0.06), bevel=0.008, segments=3)
knob = bk.lathe("knob", [(0, 0), (0.03, 0), (0.03, 0.02), (0.024, 0.026), (0, 0.026)], steel, loc=(0, 0, 0.12), bevel=0.001)
bk.check()
bk.preview("preview.png")
bk.export_glb("part.glb")
```

`grep -A1 '^def ' bk.py` lists every helper with its arguments and what it does; the ones you will use most:

- Shapes, each taking `material, loc, rot` (degrees), `bevel`, `segments`, `smooth` and returning an object with UVs: `box(name, size)`, `cyl(name, r, h, r2=)`, `ball(name, r, scale=)`, `lathe(name, [(r, z), ...])` for anything turned, `prism(name, outline, depth, holes=[(x, y, r)])` for plates, gears and brackets, `tube(name, points, r)` for pipes, limbs, horns and tails with a radius per point.
- Combining: `join(name, objs)`, `boolean(ob, cutters, "DIFFERENCE")`, `remesh(ob, voxel, tris=)` to fuse overlapping shells into one skin, `decimate(ob, tris)`, `repair(ob, weld=)`, `apply_all(ob)`.
- Surfaces: `mat(...)`, `image_mat(name, albedo, rough, normal)`, `unwrap(ob)`, `bake(ob, prefix, size)`, and the numpy textures `tile_noise`, `tile_cells`, `normal_map`, `save_image`, `pixels`.
- Looking and delivering: `check()`, `preview()`, `preview_clip()`, `turntable()`, `sheet()`, `camera()`, `export_glb()`, `export_step()`, `load(path)`.

When you need a shape twice, write a function that returns the object. For a freeform mesh build a bmesh and pass it to `bk.obj(name, bm, material)`:

```python
bm = bmesh.new()
grid = bmesh.ops.create_grid(bm, x_segments=60, y_segments=60, size=1)
for v in grid["verts"]:
    v.co.z = 0.2 * (v.co.x**2 - v.co.y**2)
saddle = bk.obj("saddle", bm, paint, loc=(1.5, 0, 0.3))
```

Modifiers do most of the work on anything smooth, symmetric or repeated; the helpers and `export_glb` apply them for you, `bk.apply_all(ob)` does it now. A fuselage from half a box, a chain and a tarpaulin:

```python
half = bk.box("fuselage", (0.5, 1, 0.4), paint, loc=(0.25, 0, 3), smooth=None)
bm = bmesh.new()
bm.from_mesh(half.data)
bmesh.ops.delete(bm, geom=[f for f in bm.faces if f.normal.x < -0.9], context="FACES")
crease = bm.edges.layers.float.new("crease_edge")
for e in bm.edges:
    if all(v.co.z < 2.9 for v in e.verts):
        e[crease] = 0.8
bm.to_mesh(half.data)
half.modifiers.new("mirror", "MIRROR").use_clip = True
sub = half.modifiers.new("sub", "SUBSURF")
sub.levels = sub.render_levels = 3
half.data.polygons.foreach_set("use_smooth", [True] * len(half.data.polygons))
links = bk.box("chain", (0.1, 0.04, 0.02), steel, loc=(2, 0, 0.5), bevel=0.004)
row = links.modifiers.new("array", "ARRAY")
row.count, row.relative_offset_displace = 8, (1.1, 0, 0)
saddle.modifiers.new("solidify", "SOLIDIFY").thickness = 0.02
```

## Modelling well

- Hard surface: build from bevelled parts. Every real edge has a radius: give boxes, prisms and lathes a `bevel` of 1 to 3 % of their size, since a razor-sharp edge catches no light and reads as a placeholder. Add what makes the object itself: panel lines and insets (`bmesh.ops.inset_region`), screws, handles, feet, seams, straps, a base. Three levels of detail, large form, parts, small fittings, make the difference between a stack of primitives and a prop.
- Curved bodies (vehicles, furniture, helmets, tools): a coarse cage of quads with a `SUBSURF` modifier of level 2 or 3, creased edges where the form breaks and a `MIRROR` for symmetry gives cleaner form than many scaled balls. `SOLIDIFY` gives a sheet its thickness, `SCREW`, `CURVE`, `SIMPLE_DEFORM` and `DISPLACE` do threads, bends, twists and rough ground.
- Exact dimensions: draw the outline from the numbers and use `prism` with `holes`, then read the size line of `check`. A boolean is for what an outline cannot say. Overlapping parts are fine in a prop but not in a part for printing or CAD: `boolean(a, b, "UNION")` them into one solid.
- Parts must touch or overlap by a few millimetres; nothing floats, and coplanar faces of two parts flicker, so offset one of them.
- Organic: block the body with `tube` limbs (radii per point) and scaled `ball`s that overlap well, `join`, then `remesh(ob, voxel=height/150, tris=...)`. Add eyes, teeth, horns, armour, hair cards and clothing as separate objects afterwards, so their edges and materials stay crisp. Displace with numpy or `bmesh` along the normals for muscles, folds and scales. Silhouette first: compare the front and side previews with the reference before any detail.
- Materials: at least one per kind of material, with a plausible roughness for each, metals `metallic=1`, everything else 0. Base colours of real things lie between sRGB 30 and 240. Glass is `transmission=1, roughness=0.05`, a light is `emission`.
- Colour and wear lift a model more than triangles: give a hero surface a texture (below) instead of a flat colour. Where a texture is too much, vertex colours do gradients, moss and dirt without UVs: `bk.vertex_colors(rock, lambda co, n: "#5c7a34" if n.z > 0.6 else "#77716a")` on an object made with `bk.vertex_mat("mossy_rock")`; it needs a mesh dense enough to hold the pattern.
- Free CC0 textures, HDRIs and models can be fetched: `https://api.polyhaven.com/assets?t=textures&c=wood` lists names, `https://api.polyhaven.com/files/<name>` the download links by map, size and format. Send a User-Agent.
- A scatter of rocks, planks or plates needs seeded variation in size, rotation and tint: `random.Random(7)`.

## Check

`bk.check()` prints per object its triangles, open and non-manifold edges, inconsistent normals, zero-area faces, missing materials, unapplied scale and bad weights, and for the scene the size on each axis and the lowest point. Fix everything it names, except open edges on something meant to be a sheet, such as a leaf, a flag or terrain. An `inside out` shell needs `bmesh.ops.recalc_face_normals` or `me.flip_normals()`. Hold a budget with `bk.decimate(ob, tris)`, or by lowering `seg` and `segments`, which keeps shapes cleaner. An engine draws each material of each object separately: `join` static parts to save draw calls.

## Preview

- `bk.preview("p.png", views=("front", "right", "back", "iso", "iso_back", "top"), size=(400, 400))` renders one sheet with EEVEE, tiles in the order given. The first render of a run compiles shaders, a few seconds; the rest take a fraction of a second. `engine="BLENDER_WORKBENCH"` is faster still and shows form only; `engine="CYCLES", samples=32` is for a final picture.
- Zoom in on details: `bk.preview("head.png", views=("front", "left"), objs=[head, eye], size=(700, 700))`. Views can be directions too: `(-0.3, -1, 0.2)`.
- The view transform is set to Standard, so colours look as an engine shows them; Blender's default, AgX, greys them out.
- Orbit GIF: `bk.turntable("spin.gif", frames=24, size=(256, 256))`. Any sheet of sprites, here 8 directions at an isometric angle on a transparent background:

```python
import math
bk.studio()
box = bk.bounds()
ways = [(math.sin(i * math.pi / 4), -math.cos(i * math.pi / 4), 0.6) for i in range(8)]
bk.sheet("sprites.png", [(lambda d=d: bk.camera(d, box=box, margin=1.3), "dir%d" % i) for i, d in enumerate(ways)], size=(128, 128), cols=8, transparent=True)
```

- A studio picture or a room: place your own `AREA` lights and a perspective camera with `bk.camera(direction, ortho=False)`, use Cycles with 64 samples, then remove both before exporting.

## Textures

glTF carries image textures and constant values only: noise, ramps, bump and mixes in a node tree vanish on export without a warning. Either make the maps with numpy and wire them with `image_mat`, or bake the nodes:

```python
import numpy as np
n = 1024
edge, cell = bk.tile_cells(n, 7, seed=3)
grain = bk.tile_noise(n, 8, 6, seed=1)
stone = np.clip(edge / 0.12, 0, 1) ** 0.5
height = stone * (0.8 + 0.2 * grain)
tone = np.random.default_rng(0).random(49)[cell]
albedo = np.stack([0.35 + 0.2 * tone, 0.34 + 0.2 * tone, 0.32 + 0.2 * tone], -1) * (0.6 + 0.6 * grain[..., None]) * (0.4 + 0.6 * stone[..., None])
bk.save_image("tex/albedo.png", albedo)
bk.save_image("tex/roughness.png", 0.7 + 0.2 * grain)
bk.save_image("tex/normal.png", bk.normal_map(height, 3))
bk.save_image("tex/ao.png", 0.4 + 0.6 * stone)
slab = bk.box("slab", (1, 1, 0.1), bk.image_mat("cobble", "tex/albedo.png", "tex/roughness.png", "tex/normal.png"), loc=(-1.5, 0, 0.05))

oak = bk.mat("oak", roughness=0.6)
nt, bsdf = oak.node_tree, oak.node_tree.nodes["Principled BSDF"]
noise, ramp = nt.nodes.new("ShaderNodeTexNoise"), nt.nodes.new("ShaderNodeValToRGB")
ramp.color_ramp.elements[0].color, ramp.color_ramp.elements[1].color = bk.rgb("#3a2212"), bk.rgb("#b98a55")
nt.links.new(noise.outputs[0], ramp.inputs[0])
nt.links.new(ramp.outputs[0], bsdf.inputs["Base Color"])
plank = bk.box("plank", (1, 0.2, 0.04), oak, loc=(0, 0.6, 0.02), bevel=0.004)
bk.unwrap(plank)
bk.bake(plank, "tex/plank", 1024)
```

Both noise helpers tile, and `normal_map` writes the OpenGL (+Y) kind that glTF wants. `save_image` stores values as they are, so pass colours in sRGB. Box-projected UVs repeat a texture every metre: `bk.box_uv(ob, metres=0.3)` changes that. `bake(low, "tex/low", 2048, source=high)` puts a dense model's detail onto a low-poly one. `bake` leaves metalness out, so keep metal parts as separate objects.

## Rig, skin, animate

```python
person = bk.join("person", [bk.tube("t", [(0, 0, 0.9), (0, 0, 1.4)], [0.14, 0.16], paint), bk.ball("h", 0.12, paint, loc=(0, 0, 1.6)), bk.tube("l", [(0.09, 0, 0.95), (0.1, 0, 0.5), (0.1, 0, 0.05)], [0.08, 0.06, 0.05], paint), bk.tube("r", [(-0.09, 0, 0.95), (-0.1, 0, 0.5), (-0.1, 0, 0.05)], [0.08, 0.06, 0.05], paint)])
bk.remesh(person, 0.012, tris=6000)
rig = bk.armature("rig", {
    "hips": ((0, 0, 0.95), (0, 0, 1.1), None),
    "spine": ((0, 0, 1.1), (0, 0, 1.45), "hips"),
    "head": ((0, 0, 1.45), (0, 0, 1.7), "spine"),
    "thigh.L": ((0.09, 0, 0.93), (0.1, -0.005, 0.5), "hips"),
    "shin.L": ((0.1, -0.005, 0.5), (0.1, 0, 0.06), "thigh.L"),
    "thigh.R": ((-0.09, 0, 0.93), (-0.1, -0.005, 0.5), "hips"),
    "shin.R": ((-0.1, -0.005, 0.5), (-0.1, 0, 0.06), "thigh.R"),
})
helmet = bk.ball("helmet", 0.135, steel, loc=(0, 0, 1.63))
bk.skin_auto(person, rig)
bk.skin_rigid(helmet, rig, "head")
walk, bob = {}, {}
for i in range(9):
    a = 2 * math.pi * i / 8
    walk[i / 8] = {}
    for side, s in (("L", 1), ("R", -1)):
        walk[i / 8]["thigh." + side] = (-28 * s * math.sin(a), 0, 0)
        walk[i / 8]["shin." + side] = (8 + 45 * max(0, s * math.cos(a)), 0, 0)
    bob[i / 8] = {"hips": (0, 0, -0.02 * abs(math.sin(a)))}
bk.clip(rig, "walk", walk, loc=bob)
bk.clip(rig, "idle", {0: {"spine": (0, 0, 0)}, 1: {"spine": (3, 0, 0)}, 2: {"spine": (0, 0, 0)}})
bk.check()
bk.preview_clip("walk.png", "walk", view="right")
```

- Shape keys carry faces, breathing and squash, and glTF exports them as morph targets. Add them after skinning, since applying a modifier drops them: `ob.shape_key_add(name="Basis")`, then `k = ob.shape_key_add(name="smile")` and move `k.data[i].co`. `bk.shape_clip(ob, "idle", {0: {"blink": 0}, 0.1: {"blink": 1}, 0.2: {"blink": 0}})` animates them, as part of the armature's clip of the same name.
- Rigify brings ready skeletons: `bpy.ops.preferences.addon_enable(module="rigify")`, then `bpy.ops.object.armature_human_metarig_add()` puts a 159-bone human of 1.98 m into the scene with face and fingers, which you scale and move onto the mesh and can bind to as it is; for a plain walk or a creature, `bk.armature` with 15 to 25 bones is less work.
- Place joints inside the mesh, at the real elbow, knee and hip, with a slight bend forward for knees and back for elbows. Put feet, hands, neck, tail and jaw on bones of their own when they should move. A quadruped is the same thing with four legs and a horizontal spine.
- `skin_auto` works where Blender's own automatic weights fail with "Bone heat weighting: failed", which is on nearly every mesh of overlapping parts. Whole hard parts (helmet, eyes, a sword in the hand bone) take `skin_rigid`. Every mesh must be bound, or it stays behind.
- `clip` angles turn about the armature's own axes, whatever the bone roll. For a model facing -Y: -X swings a hanging arm or thigh forward and bends an elbow, +X swings it back, bends a knee and leans the torso forward; Y tilts sideways, Z twists. A child adds to its parent.
- A loop repeats its first pose at the end. In a walk arms swing against legs, the knee bends while the leg comes forward, and the lower foot stays at floor height. Use 8 or more poses a cycle for a walk or run, wind-up, strike and recovery for an attack, and move the spine and head a little in everything, or the motion looks mechanical.
- Read the frames `preview_clip` renders from the side and from `iso`: look for knees bending the wrong way, tearing, feet through the floor and parts left behind.

## Import and convert

`bk.load(path)` reads .glb, .gltf, .obj, .stl, .ply, .fbx, .usda, .usdz and .blend. Print `[(o.name, o.type) for o in bpy.data.objects]`, `bk.check()` and `bpy.data.actions` before touching anything.

- Without `bk.load`, call `bpy.ops.import_scene.gltf(filepath=p, disable_bone_shape=True)`: by default the importer adds an `Icosphere` mesh as the bones' shape, which then ends up in counts, renders and exports. It also leaves an animated model posed by its clip, which changes its measured size; `bk.load` puts it back to rest. For an .fbx, `import_scene.fbx` keeps the metalness that `wm.fbx_import` loses when another program wrote the file.
- An .obj or .stl has no units and no up axis: read its size, then `bpy.ops.wm.obj_import(filepath=p, up_axis="Z", forward_axis="Y", global_scale=0.01)` for centimetres with Z up.
- An imported .glb is split along UV and normal seams, so topology checks and decimation must weld first; `bk.check`, `bk.repair` and `bk.decimate` do. Apply `decimate` to each mesh with its share of the budget: `target * bk.triangles(o) / total`.
- A broken scan: `bk.repair(ob, weld=...)` with about a third of an edge length; if edges are still open, `bk.remesh(ob, size / 150, tris=...)` rebuilds the surface.
- An artist's .blend: after `load`, `bk.freeze_scene()` turns modifiers, geometry nodes with instances, curves, text and constraints into plain meshes and prints what had no geometry. List modifiers, node groups, constraints, drivers and shape keys first if you must report what was lost. `.blend` scripts are off (`--disable-autoexec`), so scripted drivers do not run.

## Export

- `bk.export_glb("x.glb")` applies modifiers, writes each clip as a named animation and leaves lights and cameras out. Doing it by hand, set `export_apply=True`, `export_yup=True` and `export_animation_mode="NLA_TRACKS"`; stash each action in its own NLA track first, or only the active one is written.
- Then verify the file, not the scene, as the last lines of the script or in a second one:

```python
bk.export_glb("out.glb")
bk.reset()
bk.load("out.glb")
bk.check()
print("CHECK clips", [(a.name, tuple(a.frame_range)) for a in bpy.data.actions])
bk.preview("final.png")
```

- FBX for Unity or Unreal: `bpy.ops.export_scene.fbx(filepath=p, add_leaf_bones=False, bake_anim_use_nla_strips=False, bake_anim_use_all_actions=True, path_mode="COPY", embed_textures=True)`. It keeps only an image wired straight into the BSDF: a texture that a .glb multiplies by a colour is imported through a Mix node and is lost, so link the image to Base Color, or bake, first. STL in millimetres: `bpy.ops.wm.stl_export(filepath=p, global_scale=1000)`. OBJ: `bpy.ops.wm.obj_export(filepath=p)`. STEP: `bk.export_step(p, ob)` writes planar faces, since Blender has no STEP exporter.

## What changed in bpy 4 and 5

Most code from memory is for 2.8 to 3.6. These fail in 5.x:

- The engines are `BLENDER_EEVEE` (not `_NEXT`), `CYCLES` and `BLENDER_WORKBENCH`. `bpy.ops.render.opengl` does not work without a window.
- Principled inputs are `Emission Color`, `Transmission Weight`, `Subsurface Weight`, `Coat Weight`, `Specular IOR Level`; the old `Emission`, `Transmission`, `Clearcoat`, `Specular` raise KeyError. A Musgrave node no longer exists: use Noise.
- `mesh.use_auto_smooth` and `mesh.calc_normals()` are gone: `me.set_sharp_from_angle(angle=...)` on smooth faces.
- `action.fcurves` is gone: `anim_utils.action_get_channelbag_for_slot(action, action.slots[0]).fcurves`, from `bpy_extras`. After `ad.action = act` also set `ad.action_slot = act.slots[0]`, or nothing plays.
- The boolean solvers are `EXACT`, `MANIFOLD` and `FLOAT` (was `FAST`). `EXACT` is the safe one; both meshes must be closed.
- Importers and exporters moved to `bpy.ops.wm.obj_*`, `stl_*`, `ply_*`, `usd_*` and `fbx_import`; glTF and FBX export stay in `export_scene`. The glTF option `export_colors` is gone.
- Node group sockets are made with `group.interface.new_socket(...)`, bone layers are `armature.collections`, compositor nodes sit in `scene.compositing_node_group`, and `material.shadow_method` is gone.
- `matrix_world` and evaluated meshes are stale until `bpy.context.view_layer.update()`. An operator needs its objects active and selected: prefer data access and bmesh, or `with bpy.context.temp_override(...)`.
