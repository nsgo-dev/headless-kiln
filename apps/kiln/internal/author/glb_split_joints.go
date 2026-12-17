package author

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// A glTF node carries one skin and JOINTS_0 indexes that skin's joint array, so a primitive cannot be given its own palette while it shares a node with others. Each palette therefore becomes its own node and its own skin: a subset of the source skin's joint nodes, in source order, with their inverse bind matrices. The joint nodes themselves are shared, so every palette poses from the same skeleton and animation. This is the layout three.js, Babylon.js, Godot and Unity import as several skinned meshes on one armature, and it caps the uniform array a skinning shader needs at maxJoints matrices.

// jointSplitPiece is one cluster of a source part's triangles whose influences fit one palette.
type jointSplitPiece struct {
	part   int
	tris   []int
	joints []int
}

// splitGLBSkinsByJoints splits every skinned drawable of b whose skin has more than maxJoints joints into drawables whose skins have at most maxJoints joints each. Triangles are clustered greedily in index order: a piece takes every remaining triangle whose non-zero influences keep its joint set within maxJoints, and the next piece starts from the first triangle left over. Pieces are then packed first-fit into palettes, the first of which stays on the source node; the others go on new sibling nodes. Joints no vertex weighs on fill spare palette slots so the skeleton survives the export; those that fit nowhere are returned by name.
func splitGLBSkinsByJoints(b *scenemodel.Built, maxJoints int) (split, palettes int, unbound []string, err error) {
	if maxJoints <= 0 {
		return 0, 0, nil, nil
	}
	var (
		out       []*scenemodel.Drawable
		sourceJts []*scene3d.Node
		seenJt    = map[*scene3d.Node]bool{}
	)
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil || len(d.Skin.Joints) <= maxJoints {
			out = append(out, d)
			continue
		}
		for _, j := range d.Skin.Joints {
			if j != nil && !seenJt[j] {
				seenJt[j] = true
				sourceJts = append(sourceJts, j)
			}
		}
		ds, err := splitDrawableByJoints(b, d, maxJoints)
		if err != nil {
			return 0, 0, nil, err
		}
		split++
		palettes += len(ds)
		out = append(out, ds...)
	}
	b.Drawables = out
	if split == 0 {
		return 0, 0, nil, nil
	}
	bound := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil {
			for _, j := range d.Skin.Joints {
				bound[j] = true
			}
		}
	}
	for _, j := range sourceJts {
		if !bound[j] {
			unbound = append(unbound, j.Name)
		}
	}
	return split, palettes, unbound, nil
}

