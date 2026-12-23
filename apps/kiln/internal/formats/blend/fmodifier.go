package blend

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc/legacytex"
)

// F-curve modifiers were written from the Blender manual (Graph Editor: F-Curve Modifiers) and the behaviour of Blender 5.2 observed through bpy's FCurve.evaluate, without reference to Blender's source; the fmod and smooth fixtures in testdata hold them to that behaviour.

// F-curve modifier types (FModifier.Type), numbered as bpy's FModifier.type enum numbers them.
const (
	fmodGenerator = 1
	fmodFunction  = 2
	fmodEnvelope  = 3
	fmodCycles    = 4
	fmodNoise     = 5
	fmodFilter    = 6
	fmodPython    = 7
	fmodLimits    = 8
	fmodStepped   = 9
	fmodSmooth    = 10
)

// Cycles modes (FModifier.Before and After), numbered as bpy's FModifierCycles.mode_before enum numbers them.
const (
	cycleNone   = 0
	cycleRepeat = 1
	cycleOffset = 2
	cycleMirror = 3
)

// Built-in functions (FModifier.Function), numbered as bpy's FModifierFunctionGenerator.function_type enum numbers them.
const (
	fnSin  = 0
	fnCos  = 1
	fnTan  = 2
	fnSqrt = 3
	fnLn   = 4
	fnSinc = 5
)

// FModifier is one F-curve modifier: the settings every kind shares, then each kind's own.
type FModifier struct {
	Type int
	// Muted modifiers do nothing. Ranged ones act only from Start to End, fading in over BlendIn frames and out over BlendOut; UseInfluence scales their effect by Influence.
	Muted, Ranged, UseInfluence              bool
	Influence, Start, End, BlendIn, BlendOut float64

	// Additive adds a generator's or built-in function's value to the curve's instead of replacing it.
	Additive bool
	// Factorised makes a generator the product of (Coefficients[2i] x + Coefficients[2i+1]) for i below Order rather than the sum of Coefficients[i] x^i up to Order.
	Factorised   bool
	Order        int
	Coefficients []float64
	// Function is the built-in function, its value Amplitude * f(PhaseMul * frame + PhaseOffset) + ValueOffset.
	Function                                      int
	Amplitude, PhaseMul, PhaseOffset, ValueOffset float64

	// Reference, Min and Max are an envelope's centre and bounds where no point sets them; Points its control points by frame.
	Reference, Min, Max float64
	Points              []EnvelopePoint

	// Before and After are a cycles modifier's modes past the first and last key, BeforeCount and AfterCount how many repeats each makes, 0 for no end.
	Before, After, BeforeCount, AfterCount int

	// UseMinX and the rest switch the limits a limits modifier applies: MinX and MaxX on the frame, MinY and MaxY on the value.
	UseMinX, UseMaxX, UseMinY, UseMaxY bool
	MinX, MaxX, MinY, MaxY             float64

	// Step, StepOffset and the frame range StepStart to StepEnd (each used when switched on) are a stepped modifier's.
	Step, StepOffset         float64
	UseStepStart, UseStepEnd bool
	StepStart, StepEnd       float64

	// NoiseBlend is how a noise modifier combines its noise n in [0, 1] with the curve's value v: noiseReplace, noiseAdd, noiseSubtract or noiseMultiply. Its noise is sampled at ((frame - NoiseOffset) / Size, Phase); LegacyNoise picks the turbulence of Blender's original noise over Perlin fBM, whose octaves Lacunarity and Roughness space and weight, Depth counting the octaves past the first.
	NoiseBlend                                                int
	Size, Strength, Phase, NoiseOffset, Roughness, Lacunarity float64
	Depth                                                     int
	LegacyNoise                                               bool

	// Sigma and Width shape a smooth modifier's Gaussian: it averages the curve over the Width whole frames each side, weighted by a Gaussian of Sigma times Width frames.
	Sigma float64
	Width int
}

// Noise blend modes (FModifier.NoiseBlend), numbered as bpy's FModifierNoise.blend_type enum numbers them.
const (
	noiseReplace  = 0
	noiseAdd      = 1
	noiseSubtract = 2
	noiseMultiply = 3
)

// EnvelopePoint is an envelope modifier's bounds from a frame on.
type EnvelopePoint struct {
	Frame, Min, Max float64
}

