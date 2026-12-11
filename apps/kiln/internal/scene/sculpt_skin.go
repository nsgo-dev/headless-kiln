package scene

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// sculptRootName is the name of the root node WrapSculptAsScene puts the mesh and the bones under, which a bone may not take, since a glTF node path names a node by its unique name.
const sculptRootName = "main"

// compileSculptBones validates doc.Bones and returns them compiled, with a name-to-index map. Each bone needs a unique name without '/' or '#' that is neither the sculpt's mesh node nor its root node, a parent declared before it, and a head distinct from its tail; there are at most render3d.MaxSkinJoints bones. A bone with a frame has its head and tail read in that frame.
func compileSculptBones(doc *SculptDoc, frames *sculptFrames) ([]sculptBone, map[string]int, error) {
	if len(doc.Bones) == 0 {
		return nil, nil, nil
	}
	if len(doc.Bones) > render3d.MaxSkinJoints {
		return nil, nil, sculptFieldErr("bones", "has %d bones; a skin holds at most %d joints", len(doc.Bones), render3d.MaxSkinJoints)
	}
	meshName := doc.Name
	if meshName == "" {
		meshName = "sculpt"
	}
	bones := make([]sculptBone, 0, len(doc.Bones))
	byName := make(map[string]int, len(doc.Bones))
	for i, b := range doc.Bones {
		field := func(key string) string { return loaderr.Path("bones", i, key) }
		name := strings.TrimSpace(b.Name)
		switch {
		case name == "":
			return nil, nil, sculptFieldErr(field("name"), "every bone needs a name")
		case strings.ContainsAny(name, "/#"):
			return nil, nil, sculptFieldErr(field("name"), "bone name %q contains '/' or '#', which a cutscene's node path reserves", name)
		case name == meshName || name == sculptRootName:
			return nil, nil, sculptFieldErr(field("name"), "bone name %q is also the name of the sculpt's %s node, so a cutscene could not name the bone; rename the bone", name, map[bool]string{true: "mesh", false: "root"}[name == meshName])
		}
		if _, dup := byName[name]; dup {
			return nil, nil, sculptFieldErr(field("name"), "bone %q is declared twice", name)
		}
		if err := checkFinite(field("head"), b.Head[:]...); err != nil {
			return nil, nil, err
		}
		if err := checkFinite(field("tail"), b.Tail[:]...); err != nil {
			return nil, nil, err
		}
		if b.Head == b.Tail {
			return nil, nil, sculptFieldErr(field("tail"), "bone %q has its tail at its head; give it a direction and length", name)
		}
		parent := -1
		if pn := strings.TrimSpace(b.Parent); pn != "" {
			pi, ok := byName[pn]
			if !ok {
				return nil, nil, sculptFieldErr(field("parent"), "parent %q is not a bone declared before %q (list parents before their children)", pn, name)
			}
			parent = pi
		}
		alongBone := false
		switch strings.ToLower(strings.TrimSpace(b.Orient)) {
		case "", "world":
		case "bone":
			alongBone = true
		default:
			return nil, nil, sculptFieldErr(field("orient"), "unknown orient %q (want world or bone)", b.Orient)
		}
		head, tail := b.Head, b.Tail
		xf, err := frames.xform(field("frame"), b.Frame)
		if err != nil {
			return nil, nil, err
		}
		if xf != nil {
			head, tail = xf.point(head), xf.point(tail)
		}
		byName[name] = len(bones)
		bones = append(bones, sculptBone{name: name, parent: parent, head: head, tail: tail, alongBone: alongBone})
	}
	return bones, byName, nil
}

// HasBones reports whether the sculpt declares a skeleton, which SkinSculpt binds the mesh to.
func (f *SculptField) HasBones() bool { return len(f.bones) > 0 }

// SculptBoneInfo reports one bone of a skinned sculpt.
type SculptBoneInfo struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	// InfluencedVertices counts the vertices the bone weights above zero, over every part.
	InfluencedVertices int `json:"influencedVertices"`
}

// SculptSkin reports how SkinSculpt bound a sculpt to its bones.
type SculptSkin struct {
	Bones []SculptBoneInfo
	// MaxInfluences is the most bones with a weight above zero on any one vertex, at most 4.
	MaxInfluences int
}

