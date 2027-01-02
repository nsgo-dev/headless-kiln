package scenesculpt

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// SculptRepeatVec is a repeat's offset or rot: Vec, the last copy's value, which copy j reaches t of, or Keys, [t, [x, y, z]] pairs at increasing t in [0, 1] interpolated linearly by the copy's t and held beyond the first and last key. Set is whether the file gives it.
type SculptRepeatVec struct {
	Vec  [3]float64
	Keys []SculptRepeatVecKey
	Set  bool
}

// SculptRepeatVecKey is one [t, [x, y, z]] key of a SculptRepeatVec.
type SculptRepeatVecKey struct {
	T float64
	V [3]float64
}

// UnmarshalYAML reads [x, y, z] or a list of [t, [x, y, z]] keys; any other shape is a type error on its line.
func (v *SculptRepeatVec) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: must be [x, y, z] or a list of [t, [x, y, z]] keys", n.Line)}}
	if n.Kind != yaml.SequenceNode {
		return bad
	}
	if len(n.Content) > 0 && yamlDeref(n.Content[0]).Kind == yaml.SequenceNode {
		keys := make([]SculptRepeatVecKey, len(n.Content))
		for i, item := range n.Content {
			item = yamlDeref(item)
			if item.Kind != yaml.SequenceNode || len(item.Content) != 2 || item.Content[0].Decode(&keys[i].T) != nil || item.Content[1].Decode(&keys[i].V) != nil {
				return bad
			}
		}
		*v = SculptRepeatVec{Keys: keys, Set: true}
		return nil
	}
	var vec [3]float64
	if n.Decode(&vec) != nil {
		return bad
	}
	*v = SculptRepeatVec{Vec: vec, Set: true}
	return nil
}

// SculptRepeatColor is a repeat's color: Hex, the '#rrggbb' the last copy fades to, or Keys, [t, '#rrggbb'] pairs whose colour each copy takes at its t, mixed linearly in linear space between keys and held beyond the first and last.
type SculptRepeatColor struct {
	Hex  string
	Keys []SculptRepeatColorKey
}

// SculptRepeatColorKey is one [t, '#rrggbb'] key of a SculptRepeatColor.
type SculptRepeatColorKey struct {
	T   float64
	Hex string
}

// UnmarshalYAML reads '#rrggbb' or a list of [t, '#rrggbb'] keys.
func (c *SculptRepeatColor) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: must be '#rrggbb' or a list of [t, '#rrggbb'] keys", n.Line)}}
	switch n.Kind {
	case yaml.ScalarNode:
		*c = SculptRepeatColor{Hex: n.Value}
		return nil
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			return bad
		}
		keys := make([]SculptRepeatColorKey, len(n.Content))
		for i, item := range n.Content {
			item = yamlDeref(item)
			if item.Kind != yaml.SequenceNode || len(item.Content) != 2 || item.Content[0].Decode(&keys[i].T) != nil || yamlDeref(item.Content[1]).Kind != yaml.ScalarNode {
				return bad
			}
			keys[i].Hex = yamlDeref(item.Content[1]).Value
		}
		*c = SculptRepeatColor{Keys: keys}
		return nil
	}
	return bad
}

// set reports whether the colour is given.
func (c *SculptRepeatColor) Set() bool { return strings.TrimSpace(c.Hex) != "" || c.Keys != nil }

// SculptRepeatAlong is the curve a repeat places its copies along: Name, a tube primitive's name, whose centre line it follows, or Points, a centre line of its own through these points.
type SculptRepeatAlong struct {
	Name   string
	Points [][3]float64
}

// UnmarshalYAML reads a tube's name or a list of [x, y, z] points.
func (a *SculptRepeatAlong) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: along must be a tube's name or a list of [x, y, z] points", n.Line)}}
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag != "!!str" {
			return bad
		}
		*a = SculptRepeatAlong{Name: n.Value}
		return nil
	case yaml.SequenceNode:
		var pts [][3]float64
		if n.Decode(&pts) != nil {
			return bad
		}
		*a = SculptRepeatAlong{Points: pts}
		return nil
	}
	return bad
}

// SculptRepeatAlternate changes every Every-th copy of a repeat, starting at copy First: its Offset and Rot are added to the copy's own after them, its Scale multiplies the copy's, and its Color replaces the copy's colour.
type SculptRepeatAlternate struct {
	Every  *int       `yaml:"every"`
	First  *int       `yaml:"first"`
	Offset [3]float64 `yaml:"offset"`
	Rot    [3]float64 `yaml:"rot"`
	Scale  *float64   `yaml:"scale"`
	Color  string     `yaml:"color"`
}

