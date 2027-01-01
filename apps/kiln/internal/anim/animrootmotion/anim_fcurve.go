package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// F-curve modifier kinds, named after Blender's Graph Editor modifiers.
const (
	FCurveStepped = "stepped"
	FCurveNoise   = "noise"
	FCurveCycles  = "cycles"
)

const (
	afcvDefaultFPS   = 30.0
	afcvMinFPS       = 1.0
	afcvMaxFPS       = 240.0
	afcvMinInferFPS  = 12.0
	afcvMaxDepth     = 8
	afcvMaxBakeKeys  = 1_000_000
	afcvFrameEps     = 1e-6
	afcvMinKeyDelta  = 1e-4
	afcvCycleModeOff = "none"
)

// afcvKeySlack is how many frames a key time rounded to float32 may lie before the frame it stands for.
const afcvKeySlack = 1e-3

// FCurveModifier is one modifier of a stack applied by ApplyFCurveStackGLB. Parameters follow
// Blender's: Step and Offset are in frames, Scale is the noise feature size in frames.
type FCurveModifier struct {
	Kind string `json:"kind"`
	// Stepped: hold the curve for Step frames, blocks starting at Offset. Noise: shift along time.
	Step   float64 `json:"step,omitempty"`
	Offset float64 `json:"offset,omitempty"`
	// Noise: value += strength * n, n in [-0.5, 0.5]; rotations take it as a local angle in radians.
	Scale    float64 `json:"scale,omitempty"`
	Strength float64 `json:"strength,omitempty"`
	Phase    float64 `json:"phase,omitempty"`
	Depth    int     `json:"depth,omitempty"`
	// Cycles: none, repeat, offset or mirror outside the keyed range; Count 0 repeats without end.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Count  int    `json:"count,omitempty"`
	// Generator: Coefficients c0, c1, ... of a polynomial in the frame number; Index picks one component (or local rotation axis), nil all.
	Coefficients []float64 `json:"coefficients,omitempty"`
	Additive     bool      `json:"additive,omitempty"`
	Index        *int      `json:"index,omitempty"`
	// Smooth: Iterations Gaussian passes over a Window of frames, rounded up to an odd count of at least 3.
	Iterations int `json:"iterations,omitempty"`
	Window     int `json:"window,omitempty"`
	// Limits: min and max of every component, minx to maxz of one; rotations take degrees of intrinsic XYZ Euler angles.
	Bounds map[string]float64 `json:"bounds,omitempty"`
	// Envelope: weights over frames, linear between keys, scaling the change from the rest value.
	Keys []FCurveEnvelopeKey `json:"keys,omitempty"`
	// Every kind: Influence in [0, 1] (nil is 1) and an optional Start-End frame range ramped over BlendIn and BlendOut frames.
	Influence *float64 `json:"influence,omitempty"`
	Start     *float64 `json:"start,omitempty"`
	End       *float64 `json:"end,omitempty"`
	BlendIn   float64  `json:"blendIn,omitempty"`
	BlendOut  float64  `json:"blendOut,omitempty"`
}

// ParseFCurveModifier parses "kind[:key=value,...]", e.g. "stepped:step=2", "noise:strength=0.02,scale=4"
// "cycles:mode=offset", "generator:c0=0,c1=0.1,additive=true", "smooth:iterations=2", "limits:minx=-20,maxx=20" or "envelope:keys=0:0/10:1". Omitted parameters take Blender's defaults.
func ParseFCurveModifier(spec string) (FCurveModifier, error) {
	kind, rest, _ := strings.Cut(strings.TrimSpace(spec), ":")
	m := FCurveModifier{Kind: strings.ToLower(strings.TrimSpace(kind))}
	switch m.Kind {
	case FCurveStepped:
		m.Step = 2
	case FCurveNoise:
		m.Scale, m.Strength, m.Phase = 1, 1, 1
	case FCurveCycles:
		m.Before, m.After = "repeat", "repeat"
	case FCurveSmooth:
		m.Iterations, m.Window = 1, 5
	case FCurveGenerator, FCurveLimits, FCurveEnvelope:
	default:
		return m, fmt.Errorf("unknown modifier %q in %q (want stepped, noise, cycles, generator, smooth, limits or envelope)", kind, spec)
	}
	if strings.TrimSpace(rest) == "" {
		if m.Kind == FCurveGenerator {
			m.Coefficients = []float64{0, 1}
		}
		if err := m.Validate(); err != nil {
			return m, fmt.Errorf("modifier %q: %w", spec, err)
		}
		return m, nil
	}
	for _, kv := range strings.Split(rest, ",") {
		key, val, ok := strings.Cut(kv, "=")
		key, val = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(val)
		if !ok || key == "" || val == "" {
			return m, fmt.Errorf("modifier %q: parameter %q is not key=value", spec, kv)
		}
		if err := afcvSetParam(&m, key, val); err != nil {
			return m, fmt.Errorf("modifier %q: %w", spec, err)
		}
	}
	if m.Kind == FCurveGenerator && m.Coefficients == nil {
		m.Coefficients = []float64{0, 1}
	}
	return m, m.Validate()
}

