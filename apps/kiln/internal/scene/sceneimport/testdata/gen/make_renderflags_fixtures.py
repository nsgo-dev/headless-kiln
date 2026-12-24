# Builds testdata/renderflags_b52.blend, a scene whose objects Cycles shows otherwise than by default (holdouts, shadow catchers, objects hidden from some kinds of ray, a holdout and an Indirect Only collection, a light hidden from diffuse rays) and whose render settings turn on motion blur, Freestyle, the compositor and the video sequencer, with a second scene, Animated, whose holdout object plays an action; and renderflags_b52.json, the settings Blender's Python API gives for each object, collection and scene, so the staging can be held to them:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_renderflags_fixtures.py -- <testdata dir>
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.name = "Flags"
sc.render.engine = "CYCLES"

RAYS = ["visible_camera", "visible_diffuse", "visible_glossy", "visible_transmission", "visible_volume_scatter", "visible_shadow"]


def cube(name, loc, col, parent=None, **props):
    me = bpy.data.meshes.new(name)
    v = [(x * 0.4, y * 0.4, z * 0.4) for x in (-1, 1) for y in (-1, 1) for z in (-1, 1)]
    me.from_pydata(v, [], [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)])
    ob = bpy.data.objects.new(name, me)
    col.objects.link(ob)
    ob.location, ob.parent = loc, parent
    for k, val in props.items():
        setattr(ob, k, val)
    return ob


# ---- render settings ----
sc.render.use_motion_blur = True
sc.render.motion_blur_shutter = 0.7
sc.render.use_freestyle = True
comp = bpy.data.node_groups.new("Glow", "CompositorNodeTree")
comp.interface.new_socket("Image", in_out="OUTPUT", socket_type="NodeSocketColor")
rl = comp.nodes.new("CompositorNodeRLayers")
blur = comp.nodes.new("CompositorNodeBlur")
out = comp.nodes.new("NodeGroupOutput")
comp.links.new(rl.outputs["Image"], blur.inputs["Image"])
comp.links.new(blur.outputs["Image"], out.inputs[0])
sc.compositing_node_group = comp
ed = sc.sequence_editor_create()
ed.strips.new_effect("Title", "COLOR", 1, frame_start=1, length=20)
ed.strips.new_effect("Fade", "COLOR", 2, frame_start=10, length=20)

# ---- objects ----
root = sc.collection
cube("Plain", (0, 0, 0), root)
cube("Cutout", (1, 0, 0), root, is_holdout=True)
cube("Catcher", (2, 0, 0), root, is_shadow_catcher=True)
cube("Both", (3, 0, 0), root, is_holdout=True, is_shadow_catcher=True)
cube("Ghost", (4, 0, 0), root, visible_camera=False, visible_glossy=False, visible_shadow=False, visible_volume_scatter=False)
parent = cube("Parent", (5, 0, 0), root)
cube("Child", (0, 1, 0), root, parent=parent, is_holdout=True)

masked = bpy.data.collections.new("Masked")
root.children.link(masked)
cube("InMasked", (6, 0, 0), masked)
indirect = bpy.data.collections.new("Bounce")
root.children.link(indirect)
cube("Bounced", (7, 0, 0), indirect)
vl = sc.view_layers[0]
vl.layer_collection.children["Masked"].holdout = True
vl.layer_collection.children["Bounce"].indirect_only = True

lamp = bpy.data.objects.new("Lamp", bpy.data.lights.new("Lamp", "POINT"))
root.objects.link(lamp)
lamp.location = (0, 0, 4)
lamp.visible_diffuse = False

# ---- a second scene, whose holdout plays an action ----
anim = bpy.data.scenes.new("Animated")
anim.render.engine = "CYCLES"
mover = cube("Mover", (0, 0, 0), anim.collection, is_holdout=True)
mover.keyframe_insert("location", frame=1)
mover.location = (0, 0, 2)
mover.keyframe_insert("location", frame=10)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "renderflags_b52.blend"), compress=True)

rec = {"objects": {}, "collections": {}, "scenes": {}}
for s in bpy.data.scenes:
    r = s.render
    rec["scenes"][s.name] = {
        "use_motion_blur": r.use_motion_blur, "motion_blur_shutter": r.motion_blur_shutter, "use_freestyle": r.use_freestyle and any(v.use_freestyle for v in s.view_layers),
        "compositor": s.compositing_node_group.name if r.use_compositing and s.compositing_node_group else None,
        "strips": len(s.sequence_editor.strips) if r.use_sequencer and s.sequence_editor else 0,
    }
for ob in bpy.data.objects:
    o = {k: getattr(ob, k) for k in RAYS + ["is_holdout", "is_shadow_catcher"]}
    o["type"], o["parent"] = ob.type, ob.parent.name if ob.parent else None
    rec["objects"][ob.name] = o
for lc in vl.layer_collection.children:
    rec["collections"][lc.name] = {"holdout": lc.holdout, "indirect_only": lc.indirect_only, "objects": [o.name for o in lc.collection.objects]}
with open(os.path.join(OUT, "renderflags_b52.json"), "w") as f:
    json.dump(rec, f, indent=1, sort_keys=True)
