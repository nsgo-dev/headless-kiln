"""Facts about a model file read straight from its bytes, with neither kiln nor Blender involved, so a comparison of the two holds both to the same measure: does it load, what is in it, how big is it, is its surface closed, are its skin weights valid and does each animation move the mesh. Python standard library only."""

import array
import base64
import itertools
import json
import math
import os
import re
import struct
import sys
import urllib.parse

COMPONENT = {5120: ("b", 1), 5121: ("B", 1), 5122: ("h", 2), 5123: ("H", 2), 5125: ("I", 4), 5126: ("f", 4)}
WIDTH = {"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT2": 4, "MAT3": 9, "MAT4": 16}
NORM = {5120: 127.0, 5121: 255.0, 5122: 32767.0, 5123: 65535.0}
# Extensions that hide geometry from a plain reader; Blender rewrites such a file first, whichever arm made it.
OPAQUE = {"KHR_draco_mesh_compression", "EXT_meshopt_compression", "KHR_meshopt_compression", "EXT_mesh_gpu_instancing"}
IDENTITY = (1.0, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 0.0, 1.0)
# An animation counts as moving the mesh when a vertex travels further than this share of the model's longest side.
MOVES = 0.003


class NeedsDecoding(Exception):
    """The file uses compression or instancing that this reader does not undo."""


# ---- matrices, column-major as glTF stores them ----


def mul(a, b):
    return tuple(a[r] * b[c] + a[4 + r] * b[c + 1] + a[8 + r] * b[c + 2] + a[12 + r] * b[c + 3] for c in (0, 4, 8, 12) for r in range(4))


def point(m, p):
    x, y, z = p
    return (m[0] * x + m[4] * y + m[8] * z + m[12], m[1] * x + m[5] * y + m[9] * z + m[13], m[2] * x + m[6] * y + m[10] * z + m[14])


def trs(t, q, s):
    x, y, z, w = q
    n = math.sqrt(x * x + y * y + z * z + w * w) or 1.0
    x, y, z, w = x / n, y / n, z / n, w / n
    return (
        (1 - 2 * (y * y + z * z)) * s[0], 2 * (x * y + z * w) * s[0], 2 * (x * z - y * w) * s[0], 0.0,
        2 * (x * y - z * w) * s[1], (1 - 2 * (x * x + z * z)) * s[1], 2 * (y * z + x * w) * s[1], 0.0,
        2 * (x * z + y * w) * s[2], 2 * (y * z - x * w) * s[2], (1 - 2 * (x * x + y * y)) * s[2], 0.0,
        t[0], t[1], t[2], 1.0,
    )  # fmt: skip


# ---- glTF ----


class Gltf:
    def __init__(self, path):
        with open(path, "rb") as f:
            data = f.read()
        self.base, self.blob = os.path.dirname(os.path.abspath(path)), b""
        if data[:4] == b"glTF":
            pos, end = 12, struct.unpack_from("<I", data, 8)[0]
            if end > len(data):
                raise ValueError("truncated .glb")
            self.doc = None
            while pos + 8 <= end:
                size, kind = struct.unpack_from("<II", data, pos)
                chunk = data[pos + 8 : pos + 8 + size]
                if kind == 0x4E4F534A:
                    self.doc = json.loads(chunk)
                elif kind == 0x004E4942 and not self.blob:
                    self.blob = chunk
                pos += 8 + size
        else:
            self.doc = json.loads(data)
        used = set(self.doc.get("extensionsUsed") or [])
        if used & OPAQUE:
            raise NeedsDecoding(", ".join(sorted(used & OPAQUE)))
        self.buffers = [self._buffer(b) for b in self.doc.get("buffers") or []]
        self.cache = {}

    def _buffer(self, b):
        uri = b.get("uri")
        if uri is None:
            return self.blob
        if uri.startswith("data:"):
            return base64.b64decode(uri.split(",", 1)[1])
        with open(os.path.join(self.base, urllib.parse.unquote(uri)), "rb") as f:
            return f.read()

    def items(self, name):
        return self.doc.get(name) or []

    def view(self, index):
        v = self.doc["bufferViews"][index]
        start = v.get("byteOffset", 0)
        return self.buffers[v["buffer"]][start : start + v["byteLength"]], v.get("byteStride")

    def accessor(self, index):
        """Elements of an accessor: numbers for a SCALAR, tuples otherwise, normalised integers as floats."""
        if index not in self.cache:
            self.cache[index] = self._read(self.doc["accessors"][index])
        return self.cache[index]

    def _raw(self, view, offset, component, width, count):
        code, size = COMPONENT[component]
        data, stride = self.view(view)
        step = stride or size * width
        if count and offset + step * (count - 1) + size * width > len(data):
            raise ValueError("an accessor reads past its buffer view")
        out = array.array(code)
        if step == size * width:
            out.frombytes(data[offset : offset + step * count])
        else:
            out.frombytes(b"".join(data[offset + i * step : offset + i * step + size * width] for i in range(count)))
        if sys.byteorder == "big":
            out.byteswap()
        return out

    def _read(self, a):
        width, count = WIDTH[a["type"]], a["count"]
        if "bufferView" in a:
            flat = self._raw(a["bufferView"], a.get("byteOffset", 0), a["componentType"], width, count)
        else:
            flat = array.array("f", bytes(4 * width * count))
        if a.get("sparse"):
            sp, flat = a["sparse"], array.array(flat.typecode, flat)
            where = self._raw(sp["indices"]["bufferView"], sp["indices"].get("byteOffset", 0), sp["indices"]["componentType"], 1, sp["count"])
            values = self._raw(sp["values"]["bufferView"], sp["values"].get("byteOffset", 0), a["componentType"], width, sp["count"])
            for i, at in enumerate(where):
                flat[at * width : at * width + width] = values[i * width : i * width + width]
        if a.get("normalized") and a["componentType"] in NORM:
            k = NORM[a["componentType"]]
            flat = [max(v / k, -1.0) for v in flat]
        return flat if width == 1 else list(zip(*[iter(flat)] * width))


