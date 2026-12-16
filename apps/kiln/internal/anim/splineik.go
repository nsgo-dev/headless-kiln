package anim

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Modes of a Spline IK constraint, Blender's chain fitting and Y and XZ scale modes.
const (
	SplineIKFitChain        = "chain"
	SplineIKFitCurve        = "curve"
	SplineIKYScaleNone      = "none"
	SplineIKYScaleFit       = "fit"
	SplineIKYScaleOriginal  = "bone-original"
	SplineIKXZScaleNone     = "none"
	SplineIKXZScaleOriginal = "bone-original"
	SplineIKXZScaleInverse  = "inverse"
	SplineIKXZScaleVolume   = "volume-preserve"
	// splineIKSegments is how finely a curve is evaluated per span when its file does not say, so the chain follows the spline rather than its chords.
	splineIKSegments = 64
	// splineIKFitSteps bisects the chain scale that ends the chain on the curve's end, to well below float32 precision.
	splineIKFitSteps = 64
)

// SplineIKOptions configures ApplySplineIK, one Blender Spline IK constraint baked into a clip.
type SplineIKOptions struct {
	// Clip names the clip to write into (default the first); NewClip instead creates a clip of Frames samples at FPS from the rest pose.
	Clip    string
	NewClip string
	Frames  int
	// FPS adds samples at this rate to the clip's key times; 0 samples at key times only.
	FPS int
	// Tip is the bone owning the constraint, whose tail ends the chain; Count is Blender's chain count, bones from Tip towards the root, 0 running to the root joint. The tail is as IKConstraint.UseTail finds it.
	Tip   string
	Count int
	// Curve is the world-space curve in kiln curve's format, its tilt (plus twist) rolling the bones and its point radius scaling them with UseCurveRadius; spans are evaluated in 64 segments unless it sets segments.
	Curve scene.CurveMeshSpec
	// Hooks names one node per control point whose animated world position replaces the point's each sample, as Blender's hook modifiers move a curve; bezier handles move with their point. With no Curve points, the hooks make them.
	Hooks []string
	// Fit is "curve" (default) to scale the joint spacing so the chain spans the whole curve, or "chain" to keep the chain's length, running straight on past the curve's end when the curve is shorter.
	Fit string
	// Even spaces the joints equally instead of by bone length.
	Even bool
	// YScale is "fit" (default) to stretch each bone's local Y to its joint distance, "none" to keep its rest scale or "bone-original" its scale in the clip.
	YScale string
	// XZScale is "none" (default) for the rest scale, "bone-original" for the clip's, "inverse" for the inverse of the Y stretch or "volume-preserve" for its inverse square root.
	XZScale string
	// UseCurveRadius scales the bones' local X and Z by the curve radius, the mean of its head's and tail's.
	UseCurveRadius bool
	// Influence blends the result over the clip's pose (default 1), constant or keyed over time.
	Influence IKInfluence
}

// SplineIKReport summarizes ApplySplineIK.
type SplineIKReport struct {
	Clip     string   `json:"clip"`
	Created  bool     `json:"created,omitempty"`
	Duration float64  `json:"duration"`
	Frames   int      `json:"frames"`
	Tip      string   `json:"tip"`
	Bones    []string `json:"bones"`
	Fit      string   `json:"fit"`
	YScale   string   `json:"yScale"`
	XZScale  string   `json:"xzScale"`
	// ChainLength is the joint spacing before fitting, CurveLength the curve's arc length and ChainScale the factor fitting scales the spacing by, each over the solved samples.
	ChainLength float64    `json:"chainLength"`
	CurveLength [2]float64 `json:"curveLength"`
	ChainScale  [2]float64 `json:"chainScale"`
	// FramesSolved counts samples with influence above 0, PastEnd those where the chain ran straight on past the curve's end, and Degenerate those skipped because the curve or a bone had no length.
	FramesSolved int      `json:"framesSolved"`
	PastEnd      int      `json:"pastEnd,omitempty"`
	Degenerate   int      `json:"degenerate,omitempty"`
	Channels     []string `json:"channels"`
}

