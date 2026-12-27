package animrootmotion

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"go.yaml.in/yaml/v3"
)

// DefaultMatAnimClip is the clip matanim writes when none is named.
const DefaultMatAnimClip = "matanim"

// matanimBezier is Blender's default keyframe interpolation: a cubic through the keys with auto-clamped handles, flat at the ends and at every local extreme.
const matanimBezier = "bezier"

// MatAnimKey is one keyframe of a property curve: T in seconds, Value with one float per component, and Ease the interpolation from this key to the next, as Blender's per-key interpolation: linear (default), constant, bezier, or an easing such as sine-in-out or back-out.
type MatAnimKey struct {
	T     float64      `yaml:"t" json:"t"`
	Value MatAnimValue `yaml:"value" json:"value"`
	Ease  string       `yaml:"ease,omitempty" json:"ease,omitempty"`
}

// MatAnimValue is a key's value: a number in YAML for a scalar property, a list for a vector.
type MatAnimValue []float64

// UnmarshalYAML accepts a number or a list of numbers.
func (v *MatAnimValue) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var f float64
		if err := n.Decode(&f); err != nil {
			return err
		}
		*v = MatAnimValue{f}
		return nil
	}
	var list []float64
	if err := n.Decode(&list); err != nil {
		return err
	}
	*v = list
	return nil
}

// MatAnimCurve animates one property: Target as scene.ParsePointerTarget reads it, its keys, and F-curve modifiers in ParseFCurveModifier's syntax, applied top to bottom.
type MatAnimCurve struct {
	Target    string       `yaml:"target" json:"target"`
	Keys      []MatAnimKey `yaml:"keys" json:"keys"`
	Modifiers []string     `yaml:"modifiers,omitempty" json:"modifiers,omitempty"`
}

// MatAnimSpec is a matanim YAML file.
type MatAnimSpec struct {
	Clip   string         `yaml:"clip,omitempty"`
	FPS    float64        `yaml:"fps,omitempty"`
	Curves []MatAnimCurve `yaml:"curves"`
}

// ParseMatAnimYAML decodes a matanim spec strictly: a mapping with clip, fps and curves, or a bare list of curves.
func ParseMatAnimYAML(data []byte) (MatAnimSpec, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return MatAnimSpec{}, err
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return MatAnimSpec{}, errors.New("the file is empty")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var spec MatAnimSpec
	switch root.Content[0].Kind {
	case yaml.SequenceNode:
		if err := dec.Decode(&spec.Curves); err != nil && !errors.Is(err, io.EOF) {
			return spec, err
		}
	case yaml.MappingNode:
		if err := dec.Decode(&spec); err != nil && !errors.Is(err, io.EOF) {
			return spec, err
		}
	default:
		return spec, errors.New("expected a mapping with curves or a list of curves")
	}
	if len(spec.Curves) == 0 {
		return spec, errors.New("no curves defined")
	}
	if spec.FPS != 0 && (math.IsNaN(spec.FPS) || spec.FPS < afcvMinFPS || spec.FPS > afcvMaxFPS) {
		return spec, fmt.Errorf("fps must be between %g and %g, got %g", afcvMinFPS, afcvMaxFPS, spec.FPS)
	}
	for i, c := range spec.Curves {
		if _, err := c.Check(); err != nil {
			return spec, fmt.Errorf("curves[%d]: %w", i, err)
		}
	}
	return spec, nil
}

// ParseMatAnimKey parses one -key rule, "<target> = <t>:<value>[@<ease>]; ... [| <modifier>]...", where a vector value lists its components with commas, e.g. "material:Rune.emissiveFactor = 0:0,0,0; 0.5:1,0.4,0@sine-in-out; 1:0,0,0 | cycles".
func ParseMatAnimKey(rule string) (MatAnimCurve, error) {
	c, err := parseKeyRule(rule)
	if err != nil {
		return MatAnimCurve{}, err
	}
	if _, err := c.Check(); err != nil {
		return MatAnimCurve{}, fmt.Errorf("key %q: %w", rule, err)
	}
	return c, nil
}

