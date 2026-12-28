package authorglb

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
	split, palettes, unbound, _, err = splitGLBChainSkinsByJoints(b, maxJoints, nil)
	return split, palettes, unbound, err
}

// splitGLBChainSkinsByJoints is splitGLBSkinsByJoints for a scene holding LOD chains as drawables, each chain its finest drawable and then each coarser level's, nil where a level is missing, as scenelod.TakeLODLevels returns them. A chain whose finest skin is over maxJoints is split as one (splitChainByJoints): every level into the palettes of its finest level, so palette k of every level shares one skin and the palettes come back as chains of their own, in place of the chain in the chains returned.
func splitGLBChainSkinsByJoints(b *scenemodel.Built, maxJoints int, chains [][]*scenemodel.Drawable) (split, palettes int, unbound []string, out [][]*scenemodel.Drawable, err error) {
	if maxJoints <= 0 {
		return 0, 0, nil, chains, nil
	}
	chainOf := map[*scenemodel.Drawable]int{}
	member := map[*scenemodel.Drawable]bool{}
	for ci, c := range chains {
		chainOf[c[0]] = ci
		for _, d := range c {
			member[d] = true
		}
	}
	var (
		sourceJts []*scene3d.Node
		seenJt    = map[*scene3d.Node]bool{}
		replaced  = map[*scenemodel.Drawable][]*scenemodel.Drawable{}
		splitOf   = map[int][][]*scenemodel.Drawable{}
	)
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil || len(d.Skin.Joints) <= maxJoints {
			continue
		}
		chain := []*scenemodel.Drawable{d}
		ci, finest := chainOf[d]
		if finest {
			chain = chains[ci]
		} else if member[d] {
			// A coarser level is split with its finest one, into its palettes.
			continue
		}
		for _, j := range d.Skin.Joints {
			if j != nil && !seenJt[j] {
				seenJt[j] = true
				sourceJts = append(sourceJts, j)
			}
		}
		pals, err := splitChainByJoints(b, chain, maxJoints)
		if err != nil {
			return 0, 0, nil, nil, err
		}
		split++
		palettes += len(pals)
		for n, ld := range chain {
			if ld == nil {
				continue
			}
			for _, pc := range pals {
				replaced[ld] = append(replaced[ld], pc[n])
			}
		}
		if finest {
			splitOf[ci] = pals
		}
	}
	if split == 0 {
		return 0, 0, nil, chains, nil
	}
	drawables := make([]*scenemodel.Drawable, 0, len(b.Drawables))
	for _, d := range b.Drawables {
		if r, ok := replaced[d]; ok {
			drawables = append(drawables, r...)
			continue
		}
		drawables = append(drawables, d)
	}
	b.Drawables = drawables
	for ci, c := range chains {
		if pals, ok := splitOf[ci]; ok {
			out = append(out, pals...)
			continue
		}
		out = append(out, c)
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
	return split, palettes, unbound, out, nil
}

// jointSplitLevel is one level of a chain splitChainByJoints splits: its drawable, its parts with their influences on the finest level's skin, their morph targets and weights, and the parts it draws without influences.
type jointSplitLevel struct {
	d       *scenemodel.Drawable
	parts   []scenemodel.Part
	morphs  [][]scenemodel.MorphTarget
	weights []float32
	rigid   []int
	// skinned are the parts it draws with influences, and on a coarser level triJoints the joints each of their triangles weighs on (triangleJoints).
	skinned   []int
	triJoints [][][]int
}