func splitDrawableByJoints(b *scenemodel.Built, d *scenemodel.Drawable, maxJoints int) ([]*scenemodel.Drawable, error) {
	src := d.Skin
	nJoints := len(src.Joints)
	morphWeights := d.MorphWeights()
	srcParts := d.Parts
	morphs := make([][]scenemodel.MorphTarget, len(d.Parts))
	var rigid []int
	var pieces []jointSplitPiece
	for pi := range d.Parts {
		p := &d.Parts[pi]
		morphs[pi] = d.MorphTargets(pi)
		if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
			rigid = append(rigid, pi)
			continue
		}
		if len(p.LODs) > 0 {
			return nil, fmt.Errorf("glbopt: object %q part %d has %d LOD level(s), which -max-joints cannot split; split the skin before generating LODs", d.Object, pi, len(p.LODs))
		}
		ps, err := clusterPartByJoints(d, pi, nJoints, maxJoints)
		if err != nil {
			return nil, err
		}
		pieces = append(pieces, ps...)
	}

	// Pack pieces first-fit into palettes, each a set of source joint indices.
	type palette struct {
		pieces []int
		in     []bool
		size   int
	}
	var pals []*palette
	for i := range pieces {
		placed := false
		for _, pl := range pals {
			add := 0
			for _, j := range pieces[i].joints {
				if !pl.in[j] {
					add++
				}
			}
			if pl.size+add <= maxJoints {
				pl.pieces = append(pl.pieces, i)
				for _, j := range pieces[i].joints {
					if !pl.in[j] {
						pl.in[j] = true
						pl.size++
					}
				}
				placed = true
				break
			}
		}
		if !placed {
			pl := &palette{pieces: []int{i}, in: make([]bool, nJoints)}
			for _, j := range pieces[i].joints {
				pl.in[j] = true
			}
			pl.size = len(pieces[i].joints)
			pals = append(pals, pl)
		}
	}
	if len(pals) == 0 {
		// A drawable with only rigid parts keeps them on the source node under a palette of its first joints.
		pals = append(pals, &palette{in: make([]bool, nJoints)})
	}
	// Joints no piece weighs on keep the skeleton whole where a palette has room.
	for j := range nJoints {
		used := false
		for _, pl := range pals {
			if pl.in[j] {
				used = true
				break
			}
		}
		if used {
			continue
		}
		for _, pl := range pals {
			if pl.size < maxJoints {
				pl.in[j] = true
				pl.size++
				break
			}
		}
	}

	out := make([]*scenemodel.Drawable, 0, len(pals))
	for k, pl := range pals {
		local := make([]int, nJoints)
		sub := &scenemodel.Skin{
			Name:       src.Name,
			Object:     src.Object,
			Doc:        src.Doc,
			Radius:     src.Radius,
			WorldSpace: src.WorldSpace,
		}
		if k > 0 && sub.Name != "" {
			sub.Name += "_" + strconv.Itoa(k)
		}
		for j := range nJoints {
			if !pl.in[j] {
				continue
			}
			local[j] = len(sub.Joints)
			sub.Joints = append(sub.Joints, src.Joints[j])
			ibm := math3d.Mat4Identity()
			if j < len(src.InverseBind) {
				ibm = src.InverseBind[j]
			}
			sub.InverseBind = append(sub.InverseBind, ibm)
			if len(src.JointNodes) == nJoints {
				sub.JointNodes = append(sub.JointNodes, src.JointNodes[j])
			}
		}

		var parts []scenemodel.Part
		var partMorphs [][]scenemodel.MorphTarget
		if k == 0 {
			for _, pi := range rigid {
				parts = append(parts, srcParts[pi])
				partMorphs = append(partMorphs, morphs[pi])
			}
		}
		for _, i := range pl.pieces {
			pc := &pieces[i]
			part, pm := buildJointSplitPart(&srcParts[pc.part], morphs[pc.part], pc.tris, local)
			parts = append(parts, part)
			partMorphs = append(partMorphs, pm)
		}

		nd := d
		if k > 0 {
			nd = cloneDrawableOnSibling(b, d, k)
		}
		nd.Parts = parts
		nd.Skin = sub
		if src.WorldSpace {
			sub.Node, sub.Drawable = nd.Node, nd
		}
		for pi, pm := range partMorphs {
			if len(pm) == 0 {
				continue
			}
			if err := nd.SetMorphTargets(pi, pm); err != nil {
				return nil, fmt.Errorf("glbopt: object %q: %w", d.Object, err)
			}
		}
		if len(morphWeights) > 0 {
			if err := nd.SetMorphWeights(morphWeights); err != nil {
				return nil, fmt.Errorf("glbopt: object %q: %w", d.Object, err)
			}
		}
		out = append(out, nd)
	}

	if src.WorldSpace {
		if i := slices.Index(b.Skins, src); i >= 0 {
			subs := make([]*scenemodel.Skin, len(out))
			for k, nd := range out {
				subs[k] = nd.Skin
			}
			b.Skins = slices.Replace(b.Skins, i, i+1, subs...)
		}
	}
	return out, nil
}

// clusterPartByJoints groups the triangles of part pi of d into pieces whose non-zero influences span at most maxJoints joints of the drawable's skin.
func clusterPartByJoints(d *scenemodel.Drawable, pi, nJoints, maxJoints int) ([]jointSplitPiece, error) {
	p := &d.Parts[pi]
	idx := p.Mesh.Indices
	if len(idx) == 0 {
		idx = make([]uint32, len(p.Mesh.Positions)/3*3)
		for i := range idx {
			idx[i] = uint32(i)
		}
	}
	nv := len(p.Mesh.Positions)
	triCount := len(idx) / 3
	triJoints := make([][]int, triCount)
	for t := range triCount {
		var js []int
		for c := range 3 {
			v := int(idx[3*t+c])
			if v >= nv {
				return nil, fmt.Errorf("glbopt: object %q part %d triangle %d indexes vertex %d of %d", d.Object, pi, t, v, nv)
			}
			w := p.Skin.Weights[v]
			ws := [4]float32{w.X, w.Y, w.Z, w.W}
			for s := range 4 {
				if ws[s] == 0 {
					continue
				}
				j := int(p.Skin.Joints[v][s])
				if j >= nJoints {
					return nil, fmt.Errorf("glbopt: object %q part %d vertex %d weighs on joint %d of a %d-joint skin", d.Object, pi, v, j, nJoints)
				}
				if !slices.Contains(js, j) {
					js = append(js, j)
				}
			}
		}
		if len(js) > maxJoints {
			return nil, fmt.Errorf("glbopt: object %q part %d triangle %d weighs on %d joints, more than -max-joints %d", d.Object, pi, t, len(js), maxJoints)
		}
		slices.Sort(js)
		triJoints[t] = js
	}

	assigned := make([]bool, triCount)
	in := make([]bool, nJoints)
	var pieces []jointSplitPiece
	for first := 0; first < triCount; {
		pc := jointSplitPiece{part: pi}
		for t := first; t < triCount; t++ {
			if assigned[t] {
				continue
			}
			add := 0
			for _, j := range triJoints[t] {
				if !in[j] {
					add++
				}
			}
			if len(pc.joints)+add > maxJoints {
				continue
			}
			for _, j := range triJoints[t] {
				if !in[j] {
					in[j] = true
					pc.joints = append(pc.joints, j)
				}
			}
			assigned[t] = true
			pc.tris = append(pc.tris, t)
		}
		for _, j := range pc.joints {
			in[j] = false
		}
		slices.Sort(pc.joints)
		pieces = append(pieces, pc)
		for first < triCount && assigned[first] {
			first++
		}
	}
	return pieces, nil
}