// ParseSplineIKInfluence reads a number or t:v,t:v keys and checks them.
func ParseSplineIKInfluence(s string) (IKInfluence, error) {
	f, err := parseIKInfluenceRule(s)
	if err != nil {
		return f, err
	}
	return f, f.normalize()
}

func (o *SplineIKOptions) normalize() error {
	if o.Tip == "" {
		return errors.New("a tip bone is required")
	}
	if o.Count < 0 || o.Count > ikMaxChain {
		return fmt.Errorf("count must be 0..%d, got %d", ikMaxChain, o.Count)
	}
	pick := func(v *string, def, field string, allowed ...string) error {
		if *v == "" {
			*v = def
		}
		if !slices.Contains(allowed, *v) {
			return fmt.Errorf("%s %q must be one of %v", field, *v, allowed)
		}
		return nil
	}
	if err := pick(&o.Fit, SplineIKFitCurve, "fit", SplineIKFitChain, SplineIKFitCurve); err != nil {
		return err
	}
	if err := pick(&o.YScale, SplineIKYScaleFit, "y-scale", SplineIKYScaleNone, SplineIKYScaleFit, SplineIKYScaleOriginal); err != nil {
		return err
	}
	if err := pick(&o.XZScale, SplineIKXZScaleNone, "xz-scale", SplineIKXZScaleNone, SplineIKXZScaleOriginal, SplineIKXZScaleInverse, SplineIKXZScaleVolume); err != nil {
		return err
	}
	if len(o.Hooks) > 0 {
		if len(o.Curve.Points) == 0 {
			o.Curve.Points = make([]scene.CurveControlPoint, len(o.Hooks))
		}
		if len(o.Curve.Points) != len(o.Hooks) {
			return fmt.Errorf("%d hooks for %d curve points; give one hook per point", len(o.Hooks), len(o.Curve.Points))
		}
	}
	if len(o.Curve.Points) < 2 {
		return fmt.Errorf("the curve needs at least 2 points, got %d", len(o.Curve.Points))
	}
	if o.Curve.Segments == 0 {
		o.Curve.Segments = splineIKSegments
	}
	return o.Influence.normalize()
}

// splineIK is the constraint bound to a document.
type splineIK struct {
	o       SplineIKOptions
	bones   []int // root first
	effNode int
	effTail v3
	hooks   []int
	restLen []float64
	restS   []v3
	rep     *SplineIKReport
}

// siCurve is an evaluated curve: a polyline with arc length, radius and tilt at each point, continuing straight along its last span past its end.
type siCurve struct {
	p          []v3
	arc        []float64
	rad, tilt  []float64
	length     float64
	end, endIn v3
}

func newSICurve(samples []scene.CurveSample) siCurve {
	var c siCurve
	for _, s := range samples {
		if n := len(c.p); n > 0 && v3len(v3sub(s.Pos, c.p[n-1])) < 1e-12 {
			continue
		}
		c.p, c.rad, c.tilt = append(c.p, s.Pos), append(c.rad, s.Radius), append(c.tilt, s.TiltDeg)
		a := 0.0
		if n := len(c.arc); n > 0 {
			a = c.arc[n-1] + v3len(v3sub(s.Pos, c.p[n-1]))
		}
		c.arc = append(c.arc, a)
	}
	n := len(c.p)
	c.length = c.arc[n-1]
	c.end = c.p[n-1]
	if n > 1 {
		c.endIn = v3scale(v3sub(c.p[n-1], c.p[n-2]), 1/(c.arc[n-1]-c.arc[n-2]))
	}
	return c
}

// seg returns the span holding arc position a, clamped to the curve.
func (c *siCurve) seg(a float64) int {
	k, _ := slices.BinarySearch(c.arc, a)
	return max(0, min(k-1, len(c.p)-2))
}

