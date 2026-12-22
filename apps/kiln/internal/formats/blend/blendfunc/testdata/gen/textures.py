"""Golden values of the White Noise, Wave, Magic, Gradient, Checker and Brick texture nodes."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import N, Harness  # noqa: E402


def rgb(c):
    return [c[j] for j in range(len(c)) if j % 4 != 3]


h = Harness("textures")
h.set_input("position", "vec3", h.uniform(-3, 3, (N - 8) * 3) + h.uniform(-3e4, 3e4, 24))
h.set_input("w", "float", h.uniform(-3, 3, N))

for dims in ("1D", "2D", "3D", "4D"):
    r = h.evaluate("ShaderNodeTexWhiteNoise", props={"noise_dimensions": dims},
                   inputs={"Vector": "@position", "W": "@w"},
                   outputs={"Value": ("value", "float"), "Color": ("color", "color")})
    h.case("white_noise/" + dims, {"dimensions": int(dims[0])}, {"value": r["value"], "color": rgb(r["color"])})

i = 0
for wtype in ("BANDS", "RINGS"):
    dirs = ("X", "Y", "Z", "DIAGONAL") if wtype == "BANDS" else ("X", "Y", "Z", "SPHERICAL")
    for d, direction in enumerate(dirs):
        for p, profile in enumerate(("SIN", "SAW", "TRI")):
            distortion = (0.0, 2.5, -1.3)[i % 3]
            params = dict(type=("BANDS", "RINGS").index(wtype), direction=d, profile=p, scale=1.3, distortion=distortion,
                          detail=(2.0, 3.6, 0.0, 15.0)[i % 4], detail_scale=1.7, detail_roughness=0.55, phase=0.8)
            i += 1
            props = {"wave_type": wtype, "wave_profile": profile}
            props["bands_direction" if wtype == "BANDS" else "rings_direction"] = direction
            r = h.evaluate("ShaderNodeTexWave", props=props,
                           inputs={"Vector": "@position", "Scale": params["scale"], "Distortion": distortion,
                                   "Detail": params["detail"], "Detail Scale": params["detail_scale"],
                                   "Detail Roughness": params["detail_roughness"], "Phase Offset": params["phase"]},
                           outputs={"Fac": ("fac", "float"), "Color": ("color", "color")})
            # The Color output repeats Factor; keep it once to check that.
            out = {"fac": r["fac"], "color": r["color"]} if i == 1 else {"fac": r["fac"]}
            h.case("wave/%s/%s/%s" % (wtype, direction, profile), params, out)

for depth in range(11):
    params = dict(depth=depth, scale=(1.0, 3.7, 0.4)[depth % 3], distortion=(1.0, 2.3, 0.0, -0.7)[depth % 4])
    r = h.evaluate("ShaderNodeTexMagic", props={"turbulence_depth": depth},
                   inputs={"Vector": "@position", "Scale": params["scale"], "Distortion": params["distortion"]},
                   outputs={"Fac": ("fac", "float"), "Color": ("color", "color")})
    h.case("magic/%d" % depth, params, {"fac": r["fac"], "color": r["color"]})

for t, gtype in enumerate(("LINEAR", "QUADRATIC", "EASING", "DIAGONAL", "SPHERICAL", "QUADRATIC_SPHERE", "RADIAL")):
    r = h.evaluate("ShaderNodeTexGradient", props={"gradient_type": gtype}, inputs={"Vector": "@position"},
                   outputs={"Fac": ("fac", "float"), "Color": ("color", "color")})
    h.case("gradient/" + gtype, {"type": t}, {"fac": r["fac"], "color": r["color"]} if t == 0 else {"fac": r["fac"]})

C1, C2, C3 = (0.8, 0.1, 0.3, 0.9), (0.05, 0.6, 0.95, 0.4), (0.2, 0.25, 0.3, 0.7)
for scale in (1.0, 2.7):
    r = h.evaluate("ShaderNodeTexChecker", inputs={"Vector": "@position", "Color1": C1, "Color2": C2, "Scale": scale},
                   outputs={"Fac": ("fac", "float"), "Color": ("color", "color")})
    h.case("checker/%g" % scale, {"scale": scale, "color1": C1, "color2": C2}, {"fac": r["fac"], "color": r["color"]})

BRICKS = [
    dict(scale=2.0, mortar_size=0.02, mortar_smooth=0.1, bias=0.0, brick_width=0.5, row_height=0.25, offset=0.5, offset_frequency=2, squash=1.0, squash_frequency=2),
    dict(scale=3.3, mortar_size=0.05, mortar_smooth=0.0, bias=-0.3, brick_width=0.7, row_height=0.2, offset=0.3, offset_frequency=3, squash=0.6, squash_frequency=2),
    dict(scale=1.1, mortar_size=0.08, mortar_smooth=0.6, bias=0.4, brick_width=0.35, row_height=0.3, offset=0.8, offset_frequency=1, squash=1.7, squash_frequency=3),
    dict(scale=1.6, mortar_size=0.0, mortar_smooth=0.2, bias=0.1, brick_width=0.6, row_height=0.4, offset=0.25, offset_frequency=4, squash=2.0, squash_frequency=1),
]
for k, b in enumerate(BRICKS):
    r = h.evaluate("ShaderNodeTexBrick",
                   props={"offset": b["offset"], "offset_frequency": b["offset_frequency"], "squash": b["squash"], "squash_frequency": b["squash_frequency"]},
                   inputs={"Vector": "@position", "Color1": C1, "Color2": C2, "Mortar": C3, "Scale": b["scale"],
                           "Mortar Size": b["mortar_size"], "Mortar Smooth": b["mortar_smooth"], "Bias": b["bias"],
                           "Brick Width": b["brick_width"], "Row Height": b["row_height"]},
                   outputs={"Fac": ("fac", "float"), "Color": ("color", "color")})
    # Blender clamps both frequencies to [1, 99].
    h.case("brick/%d" % k, dict(b, color1=C1, color2=C2, mortar=C3), {"fac": r["fac"], "color": r["color"]})
h.write()
