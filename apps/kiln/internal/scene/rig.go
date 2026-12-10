package scene

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// NodeLookup is what LookupNode found for an id a cutscene names.
type NodeLookup struct {
	// Node is the built node the id names, nil when it names none.
	Node *scene3d.Node
	// Model is the id of the model object the id's prefix names when the id is a node-path id ("<object>/<glTF node name>" or "<object>/#<index>"); "" for a scene object id and for an id that names no model object.
	Model string
	// Index is the glTF node index the id names in Model's document, -1 when Model is "" or the id names no node of it.
	Index int
	// Problem says why a node-path id names no node, "" when it does or when Model is "".
	Problem string
	// Fix says what to name instead when Problem is set. When Model is "" and the part of id before a '/' is a likely misspelling of a model object's id, it names the node path id most likely meant, or that model's joints.
	Fix string
}

// ResolveNode returns the built node a cutscene id names, as NSGo Game's timeline player and game check resolve it (scenemodel.Built.Node): the scene object with that id, else, for "<object>/<name>" or "<object>/#<index>" where <object> is an object with model:, the glTF node of that model with that unique name or index, the longest such object id first. modelNode reports the second case. A node the build did not create (outside a modelNode selection, a consumed LOD level) is not found.
func (s *Scene) ResolveNode(id string) (n *scene3d.Node, modelNode, ok bool) {
	r := s.LookupNode(id)
	return r.Node, r.Node != nil && r.Model != "", r.Node != nil
}

// LookupNode resolves id as ResolveNode does and, when it names no node, says why.
func (s *Scene) LookupNode(id string) NodeLookup {
	r := NodeLookup{Index: -1}
	if s == nil || s.Built == nil {
		return r
	}
	if n := s.Built.Objects[id]; n != nil {
		r.Node = n
		return r
	}
	// An instanced scene's object ids already contain '/', so every '/' is tried, the longest model object id first, as scenemodel.Built.Node does.
	for i := len(id) - 1; i > 0; i-- {
		if id[i] != '/' {
			continue
		}
		obj, rest := id[:i], id[i+1:]
		if m := s.Built.Models[obj]; m != nil {
			if ni, ok := m.NodeIndex(rest); ok {
				r.Node, r.Model, r.Index = m.Nodes[ni], obj, ni
				return r
			}
		}
	}
	// Nothing resolved: the shortest prefix that is a model object says why.
	for i := 0; i < len(id); i++ {
		if id[i] != '/' {
			continue
		}
		obj, rest := id[:i], id[i+1:]
		m := s.Built.Models[obj]
		if m == nil || m.Doc == nil {
			continue
		}
		r.Model = obj
		s.lookupModelNode(&r, m, rest)
		return r
	}
	r.Fix = s.nearModelFix(id)
	return r
}

// nearModelFix returns, for an id that names no scene object and whose prefixes before each '/' name no model object, what to name instead when one of those prefixes is a likely misspelling of a model object's id: the node path with that object, or that model's joints when the rest names none of its nodes. When no prefix is close, it names the node path of the first model, in id order, with a node named by the part after a '/' (the longest such part first). It is "" when neither finds one.
func (s *Scene) nearModelFix(id string) string {
	models := slices.Sorted(maps.Keys(s.Built.Models))
	for i := 0; i < len(id); i++ {
		if id[i] != '/' {
			continue
		}
		obj, rest := id[:i], id[i+1:]
		near := formspec.Nearest(obj, models)
		if near == "" || s.Built.Models[near].Doc == nil {
			continue
		}
		r := NodeLookup{Model: near, Index: -1}
		s.lookupModelNode(&r, s.Built.Models[near], rest)
		if r.Node != nil {
			return fmt.Sprintf("%q is not an object with model:; the nearest node path is %q", obj, near+"/"+rest)
		}
		return fmt.Sprintf("%q is not an object with model:; the nearest one is %q, and %s", obj, near, r.Fix)
	}
	// No prefix is close to a model object's id: a model with a node of the name after a '/' is the likely target, the longest such name first.
	for i := 0; i < len(id); i++ {
		if id[i] != '/' || strings.HasPrefix(id[i+1:], "#") {
			continue
		}
		obj, rest := id[:i], id[i+1:]
		for _, mo := range models {
			m := s.Built.Models[mo]
			if m.Doc == nil {
				continue
			}
			if ni, ok := m.NodeIndex(rest); ok && ni < len(m.Nodes) && m.Nodes[ni] != nil {
				return fmt.Sprintf("%q is not an object with model:; the node path with that node is %q", obj, mo+"/"+rest)
			}
		}
	}
	return ""
}

