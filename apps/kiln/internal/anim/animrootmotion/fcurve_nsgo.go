package animrootmotion

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// nsgoCurveSamples is how many times a written curve is evaluated by both kiln and NSGo Game to measure its error.
const nsgoCurveSamples = 2001

// nsgoEaseTolerance is how far a kiln easing may stray from an NSGo Game Interp of the same name and still be written as that Interp.
const nsgoEaseTolerance = 1e-7

var nsgoCurveName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// NSGoCurveOptions configures NSGoCurve.
type NSGoCurveOptions struct {
	// FPS is the bake rate, and the frame unit of modifier parameters; 0 means 30.
	FPS float64
	// End extends baked curves to this time in seconds, so noise and counted cycles run past the last key.
	End float64
	// Seed seeds noise modifiers.
	Seed int64
	// Modifiers apply to every curve after the curve's own, top to bottom.
	Modifiers []FCurveModifier
}

// NSGoCurveReport says how one curve was written as an NSGo Game curve resource and how far NSGo Game's evaluation of it strays from kiln's.
type NSGoCurveReport struct {
	Name        string   `json:"name"`
	File        string   `json:"file,omitempty"`
	Keys        int      `json:"keys"`
	Extrapolate string   `json:"extrapolate"`
	Exact       bool     `json:"exact"`
	Baked       []string `json:"baked,omitempty"`
	SampleStart float64  `json:"sampleStart"`
	SampleEnd   float64  `json:"sampleEnd"`
	Samples     int      `json:"samples"`
	MaxError    float64  `json:"maxError"`
	ValueRange  float64  `json:"valueRange"`
}

// ParseCurveKey parses a -key rule for a named scalar curve, "<name> = <t>:<value>[@<ease>]; ... [| <modifier>]...", the syntax matanim's -key takes with a file-safe name in place of the target.
func ParseCurveKey(rule string) (MatAnimCurve, error) {
	c, err := parseKeyRule(rule)
	if err != nil {
		return c, err
	}
	if !nsgoCurveName.MatchString(c.Target) {
		return c, fmt.Errorf("key %q: curve name %q must start with a letter or digit and hold only letters, digits, '_', '-' and '.'", rule, c.Target)
	}
	if len(c.Keys) == 0 {
		return c, fmt.Errorf("key %q: no keys", rule)
	}
	for i, k := range c.Keys {
		if math.IsNaN(k.T) || math.IsInf(k.T, 0) {
			return c, fmt.Errorf("key %q: key %d time must be finite", rule, i)
		}
		if i > 0 && float32(k.T) <= float32(c.Keys[i-1].T) {
			return c, fmt.Errorf("key %q: key times must increase, got %g after %g", rule, k.T, c.Keys[i-1].T)
		}
		if len(k.Value) != 1 {
			return c, fmt.Errorf("key %q: key at %gs has %d values, and a curve takes one", rule, k.T, len(k.Value))
		}
		if v := k.Value[0]; math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
			return c, fmt.Errorf("key %q: key at %gs has a value outside float32's finite range", rule, k.T)
		}
		if _, _, err := matanimEase(k.Ease); err != nil {
			return c, fmt.Errorf("key %q: key at %gs: %w", rule, k.T, err)
		}
	}
	for _, m := range c.Modifiers {
		if _, err := ParseFCurveModifier(m); err != nil {
			return c, fmt.Errorf("key %q: %w", rule, err)
		}
	}
	return c, nil
}