func yamlDeref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// checkRepeatKeys validates keys' t at field: finite, within [0, 1] and increasing.
func checkRepeatKeys(field string, n int, t func(k int) float64) error {
	for k := range n {
		f := SubPath(field, k)
		if err := CheckFinite(f, t(k)); err != nil {
			return err
		}
		if t(k) < 0 || t(k) > 1 {
			return SculptFieldErrFix(f, "give each key's t as the copy's place in the row, from 0 at the first copy to 1 at the last", "key t must be between 0 and 1, got %v", t(k))
		}
		if k > 0 && t(k) <= t(k-1) {
			return SculptFieldErrFix(f, "list the keys in increasing t, each t once", "key t %v does not come after the previous key's %v", t(k), t(k-1))
		}
	}
	return nil
}

// keySpan is where t falls among n increasing keys: between key s and s+1 at fraction u, or at one end key (u 0).
func keySpan(n int, key func(k int) float64, t float64) (s int, u float64) {
	switch {
	case n == 1 || t <= key(0):
		return 0, 0
	case t >= key(n-1):
		return n - 1, 0
	}
	for s+1 < n-1 && t >= key(s+1) {
		s++
	}
	return s, (t - key(s)) / (key(s+1) - key(s))
}

// at is the vector at copy t: t·Vec, or the keys interpolated linearly.
func (v *SculptRepeatVec) At(t float64) [3]float64 {
	if v.Keys == nil {
		return Scale3(v.Vec, t)
	}
	s, u := keySpan(len(v.Keys), func(k int) float64 { return v.Keys[k].T }, t)
	if u == 0 {
		return v.Keys[s].V
	}
	a, b := v.Keys[s].V, v.Keys[s+1].V
	return [3]float64{a[0] + (b[0]-a[0])*u, a[1] + (b[1]-a[1])*u, a[2] + (b[2]-a[2])*u}
}

// repeatScaleAt is the copy's scale at t: lerp(1, Num, t), or the keys interpolated linearly.
func repeatScaleAt(c *SculptCurve, t float64) float64 {
	if !c.Set {
		return 1
	}
	if c.Keys == nil {
		return (1 - t) + t*c.Num
	}
	s, u := keySpan(len(c.Keys), func(k int) float64 { return c.Keys[k][0] }, t)
	if u == 0 {
		return c.Keys[s][1]
	}
	return c.Keys[s][1] + (c.Keys[s+1][1]-c.Keys[s][1])*u
}

// repeatColorKeys are a repeat's colour keys, parsed into linear colours.
type repeatColorKeys struct {
	t []float64
	c []math3d.Vec4
}

// at is the linear colour at copy t.
func (k *repeatColorKeys) At(t float64) math3d.Vec4 {
	s, u := keySpan(len(k.t), func(i int) float64 { return k.t[i] }, t)
	if u == 0 {
		return k.c[s]
	}
	a, b := k.c[s], k.c[s+1]
	l := func(x, y float32) float32 { return float32((1-u)*float64(x) + u*float64(y)) }
	return math3d.Vec4{X: l(a.X, b.X), Y: l(a.Y, b.Y), Z: l(a.Z, b.Z), W: 1}
}

// alongCurve is a centre line a repeat places its copies along, parametrised by arc length: the centripetal Catmull-Rom spline through its points, as a tube's, tabulated finely enough to find a point by its fraction of the length and to carry a rotation-minimising frame along it.
type alongCurve struct {
	spans  []alongSpan
	closed bool
	// cum is the arc length at each table sample, spanOf and uOf the span and parameter it lies at, and normal the rotation-minimising normal carried there from the first sample.
	cum    []float64
	spanOf []int
	uOf    []float64
	pos    [][3]float64
	tan    [][3]float64
	normal [][3]float64
	// seam is the angle the frame comes back turned by around a closed curve, spread along its length so the frame closes.
	seam float64
}

type alongSpan struct{ p0, p1, m0, m1 [3]float64 }

// alongTableSteps is the number of table samples per span.
const alongTableSteps = 128

