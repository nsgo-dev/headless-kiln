# Removes local paths from .blend fixtures, so a committed file never carries the home directory, user name or temporary directory of the machine that wrote it.
#
# Blender stores such paths in fixed-size char fields: the file browser's directory (FileSelectParams.dir, set to $HOME on startup), image and packed-file paths, the render output path, cache directories and library paths. A field also keeps whatever bytes an earlier, longer value left after its terminating NUL. scrub_bytes rewrites every path under /Users/<name>, /home/<name>, C:\Users\<name> and the macOS temporary directory to /home/kiln, C:\kiln or /tmp/, keeping the rest of the path and the field's length, and zeroes the bytes after the NUL in every char field whose name says it holds a name, path, directory or file. Nothing else in the file changes, so a scrubbed fixture reads exactly as before.
#
# Fixture generators call install() once, which scrubs every file Blender saves from then on:
#
#   sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
#   import blendscrub
#   blendscrub.install()
#
# Run as a script it scrubs files in place, keeping their compression, and lists the ones it changed; with no files it scrubs every committed .blend under apps/kiln, and --check only reports, exiting 1 when a file would change:
#
#   python3 blendscrub.py [--check] [file.blend ...]
#
# Blender's bundled Python has no zstd module before 3.14, so there the zstd command does the compression.
import gzip
import os
import re
import shutil
import struct
import subprocess
import sys

NEUTRAL_HOME = b"/home/kiln"

# Each pattern matches the private part of a path; the replacement is never longer than the match.
PATTERNS = [
    (re.compile(rb"/Users/[^/\\\0]+"), NEUTRAL_HOME),
    (re.compile(rb"/home/(?!kiln(?=[/\0]|$))[^/\\\0]+"), NEUTRAL_HOME),
    (re.compile(rb"[A-Za-z]:[\\/]Users[\\/][^/\\\0]+"), b"C:\\kiln"),
    (re.compile(rb"(?:/private)?/var/folders/[^/\0]+/[^/\0]+/[A-Z]/"), b"/tmp/"),
]

# Char fields whose bytes after the NUL are cleared: those named for a name, path, directory or file of at least this many bytes.
FIELD_WORDS = re.compile(r"name|path|dir|file")
FIELD_MIN = 64

ZSTD_MAGIC = b"\x28\xb5\x2f\xfd"
GZIP_MAGIC = b"\x1f\x8b"


def rewrite_paths(data):
    """Rewrites every private path in data, a bytearray, in place: the string from the match to its NUL is replaced and padded with NULs to its old length."""
    hits = []
    for pat, repl in PATTERNS:
        hits += [(m.start(), m.end(), repl) for m in pat.finditer(data)]
    # Right to left, so a rewrite never moves a later match.
    for start, end, repl in sorted(hits, reverse=True):
        if data[start:end] == repl:
            continue
        stop = data.find(b"\0", end)
        if stop < 0:
            stop = len(data)
        new = repl + bytes(data[end:stop])
        data[start:stop] = new + b"\0" * (stop - start - len(new))
    return len(hits)