// parseKeyRule splits a -key rule into its target, keys and modifiers without checking the target.
func parseKeyRule(rule string) (MatAnimCurve, error) {
	parts := strings.Split(rule, "|")
	target, keys, ok := strings.Cut(parts[0], "=")
	if !ok {
		return MatAnimCurve{}, fmt.Errorf("key %q: want <target> = <t>:<value>; ...", rule)
	}
	c := MatAnimCurve{Target: strings.TrimSpace(target)}
	for _, k := range strings.Split(keys, ";") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		body, ease, _ := strings.Cut(k, "@")
		ts, vs, ok := strings.Cut(body, ":")
		if !ok {
			return MatAnimCurve{}, fmt.Errorf("key %q: %q is not <t>:<value>", rule, k)
		}
		t, err := strconv.ParseFloat(strings.TrimSpace(ts), 64)
		if err != nil {
			return MatAnimCurve{}, fmt.Errorf("key %q: time %q is not a number", rule, strings.TrimSpace(ts))
		}
		key := MatAnimKey{T: t, Ease: strings.TrimSpace(ease)}
		for _, comp := range strings.Split(vs, ",") {
			v, err := strconv.ParseFloat(strings.TrimSpace(comp), 64)
			if err != nil {
				return MatAnimCurve{}, fmt.Errorf("key %q: value %q is not a number", rule, strings.TrimSpace(comp))
			}
			key.Value = append(key.Value, v)
		}
		c.Keys = append(c.Keys, key)
	}
	for _, m := range parts[1:] {
		if m = strings.TrimSpace(m); m != "" {
			c.Modifiers = append(c.Modifiers, m)
		}
	}
	return c, nil
}

// check validates the curve on its own, without a file, and returns its parsed target.
func (c MatAnimCurve) Check() (scenecore2.PointerTarget, error) {
	t, err := scenecore7.ParsePointerTarget(c.Target)
	if err != nil {
		return t, err
	}
	if len(c.Keys) == 0 {
		return t, fmt.Errorf("%s: no keys", c.Target)
	}
	for i, k := range c.Keys {
		if math.IsNaN(k.T) || math.IsInf(k.T, 0) || k.T < 0 {
			return t, fmt.Errorf("%s: key %d time %g must be finite and >= 0", c.Target, i, k.T)
		}
		if i > 0 && k.T <= c.Keys[i-1].T {
			return t, fmt.Errorf("%s: key times must increase, got %g after %g", c.Target, k.T, c.Keys[i-1].T)
		}
		if len(k.Value) != t.Width {
			return t, fmt.Errorf("%s: key at %gs has %d value(s), and %s takes %d", c.Target, k.T, len(k.Value), t.Property, t.Width)
		}
		for _, v := range k.Value {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return t, fmt.Errorf("%s: key at %gs has a non-finite value", c.Target, k.T)
			}
		}
		if _, _, err := matanimEase(k.Ease); err != nil {
			return t, fmt.Errorf("%s: key at %gs: %w", c.Target, k.T, err)
		}
	}
	for _, s := range c.Modifiers {
		m, err := ParseFCurveModifier(s)
		if err != nil {
			return t, fmt.Errorf("%s: %w", c.Target, err)
		}
		if m.Kind == FCurveGenerator && m.Index != nil && *m.Index >= t.Width {
			return t, fmt.Errorf("%s: generator index %d is past its %d component(s)", c.Target, *m.Index, t.Width)
		}
	}
	return t, nil
}

func matanimEase(spec string) (curve, dir string, err error) {
	if strings.EqualFold(strings.TrimSpace(spec), matanimBezier) {
		return matanimBezier, "", nil
	}
	return animbvh.ParseEase(spec)
}

