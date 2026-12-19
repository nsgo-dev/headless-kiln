package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ClothProxySuffix ends the name of the node and mesh AddClothProxy adds beside a garment.
const ClothProxySuffix = "_ClothProxy"

// clothProxyBudgetFill is the share of a vertex budget the first edge length aims at: boundary vertices make a real mesh denser than the closed-surface estimate.
const clothProxyBudgetFill = 0.85

// ClothProxySpec configures AddClothProxy.
type ClothProxySpec struct {
	// Garment names the garment: a mesh node (all its primitives) or a material (the primitives drawing with it). Empty takes the model's only mesh.
	Garment string
	// EdgeLength is the proxy's target edge length in metres; 0 derives it from MaxVertices.
	EdgeLength float64
	// MaxVertices caps the proxy's vertex count, lengthening the edges until it fits; 0 leaves it uncapped.
	MaxVertices int
	// Mask derives the proxy's MaxDistance and backstop, as kiln clothmask does for a garment.
	Mask ClothMaskSpec
	// Body is the backstop body (a closed mesh at rest); nil for none.
	Body *scenemodel.Built
	// BodySelf takes the model's other visible meshes as the backstop body.
	BodySelf bool
	// BindWarn is the binding distance in metres beyond which a render vertex counts as Outside.
	BindWarn float64
}

// ClothProxyBind places one render vertex on the proxy: at Bary on proxy triangle Tri plus Offset along the triangle's frame (its first edge, across it and its normal), in metres.
type ClothProxyBind struct {
	Tri    [3]int32
	Bary   [3]float64
	Offset [3]float64
}

// ClothProxyPart is one garment primitive the proxy drives, with the binding of each of its vertices in the primitive's vertex order.
type ClothProxyPart struct {
	Node     string           `json:"node"`
	Part     int              `json:"part"`
	Material string           `json:"material,omitempty"`
	Vertices int              `json:"vertices"`
	Binds    []ClothProxyBind `json:"-"`
}

// ClothProxy is the result of AddClothProxy.
type ClothProxy struct {
	Garment    string  `json:"garment"`
	Name       string  `json:"name"`
	Vertices   int     `json:"vertices"`
	Triangles  int     `json:"triangles"`
	TargetEdge float64 `json:"targetEdge"`
	MeanEdge   float64 `json:"meanEdge"`
	MinEdge    float64 `json:"minEdge"`
	MaxEdge    float64 `json:"maxEdge"`
	// EdgeCV is the coefficient of variation of the edge lengths: 0 for a perfectly even mesh.
	EdgeCV  float64 `json:"edgeCV"`
	Skinned bool    `json:"skinned"`
	// RenderVertices counts the garment's vertices the binding places; Outside those farther than BindWarn from the proxy.
	RenderVertices int              `json:"renderVertices"`
	MaxBindDist    float64          `json:"maxBindDist"`
	MeanBindDist   float64          `json:"meanBindDist"`
	BindWarn       float64          `json:"bindWarn"`
	Outside        int              `json:"outside"`
	Mask           ClothMask        `json:"mask"`
	Parts          []ClothProxyPart `json:"renderParts"`
	// Pos holds the proxy's rest world positions and Tris its triangles, in the vertex order of its exported primitive.
	Pos  [][3]float64 `json:"-"`
	Tris [][3]int32   `json:"-"`
	// Joints and Weights are the proxy's skin, on the garment's skin joints; nil for a rigid garment.
	Joints   [][4]uint16          `json:"-"`
	Weights  []math3d.Vec4        `json:"-"`
	Drawable *scenemodel.Drawable `json:"-"`
}

