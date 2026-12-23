"""Golden values of the Noise Texture node: every dimension and fractal type, with and without distortion."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import N, Harness  # noqa: E402

h = Harness("noise")
pos = h.uniform(-8, 8, (N - 16) * 3) + [v * s for v in h.uniform(1e5, 2.5e6, 48) for s in (1 if h.rng.random() < 0.5 else -1,)]
h.set_input("position", "vec3", pos)
h.set_input("w", "float", h.uniform(-8, 8, N - 16) + h.uniform(-2.5e6, 2.5e6, 16))

TYPES = ["MULTIFRACTAL", "FBM", "HYBRID_MULTIFRACTAL", "RIDGED_MULTIFRACTAL", "HETERO_TERRAIN"]
VARIANTS = [
    dict(scale=1.7, detail=2.5, roughness=0.6, lacunarity=2.1, offset=0.4, gain=1.3, distortion=0.0, normalize=True, color=False),
    dict(scale=0.9, detail=4.0, roughness=0.45, lacunarity=1.8, offset=1.1, gain=2.2, distortion=0.7, normalize=False, color=True),
]
for dims in ("1D", "2D", "3D", "4D"):
    for t in TYPES:
        for i, v in enumerate(VARIANTS):
            outs = {"Fac": ("fac", "float")}
            if v["color"]:
                outs["Color"] = ("color", "color")
            r = h.evaluate(
                "ShaderNodeTexNoise",
                props={"noise_dimensions": dims, "noise_type": t, "normalize": v["normalize"]},
                inputs={"Vector": "@position", "W": "@w", "Scale": v["scale"], "Detail": v["detail"],
                        "Roughness": v["roughness"], "Lacunarity": v["lacunarity"], "Offset": v["offset"],
                        "Gain": v["gain"], "Distortion": v["distortion"]},
                outputs=outs)
            out = {"fac": r["fac"]}
            if v["color"]:
                c = r["color"]
                out["color"] = [c[j] for j in range(len(c)) if j % 4 != 3]
            params = dict(v, dimensions=int(dims[0]), type=TYPES.index(t))
            params.pop("color")
            h.case("%s/%s/%d" % (dims, t.lower(), i), params, out)
h.write()
