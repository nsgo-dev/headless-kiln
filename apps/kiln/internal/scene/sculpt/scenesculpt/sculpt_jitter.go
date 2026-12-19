package scenesculpt

import (
	"math"
	"strings"
)

// SculptRepeatJitter varies each copy of a repeat by its own deterministic amount: up to ± Offset metres and ± Rot radians on each axis, its scale by up to ± Scale and, for a tube or capsule, its length from its first point (a capsule's a) by up to ± Length, both as fractions. The amounts hash the document's seed, Seed, the primitive's index and the copy's, so a copy keeps its variation whatever the count, and -seed reshuffles every repeat.
type SculptRepeatJitter struct {
	Offset [3]float64 `yaml:"offset"`
	Rot    [3]float64 `yaml:"rot"`
	Scale  float64    `yaml:"scale"`
	Length float64    `yaml:"length"`
	Seed   int64      `yaml:"seed"`
}

// sculptHash is a number in [-1, 1) that depends only on its keys, by chained SplitMix64 finalisers and an exactly rounded conversion, so it is the same on every architecture.
func sculptHash(keys ...uint64) float64 {
	h := uint64(0x6a09e667f3bcc909)
	for _, k := range keys {
		h = Splitmix64(h ^ k)
	}
	return float64(h>>11)/(1<<52) - 1
}

// compiledJitter is a validated jitter: rnd(j, c) is component c of copy j's random amount in [-1, 1).
type compiledJitter struct {
	j   *SculptRepeatJitter
	key [3]uint64
}

// compileJitter validates primitive i's repeat jitter, nil when it sets none. A length jitter needs a tube or a capsule, the shapes with a length from a first point.
func compileJitter(field func(parts ...any) string, doc *SculptDoc, i int, p *SculptPrimitive) (*compiledJitter, error) {
	j := p.Repeat.Jitter
	if j == nil {
		return nil, nil
	}
	jf := func(key string) string { return field("jitter", key) }
	for _, v := range []struct {
		Key string    `json:"-" yaml:"-" xml:"-"`
		Vs  []float64 `json:"-" yaml:"-" xml:"-"`
	}{{"offset", j.Offset[:]}, {"rot", j.Rot[:]}, {"scale", []float64{j.Scale}}, {"length", []float64{j.Length}}} {
		if err := CheckFinite(jf(v.Key), v.Vs...); err != nil {
			return nil, err
		}
		for _, x := range v.Vs {
			if x < 0 {
				return nil, SculptFieldErrFix(jf(v.Key), "give the largest change either way, a positive amount", "must be non-negative, got %v", x)
			}
		}
	}
	for _, v := range []struct {
		key string
		x   float64
	}{{"scale", j.Scale}, {"length", j.Length}} {
		if v.x >= 1 {
			return nil, SculptFieldErrFix(jf(v.key), "keep it below 1, so no copy shrinks to nothing", "is a fraction of the copy's %s, got %v", v.key, v.x)
		}
	}
	if sh := strings.ToLower(strings.TrimSpace(p.Shape)); j.Length != 0 && sh != "tube" && sh != "capsule" {
		return nil, SculptFieldErrFix(jf("length"), "use scale, or put the jitter on a tube or capsule", "a %s has no length to vary", p.Shape)
	}
	return &compiledJitter{j: j, key: [3]uint64{uint64(doc.Seed), uint64(j.Seed), uint64(i)}}, nil
}

// rnd is component c of copy j's amount in [-1, 1).
func (c *compiledJitter) rnd(j, comp int) float64 {
	return sculptHash(c.key[0], c.key[1], c.key[2], uint64(j), uint64(comp))
}

// apply varies copy j's transform: its scale about the pivot, its rotation after the repeat's own and its offset, in the frame the alternate's changes are made in.
func (c *compiledJitter) Apply(xf *RepeatXform, j int) {
	jt := c.j
	if jt.Scale != 0 {
		xf.S *= 1 + jt.Scale*c.rnd(j, 6)
	}
	for k := range 3 {
		xf.Off[k] += jt.Offset[k] * c.rnd(j, k)
	}
	if jt.Rot != [3]float64{} {
		r := SculptRotation([3]float64{jt.Rot[0] * c.rnd(j, 3), jt.Rot[1] * c.rnd(j, 4), jt.Rot[2] * c.rnd(j, 5)})
		if xf.Rotated {
			xf.R = MulMat3(r, xf.R)
		} else {
			xf.Rotated, xf.R = true, r
		}
	}
	if jt.Length != 0 {
		xf.stretch = 1 + jt.Length*c.rnd(j, 7)
	}
}

// stretchPrimitive lengthens or shortens a copy's tube from its first point, or its capsule from a, by f, keeping its radii and widths.
func stretchPrimitive(p *SculptPrimitive, f float64) {
	if f == 0 || f == 1 || math.IsNaN(f) {
		return
	}
	if len(p.Points) > 0 {
		pts := make([]SculptTubePoint, len(p.Points))
		copy(pts, p.Points)
		o := pts[0].Pos
		for k := range pts {
			pts[k].Pos = [3]float64{o[0] + (pts[k].Pos[0]-o[0])*f, o[1] + (pts[k].Pos[1]-o[1])*f, o[2] + (pts[k].Pos[2]-o[2])*f}
		}
		p.Points = pts
		return
	}
	p.B = [3]float64{p.A[0] + (p.B[0]-p.A[0])*f, p.A[1] + (p.B[1]-p.A[1])*f, p.A[2] + (p.B[2]-p.A[2])*f}
}