// AddClothProxy builds the low-resolution simulation mesh real-time cloth (Chaos Cloth, Unity Cloth, an XPBD solver) runs in place of a garment, and adds it to b as a child of the garment's node named <garment>_ClothProxy. The proxy is an isotropic remesh of the garment's rest surface (split, collapse, valence flips and tangential relaxation projected back onto the surface and its outline) at spec.EdgeLength, or at the longest edge spec.MaxVertices allows; it is skinned to the garment's skin by the barycentric blend of the nearest garment triangle's weights, carries the masks ComputeClothMask derives for it as ClothMaxDistAttribute, ClothBackstopAttribute and COLOR_0 (r MaxDistance over the cap, g backstop over the cap, b 1 where pinned), and binds every garment vertex to its nearest proxy triangle as Reconstruct reads it back.
func AddClothProxy(b *scenemodel.Built, spec ClothProxySpec) (*ClothProxy, error) {
	if b == nil {
		return nil, errors.New("model is not built")
	}
	for name, v := range map[string]float64{"edge length": spec.EdgeLength, "bind warning distance": spec.BindWarn} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return nil, fmt.Errorf("%s must be finite and >= 0, got %v", name, v)
		}
	}
	if spec.MaxVertices < 0 || (spec.EdgeLength == 0 && spec.MaxVertices == 0) {
		return nil, errors.New("a cloth proxy needs an edge length or a vertex budget")
	}
	if spec.Body != nil && spec.BodySelf {
		return nil, errors.New("take the backstop body from a model or from the garment's own model, not both")
	}
	d, parts, label, err := clothProxyGarment(b, spec.Garment)
	if err != nil {
		return nil, err
	}
	cp := &ClothProxy{Garment: label, Name: label + ClothProxySuffix, BindWarn: spec.BindWarn}

	// The garment at rest in world space, welded across seams and primitives.
	skinned := 0
	var wpos [][3]float64
	var corners [][3]int
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, pi := range parts {
		p := &d.Parts[pi]
		if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
			skinned++
		}
		at := scenecore5.RestVertexMatrices(d, p, jms)
		off := len(wpos)
		for v, lp := range p.Mesh.Positions {
			w := at(v).TransformPoint(lp)
			wpos = append(wpos, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
		}
		scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
			corners = append(corners, [3]int{off + i0, off + i1, off + i2})
		})
		cp.Parts = append(cp.Parts, ClothProxyPart{Node: d.Node.Name, Part: pi, Material: p.Material.Name, Vertices: len(p.Mesh.Positions)})
	}
	if skinned != 0 && skinned != len(parts) {
		return nil, fmt.Errorf("garment %q mixes skinned and rigid primitives", label)
	}
	cp.Skinned = skinned > 0
	cp.RenderVertices = len(wpos)
	weld := sceneassembly.WeldPoints(wpos)
	compact := make([]int32, len(wpos))
	var spos [][3]float64
	for i, r := range weld {
		if i == r {
			compact[i] = int32(len(spos))
			spos = append(spos, wpos[i])
		} else {
			compact[i] = compact[r]
		}
	}
	var stris [][3]int32
	var srcTris [][3][3]float64
	var srcCorners [][3]int
	area := 0.0
	for _, c := range corners {
		t := [3]int32{compact[c[0]], compact[c[1]], compact[c[2]]}
		if t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
			continue
		}
		tri := [3][3]float64{spos[t[0]], spos[t[1]], spos[t[2]]}
		_, a := triNormalArea(tri)
		if a <= 1e-14 {
			continue
		}
		area += a
		stris = append(stris, t)
		srcTris = append(srcTris, tri)
		srcCorners = append(srcCorners, c)
	}
	if len(stris) == 0 {
		return nil, fmt.Errorf("garment %q has no triangles", label)
	}

	// Remesh at the edge length, lengthening it until the budget holds.
	target := spec.EdgeLength
	if target == 0 {
		target = math.Sqrt(2 * area / (math.Sqrt(3) * clothProxyBudgetFill * float64(spec.MaxVertices)))
	}
	var ppos [][3]float64
	var ptris [][3]int32
	for try := 0; ; try++ {
		ppos, ptris = isotropicRemesh(spos, stris, target)
		if spec.MaxVertices == 0 || len(ppos) <= spec.MaxVertices {
			break
		}
		if try == 8 {
			return nil, fmt.Errorf("the proxy keeps %d vertices at edge length %.4g m, over the budget of %d", len(ppos), target, spec.MaxVertices)
		}
		target *= math.Sqrt(float64(len(ppos))/float64(spec.MaxVertices)) * 1.03
	}
	if len(ptris) == 0 {
		return nil, fmt.Errorf("garment %q remeshed to nothing at edge length %.4g m", label, target)
	}
	cp.TargetEdge, cp.Pos, cp.Tris = target, ppos, ptris
	cp.Vertices, cp.Triangles = len(ppos), len(ptris)
	cp.edgeStats()

	if cp.Skinned {
		cp.Joints, cp.Weights = clothProxyWeights(d, parts, ppos, srcTris, srcCorners)
	}
	pd, err := cp.InternalDrawable(b, d, jms)
	if err != nil {
		return nil, err
	}

	body := spec.Body
	if spec.BodySelf {
		body = clothProxySelfBody(b, d, parts)
		if len(scenemesh.RestWorldTriangles(body)) == 0 {
			return nil, fmt.Errorf("the model has no mesh besides garment %q to back the cloth", label)
		}
	}
	cm, err := ComputeClothMask(&scenemodel.Built{Drawables: []*scenemodel.Drawable{pd}}, body, spec.Mask)
	if err != nil {
		_ = d.Node.RemoveChild(pd.Node)
		return nil, err
	}
	cp.Mask = cm
	cp.applyMasks(pd)

	if err := cp.Bind(wpos); err != nil {
		_ = d.Node.RemoveChild(pd.Node)
		return nil, err
	}
	b.Drawables = append(b.Drawables, pd)
	b.Meshes = max(b.Meshes, int(pd.Parts[0].MeshID)+1)
	b.Materials = max(b.Materials, int(pd.Parts[0].MaterialID)+1)
	cp.Drawable = pd
	return cp, nil
}