// WriteNSGoCurves writes each curve as <dir>/<name>.curve.yaml, an NSGo Game curve resource that NSGo Game parses back before it is written.
func WriteNSGoCurves(dir string, curves []MatAnimCurve, o NSGoCurveOptions) ([]NSGoCurveReport, error) {
	if len(curves) == 0 {
		return nil, errors.New("no curves to write")
	}
	seen := map[string]bool{}
	for _, c := range curves {
		if seen[c.Target] {
			return nil, fmt.Errorf("curve %q is given twice", c.Target)
		}
		seen[c.Target] = true
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	reps := make([]NSGoCurveReport, 0, len(curves))
	for _, c := range curves {
		curve, rep, err := NSGoCurve(c, o)
		if err != nil {
			return reps, err
		}
		data, err := resource.Encode(curve)
		if err != nil {
			return reps, fmt.Errorf("%s: encode: %w", c.Target, err)
		}
		if _, err := resource.ParseAs[*resource.Curve](data); err != nil {
			return reps, fmt.Errorf("%s: NSGo Game rejects the curve: %w", c.Target, err)
		}
		rep.File = filepath.Join(dir, c.Target+".curve.yaml")
		if err := ManmWriteFileAtomic(rep.File, data); err != nil {
			return reps, err
		}
		reps = append(reps, rep)
	}
	return reps, nil
}

// NSGoCurve converts a scalar curve, as ParseCurveKey reads it, into an NSGo Game curve resource. Linear, constant and bezier (auto-clamped) segments and the easings NSGo Game shares map key for key, a trailing cycles modifier at full influence maps to extrapolate on each side with its repeat count, and anything else is baked at o.FPS into keys with Bezier handles along kiln's slopes. The report measures NSGo Game's Curve.Eval against kiln's evaluation.
func NSGoCurve(c MatAnimCurve, o NSGoCurveOptions) (*resource.Curve, NSGoCurveReport, error) {
	rep := NSGoCurveReport{Name: c.Target, Extrapolate: string(resource.ExtrapolateConstant)}
	fps := o.FPS
	if fps == 0 {
		fps = afcvDefaultFPS
	}
	if math.IsNaN(fps) || fps < afcvMinFPS || fps > afcvMaxFPS {
		return nil, rep, fmt.Errorf("fps must be between %g and %g, got %g", afcvMinFPS, afcvMaxFPS, fps)
	}
	if math.IsNaN(o.End) || math.IsInf(o.End, 0) {
		return nil, rep, fmt.Errorf("end must be finite, got %g", o.End)
	}
	if len(c.Keys) == 0 {
		return nil, rep, fmt.Errorf("%s: no keys", c.Target)
	}
	mods := make([]FCurveModifier, 0, len(c.Modifiers)+len(o.Modifiers))
	for _, s := range c.Modifiers {
		m, err := ParseFCurveModifier(s)
		if err != nil {
			return nil, rep, fmt.Errorf("%s: %w", c.Target, err)
		}
		mods = append(mods, m)
	}
	mods = append(mods, o.Modifiers...)
	for _, m := range mods {
		if err := m.Validate(); err != nil {
			return nil, rep, fmt.Errorf("%s: %w", c.Target, err)
		}
		if m.Kind == FCurveGenerator && m.Index != nil && *m.Index != 0 {
			return nil, rep, fmt.Errorf("%s: generator index %d is past a scalar curve's one component", c.Target, *m.Index)
		}
	}

	segs := make([]string, len(c.Keys))
	dirs := make([]string, len(c.Keys))
	for i, k := range c.Keys {
		segs[i], dirs[i], _ = matanimEase(k.Ease)
	}
	tangents := matanimTangents(c.Keys)
	base := func(t float64) float64 { return matanimEval(c.Keys, segs, dirs, tangents, t)[0] }
	first, last := c.Keys[0].T, c.Keys[len(c.Keys)-1].T
	seed := func(mi int) uint64 { return afcvMix(afcvMix(uint64(o.Seed), afcvHashString(c.Target)), uint64(mi)) }
	baseCurve := func(t float64) []float64 { return []float64{base(t)} }
	span := afcvSpan{fps: fps, first: first, last: last, start: first, end: max(last, o.End)}
	stack, _ := afcvApplyStack(baseCurve, mods, span, seed)
	kiln := func(t float64) float64 { return stack(t)[0] }

	out := &resource.Curve{Header: resource.NewHeader(resource.KindCurve), Name: c.Target}
	rest := mods
	extrapolated, cycles := false, 0
	if n := len(mods); n > 0 {
		if before, after, ok := nsgoCycleExtrapolate(mods[n-1], n == 1); ok {
			nsgoSetExtrapolation(out, before, after, mods[n-1].Count)
			rest, extrapolated, cycles = mods[:n-1], true, mods[n-1].Count
			rep.Extrapolate = string(before)
			if after != before {
				rep.Extrapolate += "/" + string(after)
			}
		}
	}
	hi := max(last, o.End)
	if extrapolated {
		hi = last
	}
	if len(rest) == 0 {
		var baked []string
		out.Keys, baked = nsgoKeys(c.Keys, segs, dirs, tangents, base, fps)
		rep.Baked = baked
	} else {
		span.end = hi
		restCurve, stepped := afcvApplyStack(baseCurve, rest, span, seed)
		times := nsgoBakeTimes(c.Keys, first, hi, fps)
		if len(times) > afcvMaxBakeKeys {
			return nil, rep, fmt.Errorf("%s: baking %d keys exceeds %d; lower -fps or -end", c.Target, len(times), afcvMaxBakeKeys)
		}
		out.Keys = nsgoBakeKeys(times, func(t float64) float64 { return restCurve(t)[0] }, stepped)
		// NSGo Game's Curve has no modifier stack; its one modifier, Noise, is NSGo Game's own seeded fractal noise rather than Blender's noise modifier, so the stack is baked.
		names := make([]string, len(rest))
		for i, m := range rest {
			names[i] = m.Kind
		}
		interp := "keys with Bezier handles along kiln's slopes"
		if stepped {
			interp = "step keys"
		}
		rep.Baked = append(rep.Baked, fmt.Sprintf("modifiers %v baked at %g fps over %g-%gs as %s", names, fps, first, hi, interp))
	}
	if err := out.Validate(); err != nil {
		return nil, rep, fmt.Errorf("%s: %w", c.Target, err)
	}
	rep.Keys = len(out.Keys)
	rep.Exact = len(rep.Baked) == 0

	// Sample past the ends too where NSGo Game's extrapolation, not baked keys, carries the curve.
	lo, sampleHi := first, hi
	if len(rest) == 0 || extrapolated {
		pad := last - first
		if !extrapolated {
			pad /= 4
		} else if cycles > 0 {
			// Past the counted repeats too, where the curve holds.
			pad *= float64(cycles + 1)
		}
		if pad <= 0 {
			pad = 1
		}
		lo, sampleHi = first-pad, max(hi, last)+pad
	}
	rep.SampleStart, rep.SampleEnd, rep.Samples = lo, sampleHi, nsgoCurveSamples
	rep.MaxError, rep.ValueRange = nsgoCurveError(out, kiln, lo, sampleHi)
	return out, rep, nil
}

// nsgoCycleExtrapolate maps a cycles modifier at full influence over all frames to NSGo Game's extrapolation on each side, whose cycleCount limit holds at the end of the last repetition as kiln's count does. A side without cycles shows the curve below the modifier, which NSGo Game's constant extrapolation matches only when nothing else modifies the curve (alone), so otherwise such a modifier is baked.
func nsgoCycleExtrapolate(m FCurveModifier, alone bool) (before, after resource.Extrapolate, ok bool) {
	if m.Kind != FCurveCycles || m.afcvWeighted() {
		return "", "", false
	}
	modes := map[string]resource.Extrapolate{"repeat": resource.ExtrapolateCycle, "offset": resource.ExtrapolateCycleOffset, "mirror": resource.ExtrapolatePingPong}
	if alone {
		modes[afcvCycleModeOff] = resource.ExtrapolateConstant
	}
	before, okB := modes[m.Before]
	after, okA := modes[m.After]
	return before, after, okB && okA && (m.Before != afcvCycleModeOff || m.After != afcvCycleModeOff)
}

// nsgoSetExtrapolation writes before and after to c, as one Extrapolate when they agree, with count, when above 0, limiting each cycling side's repetitions.
func nsgoSetExtrapolation(c *resource.Curve, before, after resource.Extrapolate, count int) {
	if before == after {
		c.Extrapolate = before
	} else {
		c.ExtrapolateBefore, c.ExtrapolateAfter = before, after
	}
	if count > 0 {
		if before != resource.ExtrapolateConstant {
			c.CyclesBefore = count
		}
		if after != resource.ExtrapolateConstant {
			c.CyclesAfter = count
		}
	}
}

// nsgoEase returns the NSGo Game Interp that evaluates a kiln easing the same, within nsgoEaseTolerance; an easing NSGo Game lacks or evaluates with another formula, such as elastic-in-out, reports false, and its segments are baked.
func nsgoEase(curve, dir string) (resource.Interp, bool) {
	suffix := map[string]string{animbvh.EaseDirIn: "_in", animbvh.EaseDirOut: "_out", animbvh.EaseDirInOut: "_in_out"}[dir]
	interp := resource.Interp(curve + suffix)
	if suffix == "" || !interp.Valid() {
		return "", false
	}
	for i := 1; i < 1000; i++ {
		u := float64(i) / 1000
		want, err := animbvh.EvalEaseCurve(curve, dir, u)
		if err != nil || math.Abs(interp.Eval(u)-want) > nsgoEaseTolerance {
			return "", false
		}
	}
	return interp, true
}

// nsgoKeys writes the keys of an unmodified curve segment by segment, baking the segments whose easing NSGo Game cannot evaluate.
func nsgoKeys(keys []MatAnimKey, segs, dirs []string, tangents [][]float64, base func(float64) float64, fps float64) ([]resource.Key, []string) {
	out := []resource.Key{{Time: float32(keys[0].T), Value: float32(keys[0].Value[0])}}
	var baked []string
	for i := 0; i+1 < len(keys); i++ {
		a, b := keys[i], keys[i+1]
		span := b.T - a.T
		prev := &out[len(out)-1]
		next := resource.Key{Time: float32(b.T), Value: float32(b.Value[0])}
		switch segs[i] {
		case "linear":
		case "constant", "step":
			prev.Interp = resource.InterpStep
		case matanimBezier:
			// A cubic Hermite segment is a Bezier with handles a third of the span along the key tangents, which keeps NSGo Game's time curve linear so the two agree exactly.
			prev.Interp = resource.InterpBezier
			prev.Out = &[2]float32{float32(span / 3), float32(tangents[i][0] * span / 3)}
			next.In = &[2]float32{float32(-span / 3), float32(-tangents[i+1][0] * span / 3)}
		default:
			if interp, ok := nsgoEase(segs[i], dirs[i]); ok {
				prev.Interp = interp
				break
			}
			var times []float64
			times = append(times, a.T)
			for k := math.Floor(a.T*fps) + 1; k/fps < b.T; k++ {
				if t := k / fps; float32(t) > float32(times[len(times)-1]) && float32(t) < float32(b.T) {
					times = append(times, t)
				}
			}
			times = append(times, b.T)
			seg := func(t float64) float64 { return base(min(max(t, a.T), b.T)) }
			piece := nsgoBakeKeys(times, seg, false)
			prev.Interp, prev.Out = piece[0].Interp, piece[0].Out
			out = append(out, piece[1:len(piece)-1]...)
			next.In = piece[len(piece)-1].In
			name := segs[i]
			if dirs[i] != "" {
				name += "-" + dirs[i]
			}
			baked = append(baked, fmt.Sprintf("segment %g-%gs (%s, not an NSGo Game easing) baked at %g fps", a.T, b.T, name, fps))
		}
		out = append(out, next)
	}
	return out, baked
}

// nsgoBakeTimes is the fps grid over [first, hi] with the curve's own key times inside it, so kinks at keys stay keys.
func nsgoBakeTimes(keys []MatAnimKey, first, hi, fps float64) []float64 {
	var ts []float64
	for _, t := range afcvBakeTimes(first, hi, fps) {
		ts = append(ts, float64(t))
	}
	for _, k := range keys {
		if k.T > first && k.T < hi {
			ts = append(ts, k.T)
		}
	}
	slices.Sort(ts)
	out := ts[:1]
	for _, t := range ts[1:] {
		if float32(t) > float32(out[len(out)-1]) {
			out = append(out, t)
		}
	}
	return out
}

// nsgoBakeKeys samples f at times into step keys, or into Bezier keys whose handles follow f's one-sided slopes, a third of each span long, so a kink at a key survives and each span is f's cubic Hermite interpolant.
func nsgoBakeKeys(times []float64, f func(float64) float64, step bool) []resource.Key {
	keys := make([]resource.Key, len(times))
	for i, t := range times {
		keys[i] = resource.Key{Time: float32(t), Value: float32(f(t))}
		if step {
			keys[i].Interp = resource.InterpStep
			continue
		}
		if i+1 < len(times) {
			dt := times[i+1] - t
			h := dt * 1e-4
			slope := (-3*f(t) + 4*f(t+h) - f(t+2*h)) / (2 * h)
			keys[i].Interp = resource.InterpBezier
			keys[i].Out = &[2]float32{float32(dt / 3), float32(slope * dt / 3)}
		}
		if i > 0 {
			dt := t - times[i-1]
			h := dt * 1e-4
			slope := (3*f(t) - 4*f(t-h) + f(t-2*h)) / (2 * h)
			keys[i].In = &[2]float32{float32(-dt / 3), float32(-slope * dt / 3)}
		}
	}
	if step {
		return keys
	}
	keys[len(keys)-1].Interp = ""
	// A jump inside or at the start of a span, such as where a repeat restarts, sends the slopes far off; such a span falls back to a straight line when that strays less from f.
	for i := 0; i+1 < len(keys); i++ {
		a, b := keys[i], keys[i+1]
		dt := times[i+1] - times[i]
		var hermite, linear float64
		for _, u := range []float64{0.25, 0.5, 0.75} {
			want := f(times[i] + u*dt)
			hermite = max(hermite, math.Abs(resource.EvalBezierSegment(dt, float64(a.Value), float64(b.Value), a.Out, b.In, u)-want))
			linear = max(linear, math.Abs(float64(a.Value)+(float64(b.Value)-float64(a.Value))*u-want))
		}
		if hermite > linear {
			keys[i].Interp, keys[i].Out, keys[i+1].In = "", nil, nil
		}
	}
	return keys
}

// nsgoCurveError samples kiln's curve and NSGo Game's Curve.Eval over [lo, hi] and returns the largest difference and kiln's value range. Samples on a key time, or on a cycle boundary when the curve repeats, are skipped: where the value jumps there, NSGo Game takes the earlier key's value (a constant segment's start, a cycle's first key) and kiln the later one (the next key, the cycle's last key).
func nsgoCurveError(c *resource.Curve, kiln func(float64) float64, lo, hi float64) (maxErr, valueRange float64) {
	vmin, vmax := math.Inf(1), math.Inf(-1)
	first, last := float64(c.Keys[0].Time), float64(c.Keys[len(c.Keys)-1].Time)
	cycling := func(e resource.Extrapolate) bool {
		return e != resource.ExtrapolateConstant && e != resource.ExtrapolateLinear
	}
	before, after := c.Extrapolation()
	repeats := (cycling(before) || cycling(after)) && last > first
	for i := range nsgoCurveSamples {
		t32 := float32(lo + (hi-lo)*float64(i)/float64(nsgoCurveSamples-1))
		t := float64(t32)
		want := kiln(t)
		vmin, vmax = min(vmin, want), max(vmax, want)
		if _, onKey := slices.BinarySearchFunc(c.Keys, t32, func(k resource.Key, t float32) int { return cmp.Compare(k.Time, t) }); onKey {
			continue
		}
		if x := (t - first) / (last - first); repeats && math.Abs(x-math.Round(x)) < 1e-6 {
			continue
		}
		maxErr = max(maxErr, math.Abs(float64(c.Eval(t32))-want))
	}
	return maxErr, vmax - vmin
}
