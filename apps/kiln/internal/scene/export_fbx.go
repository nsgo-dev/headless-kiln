package scene

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// EncodeFBX serializes b to binary FBX 7.4 for Unity and Unreal, laid out as Blender's FBX exporter (io_scene_fbx) writes it: Y up, in opts.Unit (metres by default, declared as UnitScaleFactor 100, centimetres per unit, as Blender's default "FBX Units Scale" does). Every scene node that carries a visible mesh, a joint or an animated track becomes a Model under its parent with its local transform, rigid meshes in their node's space with quads where opts.Quads pairs triangles, normals, the smoothing opts.FBXSmoothing derives from them, UVs, vertex colours and one material per part; skinned parts become a Mesh at the root in their bind space with a Skin deformer, one Cluster per joint that weighs on them, LimbNode joints and a BindPose; morph targets become a BlendShape with one channel and Shape per target. Each clip of anims is an AnimationStack whose curves key the T, R (Euler XYZ degrees, kept continuous) and S of its nodes and the DeformPercent of morph channels; tracks on nodes the file has no Model for are left out. opts.Cameras become camera Models at the root (writeCameras), keyed in the stack of their clip.
// Materials carry the Phong properties Blender writes from a principled material, and with opts.MapPrefix set their base colour, normal, emissive and roughness maps are written as the PNG files <MapPrefix>_<material>_<map>.png, which the FBX names by relative path and which are returned as the files to write beside it; without it the PNGs are embedded in the FBX. The metallic-roughness, occlusion and transmission maps are left out (MeshFormatDrops).
// Returns the FBX bytes, those files and the exported triangle count.
func EncodeFBX(b *scenemodel.Built, anims []scenemodel.GLBAnimation, opts SolidOptions) ([]byte, []MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	unit := opts.Unit
	if unit == "" {
		unit = "m"
	}
	perMetre, err := unitScale(unit)
	if err != nil {
		return nil, nil, 0, err
	}
	if opts.Up != "" && opts.Up != "y" {
		return nil, nil, 0, fmt.Errorf("scene: an FBX file is written Y-up, not %s-up", opts.Up)
	}
	if opts.FBXSmoothing == "" {
		opts.FBXSmoothing = FBXSmoothingFace
	}
	if _, err := ParseFBXSmoothing(string(opts.FBXSmoothing)); err != nil {
		return nil, nil, 0, fmt.Errorf("scene: %w", err)
	}
	w := &fbxWriter{
		scale:   perMetre,
		opts:    opts,
		objects: &fbxNode{name: "Objects"},
		conns:   &fbxNode{name: "Connections"},
		counts:  map[string]int{},
		models:  map[*scene3d.Node]int64{},
		mats:    map[uint32]*fbxMaterial{},
		texs:    map[*scenemodel.Texture]int64{},
		shapes:  map[*scene3d.Node][][]int64{},
		names:   map[string]bool{},
		nextID:  1_000_000,
	}
	groups := fbxGroups(b)
	tris := 0
	for _, g := range groups {
		tris += g.triangles(opts.Quads)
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
	fps := fbxFrameRate(anims)
	anims = slices.Clone(anims)
	for i := range anims {
		if anims[i].Name == "" {
			anims[i].Name = fmt.Sprintf("animation_%d", i+1)
		}
	}
	for _, a := range anims {
		w.writeAnimation(a, fps)
	}
	data, err := encodeFBXBinary(w.document(anims, fps, 100/perMetre))
	if err != nil {
		return nil, nil, 0, err
	}
	return data, w.files, tris, nil
}

// fbxGroup is the parts of one drawable written as one FBX geometry: its rigid parts, in the space of its node, or its skinned parts, in their bind space.
type fbxGroup struct {
	d       *scenemodel.Drawable
	parts   []int
	skinned bool
}

func fbxGroups(b *scenemodel.Built) []fbxGroup {
	var out []fbxGroup
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		rigid := fbxGroup{d: d}
		skinned := fbxGroup{d: d, skinned: true}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			if partSkinned(d, p) && skinLengthsMatch(p) {
				skinned.parts = append(skinned.parts, pi)
			} else {
				rigid.parts = append(rigid.parts, pi)
			}
		}
		if len(rigid.parts) > 0 {
			out = append(out, rigid)
		}
		if len(skinned.parts) > 0 {
			out = append(out, skinned)
		}
	}
	return out
}