// clothProxyGarment finds the garment spec names: a visible mesh node or object (all its primitives), else a material (the primitives of one mesh drawing with it), else, unnamed, the model's only visible mesh.
func clothProxyGarment(b *scenemodel.Built, name string) (*scenemodel.Drawable, []int, string, error) {
	var meshes []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) && len(d.Parts) > 0 && !strings.HasSuffix(d.Node.Name, ClothProxySuffix) {
			meshes = append(meshes, d)
		}
	}
	all := func(d *scenemodel.Drawable) []int {
		out := make([]int, len(d.Parts))
		for i := range out {
			out[i] = i
		}
		return out
	}
	if name == "" {
		if len(meshes) == 1 {
			return meshes[0], all(meshes[0]), meshes[0].Node.Name, nil
		}
		return nil, nil, "", fmt.Errorf("the model has %d meshes; name the garment by mesh node or material: %s", len(meshes), clothProxyCandidates(meshes))
	}
	for _, d := range meshes {
		if d.Node.Name == name || d.Object == name {
			return d, all(d), name, nil
		}
	}
	var found *scenemodel.Drawable
	var parts []int
	for _, d := range meshes {
		for pi := range d.Parts {
			if d.Parts[pi].Material.Name != name {
				continue
			}
			if found != nil && found != d {
				return nil, nil, "", fmt.Errorf("material %q draws on meshes %q and %q; name the mesh node instead", name, found.Node.Name, d.Node.Name)
			}
			found = d
			parts = append(parts, pi)
		}
	}
	if found == nil {
		return nil, nil, "", fmt.Errorf("no mesh node or material is named %q: %s", name, clothProxyCandidates(meshes))
	}
	return found, parts, name, nil
}

func clothProxyCandidates(meshes []*scenemodel.Drawable) string {
	var nodes, mats []string
	for _, d := range meshes {
		nodes = append(nodes, d.Node.Name)
		for _, p := range d.Parts {
			if p.Material.Name != "" && !slices.Contains(mats, p.Material.Name) {
				mats = append(mats, p.Material.Name)
			}
		}
	}
	s := "nodes " + strings.Join(nodes, ", ")
	if len(mats) > 0 {
		s += "; materials " + strings.Join(mats, ", ")
	}
	return s
}

