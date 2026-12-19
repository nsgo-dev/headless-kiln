package sceneclothproxy

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultDQSPrefix starts the names of the morph targets DQSClip adds.
const DefaultDQSPrefix = "dqs"

// dqsRigidTol is how far a joint matrix's columns may stray from orthonormal before its scale and shear blend apart from its rotation, as Blender's 1e-4 test on the bone's scale.
const dqsRigidTol = 1e-5

// DQSOptions configures dual quaternion skinning, Blender's Armature modifier with Preserve Volume, on the skinned meshes of a model.
type DQSOptions struct {
	// Mix blends from linear blend skinning (0) to dual quaternion skinning (1). Blender has no such control.
	Mix float64
	// VGroup limits the effect per vertex like CorrectiveSmoothOptions.VGroup: joint:<name> or color:r|g|b|a.
	VGroup       string
	InvertVGroup bool
}

// DefaultDQSOptions returns full dual quaternion skinning everywhere.
func DefaultDQSOptions() DQSOptions { return DQSOptions{Mix: 1} }

// ValidateDQSOptions reports the first option out of range.
func ValidateDQSOptions(o DQSOptions) error {
	if math.IsNaN(o.Mix) || o.Mix < 0 || o.Mix > 1 {
		return fmt.Errorf("mix must be in [0, 1], got %v", o.Mix)
	}
	if o.VGroup != "" {
		if _, _, err := parseCorrectiveVGroup(o.VGroup); err != nil {
			return err
		}
	}
	return nil
}

// DQSReport summarizes a dual quaternion skinning run.
type DQSReport struct {
	Mix       float64 `json:"mix"`
	VGroup    string  `json:"vgroup,omitempty"`
	Clip      string  `json:"clip,omitempty"`
	Time      float64 `json:"time"`
	Frames    int     `json:"frames"`
	Drawables int     `json:"drawables"`
	Parts     int     `json:"parts"`
	Vertices  int     `json:"vertices"`
	// ScaledJoints counts the joint frames whose matrix carries scale, shear or a mirror, which blend as matrices apart from their rotation as Blender blends them.
	ScaledJoints int `json:"scaledJoints"`
	// MaxCorrection and MeanCorrection measure how far the result moves vertices from linear blend skinning, over every frame.
	MaxCorrection  float64 `json:"maxCorrection"`
	MeanCorrection float64 `json:"meanCorrection"`
	Targets        int     `json:"targets,omitempty"`
	// Unrepresentable counts the vertex frames of a clip bake whose correction a morph target under the skin cannot carry, as where a 180 degree twist blends a vertex's joints into a singular matrix; MaxResidual is the largest distance such a frame stays from the dual quaternion shape.
	Unrepresentable int     `json:"unrepresentable,omitempty"`
	MaxResidual     float64 `json:"maxResidual,omitempty"`
}

// csAffine is the affine map p -> m p + t.
type csAffine struct {
	m csMat3
	t csVec
}

func (a csAffine) Apply(p csVec) csVec { return csAdd(a.m.Mul(p), a.t) }

func csMat3Mul(a, b csMat3) csMat3 {
	var r csMat3
	for c := range 3 {
		col := a.Mul(csVec{b[c*3], b[c*3+1], b[c*3+2]})
		r[c*3], r[c*3+1], r[c*3+2] = col[0], col[1], col[2]
	}
	return r
}

func (m csMat3) Det() float64 {
	return m[0]*(m[4]*m[8]-m[7]*m[5]) - m[3]*(m[1]*m[8]-m[7]*m[2]) + m[6]*(m[1]*m[5]-m[4]*m[2])
}

var csIdentity3 = csMat3{1, 0, 0, 0, 1, 0, 0, 0, 1}

// csAffineOf returns the affine part of m in float64.
func csAffineOf(m math3d.Mat4) csAffine {
	return csAffine{m: csMat3Of(m), t: csVec{float64(m[12]), float64(m[13]), float64(m[14])}}
}

