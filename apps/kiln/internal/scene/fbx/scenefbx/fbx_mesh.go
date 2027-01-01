package scenefbx

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxMaxInfluences is how many joints glTF lets weigh on a vertex; the FBX reader keeps the strongest and renormalises.
const fbxMaxInfluences = 4

// fbxMaxEarClip is the most corners a polygon is ear-clipped with, which takes time cubic in them; larger ones are fanned.
const fbxMaxEarClip = 256

// fbxGeometry is a Mesh Geometry record's control points and polygons, each polygon a run of corners naming a control point.
type fbxGeometry struct {
	id     int64
	name   string
	points [][3]float64
	// corners holds the control point of each polygon vertex, and polys the first corner of each polygon followed by the end.
	corners []int
	polys   []int
	elems   map[string][]*fbxLayerElem
}

// fbxLayerElem is one LayerElement of a geometry: per-corner, per-control-point, per-polygon or single data, direct or through an index.
type fbxLayerElem struct {
	kind    string
	name    string
	mapping string
	direct  bool
	data    []float64
	index   []int
	comps   int
}

// at returns the element's value for polygon poly, its corner and control point cp, false when the element does not cover it.
func (e *fbxLayerElem) At(poly, corner, cp int) ([]float64, bool) {
	var i int
	switch e.mapping {
	case "ByPolygonVertex":
		i = corner
	case "ByVertex", "ByVertice", "ByControlPoint":
		i = cp
	case "ByPolygon":
		i = poly
	case "AllSame":
		i = 0
	default:
		return nil, false
	}
	if !e.direct {
		if i < 0 || i >= len(e.index) {
			return nil, false
		}
		i = e.index[i]
	}
	if i < 0 || (i+1)*e.comps > len(e.data) {
		return nil, false
	}
	return e.data[i*e.comps : (i+1)*e.comps], true
}

// readGeometry parses a Mesh Geometry's control points, polygons and layer elements, checking every index against what it indexes.
func (g *fbxGraph) readGeometry(id int64) (*fbxGeometry, error) {
	o := g.objects[id]
	geo := &fbxGeometry{id: id, name: fbxObjectName(o), elems: map[string][]*fbxLayerElem{}}
	v := o.array("Vertices")
	if len(v)%3 != 0 {
		return nil, fmt.Errorf("scene: FBX geometry %s has %d vertex coordinates, not a multiple of 3", geo.name, len(v))
	}
	for i := 0; i+2 < len(v); i += 3 {
		geo.points = append(geo.points, [3]float64{v[i], v[i+1], v[i+2]})
	}
	pvi := fbxInts(o.first("PolygonVertexIndex").prop(0))
	start := 0
	for i, idx := range pvi {
		end := idx < 0
		if end {
			idx = -idx - 1
		}
		if idx >= len(geo.points) {
			return nil, fmt.Errorf("scene: FBX geometry %s: polygon vertex %d names control point %d of %d", geo.name, i, idx, len(geo.points))
		}
		geo.corners = append(geo.corners, idx)
		if end {
			geo.polys = append(geo.polys, start)
			start = len(geo.corners)
		}
	}
	if start < len(geo.corners) {
		// A last polygon whose end is not marked is closed where the list ends.
		geo.polys = append(geo.polys, start)
	}
	geo.polys = append(geo.polys, len(geo.corners))
	for _, spec := range []struct {
		kind, data, index string
		comps             int
	}{
		{"LayerElementNormal", "Normals", "NormalsIndex", 3},
		{"LayerElementUV", "UV", "UVIndex", 2},
		{"LayerElementColor", "Colors", "ColorIndex", 4},
		{"LayerElementMaterial", "Materials", "", 1},
	} {
		recs := o.All(spec.kind)
		slices.SortStableFunc(recs, func(a, b *FbxNode) int {
			ia, _ := fbxFloat(a.prop(0))
			ib, _ := fbxFloat(b.prop(0))
			return cmp.Compare(ia, ib)
		})
		for _, r := range recs {
			e := &fbxLayerElem{kind: spec.kind, name: fbxString(r.first("Name").prop(0)), comps: spec.comps}
			e.mapping = fbxString(r.first("MappingInformationType").prop(0))
			ref := fbxString(r.first("ReferenceInformationType").prop(0))
			e.direct = ref == "Direct" || spec.index == ""
			e.data = r.array(spec.data)
			if !e.direct {
				e.index = fbxInts(r.first(spec.index).prop(0))
			}
			if !geo.validElement(e) {
				g.Drop("layer_element", geo.name, fmt.Sprintf("%s mapped %s, referenced %s, does not cover the mesh and is left out", spec.kind, e.mapping, ref))
				continue
			}
			geo.elems[spec.kind] = append(geo.elems[spec.kind], e)
		}
	}
	if es := geo.elems["LayerElementColor"]; len(es) > 1 {
		g.Drop("color_set", geo.name, fmt.Sprintf("%d vertex colour sets; only the first is kept", len(es)))
	}
	return geo, nil
}