// clothProxySelfBody is b without the garment: every other visible mesh, and the garment mesh's other primitives.
func clothProxySelfBody(b *scenemodel.Built, garment *scenemodel.Drawable, parts []int) *scenemodel.Built {
	out := &scenemodel.Built{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		if d != garment {
			out.Drawables = append(out.Drawables, d)
			continue
		}
		rest := &scenemodel.Drawable{Node: d.Node, Object: d.Object, Skin: d.Skin}
		for pi := range d.Parts {
			if !slices.Contains(parts, pi) {
				rest.Parts = append(rest.Parts, d.Parts[pi])
			}
		}
		if len(rest.Parts) > 0 {
			out.Drawables = append(out.Drawables, rest)
		}
	}
	return out
}

// clothProxyWeights skins each proxy vertex by the barycentric blend of the weights at the corners of the nearest garment triangle, keeping the four largest joints, normalised.
func clothProxyWeights(d *scenemodel.Drawable, parts []int, ppos [][3]float64, srcTris [][3][3]float64, srcCorners [][3]int) ([][4]uint16, []math3d.Vec4) {
	var cj [][4]uint16
	var cw []math3d.Vec4
	for _, pi := range parts {
		ps := d.Parts[pi].Skin
		for v := range ps.Joints {
			cj = append(cj, ps.Joints[v])
			cw = append(cw, render3d.NormalizeSkinWeights(ps.Weights[v]))
		}
	}
	bvh := scenecore8.NewSurfaceBVH(srcTris)
	joints := make([][4]uint16, len(ppos))
	weights := make([]math3d.Vec4, len(ppos))
	for v, p := range ppos {
		ti, _ := bvh.Closest(p, nil)
		t := &srcTris[ti]
		_, u, w := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
		bary := [3]float64{1 - u - w, u, w}
		acc := map[uint16]float64{}
		for k, c := range srcCorners[ti] {
			ws := [4]float32{cw[c].X, cw[c].Y, cw[c].Z, cw[c].W}
			for s := range 4 {
				if ws[s] > 0 {
					acc[cj[c][s]] += bary[k] * float64(ws[s])
				}
			}
		}
		type jw struct {
			j uint16
			w float64
		}
		var list []jw
		for j, w := range acc {
			if w > 0 {
				list = append(list, jw{j, w})
			}
		}
		slices.SortFunc(list, func(a, b jw) int {
			if c := sceneface.CmpFloat(b.w, a.w); c != 0 {
				return c
			}
			return int(a.j) - int(b.j)
		})
		list = list[:min(len(list), 4)]
		sum := 0.0
		for _, e := range list {
			sum += e.w
		}
		var ws [4]float32
		for s, e := range list {
			joints[v][s] = e.j
			ws[s] = float32(e.w / sum)
		}
		weights[v] = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
	}
	return joints, weights
}

