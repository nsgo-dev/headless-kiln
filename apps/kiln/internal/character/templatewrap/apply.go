package templatewrap

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func vec(p v3) math3d.Vec3 { return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])} }
func v64(p math3d.Vec3) v3 { return v3{float64(p.X), float64(p.Y), float64(p.Z)} }

func translation(m math3d.Mat4) v3 { return v3{float64(m[12]), float64(m[13]), float64(m[14])} }

// applyToTemplate moves the template's joints and parts to the fit: it re-fits the joints first, keeping every drawable where it was, then writes each part's positions in its own bind space and carries its normals, tangents and morph targets along.
func applyToTemplate(b *scenemodel.Built, tpl *surface, final, restN, newN []v3, jac []m3, res *Result) error {
	refitJoints(b, tpl, final, res)

	rot := make([]m3, len(final))
	for i := range rot {
		if norm(restN[i]) == 0 || norm(newN[i]) == 0 {
			rot[i] = ident3()
			continue
		}
		rot[i] = rotationBetween(restN[i], newN[i])
	}
	weights := map[*scenemodel.Drawable][]float32{}
	for _, pr := range tpl.parts {
		p := &pr.d.Parts[pr.pi]
		targets := pr.d.MorphTargets(pr.pi)
		if _, ok := weights[pr.d]; !ok {
			weights[pr.d] = slices.Clone(pr.d.MorphWeights())
		}
		tr := translation(pr.world)
		linT := pr.lin.transpose()
		invT := pr.inv.transpose()
		m := p.Mesh
		pos := make([]math3d.Vec3, len(m.Positions))
		for vi := range m.Positions {
			pos[vi] = vec(pr.inv.mul(sub(final[pr.weld[vi]], tr)))
		}
		m.Positions = pos
		if len(m.Normals) == len(pos) {
			nr := make([]math3d.Vec3, len(pos))
			for vi, n := range m.Normals {
				nw := rot[pr.weld[vi]].mul(unit(invT.mul(v64(n))))
				nr[vi] = vec(unit(linT.mul(nw)))
			}
			m.Normals = nr
		}
		if len(m.Tangents) == len(pos) {
			tg := make([]math3d.Vec4, len(pos))
			for vi, t := range m.Tangents {
				tw := rot[pr.weld[vi]].mul(pr.lin.mul(v3{float64(t.X), float64(t.Y), float64(t.Z)}))
				l := unit(pr.inv.mul(tw))
				tg[vi] = math3d.Vec4{X: float32(l[0]), Y: float32(l[1]), Z: float32(l[2]), W: t.W}
			}
			m.Tangents = tg
		}
		p.Mesh = m
		if len(p.LODs) > 0 {
			p.LODs = nil
			res.LODsDropped++
		}
		if len(targets) > 0 {
			for ti := range targets {
				t := &targets[ti]
				for vi, dp := range t.Positions {
					dw := jac[pr.weld[vi]].mul(pr.lin.mul(v64(dp)))
					t.Positions[vi] = vec(pr.inv.mul(dw))
				}
				for vi, dn := range t.Normals {
					nw := rot[pr.weld[vi]].mul(invT.mul(v64(dn)))
					t.Normals[vi] = vec(linT.mul(nw))
				}
			}
			if err := pr.d.SetMorphTargets(pr.pi, targets); err != nil {
				return err
			}
			res.MorphTargets = max(res.MorphTargets, len(targets))
		}
	}
	for _, d := range b.Drawables {
		if w, ok := weights[d]; ok && len(w) > 0 {
			if err := d.SetMorphWeights(w); err != nil {
				return err
			}
		}
		if d == nil || d.Node == nil {
			continue
		}
		box := math3d.AABBEmpty()
		for pi := range d.Parts {
			for _, p := range d.Parts[pi].Mesh.Positions {
				box = box.ExpandPoint(p)
			}
		}
		if !box.Empty() {
			d.Node.SetLocalBounds(box)
		}
	}
	res.round()
	return nil
}

