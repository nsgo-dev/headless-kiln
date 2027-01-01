package scenemesh

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// materialHasTextureMap reports whether m samples any texture through mesh UVs, which a UV unwrap would break. A triplanar material projects its textures along the object axes and reads no UVs, and the measured thickness of glass has UVs of its own, which an unwrap keeps.
func materialHasTextureMap(m scenemodel.Material) bool {
	if glassvolume.Measured(&m) {
		m.ThicknessTexture = nil
	}
	return !m.Triplanar && len(sceneuvsets.Textures(&m)) > 0
}

// partRestMatrices returns, for every vertex of the skinned part p of d, the matrix M_v that maps it from the skin's bind space to its rest world position. It returns nil for a WorldSpace (envelope) skin, whose vertices are already rest world positions, so M_v is the identity.
func PartRestMatrices(d *scenemodel.Drawable, p *scenemodel.Part, jm []math3d.Mat4) []math3d.Mat4 {
	if d.Skin.WorldSpace {
		return nil
	}
	out := make([]math3d.Mat4, len(p.Mesh.Positions))
	for v := range out {
		out[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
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
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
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
				jm = scenecore2.SkinRestJointMatrices(d.Skin)
				jms[d.Skin] = jm
			}
			for v, pos := range p.Mesh.Positions {
				add(scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos))
			}
		}
	}
	return box, have
}

// jointRecord holds the rest world matrix and local transform of every joint of the skins of b's visible skinned drawables, and of nodes of its models, parents first, so a bake that resets node transforms can put them back.
type jointRecord struct {
	joints []*scene3d.Node
	world  map[*scene3d.Node]math3d.Mat4
	local  map[*scene3d.Node]math3d.Transform
	skins  []*scenemodel.Skin
	// other marks the recorded nodes that are not joints.
	other map[*scene3d.Node]bool
}

