# Builds testdata/linked/scene_<suffix>.blend, a scene made of data linked from other .blend files: lib/props_<suffix>.blend, whose collection Props the scene instances on an empty, whose object Barrel it links directly and whose collection Posts it overrides (the library override moving Post); Props itself instances the collection Gems that lib/props links from lib/nested_<suffix>.blend, which links Barrel back from lib/props, so the libraries link each other in a cycle; and an object Ghost linked from lib/gone_<suffix>.blend, which is deleted afterwards, so its library is missing. It also writes scene_<suffix>.json, the world matrix Blender evaluates for each object and each instance, and scene_<suffix>.glb, Blender's glTF export of the scene, so the reader and the importer can be held to both.
#
#   timeout 120 Blender -b --factory-startup --python make_linked_fixtures.py -- <testdata dir>/linked <suffix>
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]
LIB = os.path.join(OUT, "lib")
os.makedirs(LIB, exist_ok=True)
PROPS = os.path.join(LIB, "props_%s.blend" % SUFFIX)
NESTED = os.path.join(LIB, "nested_%s.blend" % SUFFIX)
GONE = os.path.join(LIB, "gone_%s.blend" % SUFFIX)


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    return bpy.context.scene


def material(name, colour):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    m.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = colour
    m.diffuse_color = colour
    return m


def mesh_object(col, name, verts, faces, loc=(0, 0, 0), rot=(0, 0, 0), mat=None):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    if mat:
        me.materials.append(mat)
    ob = bpy.data.objects.new(name, me)
    col.objects.link(ob)
    ob.location, ob.rotation_euler = loc, rot
    return ob


CUBE_V = [(x, y, z) for x in (-0.5, 0.5) for y in (-0.5, 0.5) for z in (-0.5, 0.5)]
CUBE_F = [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)]
CONE_V = [(0, 0, 0.6), (0.2, 0, 0), (0, 0.1, 0), (-0.1, -0.1, 0)]
CONE_F = [(0, 1, 2), (0, 2, 3), (0, 3, 1), (1, 3, 2)]


def collection(scene, name):
    c = bpy.data.collections.new(name)
    scene.collection.children.link(c)
    return c


def save(path):
    bpy.ops.wm.save_as_mainfile(filepath=path, compress=True, relative_remap=True)


def link(path, kind, names):
    with bpy.data.libraries.load(path, link=True, relative=True) as (src, dst):
        setattr(dst, kind, names)
    return getattr(dst, kind)


# props, first without Gems, which nested links Barrel from.
scene = reset()
props = collection(scene, "Props")
crate = mesh_object(props, "Crate", CUBE_V, CUBE_F, loc=(0, 0, 0.5), mat=material("Wood", (0.6, 0.4, 0.2, 1)))
lid = mesh_object(props, "Lid", CONE_V, CONE_F, loc=(0.2, 0, 0.6), rot=(0, 0, 0.4))
lid.parent = crate
loose = collection(scene, "Loose")
mesh_object(loose, "Barrel", CONE_V, CONE_F, loc=(-2, 1, 0), rot=(0.3, 0, 0), mat=material("Iron", (0.3, 0.3, 0.35, 1)))
posts = collection(scene, "Posts")
mesh_object(posts, "Post", CUBE_V, CUBE_F, loc=(4, 4, 0), rot=(0, 0, 0.2))
save(PROPS)

# nested: Gem, and Barrel linked back from props. Each file is saved before it links, so its library paths are relative to it.
scene = reset()
save(NESTED)
gems = collection(scene, "Gems")
mesh_object(gems, "Gem", CONE_V, CONE_F, loc=(0, 0.3, 1.2), mat=material("GemMat", (0.1, 0.7, 0.4, 1)))
barrel = link(PROPS, "objects", ["Barrel"])[0]
gems.objects.link(barrel)
save(NESTED)

# props again: Props instances Gems from nested.
bpy.ops.wm.open_mainfile(filepath=PROPS)
gems = link(NESTED, "collections", ["Gems"])[0]
holder = bpy.data.objects.new("GemHolder", None)
holder.instance_type = "COLLECTION"
holder.instance_collection = gems
holder.location = (0.5, -0.5, 1)
bpy.data.collections["Props"].objects.link(holder)
bpy.context.preferences.filepaths.save_version = 0
save(PROPS)

# gone: a library that is deleted once the scene links from it.
scene = reset()
mesh_object(scene.collection, "Ghost", CONE_V, CONE_F)
save(GONE)

# The scene.
scene = reset()
save(os.path.join(OUT, "scene_%s.blend" % SUFFIX))
props = link(PROPS, "collections", ["Props"])[0]
here = bpy.data.objects.new("PropsHere", None)
here.instance_type = "COLLECTION"
here.instance_collection = props
here.location, here.rotation_euler = (3, 0, 0), (0, 0, 0.5)
scene.collection.objects.link(here)
barrel = link(PROPS, "objects", ["Barrel"])[0]
scene.collection.objects.link(barrel)
posts = link(PROPS, "collections", ["Posts"])[0]
over = posts.override_hierarchy_create(scene, bpy.context.view_layer)
over.objects["Post"].location = (0, -3, 0)
ghost = link(GONE, "objects", ["Ghost"])[0]
scene.collection.objects.link(ghost)
bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()


def mat(m):
    return [round(m[r][c], 6) for c in range(4) for r in range(4)]


out = {"blender": bpy.app.version_string, "libraries": {l.name: l.filepath for l in bpy.data.libraries}, "objects": {}, "instances": []}
for ob in scene.objects:
    out["objects"][ob.name] = {"world": mat(ob.matrix_world), "library": ob.library.filepath if ob.library else "", "override": ob.override_library is not None}
for inst in dg.object_instances:
    if inst.is_instance:
        out["instances"].append({"object": inst.object.original.name, "instancer": inst.parent.original.name, "world": mat(inst.matrix_world)})
out["instances"].sort(key=lambda i: (i["instancer"], i["object"], i["world"]))
save(os.path.join(OUT, "scene_%s.blend" % SUFFIX))
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "scene_%s.glb" % SUFFIX), export_format="GLB")
with open(os.path.join(OUT, "scene_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"), sort_keys=True)
os.remove(GONE)
