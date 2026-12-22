"""Task inputs that kiln cannot make in a broken or foreign form itself: written here as plain OBJ text so the eval controls exactly what is wrong with them."""

import math
import random


def _write_obj(path, verts, faces, header):
    with open(path, "w", encoding="utf-8") as f:
        f.write(header)
        for v in verts:
            f.write("v %.5f %.5f %.5f\n" % v)
        for face in faces:
            f.write("f " + " ".join(str(i + 1) for i in face) + "\n")


def broken_scan(path):
    """A 1 m sphere as a messy scan export: holes, flipped faces, unwelded seams, degenerate triangles and floating debris."""
    rng = random.Random(7)
    rings, segs, r = 24, 48, 0.5
    verts, faces = [], []
    grid = {}
    for i in range(rings + 1):
        theta = math.pi * i / rings
        for j in range(segs):
            phi = 2 * math.pi * j / segs
            noise = 1 + 0.02 * rng.uniform(-1, 1)
            grid[i, j] = len(verts)
            verts.append((r * noise * math.sin(theta) * math.cos(phi), 0.5 + r * noise * math.cos(theta), r * noise * math.sin(theta) * math.sin(phi)))
    holes = {(5, 3), (5, 4), (6, 3), (6, 4), (14, 30), (15, 30), (18, 10)}
    for i in range(rings):
        for j in range(segs):
            if (i, j) in holes:
                continue
            a, b = grid[i, j], grid[i, (j + 1) % segs]
            c, d = grid[i + 1, (j + 1) % segs], grid[i + 1, j]
            tris = [(a, b, c), (a, c, d)]
            if 10 <= j < 16:
                # Unwelded strip: each triangle gets its own copies of its corners.
                tris = [tuple(_dup(verts, v) for v in t) for t in tris]
            for t in tris:
                if rng.random() < 0.12:
                    t = (t[0], t[2], t[1])
                faces.append(t)
    # Degenerate slivers: three triangles with a repeated corner.
    for k in range(3):
        v = grid[8 + k, 20]
        faces.append((v, v, grid[8 + k, 21]))
    # Floating debris: two small disconnected triangles beside the sphere.
    for dx in (0.9, 1.1):
        base = len(verts)
        verts += [(dx, 0.1, 0.0), (dx + 0.03, 0.1, 0.0), (dx, 0.13, 0.02)]
        faces.append((base, base + 1, base + 2))
    _write_obj(path, verts, faces, "# raw photogrammetry export\n")


def _dup(verts, i):
    verts.append(verts[i])
    return len(verts) - 1


def centimetre_shelf(path):
    """A bookshelf 80 cm wide, 180 cm tall and 30 cm deep, modelled in centimetres with Z up, as some DCC tools export."""
    boxes = [
        (0, 0, 0, 2, 30, 180),  # left side
        (78, 0, 0, 80, 30, 180),  # right side
        (0, 0, 178, 80, 30, 180),  # top
        (0, 29, 0, 80, 30, 180),  # back panel
    ]
    for z in (0, 40, 80, 120):
        boxes.append((2, 0, z, 78, 29, z + 2))
    verts, faces = [], []
    for x0, y0, z0, x1, y1, z1 in boxes:
        base = len(verts)
        for x in (x0, x1):
            for y in (y0, y1):
                for z in (z0, z1):
                    verts.append((x, y, z))
        # Corners indexed by (x, y, z) bits; each quad wound outward.
        for q in ((0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)):
            faces.append((base + q[0], base + q[1], base + q[2]))
            faces.append((base + q[0], base + q[2], base + q[3]))
    _write_obj(path, verts, faces, "# exported from a DCC tool, units: centimetres, Z up\n")


BUILDERS = {"broken_scan": broken_scan, "centimetre_shelf": centimetre_shelf}
