# Builds testdata/meta_<suffix>.blend, metaball objects covering every element type, rotation, stiffness, negative and hidden elements, threshold, resolution and a family of objects, and meta_<suffix>.json, the mesh Blender evaluates for each base object, so blendmeta's output can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_meta_fixtures.py -- <testdata dir> <suffix>
import bpy
import json
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
red = bpy.data.materials.new("Red")
RECORD = []


def meta(name, elems, res=0.4, thr=0.6, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), material=None, record=True):
    mb = bpy.data.metaballs.new(name)
    mb.resolution, mb.threshold = res, thr
    # The viewport resolution is what Blender evaluates outside a render; the render one must not be used.
    mb.render_resolution = res / 3
    for e in elems:
        el = mb.elements.new(type=e.get("type", "BALL"))
        el.co = e.get("co", (0, 0, 0))
        el.radius = e.get("r", 1)
        el.stiffness = e.get("s", 2)
        for k in ("size_x", "size_y", "size_z"):
            if k in e:
                setattr(el, k, e[k])
        if "rot" in e:
            el.rotation = e["rot"]
        el.use_negative = e.get("neg", False)
        el.hide = e.get("hide", False)
    if material:
        mb.materials.append(material)
    ob = bpy.data.objects.new(name, mb)
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    scene.collection.objects.link(ob)
    if record:
        RECORD.append(ob)
    return ob


Q = (0.9, 0.1, 0.2, 0.3)
meta("ball", [{"r": 2}], material=red)
meta("capsule", [{"type": "CAPSULE", "r": 1.2, "size_x": 0.8, "rot": Q}], res=0.25, loc=(6, 0, 0))
meta("plane", [{"type": "PLANE", "r": 1.2, "size_x": 0.8, "size_y": 0.5, "rot": Q}], res=0.25, loc=(12, 0, 0))
meta("ellipsoid", [{"type": "ELLIPSOID", "r": 1.5, "size_x": 1.2, "size_y": 0.7, "size_z": 0.5, "rot": Q}], res=0.2, loc=(18, 0, 0))
meta("cube", [{"type": "CUBE", "r": 1, "s": 3, "size_x": 0.8, "size_y": 0.5, "size_z": 0.3, "rot": Q}], res=0.25, loc=(24, 0, 0))
meta("negative", [{"r": 2}, {"r": 1, "s": 3, "co": (1.2, 0.3, 0.1), "neg": True}, {"type": "CAPSULE", "r": 0.6, "s": 4, "size_x": 2, "co": (0, 0, -1.2), "neg": True}], res=0.3, loc=(0, 6, 0))
meta("threshold", [{"r": 1.5, "s": 1.5, "co": (-0.6, 0, 0)}, {"r": 1.2, "s": 4, "co": (0.7, 0.2, 0)}], res=0.3, thr=1.2, loc=(6, 6, 0))
meta("resolution", [{"r": 1.6, "s": 2}], res=0.17, loc=(12, 6, 0))
# A negative slab cuts the ball in two, each half found though no element's centre is inside it.
meta("split", [{"r": 2}, {"type": "CUBE", "r": 0.5, "s": 10, "size_x": 3, "size_y": 3, "size_z": 0.2, "neg": True}], res=0.3, loc=(18, 6, 0))
# Small balls packed close give the cube configurations with ambiguous faces and seven-sided polygons.
random.seed(3)
cluster = [{"r": round(random.uniform(0.25, 0.5), 3), "co": tuple(round(random.uniform(-1, 1), 3) for _ in range(3)), "neg": random.random() < 0.3} for _ in range(60)]
meta("cluster", cluster, res=0.17, thr=0.5, loc=(24, 6, 0))
# A family: Fam is the base, polygonized in its own space at its own resolution and threshold, the members' elements brought into it.
meta("Fam", [{"r": 1.5}], res=0.25, thr=0.6, loc=(0.3, 12.2, 0.1), rot=(0.2, 0.3, 0.4), scale=(1.5, 1, 0.7))
meta("Fam.001", [{"type": "ELLIPSOID", "r": 1.2, "size_x": 0.7, "size_y": 0.4, "size_z": 0.5, "rot": Q}], res=0.1, thr=0.2, loc=(1.5, 12, 0), record=False)
meta("Fam.002", [{"type": "CAPSULE", "r": 1, "size_x": 0.5}, {"r": 0.8, "co": (0, 0, 1.5), "hide": True}], loc=(0, 13.5, 0), rot=(0, 0, 0.5), scale=(1, 1, 2), record=False)
# Fam.x is not in the family: its name does not end in a number.
meta("Fam.x", [{"r": 1}], loc=(6, 12, 0))

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
out = {"blender": bpy.app.version_string, "objects": {}}
for ob in RECORD:
    me = ob.evaluated_get(dg).to_mesh()
    out["objects"][ob.name] = {
        "vertices": [[round(c, 5) for c in v.co] for v in me.vertices],
        "faces": [list(p.vertices) for p in me.polygons],
    }
    ob.evaluated_get(dg).to_mesh_clear()
for name in ("Fam.001", "Fam.002"):
    assert len(bpy.data.objects[name].evaluated_get(dg).to_mesh().vertices) == 0
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "meta_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "meta_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))
