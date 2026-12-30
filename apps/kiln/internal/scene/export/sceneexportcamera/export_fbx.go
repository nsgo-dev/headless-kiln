package sceneexportcamera

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// EncodeFBX serializes b to binary FBX 7.4 for Unity and Unreal, laid out as Blender's FBX exporter (io_scene_fbx) writes it: Y up, in opts.Unit (metres by default, declared as UnitScaleFactor 100, centimetres per unit, as Blender's default "FBX Units Scale" does). Every scene node that carries a visible mesh, a joint or an animated track becomes a Model under its parent with its local transform, rigid meshes in their node's space with quads where opts.Quads pairs triangles, normals, the smoothing opts.FBXSmoothing derives from them, both UV sets, vertex colours and one material per part; skinned parts become a Mesh at the root in their bind space with a Skin deformer, one Cluster per joint that weighs on them, LimbNode joints and a BindPose; morph targets become a BlendShape with one channel and Shape per target. Each clip of anims is an AnimationStack whose curves key the T, R (Euler XYZ degrees, kept continuous) and S of its nodes and the DeformPercent of morph channels; tracks on nodes the file has no Model for are left out. opts.Cameras become camera Models at the root (writeCameras), keyed in the stack of their clip.
// Materials carry the Phong properties Blender writes from a principled material, and with opts.MapPrefix set their base colour, normal, emissive and roughness maps are written as the PNG files <MapPrefix>_<material>_<map>.png, which the FBX names by relative path and which are returned as the files to write beside it; without it the PNGs are embedded in the FBX. A map read elsewhere than the first UV set as it is has a texture of its own that names its set in UVSet and moves it by Translation, Rotation and Scaling, unless all maps of a part are read at one place of the first set, which the UVs then hold. The metallic-roughness, occlusion and transmission maps are left out (MeshFormatDrops).
// Returns the FBX bytes, those files and the exported triangle count.
func EncodeFBX(b *scenemodel.Built, anims []scenemodel.GLBAnimation, opts sceneexportsolid.SolidOptions) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	b, opts = opts.UVSets(b, sceneuvsets.File{Writes: sceneexportmesh.WrittenMaps("fbx", "")})
	unit := opts.Unit
	if unit == "" {
		unit = "m"
	}
	perMetre, err := scenecore1.UnitScale(unit)
	if err != nil {
		return nil, nil, 0, err
	}
	if opts.Up != "" && opts.Up != "y" {
		return nil, nil, 0, fmt.Errorf("scene: an FBX file is written Y-up, not %s-up", opts.Up)
	}
	if opts.FBXSmoothing == "" {
		opts.FBXSmoothing = scenefbx.FBXSmoothingFace
	}
	if _, err := scenefbx.ParseFBXSmoothing(string(opts.FBXSmoothing)); err != nil {
		return nil, nil, 0, fmt.Errorf("scene: %w", err)
	}
	w := &fbxWriter{
		scale:      perMetre,
		opts:       opts,
		objects:    &scenefbx.FbxNode{Name: "Objects"},
		conns:      &scenefbx.FbxNode{Name: "Connections"},
		counts:     map[string]int{},
		models:     map[*scene3d.Node]int64{},
		mats:       map[uint32]*sceneexportfbx.FbxMaterial{},
		texs:       map[fbxTexture]int64{},
		videos:     map[*scenemodel.Texture]fbxVideo{},
		videoFiles: map[string]bool{},
		shapes:     map[*scene3d.Node][][]int64{},
		names:      map[string]bool{},
		nextID:     1_000_000,
	}
	groups := sceneexportfbx.FbxGroups(b)
	tris := 0
	for _, g := range groups {
		tris += g.Triangles(opts.Quads)
	}
	if tris == 0 {
		return nil, nil, 0, errors.New("scene has no visible triangles to export")
	}
	w.writeModels(groups, anims)
	for _, g := range groups {
		if err := w.writeGroup(g); err != nil {
			return nil, nil, 0, err
		}
	}
	w.writeCameras(opts.Cameras)
	fps := sceneexportfbx.FbxFrameRate(anims)
	anims = slices.Clone(anims)
	for i := range anims {
		if anims[i].Name == "" {
			anims[i].Name = fmt.Sprintf("animation_%d", i+1)
		}
	}
	for _, a := range anims {
		w.writeAnimation(a, fps)
	}
	data, err := scenefbx.EncodeFBXBinary(w.document(anims, fps, 100/perMetre))
	if err != nil {
		return nil, nil, 0, err
	}
	return data, w.files, tris, nil
}

// fbxUVSets name the UV sets of a geometry, as Blender names those of a new mesh and of a second one.
var fbxUVSets = [2]string{"UVMap", "UVMap1"}

// fbxMaps are the maps a Material has a property for, and the name of their files.
var fbxMaps = []struct {
	slot, file string
	uv         sceneuvsets.Map
	tex        func(m *scenemodel.Material) **scenemodel.Texture
}{
	{"DiffuseColor", "basecolor", sceneuvsets.BaseColor, func(m *scenemodel.Material) **scenemodel.Texture { return &m.BaseColorTexture }},
	{"NormalMap", "normal", sceneuvsets.Normal, func(m *scenemodel.Material) **scenemodel.Texture { return &m.NormalTexture }},
	{"EmissiveColor", "emissive", sceneuvsets.Emissive, func(m *scenemodel.Material) **scenemodel.Texture { return &m.EmissiveTexture }},
	{"ShininessExponent", "roughness", sceneuvsets.MetallicRoughness, func(m *scenemodel.Material) **scenemodel.Texture { return &m.RoughnessTexture }},
}

