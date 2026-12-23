# Builds testdata/hairinstances_b52.blend, mesh objects with edited hair particle systems rendered as an object or a collection, their keys reshaped and some roots moved, and hairinstances_b52.json, the world matrix (rows) of each copy Blender instances for each emitter with the object it copies and the hair it stands on, so kiln can be held to Blender's:
#
#   timeout 300 Blender -b --factory-startup --python make_hair_instances.py -- <testdata dir>
import bpy
import json
import math
import os
import sys

sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()
OUT = sys.argv[sys.argv.index("--") + 1 :][0]
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from edited import mark_edited  # noqa: E402

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene

bpy.ops.mesh.primitive_cone_add(vertices=5)
cone = bpy.context.object
cone.name = "Cone"
cone.location, cone.rotation_euler, cone.scale = (0.4, 0.2, -0.3), (0.3, 0.5, 0.1), (1, 0.6, 1.4)
bpy.ops.mesh.primitive_cube_add()
box = bpy.context.object
box.name = "Box"
box.location, box.rotation_euler, box.scale = (2, 0, 0.5), (0, 0.2, 0.7), (0.3, 0.5, 0.2)
rocks = bpy.data.collections.new("Rocks")
sc.collection.children.link(rocks)
for o in (cone, box):
    o2 = o.copy()
    o2.data = o.data
    o2.name = o.name + "C"
    rocks.objects.link(o2)
rocks.instance_offset = (0.1, -0.2, 0.3)

NAMES = []


def emitter(name, loc, keys=6, smooth=False, quad=False, **settings):
    if quad:
        bpy.ops.mesh.primitive_plane_add(location=loc)
    else:
        bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, location=loc)
    ob = bpy.context.object
    ob.name = name
    ob.rotation_euler, ob.scale = (0.3, 0.2, 0.5), (1, 2, 1)
    if smooth:
        bpy.ops.object.shade_smooth()
    for o in sc.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    ob.modifiers.new(name, "PARTICLE_SYSTEM")
    ps = ob.particle_systems[0]
    ps.name = name
    st = ps.settings
    st.name = name
    st.type = "HAIR"
    st.count, st.hair_length, st.hair_step = 12, 1.5, keys - 1
    # Particle Edit mode stores the hair, which is then reshaped key by key, every third root moved along its face.
    bpy.ops.particle.particle_edit_toggle()
    bpy.ops.particle.particle_edit_toggle()
    for i, p in enumerate(ps.particles):
        r = tuple(p.hair_keys[0].co_local)
        for j, h in enumerate(p.hair_keys):
            dx = 0.02 * i if j == 0 and i % 3 == 1 else 0
            h.co_local = (r[0] + dx + 0.15 * math.sin(1.3 * i + j) * j, r[1] + 0.12 * math.cos(0.7 * i + 2 * j) * j, r[2] + (0.2 + 0.05 * i) * j)
    st.render_type, st.instance_object, st.particle_size = "OBJECT", cone, 0.3
    for k, v in settings.items():
        setattr(st, k, v)
    NAMES.append(name)


ROCKS = dict(render_type="COLLECTION", instance_collection=rocks)
emitter("Flat", (0, 0, 0))
emitter("Smooth", (5, 0, 0), smooth=True)
emitter("Plane", (10, 0, 0), quad=True, keys=3)
emitter("Turned", (15, 0, 0), use_rotation_instance=True, use_global_instance=True)
emitter("Unscaled", (20, 0, 0), use_scale_instance=False)
emitter("Rocks", (25, 0, 0), **ROCKS)
emitter("Whole", (30, 0, 0), use_whole_collection=True, **ROCKS)

blend = os.path.join(OUT, "hairinstances_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=False)
mark_edited(blend, set(NAMES))
bpy.ops.wm.open_mainfile(filepath=blend)

rec = {}
dg = bpy.context.evaluated_depsgraph_get()
for name in NAMES:
    ob = bpy.data.objects[name]
    assert ob.particle_systems[0].is_edited, name
    rec[name] = [[i.instance_object.name, i.persistent_id[0]] + [round(x, 6) for r in i.matrix_world for x in r] for i in dg.object_instances if i.is_instance and i.parent and i.parent.name == name]
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=True)

with open(os.path.join(OUT, "hairinstances_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))
