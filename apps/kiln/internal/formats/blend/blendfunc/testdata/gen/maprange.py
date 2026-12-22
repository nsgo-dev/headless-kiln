"""Golden values of the Map Range node: Float and Vector, every interpolation, with and without clamping."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from harness import N, Harness  # noqa: E402

h = Harness("maprange")


def ranges(width):
    """Per-point ranges: mostly increasing, some reversed and some empty, with a few step counts of zero."""
    fmin, fmax = h.uniform(-3, 1, width), h.uniform(-1, 3, width)
    tmin, tmax = h.uniform(-5, 5, width), h.uniform(-5, 5, width)
    steps = [float(h.rng.randint(0, 6)) for _ in range(width)]
    for i in range(width):
        if i % 7 == 0:
            fmin[i], fmax[i] = fmax[i], fmin[i]
        if i % 31 == 0:
            fmax[i] = fmin[i]
        if i % 5 == 0:
            steps[i] = h.rng.uniform(0, 4)
    return fmin, fmax, tmin, tmax, steps


for suffix, kind, width in (("", "float", N), ("v", "vec3", 3 * N)):
    h.set_input("value" + suffix, kind, h.uniform(-4, 4, width))
    for name, vals in zip(("fmin", "fmax", "tmin", "tmax", "steps"), ranges(width)):
        h.set_input(name + suffix, kind, vals)

for dt, suffix, kind in (("FLOAT", "", "float"), ("FLOAT_VECTOR", "v", "vec3")):
    sock = "" if dt == "FLOAT" else "_FLOAT3"
    names = ["Value" if dt == "FLOAT" else "Vector", "From Min", "From Max", "To Min", "To Max", "Steps"]
    for e in bpy.types.ShaderNodeMapRange.bl_rna.properties["interpolation_type"].enum_items:
        for clamp in (False, True):
            def setup(node):
                node.data_type = dt
                node.interpolation_type = e.identifier
                node.clamp = clamp
            ins = {}
            probe = bpy.data.node_groups.new("probe", "GeometryNodeTree").nodes.new("ShaderNodeMapRange")
            probe.data_type = dt
            probe.interpolation_type = e.identifier
            for s in probe.inputs:
                if s.enabled and s.name in names:
                    ins[s.identifier] = "@" + {"Value": "value", "Vector": "value", "From Min": "fmin", "From Max": "fmax",
                                               "To Min": "tmin", "To Max": "tmax", "Steps": "steps"}[s.name] + suffix
            out_ident = [s.identifier for s in probe.outputs if s.enabled][0]
            r = h.evaluate("ShaderNodeMapRange", inputs=ins, outputs={out_ident: ("out", kind)}, setup=setup)
            h.case("%s/%s/clamp=%s" % (dt.lower(), e.identifier.lower(), clamp), {"vector": dt != "FLOAT", "interp": e.value, "clamp": clamp}, r)
h.write()