func afcvSetParam(m *FCurveModifier, key, val string) error {
	if ok, err := afcvSetSharedParam(m, key, val); ok {
		return err
	}
	if ok, err := afcvSetShapeParam(m, key, val); ok {
		return err
	}
	num := func(dst *float64) error {
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("%s must be a finite number, got %q", key, val)
		}
		*dst = f
		return nil
	}
	integer := func(dst *int) error {
		n, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("%s must be an integer, got %q", key, val)
		}
		*dst = n
		return nil
	}
	cycleMode := func(dst *string) error {
		switch v := strings.ToLower(val); v {
		case afcvCycleModeOff, "repeat", "offset", "mirror":
			*dst = v
			return nil
		}
		return fmt.Errorf("%s must be none, repeat, offset or mirror, got %q", key, val)
	}
	switch m.Kind + "." + key {
	case "stepped.step":
		return num(&m.Step)
	case "stepped.offset", "noise.offset":
		return num(&m.Offset)
	case "noise.scale":
		return num(&m.Scale)
	case "noise.strength":
		return num(&m.Strength)
	case "noise.phase":
		return num(&m.Phase)
	case "noise.depth":
		return integer(&m.Depth)
	case "cycles.mode":
		if err := cycleMode(&m.Before); err != nil {
			return err
		}
		m.After = m.Before
		return nil
	case "cycles.before":
		return cycleMode(&m.Before)
	case "cycles.after":
		return cycleMode(&m.After)
	case "cycles.count":
		return integer(&m.Count)
	}
	return fmt.Errorf("unknown %s parameter %q", m.Kind, key)
}