// newAlongCurve builds the curve through pts, closing it back to the first point when closed.
func NewAlongCurve(pts [][3]float64, closed bool) *alongCurve {
	n := len(pts)
	spans := n - 1
	if closed {
		spans = n
	}
	ctrl := func(k int) [3]float64 {
		if closed {
			return pts[((k%n)+n)%n]
		}
		switch {
		case k < 0:
			return scenecore3.Sub3(Scale3(pts[0], 2), pts[1])
		case k >= n:
			return scenecore3.Sub3(Scale3(pts[n-1], 2), pts[n-2])
		}
		return pts[k]
	}
	c := &alongCurve{spans: make([]alongSpan, spans), closed: closed}
	for s := range spans {
		p0, p1, p2, p3 := ctrl(s-1), ctrl(s), ctrl(s+1), ctrl(s+2)
		t01, t12, t23 := math.Sqrt(Dist3(p0, p1)), math.Sqrt(Dist3(p1, p2)), math.Sqrt(Dist3(p2, p3))
		var m1, m2 [3]float64
		for k := range 3 {
			m1[k] = t12 * ((p1[k]-p0[k])/t01 - (p2[k]-p0[k])/(t01+t12) + (p2[k]-p1[k])/t12)
			m2[k] = t12 * ((p2[k]-p1[k])/t12 - (p3[k]-p1[k])/(t12+t23) + (p3[k]-p2[k])/t23)
		}
		c.spans[s] = alongSpan{p1, p2, m1, m2}
	}
	for s := range spans {
		for k := range alongTableSteps + 1 {
			if k == 0 && s > 0 {
				continue
			}
			u := float64(k) / alongTableSteps
			p, t := c.Eval(s, u)
			if len(c.pos) > 0 {
				c.cum = append(c.cum, c.cum[len(c.cum)-1]+Dist3(c.pos[len(c.pos)-1], p))
			} else {
				c.cum = append(c.cum, 0)
			}
			c.spanOf, c.uOf, c.pos, c.tan = append(c.spanOf, s), append(c.uOf, u), append(c.pos, p), append(c.tan, t)
		}
	}
	c.normal = make([][3]float64, len(c.pos))
	c.normal[0] = Unit3(scenecore3.Cross3(c.tan[0], defaultTubeUp(c.tan[0])))
	for k := 1; k < len(c.pos); k++ {
		c.normal[k] = rmfStep(c.pos[k-1], c.pos[k], c.tan[k-1], c.tan[k], c.normal[k-1])
	}
	if closed {
		last := c.normal[len(c.normal)-1]
		c.seam = math.Atan2(scenecore3.Dot3(scenecore3.Cross3(last, c.normal[0]), c.tan[0]), scenecore3.Dot3(last, c.normal[0]))
	}
	return c
}

// eval is the position and unit tangent of span s at u.
func (c *alongCurve) Eval(s int, u float64) (pos, tan [3]float64) {
	h := &c.spans[s]
	u2, u3 := u*u, u*u*u
	h00, h10, h01, h11 := 2*u3-3*u2+1, u3-2*u2+u, -2*u3+3*u2, u3-u2
	d00, d10, d01, d11 := 6*u2-6*u, 3*u2-4*u+1, -6*u2+6*u, 3*u2-2*u
	for k := range 3 {
		pos[k] = h00*h.p0[k] + h10*h.m0[k] + h01*h.p1[k] + h11*h.m1[k]
		tan[k] = d00*h.p0[k] + d10*h.m0[k] + d01*h.p1[k] + d11*h.m1[k]
	}
	if l := Norm3(tan); l > 1e-15 {
		return pos, Scale3(tan, 1/l)
	}
	return pos, Unit3(scenecore3.Sub3(h.p1, h.p0))
}

// length is the curve's arc length.
func (c *alongCurve) InternalLength() float64 { return c.cum[len(c.cum)-1] }

