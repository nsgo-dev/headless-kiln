# Builds testdata/particles_b52.blend, mesh objects emitting particles whose point caches are baked into the file, saved at frame 7, and particles_b52.json, each particle alive at every frame from 0 to 30 with its index, size and place, so kiln can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_particles.py -- <testdata dir>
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
FRAMES = range(31)

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 30


def emitter(name, loc, bake=True, **settings):
    bpy.ops.mesh.primitive_plane_add(location=loc)
    ob = bpy.context.object
    ob.name = name
    ob.rotation_euler = (0.3, 0, 0.4)
    ob.scale = (1, 1.5, 1)
    ob.modifiers.new(name, "PARTICLE_SYSTEM")
    ps = ob.particle_systems[0]
    ps.name = ps.settings.name = name
    st = ps.settings
    st.count, st.frame_start, st.frame_end, st.lifetime, st.particle_size = 20, 1, 10, 6, 0.07
    for k, v in settings.items():
        setattr(st, k, v)
    if bake:
        with bpy.context.temp_override(point_cache=ps.point_cache):
            bpy.ops.ptcache.bake(bake=True)
    return ob


emitter("Sparks", (0, 0, 3))
emitter("Late", (6, 0, 3), frame_start=4.5, frame_end=9.25, count=13, lifetime=3.5)
emitter("Ghosts", (12, 0, 3), show_unborn=True, use_dead=True)
emitter("Drift", (18, 0, 3), lifetime_random=0.5, size_random=0.5)
emitter("Rocks", (24, 0, 3), render_type="OBJECT")
emitter("Live", (30, 0, 3), bake=False)

rec = {}
for f in FRAMES:
    sc.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    for name in ("Sparks", "Late", "Ghosts"):
        eo = bpy.data.objects[name].evaluated_get(dg)
        rec.setdefault(name, {})[str(f)] = [[i, p.alive_state, round(p.size, 6)] + [round(x, 6) for x in p.location] for i, p in enumerate(eo.particle_systems[0].particles) if p.alive_state == "ALIVE"]
sc.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "particles_b52.blend"), compress=True)

with open(os.path.join(OUT, "particles_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))
