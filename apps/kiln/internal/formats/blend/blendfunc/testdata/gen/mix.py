"""Golden values of the Mix node: Float, Vector (uniform and non-uniform) and Color with every blend mode."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from common_math import colors  # noqa: E402
from harness import N, Harness  # noqa: E402

h = Harness("mix")
fac = h.uniform(-0.5, 1.5)
for i in range(0, N, 8):
    fac[i] = h.rng.choice([0.0, 1.0, 0.5])
h.set_input("fac", "float", fac)
h.set_input("vfac", "vec3", h.uniform(-0.5, 1.5, 3 * N))
h.set_input("a", "float", h.uniform(-10, 10))
h.set_input("b", "float", h.uniform(-10, 10))
h.set_input("va", "vec3", h.uniform(-10, 10, 3 * N))
h.set_input("vb", "vec3", h.uniform(-10, 10, 3 * N))
for clamp in (False, True):
    r = h.evaluate("ShaderNodeMix", props={"data_type": "FLOAT", "clamp_factor": clamp},
                   inputs={"Factor_Float": "@fac", "A_Float": "@a", "B_Float": "@b"}, outputs={"Result_Float": ("out", "float")})
    h.case("float/clamp=%s" % clamp, {"kind": "float", "clamp": clamp}, r)
    r = h.evaluate("ShaderNodeMix", props={"data_type": "VECTOR", "clamp_factor": clamp},
                   inputs={"Factor_Float": "@fac", "A_Vector": "@va", "B_Vector": "@vb"}, outputs={"Result_Vector": ("out", "vec3")})
    h.case("vector/clamp=%s" % clamp, {"kind": "vector", "clamp": clamp}, r)
    r = h.evaluate("ShaderNodeMix", props={"data_type": "VECTOR", "factor_mode": "NON_UNIFORM", "clamp_factor": clamp},
                   inputs={"Factor_Vector": "@vfac", "A_Vector": "@va", "B_Vector": "@vb"}, outputs={"Result_Vector": ("out", "vec3")})
    h.case("vector_nonuniform/clamp=%s" % clamp, {"kind": "vector_nonuniform", "clamp": clamp}, r)
h.write()

h = Harness("mixcolor", seed=2)
fac = h.uniform(-0.25, 1.25)
for i in range(0, N, 8):
    fac[i] = h.rng.choice([0.0, 1.0, 0.5])
h.set_input("fac", "float", fac)
ca, cb = colors(h), colors(h)
cb[4 * 40:4 * 56] = ca[4 * 40:4 * 56]  # equal colours
h.set_input("ca", "color", ca)
h.set_input("cb", "color", cb)
for e in bpy.types.ShaderNodeMix.bl_rna.properties["blend_type"].enum_items:
    variants = [(True, False)]
    if e.identifier in ("MIX", "ADD", "DODGE", "BURN", "LINEAR_LIGHT", "SATURATION"):
        variants.append((False, True))  # an unclamped factor past [0, 1] with a clamped result
    for cf, cr in variants:
        r = h.evaluate("ShaderNodeMix", props={"data_type": "RGBA", "blend_type": e.identifier, "clamp_factor": cf, "clamp_result": cr},
                       inputs={"Factor_Float": "@fac", "A_Color": "@ca", "B_Color": "@cb"}, outputs={"Result_Color": ("out", "color")})
        h.case("%s/cf=%s/cr=%s" % (e.identifier.lower(), cf, cr), {"mode": e.value, "clamp_factor": cf, "clamp_result": cr}, r)
h.write()
