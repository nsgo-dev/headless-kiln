package scene

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// MeshModifierError is the error ApplyMeshModifiers returns when a modifier cannot run on a part without losing or corrupting data the part carries, such as its skin or its texture maps. Modifier is the command-line flag that asked for it, such as "-mirror".
type MeshModifierError struct {
	Object   string
	Part     int
	Modifier string
	Msg      string
}

func (e *MeshModifierError) Error() string {
	return fmt.Sprintf("%s part %d: %s: %s", e.Object, e.Part, e.Modifier, e.Msg)
}

// skinSingularDet is the smallest |determinant| a vertex's rest blend matrix may have before ApplyMeshModifiers refuses to map the vertex between its bind space and world space.
const skinSingularDet = 1e-12

// partSkinned reports whether part p of d deforms with d's skin, the case in which scenemodel skins it and the exporters write JOINTS_0/WEIGHTS_0.
func partSkinned(d *scenemodel.Drawable, p *scenemodel.Part) bool {
	return d != nil && d.Skin != nil && p != nil && p.Skin != nil
}

// skinLengthsMatch reports whether every vertex of p has one joint and one weight entry.
func skinLengthsMatch(p *scenemodel.Part) bool {
	n := len(p.Mesh.Positions)
	return p.Skin == nil || (len(p.Skin.Joints) == n && len(p.Skin.Weights) == n)
}

// materialHasTextureMap reports whether m samples any texture through mesh UVs, which a UV unwrap would break. A triplanar material projects its textures along the object axes and reads no UVs.
func materialHasTextureMap(m scenemodel.Material) bool {
	if m.Triplanar {
		return false
	}
	return m.BaseColorTexture != nil || m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil ||
		m.NormalTexture != nil || m.OcclusionTexture != nil || m.EmissiveTexture != nil || m.TransmissionTexture != nil
}

// skinRestJointMatrices returns J_j * IBM_j for every joint of sk from the joints' current world matrices: the matrices that, blended by a vertex's weights, take it from the skin's bind space to its rest world position, as glTF skinning does (the mesh node's own transform is ignored).
func skinRestJointMatrices(sk *scenemodel.Skin) []math3d.Mat4 {
	out := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		m := math3d.Mat4Identity()
		if j != nil {
			m = j.WorldMatrix()
		}
		if i < len(sk.InverseBind) {
			m = m.Mul(sk.InverseBind[i])
		}
		out[i] = m
	}
	return out
}

// blendRestMatrix returns sum_k w_k * jm[joints_k] for one vertex, with the weights normalised as render3d.SkinVertex normalises them and a joint index past jm counting as the identity, as SkinVertex does.
func blendRestMatrix(joints [4]uint16, weights math3d.Vec4, jm []math3d.Mat4) math3d.Mat4 {
	w := render3d.NormalizeSkinWeights(weights)
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	var out math3d.Mat4
	for k := range 4 {
		if ws[k] == 0 {
			continue
		}
		m := math3d.Mat4Identity()
		if idx := int(joints[k]); idx < len(jm) {
			m = jm[idx]
		}
		for e := range 16 {
			out[e] += m[e] * ws[k]
		}
	}
	return out
}

// partRestMatrices returns, for every vertex of the skinned part p of d, the matrix M_v that maps it from the skin's bind space to its rest world position. It returns nil for a WorldSpace (envelope) skin, whose vertices are already rest world positions, so M_v is the identity.
func partRestMatrices(d *scenemodel.Drawable, p *scenemodel.Part, jm []math3d.Mat4) []math3d.Mat4 {
	if d.Skin.WorldSpace {
		return nil
	}
	out := make([]math3d.Mat4, len(p.Mesh.Positions))
	for v := range out {
		out[v] = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
	}
	return out
}