// SkinSculpt binds sc, a sculpt wrapped by WrapSculptAsScene and painted by PaintSculpt (so its parts are final), to the bones of f, with toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). It adds one joint node per bone under the root node, in the bones' hierarchy, each at toWorld applied to its head with unit scale (so IK, which needs uniform scale, can turn it) and a rest rotation that is the identity, or boneRestRotation for a bone with orient: bone, builds a glTF-style skin whose inverse bind matrices invert the joints' rest world matrices (the mesh stays in the root's identity space, so every joint matrix is the identity at rest), and gives every part one set of four influences per vertex, evaluated at the vertex's sculpt-space position (see SculptField.boneWeights).
func SkinSculpt(sc *Scene, f *SculptField, toWorld math3d.Mat4) (SculptSkin, error) {
	return SkinSculptCtx(context.Background(), sc, f, toWorld)
}

// SkinSculptJoints builds the skeleton joint hierarchy of f under sc's root
// without computing per-vertex skin weights. Used by draft builds so assembly
// parts with attachTo can bind to joints without paying full skin-weight cost.
func SkinSculptJoints(sc *Scene, f *SculptField, toWorld math3d.Mat4) error {
	if !f.HasBones() {
		return errors.New("sculpt skin: the sculpt declares no bones")
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || sc.Built.Layers[sculptRootName] == nil {
		return errors.New("sculpt skin: expected a sculpt wrapped by WrapSculptAsScene")
	}
	_, err := attachSculptJoints(sc, f, toWorld)
	return err
}

func attachSculptJoints(sc *Scene, f *SculptField, toWorld math3d.Mat4) (*scenemodel.Skin, error) {
	b := sc.Built
	d := b.Drawables[0]
	root := b.Layers[sculptRootName]

	joints := make([]*scene3d.Node, len(f.bones))
	world := make([]math3d.Vec3, len(f.bones))
	rest := make([]math3d.Quat, len(f.bones))
	for i, bn := range f.bones {
		world[i] = toWorld.TransformPoint(vec3f(bn.head))
		rest[i] = math3d.QuatIdentity()
		if bn.alongBone {
			rest[i] = boneRestRotation(toWorld.TransformPoint(vec3f(bn.tail)).Sub(world[i]))
		}
		n := scene3d.NewNode(bn.name)
		parent, local, rot := root, world[i], rest[i]
		if bn.parent >= 0 {
			inv := rest[bn.parent].Conj()
			parent, local, rot = joints[bn.parent], inv.RotateVec3(world[i].Sub(world[bn.parent])), inv.Mul(rest[i]).Norm()
		}
		n.SetPosition(local)
		n.SetRotation(rot)
		if err := parent.AddChild(n); err != nil {
			return nil, err
		}
		joints[i] = n
	}
	ibm := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		m, ok := j.WorldMatrix().Inverse()
		if !ok {
			return nil, errors.New("sculpt skin: a joint's rest matrix is not invertible")
		}
		ibm[i] = m
	}
	skin := &scenemodel.Skin{Name: d.Object, Joints: joints, InverseBind: ibm}
	d.Skin = skin
	b.Skins = append(b.Skins, skin)
	return skin, nil
}

// SkinSculptCtx is SkinSculpt that stops promptly when ctx is cancelled.
func SkinSculptCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4) (SculptSkin, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SculptSkin{}, err
	}
	var out SculptSkin
	if !f.HasBones() {
		return out, errors.New("sculpt skin: the sculpt declares no bones")
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || sc.Built.Layers[sculptRootName] == nil {
		return out, errors.New("sculpt skin: expected a sculpt wrapped by WrapSculptAsScene")
	}
	if f.HasShells() && sc.sculptShellTags == nil {
		return out, errors.New("sculpt skin: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return out, errors.New("sculpt skin: the mesh transform is not invertible")
	}
	if _, err := attachSculptJoints(sc, f, toWorld); err != nil {
		return out, err
	}
	d := sc.Built.Drawables[0]

	out.Bones = make([]SculptBoneInfo, len(f.bones))
	for i, bn := range f.bones {
		out.Bones[i].Name = bn.name
		if bn.parent >= 0 {
			out.Bones[i].Parent = f.bones[bn.parent].name
		}
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, len(p.Mesh.Positions)), Weights: make([]math3d.Vec4, len(p.Mesh.Positions))}
		if err := parallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			ws := newSculptWeightScratch(f)
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[v])
				// A vertex takes its weights from the surface it came from: the main solid, or its separate shell.
				ps.Joints[v], ps.Weights[v] = f.surfaceField(sc.shellTag(pi, v)).boneWeights(float64(q.X), float64(q.Y), float64(q.Z), ws)
			}
		}); err != nil {
			return out, err
		}
		for v, js := range ps.Joints {
			w := ps.Weights[v]
			infl := 0
			for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
				if wk > 0 {
					infl++
					out.Bones[js[k]].InfluencedVertices++
				}
			}
			out.MaxInfluences = max(out.MaxInfluences, infl)
		}
		p.Skin = ps
	}
	return out, nil
}

