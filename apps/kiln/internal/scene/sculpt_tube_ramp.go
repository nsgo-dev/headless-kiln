package scene

import (
	"fmt"
	"math"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// SculptKey is one [t, value] key of a SculptKeys: a colour or a bone name at t, the fraction of a tube's length from its first point.
type SculptKey struct {
	T float64
	V string
}

// SculptKeys are a tube's gradient or bones: [t, value] keys at increasing t in [0, 1] along its length.
type SculptKeys []SculptKey

// UnmarshalYAML reads a list of [t, value] pairs; any other shape is a type error on its line.
func (k *SculptKeys) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: must be a list of [t, value] keys", n.Line)}}
	if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		return bad
	}
	out := make(SculptKeys, len(n.Content))
	for i, item := range n.Content {
		item = yamlDeref(item)
		if item.Kind != yaml.SequenceNode || len(item.Content) != 2 || item.Content[0].Decode(&out[i].T) != nil || yamlDeref(item.Content[1]).Kind != yaml.ScalarNode {
			return bad
		}
		out[i].V = yamlDeref(item.Content[1]).Value
	}
	*k = out
	return nil
}

// tubeRamp is a tube's colour along its length: linear colours at increasing t, held beyond the first and last.
type tubeRamp struct {
	t []float64
	c []math3d.Vec4
}

// at is the ramp's colour at t, lerped in linear space.
func (r *tubeRamp) at(t float64) math3d.Vec4 {
	n := len(r.t)
	if t <= r.t[0] {
		return r.c[0]
	}
	if t >= r.t[n-1] {
		return r.c[n-1]
	}
	k := 1
	for k < n-1 && r.t[k] < t {
		k++
	}
	u := float32((t - r.t[k-1]) / (r.t[k] - r.t[k-1]))
	a, b := r.c[k-1], r.c[k]
	return math3d.Vec4{X: a.X + (b.X-a.X)*u, Y: a.Y + (b.Y-a.Y)*u, Z: a.Z + (b.Z-a.Z)*u, W: 1}
}

// tubeChain is a tube's bones along its length: bone indices at increasing t. Between two keys the weight moves from one bone to the next by a smoothstep, so the surface bends without a crease where the bones meet.
type tubeChain struct {
	t    []float64
	bone []int
}

// weights are the bones and their weights at t: one bone, or the two keys around t.
func (c *tubeChain) weights(t float64) (b0, b1 int, w1 float64) {
	n := len(c.t)
	if t <= c.t[0] || n == 1 {
		return c.bone[0], c.bone[0], 0
	}
	if t >= c.t[n-1] {
		return c.bone[n-1], c.bone[n-1], 0
	}
	k := 1
	for k < n-1 && c.t[k] < t {
		k++
	}
	u := (t - c.t[k-1]) / (c.t[k] - c.t[k-1])
	return c.bone[k-1], c.bone[k], u * u * (3 - 2*u)
}

// checkKeyTimes refuses keys whose t is not finite, outside [0, 1] or not increasing.
func checkKeyTimes(field func(parts ...any) string, key string, ts []float64) error {
	for k, t := range ts {
		if err := checkFinite(field(key, k), t); err != nil {
			return err
		}
		if t < 0 || t > 1 {
			return sculptFieldErrFix(field(key, k), "give t as a fraction of the tube's length, from 0 at its first point to 1 at its end", "must be between 0 and 1, got %v", t)
		}
		if k > 0 && t <= ts[k-1] {
			return sculptFieldErr(field(key, k), "keys must be at increasing t, got %v after %v", t, ts[k-1])
		}
	}
	return nil
}