// RestWorldBounds returns the world-space AABB of every visible drawable in b at rest: rigid parts through their node's world matrix and skinned parts through their joints, the way the renderer and glTF place them (a WorldSpace envelope skin's vertices are world positions already, and a glTF skin ignores its mesh node's transform). It reports false when b has no visible vertices.
func RestWorldBounds(b *scenemodel.Built) (math3d.AABB, bool) {
	var box math3d.AABB
	have := false
	add := func(wp math3d.Vec3) {
		if !have {
			box = math3d.AABB{Min: wp, Max: wp}
			have = true
		} else {
			box = box.ExpandPoint(wp)
		}
	}
	if b == nil {
		return box, false
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) || !skinLengthsMatch(p) {
				for _, pos := range p.Mesh.Positions {
					add(wm.TransformPoint(pos))
				}
				continue
			}
			if d.Skin.WorldSpace {
				for _, pos := range p.Mesh.Positions {
					add(pos)
				}
				continue
			}
			jm, ok := jms[d.Skin]
			if !ok {
				jm = skinRestJointMatrices(d.Skin)
				jms[d.Skin] = jm
			}
			for v, pos := range p.Mesh.Positions {
				add(blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos))
			}
		}
	}
	return box, have
}

// jointRecord holds the rest world matrix and local transform of every joint of the skins of b's visible skinned drawables, parents first, so a bake that resets node transforms can put the skeleton back.
type jointRecord struct {
	joints []*scene3d.Node
	world  map[*scene3d.Node]math3d.Mat4
	local  map[*scene3d.Node]math3d.Transform
	skins  []*scenemodel.Skin
}

func recordJoints(b *scenemodel.Built) *jointRecord {
	rec := &jointRecord{world: map[*scene3d.Node]math3d.Mat4{}, local: map[*scene3d.Node]math3d.Transform{}}
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || !nodeChainVisible(d.Node) || seenSkin[d.Skin] {
			continue
		}
		seenSkin[d.Skin] = true
		rec.skins = append(rec.skins, d.Skin)
		for _, j := range d.Skin.Joints {
			if j == nil {
				continue
			}
			if _, ok := rec.world[j]; ok {
				continue
			}
			rec.world[j] = j.WorldMatrix()
			rec.local[j] = j.Local
			rec.joints = append(rec.joints, j)
		}
	}
	depth := func(n *scene3d.Node) int {
		d := 0
		for cur := n.Parent(); cur != nil; cur = cur.Parent() {
			d++
		}
		return d
	}
	slices.SortStableFunc(rec.joints, func(a, b *scene3d.Node) int { return cmp.Compare(depth(a), depth(b)) })
	return rec
}

// restore rewrites each recorded joint's local transform, parents first, so its world matrix becomes S * its recorded world matrix (S is the identity when identity is true). A joint whose parent was restored and whose own local transform the bake left alone already has that world matrix and keeps its local transform exactly.
func (rec *jointRecord) restore(s math3d.Mat4, identity bool) error {
	done := map[*scene3d.Node]bool{}
	for _, j := range rec.joints {
		want := rec.world[j]
		if !identity {
			want = s.Mul(want)
		}
		if par := j.Parent(); par != nil && done[par] && j.Local == rec.local[j] {
			done[j] = true
			continue
		}
		if j.WorldMatrix() == want {
			done[j] = true
			continue
		}
		local := want
		if par := j.Parent(); par != nil {
			inv, ok := par.WorldMatrix().Inverse()
			if !ok {
				return fmt.Errorf("joint %q: parent world matrix is singular", j.Name)
			}
			local = inv.Mul(want)
		}
		pos, rot, scale, ok := local.Decompose()
		if !ok {
			return fmt.Errorf("joint %q: restored local transform is not decomposable to translation, rotation and scale", j.Name)
		}
		j.SetLocal(math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		done[j] = true
	}
	return nil
}

// resetAncestors sets the local transform of every visible drawable's node and its ancestors to the identity, so world space equals the space baked into the vertices.
func resetAncestors(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for cur := d.Node; cur != nil; cur = cur.Parent() {
			cur.SetLocal(math3d.TransformIdentity())
		}
	}
}