// validElement reports whether e gives a value to every corner of every polygon.
func (geo *fbxGeometry) validElement(e *fbxLayerElem) bool {
	if e.mapping == "" || len(e.data) == 0 {
		return false
	}
	for p := range len(geo.polys) - 1 {
		for k := geo.polys[p]; k < geo.polys[p+1]; k++ {
			if _, ok := e.At(p, k, geo.corners[k]); !ok {
				return false
			}
		}
	}
	return true
}

// fbxVertexKey is what makes two polygon corners the same glTF vertex.
type fbxVertexKey struct {
	cp      int
	n       [3]float32
	uv, uv2 [2]float32
	c       [4]float32
}

// fbxPartBuilder collects one material's triangles of a geometry.
type fbxPartBuilder struct {
	mesh   render3d.Mesh
	colors []math3d.Vec4
	cps    []int
	keys   map[fbxVertexKey]uint32
}

// buildMeshes turns each Mesh Geometry, on every Model it is connected to, into a drawable with one part per material, its skin and its morph targets.
func (g *fbxGraph) buildMeshes(b *scenemodel.Built) error {
	mats := &fbxMaterials{read: map[int64]*fbxMaterial{}, ids: map[string]uint32{}, defs: map[uint32]scenemodel.Material{}}
	for _, id := range g.order {
		o := g.objects[id]
		if o.Name != "Geometry" {
			continue
		}
		switch class := fbxString(o.prop(2)); class {
		case "Mesh":
		case "Shape":
			continue
		default:
			g.Drop("geometry", fbxObjectName(o), fmt.Sprintf("%s geometry is not a polygon mesh and is left out", class))
			continue
		}
		owners := g.owners(id, "Model", "")
		if len(owners) == 0 {
			continue
		}
		geo, err := g.readGeometry(id)
		if err != nil {
			return err
		}
		if len(geo.polys) < 2 {
			continue
		}
		g.rep.Meshes++
		skin := g.readSkin(geo)
		for _, mid := range owners {
			m := g.models[mid]
			if m == nil {
				continue
			}
			var matIDs []int64
			for _, e := range g.children[mid] {
				if mo := g.objects[e.id]; mo != nil && mo.Name == "Material" {
					matIDs = append(matIDs, e.id)
				}
			}
			geoXf := m.xf.geometric()
			if skin != nil && geoXf != nil {
				g.Drop("geometric_transform", m.name, "a skinned mesh's geometric transform is left out")
				geoXf = nil
			}
			uvs, set := g.uvSets(geo, matIDs, mats)
			parts := g.BuildParts(geo, geoXf, len(matIDs), m.name, uvs)
			d := &scenemodel.Drawable{Node: m.node, Object: m.name}
			for mi, pb := range parts {
				if pb == nil {
					continue
				}
				mat, matID := g.partMaterial(mi, matIDs, mats, geo.name, set)
				p := scenemodel.Part{Mesh: pb.mesh, MeshID: g.Id(), Material: mat, MaterialID: matID}
				if len(pb.colors) == len(pb.mesh.Positions) {
					p.VertexColors = pb.colors
				}
				d.Parts = append(d.Parts, p)
				g.rep.Triangles += len(pb.mesh.Indices) / 3
			}
			if len(d.Parts) == 0 {
				continue
			}
			cpsOf := make([][]int, 0, len(parts))
			for _, pb := range parts {
				if pb != nil {
					cpsOf = append(cpsOf, pb.cps)
				}
			}
			if skin != nil {
				g.bindSkin(b, d, m, skin, cpsOf)
			}
			g.bindShapes(d, geo, geoXf, cpsOf)
			b.Drawables = append(b.Drawables, d)
		}
	}
	g.rep.Materials = len(mats.defs)
	b.Materials = len(mats.defs)
	for _, d := range b.Drawables {
		b.Meshes += len(d.Parts)
	}
	return nil
}