// inverse returns the inverse of a, or false when its linear part is singular.
func (a csAffine) Inverse() (csAffine, bool) {
	inv, ok := a.m.Inverse()
	if !ok {
		return csAffine{}, false
	}
	return csAffine{m: inv, t: csMul(inv.Mul(a.t), -1)}, true
}

// csRigid reports whether m is a rotation: orthonormal columns and a positive determinant.
func csRigid(m csMat3) bool {
	mtm := csMat3Mul(m.transpose(), m)
	for i, e := range mtm {
		if math.Abs(e-csIdentity3[i]) > dqsRigidTol {
			return false
		}
	}
	return m.Det() > 0
}

// csOrthoY returns the rotation nearest m's frame that keeps the direction of its Y column, the bone axis, as Blender orthogonalizes a stretched bone's matrix before taking its rotation. It returns false when the columns are degenerate.
func csOrthoY(m csMat3) (csMat3, bool) {
	y, ok := csNorm(csVec{m[3], m[4], m[5]})
	if !ok {
		return csMat3{}, false
	}
	xc := csVec{m[0], m[1], m[2]}
	x, ok := csNorm(csMadd(xc, y, -csDot(xc, y)))
	if !ok {
		// A zero or collinear X column: pick any axis across Y, preferring the Z column.
		zc := csVec{m[6], m[7], m[8]}
		z, okz := csNorm(csMadd(zc, y, -csDot(zc, y)))
		if !okz {
			z, _ = csNorm(csCross(csVec{1, 0, 0}, y))
			if z == (csVec{}) {
				z, _ = csNorm(csCross(csVec{0, 0, 1}, y))
			}
		}
		x = csCross(y, z)
	}
	z := csCross(x, y)
	return csMat3{x[0], x[1], x[2], y[0], y[1], y[2], z[0], z[1], z[2]}, true
}

// dqQuat is a quaternion (w, x, y, z).
type dqQuat [4]float64

func (a dqQuat) Mul(b dqQuat) dqQuat {
	return dqQuat{
		a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
		a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
		a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
		a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
	}
}

func (a dqQuat) Dot(b dqQuat) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3] }

func (a dqQuat) Conj() dqQuat { return dqQuat{a[0], -a[1], -a[2], -a[3]} }

// dqQuatOf returns the unit quaternion of rotation matrix m (Shepperd's method), its sign as the method gives it.
func dqQuatOf(m csMat3) dqQuat {
	// Column-major: m[c*3+r] is row r of column c.
	m00, m11, m22 := m[0], m[4], m[8]
	m10, m01 := m[1], m[3]
	m20, m02 := m[2], m[6]
	m21, m12 := m[5], m[7]
	var q dqQuat
	switch tr := m00 + m11 + m22; {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = dqQuat{s / 4, (m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s}
	case m00 > m11 && m00 > m22:
		s := 2 * math.Sqrt(1+m00-m11-m22)
		q = dqQuat{(m21 - m12) / s, s / 4, (m01 + m10) / s, (m02 + m20) / s}
	case m11 > m22:
		s := 2 * math.Sqrt(1+m11-m00-m22)
		q = dqQuat{(m02 - m20) / s, (m01 + m10) / s, s / 4, (m12 + m21) / s}
	default:
		s := 2 * math.Sqrt(1+m22-m00-m11)
		q = dqQuat{(m10 - m01) / s, (m02 + m20) / s, (m12 + m21) / s, s / 4}
	}
	n := math.Sqrt(q.Dot(q))
	for i := range q {
		q[i] /= n
	}
	return q
}

// mat3 returns the rotation matrix of unit quaternion q.
func (q dqQuat) mat3() csMat3 {
	w, x, y, z := q[0], q[1], q[2], q[3]
	return csMat3{
		1 - 2*(y*y+z*z), 2 * (x*y + w*z), 2 * (x*z - w*y),
		2 * (x*y - w*z), 1 - 2*(x*x+z*z), 2 * (y*z + w*x),
		2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y),
	}
}