// rebaseRigid maps the world-space vertices of every visible rigid part whose node no longer has an identity world matrix (a node under a joint the bake restored) back into its node's space.
func rebaseRigid(b *scenemodel.Built, mm *meshMutator, modifier string) error {
	ident := math3d.Mat4Identity()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		if wm == ident {
			continue
		}
		inv, ok := wm.Inverse()
		if !ok {
			return fmt.Errorf("%s: node world matrix is singular", d.Object)
		}
		nMat := normalMatrix3(inv)
		flip := mat3Det(inv) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if partSkinned(d, p) {
				continue
			}
			m := cloneMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = inv.TransformPoint(pos)
			}
			for vi, n := range m.Normals {
				ln := mulMat3Vec3(nMat, n)
				if ln.LenSq() > 1e-12 {
					ln = ln.Norm()
				}
				m.Normals[vi] = ln
			}
			vc := p.VertexColors
			if flip {
				vc = flipMeshWinding(&m, vc)
			}
			if err := mm.set(d, pi, m, vc, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	return nil
}

// worldSpaceBake is the state of an organic-modifier pass that works on every visible part in world space: the joints to restore and, for each skinned part, the per-vertex rest matrices that took it there (nil for a WorldSpace skin) and the triangles whose winding was reversed because those matrices mirror them.
type worldSpaceBake struct {
	joints  *jointRecord
	restMat map[*scenemodel.Part][]math3d.Mat4
	flipped map[*scenemodel.Part][]bool
}

// triangleCount returns the number of triangles of m, indexed or not.
func triangleCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// mirroredTriangles returns, for every triangle of m, whether the rest matrices mats (one per vertex) mirror it, so its winding no longer agrees with its normals once it is mapped through them: the sum of its corners' 3x3 determinants is negative. It returns nil when no triangle is mirrored.
func mirroredTriangles(m render3d.Mesh, mats []math3d.Mat4) []bool {
	indexed := len(m.Indices) >= 3
	tris := triangleCount(m)
	var out []bool
	for t := range tris {
		var det float64
		for k := range 3 {
			v := t*3 + k
			if indexed {
				v = int(m.Indices[v])
			}
			det += float64(mat3Det(mats[v]))
		}
		if det < 0 {
			if out == nil {
				out = make([]bool, tris)
			}
			out[t] = true
		}
	}
	return out
}

// flipTriangles reverses the winding of the triangles of m, which the caller owns, that flip marks, by swapping their last two indices. An unindexed mesh first gets the identity index buffer, so no vertex moves and per-vertex data held outside m, such as a skin, stays aligned.
func flipTriangles(m *render3d.Mesh, flip []bool) {
	if len(m.Indices) < 3 {
		m.Indices = make([]uint32, len(m.Positions)/3*3)
		for i := range m.Indices {
			m.Indices[i] = uint32(i)
		}
	}
	for t, f := range flip {
		if f {
			m.Indices[t*3+1], m.Indices[t*3+2] = m.Indices[t*3+2], m.Indices[t*3+1]
		}
	}
}