// uvSets returns the UV sets of geo that a mesh drawn with the materials matIDs keeps, in the order the file has them, and which of them the name a texture gives is, -1 for a set left out. Of more than two sets those the materials' maps name come first.
func (g *fbxGraph) uvSets(geo *fbxGeometry, matIDs []int64, mats *fbxMaterials) ([]*fbxLayerElem, func(name string) int) {
	all := geo.elems["LayerElementUV"]
	// A set goes by its place, as names may repeat or be missing.
	id := func(name string) string {
		return strconv.Itoa(max(0, slices.IndexFunc(all, func(e *fbxLayerElem) bool { return e.name == name })))
	}
	if len(all) <= 2 {
		return all, func(name string) int { at, _ := strconv.Atoi(id(name)); return at }
	}
	var have, named []string
	for i := range all {
		have = append(have, strconv.Itoa(i))
	}
	for _, s := range []sceneuvsets.Map{sceneuvsets.BaseColor, sceneuvsets.Normal, sceneuvsets.Emissive, sceneuvsets.MetallicRoughness} {
		for _, mid := range matIDs {
			for _, p := range g.materialOf(mid, mats).at {
				if p.Map == s {
					named = append(named, id(p.Set))
				}
			}
		}
	}
	keep, left := polymesh.PickSets(have, named)
	var uvs []*fbxLayerElem
	var names []string
	for _, k := range keep {
		i, _ := strconv.Atoi(k)
		uvs = append(uvs, all[i])
		names = append(names, strconv.Quote(all[i].name))
	}
	kept := "the first two"
	if keep[0] != "0" || keep[1] != "1" {
		kept = strings.Join(names, " and ")
	}
	g.Drop("uv_set", geo.name, fmt.Sprintf("%d UV sets; %s are kept", len(all), kept))
	set := sceneuvsets.SetNumber(keep, left)
	return uvs, func(name string) int { return set(id(name)) }
}

// buildParts triangulates geo, its points moved by the model's geometric transform geoXf, with the UV sets uvs, into one part per material index (of nMats, any index past them drawing the first); parts without triangles are nil.
func (g *fbxGraph) BuildParts(geo *fbxGeometry, geoXf *fbxAffine, nMats int, model string, uvs []*fbxLayerElem) []*fbxPartBuilder {
	normals := fbxFirst(geo.elems["LayerElementNormal"])
	colors := fbxFirst(geo.elems["LayerElementColor"])
	matEl := fbxFirst(geo.elems["LayerElementMaterial"])
	var uv0, uv1 *fbxLayerElem
	if len(uvs) > 0 {
		uv0 = uvs[0]
	}
	if len(uvs) > 1 {
		uv1 = uvs[1]
	}
	flip := (d3Det(g.axes.c) < 0) != (geoXf.Det() < 0)
	parts := make([]*fbxPartBuilder, max(nMats, 1))
	for p := range len(geo.polys) - 1 {
		a, z := geo.polys[p], geo.polys[p+1]
		if z-a < 3 {
			continue
		}
		mi := 0
		if matEl != nil {
			v, _ := matEl.At(p, a, geo.corners[a])
			mi = int(v[0])
		}
		if mi < 0 || mi >= len(parts) {
			if nMats > 0 {
				g.Drop("material_index", model, fmt.Sprintf("polygons name material %d of %d and draw the first", mi, nMats))
			}
			mi = 0
		}
		pb := parts[mi]
		if pb == nil {
			pb = &fbxPartBuilder{keys: map[fbxVertexKey]uint32{}}
			parts[mi] = pb
		}
		verts := make([]uint32, 0, z-a)
		pts := make([][3]float64, 0, z-a)
		for k := a; k < z; k++ {
			cp := geo.corners[k]
			key := fbxVertexKey{cp: cp}
			if normals != nil {
				n, _ := normals.At(p, k, cp)
				nn := g.axes.Dir(geoXf.Normal([3]float64{n[0], n[1], n[2]}))
				key.n = [3]float32{nn.X, nn.Y, nn.Z}
			}
			if uv0 != nil {
				t, _ := uv0.At(p, k, cp)
				key.uv = [2]float32{float32(t[0]), float32(1 - t[1])}
			}
			if uv1 != nil {
				t, _ := uv1.At(p, k, cp)
				key.uv2 = [2]float32{float32(t[0]), float32(1 - t[1])}
			}
			if colors != nil {
				c, _ := colors.At(p, k, cp)
				key.c = [4]float32{float32(scenecore1.SrgbToLinear(scenecore1.Clamp01(c[0]))), float32(scenecore1.SrgbToLinear(scenecore1.Clamp01(c[1]))), float32(scenecore1.SrgbToLinear(scenecore1.Clamp01(c[2]))), float32(scenecore1.Clamp01(c[3]))}
			}
			pts = append(pts, geo.points[cp])
			idx, ok := pb.keys[key]
			if !ok {
				idx = uint32(len(pb.mesh.Positions))
				pb.keys[key] = idx
				pb.cps = append(pb.cps, cp)
				pb.mesh.Positions = append(pb.mesh.Positions, g.axes.Pos(geoXf.Point(geo.points[cp])))
				if normals != nil {
					pb.mesh.Normals = append(pb.mesh.Normals, math3d.Vec3{X: key.n[0], Y: key.n[1], Z: key.n[2]})
				}
				if uv0 != nil {
					pb.mesh.UVs = append(pb.mesh.UVs, math3d.Vec2{X: key.uv[0], Y: key.uv[1]})
				}
				if uv1 != nil {
					pb.mesh.UV2s = append(pb.mesh.UV2s, math3d.Vec2{X: key.uv2[0], Y: key.uv2[1]})
				}
				if colors != nil {
					pb.colors = append(pb.colors, math3d.Vec4{X: key.c[0], Y: key.c[1], Z: key.c[2], W: key.c[3]})
				}
			}
			verts = append(verts, idx)
		}
		tris := triangulatePolygon(pts)
		pb.mesh.Faces = append(pb.mesh.Faces, uint32(len(tris)+2))
		for _, t := range tris {
			i0, i1, i2 := verts[t[0]], verts[t[1]], verts[t[2]]
			if flip {
				i1, i2 = i2, i1
			}
			pb.mesh.Indices = append(pb.mesh.Indices, i0, i1, i2)
		}
	}
	for i, pb := range parts {
		if pb != nil && len(pb.mesh.Indices) == 0 {
			parts[i] = nil
		}
	}
	return parts
}