// fbxTexture is what a Texture record says: its image, where it is read, and the UV set it names, empty in a material that reads the first set alone.
type fbxTexture struct {
	tex *scenemodel.Texture
	at  sceneuvsets.Placement
	set string
}

// fbxVideo is the Video record of an image and the name of the image's file.
type fbxVideo struct {
	id        int64
	file, rel string
}

type fbxWriter struct {
	scale   float64
	opts    sceneexportsolid.SolidOptions
	objects *scenefbx.FbxNode
	conns   *scenefbx.FbxNode
	counts  map[string]int
	nextID  int64
	// models maps each scene node written to its Model; meshModel marks those that already carry a geometry.
	models     map[*scene3d.Node]int64
	meshModel  map[int64]bool
	mats       map[uint32]*sceneexportfbx.FbxMaterial
	matCount   int
	texs       map[fbxTexture]int64
	videos     map[*scenemodel.Texture]fbxVideo
	videoFiles map[string]bool // the videos' file names in lower case, since macOS and Windows keep one file for names that differ in case alone
	// shapes maps a drawable's node to, per geometry, the BlendShapeChannel of each of its morph targets, which weights tracks key.
	shapes map[*scene3d.Node][][]int64
	names  map[string]bool
	files  []sceneexportmesh.MeshFile
	// cams are the cameras of opts.Cameras, and cameras the Model and attribute written for each name.
	cams    []scenecore.ExportCamera
	cameras map[string]fbxCamera
}

func (w *fbxWriter) Id() int64 {
	w.nextID++
	return w.nextID
}

func (w *fbxWriter) Object(kind string, props ...any) *scenefbx.FbxNode {
	w.counts[kind]++
	return w.objects.Add(kind, props...)
}

func (w *fbxWriter) oo(child, parent int64) { w.conns.Add("C", "OO", child, parent) }

func (w *fbxWriter) op(child, parent int64, prop string) { w.conns.Add("C", "OP", child, parent, prop) }

// point is a position in the file unit.
func (w *fbxWriter) Point(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X) * w.scale, float64(v.Y) * w.scale, float64(v.Z) * w.scale}
}

// matrix is m as the 16 column-major doubles FBX stores, its translation in the file unit.
func (w *fbxWriter) Matrix(m math3d.Mat4) []float64 {
	out := make([]float64, 16)
	for i := range 16 {
		out[i] = float64(m[i])
	}
	for i := 12; i < 15; i++ {
		out[i] *= w.scale
	}
	return out
}

// writeModels writes a Model for every node that carries a rigid group, is a joint of a skinned group or is animated by anims, and for their ancestors, parent before child in scene order; a node without a parent is the scene root, which FBX's root object 0 stands for, unless it carries something itself.
func (w *fbxWriter) writeModels(groups []sceneexportfbx.FbxGroup, anims []scenemodel.GLBAnimation) {
	w.meshModel = map[int64]bool{}
	direct := map[*scene3d.Node]bool{}
	joints := map[*scene3d.Node]bool{}
	meshes := map[*scene3d.Node]bool{}
	var tops []*scene3d.Node
	need := func(n *scene3d.Node) {
		if n == nil || direct[n] {
			return
		}
		direct[n] = true
		top := n
		for top.Parent() != nil {
			top = top.Parent()
		}
		if !slices.Contains(tops, top) {
			tops = append(tops, top)
		}
	}
	for _, g := range groups {
		if !g.Skinned {
			need(g.D.Node)
			meshes[g.D.Node] = true
			continue
		}
		for _, j := range g.D.Skin.Joints {
			if j != nil {
				joints[j] = true
				need(j)
			}
		}
	}
	for _, a := range anims {
		for _, ch := range a.Channels {
			need(ch.Node)
		}
	}
	emit := map[*scene3d.Node]bool{}
	for n := range direct {
		emit[n] = true
		for cur := n.Parent(); cur != nil && cur.Parent() != nil; cur = cur.Parent() {
			emit[cur] = true
		}
	}
	var visit func(n *scene3d.Node, parent int64)
	visit = func(n *scene3d.Node, parent int64) {
		if emit[n] {
			kind := "Null"
			switch {
			case joints[n]:
				kind = "LimbNode"
			case meshes[n]:
				kind = "Mesh"
			}
			parent = w.writeModel(n.Name, kind, n.Local, parent)
			w.models[n] = parent
		}
		for _, c := range n.Children() {
			visit(c, parent)
		}
	}
	for _, t := range tops {
		visit(t, 0)
	}
}

// writeModel writes a Model of kind (Mesh, LimbNode or Null) named name with local transform t under parent and returns its id.
func (w *fbxWriter) writeModel(name, kind string, t math3d.Transform, parent int64) int64 {
	if name == "" {
		name = fmt.Sprintf("node_%d", w.counts["Model"]+1)
	}
	id := w.Id()
	m := w.Object("Model", id, scenefbx.FbxName(name, "Model"), kind)
	m.Add("Version", int32(232))
	p := scenefbx.NewProps70(m)
	p.Lcl("Lcl Translation", w.Point(t.Pos))
	p.Lcl("Lcl Rotation", sceneexportfbx.FbxEuler(t.Rot))
	p.Lcl("Lcl Scaling", [3]float64{float64(t.Scale.X), float64(t.Scale.Y), float64(t.Scale.Z)})
	p.Enum("InheritType", 1)
	if kind != "Null" {
		p.Int("DefaultAttributeIndex", 0)
	}
	m.Add("MultiLayer", int32(0))
	m.Add("MultiTake", int32(0))
	m.Add("Shading", true)
	m.Add("Culling", "CullingOff")
	w.oo(id, parent)
	switch kind {
	case "LimbNode":
		aid := w.Id()
		a := w.Object("NodeAttribute", aid, scenefbx.FbxName(name, "NodeAttribute"), "LimbNode")
		scenefbx.NewProps70(a).Double("Size", 1)
		a.Add("TypeFlags", "Skeleton")
		w.oo(aid, id)
	case "Null":
		aid := w.Id()
		a := w.Object("NodeAttribute", aid, scenefbx.FbxName(name, "NodeAttribute"), "Null")
		a.Add("TypeFlags", "Null")
		w.oo(aid, id)
	}
	return id
}

