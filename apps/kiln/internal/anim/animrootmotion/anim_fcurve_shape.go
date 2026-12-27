package animrootmotion

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The modifiers that shape a curve's values: a Gaussian smoothing of the baked frames, limits on each component and an envelope over time that scales the change from the rest value.
const (
	FCurveSmooth   = "smooth"
	FCurveLimits   = "limits"
	FCurveEnvelope = "envelope"
)

const (
	afcvMaxSmooth       = 100
	afcvMaxSmoothWindow = 1001
)

// FCurveEnvelopeKey is a weight at a frame of the envelope modifier.
type FCurveEnvelopeKey struct {
	Frame  float64 `json:"frame"`
	Weight float64 `json:"weight"`
}

// afcvSpan is what the modifiers need to know of the curve they shape: its frame rate, the range of its keys, the range it is baked over, whether it is a rotation and the value at rest.
type afcvSpan struct {
	fps         float64
	first, last float64
	start, end  float64
	rotation    bool
	rest        []float64
}

// afcvSetShapeParam sets a parameter of the smooth, limits and envelope modifiers; ok is false for any other key.
func afcvSetShapeParam(m *FCurveModifier, key, val string) (ok bool, err error) {
	switch m.Kind + "." + key {
	case "smooth.iterations", "smooth.window":
		n, err := strconv.Atoi(val)
		if err != nil {
			return true, fmt.Errorf("%s must be an integer, got %q", key, val)
		}
		if key == "window" {
			m.Window = n
		} else {
			m.Iterations = n
		}
		return true, nil
	case "limits.min", "limits.max", "limits.minx", "limits.maxx", "limits.miny", "limits.maxy", "limits.minz", "limits.maxz":
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return true, fmt.Errorf("%s must be a finite number, got %q", key, val)
		}
		if m.Bounds == nil {
			m.Bounds = map[string]float64{}
		}
		m.Bounds[key] = f
		return true, nil
	case "envelope.keys":
		for _, pair := range strings.Split(val, "/") {
			frame, weight, ok := strings.Cut(pair, ":")
			f, errF := strconv.ParseFloat(strings.TrimSpace(frame), 64)
			w, errW := strconv.ParseFloat(strings.TrimSpace(weight), 64)
			if !ok || errF != nil || errW != nil {
				return true, fmt.Errorf("keys must be frame:weight pairs separated by /, such as 0:0/10:1, got %q", pair)
			}
			m.Keys = append(m.Keys, FCurveEnvelopeKey{Frame: f, Weight: w})
		}
		return true, nil
	}
	return false, nil
}

// validateShape checks the parameters of the smooth, limits and envelope modifiers.
func (m FCurveModifier) validateShape() error {
	switch m.Kind {
	case FCurveSmooth:
		if m.Iterations < 1 || m.Iterations > afcvMaxSmooth {
			return fmt.Errorf("smooth iterations must be in [1, %d], got %d", afcvMaxSmooth, m.Iterations)
		}
		if m.Window < 1 || m.Window > afcvMaxSmoothWindow {
			return fmt.Errorf("smooth window must be in [1, %d] frames, got %d", afcvMaxSmoothWindow, m.Window)
		}
	case FCurveLimits:
		if len(m.Bounds) == 0 {
			return fmt.Errorf("limits needs a bound: min, max, minx, maxx, miny, maxy, minz or maxz")
		}
		for c := range 3 {
			if lo, hi := m.bounds(c); lo > hi {
				return fmt.Errorf("limits min %g is above max %g on %c", lo, hi, "xyz"[c])
			}
		}
	case FCurveEnvelope:
		if len(m.Keys) == 0 {
			return fmt.Errorf("envelope needs keys, frame:weight pairs such as keys=0:0/10:1")
		}
		for i, k := range m.Keys {
			if math.IsNaN(k.Frame) || math.IsInf(k.Frame, 0) || math.IsNaN(k.Weight) || math.IsInf(k.Weight, 0) {
				return fmt.Errorf("envelope key %d must be finite, got %g:%g", i, k.Frame, k.Weight)
			}
			if i > 0 && k.Frame < m.Keys[i-1].Frame {
				return fmt.Errorf("envelope frames must not go back, got %g after %g", k.Frame, m.Keys[i-1].Frame)
			}
		}
	}
	return nil
}

