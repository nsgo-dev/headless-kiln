package dismember

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// buildStandalone builds cut k's severed limb as a model of its own, for spawning as a physics prop: the triangles of the cut and of every cut under it, closed by the cut's piece-side caps, posed at rest and re-rooted at the cut joint, which becomes a root joint at the origin with the joints under it keeping their local transforms. Each vertex keeps only its influences on the limb's joints, renormalised, and one with none is bound wholly to the root; morph targets are left out.
func buildStandalone(groups groupList, cs *cutSet, k int, capMat scenemodel.Material, capMatID uint32) *scenemodel.Built {
	name := cs.names[k]
	joint := groups.joint(name)
	toRoot, ok := joint.WorldMatrix().Inverse()
	if !ok {
		toRoot = math3d.Mat4Identity()
	}
	names := subtreeNames(joint, groups)
	index := map[string]int{}
	for i, n := range names {
		index[n] = i
	}
	orig := make([]*scene3d.Node, len(names))
	for i, n := range names {
		orig[i] = groups.joint(n)
	}

	layer := scene3d.NewNode("main")
	nodes := make([]*scene3d.Node, len(names))
	nodes[0] = scene3d.NewNode(name)
	_ = layer.AddChild(nodes[0])
	// Parents before children: by depth under the cut joint.
	depth := func(n *scene3d.Node) int {
		d := 0
		for p := n; p != nil && p != joint && p.Name != name; p = p.Parent() {
			d++
		}
		return d
	}
	order := make([]int, 0, len(names)-1)
	for i := 1; i < len(names); i++ {
		order = append(order, i)
	}
	slices.SortStableFunc(order, func(a, b int) int { return depth(orig[a]) - depth(orig[b]) })
	for _, i := range order {
		o := orig[i]
		pa := 0
		for p := o.Parent(); p != nil; p = p.Parent() {
			if j, ok := index[p.Name]; ok && nodes[j] != nil {
				pa = j
				break
			}
		}
		n := scene3d.NewNode(o.Name)
		if o.Parent() == orig[pa] {
			n.SetLocal(o.Local)
		} else if inv, ok := orig[pa].WorldMatrix().Inverse(); ok {
			if pos, rot, scale, ok := inv.Mul(o.WorldMatrix()).Decompose(); ok {
				n.SetLocal(math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
			}
		}
		_ = nodes[pa].AddChild(n)
		nodes[i] = n
	}
	skin := &scenemodel.Skin{Name: name, Joints: nodes, InverseBind: make([]math3d.Mat4, len(nodes))}
	for i, n := range nodes {
		if inv, ok := n.WorldMatrix().Inverse(); ok {
			skin.InverseBind[i] = inv
		} else {
			skin.InverseBind[i] = math3d.Mat4Identity()
		}
	}

	meshNode := scene3d.NewNode(name + "_piece")
	_ = layer.AddChild(meshNode)
	d := &scenemodel.Drawable{Object: name, Node: meshNode, Skin: skin}
	var meshID uint32 = 1
	inPiece := func(l int) bool { return l > 0 && cs.under(l-1, k) }
	for _, g := range groups {
		jm := g.skin.JointMatrices(nil, nil)
		remap := make([]int, len(g.skin.Joints))
		for j, jn := range g.skin.Joints {
			remap[j] = -1
			if jn != nil {
				if i, ok := index[jn.Name]; ok {
					remap[j] = i
				}
			}
		}
		place := func(p *scenemodel.Part) {
			for v := range p.Mesh.Positions {
				rest := math3d.Mat4Identity()
				if p.Skin != nil && v < len(p.Skin.Joints) {
					rest = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
				}
				m := toRoot.Mul(rest)
				p.Mesh.Positions[v] = m.TransformPoint(p.Mesh.Positions[v])
				if v < len(p.Mesh.Normals) {
					p.Mesh.Normals[v] = m.TransformDir(p.Mesh.Normals[v]).Norm()
				}
				if v < len(p.Mesh.Tangents) {
					t := p.Mesh.Tangents[v]
					x := m.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}).Norm()
					p.Mesh.Tangents[v] = math3d.Vec4{X: x.X, Y: x.Y, Z: x.Z, W: t.W}
				}
				if p.Skin != nil && v < len(p.Skin.Joints) {
					p.Skin.Joints[v], p.Skin.Weights[v] = restrict(p.Skin.Joints[v], p.Skin.Weights[v], remap)
				}
			}
		}
		for _, s := range g.srcs {
			for pi := range s.d.Parts {
				m, vc, sk, _, ok := s.keepParts(pi, inPiece)
				if !ok || sk == nil {
					continue
				}
				src := &s.d.Parts[pi]
				mat := src.Material
				if mat.Name == "" {
					mat.Name = src.MaterialExportName()
				}
				p := scenemodel.Part{Mesh: m, VertexColors: vc, MeshID: meshID, Material: mat, MaterialID: src.MaterialID, Skin: sk}
				meshID++
				place(&p)
				d.Parts = append(d.Parts, p)
			}
		}
		for _, s := range g.srcs {
			for _, c := range s.caps {
				if c.cut != k || c.outer {
					continue
				}
				m := c.mesh
				m.Positions = slices.Clone(m.Positions)
				m.Normals = slices.Clone(m.Normals)
				m.UVs = slices.Clone(m.UVs)
				m.Indices = slices.Clone(m.Indices)
				sk := &scenemodel.PartSkin{Joints: slices.Clone(c.skin.Joints), Weights: slices.Clone(c.skin.Weights)}
				p := scenemodel.Part{Mesh: m, MeshID: meshID, Material: capMat, MaterialID: capMatID, Skin: sk}
				meshID++
				place(&p)
				d.Parts = append(d.Parts, p)
			}
		}
	}
	bounds := math3d.AABBEmpty()
	for _, p := range d.Parts {
		for _, pos := range p.Mesh.Positions {
			bounds = bounds.ExpandPoint(pos)
		}
	}
	meshNode.SetLocalBounds(bounds)
	mats := map[uint32]bool{}
	for _, p := range d.Parts {
		mats[p.MaterialID] = true
	}
	return &scenemodel.Built{
		Nodes3D:   nodes3D(layer, map[string]*scene3d.Node{name: nodes[0], name + "_piece": meshNode}),
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    int(meshID),
		Materials: len(mats),
	}
}

// restrict keeps the influences of joints on the piece, remapped to its skin, renormalised; with none left the vertex is bound to the root joint.
func restrict(js [4]uint16, ws math3d.Vec4, remap []int) ([4]uint16, math3d.Vec4) {
	in := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
	var oj [4]uint16
	var ow [4]float32
	var total float32
	n := 0
	for i, w := range in {
		j := int(js[i])
		if w <= 0 || j >= len(remap) || remap[j] < 0 {
			continue
		}
		// A joint repeated across slots sums into one.
		merged := false
		for e := range n {
			if int(oj[e]) == remap[j] {
				ow[e] += w
				merged = true
				break
			}
		}
		if !merged {
			oj[n], ow[n] = uint16(remap[j]), w
			n++
		}
		total += w
	}
	if total <= 0 {
		return [4]uint16{}, math3d.Vec4{X: 1}
	}
	for i := range n {
		ow[i] /= total
	}
	return oj, math3d.Vec4{X: ow[0], Y: ow[1], Z: ow[2], W: ow[3]}
}

// nodes3D is a standalone piece's one layer and its objects.
func nodes3D(layer *scene3d.Node, objects map[string]*scene3d.Node) sceneformat.Nodes3D {
	return sceneformat.Nodes3D{Layers: map[string]*scene3d.Node{"main": layer}, Objects: objects}
}