// writeGroup writes g's geometry, the Model that carries it when its node's Model already carries one or the group is skinned, its materials and its deformers.
func (w *fbxWriter) writeGroup(g sceneexportfbx.FbxGroup) error {
	d := g.D
	// A model's sub-mesh is named after its glTF node rather than the object, whose name its parent Model already carries.
	name := d.Node.Name
	if name == "" {
		name = d.Object
	}
	var host int64
	if g.Skinned {
		host = w.writeModel(name, "Mesh", math3d.TransformIdentity(), 0)
	} else {
		host = w.models[d.Node]
		if w.meshModel[host] {
			host = w.writeModel(name, "Mesh", math3d.TransformIdentity(), host)
		}
	}
	w.meshModel[host] = true

	var (
		pos, normals, uvs, uv2s, colors []float64
		pvi, uvIdx, matIdx              []int32
		partBase                        []int
		// rawPos and rawNormals are the mesh-space positions of the control points and the normals of the polygon vertices, from which smoothing is derived.
		rawPos, rawNormals []math3d.Vec3
	)
	hasNormals, hasUVs, hasUV2s, hasColors := true, false, false, false
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		hasNormals = hasNormals && len(p.Mesh.Normals) == len(p.Mesh.Positions)
		hasUVs = hasUVs || len(p.Mesh.UVs) == len(p.Mesh.Positions)
		hasUV2s = hasUV2s || len(p.Mesh.UV2s) == len(p.Mesh.Positions)
		hasColors = hasColors || len(sceneexportfbx.FbxPartColors(p)) == len(p.Mesh.Positions)
	}
	var modelMats []int64
	base := 0
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		m := p.Mesh
		partBase = append(partBase, base)
		for _, v := range m.Positions {
			c := w.Point(v)
			pos = append(pos, c[:]...)
		}
		rawPos = append(rawPos, m.Positions...)
		// FBX puts V's origin at the bottom of the image, glTF and kiln at the top.
		flipped := func(out []float64, set []math3d.Vec2) []float64 {
			for v := range m.Positions {
				var uv math3d.Vec2
				if len(set) == len(m.Positions) {
					uv = set[v]
				}
				out = append(out, float64(uv.X), 1-float64(uv.Y))
			}
			return out
		}
		if hasUVs {
			uvs = flipped(uvs, m.UVs)
		}
		if hasUV2s {
			// A part without the second set reads a map on it at the first.
			second := m.UV2s
			if len(second) != len(m.Positions) {
				second = m.UVs
			}
			uv2s = flipped(uv2s, second)
		}
		if hasColors {
			cols := sceneexportfbx.FbxPartColors(p)
			for v := range m.Positions {
				c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				if len(cols) == len(m.Positions) {
					c = cols[v]
				}
				colors = append(colors, sceneexportfbx.FbxSRGB(c.X), sceneexportfbx.FbxSRGB(c.Y), sceneexportfbx.FbxSRGB(c.Z), float64(c.W))
			}
		}
		mat, err := w.Material(p)
		if err != nil {
			return err
		}
		mi := slices.Index(modelMats, mat)
		if mi < 0 {
			mi = len(modelMats)
			modelMats = append(modelMats, mat)
		}
		for _, poly := range sceneexportfbx.FbxPolygons(m, w.opts.Quads[p]) {
			for k, v := range poly {
				idx := int32(base + v)
				uvIdx = append(uvIdx, idx)
				if k == len(poly)-1 {
					idx = -idx - 1
				}
				pvi = append(pvi, idx)
				if hasNormals {
					n := m.Normals[v]
					normals = append(normals, float64(n.X), float64(n.Y), float64(n.Z))
					rawNormals = append(rawNormals, n)
				}
			}
			matIdx = append(matIdx, int32(mi))
		}
		base += len(m.Positions)
	}

	gid := w.Id()
	geo := w.Object("Geometry", gid, scenefbx.FbxName(name, "Geometry"), "Mesh")
	geo.Add("GeometryVersion", int32(124))
	geo.Add("Vertices", pos)
	geo.Add("PolygonVertexIndex", pvi)
	// Smoothing needs the normals it is derived from; without them the importer computes its own.
	var smoothing []int32
	smoothMapping := "ByPolygon"
	if hasNormals && w.opts.FBXSmoothing != scenefbx.FBXSmoothingOff {
		topo := scenefbx.NewFBXTopology(rawPos, pvi, rawNormals)
		if w.opts.FBXSmoothing == scenefbx.FBXSmoothingEdge {
			var edges []int32
			edges, smoothing = topo.EdgeSmoothing()
			geo.Add("Edges", edges)
			smoothMapping = "ByEdge"
		} else {
			smoothing = topo.FaceSmoothing()
		}
	}
	// Each layer lists one element of a kind, so the second UV set is in a layer of its own.
	var layers []*scenefbx.FbxNode
	elementAt := func(at int32, kind, name string, version int32, mapping, reference string) *scenefbx.FbxNode {
		for int(at) >= len(layers) {
			layer := &scenefbx.FbxNode{Name: "Layer", Props: []any{int32(len(layers))}}
			layer.Add("Version", int32(100))
			layers = append(layers, layer)
		}
		e := geo.Add(kind, at)
		e.Add("Version", version)
		e.Add("Name", name)
		e.Add("MappingInformationType", mapping)
		e.Add("ReferenceInformationType", reference)
		le := layers[at].Add("LayerElement")
		le.Add("Type", kind)
		le.Add("TypedIndex", at)
		return e
	}
	element := func(kind, name string, version int32, mapping, reference string) *scenefbx.FbxNode {
		return elementAt(0, kind, name, version, mapping, reference)
	}
	if hasNormals {
		element("LayerElementNormal", "", 101, "ByPolygonVertex", "Direct").Add("Normals", normals)
	}
	if smoothing != nil {
		element("LayerElementSmoothing", "", 102, smoothMapping, "Direct").Add("Smoothing", smoothing)
	}
	if hasColors {
		e := element("LayerElementColor", "Color", 101, "ByPolygonVertex", "IndexToDirect")
		e.Add("Colors", colors)
		e.Add("ColorIndex", uvIdx)
	}
	if hasUVs {
		e := element("LayerElementUV", fbxUVSets[0], 101, "ByPolygonVertex", "IndexToDirect")
		e.Add("UV", uvs)
		e.Add("UVIndex", uvIdx)
		if hasUV2s {
			e := elementAt(1, "LayerElementUV", fbxUVSets[1], 101, "ByPolygonVertex", "IndexToDirect")
			e.Add("UV", uv2s)
			e.Add("UVIndex", uvIdx)
		}
	}
	element("LayerElementMaterial", "", 101, "ByPolygon", "IndexToDirect").Add("Materials", matIdx)
	geo.Children = append(geo.Children, layers...)
	w.oo(gid, host)
	for _, mat := range modelMats {
		w.oo(mat, host)
	}
	if g.Skinned {
		w.writeSkin(g, name, gid, host, partBase)
	}
	w.writeShapes(g, name, gid, partBase)
	return nil
}

