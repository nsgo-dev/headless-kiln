package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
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
	// Even takes t from the nearest place on the centre line alone, not from the nearest section, which on the sloping side of a wide tube stays at one place and then jumps to the next.
	Even bool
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
		case len(p.Gradient.keys()) > 0:
			return SculptFieldErrFix(field("gradient"), "write gradient: {axis: y, stops: [[0, '#rrggbb'], [1, '#rrggbb']]}", "a list of [t, color] keys runs along a tube, and this is a %s", p.Shape)
		case len(p.Bones) > 0:
			return SculptFieldErr(field("bones"), "only a tube has bones along it, not a %s; bind one with bone", p.Shape)
		case len(p.MirrorBones) > 0:
			return SculptFieldErr(field("mirrorBones"), "only a tube has bones along it, not a %s; bind its reflection with mirrorBone", p.Shape)
		}
		return nil
	}
	switch {
	case len(p.Gradient.keys()) > 0 && pointColor >= 0:
		return SculptFieldErrFix(field("gradient"), "keep the points' colours or the gradient, and drop the other", "the tube's points set colours, so it takes no gradient")
	case len(p.Bones) > 0 && pointBone >= 0:
		return SculptFieldErrFix(field("bones"), "keep the points' bones or the bones keys, and drop the other", "the tube's points set bones, so it takes no bones keys")
	case len(p.MirrorBones) > 0 && len(p.Bones) == 0 && pointBone < 0:
		return SculptFieldErrFix(field("mirrorBones"), "set bones on the tube, or bone and mirrorBone", "the tube has no bones along it, so its reflection has none either")
	case len(p.MirrorBones) > 0 && mirror == "":
		return SculptFieldErrFix(field("mirrorBones"), "set the document's mirror, or drop mirrorBones", "the tube is not mirrored, so it has no reflection to bind")
	}
	if keys := p.Gradient.keys(); len(keys) > 0 {
		ts := make([]float64, len(keys))
		r := &tubeRamp{}
		for k, key := range keys {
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
		c := &tubeChain{Even: p.Laid}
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
	} else if name := strings.TrimSpace(p.Name); name != "" && strings.TrimSpace(p.Bone) == "" {
		c := &tubeChain{}
		for b := range bones {
			if bones[b].along == name {
				c.t, c.bone = append(c.t, bones[b].at), append(c.bone, b)
				at = append(at, loaderr.Path("bones", bones[b].Src, "along"))
			}
		}
		if len(c.bone) == 0 {
			return nil
		}
		if err := mirrorChain(c); err != nil {
			return err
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

// BoneAt is the place of (x, y, z) along the tube for its bones, and its distance from the tube or from the centre line, by which one of its reflections is compared.
func (t *compiledTube) BoneAt(x, y, z float64) (float64, float64) {
	if t.Chain == nil || !t.Chain.Even {
		return t.ParamAt(x, y, z)
	}
	at, bd := 0.0, math.Inf(1)
	for i := range t.Segs {
		s := &t.Segs[i]
		p, h := [3]float64{x - s.A[0], y - s.A[1], z - s.A[2]}, 0.0
		if s.B2 > 1e-12 {
			h = ClampF64(scenecore3.Dot3(p, s.Ba)/s.B2, 0, 1)
		}
		if d := math.Hypot(math.Hypot(p[0]-h*s.Ba[0], p[1]-h*s.Ba[1]), p[2]-h*s.Ba[2]); d < bd {
			at, bd = s.ta+(s.tb-s.ta)*h, d
		}
	}
	return at, bd
}

// nearest is the sub-segment nearest (x, y, z), -1 when none is finite, and its distance.
func (t *compiledTube) Nearest(x, y, z float64) (int, float64) {
	best, bd := -1, math.Inf(1)
	// under is a distance the nearest has at most: of a finely divided tube, that of the middle of the chunk that comes nearest.
	under := math.Inf(1)
	if t.fine {
		near, least := 0, math.Inf(1)
		for ci := range t.chunks {
			if lb := t.chunks[ci].Lower(x, y, z, 0); lb < least {
				near, least = ci, lb
			}
		}
		under = t.Segs[(t.chunks[near].from+t.chunks[near].to)/2].Dist(x, y, z)
	}
	for ci := range t.chunks {
		c := &t.chunks[ci]
		if lb := c.Lower(x, y, z, 0); lb-SculptMargin(lb) > min(bd, under) {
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

// SculptGradient runs a colour, a light or both over a part: between From and To, outwards from From over Radius, or along Axis over the extent of what wears it. On a tube it may instead be Keys, a list of [t, color] keys along the tube's length.
type SculptGradient struct {
	Keys   SculptKeys   `yaml:"-"`
	Axis   string       `yaml:"axis"`
	From   *[3]float64  `yaml:"from"`
	To     *[3]float64  `yaml:"to"`
	Radius *float64     `yaml:"radius"`
	Stops  []SculptStop `yaml:"stops"`
	// Edge is what the stops fade to at the edges of the wearer's lobes (sculpt_lobes.go).
	Edge *SculptEdge `yaml:"edge"`
}

// SculptGradientKeys and SculptStopKeys are the keys the mappings of a gradient and of one of its stops take, and SculptGradientAxes the axes a gradient runs along.
var (
	SculptGradientKeys = []string{"axis", "from", "to", "radius", "stops", "edge"}
	SculptStopKeys     = []string{"t", "color", "emissive", "strength"}
	SculptGradientAxes = []string{"x", "y", "z", "-x", "-y", "-z"}
)

func (*SculptGradient) yamlKeys() []string { return SculptGradientKeys }

// UnmarshalYAML reads the mapping, or a tube's list of keys.
func (g *SculptGradient) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	switch n.Kind {
	case yaml.SequenceNode:
		*g = SculptGradient{}
		return g.Keys.UnmarshalYAML(n)
	case yaml.MappingNode:
		type plain SculptGradient
		*g = SculptGradient{}
		return n.Decode((*plain)(g))
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: a gradient is a mapping such as {axis: y, stops: [[0, '#ffb03a'], [1, '#b3140e']]}, or on a tube a list of [t, color] keys", n.Line)}}
}

// keys are the keys along a tube, nil without any.
func (g *SculptGradient) keys() SculptKeys {
	if g == nil {
		return nil
	}
	return g.Keys
}

// SculptStop is one stop of a gradient at T, from 0 at its start to 1 at its end: Color is the surface's colour there, and Emissive, times Strength (1 when nil), the light it gives off. Strength alone gives off Color. A stop that leaves one of them out does not bend it: the stops either side run past.
type SculptStop struct {
	T        float64  `yaml:"t"`
	Color    string   `yaml:"color"`
	Emissive string   `yaml:"emissive"`
	Strength *float64 `yaml:"strength"`
}

func (*SculptStop) yamlKeys() []string { return SculptStopKeys }

// UnmarshalYAML reads [t, color] or the mapping.
func (s *SculptStop) UnmarshalYAML(n *yaml.Node) error {
	n = yamlDeref(n)
	*s = SculptStop{}
	switch {
	case n.Kind == yaml.MappingNode:
		type plain SculptStop
		return n.Decode((*plain)(s))
	case n.Kind == yaml.SequenceNode && len(n.Content) == 2 && yamlDeref(n.Content[1]).Kind == yaml.ScalarNode:
		if err := n.Content[0].Decode(&s.T); err == nil {
			s.Color = yamlDeref(n.Content[1]).Value
			return nil
		}
	}
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: a stop is [t, color], such as [0.5, '#e2361a'], or a mapping of t, color, emissive and strength", n.Line)}}
}

// SculptGlow lights a part from inside, as a lamp at From lights the thin shell around it: the surface gives off Color times Strength (1 when nil) at From, falling smoothly to nothing Radius away. Without From the lamp hangs in the middle of what wears it, and without Radius it reaches half its bounds' diagonal.
type SculptGlow struct {
	From     *[3]float64 `yaml:"from"`
	Radius   *float64    `yaml:"radius"`
	Color    string      `yaml:"color"`
	Strength *float64    `yaml:"strength"`
}

// SculptRamp is a gradient's colour or light: its value, in linear light, at increasing t, curved so that it runs through every stop without an edge, over the place Space gives.
type SculptRamp struct {
	Space *RampSpace
	t     []float64
	// v are the stops' values and m the slopes of the curve through them.
	v, m [][3]float64
	// edge is the value at the edges of the wearer's lobes, nil where the lobes do not change it.
	edge *[3]float64
}

// RampSpace is where a gradient runs: t is the distance from from along step, or outwards from from over radius.
type RampSpace struct {
	// Own is whether a primitive rather than its material wears the gradient, which a mirrored primitive's reflection then reflects.
	Own        bool
	axis       [3]float64
	from, step [3]float64
	radius     float64
	// fits is what fitting the gradient to its wearer still sets: the run along axis, or the centre of a radial one.
	fits bool
}

// at is the gradient's t at p.
func (s *RampSpace) at(p [3]float64) float64 {
	d := scenecore3.Sub3(p, s.from)
	if s.radius > 0 {
		return Norm3(d) / s.radius
	}
	return scenecore3.Dot3(d, s.step)
}

// At is the ramp's value at p, in the space its wearer was written in.
func (r *SculptRamp) At(p [3]float64) [3]float64 {
	t, n := r.Space.at(p), len(r.t)
	if !(t > r.t[0]) {
		return r.v[0]
	}
	if t >= r.t[n-1] {
		return r.v[n-1]
	}
	k := 1
	for k < n-1 && r.t[k] < t {
		k++
	}
	h := r.t[k] - r.t[k-1]
	u := (t - r.t[k-1]) / h
	u2, u3 := u*u, u*u*u
	var out [3]float64
	for c := range 3 {
		a, b := r.v[k-1][c], r.v[k][c]
		out[c] = max(0, a+(b-a)*(3*u2-2*u3)+h*(r.m[k-1][c]*(u3-2*u2+u)+r.m[k][c]*(u3-u2)))
	}
	return out
}

// bend sets the slopes of the curve through the stops: a monotone cubic, which never overshoots a stop (Fritsch and Carlson's limits), level at a first or last stop beyond which the value holds.
func (r *SculptRamp) bend() {
	n := len(r.t)
	r.m = make([][3]float64, n)
	if n < 2 {
		return
	}
	for c := range 3 {
		d := func(k int) float64 { return (r.v[k+1][c] - r.v[k][c]) / (r.t[k+1] - r.t[k]) }
		if r.t[0] <= 0 {
			r.m[0][c] = d(0)
		}
		if r.t[n-1] >= 1 {
			r.m[n-1][c] = d(n - 2)
		}
		for k := 1; k < n-1; k++ {
			a, b := d(k-1), d(k)
			if a*b <= 0 {
				continue
			}
			h0, h1 := r.t[k]-r.t[k-1], r.t[k+1]-r.t[k]
			w0, w1 := 2*h1+h0, h1+2*h0
			r.m[k][c] = (w0 + w1) / (w0/a + w1/b)
		}
	}
}

// CompiledGlow is a lamp inside a part: the linear light it gives the surface at at, and the distance r it reaches.
type CompiledGlow struct {
	Own   bool
	at    [3]float64
	r     float64
	light [3]float64
	// centred and sized are whether fitting still places the lamp and sets its reach.
	centred, sized bool
}

// At is the light the lamp gives the surface at p.
func (g *CompiledGlow) At(p [3]float64) [3]float64 {
	d := scenecore3.Sub3(p, g.at)
	q := 1 - scenecore3.Dot3(d, d)/(g.r*g.r)
	if !(q > 0) {
		return [3]float64{}
	}
	return Scale3(g.light, q*q)
}

// lightColor is the linear light of an sRGB colour times strength, 1 when nil.
func lightColor(colorField, strengthField, color string, strength *float64) ([3]float64, error) {
	c, err := ParseSculptColor(colorField, color)
	if err != nil {
		return [3]float64{}, err
	}
	s := 1.0
	if strength != nil {
		s = *strength
		if err := CheckFinite(strengthField, s); err != nil {
			return [3]float64{}, err
		}
		if s < 0 || s > maxLight {
			return [3]float64{}, SculptFieldErr(strengthField, "must be between 0 and %v, got %v", maxLight, s)
		}
	}
	return [3]float64{float64(c.X) * s, float64(c.Y) * s, float64(c.Z) * s}, nil
}

// maxLight bounds the strength of a light, far above what any renderer shows.
const maxLight = 1e6

// CompileGradient reads the mapping form of gradient g, nil or a tube's keys giving nothing, into the ramp of its colours and that of its light, either nil when no stop sets it. field gives the paths of g's keys. A primitive's gradient (own) is written in its coordinates, which xf (nil for none) maps to the sculpt's, and its axis turns with the primitive's rot and fades its colours with its repeat; a material's is written in the sculpt's.
func CompileGradient(field func(parts ...any) string, g *SculptGradient, own bool, rot [3]float64, xf *RepeatXform) (tint, light *SculptRamp, err error) {
	if g == nil || len(g.Keys) > 0 {
		return nil, nil, nil
	}
	if len(g.Stops) == 0 {
		return nil, nil, SculptFieldErrFix(field("stops"), "add stops, such as stops: [[0, '#ffb03a'], [1, '#b3140e']]", "a gradient needs stops")
	}
	sp := &RampSpace{Own: own}
	for _, v := range []struct {
		key string
		p   *[3]float64
	}{{"from", g.From}, {"to", g.To}} {
		if v.p != nil {
			if err := CheckFinite(field(v.key), v.p[:]...); err != nil {
				return nil, nil, err
			}
		}
	}
	place := func(p [3]float64) [3]float64 {
		if xf != nil {
			p = xf.Point(p)
		}
		return p
	}
	axis := strings.ToLower(strings.TrimSpace(g.Axis))
	switch {
	case axis != "" && (g.From != nil || g.To != nil || g.Radius != nil):
		return nil, nil, SculptFieldErrFix(field("axis"), "keep axis, which runs over the whole part, or from with to or radius", "a gradient runs along an axis, or from a point, not both")
	case g.Radius != nil && g.To != nil:
		return nil, nil, SculptFieldErrFix(field("radius"), "keep to for a straight run or radius for a round one", "a gradient runs to a point, or outwards over a radius, not both")
	case g.Radius != nil:
		if err := CheckFinite(field("radius"), *g.Radius); err != nil {
			return nil, nil, err
		}
		if *g.Radius <= 0 {
			return nil, nil, SculptFieldErr(field("radius"), "must be positive, got %v", *g.Radius)
		}
		sp.radius, sp.fits = *g.Radius, g.From == nil
		if xf != nil {
			sp.radius = xf.InternalLength(sp.radius)
		}
		if g.From != nil {
			sp.from = place(*g.From)
		}
	case g.From != nil && g.To != nil:
		a := place(*g.From)
		d := scenecore3.Sub3(place(*g.To), a)
		l2 := scenecore3.Dot3(d, d)
		if !(l2 > 1e-18) {
			return nil, nil, SculptFieldErr(field("to"), "is where the gradient starts; move it")
		}
		sp.from, sp.step = a, Scale3(d, 1/l2)
	case g.From != nil || g.To != nil:
		return nil, nil, SculptFieldErrFix(field("from"), "add to, the point it runs to, or radius, how far it runs in every direction", "a gradient between points needs from with to or radius")
	default:
		if axis == "" {
			axis = "y"
		}
		k := slices.Index(SculptGradientAxes, axis)
		if k < 0 {
			return nil, nil, SculptFieldErrFix(field("axis"), formspec.ValueFix("axis", g.Axis, SculptGradientAxes, ""), "unknown axis %q (want x, y, z, -x, -y or -z)", g.Axis)
		}
		sp.axis[k%3], sp.fits = 1, true
		if k >= 3 {
			sp.axis[k%3] = -1
		}
		if rot != [3]float64{} {
			sp.axis = RotateAbout(SculptRotation(rot), [3]float64{}, sp.axis)
		}
		if xf != nil {
			sp.axis = xf.Dir(sp.axis)
		}
	}
	ts := make([]float64, len(g.Stops))
	tint, light = &SculptRamp{Space: sp}, &SculptRamp{Space: sp}
	for k := range g.Stops {
		s := &g.Stops[k]
		ts[k] = s.T
		color, emissive := strings.TrimSpace(s.Color), strings.TrimSpace(s.Emissive)
		if color == "" && emissive == "" {
			return nil, nil, SculptFieldErrFix(field("stops", k), "give it a color, an emissive or both", "the stop sets no color and no light")
		}
		if color != "" {
			c, err := ParseSculptColor(field("stops", k, "color"), color)
			if err != nil {
				return nil, nil, err
			}
			if xf != nil {
				c = xf.Color(c)
			}
			tint.t = append(tint.t, s.T)
			tint.v = append(tint.v, [3]float64{float64(c.X), float64(c.Y), float64(c.Z)})
		}
		if emissive != "" || s.Strength != nil {
			from, key := emissive, "emissive"
			if emissive == "" {
				from, key = color, "color"
			}
			l, err := lightColor(field("stops", k, key), field("stops", k, "strength"), from, s.Strength)
			if err != nil {
				return nil, nil, err
			}
			light.t, light.v = append(light.t, s.T), append(light.v, l)
		}
	}
	if err := checkStopTimes(field, ts); err != nil {
		return nil, nil, err
	}
	out := [2]*SculptRamp{tint, light}
	for i, r := range out {
		if len(r.t) == 0 {
			out[i] = nil
			continue
		}
		r.bend()
	}
	if err := compileEdge(field, g.Edge, out[0], out[1], xf); err != nil {
		return nil, nil, err
	}
	return out[0], out[1], nil
}

// checkStopTimes refuses stops whose t is not finite, outside [0, 1] or not increasing.
func checkStopTimes(field func(parts ...any) string, ts []float64) error {
	for k, t := range ts {
		if err := CheckFinite(field("stops", k), t); err != nil {
			return err
		}
		if t < 0 || t > 1 {
			return SculptFieldErrFix(field("stops", k), "give t from 0 at the gradient's start to 1 at its end", "must be between 0 and 1, got %v", t)
		}
		if k > 0 && t <= ts[k-1] {
			return SculptFieldErr(field("stops", k), "stops must be at increasing t, got %v after %v", t, ts[k-1])
		}
	}
	return nil
}

// Faded is r with its colours faded as the copy xf of a repeated primitive fades its own.
func (r *SculptRamp) Faded(xf *RepeatXform) *SculptRamp {
	if r == nil || xf == nil || xf.Fade == nil {
		return r
	}
	out := &SculptRamp{Space: r.Space, t: r.t, v: make([][3]float64, len(r.v))}
	if r.edge != nil {
		c := xf.Color(math3d.Vec4{X: float32(r.edge[0]), Y: float32(r.edge[1]), Z: float32(r.edge[2]), W: 1})
		out.edge = &[3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
	}
	for k, v := range r.v {
		c := xf.Color(math3d.Vec4{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2]), W: 1})
		out.v[k] = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
	}
	out.bend()
	return out
}

// CompileGlow reads the lamp g, nil giving none, whose keys are at field: a primitive's (own) in its coordinates, which xf (nil for none) maps to the sculpt's.
func CompileGlow(field func(parts ...any) string, g *SculptGlow, own bool, xf *RepeatXform) (*CompiledGlow, error) {
	if g == nil {
		return nil, nil
	}
	if strings.TrimSpace(g.Color) == "" {
		return nil, SculptFieldErrFix(field("color"), "add color, the lamp's, such as color: '#ff9a3c'", "a glow needs a color")
	}
	out := &CompiledGlow{Own: own, centred: g.From == nil, sized: g.Radius == nil}
	var err error
	if out.light, err = lightColor(field("color"), field("strength"), g.Color, g.Strength); err != nil {
		return nil, err
	}
	if g.From != nil {
		if err := CheckFinite(field("from"), g.From[:]...); err != nil {
			return nil, err
		}
		out.at = *g.From
		if xf != nil {
			out.at = xf.Point(out.at)
		}
	}
	if g.Radius != nil {
		if err := CheckFinite(field("radius"), *g.Radius); err != nil {
			return nil, err
		}
		if *g.Radius <= 0 {
			return nil, SculptFieldErr(field("radius"), "must be positive, got %v", *g.Radius)
		}
		out.r = *g.Radius
		if xf != nil {
			out.r = xf.InternalLength(out.r)
		}
	}
	return out, nil
}

// primSpan is how far primitive cp reaches along the unit direction d, from lo to hi.
func primSpan(cp *CompiledPrim, d [3]float64) (lo, hi float64) {
	if cp.Shape == "capsule" {
		a, b := scenecore3.Dot3(cp.A, d), scenecore3.Dot3(cp.B, d)
		return min(a-cp.R1, b-cp.R2), max(a+cp.R1, b+cp.R2)
	}
	q := d
	if cp.Rotated {
		q = RotateAbout(transpose3(cp.Rot), [3]float64{}, d)
	}
	mid, ext := scenecore3.Dot3(cp.Pos, d), 0.0
	switch cp.Shape {
	case "sphere":
		ext = cp.R1
	case "ellipsoid":
		ext = Norm3([3]float64{q[0] * cp.Radii[0], q[1] * cp.Radii[1], q[2] * cp.Radii[2]})
	case "box":
		ext = cp.Round
		for c := range 3 {
			ext += math.Abs(q[c]) * cp.HalfSize[c]
		}
	case "torus":
		ext = cp.R1*math.Hypot(q[0], q[2]) + cp.R2
	default:
		l, h := primShapeBounds(cp)
		mid = 0
		for c := range 3 {
			mid += d[c] * (l[c] + h[c]) / 2
			ext += math.Abs(d[c]) * (h[c] - l[c]) / 2
		}
	}
	return mid - ext, mid + ext
}

// FitRamps places the gradients and glows that run over their wearer, once the primitives lie where they stay: a primitive's over that primitive, and a material's over all of those that wear it, with their reflections.
func FitRamps(surfaces []SculptSurface, prims []CompiledPrim) {
	fit := func(sp *RampSpace, span func(d [3]float64) (lo, hi float64)) {
		if sp == nil || !sp.fits {
			return
		}
		sp.fits = false
		if sp.radius > 0 {
			sp.from = spanCentre(span)
			return
		}
		lo, hi := span(sp.axis)
		sp.from, sp.step = Scale3(sp.axis, lo), Scale3(sp.axis, 1/max(hi-lo, 1e-9))
	}
	wear := func(tint, light *SculptRamp, glow *CompiledGlow, span func(d [3]float64) (lo, hi float64)) {
		for _, r := range []*SculptRamp{tint, light} {
			if r != nil {
				fit(r.Space, span)
			}
		}
		if glow == nil {
			return
		}
		if glow.centred {
			glow.at, glow.centred = spanCentre(span), false
		}
		if glow.sized {
			var d [3]float64
			for c := range 3 {
				var e [3]float64
				e[c] = 1
				lo, hi := span(e)
				d[c] = (hi - lo) / 2
			}
			glow.r, glow.sized = max(Norm3(d), 1e-9), false
		}
	}
	for i := range prims {
		cp := &prims[i]
		own := func(r *SculptRamp) *SculptRamp {
			if r == nil || !r.Space.Own {
				return nil
			}
			return r
		}
		glow := cp.Glow
		if glow != nil && !glow.Own {
			glow = nil
		}
		wear(own(cp.Tint), own(cp.Light), glow, func(d [3]float64) (float64, float64) { return primSpan(cp, d) })
	}
	for m := range surfaces {
		s := &surfaces[m]
		if s.Tint == nil && s.Light == nil && s.Glow == nil {
			continue
		}
		wear(s.Tint, s.Light, s.Glow, func(d [3]float64) (lo, hi float64) {
			lo, hi = math.Inf(1), math.Inf(-1)
			for i := range prims {
				cp := &prims[i]
				if cp.Mat != m || !cp.Paints {
					continue
				}
				l, h := primSpan(cp, d)
				lo, hi = min(lo, l), max(hi, h)
				if cp.MirrorAxis != "" {
					r := d
					r[AxisIdx(cp.MirrorAxis)] *= -1
					l, h = primSpan(cp, r)
					lo, hi = min(lo, l), max(hi, h)
				}
			}
			if lo > hi {
				return 0, 1
			}
			return lo, hi
		})
	}
}

// spanCentre is the middle of the bounds span measures.
func spanCentre(span func(d [3]float64) (lo, hi float64)) [3]float64 {
	var c [3]float64
	for a := range 3 {
		var e [3]float64
		e[a] = 1
		lo, hi := span(e)
		c[a] = (lo + hi) / 2
	}
	return c
}
