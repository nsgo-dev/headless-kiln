"""Golden values of the legacy noise bases through mathutils.noise: each basis, the Musgrave fractals, variable lacunarity, Voronoi with every metric, and cell noise."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lharness import Suite  # noqa: E402
from mathutils import noise  # noqa: E402

s = Suite("bases")
pts = s.points("p", -6, 6)
BASES = [("BLENDER", 0), ("PERLIN_ORIGINAL", 1), ("PERLIN_NEW", 2), ("VORONOI_F1", 3), ("VORONOI_F2", 4), ("VORONOI_F3", 5),
         ("VORONOI_F4", 6), ("VORONOI_F2F1", 7), ("VORONOI_CRACKLE", 8), ("CELLNOISE", 14)]
for name, b in BASES:
    s.case("noise/" + name.lower(), {"basis": b}, {"v": [noise.noise(p, noise_basis=name) for p in pts]})
H, LAC, OCT, OFS, GAIN = 0.8, 2.1, 4.5, 0.9, 1.7
for name, b in BASES[:4] + [BASES[9]]:
    prm = {"basis": b, "h": H, "lacunarity": LAC, "octaves": OCT, "offset": OFS, "gain": GAIN}
    s.case("fbm/" + name.lower(), prm, {"v": [noise.fractal(p, H, LAC, OCT, noise_basis=name) for p in pts]})
    s.case("multifractal/" + name.lower(), prm, {"v": [noise.multi_fractal(p, H, LAC, OCT, noise_basis=name) for p in pts]})
    s.case("hetero/" + name.lower(), prm, {"v": [noise.hetero_terrain(p, H, LAC, OCT, OFS, noise_basis=name) for p in pts]})
    s.case("hybrid/" + name.lower(), prm, {"v": [noise.hybrid_multi_fractal(p, H, LAC, OCT, OFS, GAIN, noise_basis=name) for p in pts]})
    s.case("ridged/" + name.lower(), prm, {"v": [noise.ridged_multi_fractal(p, H, LAC, OCT, OFS, GAIN, noise_basis=name) for p in pts]})
for (n1, b1), (n2, b2) in ((BASES[1], BASES[2]), (BASES[0], BASES[3]), (BASES[9], BASES[0])):
    s.case("varlac/%s/%s" % (n1.lower(), n2.lower()), {"b1": b1, "b2": b2, "distortion": 1.3},
           {"v": [noise.variable_lacunarity(p, 1.3, noise_type1=n1, noise_type2=n2) for p in pts]})
for m, metric in enumerate(["DISTANCE", "DISTANCE_SQUARED", "MANHATTAN", "CHEBYCHEV", "MINKOVSKY_HALF", "MINKOVSKY_FOUR", "MINKOVSKY"]):
    da, pa = [], []
    for p in pts:
        d, ps = noise.voronoi(p, distance_metric=metric, exponent=1.7)
        da += d
        pa += [c for v in ps for c in v]
    out = {"da": da}
    if metric in ("DISTANCE", "MINKOVSKY"):  # positions do not depend on the metric's formula, only on its order
        out["pa"] = pa
    s.case("voronoi/" + metric.lower(), {"metric": m, "exponent": 1.7}, out)
s.case("cell", {}, {"v": [noise.cell(p) for p in pts], "vec": [c for p in pts for c in noise.cell_vector(p)]})
s.write()
