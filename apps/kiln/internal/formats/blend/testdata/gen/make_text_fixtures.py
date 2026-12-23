# Builds testdata/text_<suffix>.blend, text objects covering layout (size, spacing, alignment, boxes, wrapping, overflow, shear, offsets), character styles and materials, fills, extrusion and bevels, and text_<suffix>.json, the mesh Blender evaluates for each object, so blendtext's output can be held to Blender's. The fonts are the Go fonts (BSD licence), referred to by relative path and not saved in testdata: the tests read them from golang.org/x/image's embedded copies. Go Mono is packed into the file, to cover packed fonts.
#
#   timeout 120 Blender -b --factory-startup --python make_text_fixtures.py -- <testdata dir> <suffix> <directory of the Go .ttf files>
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
OUT, SUFFIX, FONTS = args[0], args[1], args[2]
FILES = ["Go-Regular.ttf", "Go-Bold.ttf", "Go-Italic.ttf", "Go-Bold-Italic.ttf", "Go-Mono.ttf"]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
blend = os.path.join(OUT, "text_%s.blend" % SUFFIX)
for f in FILES:
    shutil.copy(os.path.join(FONTS, f), os.path.join(OUT, f))
# Save once so // paths resolve beside the file.
bpy.ops.wm.save_as_mainfile(filepath=blend)
fonts = {f: bpy.data.fonts.load("//" + f) for f in FILES}
fonts["Go-Mono.ttf"].pack()
scene = bpy.context.scene
mats = []
for name, col in (("Red", (0.8, 0.1, 0.1, 1)), ("Blue", (0.1, 0.1, 0.8, 1))):
    m = bpy.data.materials.new(name)
    m.diffuse_color = col
    mats.append(m)
CASES = []


def text(name, body, loc=(0, 0, 0), font="Go-Regular.ttf", boxes=(), fmt=None, materials=(), record=True, **props):
    cu = bpy.data.curves.new(name, "FONT")
    if font:
        cu.font = fonts[font]
    cu.font_bold, cu.font_italic, cu.font_bold_italic = fonts["Go-Bold.ttf"], fonts["Go-Italic.ttf"], fonts["Go-Bold-Italic.ttf"]
    cu.body = body
    # Layout needs few points per glyph; the extruded and bevelled objects take 2.
    cu.resolution_u = 2 if props.get("extrude") or props.get("bevel_depth") else 1
    for m in materials:
        cu.materials.append(m)
    for k, v in props.items():
        setattr(cu, k, v)
    for i, b in enumerate(boxes):
        tb = cu.text_boxes[i]
        tb.x, tb.y, tb.width, tb.height = b
    for i, f in (fmt or {}).items():
        for k, v in f.items():
            setattr(cu.body_format[i], k, v)
    ob = bpy.data.objects.new(name, cu)
    ob.location = loc
    scene.collection.objects.link(ob)
    if record:
        CASES.append(ob)
    return ob


# Layout without a box: size, character, word and line spacing, a tab, shear and offsets, each horizontal and vertical alignment.
text("text_plain", "Kiln go")
text("text_spacing", "Wave\tto\n  me", (0, -2, 0), size=0.7, space_character=1.4, space_word=1.6, space_line=1.3, shear=0.3, offset_x=0.2, offset_y=-0.1)
text("text_tight", "Tight\nline", (0, -5, 0), space_character=0.8, align_x="CENTER", align_y="CENTER")
text("text_right", "Right\nabout", (4, -5, 0), align_x="RIGHT", align_y="BOTTOM")
text("text_top", "Top\nx", (8, -5, 0), align_y="TOP", size=1.2)
text("text_baseline", "Low\nx", (12, -5, 0), align_y="BOTTOM_BASELINE")
# A box: word wrap, justified and flush lines, each vertical alignment in a box with height, and truncation.
para = "Kilns fire clay\ninto pots."
text("box_left", para, (0, -9, 0), boxes=[(0.1, -0.2, 1.5, 0)], size=0.5)
text("box_center", para, (4, -9, 0), boxes=[(0, 0, 1.5, 0)], size=0.5, align_x="CENTER")
text("box_justify", para, (8, -9, 0), boxes=[(0, 0, 1.6, 0)], size=0.5, align_x="JUSTIFY")
text("box_flush", para, (12, -9, 0), boxes=[(0, 0, 1.5, 0)], size=0.5, align_x="FLUSH")
for i, ay in enumerate(("TOP", "CENTER", "BOTTOM", "BOTTOM_BASELINE", "TOP_BASELINE")):
    text("boxy_" + ay.lower(), "Box\nof text", (4 * i, -13, 0), boxes=[(0, 0.5, 2, 3)], size=0.6, space_line=1.2, align_y=ay)