// writeSkin writes the Skin deformer of the skinned group g on geometry gid, one Cluster per joint some vertex weighs on, and the BindPose of the mesh Model mesh and the skin's joints. The mesh sits at the root with the identity transform and its vertices in bind space, so a cluster's TransformLink is its joint's bind matrix, the inverse of its inverse bind matrix, and its Transform the inverse bind matrix itself.
func (w *fbxWriter) writeSkin(g sceneexportfbx.FbxGroup, name string, gid, mesh int64, partBase []int) {
	sk := g.D.Skin
	type influence struct {
		idx []int32
		wt  []float64
	}
	clusters := make([]influence, len(sk.Joints))
	for gi, pi := range g.Parts {
		ps := g.D.Parts[pi].Skin
		for v := range ps.Joints {
			wt := render3d.NormalizeSkinWeights(ps.Weights[v])
			ws := [4]float32{wt.X, wt.Y, wt.Z, wt.W}
			sum := map[int]float64{}
			var order []int
			total := 0.0
			for k := range 4 {
				j := int(ps.Joints[v][k])
				if ws[k] <= 0 || j >= len(sk.Joints) || sk.Joints[j] == nil {
					continue
				}
				if _, ok := sum[j]; !ok {
					order = append(order, j)
				}
				sum[j] += float64(ws[k])
				total += float64(ws[k])
			}
			for _, j := range order {
				clusters[j].idx = append(clusters[j].idx, int32(partBase[gi]+v))
				clusters[j].wt = append(clusters[j].wt, sum[j]/total)
			}
		}
	}
	skinID := w.Id()
	s := w.Object("Deformer", skinID, scenefbx.FbxName(name, "Deformer"), "Skin")
	s.Add("Version", int32(101))
	s.Add("Link_DeformAcuracy", 50.0)
	w.oo(skinID, gid)
	bind := func(j int) math3d.Mat4 {
		if j < len(sk.InverseBind) {
			if m, ok := sk.InverseBind[j].Inverse(); ok {
				return m
			}
		}
		return sk.Joints[j].WorldMatrix()
	}
	type poseNode struct {
		id int64
		m  []float64
	}
	poses := []poseNode{{mesh, w.Matrix(math3d.Mat4Identity())}}
	for j, joint := range sk.Joints {
		if joint == nil {
			continue
		}
		link := bind(j)
		poses = append(poses, poseNode{w.models[joint], w.Matrix(link)})
		if len(clusters[j].idx) == 0 {
			continue
		}
		inv, ok := link.Inverse()
		if !ok {
			inv = math3d.Mat4Identity()
		}
		cid := w.Id()
		c := w.Object("Deformer", cid, scenefbx.FbxName(joint.Name, "SubDeformer"), "Cluster")
		c.Add("Version", int32(100))
		c.Add("UserData", "", "")
		c.Add("Indexes", clusters[j].idx)
		c.Add("Weights", clusters[j].wt)
		c.Add("Transform", w.Matrix(inv))
		c.Add("TransformLink", w.Matrix(link))
		w.oo(cid, skinID)
		w.oo(w.models[joint], cid)
	}
	pid := w.Id()
	pose := w.Object("Pose", pid, scenefbx.FbxName(name, "Pose"), "BindPose")
	pose.Add("Type", "BindPose")
	pose.Add("Version", int32(100))
	pose.Add("NbPoseNodes", int32(len(poses)))
	for _, pn := range poses {
		n := pose.Add("PoseNode")
		n.Add("Node", pn.id)
		n.Add("Matrix", pn.m)
	}
}