def sample(times, values, t, mode, width, spherical):
    """The value of an animation sampler at time t; width is the number of elements of a key, more than 1 for morph weights."""

    def key(i, part=1):
        i = i * 3 + part if mode == "CUBICSPLINE" else i
        chunk = values[i * width : i * width + width]
        return tuple(chunk) if width > 1 or not isinstance(chunk[0], tuple) else chunk[0]

    if t <= times[0]:
        return key(0)
    if t >= times[-1]:
        return key(len(times) - 1)
    i = max(k for k in range(len(times)) if times[k] <= t)
    span = times[i + 1] - times[i]
    f = (t - times[i]) / span if span else 0.0
    if mode == "STEP":
        return key(i)
    a, b = key(i), key(i + 1)
    if mode == "CUBICSPLINE":
        out, into = key(i, 2), key(i + 1, 0)
        f2, f3 = f * f, f * f * f
        return tuple((2 * f3 - 3 * f2 + 1) * a[k] + span * (f3 - 2 * f2 + f) * out[k] + (3 * f2 - 2 * f3) * b[k] + span * (f3 - f2) * into[k] for k in range(len(a)))
    if spherical and sum(x * y for x, y in zip(a, b)) < 0:
        b = tuple(-x for x in b)
    return tuple(x + (y - x) * f for x, y in zip(a, b))


