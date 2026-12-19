package sceneclothedit1

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ResolveNode returns the built node a cutscene id names, as NSGo Game's timeline player and game check resolve it (scenemodel.Built.Node): the scene object with that id, else, for "<object>/<name>" or "<object>/#<index>" where <object> is an object with model:, the glTF node of that model with that unique name or index, the longest such object id first. modelNode reports the second case. A node the build did not create (outside a modelNode selection, a consumed LOD level) is not found.
func (s *Scene) ResolveNode(id string) (n *scene3d.Node, modelNode, ok bool) {
	r := s.LookupNode(id)
	return r.Node, r.Node != nil && r.Model != "", r.Node != nil
}

// LookupNode resolves id as ResolveNode does and, when it names no node, says why.
func (s *Scene) LookupNode(id string) scenecore3.NodeLookup {
	r := scenecore3.NodeLookup{Index: -1}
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
		r := scenecore3.NodeLookup{Model: near, Index: -1}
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
func (s *Scene) lookupModelNode(r *scenecore3.NodeLookup, m *scenemodel.Model, rest string) {
	doc := m.Doc
	built := func(ni int) bool { return ni >= 0 && ni < len(m.Nodes) && m.Nodes[ni] != nil }
	listFix := func(prefix string) string {
		ids := scenecore5.ModelNodeIDs(r.Model, m, true)
		if len(ids) == 0 {
			ids = scenecore5.ModelNodeIDs(r.Model, m, false)
		}
		kind := "joints"
		if !scenecore3.ModelHasJoints(m) {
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
		if n := formspec.Nearest(r.Model+"/"+rest, scenecore5.ModelNodeIDs(r.Model, m, false)); n != "" {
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

// skinJoints returns the joints of r with their index, name, id and parent filled in.
func (s *Scene) SkinJoints(r *scenecore3.SkinRec) []scenecore5.SkinJoint {
	sk := r.Skin
	var doc *gltf.Document
	model := s.Built.Models[r.Object]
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
	out := make([]scenecore5.SkinJoint, len(sk.Joints))
	for i, j := range sk.Joints {
		sj := scenecore5.SkinJoint{Index: i, Parent: -1}
		switch {
		case doc != nil && i < len(sk.JointNodes) && sk.JointNodes[i] >= 0 && sk.JointNodes[i] < len(doc.Nodes):
			sj.Name = doc.Nodes[sk.JointNodes[i]].Name
			sj.ID = scenecore3.ModelNodeID(model, r.Object, sk.JointNodes[i])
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

func (s *Scene) SkinInfo(r *scenecore3.SkinRec) scenecore6.SkinInfo {
	sk := r.Skin
	info := scenecore6.SkinInfo{Object: r.Object, Name: sk.Name, WorldSpace: sk.WorldSpace}
	var doc *gltf.Document
	model := s.Built.Models[r.Object]
	if model != nil && !sk.WorldSpace {
		doc = model.Doc
	}
	info.Joints = s.SkinJoints(r)
	sums := make([]float64, len(sk.Joints))
	for i, j := range sk.Joints {
		sj := info.Joints[i]
		if j != nil {
			rest := j.WorldTransform().Pos
			if i < len(sk.InverseBind) {
				if m, ok := sk.InverseBind[i].Inverse(); ok {
					// A glTF skin's bind pose is in the model's space, which the model object places in the world; an envelope skin's is in world space.
					if on := s.Built.Objects[r.Object]; on != nil && !sk.WorldSpace {
						m = on.WorldMatrix().Mul(m)
					}
					rest = m.TransformPoint(math3d.Vec3{})
				}
			}
			sj.RestPos = scenescatter.InternalVec(rest)
		}
		info.Joints[i] = sj
	}
	for _, d := range r.Draws {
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
			info.Joints[i].WeightShare = scenecore2.R4(float32(sums[i] / float64(info.Vertices)))
		}
	}
	if si := scenecore3.GltfSkinIndex(doc, sk); si >= 0 {
		var dropped []int
		info.Weights, dropped = scenecore6.GltfSkinWeights(doc, si, s.Built.Models[r.Object], len(sk.Joints))
		for ji, n := range dropped {
			info.Joints[ji].DroppedVertices = n
		}
	} else {
		info.Weights = scenecore6.BuiltSkinWeights(r, len(sk.Joints))
	}
	return info
}
