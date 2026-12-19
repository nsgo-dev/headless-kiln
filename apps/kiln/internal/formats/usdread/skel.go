package usdread

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Skeleton is a Skeleton prim: its joints by path token, each joint's parent joint (-1 for a root), its bind transform in the skeleton's space and its rest transform relative to its parent joint (restTransforms, else derived from the bind transforms, with an unanimated SkelAnimation's pose over them), and the SkelAnimation bound to it.
type Skeleton struct {
	Path    string
	Joints  []string
	Parents []int
	Bind    []polymesh.Mat4
	Rest    []polymesh.Mat4
	Anim    *SkelAnim
}

// SkelAnimation is a SkelAnimation prim sampled at Scene.Times.
type SkelAnim struct {
	Path string
	// Joints gives, per joint the animation moves, its index in the skeleton's joints; Local holds their transforms relative to their parent joints, one row per key.
	Joints []int
	Local  [][]polymesh.Mat4
	// BlendShapes are the tokens its weights key; Weights holds them per key, nil when unanimated, and Default at rest: the default value, else the first sample.
	BlendShapes []string
	Weights     [][]float64
	Default     []float64
}

// SkinBinding is what a Mesh prim's SkelBindingAPI binds it to.
type SkinBinding struct {
	// Skeleton is the path of the Skeleton bound, the mesh's own skel:skeleton or the nearest ancestor's.
	Skeleton string
	// Joints are the mesh's skel:joints, which its joint indices index, nil for the skeleton's own order.
	Joints []string
	// Influences holds each point's joint influences; a rigid binding (constant interpolation) holds one entry every point takes.
	Influences [][]Influence
	Rigid      bool
	// GeomBind is skel:geomBindTransform, the identity when unauthored.
	GeomBind polymesh.Mat4
}

// Influence is one joint's weight on a point.
type Influence struct {
	Joint  int
	Weight float64
}

// BlendShape is one of a mesh's skel:blendShapes: the BlendShape prim's offsets, and its normal offsets or nil, per point of the mesh.
type BlendShape struct {
	// Name is the BlendShape prim's name; Token the mesh's token for it, which a SkelAnimation's blendShapes name.
	Name, Token   string
	Offsets       [][3]float64
	NormalOffsets [][3]float64
}

// Bounds on what one stage's skeletons may hold, so a hostile file cannot make the import allocate without end.
const (
	maxJoints      = 1 << 16
	maxElementSize = 64
	maxKeys        = 100000
)

// skelInherit is the UsdSkel binding a prim inherits from its ancestors.
type skelInherit struct {
	skeleton, anim string
}

// inheritSkel returns what p's children inherit: its own skel:skeleton and skel:animationSource over the ones it inherits.
func inheritSkel(p *Prim, in skelInherit) skelInherit {
	if a := p.Attr("skel:skeleton"); a != nil && a.Rel && len(a.Targets) > 0 {
		in.skeleton = a.Targets[0]
	}
	if a := p.Attr("skel:animationSource"); a != nil && a.Rel && len(a.Targets) > 0 {
		in.anim = a.Targets[0]
	}
	return in
}

func tokens(v *Value) []string {
	if v == nil {
		return nil
	}
	var out []string
	for _, it := range listItems(*v) {
		out = append(out, it.Text())
	}
	return out
}

func matrices(v *Value) ([]polymesh.Mat4, bool) {
	fs := v.Floats()
	if fs == nil || len(fs)%16 != 0 {
		return nil, false
	}
	out := make([]polymesh.Mat4, len(fs)/16)
	for i := range out {
		out[i] = polymesh.Mat4(fs[i*16 : i*16+16])
	}
	return out, true
}

// skeleton reads Skeleton prim p, nil (warned) when its joints or transforms do not fit.
func (f *flattener) skeleton(p *Prim, path string, in skelInherit) *Skeleton {
	joints := tokens(p.Attr("joints").Value())
	if len(joints) == 0 {
		f.warn("skeleton", path, "the skeleton has no joints; left out")
		return nil
	}
	if len(joints) > maxJoints {
		f.warn("skeleton", path, fmt.Sprintf("%d joints, more than %d; left out", len(joints), maxJoints))
		return nil
	}
	sk := &Skeleton{Path: path, Joints: joints}
	if bind, ok := matrices(p.Attr("bindTransforms").Value()); ok && len(bind) == len(joints) {
		sk.Bind = bind
	} else {
		f.warn("skeleton", path, "bindTransforms do not give one matrix per joint; left out")
		return nil
	}
	if a := p.Attr("restTransforms"); a != nil {
		if rest, ok := matrices(a.Value()); ok && len(rest) == len(joints) {
			sk.Rest = rest
		} else {
			f.warn("skeleton", path, "restTransforms do not give one matrix per joint; the rest pose is the bind pose")
		}
	}
	for _, m := range slices.Concat(sk.Bind, sk.Rest) {
		if !m.Finite() {
			f.warn("skeleton", path, "a joint transform is not finite; left out")
			return nil
		}
	}
	// A joint's parent is the nearest joint its path token lies under.
	index := make(map[string]int, len(joints))
	for i, j := range joints {
		if _, dup := index[j]; !dup {
			index[j] = i
		}
	}
	for _, j := range joints {
		parent := -1
		for q := j; parent < 0; {
			cut := strings.LastIndexByte(q, '/')
			if cut < 0 {
				break
			}
			q = q[:cut]
			if i, ok := index[q]; ok {
				parent = i
			}
		}
		sk.Parents = append(sk.Parents, parent)
	}
	if sk.Rest == nil {
		sk.Rest = make([]polymesh.Mat4, len(joints))
		for i, b := range sk.Bind {
			sk.Rest[i] = b
			if pi := sk.Parents[i]; pi >= 0 {
				if inv, ok := sk.Bind[pi].Inverse(); ok {
					sk.Rest[i] = inv.Mul(b)
				}
			}
		}
	}
	if a := inheritSkel(p, in).anim; a != "" {
		f.skelAnims = append(f.skelAnims, pendingAnim{sk: sk, path: a})
	}
	f.sc.Skeletons = append(f.sc.Skeletons, sk)
	return sk
}

// pendingAnim is a Skeleton's skel:animationSource, read once every prim is known and the stage's keys are.
type pendingAnim struct {
	sk   *Skeleton
	path string
}

// pendingXform is a prim whose transform ops are time-sampled.
type pendingXform struct {
	node *Node
	prim *Prim
}

// binding reads Mesh prim p's skin binding, with points points; nil (warned) when it binds no skeleton or its primvars do not fit.
func (f *flattener) skinBinding(p *Prim, path string, in skelInherit, points int) *SkinBinding {
	ji, jw := p.Attr("primvars:skel:jointIndices"), p.Attr("primvars:skel:jointWeights")
	if ji == nil && jw == nil {
		return nil
	}
	skel := inheritSkel(p, in).skeleton
	if skel == "" {
		f.warn("skin", path, "the mesh's joint influences bind no skeleton; it is read at its rest points")
		return nil
	}
	idx, ok1 := ints(ji.Value())
	w := jw.Value().Floats()
	if ji == nil || jw == nil || !ok1 || w == nil || len(idx) != len(w) {
		f.warn("skin", path, "skel:jointIndices and skel:jointWeights do not pair up; the mesh is read at its rest points")
		return nil
	}
	size := 1
	if es, ok := ji.Meta["elementSize"]; ok && es.Kind == KindNumber {
		size = int(es.Num)
	}
	interp := "vertex"
	if v, ok := ji.Meta["interpolation"]; ok {
		interp = v.Text()
	}
	b := &SkinBinding{Skeleton: skel, GeomBind: polymesh.Identity()}
	n := points
	switch interp {
	case "constant":
		b.Rigid, n = true, 1
	case "vertex", "varying":
	default:
		f.warn("skin", path, fmt.Sprintf("joint influences of interpolation %q; the mesh is read at its rest points", interp))
		return nil
	}
	if size < 1 || size > maxElementSize || len(idx) != n*size {
		f.warn("skin", path, fmt.Sprintf("%d joint influences of elementSize %d for %d points; the mesh is read at its rest points", len(idx), size, n))
		return nil
	}
	b.Influences = make([][]Influence, n)
	for i := range n {
		for k := range size {
			b.Influences[i] = append(b.Influences[i], Influence{Joint: idx[i*size+k], Weight: w[i*size+k]})
		}
	}
	if a := p.Attr("skel:joints"); a != nil {
		b.Joints = tokens(a.Value())
	}
	if a := p.Attr("primvars:skel:geomBindTransform"); a != nil {
		if m, ok := matrices(a.Value()); ok && len(m) == 1 && m[0].Finite() {
			b.GeomBind = m[0]
		} else {
			f.warn("skin", path, "skel:geomBindTransform is not one finite matrix; the identity is used")
		}
	}
	return b
}

// blendShapes reads the BlendShape prims Mesh prim p's skel:blendShapeTargets name, each with its offsets spread over points points.
func (f *flattener) blendShapes(p *Prim, path string, points int) []BlendShape {
	toks := tokens(p.Attr("skel:blendShapes").Value())
	if len(toks) == 0 {
		return nil
	}
	var targets []string
	if a := p.Attr("skel:blendShapeTargets"); a != nil && a.Rel {
		targets = a.Targets
	}
	if len(targets) != len(toks) {
		f.warn("blend_shape", path, fmt.Sprintf("%d skel:blendShapes for %d skel:blendShapeTargets; the blend shapes are left out", len(toks), len(targets)))
		return nil
	}
	out := make([]BlendShape, 0, len(toks))
	for i, tp := range targets {
		bp := f.prims[tp]
		if bp == nil || bp.Type != "BlendShape" {
			f.warn("blend_shape", path, fmt.Sprintf("skel:blendShapeTargets names %s, which is not a BlendShape; it is left out", tp))
			continue
		}
		name := tp[strings.LastIndexByte(tp, '/')+1:]
		bs := BlendShape{Name: name, Token: toks[i]}
		off := bp.Attr("offsets").Value().Floats()
		var nrm []float64
		if a := bp.Attr("normalOffsets"); a != nil {
			nrm = a.Value().Floats()
		}
		var at []int
		if a := bp.Attr("pointIndices"); a != nil {
			var ok bool
			if at, ok = ints(a.Value()); !ok {
				f.warn("blend_shape", tp, "pointIndices are not integers; the blend shape is left out")
				continue
			}
		}
		n := points
		if at != nil {
			n = len(at)
		}
		if len(off) != 3*n || nrm != nil && len(nrm) != 3*n {
			f.warn("blend_shape", tp, fmt.Sprintf("%d offsets for %d points; the blend shape is left out", len(off)/3, n))
			continue
		}
		bs.Offsets = make([][3]float64, points)
		if nrm != nil {
			bs.NormalOffsets = make([][3]float64, points)
		}
		bad := false
		for k := range n {
			pt := k
			if at != nil {
				pt = at[k]
			}
			if pt < 0 || pt >= points {
				bad = true
				break
			}
			bs.Offsets[pt] = [3]float64{off[3*k], off[3*k+1], off[3*k+2]}
			if nrm != nil {
				bs.NormalOffsets[pt] = [3]float64{nrm[3*k], nrm[3*k+1], nrm[3*k+2]}
			}
		}
		if bad {
			f.warn("blend_shape", tp, "pointIndices name a point the mesh does not have; the blend shape is left out")
			continue
		}
		for _, name := range bp.AttrOrder {
			if strings.HasPrefix(name, "inbetweens:") {
				f.warn("blend_shape", tp, "in-between shapes are left out")
				break
			}
		}
		out = append(out, bs)
	}
	return out
}

// sampled reports whether attribute a holds time samples.
func sampled(a *Attr) bool { return a != nil && a.Samples != nil && len(a.Samples.Times) > 0 }

// at returns a's numbers at time code t: its samples interpolated linearly (held before the first and after the last), else its default; quat renormalises the result as a quaternion of four numbers per element, taking the shorter way.
func at(a *Attr, t float64, quat bool) []float64 {
	if !sampled(a) {
		return a.Value().Floats()
	}
	s := a.Samples
	i, _ := slices.BinarySearch(s.Times, t)
	switch {
	case i < len(s.Times) && s.Times[i] == t:
		return s.Items[i].Floats()
	case i == 0:
		return s.Items[0].Floats()
	case i >= len(s.Times):
		return s.Items[len(s.Items)-1].Floats()
	}
	lo, hi := s.Items[i-1].Floats(), s.Items[i].Floats()
	if lo == nil || len(lo) != len(hi) || s.Times[i] <= s.Times[i-1] {
		return lo
	}
	u := (t - s.Times[i-1]) / (s.Times[i] - s.Times[i-1])
	out := make([]float64, len(lo))
	if quat && len(lo)%4 == 0 {
		for q := 0; q < len(lo); q += 4 {
			sign := 1.0
			if lo[q]*hi[q]+lo[q+1]*hi[q+1]+lo[q+2]*hi[q+2]+lo[q+3]*hi[q+3] < 0 {
				sign = -1
			}
			l := 0.0
			for k := range 4 {
				out[q+k] = lo[q+k] + (sign*hi[q+k]-lo[q+k])*u
				l += out[q+k] * out[q+k]
			}
			if l = math.Sqrt(l); l > 0 {
				for k := range 4 {
					out[q+k] /= l
				}
			}
		}
		return out
	}
	for k := range out {
		out[k] = lo[k] + (hi[k]-lo[k])*u
	}
	return out
}

// sampleTimes reads the stage's animation once every prim is flattened: the union of the time codes of every time-sampled transform op and SkelAnimation attribute becomes Scene.Times, in seconds at the stage's time codes per second, and each animated prim and skeleton is evaluated at them.
func (f *flattener) sampleTimes() {
	type animPrim struct {
		pa   pendingAnim
		prim *Prim
	}
	var anims []animPrim
	var times []float64
	add := func(a *Attr) {
		if sampled(a) {
			times = append(times, a.Samples.Times...)
		}
	}
	for _, pa := range f.skelAnims {
		p := f.prims[pa.path]
		if p == nil || p.Type != "SkelAnimation" {
			f.warn("animation", pa.sk.Path, fmt.Sprintf("skel:animationSource names %s, which is not a SkelAnimation; left out", pa.path))
			continue
		}
		anims = append(anims, animPrim{pa, p})
		for _, n := range []string{"translations", "rotations", "scales", "blendShapeWeights"} {
			add(p.Attr(n))
		}
	}
	for _, px := range f.xforms {
		for _, op := range tokens(px.prim.Attr("xformOpOrder").Value()) {
			add(px.prim.Attr(strings.TrimPrefix(op, "!invert!")))
		}
	}
	slices.Sort(times)
	times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-9 })
	times = slices.DeleteFunc(times, func(t float64) bool { return math.IsNaN(t) || math.IsInf(t, 0) })
	if len(times) > maxKeys {
		f.warn("animation", "", fmt.Sprintf("%d keys; the first %d are kept", len(times), maxKeys))
		times = times[:maxKeys]
	}
	tcps := 24.0
	for _, key := range []string{"framesPerSecond", "timeCodesPerSecond"} {
		if v, ok := f.st.Meta[key]; ok && v.Kind == KindNumber && v.Num > 0 && !math.IsInf(v.Num, 0) {
			tcps = v.Num
		}
	}
	f.sc.TimeCodesPerSecond = tcps
	animated := len(times) > 1
	for _, ap := range anims {
		f.skelAnim(ap.pa.sk, ap.prim, ap.pa.path, times, animated)
	}
	if !animated {
		return
	}
	shift := 0.0
	if times[0] < 0 {
		shift = -times[0]
		f.warn("animation", "", "the stage's time codes start before 0; its keys are shifted to start at 0")
	}
	for _, t := range times {
		f.sc.Times = append(f.sc.Times, (t+shift)/tcps)
	}
	for _, px := range f.xforms {
		for _, t := range times {
			px.node.Anim = append(px.node.Anim, f.xformAt(px.prim, px.node.Path, t, true))
		}
	}
}

