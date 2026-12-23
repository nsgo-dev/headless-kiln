"""Golden values of the Voronoi Texture node: every dimension, feature and metric, with and without fractal detail. Writes voronoi1d.json to voronoi4d.json."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from harness import N, Harness  # noqa: E402

FEATURES = ["F1", "F2", "SMOOTH_F1", "DISTANCE_TO_EDGE", "N_SPHERE_RADIUS"]
METRICS = ["EUCLIDEAN", "MANHATTAN", "CHEBYCHEV", "MINKOWSKI"]
VARIANTS = [
    dict(scale=1.3, detail=0.0, roughness=0.5, lacunarity=2.0, smoothness=0.7, exponent=1.5, randomness=0.85, normalize=False),
    dict(scale=0.8, detail=2.5, roughness=0.6, lacunarity=2.2, smoothness=0.35, exponent=0.7, randomness=1.0, normalize=True),
]

for dims in (1, 2, 3, 4):
    h = Harness("voronoi%dd" % dims, seed=dims)
    h.set_input("position", "vec3", h.uniform(-6, 6, N * 3))
    h.set_input("w", "float", h.uniform(-6, 6, N))

    def run(name, feature, metric, v):
        outs = {}
        if feature == "N_SPHERE_RADIUS":
            outs["Radius"] = ("radius", "float")
        else:
            outs["Distance"] = ("distance", "float")
        if feature in ("F1", "F2", "SMOOTH_F1"):
            outs["Color"] = ("color", "color")
            if dims == 1 or dims == 4:
                outs["W"] = ("wout", "float")
            if dims > 1:
                outs["Position"] = ("position", "vec3")
        r = h.evaluate(
            "ShaderNodeTexVoronoi",
            props={"voronoi_dimensions": "%dD" % dims, "feature": feature, "distance": metric, "normalize": v["normalize"]},
            inputs={"Vector": "@position", "W": "@w", "Scale": v["scale"], "Detail": v["detail"], "Roughness": v["roughness"],
                    "Lacunarity": v["lacunarity"], "Smoothness": v["smoothness"], "Exponent": v["exponent"], "Randomness": v["randomness"]},
            outputs=outs)
        if "color" in r:
            c = r["color"]
            r["color"] = [c[j] for j in range(len(c)) if j % 4 != 3]
        h.case(name, dict(v, dimensions=dims, feature=FEATURES.index(feature), metric=METRICS.index(metric)), r)

    metrics = METRICS if dims > 1 else ["EUCLIDEAN"]
    for fi, feature in enumerate(FEATURES[:3]):
        for mi, metric in enumerate(metrics):
            vi = (fi + mi) % 2
            run("%dD/%s/%s/%d" % (dims, feature.lower(), metric.lower(), vi), feature, metric, VARIANTS[vi])
        if dims == 1:
            run("%dD/%s/euclidean/%d" % (dims, feature.lower(), 1 - (fi % 2)), feature, "EUCLIDEAN", VARIANTS[1 - (fi % 2)])
    for vi, v in enumerate(VARIANTS):
        run("%dD/distance_to_edge/%d" % (dims, vi), "DISTANCE_TO_EDGE", "EUCLIDEAN", v)
    run("%dD/n_sphere_radius/0" % dims, "N_SPHERE_RADIUS", "EUCLIDEAN", VARIANTS[0])
    h.write()