// bounds is the range the limits modifier keeps component c in: its axis's own bounds for x, y and z, else those of every component.
func (m FCurveModifier) bounds(c int) (lo, hi float64) {
	pick := func(side string, none float64) float64 {
		if c < 3 {
			if v, ok := m.Bounds[side+"xyz"[c:c+1]]; ok {
				return v
			}
		}
		if v, ok := m.Bounds[side]; ok {
			return v
		}
		return none
	}
	return pick("min", math.Inf(-1)), pick("max", math.Inf(1))
}

// envelope is the weight of the envelope modifier at frame, linear between its keys and held outside them.
func (m FCurveModifier) envelope(frame float64) float64 {
	keys := m.Keys
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Frame >= frame })
	switch {
	case i == 0:
		return keys[0].Weight
	case i == len(keys):
		return keys[i-1].Weight
	}
	a, b := keys[i-1], keys[i]
	return a.Weight + (b.Weight-a.Weight)*(frame-a.Frame)/(b.Frame-a.Frame)
}

// afcvSmooth runs Gaussian passes over the frames prev is baked at, keeping the first and last, and reads between them.
func afcvSmooth(prev afcvCurve, m FCurveModifier, s afcvSpan) afcvCurve {
	grid := afcvBakeTimes(s.start, s.end, s.fps)
	if len(grid) < 3 {
		return prev
	}
	window := max(3, m.Window)
	if window%2 == 0 {
		window++
	}
	// The values go through the smoothing of whole clips three components at a time, each as the position of a joint.
	c := animcore.SampledClip{Frames: make([][]math3d.Transform, len(grid))}
	width := 0
	for k, t := range grid {
		v := prev(float64(t))
		width = len(v)
		if s.rotation {
			c.Frames[k] = []math3d.Transform{{Rot: math3d.Quat{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2]), W: float32(v[3])}}}
			continue
		}
		row := make([]math3d.Transform, (width+2)/3)
		for i := range row {
			row[i].Rot = math3d.QuatIdentity()
		}
		for i, x := range v {
			p := &row[i/3].Pos
			*[]*float32{&p.X, &p.Y, &p.Z}[i%3] = float32(x)
		}
		c.Frames[k] = row
	}
	all := make([]bool, len(c.Frames[0]))
	for i := range all {
		all[i] = true
	}
	animbvh.SmoothSampledClip(&c, all, m.Iterations, window)
	at := func(k int) []float64 {
		if s.rotation {
			q := c.Frames[k][0].Rot
			return []float64{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
		}
		out := make([]float64, 0, width+2)
		for _, tr := range c.Frames[k] {
			out = append(out, float64(tr.Pos.X), float64(tr.Pos.Y), float64(tr.Pos.Z))
		}
		return out[:width]
	}
	return func(t float64) []float64 {
		if t < float64(grid[0]) || t > float64(grid[len(grid)-1]) {
			return prev(t)
		}
		i := sort.Search(len(grid), func(i int) bool { return float64(grid[i]) >= t })
		b := at(i)
		if float64(grid[i]) == t {
			return b
		}
		a := at(i - 1)
		u := (t - float64(grid[i-1])) / (float64(grid[i]) - float64(grid[i-1]))
		if s.rotation {
			return afcvScaleTurn(a, b, u)
		}
		for c := range b {
			b[c] = a[c] + (b[c]-a[c])*u
		}
		return b
	}
}