// lerp interpolates vals at arc position a, holding the ends.
func (c *siCurve) lerp(vals []float64, a float64) float64 {
	if a <= 0 {
		return vals[0]
	}
	if a >= c.length {
		return vals[len(vals)-1]
	}
	k := c.seg(a)
	u := (a - c.arc[k]) / (c.arc[k+1] - c.arc[k])
	return vals[k] + (vals[k+1]-vals[k])*u
}

// next returns the first point after arc position from, the joint j, that lies r from j, with its arc position; past the end the curve runs straight on along its last span.
func (c *siCurve) next(j v3, from, r float64) (v3, float64) {
	// sphere returns the larger u at which p + u*d is r from j, p lying inside the sphere.
	sphere := func(p, d v3) float64 {
		f := v3sub(p, j)
		a, b, cc := v3dot(d, d), 2*v3dot(f, d), v3dot(f, f)-r*r
		return (-b + math.Sqrt(max(b*b-4*a*cc, 0))) / (2 * a)
	}
	if from < c.length {
		k := c.seg(from)
		p, a := j, from
		for ; k+1 < len(c.p); k++ {
			q := c.p[k+1]
			if v3len(v3sub(q, j)) >= r {
				d := v3sub(q, p)
				u := sphere(p, d)
				return v3add(p, v3scale(d, u)), a + u*v3len(d)
			}
			p, a = q, c.arc[k+1]
		}
	}
	if c.endIn == (v3{}) {
		return c.end, c.length
	}
	p := v3add(c.end, v3scale(c.endIn, max(from-c.length, 0)))
	u := sphere(p, c.endIn)
	return v3add(p, v3scale(c.endIn, u)), max(from, c.length) + u
}

// joints walks the curve from its start, each joint the given spacing times scale from the one before.
func (c *siCurve) joints(spacing []float64, scale float64) ([]v3, []float64) {
	js, as := []v3{c.p[0]}, []float64{0}
	for _, d := range spacing {
		j, a := c.next(js[len(js)-1], as[len(as)-1], d*scale)
		js, as = append(js, j), append(as, a)
	}
	return js, as
}

// quatFromTo64 is the shortest rotation taking unit vector a to unit vector b.
func quatFromTo64(a, b v3) quat64 {
	d := v3dot(a, b)
	if d < -1+1e-12 {
		perp := v3cross(a, v3{1, 0, 0})
		if v3len(perp) < 1e-6 {
			perp = v3cross(a, v3{0, 1, 0})
		}
		return quatAxisAngle64(v3scale(perp, 1/v3len(perp)), math.Pi)
	}
	c := v3cross(a, b)
	return quat64{c[0], c[1], c[2], 1 + d}.norm()
}

// affineInv64 inverts a column-major affine matrix; a singular one inverts to identity.
func affineInv64(m [16]float64) [16]float64 {
	inv, ok := m3inv(m3of(m))
	if !ok {
		return trsMatrix(v3{}, quat64{w: 1}, v3{1, 1, 1})
	}
	t := m3vec(inv, v3{-m[12], -m[13], -m[14]})
	var r [16]float64
	for col := range 3 {
		for row := range 3 {
			r[col*4+row] = inv[row][col]
		}
	}
	r[12], r[13], r[14], r[15] = t[0], t[1], t[2], 1
	return r
}

// segment is bone j's offset to the next joint in its own frame on pose.
func (s *splineIK) segment(pose *drvPose, j int, rest bool) v3 {
	tr := pose.t
	if rest {
		tr = pose.restT
	}
	if j+1 < len(s.bones) {
		return tr[s.bones[j+1]]
	}
	if s.effNode >= 0 {
		return tr[s.effNode]
	}
	return s.effTail
}

func (s *splineIK) parentWorld(pose *drvPose) [16]float64 {
	if par := pose.doc.Nodes[s.bones[0]].Parent; par >= 0 {
		return pose.worldMatrix(par)
	}
	return trsMatrix(v3{}, quat64{w: 1}, v3{1, 1, 1})
}