class Scene:
    """The default scene of a glTF, posed at rest or at a time of one of its animations."""

    def __init__(self, g):
        self.g, self.nodes = g, g.items("nodes")
        scenes = g.items("scenes")
        self.roots = scenes[g.doc.get("scene", 0)].get("nodes", []) if scenes else [i for i in range(len(self.nodes)) if not any(i in n.get("children", []) for n in self.nodes)]

    def pose(self, anim=None, t=0.0):
        """World matrices and morph weights by node."""
        change = {}
        for ch in (anim or {}).get("channels", []):
            node, path = ch["target"].get("node"), ch["target"]["path"]
            s = anim["samplers"][ch["sampler"]]
            times, values, mode = self.g.accessor(s["input"]), self.g.accessor(s["output"]), s.get("interpolation", "LINEAR")
            width = len(values) // len(times) // (3 if mode == "CUBICSPLINE" else 1) if path == "weights" else 1
            if node is not None and len(times):
                change[node, path] = sample(times, values, t, mode, width, path == "rotation")
        world, weights, stack = {}, {}, [(r, IDENTITY) for r in self.roots]
        while stack:
            i, parent = stack.pop()
            n = self.nodes[i]
            local = tuple(n["matrix"]) if "matrix" in n else trs(change.get((i, "translation"), n.get("translation", (0, 0, 0))), change.get((i, "rotation"), n.get("rotation", (0, 0, 0, 1))), change.get((i, "scale"), n.get("scale", (1, 1, 1))))
            world[i] = mul(parent, local)
            if "mesh" in n:
                weights[i] = change.get((i, "weights")) or n.get("weights") or self.g.doc["meshes"][n["mesh"]].get("weights")
            stack += [(c, world[i]) for c in n.get("children", [])]
        return world, weights

    def points(self, posed, node, prim, pick=None):
        """World positions of a primitive's vertices (or of the picked ones), morphed and skinned."""
        world, weights = posed
        attrs = prim["attributes"]
        base = self.g.accessor(attrs["POSITION"])
        idx = range(len(base)) if pick is None else pick
        pts = [base[i] for i in idx]
        for w, target in zip(weights.get(node) or [], prim.get("targets") or []):
            if w and "POSITION" in target:
                d = self.g.accessor(target["POSITION"])
                pts = [(p[0] + w * d[i][0], p[1] + w * d[i][1], p[2] + w * d[i][2]) for p, i in zip(pts, idx)]
        n = self.nodes[node]
        if "skin" not in n or "JOINTS_0" not in attrs:
            m = world[node]
            return [point(m, p) for p in pts]
        skin = self.g.doc["skins"][n["skin"]]
        inverse = self.g.accessor(skin["inverseBindMatrices"]) if "inverseBindMatrices" in skin else [IDENTITY] * len(skin["joints"])
        mats = [mul(world.get(j, IDENTITY), ib) for j, ib in zip(skin["joints"], inverse)]
        sets = [(self.g.accessor(attrs["JOINTS_%d" % k]), self.g.accessor(attrs["WEIGHTS_%d" % k])) for k in range(4) if "JOINTS_%d" % k in attrs and "WEIGHTS_%d" % k in attrs]
        out = []
        for p, i in zip(pts, idx):
            x = y = z = total = 0.0
            for joints, wts in sets:
                for j, w in zip(joints[i], wts[i]):
                    if w and j < len(mats):
                        q = point(mats[j], p)
                        x, y, z, total = x + w * q[0], y + w * q[1], z + w * q[2], total + w
            out.append((x / total, y / total, z / total) if total else point(world[node], p))
        return out


def prim_triangles(g, prim, count):
    idx = g.accessor(prim["indices"]) if "indices" in prim else range(count)
    mode = prim.get("mode", 4)
    if mode == 4:
        return list(zip(*[iter(idx)] * 3))
    if mode == 5:
        return [(idx[i], idx[i + 1], idx[i + 2]) if i % 2 == 0 else (idx[i + 1], idx[i], idx[i + 2]) for i in range(len(idx) - 2)]
    if mode == 6:
        return [(idx[0], idx[i], idx[i + 1]) for i in range(1, len(idx) - 1)]
    return []


def gltf_facts(path):
    g = Gltf(path)
    sc = Scene(g)
    rest = sc.pose()
    problems, soup, corners, draws, mats = [], [], [], 0, set()
    parts, bad_weights = [], 0
    for node in rest[0]:
        n = sc.nodes[node]
        if "mesh" not in n:
            continue
        for prim in g.doc["meshes"][n["mesh"]]["primitives"]:
            attrs = prim["attributes"]
            if "POSITION" not in attrs:
                continue
            count = len(g.accessor(attrs["POSITION"]))
            tris = prim_triangles(g, prim, count)
            if not tris:
                continue
            if max(map(max, tris)) >= count:
                problems.append("a triangle names a vertex that does not exist")
                continue
            pts = sc.points(rest, node, prim)
            if not all(map(math.isfinite, itertools.chain.from_iterable(pts))):
                problems.append("vertices that are not finite")
                continue
            draws += 1
            mats.add(prim.get("material"))
            used = {i for t in tris for i in t}
            corners += [pts[i] for i in used]
            soup += [(pts[a], pts[b], pts[c]) for a, b, c in tris]
            parts.append((node, prim, sorted(used)))
            if "skin" in n:
                if "JOINTS_0" not in attrs or "WEIGHTS_0" not in attrs:
                    problems.append("a skinned mesh without joints or weights")
                    continue
                joints = len(g.doc["skins"][n["skin"]]["joints"])
                sets = [(g.accessor(attrs["JOINTS_%d" % k]), g.accessor(attrs["WEIGHTS_%d" % k])) for k in range(4) if "JOINTS_%d" % k in attrs and "WEIGHTS_%d" % k in attrs]
                for i in used:
                    w = [x for _, ws in sets for x in ws[i]]
                    j = [x for js, ws in sets for x, y in zip(js[i], ws[i]) if y]
                    if not all(map(math.isfinite, w)) or min(w) < 0 or abs(sum(w) - 1) > 0.02 or max(j, default=0) >= joints:
                        bad_weights += 1
    if bad_weights:
        problems.append("%d vertices with skin weights that do not sum to 1 or name a missing joint" % bad_weights)
    facts = {
        "triangles": len(soup),
        "vertices": sum(len(p[2]) for p in parts),
        "draw_calls": draws,
        "materials": len(mats - {None}),
        "material_names": [g.doc["materials"][m].get("name", "") for m in sorted(mats - {None})],
        "bones": len({j for s in g.items("skins") for j in s["joints"]}),
        "skins": len(g.items("skins")),
        "images": len(g.items("images")),
        "max_texture": max([max(image_dims(g, im) or (0, 0)) for im in g.items("images")], default=0),
    }
    facts.update(shape_facts(soup, corners))
    facts.update(animation_facts(g, sc, parts, facts.get("max_extent") or 1.0))
    facts["problems"] = problems
    return facts


