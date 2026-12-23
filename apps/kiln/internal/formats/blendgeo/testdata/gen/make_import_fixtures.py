# Writes the files in testdata/import/files (PLY meshes in ASCII and binary, CSV tables, a text file) and builds testdata/import/import_b52.blend, whose objects' Geometry Nodes modifiers read them with Import PLY, Import CSV and Import Text, missing files among them; and import/import_b52.json, the whole geometry Blender evaluates for each. The text is stored as its Hash Value and its length on the object's points.
#
#   timeout 300 Blender -b --factory-startup --python make_import_fixtures.py -- <testdata dir>/import
import os
import struct
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
DIR = os.path.join(OUT, "files")
os.makedirs(DIR, exist_ok=True)


def write(name, data):
    if isinstance(data, str):
        data = data.encode()
    with open(os.path.join(DIR, name), "wb") as f:
        f.write(data)


# A 5 by 4 grid of vertices whose cells are quads, but two split into triangles, with colours, texture coordinates and two other properties.
W, H = 5, 4
verts = [(x * 0.5, y * 0.25, 0.1 * ((x * 7 + y * 3) % 5)) for y in range(H) for x in range(W)]
faces = []
for y in range(H - 1):
    for x in range(W - 1):
        a, b, c, d = y * W + x, y * W + x + 1, (y + 1) * W + x + 1, (y + 1) * W + x
        if (x + y) % 3 == 1:
            faces += [(a, b, c), (a, c, d)]
        else:
            faces.append((a, b, c, d))
lines = ["ply", "format ascii 1.0", "comment kiln fixture", "element vertex %d" % len(verts)]
lines += ["property float %s" % p for p in ("x", "y", "z", "s", "t")]
lines += ["property uchar %s" % p for p in ("red", "green", "blue", "alpha")]
lines += ["property int label", "property double weight", "element face %d" % len(faces), "property list uchar int vertex_indices", "property int tag", "end_header"]
for i, (x, y, z) in enumerate(verts):
    lines.append("%g %g %g %g %g %d %d %d %d %d %g" % (x, y, z, x / 2, y, (i * 37) % 256, (i * 91) % 256, (i * 13) % 256, 255 - i * 9, i - 7, i * 0.125))
for k, f in enumerate(faces):
    lines.append("%d %s %d" % (len(f), " ".join(map(str, f)), k))
write("grid.ply", "\n".join(lines) + "\n")
# The same vertices in binary, with float colours and no faces.
head = "ply\nformat binary_little_endian 1.0\nelement vertex %d\nproperty float x\nproperty float y\nproperty float z\nproperty float red\nproperty float green\nproperty float blue\nend_header\n" % len(verts)
body = b"".join(struct.pack("<6f", x, y, z, (i % 5) / 4, 0.5, 1.0 - i / 20) for i, (x, y, z) in enumerate(verts))
write("points.ply", head.encode() + body)
write("table.csv", "x,y,name,n,flag,gap\n1.5,2,a,3,true,\n-1,0.25,b,4,false,1\n7,-8e-1,\"c,d\",5,1,2\n100,3,e,-6,0,3\n")
write("semi.csv", "a;b;c\n1;2;3\n4;5\n6;7;8;9\n")
write("header.csv", "only,this\n")
write("text.txt", "line one\nzwei ✓ drei\n")

gnlib.reset()


def obj(name):
    me = gnlib.grid_mesh(name)
    ob = gnlib.add_object(name, me)
    return ob, gnlib.Tree(name)


def importer(name, idname, path, **ins):
    ob, t = obj(name)
    n = t.node(idname)
    n.inputs["Path"].default_value = path
    for k, v in ins.items():
        n.inputs[k].default_value = v
    t.link(n.outputs[0], t.gout.inputs[0])
    t.attach(ob)


def text(name, path):
    ob, t = obj(name)
    n = t.node("GeometryNodeImportText")
    n.inputs["Path"].default_value = path
    geo = t.gin.outputs[0]
    for an, node, dt in (("hash", "FunctionNodeHashValue", "STRING"), ("len", "FunctionNodeStringLength", None)):
        h = t.node(node, **({"data_type": dt} if dt else {}))
        t.link(n.outputs[0], h.inputs[0])
        st = t.node("GeometryNodeStoreNamedAttribute", data_type="INT", domain="POINT")
        st.inputs["Name"].default_value = an
        t.link(geo, st.inputs[0])
        t.link(h.outputs[0], st.inputs["Value"])
        geo = st.outputs[0]
    t.link(geo, t.gout.inputs[0])
    t.attach(ob)


# The .blend is saved first, so the // paths resolve beside it.
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "import_b52.blend"))
importer("PLYGrid", "GeometryNodeImportPLY", "//files/grid.ply")
importer("PLYPoints", "GeometryNodeImportPLY", "//files/points.ply")
importer("PLYMissing", "GeometryNodeImportPLY", "//files/missing.ply")
importer("CSVTable", "GeometryNodeImportCSV", "//files/table.csv")
importer("CSVSemicolon", "GeometryNodeImportCSV", "//files/semi.csv", Delimiter=";")
importer("CSVHeader", "GeometryNodeImportCSV", "//files/header.csv")
importer("CSVMissing", "GeometryNodeImportCSV", "//files/missing.csv")
text("Text", "//files/text.txt")
text("TextMissing", "//files/missing.txt")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "import_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "import_b52.json"))
