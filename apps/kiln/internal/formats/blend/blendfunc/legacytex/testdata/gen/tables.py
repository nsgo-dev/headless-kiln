"""Measures the fixed tables of Blender's legacy noise from mathutils.noise outputs and writes ../../tables.go.

Run from apps/kiln/internal/formats/blend/blendfunc/legacytex:

    timeout 300 /Applications/Blender.app/Contents/MacOS/Blender -b --factory-startup --python testdata/gen/tables.py

Every legacy basis indexes its tables through one 256-entry permutation, nested per axis. cell_vector at the lattice points returns the hashed point table entry itself, which gives the permutation and the point table up to a rotation that the nesting pins down. Original Perlin noise exposes one gradient per lattice point; gradients solved along the lattice edges identify the same nesting, and a least-squares fit over random points then gives the gradient table, whose entries are six-decimal constants.
"""

import math
import os
import random

import numpy as np
from mathutils import noise


def solve_nesting(first, along_y, along_x):
    """Recovers perm from lookups f(perm[(perm[(perm[z]+y)&255]+x)&255]) sampled along x, y and z.

    first[k] identifies the entry at (k, 0, 0) for y=z=0 offsets, so along_y[y] and along_x[z] are positions in first; returns (perm, c1).
    """
    sols = []
    for c0 in range(256):
        c1 = (c0 - along_y[(-c0) & 255]) & 255
        perm = [(along_y[(j - c0) & 255] + c1) & 255 for j in range(256)]
        if perm[0] != c0 or perm[c0] != c1:
            continue
        if all(((perm[perm[z]] - c1) & 255) == along_x[z] for z in range(256)):
            sols.append((perm, c1))
    assert len(sols) == 1, len(sols)
    assert sorted(sols[0][0]) == list(range(256))
    return sols[0]


# ---- hashed points, from cell_vector ----

def hashpnt(x, y, z):
    return tuple(noise.cell_vector((x + 0.5, y + 0.5, z + 0.5)))


line = [hashpnt(k, 0, 0) for k in range(256)]
pos = {v: k for k, v in enumerate(line)}
assert len(pos) == 256
perm, c1 = solve_nesting(line, [pos[hashpnt(0, y, 0)] for y in range(256)], [pos[hashpnt(0, 0, z)] for z in range(256)])
points = [None] * 256
for k in range(256):
    points[perm[(c1 + k) & 255]] = line[k]
rng = random.Random(3)
for _ in range(2000):
    x, y, z = (rng.randint(-300, 300) for _ in range(3))
    assert points[perm[(perm[(perm[z & 255] + y) & 255] + x) & 255]] == hashpnt(x, y, z)


# ---- gradients, from original Perlin noise ----

def perlin(x, y, z):
    return noise.noise((x, y, z), noise_basis="PERLIN_ORIGINAL")


def s_curve(t):
    return t * t * (3 - 2 * t)


def edge_component(lattice, axis):
    """The axis component of the gradient at a lattice point, from samples along the edge to its neighbour."""
    a, b = [], []
    for r in (0.25, 0.5, 0.75):
        p = list(lattice)
        p[axis] += r
        s = s_curve(r)
        a.append([1.5 * (1 - s) * r, 1.5 * s * (r - 1)])
        b.append(perlin(*p))
    return np.linalg.lstsq(np.array(a), np.array(b), rcond=None)[0][0]


def lattice_gradient(bx, by, bz):
    # Original Perlin noise adds 10000 before flooring, so lattice index b is coordinate b-16 modulo 256.
    p = (bx - 16, by - 16, bz - 16)
    return np.array([edge_component(p, a) for a in range(3)])


zline = [lattice_gradient(0, 0, k) for k in range(256)]


def nearest(v):
    d = [float(np.sum((g - v) ** 2)) for g in zline]
    k = int(np.argmin(d))
    assert d[k] < 1e-8
    return k


gperm, _ = solve_nesting(zline, [nearest(lattice_gradient(0, y, 0)) for y in range(256)],
                         [nearest(lattice_gradient(x, 0, 0)) for x in range(256)])
assert gperm == perm, "original Perlin noise uses another permutation"

rows, rhs = [], []
for _ in range(12000):
    x, y, z = (rng.uniform(-50, 50) for _ in range(3))

    def setup(v):
        t = np.float32(v) + np.float32(10000.0)
        b0 = int(t) & 255
        r0 = float(t - np.floor(t))
        return b0, (b0 + 1) & 255, r0, r0 - 1

    bx0, bx1, rx0, rx1 = setup(x)
    by0, by1, ry0, ry1 = setup(y)
    bz0, bz1, rz0, rz1 = setup(z)
    i, j = perm[bx0], perm[bx1]
    sx, sy, sz = s_curve(rx0), s_curve(ry0), s_curve(rz0)
    row = np.zeros(768)
    for bb, wxy, rx, ry in ((perm[(i + by0) & 255], (1 - sx) * (1 - sy), rx0, ry0), (perm[(j + by0) & 255], sx * (1 - sy), rx1, ry0),
                            (perm[(i + by1) & 255], (1 - sx) * sy, rx0, ry1), (perm[(j + by1) & 255], sx * sy, rx1, ry1)):
        for bz, wz, rz in ((bz0, 1 - sz, rz0), (bz1, sz, rz1)):
            k = (bb + bz) & 255
            w = 1.5 * wxy * wz
            row[3 * k] += w * rx
            row[3 * k + 1] += w * ry
            row[3 * k + 2] += w * rz
    rows.append(row)
    rhs.append(perlin(x, y, z))
grads = np.linalg.lstsq(np.array(rows), np.array(rhs), rcond=None)[0]
snapped = [round(float(v), 6) for v in grads]
assert max(abs(a - b) for a, b in zip(snapped, grads)) < 2e-7


# ---- write tables.go ----

def floats(vals):
    out = []
    for i in range(0, len(vals), 6):
        out.append("\t" + ", ".join(("%.6f" % v).rstrip("0").rstrip(".") if v != 0 else "0" for v in vals[i:i + 6]) + ",")
    return "\n".join(out)


def ints(vals):
    return "\n".join("\t" + ", ".join(str(v) for v in vals[i:i + 16]) + "," for i in range(0, len(vals), 16))


path = os.path.join(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))), "tables.go")
with open(path, "w") as f:
    f.write("// Code generated by testdata/gen/tables.py from Blender 5.2's mathutils.noise outputs; DO NOT EDIT.\n\n")
    f.write("package legacytex\n\n")
    f.write("// perm is the permutation every legacy noise basis nests per axis; lookups past 255 wrap.\n")
    f.write("var perm = [256]uint8{\n%s\n}\n\n" % ints(perm))
    f.write("// hashPoints are the feature points of Voronoi and the cell vectors, one xyz triple per permutation entry.\n")
    f.write("var hashPoints = [768]float32{\n%s\n}\n\n" % floats([round(v, 6) for t in points for v in t]))
    f.write("// gradients are the lattice gradients of Blender Original and original Perlin noise, one xyz triple per permutation entry.\n")
    f.write("var gradients = [768]float32{\n%s\n}\n" % floats(snapped))
print("wrote", path)