// dqsJoint is one joint matrix split as Blender's Preserve Volume splits it: a rigid motion as a dual quaternion (real part q, dual part d) applied after an optional scale and shear about the bone's rest head.
type dqsJoint struct {
	q, d   dqQuat
	scaled bool
	scale  csAffine
}

// newDQSJoint splits the skinning matrix m = J * IBM of a joint whose rest frame in bind space is bind = inverse(IBM). A rigid m is the dual quaternion alone. Otherwise, as Blender does, the rotation is the turn from the bone's orthogonalized rest frame to its orthogonalized posed frame J, and whatever m does beyond it, scale, shear or a mirror, is a linear map about the bone's rest head applied first; the two compose back to m exactly.
func newDQSJoint(m, bind csAffine) dqsJoint {
	var j dqsJoint
	rot, t := m.m, m.t
	if !csRigid(m.m) {
		j.scaled = true
		rot = csIdentity3
		rp, okp := csOrthoY(csMat3Mul(m.m, bind.m))
		rr, okr := csOrthoY(bind.m)
		if okp && okr {
			rot = csMat3Mul(rp, rr.transpose())
		}
		lin := csMat3Mul(rot.transpose(), m.m)
		h := bind.t
		j.scale = csAffine{m: lin, t: csSub(h, lin.Mul(h))}
		t = csSub(m.Apply(h), rot.Mul(h))
	}
	j.q = dqQuatOf(rot)
	j.d = dqQuat{0, t[0] / 2, t[1] / 2, t[2] / 2}.Mul(j.q)
	return j
}

// dqsBlend returns the affine map dual quaternion skinning applies to a vertex with these joints and weights: the joints' dual quaternions summed with each one's sign flipped into the hemisphere of the running sum, which starts at the heaviest joint, so antipodal quaternions of one rotation cannot cancel, then normalized; and their scale maps, identity for rigid joints, blended linearly and applied first. Weights normalize as render3d.SkinVertex normalizes them and a joint index past js is the identity. It returns false when the blended rotation vanishes.
func dqsBlend(joints [4]uint16, weights math3d.Vec4, js []dqsJoint) (csAffine, bool) {
	w := render3d.NormalizeSkinWeights(weights)
	ws := [4]float64{float64(w.X), float64(w.Y), float64(w.Z), float64(w.W)}
	order := []int{0, 1, 2, 3}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(ws[b], ws[a]) })
	identity := dqsJoint{q: dqQuat{1, 0, 0, 0}}
	var q, d dqQuat
	scale := csAffine{}
	scaled, first := false, true
	for _, k := range order {
		wk := ws[k]
		if wk == 0 {
			continue
		}
		j := identity
		if idx := int(joints[k]); idx < len(js) {
			j = js[idx]
		}
		s := wk
		if !first && j.q.Dot(q) < 0 {
			s = -wk
		}
		first = false
		for i := range 4 {
			q[i] += s * j.q[i]
			d[i] += s * j.d[i]
		}
		sm := csAffine{m: csIdentity3}
		if j.scaled {
			sm, scaled = j.scale, true
		}
		for i := range sm.m {
			scale.m[i] += wk * sm.m[i]
		}
		scale.t = csMadd(scale.t, sm.t, wk)
	}
	n := math.Sqrt(q.Dot(q))
	if !(n > 1e-9) {
		return csAffine{}, false
	}
	for i := range 4 {
		q[i] /= n
		d[i] /= n
	}
	td := d.Mul(q.Conj())
	out := csAffine{m: q.mat3(), t: csVec{2 * td[1], 2 * td[2], 2 * td[3]}}
	if scaled {
		out = csAffine{m: csMat3Mul(out.m, scale.m), t: out.Apply(scale.t)}
	}
	return out, true
}

// dqsSetup holds the options, the skinned meshes and the per-vertex effect of one run.
type dqsSetup struct {
	opts   DQSOptions
	meshes []skinParts
	factor [][]float64 // mesh -> flat vertex -> Mix times the vertex group weight
	bind   map[*scenemodel.Skin][]csAffine
	rep    DQSReport
	sumCor float64
	nCor   int
}

