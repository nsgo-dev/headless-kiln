package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// SculptKey is one [t, value] key of a SculptKeys: a colour or a bone name at t, the fraction of a tube's length from its first point.
type SculptKey struct {
	T float64
	V string
}

// SculptKeys are a tube's gradient or bones: [t, value] keys at increasing t in [0, 1] along its length.
type SculptKeys []SculptKey

// UnmarshalYAML reads a list of [t, value] pairs, or of mappings such as {t: 0.4, bone: shin}; any other shape is a type error on its line.
func (k *SculptKeys) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	bad := &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: must be a list of [t, value] keys, such as [0.6, shin] or [0.6, '#8a5a30']", n.Line)}}
	if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		return bad
	}
	out := make(SculptKeys, len(n.Content))
	for i, item := range n.Content {
		item = yamlDeref(item)
		if item.Kind == yaml.MappingNode && len(item.Content) == 4 {
			// The other list keys of a tube, its points, are mappings, so a key written like them means the same.
			t, v := item.Content[0:2], item.Content[2:4]
			if t[0].Value != "t" {
				t, v = v, t
			}
			if t[0].Value == "t" && slices.Contains([]string{"bone", "color", "value"}, v[0].Value) {
				item = &yaml.Node{Kind: yaml.SequenceNode, Line: item.Line, Content: []*yaml.Node{yamlDeref(t[1]), v[1]}}
			}
		}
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
func (r *tubeRamp) At(t float64) math3d.Vec4 {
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
	// mirror are the bones the reflection of a mirrored tube follows, one for each of bone.
	mirror []int
}

// Weights are the bones and their weights at t, on the tube or on its reflection: one bone, or the two keys around t.
func (c *tubeChain) Weights(t float64, mirrored bool) (b0, b1 int, w1 float64) {
	n := len(c.t)
	bone := c.bone
	if mirrored && c.mirror != nil {
		bone = c.mirror
	}
	if t <= c.t[0] || n == 1 {
		return bone[0], bone[0], 0
	}
	if t >= c.t[n-1] {
		return bone[n-1], bone[n-1], 0
	}
	k := 1
	for k < n-1 && c.t[k] < t {
		k++
	}
	u := (t - c.t[k-1]) / (c.t[k] - c.t[k-1])
	return bone[k-1], bone[k], u * u * (3 - 2*u)
}

// checkKeyTimes refuses keys whose t is not finite, outside [0, 1] or not increasing.
func checkKeyTimes(field func(parts ...any) string, key string, ts []float64) error {
	for k, t := range ts {
		if err := CheckFinite(field(key, k), t); err != nil {
			return err
		}
		if t < 0 || t > 1 {
			return SculptFieldErrFix(field(key, k), "give t as a fraction of the tube's length, from 0 at its first point to 1 at its end", "must be between 0 and 1, got %v", t)
		}
		if k > 0 && t <= ts[k-1] {
			return SculptFieldErr(field(key, k), "keys must be at increasing t, got %v after %v", t, ts[k-1])
		}
	}
	return nil
}

// compileTubeRamps reads a tube's colours and bones along its length, from its points' color and bone or its gradient and bones keys, into t's colour ramp and bone chain. pointT is the fraction of the tube's length at each point, and mirror the axis a mirrored tube reflects across, "" for another. A primitive that is not a tube refuses them.
func CompileTubeRamps(field func(parts ...any) string, p *SculptPrimitive, t *compiledTube, pointT []float64, bones []InternalSculptBone, boneByName map[string]int, mirror string) error {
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
			return SculptFieldErr(field("gradient"), "only a tube has a gradient, not a %s", p.Shape)
		case len(p.Bones) > 0:
			return SculptFieldErr(field("bones"), "only a tube has bones along it, not a %s; bind one with bone", p.Shape)
		case len(p.MirrorBones) > 0:
			return SculptFieldErr(field("mirrorBones"), "only a tube has bones along it, not a %s; bind its reflection with mirrorBone", p.Shape)
		}
		return nil
	}
	switch {
	case len(p.Gradient) > 0 && pointColor >= 0:
		return SculptFieldErrFix(field("gradient"), "keep the points' colours or the gradient, and drop the other", "the tube's points set colours, so it takes no gradient")
	case len(p.Bones) > 0 && pointBone >= 0:
		return SculptFieldErrFix(field("bones"), "keep the points' bones or the bones keys, and drop the other", "the tube's points set bones, so it takes no bones keys")
	case len(p.MirrorBones) > 0 && len(p.Bones) == 0 && pointBone < 0:
		return SculptFieldErrFix(field("mirrorBones"), "set bones on the tube, or bone and mirrorBone", "the tube has no bones along it, so its reflection has none either")
	case len(p.MirrorBones) > 0 && mirror == "":
		return SculptFieldErrFix(field("mirrorBones"), "set the document's mirror, or drop mirrorBones", "the tube is not mirrored, so it has no reflection to bind")
	}
	if len(p.Gradient) > 0 {
		ts := make([]float64, len(p.Gradient))
		r := &tubeRamp{}
		for k, key := range p.Gradient {
			ts[k] = key.T
			c, err := ParseSculptColor(field("gradient", k), key.V)
			if err != nil {
				return err
			}
			r.c = append(r.c, c)
		}
		if err := checkKeyTimes(field, "gradient", ts); err != nil {
			return err
		}
		r.t = ts
		t.Colors = r
	} else if pointColor >= 0 {
		r := &tubeRamp{}
		for j, q := range p.Points {
			if strings.TrimSpace(q.Color) == "" {
				continue
			}
			c, err := ParseSculptColor(field("points", j, "color"), q.Color)
			if err != nil {
				return err
			}
			r.t, r.c = append(r.t, pointT[j]), append(r.c, c)
		}
		if t.Closed {
			r.t, r.c = wrapKeys(r.t, r.c)
		}
		t.Colors = r
	}
	bone := func(f, name string) (int, error) {
		name = strings.TrimSpace(name)
		if len(boneByName) == 0 {
			return 0, SculptFieldErr(f, "names bone %q, but the sculpt declares no bones", name)
		}
		b, ok := boneByName[name]
		if !ok {
			return 0, SculptFieldErr(f, "unknown bone %q (declare it under bones)", name)
		}
		return b, nil
	}
	// at are the fields of the chain's keys, and mirrorChain finds the bones its reflection follows.
	var at []string
	mirrorChain := func(c *tubeChain) error {
		if mirror == "" {
			return nil
		}
		if n := len(p.MirrorBones); n > 0 && n != len(c.bone) {
			return SculptFieldErrFix(field("mirrorBones"), "give one bone for each of the tube's bones, in their order", "names %d bones for the reflection of a tube with %d", n, len(c.bone))
		}
		c.mirror = make([]int, len(c.bone))
		for k, b := range c.bone {
			var err error
			if len(p.MirrorBones) > 0 {
				c.mirror[k], err = bone(field("mirrorBones", k), p.MirrorBones[k])
			} else {
				c.mirror[k], err = MirroredBone(at[k], mirror, bones, boneByName, b)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if len(p.Bones) > 0 {
		c := &tubeChain{}
		for k, key := range p.Bones {
			b, err := bone(field("bones", k), key.V)
			if err != nil {
				return err
			}
			c.t, c.bone = append(c.t, key.T), append(c.bone, b)
			at = append(at, field("bones", k))
		}
		if err := checkKeyTimes(field, "bones", c.t); err != nil {
			return err
		}
		if err := mirrorChain(c); err != nil {
			return err
		}
		t.Chain = c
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
			at = append(at, field("points", j, "bone"))
		}
		if err := mirrorChain(c); err != nil {
			return err
		}
		if t.Closed {
			ts := c.t
			c.t, c.bone = wrapKeys(ts, c.bone)
			if c.mirror != nil {
				_, c.mirror = wrapKeys(ts, c.mirror)
			}
		}
		t.Chain = c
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
func (t *compiledTube) ParamAt(x, y, z float64) (float64, float64) {
	best, bd := t.Nearest(x, y, z)
	if best < 0 {
		return 0, bd
	}
	s := &t.Segs[best]
	h := 0.0
	if s.B2 > 1e-12 {
		h = ClampF64(((x-s.A[0])*s.Ba[0]+(y-s.A[1])*s.Ba[1]+(z-s.A[2])*s.Ba[2])/s.B2, 0, 1)
	}
	return s.ta + (s.tb-s.ta)*h, bd
}

// nearest is the sub-segment nearest (x, y, z), -1 when none is finite, and its distance.
func (t *compiledTube) Nearest(x, y, z float64) (int, float64) {
	best, bd := -1, math.Inf(1)
	for ci := range t.chunks {
		c := &t.chunks[ci]
		if lb := c.Lower(x, y, z, 0); lb-SculptMargin(lb) > bd {
			continue
		}
		for j := c.from; j < c.to; j++ {
			if v := t.Segs[j].Dist(x, y, z); v < bd {
				best, bd = int(j), v
			}
		}
	}
	return best, bd
}
