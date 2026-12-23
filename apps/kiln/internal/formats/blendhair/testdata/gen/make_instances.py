# Builds testdata/instances_b52.blend, mesh objects emitting particles rendered as an object or a collection, with point caches baked into the file and saved at frame 7, and instances_b52.json, the world matrix (rows) of each copy Blender instances for each emitter at frames 0, 5, 7 and 12 with the object it copies and the particle it stands on, so kiln can be held to Blender's:
#
#   timeout 300 Blender -b --factory-startup --python make_instances.py -- <testdata dir>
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
FRAMES = (0, 5, 7, 12)

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 30

bpy.ops.mesh.primitive_cone_add(vertices=5)
cone = bpy.context.object
cone.name = "Cone"
cone.location, cone.rotation_euler, cone.scale = (0.4, 0.2, -0.3), (0.3, 0.5, 0.1), (1, 0.6, 1.4)
bpy.ops.mesh.primitive_cube_add()
box = bpy.context.object
box.name = "Box"
box.location, box.rotation_euler, box.scale = (2, 0, 0.5), (0, 0.2, 0.7), (0.3, 0.5, 0.2)
bpy.ops.mesh.primitive_uv_sphere_add(segments=6, ring_count=4)
ball = bpy.context.object
ball.name = "Ball"
ball.location, ball.scale = (-1, 1, 0), (0.5, 0.5, 0.5)
# An instance object whose parent turns and scales it, so its world transform is not its own.
bpy.ops.object.empty_add(location=(1, -1, 2), rotation=(0, 0, 0.6))
holder = bpy.context.object
holder.name = "Holder"
holder.scale = (2, 2, 2)
bpy.ops.mesh.primitive_cone_add(vertices=4)
kid = bpy.context.object
kid.name = "Kid"
kid.parent = holder
kid.location, kid.rotation_euler, kid.scale = (0.2, 0.1, 0), (0.4, 0, 0.2), (1, 0.5, 1)

# Rocks holds copies of the three, the ball through a child collection.
rocks = bpy.data.collections.new("Rocks")
sc.collection.children.link(rocks)
pebbles = bpy.data.collections.new("Pebbles")
rocks.children.link(pebbles)
for o, c in ((cone, rocks), (box, rocks), (ball, pebbles)):
    o2 = o.copy()
    o2.data = o.data
    o2.name = o.name + "C"
    c.objects.link(o2)
rocks.instance_offset = (0.1, -0.2, 0.3)


def emitter(name, loc, counts=None, show=True, **settings):
    bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, location=loc)
    ob = bpy.context.object
    ob.name = name
    ob.rotation_euler = (0.3, 0, 0.4)
    ob.scale = (1, 1.5, 1)
    ob.show_instancer_for_render = show
    ob.modifiers.new(name, "PARTICLE_SYSTEM")
    ps = ob.particle_systems[0]
    ps.name = ps.settings.name = name
    st = ps.settings
    st.count, st.frame_start, st.frame_end, st.lifetime, st.particle_size = 12, 1, 10, 20, 0.3
    st.render_type = "OBJECT"
    st.instance_object = cone
    for k, v in settings.items():
        setattr(st, k, v)
    for w in st.instance_weights if counts else ():
        w.count = counts[w.name.split(":")[0]]
    with bpy.context.temp_override(point_cache=ps.point_cache):
        bpy.ops.ptcache.bake(bake=True)


VEL = dict(use_rotations=True, rotation_mode="VEL", rotation_factor_random=0.3, phase_factor=0.2, phase_factor_random=0.1)
ROCKS = dict(render_type="COLLECTION", instance_collection=rocks)
emitter("Plain", (0, 0, 3))
emitter("Turned", (6, 0, 3), show=False, use_rotation_instance=True, **VEL)
emitter("Unscaled", (12, 0, 3), use_scale_instance=False, **VEL)
emitter("Global", (18, 0, 3), use_global_instance=True, **VEL)
emitter("GlobalTurned", (24, 0, 3), use_global_instance=True, use_rotation_instance=True, angular_velocity_mode="GLOBAL_Z", angular_velocity_factor=2.0, **VEL)
emitter("Parented", (30, 0, 3), instance_object=kid, use_global_instance=True, use_rotation_instance=True, **VEL)
emitter("Varied", (36, 0, 3), size_random=0.5, lifetime_random=0.4, **VEL)
emitter("Normals", (42, 0, 3), use_rotations=True, rotation_mode="NOR_TAN", **ROCKS)
emitter("RocksGlobal", (48, 0, 3), use_global_instance=True, use_rotation_instance=True, **ROCKS, **VEL)
emitter("Whole", (54, 0, 3), use_whole_collection=True, use_scale_instance=False, **ROCKS, **VEL)
emitter("WholeGlobal", (60, 0, 3), use_whole_collection=True, use_global_instance=True, use_rotation_instance=True, **ROCKS)
emitter("Counted", (66, 0, 3), counts={"ConeC": 2, "BoxC": 0, "BallC": 3}, use_collection_count=True, **ROCKS)
emitter("Uncounted", (72, 0, 3), counts={"ConeC": 0, "BoxC": 0, "BallC": 0}, use_collection_count=True, **ROCKS)
emitter("Picked", (78, 0, 3), use_collection_pick_random=True, **ROCKS)

rec = {}
for f in FRAMES:
    sc.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    for inst in dg.object_instances:
        if inst.is_instance and inst.parent and inst.parent.particle_systems:
            m = [round(x, 6) for row in inst.matrix_world for x in row]
            rec.setdefault(inst.parent.name, {}).setdefault(str(f), []).append([inst.instance_object.name, inst.persistent_id[0]] + m)
sc.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "instances_b52.blend"), compress=True)

with open(os.path.join(OUT, "instances_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))
