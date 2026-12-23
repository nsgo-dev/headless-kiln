# Writes internal/scene/sceneimport/blendfields.go, the field of its DNA struct that each animatable number property of every mesh modifier is saved in, found by observation rather than from Blender's source: it adds each modifier to a grid, changes one float or integer property (one element of an array) at a time, saves the file uncompressed and compares the bytes of the modifier's struct before and after, reading the file's own SDNA catalogue. A property that changes more than one field keeps the one of its own number type when there is one, and one that changes none, or several of that type, is left out.
#
#   timeout 1500 Blender -b --factory-startup --disable-autoexec --python make_modifier_fields.py -- <kiln dir>/internal/scene/sceneimport/blendfields.go && gofmt -w <kiln dir>/internal/scene/sceneimport/blendfields.go
import bpy
import os
import re
import struct
import sys
import tempfile

OUT = sys.argv[sys.argv.index("--") + 1]
TMP = os.path.join(tempfile.mkdtemp(), "fields.blend")
FLOATS, INTS = {"float", "double"}, {"char", "uchar", "short", "ushort", "int", "int8_t", "int16_t", "int32_t", "uint8_t", "uint16_t", "uint32_t"}


def parse(path):
    """Returns the file's blocks, as (code, SDNA index, data), and its SDNA structs, type names and type sizes; the file has Blender 5's large block headers."""
    d = open(path, "rb").read()
    assert d[:9] == b"BLENDER17"
    off, blocks = 17, []
    while True:
        code = d[off:off + 4]
        sdna, = struct.unpack_from("<i", d, off + 4)
        length, = struct.unpack_from("<q", d, off + 16)
        off += 32
        if code == b"ENDB":
            break
        blocks.append((code, sdna, d[off:off + length]))
        off += length
    dna = next(b[2] for b in blocks if b[0] == b"DNA1")
    p = 8

    def count():
        nonlocal p
        v, = struct.unpack_from("<i", dna, p)
        p += 4
        return v

    def strings():
        nonlocal p
        out = []
        for _ in range(count()):
            e = dna.index(b"\0", p)
            out.append(dna[p:e].decode())
            p = e + 1
        p = (p + 3) & ~3
        return out

    names = strings()
    p += 4
    types = strings()
    p += 4
    sizes = list(struct.unpack_from("<%dH" % len(types), dna, p))
    p = (p + 2 * len(types) + 3) & ~3
    p += 4
    structs = []
    for _ in range(count()):
        t, nf = struct.unpack_from("<hh", dna, p)
        p += 4
        fields = []
        for _ in range(nf):
            ft, fn = struct.unpack_from("<hh", dna, p)
            p += 4
            fields.append((types[ft], names[fn]))
        structs.append((types[t], fields))
    return blocks, structs, dict(zip(types, sizes))


def layout(name, structs, sizes):
    """Returns (offset, size, field, type) for every top-level field of struct name, a nested struct as one field."""
    fields = dict(structs)[name]
    out, off = [], 0
    for t, n in fields:
        count = 1
        for m in re.findall(r"\[(\d+)\]", n):
            count *= int(m)
        size = 8 if "*" in n or "(" in n else sizes[t]
        out.append((off, size * count, re.sub(r"\[.*", "", n).strip("*()"), t))
        off += size * count
    return out


def modifier():
    """Saves the scene and returns the struct name and bytes of its one modifier, with the file's SDNA."""
    bpy.ops.wm.save_as_mainfile(filepath=TMP, compress=False, copy=True)
    blocks, structs, sizes = parse(TMP)
    names = [s[0] for s in structs]
    found = [(names[b[1]], b[2]) for b in blocks if b[0] == b"DATA" and names[b[1]].endswith("ModifierData")]
    return (found[0] if len(found) == 1 else (None, None)), structs, sizes


bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.ops.mesh.primitive_grid_add(x_subdivisions=4, y_subdivisions=4)
ob = bpy.context.active_object
ob.vertex_groups.new(name="G")

table = {}
for kind in [e.identifier for e in bpy.types.Modifier.bl_rna.properties["type"].enum_items]:
    for m in list(ob.modifiers):
        ob.modifiers.remove(m)
    try:
        md = ob.modifiers.new("M", kind)
    except (RuntimeError, TypeError):
        continue
    if md is None:
        continue
    (sname, _), structs, sizes = modifier()
    if sname is None:
        continue
    lay = layout(sname, structs, sizes)
    props = {}
    for p in md.bl_rna.properties:
        if p.identifier in ("rna_type", "name") or p.is_readonly or not p.is_animatable or p.type not in ("FLOAT", "INT"):
            continue
        if p.array_dimensions[1] > 0:
            continue
        n = p.array_length
        for i in range(n) if n else [None]:
            old = getattr(md, p.identifier)
            cur = old[i] if i is not None else old
            step = 0.37 if p.type == "FLOAT" else 1
            new = cur + step if cur + step <= p.hard_max else cur - step
            (_, before), _, _ = modifier()
            if i is None:
                setattr(md, p.identifier, new)
            else:
                v = list(old)
                v[i] = new
                setattr(md, p.identifier, v)
            (name, after), _, _ = modifier()
            setattr(md, p.identifier, old)
            if name != sname:
                continue
            changed = [(f, t) for o, s, f, t in lay if before[o:o + s] != after[o:o + s]]
            own = FLOATS if p.type == "FLOAT" else INTS
            if len(changed) > 1:
                changed = [c for c in changed if c[1] in own]
            if len(changed) != 1 or changed[0][1] not in FLOATS | INTS:
                continue
            field = changed[0][0]
            if props.setdefault(p.identifier, field) != field:
                props[p.identifier] = None
    props = {k: v for k, v in props.items() if v}
    if props:
        table[sname[:-len("ModifierData")].lower()] = props

with open(OUT, "w") as fp:
    fp.write("// Code generated by internal/formats/blend/testdata/gen/make_modifier_fields.py from Blender 5.2; DO NOT EDIT.\n\npackage sceneimport\n\n")
    fp.write("// modifierFields names, for each kind of mesh modifier (blend.Modifier.Kind), the field of its DNA struct that each of its animatable number properties is saved in, by the property's Python name; an array property's elements are the field's.\n")
    fp.write("var modifierFields = map[string]map[string]string{\n")
    for kind in sorted(table):
        fp.write("\t%s: {%s},\n" % ('"%s"' % kind, ", ".join('"%s": "%s"' % (k, table[kind][k]) for k in sorted(table[kind]))))
    fp.write("}\n")