func newDQSSetup(b *scenemodel.Built, opts DQSOptions) (*dqsSetup, error) {
	if err := ValidateDQSOptions(opts); err != nil {
		return nil, err
	}
	s := &dqsSetup{opts: opts, bind: map[*scenemodel.Skin][]csAffine{}, rep: DQSReport{Mix: opts.Mix, VGroup: opts.VGroup}}
	var vkind, vname string
	if opts.VGroup != "" {
		vkind, vname, _ = parseCorrectiveVGroup(opts.VGroup)
	}
	jointFound := false
	seen := map[*scenemodel.Drawable]bool{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		d := dp.D
		if seen[d] {
			continue
		}
		seen[d] = true
		sp := newSkinParts(d)
		if len(sp.parts) == 0 {
			continue
		}
		jointIdx, err := sp.vgroupJoint(opts.VGroup, vkind, vname)
		if err != nil {
			return nil, err
		}
		jointFound = jointFound || jointIdx >= 0
		f := make([]float64, sp.nv)
		for _, cp := range sp.parts {
			p := &d.Parts[cp.pi]
			for v := range cp.n {
				w := vgroupVertexWeight(p, v, vkind, vname, jointIdx)
				if opts.InvertVGroup {
					w = 1 - w
				}
				f[cp.off+v] = opts.Mix * w
			}
		}
		if _, ok := s.bind[d.Skin]; !ok {
			bind := make([]csAffine, len(d.Skin.Joints))
			for i := range bind {
				bind[i] = csAffine{m: csIdentity3}
				if i < len(d.Skin.InverseBind) {
					if inv, ok := csAffineOf(d.Skin.InverseBind[i]).Inverse(); ok {
						bind[i] = inv
					}
				}
			}
			s.bind[d.Skin] = bind
		}
		s.meshes = append(s.meshes, sp)
		s.factor = append(s.factor, f)
		s.rep.Drawables++
		s.rep.Parts += len(sp.parts)
		s.rep.Vertices += sp.nv
	}
	if len(s.meshes) == 0 {
		return nil, errors.New("the model has no skinned meshes to deform")
	}
	if vkind == "joint" && !jointFound {
		return nil, fmt.Errorf("vertex group %s: no skin has a joint named %q", opts.VGroup, vname)
	}
	return s, nil
}

// joints splits the current skinning matrices of sk into dual quaternions.
func (s *dqsSetup) joints(sk *scenemodel.Skin) []dqsJoint {
	jm := sk.JointMatrices(nil, nil)
	bind := s.bind[sk]
	out := make([]dqsJoint, len(jm))
	for i, m := range jm {
		out[i] = newDQSJoint(csAffineOf(m), bind[i])
		if out[i].scaled {
			s.rep.ScaledJoints++
		}
	}
	return out
}

// morphedMesh returns part pi of d with its current morph weights applied and no skinning, the shape the skin deforms.
func morphedMesh(d *scenemodel.Drawable, pi int) render3d.Mesh {
	sk := d.Skin
	d.Skin = nil
	m, _ := d.PosedMesh(pi)
	d.Skin = sk
	return m
}