// lookupModelNode resolves rest, the part of a node-path id after its model object r.Model, in m, matching names and indices as scenemodel.Model.NodeIndex does, and says why when it names no node.
func (s *Scene) lookupModelNode(r *NodeLookup, m *scenemodel.Model, rest string) {
	doc := m.Doc
	built := func(ni int) bool { return ni >= 0 && ni < len(m.Nodes) && m.Nodes[ni] != nil }
	listFix := func(prefix string) string {
		ids := ModelNodeIDs(r.Model, m, true)
		if len(ids) == 0 {
			ids = ModelNodeIDs(r.Model, m, false)
		}
		kind := "joints"
		if !modelHasJoints(m) {
			kind = "nodes"
		}
		const most = 24
		list := strings.Join(ids, ", ")
		if len(ids) > most {
			list = strings.Join(ids[:most], ", ") + fmt.Sprintf(" and %d more", len(ids)-most)
		}
		if len(ids) == 0 {
			return prefix + fmt.Sprintf("%q's model has no built nodes to name", r.Model)
		}
		return prefix + fmt.Sprintf("the model's %s are %s", kind, list)
	}
	if ni, ok := scenemodel.ParseModelNodeIndex(rest); ok {
		switch {
		case ni >= len(doc.Nodes):
			r.Problem = fmt.Sprintf("%q's model has no glTF node %s: it has %d nodes, #0 to #%d", r.Model, rest, len(doc.Nodes), len(doc.Nodes)-1)
			r.Fix = listFix("")
		case !built(ni):
			r.Problem = fmt.Sprintf("glTF node %s of %q's model was not built (it lies outside the modelNode selection, the active glTF scene, or is a consumed LOD level)", rest, r.Model)
			r.Fix = listFix("name a built node; ")
		default:
			r.Node, r.Index = m.Nodes[ni], ni
		}
		return
	}
	var matches []int
	for i := range doc.Nodes {
		if strings.TrimSpace(doc.Nodes[i].Name) == rest {
			matches = append(matches, i)
		}
	}
	switch {
	case len(matches) == 0:
		r.Problem = fmt.Sprintf("%q's model has no glTF node named %q", r.Model, rest)
		near := ""
		if n := formspec.Nearest(r.Model+"/"+rest, ModelNodeIDs(r.Model, m, false)); n != "" {
			near = fmt.Sprintf("the nearest node is %q; ", n)
		}
		r.Fix = listFix(near)
	case len(matches) > 1:
		var alts []string
		for _, ni := range matches {
			if built(ni) {
				alts = append(alts, fmt.Sprintf("%s/#%d", r.Model, ni))
			}
		}
		r.Problem = fmt.Sprintf("%d glTF nodes of %q's model are named %q", len(matches), r.Model, rest)
		r.Fix = "name one by its index: " + strings.Join(alts, ", ")
		if len(alts) == 0 {
			r.Fix = listFix("none of them was built; ")
		}
	case !built(matches[0]):
		r.Problem = fmt.Sprintf("glTF node %q of %q's model was not built (it lies outside the modelNode selection, the active glTF scene, or is a consumed LOD level)", rest, r.Model)
		r.Fix = listFix("name a built node; ")
	default:
		r.Node, r.Index = m.Nodes[matches[0]], matches[0]
	}
}

// modelHasJoints reports whether any skin of m's document names a joint.
func modelHasJoints(m *scenemodel.Model) bool {
	for _, sk := range m.Doc.Skins {
		if len(sk.Joints) > 0 {
			return true
		}
	}
	return false
}

