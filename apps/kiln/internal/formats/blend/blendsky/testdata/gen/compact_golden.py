# Writes render.py's renders.json compactly as the blendsky golden: directions and colours with 8 significant digits.
import json, sys
d = json.load(open(sys.argv[1]))
f = lambda v: float("%.8g" % v)
out = {"width": d["width"], "height": d["height"], "dirs": [[f(v) for v in p] for p in d["dirs"]], "cases": []}
for c in d["cases"]:
    p = {k: ([f(x) for x in v] if isinstance(v, list) else (f(v) if isinstance(v, float) else v)) for k, v in c["params"].items()}
    out["cases"].append({"name": c["name"], "params": p, "rgb": [[f(v) for v in px] for px in c["rgb"]]})
with open(sys.argv[2], "w") as fp:
    fp.write("{\n")
    fp.write('"width": %d, "height": %d,\n' % (out["width"], out["height"]))
    fp.write('"dirs": %s,\n' % json.dumps(out["dirs"], separators=(",", ":")))
    fp.write('"cases": [\n')
    fp.write(",\n".join(json.dumps(c, separators=(",", ":")) for c in out["cases"]))
    fp.write("\n]}\n")
