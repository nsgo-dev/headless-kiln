package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// MorphCurveType identifies a procedural or keyframed curve used to drive a morph target weight.
type MorphCurveType string

const (
	MorphCurvePulse   MorphCurveType = "pulse"
	MorphCurveBreathe MorphCurveType = "breathe"
	MorphCurveBlink   MorphCurveType = "blink"
	MorphCurveTalk    MorphCurveType = "talk"
	MorphCurveRamp    MorphCurveType = "ramp"
	MorphCurveKeys    MorphCurveType = "keys"
)

const (
	// DefaultMorphAnimClip is the default animation clip name created by GenerateMorphAnimGLB.
	DefaultMorphAnimClip = "morph_anim"
	// DefaultMorphAnimDuration is the default animation duration in seconds.
	DefaultMorphAnimDuration = 2.0
	// DefaultMorphAnimFPS is the default sampling rate in keyframes per second.
	DefaultMorphAnimFPS = 30.0
	// DefaultMorphAnimAmplitude is the default peak morph weight.
	DefaultMorphAnimAmplitude = 1.0
	// DefaultMorphAnimCycles is the default number of curve cycles per clip duration.
	DefaultMorphAnimCycles = 1
)

var manmCurveTypes = []MorphCurveType{
	MorphCurvePulse,
	MorphCurveBreathe,
	MorphCurveBlink,
	MorphCurveTalk,
	MorphCurveRamp,
	MorphCurveKeys,
}

// ListMorphCurveTypes returns all supported MorphCurveType values in stable order.
func ListMorphCurveTypes() []MorphCurveType {
	return slices.Clone(manmCurveTypes)
}

// ParseMorphCurveType parses a morph curve name (case-insensitive).
func ParseMorphCurveType(raw string) (MorphCurveType, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	switch MorphCurveType(norm) {
	case MorphCurvePulse, MorphCurveBreathe, MorphCurveBlink, MorphCurveTalk, MorphCurveRamp, MorphCurveKeys:
		return MorphCurveType(norm), nil
	default:
		names := make([]string, len(manmCurveTypes))
		for i, c := range manmCurveTypes {
			names[i] = string(c)
		}
		return "", fmt.Errorf("morphanim: unknown curve %q (want one of %s)", raw, strings.Join(names, ", "))
	}
}

// MorphKeyframe is one explicit (time, weight) sample for MorphCurveKeys.
type MorphKeyframe struct {
	Time   float64 `json:"time"`
	Weight float64 `json:"weight"`
}

// ParseMorphKeyframes parses comma-separated "t:w" pairs (e.g. "0:0,0.5:1,1.0:0").
func ParseMorphKeyframes(spec string) ([]MorphKeyframe, error) {
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" {
		return nil, errors.New("morphanim: keys must not be empty (want t:w,t:w,...)")
	}
	parts := strings.Split(trimmed, ",")
	out := make([]MorphKeyframe, 0, len(parts))
	for _, raw := range parts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return nil, fmt.Errorf("morphanim: empty keyframe entry in %q", spec)
		}
		tStr, wStr, ok := strings.Cut(entry, ":")
		if !ok {
			return nil, fmt.Errorf("morphanim: invalid keyframe %q (want t:w)", entry)
		}
		tVal, err := strconv.ParseFloat(strings.TrimSpace(tStr), 64)
		if err != nil || math.IsNaN(tVal) || math.IsInf(tVal, 0) || tVal < 0 {
			return nil, fmt.Errorf("morphanim: invalid keyframe time %q in %q", tStr, entry)
		}
		wVal, err := strconv.ParseFloat(strings.TrimSpace(wStr), 64)
		if err != nil || math.IsNaN(wVal) || math.IsInf(wVal, 0) {
			return nil, fmt.Errorf("morphanim: invalid keyframe weight %q in %q", wStr, entry)
		}
		out = append(out, MorphKeyframe{Time: tVal, Weight: wVal})
	}
	return out, nil
}

// MorphAnimOptions configures GenerateMorphAnimGLB.
type MorphAnimOptions struct {
	// Clip is the name of the generated animation clip (default "morph_anim").
	Clip string
	// Target is a morph target name from mesh.extras.targetNames or a 0-based integer index; empty selects target 0.
	Target string
	// Curve selects the weight envelope curve (default MorphCurveBreathe).
	Curve MorphCurveType
	// Duration is the clip length in seconds (default 2.0).
	Duration float64
	// FPS is the sampling rate in keyframes per second (default 30.0).
	FPS float64
	// Amplitude is the peak morph weight in [0, 1] (default 1.0).
	Amplitude float64
	// Cycles is the number of curve cycles over Duration (default 1).
	Cycles int
	// Keys holds explicit (time, weight) keyframes used when Curve == MorphCurveKeys.
	Keys []MorphKeyframe
	// Replace replaces an existing animation with the same name instead of appending.
	Replace bool
}

