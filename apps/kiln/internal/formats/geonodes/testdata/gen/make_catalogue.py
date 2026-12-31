"""Writes ../../nodes.json, the catalogue of node types a *.geonodes.yaml file can name, from what Blender's Python API and a file Blender saves show of them.

Run: Blender -b --factory-startup --python make_catalogue.py -- <scratch directory>

Each node type is one line: its idname and label; its sockets with identifier, name, socket type, default value, whether an input takes several links, the items of a menu and the settings the socket is available under; and its settings by their Python names, each with the stored field it is kept in, found by saving a node with the setting changed and comparing it with a node as created, so a graph written by hand stores what Blender would.
"""

import itertools
import json
import os
import re
import struct
import sys

import bpy

scratch = sys.argv[sys.argv.index("--") + 1]
here = os.path.dirname(os.path.abspath(__file__))

SCALARS = {"char": "b", "uchar": "B", "int8_t": "b", "uint8_t": "B", "bool": "B", "short": "h", "ushort": "H", "int16_t": "h", "uint16_t": "H", "int": "i", "int32_t": "i", "uint32_t": "I", "float": "f", "double": "d", "int64_t": "q", "uint64_t": "Q"}


class File:
    """The blocks of an uncompressed .blend with a large header, read through the struct catalogue it carries."""

    def __init__(self, path):
        with open(path, "rb") as f:
            self.d = f.read()
        assert self.d[:7] == b"BLENDER" and self.d[12:13] == b"v", self.d[:20]
        p = int(self.d[7:9])
        self.blocks = []
        owner = 0
        while True:
            code, sdna, old, length, count = struct.unpack_from("<4siQqq", self.d, p)
            if code == b"ENDB":
                break
            if code[2:] == b"\0\0" and code[0]:
                owner = old
            self.blocks.append((code, sdna, old, p + 32, length, owner))
            p += 32 + length
        dna = [b for b in self.blocks if b[0] == b"DNA1"][0]
        self.sdna(self.d[dna[3]:dna[3] + dna[4]])
        self.at = {(b[5], b[2]): b for b in self.blocks}

    def sdna(self, d):
        p = 8

        def strings():
            nonlocal p
            n, = struct.unpack_from("<i", d, p)
            p += 4
            out = []
            for _ in range(n):
                e = d.index(b"\0", p)
                out.append(d[p:e].decode())
                p = e + 1
            p = (p + 3) & ~3
            return out

        names = strings()
        p += 4
        types = strings()
        p += 4
        sizes = struct.unpack_from("<%dH" % len(types), d, p)
        p = (p + 2 * len(types) + 3) & ~3
        p += 4
        n, = struct.unpack_from("<i", d, p)
        p += 4
        self.structs = []
        for _ in range(n):
            t, nf = struct.unpack_from("<hh", d, p)
            p += 4
            fields, off = [], 0
            for _ in range(nf):
                ft, fn = struct.unpack_from("<hh", d, p)
                p += 4
                decl = names[fn]
                dims = [int(x) for x in re.findall(r"\[(\d+)\]", decl)]
                cnt = 1
                for x in dims:
                    cnt *= x
                ptr = decl.startswith(("*", "(*"))
                size = (8 if ptr else sizes[ft]) * cnt
                fields.append((types[ft], re.sub(r"[*()]|\[\d+\]", "", decl), off, ptr, cnt))
                off += size
            self.structs.append((types[t], sizes[t], fields))
        self.byname = {s[0]: s for s in self.structs}

    def scalars(self, name, off, prefix=""):
        """Every plain number under struct name at off, by dotted field name."""
        out = {}
        for ft, fn, fo, ptr, cnt in self.byname[name][2]:
            if ptr or fn.startswith("_pad"):
                continue
            if ft in SCALARS:
                v = struct.unpack_from("<%d%s" % (cnt, SCALARS[ft]), self.d, off + fo)
                if ft == "char" and cnt > 1:
                    v = (self.d[off + fo:off + fo + cnt].split(b"\0")[0].decode("latin1"),)
                out[prefix + fn] = (ft, cnt, list(v))
            elif ft in self.byname and cnt == 1:
                out.update(self.scalars(ft, off + fo, prefix + fn + "."))
        return out

    def pointer(self, name, off, field):
        for ft, fn, fo, ptr, cnt in self.byname[name][2]:
            if fn == field and ptr:
                return struct.unpack_from("<Q", self.d, off + fo)[0]
        return 0

    def nodes(self):
        """The stored numbers of each node by the node's name: its own fields, and those of its storage under storage."""
        out = {}
        skip = {"flag", "identifier", "ui_order", "width", "height", "offsetx", "offsety"}
        for code, sdna, old, off, length, owner in self.blocks:
            if code != b"DATA" or self.structs[sdna][0] != "bNode":
                continue
            v = {k: x for k, x in self.scalars("bNode", off).items() if k in ("custom1", "custom2", "custom3", "custom4") or k not in skip and k.startswith("custom")}
            st = self.at.get((owner, self.pointer("bNode", off, "storage")))
            sname = None
            if st:
                sname = self.structs[st[1]][0]
                v.update({"storage." + k: x for k, x in self.scalars(sname, st[3]).items()})
            name = self.d[off:off + length]
            nm = [f for f in self.byname["bNode"][2] if f[1] == "name"][0]
            name = self.d[off + nm[2]:off + nm[2] + nm[4]].split(b"\0")[0].decode()
            ins = {}
            for which in ("inputs", "outputs"):
                lb = [f for f in self.byname["bNode"][2] if f[1] == which][0]
                p = struct.unpack_from("<Q", self.d, off + lb[2])[0]
                while p:
                    b = self.at[(owner, p)]
                    idf = [f for f in self.byname["bNodeSocket"][2] if f[1] == "identifier"][0]
                    ident = self.d[b[3] + idf[2]:b[3] + idf[2] + idf[4]].split(b"\0")[0].decode()
                    dv = self.at.get((owner, self.pointer("bNodeSocket", b[3], "default_value")))
                    if dv:
                        ins[(which, ident)] = self.scalars(self.structs[dv[1]][0], dv[3]).get("value")
                    p = self.pointer("bNodeSocket", b[3], "next")
            out[name] = (sname, v, ins)
        return out


bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
probe = bpy.data.node_groups.new("probe", "GeometryNodeTree")
common = {p.identifier for p in bpy.types.Node.bl_rna.properties}
idnames = []
for name in sorted(dir(bpy.types)):
    if not name.startswith(("GeometryNode", "FunctionNode", "ShaderNode", "Node")):
        continue
    try:
        n = probe.nodes.new(name)
    except Exception:
        continue
    if n.bl_idname == name:
        idnames.append(name)
    probe.nodes.remove(n)

store = bpy.data.node_groups.new("store", "GeometryNodeTree")
wanted = {}
made = 0


def make(idname, prop=None, value=None, sock=None, context=None):
    """Adds a node to the saved tree with one setting, or one input's menu, set, after the settings of context it needs, and returns its name."""
    global made
    n = store.nodes.new(idname)
    for k, v in (context or {}).items():
        setattr(n, k, v)
    made += 1
    n.name = "k%d" % made
    if prop:
        setattr(n, prop, value)
    if sock:
        n.inputs[sock].default_value = value
    return n.name


def plain(v):
    if hasattr(v, "__len__") and not isinstance(v, str):
        return [plain(x) for x in v]
    if isinstance(v, float):
        return float("%.7g" % v)
    return v


def menu_items(sock):
    """The identifiers a menu input takes, which Blender lists when it refuses another."""
    try:
        sock.default_value = "\x01"
    except TypeError as e:
        m = re.search(r"not found in \((.*)\)", str(e))
        return re.findall(r"'([^']*)'", m.group(1)) if m else []
    return []


def choices_of(idname, prop, others):
    """Each value enum prop of node type idname takes with the setting it needs, none for the values a new node takes: which values it takes can depend on another setting, such as Compare's operations on its data type."""
    found = {}
    for context in [{}] + [{k: v} for k, vs in others.items() for v in vs]:
        n = probe.nodes.new(idname)
        try:
            for k, v in context.items():
                setattr(n, k, v)
            setattr(n, prop, "\x01")
        except TypeError as e:
            m = re.search(r'enum "\x01" not found in \((.*)\)', str(e))
            for v in re.findall(r"'([^']*)'", m.group(1)) if m else []:
                found.setdefault(v, context)
        probe.nodes.remove(n)
    return found


def static_enums(n):
    return {p.identifier: [it.identifier for it in p.enum_items] for p in n.bl_rna.properties if p.identifier not in common and p.type == "ENUM" and not p.is_enum_flag and not p.is_readonly}