func fbxFirst[T any](s []*T) *T {
	if len(s) == 0 {
		return nil
	}
	return s[0]
}

// triangulatePolygon splits a polygon of corner positions into triangles of corner indices: a quad along the diagonal from its first corner unless that falls outside it, larger polygons by ear clipping in the plane of their Newell normal, with a fan from the first corner where clipping finds no ear or the polygon has over fbxMaxEarClip corners.
func triangulatePolygon(pts [][3]float64) [][3]int {
	n := len(pts)
	switch {
	case n < 3:
		return nil
	case n == 3:
		return [][3]int{{0, 1, 2}}
	}
	var nrm [3]float64
	for i := range n {
		a, b := pts[i], pts[(i+1)%n]
		nrm[0] += (a[1] - b[1]) * (a[2] + b[2])
		nrm[1] += (a[2] - b[2]) * (a[0] + b[0])
		nrm[2] += (a[0] - b[0]) * (a[1] + b[1])
	}
	// turn reports whether corner b turns the polygon's way between a and c.
	turn := func(a, b, c [3]float64) float64 {
		u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		v := [3]float64{c[0] - b[0], c[1] - b[1], c[2] - b[2]}
		cr := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		return cr[0]*nrm[0] + cr[1]*nrm[1] + cr[2]*nrm[2]
	}
	if n == 4 {
		// The diagonal 0-2 lies inside unless corner 1 or 3 is reflex.
		if turn(pts[0], pts[1], pts[2]) >= 0 && turn(pts[2], pts[3], pts[0]) >= 0 {
			return [][3]int{{0, 1, 2}, {0, 2, 3}}
		}
		return [][3]int{{1, 2, 3}, {1, 3, 0}}
	}
	fan := func() [][3]int {
		out := make([][3]int, 0, n-2)
		for i := 1; i+1 < n; i++ {
			out = append(out, [3]int{0, i, i + 1})
		}
		return out
	}
	// Project onto the plane across the normal's largest axis.
	ax := 0
	for i := 1; i < 3; i++ {
		if math.Abs(nrm[i]) > math.Abs(nrm[ax]) {
			ax = i
		}
	}
	if nrm[ax] == 0 || n > fbxMaxEarClip {
		return fan()
	}
	u, v := (ax+1)%3, (ax+2)%3
	sign := 1.0
	if nrm[ax] < 0 {
		sign = -1
	}
	p2 := make([][2]float64, n)
	for i, p := range pts {
		p2[i] = [2]float64{p[u], p[v]}
	}
	cross := func(a, b, c [2]float64) float64 {
		return sign * ((b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]))
	}
	inside := func(p, a, b, c [2]float64) bool {
		return cross(a, b, p) >= 0 && cross(b, c, p) >= 0 && cross(c, a, p) >= 0
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	var out [][3]int
	for len(idx) > 3 {
		found := false
		for i := range idx {
			ia, ib, ic := idx[(i+len(idx)-1)%len(idx)], idx[i], idx[(i+1)%len(idx)]
			if cross(p2[ia], p2[ib], p2[ic]) <= 0 {
				continue
			}
			ear := true
			for _, j := range idx {
				if j != ia && j != ib && j != ic && p2[j] != p2[ia] && p2[j] != p2[ib] && p2[j] != p2[ic] && inside(p2[j], p2[ia], p2[ib], p2[ic]) {
					ear = false
					break
				}
			}
			if ear {
				out = append(out, [3]int{ib, ic, ia})
				idx = slices.Delete(idx, i, i+1)
				found = true
				break
			}
		}
		if !found {
			return fan()
		}
	}
	return append(out, [3]int{idx[0], idx[1], idx[2]})
}