// afcvLimits clamps each component of prev, a rotation's as intrinsic XYZ Euler angles in degrees.
func afcvLimits(prev afcvCurve, m FCurveModifier, rotation bool) afcvCurve {
	return func(t float64) []float64 {
		v := prev(t)
		clamp := func(c int, x float64) float64 {
			lo, hi := m.bounds(c)
			return min(hi, max(lo, x))
		}
		if !rotation {
			for c := range v {
				v[c] = clamp(c, v[c])
			}
			return v
		}
		q := afcvQuat(v)
		x, y, z := math3d.Quat{X: float32(q.X), Y: float32(q.Y), Z: float32(q.Z), W: float32(q.W)}.ToEulerXYZ()
		var e [3]float32
		moved := false
		for c, r := range [3]float32{x, y, z} {
			deg := float64(r) * 180 / math.Pi
			to := clamp(c, deg)
			moved = moved || to != deg
			e[c] = float32(to * math.Pi / 180)
		}
		if !moved {
			return v
		}
		o := math3d.QuatFromEulerXYZ(e[0], e[1], e[2]).Norm()
		return []float64{float64(o.X), float64(o.Y), float64(o.Z), float64(o.W)}
	}
}

// afcvEnvelope scales the change of prev from the rest value by the envelope's weight.
func afcvEnvelope(prev afcvCurve, m FCurveModifier, s afcvSpan) afcvCurve {
	return func(t float64) []float64 {
		v, w := prev(t), m.envelope(t*s.fps)
		if math.Abs(w-1) < 1e-9 {
			return v
		}
		if s.rotation {
			return afcvScaleTurn(s.rest, v, w)
		}
		for c := range v {
			rest := 0.0
			if c < len(s.rest) {
				rest = s.rest[c]
			}
			v[c] = rest + (v[c]-rest)*w
		}
		return v
	}
}

// afcvScaleTurn turns from a towards b the short way by w of the angle between them, past b when w is above 1.
func afcvScaleTurn(a, b []float64, w float64) []float64 {
	qa, qb := afcvQuat(a), afcvQuat(b)
	if qa.Dot(qb) < 0 {
		qb = qb.Neg()
	}
	q := qa.Mul(qa.Conj().Mul(qb).Pow(w)).Norm()
	return []float64{q.X, q.Y, q.Z, q.W}
}

// afcvRestValue is what node holds where no clip moves it, on path.
func afcvRestValue(doc *gltf.Document, node int, path gltf.TargetPath) []float64 {
	n := doc.Nodes[node]
	switch path {
	case gltf.PathTranslation:
		return []float64{float64(n.Translation.X), float64(n.Translation.Y), float64(n.Translation.Z)}
	case gltf.PathRotation:
		return []float64{float64(n.Rotation.X), float64(n.Rotation.Y), float64(n.Rotation.Z), float64(n.Rotation.W)}
	case gltf.PathScale:
		return []float64{float64(n.Scale.X), float64(n.Scale.Y), float64(n.Scale.Z)}
	}
	var out []float64
	for _, w := range gltf.ResolveWeights(doc, node) {
		out = append(out, float64(w))
	}
	return out
}

// afcvCycleEvents repeats the events of clip ai, whose keys span [first, last], in each cycle a full-influence cycles modifier adds up to end, played backwards in the odd ones of a mirror; nil when mods add no cycle.
func afcvCycleEvents(ai int, mods []FCurveModifier, first, last, end float64) []animcore.AsliceEventSource {
	span := last - first
	i := 0
	for i < len(mods) && (mods[i].Kind != FCurveCycles || mods[i].afcvWeighted() || mods[i].After == afcvCycleModeOff) {
		i++
	}
	if i == len(mods) || span <= afcvFrameEps || end <= last+afcvFrameEps {
		return nil
	}
	cycles := int(math.Ceil((end-last)/span - afcvFrameEps))
	if n := mods[i].Count; n > 0 {
		cycles = min(cycles, n)
	}
	out := []animcore.AsliceEventSource{{Anim: ai, Map: func(t float64) (float64, bool) { return t, true }}}
	for c := 1; c <= cycles; c++ {
		at := last + float64(c-1)*span
		back := mods[i].After == "mirror" && c%2 == 1
		out = append(out, animcore.AsliceEventSource{Anim: ai, Map: func(t float64) (float64, bool) {
			local := t - first
			if back {
				local = last - t
			}
			// An event the clip has at both ends lands twice on the seam, where animcore.CevxRetimeExtras keeps one.
			if local < -animcore.CevxTimeEps || local > span+animcore.CevxTimeEps || at+local > end+animcore.CevxTimeEps {
				return 0, false
			}
			return min(end, at+max(0, local)), true
		}})
	}
	return out
}