// enterWorldSpace moves every visible part's vertices into world space: rigid parts through their node's world matrix, as before, and skinned parts through their rest blend matrices M_v (a WorldSpace skin's vertices already are), reversing the winding of the triangles M_v mirrors as a mirroring node's parts are reversed, so the deformers' recomputed normals face the way the part's normals do. It then resets the drawables' node chains to the identity. It refuses, naming modifier, a skinned vertex whose rest matrix is singular.
func enterWorldSpace(b *scenemodel.Built, mm *meshMutator, modifier string) (*worldSpaceBake, error) {
	ws := &worldSpaceBake{joints: recordJoints(b), restMat: map[*scenemodel.Part][]math3d.Mat4{}, flipped: map[*scenemodel.Part][]bool{}}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, sk := range ws.joints.skins {
		jms[sk] = skinRestJointMatrices(sk)
	}
	type pending struct {
		d  *scenemodel.Drawable
		pi int
		m  render3d.Mesh
	}
	var skinned []pending
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) {
				continue
			}
			mats := partRestMatrices(d, p, jms[d.Skin])
			ws.restMat[p] = mats
			if mats == nil {
				continue
			}
			m := cloneMesh(p.Mesh)
			for v, pos := range m.Positions {
				if math.Abs(float64(mats[v].Det())) < skinSingularDet {
					return nil, &MeshModifierError{Object: d.Object, Part: pi, Modifier: modifier, Msg: fmt.Sprintf("vertex %d has a singular rest skinning matrix, so it cannot be deformed in world space", v)}
				}
				m.Positions[v] = mats[v].TransformPoint(pos)
			}
			for v, n := range m.Normals {
				if nm, ok := math3d.NormalMatrix(mats[v]); ok {
					if wn := nm.MulVec3(n); wn.LenSq() > 1e-12 {
						m.Normals[v] = wn.Norm()
					}
				}
			}
			if flip := mirroredTriangles(m, mats); flip != nil {
				flipTriangles(&m, flip)
				ws.flipped[p] = flip
			}
			skinned = append(skinned, pending{d: d, pi: pi, m: m})
		}
	}
	if err := bakeRigidWorldTransforms(b, mm, modifier); err != nil {
		return nil, err
	}
	for _, s := range skinned {
		p := &s.d.Parts[s.pi]
		if err := mm.set(s.d, s.pi, s.m, p.VertexColors, p.Skin, modifier); err != nil {
			return nil, err
		}
	}
	resetAncestors(b)
	return ws, nil
}

// leave maps the skinned parts back into their bind space with the inverse of the rest matrices that took them out (normals by the transpose) and restores the winding of the triangles enterWorldSpace reversed, restores the joints, and maps rigid parts left under a restored joint back into their node's space.
func (ws *worldSpaceBake) leave(b *scenemodel.Built, mm *meshMutator, modifier string) error {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			mats := ws.restMat[p]
			if mats == nil || len(mats) != len(p.Mesh.Positions) {
				continue
			}
			m := cloneMesh(p.Mesh)
			for v, pos := range m.Positions {
				inv, ok := mats[v].Inverse()
				if !ok {
					return &MeshModifierError{Object: d.Object, Part: pi, Modifier: modifier, Msg: fmt.Sprintf("vertex %d has a singular rest skinning matrix", v)}
				}
				m.Positions[v] = inv.TransformPoint(pos)
			}
			for v, n := range m.Normals {
				if bn := mats[v].Mat3().Transpose().MulVec3(n); bn.LenSq() > 1e-12 {
					m.Normals[v] = bn.Norm()
				}
			}
			if flip := ws.flipped[p]; flip != nil {
				if triangleCount(m) != len(flip) {
					return fmt.Errorf("%s part %d: %s changed the triangle count of a mirrored skinned part from %d to %d", d.Object, pi, modifier, len(flip), triangleCount(m))
				}
				flipTriangles(&m, flip)
			}
			if err := mm.set(d, pi, m, p.VertexColors, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	if err := ws.joints.restore(math3d.Mat4{}, true); err != nil {
		return err
	}
	return rebaseRigid(b, mm, modifier)
}

// workingBounds returns the world-space bounds of every visible part while a worldSpaceBake is active: skinned parts hold world positions and rigid nodes have identity world matrices, so the result matches TargetBounds for a scene without skins.
func workingBounds(b *scenemodel.Built) (math3d.AABB, bool) {
	var box math3d.AABB
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			skinned := partSkinned(d, p)
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !skinned {
					wp = wm.TransformPoint(pos)
				}
				if !have {
					box = math3d.AABB{Min: wp, Max: wp}
					have = true
				} else {
					box = box.ExpandPoint(wp)
				}
			}
		}
	}
	return box, have
}