// curve evaluates the curve on pose, the hooks moving its points.
func (s *splineIK) curve(pose *drvPose) (siCurve, error) {
	spec := s.o.Curve
	if len(s.hooks) > 0 {
		spec.Points = slices.Clone(spec.Points)
		for i, h := range s.hooks {
			m := pose.worldMatrix(h)
			p := &spec.Points[i]
			d := v3sub(v3{m[12], m[13], m[14]}, p.Pos)
			p.Pos = v3add(p.Pos, d)
			if p.HandleIn != nil {
				h := v3add(*p.HandleIn, d)
				p.HandleIn = &h
			}
			if p.HandleOut != nil {
				h := v3add(*p.HandleOut, d)
				p.HandleOut = &h
			}
		}
	}
	samples, err := scene.SampleCurve(spec)
	if err != nil {
		return siCurve{}, err
	}
	return newSICurve(samples), nil
}

// solveFrame fits the chain to the curve on pose at time t and blends it over the pose by influence w.
func (s *splineIK) solveFrame(pose *drvPose, t, w float64) error {
	n := len(s.bones)
	cv, err := s.curve(pose)
	if err != nil {
		return fmt.Errorf("curve at %gs: %w", t, err)
	}
	type pre struct {
		r    quat64
		sc   v3
		dir  v3
		len  float64
		t, s v3
	}
	pres := make([]pre, n)
	for j, b := range s.bones {
		m := pose.worldMatrix(b)
		_, q, sc := matDecompose(m)
		g := m3vec(m3of(m), s.segment(pose, j, false))
		l := v3len(g)
		if l < 1e-9 {
			s.rep.Degenerate++
			return nil
		}
		pres[j] = pre{r: q, sc: sc, dir: v3scale(g, 1/l), len: l, t: pose.t[b], s: pose.s[b]}
	}
	if cv.length < 1e-9 {
		s.rep.Degenerate++
		return nil
	}
	spacing := make([]float64, n)
	var total float64
	for j := range n {
		spacing[j] = s.restLen[j]
		if s.o.YScale == SplineIKYScaleOriginal {
			spacing[j] = pres[j].len
		}
		total += spacing[j]
	}
	if total < 1e-9 {
		s.rep.Degenerate++
		return nil
	}
	if s.o.Even {
		for j := range spacing {
			spacing[j] = total / float64(n)
		}
	}
	scale := 1.0
	if s.o.Fit == SplineIKFitCurve {
		// Each joint uses at least its chord of arc, so this scale reaches the end or passes it.
		lo, hi := 0.0, cv.length/total
		if _, as := cv.joints(spacing, hi); as[n] > cv.length+1e-12 {
			for range splineIKFitSteps {
				mid := (lo + hi) / 2
				if _, as := cv.joints(spacing, mid); as[n] < cv.length {
					lo = mid
				} else {
					hi = mid
				}
			}
		}
		scale = hi
	}
	js, as := cv.joints(spacing, scale)

	s.rep.FramesSolved++
	if s.rep.FramesSolved == 1 {
		s.rep.ChainLength = total
		s.rep.CurveLength = [2]float64{cv.length, cv.length}
		s.rep.ChainScale = [2]float64{scale, scale}
	}
	s.rep.CurveLength = [2]float64{min(s.rep.CurveLength[0], cv.length), max(s.rep.CurveLength[1], cv.length)}
	s.rep.ChainScale = [2]float64{min(s.rep.ChainScale[0], scale), max(s.rep.ChainScale[1], scale)}
	if as[n] > cv.length+1e-9 {
		s.rep.PastEnd++
	}

	parent := s.parentWorld(pose)
	for j, b := range s.bones {
		chord := v3sub(js[j+1], js[j])
		cl := v3len(chord)
		q := pres[j].r
		if cl > 1e-12 {
			q = quatMul64(quatFromTo64(pres[j].dir, v3scale(chord, 1/cl)), q)
			tilt := (cv.lerp(cv.tilt, as[j]) + cv.lerp(cv.tilt, as[j+1])) / 2
			if tilt != 0 {
				q = quatMul64(quatAxisAngle64(v3scale(chord, 1/cl), tilt*math.Pi/180), q)
			}
		}
		rs := s.restS[j]
		var sc v3
		fac := 1.0
		switch s.o.YScale {
		case SplineIKYScaleNone:
			sc[1] = rs[1]
		case SplineIKYScaleOriginal:
			sc[1] = pres[j].sc[1]
			if rs[1] != 0 {
				fac = pres[j].sc[1] / rs[1]
			}
		default:
			fac = cl / s.restLen[j]
			sc[1] = rs[1] * fac
		}
		xz := 1.0
		switch s.o.XZScale {
		case SplineIKXZScaleInverse:
			xz = splineIKVolume(fac, 1)
		case SplineIKXZScaleVolume:
			xz = splineIKVolume(fac, 0.5)
		}
		if s.o.XZScale == SplineIKXZScaleOriginal {
			sc[0], sc[2] = pres[j].sc[0], pres[j].sc[2]
		} else {
			sc[0], sc[2] = rs[0]*xz, rs[2]*xz
		}
		if s.o.UseCurveRadius {
			r := (cv.lerp(cv.rad, as[j]) + cv.lerp(cv.rad, as[j+1])) / 2
			sc[0], sc[2] = sc[0]*r, sc[2]*r
		}
		want := trsMatrix(js[j], q, sc)
		lt, lr, ls := matDecompose(matMul64(affineInv64(parent), want))
		// Under a non-uniformly scaled parent glTF's TRS cannot hold the shear want has, so aim the bone's segment exactly along its chord, and with fit stretch it to the chord, letting only its roll and X and Z scale approximate.
		if inv, ok := m3inv(m3of(parent)); ok && cl > 1e-12 {
			off := s.segment(pose, j, false)
			v := m3vec(inv, chord)
			seg := rotateV3(lr, v3{ls[0] * off[0], ls[1] * off[1], ls[2] * off[2]})
			if sl, vl := v3len(seg), v3len(v); sl > 1e-12 && vl > 1e-12 {
				lr = quatMul64(quatFromTo64(v3scale(seg, 1/sl), v3scale(v, 1/vl)), lr).norm()
				if s.o.YScale == SplineIKYScaleFit && math.Abs(off[1]) > 1e-12 {
					if x, z := ls[0]*off[0], ls[2]*off[2]; vl*vl-x*x-z*z > 0 {
						ls[1] = math.Copysign(math.Sqrt(vl*vl-x*x-z*z)/math.Abs(off[1]), ls[1])
					}
				}
			}
		}
		if w < 1 {
			lt = v3add(pres[j].t, v3scale(v3sub(lt, pres[j].t), w))
			ls = v3add(pres[j].s, v3scale(v3sub(ls, pres[j].s), w))
			lr = quatSlerp64(pose.r[b], lr, w).norm()
		}
		pose.t[b], pose.r[b], pose.s[b] = lt, lr, ls
		// The next bone is placed under what this one became, so its head lands on its joint even where glTF's TRS drops the shear of a non-uniform parent scale.
		parent = matMul64(parent, trsMatrix(lt, lr, ls))
	}
	clear(pose.worldOK)
	return nil
}