// writeShapes writes the morph targets of g's parts as a BlendShape deformer on geometry gid with one BlendShapeChannel and Shape per target, at the drawable's current weights.
func (w *fbxWriter) writeShapes(g sceneexportfbx.FbxGroup, name string, gid int64, partBase []int) {
	d := g.D
	targets := make([][]scenemodel.MorphTarget, len(g.Parts))
	count := 0
	for gi, pi := range g.Parts {
		targets[gi] = d.MorphTargets(pi)
		count = max(count, len(targets[gi]))
	}
	if count == 0 {
		return
	}
	names := d.MorphTargetNames()
	weights := d.MorphWeights()
	bsID := w.Id()
	bs := w.Object("Deformer", bsID, scenefbx.FbxName(name, "Deformer"), "BlendShape")
	bs.Add("Version", int32(100))
	w.oo(bsID, gid)
	channels := make([]int64, count)
	for ti := range count {
		tname := fmt.Sprintf("%d", ti)
		if ti < len(names) && names[ti] != "" {
			tname = names[ti]
		}
		var idx []int32
		var dv, dn []float64
		for gi := range g.Parts {
			if ti >= len(targets[gi]) {
				continue
			}
			t := targets[gi][ti]
			for v, delta := range t.Positions {
				var nd math3d.Vec3
				if v < len(t.Normals) {
					nd = t.Normals[v]
				}
				if delta == (math3d.Vec3{}) && nd == (math3d.Vec3{}) {
					continue
				}
				idx = append(idx, int32(partBase[gi]+v))
				c := w.Point(delta)
				dv = append(dv, c[:]...)
				dn = append(dn, float64(nd.X), float64(nd.Y), float64(nd.Z))
			}
		}
		if len(idx) == 0 {
			// A shape with no vertices is not read by every importer, so a target that moves nothing keeps one zero delta.
			idx, dv, dn = []int32{0}, []float64{0, 0, 0}, []float64{0, 0, 0}
		}
		sid := w.Id()
		s := w.Object("Geometry", sid, scenefbx.FbxName(tname, "Geometry"), "Shape")
		s.Add("Version", int32(100))
		s.Add("Indexes", idx)
		s.Add("Vertices", dv)
		s.Add("Normals", dn)
		cid := w.Id()
		c := w.Object("Deformer", cid, scenefbx.FbxName(tname, "SubDeformer"), "BlendShapeChannel")
		c.Add("Version", int32(100))
		pct := 0.0
		if ti < len(weights) {
			pct = float64(weights[ti]) * 100
		}
		c.Add("DeformPercent", pct)
		c.Add("FullWeights", []float64{100})
		w.oo(cid, bsID)
		w.oo(sid, cid)
		channels[ti] = cid
	}
	w.shapes[d.Node] = append(w.shapes[d.Node], channels)
}

// material returns the FBX Material of p's material, writing it and its maps the first time.
func (w *fbxWriter) Material(p *scenemodel.Part) (int64, error) {
	if m, ok := w.mats[p.MaterialID]; ok {
		return m.Id, nil
	}
	w.matCount++
	name := sceneexportmesh.MaterialName(p, w.opts.MaterialNames)
	if name == "" {
		name = fmt.Sprintf("material_%d", w.matCount)
	}
	for base, n := name, 2; w.names[name]; n++ {
		name = fmt.Sprintf("%s_%d", base, n)
	}
	w.names[name] = true
	id := w.Id()
	w.mats[p.MaterialID] = &sceneexportfbx.FbxMaterial{Id: id, Name: name}
	m := p.Material
	written := sceneexportmesh.WrittenMaps("fbx", "")(&m)
	metallic, roughness := sceneexportmesh.WrittenFactors(&m, written)
	node := w.Object("Material", id, scenefbx.FbxName(name, "Material"), "")
	node.Add("Version", int32(102))
	node.Add("ShadingModel", "Phong")
	node.Add("MultiLayer", int32(0))
	rgb := func(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
	base := rgb(math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z})
	pr := scenefbx.NewProps70(node)
	pr.Color("DiffuseColor", base)
	pr.Number("DiffuseFactor", 1)
	pr.Color("EmissiveColor", rgb(m.Emissive))
	pr.Number("EmissiveFactor", 1)
	pr.Color("AmbientColor", [3]float64{})
	pr.Number("AmbientFactor", 0)
	pr.Color("TransparentColor", base)
	pr.Number("TransparencyFactor", 1-float64(m.BaseColor.W))
	pr.Number("Opacity", float64(m.BaseColor.W))
	pr.Vector3("NormalMap", [3]float64{})
	bump := float64(m.NormalScale)
	if bump == 0 {
		bump = 1
	}
	pr.Double("BumpFactor", bump)
	pr.Color("SpecularColor", [3]float64{1, 1, 1})
	pr.Number("SpecularFactor", 0.25)
	shininess := (1 - float64(roughness)) * 10
	pr.Number("Shininess", shininess*shininess)
	pr.Number("ShininessExponent", shininess*shininess)
	pr.Color("ReflectionColor", base)
	pr.Number("ReflectionFactor", float64(metallic))
	pr.Number("metalness", float64(metallic))
	pr.Number("specular_roughness", float64(roughness))
	w.standardSurface(id, name)
	second := false
	for _, mp := range fbxMaps {
		second = second || slices.Contains(written, mp.tex(&m)) && sceneuvsets.FileUV(&m, mp.uv, false).UVSet == 1
	}
	for _, mp := range fbxMaps {
		if !slices.Contains(written, mp.tex(&m)) {
			continue
		}
		uv := sceneuvsets.FileUV(&m, mp.uv, false)
		t := fbxTexture{tex: *mp.tex(&m), at: sceneuvsets.PlacementOf(uv.Transform)}
		if second {
			t.set = fbxUVSets[uv.UVSet]
		}
		tid, err := w.Texture(t, sceneexportfbx.FbxFileName(name)+"_"+mp.file, mp.slot == "DiffuseColor")
		if err != nil {
			return 0, err
		}
		w.op(tid, id, mp.slot)
		if mp.slot == "ShininessExponent" {
			w.op(tid, id, "specular_roughness")
		}
	}
	return id, nil
}

