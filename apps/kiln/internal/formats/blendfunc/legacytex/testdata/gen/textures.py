"""Golden values of the procedural Texture data-blocks through Texture.evaluate: every type, sub-type, wave, basis family, metric and colour mode, with the intensity, contrast, saturation, RGB factor and clamp adjustments.

Writes one file per texture type, textures_<type>.json. Each case records evaluate's alpha (the intensity) as "tin" and, for colour results, its RGB as "rgb".
"""

import os
import zlib
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from lharness import Suite  # noqa: E402

BASES = {"BLENDER_ORIGINAL": 0, "ORIGINAL_PERLIN": 1, "IMPROVED_PERLIN": 2, "VORONOI_F1": 3, "VORONOI_F2": 4, "VORONOI_F3": 5,
         "VORONOI_F4": 6, "VORONOI_F2_F1": 7, "VORONOI_CRACKLE": 8, "CELL_NOISE": 14}
ENUMS = {
    "noise_basis": BASES, "noise_distortion": BASES,
    "noise_type": {"SOFT_NOISE": 0, "HARD_NOISE": 1},
    "cloud_type": {"GRAYSCALE": 0, "COLOR": 1},
    "wood_type": {"BANDS": 0, "RINGS": 1, "BANDNOISE": 2, "RINGNOISE": 3},
    "noise_basis_2": {"SIN": 0, "SAW": 1, "TRI": 2},
    "marble_type": {"SOFT": 0, "SHARP": 1, "SHARPER": 2},
    "progression": {"LINEAR": 0, "QUADRATIC": 1, "EASING": 2, "DIAGONAL": 3, "SPHERICAL": 4, "QUADRATIC_SPHERE": 5, "RADIAL": 6},
    "stucci_type": {"PLASTIC": 0, "WALL_IN": 1, "WALL_OUT": 2},
    "musgrave_type": {"MULTIFRACTAL": 0, "RIDGED_MULTIFRACTAL": 1, "HYBRID_MULTIFRACTAL": 2, "FBM": 3, "HETERO_TERRAIN": 4},
    "distance_metric": {"DISTANCE": 0, "DISTANCE_SQUARED": 1, "MANHATTAN": 2, "CHEBYCHEV": 3, "MINKOVSKY_HALF": 4, "MINKOVSKY_FOUR": 5, "MINKOVSKY": 6},
    "color_mode": {"INTENSITY": 0, "POSITION": 1, "POSITION_OUTLINE": 2, "POSITION_OUTLINE_INTENSITY": 3},
}

suite = None
pts = None


def start(name, lo=-1.5, hi=1.5):
    global suite, pts
    suite = Suite("textures_" + name, seed=zlib.crc32(name.encode()))
    pts = suite.points("p", lo, hi)


def case(ttype, name, color=False, **props):
    tex = bpy.data.textures.new(name, ttype)
    params = {}
    for k, v in props.items():
        setattr(tex, k, v)
    for k in props:
        v = getattr(tex, k)  # read back: RNA clamps some values
        params[k] = ENUMS[k][v] if k in ENUMS else v
    tin, rgb = [], []
    for p in pts:
        r = tex.evaluate(p)
        tin.append(r[3])
        rgb += r[:3]
    out = {"tin": tin}
    if color:
        out["rgb"] = rgb
    else:
        assert not any(rgb), name
    suite.case(name, params, out)
    bpy.data.textures.remove(tex)


start("clouds")
for b in BASES:
    case("CLOUDS", "clouds/" + b.lower(), noise_basis=b, noise_scale=0.4, noise_depth=2)
for b in ("BLENDER_ORIGINAL", "IMPROVED_PERLIN", "VORONOI_CRACKLE"):
    case("CLOUDS", "clouds/hard/" + b.lower(), noise_basis=b, noise_type="HARD_NOISE", noise_scale=0.3, noise_depth=4)
case("CLOUDS", "clouds/color", True, cloud_type="COLOR", noise_basis="ORIGINAL_PERLIN", noise_scale=0.5, noise_depth=3)
case("CLOUDS", "clouds/color/adjust", True, cloud_type="COLOR", noise_basis="IMPROVED_PERLIN", noise_scale=0.35, noise_depth=1,
     intensity=1.2, contrast=1.6, saturation=1.7, factor_red=1.3, factor_green=0.8, factor_blue=1.1)
case("CLOUDS", "clouds/color/noclamp", True, cloud_type="COLOR", noise_basis="BLENDER_ORIGINAL", noise_scale=0.6, noise_depth=0,
     intensity=0.7, contrast=2.5, saturation=0.4, use_clamp=False)
case("CLOUDS", "clouds/adjust", noise_basis="ORIGINAL_PERLIN", noise_scale=0.25, noise_depth=6, intensity=1.1, contrast=1.8)
case("CLOUDS", "clouds/color/clamp", True, cloud_type="COLOR", noise_basis="IMPROVED_PERLIN", noise_scale=0.35, noise_depth=1,
     intensity=1.2, contrast=2.6, saturation=1.7, factor_red=1.3, factor_green=0.8, use_clamp=True)
suite.write()

