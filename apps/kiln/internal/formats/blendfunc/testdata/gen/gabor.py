"""Golden values of the Gabor Texture node: 2D and 3D, isotropic, anisotropic and in between."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import N, Harness  # noqa: E402

h = Harness("gabor")
h.set_input("position", "vec3", h.uniform(-3, 3, N * 3))
ORIENT3 = [(0.3, -0.5, 0.8), (-0.6, 0.2, -0.4)]
for t in ("2D", "3D"):
    for i, anisotropy in enumerate((0.0, 0.6, 1.0)):
        o3 = ORIENT3[i % 2]
        v = dict(type=["2D", "3D"].index(t), scale=1.7, frequency=2.3, anisotropy=anisotropy, orientation2d=0.7 + i, orientation3d=list(o3))
        r = h.evaluate(
            "ShaderNodeTexGabor",
            props={"gabor_type": t},
            inputs={"Vector": "@position", "Scale": v["scale"], "Frequency": v["frequency"], "Anisotropy": anisotropy,
                    "Orientation 2D": v["orientation2d"], "Orientation 3D": o3},
            outputs={"Value": ("value", "float"), "Phase": ("phase", "float"), "Intensity": ("intensity", "float")})
        h.case("%s/anisotropy%g" % (t, anisotropy), v, r)
h.write()