// ModelNodeID returns the id a cutscene names glTF node ni of model m of object obj by: scenemodel.Model.NodeID ("<obj>/<name>" when the trimmed name reads back as ni, "<obj>/#<ni>" otherwise), or "<obj>/#<ni>" for a node the build did not create, such as a skin joint outside a node selection.
func ModelNodeID(m *scenemodel.Model, obj string, ni int) string {
	if id := m.NodeID(obj, ni); id != "" {
		return id
	}
	return fmt.Sprintf("%s/#%d", obj, ni)
}

// ModelNodeIDs returns the node-path ids of the built nodes of model m of object obj, in glTF node order; with jointsOnly, only the nodes that are joints of one of the document's skins.
func ModelNodeIDs(obj string, m *scenemodel.Model, jointsOnly bool) []string {
	var joints map[int]bool
	if jointsOnly {
		joints = map[int]bool{}
		for _, sk := range m.Doc.Skins {
			for _, j := range sk.Joints {
				joints[j] = true
			}
		}
	}
	var out []string
	for ni := range m.Doc.Nodes {
		if ni >= len(m.Nodes) || m.Nodes[ni] == nil || (jointsOnly && !joints[ni]) {
			continue
		}
		out = append(out, ModelNodeID(m, obj, ni))
	}
	return out
}

// ---- skinned geometry at the current pose ----

// skinnedPart reports whether part pi of d deforms with d's skin and carries one joint and one weight entry per vertex, the case in which skinnedPositions places it.
func skinnedPart(d *scenemodel.Drawable, pi int) bool {
	p := &d.Parts[pi]
	return partSkinned(d, p) && skinLengthsMatch(p)
}

// partWorldPositions returns the world positions of the vertices of part pi of d at the current pose: a rigid part through its node's world matrix, a skinned part by linear blend skinning through its joints' current world matrices (sum of w_j * J_j * IBM_j * v), as the renderer draws it. A WorldSpace envelope skin's vertices are rest world positions and a glTF skin ignores its mesh node's transform, so neither goes through the node's matrix. jm caches d.Skin's joint matrices across parts; pass nil.
func partWorldPositions(d *scenemodel.Drawable, pi int, jm *[]math3d.Mat4) []math3d.Vec3 {
	p := &d.Parts[pi]
	out := make([]math3d.Vec3, len(p.Mesh.Positions))
	if !skinnedPart(d, pi) {
		world := d.Node.WorldMatrix()
		for v, pos := range p.Mesh.Positions {
			out[v] = world.TransformPoint(pos)
		}
		return out
	}
	if *jm == nil {
		*jm = d.Skin.JointMatrices(nil, nil)
	}
	for v, pos := range p.Mesh.Positions {
		out[v] = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], *jm).TransformPoint(pos)
	}
	return out
}

// drawableSkinned reports whether any part of d is placed by its skin.
func drawableSkinned(d *scenemodel.Drawable) bool {
	if d.Skin == nil {
		return false
	}
	for pi := range d.Parts {
		if skinnedPart(d, pi) {
			return true
		}
	}
	return false
}

// sceneWorldBounds is scenemodel.Built.WorldBounds with skinned drawables measured exactly at their current pose through their joints, as Inspect measures each drawable: upstream measures a glTF-skinned part's bind-space mesh through its mesh node's matrix, which glTF skinning ignores, so it misses a posed glTF skin, and bounds an envelope skin conservatively. The shadow checks keep upstream's bounds, which the renderer fits its shadow map to.
func sceneWorldBounds(b *scenemodel.Built) (math3d.AABB, bool) {
	skinned := false
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && shown(d.Node) && drawableSkinned(d) {
			skinned = true
			break
		}
	}
	if !skinned {
		return b.WorldBounds()
	}
	bounds := math3d.AABBEmpty()
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !shown(d.Node) {
			continue
		}
		if db := drawableBounds(d); !db.Empty() {
			bounds = bounds.Union(db)
			have = true
		}
	}
	for _, t := range b.TerrainList {
		if t == nil || t.Node == nil || t.Heightmap == nil || !shown(t.Node) {
			continue
		}
		if tb := t.Heightmap.Bounds(); !tb.Empty() {
			bounds = bounds.Union(tb.Transform(t.Node.WorldMatrix()))
			have = true
		}
	}
	return bounds, have
}

