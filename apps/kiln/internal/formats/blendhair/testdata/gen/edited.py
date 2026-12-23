# Marks particle systems of an uncompressed .blend as edited in Particle Edit mode, ParticleSystem.flag bit 0x800, which make_hair.py needs because Blender in the background cannot run the comb brush that sets it: without it Blender regrows the hair from its distribution on load and ignores the hair keys the file stores, with it Blender draws the stored keys. The bit was found by flipping each bit of the flag in a saved file and reloading it; the file layout is the one kiln's blend package reads.
import struct

EDITED = 0x800


def mark_edited(path, names):
    data = bytearray(open(path, "rb").read())
    assert data[:7] == b"BLENDER" and data[7:9].isdigit(), "expected a Blender 5 file header"
    off = int(data[7:9])
    blocks = []
    while off < len(data):
        code = bytes(data[off:off + 4])
        sdna, = struct.unpack_from("<i", data, off + 4)
        length, count = struct.unpack_from("<QQ", data, off + 16)
        blocks.append((code, sdna, off + 32, length, count))
        off += 32 + length
        if code == b"ENDB":
            break
    dna = next(b for b in blocks if b[0] == b"DNA1")
    base = dna[2]
    p = base + 8

    def strings():
        nonlocal p
        n, = struct.unpack_from("<i", data, p)
        p += 4
        out = []
        for _ in range(n):
            e = data.index(0, p)
            out.append(data[p:e].decode())
            p = e + 1
        p = base + ((p - base + 3) & ~3)
        return out

    names_ = strings()
    p += 4
    types = strings()
    p += 4
    sizes = struct.unpack_from("<%dH" % len(types), data, p)
    p += 2 * len(types)
    p = base + ((p - base + 3) & ~3)
    p += 4
    nstructs, = struct.unpack_from("<i", data, p)
    p += 4
    layout = {}
    for i in range(nstructs):
        t, nf = struct.unpack_from("<hh", data, p)
        p += 4
        fields, at = {}, 0
        for _ in range(nf):
            ft, fn = struct.unpack_from("<hh", data, p)
            p += 4
            decl = names_[fn]
            size = 8 if decl.startswith("*") or decl.startswith("(*") else sizes[ft]
            for dim in decl.replace("]", "[").split("[")[1::2]:
                size *= int(dim)
            fields[decl.split("[")[0].lstrip("*(")] = at
            at += size
        layout[i] = (types[t], fields)
    index = next(i for i, (n, _) in layout.items() if n == "ParticleSystem")
    fields = layout[index][1]
    marked = []
    for code, sdna, start, length, count in blocks:
        if sdna != index:
            continue
        name = bytes(data[start + fields["name"]:start + fields["name"] + 64]).split(b"\0")[0].decode()
        if name in names:
            at = start + fields["flag"]
            flag, = struct.unpack_from("<i", data, at)
            struct.pack_into("<i", data, at, flag | EDITED)
            marked.append(name)
    open(path, "wb").write(data)
    return marked
