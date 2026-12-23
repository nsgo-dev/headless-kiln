# Builds testdata/curve/text_b52.blend, objects whose Geometry Nodes modifiers lay text out with String to Curves in Go Regular, packed: each alignment, pivot point and spacing, a wrapping, justified, flushed, truncating and scaling-to-fit text box, with and without a height, the font from the Font input and no font, which is Blender's built-in one, with each instance's line, word and pivot point stored and the length of the text a truncating box leaves out; and text_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_text_curve_fixtures.py -- <testdata dir>/curve <directory of the Go .ttf files>
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

args = sys.argv[sys.argv.index("--") + 1 :]
OUT, FONTS = args[0], args[1]

from curvelib import node, obj, store  # noqa: E402

gnlib.reset()
FONT = bpy.data.fonts.load(os.path.join(FONTS, "Go-Regular.ttf"))
FONT.pack()


def text(body, font_input=False, font=True, **inputs):
    def build(t):
        s = t.node("GeometryNodeStringToCurves")
        s.inputs["String"].default_value = body
        if font_input:
            f = t.node("GeometryNodeInputFont")
            f.font = FONT
            t.link(f.outputs[0], s.inputs["Font"])
        elif font:
            s.inputs["Font"].default_value = FONT
        for k, v in inputs.items():
            s.inputs[k].default_value = v
        g = s.outputs["Curve Instances"]
        g = store(t, g, "line", s.outputs["Line"], "INT", "INSTANCE")
        g = store(t, g, "word", s.outputs["Word"], "INT", "INSTANCE")
        g = store(t, g, "pivot", s.outputs["Pivot Point"], "FLOAT_VECTOR", "INSTANCE")
        if inputs.get("Overflow") != "Truncate":
            # Blender 5.2 gives Remainder only to a truncating box, and evaluates nothing when it is linked otherwise.
            return g
        length = t.node("FunctionNodeStringLength")
        t.link(s.outputs["Remainder"], length.inputs[0])
        return store(t, g, "remainder", length.outputs[0], "INT", "INSTANCE")

    return build


BODY = "Ab c\nde fgh"
cases = {
    "base": text(BODY),
    "spacing": text(BODY, **{"Size": 2.0, "Character Spacing": 1.2, "Word Spacing": 1.5, "Line Spacing": 1.3}),
    "tight": text(BODY, **{"Character Spacing": 0.8, "Pivot Point": "Top Center"}),
    "center": text(BODY, **{"Align X": "Center", "Align Y": "Middle", "Pivot Point": "Top Left"}),
    "right": text(BODY, **{"Align X": "Right", "Align Y": "Bottom", "Pivot Point": "Bottom Right"}),
    "top": text(BODY, **{"Align Y": "Top", "Pivot Point": "Top Right"}),
    "baseline": text(BODY, **{"Align Y": "Bottom Baseline", "Pivot Point": "Bottom Left"}),
    "wrap": text("aa bb cc dd ee", **{"Text Box Width": 1.5, "Pivot Point": "Bottom Center"}),
    "justify": text("aa bb cc dd ee ff", **{"Text Box Width": 2.2, "Align X": "Justify"}),
    "flush": text("ab cd\nef", **{"Text Box Width": 2.0, "Align X": "Flush"}),
    "box_center": text("ab cd ef gh", **{"Text Box Width": 1.6, "Text Box Height": 3.0, "Align X": "Center", "Align Y": "Middle"}),
    "truncate": text(BODY + "\nij", **{"Text Box Width": 1.5, "Text Box Height": 1.2, "Overflow": "Truncate"}),
    "fit_width": text("abcdef", **{"Text Box Width": 1.0, "Overflow": "Scale To Fit", "Align Y": "Middle"}),
    "fit_lines": text("ab cd\nab cd ef", **{"Text Box Width": 1.0, "Overflow": "Scale To Fit", "Align X": "Right"}),
    "fit_wrap": text("ab cd ef gh", **{"Text Box Width": 1.5, "Text Box Height": 2.0, "Overflow": "Scale To Fit"}),
    "fit_line": text("ab cd ef gh", **{"Text Box Width": 1.5, "Text Box Height": 0.5, "Overflow": "Scale To Fit", "Align X": "Center"}),
    "fit_height": text("ab\ncd\nef", **{"Size": 2.0, "Line Spacing": 1.5, "Text Box Width": 10.0, "Text Box Height": 1.5, "Overflow": "Scale To Fit"}),
    "fit_room": text("ab cd", **{"Text Box Width": 5.0, "Text Box Height": 3.0, "Overflow": "Scale To Fit"}),
    "font_input": text("Kiln", font_input=True),
    "empty": text(""),
}
for name, build in cases.items():
    obj(name, build)
gnlib.record_geometry(os.path.join(OUT, "text_b52.json"))
# Without a font Blender uses its built-in one, which kiln replaces by Go Regular, so this object's glyphs are not recorded; the test holds its instances' lines and words, printed here.
obj("no_font", text("Kiln ab\ncd", font=False))
ev = bpy.data.objects["no_font"].evaluated_get(bpy.context.evaluated_depsgraph_get()).evaluated_geometry()
ins = ev.instances_pointcloud()
print("no_font", len(ins.points) if ins else 0, [a.value for a in ins.attributes["line"].data] if ins else None, [a.value for a in ins.attributes["word"].data] if ins else None)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "text_b52.blend"), compress=True)