func (r *reader) fmodifier(v Value) FModifier {
	// FModifier.flag: muted, restricted to a frame range, scaled by its influence.
	const (
		muted, ranged, useInfluence = 1 << 3, 1 << 4, 1 << 5
	)
	flag := v.Int("flag")
	m := FModifier{Type: int(v.Int("type")), Muted: flag&muted != 0, Ranged: flag&ranged != 0, UseInfluence: flag&useInfluence != 0, Influence: v.Float("influence"), Start: v.Float("sfra"), End: v.Float("efra"), BlendIn: v.Float("blendin"), BlendOut: v.Float("blendout")}
	d := v.Get("data")
	if !d.Valid() {
		return m
	}
	// The kind's own flag: a generator or function adds to the curve (bit 0); a limits modifier uses its minimum and maximum frame and value (bits 0 to 3); a stepped one its start and end frames (bits 0 and 1).
	df := d.Int("flag")
	switch m.Type {
	case fmodGenerator:
		m.Additive = df&1 != 0
		m.Factorised, m.Order = d.Int("mode") == 1, int(d.Int("poly_order"))
		for _, c := range r.f.Float32s(d.Deref("coefficients")) {
			m.Coefficients = append(m.Coefficients, float64(c))
		}
		if n := int(d.Int("arraysize")); n < len(m.Coefficients) {
			m.Coefficients = m.Coefficients[:n]
		}
	case fmodFunction:
		m.Additive = df&1 != 0
		m.Function, m.Amplitude, m.PhaseMul, m.PhaseOffset, m.ValueOffset = int(d.Int("type")), d.Float("amplitude"), d.Float("phase_multiplier"), d.Float("phase_offset"), d.Float("value_offset")
	case fmodEnvelope:
		m.Reference, m.Min, m.Max = d.Float("midval"), d.Float("min"), d.Float("max")
		n := int(d.Int("totvert"))
		for _, p := range r.f.ElemsAs(d.Deref("data"), "FCM_EnvelopeData") {
			if len(m.Points) == n {
				break
			}
			m.Points = append(m.Points, EnvelopePoint{Frame: p.Float("time"), Min: p.Float("min"), Max: p.Float("max")})
		}
	case fmodCycles:
		m.Before, m.After, m.BeforeCount, m.AfterCount = int(d.Int("before_mode")), int(d.Int("after_mode")), int(d.Int("before_cycles")), int(d.Int("after_cycles"))
	case fmodLimits:
		m.UseMinX, m.UseMaxX, m.UseMinY, m.UseMaxY = df&1 != 0, df&2 != 0, df&4 != 0, df&8 != 0
		rect := d.Sub("rect")
		m.MinX, m.MaxX, m.MinY, m.MaxY = rect.Float("xmin"), rect.Float("xmax"), rect.Float("ymin"), rect.Float("ymax")
	case fmodNoise:
		m.NoiseBlend, m.Depth, m.LegacyNoise = int(d.Int("modification")), int(d.Int("depth")), d.Int("legacy_noise") != 0
		m.Size, m.Strength, m.Phase, m.NoiseOffset, m.Roughness, m.Lacunarity = d.Float("size"), d.Float("strength"), d.Float("phase"), d.Float("offset"), d.Float("roughness"), d.Float("lacunarity")
		if !d.Has("legacy_noise") {
			// Files from before the Perlin noise have only the legacy one.
			m.LegacyNoise = true
		}
	case fmodStepped:
		m.UseStepStart, m.UseStepEnd = df&1 != 0, df&2 != 0
		m.Step, m.StepOffset, m.StepStart, m.StepEnd = d.Float("step_size"), d.Float("offset"), d.Float("start_frame"), d.Float("end_frame")
	case fmodSmooth:
		m.Sigma, m.Width = d.Float("sigma"), int(d.Int("filter_width"))
	}
	return m
}

func fmodName(t int) string {
	switch t {
	case fmodFilter:
		return "Filter"
	case fmodPython:
		return "Python"
	}
	return "unknown"
}

// weight is how much of modifier m's effect Eval applies at frame: none when muted or outside its frame range; else its influence, faded in and out at the ends of its range.
func (m *FModifier) weight(frame float64) float64 {
	if m.Muted {
		return 0
	}
	w := 1.0
	if m.UseInfluence {
		w = m.Influence
	}
	if m.Ranged {
		if frame < m.Start || frame > m.End {
			return 0
		}
		if m.BlendIn > 0 && frame < m.Start+m.BlendIn {
			w *= (frame - m.Start) / m.BlendIn
		}
		if m.BlendOut > 0 && frame > m.End-m.BlendOut {
			w *= (m.End - frame) / m.BlendOut
		}
	}
	return w
}