// frameAt is the point at fraction f of the curve's length and the rotation-minimising frame there as a rotation matrix whose columns are the tangent, the normal and their cross product.
func (c *alongCurve) FrameAt(f float64) (pos [3]float64, fr [3][3]float64) {
	total := c.InternalLength()
	target := ClampF64(f, 0, 1) * total
	// k is the last table sample at or before the target.
	lo, hi := 0, len(c.cum)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if c.cum[mid] <= target {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	k := lo
	var tan, normal [3]float64
	if k == len(c.cum)-1 {
		pos, tan, normal = c.pos[k], c.tan[k], c.normal[k]
	} else {
		w := 0.0
		if d := c.cum[k+1] - c.cum[k]; d > 0 {
			w = (target - c.cum[k]) / d
		}
		s, u := c.spanOf[k], c.uOf[k]
		u1 := c.uOf[k+1]
		if c.spanOf[k+1] != s {
			u1 = 1
		}
		pos, tan = c.Eval(s, u+(u1-u)*w)
		normal = rmfStep(c.pos[k], pos, c.tan[k], tan, c.normal[k])
	}
	if c.closed && total > 0 {
		normal = RotateAboutAxis(normal, tan, c.seam*target/total)
	}
	normal = Unit3(scenecore3.Sub3(normal, Scale3(tan, scenecore3.Dot3(normal, tan))))
	b := scenecore3.Cross3(tan, normal)
	for r := range 3 {
		fr[r] = [3]float64{tan[r], normal[r], b[r]}
	}
	return pos, fr
}

// compileRepeat validates primitive i's repeat (p, with its tube points generated already, frame its frame's transform) and returns the transform of each copy j, from the authored primitive to the copy in frame coordinates. x places a tube that along names.
func compileRepeat(x *expandContext, i int, p *SculptPrimitive, frame *RepeatXform) (func(j int) *RepeatXform, error) {
	r := p.Repeat
	field := func(parts ...any) string { return SubPath(loaderr.Path("primitives", i, "repeat"), parts...) }
	for _, v := range []struct {
		key string
		v   *SculptRepeatVec
	}{{"offset", &r.Offset}, {"rot", &r.Rot}} {
		if v.v.Keys == nil {
			if err := CheckFinite(field(v.key), v.v.Vec[:]...); err != nil {
				return nil, err
			}
			continue
		}
		if err := checkRepeatKeys(field(v.key), len(v.v.Keys), func(k int) float64 { return v.v.Keys[k].T }); err != nil {
			return nil, err
		}
		for k, key := range v.v.Keys {
			if err := CheckFinite(field(v.key, k), key.V[:]...); err != nil {
				return nil, err
			}
		}
	}
	if r.Scale.Set {
		if r.Scale.Keys == nil {
			if err := CheckFinite(field("scale"), r.Scale.Num); err != nil {
				return nil, err
			}
			if r.Scale.Num <= 0 {
				return nil, SculptFieldErr(field("scale"), "must be positive, got %v", r.Scale.Num)
			}
		} else {
			if err := checkRepeatKeys(field("scale"), len(r.Scale.Keys), func(k int) float64 { return r.Scale.Keys[k][0] }); err != nil {
				return nil, err
			}
			for k, key := range r.Scale.Keys {
				if err := CheckFinite(field("scale", k), key[1]); err != nil {
					return nil, err
				}
				if key[1] <= 0 {
					return nil, SculptFieldErr(field("scale", k), "a copy's scale must be positive, got %v", key[1])
				}
			}
		}
	}
	pivot := repeatPivot(p)
	if r.Pivot != nil {
		if r.Along != nil {
			return nil, SculptFieldErrFix(field("pivot"), "drop pivot: each copy turns and scales about its own point on the curve", "a repeat along a curve turns and scales each copy about its point on the curve, so it takes no pivot")
		}
		if err := CheckFinite(field("pivot"), r.Pivot[:]...); err != nil {
			return nil, err
		}
		pivot = *r.Pivot
	}
	ease := strings.ToLower(strings.TrimSpace(r.Ease))
	switch ease {
	case "":
		ease = "linear"
	case "linear", "in", "out", "inout":
	default:
		return nil, SculptFieldErr(field("ease"), "unknown ease %q (want linear, in, out or inOut)", r.Ease)
	}
	var fade *math3d.Vec4
	var colorKeys *repeatColorKeys
	switch {
	case r.Color.Keys != nil:
		if err := checkRepeatKeys(field("color"), len(r.Color.Keys), func(k int) float64 { return r.Color.Keys[k].T }); err != nil {
			return nil, err
		}
		colorKeys = &repeatColorKeys{}
		for k, key := range r.Color.Keys {
			c, err := ParseSculptColor(field("color", k), key.Hex)
			if err != nil {
				return nil, err
			}
			colorKeys.t, colorKeys.c = append(colorKeys.t, key.T), append(colorKeys.c, c)
		}
	case strings.TrimSpace(r.Color.Hex) != "":
		c, err := ParseSculptColor(field("color"), r.Color.Hex)
		if err != nil {
			return nil, err
		}
		fade = &c
	}

	// The curve and where on it the copies go.
	var curve *alongCurve
	from, to := 0.0, 1.0
	tangent := false
	if r.Along == nil {
		for _, k := range []struct {
			key string
			set bool
		}{{"t", r.T != nil}, {"align", r.Align != ""}, {"closed", r.Closed != nil}} {
			if k.set {
				return nil, SculptFieldErrFix(field(k.key), "add along, the curve the copies follow, or drop "+k.key, "%s places copies along a curve, so it needs along", k.key)
			}
		}
	} else {
		var err error
		if curve, err = repeatAlongCurve(x, i, r, frame); err != nil {
			return nil, err
		}
		switch strings.ToLower(strings.TrimSpace(r.Align)) {
		case "", "tangent":
			tangent = true
		case "none":
		default:
			return nil, SculptFieldErr(field("align"), "unknown align %q (want tangent or none)", r.Align)
		}
		if r.T != nil {
			if err := CheckFinite(field("t"), r.T[:]...); err != nil {
				return nil, err
			}
			for k, v := range r.T {
				if v < 0 || v > 1 {
					return nil, SculptFieldErrFix(field("t", k), "give t as fractions of the curve's length, from 0 at its first point to 1 at its end", "must be between 0 and 1, got %v", v)
				}
			}
			if r.T[0] == r.T[1] {
				return nil, SculptFieldErrFix(field("t"), "give two different fractions of the curve's length", "the copies' range [%v, %v] is empty", r.T[0], r.T[1])
			}
			from, to = r.T[0], r.T[1]
		}
	}

	// alt is the alternate's change, applying to copies first, first+every, ...
	alt := r.Alternate
	every, first := 0, 0
	var altColor *math3d.Vec4
	var altRot [3][3]float64
	altScale := 1.0
	if alt != nil {
		af := func(key string) string { return field("alternate", key) }
		every = 2
		if alt.Every != nil {
			every = *alt.Every
		}
		if every < 2 || every > r.Count {
			return nil, SculptFieldErrFix(af("every"), fmt.Sprintf("set every between 2 and the count, %d", r.Count), "alternate changes every n-th copy, n from 2 to the repeat's count of %d, got %d", r.Count, every)
		}
		first = every - 1
		if alt.First != nil {
			first = *alt.First
			if first < 0 || first >= r.Count {
				return nil, SculptFieldErr(af("first"), "must be a copy's index, from 0 to %d, got %d", r.Count-1, first)
			}
		}
		if err := CheckFinite(af("offset"), alt.Offset[:]...); err != nil {
			return nil, err
		}
		if err := CheckFinite(af("rot"), alt.Rot[:]...); err != nil {
			return nil, err
		}
		altRot = SculptRotation(alt.Rot)
		if alt.Scale != nil {
			if err := CheckFinite(af("scale"), *alt.Scale); err != nil {
				return nil, err
			}
			if *alt.Scale <= 0 {
				return nil, SculptFieldErr(af("scale"), "must be positive, got %v", *alt.Scale)
			}
			altScale = *alt.Scale
		}
		if strings.TrimSpace(alt.Color) != "" {
			c, err := ParseSculptColor(af("color"), alt.Color)
			if err != nil {
				return nil, err
			}
			altColor = &c
		}
	}

	jit, err := compileJitter(field, x.doc, i, p)
	if err != nil {
		return nil, err
	}
	// A repeat written with end values only keeps its original arithmetic, so its copies stay bit for bit what they were.
	simple := curve == nil && alt == nil && jit == nil && r.Offset.Keys == nil && r.Rot.Keys == nil && r.Scale.Keys == nil && colorKeys == nil && r.At == nil
	scale := 1.0
	if r.Scale.Set {
		scale = r.Scale.Num
	}
	n := r.Count
	// On a closed curve whose range is the whole loop the copies are spaced by 1/count, so the last does not land on the first.
	loop := curve != nil && curve.closed && math.Abs(to-from) == 1
	arc := func(j int) float64 {
		u := float64(j) / float64(n-1)
		if loop {
			u = float64(j) / float64(n)
		}
		return from + (to-from)*sculptEase(ease, u)
	}
	var f0 [3][3]float64
	if curve != nil {
		// The primitive is written about the origin, which each copy's point on the curve carries.
		_, f0 = curve.FrameAt(arc(0))
		pivot = [3]float64{}
	}
	if r.At != nil && r.Pivot == nil {
		pivot = [3]float64{}
	}
	return func(j int) *RepeatXform {
		// Every copy is computed in float64 from its own index, never from the copy before it, so copy j is the same whatever the count of copies before it adds up to.
		t := sculptEase(ease, float64(j)/float64(max(n-1, 1)))
		if simple {
			xf := &RepeatXform{T: t, mix: t, Geom: t != 0, S: (1 - t) + t*scale, pivot: pivot, Off: Scale3(r.Offset.Vec, t), Fade: fade}
			if rot := Scale3(r.Rot.Vec, t); rot != [3]float64{} {
				xf.Rotated, xf.R = true, SculptRotation(rot)
			}
			return xf
		}
		xf := &RepeatXform{T: t, mix: t, S: repeatScaleAt(&r.Scale, t), pivot: pivot, Off: r.Offset.At(t), Fade: fade}
		if rot := r.Rot.At(t); rot != [3]float64{} {
			xf.Rotated, xf.R = true, SculptRotation(rot)
		}
		if colorKeys != nil {
			c := colorKeys.At(t)
			xf.Fade, xf.mix = &c, 1
		}
		if alt != nil && j >= first && (j-first)%every == 0 {
			xf.S *= altScale
			xf.Off = [3]float64{xf.Off[0] + alt.Offset[0], xf.Off[1] + alt.Offset[1], xf.Off[2] + alt.Offset[2]}
			if alt.Rot != [3]float64{} {
				if xf.Rotated {
					xf.R = MulMat3(altRot, xf.R)
				} else {
					xf.Rotated, xf.R = true, altRot
				}
			}
			if altColor != nil {
				xf.Fade, xf.mix = altColor, 1
			}
		}
		if jit != nil {
			jit.Apply(xf, j)
		}
		if curve != nil {
			// The copy is the primitive as written about the origin, carried to its point on the curve and turned with the curve's frame from the first copy's point when it aligns to the tangent; its offset and rot are in the first copy's frame and turn with it.
			s := arc(j)
			pj, fj := curve.FrameAt(s)
			if tangent && s != arc(0) {
				rf := MulMat3(fj, transpose3(f0))
				if xf.Rotated {
					xf.R = MulMat3(rf, xf.R)
				} else {
					xf.Rotated, xf.R = true, rf
				}
				xf.Off = RotateAbout(rf, [3]float64{}, xf.Off)
			}
			xf.Off = [3]float64{xf.Off[0] + pj[0], xf.Off[1] + pj[1], xf.Off[2] + pj[2]}
		}
		if r.At != nil {
			q := r.At[j]
			xf.Off = [3]float64{xf.Off[0] + q[0], xf.Off[1] + q[1], xf.Off[2] + q[2]}
			if len(q) == 4 {
				xf.S *= q[3]
			}
		}
		xf.Geom = xf.S != 1 || xf.Rotated || xf.Off != [3]float64{}
		return xf
	}, nil
}

// repeatAlongCurve is the curve primitive i's repeat follows, in the coordinates of the primitive's frame (whose transform is frame): its own points, or the centre line of the tube along names, as that tube's rot and frame place it.
func repeatAlongCurve(x *expandContext, i int, r *SculptRepeat, frame *RepeatXform) (*alongCurve, error) {
	field := func(parts ...any) string { return SubPath(loaderr.Path("primitives", i, "repeat"), parts...) }
	if name := strings.TrimSpace(r.Along.Name); name != "" || r.Along.Points == nil {
		if r.Closed != nil {
			return nil, SculptFieldErrFix(field("closed"), "drop closed: the tube's own closed says", "along follows tube %q, which is closed or open by its own closed", name)
		}
		pts, closed, err := x.tubeLine(field("along"), name, ", or list the curve's points")
		if err != nil {
			return nil, err
		}
		if frame != nil {
			for j := range pts {
				pts[j] = frame.unpoint(pts[j])
			}
		}
		return NewAlongCurve(pts, closed), nil
	}
	closed := r.Closed != nil && *r.Closed
	if err := checkAlongPoints(field("along"), r.Along.Points, closed); err != nil {
		return nil, err
	}
	pts := r.Along.Points
	return NewAlongCurve(pts, closed), nil
}

// tubeLine is the centre line of the tube name names, in sculpt space, and whether it is closed; field is where it is named, and or ends a fix with what may stand there instead of a tube.
func (x *expandContext) tubeLine(field, name, or string) ([][3]float64, bool, error) {
	k := -1
	for c := range x.doc.Primitives {
		if x.doc.Primitives[c].Name == name {
			k = c
			break
		}
	}
	switch {
	case k < 0:
		return nil, false, SculptFieldErrFix(field, "name a tube by its name key"+or, "no primitive is named %q", name)
	case strings.ToLower(strings.TrimSpace(x.doc.Primitives[k].Shape)) != "tube":
		return nil, false, SculptFieldErrFix(field, "name a tube"+or, "primitives[%d] named %q is a %s, not a tube", k, name, x.doc.Primitives[k].Shape)
	case x.doc.Primitives[k].Repeat != nil:
		return nil, false, SculptFieldErrFix(field, "name a tube without repeat"+or, "tube %q repeats, so it has no one centre line to follow", name)
	}
	tube := x.doc.Primitives[k]
	snaps := tube.Snap != nil && !tube.Snap.Off
	for _, q := range tube.Points {
		snaps = snaps || (q.Snap != nil && !q.Snap.Off)
	}
	if snaps {
		return nil, false, SculptFieldErrFix(field, "name a tube that does not snap"+or, "tube %q snaps, which moves its centre line after what runs along it is laid out", name)
	}
	if err := ResolveTubeParams(loaderr.Path("primitives", k), &tube, x.profiles); err != nil {
		return nil, false, err
	}
	tube.pointFrames = x.pointFrames[k]
	pts, err := tubeWorldPoints(k, &tube, x.frameOf)
	if err != nil {
		return nil, false, err
	}
	if err := checkAlongPoints(loaderr.Path("primitives", k, "points"), pts, tube.Closed); err != nil {
		return nil, false, err
	}
	return pts, tube.Closed, nil
}

// tubeCurve is the centre line of the tube name names as a curve, in sculpt space.
func (x *expandContext) tubeCurve(field, name string) (*alongCurve, error) {
	pts, closed, err := x.tubeLine(field, name, "")
	if err != nil {
		return nil, err
	}
	return NewAlongCurve(pts, closed), nil
}

// tubeWorldPoints is tube k's centre-line points in sculpt space, turned by its rot about their centroid and placed by its frame, or each by its own frame, before any snap.
func tubeWorldPoints(k int, tube *SculptPrimitive, frameOf func(i int, p *SculptPrimitive) (*RepeatXform, error)) ([][3]float64, error) {
	pts := make([][3]float64, len(tube.Points))
	for j, q := range tube.Points {
		pts[j] = q.Pos
	}
	if tube.Rot != [3]float64{} {
		rot := SculptRotation(tube.Rot)
		c := repeatPivot(tube)
		for j := range pts {
			pts[j] = RotateAbout(rot, c, pts[j])
		}
	}
	fr, err := frameOf(k, tube)
	if err != nil {
		return nil, err
	}
	if fr != nil {
		for j := range pts {
			pts[j] = fr.Point(pts[j])
		}
	}
	tube.placeOwnFramePoints(pts)
	return pts, nil
}

// checkAlongPoints checks a curve's points at field: 2 to SculptTubeMaxPoints of them (3 for a closed curve), finite, and consecutive ones apart.
func checkAlongPoints(field string, pts [][3]float64, closed bool) error {
	if len(pts) < 2 || len(pts) > SculptTubeMaxPoints {
		return SculptFieldErr(field, "a curve needs 2 to %d points, got %d", SculptTubeMaxPoints, len(pts))
	}
	if closed && len(pts) < 3 {
		return SculptFieldErr(field, "a closed curve needs at least 3 points, got %d", len(pts))
	}
	for j, q := range pts {
		if err := CheckFinite(SubPath(field, j), q[:]...); err != nil {
			return err
		}
		if j > 0 && Dist3(q, pts[j-1]) < sculptTubeMinGap {
			return SculptFieldErr(SubPath(field, j), "is within %g m of the point before it; consecutive points must be apart for the curve to have a direction", sculptTubeMinGap)
		}
	}
	if closed && Dist3(pts[len(pts)-1], pts[0]) < sculptTubeMinGap {
		return SculptFieldErr(SubPath(field, len(pts)-1), "is within %g m of the first point; a closed curve joins its last point back to the first, so drop the repeated last point", sculptTubeMinGap)
	}
	return nil
}
