package animimport

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimAddMode selects whether ProcessAnimAddGLB extracts an additive delta clip or applies one.
type AnimAddMode string

const (
	// AnimAddExtract computes delta(t) = target(t) - refPose relative to a reference clip pose.
	AnimAddExtract AnimAddMode = "extract"
	// AnimAddApply layers an additive delta clip onto a base locomotion clip with optional masking.
	AnimAddApply AnimAddMode = "apply"
)

const (
	aaddDefaultWeight = 1.0
	aaddDefaultFPS    = 30.0
	aaddMaxWeight     = 2.0
)

// ListAnimAddModes returns all supported additive animation modes in canonical order.
func ListAnimAddModes() []AnimAddMode {
	return []AnimAddMode{
		AnimAddExtract,
		AnimAddApply,
	}
}

// ParseAnimAddMode parses an additive animation mode name (extract or apply).
func ParseAnimAddMode(s string) (AnimAddMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(AnimAddExtract):
		return AnimAddExtract, nil
	case string(AnimAddApply):
		return AnimAddApply, nil
	default:
		return "", fmt.Errorf("unknown animadd mode %q (want extract or apply)", s)
	}
}

// AnimAddOptions configures ProcessAnimAddGLB.
type AnimAddOptions struct {
	// Mode selects extract or apply (empty defaults to extract).
	Mode AnimAddMode
	// BaseClip names the target clip in extract mode or the base locomotion clip in apply mode
	// (empty selects animation 0).
	BaseClip string
	// RefClip optionally names the reference pose clip in extract mode; empty uses BaseClip at RefTime.
	RefClip string
	// RefTime is the sample time in seconds within RefClip for extract mode (default 0.0).
	RefTime float64
	// AddClip names the additive delta clip in apply mode.
	AddClip string
	// OutName names the generated clip (empty defaults to "<BaseClip>_additive" or "<BaseClip>_plus_<AddClip>").
	OutName string
	// Weight is the additive layer strength in 0..2 for apply mode (DefaultAnimAddOptions sets 1.0).
	Weight float64
	// MaskPrefixes optionally restricts apply-mode layering to nodes whose name starts with one of the prefixes;
	// non-matching nodes keep 100% of BaseClip.
	MaskPrefixes []string
	// FPS is the uniform sampling rate for the baked output clip (0 defaults to 30.0).
	FPS float64
	// Replace replaces an existing clip named OutName in place instead of appending.
	Replace bool
}

// DefaultAnimAddOptions returns the default options for ProcessAnimAddGLB.
func DefaultAnimAddOptions() AnimAddOptions {
	return AnimAddOptions{
		Mode:   AnimAddExtract,
		Weight: aaddDefaultWeight,
		FPS:    aaddDefaultFPS,
	}
}

// AnimAddReport summarizes the result of ProcessAnimAddGLB.
type AnimAddReport struct {
	Input           string      `json:"input"`
	Output          string      `json:"output"`
	Mode            AnimAddMode `json:"mode"`
	OutName         string      `json:"outName"`
	Duration        float64     `json:"duration"`
	Channels        int         `json:"channels"`
	Keyframes       int         `json:"keyframes"`
	TotalAnimations int         `json:"totalAnimations"`
}

type aaddChannelKey struct {
	node int
	path gltf.TargetPath
}

type aaddQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ProcessAnimAddGLB extracts an additive delta clip from a target clip against a reference pose,
// or layers an additive delta clip onto a base locomotion clip with optional weight and bone-prefix masking,
// writing the resulting deterministic GLB atomically to outPath while preserving all meshes, skins,
// materials, node hierarchy, and existing animation clips.
func ProcessAnimAddGLB(inPath, outPath string, opts AnimAddOptions) (AnimAddReport, error) {
	var rep AnimAddReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animadd: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animadd: output path is required")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = AnimAddExtract
	} else {
		parsed, err := ParseAnimAddMode(string(mode))
		if err != nil {
			return rep, fmt.Errorf("animadd: %w", err)
		}
		mode = parsed
	}

	if math.IsNaN(opts.RefTime) || math.IsInf(opts.RefTime, 0) || opts.RefTime < 0 {
		return rep, fmt.Errorf("animadd: ref-time must be finite and >= 0, got %v", opts.RefTime)
	}
	if math.IsNaN(opts.Weight) || math.IsInf(opts.Weight, 0) || opts.Weight < 0 || opts.Weight > aaddMaxWeight {
		return rep, fmt.Errorf("animadd: weight must be between 0 and %g, got %v", aaddMaxWeight, opts.Weight)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = aaddDefaultFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return rep, fmt.Errorf("animadd: fps must be finite and > 0, got %v", opts.FPS)
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animadd: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animadd: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animadd: input GLB contains no animations")
	}

	idxBase := 0
	if baseClip := strings.TrimSpace(opts.BaseClip); baseClip != "" {
		idxBase = animcore.FindAnimationIndex(doc, baseClip)
		if idxBase < 0 {
			return rep, fmt.Errorf("animadd: base clip %q not found (available: %v)", opts.BaseClip, animcore.AvailableClipNames(doc))
		}
	}
	baseAnim := doc.Animations[idxBase]
	baseName := aaddClipDisplayName(baseAnim, idxBase)

	var (
		built    animcore.AsliceClip
		totalDur float64
		outName  string
	)

	if mode == AnimAddExtract {
		idxRef := idxBase
		if refClip := strings.TrimSpace(opts.RefClip); refClip != "" {
			idxRef = animcore.FindAnimationIndex(doc, refClip)
			if idxRef < 0 {
				return rep, fmt.Errorf("animadd: ref clip %q not found (available: %v)", opts.RefClip, animcore.AvailableClipNames(doc))
			}
		}
		refAnim := doc.Animations[idxRef]

		outName = strings.TrimSpace(opts.OutName)
		if outName == "" {
			outName = baseName + "_additive"
		}
		built, totalDur = aaddBuildExtractClip(doc, baseAnim, refAnim, opts.RefTime, outName, fps)
	} else {
		var idxAdd int
		if addClip := strings.TrimSpace(opts.AddClip); addClip != "" {
			idxAdd = animcore.FindAnimationIndex(doc, addClip)
			if idxAdd < 0 {
				return rep, fmt.Errorf("animadd: additive clip %q not found (available: %v)", opts.AddClip, animcore.AvailableClipNames(doc))
			}
		} else if len(doc.Animations) >= 2 && idxBase != 1 {
			idxAdd = 1
		} else {
			return rep, errors.New("animadd: -add-clip is required in apply mode")
		}
		addAnim := doc.Animations[idxAdd]
		addName := aaddClipDisplayName(addAnim, idxAdd)

		outName = strings.TrimSpace(opts.OutName)
		if outName == "" {
			outName = baseName + "_plus_" + addName
		}
		masks := aaddCleanPrefixes(opts.MaskPrefixes)
		built, totalDur = aaddBuildApplyClip(doc, baseAnim, addAnim, opts.Weight, masks, outName, fps)
	}

	// Applying a layer keeps the base clip's events where they were; an extracted delta plays on top of another clip, so it carries none.
	var events []animcore.AsliceEventSource
	if mode == AnimAddApply {
		events = []animcore.AsliceEventSource{{Anim: idxBase, Map: animcore.CevxWindow(math.Inf(-1), math.Inf(1), 0)}}
	}
	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
	replaced := false
	for ai, existing := range doc.Animations {
		if opts.Replace && !replaced && existing.Name == outName {
			c := built
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events})
			replaced = true
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}
	if !replaced {
		c := built
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animadd: repack glb: %w", err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animadd: verify output glb: %w", err)
	}
	if err := aaddWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animadd: write %q: %w", outPath, err)
	}

	rep = AnimAddReport{
		Input:           inPath,
		Output:          outPath,
		Mode:            mode,
		OutName:         outName,
		Duration:        animcore.R6(totalDur),
		Channels:        len(built.Channels),
		Keyframes:       aaddMaxKeyframes(&built),
		TotalAnimations: len(outDoc.Animations),
	}
	return rep, nil
}