text("box_truncate", "One\ntwo\nthree\nfour", (0, -18, 0), boxes=[(0, 0, 2, 2.2)], size=0.8, overflow="TRUNCATE")
# Styles: bold, italic and bold italic from their own fonts, underline, small caps, per-character kerning and materials.
styles = {0: {"use_bold": True, "material_index": 1}, 1: {"use_bold": True}, 3: {"use_italic": True}, 4: {"use_italic": True, "use_bold": True}, 6: {"use_underline": True}, 7: {"use_underline": True, "material_index": 1}, 8: {"use_underline": True}, 10: {"use_small_caps": True}, 11: {"use_small_caps": True, "kerning": 4}}
text("styles", "Bold it ul sc!", (0, -22, 0), fmt=styles, materials=mats, underline_position=-0.05, underline_height=0.04, small_caps_scale=0.7)
# Extrusion, bevel and offset, each fill mode, and a packed font.
text("extrude", "Go", (0, -26, 0), extrude=0.1, materials=mats, fmt={1: {"material_index": 1}})
text("bevel", "G", (3, -26, 0), extrude=0.05, bevel_depth=0.02, bevel_resolution=1)
text("bevel_front", "ob", (6, -26, 0), bevel_depth=0.02, bevel_resolution=0, fill_mode="FRONT")
text("bevel_none", "o", (9, -26, 0), extrude=0.05, fill_mode="NONE")
text("offset", "o", (12, -26, 0), offset=-0.01, extrude=0.05)
text("packed", "mo", (0, -30, 0), font="Go-Mono.ttf", extrude=0.03)
# Text following curves: an open 3D Bezier, centred with two lines off it, a closed one, right-aligned, and one shorter than the text, which squeezes it.
def path(name, pts, cyclic=False, loc=(0, 0, 0)):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    cu.resolution_u = 6
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(len(pts) - 1)
    for bp, p in zip(sp.bezier_points, pts):
        bp.co = p
        bp.handle_left_type = bp.handle_right_type = "AUTO"
    sp.use_cyclic_u = cyclic
    ob = bpy.data.objects.new(name, cu)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


wave = path("follow_wave", [(0, 0, 0), (1, 1, 0.5), (2, 0, 0), (3, 1, 0)], loc=(0, -34, 0))
ring = path("follow_ring", [(1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -1, 0)], cyclic=True, loc=(6, -34, 0))
short = path("follow_short", [(0, 0, 0), (0.6, 0.3, 0)], loc=(10, -34, 0))
text("on_wave", "Along it", (0, -34, 0), follow_curve=wave, size=0.4, extrude=0.02)
text("on_wave_center", "Mid\nway", (0, -36, 0), follow_curve=wave, size=0.4, align_x="CENTER", offset_y=0.1)
text("on_ring", "Round we go", (6, -34, 0), follow_curve=ring, size=0.4, align_x="RIGHT")
text("on_short", "Squeezed", (10, -34, 0), follow_curve=short, size=0.4)
# Blender's built-in font, which the reader replaces and reports; not recorded.
text("builtin", "Built in", (0, -40, 0), font=None, record=False)

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
out = {"blender": bpy.app.version_string, "objects": {}}
for ob in CASES:
    me = ob.evaluated_get(dg).to_mesh()
    rec = {
        "vertices": [[round(c, 5) for c in v.co] for v in me.vertices],
        "faces": [list(p.vertices) for p in me.polygons],
        "materialIndex": [p.material_index for p in me.polygons],
        "smooth": [p.use_smooth for p in me.polygons],
    }
    out["objects"][ob.name] = rec
    ob.evaluated_get(dg).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=True)
for f in FILES:
    os.remove(os.path.join(OUT, f))
with open(os.path.join(OUT, "text_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))
