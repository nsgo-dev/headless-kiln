"""Shared helpers of the legacytex golden generators: sample points and base64 little-endian float32 arrays in ../<suite>.json, so values round-trip exactly."""

import base64
import json
import os
import random
import struct

import bpy

N = 256


def f32(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


def b64(vals):
    return base64.b64encode(struct.pack("<%df" % len(vals), *vals)).decode()


class Suite:
    def __init__(self, name, seed=1):
        self.name = name
        self.rng = random.Random(seed)
        self.inputs = {}
        self.cases = []

    def points(self, name, lo, hi):
        """Sets and returns N float32 points in [lo, hi]^3 as an input named name."""
        pts = [tuple(f32(self.rng.uniform(lo, hi)) for _ in range(3)) for _ in range(N)]
        self.inputs[name] = b64([c for p in pts for c in p])
        return pts

    def case(self, name, params, out):
        """Records a case: params is any JSON object, out maps output names to flat float lists."""
        self.cases.append({"name": name, "params": params, "out": {k: b64(v) for k, v in out.items()}})

    def write(self):
        path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), self.name + ".json")
        doc = {"blender": bpy.app.version_string, "n": N, "inputs": self.inputs, "cases": self.cases}
        with open(path, "w") as f:
            json.dump(doc, f, separators=(",", ":"))
            f.write("\n")
        print("wrote", path, len(self.cases), "cases", os.path.getsize(path), "bytes")