// splineIKVolume is the X and Z scale for a Y stretch fac, its inverse raised to p, clamped as Blender does.
func splineIKVolume(fac, p float64) float64 {
	if fac == 0 {
		return 1
	}
	return min(max(math.Pow(1/math.Abs(fac), p), 1e-4), 1e5)
}

// ApplySplineIKFile reads the .glb at in, bakes the constraint o into its clip and writes the result to out atomically.
func ApplySplineIKFile(in, out string, o SplineIKOptions) (SplineIKReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return SplineIKReport{}, err
	}
	res, rep, err := ApplySplineIK(glb, o)
	if err != nil {
		return rep, err
	}
	return rep, manmWriteFileAtomic(out, res)
}

// ApplySplineIK samples a clip of glb at its key times plus o.FPS, fits the chain to the curve on each sample as Blender's Spline IK constraint does, and rewrites the chain bones' translation, rotation and scale channels; other channels, clips and data are kept.
// The chain's root head sits on the curve's start and each next joint is the first point further along the curve at its spacing from the joint before, so every head lies on the curve; each bone turns by the shortest rotation from its direction in the clip onto the chord to its next joint, then rolls about it by the curve's tilt.
func ApplySplineIK(glb []byte, o SplineIKOptions) ([]byte, SplineIKReport, error) {
	var rep SplineIKReport
	if err := o.normalize(); err != nil {
		return nil, rep, err
	}
	if o.FPS < 0 || o.FPS > MaxFPS {
		return nil, rep, fmt.Errorf("fps must be 0..%d, got %d", MaxFPS, o.FPS)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("load glb: %w", err)
	}
	ai := -1
	var src gltf.Animation
	switch {
	case o.NewClip != "":
		if o.Clip != "" {
			return nil, rep, errors.New("choose either a clip to write into or a new clip")
		}
		if findAnimationIndex(doc, o.NewClip) >= 0 {
			return nil, rep, fmt.Errorf("the model already has a clip %q; write into it with clip instead", o.NewClip)
		}
		if o.Frames < 1 || o.FPS < 1 {
			return nil, rep, errors.New("a new clip needs frames >= 1 and fps >= 1")
		}
		src.Name = o.NewClip
		rep.Created = true
	case len(doc.Animations) == 0:
		return nil, rep, errors.New("the model has no animation clip; create one with a new clip name and a frame count")
	default:
		ai = 0
		if o.Clip != "" {
			if ai = findAnimationIndex(doc, o.Clip); ai < 0 {
				return nil, rep, fmt.Errorf("the model has no clip %q (it has %v)", o.Clip, availableClipNames(doc))
			}
		}
		src = doc.Animations[ai]
	}
	rep.Clip, rep.Fit, rep.YScale, rep.XZScale = src.Name, o.Fit, o.YScale, o.XZScale

	s := splineIK{o: o, rep: &rep}
	if err := s.resolve(doc); err != nil {
		return nil, rep, err
	}
	if _, err := scene.SampleCurve(o.Curve); err != nil {
		return nil, rep, err
	}

	var times []float64
	var dur float64
	if rep.Created {
		for k := range o.Frames {
			times = append(times, float64(k)/float64(o.FPS))
		}
		dur = times[len(times)-1]
	} else {
		dur = asliceAnimDuration(src)
		for _, ch := range src.Channels {
			for _, t := range ch.Times {
				times = append(times, float64(t))
			}
		}
		if o.FPS > 0 {
			times = append(times, frameTimes(dur, o.FPS)...)
		}
		slices.Sort(times)
		times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })
		if len(times) == 0 {
			times = []float64{0}
		}
	}

	type key struct {
		node int
		path gltf.TargetPath
	}
	var driven []key
	for _, b := range s.bones {
		driven = append(driven, key{b, gltf.PathTranslation}, key{b, gltf.PathRotation}, key{b, gltf.PathScale})
	}
	values := make([][]float32, len(driven))
	pose := newDrvPose(doc)
	for _, t := range times {
		pose.reset()
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
				continue
			}
			pose.set(ch.TargetNode, ch.Path, sampleOrigChannelFlat(ch, float32(t)))
		}
		if w := o.Influence.at(t); w > 0 {
			if err := s.solveFrame(pose, t, w); err != nil {
				return nil, rep, err
			}
		}
		for i, k := range driven {
			values[i] = append(values[i], pose.get(k.node, k.path)...)
		}
	}

	clip := asliceClip{Name: src.Name}
	written := make([]bool, len(driven))
	newChannel := func(i int) asliceChannel {
		ch := asliceChannel{Node: driven[i].node, Path: string(driven[i].path), Interpolation: "LINEAR", Values: values[i], Stride: len(values[i]) / len(times)}
		for _, t := range times {
			ch.Times = append(ch.Times, float32(t))
		}
		if driven[i].path == gltf.PathRotation {
			normalizeAndUnwrapQuats(ch.Values)
		}
		written[i] = true
		return ch
	}
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if i := slices.Index(driven, key{ch.TargetNode, ch.Path}); i >= 0 {
			if !written[i] {
				clip.Channels = append(clip.Channels, newChannel(i))
			}
			continue
		}
		clip.Channels = append(clip.Channels, asliceChannel{
			Node: ch.TargetNode, Path: string(ch.Path), Interpolation: string(ch.Interpolation),
			Times: slices.Clone(ch.Times), Values: slices.Clone(ch.Values), Stride: ch.Stride,
		})
	}
	for i := range driven {
		if !written[i] {
			clip.Channels = append(clip.Channels, newChannel(i))
		}
	}
	entries := make([]asliceAnimEntry, len(doc.Animations))
	for i := range doc.Animations {
		entries[i] = asliceAnimEntry{KeepIndex: i, ExtrasFrom: -1}
	}
	if ai >= 0 {
		entries[ai] = asliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip}
	} else {
		entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clip})
	}
	out, err := asliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("repack glb: %w", err)
	}

	rep.Duration, rep.Frames = r6(dur), len(times)
	rep.ChainLength = r6(rep.ChainLength)
	for i := range 2 {
		rep.CurveLength[i], rep.ChainScale[i] = r6(rep.CurveLength[i]), r6(rep.ChainScale[i])
	}
	for _, k := range driven {
		rep.Channels = append(rep.Channels, aprpNodeDisplayName(doc, k.node)+"/"+string(k.path))
	}
	return out, rep, nil
}