func aaddBuildExtractClip(
	doc *gltf.Document,
	targetAnim, refAnim gltf.Animation,
	refTime float64,
	outName string,
	fps float64,
) (animcore.AsliceClip, float64) {
	dur := aaddAnimDuration(targetAnim)
	times := aaddBuildSampleTimes(dur, fps)

	mapTarget := aaddIndexChannels(targetAnim)
	mapRef := aaddIndexChannels(refAnim)
	keys := aaddSortedChannelKeys(mapTarget, nil)

	outChannels := make([]animcore.AsliceChannel, 0, len(keys))
	for _, key := range keys {
		chT := mapTarget[key]
		stride := chT.Stride
		if stride <= 0 {
			continue
		}
		chR, hasR := mapRef[key]
		rest := aaddRestValue(doc, key.node, key.path, stride)
		vRef := aaddSampleOrRest(chR, hasR, float32(refTime), rest)

		vals := make([]float32, 0, len(times)*stride)
		for _, tf32 := range times {
			vT := animcore.SampleOrigChannelFlat(chT, tf32)
			delta := aaddExtractDelta(key.path, stride, vT, vRef)
			vals = append(vals, delta...)
		}

		if key.path == gltf.PathRotation {
			aaddUnwrapQuats(vals)
		}

		outChannels = append(outChannels, animcore.AsliceChannel{
			Node:          key.node,
			Path:          string(key.path),
			Interpolation: "LINEAR",
			Times:         slices.Clone(times),
			Values:        vals,
			Stride:        stride,
		})
	}

	return animcore.AsliceClip{
		Name:     outName,
		Channels: outChannels,
	}, dur
}

func aaddBuildApplyClip(
	doc *gltf.Document,
	baseAnim, addAnim gltf.Animation,
	weight float64,
	masks []string,
	outName string,
	fps float64,
) (animcore.AsliceClip, float64) {
	durBase := aaddAnimDuration(baseAnim)
	durAdd := aaddAnimDuration(addAnim)
	totalDur := math.Max(durBase, durAdd)
	times := aaddBuildSampleTimes(totalDur, fps)

	mapBase := aaddIndexChannels(baseAnim)
	mapAdd := aaddIndexChannels(addAnim)
	keys := aaddSortedChannelKeys(mapBase, mapAdd)

	outChannels := make([]animcore.AsliceChannel, 0, len(keys))
	for _, key := range keys {
		chBase, hasBase := mapBase[key]
		chAdd, hasAdd := mapAdd[key]

		stride := 0
		if hasBase {
			stride = chBase.Stride
		} else {
			stride = chAdd.Stride
		}
		if stride <= 0 {
			continue
		}

		nodeWeight := weight
		if len(masks) > 0 && !aaddNodeMatchesPrefixes(doc, key.node, masks) {
			nodeWeight = 0.0
		}
		if !hasAdd {
			nodeWeight = 0.0
		}
		if !hasBase && nodeWeight == 0 {
			continue
		}

		rest := aaddRestValue(doc, key.node, key.path, stride)
		vals := make([]float32, 0, len(times)*stride)
		for _, tf32 := range times {
			vBase := aaddSampleOrRest(chBase, hasBase, tf32, rest)
			if nodeWeight == 0 {
				vals = append(vals, aaddCleanSlice(vBase)...)
				continue
			}
			vDelta := animcore.SampleOrigChannelFlat(chAdd, tf32)
			applied := aaddApplyDelta(key.path, stride, vBase, vDelta, nodeWeight)
			vals = append(vals, applied...)
		}

		if key.path == gltf.PathRotation {
			aaddUnwrapQuats(vals)
		}

		outChannels = append(outChannels, animcore.AsliceChannel{
			Node:          key.node,
			Path:          string(key.path),
			Interpolation: "LINEAR",
			Times:         slices.Clone(times),
			Values:        vals,
			Stride:        stride,
		})
	}

	return animcore.AsliceClip{
		Name:     outName,
		Channels: outChannels,
	}, totalDur
}

