# Builds testdata/dynpaint_<suffix>.blend, canvases of the Dynamic Paint modifier's vertex surfaces of every type baked to disk caches in testdata/blendcache_dynpaint_<suffix>, an image sequence surface, an unbaked surface and the brushes that paint them, and dynpaint_<suffix>.json, each canvas as Blender evaluates it at the frames FRAMES lists: its vertices' positions, its colour attributes per element and its vertices' weights in the vertex group dp_weight, so blendsim can be held to Blender's. The file is saved on frame 7 and read again before it is evaluated.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_dynpaint.py -- <blendsim testdata dir> <suffix>
import bpy
import json
import os
import shutil
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]
NAME = "dynpaint_%s" % SUFFIX
FRAMES = [0, 4, 7, 12]
shutil.rmtree(os.path.join(OUT, "blendcache_" + NAME), ignore_errors=True)

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 8
# Disk caches need the file saved first; they go to blendcache_<name> beside it.
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, NAME + ".blend"), compress=True)


def canvas(name, x, kind, bumpy=False, fmt="VERTEX"):
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=7, y_subdivisions=7, size=2, location=(x, 0, 0))
    c = bpy.context.active_object
    c.name = c.data.name = name
    if bumpy:
        for v in c.data.vertices:
            v.co.z = 0.15 * ((v.index * 7) % 5 - 2) / 2
    md = c.modifiers.new("Dynamic Paint", "DYNAMIC_PAINT")
    md.ui_type = "CANVAS"
    bpy.ops.dpaint.type_toggle(type="CANVAS")
    s = md.canvas_settings.canvas_surfaces[0]
    s.surface_format = fmt
    s.surface_type = kind
    s.frame_start, s.frame_end = 1, 8
    return c, s


def brush(name, x, color, start, end, y=0.0):
    bpy.ops.mesh.primitive_ico_sphere_add(radius=0.45, location=(x - 1.2, y, 0))
    b = bpy.context.active_object
    b.name = name
    md = b.modifiers.new("Dynamic Paint", "DYNAMIC_PAINT")
    md.ui_type = "BRUSH"
    bpy.ops.dpaint.type_toggle(type="BRUSH")
    md.brush_settings.paint_color = color
    md.brush_settings.paint_alpha = 0.8
    b.keyframe_insert("location", frame=start)
    b.location = (x + 1.2, -y, 0)
    b.keyframe_insert("location", frame=end)
    return b


# Wet paint over dry: two brushes of different colours cross the canvas at different times, and the paint dries.
c, s = canvas("Paint", 0, "PAINT")
s.use_drying, s.dry_speed = True, 3
bpy.ops.dpaint.output_toggle(output="A")
bpy.ops.dpaint.output_toggle(output="B")
brush("BrushRed", 0, (1, 0.2, 0.1), 1, 6)
brush("BrushBlue", 0, (0.1, 0.3, 1), 4, 10, y=0.3)
# Paint into a float colour attribute per corner and leave one per point as it is.
c, s = canvas("PaintFloat", 5, "PAINT")
c.data.color_attributes.new("dp_paintmap", "FLOAT_COLOR", "CORNER")
c.data.color_attributes.new("dp_wetmap", "FLOAT_COLOR", "POINT")
s.use_output_b = True
s.use_output_a = True
brush("BrushFloat", 5, (0.2, 0.9, 0.4), 1, 8)
c, s = canvas("Weight", 10, "WEIGHT")
bpy.ops.dpaint.output_toggle(output="A")
brush("BrushWeight", 10, (1, 1, 1), 1, 8)
c, s = canvas("Displace", 15, "DISPLACE", bumpy=True)
s.displace_factor = -0.5
brush("BrushDisplace", 15, (1, 1, 1), 1, 8)
c, s = canvas("Wave", 20, "WAVE", bumpy=True)
s.displace_factor = 2
brush("BrushWave", 20, (1, 1, 1), 1, 5)
# An image sequence surface leaves the mesh as it is; an unbaked one has no cache to read.
canvas("Images", 25, "PAINT", fmt="IMAGE")
brush("BrushImages", 25, (1, 1, 1), 1, 8)
canvas("Unbaked", 30, "WEIGHT")
brush("BrushUnbaked", 30, (1, 1, 1), 1, 8)

for ob in bpy.data.objects:
    md = ob.modifiers.get("Dynamic Paint")
    if md and md.ui_type == "CANVAS" and ob.name not in ("Images", "Unbaked"):
        s = md.canvas_settings.canvas_surfaces[0]
        with bpy.context.temp_override(point_cache=s.point_cache):
            bpy.ops.ptcache.bake(bake=True)
        assert s.point_cache.is_baked, ob.name

# The baked file is read again before it is evaluated, as a fresh session reads it.
sc.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, NAME + ".blend"), compress=True)
bpy.ops.wm.open_mainfile(filepath=os.path.join(OUT, NAME + ".blend"), load_ui=False)
sc = bpy.context.scene
r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {"unsupported": ["Unbaked"], "unchanged": ["Images"] + [o.name for o in bpy.data.objects if o.name.startswith("Brush")]}
for f in FRAMES:
    sc.frame_set(f)
    deps = bpy.context.evaluated_depsgraph_get()
    frame = out.setdefault(str(f), {})
    for ob in bpy.data.objects:
        if ob.type != "MESH" or ob.name in out["unsupported"]:
            continue
        me = ob.evaluated_get(deps).to_mesh()
        rec = {"positions": [r(v.co) for v in me.vertices]}
        for a in me.color_attributes:
            rec["color." + a.name] = [r(d.color) for d in a.data]
        g = ob.vertex_groups.get("dp_weight")
        if g is not None:
            rec["weight"] = [round(next((x.weight for x in v.groups if x.group == g.index), 0), 5) for v in me.vertices]
        frame[ob.name] = rec
        ob.evaluated_get(deps).to_mesh_clear()
with open(os.path.join(OUT, NAME + ".json"), "w") as fh:
    json.dump(out, fh, separators=(",", ":"))
# Evaluating the image sequence and unbaked surfaces cached a few frames of their own, which no baked cache keeps; they are written out as the file is closed.
bpy.ops.wm.read_factory_settings(use_empty=True)
for name in out["unsupported"] + ["Images"]:
    for f in os.listdir(os.path.join(OUT, "blendcache_" + NAME)):
        if f.startswith(name.encode().hex().upper() + "_"):
            os.remove(os.path.join(OUT, "blendcache_" + NAME, f))