// skelAnim reads SkelAnimation prim p bound to sk at time codes times, keyed only when animated.
func (f *flattener) skelAnim(sk *Skeleton, p *Prim, path string, times []float64, animated bool) {
	an := &SkelAnim{Path: path, BlendShapes: tokens(p.Attr("blendShapes").Value())}
	joints := tokens(p.Attr("joints").Value())
	for _, j := range joints {
		an.Joints = append(an.Joints, slices.Index(sk.Joints, j))
	}
	if slices.Contains(an.Joints, -1) {
		f.warn("animation", path, "the animation names joints its skeleton does not have; they are left out")
	}
	tr, ro, sc := p.Attr("translations"), p.Attr("rotations"), p.Attr("scales")
	local := func(t float64) ([]polymesh.Mat4, bool) {
		tv, rv, sv := at(tr, t, false), at(ro, t, true), at(sc, t, false)
		n := len(joints)
		if len(tv) != 3*n || len(rv) != 4*n || sv != nil && len(sv) != 3*n {
			return nil, false
		}
		out := make([]polymesh.Mat4, n)
		for k := range n {
			m := polymesh.Translate([3]float64(tv[3*k:])).Mul(polymesh.Quat(rv[4*k+1], rv[4*k+2], rv[4*k+3], rv[4*k]))
			if sv != nil {
				m = m.Mul(polymesh.Scale([3]float64(sv[3*k:])))
			}
			if !m.Finite() {
				return nil, false
			}
			out[k] = m
		}
		return out, true
	}
	if len(joints) > 0 && animated && (sampled(tr) || sampled(ro) || sampled(sc)) {
		for _, t := range times {
			l, ok := local(t)
			if !ok {
				f.warn("animation", path, "the joint transforms do not give one translation, rotation and scale per joint; the joints are left at rest")
				an.Local = nil
				break
			}
			an.Local = append(an.Local, l)
		}
	} else if len(joints) > 0 {
		// An unanimated pose replaces the rest transforms of the joints it names.
		if l, ok := local(0); ok {
			for k, j := range an.Joints {
				if j >= 0 {
					sk.Rest[j] = l[k]
				}
			}
		}
	}
	if w := p.Attr("blendShapeWeights"); w != nil && len(an.BlendShapes) > 0 {
		n := len(an.BlendShapes)
		if v := w.Value().Floats(); len(v) == n {
			an.Default = v
		}
		if animated && sampled(w) {
			for _, t := range times {
				v := at(w, t, false)
				if len(v) != n {
					f.warn("animation", path, "blendShapeWeights do not give one weight per blend shape; the weights are left out")
					an.Weights = nil
					break
				}
				an.Weights = append(an.Weights, v)
			}
		}
	}
	sk.Anim = an
}