// refitJoints moves every joint of the template's skins with the surface around it: each joint is written, at rest, as affine weights over the nearest vertices it weights, which reproduce it exactly and follow any affine change of that neighbourhood, so a joint inside a limb stays inside it as the limb lengthens, thickens or bends. Joints keep their world rotation and scale; drawables keep their world placement; inverse bind matrices are recomputed so the rest pose still draws the wrapped surface.
func refitJoints(b *scenemodel.Built, tpl *surface, final []v3, res *Result) {
	type skinUse struct {
		skin *scenemodel.Skin
		node *scene3d.Node
	}
	var skins []skinUse
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		if !slices.ContainsFunc(skins, func(s skinUse) bool { return s.skin == d.Skin }) {
			skins = append(skins, skinUse{d.Skin, d.Node})
		}
	}
	if len(skins) == 0 {
		return
	}
	// Every drawable node's world before the joints move, so one parented under a joint stays put.
	drawWorld := map[*scene3d.Node]math3d.Mat4{}
	var drawNodes []*scene3d.Node
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			if _, ok := drawWorld[d.Node]; !ok {
				drawWorld[d.Node] = d.Node.WorldMatrix()
				drawNodes = append(drawNodes, d.Node)
			}
		}
	}

	type jointFit struct {
		node     *scene3d.Node
		oldWorld math3d.Mat4
		delta    v3
	}
	var fits []jointFit
	seen := map[*scene3d.Node]int{}
	restBinding := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, su := range skins {
		sk := su.skin
		nodeW := math3d.Mat4Identity()
		if !sk.WorldSpace && su.node != nil {
			nodeW = su.node.WorldMatrix()
		}
		invNode, _ := nodeW.Inverse()
		// Each vertex's weight per joint of this skin, over the welded surface.
		wt := make([]map[int32]float64, len(sk.Joints))
		for _, pr := range tpl.parts {
			if pr.d.Skin != sk {
				continue
			}
			ps := pr.d.Parts[pr.pi].Skin
			if ps == nil || len(ps.Joints) != len(pr.weld) || len(ps.Weights) != len(pr.weld) {
				continue
			}
			for vi := range pr.weld {
				js, ws := ps.Joints[vi], ps.Weights[vi]
				wv := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				for k := range 4 {
					j := int(js[k])
					if wv[k] <= 0 || j >= len(wt) {
						continue
					}
					if wt[j] == nil {
						wt[j] = map[int32]float64{}
					}
					wid := pr.weld[vi]
					wt[j][wid] = max(wt[j][wid], float64(wv[k]))
				}
			}
		}
		rb := make([]math3d.Mat4, len(sk.Joints))
		for ji, jn := range sk.Joints {
			ibm := math3d.Mat4Identity()
			if ji < len(sk.InverseBind) {
				ibm = sk.InverseBind[ji]
			}
			if jn == nil {
				rb[ji] = math3d.Mat4Identity()
				continue
			}
			jw := jn.WorldMatrix()
			rb[ji] = invNode.Mul(jw).Mul(ibm)
			if _, ok := seen[jn]; ok {
				continue
			}
			bindInv, ok := ibm.Inverse()
			if !ok {
				continue
			}
			bindPos := translation(nodeW.Mul(bindInv))
			// The vertices the joint and its parent move: a joint sits where its bone meets its parent's, so the two together surround it.
			parent := -1
			if p := jn.Parent(); p != nil {
				parent = slices.Index(sk.Joints, p)
			}
			var pool []int32
			for _, thr := range []float64{0.2, 0.01} {
				pool = pool[:0]
				in := map[int32]bool{}
				for _, src := range []int{ji, parent} {
					if src < 0 {
						continue
					}
					for vid, w := range wt[src] {
						if w >= thr && !in[vid] {
							in[vid] = true
							pool = append(pool, vid)
						}
					}
				}
				if len(pool) >= 8 {
					break
				}
			}
			if len(pool) < 8 {
				pool = allVertices(len(tpl.pos))
			}
			slices.Sort(pool)
			idx, w := affineWeights(bindPos, tpl.pos, pool, 32)
			var np v3
			for k, i := range idx {
				np = add(np, scale(final[i], w[k]))
			}
			if math.IsNaN(np[0] + np[1] + np[2]) {
				continue
			}
			seen[jn] = len(fits)
			fits = append(fits, jointFit{node: jn, oldWorld: jw, delta: sub(np, bindPos)})
			res.Joints = append(res.Joints, JointMove{Name: jn.Name, From: bindPos, To: np, Moved: norm(sub(np, bindPos))})
			res.MaxJointMove = max(res.MaxJointMove, norm(sub(np, bindPos)))
		}
		restBinding[sk] = rb
	}

	// Set the joints' local translations parents first, so each sees its parent's new world.
	depth := func(n *scene3d.Node) int {
		d := 0
		for p := n.Parent(); p != nil; p = p.Parent() {
			d++
		}
		return d
	}
	order := make([]int, len(fits))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return depth(fits[a].node) - depth(fits[b].node) })
	for _, fi := range order {
		f := fits[fi]
		want := add(translation(f.oldWorld), f.delta)
		local := want
		if p := f.node.Parent(); p != nil {
			if inv, ok := p.WorldMatrix().Inverse(); ok {
				local = xform(inv, vec(want))
			}
		}
		old := f.node.Local.Pos
		t := f.node.Local
		t.Pos = vec(local)
		f.node.SetLocal(t)
		res.offsets[f.node] = math3d.Vec3{X: t.Pos.X - old.X, Y: t.Pos.Y - old.Y, Z: t.Pos.Z - old.Z}
	}
	// Drawables keep their world placement.
	for _, n := range drawNodes {
		w := drawWorld[n]
		if n.WorldMatrix() == w {
			continue
		}
		local := w
		if p := n.Parent(); p != nil {
			if inv, ok := p.WorldMatrix().Inverse(); ok {
				local = inv.Mul(w)
			}
		}
		if pos, r, s, ok := local.Decompose(); ok {
			n.SetLocal(math3d.Transform{Pos: pos, Rot: r, Scale: s})
		}
	}
	for _, su := range skins {
		sk := su.skin
		nodeW := math3d.Mat4Identity()
		if !sk.WorldSpace && su.node != nil {
			nodeW = su.node.WorldMatrix()
		}
		rb := restBinding[sk]
		for len(sk.InverseBind) < len(sk.Joints) {
			sk.InverseBind = append(sk.InverseBind, math3d.Mat4Identity())
		}
		ibm := slices.Clone(sk.InverseBind)
		for ji, jn := range sk.Joints {
			if jn == nil {
				continue
			}
			if inv, ok := jn.WorldMatrix().Inverse(); ok {
				ibm[ji] = inv.Mul(nodeW).Mul(rb[ji])
			}
		}
		sk.InverseBind = ibm
	}
}

// AdjustClips adds each re-fitted joint's change of rest translation to the translation keys a clip gives it, so a clip that keys joint translations, as root motion and many exporters do, still poses the joints where the wrap put them.
func (r *Result) AdjustClips(anims []scenemodel.GLBAnimation) {
	for ai := range anims {
		for ci := range anims[ai].Channels {
			ch := &anims[ai].Channels[ci]
			if ch.Path != scenemodel.GLBPathTranslation || ch.Node == nil {
				continue
			}
			d, ok := r.offsets[ch.Node]
			if !ok {
				continue
			}
			keys := make([]math3d.Vec3, len(ch.Translations))
			for k, t := range ch.Translations {
				keys[k] = math3d.Vec3{X: t.X + d.X, Y: t.Y + d.Y, Z: t.Z + d.Z}
			}
			ch.Translations = keys
		}
	}
}