def image_dims(g, im):
    if "bufferView" in im:
        data = g.view(im["bufferView"])[0]
    elif im.get("uri", "").startswith("data:"):
        data = base64.b64decode(im["uri"].split(",", 1)[1])
    elif im.get("uri"):
        with open(os.path.join(g.base, urllib.parse.unquote(im["uri"])), "rb") as f:
            data = f.read()
    else:
        return None
    if data[:8] == b"\x89PNG\r\n\x1a\n":
        return struct.unpack(">II", data[16:24])
    if data[:2] == b"\xff\xd8":
        i = 2
        while i < len(data) - 9:
            if data[i] != 0xFF:
                i += 1
            elif data[i + 1] in (0xC0, 0xC1, 0xC2):
                return struct.unpack(">HH", data[i + 5 : i + 9])
            else:
                i += 2 + struct.unpack(">H", data[i + 2 : i + 4])[0]
    if data[:4] == b"\xabKTX":
        return struct.unpack("<II", data[20:28])
    return None


def animation_facts(g, sc, parts, extent):
    """For each clip: its length, how far it moves the mesh and how far its last pose is from its first, as shares of the longest side."""
    clips = []
    for a in g.items("animations"):
        times = [t for s in a["samplers"] for t in (lambda x: (min(x), max(x)) if len(x) else (0.0,))(g.accessor(s["input"]))]
        lo, hi = min(times, default=0.0), max(times, default=0.0)
        poses = []
        for k in range(9):
            posed = sc.pose(a, lo + (hi - lo) * k / 8)
            poses.append([p for node, prim, used in parts for p in sc.points(posed, node, prim, used[:: max(1, len(used) // 300)])])
        moved = max((math.dist(p, q) for pose in poses[1:] for p, q in zip(poses[0], pose)), default=0.0)
        gap = max((math.dist(p, q) for p, q in zip(poses[0], poses[-1])), default=0.0)
        clips.append({"name": a.get("name", ""), "seconds": round(hi - lo, 3), "moves": round(moved / extent, 4), "loop_gap": round(gap / extent, 4)})
    return {"animations": len(clips), "moving_animations": sum(c["moves"] > MOVES for c in clips), "animation_names": [c["name"] for c in clips], "clips": clips}


# ---- shape ----


def shape_facts(soup, corners):
    if not corners:
        return {}
    lo = [min(p[k] for p in corners) for k in range(3)]
    hi = [max(p[k] for p in corners) for k in range(3)]
    size = [hi[k] - lo[k] for k in range(3)]
    facts = {"size_x": size[0], "height": size[1], "size_z": size[2], "max_extent": max(size), "min_y": lo[1]}
    ids = weld(soup, max(size) * 1e-5 or 1e-9)
    edges, parent = {}, {}

    def root(i):
        while parent.setdefault(i, i) != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i

    for t in soup:
        a, b, c = (ids[p] for p in t)
        if a == b or b == c or a == c:
            continue
        for u, v in ((a, b), (b, c), (c, a)):
            edges[(u, v) if u < v else (v, u)] = edges.get((u, v) if u < v else (v, u), 0) + (1 if u < v else -1)
        parent[root(a)] = root(b)
        parent[root(b)] = root(c)
    # A closed, consistently wound surface uses every edge as often one way as the other, also where two closed parts touch along an edge.
    open_edges = sum(1 for n in edges.values() if n)
    facts.update({"open_edges": open_edges, "watertight": bool(edges) and not open_edges, "shells": len({root(i) for i in list(parent)})})
    return facts


def weld(soup, tol):
    """Number the distinct positions of a triangle soup, giving positions within about tol of each other the same number."""
    ids, cells = {}, {}
    for t in soup:
        for p in t:
            if p in ids:
                continue
            f = [c / tol for c in p]
            near = [(math.floor(x - 0.5), math.floor(x - 0.5) + 1) for x in f]
            hit = next((cells[c] for c in itertools.product(*near) if c in cells), None)
            if hit is None:
                hit = len(ids)
                cells[tuple(round(x) if round(x) in n else n[0] for x, n in zip(f, near))] = hit
            ids[p] = hit
    return ids


def stl_facts(path):
    with open(path, "rb") as f:
        data = f.read()
    soup = []
    n = struct.unpack_from("<I", data, 80)[0] if len(data) >= 84 else 0
    if len(data) == 84 + 50 * n:
        for i in range(n):
            v = struct.unpack_from("<9f", data, 84 + 50 * i + 12)
            soup.append((v[0:3], v[3:6], v[6:9]))
    else:
        v = [tuple(map(float, m)) for m in re.findall(r"vertex\s+(\S+)\s+(\S+)\s+(\S+)", data.decode("ascii", "replace"))]
        soup = list(zip(*[iter(v)] * 3))
    problems = [] if all(math.isfinite(c) for t in soup for p in t for c in p) else ["vertices that are not finite"]
    facts = {"triangles": len(soup), "materials": 0, "draw_calls": 1, "skins": 0, "animations": 0, "moving_animations": 0, "images": 0, "problems": problems}
    if not problems:
        facts.update(shape_facts(soup, [p for t in soup for p in t]))
    return facts


def step_problem(path):
    """Why a STEP file would not open as a solid, or None: its frame, its references and a solid entity."""
    with open(path, encoding="utf-8", errors="replace") as f:
        text = f.read()
    if not text.lstrip().startswith("ISO-10303-21") or "END-ISO-10303-21" not in text:
        return "not an ISO 10303-21 file"
    body = re.sub(r"'[^']*'", "''", text.split("DATA;", 1)[-1])
    defined, used = set(re.findall(r"(?:^|;)\s*(#\d+)\s*=", body)), set(re.findall(r"#\d+", body))
    if used - defined:
        return "%d references to entities that do not exist" % len(used - defined)
    if not re.search(r"MANIFOLD_SOLID_BREP|FACETED_BREP|BREP_WITH_VOIDS", body):
        return "no solid in the file"
    return None


def step_surfaces(path):
    """What the faces of a STEP file lie on, such as "10 plane, 4 cylindrical": true cylinders are holes that CAD can dimension, many small planes are facets."""
    with open(path, encoding="utf-8", errors="replace") as f:
        kinds = re.findall(r"=\s*(PLANE|CYLINDRICAL_SURFACE|CONICAL_SURFACE|SPHERICAL_SURFACE|TOROIDAL_SURFACE|B_SPLINE_SURFACE\w*)\s*\(", f.read())
    names = {"PLANE": "flat"}
    return ", ".join("%d %s" % (kinds.count(k), names.get(k, k.split("_SURF")[0].replace("_", "-").lower())) for k in sorted(set(kinds))) + " surfaces"


def facts(path):
    """Facts of a .glb, .gltf or .stl, with "error" when it does not load; raises NeedsDecoding for compressed files."""
    ext = os.path.splitext(path)[1].lower()
    try:
        out = stl_facts(path) if ext == ".stl" else gltf_facts(path)
    except NeedsDecoding:
        raise
    except (OSError, ValueError, KeyError, IndexError, TypeError, struct.error) as e:
        return {"error": "does not load: %s: %s" % (type(e).__name__, e)}
    out["file_bytes"] = os.path.getsize(path)
    return out


def engine_problem(f):
    """What stops an engine from using a model, or None: it loads, is not empty, has a size, valid data and skin weights, and its animations, if any, are not all still."""
    if f.get("error"):
        return f["error"]
    if f["problems"]:
        return "; ".join(sorted(set(f["problems"])))
    if not f["triangles"]:
        return "empty: no triangles"
    if not f.get("max_extent"):
        return "no size"
    if f["animations"] and not f["moving_animations"]:
        return "no animation moves the mesh"
    return None


if __name__ == "__main__":
    for name in sys.argv[1:]:
        result = facts(name)
        print(name, json.dumps(result, indent=1), "engine:", engine_problem(result) or "ok")