start("wood")
for wt in ENUMS["wood_type"]:
    for w in ENUMS["noise_basis_2"]:
        case("WOOD", "wood/%s/%s" % (wt.lower(), w.lower()), wood_type=wt, noise_basis_2=w, noise_basis="ORIGINAL_PERLIN",
             noise_scale=0.3, turbulence=4.0)
for b in ("BLENDER_ORIGINAL", "IMPROVED_PERLIN", "VORONOI_F2", "CELL_NOISE"):
    case("WOOD", "wood/ringnoise/hard/" + b.lower(), wood_type="RINGNOISE", noise_basis=b, noise_type="HARD_NOISE", noise_scale=0.45, turbulence=7.0)
suite.write()

start("marble")
for mt in ENUMS["marble_type"]:
    for w in ENUMS["noise_basis_2"]:
        case("MARBLE", "marble/%s/%s" % (mt.lower(), w.lower()), marble_type=mt, noise_basis_2=w, noise_basis="ORIGINAL_PERLIN",
             noise_scale=0.3, turbulence=4.0, noise_depth=3)
for b in ("BLENDER_ORIGINAL", "IMPROVED_PERLIN", "VORONOI_F1"):
    case("MARBLE", "marble/hard/" + b.lower(), noise_basis=b, noise_type="HARD_NOISE", noise_scale=0.2, turbulence=2.5, noise_depth=1)
suite.write()

start("magic")
for d in (0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10):
    case("MAGIC", "magic/depth%d" % d, True, noise_depth=d, turbulence=5.0 + 0.3 * d)
case("MAGIC", "magic/turb0", True, noise_depth=3, turbulence=0.0)
case("MAGIC", "magic/adjust", True, noise_depth=2, turbulence=3.0, intensity=0.9, contrast=1.4, saturation=1.6, factor_red=0.7)
suite.write()

start("blend")
for pr in ENUMS["progression"]:
    for flip in ("X", "Y"):
        case("BLEND", "blend/%s/%s" % (pr.lower(), flip.lower()), progression=pr, use_flip_axis="HORIZONTAL" if flip == "X" else "VERTICAL")
case("BLEND", "blend/clamp", progression="LINEAR", contrast=1.7, intensity=1.3, use_clamp=True)
suite.write()

start("stucci")
for st in ENUMS["stucci_type"]:
    for nt in ENUMS["noise_type"]:
        case("STUCCI", "stucci/%s/%s" % (st.lower(), nt.lower()), stucci_type=st, noise_type=nt, noise_basis="ORIGINAL_PERLIN",
             noise_scale=0.3, turbulence=9.0)
for b in ("BLENDER_ORIGINAL", "IMPROVED_PERLIN", "VORONOI_F4", "CELL_NOISE"):
    case("STUCCI", "stucci/wallin/" + b.lower(), stucci_type="WALL_IN", noise_basis=b, noise_scale=0.25, turbulence=15.0)
suite.write()

start("musgrave")
for mt in ENUMS["musgrave_type"]:
    for b in ("BLENDER_ORIGINAL", "ORIGINAL_PERLIN", "IMPROVED_PERLIN", "VORONOI_F2_F1"):
        case("MUSGRAVE", "musgrave/%s/%s" % (mt.lower(), b.lower()), musgrave_type=mt, noise_basis=b, noise_scale=0.6,
             dimension_max=0.7, lacunarity=2.3, octaves=3.5, offset=0.8, gain=1.4, noise_intensity=0.9)
case("MUSGRAVE", "musgrave/adjust", musgrave_type="FBM", noise_basis="CELL_NOISE", noise_scale=0.3, dimension_max=1.2,
     lacunarity=1.9, octaves=4.0, noise_intensity=1.3, contrast=1.5, intensity=0.8, use_clamp=False)
suite.write()

start("voronoi")
for m in ENUMS["distance_metric"]:
    case("VORONOI", "voronoi/" + m.lower(), distance_metric=m, minkovsky_exponent=1.6, noise_scale=0.35,
         weight_1=1.0, weight_2=-0.6, weight_3=0.3, weight_4=0.1, noise_intensity=1.2)
for cm in ("POSITION", "POSITION_OUTLINE", "POSITION_OUTLINE_INTENSITY"):
    case("VORONOI", "voronoi/" + cm.lower(), True, color_mode=cm, noise_scale=0.3, weight_1=0.8, weight_2=0.5,
         weight_3=-0.2, weight_4=0.15, noise_intensity=1.1, saturation=1.3)
suite.write()

start("distnoise")
for b1, b2 in (("BLENDER_ORIGINAL", "ORIGINAL_PERLIN"), ("IMPROVED_PERLIN", "VORONOI_F1"), ("CELL_NOISE", "IMPROVED_PERLIN"),
               ("VORONOI_CRACKLE", "BLENDER_ORIGINAL"), ("ORIGINAL_PERLIN", "VORONOI_F2_F1")):
    case("DISTORTED_NOISE", "distnoise/%s/%s" % (b1.lower(), b2.lower()), noise_basis=b1, noise_distortion=b2, distortion=2.2, noise_scale=0.4)
suite.write()