// fbxStandardSurface are the parameters of Autodesk's Standard Surface and the properties of a Material that hold them.
var fbxStandardSurface = [][2]string{
	{"base", "DiffuseFactor"},
	{"base_color", "DiffuseColor"},
	{"metalness", "metalness"},
	{"specular_roughness", "specular_roughness"},
	{"emission", "EmissiveFactor"},
	{"emission_color", "EmissiveColor"},
	{"opacity", "Opacity"},
	{"NormalMap", "NormalMap"},
}

// standardSurface says that Material id, named name, is a Standard Surface as well as a Phong material: an Implementation carries the material, as the FBX SDK writes a shader, and a BindingTable names the property that holds each parameter. FBX has no metallic of its own, and readers built on ufbx, Blender 5's importer among them, take metallic and opacity from the shader alone and leave out a Phong material's ReflectionFactor and Opacity.
func (w *fbxWriter) standardSurface(id int64, name string) {
	impl, table := w.Id(), w.Id()
	const root = "standard_surface"
	shader := w.Object("Implementation", impl, scenefbx.FbxName(name, "Implementation"), "")
	shader.Add("Version", int32(100))
	pr := scenefbx.NewProps70(shader)
	pr.Str("ShaderLanguage", "OSL")
	pr.Str("ShaderLanguageVersion", "1.0")
	pr.Str("RenderAPI", "OSL")
	pr.Str("RenderAPIVersion", "1.0")
	pr.Str("RootBindingName", root)
	bindings := w.Object("BindingTable", table, scenefbx.FbxName(root, "BindingTable"), "")
	bindings.Add("Version", int32(100))
	pr = scenefbx.NewProps70(bindings)
	pr.Str("TargetName", root)
	pr.Str("TargetType", "shader")
	for _, b := range fbxStandardSurface {
		bindings.Add("Entry", b[1], "FbxPropertyEntry", b[0], "FbxSemanticEntry")
	}
	w.oo(id, impl)
	w.oo(table, impl)
}

// video returns the Video of t, writing it and its PNG, named file, the first time.
func (w *fbxWriter) video(t *scenemodel.Texture, file string) (fbxVideo, error) {
	if v, ok := w.videos[t]; ok {
		return v, nil
	}
	var img bytes.Buffer
	if err := png.Encode(&img, t.Image); err != nil {
		return fbxVideo{}, fmt.Errorf("scene: encode the %s map: %w", file, err)
	}
	for base, n := file, 2; w.videoFiles[strings.ToLower(file)]; n++ {
		file = fmt.Sprintf("%s_%d", base, n)
	}
	w.videoFiles[strings.ToLower(file)] = true
	rel := file + ".png"
	if w.opts.MapPrefix != "" {
		rel = w.opts.MapPrefix + "_" + rel
		w.files = append(w.files, sceneexportmesh.MeshFile{Name: rel, Data: img.Bytes()})
	}
	vid := w.Id()
	v := w.Object("Video", vid, scenefbx.FbxName(file, "Video"), "Clip")
	v.Add("Type", "Clip")
	scenefbx.NewProps70(v).Set("Path", "KString", "XRefUrl", "", rel)
	v.Add("UseMipMap", int32(0))
	v.Add("Filename", rel)
	v.Add("RelativeFilename", rel)
	if w.opts.MapPrefix == "" {
		v.Add("Content", img.Bytes())
	}
	w.videos[t] = fbxVideo{vid, file, rel}
	return w.videos[t], nil
}

// texture returns the FBX Texture t, writing it, its Video and its PNG, named file, the first time.
func (w *fbxWriter) Texture(t fbxTexture, file string, alpha bool) (int64, error) {
	if id, ok := w.texs[t]; ok {
		return id, nil
	}
	vid, err := w.video(t.tex, file)
	if err != nil {
		return 0, err
	}
	tid := w.Id()
	tx := w.Object("Texture", tid, scenefbx.FbxName(file, "Texture"), "")
	tx.Add("Type", "TextureVideoClip")
	tx.Add("Version", int32(202))
	tx.Add("TextureName", scenefbx.FbxName(file, "Texture"))
	pr := scenefbx.NewProps70(tx)
	src := int32(0)
	if alpha {
		src = 2
	}
	pr.Enum("AlphaSource", src)
	pr.Enum("CurrentMappingType", 0)
	pr.Enum("WrapModeU", 0)
	pr.Enum("WrapModeV", 0)
	if t.set != "" {
		pr.Str("UVSet", t.set)
	}
	if !t.at.IsIdentity() {
		vector := func(name string, x, y, z float64) { pr.Set(name, "Vector", "", "A", x, y, z) }
		vector("Translation", t.at.Offset[0], t.at.Offset[1], 0)
		vector("Rotation", 0, 0, t.at.Rotation)
		vector("Scaling", t.at.Scale[0], t.at.Scale[1], 1)
	}
	pr.Bool("UseMaterial", true)
	pr.Bool("UseMipMap", false)
	tx.Add("Media", scenefbx.FbxName(vid.file, "Video"))
	tx.Add("FileName", vid.rel)
	tx.Add("RelativeFilename", vid.rel)
	tx.Add("ModelUVTranslation", 0.0, 0.0)
	tx.Add("ModelUVScaling", 1.0, 1.0)
	tx.Add("Texture_Alpha_Source", "None")
	tx.Add("Cropping", int32(0), int32(0), int32(0), int32(0))
	w.oo(vid.id, tid)
	w.texs[t] = tid
	return tid, nil
}

