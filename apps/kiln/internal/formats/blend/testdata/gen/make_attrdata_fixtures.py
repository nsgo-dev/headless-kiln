# Builds testdata/attrs/attrdata_<suffix>.blend, meshes whose Vertex Weight modifiers are masked by procedural textures or mix inverted groups, and meshes that take data from a source mesh through the Data Transfer modifier by each mapping, data type, layer selection and mix mode kiln evaluates, with star-shaped n-gons beside them; and attrdata_<suffix>.json, the weights of every mesh a modifier changes and, for those taking data, the data they take (corner normals, UV maps, colour attributes, flat faces, edge and vertex data) in element order, and the triangles Blender draws each n-gon with, so the modifiers and the triangulation can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_attrdata_fixtures.py -- <testdata dir>/attrs <suffix>
import bpy
import json
import math
import os
import random
import sys

from mathutils import Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def grid(name, loc, sub, size, sub_y=None):
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=sub, y_subdivisions=sub_y or sub, size=size, location=loc, calc_uvs=True)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    return ob


# ---- Texture masks ----


def weighted(name, loc):
    # A bent, rotated and scaled grid with a sparse group A, a full group Mask and an empty group Z.
    ob = grid(name, loc, 7, 2)
    for v in ob.data.vertices:
        v.co.z = 0.2 * ((v.index * 7) % 5) / 5
    ob.rotation_euler, ob.scale = (0.2, 0.1, 0.3), (1.2, 0.9, 1.0)
    a, mk = ob.vertex_groups.new(name="A"), ob.vertex_groups.new(name="Mask")
    for v in ob.data.vertices:
        if v.index % 3:
            a.add([v.index], 0.1 + 0.8 * ((v.index * 5) % 9) / 8, "REPLACE")
        mk.add([v.index], 0.2 + 0.7 * ((v.index * 3) % 7) / 6, "REPLACE")
    ob.vertex_groups.new(name="Z")
    return ob


def masked(name, loc, tex):
    # Sets every vertex's A towards 1 by the texture, so A records the mask.
    ob = weighted(name, loc)
    m = ob.modifiers.new("Mix", "VERTEX_WEIGHT_MIX")
    m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode = "A", "Z", "ALL", "SET"
    m.default_weight_a, m.default_weight_b, m.mask_texture = 0, 1, tex
    return m


T = {}


def tex(name, kind, **kw):
    t = bpy.data.textures.new(name, kind)
    for k, v in kw.items():
        setattr(t, k, v)
    T[name] = t
    return t


tex("Clouds", "CLOUDS", noise_scale=0.6)
tex("Wood", "WOOD", noise_scale=0.4, wood_type="RINGNOISE", turbulence=3)
tex("Blend", "BLEND", progression="EASING")
tex("Magic", "MAGIC", turbulence=4)
ramp = tex("Ramp", "CLOUDS", noise_scale=0.5, use_color_ramp=True)
ramp.color_ramp.elements[0].color, ramp.color_ramp.elements[1].color = (1, 0, 0, 1), (0, 0.5, 1, 0.3)
tex("Musgrave", "MUSGRAVE", musgrave_type="HETERO_TERRAIN", dimension_max=1.5, lacunarity=2.5, octaves=3, offset=0.8, noise_intensity=1.3, noise_scale=0.7)
tex("Voronoi", "VORONOI", distance_metric="MINKOVSKY", minkovsky_exponent=1.5, weight_1=0.8, weight_2=0.3, weight_3=-0.2, weight_4=0.1, color_mode="POSITION", noise_scale=0.5, noise_intensity=1.2)
tex("DistNoise", "DISTORTED_NOISE", distortion=2, noise_distortion="VORONOI_F1", noise_basis="IMPROVED_PERLIN", noise_scale=0.6)
tex("Stucci", "STUCCI", stucci_type="WALL_IN", turbulence=2, noise_scale=0.4, noise_type="HARD_NOISE")
tex("Marble", "MARBLE", marble_type="SHARPER", noise_basis_2="SAW", noise_scale=0.5, turbulence=3, noise_depth=3)
tex("Adjust", "CLOUDS", noise_scale=0.6, contrast=1.4, intensity=0.9, use_clamp=True, cloud_type="COLOR", saturation=0.7, factor_red=1.2, factor_green=0.8, factor_blue=0.9)
tex("Flip", "BLEND", progression="QUADRATIC", use_flip_axis="VERTICAL")
cr = tex("MagicRamp", "MAGIC", turbulence=2, use_color_ramp=True).color_ramp
cr.interpolation = "EASE"
cr.elements.new(0.5).color = (0.2, 0.9, 0.1, 0.6)

