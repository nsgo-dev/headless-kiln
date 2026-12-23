"""Golden values of textures with a linear RGB colour ramp (use_color_ramp), to pin where the ramp applies relative to the colour adjustments."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from lharness import Suite  # noqa: E402

STOPS = [(0.1, (0.9, 0.2, 0.1, 0.3)), (0.45, (0.1, 0.8, 0.3, 1.0)), (0.8, (0.2, 0.3, 1.0, 0.6))]
s = Suite("ramp", seed=11)
pts = s.points("p", -1.5, 1.5)


def case(name, ttype, **props):
    tex = bpy.data.textures.new(name, ttype)
    for k, v in props.items():
        setattr(tex, k, v)
    tex.use_color_ramp = True
    ramp = tex.color_ramp
    ramp.elements[0].position, ramp.elements[0].color = STOPS[0]
    ramp.elements[1].position, ramp.elements[1].color = STOPS[1]
    e = ramp.elements.new(STOPS[2][0])
    e.color = STOPS[2][1]
    stops = [[e.position] + list(e.color) for e in ramp.elements]
    tin, rgb = [], []
    for p in pts:
        r = tex.evaluate(p)
        tin.append(r[3])
        rgb += r[:3]
    enums = {"ORIGINAL_PERLIN": 1, "IMPROVED_PERLIN": 2, "EASING": 2}
    params = {k: enums.get(v, v) if isinstance(v, str) else getattr(tex, k) for k, v in props.items()}
    params["type"] = ttype
    params["stops"] = stops
    s.case(name, params, {"tin": tin, "rgb": rgb})


case("clouds", "CLOUDS", noise_basis="ORIGINAL_PERLIN", noise_scale=0.4, noise_depth=2)
case("clouds/adjust", "CLOUDS", noise_basis="IMPROVED_PERLIN", noise_scale=0.3, noise_depth=1, contrast=1.7, intensity=0.9,
     factor_red=1.4, saturation=1.5)
case("magic", "MAGIC", noise_depth=3, turbulence=4.0, contrast=1.3)
case("blend", "BLEND", progression="EASING")
s.write()