// fbxPolygons returns the polygons of m as vertex index lists: the first quads triangle pairs as quads, as EncodeOBJ writes them, then the remaining triangles; polygons naming a vertex past the mesh are dropped.
func fbxPolygons(m render3d.Mesh, quads int) [][]int {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	corner := func(ti, k int) int {
		if indexed {
			return int(m.Indices[ti*3+k])
		}
		return ti*3 + k
	}
	n := len(m.Positions)
	inRange := func(q []int) bool { return !slices.ContainsFunc(q, func(i int) bool { return i >= n }) }
	quads = min(quads, triCount/2)
	var out [][]int
	for qi := range quads {
		t0, t1 := 2*qi, 2*qi+1
		if q := []int{corner(t0, 0), corner(t1, 2), corner(t0, 1), corner(t0, 2)}; inRange(q) {
			out = append(out, q)
		}
	}
	for ti := 2 * quads; ti < triCount; ti++ {
		if t := []int{corner(ti, 0), corner(ti, 1), corner(ti, 2)}; inRange(t) {
			out = append(out, t)
		}
	}
	return out
}

func (g fbxGroup) triangles(quads map[*scenemodel.Part]int) int {
	n := 0
	for _, pi := range g.parts {
		for _, poly := range fbxPolygons(g.d.Parts[pi].Mesh, quads[&g.d.Parts[pi]]) {
			n += len(poly) - 2
		}
	}
	return n
}

type fbxMaterial struct {
	id   int64
	name string
}

type fbxWriter struct {
	scale   float64
	opts    SolidOptions
	objects *fbxNode
	conns   *fbxNode
	counts  map[string]int
	nextID  int64
	// models maps each scene node written to its Model; meshModel marks those that already carry a geometry.
	models    map[*scene3d.Node]int64
	meshModel map[int64]bool
	mats      map[uint32]*fbxMaterial
	matCount  int
	texs      map[*scenemodel.Texture]int64
	// shapes maps a drawable's node to, per geometry, the BlendShapeChannel of each of its morph targets, which weights tracks key.
	shapes map[*scene3d.Node][][]int64
	names  map[string]bool
	files  []MeshFile
	// cams are the cameras of opts.Cameras, and cameras the Model and attribute written for each name.
	cams    []ExportCamera
	cameras map[string]fbxCamera
}

func (w *fbxWriter) id() int64 {
	w.nextID++
	return w.nextID
}

func (w *fbxWriter) object(kind string, props ...any) *fbxNode {
	w.counts[kind]++
	return w.objects.add(kind, props...)
}

func (w *fbxWriter) oo(child, parent int64) { w.conns.add("C", "OO", child, parent) }

func (w *fbxWriter) op(child, parent int64, prop string) { w.conns.add("C", "OP", child, parent, prop) }

// point is a position in the file unit.
func (w *fbxWriter) point(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X) * w.scale, float64(v.Y) * w.scale, float64(v.Z) * w.scale}
}

