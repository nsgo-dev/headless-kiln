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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const aaddDefaultFPS = 30.0

// AnimAddOptions configures ProcessAnimAddGLB.
type AnimAddOptions struct {
	// BaseClip names the clip to take the delta of (empty selects animation 0).
	BaseClip string
	// RefClip optionally names the reference pose clip; empty uses BaseClip at RefTime.
	RefClip string
	// RefTime is the sample time in seconds within RefClip (default 0.0).
	RefTime float64
	// OutName names the generated clip (empty defaults to "<BaseClip>_additive").
	OutName string
	// FPS is the uniform sampling rate for the baked output clip (0 defaults to 30.0).
	FPS float64
	// Replace replaces an existing clip named OutName in place instead of appending.
	Replace bool
}

// DefaultAnimAddOptions returns the default options for ProcessAnimAddGLB.
func DefaultAnimAddOptions() AnimAddOptions {
	return AnimAddOptions{FPS: aaddDefaultFPS}
}

// AnimAddReport summarizes the result of ProcessAnimAddGLB.
type AnimAddReport struct {
	Input           string  `json:"input"`
	Output          string  `json:"output"`
	OutName         string  `json:"outName"`
	Duration        float64 `json:"duration"`
	Channels        int     `json:"channels"`
	Keyframes       int     `json:"keyframes"`
	TotalAnimations int     `json:"totalAnimations"`
}

type aaddChannelKey struct {
	node int
	path gltf.TargetPath
}

type aaddQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ProcessAnimAddGLB extracts an additive delta clip from a clip against a reference pose, as kiln clip layer -mode add -add-ref delta puts one onto another clip, and writes the resulting deterministic GLB atomically to outPath while preserving all meshes, skins, materials, node hierarchy and existing animation clips.
func ProcessAnimAddGLB(inPath, outPath string, opts AnimAddOptions) (AnimAddReport, error) {
	var rep AnimAddReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animadd: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animadd: output path is required")
	}

	if math.IsNaN(opts.RefTime) || math.IsInf(opts.RefTime, 0) || opts.RefTime < 0 {
		return rep, fmt.Errorf("animadd: ref-time must be finite and >= 0, got %v", opts.RefTime)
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
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animadd: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animadd: input GLB contains no animations")
	}

	idxBase := 0
	if baseClip := strings.TrimSpace(opts.BaseClip); baseClip != "" {
		idxBase = animcore.FindClipIndex(doc, baseClip)
		if idxBase < 0 {
			return rep, diag.Usagef("animadd: base clip %q not found (available: %v)", opts.BaseClip, animcore.AvailableClipNames(doc))
		}
	}
	baseAnim := doc.Animations[idxBase]
	baseName := aaddClipDisplayName(baseAnim, idxBase)

	idxRef := idxBase
	if refClip := strings.TrimSpace(opts.RefClip); refClip != "" {
		idxRef = animcore.FindClipIndex(doc, refClip)
		if idxRef < 0 {
			return rep, diag.Usagef("animadd: ref clip %q not found (available: %v)", opts.RefClip, animcore.AvailableClipNames(doc))
		}
	}
	outName := strings.TrimSpace(opts.OutName)
	if outName == "" {
		outName = baseName + "_additive"
	}
	// A delta plays on top of another clip, so it carries no events.
	built, totalDur := aaddBuildExtractClip(doc, baseAnim, doc.Animations[idxRef], opts.RefTime, outName, fps)

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
	replaced := false
	for ai, existing := range doc.Animations {
		if opts.Replace && !replaced && existing.Name == outName {
			c := built
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
			replaced = true
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}
	if !replaced {
		c := built
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animadd: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animadd: verify output glb: %w", err)
	}
	if err := aaddWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animadd: write %q: %w", outPath, err)
	}

	rep = AnimAddReport{
		Input:           inPath,
		Output:          outPath,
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
	keys := aaddSortedChannelKeys(mapTarget)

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

func aaddSortedChannelKeys(channels map[aaddChannelKey]gltf.AnimationChannel) []aaddChannelKey {
	keys := make([]aaddChannelKey, 0, len(channels))
	for k := range channels {
		keys = append(keys, k)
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
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animadd-*.tmp")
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