// fbxMaterial is a Material record as read, and where it reads each map.
type fbxMaterial struct {
	m  scenemodel.Material
	at []sceneuvsets.Placed
}

// fbxMaterials are the materials of a file: the records read so far, and the materials the parts draw with, one per record and numbering of the UV sets its maps name.
type fbxMaterials struct {
	read map[int64]*fbxMaterial
	ids  map[string]uint32
	defs map[uint32]scenemodel.Material
}

// materialOf returns Material id, reading it once.
func (g *fbxGraph) materialOf(id int64, mats *fbxMaterials) *fbxMaterial {
	if mats.read[id] == nil {
		m, at := g.Material(id)
		mats.read[id] = &fbxMaterial{m, at}
	}
	return mats.read[id]
}

// partMaterial returns the material of material index mi of a model connected to matIDs on geometry geo, whose UV sets set numbers; a model without materials draws a default grey.
func (g *fbxGraph) partMaterial(mi int, matIDs []int64, mats *fbxMaterials, geo string, set func(name string) int) (scenemodel.Material, uint32) {
	key := "default"
	var from *fbxMaterial
	if mi < len(matIDs) {
		from = g.materialOf(matIDs[mi], mats)
		key = strconv.FormatInt(matIDs[mi], 10)
		for _, p := range from.at {
			key += "," + strconv.Itoa(set(p.Set))
		}
	}
	if id, ok := mats.ids[key]; ok {
		return mats.defs[id], id
	}
	id := g.Id()
	mats.ids[key] = id
	m := scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.5}
	if from != nil {
		m = from.m
		for _, s := range sceneuvsets.Place(&m, from.at, set) {
			g.Drop("uv_set", m.Name, fmt.Sprintf("the %s map is read at a UV set that %s does not keep and is left out", s, geo))
		}
	}
	mats.defs[id] = m
	return m, id
}

// fbxSkin is a Skin deformer read off a geometry: per control point, its joints (indices into joints) and weights; joints are the cluster models and ibm their inverse bind matrices.
type fbxSkin struct {
	name    string
	joints  []*fbxModel
	ibm     []math3d.Mat4
	weights [][]fbxInfluence
}

type fbxInfluence struct {
	joint  int
	weight float64
}