mapper = bpy.data.objects.new("TexMapper", None)
scene.collection.objects.link(mapper)
mapper.location, mapper.rotation_euler, mapper.scale = (0.3, -0.4, 0.2), (0.3, 0.2, 0.1), (1.5, 1, 0.8)
cases = [("Clouds", "LOCAL", "INT"), ("Clouds", "GLOBAL", "INT"), ("Clouds", "OBJECT", "INT"), ("Clouds", "UV", "INT"), ("Wood", "LOCAL", "INT"), ("Blend", "LOCAL", "INT"), ("Magic", "LOCAL", "RED"), ("Magic", "LOCAL", "HUE"), ("Magic", "LOCAL", "SAT"), ("Magic", "LOCAL", "VAL"), ("Ramp", "LOCAL", "ALPHA"), ("Ramp", "LOCAL", "GREEN")]
cases += [(n, "LOCAL", "INT") for n in ("Musgrave", "Voronoi", "DistNoise", "Stucci", "Marble", "Adjust", "Flip", "MagicRamp")]
for k, (tn, mapping, channel) in enumerate(cases):
    m = masked("Tex%s%s%s" % (tn, mapping.title(), channel.title()), (3 * (k % 8), 3 * (k // 8), 0), T[tn])
    m.mask_tex_mapping, m.mask_tex_use_channel = mapping, channel
    if mapping == "OBJECT":
        m.mask_tex_map_object = mapper
    if mapping == "UV":
        m.mask_tex_uv_layer = "UVMap"
    if k == 0:
        m.mask_constant = 0.7
# A texture overrides the mask group.
m = masked("TexWithGroup", (0, 9, 0), T["Clouds"])
m.mask_vertex_group = "Mask"
# Mapped through a posed bone.
arm = bpy.data.armatures.new("TexRigData")
rig = bpy.data.objects.new("TexRig", arm)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
root = arm.edit_bones.new("Root")
root.head, root.tail = (0, 0, 0), (0, 0.5, 0.3)
tip = arm.edit_bones.new("Tip")
tip.head, tip.tail, tip.parent, tip.roll = (0, 0.5, 0.3), (0.2, 1, 0.5), root, 0.4
bpy.ops.object.mode_set(mode="OBJECT")
rig.location, rig.rotation_euler = (3.2, 9.1, -0.3), (0.1, 0.2, 0.3)
rig.pose.bones["Tip"].rotation_quaternion, rig.pose.bones["Tip"].location = (0.9, 0.2, 0.3, 0.1), (0.1, 0.2, 0)
rig.pose.bones["Root"].scale = (1.2, 1, 0.9)
m = masked("TexBone", (3, 9, 0), T["Clouds"])
m.mask_tex_mapping, m.mask_tex_map_object, m.mask_tex_map_bone = "OBJECT", rig, "Tip"
ob = weighted("TexEdit", (6, 9, 0))
m = ob.modifiers.new("Edit", "VERTEX_WEIGHT_EDIT")
m.vertex_group, m.falloff_type, m.mask_texture, m.mask_constant, m.mask_tex_mapping = "A", "SHARP", T["Clouds"], 0.8, "GLOBAL"
ob = weighted("TexProximity", (9, 9, 0))
m = ob.modifiers.new("Proximity", "VERTEX_WEIGHT_PROXIMITY")
m.vertex_group, m.target, m.proximity_mode, m.min_dist, m.max_dist, m.mask_texture = "A", rig, "OBJECT", 10, 20, T["Marble"]
# Inverted groups: the mix starts from the inverted A, and takes the inverted B.
ob = weighted("MixInvertA", (12, 9, 0))
m = ob.modifiers.new("Mix", "VERTEX_WEIGHT_MIX")
m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode, m.invert_vertex_group_a, m.mask_constant = "A", "Mask", "A", "ADD", True, 0.5
ob = weighted("MixInvertB", (15, 9, 0))
m = ob.modifiers.new("Mix", "VERTEX_WEIGHT_MIX")
m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode, m.invert_vertex_group_b, m.default_weight_a = "A", "Mask", "ALL", "MUL", True, 0.4
ob = weighted("MixInvertBoth", (18, 9, 0))
m = ob.modifiers.new("Mix", "VERTEX_WEIGHT_MIX")
m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode, m.invert_vertex_group_a, m.invert_vertex_group_b = "A", "Mask", "OR", "DIF", True, True

# ---- Data transfer ----


def wavy(name, loc):
    ob = grid(name, loc, 5, 2)
    for v in ob.data.vertices:
        v.co.z = 0.3 * math.sin(1.7 * v.co.x + 0.4) * math.cos(1.3 * v.co.y)
    return ob


def decorate(ob, seed):
    # Two UV maps, a corner and a point colour, flat faces, groups A and B and custom normals, all varying from element to element.
    me = ob.data
    uv = me.uv_layers[0]
    uv.name = "UVMap"
    for i, l in enumerate(uv.data):
        l.uv = (l.uv[0] + 0.05 * math.sin(i * seed), l.uv[1] + 0.05 * math.cos(i * 1.3 * seed))
    me.uv_layers.new(name="Second")
    for i, l in enumerate(me.uv_layers["Second"].data):
        l.uv = ((i * 0.37 * seed) % 1, (i * 0.61) % 1)
    for i, d in enumerate(me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER").data):
        d.color = ((i * 0.13 * seed) % 1, (i * 0.29) % 1, (i * 0.07) % 1, 1)
    for i, d in enumerate(me.color_attributes.new("VCol", "FLOAT_COLOR", "POINT").data):
        d.color = ((i * 0.17 * seed) % 1, (i * 0.31) % 1, (i * 0.11) % 1, (i * 0.05) % 1)
    for p in me.polygons:
        p.use_smooth = (p.index * seed) % 3 != 0
    for gname, k in (("A", 0.3), ("B", 0.7)):
        g = ob.vertex_groups.new(name=gname)
        for v in me.vertices:
            if (v.index + int(k * 10)) % 4:
                g.add([v.index], (v.index * k * seed) % 1, "REPLACE")
    me.normals_split_custom_set([Vector((math.sin(l.index * 0.7 * seed) * 0.4, math.cos(l.index * 0.3) * 0.4, 1)).normalized() for l in me.loops])


src = wavy("Source", (0, 30, 0))
decorate(src, 1)
vbevel = src.data.attributes.new("bevel_weight_vert", "FLOAT", "POINT")
for v in src.data.vertices:
    vbevel.data[v.index].value = (v.index * 0.29) % 1
# The edge data comes from a mesh of its own, since seams change how Blender maps corners.
edge_src = wavy("EdgeSource", (5, 30, 0))
decorate(edge_src, 1)
me = edge_src.data
crease, bevel = me.attributes.new("crease_edge", "FLOAT", "EDGE"), me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
sharp = me.attributes.new("sharp_edge", "BOOLEAN", "EDGE")
for e in me.edges:
    e.use_seam = e.index % 3 == 0
    crease.data[e.index].value, bevel.data[e.index].value = (e.index * 0.37) % 1, (e.index * 0.53) % 1
    sharp.data[e.index].value = e.index % 4 == 1
twin = wavy("SourceTwin", (0, 35, 0))
decorate(twin, 1.7)

placed = []


def transfer(name, source=src, same_grid=False, **kw):
    # A finer, tilted grid than the source, or one like it for the topology mappings, with empty UV maps, colours, edge and vertex data and three groups at 0.5.
    loc = (4 * (len(placed) % 8), 4 * (len(placed) // 8) + 40, 0)
    placed.append(name)
    if same_grid:
        ob = wavy(name, loc)
    else:
        ob = grid(name, loc, 8, 1.9, 7)
        for v in ob.data.vertices:
            v.co.z = 0.25 * math.cos(1.1 * v.co.x) * math.sin(1.9 * v.co.y + 0.3) + 0.05
        ob.rotation_euler = (0.1, -0.05, 0.2)
    me = ob.data
    me.uv_layers[0].name = "UVMap"
    me.uv_layers.new(name="Second")
    me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
    me.color_attributes.new("VCol", "FLOAT_COLOR", "POINT")
    for a, kind, domain in (("crease_edge", "FLOAT", "EDGE"), ("bevel_weight_edge", "FLOAT", "EDGE"), ("bevel_weight_vert", "FLOAT", "POINT"), ("sharp_edge", "BOOLEAN", "EDGE")):
        me.attributes.new(a, kind, domain)
    for gname in ("B", "C", "A"):
        g = ob.vertex_groups.new(name=gname)
        for v in me.vertices:
            if v.index % 3:
                g.add([v.index], 0.5, "REPLACE")
    ob.vertex_groups.active_index = 0
    m = ob.modifiers.new("DataTransfer", "DATA_TRANSFER")
    m.object, m.use_object_transform = source, False
    for k, v in kw.items():
        setattr(m, k, v)
    return ob


for mapping in ("NEAREST", "EDGE_NEAREST", "EDGEINTERP_NEAREST", "POLY_NEAREST", "POLYINTERP_NEAREST", "POLYINTERP_VNORPROJ"):
    transfer("Vert" + mapping.title().replace("_", ""), use_vert_data=True, data_types_verts={"COLOR_VERTEX", "VGROUP_WEIGHTS"}, vert_mapping=mapping)
transfer("VertTopology", twin, True, use_vert_data=True, data_types_verts={"COLOR_VERTEX"}, vert_mapping="TOPOLOGY")
transfer("VertBevel", use_vert_data=True, data_types_verts={"BEVEL_WEIGHT_VERT"}, vert_mapping="NEAREST")
for mapping in ("NEAREST_NORMAL", "NEAREST_POLY", "POLYINTERP_NEAREST", "POLYINTERP_LNORPROJ"):
    transfer("Corner" + mapping.title().replace("_", ""), use_loop_data=True, data_types_loops={"UV", "COLOR_CORNER"}, loop_mapping=mapping)
    transfer("Normal" + mapping.title().replace("_", ""), use_loop_data=True, data_types_loops={"CUSTOM_NORMAL"}, loop_mapping=mapping)
transfer("CornerTopology", twin, True, use_loop_data=True, data_types_loops={"COLOR_CORNER", "CUSTOM_NORMAL"}, loop_mapping="TOPOLOGY")
for mapping in ("NEAREST", "NORMAL"):
    transfer("Face" + mapping.title(), use_poly_data=True, data_types_polys={"SMOOTH"}, poly_mapping=mapping)
for kind in ("SEAM", "CREASE", "BEVEL_WEIGHT_EDGE", "SHARP_EDGE"):
    transfer("Edge" + kind.title().replace("_", ""), edge_src, use_edge_data=True, data_types_edges={kind}, edge_mapping="NEAREST")
transfer("EdgeVertNearest", edge_src, use_edge_data=True, data_types_edges={"CREASE"}, edge_mapping="VERT_NEAREST")
transfer("EdgeHalfFactor", edge_src, use_edge_data=True, data_types_edges={"CREASE"}, edge_mapping="NEAREST", mix_factor=0.5)
# kiln leaves this one out: across seams, Blender maps corners in a way it does not reproduce.
transfer("CornersAcrossSeams", edge_src, use_loop_data=True, data_types_loops={"UV"}, loop_mapping="NEAREST_POLY")
# Layer selections.
transfer("GroupToActive", use_vert_data=True, data_types_verts={"VGROUP_WEIGHTS"}, vert_mapping="NEAREST", layers_vgroup_select_src="B", layers_vgroup_select_dst="C")
transfer("GroupsByIndex", use_vert_data=True, data_types_verts={"VGROUP_WEIGHTS"}, vert_mapping="NEAREST", layers_vgroup_select_src="ALL", layers_vgroup_select_dst="INDEX")
transfer("GroupByName", use_vert_data=True, data_types_verts={"VGROUP_WEIGHTS"}, vert_mapping="NEAREST", layers_vgroup_select_src="B", layers_vgroup_select_dst="NAME")
transfer("UVsByIndex", use_loop_data=True, data_types_loops={"UV"}, loop_mapping="NEAREST_POLY", layers_uv_select_src="ALL", layers_uv_select_dst="INDEX")
transfer("UVToActive", use_loop_data=True, data_types_loops={"UV"}, loop_mapping="NEAREST_POLY", layers_uv_select_src="Second", layers_uv_select_dst="UVMap")
transfer("PointColorsByIndex", use_vert_data=True, data_types_verts={"COLOR_VERTEX"}, vert_mapping="NEAREST", layers_vcol_vert_select_src="ALL", layers_vcol_vert_select_dst="INDEX")
transfer("CornerColorsByIndex", use_loop_data=True, data_types_loops={"COLOR_CORNER"}, loop_mapping="NEAREST_POLY", layers_vcol_loop_select_src="ALL", layers_vcol_loop_select_dst="INDEX")
# Max distance.
transfer("NearVerts", use_vert_data=True, data_types_verts={"VGROUP_WEIGHTS", "COLOR_VERTEX"}, vert_mapping="NEAREST", use_max_distance=True, max_distance=0.12)
transfer("NearCorners", use_loop_data=True, data_types_loops={"UV"}, loop_mapping="POLYINTERP_NEAREST", use_max_distance=True, max_distance=0.12)
transfer("NearFaces", use_poly_data=True, data_types_polys={"SMOOTH"}, poly_mapping="NEAREST", use_max_distance=True, max_distance=0.12)
# Mixing.
transfer("MixCorners", use_loop_data=True, data_types_loops={"UV", "COLOR_CORNER"}, loop_mapping="NEAREST_POLY", mix_mode="MIX", mix_factor=0.4)
transfer("MixPointColorsByGroup", use_vert_data=True, data_types_verts={"COLOR_VERTEX"}, vert_mapping="NEAREST", mix_mode="MIX", mix_factor=0.3, vertex_group="A")
for mode in ("REPLACE", "MIX", "ADD", "SUB"):
    ob = transfer("PointColors" + mode.title(), use_vert_data=True, data_types_verts={"COLOR_VERTEX"}, vert_mapping="NEAREST", mix_mode=mode, mix_factor=0.3)
    for k, d in enumerate(ob.data.color_attributes["VCol"].data):
        d.color = (0.3 + 0.5 * ((k * 0.13) % 1), 0.6, 0.2 + 0.3 * ((k * 0.07) % 1), 0.4 + 0.5 * ((k * 0.11) % 1))

# ---- N-gons ----

# Star-shaped polygons around the origin, every other one bent a little out of its plane.
rnd = random.Random(7)
polys = []
for k in range(60):
    angles = sorted(rnd.uniform(0, 2 * math.pi) for _ in range(rnd.randint(5, 13)))
    pts = []
    for a in angles:
        r = rnd.uniform(0.25, 1.0)
        pts.append((r * math.cos(a), r * math.sin(a), rnd.uniform(-0.02, 0.02) if k % 2 else 0.0))
    polys.append([(x + 2.5 * (k % 10), y + 2.5 * (k // 10) - 30, z) for x, y, z in pts])
ng = bpy.data.meshes.new("Ngons")
faces, at = [], 0
for pts in polys:
    faces.append(list(range(at, at + len(pts))))
    at += len(pts)
ng.from_pydata([p for pts in polys for p in pts], [], faces)
ng.update()
scene.collection.objects.link(bpy.data.objects.new("Ngons", ng))

bpy.context.view_layer.update()
deps = bpy.context.evaluated_depsgraph_get()
r6 = lambda v: [round(x, 6) + 0.0 for x in v]
out = {"objects": {}}
for ob in scene.objects:
    if ob.type != "MESH" or not ob.modifiers:
        continue
    me = ob.evaluated_get(deps).to_mesh()
    rec = {"weights": [{ob.vertex_groups[g.group].name: round(g.weight, 6) for g in v.groups} for v in me.vertices]}
    out["objects"][ob.name] = rec
    if ob.name not in placed:
        ob.evaluated_get(deps).to_mesh_clear()
        continue
    # Only the data the modifier transfers is recorded, which keeps the file small.
    m = ob.modifiers[0]
    types = set()
    for use, kinds in ((m.use_vert_data, m.data_types_verts), (m.use_edge_data, m.data_types_edges), (m.use_loop_data, m.data_types_loops), (m.use_poly_data, m.data_types_polys)):
        if use:
            types |= set(kinds)
    if "CUSTOM_NORMAL" in types:
        rec["normals"] = [r6(n.vector) for n in me.corner_normals]
    if "UV" in types:
        rec["uvs"] = {l.name: [r6(d.uv) for d in l.data] for l in me.uv_layers}
    colors = {"COLOR_CORNER": "Col", "COLOR_VERTEX": "VCol"}
    rec["colors"] = {colors[t]: [r6(d.color) for d in me.color_attributes[colors[t]].data] for t in types if t in colors}
    if "SMOOTH" in types:
        rec["flat"] = [not p.use_smooth for p in me.polygons]
    if "SEAM" in types:
        rec["seams"] = [e.use_seam for e in me.edges]
    for t, name in (("CREASE", "crease_edge"), ("BEVEL_WEIGHT_EDGE", "bevel_weight_edge"), ("BEVEL_WEIGHT_VERT", "bevel_weight_vert"), ("SHARP_EDGE", "sharp_edge")):
        if t in types:
            rec[name] = [round(d.value, 6) if isinstance(d.value, float) else d.value for d in me.attributes[name].data]
    ob.evaluated_get(deps).to_mesh_clear()
ng.calc_loop_triangles()
out["ngonTriangles"] = [list(t.loops) for t in ng.loop_triangles]

os.makedirs(OUT, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "attrdata_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "attrdata_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))
