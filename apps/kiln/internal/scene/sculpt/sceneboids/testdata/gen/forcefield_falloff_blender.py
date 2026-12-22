"""Records Blender's force field falloff as goldens for TestForceFieldFalloffMatchesBlender.

Each probe point emits one Newtonian particle at frame 1 (no gravity, Euler integration) next to a Force field at the origin, with the field's axis along +Z; the falloff weight is the particle's speed at frame 2 divided by its speed under the same field with Power 0 and no distance limits. The strength is small enough that a particle barely moves within the frame. Each case stores the kiln ForceField settings it corresponds to: a sphere falloff on a point or plane shape maps directly, and kiln's tube, which measures across the axis, is Blender's tube with axial Power 0 and its Radial falloff, Min and Max settings.

Run from apps/kiln/internal/scene/sculpt/sceneboids:

    timeout 300 /Applications/Blender.app/Contents/MacOS/Blender -b --factory-startup --python testdata/gen/forcefield_falloff_blender.py
"""

import json
import os

import bpy
from mathutils import Vector

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "forcefield_falloff_blender.json")


def speeds(field, pts):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = 1, 10
    me = bpy.data.meshes.new("e")
    me.from_pydata(pts, [], [])
    me.update()
    ob = bpy.data.objects.new("e", me)
    sc.collection.objects.link(ob)
    ps = ob.modifiers.new("ps", "PARTICLE_SYSTEM").particle_system.settings
    ps.count = len(pts)
    ps.emit_from = "VERT"
    ps.use_emit_random = False
    ps.frame_start = ps.frame_end = 1
    ps.lifetime = 100
    ps.normal_factor = 0
    ps.physics_type = "NEWTON"
    ps.integrator = "EULER"
    ps.effector_weights.gravity = 0
    ps.mass = 1
    ps.particle_size = 0.001
    bpy.ops.object.effector_add(type="FORCE", location=(0, 0, 0))
    emp = bpy.context.active_object
    emp.field.strength = 1e-4
    for k, v in field.items():
        setattr(emp.field, k, v)
    for fr in (1, 2):
        sc.frame_set(fr)
    parts = list(ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).particle_systems[0].particles)
    out = []
    for p in pts:
        q = min(parts, key=lambda q: (Vector(q.location) - Vector(p)).length)
        out.append(Vector(q.velocity).length)
    return out


LIMITS = ("use_min_distance", "distance_min", "use_max_distance", "distance_max", "use_radial_min", "radial_min", "use_radial_max", "radial_max")


def case(name, kiln, blender, pts):
    off = {k: v for k, v in blender.items() if k not in LIMITS}
    off["falloff_power"] = 0
    off["radial_falloff"] = 0
    a, b = speeds(blender, pts), speeds(off, pts)
    return {"name": name, "kiln": kiln, "blender": blender, "points": [list(p) for p in pts], "weights": [round(x / y, 7) for x, y in zip(a, b)]}


cases = [
    case("sphere_pow2_min1_max5", {"shape": "point", "falloff": "sphere", "power": 2, "minDistance": 1, "maxDistance": 5},
         {"falloff_type": "SPHERE", "falloff_power": 2, "use_min_distance": True, "distance_min": 1, "use_max_distance": True, "distance_max": 5},
         [(0.5, 0, 0), (0, 2, 0), (0, 0, 4), (3, 4, 0), (-3, -4, 0), (0, 5.01, 0), (1.5, 1.5, 1.5)]),
    case("sphere_pow1", {"shape": "point", "falloff": "sphere", "power": 1},
         {"falloff_type": "SPHERE", "falloff_power": 1},
         [(0, 0.5, 0), (1, 0, 0), (0, 2, 0), (2, 2, 1)]),
    case("sphere_pow0p5_min0p5_max2", {"shape": "point", "falloff": "sphere", "power": 0.5, "minDistance": 0.5, "maxDistance": 2},
         {"falloff_type": "SPHERE", "falloff_power": 0.5, "use_min_distance": True, "distance_min": 0.5, "use_max_distance": True, "distance_max": 2},
         [(0.25, 0, 0), (0, 0.75, 0), (1, 1, 0), (0, 0, 1.99), (0, 0, 2.2)]),
    case("plane_sphere_pow1", {"shape": "plane", "falloff": "sphere", "power": 1},
         {"shape": "PLANE", "falloff_type": "SPHERE", "falloff_power": 1},
         [(50, -50, 1), (3, 2, 2), (1, 1, 0.5), (0, 0, -3)]),
    case("plane_sphere_pow2_min0p5_max4", {"shape": "plane", "falloff": "sphere", "power": 2, "minDistance": 0.5, "maxDistance": 4},
         {"shape": "PLANE", "falloff_type": "SPHERE", "falloff_power": 2, "use_min_distance": True, "distance_min": 0.5, "use_max_distance": True, "distance_max": 4},
         [(7, 1, 0.25), (2, 2, 1.5), (0, 0, -3), (0, 0, 4.5)]),
    case("tube_pow1_max3", {"shape": "point", "falloff": "tube", "power": 1, "maxDistance": 3},
         {"falloff_type": "TUBE", "falloff_power": 0, "radial_falloff": 1, "use_radial_max": True, "radial_max": 3},
         [(1, 0, 0.3), (1, 0, 5), (0, 2, -3), (0, 3.5, 0.2), (2.4, 1.8, 7)]),
    case("tube_pow2_min1_max4", {"shape": "point", "falloff": "tube", "power": 2, "minDistance": 1, "maxDistance": 4},
         {"falloff_type": "TUBE", "falloff_power": 0, "radial_falloff": 2, "use_radial_min": True, "radial_min": 1, "use_radial_max": True, "radial_max": 4},
         [(0.5, 0, 2), (2, 0, 0.5), (0, 3, 1), (1.2, 1.6, -4), (3, 3, 0)]),
]
with open(OUT, "w") as fh:
    json.dump({"blender": bpy.app.version_string, "cases": cases}, fh, indent=1)
    fh.write("\n")