// matrix is m as the 16 column-major doubles FBX stores, its translation in the file unit.
func (w *fbxWriter) matrix(m math3d.Mat4) []float64 {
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
func (w *fbxWriter) writeModels(groups []fbxGroup, anims []scenemodel.GLBAnimation) {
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
		if !g.skinned {
			need(g.d.Node)
			meshes[g.d.Node] = true
			continue
		}
		for _, j := range g.d.Skin.Joints {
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
	id := w.id()
	m := w.object("Model", id, fbxName(name, "Model"), kind)
	m.add("Version", int32(232))
	p := newProps70(m)
	p.lcl("Lcl Translation", w.point(t.Pos))
	p.lcl("Lcl Rotation", fbxEuler(t.Rot))
	p.lcl("Lcl Scaling", [3]float64{float64(t.Scale.X), float64(t.Scale.Y), float64(t.Scale.Z)})
	p.enum("InheritType", 1)
	if kind != "Null" {
		p.int("DefaultAttributeIndex", 0)
	}
	m.add("MultiLayer", int32(0))
	m.add("MultiTake", int32(0))
	m.add("Shading", true)
	m.add("Culling", "CullingOff")
	w.oo(id, parent)
	switch kind {
	case "LimbNode":
		aid := w.id()
		a := w.object("NodeAttribute", aid, fbxName(name, "NodeAttribute"), "LimbNode")
		newProps70(a).double("Size", 1)
		a.add("TypeFlags", "Skeleton")
		w.oo(aid, id)
	case "Null":
		aid := w.id()
		a := w.object("NodeAttribute", aid, fbxName(name, "NodeAttribute"), "Null")
		a.add("TypeFlags", "Null")
		w.oo(aid, id)
	}
	return id
}

// writeGroup writes g's geometry, the Model that carries it when its node's Model already carries one or the group is skinned, its materials and its deformers.
func (w *fbxWriter) writeGroup(g fbxGroup) error {
	d := g.d
	// A model's sub-mesh is named after its glTF node rather than the object, whose name its parent Model already carries.
	name := d.Node.Name
	if name == "" {
		name = d.Object
	}
	var host int64
	if g.skinned {
		host = w.writeModel(name, "Mesh", math3d.TransformIdentity(), 0)
	} else {
		host = w.models[d.Node]
		if w.meshModel[host] {
			host = w.writeModel(name, "Mesh", math3d.TransformIdentity(), host)
		}
	}
	w.meshModel[host] = true

	var (
		pos, normals, uvs, colors []float64
		pvi, uvIdx, matIdx        []int32
		partBase                  []int
		// rawPos and rawNormals are the mesh-space positions of the control points and the normals of the polygon vertices, from which smoothing is derived.
		rawPos, rawNormals []math3d.Vec3
	)
	hasNormals, hasUVs, hasColors := true, false, false
	for _, pi := range g.parts {
		p := &d.Parts[pi]
		hasNormals = hasNormals && len(p.Mesh.Normals) == len(p.Mesh.Positions)
		hasUVs = hasUVs || len(p.Mesh.UVs) == len(p.Mesh.Positions)
		hasColors = hasColors || len(fbxPartColors(p)) == len(p.Mesh.Positions)
	}
	var modelMats []int64
	base := 0
	for _, pi := range g.parts {
		p := &d.Parts[pi]
		m := p.Mesh
		partBase = append(partBase, base)
		for _, v := range m.Positions {
			c := w.point(v)
			pos = append(pos, c[:]...)
		}
		rawPos = append(rawPos, m.Positions...)
		if hasUVs {
			for v := range m.Positions {
				var uv math3d.Vec2
				if len(m.UVs) == len(m.Positions) {
					uv = m.UVs[v]
				}
				// FBX puts V's origin at the bottom of the image, glTF and kiln at the top.
				uvs = append(uvs, float64(uv.X), 1-float64(uv.Y))
			}
		}
		if hasColors {
			cols := fbxPartColors(p)
			for v := range m.Positions {
				c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				if len(cols) == len(m.Positions) {
					c = cols[v]
				}
				colors = append(colors, fbxSRGB(c.X), fbxSRGB(c.Y), fbxSRGB(c.Z), float64(c.W))
			}
		}
		mat, err := w.material(p)
		if err != nil {
			return err
		}
		mi := slices.Index(modelMats, mat)
		if mi < 0 {
			mi = len(modelMats)
			modelMats = append(modelMats, mat)
		}
		for _, poly := range fbxPolygons(m, w.opts.Quads[p]) {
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

	gid := w.id()
	geo := w.object("Geometry", gid, fbxName(name, "Geometry"), "Mesh")
	geo.add("GeometryVersion", int32(124))
	geo.add("Vertices", pos)
	geo.add("PolygonVertexIndex", pvi)
	// Smoothing needs the normals it is derived from; without them the importer computes its own.
	var smoothing []int32
	smoothMapping := "ByPolygon"
	if hasNormals && w.opts.FBXSmoothing != FBXSmoothingOff {
		topo := newFBXTopology(rawPos, pvi, rawNormals)
		if w.opts.FBXSmoothing == FBXSmoothingEdge {
			var edges []int32
			edges, smoothing = topo.edgeSmoothing()
			geo.add("Edges", edges)
			smoothMapping = "ByEdge"
		} else {
			smoothing = topo.faceSmoothing()
		}
	}
	layer := &fbxNode{name: "Layer", props: []any{int32(0)}}
	layer.add("Version", int32(100))
	element := func(kind, name string, version int32, mapping, reference string) *fbxNode {
		e := geo.add(kind, int32(0))
		e.add("Version", version)
		e.add("Name", name)
		e.add("MappingInformationType", mapping)
		e.add("ReferenceInformationType", reference)
		le := layer.add("LayerElement")
		le.add("Type", kind)
		le.add("TypedIndex", int32(0))
		return e
	}
	if hasNormals {
		element("LayerElementNormal", "", 101, "ByPolygonVertex", "Direct").add("Normals", normals)
	}
	if smoothing != nil {
		element("LayerElementSmoothing", "", 102, smoothMapping, "Direct").add("Smoothing", smoothing)
	}
	if hasColors {
		e := element("LayerElementColor", "Color", 101, "ByPolygonVertex", "IndexToDirect")
		e.add("Colors", colors)
		e.add("ColorIndex", uvIdx)
	}
	if hasUVs {
		e := element("LayerElementUV", "UVMap", 101, "ByPolygonVertex", "IndexToDirect")
		e.add("UV", uvs)
		e.add("UVIndex", uvIdx)
	}
	element("LayerElementMaterial", "", 101, "ByPolygon", "IndexToDirect").add("Materials", matIdx)
	geo.children = append(geo.children, layer)
	w.oo(gid, host)
	for _, mat := range modelMats {
		w.oo(mat, host)
	}
	if g.skinned {
		w.writeSkin(g, name, gid, host, partBase)
	}
	w.writeShapes(g, name, gid, partBase)
	return nil
}

// fbxPartColors returns the linear vertex colours of p, nil when it has none.
func fbxPartColors(p *scenemodel.Part) []math3d.Vec4 {
	if len(p.VertexColors) == len(p.Mesh.Positions) {
		return p.VertexColors
	}
	if len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
		return p.Mesh.LinearColors
	}
	return nil
}

// fbxSRGB encodes a linear colour channel, clamped to [0, 1], as the sRGB FBX vertex colours are read as.
func fbxSRGB(c float32) float64 {
	return linearToSRGB(math.Max(0, math.Min(1, float64(c))))
}

// writeSkin writes the Skin deformer of the skinned group g on geometry gid, one Cluster per joint some vertex weighs on, and the BindPose of the mesh Model mesh and the skin's joints. The mesh sits at the root with the identity transform and its vertices in bind space, so a cluster's TransformLink is its joint's bind matrix, the inverse of its inverse bind matrix, and its Transform the inverse bind matrix itself.
func (w *fbxWriter) writeSkin(g fbxGroup, name string, gid, mesh int64, partBase []int) {
	sk := g.d.Skin
	type influence struct {
		idx []int32
		wt  []float64
	}
	clusters := make([]influence, len(sk.Joints))
	for gi, pi := range g.parts {
		ps := g.d.Parts[pi].Skin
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
	skinID := w.id()
	s := w.object("Deformer", skinID, fbxName(name, "Deformer"), "Skin")
	s.add("Version", int32(101))
	s.add("Link_DeformAcuracy", 50.0)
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
	poses := []poseNode{{mesh, w.matrix(math3d.Mat4Identity())}}
	for j, joint := range sk.Joints {
		if joint == nil {
			continue
		}
		link := bind(j)
		poses = append(poses, poseNode{w.models[joint], w.matrix(link)})
		if len(clusters[j].idx) == 0 {
			continue
		}
		inv, ok := link.Inverse()
		if !ok {
			inv = math3d.Mat4Identity()
		}
		cid := w.id()
		c := w.object("Deformer", cid, fbxName(joint.Name, "SubDeformer"), "Cluster")
		c.add("Version", int32(100))
		c.add("UserData", "", "")
		c.add("Indexes", clusters[j].idx)
		c.add("Weights", clusters[j].wt)
		c.add("Transform", w.matrix(inv))
		c.add("TransformLink", w.matrix(link))
		w.oo(cid, skinID)
		w.oo(w.models[joint], cid)
	}
	pid := w.id()
	pose := w.object("Pose", pid, fbxName(name, "Pose"), "BindPose")
	pose.add("Type", "BindPose")
	pose.add("Version", int32(100))
	pose.add("NbPoseNodes", int32(len(poses)))
	for _, pn := range poses {
		n := pose.add("PoseNode")
		n.add("Node", pn.id)
		n.add("Matrix", pn.m)
	}
}

// writeShapes writes the morph targets of g's parts as a BlendShape deformer on geometry gid with one BlendShapeChannel and Shape per target, at the drawable's current weights.
func (w *fbxWriter) writeShapes(g fbxGroup, name string, gid int64, partBase []int) {
	d := g.d
	targets := make([][]scenemodel.MorphTarget, len(g.parts))
	count := 0
	for gi, pi := range g.parts {
		targets[gi] = d.MorphTargets(pi)
		count = max(count, len(targets[gi]))
	}
	if count == 0 {
		return
	}
	names := d.MorphTargetNames()
	weights := d.MorphWeights()
	bsID := w.id()
	bs := w.object("Deformer", bsID, fbxName(name, "Deformer"), "BlendShape")
	bs.add("Version", int32(100))
	w.oo(bsID, gid)
	channels := make([]int64, count)
	for ti := range count {
		tname := fmt.Sprintf("%d", ti)
		if ti < len(names) && names[ti] != "" {
			tname = names[ti]
		}
		var idx []int32
		var dv, dn []float64
		for gi := range g.parts {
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
				c := w.point(delta)
				dv = append(dv, c[:]...)
				dn = append(dn, float64(nd.X), float64(nd.Y), float64(nd.Z))
			}
		}
		if len(idx) == 0 {
			// A shape with no vertices is not read by every importer, so a target that moves nothing keeps one zero delta.
			idx, dv, dn = []int32{0}, []float64{0, 0, 0}, []float64{0, 0, 0}
		}
		sid := w.id()
		s := w.object("Geometry", sid, fbxName(tname, "Geometry"), "Shape")
		s.add("Version", int32(100))
		s.add("Indexes", idx)
		s.add("Vertices", dv)
		s.add("Normals", dn)
		cid := w.id()
		c := w.object("Deformer", cid, fbxName(tname, "SubDeformer"), "BlendShapeChannel")
		c.add("Version", int32(100))
		pct := 0.0
		if ti < len(weights) {
			pct = float64(weights[ti]) * 100
		}
		c.add("DeformPercent", pct)
		c.add("FullWeights", []float64{100})
		w.oo(cid, bsID)
		w.oo(sid, cid)
		channels[ti] = cid
	}
	w.shapes[d.Node] = append(w.shapes[d.Node], channels)
}

// material returns the FBX Material of p's material, writing it and its maps the first time.
func (w *fbxWriter) material(p *scenemodel.Part) (int64, error) {
	if m, ok := w.mats[p.MaterialID]; ok {
		return m.id, nil
	}
	w.matCount++
	name := w.opts.MaterialNames[p.MaterialID]
	if name == "" {
		name = p.Material.Name
	}
	if name == "" {
		name = fmt.Sprintf("material_%d", w.matCount)
	}
	for base, n := name, 2; w.names[name]; n++ {
		name = fmt.Sprintf("%s_%d", base, n)
	}
	w.names[name] = true
	id := w.id()
	w.mats[p.MaterialID] = &fbxMaterial{id: id, name: name}
	m := p.Material
	node := w.object("Material", id, fbxName(name, "Material"), "")
	node.add("Version", int32(102))
	node.add("ShadingModel", "Phong")
	node.add("MultiLayer", int32(0))
	rgb := func(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
	base := rgb(math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z})
	pr := newProps70(node)
	pr.color("DiffuseColor", base)
	pr.number("DiffuseFactor", 1)
	pr.color("EmissiveColor", rgb(m.Emissive))
	pr.number("EmissiveFactor", 1)
	pr.color("AmbientColor", [3]float64{})
	pr.number("AmbientFactor", 0)
	pr.color("TransparentColor", base)
	pr.number("TransparencyFactor", 1-float64(m.BaseColor.W))
	pr.number("Opacity", float64(m.BaseColor.W))
	pr.vector3("NormalMap", [3]float64{})
	bump := float64(m.NormalScale)
	if bump == 0 {
		bump = 1
	}
	pr.double("BumpFactor", bump)
	pr.color("SpecularColor", [3]float64{1, 1, 1})
	pr.number("SpecularFactor", 0.25)
	shininess := (1 - float64(m.Roughness)) * 10
	pr.number("Shininess", shininess*shininess)
	pr.number("ShininessExponent", shininess*shininess)
	pr.color("ReflectionColor", base)
	pr.number("ReflectionFactor", float64(m.Metallic))
	maps := []struct {
		slot, file string
		tex        *scenemodel.Texture
	}{
		{"DiffuseColor", "basecolor", m.BaseColorTexture},
		{"NormalMap", "normal", m.NormalTexture},
		{"EmissiveColor", "emissive", m.EmissiveTexture},
		{"ShininessExponent", "roughness", m.RoughnessTexture},
	}
	for _, mp := range maps {
		if mp.tex == nil || mp.tex.Image == nil {
			continue
		}
		tid, err := w.texture(mp.tex, fbxFileName(name)+"_"+mp.file, mp.slot == "DiffuseColor")
		if err != nil {
			return 0, err
		}
		w.op(tid, id, mp.slot)
	}
	return id, nil
}

// texture returns the FBX Texture of t, writing it, its Video and its PNG, named file, the first time.
func (w *fbxWriter) texture(t *scenemodel.Texture, file string, alpha bool) (int64, error) {
	if id, ok := w.texs[t]; ok {
		return id, nil
	}
	var img bytes.Buffer
	if err := png.Encode(&img, t.Image); err != nil {
		return 0, fmt.Errorf("scene: encode the %s map: %w", file, err)
	}
	rel := file + ".png"
	if w.opts.MapPrefix != "" {
		rel = w.opts.MapPrefix + "_" + rel
		w.files = append(w.files, MeshFile{Name: rel, Data: img.Bytes()})
	}
	vid := w.id()
	v := w.object("Video", vid, fbxName(file, "Video"), "Clip")
	v.add("Type", "Clip")
	newProps70(v).set("Path", "KString", "XRefUrl", "", rel)
	v.add("UseMipMap", int32(0))
	v.add("Filename", rel)
	v.add("RelativeFilename", rel)
	if w.opts.MapPrefix == "" {
		v.add("Content", img.Bytes())
	}
	tid := w.id()
	tx := w.object("Texture", tid, fbxName(file, "Texture"), "")
	tx.add("Type", "TextureVideoClip")
	tx.add("Version", int32(202))
	tx.add("TextureName", fbxName(file, "Texture"))
	pr := newProps70(tx)
	src := int32(0)
	if alpha {
		src = 2
	}
	pr.enum("AlphaSource", src)
	pr.enum("CurrentMappingType", 0)
	pr.enum("WrapModeU", 0)
	pr.enum("WrapModeV", 0)
	pr.bool("UseMaterial", true)
	pr.bool("UseMipMap", false)
	tx.add("Media", fbxName(file, "Video"))
	tx.add("FileName", rel)
	tx.add("RelativeFilename", rel)
	tx.add("ModelUVTranslation", 0.0, 0.0)
	tx.add("ModelUVScaling", 1.0, 1.0)
	tx.add("Texture_Alpha_Source", "None")
	tx.add("Cropping", int32(0), int32(0), int32(0), int32(0))
	w.oo(vid, tid)
	w.texs[t] = tid
	return tid, nil
}

// fbxFileName makes s safe as part of a file name: letters, digits, dots, dashes and underscores, anything else an underscore.
func fbxFileName(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_') {
			return r
		}
		return '_'
	}, s)
}

