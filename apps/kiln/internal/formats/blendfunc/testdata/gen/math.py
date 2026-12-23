"""Golden values of the Math node (every operation, with and without clamping) and the Clamp node."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from common_math import edge_floats  # noqa: E402
from harness import Harness  # noqa: E402

h = Harness("math")
a, b, c = edge_floats(h)
h.set_input("a", "float", a)
h.set_input("b", "float", b)
h.set_input("c", "float", c)
ins = {"Value": "@a", "Value_001": "@b", "Value_002": "@c"}
for e in bpy.types.ShaderNodeMath.bl_rna.properties["operation"].enum_items:
    for clamp in ((False, True) if e.identifier in ("ADD", "MULTIPLY", "SUBTRACT", "POWER") else (False,)):
        r = h.evaluate("ShaderNodeMath", props={"operation": e.identifier, "use_clamp": clamp}, inputs=ins,
                       outputs={"Value": ("out", "float")})
        h.case("math/%s%s" % (e.identifier.lower(), "/clamp" if clamp else ""), {"op": e.value, "clamp": clamp}, {"out": r["out"]})
for t, v in (("MINMAX", 0), ("RANGE", 1)):
    r = h.evaluate("ShaderNodeClamp", props={"clamp_type": t}, inputs={"Value": "@a", "Min": "@b", "Max": "@c"},
                   outputs={"Result": ("out", "float")})
    h.case("clamp/%s" % t.lower(), {"type": v}, {"out": r["out"]})
h.write()
