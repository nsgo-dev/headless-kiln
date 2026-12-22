"""Golden values of the Blackbody node from 500 K to 15000 K, including each fitted range's boundaries."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import Harness  # noqa: E402

h = Harness("blackbody")
t = h.uniform(500, 15000)
edges = [800, 965, 1167, 1449, 1902, 3315, 6365, 12000]
for i, e in enumerate(edges):
    t[3 * i], t[3 * i + 1], t[3 * i + 2] = e - 0.5, e, e + 0.5
t[30], t[31], t[32] = 0.0, -100.0, 1e6
h.set_input("t", "float", t)
r = h.evaluate("ShaderNodeBlackbody", inputs={"Temperature": "@t"}, outputs={"Color": ("color", "color")})
r["color"] = [r["color"][j] for j in range(len(r["color"])) if j % 4 != 3]
h.case("blackbody", {}, r)
h.write()