func aaddExtractDelta(path gltf.TargetPath, stride int, vT, vRef []float32) []float32 {
	switch path {
	case gltf.PathRotation:
		if len(vT) >= 4 && len(vRef) >= 4 {
			qT := aaddReadQuat(vT)
			qRef := aaddReadQuat(vRef)
			dR := aaddQuatNorm(aaddQuatMul(qT, aaddQuatConj(qRef)))
			if dR.W < 0 {
				dR = aaddQuat{-dR.X, -dR.Y, -dR.Z, -dR.W}
			}
			if math.Abs(dR.X) < 1e-12 && math.Abs(dR.Y) < 1e-12 && math.Abs(dR.Z) < 1e-12 {
				return []float32{0, 0, 0, 1}
			}
			return []float32{
				aaddCleanZero(float32(dR.X)),
				aaddCleanZero(float32(dR.Y)),
				aaddCleanZero(float32(dR.Z)),
				aaddCleanZero(float32(dR.W)),
			}
		}
		return []float32{0, 0, 0, 1}
	case gltf.PathScale:
		out := make([]float32, stride)
		for i := 0; i < stride; i++ {
			if i < len(vT) && i < len(vRef) && math.Abs(float64(vRef[i])) > 1e-8 {
				out[i] = aaddCleanZero(float32(float64(vT[i]) / float64(vRef[i])))
			} else {
				out[i] = 1
			}
		}
		return out
	default:
		// Translation and morph weights use linear difference: d = target - ref.
		out := make([]float32, stride)
		for i := 0; i < stride && i < len(vT) && i < len(vRef); i++ {
			out[i] = aaddCleanZero(float32(float64(vT[i]) - float64(vRef[i])))
		}
		return out
	}
}

func aaddApplyDelta(path gltf.TargetPath, stride int, vBase, vDelta []float32, weight float64) []float32 {
	switch path {
	case gltf.PathRotation:
		if len(vBase) >= 4 && len(vDelta) >= 4 {
			qBase := aaddReadQuat(vBase)
			dR := aaddReadQuat(vDelta)
			dRw := aaddQuatScaleFromIdentity(dR, weight)
			qOut := aaddQuatNorm(aaddQuatMul(dRw, qBase))
			return []float32{
				aaddCleanZero(float32(qOut.X)),
				aaddCleanZero(float32(qOut.Y)),
				aaddCleanZero(float32(qOut.Z)),
				aaddCleanZero(float32(qOut.W)),
			}
		}
		return aaddCleanSlice(vBase)
	case gltf.PathScale:
		out := make([]float32, stride)
		for i := 0; i < stride && i < len(vBase) && i < len(vDelta); i++ {
			factor := 1.0 + weight*(float64(vDelta[i])-1.0)
			out[i] = aaddCleanZero(float32(float64(vBase[i]) * factor))
		}
		return out
	default:
		// Translation and morph weights: out = base + weight * delta.
		out := make([]float32, stride)
		for i := 0; i < stride && i < len(vBase) && i < len(vDelta); i++ {
			out[i] = aaddCleanZero(float32(float64(vBase[i]) + weight*float64(vDelta[i])))
		}
		return out
	}
}

func aaddClipDisplayName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("anim_%d", idx)
}

func aaddBuildSampleTimes(duration, fps float64) []float32 {
	if duration <= 0 {
		return []float32{0}
	}
	steps := max(1, int(math.Round(duration*fps)))
	times := make([]float32, steps+1)
	for k := 0; k <= steps; k++ {
		if k == steps {
			times[k] = aaddCleanZero(float32(duration))
		} else {
			times[k] = aaddCleanZero(float32(float64(k) * duration / float64(steps)))
		}
	}
	return times
}

func aaddAnimDuration(a gltf.Animation) float64 {
	var dur float64
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}

func aaddMaxKeyframes(c *animcore.AsliceClip) int {
	maxKeys := 0
	for _, ch := range c.Channels {
		if len(ch.Times) > maxKeys {
			maxKeys = len(ch.Times)
		}
	}
	return maxKeys
}

func aaddIndexChannels(a gltf.Animation) map[aaddChannelKey]gltf.AnimationChannel {
	m := make(map[aaddChannelKey]gltf.AnimationChannel, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		k := aaddChannelKey{node: ch.TargetNode, path: ch.Path}
		if _, exists := m[k]; !exists {
			m[k] = ch
		}
	}
	return m
}

func aaddPathOrder(p gltf.TargetPath) int {
	switch p {
	case gltf.PathTranslation:
		return 0
	case gltf.PathRotation:
		return 1
	case gltf.PathScale:
		return 2
	case gltf.PathWeights:
		return 3
	default:
		return 4
	}
}