// writeAnimation writes clip a as an AnimationStack with one AnimationLayer holding a curve node per TRS track of a node with a Model and per morph channel of a weights track, and the curves of the cameras keyed in a.
func (w *fbxWriter) writeAnimation(a scenemodel.GLBAnimation, fps float64) {
	if len(a.Times) == 0 {
		return
	}
	keys := make([]int64, len(a.Times))
	for i, t := range a.Times {
		keys[i] = sceneexportfbx.FbxTime(t, fps)
	}
	name := a.Name
	sid := w.Id()
	st := w.Object("AnimationStack", sid, scenefbx.FbxName(name, "AnimStack"), "")
	sp := scenefbx.NewProps70(st)
	sp.Time("LocalStart", keys[0])
	sp.Time("LocalStop", keys[len(keys)-1])
	sp.Time("ReferenceStart", keys[0])
	sp.Time("ReferenceStop", keys[len(keys)-1])
	lid := w.Id()
	w.Object("AnimationLayer", lid, scenefbx.FbxName("BaseLayer", "AnimLayer"), "")
	w.oo(lid, sid)
	curveNode := func(name string, keys []int64, target int64, prop string, axes []string, values [][]float64) {
		cn := w.Id()
		node := w.Object("AnimationCurveNode", cn, scenefbx.FbxName(name, "AnimCurveNode"), "")
		p := scenefbx.NewProps70(node)
		for k, ax := range axes {
			p.Number("d|"+ax, values[k][0])
		}
		w.oo(cn, lid)
		w.op(cn, target, prop)
		for k, ax := range axes {
			vals := make([]float32, len(values[k]))
			for i, v := range values[k] {
				vals[i] = float32(v)
			}
			c := w.Id()
			curve := w.Object("AnimationCurve", c, scenefbx.FbxName("", "AnimCurve"), "")
			curve.Add("Default", values[k][0])
			curve.Add("KeyVer", int32(4008))
			curve.Add("KeyTime", keys)
			curve.Add("KeyValueFloat", vals)
			// Linear interpolation with the tangent flags Blender writes, one attribute shared by every key.
			curve.Add("KeyAttrFlags", []int32{1<<2 | 1<<8 | 1<<13 | 1<<14})
			curve.Add("KeyAttrDataFloat", []float32{0, 0, 9.419963346924634e-30, 0})
			curve.Add("KeyAttrRefCount", []int32{int32(len(keys))})
			w.op(c, cn, "d|"+ax)
		}
	}
	xyz := []string{"X", "Y", "Z"}
	n := len(a.Times)
	for _, ch := range a.Channels {
		model, ok := w.models[ch.Node]
		if ch.Node == nil || !ok {
			if ch.Path != scenemodel.GLBPathWeights {
				continue
			}
		}
		vals := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			if len(ch.Translations) != n {
				continue
			}
			for i, t := range ch.Translations {
				c := w.Point(t)
				vals[0][i], vals[1][i], vals[2][i] = c[0], c[1], c[2]
			}
			curveNode("T", keys, model, "Lcl Translation", xyz, vals)
		case scenemodel.GLBPathRotation:
			if len(ch.Rotations) != n {
				continue
			}
			var prev [3]float64
			for i, q := range ch.Rotations {
				e := sceneexportfbx.FbxEuler(q)
				if i > 0 {
					e = sceneexportfbx.FbxEulerCompatible(e, prev)
				}
				prev = e
				vals[0][i], vals[1][i], vals[2][i] = e[0], e[1], e[2]
			}
			curveNode("R", keys, model, "Lcl Rotation", xyz, vals)
		case scenemodel.GLBPathScale:
			if len(ch.Scales) != n {
				continue
			}
			for i, s := range ch.Scales {
				vals[0][i], vals[1][i], vals[2][i] = float64(s.X), float64(s.Y), float64(s.Z)
			}
			curveNode("S", keys, model, "Lcl Scaling", xyz, vals)
		case scenemodel.GLBPathWeights:
			if len(ch.Weights) != n {
				continue
			}
			for _, channels := range w.shapes[ch.Node] {
				for ti, cid := range channels {
					pct := make([]float64, n)
					for i, ws := range ch.Weights {
						if ti < len(ws) {
							pct[i] = float64(ws[ti]) * 100
						}
					}
					curveNode("DeformPercent", keys, cid, "DeformPercent", []string{"DeformPercent"}, [][]float64{pct})
				}
			}
		}
	}
	w.cameraCurves(a.Name, fps, curveNode)
}

