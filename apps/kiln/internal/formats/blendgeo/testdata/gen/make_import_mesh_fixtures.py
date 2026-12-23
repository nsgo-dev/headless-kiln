# Writes the OBJ and STL files in testdata/import/files and builds testdata/import/obj_b52.blend, whose objects' Geometry Nodes modifiers read with Import OBJ an OBJ file of n-gons, materials, texture coordinates and normals, and one of n-gons in groups and smoothing groups whose objects share vertices, and import/import_mesh_b52.blend, whose objects read triangle-only OBJ and STL files with Import OBJ and Import STL, missing files among them; and a .json beside each, the whole geometry Blender evaluates for each object.
#
#   timeout 300 Blender -b --factory-startup --python make_import_mesh_fixtures.py -- <testdata dir>/import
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


# Two objects with texture coordinates and normals, smooth, of two materials: a strip of two quads and a triangle, and a pentagon.
write("shapes.mtl", "newmtl Red\nKd 0.8 0.1 0.1\nnewmtl Blue\nKd 0.1 0.2 0.9\n")
write("shapes.obj", """mtllib shapes.mtl
o Strip
v 0 0 0
v 1 0 0.1
v 2 0 0
v 0 1 0.2
v 1 1 0
v 2 1 0.3
v 1 2 0.1
vt 0 0
vt 0.5 0
vt 1 0
vt 0 0.5
vt 0.5 0.5
vt 1 0.5
vt 0.5 1
vn 0 0 1
vn 0 0.6 0.8
s 1
usemtl Red
f 1/1/1 2/2/1 5/5/2 4/4/2
f 2/2/1 3/3/1 6/6/2 5/5/2
usemtl Blue
f 4/4/2 5/5/2 7/7/1
o Penta
v 4 0 0
v 5 0.5 0
v 4.8 1.5 0.2
v 3.6 1.6 0
v 3.2 0.6 0.1
vt 0.1 0.1
vt 0.9 0.2
vt 0.8 0.9
vt 0.3 0.95
vt 0 0.4
vn 0 0 1
s off
usemtl Blue
f 8/8/3 9/9/3 10/10/3 11/11/3 12/12/3
""")
# Two objects without normals or texture coordinates, of n-gons in two g groups and alternating materials, smooth only in smoothing groups: the first leaves a vertex unused, and the second uses some of the first's vertices and its own out of the order the file lists them.
write("topology.obj", """mtllib shapes.mtl
o First
v 0 0 0
v 1 0 0
v 1 1 0.2
v 0 1 0
v 2 0 0.1
v 2 1 0
v 9 9 9
g top
s 1
usemtl Blue
f 1 2 3 4
usemtl Red
f 2 5 6 3
g bottom
usemtl Blue
f 4 3 6
o Second
v 3 0 0
v 3 1 0.3
v 4 0.5 0
s off
f 9 6 5 8 10
s 2
f 8 5 2
""")
# Triangles only, without a material library, texture coordinates or normals, sharing their vertices, and without an o statement; each face brings its new vertices in the order of the v statements, so the vertex order Blender keeps is the one they are first used in.
write("plain.obj", """v 0 0 0
v 1 0 0
v 0 1 0
v 0 0 1
f 1 2 3
f 1 4 2
f 2 4 3
f 1 3 4
""")
# A tetrahedron's four facets, each corner written again, in ASCII and binary.
tet = [((0, 0, 0), (0, 1, 0), (1, 0, 0)), ((0, 0, 0), (1, 0, 0), (0, 0, 1)), ((1, 0, 0), (0, 1, 0), (0, 0, 1)), ((0, 0, 0), (0, 0, 1), (0, 1, 0)), ((1, 0, 0), (0.5, 0.5, -0.25), (0, 1, 0))]
lines = ["solid tet"]
for tri in tet:
    lines += ["facet normal 0 0 0", "outer loop"] + ["vertex %g %g %g" % v for v in tri] + ["endloop", "endfacet"]
write("tet.stl", "\n".join(lines + ["endsolid tet"]) + "\n")
body = b"".join(struct.pack("<12fH", 0, 0, 0, *[c for v in tri for c in v], 0) for tri in tet)
write("tet_binary.stl", b"kiln fixture".ljust(80, b"\0") + struct.pack("<I", len(tet)) + body)

gnlib.reset()


def importer(name, idname, path):
    ob = gnlib.add_object(name, gnlib.grid_mesh(name))
    t = gnlib.Tree(name)
    n = t.node(idname)
    n.inputs["Path"].default_value = path
    t.link(n.outputs[0], t.gout.inputs[0])
    t.attach(ob)


# Each .blend is saved first, so the // paths resolve beside it. obj_b52 holds the files with n-gons.
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "obj_b52.blend"))
importer("OBJShapes", "GeometryNodeImportOBJ", "//files/shapes.obj")
importer("OBJTopology", "GeometryNodeImportOBJ", "//files/topology.obj")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "obj_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "obj_b52.json"))

gnlib.reset()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "import_mesh_b52.blend"))
importer("OBJPlain", "GeometryNodeImportOBJ", "//files/plain.obj")
importer("OBJMissing", "GeometryNodeImportOBJ", "//files/missing.obj")
importer("STLText", "GeometryNodeImportSTL", "//files/tet.stl")
importer("STLBinary", "GeometryNodeImportSTL", "//files/tet_binary.stl")
importer("STLMissing", "GeometryNodeImportSTL", "//files/missing.stl")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "import_mesh_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "import_mesh_b52.json"))