// ---- rig inspection ----

// SkinInfo is one skin of the built scene, as kiln inspect -skins reports it.
type SkinInfo struct {
	// Object is the scene object the skin deforms: the object with model: for a glTF skin, the object with skin: for an envelope skin.
	Object string `json:"object"`
	// Name is the glTF skin's name, or the skinned object's id for an envelope skin.
	Name string `json:"name"`
	// WorldSpace is set for an envelope skin, whose rest vertices are world positions.
	WorldSpace bool `json:"worldSpace"`
	// Parts and Vertices count the skinned parts and their vertices.
	Parts    int `json:"parts"`
	Vertices int `json:"vertices"`
	// MaxInfluences is the most joints with a weight above zero on any one vertex.
	MaxInfluences int           `json:"maxInfluences"`
	Joints        []SkinJoint   `json:"joints"`
	Weights       SkinWeightLog `json:"weights"`
}

// SkinJoint is one joint of a skin.
type SkinJoint struct {
	Index int `json:"index"`
	// Name is the joint's glTF node name, or its object id for an envelope skin.
	Name string `json:"name"`
	// ID is what a cutscene names the joint by: its node-path id for a glTF joint, its object id for an envelope joint.
	ID string `json:"id"`
	// Parent is the index of the nearest ancestor that is a joint of the same skin, -1 for a root joint.
	Parent int `json:"parent"`
	// RestPos is the joint's world position in the bind pose, from its inverse bind matrix.
	RestPos Vec `json:"restPos"`
	// Vertices counts the vertices the joint influences with a weight above zero; WeightShare is its share of all the skin's weight, its weights' sum over the vertex count.
	Vertices    int     `json:"vertices"`
	WeightShare float64 `json:"weightShare"`
	// DroppedVertices counts the vertices whose glTF weight on the joint NSGo Game drops: the vertex has more than four influences across its JOINTS_n/WEIGHTS_n sets and the joint is not among its four largest.
	DroppedVertices int `json:"droppedVertices,omitempty"`
}

// SkinWeightLog counts the problems of a skin's vertex weights, taken from the glTF file for a glTF skin (scenemodel normalises them when it builds the skin) and from the built weights for an envelope skin. Invalid counts each bad vertex once.
type SkinWeightLog struct {
	Invalid         int `json:"invalid"`
	Negative        int `json:"negative"`
	NonFinite       int `json:"nonFinite"`
	NotNormalized   int `json:"notNormalized"`
	JointOutOfRange int `json:"jointOutOfRange"`
	// Unweighted counts the vertices whose every weight is zero, which are not counted as invalid.
	Unweighted int `json:"unweighted,omitempty"`
	// LengthMismatch counts the skinned primitives or parts whose JOINTS_0 or WEIGHTS_0 does not give every vertex an entry; NSGo Game draws such a glTF primitive rigid.
	LengthMismatch int `json:"lengthMismatch"`
	// Dropped counts the vertices of a glTF skin with more than four influences across their JOINTS_n/WEIGHTS_n sets, of which NSGo Game keeps the four largest and renormalises them (render3d.GLTFSkinInfluences). MaxDroppedShare is the largest share of one vertex's weight dropped that way.
	Dropped         int     `json:"dropped"`
	MaxDroppedShare float64 `json:"maxDroppedShare,omitempty"`
	// First names the first problem found, empty when there is none.
	First string `json:"first,omitempty"`
}

// WeightSumTol is how far a vertex's weights, summed over every JOINTS_n/WEIGHTS_n set, may be from 1 before skin-weights-invalid reports it.
const WeightSumTol = 1e-3

// skinRec is one distinct skin of the built scene and the drawables it deforms.
type skinRec struct {
	skin   *scenemodel.Skin
	object string
	draws  []*scenemodel.Drawable
}