// modified evaluates the curve with its modifiers at frame: the modifiers that move time (cycles, stepped, the frame limits) map the frame from the last up, the curve is evaluated there, smoothed by a smooth modifier, and the ones that change the value (generator, built-in function, envelope, noise, the value limits, a cycle's offset) apply from the first down, each blended in by its weight. A cycles or smooth modifier acts only at the top of the stack, as Blender's does; below another, even a muted one, it does nothing.
func (c *FCurve) modified(frame float64) float64 {
	t := frame
	cycle := make([]float64, len(c.Modifiers))
	for i := len(c.Modifiers) - 1; i >= 0; i-- {
		m := &c.Modifiers[i]
		w := m.weight(frame)
		if w == 0 {
			continue
		}
		var mapped float64
		switch m.Type {
		case fmodCycles:
			if i > 0 {
				continue
			}
			mapped, cycle[i] = c.cycleTime(m, t)
		case fmodStepped:
			mapped = m.stepTime(t)
		case fmodLimits:
			mapped = t
			if m.UseMinX {
				mapped = max(mapped, m.MinX)
			}
			if m.UseMaxX {
				mapped = min(mapped, m.MaxX)
			}
		default:
			continue
		}
		t += (mapped - t) * w
	}
	v := c.base(t)
	if m := &c.Modifiers[0]; m.Type == fmodSmooth {
		if w := m.weight(frame); w != 0 {
			v += (c.smooth(m, t) - v) * w
		}
	}
	for i := range c.Modifiers {
		m := &c.Modifiers[i]
		w := m.weight(frame)
		if w == 0 {
			continue
		}
		out := v
		switch m.Type {
		case fmodGenerator:
			out = m.generate(t, v)
		case fmodFunction:
			out = m.function(t, v)
		case fmodEnvelope:
			out = m.envelope(t, v)
		case fmodNoise:
			out = m.noise(t, v)
		case fmodLimits:
			if m.UseMinY {
				out = max(out, m.MinY)
			}
			if m.UseMaxY {
				out = min(out, m.MaxY)
			}
		case fmodCycles:
			out += cycle[i]
		}
		v += (out - v) * w
	}
	return v
}

// smooth is the curve at t, before its modifiers, smoothed by smooth modifier m: at each whole frame the Gaussian-weighted average of the curve over the m.Width frames each side, its weights exp(-k² / 2(Sigma Width)²) at k frames off, normalised, and between whole frames a linear blend of the two around t.
func (c *FCurve) smooth(m *FModifier, t float64) float64 {
	n := max(m.Width, 1)
	s := m.Sigma * float64(n)
	if s <= 0 {
		return c.base(t)
	}
	at := func(f float64) float64 {
		var sum, total float64
		for k := -n; k <= n; k++ {
			w := math.Exp(-float64(k*k) / (2 * s * s))
			sum += w * c.base(f+float64(k))
			total += w
		}
		return sum / total
	}
	f := math.Floor(t)
	v := at(f)
	if u := t - f; u != 0 {
		v += (at(f+1) - v) * u
	}
	return v
}

// keyRange returns the frames and values of the curve's first and last keys or samples.
func (c *FCurve) keyRange() (f0, v0, f1, v1 float64, ok bool) {
	if n := len(c.Keys); n > 0 {
		return c.Keys[0].Frame, c.Keys[0].Value, c.Keys[n-1].Frame, c.Keys[n-1].Value, true
	}
	if n := len(c.Samples); n > 0 {
		return c.Samples[0][0], c.Samples[0][1], c.Samples[n-1][0], c.Samples[n-1][1], true
	}
	return 0, 0, 0, 0, false
}

// cycleTime maps t past the curve's first or last key back into its keyed range as cycles modifier m repeats it, and returns the value a cycle with offset shifts it by. Each repeat after the last key ends on that key, and each before the first starts on the first.
func (c *FCurve) cycleTime(m *FModifier, t float64) (float64, float64) {
	f0, v0, f1, v1, ok := c.keyRange()
	span := f1 - f0
	if !ok || span <= 0 || (t >= f0 && t <= f1) {
		return t, 0
	}
	after := t > f1
	mode, count, past := m.Before, m.BeforeCount, f0-t
	if after {
		mode, count, past = m.After, m.AfterCount, t-f1
	}
	// Repeat k (from 1) covers the frames from (k-1) spans past the end to k spans past it; into is how far into it t is.
	k := math.Ceil(past / span)
	if mode == cycleNone || (count > 0 && k > float64(count)) {
		return t, 0
	}
	into := past - (k-1)*span
	// Going forward from the last key a plain repeat starts again from the first; going back from the first it comes from the last.
	forward := after
	if mode == cycleMirror && math.Mod(k, 2) == 1 {
		forward = !forward
	}
	mapped := f1 - into
	if forward {
		mapped = f0 + into
	}
	if mode != cycleOffset {
		return mapped, 0
	}
	if !after {
		k = -k
	}
	return mapped, k * (v1 - v0)
}