// bakeRigidWorldTransforms bakes each visible rigid part's node world matrix into its vertices; parts on a node whose world matrix is already the identity are left alone.
func bakeRigidWorldTransforms(b *scenemodel.Built, mm *meshMutator, modifier string) error {
	origWMs := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil && d.Node != nil && nodeChainVisible(d.Node) {
			origWMs[i] = d.Node.WorldMatrix()
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := origWMs[i]
		if wm == math3d.Mat4Identity() {
			continue
		}
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if partSkinned(d, p) {
				continue
			}
			m := cloneMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = wm.TransformPoint(pos)
			}
			for vi, n := range m.Normals {
				wn := mulMat3Vec3(nMat, n)
				if wn.LenSq() > 1e-12 {
					wn = wn.Norm()
				}
				m.Normals[vi] = wn
			}
			vc := p.VertexColors
			if flip {
				vc = flipMeshWinding(&m, vc)
			}
			if err := mm.set(d, pi, m, vc, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	return nil
}

// subdivideSkin returns the joint influences of res, the result of m.Subdivide(levels) (or of a carrier of m with the same triangles), from ps, m's influences. Each result vertex blends its parent triangle's three corners by its barycentric coordinates in that triangle: the weights of each joint index are summed over the corners, the four heaviest joints are kept (ties go to the lower joint index) and their weights are normalised.
//
// The barycentric coordinates come from subdividing a carrier with one vertex per corner of m whose UVs are (1, 0), (0, 1) and (0, 0): upstream interpolates UVs linearly within each input triangle, takes topology from welded positions only, and puts triangle i of the result in triangle i / 4^levels of the input, so corner k of result triangle i matches corner k of carrier triangle i.
//
// Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3602: render3d has no skinned Subdivide.
func subdivideSkin(m render3d.Mesh, levels int, res render3d.Mesh, ps *scenemodel.PartSkin) (*scenemodel.PartSkin, error) {
	indexed := len(m.Indices) >= 3
	tris := len(m.Positions) / 3
	if indexed {
		tris = len(m.Indices) / 3
	}
	corner := func(t, k int) int {
		if indexed {
			return int(m.Indices[t*3+k])
		}
		return t*3 + k
	}
	unit := [3]math3d.Vec2{{X: 1}, {Y: 1}, {}}
	carrier := render3d.Mesh{Positions: make([]math3d.Vec3, tris*3), UVs: make([]math3d.Vec2, tris*3)}
	for t := range tris {
		for k := range 3 {
			carrier.Positions[t*3+k] = m.Positions[corner(t, k)]
			carrier.UVs[t*3+k] = unit[k]
		}
	}
	cm, err := carrier.Subdivide(levels)
	if err != nil {
		return nil, err
	}
	if len(cm.Indices) != len(res.Indices) {
		return nil, fmt.Errorf("subdivided skin: %d carrier corners for %d mesh corners", len(cm.Indices), len(res.Indices))
	}
	per := 1 << (2 * levels)
	out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(res.Positions)), Weights: make([]math3d.Vec4, len(res.Positions))}
	set := make([]bool, len(res.Positions))
	for i, v := range res.Indices {
		if set[v] {
			continue
		}
		set[v] = true
		t := i / 3 / per
		uv := cm.UVs[cm.Indices[i]]
		bary := [3]float64{float64(uv.X), float64(uv.Y), max(0, 1-float64(uv.X)-float64(uv.Y))}
		out.Joints[v], out.Weights[v] = blendInfluences(ps, [3]int{corner(t, 0), corner(t, 1), corner(t, 2)}, bary)
	}
	for v := range set {
		if !set[v] {
			out.Weights[v] = math3d.Vec4{X: 1}
		}
	}
	return out, nil
}