class DNA:
    """The SDNA catalogue of a decompressed .blend file: struct names, field types and names, type sizes."""

    def __init__(self, data, start, order, ptr):
        q = start

        def word(w):
            nonlocal q
            assert data[q:q + 4] == w, (w, data[q:q + 4])
            q += 4

        def count():
            nonlocal q
            (n,) = struct.unpack(order + "i", data[q:q + 4])
            q += 4
            return n

        def strings(n):
            nonlocal q
            out = []
            for _ in range(n):
                e = data.index(b"\0", q)
                out.append(data[q:e].decode("latin-1"))
                q = e + 1
            return out

        def align():
            nonlocal q
            q = start + ((q - start + 3) & ~3)

        word(b"SDNA")
        word(b"NAME")
        self.names = strings(count())
        align()
        word(b"TYPE")
        self.types = strings(count())
        align()
        word(b"TLEN")
        n = len(self.types)
        self.tlen = struct.unpack(order + "%dh" % n, data[q:q + 2 * n])
        q += 2 * n
        align()
        word(b"STRC")
        self.structs = []
        self.struct_of = {}
        for i in range(count()):
            t, nf = struct.unpack(order + "hh", data[q:q + 4])
            q += 4
            fields = struct.unpack(order + "%dh" % (2 * nf), data[q:q + 4 * nf])
            q += 4 * nf
            self.structs.append((t, list(zip(fields[0::2], fields[1::2]))))
            self.struct_of[t] = i
        self.ptr = ptr
        self._layouts = {}

    def layout(self, si):
        """The char fields of struct si, nested structs included, as (offset, row size, rows, field name) at struct offsets, and the struct's size."""
        if si in self._layouts:
            return self._layouts[si]
        t, fields = self.structs[si]
        out = []
        off = 0
        for ft, fn in fields:
            name = self.names[fn]
            dims = [int(x) for x in re.findall(r"\[(\d+)\]", name)]
            n = 1
            for d in dims:
                n *= d
            if name.startswith("*") or name.startswith("(*"):
                off += self.ptr * n
                continue
            size = self.tlen[ft]
            if ft in self.struct_of:
                inner, isize = self.layout(self.struct_of[ft])
                for k in range(n):
                    out += [(off + k * isize + o, rs, rows, fname) for o, rs, rows, fname in inner]
            elif self.types[ft] == "char" and dims and n >= FIELD_MIN:
                base = name.split("[", 1)[0]
                if FIELD_WORDS.search(base.lower()):
                    out.append((off, dims[-1], n // dims[-1], base))
            off += size * n
        self._layouts[si] = (out, self.tlen[t])
        return self._layouts[si]


def blocks(data):
    """Yields (code, sdna, data offset, length, count) for each block of a decompressed .blend file, and the byte order and pointer size."""
    if data[7:9] == b"17" and data[9:12] == b"-01":
        # Blender 5.0 and later: a 17-byte header, 8-byte pointers, little endian and 32-byte block headers.
        order, ptr, p, large = "<", 8, 17, True
    else:
        assert data[:7] == b"BLENDER", data[:12]
        ptr = 8 if data[7:8] == b"-" else 4
        order = "<" if data[8:9] == b"v" else ">"
        p, large = 12, False
    out = []
    while p < len(data):
        code = bytes(data[p:p + 4])
        if large:
            sdna, _, length, nr = struct.unpack(order + "iQqq", data[p + 4:p + 32])
            p += 32
        else:
            length, = struct.unpack(order + "i", data[p + 4:p + 8])
            sdna, nr = struct.unpack(order + "ii", data[p + 8 + ptr:p + 16 + ptr])
            p += 16 + ptr
        out.append((code, sdna, p, length, nr))
        if code == b"ENDB":
            break
        p += length
    return out, order, ptr


def clear_residue(data):
    """Zeroes the bytes after the NUL in the name, path, directory and file char fields of every struct block, in place; returns how many fields changed."""
    bl, order, ptr = blocks(data)
    dna_block = next(b for b in bl if b[0] == b"DNA1")
    dna = DNA(data, dna_block[2], order, ptr)
    changed = 0
    for code, sdna, start, length, nr in bl:
        if code in (b"DNA1", b"ENDB", b"TEST", b"REND") or sdna <= 0 or sdna >= len(dna.structs):
            continue
        fields, size = dna.layout(sdna)
        if not fields or size <= 0 or nr * size > length:
            continue
        for k in range(nr):
            base = start + k * size
            for off, rs, rows, _ in fields:
                for r in range(rows):
                    a = base + off + r * rs
                    e = data.find(b"\0", a, a + rs)
                    if e >= 0 and any(data[e:a + rs]):
                        data[e:a + rs] = bytes(a + rs - e)
                        changed += 1
    return changed


def scrub_bytes(raw):
    """Returns a decompressed .blend file's bytes with its private paths rewritten and its path fields' residue cleared."""
    data = bytearray(raw)
    rewrite_paths(data)
    clear_residue(data)
    return bytes(data)


def _zstd(args, data):
    exe = shutil.which("zstd") or next((p for p in ("/opt/homebrew/bin/zstd", "/usr/local/bin/zstd", "/usr/bin/zstd") if os.path.exists(p)), None)
    if exe is None:
        raise RuntimeError("blendscrub: no zstd module or command to (de)compress with")
    return subprocess.run([exe, "-q"] + args, input=data, capture_output=True, check=True).stdout


def decompress(raw):
    """Returns the file's bytes decompressed and the codec it used: "zstd", "gzip" or ""."""
    if raw[:4] == ZSTD_MAGIC:
        try:
            from compression import zstd
            return zstd.decompress(raw), "zstd"
        except ImportError:
            return _zstd(["-dc"], raw), "zstd"
    if raw[:2] == GZIP_MAGIC:
        return gzip.decompress(raw), "gzip"
    return raw, ""


def compress(data, codec):
    if codec == "zstd":
        try:
            from compression import zstd
            return zstd.compress(data)
        except ImportError:
            return _zstd(["-c", "-3"], data)
    if codec == "gzip":
        return gzip.compress(data, mtime=0)
    return data


def scrub_file(path, check=False):
    """Scrubs a .blend file in place, keeping its compression; returns whether it changed (or, with check, would change)."""
    with open(path, "rb") as f:
        raw = f.read()
    data, codec = decompress(raw)
    clean = scrub_bytes(data)
    if clean == data:
        return False
    if not check:
        with open(path, "wb") as f:
            f.write(compress(clean, codec))
    return True


def install():
    """Scrubs every file Blender saves after this call: generators call it once before saving fixtures."""
    import bpy

    # Persistent, so loading the factory startup file, as generators do between scenes, keeps it.
    @bpy.app.handlers.persistent
    def scrub_saved(*args):
        path = args[0] if args and isinstance(args[0], str) and args[0] else bpy.data.filepath
        scrub_file(path)

    bpy.app.handlers.save_post.append(scrub_saved)


def committed_blends():
    root = os.path.abspath(__file__).rsplit("/internal/", 1)[0]
    out = subprocess.run(["git", "-C", root, "ls-files", "-z", "--", "*.blend"], capture_output=True, check=True).stdout
    return [os.path.join(root, p) for p in out.decode().split("\0") if p]


def main(argv):
    check = "--check" in argv
    files = [a for a in argv if a != "--check"] or committed_blends()
    changed = [p for p in files if scrub_file(p, check)]
    for p in changed:
        print(p)
    return 1 if check and changed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
