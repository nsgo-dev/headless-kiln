"""Records how Blender's cloth Pressure and Internal Springs change a ball, as goldens for TestClothSimPressureFollowsBlender.

The ball matches clitest1.WriteClothTestBallGLB: a UV sphere of radius 0.3 with 8 segments and 6 rings. Each run simulates it with soft cloth settings (stiffness 1, bending 0.05) and stores the rest and final enclosed volume and the final height. Blender's cloth solver is not kiln's position-based one, so the test compares only the direction of each effect between two runs, and that an effect Blender shows to be negligible stays small.

Run from apps/kiln/internal/cli/clitests3:

    timeout 600 /Applications/Blender.app/Contents/MacOS/Blender -b --factory-startup --python testdata/gen/cloth_pressure_blender.py
"""

import json
import os

import bmesh
import bpy

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "cloth_pressure_blender.json")
SOFT = dict(tension_stiffness=1, compression_stiffness=1, shear_stiffness=1, bending_stiffness=0.05)
FLOOR = -0.4


def metrics(ob):
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    m = ev.to_mesh()
    bm = bmesh.new()
    bm.from_mesh(m)
    bm.transform(ob.matrix_world)
    vol = bm.calc_volume(signed=True)
    zs = [v.co.z for v in bm.verts]
    bm.free()
    ev.to_mesh_clear()
    return vol, max(zs) - min(zs)


def run(frames, gravity, floor, target_ratio=0, **cloth):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = 1, frames + 1
    if floor:
        bpy.ops.mesh.primitive_plane_add(size=10, location=(0, 0, FLOOR))
        bpy.ops.object.modifier_add(type="COLLISION")
    bpy.ops.mesh.primitive_uv_sphere_add(segments=8, ring_count=6, radius=0.3)
    ob = bpy.context.active_object
    md = ob.modifiers.new("cloth", "CLOTH")
    s = md.settings
    if not gravity:
        s.effector_weights.gravity = 0
    for k, v in dict(SOFT, **cloth).items():
        setattr(s, k, v)
    md.point_cache.frame_end = frames + 1
    rest = metrics(ob)
    if target_ratio:
        s.use_pressure_volume = True
        s.target_volume = rest[0] * target_ratio
    for f in range(1, frames + 2):
        sc.frame_set(f)
    fin = metrics(ob)
    return {"cloth": cloth, "targetRatio": target_ratio, "frames": frames, "gravity": gravity, "floor": floor, "restVolume": rest[0], "finalVolume": fin[0], "finalHeight": fin[1]}


P = dict(use_pressure=True)
runs = {
    "float_plain": run(20, False, False),
    "float_uniform2": run(20, False, False, **P, uniform_pressure_force=2),
    "float_target_1.25": run(40, False, False, 1.25, **P, pressure_factor=5),
    "float_target_0.8": run(40, False, False, 0.8, **P, pressure_factor=5),
    "drop_plain": run(40, True, True),
    "drop_pressure": run(40, True, True, **P),
    "drop_scale0": run(40, True, True, **P, pressure_factor=0),
    "drop_uniform1_scale20": run(40, True, True, **P, uniform_pressure_force=1, pressure_factor=20),
    "drop_fluid_0.001": run(40, True, True, **P, fluid_density=0.001),
    "drop_fluid_1": run(40, True, True, **P, fluid_density=1, quality=20),
    "drop_pressure_q20": run(40, True, True, **P, quality=20),
    "drop_internal": run(40, True, True, use_internal_springs=True),
    "drop_internal_short": run(40, True, True, use_internal_springs=True, internal_spring_max_length=0.01),
}
with open(OUT, "w") as fh:
    json.dump({"blender": bpy.app.version_string, "runs": runs}, fh, indent=1, sort_keys=True)
    fh.write("\n")