// blendInfluences sums the normalised influences of the vertices corners of ps, scaled by bary, per joint index, and returns the four heaviest joints (ties to the lower index) with their weights normalised.
func blendInfluences(ps *scenemodel.PartSkin, corners [3]int, bary [3]float64) ([4]uint16, math3d.Vec4) {
	type jw struct {
		j uint16
		w float64
	}
	var acc []jw
	for k, c := range corners {
		if bary[k] <= 0 {
			continue
		}
		w := render3d.NormalizeSkinWeights(ps.Weights[c])
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		for s := range 4 {
			if ws[s] <= 0 {
				continue
			}
			j := ps.Joints[c][s]
			add := bary[k] * float64(ws[s])
			if i := slices.IndexFunc(acc, func(e jw) bool { return e.j == j }); i >= 0 {
				acc[i].w += add
			} else {
				acc = append(acc, jw{j: j, w: add})
			}
		}
	}
	slices.SortFunc(acc, func(a, b jw) int {
		if c := cmp.Compare(b.w, a.w); c != 0 {
			return c
		}
		return cmp.Compare(a.j, b.j)
	})
	var joints [4]uint16
	var ws [4]float32
	for s := 0; s < 4 && s < len(acc); s++ {
		joints[s], ws[s] = acc[s].j, float32(acc[s].w)
	}
	if len(acc) == 0 {
		return ps.Joints[corners[0]], render3d.NormalizeSkinWeights(ps.Weights[corners[0]])
	}
	return joints, render3d.NormalizeSkinWeights(math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]})
}

// simplifySkinnedPart QEM-simplifies the skinned mesh m with render3d.SimplifySkinnedMesh, which keeps each surviving vertex's joints and weights, and carries the attributes it does not keep (Mesh.Colors, UV2s and the part's vertex colours vc) from the nearest source wedge as transferExtrasNearest does. Tangents are left for the caller to regenerate. Workaround for https://github.com/nsgo-dev/nsgo-game/issues/3601.
func simplifySkinnedPart(m render3d.Mesh, ps *scenemodel.PartSkin, jointCount int, opts render3d.SimplifyOptions, vc []math3d.Vec4) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin, error) {
	sm, err := render3d.SimplifySkinnedMesh(render3d.SkinnedMesh{
		Positions:  m.Positions,
		Normals:    m.Normals,
		UVs:        m.UVs,
		Joints:     ps.Joints,
		Weights:    ps.Weights,
		Indices:    m.Indices,
		JointCount: jointCount,
	}, opts)
	if err != nil {
		return render3d.Mesh{}, nil, nil, err
	}
	out := render3d.Mesh{Positions: sm.Positions, Normals: sm.Normals, UVs: sm.UVs, Indices: sm.Indices}
	n := len(m.Positions)
	hasC, hasUV2, hasVC := len(m.Colors) == n && n > 0, len(m.UV2s) == n && n > 0, len(vc) == n && n > 0
	var outVC []math3d.Vec4
	if hasC || hasUV2 || hasVC {
		src := nearestWedges(m, out)
		if hasC {
			out.Colors = make([]core.Color, len(src))
			for i, s := range src {
				out.Colors[i] = m.Colors[s]
			}
		}
		if hasUV2 {
			out.UV2s = make([]math3d.Vec2, len(src))
			for i, s := range src {
				out.UV2s[i] = m.UV2s[s]
			}
		}
		if hasVC {
			outVC = make([]math3d.Vec4, len(src))
			for i, s := range src {
				outVC[i] = vc[s]
			}
		}
	}
	return out, outVC, &scenemodel.PartSkin{Joints: sm.Joints, Weights: sm.Weights}, nil
}

// expandSkin returns ps re-indexed by srcIdx (one entry per new vertex naming its source vertex).
func expandSkin(ps *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
	out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(srcIdx)), Weights: make([]math3d.Vec4, len(srcIdx))}
	for i, s := range srcIdx {
		out.Joints[i], out.Weights[i] = ps.Joints[s], ps.Weights[s]
	}
	return out
}

func clonePartSkin(ps *scenemodel.PartSkin) *scenemodel.PartSkin {
	if ps == nil {
		return nil
	}
	return &scenemodel.PartSkin{Joints: slices.Clone(ps.Joints), Weights: slices.Clone(ps.Weights)}
}