// buildJointSplitPart returns a copy of p holding only triangles tris, its vertices compacted in first-use order with every vertex attribute, influence and morph delta carried along, and its joint indices rewritten through local into the palette's skin. Zero-weight influences point at palette joint 0.
func buildJointSplitPart(p *scenemodel.Part, morphs []scenemodel.MorphTarget, tris []int, local []int) (scenemodel.Part, []scenemodel.MorphTarget) {
	src := p.Mesh
	idx := src.Indices
	n := len(src.Positions)
	remap := make(map[uint32]uint32)
	var order []uint32
	indices := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		for c := range 3 {
			v := uint32(3*t + c)
			if len(idx) > 0 {
				v = idx[3*t+c]
			}
			nv, ok := remap[v]
			if !ok {
				nv = uint32(len(order))
				remap[v] = nv
				order = append(order, v)
			}
			indices = append(indices, nv)
		}
	}

	out := *p
	out.LODs = nil
	out.Mesh = render3d.Mesh{
		Positions:    pickJointSplit(src.Positions, order, n),
		Normals:      pickJointSplit(src.Normals, order, n),
		UVs:          pickJointSplit(src.UVs, order, n),
		Indices:      indices,
		Colors:       pickJointSplit(src.Colors, order, n),
		LinearColors: pickJointSplit(src.LinearColors, order, n),
		Tangents:     pickJointSplit(src.Tangents, order, n),
		UV2s:         pickJointSplit(src.UV2s, order, n),
	}
	out.VertexColors = pickJointSplit(p.VertexColors, order, n)
	if len(out.VertexColors) == len(order) && len(src.LinearColors) == n {
		out.Mesh.LinearColors = out.VertexColors
	}

	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(order)),
		Weights: pickJointSplit(p.Skin.Weights, order, n),
	}
	for i, v := range order {
		w := p.Skin.Weights[v]
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		for s := range 4 {
			if ws[s] != 0 {
				skin.Joints[i][s] = uint16(local[p.Skin.Joints[v][s]])
			}
		}
	}
	out.Skin = skin

	var outMorphs []scenemodel.MorphTarget
	if len(morphs) > 0 {
		outMorphs = make([]scenemodel.MorphTarget, len(morphs))
		for ti, mt := range morphs {
			outMorphs[ti] = scenemodel.MorphTarget{
				Name:      mt.Name,
				Positions: pickJointSplit(mt.Positions, order, n),
				Normals:   pickJointSplit(mt.Normals, order, n),
			}
		}
	}
	return out, outMorphs
}

func pickJointSplit[T any](src []T, order []uint32, n int) []T {
	if len(src) != n {
		return nil
	}
	dst := make([]T, len(order))
	for i, v := range order {
		dst[i] = src[v]
	}
	return dst
}

// cloneDrawableOnSibling returns a copy of d drawn at a new node placed beside d.Node with the same transform, named after it with suffix k, and registered in b.Objects next to d.Node's entry so exports that start from objects reach it. A d.Node without a parent gets the new node as its child with the identity transform, which draws at the same place.
func cloneDrawableOnSibling(b *scenemodel.Built, d *scenemodel.Drawable, k int) *scenemodel.Drawable {
	src := d.Node
	nn := scene3d.NewNode(src.Name + "_" + strconv.Itoa(k))
	nn.Visible, nn.Enabled, nn.Layer = src.Visible, src.Enabled, src.Layer
	nn.SetLocalBounds(src.LocalBounds)
	if parent := src.Parent(); parent != nil {
		nn.SetLocal(src.Local)
		nn.SetParent(parent, false)
	} else {
		nn.SetParent(src, false)
	}
	for _, id := range slices.Sorted(maps.Keys(b.Objects)) {
		if b.Objects[id] != src {
			continue
		}
		key := id + "_" + strconv.Itoa(k)
		for b.Objects[key] != nil {
			key += "_"
		}
		b.Objects[key] = nn
		break
	}
	nd := *d
	nd.Node = nn
	return &nd
}
