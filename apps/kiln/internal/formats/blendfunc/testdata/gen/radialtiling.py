"""Golden values of the Radial Tiling node: integer and fractional side counts, roundness 0, 1 and in between, normalized or not."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import N, Harness  # noqa: E402

h = Harness("radialtiling")
pos = h.uniform(-2, 2, N * 3)
# Points on the axes and the origin. The negative x axis is nudged off it: with two sides it is a segment border, where Blender's geometry nodes and this port round the angle pi to different segments.
for i in range(0, 12):
    pos[3 * i], pos[3 * i + 1] = [(0, 0), (1, 0), (0, 1), (-1, 0.001), (0, -1), (0.5, 0), (-0.5, -0.5), (0, 0.25), (1.5, -1.5), (-2, -0.001), (0, -2), (0.3, 0)][i]
h.set_input("position", "vec3", pos)
for si, sides in enumerate((2.0, 3.0, 5.0, 2.6, 4.3, 7.75)):
    for ri, roundness in enumerate((0.0, 0.35, 1.0)):
        for normalize in ((si + ri) % 2 == 0,):
            r = h.evaluate(
                "ShaderNodeRadialTiling",
                props={"normalize": normalize},
                inputs={"Vector": "@position", "Sides": sides, "Roundness": roundness},
                outputs={"Segment Coordinates": ("coords", "vec3"), "Segment ID": ("id", "float"),
                         "Segment Width": ("width", "float"), "Segment Rotation": ("rotation", "float")})
            r["coords"] = [r["coords"][j] for j in range(len(r["coords"])) if j % 3 != 2]
            h.case("sides%g/round%g/%s" % (sides, roundness, "norm" if normalize else "raw"),
                   dict(sides=sides, roundness=roundness, normalize=normalize), r)
h.write()