def socket(s, which):
    r = {"id": s.identifier, "name": s.name, "type": s.bl_idname}
    if which == "inputs" and s.is_multi_input:
        r["multi"] = True
    d = getattr(s, "default_value", None)
    if isinstance(d, (int, float, str, bool)) or hasattr(d, "__len__"):
        d = plain(d)
        if d not in (0, False, "", [0.0, 0.0, 0.0], [0, 0, 0]):
            r["default"] = d
    return r


def when(names, props, combos, shown):
    """The settings the combinations shown out of combos share: for each setting that matters, the values that give them, or, when those depend on each other, a list of such groups; None when every combination gives them."""
    if len(shown) == len(combos):
        return None
    valid = set(combos)
    depends = []
    for k in range(len(names)):
        for c in combos:
            if any(c[:k] + (v,) + c[k + 1:] in valid and (c[:k] + (v,) + c[k + 1:] in shown) != (c in shown) for v in props[names[k]]):
                depends.append(k)
                break
    table = sorted({tuple(c[k] for k in depends) for c in shown}, key=lambda t: [props[names[k]].index(v) for k, v in zip(depends, t)])

    def product(ks, ts):
        """The values of each setting of ks in ts, when ts are every combination of them that is valid."""
        cols = [[v for v in props[names[k]] if any(t[j] == v for t in ts)] for j, k in enumerate(ks)]
        size = 1
        for x in cols:
            size *= len(x)
        return {names[k]: x for k, x in zip(ks, cols)} if size == len(ts) else None

    whole = product(depends, table)
    if whole is not None:
        return [whole]
    by = {}
    for t in table:
        by.setdefault(t[-1], []).append(t[:-1])
    groups = {}
    for v, ts in by.items():
        groups.setdefault(tuple(sorted(ts, key=str)), []).append(v)
    out = []
    for ts, vs in groups.items():
        g = product(depends[:-1], ts)
        if g is not None:
            out.append({**g, names[depends[-1]]: vs})
        else:
            out += [{**{names[k]: [v] for k, v in zip(depends, t)}, names[depends[-1]]: vs} for t in ts]
    return out


def sockets(n, props):
    """The input and output sockets of n over every combination of its settings: a socket is listed once for each type the settings give it, with the settings it is available under."""
    names = list(props)
    combos = []
    found = {"inputs": [], "outputs": []}
    shown = {}
    for c in itertools.product(*[props[p] for p in names]):
        try:
            for p, v in list(zip(names, c)) * 2:
                setattr(n, p, v)
        except TypeError:
            # The settings do not go together, such as Compare's Brighter with numbers.
            continue
        combos.append(c)
        for w in found:
            for s in getattr(n, w):
                if s.bl_idname == "NodeSocketVirtual":
                    continue
                key = (w, s.identifier, s.bl_idname)
                if key not in shown:
                    shown[key] = set()
                    # After the entries of the same socket with other types, else in the node's order.
                    at = max([i + 1 for i, r in enumerate(found[w]) if r["id"] == s.identifier], default=len(found[w]))
                    found[w].insert(at, socket(s, w))
                if s.enabled:
                    shown[key].add(c)
    for w in found:
        for r in found[w]:
            sh = shown[(w, r["id"], r["type"])]
            if not sh:
                r["never"] = True
                continue
            g = when(names, props, combos, sh)
            if g:
                r["when"] = g
        # A socket that is never available under one type but is under another needs only that one.
        live = {r["id"] for r in found[w] if "never" not in r}
        found[w] = [r for r in found[w] if "never" not in r or r["id"] not in live]
    return found["inputs"], found["outputs"]