// sceneSkins returns every distinct skin of b, envelope skins and glTF skins alike, in the order their first drawable appears; Built.Skins holds only the envelope ones.
func sceneSkins(b *scenemodel.Built) []*skinRec {
	var out []*skinRec
	by := map[*scenemodel.Skin]*skinRec{}
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		r := by[d.Skin]
		if r == nil {
			obj := d.Skin.Object
			if obj == "" {
				obj = d.Object
			}
			r = &skinRec{skin: d.Skin, object: obj}
			by[d.Skin] = r
			out = append(out, r)
		}
		r.draws = append(r.draws, d)
	}
	for _, sk := range b.Skins {
		if sk != nil && by[sk] == nil {
			r := &skinRec{skin: sk, object: sk.Object}
			by[sk] = r
			out = append(out, r)
		}
	}
	return out
}

// SkinJointCount returns the joints of every distinct skin of b summed, glTF skins included, as kiln check -max-bones counts them.
func SkinJointCount(b *scenemodel.Built) int {
	n := 0
	for _, r := range sceneSkins(b) {
		n += len(r.skin.Joints)
	}
	return n
}

// gltfSkinIndex returns the index in doc of the glTF skin sk was built from, -1 when none matches.
func gltfSkinIndex(doc *gltf.Document, sk *scenemodel.Skin) int {
	if doc == nil || len(sk.JointNodes) == 0 {
		return -1
	}
	for si := range doc.Skins {
		if slices.Equal(doc.Skins[si].Joints, sk.JointNodes) && (doc.Skins[si].Name == sk.Name || sk.Name == "") {
			return si
		}
	}
	for si := range doc.Skins {
		if slices.Equal(doc.Skins[si].Joints, sk.JointNodes) {
			return si
		}
	}
	return -1
}

// Skins reports every skin of the built scene, as kiln inspect -skins lists them.
func Skins(s *Scene) []SkinInfo {
	if s == nil || s.Built == nil {
		return nil
	}
	var out []SkinInfo
	for _, r := range sceneSkins(s.Built) {
		out = append(out, s.skinInfo(r))
	}
	return out
}

// skinJoints returns the joints of r with their index, name, id and parent filled in.
func (s *Scene) skinJoints(r *skinRec) []SkinJoint {
	sk := r.skin
	var doc *gltf.Document
	model := s.Built.Models[r.object]
	if model != nil && !sk.WorldSpace {
		doc = model.Doc
	}
	index := map[*scene3d.Node]int{}
	for i, j := range sk.Joints {
		if j != nil {
			if _, dup := index[j]; !dup {
				index[j] = i
			}
		}
	}
	out := make([]SkinJoint, len(sk.Joints))
	for i, j := range sk.Joints {
		sj := SkinJoint{Index: i, Parent: -1}
		switch {
		case doc != nil && i < len(sk.JointNodes) && sk.JointNodes[i] >= 0 && sk.JointNodes[i] < len(doc.Nodes):
			sj.Name = doc.Nodes[sk.JointNodes[i]].Name
			sj.ID = ModelNodeID(model, r.object, sk.JointNodes[i])
		case sk.Doc != nil && i < len(sk.Doc.Joints):
			sj.Name, sj.ID = sk.Doc.Joints[i], sk.Doc.Joints[i]
		case j != nil:
			sj.Name, sj.ID = j.Name, j.Name
		}
		if j != nil {
			for p := j.Parent(); p != nil; p = p.Parent() {
				if pi, ok := index[p]; ok {
					sj.Parent = pi
					break
				}
			}
		}
		out[i] = sj
	}
	return out
}