// evaluate skins mesh i at the current pose by linear blend skinning as the renderer does (def) and by dual quaternion skinning mixed in by each vertex's factor (out), with world normals for both.
func (s *dqsSetup) evaluate(i int) csFrame {
	m := s.meshes[i]
	f := csFrame{def: make([]csVec, m.nv), defN: make([]csVec, m.nv), out: make([]csVec, m.nv), outN: make([]csVec, m.nv)}
	js := s.joints(m.d.Skin)
	for _, cp := range m.parts {
		posed, world := m.d.PosedMesh(cp.pi)
		nm, _ := csMat3Of(world).Inverse()
		nm = nm.transpose()
		base := morphedMesh(m.d, cp.pi)
		withN := len(posed.Normals) == cp.n && len(base.Normals) == cp.n
		ps := m.d.Parts[cp.pi].Skin
		for v, q := range posed.Positions {
			fv := cp.off + v
			f.def[fv] = csTransformPoint(world, csOf(q))
			if withN {
				f.defN[fv], _ = csNorm(nm.Mul(csOf(posed.Normals[v])))
			}
			f.out[fv], f.outN[fv] = f.def[fv], f.defN[fv]
			k := s.factor[i][fv]
			if k == 0 {
				continue
			}
			a, ok := dqsBlend(ps.Joints[v], ps.Weights[v], js)
			if !ok {
				continue
			}
			f.out[fv] = csMadd(f.def[fv], csSub(a.Apply(csOf(base.Positions[v])), f.def[fv]), k)
			if withN {
				an, _ := a.m.Inverse()
				dn, _ := csNorm(an.transpose().Mul(csOf(base.Normals[v])))
				if mixed, ok := csNorm(csMadd(f.defN[fv], csSub(dn, f.defN[fv]), k)); ok {
					f.outN[fv] = mixed
				}
			}
		}
	}
	for v := range f.out {
		c := csLen(csSub(f.out[v], f.def[v]))
		s.rep.MaxCorrection = max(s.rep.MaxCorrection, c)
		s.sumCor += c
		s.nCor++
	}
	return f
}

func (s *dqsSetup) Finish() DQSReport {
	if s.nCor > 0 {
		s.rep.MeanCorrection = s.sumCor / float64(s.nCor)
	}
	s.rep.MaxCorrection = scenescatter.Round6(s.rep.MaxCorrection)
	s.rep.MaxResidual = scenescatter.Round6(s.rep.MaxResidual)
	s.rep.MeanCorrection = scenescatter.Round6(s.rep.MeanCorrection)
	return s.rep
}

// DQSPose skins b at pose by dual quaternion skinning, Blender's Armature modifier with Preserve Volume, and freezes the result into static meshes at b's rest node transforms, as CorrectiveSmoothPose freezes its result.
func DQSPose(b *scenemodel.Built, pose CorrectivePose, opts DQSOptions) (DQSReport, error) {
	if b == nil {
		return DQSReport{}, errors.New("nil built scene")
	}
	s, err := newDQSSetup(b, opts)
	if err != nil {
		return DQSReport{}, err
	}
	s.rep.Clip, s.rep.Time, err = freezeSkinCorrection(b, pose, s.meshes, s.evaluate)
	if err != nil {
		return s.rep, err
	}
	s.rep.Frames = 1
	return s.Finish(), nil
}

// DQSClip bakes the difference between dual quaternion and linear blend skinning over clip into morph targets under the skin, one per sampled frame and named <prefix>.<clip>.<frame>, so any glTF engine's linear blend skinning draws the dual quaternion shape; it returns the clips for ExportGLB as CorrectiveSmoothClip does.
func DQSClip(b *scenemodel.Built, clip string, fps int, prefix string, opts DQSOptions) ([]scenemodel.GLBAnimation, DQSReport, error) {
	if b == nil {
		return nil, DQSReport{}, errors.New("nil built scene")
	}
	if prefix == "" {
		prefix = DefaultDQSPrefix
	}
	if _, _, _, err := correctiveFindClip(b, clip); err != nil {
		return nil, DQSReport{}, err
	}
	s, err := newDQSSetup(b, opts)
	if err != nil {
		return nil, DQSReport{}, err
	}
	anims, bk, err := bakeSkinCorrectionClip(b, clip, fps, prefix, s.meshes, s.evaluate)
	s.rep.Clip, s.rep.Frames, s.rep.Targets = bk.clip, bk.frames, bk.targets
	s.rep.Unrepresentable, s.rep.MaxResidual = bk.unrepresentable, bk.maxResidual
	if err != nil {
		return nil, s.rep, err
	}
	return anims, s.Finish(), nil
}