// MatAnimOptions configures ApplyMatAnim.
type MatAnimOptions struct {
	// Clip is the clip to write into, created when the file has none by that name; empty means DefaultMatAnimClip.
	Clip string
	// FPS is the bake rate, and the frame unit of modifier parameters, for curves that are baked; 0 means 30.
	FPS float64
	// End extends baked curves to this time in seconds, so cycles and noise run past the last key.
	End float64
	// Seed seeds noise modifiers.
	Seed   int64
	Curves []MatAnimCurve
}

// MatAnimReport describes what ApplyMatAnim wrote.
type MatAnimReport struct {
	scenecore4.PointerAnimationReport
	FPS float64 `json:"fps"`
	// Baked lists the targets sampled at FPS rather than written key for key.
	Baked []string `json:"baked,omitempty"`
}

// ApplyMatAnimFile reads in, applies o and writes out atomically.
func ApplyMatAnimFile(in, out string, o MatAnimOptions) (MatAnimReport, error) {
	glb, err := os.ReadFile(in)
	if err != nil {
		return MatAnimReport{}, err
	}
	res, rep, err := ApplyMatAnim(glb, o)
	if err != nil {
		return rep, err
	}
	return rep, ManmWriteFileAtomic(out, res)
}

// ApplyMatAnim writes o.Curves into a clip of glb as KHR_animation_pointer channels, as Blender's glTF exporter writes animated material, light and camera properties. A curve whose keys are all linear, or all constant, and that has no modifiers is written key for key with LINEAR or STEP interpolation; any other is sampled at o.FPS from its first key to its last (or o.End), with STEP interpolation when a stepped modifier at full influence is in its stack.
func ApplyMatAnim(glb []byte, o MatAnimOptions) ([]byte, MatAnimReport, error) {
	rep := MatAnimReport{FPS: o.FPS}
	if rep.FPS == 0 {
		rep.FPS = afcvDefaultFPS
	}
	if math.IsNaN(rep.FPS) || rep.FPS < afcvMinFPS || rep.FPS > afcvMaxFPS {
		return nil, rep, fmt.Errorf("fps must be between %g and %g, got %g", afcvMinFPS, afcvMaxFPS, rep.FPS)
	}
	if math.IsNaN(o.End) || math.IsInf(o.End, 0) || o.End < 0 {
		return nil, rep, fmt.Errorf("end must be a time >= 0, got %g", o.End)
	}
	clip := o.Clip
	if clip == "" {
		clip = DefaultMatAnimClip
	}
	if len(o.Curves) == 0 {
		return nil, rep, errors.New("no curves to write")
	}
	tracks := make([]scenecore4.PointerTrack, 0, len(o.Curves))
	for _, c := range o.Curves {
		target, err := c.Check()
		if err != nil {
			return nil, rep, err
		}
		tr, baked, err := matanimTrack(c, target, rep.FPS, o.End, o.Seed)
		if err != nil {
			return nil, rep, err
		}
		if baked {
			rep.Baked = append(rep.Baked, target.String())
		}
		tracks = append(tracks, tr)
	}
	out, prep, err := scenecore8.WritePointerAnimationGLB(glb, clip, tracks)
	rep.PointerAnimationReport = prep
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// matanimTrack turns a checked curve into keyed values, baking it when glTF's LINEAR or STEP cannot carry its interpolation or modifiers exactly.
func matanimTrack(c MatAnimCurve, target scenecore2.PointerTarget, fps, end float64, seed int64) (scenecore4.PointerTrack, bool, error) {
	tr := scenecore4.PointerTrack{Target: target, Interpolation: "LINEAR"}
	mods := make([]FCurveModifier, len(c.Modifiers))
	for i, s := range c.Modifiers {
		mods[i], _ = ParseFCurveModifier(s)
	}
	segs := make([]string, len(c.Keys))
	dirs := make([]string, len(c.Keys))
	allLinear, allConstant := true, true
	for i, k := range c.Keys {
		segs[i], dirs[i], _ = matanimEase(k.Ease)
		if i == len(c.Keys)-1 {
			break
		}
		allLinear = allLinear && segs[i] == "linear"
		allConstant = allConstant && (segs[i] == "constant" || segs[i] == "step")
	}
	if len(mods) == 0 && (allLinear || allConstant) && end <= c.Keys[len(c.Keys)-1].T {
		if allConstant && len(c.Keys) > 1 {
			tr.Interpolation = "STEP"
		}
		for _, k := range c.Keys {
			tr.Times = append(tr.Times, float32(k.T))
			for _, v := range k.Value {
				tr.Values = append(tr.Values, float32(v))
			}
		}
		return tr, false, nil
	}

	tangents := matanimTangents(c.Keys)
	curve := afcvCurve(func(t float64) []float64 { return matanimEval(c.Keys, segs, dirs, tangents, t) })
	first, last := c.Keys[0].T, c.Keys[len(c.Keys)-1].T
	curve, stepped := afcvApplyStack(curve, mods, afcvSpan{fps: fps, first: first, last: last, start: first, end: max(last, end)}, func(mi int) uint64 {
		return afcvMix(afcvMix(uint64(seed), afcvHashString(target.String())), uint64(mi))
	})
	if stepped {
		tr.Interpolation = "STEP"
	}
	times := afcvBakeTimes(first, max(last, end), fps)
	if len(times)*target.Width > afcvMaxBakeKeys {
		return tr, true, fmt.Errorf("%s: baking %d keys exceeds %d values; lower -fps or -end", c.Target, len(times), afcvMaxBakeKeys)
	}
	tr.Times = times
	for _, t := range times {
		for _, v := range curve(float64(t)) {
			tr.Values = append(tr.Values, float32(v))
		}
	}
	return tr, true, nil
}

// matanimEval samples keys at t, holding the first and last values outside them as Blender's constant extrapolation does.
func matanimEval(keys []MatAnimKey, segs, dirs []string, tangents [][]float64, t float64) []float64 {
	n := len(keys)
	if t <= keys[0].T {
		return append([]float64(nil), keys[0].Value...)
	}
	if t >= keys[n-1].T {
		return append([]float64(nil), keys[n-1].Value...)
	}
	i := 0
	for i < n-2 && t >= keys[i+1].T {
		i++
	}
	a, b := keys[i], keys[i+1]
	span := b.T - a.T
	u := (t - a.T) / span
	out := make([]float64, len(a.Value))
	switch segs[i] {
	case "constant", "step":
		copy(out, a.Value)
	case matanimBezier:
		h00 := 2*u*u*u - 3*u*u + 1
		h10 := u*u*u - 2*u*u + u
		h01 := -2*u*u*u + 3*u*u
		h11 := u*u*u - u*u
		for c := range out {
			out[c] = h00*a.Value[c] + h10*span*tangents[i][c] + h01*b.Value[c] + h11*span*tangents[i+1][c]
		}
	default:
		w, _ := animbvh.EvalEaseCurve(segs[i], dirs[i], u)
		for c := range out {
			out[c] = a.Value[c] + w*(b.Value[c]-a.Value[c])
		}
	}
	return out
}

// matanimTangents are the slopes of auto-clamped Bezier handles at each key: the slope between its neighbours, flat at the first and last keys and wherever a component peaks or dips, so the curve never overshoots its keys.
func matanimTangents(keys []MatAnimKey) [][]float64 {
	out := make([][]float64, len(keys))
	for i := range keys {
		out[i] = make([]float64, len(keys[i].Value))
		if i == 0 || i == len(keys)-1 {
			continue
		}
		p, k, nx := keys[i-1], keys[i], keys[i+1]
		for c := range out[i] {
			d0, d1 := k.Value[c]-p.Value[c], nx.Value[c]-k.Value[c]
			if d0*d1 <= 0 {
				continue
			}
			out[i][c] = (nx.Value[c] - p.Value[c]) / (nx.T - p.T)
		}
	}
	return out
}