func (s *Scene) skinInfo(r *skinRec) SkinInfo {
	sk := r.skin
	info := SkinInfo{Object: r.object, Name: sk.Name, WorldSpace: sk.WorldSpace}
	var doc *gltf.Document
	model := s.Built.Models[r.object]
	if model != nil && !sk.WorldSpace {
		doc = model.Doc
	}
	info.Joints = s.skinJoints(r)
	sums := make([]float64, len(sk.Joints))
	for i, j := range sk.Joints {
		sj := info.Joints[i]
		if j != nil {
			rest := j.WorldTransform().Pos
			if i < len(sk.InverseBind) {
				if m, ok := sk.InverseBind[i].Inverse(); ok {
					// A glTF skin's bind pose is in the model's space, which the model object places in the world; an envelope skin's is in world space.
					if on := s.Built.Objects[r.object]; on != nil && !sk.WorldSpace {
						m = on.WorldMatrix().Mul(m)
					}
					rest = m.TransformPoint(math3d.Vec3{})
				}
			}
			sj.RestPos = vec(rest)
		}
		info.Joints[i] = sj
	}
	for _, d := range r.draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil {
				continue
			}
			info.Parts++
			info.Vertices += len(p.Mesh.Positions)
			n := min(len(p.Skin.Joints), len(p.Skin.Weights))
			for v := range n {
				js, w := p.Skin.Joints[v], p.Skin.Weights[v]
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				infl := 0
				var counted [4]int
				for k := range 4 {
					if !(ws[k] > 0) {
						continue
					}
					infl++
					ji := int(js[k])
					if ji >= len(sk.Joints) {
						continue
					}
					sums[ji] += float64(ws[k])
					// A vertex that names a joint twice counts once toward that joint.
					if !slices.Contains(counted[:k], ji+1) {
						info.Joints[ji].Vertices++
					}
					counted[k] = ji + 1
				}
				info.MaxInfluences = max(info.MaxInfluences, infl)
			}
		}
	}
	for i := range info.Joints {
		if info.Vertices > 0 {
			info.Joints[i].WeightShare = r4(float32(sums[i] / float64(info.Vertices)))
		}
	}
	if si := gltfSkinIndex(doc, sk); si >= 0 {
		var dropped []int
		info.Weights, dropped = gltfSkinWeights(doc, si, s.Built.Models[r.object], len(sk.Joints))
		for ji, n := range dropped {
			info.Joints[ji].DroppedVertices = n
		}
	} else {
		info.Weights = builtSkinWeights(r, len(sk.Joints))
	}
	return info
}

// weightChecker accumulates SkinWeightLog over vertices.
type weightChecker struct {
	log    SkinWeightLog
	joints int
	// dropped counts, per joint, the vertices whose weight on it NSGo Game drops; nil until one does.
	dropped []int
}

// vertex checks one vertex's influences: joint js[k] weighted by ws[k], four per JOINTS_n/WEIGHTS_n set, the first set first.
func (c *weightChecker) vertex(where string, js []uint16, ws []float32) {
	bad := false
	var sum float64
	nonFinite, negative, outOfRange := false, false, false
	for k := range ws {
		f := float64(ws[k])
		if math.IsNaN(f) || math.IsInf(f, 0) {
			nonFinite = true
			continue
		}
		if f < 0 {
			negative = true
		}
		if f != 0 && int(js[k]) >= c.joints {
			outOfRange = true
		}
		sum += f
	}
	if nonFinite {
		c.log.NonFinite++
		bad = true
	}
	if negative {
		c.log.Negative++
		bad = true
	}
	if outOfRange {
		c.log.JointOutOfRange++
		bad = true
	}
	if !nonFinite && !negative && !outOfRange && sum == 0 {
		c.log.Unweighted++
		return
	}
	notNorm := !nonFinite && math.Abs(sum-1) > WeightSumTol
	if notNorm {
		c.log.NotNormalized++
		bad = true
	}
	if !bad {
		return
	}
	c.log.Invalid++
	if c.log.First == "" {
		var why []string
		if nonFinite {
			why = append(why, "a weight is not finite")
		}
		if negative {
			why = append(why, "a weight is negative")
		}
		if outOfRange {
			why = append(why, fmt.Sprintf("a joint index is past the skin's %d joints", c.joints))
		}
		if notNorm {
			why = append(why, fmt.Sprintf("the weights sum to %.4g", sum))
		}
		c.log.First = fmt.Sprintf("%s: %s", where, strings.Join(why, ", "))
	}
}