// readSkin reads the first Skin deformer on geo, nil when it has none. A cluster's Transform maps the geometry into its joint's space, as Blender and ufbx read it (Blender's exporter writes it so), which is glTF's inverse bind matrix.
func (g *fbxGraph) readSkin(geo *fbxGeometry) *fbxSkin {
	skins := g.linked(geo.id, "Deformer", "Skin")
	if len(skins) == 0 {
		return nil
	}
	if len(skins) > 1 {
		g.Drop("skin", geo.name, fmt.Sprintf("%d skins on one mesh; the first is kept", len(skins)))
	}
	sk := &fbxSkin{name: fbxObjectName(g.objects[skins[0]]), weights: make([][]fbxInfluence, len(geo.points))}
	for _, cid := range g.linked(skins[0], "Deformer", "Cluster") {
		c := g.objects[cid]
		var joint *fbxModel
		for _, mid := range g.linked(cid, "Model", "") {
			joint = g.models[mid]
			break
		}
		if joint == nil {
			g.Drop("cluster", fbxObjectName(c), "a cluster without a joint is left out")
			continue
		}
		idx := fbxInts(c.first("Indexes").prop(0))
		wts := c.array("Weights")
		if len(idx) != len(wts) {
			g.Drop("cluster", joint.name, fmt.Sprintf("%d indexes for %d weights; the cluster is left out", len(idx), len(wts)))
			continue
		}
		var ibm math3d.Mat4
		switch tr, link := c.array("Transform"), c.array("TransformLink"); {
		case len(tr) == 16:
			ibm = g.axes.Matrix(tr)
		case len(link) == 16:
			inv, ok := g.axes.Matrix(link).Inverse()
			if !ok {
				inv = math3d.Mat4Identity()
			}
			ibm = inv
		default:
			inv, ok := joint.node.WorldMatrix().Inverse()
			if !ok {
				inv = math3d.Mat4Identity()
			}
			ibm = inv
			g.Drop("cluster", joint.name, "no Transform or TransformLink; bound at the joint's rest pose")
		}
		j := len(sk.joints)
		sk.joints = append(sk.joints, joint)
		sk.ibm = append(sk.ibm, ibm)
		for i, v := range idx {
			if v < 0 || v >= len(sk.weights) || !(wts[i] > 0) {
				continue
			}
			sk.weights[v] = append(sk.weights[v], fbxInfluence{joint: j, weight: wts[i]})
		}
	}
	if len(sk.joints) == 0 {
		return nil
	}
	return sk
}

// bindSkin gives d's parts the skin's influences, keeping each vertex's four strongest joints renormalised; vertices no joint weighs on are bound to the mesh's own model, where FBX leaves them. The skinned drawable moves to a node at the root without a transform, as glTF ignores a skinned mesh node's transform.
func (g *fbxGraph) bindSkin(b *scenemodel.Built, d *scenemodel.Drawable, m *fbxModel, sk *fbxSkin, cpsOf [][]int) {
	skin := &scenemodel.Skin{Name: sk.name, Joints: make([]*scene3d.Node, 0, len(sk.joints)), InverseBind: slices.Clone(sk.ibm)}
	if skin.Name == "" {
		skin.Name = m.name
	}
	for _, j := range sk.joints {
		skin.Joints = append(skin.Joints, j.node)
	}
	self := -1
	over, unweighted := 0, 0
	for pi := range d.Parts {
		cps := cpsOf[pi]
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, len(cps)), Weights: make([]math3d.Vec4, len(cps))}
		for v, cp := range cps {
			inf := slices.Clone(sk.weights[cp])
			// Several clusters of one joint add up.
			slices.SortStableFunc(inf, func(a, b fbxInfluence) int { return cmp.Compare(a.joint, b.joint) })
			merged := inf[:0]
			for _, x := range inf {
				if n := len(merged); n > 0 && merged[n-1].joint == x.joint {
					merged[n-1].weight += x.weight
					continue
				}
				merged = append(merged, x)
			}
			slices.SortStableFunc(merged, func(a, b fbxInfluence) int { return cmp.Compare(b.weight, a.weight) })
			if len(merged) > fbxMaxInfluences {
				over++
				merged = merged[:fbxMaxInfluences]
			}
			total := 0.0
			for _, x := range merged {
				total += x.weight
			}
			if total <= 0 {
				unweighted++
				if self < 0 {
					self = len(skin.Joints)
					skin.Joints = append(skin.Joints, m.node)
					skin.InverseBind = append(skin.InverseBind, math3d.Mat4Identity())
				}
				merged, total = []fbxInfluence{{joint: self, weight: 1}}, 1
			}
			var w [4]float32
			for k, x := range merged {
				ps.Joints[v][k] = uint16(x.joint)
				w[k] = float32(x.weight / total)
			}
			ps.Weights[v] = math3d.Vec4{X: w[0], Y: w[1], Z: w[2], W: w[3]}
		}
		d.Parts[pi].Skin = ps
	}
	if over > 0 {
		g.Drop("skin_influences", m.name, fmt.Sprintf("%d vertices weigh on more than %d joints; the %d strongest are kept, renormalised", over, fbxMaxInfluences, fbxMaxInfluences))
	}
	if unweighted > 0 {
		g.Drop("skin_unweighted", m.name, fmt.Sprintf("%d vertices no joint weighs on follow the mesh's own node", unweighted))
	}
	d.Skin = skin
	node := m.node
	if node.Parent() != b.Layers["main"] || node.Local != math3d.TransformIdentity() || len(node.Children()) > 0 {
		node = scene3d.NewNode(m.name + "_skin")
		_ = b.Layers["main"].AddChild(node)
	}
	d.Node = node
	g.rep.Skins++
	g.rep.Joints += len(sk.joints)
}