func aaddSortedChannelKeys(mapA, mapB map[aaddChannelKey]gltf.AnimationChannel) []aaddChannelKey {
	seen := make(map[aaddChannelKey]struct{}, len(mapA)+len(mapB))
	keys := make([]aaddChannelKey, 0, len(mapA)+len(mapB))
	for k := range mapA {
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for k := range mapB {
		if _, ok := seen[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b aaddChannelKey) int {
		if a.node != b.node {
			if a.node < b.node {
				return -1
			}
			return 1
		}
		oa, ob := aaddPathOrder(a.path), aaddPathOrder(b.path)
		if oa != ob {
			if oa < ob {
				return -1
			}
			return 1
		}
		return strings.Compare(string(a.path), string(b.path))
	})
	return keys
}

func aaddCleanPrefixes(prefixes []string) []string {
	out := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, strings.ToLower(trimmed))
		}
	}
	return out
}

func aaddNodeMatchesPrefixes(doc *gltf.Document, nodeIdx int, lowerPrefixes []string) bool {
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return false
	}
	nameLower := strings.ToLower(doc.Nodes[nodeIdx].Name)
	for _, prefix := range lowerPrefixes {
		if strings.HasPrefix(nameLower, prefix) {
			return true
		}
	}
	return false
}

func aaddRestValue(doc *gltf.Document, nodeIdx int, path gltf.TargetPath, stride int) []float32 {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		n := doc.Nodes[nodeIdx]
		switch path {
		case gltf.PathTranslation:
			return []float32{n.Translation.X, n.Translation.Y, n.Translation.Z}
		case gltf.PathRotation:
			q := aaddQuatNorm(aaddQuat{
				X: float64(n.Rotation.X),
				Y: float64(n.Rotation.Y),
				Z: float64(n.Rotation.Z),
				W: float64(n.Rotation.W),
			})
			return []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
		case gltf.PathScale:
			sx, sy, sz := n.Scale.X, n.Scale.Y, n.Scale.Z
			if sx == 0 && sy == 0 && sz == 0 {
				sx, sy, sz = 1, 1, 1
			}
			return []float32{sx, sy, sz}
		case gltf.PathWeights:
			out := make([]float32, stride)
			copy(out, n.Weights)
			return out
		}
	}
	switch path {
	case gltf.PathRotation:
		return []float32{0, 0, 0, 1}
	case gltf.PathScale:
		return []float32{1, 1, 1}
	default:
		return make([]float32, stride)
	}
}

func aaddSampleOrRest(ch gltf.AnimationChannel, has bool, t float32, rest []float32) []float32 {
	if !has {
		return rest
	}
	return animcore.SampleOrigChannelFlat(ch, t)
}

func aaddReadQuat(v []float32) aaddQuat {
	return aaddQuatNorm(aaddQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	})
}

func aaddQuatNorm(q aaddQuat) aaddQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return aaddQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return aaddQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func aaddQuatConj(q aaddQuat) aaddQuat {
	return aaddQuat{-q.X, -q.Y, -q.Z, q.W}
}

func aaddQuatMul(a, b aaddQuat) aaddQuat {
	return aaddQuat{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

// aaddQuatScaleFromIdentity computes slerp(I, dR, weight), supporting extrapolation weights up to 2.0.
func aaddQuatScaleFromIdentity(dR aaddQuat, weight float64) aaddQuat {
	q := aaddQuatNorm(dR)
	if q.W < 0 {
		q = aaddQuat{-q.X, -q.Y, -q.Z, -q.W}
	}
	if q.W > 0.999999 {
		return aaddQuatNorm(aaddQuat{
			X: weight * q.X,
			Y: weight * q.Y,
			Z: weight * q.Z,
			W: 1.0 + weight*(q.W-1.0),
		})
	}
	wClamped := math.Min(1.0, math.Max(-1.0, q.W))
	theta := math.Acos(wClamped)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-weight)*theta) / sinTheta
	wb := math.Sin(weight*theta) / sinTheta
	return aaddQuatNorm(aaddQuat{
		X: wb * q.X,
		Y: wb * q.Y,
		Z: wb * q.Z,
		W: wa + wb*q.W,
	})
}

func aaddUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aaddCleanZero(-vals[i])
			vals[i+1] = aaddCleanZero(-vals[i+1])
			vals[i+2] = aaddCleanZero(-vals[i+2])
			vals[i+3] = aaddCleanZero(-vals[i+3])
		}
	}
}

func aaddCleanSlice(src []float32) []float32 {
	out := make([]float32, len(src))
	for i, v := range src {
		out[i] = aaddCleanZero(v)
	}
	return out
}

func aaddCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aaddWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animadd-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