// recordJoints records the joints of b and every node of its models that holds neither visible geometry nor a joint, such as a socket, a camera or a hidden part; with all, every node of its models.
func recordJoints(b *scenemodel.Built, all bool) *jointRecord {
	rec := &jointRecord{world: map[*scene3d.Node]math3d.Mat4{}, local: map[*scene3d.Node]math3d.Transform{}, other: map[*scene3d.Node]bool{}}
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || !scenecore4.NodeChainVisible(d.Node) || seenSkin[d.Skin] {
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
	// A node above a joint or a drawn part is no such node: the bake resets it.
	above := map[*scene3d.Node]bool{}
	mark := func(n *scene3d.Node) {
		for ; n != nil && !above[n]; n = n.Parent() {
			above[n] = true
		}
	}
	if !all {
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
				mark(d.Node)
			}
		}
		for _, j := range rec.joints {
			mark(j)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(b.Models)) {
		if b.Models[id] == nil {
			continue
		}
		for _, n := range b.Models[id].Nodes {
			if n == nil || above[n] {
				continue
			}
			if _, ok := rec.world[n]; ok {
				continue
			}
			rec.world[n] = n.WorldMatrix()
			rec.local[n] = n.Local
			rec.joints = append(rec.joints, n)
			rec.other[n] = true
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

// restore rewrites each recorded node's local transform, parents first, so its world matrix becomes S * its recorded world matrix (S is the identity when identity is true). A node whose parent was restored and whose own local transform the bake left alone already has that world matrix and keeps its local transform exactly. A node other than a joint keeps its rotation and scale when its new local transform is not decomposable, and its transform when its parent is singular.
func (rec *jointRecord) Restore(s math3d.Mat4, identity bool) error {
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
			if !ok && rec.other[j] {
				continue
			}
			if !ok {
				return fmt.Errorf("node %q: parent world matrix is singular", j.Name)
			}
			local = inv.Mul(want)
		}
		pos, rot, scale, ok := local.Decompose()
		if !ok && rec.other[j] {
			// Under a stretched, turned node it has a shear no transform holds; it keeps its place.
			pos, rot, scale, ok = local.TransformPoint(math3d.Vec3{}), j.Local.Rot, j.Local.Scale, true
		}
		if !ok {
			return fmt.Errorf("node %q: restored local transform is not decomposable to translation, rotation and scale", j.Name)
		}
		j.SetLocal(math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		done[j] = true
	}
	return nil
}

// resetAncestors sets the local transform of every visible drawable's node and its ancestors to the identity, so world space equals the space baked into the vertices.
func ResetAncestors(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for cur := d.Node; cur != nil; cur = cur.Parent() {
			cur.SetLocal(math3d.TransformIdentity())
		}
	}
}

// rebaseRigid maps the world-space vertices of every visible rigid part whose node no longer has an identity world matrix (a node under a joint the bake restored) back into its node's space.
func rebaseRigid(b *scenemodel.Built, mm *MeshMutator, modifier string) error {
	ident := math3d.Mat4Identity()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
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
		nMat := scenecore1.NormalMatrix3(inv)
		flip := scenecore1.Mat3Det(inv) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenecore2.PartSkinned(d, p) {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = inv.TransformPoint(pos)
			}
			for vi, n := range m.Normals {
				ln := scenecore1.MulMat3Vec3(nMat, n)
				if ln.LenSq() > 1e-12 {
					ln = ln.Norm()
				}
				m.Normals[vi] = ln
			}
			vc := p.VertexColors
			if flip {
				vc = scenecore2.FlipMeshWinding(&m, vc)
			}
			if err := mm.Set(d, pi, m, vc, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	return nil
}

// worldSpaceBake is the state of an organic-modifier pass that works on every visible part in world space: the joints and model nodes to restore and, for each skinned part, the per-vertex rest matrices that took it there (nil for a WorldSpace skin) and the triangles whose winding was reversed because those matrices mirror them.
type worldSpaceBake struct {
	joints  *jointRecord
	restMat map[*scenemodel.Part][]math3d.Mat4
	flipped map[*scenemodel.Part][]bool
}

// enterWorldSpace moves every visible part's vertices into world space: rigid parts through their node's world matrix, as before, and skinned parts through their rest blend matrices M_v (a WorldSpace skin's vertices already are), reversing the winding of the triangles M_v mirrors as a mirroring node's parts are reversed, so the deformers' recomputed normals face the way the part's normals do. It then resets the drawables' node chains to the identity. It refuses, naming modifier, a skinned vertex whose rest matrix is singular.
func EnterWorldSpace(b *scenemodel.Built, mm *MeshMutator, modifier string) (*worldSpaceBake, error) {
	ws := &worldSpaceBake{joints: recordJoints(b, true), restMat: map[*scenemodel.Part][]math3d.Mat4{}, flipped: map[*scenemodel.Part][]bool{}}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, sk := range ws.joints.skins {
		jms[sk] = scenecore2.SkinRestJointMatrices(sk)
	}
	type pending struct {
		d  *scenemodel.Drawable
		pi int
		m  render3d.Mesh
	}
	var skinned []pending
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) {
				continue
			}
			mats := PartRestMatrices(d, p, jms[d.Skin])
			ws.restMat[p] = mats
			if mats == nil {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
			for v, pos := range m.Positions {
				if math.Abs(float64(mats[v].Det())) < scenecore2.SkinSingularDet {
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
			if flip := scenecore5.MirroredTriangles(m, mats); flip != nil {
				scenecore2.FlipTriangles(&m, flip)
				ws.flipped[p] = flip
			}
			skinned = append(skinned, pending{d: d, pi: pi, m: m})
		}
	}
	if err := BakeRigidWorldTransforms(b, mm, modifier); err != nil {
		return nil, err
	}
	for _, s := range skinned {
		p := &s.d.Parts[s.pi]
		if err := mm.Set(s.d, s.pi, s.m, p.VertexColors, p.Skin, modifier); err != nil {
			return nil, err
		}
	}
	ResetAncestors(b)
	return ws, nil
}

// leave maps the skinned parts back into their bind space with the inverse of the rest matrices that took them out (normals by the transpose) and restores the winding of the triangles enterWorldSpace reversed, restores the joints and the nodes of the models, and maps rigid parts on or under a restored node back into their node's space.
func (ws *worldSpaceBake) Leave(b *scenemodel.Built, mm *MeshMutator, modifier string) error {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			mats := ws.restMat[p]
			if mats == nil || len(mats) != len(p.Mesh.Positions) {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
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
				if scenecore2.TriangleCount(m) != len(flip) {
					return fmt.Errorf("%s part %d: %s changed the triangle count of a mirrored skinned part from %d to %d", d.Object, pi, modifier, len(flip), scenecore2.TriangleCount(m))
				}
				scenecore2.FlipTriangles(&m, flip)
			}
			if err := mm.Set(d, pi, m, p.VertexColors, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	if err := ws.joints.Restore(math3d.Mat4{}, true); err != nil {
		return err
	}
	return rebaseRigid(b, mm, modifier)
}

// workingBounds returns the world-space bounds of every visible part while a worldSpaceBake is active: skinned parts hold world positions and rigid nodes have identity world matrices, so the result matches TargetBounds for a scene without skins.
func WorkingBounds(b *scenemodel.Built) (math3d.AABB, bool) {
	var box math3d.AABB
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			skinned := scenecore2.PartSkinned(d, p)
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
func BakeRigidWorldTransforms(b *scenemodel.Built, mm *MeshMutator, modifier string) error {
	origWMs := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d != nil && d.Node != nil && scenecore4.NodeChainVisible(d.Node) {
			origWMs[i] = d.Node.WorldMatrix()
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := origWMs[i]
		if wm == math3d.Mat4Identity() {
			continue
		}
		nMat := scenecore1.NormalMatrix3(wm)
		flip := scenecore1.Mat3Det(wm) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenecore2.PartSkinned(d, p) {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
			for vi, pos := range m.Positions {
				m.Positions[vi] = wm.TransformPoint(pos)
			}
			for vi, n := range m.Normals {
				wn := scenecore1.MulMat3Vec3(nMat, n)
				if wn.LenSq() > 1e-12 {
					wn = wn.Norm()
				}
				m.Normals[vi] = wn
			}
			vc := p.VertexColors
			if flip {
				vc = scenecore2.FlipMeshWinding(&m, vc)
			}
			if err := mm.Set(d, pi, m, vc, p.Skin, modifier); err != nil {
				return err
			}
		}
	}
	return nil
}

// skinnedMesh returns m with the joint influences ps as a render3d.SkinnedMesh, carrying every per-vertex attribute upstream's skinned mesh operations keep: colours, linear colours, tangents and UV2s.
func skinnedMesh(m render3d.Mesh, ps *scenemodel.PartSkin, jointCount int) render3d.SkinnedMesh {
	return render3d.SkinnedMesh{
		Positions:    m.Positions,
		Normals:      m.Normals,
		UVs:          m.UVs,
		Joints:       ps.Joints,
		Weights:      ps.Weights,
		Indices:      m.Indices,
		JointCount:   jointCount,
		Colors:       m.Colors,
		LinearColors: m.LinearColors,
		Tangents:     m.Tangents,
		UV2s:         m.UV2s,
	}
}

// splitSkinnedMesh returns the mesh and the joint influences of sk.
func splitSkinnedMesh(sk render3d.SkinnedMesh) (render3d.Mesh, *scenemodel.PartSkin) {
	m := render3d.Mesh{Positions: sk.Positions, Normals: sk.Normals, UVs: sk.UVs, Indices: sk.Indices, Colors: sk.Colors, LinearColors: sk.LinearColors, Tangents: sk.Tangents, UV2s: sk.UV2s}
	return m, &scenemodel.PartSkin{Joints: sk.Joints, Weights: sk.Weights}
}

// subdivideSkinnedPart Loop-subdivides the skinned mesh m with render3d.SubdivideSkinned, which subdivides the mesh as Mesh.Subdivide does, keeping its colours, UV2s and tangents, and smooths the joint influences ps with the stencils that move the positions, giving every vertex at one welded position the same influences so a seam stays closed when posed. The part's vertex colours vc ride through as the skinned mesh's LinearColors.
func SubdivideSkinnedPart(m render3d.Mesh, levels int, ps *scenemodel.PartSkin, vc []math3d.Vec4) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin, error) {
	in, carry := withLinearColors(m, VertexExtras{Colors: vc})
	sk, err := render3d.SubdivideSkinned(skinnedMesh(in, ps, 0), levels)
	if err != nil {
		return render3d.Mesh{}, nil, nil, err
	}
	res, skin := splitSkinnedMesh(sk)
	res, ex, err := takeLinearColors(m, res, carry)
	return res, ex.Colors, skin, err
}

// simplifySkinnedPart QEM-simplifies the skinned mesh m with render3d.SimplifySkinnedMesh, which keeps each surviving vertex's joints and weights, interpolates Mesh.Colors, UV2s and the part's vertex colours vc (carried as LinearColors) along collapsed edges and regenerates tangents as SimplifyMesh does.
func SimplifySkinnedPart(m render3d.Mesh, ps *scenemodel.PartSkin, jointCount int, opts render3d.SimplifyOptions, vc []math3d.Vec4) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin, error) {
	in, carry := withLinearColors(m, VertexExtras{Colors: vc})
	sk, err := render3d.SimplifySkinnedMesh(skinnedMesh(in, ps, jointCount), opts)
	if err != nil {
		return render3d.Mesh{}, nil, nil, err
	}
	res, skin := splitSkinnedMesh(sk)
	res, ex, err := takeLinearColors(m, res, carry)
	return res, ex.Colors, skin, err
}

// expandSkin returns ps re-indexed by srcIdx (one entry per new vertex naming its source vertex).
func ExpandSkin(ps *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
	out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(srcIdx)), Weights: make([]math3d.Vec4, len(srcIdx))}
	for i, s := range srcIdx {
		out.Joints[i], out.Weights[i] = ps.Joints[s], ps.Weights[s]
	}
	return out
}

func ClonePartSkin(ps *scenemodel.PartSkin) *scenemodel.PartSkin {
	if ps == nil {
		return nil
	}
	return &scenemodel.PartSkin{Joints: slices.Clone(ps.Joints), Weights: slices.Clone(ps.Weights)}
}
