# Builds testdata/hair_b52.blend, mesh objects with hair particle systems whose hair keys are set and marked edited, as combing them in Particle Edit mode leaves them, beside the systems kiln does not draw, and hair_b52.json, the hair paths Blender draws for the edited systems in each object's space, so kiln can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_hair.py -- <testdata dir>
import bpy
import json
import math
import os
import sys

sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]
sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from edited import mark_edited  # noqa: E402

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene

# A scalp of quads, triangles and an n-gon, with vertex 0 at every corner of a quad and a triangle, since Blender reorders such quads.
V = [(0, 0, 0)] + [(math.cos(a * 0.5) * (2 + 0.3 * (a % 3)), math.sin(a * 0.5) * (2 + 0.2 * (a % 2)), 0.1 * (a % 4)) for a in range(12)]
F = [(0, 1, 2, 3), (4, 0, 3, 5), (6, 7, 0, 5), (7, 8, 9, 0), (0, 9, 10), (10, 0, 11), (11, 12, 0), (1, 12, 11, 10, 9, 8)]


def emitter(name, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    me = bpy.data.meshes.new(name)
    me.from_pydata(V, [], F)
    ob = bpy.data.objects.new(name, me)
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    sc.collection.objects.link(ob)
    return ob


def system(ob, name, count, keys, steps, **settings):
    for o in sc.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    md = ob.modifiers.new(name, "PARTICLE_SYSTEM")
    ps = ob.particle_systems[-1]
    ps.name = name
    st = ps.settings
    st.name = name
    st.type = "HAIR"
    st.count = count
    st.hair_step = max(keys - 1, 2)
    st.display_step = st.render_step = steps
    if keys:
        # Particle Edit mode stores the hair, which is then reshaped key by key.
        bpy.ops.particle.particle_edit_toggle()
        bpy.ops.particle.particle_edit_toggle()
        for i, p in enumerate(ps.particles):
            for j, h in enumerate(p.hair_keys):
                root = (0.01 * (i % 3), -0.02 * (i % 2), 0.005 * i) if j == 0 and i % 4 == 1 else (0, 0, 0)
                h.co_local = (root[0] + 0.15 * math.sin(1.3 * i + j) * j, root[1] + 0.12 * math.cos(0.7 * i + 2 * j) * j, root[2] + 0.2 * j + 0.03 * (i % 5))
    for k, v in settings.items():
        setattr(st, k, v)
    return md


scalp = emitter("Scalp", loc=(1, 2, 0.5), rot=(0.3, 0.2, 0.5), scale=(1, 2, 1))
mat = bpy.data.materials.new("HairMat")
scalp.data.materials.append(mat)
system(scalp, "Groom", 60, 5, 3)
system(scalp, "Fuzz", 30, 3, 2, use_hair_bspline=True)
system(scalp, "Wild", 10, 0, 2)
system(scalp, "Sparks", 10, 0, 2, type="EMITTER")

kids = emitter("Kids", loc=(8, 0, 0))
system(kids, "Kids", 12, 4, 2, child_type="SIMPLE")
dyn = emitter("Dyn", loc=(16, 0, 0))
system(dyn, "Dyn", 12, 4, 2)
dyn.particle_systems[0].use_hair_dynamics = True
tufts = emitter("Tufts", loc=(24, 0, 0))
system(tufts, "Tufts", 12, 4, 2, render_type="OBJECT")
bent = emitter("Bent", loc=(32, 0, 0))
bent.modifiers.new("Wave", "DISPLACE")
system(bent, "Bent", 12, 4, 2)

blend = os.path.join(OUT, "hair_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=False)
mark_edited(blend, {"Groom", "Fuzz", "Kids", "Dyn", "Tufts", "Bent"})
bpy.ops.wm.open_mainfile(filepath=blend)

rec = {}
dg = bpy.context.evaluated_depsgraph_get()
for name in ("Groom", "Fuzz"):
    ob = bpy.data.objects["Scalp"]
    ps = ob.particle_systems[name]
    assert ps.is_edited, name
    eo = ob.evaluated_get(dg)
    eps = eo.particle_systems[name]
    inv = ob.matrix_world.inverted()
    n = 2 ** ps.settings.render_step
    rec[name] = [[round(x, 6) for s in range(n + 1) for x in inv @ eps.co_hair(eo, particle_no=i, step=s)] for i in range(len(ps.particles))]
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=True)

with open(os.path.join(OUT, "hair_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))