// FBXFrameRate is the frame rate an .fbx of anims is written at: that of the first clip's keys, rounded to whole frames per second, 0 without one.
func FBXFrameRate(anims []scenemodel.GLBAnimation) float64 { return fbxFrameRate(anims) }

func fbxFrameRate(anims []scenemodel.GLBAnimation) float64 {
	for _, a := range anims {
		if len(a.Times) >= 2 {
			if dt := float64(a.Times[1]) - float64(a.Times[0]); dt > 0 {
				return math.Round(1 / dt)
			}
		}
	}
	return 0
}

// fbxTime converts t seconds to FBX time, landing on the exact frame time of fps when t is within a thousandth of a frame of one, so float32 key times keep an even spacing.
func fbxTime(t float32, fps float64) int64 {
	if fps > 0 {
		f := float64(t) * fps
		if r := math.Round(f); math.Abs(f-r) < 1e-3 {
			return int64(math.Round(r * fbxKTime / fps))
		}
	}
	return int64(math.Round(float64(t) * fbxKTime))
}

// writeAnimation writes clip a as an AnimationStack with one AnimationLayer holding a curve node per TRS track of a node with a Model and per morph channel of a weights track, and the curves of the cameras keyed in a.
func (w *fbxWriter) writeAnimation(a scenemodel.GLBAnimation, fps float64) {
	if len(a.Times) == 0 {
		return
	}
	keys := make([]int64, len(a.Times))
	for i, t := range a.Times {
		keys[i] = fbxTime(t, fps)
	}
	name := a.Name
	sid := w.id()
	st := w.object("AnimationStack", sid, fbxName(name, "AnimStack"), "")
	sp := newProps70(st)
	sp.time("LocalStart", keys[0])
	sp.time("LocalStop", keys[len(keys)-1])
	sp.time("ReferenceStart", keys[0])
	sp.time("ReferenceStop", keys[len(keys)-1])
	lid := w.id()
	w.object("AnimationLayer", lid, fbxName("BaseLayer", "AnimLayer"), "")
	w.oo(lid, sid)
	curveNode := func(name string, keys []int64, target int64, prop string, axes []string, values [][]float64) {
		cn := w.id()
		node := w.object("AnimationCurveNode", cn, fbxName(name, "AnimCurveNode"), "")
		p := newProps70(node)
		for k, ax := range axes {
			p.number("d|"+ax, values[k][0])
		}
		w.oo(cn, lid)
		w.op(cn, target, prop)
		for k, ax := range axes {
			vals := make([]float32, len(values[k]))
			for i, v := range values[k] {
				vals[i] = float32(v)
			}
			c := w.id()
			curve := w.object("AnimationCurve", c, fbxName("", "AnimCurve"), "")
			curve.add("Default", values[k][0])
			curve.add("KeyVer", int32(4008))
			curve.add("KeyTime", keys)
			curve.add("KeyValueFloat", vals)
			// Linear interpolation with the tangent flags Blender writes, one attribute shared by every key.
			curve.add("KeyAttrFlags", []int32{1<<2 | 1<<8 | 1<<13 | 1<<14})
			curve.add("KeyAttrDataFloat", []float32{0, 0, 9.419963346924634e-30, 0})
			curve.add("KeyAttrRefCount", []int32{int32(len(keys))})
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
				c := w.point(t)
				vals[0][i], vals[1][i], vals[2][i] = c[0], c[1], c[2]
			}
			curveNode("T", keys, model, "Lcl Translation", xyz, vals)
		case scenemodel.GLBPathRotation:
			if len(ch.Rotations) != n {
				continue
			}
			var prev [3]float64
			for i, q := range ch.Rotations {
				e := fbxEuler(q)
				if i > 0 {
					e = fbxEulerCompatible(e, prev)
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

// fbxEuler returns q as FBX's default XYZ Euler angles in degrees, the rotation Rz·Ry·Rx that turns about X first.
func fbxEuler(q math3d.Quat) [3]float64 {
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n == 0 {
		return [3]float64{}
	}
	x, y, z, w = x/n, y/n, z/n, w/n
	// Row-major elements of the rotation matrix.
	r00 := 1 - 2*(y*y+z*z)
	r10 := 2 * (x*y + w*z)
	r20 := 2 * (x*z - w*y)
	r21 := 2 * (y*z + w*x)
	r22 := 1 - 2*(x*x+y*y)
	r11 := 1 - 2*(x*x+z*z)
	r12 := 2 * (y*z - w*x)
	var ex, ey, ez float64
	ey = math.Asin(math.Max(-1, math.Min(1, -r20)))
	if math.Hypot(r21, r22) > 1e-9 {
		ex = math.Atan2(r21, r22)
		ez = math.Atan2(r10, r00)
	} else {
		ex = math.Atan2(-r12, r11)
	}
	deg := 180 / math.Pi
	return [3]float64{cleanAngle(ex * deg), cleanAngle(ey * deg), cleanAngle(ez * deg)}
}

func cleanAngle(a float64) float64 {
	if a == 0 {
		return 0
	}
	return a
}

// fbxEulerCompatible returns the XYZ Euler angles naming the same rotation as e closest to prev, unwrapping each angle by whole turns and trying the flipped solution (x+180, 180-y, z+180), as Blender's compatible_euler keeps a curve from jumping.
func fbxEulerCompatible(e, prev [3]float64) [3]float64 {
	near := func(a, ref float64) float64 { return a - 360*math.Round((a-ref)/360) }
	wrap := func(c [3]float64) [3]float64 {
		return [3]float64{near(c[0], prev[0]), near(c[1], prev[1]), near(c[2], prev[2])}
	}
	dist := func(c [3]float64) float64 {
		return math.Abs(c[0]-prev[0]) + math.Abs(c[1]-prev[1]) + math.Abs(c[2]-prev[2])
	}
	a := wrap(e)
	b := wrap([3]float64{e[0] + 180, 180 - e[1], e[2] + 180})
	if dist(b) < dist(a) {
		return b
	}
	return a
}

// document assembles the top-level records around the objects and connections written: header extension, global settings with the axes, unit and frame rate, document, definitions and takes.
func (w *fbxWriter) document(anims []scenemodel.GLBAnimation, fps, unitScaleFactor float64) []*fbxNode {
	header := &fbxNode{name: "FBXHeaderExtension"}
	header.add("FBXHeaderVersion", int32(1003))
	header.add("FBXVersion", int32(fbxVersion))
	header.add("EncryptionType", int32(0))
	ts := header.add("CreationTimeStamp")
	ts.add("Version", int32(1000))
	for _, f := range []struct {
		name string
		v    int32
	}{{"Year", 1970}, {"Month", 1}, {"Day", 1}, {"Hour", 10}, {"Minute", 0}, {"Second", 0}, {"Millisecond", 0}} {
		ts.add(f.name, f.v)
	}
	header.add("Creator", "kiln")
	info := header.add("SceneInfo", fbxName("GlobalInfo", "SceneInfo"), "UserData")
	info.add("Type", "UserData")
	info.add("Version", int32(100))
	meta := info.add("MetaData")
	meta.add("Version", int32(100))
	for _, k := range []string{"Title", "Subject", "Author", "Keywords", "Revision", "Comment"} {
		meta.add(k, "")
	}
	ip := newProps70(info)
	ip.str("Original|ApplicationVendor", "nsgo-dev")
	ip.str("Original|ApplicationName", "kiln")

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
	start, stop := int64(0), int64(fbxKTime)
	stackName := ""
	for _, a := range anims {
		if len(a.Times) > 0 {
			start, stop = fbxTime(a.Times[0], fps), fbxTime(a.Times[len(a.Times)-1], fps)
			stackName = a.Name
			break
		}
	}
	gs := &fbxNode{name: "GlobalSettings"}
	gs.add("Version", int32(1000))
	gp := newProps70(gs)
	gp.int("UpAxis", 1)
	gp.int("UpAxisSign", 1)
	gp.int("FrontAxis", 2)
	gp.int("FrontAxisSign", 1)
	gp.int("CoordAxis", 0)
	gp.int("CoordAxisSign", 1)
	gp.int("OriginalUpAxis", 1)
	gp.int("OriginalUpAxisSign", 1)
	gp.double("UnitScaleFactor", unitScaleFactor)
	gp.double("OriginalUnitScaleFactor", unitScaleFactor)
	gp.colorRGB("AmbientColor", [3]float64{})
	gp.str("DefaultCamera", "Producer Perspective")
	gp.enum("TimeMode", timeMode)
	gp.enum("TimeProtocol", 2)
	gp.enum("SnapOnFrameMode", 0)
	gp.time("TimeSpanStart", start)
	gp.time("TimeSpanStop", stop)
	gp.double("CustomFrameRate", rate)
	gp.set("TimeMarker", "Compound", "", "")
	gp.int("CurrentTimeMarker", -1)

	docs := &fbxNode{name: "Documents"}
	docs.add("Count", int32(1))
	doc := docs.add("Document", w.id(), "Scene", "Scene")
	dp := newProps70(doc)
	dp.set("SourceObject", "object", "", "")
	dp.str("ActiveAnimStackName", stackName)
	doc.add("RootNode", int64(0))

	defs := &fbxNode{name: "Definitions"}
	defs.add("Version", int32(100))
	kinds := []string{"GlobalSettings", "Model", "NodeAttribute", "Geometry", "Material", "Texture", "Video", "Deformer", "Pose", "AnimationStack", "AnimationLayer", "AnimationCurveNode", "AnimationCurve"}
	w.counts["GlobalSettings"] = 1
	total := 0
	for _, k := range kinds {
		total += w.counts[k]
	}
	defs.add("Count", int32(total))
	for _, k := range kinds {
		if c := w.counts[k]; c > 0 {
			defs.add("ObjectType", k).add("Count", int32(c))
		}
	}

	takes := &fbxNode{name: "Takes"}
	takes.add("Current", stackName)
	for _, a := range anims {
		if len(a.Times) == 0 {
			continue
		}
		t0, t1 := fbxTime(a.Times[0], fps), fbxTime(a.Times[len(a.Times)-1], fps)
		tk := takes.add("Take", a.Name)
		tk.add("FileName", a.Name+".tak")
		tk.add("LocalTime", t0, t1)
		tk.add("ReferenceTime", t0, t1)
	}

	return []*fbxNode{
		header,
		{name: "FileId", props: []any{slices.Clone(fbxFileID)}},
		{name: "CreationTime", props: []any{fbxTimeID}},
		{name: "Creator", props: []any{"kiln"}},
		gs,
		docs,
		{name: "References"},
		defs,
		w.objects,
		w.conns,
		takes,
	}
}