// MorphAnimReport summarizes a generated morph target weight animation clip.
type MorphAnimReport struct {
	Input           string         `json:"input"`
	Output          string         `json:"output"`
	Clip            string         `json:"clip"`
	NodeIndex       int            `json:"nodeIndex"`
	TargetIndex     int            `json:"targetIndex"`
	TargetName      string         `json:"targetName"`
	TargetCount     int            `json:"targetCount"`
	Curve           MorphCurveType `json:"curve"`
	Duration        float64        `json:"duration"`
	Keyframes       int            `json:"keyframes"`
	TotalAnimations int            `json:"totalAnimations"`
}

// GenerateMorphAnimGLB reads inPath, bakes a procedural or keyframed glTF weights animation channel
// for the resolved morph target onto the mesh node, and writes the updated GLB atomically to outPath.
func GenerateMorphAnimGLB(inPath, outPath string, opts MorphAnimOptions) (MorphAnimReport, error) {
	var rep MorphAnimReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("morphanim: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("morphanim: output path is required")
	}

	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("morphanim: read input: %w", err)
	}

	outBytes, rep, err := manmGenerateBytes(inBytes, inPath, outPath, opts)
	if err != nil {
		return rep, err
	}

	if err := ManmWriteFileAtomic(outPath, outBytes); err != nil {
		return rep, fmt.Errorf("morphanim: write output: %w", err)
	}
	return rep, nil
}

type manmNormalizedOpts struct {
	clip      string
	target    string
	curve     MorphCurveType
	duration  float64
	fps       float64
	amplitude float64
	cycles    int
	keys      []MorphKeyframe
	replace   bool
}

func manmNormalizeOptions(opts MorphAnimOptions) (manmNormalizedOpts, error) {
	clip := strings.TrimSpace(opts.Clip)
	if clip == "" {
		clip = DefaultMorphAnimClip
	}

	curve := opts.Curve
	if strings.TrimSpace(string(curve)) == "" {
		curve = MorphCurveBreathe
	} else {
		parsed, err := ParseMorphCurveType(string(curve))
		if err != nil {
			return manmNormalizedOpts{}, err
		}
		curve = parsed
	}

	fps := opts.FPS
	if fps == 0 {
		fps = DefaultMorphAnimFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return manmNormalizedOpts{}, fmt.Errorf("morphanim: fps must be finite and > 0, got %v", opts.FPS)
	}

	amp := opts.Amplitude
	if amp == 0 {
		amp = DefaultMorphAnimAmplitude
	}
	if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < 0 || amp > 1 {
		return manmNormalizedOpts{}, fmt.Errorf("morphanim: amplitude must be in [0, 1], got %v", opts.Amplitude)
	}

	cycles := opts.Cycles
	if cycles == 0 {
		cycles = DefaultMorphAnimCycles
	}
	if cycles < 1 {
		return manmNormalizedOpts{}, fmt.Errorf("morphanim: cycles must be >= 1, got %d", opts.Cycles)
	}

	var keys []MorphKeyframe
	if curve == MorphCurveKeys {
		if len(opts.Keys) == 0 {
			return manmNormalizedOpts{}, errors.New("morphanim: curve \"keys\" requires at least one keyframe")
		}
		keys = make([]MorphKeyframe, len(opts.Keys))
		for i, k := range opts.Keys {
			if math.IsNaN(k.Time) || math.IsInf(k.Time, 0) || k.Time < 0 {
				return manmNormalizedOpts{}, fmt.Errorf("morphanim: keyframe %d has invalid time %v", i, k.Time)
			}
			if math.IsNaN(k.Weight) || math.IsInf(k.Weight, 0) {
				return manmNormalizedOpts{}, fmt.Errorf("morphanim: keyframe %d has invalid weight %v", i, k.Weight)
			}
			keys[i] = k
		}
		sort.SliceStable(keys, func(i, j int) bool {
			return keys[i].Time < keys[j].Time
		})
	}

	duration := opts.Duration
	if duration == 0 {
		if curve == MorphCurveKeys && len(keys) > 0 && keys[len(keys)-1].Time > 0 {
			duration = keys[len(keys)-1].Time
		} else {
			duration = DefaultMorphAnimDuration
		}
	}
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return manmNormalizedOpts{}, fmt.Errorf("morphanim: duration must be finite and > 0, got %v", opts.Duration)
	}

	return manmNormalizedOpts{
		clip:      clip,
		target:    strings.TrimSpace(opts.Target),
		curve:     curve,
		duration:  duration,
		fps:       fps,
		amplitude: amp,
		cycles:    cycles,
		keys:      keys,
		replace:   opts.Replace,
	}, nil
}

