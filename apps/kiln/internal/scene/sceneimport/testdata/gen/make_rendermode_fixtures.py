# Builds testdata/rendermode_b52.blend, objects whose viewport and render settings differ: Subsurf, a Subdivision Surface at level 1 in the viewport and 2 in renders; Multires, a Multiresolution modifier at levels 1 and 2; Screw, a Screw modifier of 4 and 9 steps; Ocean, a waveless Ocean modifier at resolutions 3 and 5; Toggles, a mesh under an Array modifier on only in the viewport and a Mirror modifier on only in renders; Nodes, a Geometry Nodes modifier that lifts and subdivides its mesh where Is Viewport is off; Curve, a bevelled Bézier curve of two splines at resolutions 3 and 5 and render resolution 7; Surf, a NURBS surface at resolution 2 and render resolution 4 by 5; Text, a text object in Go Regular at resolution 2 and render resolution 6; Meta, a metaball family at resolutions 0.4 and 0.25; Scalp, a hair system that shows half its hairs at 2 steps in the viewport and renders them all at 3; Self and Par, objects disabled in renders, Par with its child Child; InHid, InInner and Both, objects of the collection Hid, disabled in renders, InInner through its child collection Inner and Both also in the collection Vis; Inst, an empty instancing Hid; InstHidden, an empty disabled in renders instancing Vis; Inst3, an empty instancing a collection holding ShownInside and HidInside, which is disabled in renders; and Cut, a mesh a Boolean modifier cuts with Cutter, which is disabled in renders. rendermode_b52.json records, for Blender's render depsgraph (the one a render engine is given) and its viewport depsgraph, the objects and instances each draws and the vertices of each mesh, curve, surface, text and metaball object, in its own space, and for the render depsgraph the points of each of Scalp's hairs, in Scalp's space:
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_rendermode_fixtures.py -- <testdata dir> <directory of the Go .ttf files>
import bpy
import json
import math
import os
import shutil
import sys

sys.dont_write_bytecode = True
ROOT = os.path.abspath(__file__).rsplit("/internal/", 1)[0]
sys.path.insert(0, os.path.join(ROOT, "internal/formats/blend/testdata/gen"))
sys.path.insert(0, os.path.join(ROOT, "internal/formats/blendhair/testdata/gen"))
import blendscrub  # noqa: E402
from edited import mark_edited  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT, FONTS = (os.path.abspath(a) for a in sys.argv[sys.argv.index("--") + 1 :][:2])

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
cam = bpy.data.objects.new("Cam", bpy.data.cameras.new("Cam"))
sc.collection.objects.link(cam)
sc.camera = cam


def link(ob, col=None):
    (col or sc.collection).objects.link(ob)
    return ob


