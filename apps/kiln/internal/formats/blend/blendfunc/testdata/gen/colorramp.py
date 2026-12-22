"""Golden values of the Color Ramp node: every interpolation, the HSV and HSL colour modes with every hue interpolation, and ramps of one to six stops added out of order."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from harness import N, Harness  # noqa: E402

h = Harness("colorramp")
RAMPS = [
    # (position, (r, g, b, a)) in insertion order; Blender keeps them sorted.
    [(0.7, (0.9, 0.2, 0.1, 1.0)), (0.15, (0.1, 0.3, 0.8, 0.4)), (0.45, (0.2, 0.9, 0.3, 0.7)), (0.9, (1.0, 1.0, 0.2, 0.0))],
    [(0.0, (0.0, 0.0, 0.0, 1.0)), (1.0, (1.0, 1.0, 1.0, 1.0)), (0.5, (0.95, 0.05, 0.6, 0.5)), (0.25, (0.05, 0.6, 0.95, 0.9)),
     (0.5, (0.3, 0.3, 0.0, 0.2)), (0.8, (0.0, 0.1, 0.05, 0.6))],
    [(0.35, (0.8, 0.5, 0.2, 0.6))],
    [(0.3, (0.2, 0.7, 0.9, 1.0)), (0.6, (0.9, 0.1, 0.4, 0.3))],
]
fac = h.uniform(-0.3, 1.3)
stops = sorted({p for ramp in RAMPS for p, _ in ramp})
for i, p in enumerate(stops):
    fac[i] = p
h.set_input("fac", "float", fac)


def make_setup(ramp, interp, mode, hue):
    def setup(node):
        cr = node.color_ramp
        cr.interpolation = interp
        cr.color_mode = mode
        cr.hue_interpolation = hue
        el = cr.elements
        el[0].position, el[0].color = ramp[0][0], ramp[0][1]
        el.remove(el[1])
        for p, c in ramp[1:]:
            e = el.new(p)
            e.color = c
    return setup


def run(suite, configs):
    for ri, ramp in enumerate(RAMPS):
        for interp, mode, hue in configs:
            if ri >= 2 and (mode != "RGB" or interp not in ("LINEAR", "B_SPLINE", "CONSTANT")):
                continue
            r = h.evaluate("ShaderNodeValToRGB", inputs={"Fac": "@fac"},
                           outputs={"Color": ("color", "color"), "Alpha": ("alpha", "float")},
                           setup=make_setup(ramp, interp, mode, hue))
            r["color"] = [r["color"][j] for j in range(len(r["color"])) if j % 4 != 3]
            h.case("ramp%d/%s/%s/%s" % (ri, interp.lower(), mode.lower(), hue.lower()),
                   {"ramp": [[p] + list(c) for p, c in ramp], "interp": interp, "mode": mode, "hue": hue}, r)


run("colorramp", [(i, "RGB", "NEAR") for i in ("LINEAR", "EASE", "B_SPLINE", "CARDINAL", "CONSTANT")])
h.suite = "colorramp"
h.write()
h.cases = []
h.suite = "colorramp_hsv"
run("colorramp_hsv", [("LINEAR", m, hue) for m in ("HSV", "HSL") for hue in ("NEAR", "FAR", "CW", "CCW")] + [("EASE", "HSV", "NEAR"), ("CONSTANT", "HSL", "FAR")])
h.write()