// bindShapes gives d's parts the morph targets of the first BlendShape deformer on geo: one per channel, its full-weight shape's deltas moved like the geometry, with the channel's DeformPercent as its weight.
func (g *fbxGraph) bindShapes(d *scenemodel.Drawable, geo *fbxGeometry, geoXf *fbxAffine, cpsOf [][]int) {
	shapes := g.linked(geo.id, "Deformer", "BlendShape")
	if len(shapes) == 0 {
		return
	}
	if len(shapes) > 1 {
		g.Drop("blend_shape", geo.name, fmt.Sprintf("%d blend shape deformers; the first is kept", len(shapes)))
	}
	type target struct {
		name    string
		channel int64
		weight  float32
		deltas  map[int][3]float64
	}
	var targets []target
	names := map[string]bool{}
	for _, cid := range g.linked(shapes[0], "Deformer", "BlendShapeChannel") {
		c := g.objects[cid]
		shapeIDs := g.linked(cid, "Geometry", "Shape")
		if len(shapeIDs) == 0 {
			continue
		}
		name := fbxObjectName(c)
		if name == "" {
			name = fbxObjectName(g.objects[shapeIDs[0]])
		}
		for base, n := name, 2; names[name]; n++ {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		names[name] = true
		// The shape at full weight is the last; the ones before it are in-betweens.
		full := shapeIDs[len(shapeIDs)-1]
		if len(shapeIDs) > 1 {
			g.Drop("inbetween_shape", name, fmt.Sprintf("%d in-between shapes left out; the channel blends to its full shape linearly", len(shapeIDs)-1))
		}
		s := g.objects[full]
		idx := fbxInts(s.first("Indexes").prop(0))
		vs := s.array("Vertices")
		t := target{name: name, channel: cid, deltas: map[int][3]float64{}}
		if len(vs) != 3*len(idx) {
			g.Drop("blend_shape", name, fmt.Sprintf("%d indexes for %d coordinates; the shape is left out", len(idx), len(vs)))
		} else {
			for i, cp := range idx {
				if cp >= 0 && cp < len(geo.points) {
					t.deltas[cp] = [3]float64{vs[3*i], vs[3*i+1], vs[3*i+2]}
				}
			}
		}
		pct := 0.0
		if v := c.first("DeformPercent"); v != nil {
			pct, _ = fbxFloat(v.prop(0))
		} else {
			pct = g.num(c, "DeformPercent", 0)
		}
		t.weight = float32(pct / 100)
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		return
	}
	for pi := range d.Parts {
		cps := cpsOf[pi]
		mts := make([]scenemodel.MorphTarget, len(targets))
		for ti, t := range targets {
			mt := scenemodel.MorphTarget{Name: t.name, Positions: make([]math3d.Vec3, len(cps))}
			for v, cp := range cps {
				if dv, ok := t.deltas[cp]; ok {
					w := geoXf.vector(dv)
					mt.Positions[v] = g.axes.Pos(w)
				}
			}
			mts[ti] = mt
		}
		if err := d.SetMorphTargets(pi, mts); err != nil {
			g.Drop("blend_shape", geo.name, err.Error())
			return
		}
	}
	use := fbxMorphed{d: d}
	weights := make([]float32, len(targets))
	for ti, t := range targets {
		weights[ti] = t.weight
		use.channels = append(use.channels, t.channel)
		use.defaults = append(use.defaults, t.weight)
		g.channels[t.channel] = append(g.channels[t.channel], fbxChannelUse{d: d, target: ti})
	}
	if err := d.SetMorphWeights(weights); err != nil {
		g.Drop("blend_shape", geo.name, err.Error())
	}
	g.morphed = append(g.morphed, use)
	g.rep.MorphTargets += len(targets)
}