def grid(name, x, n=3, col=None):
    """A wavy n by n grid of quads at x."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, 0.2 * math.sin(2.1 * i + 1.3 * j)) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    ob = link(bpy.data.objects.new(name, me), col)
    ob.location.x = x
    return ob


def cube(name, x, size=1.0):
    me = bpy.data.meshes.new(name)
    s = size / 2
    vs = [(a * s, b * s, c * s) for a in (-1, 1) for b in (-1, 1) for c in (-1, 1)]
    fs = [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)]
    me.from_pydata(vs, [], fs)
    ob = link(bpy.data.objects.new(name, me))
    ob.location.x = x
    return ob


def activate(ob):
    for o in sc.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob


# ---- Levels and resolutions ----
m = grid("Subsurf", 0).modifiers.new("Subdivision", "SUBSURF")
m.levels, m.render_levels = 1, 2

mr = cube("Multires", 3)
mm = mr.modifiers.new("Multires", "MULTIRES")
activate(mr)
for _ in range(2):
    bpy.ops.object.multires_subdivide(modifier="Multires", mode="CATMULL_CLARK")
mm.levels, mm.sculpt_levels, mm.render_levels = 1, 2, 2

me = bpy.data.meshes.new("Screw")
me.from_pydata([(0.5, 0, 0), (0.7, 0, 0.3), (0.6, 0, 0.7)], [(0, 1), (1, 2)], [])
sw = link(bpy.data.objects.new("Screw", me))
sw.location.x = 6
m = sw.modifiers.new("Screw", "SCREW")
m.steps, m.render_steps = 4, 9

oc = grid("Ocean", 9, n=1)
m = oc.modifiers.new("Ocean", "OCEAN")
# Without waves the grid is flat, as kiln's ocean draws its own random waves rather than Blender's.
m.viewport_resolution, m.resolution, m.spatial_size, m.size, m.wave_scale = 3, 5, 10, 1.0, 0.0

tg = grid("Toggles", 12)
m = tg.modifiers.new("Array", "ARRAY")
m.count, m.show_viewport, m.show_render = 3, True, False
m = tg.modifiers.new("Mirror", "MIRROR")
m.use_axis = (False, True, False)
m.show_viewport, m.show_render = False, True

ng = bpy.data.node_groups.new("IsViewport", "GeometryNodeTree")
ng.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
ng.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
gi, go = ng.nodes.new("NodeGroupInput"), ng.nodes.new("NodeGroupOutput")
iv = ng.nodes.new("GeometryNodeIsViewport")
sub = ng.nodes.new("GeometryNodeSubdivideMesh")
sub.inputs["Level"].default_value = 1
tf = ng.nodes.new("GeometryNodeTransform")
tf.inputs["Translation"].default_value = (0, 0, 1)
sw2 = ng.nodes.new("GeometryNodeSwitch")
sw2.input_type = "GEOMETRY"
ng.links.new(gi.outputs[0], sub.inputs["Mesh"])
ng.links.new(sub.outputs["Mesh"], tf.inputs["Geometry"])
ng.links.new(iv.outputs[0], sw2.inputs["Switch"])
ng.links.new(tf.outputs["Geometry"], sw2.inputs["False"])
ng.links.new(gi.outputs[0], sw2.inputs["True"])
ng.links.new(sw2.outputs[0], go.inputs[0])
grid("Nodes", 15).modifiers.new("Nodes", "NODES").node_group = ng

cu = bpy.data.curves.new("Curve", "CURVE")
cu.dimensions, cu.resolution_u, cu.render_resolution_u, cu.bevel_depth = "3D", 3, 7, 0.1
for k, (a, b, res) in enumerate((((0, 0, 0), (2, 1, 0.5), 3), ((0, 3, 0), (2, 4, -0.5), 5))):
    s = cu.splines.new("BEZIER")
    s.bezier_points.add(1)
    s.bezier_points[0].co, s.bezier_points[1].co = a, b
    s.resolution_u = res
    for p in s.bezier_points:
        p.handle_left_type = p.handle_right_type = "AUTO"
link(bpy.data.objects.new("Curve", cu)).location.x = 18

bpy.ops.surface.primitive_nurbs_surface_surface_add(location=(22, 0, 0))
surf = bpy.context.object
surf.name = surf.data.name = "Surf"
sf = surf.data
for i, p in enumerate(sf.splines[0].points):
    p.co.z = ((i * 7) % 5) * 0.2
for sp in sf.splines:
    sp.resolution_u = sp.resolution_v = 2
sf.resolution_u = sf.resolution_v = 2
sf.render_resolution_u, sf.render_resolution_v = 4, 5

# Go Regular stands for Blender's built-in font, which kiln replaces by it; the file names it beside itself, and the tests read it from golang.org/x/image.
shutil.copy(os.path.join(FONTS, "Go-Regular.ttf"), os.path.join(OUT, "Go-Regular.ttf"))
tx = bpy.data.curves.new("Text", "FONT")
tx.font = bpy.data.fonts.load(os.path.join(OUT, "Go-Regular.ttf"))
tx.body, tx.resolution_u, tx.render_resolution_u = "S", 2, 6
link(bpy.data.objects.new("Text", tx)).location.x = 27

mb = bpy.data.metaballs.new("Meta")
mb.resolution, mb.render_resolution = 0.4, 0.25
for co, r in (((0, 0, 0), 1.0), ((0.9, 0.2, 0.1), 0.7)):
    e = mb.elements.new()
    e.co, e.radius = co, r
link(bpy.data.objects.new("Meta", mb)).location.x = 30

# ---- Hair: half shown at 2 steps in the viewport, all rendered at 3 ----
V = [(0, 0, 0)] + [(math.cos(a * 0.5) * (2 + 0.3 * (a % 3)), math.sin(a * 0.5) * (2 + 0.2 * (a % 2)), 0.1 * (a % 4)) for a in range(12)]
F = [(0, 1, 2, 3), (4, 0, 3, 5), (6, 7, 0, 5), (7, 8, 9, 0), (0, 9, 10), (10, 0, 11), (11, 12, 0), (1, 12, 11, 10, 9, 8)]
me = bpy.data.meshes.new("Scalp")
me.from_pydata(V, [], F)
scalp = link(bpy.data.objects.new("Scalp", me))
scalp.location = (36, 0, 0)
activate(scalp)
scalp.modifiers.new("Groom", "PARTICLE_SYSTEM")
ps = scalp.particle_systems[-1]
ps.name = "Groom"
st = ps.settings
st.name, st.type, st.count, st.hair_step = "Groom", "HAIR", 20, 4
st.display_step, st.render_step, st.display_percentage = 2, 3, 50
bpy.ops.particle.particle_edit_toggle()
bpy.ops.particle.particle_edit_toggle()
for i, p in enumerate(ps.particles):
    for j, h in enumerate(p.hair_keys):
        h.co_local = (0.15 * math.sin(1.3 * i + j) * j, 0.12 * math.cos(0.7 * i + 2 * j) * j, 0.2 * j + 0.03 * (i % 5))

# ---- Render visibility ----
q = bpy.data.meshes.new("Tri")
q.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
hid = bpy.data.collections.new("Hid")
sc.collection.children.link(hid)
hid.hide_render = True
inner = bpy.data.collections.new("Inner")
hid.children.link(inner)
vis = bpy.data.collections.new("Vis")
sc.collection.children.link(vis)
for name, col in (("InHid", hid), ("InInner", inner), ("Both", hid)):
    link(bpy.data.objects.new(name, q), col).location = (40, len(name), 0)
vis.objects.link(bpy.data.objects["Both"])
link(bpy.data.objects.new("Self", q)).hide_render = True
par = link(bpy.data.objects.new("Par", q))
par.location, par.hide_render = (44, 0, 0), True
child = link(bpy.data.objects.new("Child", q))
child.parent, child.location = par, (0, 2, 0)
held = bpy.data.collections.new("Held")
link(bpy.data.objects.new("ShownInside", q), held)
link(bpy.data.objects.new("HidInside", q), held).hide_render = True
for name, col, hide in (("Inst", hid, False), ("InstHidden", vis, True), ("Inst3", held, False)):
    e = link(bpy.data.objects.new(name, None))
    e.instance_type, e.instance_collection, e.hide_render = "COLLECTION", col, hide
    e.location = (48, 3 * len(name), 0)
cut = cube("Cut", 52)
cutter = cube("Cutter", 52.5, size=0.8)
cutter.hide_render = True
m = cut.modifiers.new("Boolean", "BOOLEAN")
m.object = cutter

blend = os.path.join(OUT, "rendermode_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=False, relative_remap=True)
mark_edited(blend, {"Groom"})
bpy.ops.wm.open_mainfile(filepath=blend)
bpy.ops.wm.save_as_mainfile(filepath=blend, compress=True)
sc = bpy.context.scene

GEOMETRY = ("MESH", "CURVE", "SURFACE", "FONT", "META")
r6 = lambda v: [round(x, 6) + 0.0 for x in v]


def record(dg):
    out = {"drawn": [], "meshes": {}}
    for inst in dg.object_instances:
        ob = inst.object
        if inst.is_instance:
            out["drawn"].append(inst.parent.name + ">" + ob.name)
            continue
        out["drawn"].append(ob.name)
        if ob.type in GEOMETRY:
            me = ob.to_mesh()
            out["meshes"][ob.name] = [r6(v.co) for v in me.vertices]
            ob.to_mesh_clear()
    out["drawn"].sort()
    return out


truth = {}


class Probe(bpy.types.RenderEngine):
    """A render engine that records the render depsgraph it is given and draws nothing."""

    bl_idname = "KILN_RENDER_PROBE"
    bl_label = "Kiln render probe"

    def render(self, dg):
        rec = record(dg)
        ob = dg.objects["Scalp"]
        eps = ob.particle_systems["Groom"]
        inv = ob.matrix_world.inverted()
        n = 2 ** eps.settings.render_step
        # Through Python the render depsgraph gives paths, at the render steps, only for the hairs the viewport displays; the others come out at the origin.
        rec["hair"] = [[r6(inv @ eps.co_hair(ob, particle_no=i, step=s)) for s in range(n + 1)] for i in range(len(eps.particles))]
        truth["render"] = rec
        r = self.begin_result(0, 0, 4, 4)
        self.end_result(r)


bpy.utils.register_class(Probe)
sc.render.engine = "KILN_RENDER_PROBE"
sc.render.resolution_x = sc.render.resolution_y = 4
bpy.ops.render.render()
assert truth["render"], "the probe engine did not run"
truth["viewport"] = record(bpy.context.evaluated_depsgraph_get())
# The probe's engine and picture size are not saved: the file was saved before it ran.
with open(os.path.join(OUT, "rendermode_b52.json"), "w") as f:
    json.dump(truth, f, separators=(",", ":"), sort_keys=True)
os.remove(os.path.join(OUT, "Go-Regular.ttf"))