// stepTime holds t at a step of stepped modifier m, steps falling every Step frames from StepOffset, within its frame range when it has one.
func (m *FModifier) stepTime(t float64) float64 {
	if m.Step <= 0 || (m.UseStepStart && t < m.StepStart) || (m.UseStepEnd && t > m.StepEnd) {
		return t
	}
	// The remainder truncates toward zero, so before the offset a step holds the frame after it rather than before.
	return t - math.Mod(t-m.StepOffset, m.Step)
}

// generate is generator m's polynomial at t, added to v when additive.
func (m *FModifier) generate(t, v float64) float64 {
	var g float64
	if m.Factorised {
		g = 1
		for i := 0; i < m.Order && 2*i+1 < len(m.Coefficients); i++ {
			g *= m.Coefficients[2*i]*t + m.Coefficients[2*i+1]
		}
	} else {
		p := 1.0
		for i := 0; i <= m.Order && i < len(m.Coefficients); i++ {
			g += m.Coefficients[i] * p
			p *= t
		}
	}
	if m.Additive {
		return v + g
	}
	return g
}

// function is built-in function modifier m at t, added to v when additive. Where the square root's argument is not positive or the logarithm's is not above 1, the function gives nothing: the curve stays as it was when additive and is 0 otherwise.
func (m *FModifier) function(t, v float64) float64 {
	x := m.PhaseMul*t + m.PhaseOffset
	var f float64
	switch m.Function {
	case fnSin:
		f = math.Sin(x)
	case fnCos:
		f = math.Cos(x)
	case fnTan:
		f = math.Tan(x)
	case fnSqrt, fnLn:
		if (m.Function == fnSqrt && x <= 0) || (m.Function == fnLn && x <= 1) {
			if m.Additive {
				return v
			}
			return 0
		}
		f = math.Sqrt(x)
		if m.Function == fnLn {
			f = math.Log(x)
		}
	case fnSinc:
		// The normalised sinc, sin(pi x) / (pi x).
		f = 1
		if x != 0 {
			f = math.Sin(math.Pi*x) / (math.Pi * x)
		}
	}
	g := m.Amplitude*f + m.ValueOffset
	if m.Additive {
		return v + g
	}
	return g
}

// envelope rescales v from envelope m's own bounds, offsets from its reference, to the bounds its points set at t, which Blender treats as values in their own right rather than offsets; they are held past the first and last point and blended linearly between them.
func (m *FModifier) envelope(t, v float64) float64 {
	n := len(m.Points)
	if n == 0 {
		return v
	}
	lo, hi := m.Points[0].Min, m.Points[0].Max
	switch {
	case t >= m.Points[n-1].Frame:
		lo, hi = m.Points[n-1].Min, m.Points[n-1].Max
	case t > m.Points[0].Frame:
		for i := 1; i < n; i++ {
			a, b := m.Points[i-1], m.Points[i]
			if t <= b.Frame {
				f := (t - a.Frame) / (b.Frame - a.Frame)
				lo, hi = a.Min+(b.Min-a.Min)*f, a.Max+(b.Max-a.Max)*f
				break
			}
		}
	}
	if m.Max == m.Min {
		return v
	}
	return lo + (v-m.Reference-m.Min)/(m.Max-m.Min)*(hi-lo)
}

// noiseShift moves the Perlin noise's frame axis off the lattice, where Perlin noise is 0 at every whole frame; Blender's offset, measured through bpy, is the golden ratio's fractional part.
const noiseShift = 0.618034

// noise is a noise modifier's value at time t over the curve's value v.
func (m *FModifier) noise(t, v float64) float64 {
	size, x, phase := float32(m.Size), float32(float32(t)-float32(m.NoiseOffset)), float32(m.Phase)
	var n float32
	if m.LegacyNoise {
		n = legacytex.Turbulence(size, x, phase, 0.1, m.Depth, false, legacytex.BlenderOriginal)
	} else {
		if size != 0 {
			x /= size
		}
		f := blendfunc.FractalParams{Type: blendfunc.NoiseFBM, Normalize: true, Detail: float32(m.Depth), Roughness: float32(m.Roughness), Lacunarity: float32(m.Lacunarity)}
		n = f.Fractal2(blendfunc.Vec2{X: x + noiseShift, Y: phase})
	}
	s := float64(n) * m.Strength
	switch m.NoiseBlend {
	case noiseAdd:
		return v + s
	case noiseSubtract:
		return v - s
	case noiseMultiply:
		return v * s
	default:
		return v + (float64(n)-0.5)*m.Strength
	}
}