func manmGenerateBytes(glb []byte, inPath, outPath string, opts MorphAnimOptions) ([]byte, MorphAnimReport, error) {
	var rep MorphAnimReport

	norm, err := manmNormalizeOptions(opts)
	if err != nil {
		return nil, rep, err
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("morphanim: load glb: %w", err)
	}

	nodeIdx, targetIdx, targetName, targetCount, err := manmResolveTarget(doc, norm.target)
	if err != nil {
		return nil, rep, err
	}

	times, values := manmBuildWeightsChannel(doc, nodeIdx, targetIdx, targetCount, norm)
	newClip := animcore.AsliceClip{
		Name: norm.clip,
		Channels: []animcore.AsliceChannel{
			{
				Node:          nodeIdx,
				Path:          "weights",
				Interpolation: "LINEAR",
				Times:         times,
				Values:        values,
				Stride:        targetCount,
			},
		},
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
	replaced := false
	for ai, existing := range doc.Animations {
		if norm.replace && !replaced && existing.Name == norm.clip {
			c := newClip
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
			replaced = true
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}
	if !replaced {
		c := newClip
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("morphanim: repack glb: %w", err)
	}

	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("morphanim: verify output glb: %w", err)
	}

	rep = MorphAnimReport{
		Input:           inPath,
		Output:          outPath,
		Clip:            norm.clip,
		NodeIndex:       nodeIdx,
		TargetIndex:     targetIdx,
		TargetName:      targetName,
		TargetCount:     targetCount,
		Curve:           norm.curve,
		Duration:        animcore.R6(norm.duration),
		Keyframes:       len(times),
		TotalAnimations: len(outDoc.Animations),
	}
	return outGLB, rep, nil
}

type manmMorphNode struct {
	nodeIdx     int
	meshIdx     int
	targetCount int
	targetNames []string
}

func manmFindMorphNodes(doc *gltf.Document) []manmMorphNode {
	var out []manmMorphNode
	for ni, node := range doc.Nodes {
		if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		mesh := doc.Meshes[node.Mesh]
		if len(mesh.Primitives) == 0 || len(mesh.Primitives[0].Targets) == 0 {
			continue
		}
		out = append(out, manmMorphNode{
			nodeIdx:     ni,
			meshIdx:     node.Mesh,
			targetCount: len(mesh.Primitives[0].Targets),
			targetNames: mesh.MorphTargetNames(),
		})
	}
	return out
}

func manmTargetDisplayName(names []string, idx int) string {
	if idx >= 0 && idx < len(names) && strings.TrimSpace(names[idx]) != "" {
		return names[idx]
	}
	return fmt.Sprintf("target_%d", idx)
}

func manmResolveTarget(doc *gltf.Document, spec string) (nodeIdx, targetIdx int, targetName string, targetCount int, err error) {
	morphNodes := manmFindMorphNodes(doc)
	if len(morphNodes) == 0 {
		return -1, -1, "", 0, errors.New("morphanim: input GLB has no mesh node with morph targets")
	}

	if spec == "" {
		mn := morphNodes[0]
		return mn.nodeIdx, 0, manmTargetDisplayName(mn.targetNames, 0), mn.targetCount, nil
	}

	// 1. Exact target name match across morph nodes.
	for _, mn := range morphNodes {
		if idx := slices.Index(mn.targetNames, spec); idx >= 0 && idx < mn.targetCount {
			return mn.nodeIdx, idx, manmTargetDisplayName(mn.targetNames, idx), mn.targetCount, nil
		}
	}

	// 2. Case-insensitive target name match.
	for _, mn := range morphNodes {
		for idx, name := range mn.targetNames {
			if idx < mn.targetCount && strings.EqualFold(name, spec) {
				return mn.nodeIdx, idx, manmTargetDisplayName(mn.targetNames, idx), mn.targetCount, nil
			}
		}
	}

	// 3. Integer index on the first morph node.
	if idx, parseErr := strconv.Atoi(spec); parseErr == nil {
		mn := morphNodes[0]
		if idx < 0 || idx >= mn.targetCount {
			return -1, -1, "", 0, fmt.Errorf("morphanim: target index %d out of range [0, %d)", idx, mn.targetCount)
		}
		return mn.nodeIdx, idx, manmTargetDisplayName(mn.targetNames, idx), mn.targetCount, nil
	}

	var available []string
	for _, mn := range morphNodes {
		for i := range mn.targetCount {
			name := manmTargetDisplayName(mn.targetNames, i)
			if !slices.Contains(available, name) {
				available = append(available, name)
			}
		}
	}
	return -1, -1, "", 0, fmt.Errorf("morphanim: morph target %q not found (available: %v)", spec, available)
}

func manmBuildWeightsChannel(doc *gltf.Document, nodeIdx, targetIdx, targetCount int, norm manmNormalizedOpts) ([]float32, []float32) {
	steps := max(1, int(math.Round(norm.duration*norm.fps)))
	numKeys := steps + 1

	rest := gltf.ResolveWeights(doc, nodeIdx)
	if len(rest) != targetCount {
		rest = make([]float32, targetCount)
	}

	times := make([]float32, numKeys)
	values := make([]float32, numKeys*targetCount)

	for i := range numKeys {
		u := float64(i) / float64(steps)
		t := norm.duration * u
		w := manmEvalCurve(norm.curve, t, u, norm.amplitude, norm.cycles, norm.keys)
		times[i] = manmCleanZero(float32(t))

		base := i * targetCount
		copy(values[base:base+targetCount], rest)
		values[base+targetIdx] = manmCleanZero(float32(w))
	}
	return times, values
}

func manmCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func manmEvalCurve(curve MorphCurveType, t, u, amp float64, cycles int, keys []MorphKeyframe) float64 {
	c := float64(cycles)
	switch curve {
	case MorphCurveBreathe:
		return 0.5 * (1.0 - math.Cos(2.0*math.Pi*c*u)) * amp

	case MorphCurvePulse:
		// Sharp attack/decay sine-squared pulse: (sin^2(pi * phase))^2.
		p := math.Mod(u*c, 1.0)
		if u >= 1.0 {
			p = 1.0
		}
		s := math.Sin(math.Pi * p)
		s2 := s * s
		return s2 * s2 * amp

	case MorphCurveBlink:
		// Mostly 0 with a quick blink pulse centered at the middle of each cycle.
		p := math.Mod(u*c, 1.0)
		if u >= 1.0 {
			return 0
		}
		const halfWidth = 0.10
		dist := math.Abs(p - 0.5)
		if dist >= halfWidth {
			return 0
		}
		local := (p - (0.5 - halfWidth)) / (2.0 * halfWidth)
		s := math.Sin(math.Pi * local)
		return s * s * amp

	case MorphCurveTalk:
		// Deterministic multi-harmonic speech-envelope modulation.
		theta := 2.0 * math.Pi * c * u
		h1 := 0.50 * math.Abs(math.Sin(2.0*theta))
		h2 := 0.30 * math.Abs(math.Sin(3.5*theta+0.7))
		h3 := 0.20 * math.Abs(math.Sin(7.0*theta+1.3))
		raw := h1 + h2 + h3
		if raw > 1.0 {
			raw = 1.0
		}
		return raw * amp

	case MorphCurveRamp:
		return u * amp

	case MorphCurveKeys:
		return manmEvalKeys(keys, t)

	default:
		return 0
	}
}

func manmEvalKeys(keys []MorphKeyframe, t float64) float64 {
	if len(keys) == 0 {
		return 0
	}
	if len(keys) == 1 || t <= keys[0].Time {
		return keys[0].Weight
	}
	last := keys[len(keys)-1]
	if t >= last.Time {
		return last.Weight
	}
	for i := 0; i < len(keys)-1; i++ {
		k0, k1 := keys[i], keys[i+1]
		if t >= k0.Time && t <= k1.Time {
			dt := k1.Time - k0.Time
			if dt <= 1e-12 {
				return k1.Weight
			}
			frac := (t - k0.Time) / dt
			return k0.Weight + frac*(k1.Weight-k0.Weight)
		}
	}
	return last.Weight
}

func ManmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".morphanim-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