func (c *weightChecker) mismatch(where string, joints, weights, verts int) {
	c.log.LengthMismatch++
	if c.log.First == "" {
		c.log.First = fmt.Sprintf("%s has %d JOINTS_0 and %d WEIGHTS_0 entries for %d vertices", where, joints, weights, verts)
	}
}

// drop records a vertex of which NSGo Game keeps only the influences kept, weighted keptW, dropping share of its weight. Its file influences are joint js[k] weighted by ws[k]; every joint with a positive file weight that is not kept counts the vertex once.
func (c *weightChecker) drop(js []uint16, ws []float32, kept [4]uint16, keptW math3d.Vec4, share float32) {
	c.log.Dropped++
	c.log.MaxDroppedShare = max(c.log.MaxDroppedShare, float64(r4(share)))
	kw := [4]float32{keptW.X, keptW.Y, keptW.Z, keptW.W}
	for k, j := range js {
		if !(ws[k] > 0) || int(j) >= c.joints || slices.Contains(js[:k], j) {
			continue
		}
		if i := slices.Index(kept[:], j); i >= 0 && kw[i] > 0 {
			continue
		}
		if c.dropped == nil {
			c.dropped = make([]int, c.joints)
		}
		c.dropped[j]++
	}
}

// gltfSkinWeights checks the weights the glTF file gives the primitives drawn with skin si: every built node with that skin and a mesh. A vertex's weights are summed over every complete JOINTS_n/WEIGHTS_n set, as glTF defines them. dropped counts, per joint, the vertices whose weight on it NSGo Game drops because they have more than four influences; it is nil when no vertex has.
func gltfSkinWeights(doc *gltf.Document, si int, m *scenemodel.Model, joints int) (log SkinWeightLog, dropped []int) {
	c := weightChecker{joints: joints}
	seen := map[int]bool{}
	for ni := range doc.Nodes {
		gn := &doc.Nodes[ni]
		if gn.Skin != si || gn.Mesh < 0 || gn.Mesh >= len(doc.Meshes) || seen[gn.Mesh] {
			continue
		}
		if m != nil && (ni >= len(m.Nodes) || m.Nodes[ni] == nil) {
			continue
		}
		seen[gn.Mesh] = true
		for pi := range doc.Meshes[gn.Mesh].Primitives {
			prim := &doc.Meshes[gn.Mesh].Primitives[pi]
			where := fmt.Sprintf("mesh %d primitive %d", gn.Mesh, pi)
			n := len(prim.Positions)
			if len(prim.Joints0) != n || len(prim.Weights0) != n {
				c.mismatch(where, len(prim.Joints0), len(prim.Weights0), n)
				continue
			}
			// The complete sets, which render3d.GLTFSkinInfluences merges; the loader decodes JOINTS_0/WEIGHTS_0 into both Joints0 and Joints[0].
			var sets []int
			for set := range min(len(prim.Joints), len(prim.Weights)) {
				if len(prim.Joints[set]) == n && len(prim.Weights[set]) == n {
					sets = append(sets, set)
				}
			}
			if len(sets) == 0 {
				sets = []int{-1}
			}
			js := make([]uint16, 4*len(sets))
			ws := make([]float32, len(js))
			for v := range n {
				for i, set := range sets {
					j, w := prim.Joints0[v], prim.Weights0[v]
					if set >= 0 {
						j, w = prim.Joints[set][v], prim.Weights[set][v]
					}
					copy(js[4*i:], j[:])
					ws[4*i], ws[4*i+1], ws[4*i+2], ws[4*i+3] = w.X, w.Y, w.Z, w.W
				}
				c.vertex(fmt.Sprintf("%s vertex %d", where, v), js, ws)
				if kept, keptW, share := render3d.GLTFSkinInfluences(prim, v); share > 0 {
					c.drop(js, ws, kept, keptW, share)
				}
			}
		}
	}
	return c.log, c.dropped
}

