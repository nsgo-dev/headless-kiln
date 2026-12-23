# Builds testdata/particleinstance_b52.blend, mesh objects whose Particle Instance modifiers copy them onto the particles of emitters whose point caches are baked into the file, saved at frame 7, and particleinstance_b52.json, the vertices (in the object's space) of each object's evaluated mesh at frames 0, 5, 7 and 12, so kiln can be held to Blender's:
#
#   timeout 300 Blender -b --factory-startup --python make_particle_instance.py -- <testdata dir>
import bpy
import json
import math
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


def system(ob, name, count, **settings):
    ob.modifiers.new(name, "PARTICLE_SYSTEM")
    ps = ob.particle_systems[-1]
    ps.name = ps.settings.name = name
    st = ps.settings
    st.count, st.frame_start, st.frame_end, st.lifetime, st.particle_size = count, 1, 10, 20, 0.3
    st.use_rotations, st.rotation_mode, st.rotation_factor_random, st.phase_factor = True, "VEL", 0.3, 0.2
    for k, v in settings.items():
        setattr(st, k, v)
    sc.frame_set(1)
    with bpy.context.temp_override(point_cache=ps.point_cache):
        bpy.ops.ptcache.bake(bake=True)


bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, location=(0, 0, 3))
src = bpy.context.object
src.name = "Src"
src.rotation_euler, src.scale = (0.3, 0, 0.4), (1, 1.5, 1)
system(src, "Src", 6)
# Pair emits from two systems; Second copies onto the second.
bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, location=(5, 0, 3))
pair = bpy.context.object
pair.name = "Pair"
system(pair, "First", 4)
system(pair, "Second", 5, normal_factor=2.0, use_rotations=False)


def copier(name, emitter=src, **settings):
    bpy.ops.mesh.primitive_cone_add(vertices=4, location=(1, 2, 0), rotation=(0.2, 0.1, 0.5))
    ob = bpy.context.object
    ob.name = name
    ob.scale = (0.5, 1, 0.7)
    md = ob.modifiers.new("Copies", "PARTICLE_INSTANCE")
    md.object = emitter
    for k, v in settings.items():
        setattr(md, k, v)


copier("Plain")
copier("Sized", use_size=True)
copier("Local", space="LOCAL", use_size=True)
copier("AxisX", axis="X")
copier("AxisY", axis="Y")
copier("Second", emitter=pair, particle_system_index=2)
copier("AliveOnly", show_unborn=False, show_dead=False)
copier("NoParents", use_normal=False)
copier("Amount", particle_amount=0.5)
copier("Path", use_path=True)
copier("Indexed", index_layer_name="pidx")

rec = {}
for f in FRAMES:
    sc.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    for ob in sc.objects:
        if ob.modifiers and ob.modifiers[0].type == "PARTICLE_INSTANCE":
            me = ob.evaluated_get(dg).to_mesh()
            pos = [round(x, 6) for v in me.vertices for x in v.co]
            # Copies along the paths of an emitter's particles come out as NaN, kept as null.
            rec.setdefault(ob.name, {})[str(f)] = None if any(math.isnan(x) for x in pos) else pos
            ob.evaluated_get(dg).to_mesh_clear()
sc.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "particleinstance_b52.blend"), compress=True)

with open(os.path.join(OUT, "particleinstance_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))
