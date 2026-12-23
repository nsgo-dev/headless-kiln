"""Golden values of the Vector Math node: every operation, both outputs."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from common_math import edge_floats  # noqa: E402
from harness import N, Harness  # noqa: E402

h = Harness("vectormath")
a1, b1, c1 = edge_floats(h)
a2, b2, c2 = edge_floats(h)
a3, b3, c3 = edge_floats(h)
# Interleave three independently edged sets so every axis sees the edge cases at different points.
va = [v for i in range(N) for v in (a1[i], a2[(i + 37) % N], a3[(i + 101) % N])]
vb = [v for i in range(N) for v in (b1[i], b2[(i + 37) % N], b3[(i + 101) % N])]
vc = [v for i in range(N) for v in (c1[i], c2[(i + 37) % N], c3[(i + 101) % N])]
for i in range(16):  # zero vectors for normalize, project and reflect
    vb[3 * (200 + i):3 * (200 + i) + 3] = [0.0, 0.0, 0.0]
    va[3 * (216 + i):3 * (216 + i) + 3] = [0.0, 0.0, 0.0]
h.set_input("va", "vec3", va)
h.set_input("vb", "vec3", vb)
h.set_input("vc", "vec3", vc)
s = h.uniform(-2, 2)
for i in range(0, N, 5):
    s[i] = h.rng.choice([0.0, 1.0, 1.45, 0.66])
h.set_input("s", "float", s)
ins = {"Vector": "@va", "Vector_001": "@vb", "Vector_002": "@vc", "Scale": "@s"}
for e in bpy.types.ShaderNodeVectorMath.bl_rna.properties["operation"].enum_items:
    value = e.identifier in ("DOT_PRODUCT", "DISTANCE", "LENGTH")
    outs = {"Value": ("out", "float")} if value else {"Vector": ("out", "vec3")}
    r = h.evaluate("ShaderNodeVectorMath", props={"operation": e.identifier}, inputs=ins, outputs=outs)
    h.case("vectormath/%s" % e.identifier.lower(), {"op": e.value, "value": value}, {"out": r["out"]})
h.write()