// drawable makes the proxy's drawable on a new node under the garment's: positions and normals in the garment's bind space (its node's space when it is rigid), so the garment's skin or node places it where the remesh left it.
func (cp *ClothProxy) InternalDrawable(b *scenemodel.Built, d *scenemodel.Drawable, jms map[*scenemodel.Skin][]math3d.Mat4) (*scenemodel.Drawable, error) {
	nrm := make([][3]float64, len(cp.Pos))
	for _, t := range cp.Tris {
		c := scenecore3.Cross3(scenecore3.Sub3(cp.Pos[t[1]], cp.Pos[t[0]]), scenecore3.Sub3(cp.Pos[t[2]], cp.Pos[t[0]]))
		for _, v := range t {
			nrm[v] = scenecore1.Add3(nrm[v], c)
		}
	}
	var m render3d.Mesh
	toLocal := func(int) (math3d.Mat4, bool) { return d.Node.WorldMatrix().Inverse() }
	if cp.Skinned {
		if d.Skin.WorldSpace {
			toLocal = func(int) (math3d.Mat4, bool) { return math3d.Mat4Identity(), true }
		} else {
			jm, ok := jms[d.Skin]
			if !ok {
				jm = scenecore2.SkinRestJointMatrices(d.Skin)
			}
			toLocal = func(v int) (math3d.Mat4, bool) {
				return scenecore2.BlendRestMatrix(cp.Joints[v], cp.Weights[v], jm).Inverse()
			}
		}
	}
	for v, p := range cp.Pos {
		inv, ok := toLocal(v)
		if !ok || math.Abs(float64(inv.Det())) < scenecore2.SkinSingularDet {
			return nil, fmt.Errorf("proxy vertex %d has no bind-space position: its skin or node matrix is singular", v)
		}
		m.Positions = append(m.Positions, inv.TransformPoint(scenecore1.V32(p)))
		n, ok := scenecore3.NormalToWorld(inv, scenecore1.V32(nrm[v]))
		if !ok {
			n = math3d.Vec3{Y: 1}
		}
		m.Normals = append(m.Normals, n)
	}
	for _, t := range cp.Tris {
		m.Indices = append(m.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	// IDs count from 0, so the next free ones follow the largest in use and the counts.
	meshID, matID := uint32(b.Meshes), uint32(b.Materials)
	for _, od := range b.Drawables {
		if od == nil {
			continue
		}
		for _, p := range od.Parts {
			meshID, matID = max(meshID, p.MeshID+1), max(matID, p.MaterialID+1)
		}
	}
	part := scenemodel.Part{
		Mesh: m, MeshID: meshID, MaterialID: matID,
		Material: scenemodel.Material{Name: cp.Name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, DoubleSided: true},
	}
	pd := &scenemodel.Drawable{Node: scene3d.NewNode(cp.Name), Object: d.Object}
	if cp.Skinned {
		part.Skin = &scenemodel.PartSkin{Joints: cp.Joints, Weights: cp.Weights}
		pd.Skin = d.Skin
	}
	pd.Parts = []scenemodel.Part{part}
	if err := d.Node.AddChild(pd.Node); err != nil {
		return nil, err
	}
	return pd, nil
}

// applyMasks writes the masks onto the proxy's primitive as ClothMaxDistAttribute, ClothBackstopAttribute and COLOR_0.
func (cp *ClothProxy) applyMasks(pd *scenemodel.Drawable) {
	mp := cp.Mask.Parts[0]
	p := &pd.Parts[0]
	p.Mesh.Custom = scenecore1.WithCustomAttribute(p.Mesh.Custom, ClothMaxDistAttribute, 1, mp.MaxDist)
	vc := make([]math3d.Vec4, len(mp.MaxDist))
	var bs []float32
	for v := range vc {
		c := math3d.Vec4{X: float32(min(float64(mp.MaxDist[v])/cp.Mask.MaxDist, 1)), W: 1}
		if mp.MaxDist[v] == 0 {
			c.Z = 1
		}
		if mp.Backstop != nil {
			c.Y = float32(min(float64(mp.Backstop[v])/cp.Mask.MaxDist, 1))
			bs = append(bs, mp.Backstop[v], float32(cp.Mask.BackstopRadius))
		}
		vc[v] = c
	}
	if bs != nil {
		p.Mesh.Custom = scenecore1.WithCustomAttribute(p.Mesh.Custom, ClothBackstopAttribute, 2, bs)
	}
	p.VertexColors = vc
	p.Mesh.LinearColors = vc
}

func (cp *ClothProxy) edgeStats() {
	seen := map[[2]int32]bool{}
	var lens []float64
	for _, t := range cp.Tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if e := [2]int32{min(a, b), max(a, b)}; !seen[e] {
				seen[e] = true
				lens = append(lens, scenesculpt.Norm3(scenecore3.Sub3(cp.Pos[a], cp.Pos[b])))
			}
		}
	}
	sum, sq := 0.0, 0.0
	cp.MinEdge = math.Inf(1)
	for _, l := range lens {
		sum += l
		sq += l * l
		cp.MinEdge, cp.MaxEdge = min(cp.MinEdge, l), max(cp.MaxEdge, l)
	}
	n := float64(len(lens))
	cp.MeanEdge = sum / n
	cp.EdgeCV = math.Sqrt(max(sq/n-cp.MeanEdge*cp.MeanEdge, 0)) / cp.MeanEdge
}