// splitChainByJoints splits chain, a skinned drawable and the drawables of its coarser LOD levels, nil where a level is missing, into joint palettes of at most maxJoints joints, and returns each palette's drawables by level. The palettes are those of the finest level, clustered and packed as splitGLBSkinsByJoints describes, so that every level of a palette is posed by one skin and NSGo Game pairs the levels again (chainJointPalettes). Rigid parts stay on the source nodes, in the first palette.
func splitChainByJoints(b *scenemodel.Built, chain []*scenemodel.Drawable, maxJoints int) ([][]*scenemodel.Drawable, error) {
	d := chain[0]
	src := d.Skin
	nJoints := len(src.Joints)
	levels := make([]*jointSplitLevel, len(chain))
	for n, ld := range chain {
		if ld == nil {
			continue
		}
		lv := &jointSplitLevel{d: ld, parts: ld.Parts, weights: ld.MorphWeights(), morphs: make([][]scenemodel.MorphTarget, len(ld.Parts))}
		if n > 0 {
			var err error
			if lv.parts, err = levelPartsOnSkin(ld, n, src); err != nil {
				return nil, err
			}
		}
		for pi := range lv.parts {
			p := &lv.parts[pi]
			lv.morphs[pi] = ld.MorphTargets(pi)
			if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
				lv.rigid = append(lv.rigid, pi)
				continue
			}
			if len(p.LODs) > 0 {
				return nil, fmt.Errorf("glbopt: object %q part %d has %d LOD level(s), which -max-joints cannot split; split the skin before generating LODs", ld.Object, pi, len(p.LODs))
			}
			lv.skinned = append(lv.skinned, pi)
			if n > 0 {
				tj, err := triangleJoints(fmt.Sprintf("object %q LOD level %d", ld.Object, n), p, pi, nJoints, maxJoints)
				if err != nil {
					return nil, err
				}
				lv.triJoints = append(lv.triJoints, tj)
			}
		}
		levels[n] = lv
	}

	pieces, pals, err := chainJointPalettes(levels, nJoints, maxJoints)
	if err != nil {
		return nil, err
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

	subs := make([]*scenemodel.Skin, len(pals))
	locals := make([][]int, len(pals))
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
		subs[k], locals[k] = sub, local
	}

	out := make([][]*scenemodel.Drawable, len(pals))
	for k := range out {
		out[k] = make([]*scenemodel.Drawable, len(chain))
	}
	for n, lv := range levels {
		if lv == nil {
			continue
		}
		for k, pl := range pals {
			var parts []scenemodel.Part
			var partMorphs [][]scenemodel.MorphTarget
			if k == 0 {
				for _, pi := range lv.rigid {
					parts = append(parts, lv.parts[pi])
					partMorphs = append(partMorphs, lv.morphs[pi])
				}
			}
			var ps []jointSplitPiece
			if n == 0 {
				for _, i := range pl.pieces {
					ps = append(ps, pieces[i])
				}
			} else {
				ps = pl.levels[n]
			}
			for _, pc := range ps {
				part, pm := buildJointSplitPart(&lv.parts[pc.part], lv.morphs[pc.part], pc.tris, locals[k])
				parts = append(parts, part)
				partMorphs = append(partMorphs, pm)
			}

			nd := lv.d
			if k > 0 {
				nd = cloneDrawableOnSibling(b, lv.d, k)
			}
			nd.Parts = parts
			nd.Skin = subs[k]
			if src.WorldSpace && n == 0 {
				subs[k].Node, subs[k].Drawable = nd.Node, nd
			}
			for pi, pm := range partMorphs {
				if len(pm) == 0 {
					continue
				}
				if err := nd.SetMorphTargets(pi, pm); err != nil {
					return nil, fmt.Errorf("glbopt: object %q: %w", lv.d.Object, err)
				}
			}
			if len(lv.weights) > 0 {
				if err := nd.SetMorphWeights(lv.weights); err != nil {
					return nil, fmt.Errorf("glbopt: object %q: %w", lv.d.Object, err)
				}
			}
			out[k][n] = nd
		}
	}
	// The palettes split off share the finest drawable's record of what its levels have of their own, but each draws its levels at nodes of its own, without the metadata the first one keeps.
	for _, c := range out[1:] {
		c[0].LODNodes = slices.Clone(c[0].LODNodes)
		for n := range c[0].LODNodes {
			ln := &c[0].LODNodes[n]
			ln.Extras = nil
			switch {
			case ln.Node == nil:
			case n < len(c) && c[n] != nil:
				ln.Node = c[n].Node
			default:
				ln.Node = nil
			}
		}
	}

	if src.WorldSpace {
		if i := slices.Index(b.Skins, src); i >= 0 {
			b.Skins = slices.Replace(b.Skins, i, i+1, subs...)
		}
	}
	return out, nil
}

// jointPalette is a set of source joint indices and what each level of a chain draws with it: indices into the finest level's pieces, and the pieces of each coarser level, by level.
type jointPalette struct {
	pieces []int
	in     []bool
	size   int
	levels [][]jointSplitPiece
}

