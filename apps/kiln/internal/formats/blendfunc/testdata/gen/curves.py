"""Golden values of curve mappings: the Float Curve, Vector Curves and RGB Curves nodes with auto, auto-clamped and vector handles, horizontal and extrapolated ends, clipping, black and white levels and the factor."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from common_math import colors  # noqa: E402
from harness import N, Harness  # noqa: E402

h = Harness("curves", seed=3)
HANDLES = ["AUTO", "AUTO_CLAMPED", "VECTOR"]
HVAL = {"AUTO": 0, "AUTO_CLAMPED": 4, "VECTOR": 2}


def random_points(n, lo=0.0, hi=1.0, handles=None):
    xs = sorted(h.rng.uniform(lo, hi) for _ in range(n))
    if h.rng.random() < 0.5:
        xs[0], xs[-1] = lo, hi
    return [(x, h.rng.uniform(lo, hi), handles or h.rng.choice(HANDLES)) for x in xs]


def set_curve(curve, pts):
    """Replaces a curve's points with pts, added out of x order."""
    cp = curve.points
    while len(cp) > 2:
        cp.remove(cp[-1])
    order = list(range(len(pts)))
    h.rng.shuffle(order)
    first = [pts[order[0]], pts[order[1]]]
    for p, (x, y, ht) in zip(list(cp), first):
        p.location = (x, y)
        p.handle_type = ht
    for k in order[2:]:
        x, y, ht = pts[k]
        p = cp.new(x, y)
        p.handle_type = ht


def setup_mapping(mapping, curves, extend, clip, clip_rect, black=None, white=None):
    mapping.extend = extend
    mapping.use_clip = clip
    mapping.clip_min_x, mapping.clip_min_y, mapping.clip_max_x, mapping.clip_max_y = clip_rect
    for curve, pts in zip(mapping.curves, curves):
        set_curve(curve, pts)
    if black is not None:
        mapping.black_level = black
        mapping.white_level = white
    mapping.update()


def params(curves, extend, clip, clip_rect, **kw):
    d = {"curves": [[[x, y, HVAL[t]] for x, y, t in pts] for pts in curves], "extrapolate": extend == "EXTRAPOLATED",
         "clip": clip, "clip_rect": list(clip_rect)}
    d.update(kw)
    return d


v = h.uniform(-0.4, 1.4)
for i in range(0, 16):
    v[i] = i / 15.0
h.set_input("value", "float", v)
fac = h.uniform(-0.2, 1.2)
h.set_input("fac", "float", fac)
h.set_input("vec", "vec3", h.uniform(-1.4, 1.4, 3 * N))
h.set_input("col", "color", colors(h))

float_configs = [
    ([(0.0, 0.0, "AUTO"), (1.0, 1.0, "AUTO")], "EXTRAPOLATED", False),
    (random_points(3, handles="AUTO"), "EXTRAPOLATED", False),
    (random_points(4, handles="AUTO_CLAMPED"), "HORIZONTAL", True),
    (random_points(5, handles="VECTOR"), "EXTRAPOLATED", True),
    (random_points(6), "EXTRAPOLATED", False),
    (random_points(6), "HORIZONTAL", False),
    ([(0.2, 0.9, "AUTO"), (0.35, 0.1, "AUTO_CLAMPED"), (0.6, 0.8, "AUTO"), (0.8, 0.15, "VECTOR")], "EXTRAPOLATED", False),
]
for k, (pts, extend, clip) in enumerate(float_configs):
    for use_fac in (False, True) if k == 4 else (False,):
        rect = (0.0, 0.0, 1.0, 1.0)
        r = h.evaluate("ShaderNodeFloatCurve", inputs={"Value": "@value", "Factor": "@fac" if use_fac else 1.0},
                       outputs={"Value": ("out", "float")},
                       setup=lambda n, pts=pts, extend=extend, clip=clip: setup_mapping(n.mapping, [pts], extend, clip, rect))
        h.case("float/%d/fac=%s" % (k, use_fac), params([pts], extend, clip, rect, kind="float", fac=use_fac), r)

rect = (-1.0, -1.0, 1.0, 1.0)
for k in range(2):
    curves = [random_points(h.rng.randint(2, 5), -1.0, 1.0) for _ in range(3)]
    extend = ("EXTRAPOLATED", "HORIZONTAL")[k]
    r = h.evaluate("ShaderNodeVectorCurve", inputs={"Vector": "@vec", "Fac": "@fac" if k else 1.0}, outputs={"Vector": ("out", "vec3")},
                   setup=lambda n, curves=curves, extend=extend: setup_mapping(n.mapping, curves, extend, False, rect))
    h.case("vector/%d" % k, params(curves, extend, False, rect, kind="vector", fac=bool(k)), r)

rect = (0.0, 0.0, 1.0, 1.0)
for k in range(3):
    curves = [random_points(h.rng.randint(2, 5)) for _ in range(4)]  # R, G, B, then the combined C curve
    extend = ("EXTRAPOLATED", "HORIZONTAL", "EXTRAPOLATED")[k]
    black, white = ((0.0, 0.0, 0.0), (1.0, 1.0, 1.0)) if k < 2 else ((0.1, -0.05, 0.2), (0.9, 1.2, 0.7))
    r = h.evaluate("ShaderNodeRGBCurve", inputs={"Color": "@col", "Fac": "@fac" if k == 1 else 1.0}, outputs={"Color": ("out", "color")},
                   setup=lambda n, curves=curves, extend=extend, black=black, white=white: setup_mapping(n.mapping, curves, extend, False, rect, black, white))
    h.case("rgb/%d" % k, params(curves, extend, False, rect, kind="rgb", fac=k == 1, black=list(black), white=list(white)), r)
h.write()