// resolve binds the chain and hooks to doc and measures the chain at rest.
func (s *splineIK) resolve(doc *gltf.Document) error {
	joint := make([]bool, len(doc.Nodes))
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < len(joint) {
				joint[j] = true
			}
		}
	}
	tip, err := drvResolveNode(doc, s.o.Tip)
	if err != nil {
		return fmt.Errorf("tip: %w", err)
	}
	s.effTail, s.effNode = ikcTail(doc, tip, joint)
	for n := tip; n >= 0; n = doc.Nodes[n].Parent {
		if joint[tip] && !joint[n] {
			break
		}
		s.bones = append(s.bones, n)
		if len(s.bones) == s.o.Count || len(s.bones) == ikMaxChain {
			break
		}
	}
	slices.Reverse(s.bones)
	names := make([]string, len(s.bones))
	for i, b := range s.bones {
		if doc.Nodes[b].MatrixNotTRS {
			return fmt.Errorf("chain node %q has a matrix that is not a translation, rotation and scale", aprpNodeDisplayName(doc, b))
		}
		names[i] = aprpNodeDisplayName(doc, b)
	}
	s.rep.Tip, s.rep.Bones = aprpNodeDisplayName(doc, tip), names
	for _, h := range s.o.Hooks {
		n, err := drvResolveNode(doc, h)
		if err != nil {
			return fmt.Errorf("hook: %w", err)
		}
		for m := n; m >= 0; m = doc.Nodes[m].Parent {
			if m == s.bones[0] {
				return fmt.Errorf("hook %q is at or below the chain's root %q, so it would move with the chain", aprpNodeDisplayName(doc, n), names[0])
			}
		}
		s.hooks = append(s.hooks, n)
	}
	pose := newDrvPose(doc)
	pose.reset()
	for j, b := range s.bones {
		m := pose.worldMatrix(b)
		_, _, sc := matDecompose(m)
		l := v3len(m3vec(m3of(m), s.segment(pose, j, true)))
		if l < 1e-9 {
			return fmt.Errorf("bone %q has no length at rest", names[j])
		}
		s.restLen, s.restS = append(s.restLen, l), append(s.restS, sc)
	}
	return nil
}