func (m FCurveModifier) Validate() error {
	switch m.Kind {
	case FCurveStepped:
		if m.Step <= 0 {
			return fmt.Errorf("stepped step must be > 0 frames, got %g", m.Step)
		}
	case FCurveNoise:
		if m.Scale <= 0 {
			return fmt.Errorf("noise scale must be > 0 frames, got %g", m.Scale)
		}
		if m.Strength < 0 {
			return fmt.Errorf("noise strength must be >= 0, got %g", m.Strength)
		}
		if m.Depth < 0 || m.Depth > afcvMaxDepth {
			return fmt.Errorf("noise depth must be in [0, %d], got %d", afcvMaxDepth, m.Depth)
		}
	case FCurveCycles:
		if m.Count < 0 {
			return fmt.Errorf("cycles count must be >= 0, got %d", m.Count)
		}
	case FCurveGenerator:
	case FCurveSmooth, FCurveLimits, FCurveEnvelope:
		if err := m.validateShape(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown modifier %q", m.Kind)
	}
	return m.validateShared()
}

// FCurveStackOptions configures ApplyFCurveStackGLB.
type FCurveStackOptions struct {
	// Clip names the clip to modify; empty modifies every clip.
	Clip string
	// Node is comma-separated joint globs (animcore.MatchJoint) over node names; empty matches every node.
	Node string
	// Mask restricts the modifiers to the bones animcore.ResolveBoneMask finds for it, a preset (upper_body, lower_body, arms, head, spine) or bone names, in place of Node.
	Mask string
	// MaskChildren expands the bone names in Mask to their descendants.
	MaskChildren bool
	// Map maps humanoid roles to the rig's bones for a mask preset; nil infers it.
	Map *anim3d.BoneMap
	// Paths is a comma-separated subset of translation, rotation, scale and weights, or "all" (default).
	Paths string
	// FPS is the bake rate; 0 infers it from each clip's closest keys, falling back to 30.
	FPS float64
	// End extends the bake to this time in seconds when it is past the clip's end, so cycles can repeat.
	End float64
	// Seed decorrelates noise; the same seed always gives the same curves.
	Seed int64
	// Modifiers apply top to bottom: each one modifies the curve the ones above it produced.
	Modifiers []FCurveModifier
}

// FCurveClip reports one modified clip.
type FCurveClip struct {
	Name     string  `json:"name"`
	FPS      float64 `json:"fps"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Channels int     `json:"channels"`
	Keys     int     `json:"keys"`
}

// FCurveStackReport summarizes ApplyFCurveStackGLB.
type FCurveStackReport struct {
	Input            string           `json:"input"`
	Output           string           `json:"output"`
	Modifiers        []FCurveModifier `json:"modifiers"`
	MaskedBones      []string         `json:"maskedBones,omitempty"`
	ChannelsModified int              `json:"channelsModified"`
	KeyframesBefore  int              `json:"keyframesBefore"`
	KeyframesAfter   int              `json:"keyframesAfter"`
	Clips            []FCurveClip     `json:"clips"`
}

// ApplyFCurveStackGLB applies a Blender-style F-curve modifier stack to the matching animation
// channels of inPath, bakes each modified channel into keys at the clip's frame rate and writes
// outPath atomically. Unmatched clips and channels are carried over.
func ApplyFCurveStackGLB(inPath, outPath string, opts FCurveStackOptions) (FCurveStackReport, error) {
	var rep FCurveStackReport
	if strings.TrimSpace(inPath) == "" || strings.TrimSpace(outPath) == "" {
		return rep, errors.New("fcurve: input and output paths are required")
	}
	if len(opts.Modifiers) == 0 {
		return rep, errors.New("fcurve: at least one modifier is required")
	}
	for _, m := range opts.Modifiers {
		if err := m.Validate(); err != nil {
			return rep, fmt.Errorf("fcurve: %w", err)
		}
	}
	if opts.FPS != 0 && (math.IsNaN(opts.FPS) || opts.FPS < afcvMinFPS || opts.FPS > afcvMaxFPS) {
		return rep, fmt.Errorf("fcurve: fps must be 0 or in [%g, %g], got %v", afcvMinFPS, afcvMaxFPS, opts.FPS)
	}
	if math.IsNaN(opts.End) || math.IsInf(opts.End, 0) || opts.End < 0 {
		return rep, fmt.Errorf("fcurve: end must be a finite time >= 0, got %v", opts.End)
	}
	globs := animcore.SplitJoints(opts.Node)
	if len(globs) == 0 {
		globs = []string{"*"}
	}
	paths, err := ParseFCurvePaths(opts.Paths)
	if err != nil {
		return rep, fmt.Errorf("fcurve: %w", err)
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("fcurve: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("fcurve: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("fcurve: input GLB contains no animations")
	}
	targetIdx := -1
	if name := strings.TrimSpace(opts.Clip); name != "" {
		if targetIdx = animcore.FindClipIndex(doc, name); targetIdx < 0 {
			return rep, diag.Usagef("fcurve: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}
	if opts.Mask != "" && strings.TrimSpace(opts.Node) != "" {
		return rep, errors.New("fcurve: a mask and node globs both pick the nodes; give one")
	}
	named := func(node int) bool { return animcore.MatchAnyJoint(globs, doc.Nodes[node].Name) }
	picked := strings.Join(globs, ",")
	if opts.Mask != "" {
		rig, err := anim3d.NewRigAllSkins(doc)
		if err != nil {
			return rep, fmt.Errorf("fcurve: %w", err)
		}
		masked, names, err := animcore.ResolveBoneMask(doc, rig, opts.Map, opts.Mask, opts.MaskChildren)
		if err != nil {
			return rep, diag.Usagef("fcurve: %v", err)
		}
		rep.MaskedBones = names
		named = func(node int) bool { return node < len(masked) && masked[node] }
		picked = opts.Mask
	}
	matches := func(ch gltf.AnimationChannel) bool {
		if !paths[string(ch.Path)] || len(ch.Times) == 0 || ch.Stride <= 0 {
			return false
		}
		if ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
			return false
		}
		return named(ch.TargetNode)
	}

	rep.Input, rep.Output, rep.Modifiers = inPath, outPath, opts.Modifiers
	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	for ai, a := range doc.Animations {
		hit := false
		for _, ch := range a.Channels {
			hit = hit || matches(ch)
		}
		if (targetIdx >= 0 && ai != targetIdx) || !hit {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		fps := opts.FPS
		if fps == 0 {
			fps = afcvInferFPS(a)
		}
		start, last := afcvClipRange(a)
		end := math.Max(last, opts.End)
		times := afcvBakeTimes(start, end, fps)
		if len(times) > afcvMaxBakeKeys {
			return rep, fmt.Errorf("fcurve: clip %q would bake %d keys per channel at %g fps; lower -fps or -end", a.Name, len(times), fps)
		}

		extracted := animslice.AsliceExtractClip(a)
		clip := FCurveClip{Name: a.Name, FPS: animcore.R6(fps), Start: animcore.R6(start), End: animcore.R6(end)}
		ci := 0
		for _, ch := range a.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue // asliceExtractClip drops these too
			}
			rep.KeyframesBefore += len(ch.Times)
			if matches(ch) {
				if err := afcvCheckIndex(ch, opts.Modifiers, doc.Nodes[ch.TargetNode].Name); err != nil {
					return rep, fmt.Errorf("fcurve: %w", err)
				}
				extracted.Channels[ci] = afcvBakeChannel(ch, opts, fps, times, afcvRestValue(doc, ch.TargetNode, ch.Path))
				clip.Channels++
				clip.Keys += len(times)
			}
			rep.KeyframesAfter += len(extracted.Channels[ci].Times)
			ci++
		}
		rep.ChannelsModified += clip.Channels
		rep.Clips = append(rep.Clips, clip)
		entry := animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &extracted}
		// The events of a cycled clip fire in every cycle; its pointer channels keep playing once.
		if entry.Events = afcvCycleEvents(ai, opts.Modifiers, start, last, end); entry.Events != nil {
			entry.Pointers = []animcore.PointerSpan{{Anim: ai, To: last, Scale: 1}}
		}
		entries = append(entries, entry)
	}
	if rep.ChannelsModified == 0 {
		return rep, fmt.Errorf("fcurve: no %s channel of a node matching %q", afcvPathList(paths), picked)
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("fcurve: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("fcurve: verify output glb: %w", err)
	}
	if err := asnpWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("fcurve: write %q: %w", outPath, err)
	}
	return rep, nil
}

// ParseFCurvePaths parses a comma-separated list of translation, rotation, scale and weights;
// empty or "all" selects all four.
func ParseFCurvePaths(raw string) (map[string]bool, error) {
	all := []string{"translation", "rotation", "scale", "weights"}
	out := map[string]bool{}
	for _, tok := range strings.Split(raw, ",") {
		switch name := strings.ToLower(strings.TrimSpace(tok)); name {
		case "", "all":
			for _, p := range all {
				out[p] = true
			}
		case "translation", "rotation", "scale", "weights":
			out[name] = true
		default:
			return nil, fmt.Errorf("unknown path %q (want translation, rotation, scale, weights or all)", tok)
		}
	}
	return out, nil
}

func afcvPathList(paths map[string]bool) string {
	var out []string
	for _, p := range []string{"translation", "rotation", "scale", "weights"} {
		if paths[p] {
			out = append(out, p)
		}
	}
	return strings.Join(out, "/")
}

// afcvInferFPS reads the frame rate from the closest pair of keys in the clip, which a baked or
// frame-keyed clip places one frame apart; sparse hand keys fall back to 30.
func afcvInferFPS(a gltf.Animation) float64 {
	minDelta := math.Inf(1)
	for _, ch := range a.Channels {
		for i := 1; i < len(ch.Times); i++ {
			if d := float64(ch.Times[i]) - float64(ch.Times[i-1]); d > afcvMinKeyDelta && d < minDelta {
				minDelta = d
			}
		}
	}
	fps := math.Round(1 / minDelta)
	if math.IsInf(minDelta, 1) || fps < afcvMinInferFPS || fps > afcvMaxFPS {
		return afcvDefaultFPS
	}
	return fps
}

func afcvClipRange(a gltf.Animation) (float64, float64) {
	start, end := math.Inf(1), math.Inf(-1)
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 {
			continue
		}
		start = math.Min(start, float64(ch.Times[0]))
		end = math.Max(end, float64(ch.Times[len(ch.Times)-1]))
	}
	return start, end
}

// afcvBakeTimes returns every whole frame of the fps grid inside [start, end] plus both ends.
func afcvBakeTimes(start, end, fps float64) []float32 {
	times := []float32{float32(start)}
	for k := math.Ceil(start*fps - afcvFrameEps); k <= math.Floor(end*fps+afcvFrameEps); k++ {
		if t := float32(k / fps); t > times[len(times)-1] {
			times = append(times, t)
		}
	}
	if t := float32(end); t > times[len(times)-1] {
		times = append(times, t)
	}
	return times
}

// afcvCurve evaluates a channel's value at a time in seconds.
type afcvCurve func(t float64) []float64

func afcvBakeChannel(ch gltf.AnimationChannel, opts FCurveStackOptions, fps float64, times []float32, rest []float64) animcore.AsliceChannel {
	p := string(ch.Path)
	curve := afcvCurve(func(t float64) []float64 {
		v := animcore.SampleOrigChannelFlat(ch, float32(t))
		out := make([]float64, len(v))
		for i, x := range v {
			out[i] = float64(x)
		}
		return out
	})
	first, last := float64(ch.Times[0]), float64(ch.Times[len(ch.Times)-1])
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	span := afcvSpan{fps: fps, first: first, last: last, start: float64(times[0]), end: float64(times[len(times)-1]), rotation: p == "rotation", rest: rest}
	curve, stepped := afcvApplyStack(curve, opts.Modifiers, span, func(mi int) uint64 {
		return afcvMix(afcvMix(afcvMix(uint64(opts.Seed), uint64(ch.TargetNode)), afcvHashString(p)), uint64(mi))
	})
	if stepped {
		interp = "STEP"
	}

	vals := make([]float32, 0, len(times)*ch.Stride)
	for _, t := range times {
		for _, v := range curve(float64(t)) {
			vals = append(vals, float32(v))
		}
	}
	if p == "rotation" {
		arespNormalizeAndUnwrapQuats(vals)
	}
	return animcore.AsliceChannel{Node: ch.TargetNode, Path: p, Interpolation: interp, Times: times, Values: vals, Stride: ch.Stride}
}

// afcvApplyStack applies mods top to bottom to curve, seeding the noise of modifier mi with seed(mi); stepped reports an unweighted stepped modifier, whose held values bake as STEP keys.
func afcvApplyStack(curve afcvCurve, mods []FCurveModifier, s afcvSpan, seed func(mi int) uint64) (out afcvCurve, stepped bool) {
	fps, rotation := s.fps, s.rotation
	for mi, m := range mods {
		before := curve
		switch m.Kind {
		case FCurveStepped:
			curve = afcvSteppedWeighted(curve, m, fps)
			stepped = stepped || !m.afcvWeighted()
			continue // influence already applied to time
		case FCurveNoise:
			curve = afcvNoise(curve, m, fps, rotation, seed(mi))
		case FCurveCycles:
			curve = afcvCycles(curve, m, s.first, s.last, rotation)
		case FCurveGenerator:
			curve = afcvGenerator(curve, m, fps, rotation)
		case FCurveSmooth:
			curve = afcvSmooth(curve, m, s)
		case FCurveLimits:
			curve = afcvLimits(curve, m, rotation)
		case FCurveEnvelope:
			curve = afcvEnvelope(curve, m, s)
		}
		curve = afcvBlend(before, curve, m, fps, rotation)
	}
	return curve, stepped
}

// afcvStepped holds the curve for whole blocks of m.Step frames, as Blender's Stepped Interpolation.
func afcvStepped(prev afcvCurve, m FCurveModifier, fps float64) afcvCurve {
	return func(t float64) []float64 {
		frame := t * fps
		block := math.Floor((frame - m.Offset + afcvKeySlack) / m.Step)
		return prev((block*m.Step + m.Offset) / fps)
	}
}

// afcvNoise adds fractal value noise in [-strength/2, strength/2]: per component for vectors and
// weights, and as a local rotation of up to that many radians about each axis for quaternions.
func afcvNoise(prev afcvCurve, m FCurveModifier, fps float64, rotation bool, seed uint64) afcvCurve {
	return func(t float64) []float64 {
		v := prev(t)
		x := (t*fps-m.Offset)/m.Scale + m.Phase
		n := func(c int) float64 { return m.Strength * afcvFractal(afcvMix(seed, uint64(c)), x, m.Depth) }
		if !rotation {
			for c := range v {
				v[c] += n(c)
			}
			return v
		}
		q := afcvQuat(v).Mul(animcore.AfcvExpMap(n(0), n(1), n(2))).Norm()
		return []float64{q.X, q.Y, q.Z, q.W}
	}
}

// afcvCycles repeats the keyed range [first, last] outside itself, as Blender's Cycles modifier.
// Offset mode stacks the change across one cycle onto each repeat; mirror plays odd cycles backwards.
func afcvCycles(prev afcvCurve, m FCurveModifier, first, last float64, rotation bool) afcvCurve {
	span := last - first
	if span <= afcvFrameEps {
		return prev
	}
	return func(t float64) []float64 {
		mode, d, after := m.After, t-last, true
		if t < first {
			mode, d, after = m.Before, first-t, false
		}
		if d <= 0 || mode == afcvCycleModeOff {
			return prev(t)
		}
		n := math.Floor(d / span)
		local := d - n*span
		if local < afcvFrameEps*span {
			local, n = span, n-1
		}
		n++ // cycles away from the keyed range, starting at 1
		if m.Count > 0 && n > float64(m.Count) {
			local, n = span, float64(m.Count)
		}
		// Sample time inside the keyed range: repeats restart at the near end, mirrors turn back.
		odd := math.Mod(n, 2) == 1
		var at float64
		switch {
		case mode == "mirror" && odd && after:
			at = last - local
		case mode == "mirror" && odd:
			at = first + local
		case after:
			at = first + local
		default:
			at = last - local
		}
		v := prev(at)
		if mode != "offset" {
			return v
		}
		lo, hi := prev(first), prev(last)
		sign := 1.0
		if !after {
			sign = -1
		}
		if rotation {
			delta := afcvQuat(hi).Mul(afcvQuat(lo).Conj())
			q := delta.Pow(sign * n).Mul(afcvQuat(v)).Norm()
			return []float64{q.X, q.Y, q.Z, q.W}
		}
		for c := range v {
			v[c] += sign * n * (hi[c] - lo[c])
		}
		return v
	}
}

func afcvQuat(v []float64) animcore.Quat64 {
	return animcore.Quat64{X: v[0], Y: v[1], Z: v[2], W: v[3]}.Norm()
}

// afcvFractal sums depth+1 octaves of value noise, normalized so the result stays in [-0.5, 0.5].
func afcvFractal(seed uint64, x float64, depth int) float64 {
	sum, norm, amp, freq := 0.0, 0.0, 1.0, 1.0
	for o := 0; o <= depth; o++ {
		sum += amp * afcvValueNoise(afcvMix(seed, uint64(o)), x*freq)
		norm += amp
		amp, freq = amp/2, freq*2
	}
	return sum / norm
}

// afcvValueNoise interpolates seeded lattice values in [-0.5, 0.5] with a smootherstep, so it is
// continuous, never leaves that range and is not zero on whole frames.
func afcvValueNoise(seed uint64, x float64) float64 {
	i := math.Floor(x)
	f := x - i
	lattice := func(k float64) float64 {
		return float64(afcvMix(seed, uint64(int64(k)))>>11)/float64(1<<53) - 0.5
	}
	u := f * f * f * (f*(f*6-15) + 10)
	a, b := lattice(i), lattice(i+1)
	return a + (b-a)*u
}

// afcvMix is a SplitMix64 finalizer over a combined seed.
func afcvMix(a, b uint64) uint64 {
	z := a ^ (b + 0x9E3779B97F4A7C15 + (a << 6) + (a >> 2))
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func afcvHashString(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint64(s[i])) * 1099511628211
	}
	return h
}

type arespQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

func arespCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func arespQuatNorm(q arespQuat) arespQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return arespQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return arespQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func arespNormalizeAndUnwrapQuats(vals []float32) {
	for i := 0; i+3 < len(vals); i += 4 {
		q := arespQuatNorm(arespQuat{
			X: float64(vals[i]),
			Y: float64(vals[i+1]),
			Z: float64(vals[i+2]),
			W: float64(vals[i+3]),
		})
		vals[i] = arespCleanZero(float32(q.X))
		vals[i+1] = arespCleanZero(float32(q.Y))
		vals[i+2] = arespCleanZero(float32(q.Z))
		vals[i+3] = arespCleanZero(float32(q.W))
	}
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = arespCleanZero(-vals[i])
			vals[i+1] = arespCleanZero(-vals[i+1])
			vals[i+2] = arespCleanZero(-vals[i+2])
			vals[i+3] = arespCleanZero(-vals[i+3])
		}
	}
}