// compileTubeRamps reads a tube's colours and bones along its length, from its points' color and bone or its gradient and bones keys, into t's colour ramp and bone chain. pointT is the fraction of the tube's length at each point. A primitive that is not a tube refuses them.
func compileTubeRamps(field func(parts ...any) string, p *SculptPrimitive, t *compiledTube, pointT []float64, boneByName map[string]int, mirrored bool) error {
	pointColor, pointBone := -1, -1
	for j, q := range p.Points {
		if strings.TrimSpace(q.Color) != "" && pointColor < 0 {
			pointColor = j
		}
		if strings.TrimSpace(q.Bone) != "" && pointBone < 0 {
			pointBone = j
		}
	}
	if t == nil {
		switch {
		case len(p.Gradient) > 0:
			return sculptFieldErr(field("gradient"), "only a tube has a gradient, not a %s", p.Shape)
		case len(p.Bones) > 0:
			return sculptFieldErr(field("bones"), "only a tube has bones along it, not a %s; bind one with bone", p.Shape)
		}
		return nil
	}
	switch {
	case len(p.Gradient) > 0 && pointColor >= 0:
		return sculptFieldErrFix(field("gradient"), "keep the points' colours or the gradient, and drop the other", "the tube's points set colours, so it takes no gradient")
	case len(p.Bones) > 0 && pointBone >= 0:
		return sculptFieldErrFix(field("bones"), "keep the points' bones or the bones keys, and drop the other", "the tube's points set bones, so it takes no bones keys")
	case (len(p.Bones) > 0 || pointBone >= 0) && strings.TrimSpace(p.Bone) != "":
		return sculptFieldErrFix(field("bone"), "drop bone: the bones along the tube bind it", "the tube is bound to bones along its length, so it takes no single bone")
	case (len(p.Bones) > 0 || pointBone >= 0) && mirrored:
		return sculptFieldErrFix(field("bones"), "set mirror: false on the tube and write each side's tube with its own bones", "a mirrored tube's reflection would follow the same bones as the tube")
	}
	if len(p.Gradient) > 0 {
		ts := make([]float64, len(p.Gradient))
		r := &tubeRamp{}
		for k, key := range p.Gradient {
			ts[k] = key.T
			c, err := parseSculptColor(field("gradient", k), key.V)
			if err != nil {
				return err
			}
			r.c = append(r.c, c)
		}
		if err := checkKeyTimes(field, "gradient", ts); err != nil {
			return err
		}
		r.t = ts
		t.colors = r
	} else if pointColor >= 0 {
		r := &tubeRamp{}
		for j, q := range p.Points {
			if strings.TrimSpace(q.Color) == "" {
				continue
			}
			c, err := parseSculptColor(field("points", j, "color"), q.Color)
			if err != nil {
				return err
			}
			r.t, r.c = append(r.t, pointT[j]), append(r.c, c)
		}
		if t.closed {
			r.t, r.c = wrapKeys(r.t, r.c)
		}
		t.colors = r
	}
	bone := func(f, name string) (int, error) {
		name = strings.TrimSpace(name)
		if len(boneByName) == 0 {
			return 0, sculptFieldErr(f, "names bone %q, but the sculpt declares no bones", name)
		}
		b, ok := boneByName[name]
		if !ok {
			return 0, sculptFieldErr(f, "unknown bone %q (declare it under bones)", name)
		}
		return b, nil
	}
	if len(p.Bones) > 0 {
		c := &tubeChain{}
		for k, key := range p.Bones {
			b, err := bone(field("bones", k), key.V)
			if err != nil {
				return err
			}
			c.t, c.bone = append(c.t, key.T), append(c.bone, b)
		}
		if err := checkKeyTimes(field, "bones", c.t); err != nil {
			return err
		}
		t.chain = c
	} else if pointBone >= 0 {
		c := &tubeChain{}
		for j, q := range p.Points {
			if strings.TrimSpace(q.Bone) == "" {
				continue
			}
			b, err := bone(field("points", j, "bone"), q.Bone)
			if err != nil {
				return err
			}
			c.t, c.bone = append(c.t, pointT[j]), append(c.bone, b)
		}
		if t.closed {
			c.t, c.bone = wrapKeys(c.t, c.bone)
		}
		t.chain = c
	}
	return nil
}

// wrapKeys closes keys read from a closed tube's points into a loop: the last key comes again one length before the first and the first one length after the last, so the span from the last keyed point round to the first blends between them instead of holding the last value up to the seam at t = 1.
func wrapKeys[V any](ts []float64, vs []V) ([]float64, []V) {
	n := len(ts)
	wt := append(append([]float64{ts[n-1] - 1}, ts...), ts[0]+1)
	wv := append(append([]V{vs[n-1]}, vs...), vs[0])
	return wt, wv
}

// paramAt is the fraction of the tube's length at the point of its centre line nearest (x, y, z), and the distance to the sub-segment it lies on.
func (t *compiledTube) paramAt(x, y, z float64) (float64, float64) {
	best, bd := t.nearest(x, y, z)
	if best < 0 {
		return 0, bd
	}
	s := &t.segs[best]
	h := 0.0
	if s.b2 > 1e-12 {
		h = clampF64(((x-s.a[0])*s.ba[0]+(y-s.a[1])*s.ba[1]+(z-s.a[2])*s.ba[2])/s.b2, 0, 1)
	}
	return s.ta + (s.tb-s.ta)*h, bd
}

// nearest is the sub-segment nearest (x, y, z), -1 when none is finite, and its distance.
func (t *compiledTube) nearest(x, y, z float64) (int, float64) {
	best, bd := -1, math.Inf(1)
	for ci := range t.chunks {
		c := &t.chunks[ci]
		if lb := c.lower(x, y, z, 0); lb-sculptMargin(lb) > bd {
			continue
		}
		for j := c.from; j < c.to; j++ {
			if v := t.segs[j].dist(x, y, z); v < bd {
				best, bd = int(j), v
			}
		}
	}
	return best, bd
}

// tubeParam is the fraction of prim i's tube length nearest (x, y, z), on the tube or, for a mirrored primitive, on whichever of it and its reflection is nearer.
func (f *SculptField) tubeParam(i int, x, y, z float64) float64 {
	p := &f.prims[i]
	t, d := p.tube.paramAt(x, y, z)
	if p.mirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := axisIdx(p.mirrorAxis)
		q[ax] = -q[ax]
		if tm, dm := p.tube.paramAt(q[0], q[1], q[2]); dm < d {
			t = tm
		}
	}
	return t
}

// blendColorAt is blendColor at (x, y, z) in sculpt space, where a tube with a colour ramp gives the ramp's colour at the nearest point of its length.
func (f *SculptField) blendColorAt(w []float64, x, y, z float64) [3]float64 {
	var c [3]float64
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		pc := f.prims[i].color
		if tb := f.prims[i].tube; tb != nil && tb.colors != nil {
			pc = tb.colors.at(f.tubeParam(i, x, y, z))
		}
		if tr := f.prims[i].trim; tr != nil {
			if s := float32(tr.share(f.trimDepth(i, x, y, z))); s > 0 {
				pc = math3d.Vec4{X: pc.X + (tr.color.X-pc.X)*s, Y: pc.Y + (tr.color.Y-pc.Y)*s, Z: pc.Z + (tr.color.Z-pc.Z)*s, W: 1}
			}
		}
		c[0] += wi * float64(pc.X)
		c[1] += wi * float64(pc.Y)
		c[2] += wi * float64(pc.Z)
	}
	return c
}
