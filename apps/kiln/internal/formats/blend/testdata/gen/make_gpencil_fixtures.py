# Builds testdata/gpencil/gpencil_<suffix>.blend, a Grease Pencil object with two visible layers and a hidden one over three keyed frames, an animated layer opacity, line strokes with varying radius, opacity and vertex colour, a cyclic filled stroke with its own fill colour, a stroke material and a fill material, a layer transform and opacity, and gpencil_<suffix>.json, what Blender reports of every layer, frame, stroke and point, so the reader can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_gpencil_fixtures.py -- <testdata dir> <suffix>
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

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 9


def gp_material(name, stroke=None, fill=None):
    m = bpy.data.materials.new(name)
    bpy.data.materials.create_gpencil_data(m)
    g = m.grease_pencil
    g.show_stroke = stroke is not None
    if stroke is not None:
        g.color = stroke
    g.show_fill = fill is not None
    if fill is not None:
        g.fill_color = fill
    return m


ink = gp_material("Ink", stroke=(0.05, 0.1, 0.6, 1))
paper = gp_material("Paper", stroke=(0.2, 0.2, 0.2, 1), fill=(0.9, 0.6, 0.1, 0.8))

gp = bpy.data.grease_pencils.new("Drawing")
gp.materials.append(ink)
gp.materials.append(paper)


def stroke(drawing, points, material=0, cyclic=False, fill=None, radius=0.02, opacity=1.0, colors=None):
    drawing.add_strokes([len(points)])
    s = drawing.strokes[len(drawing.strokes) - 1]
    s.material_index = material
    s.cyclic = cyclic
    if fill is not None:
        s.fill_color = fill
        s.fill_opacity = fill[3]
    for i, p in enumerate(s.points):
        p.position = points[i]
        p.radius = radius(i) if callable(radius) else radius
        p.opacity = opacity(i) if callable(opacity) else opacity
        if colors:
            p.vertex_color = colors[i % len(colors)]
    return s


def wave(n, y=0.0, amp=0.2, phase=0.0, z=0.0):
    return [(-1 + 2 * i / (n - 1), y + amp * math.sin(3 * i / (n - 1) * math.pi + phase), z) for i in range(n)]


lines = gp.layers.new("Lines")
for k, fn in enumerate((1, 5, 9)):
    d = lines.frames.new(fn).drawing
    stroke(d, wave(8, y=0.5, phase=k), radius=lambda i: 0.01 + 0.004 * i, opacity=lambda i: 1 - 0.08 * i)
    stroke(d, wave(5, y=-0.3, amp=0.1, phase=-k, z=0.05 * k), colors=[(1, 0, 0, 0.5), (0, 1, 0, 1)])
    if k == 2:
        stroke(d, [(0, 0, 0), (0.2, 0.3, 0)], radius=0.05)
lines.opacity = 0.75
# An animated layer opacity, which the import reports.
gp.keyframe_insert(data_path='layers["Lines"].opacity', frame=1)
lines.opacity = 0.25
gp.keyframe_insert(data_path='layers["Lines"].opacity', frame=9)
lines.opacity = 0.75

shapes = gp.layers.new("Shapes")
shapes.translation = (0.5, 0, 0.25)
shapes.rotation = (0, 0, math.radians(30))
shapes.scale = (1, 1.5, 1)
for k, fn in enumerate((1, 9)):
    d = shapes.frames.new(fn).drawing
    sq = [(-0.4, -0.4, 0), (0.4, -0.4, 0), (0.4 + 0.1 * k, 0.4, 0), (-0.4, 0.4, 0)]
    stroke(d, sq, material=1, cyclic=True, fill=(0.1, 0.7, 0.3, 0.5) if k else None)

hidden = gp.layers.new("Hidden")
hidden.hide = True
stroke(hidden.frames.new(1).drawing, wave(3))

ob = bpy.data.objects.new("Drawing", gp)
ob.location = (0, 0, 1)
scene.collection.objects.link(ob)

golden = {"blender": bpy.app.version_string, "materials": {}, "layers": []}
for m in gp.materials:
    g = m.grease_pencil
    golden["materials"][m.name] = {"stroke": g.show_stroke, "fill": g.show_fill, "color": list(g.color), "fill_color": list(g.fill_color)}
for layer in gp.layers:
    L = {"name": layer.name, "hide": layer.hide, "opacity": layer.opacity, "translation": list(layer.translation), "rotation": list(layer.rotation), "scale": list(layer.scale), "frames": []}
    L["matrix"] = [list(row) for row in layer.matrix_local]
    # The key each scene frame shows, -1 for none: a key holds until the next.
    L["shown"] = [(layer.get_frame_at(t).frame_number if layer.get_frame_at(t) else -1) for t in range(0, 12)]
    for fr in layer.frames:
        F = {"frame": fr.frame_number, "strokes": []}
        for s in fr.drawing.strokes:
            F["strokes"].append({
                "cyclic": s.cyclic, "material": s.material_index, "fill_color": list(s.fill_color), "fill_opacity": s.fill_opacity,
                "points": [{"position": list(p.position), "radius": p.radius, "opacity": p.opacity, "color": list(p.vertex_color)} for p in s.points],
            })
        L["frames"].append(F)
    golden["layers"].append(L)

dst = os.path.join(OUT, "gpencil")
os.makedirs(dst, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(dst, f"gpencil_{SUFFIX}.blend"), compress=True)
with open(os.path.join(dst, f"gpencil_{SUFFIX}.json"), "w") as f:
    json.dump(golden, f, indent=1)
    f.write("\n")