// boneRestRotation is the rest rotation of a joint with orient: bone pointing along dir: its +Y runs along the bone and its +Z faces the sculpt's +Z (its front) as nearly as the bone allows, or +Y for a bone within about 8 degrees of the Z axis, so a positive rotX swings a limb toward the front rather than twisting it about its length, whichever way it points.
func boneRestRotation(dir math3d.Vec3) math3d.Quat {
	y := dir.Norm()
	ref := math3d.Vec3{Z: 1}
	if math.Abs(float64(y.Z)) > 0.99 {
		ref = math3d.Vec3{Y: 1}
	}
	z := ref.Sub(y.Scale(ref.Dot(y))).Norm()
	x := y.Cross(z)
	var m math3d.Mat3
	m[0], m[1], m[2] = x.X, x.Y, x.Z
	m[3], m[4], m[5] = y.X, y.Y, y.Z
	m[6], m[7], m[8] = z.X, z.Y, z.Z
	return math3d.QuatFromMat3(m).Norm()
}

func vec3f(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// sculptWeightScratch holds the buffers boneWeights reuses across vertices.
type sculptWeightScratch struct {
	prim     []float64
	mirrored []bool
	bone     []float64
	env      []float64
	dists    []float64
}

func newSculptWeightScratch(f *SculptField) *sculptWeightScratch {
	return &sculptWeightScratch{prim: make([]float64, len(f.prims)), mirrored: make([]bool, len(f.prims)), bone: make([]float64, len(f.bones)), env: make([]float64, len(f.bones)), dists: make([]float64, len(f.bones))}
}

// boneWeights returns the four strongest bone influences at (x, y, z) in sculpt space, normalised by render3d.NormalizeSkinWeights. Each primitive's share of the surface comes from SculptField.Blend widened to the skin blend radius, so the weights change smoothly across max(k, skinBlend) even where shapes meet with a hard edge, and goes to the primitive's bone, or to its mirrorBone where its reflection is the nearer side. The share of primitives without a bone is spread over all bones by distance to their segments (envelopeWeights). Ties keep the lower bone index.
func (f *SculptField) boneWeights(x, y, z float64, s *sculptWeightScratch) ([4]uint16, math3d.Vec4) {
	f.Blend(x, y, z, f.skinBlend, s.prim, s.mirrored, true)
	clear(s.bone)
	unbound := 0.0
	for i, wi := range s.prim {
		if wi == 0 {
			continue
		}
		if t := f.prims[i].tube; t != nil && t.chain != nil {
			b0, b1, w1 := t.chain.weights(f.tubeParam(i, x, y, z))
			s.bone[b0] += wi * (1 - w1)
			s.bone[b1] += wi * w1
			continue
		}
		b := f.prims[i].bone
		if s.mirrored[i] && f.prims[i].mirrorBone >= 0 {
			b = f.prims[i].mirrorBone
		}
		if b < 0 {
			unbound += wi
			continue
		}
		s.bone[b] += wi
	}
	if unbound > 0 {
		f.envelopeWeights([3]float64{x, y, z}, s.env, s.dists)
		for j, e := range s.env {
			s.bone[j] += unbound * e
		}
	}
	var idx [4]uint16
	var top [4]float64
	for j, w := range s.bone {
		insertTop4(&idx, &top, uint16(j), w)
	}
	if !(top[0] > 0) {
		return [4]uint16{}, math3d.Vec4{X: 1}
	}
	scale := 1 / top[0]
	return idx, render3d.NormalizeSkinWeights(math3d.Vec4{X: float32(top[0] * scale), Y: float32(top[1] * scale), Z: float32(top[2] * scale), W: float32(top[3] * scale)})
}

// envelopeFloor is the Hermite term every bone keeps in envelopeWeights beyond its radius, so a vertex outside every radius still falls back to inverse-square weighting, and one inside a single radius blends into it continuously rather than stepping. The smaller it is, the more local the weights inside a radius but the steeper their change near its edge; 0.03 keeps a bone out of range under 1.5% of the weight halfway into another bone's radius when it is at least twice as far away, and keeps the change across the edge of the only bone in range to about 2% per 1.25 cm.
const envelopeFloor = 0.03

// envelopeWeights writes into env (one entry per bone, with dists as scratch of the same length) the envelope weights of point p in sculpt space, summing to 1 over the four strongest bones. Each bone weighs (h + envelopeFloor) / d², with d the distance to the bone's head-tail segment and h the cubic Hermite falloff (1-t)²(1+2t) of t = d over four skin blend radii (0 beyond them), so the weights stay local within the radius, fall back to inverse-square distance beyond every radius, and change continuously everywhere: unlike NSGo Game's computeEnvelopeWeights (pkg/scenemodel/envelope_skin.go), which normalises the Hermite term alone and switches to inverse-square only when no bone is in range, a vertex leaving the one bone in range does not jump from that bone's full weight to the inverse-square split. Ties keep the lower bone index; a degenerate case falls to the nearest bone.
func (f *SculptField) envelopeWeights(p [3]float64, env, dists []float64) {
	clear(env)
	radius := 4 * f.skinBlend
	var idx [4]uint16
	var top [4]float64
	for j, bn := range f.bones {
		d := pointSegmentDist(p, bn.head, bn.tail)
		dists[j] = d
		h := 0.0
		if d < radius {
			t := d / radius
			h = (1 - t) * (1 - t) * (1 + 2*t)
		}
		insertTop4(&idx, &top, uint16(j), (h+envelopeFloor)/(d*d+1e-12))
	}
	if !(top[0] > 0) || math.IsInf(top[0], 0) {
		best := 0
		for j, d := range dists {
			if d < dists[best] {
				best = j
			}
		}
		env[best] = 1
		return
	}
	sum := top[0] + top[1] + top[2] + top[3]
	for k := range 4 {
		if top[k] > 0 {
			env[idx[k]] += top[k] / sum
		}
	}
}

// insertTop4 keeps the four largest weights above zero in descending order; an equal weight does not displace an earlier one, so ties keep the lower index when indices arrive in ascending order.
func insertTop4(idx *[4]uint16, w *[4]float64, joint uint16, weight float64) {
	if !(weight > w[3]) {
		return
	}
	pos := 3
	for pos > 0 && weight > w[pos-1] {
		idx[pos] = idx[pos-1]
		w[pos] = w[pos-1]
		pos--
	}
	idx[pos] = joint
	w[pos] = weight
}

// pointSegmentDist is the distance from p to the segment from a to b.
func pointSegmentDist(p, a, b [3]float64) float64 {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ap := [3]float64{p[0] - a[0], p[1] - a[1], p[2] - a[2]}
	l2 := ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2]
	t := 0.0
	if l2 > 1e-24 {
		t = clampF64((ap[0]*ab[0]+ap[1]*ab[1]+ap[2]*ab[2])/l2, 0, 1)
	}
	dx, dy, dz := ap[0]-t*ab[0], ap[1]-t*ab[1], ap[2]-t*ab[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// SkinCheckDiagnostics runs kiln inspect's skin checks (skin-weights-invalid, skin-vertex-unweighted, skin-influences-dropped, skin-joint-unweighted, skin-weight-bleed, skin-joint-outside) on the skins of s, a scene built without a scene file such as a skinned sculpt.
func SkinCheckDiagnostics(s *Scene) []diag.Diagnostic {
	if s == nil || s.Built == nil {
		return nil
	}
	in := &inspector{s: s, byID: map[string]*objInfo{}}
	in.skinChecks()
	diag.Sort(in.ds)
	return in.ds
}