// builtSkinWeights checks the built weights of the parts r deforms.
func builtSkinWeights(r *skinRec, joints int) SkinWeightLog {
	c := weightChecker{joints: joints}
	for _, d := range r.draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil {
				continue
			}
			where := fmt.Sprintf("part %d", pi)
			n := len(p.Mesh.Positions)
			if len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
				c.mismatch(where, len(p.Skin.Joints), len(p.Skin.Weights), n)
				continue
			}
			for v := range n {
				w := p.Skin.Weights[v]
				c.vertex(fmt.Sprintf("%s vertex %d", where, v), p.Skin.Joints[v][:], []float32{w.X, w.Y, w.Z, w.W})
			}
		}
	}
	return c.log
}

// skinChecks reports skin-weights-invalid for every skin whose weights are broken, skin-vertex-unweighted for every skin with vertices of no weight, skin-weight-bleed and skin-joint-outside as skinQuality finds them, skin-influences-dropped for every glTF skin with vertices of more than four influences, whose smallest NSGo Game drops, and skin-joint-unweighted for every skin with joints that carry no weight in the file.
func (in *inspector) skinChecks() {
	for _, r := range sceneSkins(in.s.Built) {
		info := in.s.skinInfo(r)
		field := "skin"
		if !r.skin.WorldSpace {
			field = "model"
		}
		if w := info.Weights; w.Invalid > 0 || w.LengthMismatch > 0 {
			in.add(r.object, field, diag.Error, diag.CodeSkinWeightsInvalid,
				fmt.Sprintf("skin %q of %q has %d vertices with invalid weights (%d negative, %d not finite, %d not summing to 1, %d naming a joint past its %d joints) and %d primitives whose JOINTS_0 or WEIGHTS_0 does not cover every vertex; first: %s",
					info.Name, r.object, w.Invalid, w.Negative, w.NonFinite, w.NotNormalized, w.JointOutOfRange, len(info.Joints), w.LengthMismatch, w.First),
				"re-export the model so every skinned vertex has four non-negative weights summing to 1 on joints of its skin, and every skinned primitive has one JOINTS_0 and one WEIGHTS_0 entry per vertex")
		}
		if w := info.Weights; w.Unweighted > 0 {
			in.add(r.object, field, diag.Error, diag.CodeSkinVertexUnweighted,
				fmt.Sprintf("skin %q of %q has %d vertices with no weight on any joint, which NSGo Game binds wholly to the first joint each lists, so they do not follow the bones around them", info.Name, r.object, w.Unweighted),
				"weight every skinned vertex to the bones it should follow; kiln rig weights an unskinned mesh's every vertex")
		}
		in.skinQuality(r, info, field)
		if w := info.Weights; w.Dropped > 0 {
			var only []string
			for _, j := range info.Joints {
				if j.Vertices == 0 && j.DroppedVertices > 0 {
					only = append(only, j.ID)
				}
			}
			msg := fmt.Sprintf("skin %q of %q gives %d vertices more than four influences across its JOINTS_n/WEIGHTS_n sets; NSGo Game keeps each vertex's four largest and renormalises them, so kiln and the game drop up to %.3g%% of a vertex's weight", info.Name, r.object, w.Dropped, 100*w.MaxDroppedShare)
			if len(only) > 0 {
				verb := "carries"
				if len(only) > 1 {
					verb = "carry"
				}
				msg += fmt.Sprintf(", and %s %s only dropped weight, so nothing follows them", strings.Join(only, ", "), verb)
			}
			in.add(r.object, field, diag.Warning, diag.CodeSkinInfluencesDropped, msg,
				"re-export the model with at most four influences per vertex (limit bone influences to 4 in the exporter) so the game draws what the file describes")
		}
		if info.Vertices == 0 {
			continue
		}
		var idle []string
		for _, j := range info.Joints {
			if j.Vertices == 0 && j.DroppedVertices == 0 {
				idle = append(idle, j.ID)
			}
		}
		if len(idle) > 0 {
			in.add(r.object, field, diag.Info, diag.CodeSkinJointUnweighted,
				fmt.Sprintf("%d of the %d joints of skin %q of %q carry no vertex weight: %s", len(idle), len(info.Joints), info.Name, r.object, strings.Join(idle, ", ")),
				"nothing to do when they are end effectors or helpers; otherwise weight the vertices around them, or drop them from the skin to save bones")
		}
	}
}