// document assembles the top-level records around the objects and connections written: header extension, global settings with the axes, unit and frame rate, document, definitions and takes.
func (w *fbxWriter) document(anims []scenemodel.GLBAnimation, fps, unitScaleFactor float64) []*scenefbx.FbxNode {
	header := &scenefbx.FbxNode{Name: "FBXHeaderExtension"}
	header.Add("FBXHeaderVersion", int32(1003))
	header.Add("FBXVersion", int32(scenefbx.FbxVersion))
	header.Add("EncryptionType", int32(0))
	ts := header.Add("CreationTimeStamp")
	ts.Add("Version", int32(1000))
	for _, f := range []struct {
		name string
		v    int32
	}{{"Year", 1970}, {"Month", 1}, {"Day", 1}, {"Hour", 10}, {"Minute", 0}, {"Second", 0}, {"Millisecond", 0}} {
		ts.Add(f.name, f.v)
	}
	header.Add("Creator", "kiln")
	info := header.Add("SceneInfo", scenefbx.FbxName("GlobalInfo", "SceneInfo"), "UserData")
	info.Add("Type", "UserData")
	info.Add("Version", int32(100))
	meta := info.Add("MetaData")
	meta.Add("Version", int32(100))
	for _, k := range []string{"Title", "Subject", "Author", "Keywords", "Revision", "Comment"} {
		meta.Add(k, "")
	}
	ip := scenefbx.NewProps70(info)
	ip.Str("Original|ApplicationVendor", "nsgo-dev")
	ip.Str("Original|ApplicationName", "kiln")

	timeMode := int32(14)
	switch fps {
	case 120:
		timeMode = 1
	case 100:
		timeMode = 2
	case 60:
		timeMode = 3
	case 50:
		timeMode = 4
	case 48:
		timeMode = 5
	case 30:
		timeMode = 6
	case 25:
		timeMode = 10
	case 24:
		timeMode = 11
	}
	rate := fps
	if rate == 0 {
		rate, timeMode = 24, 11
	}
	start, stop := int64(0), int64(scenefbx.FbxKTime)
	stackName := ""
	for _, a := range anims {
		if len(a.Times) > 0 {
			start, stop = sceneexportfbx.FbxTime(a.Times[0], fps), sceneexportfbx.FbxTime(a.Times[len(a.Times)-1], fps)
			stackName = a.Name
			break
		}
	}
	gs := &scenefbx.FbxNode{Name: "GlobalSettings"}
	gs.Add("Version", int32(1000))
	gp := scenefbx.NewProps70(gs)
	gp.Int("UpAxis", 1)
	gp.Int("UpAxisSign", 1)
	gp.Int("FrontAxis", 2)
	gp.Int("FrontAxisSign", 1)
	gp.Int("CoordAxis", 0)
	gp.Int("CoordAxisSign", 1)
	gp.Int("OriginalUpAxis", 1)
	gp.Int("OriginalUpAxisSign", 1)
	gp.Double("UnitScaleFactor", unitScaleFactor)
	gp.Double("OriginalUnitScaleFactor", unitScaleFactor)
	gp.ColorRGB("AmbientColor", [3]float64{})
	gp.Str("DefaultCamera", "Producer Perspective")
	gp.Enum("TimeMode", timeMode)
	gp.Enum("TimeProtocol", 2)
	gp.Enum("SnapOnFrameMode", 0)
	gp.Time("TimeSpanStart", start)
	gp.Time("TimeSpanStop", stop)
	gp.Double("CustomFrameRate", rate)
	gp.Set("TimeMarker", "Compound", "", "")
	gp.Int("CurrentTimeMarker", -1)

	docs := &scenefbx.FbxNode{Name: "Documents"}
	docs.Add("Count", int32(1))
	doc := docs.Add("Document", w.Id(), "Scene", "Scene")
	dp := scenefbx.NewProps70(doc)
	dp.Set("SourceObject", "object", "", "")
	dp.Str("ActiveAnimStackName", stackName)
	doc.Add("RootNode", int64(0))

	defs := &scenefbx.FbxNode{Name: "Definitions"}
	defs.Add("Version", int32(100))
	kinds := []string{"GlobalSettings", "Model", "NodeAttribute", "Geometry", "Material", "Implementation", "BindingTable", "Texture", "Video", "Deformer", "Pose", "AnimationStack", "AnimationLayer", "AnimationCurveNode", "AnimationCurve"}
	w.counts["GlobalSettings"] = 1
	total := 0
	for _, k := range kinds {
		total += w.counts[k]
	}
	defs.Add("Count", int32(total))
	for _, k := range kinds {
		if c := w.counts[k]; c > 0 {
			defs.Add("ObjectType", k).Add("Count", int32(c))
		}
	}

	takes := &scenefbx.FbxNode{Name: "Takes"}
	takes.Add("Current", stackName)
	for _, a := range anims {
		if len(a.Times) == 0 {
			continue
		}
		t0, t1 := sceneexportfbx.FbxTime(a.Times[0], fps), sceneexportfbx.FbxTime(a.Times[len(a.Times)-1], fps)
		tk := takes.Add("Take", a.Name)
		tk.Add("FileName", a.Name+".tak")
		tk.Add("LocalTime", t0, t1)
		tk.Add("ReferenceTime", t0, t1)
	}

	return []*scenefbx.FbxNode{
		header,
		{Name: "FileId", Props: []any{slices.Clone(scenefbx.FbxFileID)}},
		{Name: "CreationTime", Props: []any{scenefbx.FbxTimeID}},
		{Name: "Creator", Props: []any{"kiln"}},
		gs,
		docs,
		{Name: "References"},
		defs,
		w.objects,
		w.conns,
		takes,
	}
}