// clothProxyFrame is the orthonormal frame Reconstruct places a bound vertex in: along the triangle's first edge, across it and along its normal; not ok for a sliver.
func clothProxyFrame(a, b, c [3]float64) (t, s, n [3]float64, ok bool) {
	e, f := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)
	cr := scenecore3.Cross3(e, f)
	le, lc := scenesculpt.Norm3(e), scenesculpt.Norm3(cr)
	if le == 0 || lc <= scenesurfacedeform.SdefSliver*(scenecore3.Dot3(e, e)+scenecore3.Dot3(f, f)) {
		return t, s, n, false
	}
	t, n = scenesculpt.Scale3(e, 1/le), scenesculpt.Scale3(cr, 1/lc)
	return t, scenecore3.Cross3(n, t), n, true
}

// bind binds every garment vertex, at its rest world position wpos (in part order), to its nearest proxy triangle.
func (cp *ClothProxy) Bind(wpos [][3]float64) error {
	tris := make([][3][3]float64, len(cp.Tris))
	usable := make([]bool, len(cp.Tris))
	hasFrame := false
	for i, t := range cp.Tris {
		tris[i] = [3][3]float64{cp.Pos[t[0]], cp.Pos[t[1]], cp.Pos[t[2]]}
		_, _, _, usable[i] = clothProxyFrame(tris[i][0], tris[i][1], tris[i][2])
		hasFrame = hasFrame || usable[i]
	}
	if !hasFrame {
		return errors.New("every proxy triangle is a sliver")
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	i, sum := 0, 0.0
	for k := range cp.Parts {
		pp := &cp.Parts[k]
		pp.Binds = make([]ClothProxyBind, pp.Vertices)
		for v := range pp.Binds {
			p := wpos[i]
			i++
			ti, dist := bvh.Closest(p, func(t int32) bool { return usable[t] })
			t := &tris[ti]
			q, u, w := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
			ft, fs, fn, _ := clothProxyFrame(t[0], t[1], t[2])
			d := scenecore3.Sub3(p, q)
			pp.Binds[v] = ClothProxyBind{Tri: cp.Tris[ti], Bary: [3]float64{1 - u - w, u, w}, Offset: [3]float64{scenecore3.Dot3(d, ft), scenecore3.Dot3(d, fs), scenecore3.Dot3(d, fn)}}
			sum += dist
			cp.MaxBindDist = max(cp.MaxBindDist, dist)
			if dist > cp.BindWarn {
				cp.Outside++
			}
		}
	}
	cp.MeanBindDist = sum / float64(max(i, 1))
	return nil
}

// Reconstruct places every bound garment vertex on the proxy posed at proxy (one position per proxy vertex, in any space the garment shares), per render part: the barycentric point on its triangle plus its offset in the triangle's frame. With proxy at rest it returns the garment's rest positions; a rigid motion of the proxy moves them rigidly.
func (cp *ClothProxy) Reconstruct(proxy [][3]float64) ([][][3]float64, error) {
	if len(proxy) != len(cp.Pos) {
		return nil, fmt.Errorf("want %d proxy positions, got %d", len(cp.Pos), len(proxy))
	}
	out := make([][][3]float64, len(cp.Parts))
	for k, pp := range cp.Parts {
		out[k] = make([][3]float64, len(pp.Binds))
		for v, bd := range pp.Binds {
			a, b, c := proxy[bd.Tri[0]], proxy[bd.Tri[1]], proxy[bd.Tri[2]]
			q := scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(a, bd.Bary[0]), scenesculpt.Scale3(b, bd.Bary[1])), scenesculpt.Scale3(c, bd.Bary[2]))
			t, s, n, ok := clothProxyFrame(a, b, c)
			if !ok {
				out[k][v] = q
				continue
			}
			out[k][v] = scenecore1.Add3(q, scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(t, bd.Offset[0]), scenesculpt.Scale3(s, bd.Offset[1])), scenesculpt.Scale3(n, bd.Offset[2])))
		}
	}
	return out, nil
}
