"""Reference heights of Blender's Dynamic Paint waves surface on vertex grid canvases, one brush impulse per case.

Each case paints a grid canvas with a small cube brush on frame 1 only and records, for every frame, the heights along the centre row (centre to +x edge) and centre column (centre to +y edge). The brush's intersection depth is read from a second run with the Obstacle wave type, which holds the touched vertex at minus that depth.

Run from this directory: blender --background --factory-startup --python waves.py -- ../waves_blender.json
"""

import json
import sys

import bpy

OFF = {"wave_spring": 0.0, "wave_damping": 0.0, "wave_smoothness": 0.0}
CASES = [
    ("plain", dict(OFF)),
    ("speed-2", dict(OFF, wave_speed=2.0)),
    ("speed-1.5", dict(OFF, wave_speed=1.5)),
    ("speed-3", dict(OFF, wave_speed=3.0)),
    ("coarse", dict(OFF, n=16)),
    ("large-canvas", dict(OFF, size=4.0)),
    ("timescale-0.5", dict(OFF, wave_timescale=0.5)),
    ("damping-0.3", dict(OFF, wave_damping=0.3)),
    ("damping-0.3-speed-2", dict(OFF, wave_damping=0.3, wave_speed=2.0)),
    ("spring-0.2", dict(OFF, wave_spring=0.2)),
    ("spring-0.5", dict(OFF, wave_spring=0.5)),
    ("spring-0.2-speed-2", dict(OFF, wave_spring=0.2, wave_speed=2.0)),
    ("stretched", dict(OFF, sy=0.5)),
    ("smoothness-0.5", dict(OFF, wave_smoothness=0.5, bscale=20.0)),
    ("smoothness-1", dict(OFF, wave_smoothness=1.0, bscale=20.0)),
    ("smoothness-2", dict(OFF, wave_smoothness=2.0, bscale=20.0)),
    ("smoothness-5", dict(OFF, wave_smoothness=5.0, bscale=20.0)),
    ("factor-0.5", dict(OFF, factor=0.5)),
    ("clamp-0.01", dict(OFF, clamp=0.01)),
    ("force", dict(OFF, wave_type="FORCE")),
    ("defaults", {}),
]


def simulate(a, wave_type, frames):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = 1, frames
    n = a.get("n", 32)
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=n, y_subdivisions=n, size=a.get("size", 2.0))
    canvas = bpy.context.object
    for v in canvas.data.vertices:
        v.co.y *= a.get("sy", 1.0)
    mod = canvas.modifiers.new("dp", 'DYNAMIC_PAINT')
    mod.ui_type = 'CANVAS'
    with bpy.context.temp_override(object=canvas, active_object=canvas):
        bpy.ops.dpaint.type_toggle(type='CANVAS')
    surf = mod.canvas_settings.canvas_surfaces[0]
    surf.surface_format = 'VERTEX'
    surf.surface_type = 'WAVE'
    surf.frame_start, surf.frame_end = 1, frames
    for k in ("wave_speed", "wave_damping", "wave_spring", "wave_smoothness", "wave_timescale"):
        if k in a:
            setattr(surf, k, a[k])
    bpy.ops.mesh.primitive_cube_add(size=0.04, location=(0, 0, 0))
    brush = bpy.context.object
    brush.scale.z = a.get("bscale", 1.0)
    bm = brush.modifiers.new("dp", 'DYNAMIC_PAINT')
    bm.ui_type = 'BRUSH'
    with bpy.context.temp_override(object=brush, active_object=brush):
        bpy.ops.dpaint.type_toggle(type='BRUSH')
    bs = bm.brush_settings
    bs.paint_source = 'VOLUME'
    bs.wave_type = wave_type
    bs.wave_factor = a.get("factor", 1.0)
    bs.wave_clamp = a.get("clamp", 0.0)
    # The brush touches the canvas on frame 1 only.
    brush.keyframe_insert("location", frame=1)
    brush.location.z = 10
    brush.keyframe_insert("location", frame=2)
    for layer in brush.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = 'CONSTANT'
    side = n + 1
    c = n // 2
    rows = []
    for f in range(1, frames + 1):
        sc.frame_set(f)
        ev = canvas.evaluated_get(bpy.context.evaluated_depsgraph_get())
        me = ev.to_mesh()
        z = [v.co.z for v in me.vertices]
        rows.append({
            "row": [round(z[c * side + i], 8) for i in range(c, side)],
            "col": [round(z[j * side + c], 8) for j in range(c, side)],
        })
        ev.to_mesh_clear()
    return rows


FRAMES = 16
out = {"blender": bpy.app.version_string, "frames": FRAMES, "cases": []}
for name, a in CASES:
    probe = dict(a, factor=1.0, clamp=0.0)
    depth = -simulate(probe, 'DEPTH', 1)[0]["row"][0]
    rec = {"name": name, "settings": a, "depth": round(depth, 8)}
    rec["frames"] = simulate(a, a.get("wave_type", 'CHANGE'), FRAMES)
    out["cases"].append(rec)
path = sys.argv[sys.argv.index("--") + 1]
with open(path, "w") as f:
    json.dump(out, f, separators=(",", ":"))