// chainJointPalettes clusters the skinned parts of levels[0], the finest level of a chain, into pieces, packs them first-fit into palettes and places the coarser levels' triangles in them (placeChainLevels). When the coarser levels do not fit, the finest level is packed again into palettes one joint smaller, which leaves each room for the joints the coarser levels add, down to palettes of one joint; a chain that fits at no size is refused with what kept it from fitting at full size. A drawable without coarser levels is packed once, at full size.
func chainJointPalettes(levels []*jointSplitLevel, nJoints, maxJoints int) ([]jointSplitPiece, []*jointPalette, error) {
	base := levels[0]
	var firstErr error
	for capacity := maxJoints; capacity > 0; capacity-- {
		var pieces []jointSplitPiece
		var err error
		for _, pi := range base.skinned {
			var ps []jointSplitPiece
			if ps, err = clusterPartByJoints(base.d.Object, &base.parts[pi], pi, nJoints, capacity); err != nil {
				break
			}
			pieces = append(pieces, ps...)
		}
		if err != nil {
			if firstErr == nil {
				return nil, nil, err
			}
			// Smaller palettes cannot hold a triangle this one could not.
			break
		}
		pals, err := placeChainLevels(packJointPalettes(pieces, nJoints, capacity, len(levels)), levels, maxJoints)
		if err == nil {
			return pieces, pals, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, nil, firstErr
}

// packJointPalettes packs pieces first-fit into palettes of at most capacity joints, or makes one empty palette when there are none, each with room for the pieces of levels levels.
func packJointPalettes(pieces []jointSplitPiece, nJoints, capacity, levels int) []*jointPalette {
	var pals []*jointPalette
	for i := range pieces {
		placed := false
		for _, pl := range pals {
			add := 0
			for _, j := range pieces[i].joints {
				if !pl.in[j] {
					add++
				}
			}
			if pl.size+add <= capacity {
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
			pl := &jointPalette{pieces: []int{i}, in: make([]bool, nJoints), levels: make([][]jointSplitPiece, levels)}
			for _, j := range pieces[i].joints {
				pl.in[j] = true
			}
			pl.size = len(pieces[i].joints)
			pals = append(pals, pl)
		}
	}
	if len(pals) == 0 {
		// A drawable with only rigid parts keeps them on the source node under a palette of its first joints.
		pals = append(pals, &jointPalette{in: make([]bool, nJoints), levels: make([][]jointSplitPiece, levels)})
	}
	return pals
}

// placeChainLevels places the triangles of each coarser level of levels in pals, the finest level's palettes: a triangle goes to the first palette holding every joint it weighs on, else the first with room under maxJoints to take those it lacks. A palette some level then draws nothing in is merged into the first other palette with room for its joints, since the levels of a palette make a chain only when each draws something; the first palette, which holds the rigid parts, draws something at any level that has them. It refuses levels that do not fit.
func placeChainLevels(pals []*jointPalette, levels []*jointSplitLevel, maxJoints int) ([]*jointPalette, error) {
	for n := 1; n < len(levels); n++ {
		lv := levels[n]
		if lv == nil {
			continue
		}
		for si, pi := range lv.skinned {
			for t, js := range lv.triJoints[si] {
				var into *jointPalette
				for _, pl := range pals {
					if !slices.ContainsFunc(js, func(j int) bool { return !pl.in[j] }) {
						into = pl
						break
					}
				}
				if into == nil {
					for _, pl := range pals {
						add := 0
						for _, j := range js {
							if !pl.in[j] {
								add++
							}
						}
						if pl.size+add <= maxJoints {
							into = pl
							for _, j := range js {
								if !pl.in[j] {
									pl.in[j] = true
									pl.size++
								}
							}
							break
						}
					}
				}
				if into == nil {
					return nil, fmt.Errorf("glbopt: object %q LOD level %d part %d triangle %d weighs on joints that no joint palette of its finest level has room for under -max-joints %d, so the chain cannot be kept; raise -max-joints", lv.d.Object, n, pi, t, maxJoints)
				}
				ps := &into.levels[n]
				if k := len(*ps) - 1; k >= 0 && (*ps)[k].part == pi {
					(*ps)[k].tris = append((*ps)[k].tris, t)
				} else {
					*ps = append(*ps, jointSplitPiece{part: pi, tris: []int{t}})
				}
			}
		}
	}
	for {
		empty, level := -1, 0
		for k, pl := range pals {
			for n := 1; n < len(levels) && empty < 0; n++ {
				if levels[n] != nil && len(pl.levels[n]) == 0 && (k > 0 || len(levels[n].rigid) == 0) {
					empty, level = k, n
				}
			}
			if empty >= 0 {
				break
			}
		}
		if empty < 0 {
			return pals, nil
		}
		into := -1
		for q, pl := range pals {
			if q == empty {
				continue
			}
			size := pl.size
			for j, in := range pals[empty].in {
				if in && !pl.in[j] {
					size++
				}
			}
			if size <= maxJoints {
				into = q
				break
			}
		}
		if into < 0 {
			return nil, fmt.Errorf("glbopt: object %q LOD level %d draws nothing in joint palette %d of %d, whose joints no other palette has room for under -max-joints %d, so the chain cannot be kept; raise -max-joints", levels[level].d.Object, level, empty+1, len(pals), maxJoints)
		}
		keep, drop := pals[min(into, empty)], pals[max(into, empty)]
		keep.pieces = append(keep.pieces, drop.pieces...)
		for n := range keep.levels {
			keep.levels[n] = append(keep.levels[n], drop.levels[n]...)
		}
		for j, in := range drop.in {
			if in && !keep.in[j] {
				keep.in[j] = true
				keep.size++
			}
		}
		pals = slices.Delete(pals, max(into, empty), max(into, empty)+1)
	}
}

// levelPartsOnSkin returns the parts of ld, level n of a chain whose finest level is skinned to src, with their influences indexing src's joints: ld's skin may list the joints in another order or only some of them, as NSGo Game allows a level's skin to, but must bind each with src's inverse bind matrix, or the level would draw displaced once posed by its palette's skin.
func levelPartsOnSkin(ld *scenemodel.Drawable, n int, src *scenemodel.Skin) ([]scenemodel.Part, error) {
	lsk := ld.Skin
	if lsk == nil || lsk == src {
		return ld.Parts, nil
	}
	remap := make([]uint16, len(lsk.Joints))
	same := len(lsk.Joints) == len(src.Joints)
	for i, j := range lsk.Joints {
		si := slices.Index(src.Joints, j)
		if si < 0 || !mat4Near(skinInverseBind(lsk, i), skinInverseBind(src, si)) {
			return nil, fmt.Errorf("glbopt: object %q LOD level %d is skinned to joint %q, which its finest level's skin does not bind the same way, so -max-joints cannot split the chain", ld.Object, n, jointName(j))
		}
		remap[i] = uint16(si)
		same = same && si == i
	}
	if same {
		return ld.Parts, nil
	}
	parts := slices.Clone(ld.Parts)
	for pi := range parts {
		ps := parts[pi].Skin
		if ps == nil {
			continue
		}
		joints := make([][4]uint16, len(ps.Joints))
		for v, js := range ps.Joints {
			for s, j := range js {
				if int(j) >= len(remap) {
					return nil, fmt.Errorf("glbopt: object %q LOD level %d part %d vertex %d weighs on joint %d of a %d-joint skin", ld.Object, n, pi, v, j, len(remap))
				}
				joints[v][s] = remap[j]
			}
		}
		parts[pi].Skin = &scenemodel.PartSkin{Joints: joints, Weights: ps.Weights}
	}
	return parts, nil
}

// skinInverseBind is the inverse bind matrix of joint i of s, the identity when s has none.
func skinInverseBind(s *scenemodel.Skin, i int) math3d.Mat4 {
	if i < len(s.InverseBind) {
		return s.InverseBind[i]
	}
	return math3d.Mat4Identity()
}

func mat4Near(a, b math3d.Mat4) bool {
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-4 {
			return false
		}
	}
	return true
}

func jointName(j *scene3d.Node) string {
	if j == nil {
		return ""
	}
	return j.Name
}

// clusterPartByJoints groups the triangles of p, part pi of object obj, into pieces whose non-zero influences span at most maxJoints of its skin's nJoints joints.
func clusterPartByJoints(obj string, p *scenemodel.Part, pi, nJoints, maxJoints int) ([]jointSplitPiece, error) {
	triJoints, err := triangleJoints(fmt.Sprintf("object %q", obj), p, pi, nJoints, maxJoints)
	if err != nil {
		return nil, err
	}
	triCount := len(triJoints)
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

// triangleJoints returns the joints each triangle of p, part pi of what (an object, or one of its LOD levels), weighs on with a non-zero weight, sorted, and refuses a triangle that weighs on more than maxJoints or on a joint past its skin's nJoints.
func triangleJoints(what string, p *scenemodel.Part, pi, nJoints, maxJoints int) ([][]int, error) {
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
				return nil, fmt.Errorf("glbopt: %s part %d triangle %d indexes vertex %d of %d", what, pi, t, v, nv)
			}
			w := p.Skin.Weights[v]
			ws := [4]float32{w.X, w.Y, w.Z, w.W}
			for s := range 4 {
				if ws[s] == 0 {
					continue
				}
				j := int(p.Skin.Joints[v][s])
				if j >= nJoints {
					return nil, fmt.Errorf("glbopt: %s part %d vertex %d weighs on joint %d of a %d-joint skin", what, pi, v, j, nJoints)
				}
				if !slices.Contains(js, j) {
					js = append(js, j)
				}
			}
		}
		if len(js) > maxJoints {
			return nil, fmt.Errorf("glbopt: %s part %d triangle %d weighs on %d joints, more than -max-joints %d", what, pi, t, len(js), maxJoints)
		}
		slices.Sort(js)
		triJoints[t] = js
	}
	return triJoints, nil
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

// cloneDrawableOnSibling returns a copy of d drawn at a new node placed beside d.Node with the same transform, named after it with an _<k> suffix as palette k, and registered in b.Objects next to d.Node's entry so exports that start from objects reach it. A d.Node without a parent gets the new node as its child with the identity transform, which draws at the same place.
func cloneDrawableOnSibling(b *scenemodel.Built, d *scenemodel.Drawable, k int) *scenemodel.Drawable {
	src, suffix := d.Node, "_"+strconv.Itoa(k)
	nn := scene3d.NewNode(src.Name + suffix)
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
		key := id + suffix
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