catalogue = []
for idname in idnames:
    n = probe.nodes.new(idname)
    rec = {"id": idname, "label": n.bl_label}
    base = make(idname)
    props, choices = [], {}
    for p in n.bl_rna.properties:
        if p.identifier in common or p.is_readonly or p.type in ("POINTER", "COLLECTION") or p.identifier.startswith(("active_", "show_")) or p.identifier in ("inspection_index", "is_active_output", "warning_propagation"):
            continue
        cur = getattr(n, p.identifier)
        e = {"name": p.identifier, "type": p.type.lower(), "default": plain(cur)}
        saves = []
        if p.type == "ENUM" and p.is_enum_flag:
            names = [it.identifier for it in p.enum_items]
            e["type"], e["default"] = "flags", [v for v in names if v in cur]
            saves = [(v, make(idname, p.identifier, {v}), base) for v in names]
        elif p.type == "ENUM":
            enums = static_enums(n)
            vals = choices_of(idname, p.identifier, {k: v for k, v in enums.items() if k != p.identifier})
            if len(vals) < 2:
                continue
            choices[p.identifier] = list(vals)
            saves = [(v, make(idname, p.identifier, v, context=c), make(idname, context=c)) for v, c in vals.items()]
        elif p.type == "BOOLEAN" and not p.is_array:
            choices[p.identifier] = [False, True]
            saves = [(v, make(idname, p.identifier, v), base) for v in (False, True)]
        else:
            dim = len(cur) if getattr(p, "is_array", False) else 0
            if dim:
                v = [(3 + i) / 8 if isinstance(cur[0], float) else 3 + i for i in range(dim)]
            elif p.type == "STRING":
                v = "qz"
            elif p.type == "INT":
                v = min(max(p.hard_min, 7), p.hard_max)
            else:
                v = 0.375
            saves = [(v, make(idname, p.identifier, v), base)]
        props.append(e)
        wanted.setdefault(idname, []).append((e, saves))
    ins, outs = sockets(n, choices)
    probe.nodes.remove(n)
    n = probe.nodes.new(idname)
    for s in ins:
        if s["type"] == "NodeSocketMenu" and s["id"] in n.inputs and n.inputs[s["id"]].bl_idname == s["type"]:
            s["menu"] = [(it, make(idname, None, it, s["id"])) for it in menu_items(n.inputs[s["id"]])]
    rec["base"] = base
    rec["props"], rec["in"], rec["out"] = props, ins, outs
    catalogue.append(rec)
    probe.nodes.remove(n)

# A node tree is saved only when something uses it.
store.use_fake_user = True
path = os.path.join(scratch, "catalogue.blend")
bpy.ops.wm.save_as_mainfile(filepath=path, compress=False)
stored = File(path).nodes()

lines = []
for rec in catalogue:
    idname = rec["id"]
    sname, base, socks = stored[rec.pop("base")]
    if sname:
        rec["storage"] = sname
    for e, saves in wanted.get(idname, []):
        fields = set()
        for v, name, ref in saves:
            st, was = stored[name][1], stored[ref][1]
            fields |= {k for k in st if st[k] != was.get(k)}
        if len(fields) > 1:
            # Changing one setting can change another with it.
            fields = {k for k in fields if k.split(".")[-1] == e["name"]}
        fields = sorted(fields)
        if len(fields) != 1:
            e["field"] = None
            print("UNSTORED", idname, e["name"], fields)
            continue
        k = fields[0]
        e["field"], e["ctype"] = k, base[k][0]
        if base[k][1] > 1:
            e["count"] = base[k][1]
        if e["type"] in ("enum", "flags", "boolean"):
            got = [(v, stored[name][1][k][2][0]) for v, name, _ in saves]
            if e["type"] != "boolean":
                e["values"] = got
            else:
                e["off"], e["on"] = got[0][1], got[1][1]
    rec["props"] = [e for e in rec["props"] if e.get("field")]
    # What a new node stores beside its settings' fields, where it is not zero.
    kept = {e["field"] for e in rec["props"]}
    zero = {k: [v[0]] + (v[2] if len(v[2]) == 1 else [v[2]]) for k, v in base.items() if k not in kept and any(x not in (0, 0.0, "") for x in v[2]) and not k.startswith(("storage.base.", "storage.tex_mapping", "storage.color_mapping"))}
    if zero:
        rec["fields"] = {k: v for k, v in sorted(zero.items())}
    for s in rec["in"]:
        if "menu" in s:
            s["menu"] = [(it, stored[name][2][("inputs", s["id"])][2][0]) for it, name in s["menu"]]
    for k in ("props", "in", "out"):
        if not rec[k]:
            del rec[k]
    lines.append(json.dumps(rec, separators=(",", ":"), ensure_ascii=False))
with open(os.path.join(here, "..", "..", "nodes.json"), "w", encoding="utf-8") as f:
    f.write("[\n" + ",\n".join(lines) + "\n]\n")
print("nodes", len(lines))
