# Builds testdata/meshdata_b52.blend, cubes whose mesh data is animated, saved at frame 7, and meshdata_b52.json: under "frames", by frame, 0 and 7, each cube's vertex positions as Blender evaluates them, in world space, Z up, and under "weights" the morph weights Blender's glTF exporter writes for each mesh. Keyed has a shape key Up, lifting its top face by 1, whose value is keyed 0.2 at frame 0 and 1 at frame 10; KeyedMod is Keyed under a Triangulate modifier, which the exporter applies with the keys mixed in; CoKeyed's mesh action keys a vertex's height, 0.7 at frame 0 and 1.5 at frame 10, as AnimAll does. The script checks that Blender's export draws each cube at frame 0, its static mesh with the written weights applied, not as the file saves it.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_meshdata_fixtures.py -- <testdata dir>
import bpy
import json
import os
import struct
import sys
import tempfile

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def cube(name, x):
    """A unit cube object named name at x."""
    bpy.ops.mesh.primitive_cube_add(size=1, location=(x, 0, 0))
    o = bpy.context.object
    o.name = o.data.name = name
    return o


def lift(o):
    """Gives o's mesh a shape key Up that lifts its top face by 1, its value keyed 0.2 at frame 0 and 1 at frame 10."""
    o.shape_key_add(name="Basis")
    k = o.shape_key_add(name="Up")
    for i, v in enumerate(o.data.vertices):
        if v.co.z > 0:
            k.data[i].co.z += 1
    for f, v in ((0, 0.2), (10, 1)):
        k.value = v
        k.keyframe_insert("value", frame=f)


keyed = cube("Keyed", 0)
lift(keyed)
keyed_mod = cube("KeyedMod", 3)
lift(keyed_mod)
keyed_mod.modifiers.new("Triangulate", "TRIANGULATE")
co_keyed = cube("CoKeyed", 6)
top = next(v for v in co_keyed.data.vertices if v.co.x > 0 and v.co.y > 0 and v.co.z > 0)
for f, z in ((0, 0.7), (10, 1.5)):
    top.co.z = z
    top.keyframe_insert("co", frame=f)
objects = [keyed, keyed_mod, co_keyed]

out = {"frames": {}}
for f in (0, 7):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    out["frames"][str(f)] = {}
    for o in objects:
        e = o.evaluated_get(dg)
        m = e.to_mesh()
        out["frames"][str(f)][o.name] = [list(e.matrix_world @ v.co) for v in m.vertices]
        e.to_mesh_clear()
scene.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "meshdata_b52.blend"), compress=True, relative_remap=False)


def glb_meshes(path):
    """Each mesh node of the GLB at path, by name: its positions with the mesh's weights applied to its targets, Y up turned back to Z up, and the weights."""
    b = open(path, "rb").read()
    n = struct.unpack("<I", b[12:16])[0]
    j = json.loads(b[20 : 20 + n])
    data = b[20 + n + 8 :]

    def acc(i):
        a = j["accessors"][i]
        bv = j["bufferViews"][a["bufferView"]]
        off = bv.get("byteOffset", 0) + a.get("byteOffset", 0)
        return [struct.unpack_from("<3f", data, off + 12 * k) for k in range(a["count"])]

    meshes = {}
    for nd in j["nodes"]:
        if "mesh" not in nd:
            continue
        m = j["meshes"][nd["mesh"]]
        t = nd.get("translation", [0, 0, 0])
        ws = m.get("weights", [])
        pts = []
        for p in m["primitives"]:
            pos = [list(q) for q in acc(p["attributes"]["POSITION"])]
            for w, tg in zip(ws, p.get("targets", [])):
                for q, d in zip(pos, acc(tg["POSITION"])):
                    for c in range(3):
                        q[c] += w * d[c]
            pts += [(q[0] + t[0], -(q[2] + t[2]), q[1] + t[1]) for q in pos]
        meshes[nd["name"]] = (pts, ws)
    return meshes


with tempfile.TemporaryDirectory() as tmp:
    glb = os.path.join(tmp, "meshdata.glb")
    bpy.ops.export_scene.gltf(filepath=glb, export_format="GLB", export_apply=True)
    exported = glb_meshes(glb)
out["weights"] = {}
for o in objects:
    pts, ws = exported[o.name]
    want = out["frames"]["0"][o.name]
    for p in pts:
        assert any(max(abs(a - b) for a, b in zip(p, q)) <= 1e-5 for q in want), (o.name, p)
    for q in want:
        assert any(max(abs(a - b) for a, b in zip(p, q)) <= 1e-5 for p in pts), (o.name, q)
    out["weights"][o.name] = ws
with open(os.path.join(OUT, "meshdata_b52.json"), "w") as fp:
    json.dump(out, fp)
