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

// AnimBlendMode selects how two animation clips are combined by BlendAnimGLB.
type AnimBlendMode string

const (
	// AnimBlendCrossfade transitions from clip A into clip B over BlendSec using a smooth cosine ease.
	AnimBlendCrossfade AnimBlendMode = "crossfade"
	// AnimBlendMix blends clip A and clip B across their duration using Weight and optional MaskPrefixes.
	AnimBlendMix AnimBlendMode = "mix"
)

const (
	ablnDefaultBlendSec = 0.3
	ablnDefaultWeight   = 0.5
	ablnDefaultFPS      = 30.0
)

// ListAnimBlendModes returns all supported animation blend modes in canonical order.
func ListAnimBlendModes() []AnimBlendMode {
	return []AnimBlendMode{
		AnimBlendCrossfade,
		AnimBlendMix,
	}
}

// ParseAnimBlendMode parses a blend mode name (crossfade or mix).
func ParseAnimBlendMode(s string) (AnimBlendMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(AnimBlendCrossfade):
		return AnimBlendCrossfade, nil
	case string(AnimBlendMix):
		return AnimBlendMix, nil
	default:
		return "", fmt.Errorf("unknown animblend mode %q (want crossfade or mix)", s)
	}
}

// AnimBlendOptions configures BlendAnimGLB.
type AnimBlendOptions struct {
	// Mode selects crossfade or mix (empty defaults to crossfade).
	Mode AnimBlendMode
	// ClipA names the first source clip (empty selects animation 0).
	ClipA string
	// ClipB names the second source clip (empty selects animation 1).
	ClipB string
	// OutName names the generated clip (empty defaults to "<ClipA>_to_<ClipB>" or "<ClipA>_mix_<ClipB>").
	OutName string
	// BlendSec is the crossfade overlap duration in seconds (0 defaults to 0.3).
	BlendSec float64
	// Weight is the 0..1 blend factor of clip B in mix mode (DefaultAnimBlendOptions sets 0.5).
	Weight float64
	// MaskPrefixes optionally restricts mix blending to nodes whose name starts with one of the prefixes;
	// non-matching nodes keep 100% clip A.
	MaskPrefixes []string
	// FPS is the uniform sampling rate for the baked output clip (0 defaults to 30.0).
	FPS float64
	// Replace replaces an existing clip named OutName in place instead of appending.
	Replace bool
}

// DefaultAnimBlendOptions returns the default options for BlendAnimGLB.
func DefaultAnimBlendOptions() AnimBlendOptions {
	return AnimBlendOptions{
		Mode:     AnimBlendCrossfade,
		BlendSec: ablnDefaultBlendSec,
		Weight:   ablnDefaultWeight,
		FPS:      ablnDefaultFPS,
	}
}

// AnimBlendReport summarizes the result of BlendAnimGLB.
type AnimBlendReport struct {
	Input           string        `json:"input"`
	Output          string        `json:"output"`
	Mode            AnimBlendMode `json:"mode"`
	ClipA           string        `json:"clipA"`
	ClipB           string        `json:"clipB"`
	OutName         string        `json:"outName"`
	Duration        float64       `json:"duration"`
	Channels        int           `json:"channels"`
	Keyframes       int           `json:"keyframes"`
	TotalAnimations int           `json:"totalAnimations"`
}

type ablnChannelKey struct {
	node int
	path gltf.TargetPath
}

type ablnQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// BlendAnimGLB blends two animation clips inside inPath (via crossfade or masked pose-layer mix)
// and writes the resulting deterministic GLB atomically to outPath, preserving all meshes, skins,
// materials, node hierarchy, and existing animation clips.
func BlendAnimGLB(inPath, outPath string, opts AnimBlendOptions) (AnimBlendReport, error) {
	var rep AnimBlendReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animblend: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animblend: output path is required")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = AnimBlendCrossfade
	} else {
		parsed, err := ParseAnimBlendMode(string(mode))
		if err != nil {
			return rep, fmt.Errorf("animblend: %w", err)
		}
		mode = parsed
	}

	blendSec := opts.BlendSec
	if blendSec == 0 {
		blendSec = ablnDefaultBlendSec
	}
	if math.IsNaN(blendSec) || math.IsInf(blendSec, 0) || blendSec < 0 {
		return rep, fmt.Errorf("animblend: blend-sec must be finite and >= 0, got %v", opts.BlendSec)
	}

	weight := opts.Weight
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 || weight > 1 {
		return rep, fmt.Errorf("animblend: weight must be between 0 and 1, got %v", opts.Weight)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = ablnDefaultFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return rep, fmt.Errorf("animblend: fps must be finite and > 0, got %v", opts.FPS)
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animblend: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animblend: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animblend: input GLB contains no animations")
	}

	idxA := 0
	if clipA := strings.TrimSpace(opts.ClipA); clipA != "" {
		idxA = animcore.FindAnimationIndex(doc, clipA)
		if idxA < 0 {
			return rep, fmt.Errorf("animblend: clip A %q not found (available: %v)", opts.ClipA, animcore.AvailableClipNames(doc))
		}
	}

	idxB := 1
	if clipB := strings.TrimSpace(opts.ClipB); clipB != "" {
		idxB = animcore.FindAnimationIndex(doc, clipB)
		if idxB < 0 {
			return rep, fmt.Errorf("animblend: clip B %q not found (available: %v)", opts.ClipB, animcore.AvailableClipNames(doc))
		}
	} else if len(doc.Animations) < 2 {
		return rep, errors.New("animblend: input GLB has fewer than 2 animations; specify -clip-b explicitly")
	}

	animA := doc.Animations[idxA]
	animB := doc.Animations[idxB]
	nameA := animA.Name
	if nameA == "" {
		nameA = fmt.Sprintf("anim_%d", idxA)
	}
	nameB := animB.Name
	if nameB == "" {
		nameB = fmt.Sprintf("anim_%d", idxB)
	}

	outName := strings.TrimSpace(opts.OutName)
	if outName == "" {
		if mode == AnimBlendCrossfade {
			outName = nameA + "_to_" + nameB
		} else {
			outName = nameA + "_mix_" + nameB
		}
	}

	masks := ablnCleanPrefixes(opts.MaskPrefixes)

	blended, totalDur := ablnBuildBlendedClip(doc, animA, animB, outName, mode, blendSec, weight, masks, fps)
	events := ablnBlendEvents(mode, idxA, idxB, animA, animB, blendSec)

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
	replaced := false
	for ai, existing := range doc.Animations {
		if opts.Replace && !replaced && existing.Name == outName {
			c := blended
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events})
			replaced = true
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}
	if !replaced {
		c := blended
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animblend: repack glb: %w", err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animblend: verify output glb: %w", err)
	}
	if err := ablnWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animblend: write %q: %w", outPath, err)
	}

	rep = AnimBlendReport{
		Input:           inPath,
		Output:          outPath,
		Mode:            mode,
		ClipA:           animA.Name,
		ClipB:           animB.Name,
		OutName:         outName,
		Duration:        animcore.R6(totalDur),
		Channels:        len(blended.Channels),
		Keyframes:       ablnMaxKeyframes(&blended),
		TotalAnimations: len(outDoc.Animations),
	}
	return rep, nil
}

// ablnBlendEvents places the source clips' events on the blended timeline, as animconcat does: a crossfade keeps A's events and B's offset to where B starts fading in, and a mix keeps A's, since A is the layer B is weighted onto and a masked mix leaves the rest of the body on A.
func ablnBlendEvents(mode AnimBlendMode, idxA, idxB int, animA, animB gltf.Animation, blendSec float64) []animcore.AsliceEventSource {
	durA := ablnAnimDuration(animA)
	events := []animcore.AsliceEventSource{{Anim: idxA, Map: animcore.CevxWindow(0, durA, 0)}}
	if mode != AnimBlendCrossfade {
		return events
	}
	durB := ablnAnimDuration(animB)
	overlap := max(0, math.Min(blendSec, math.Min(durA, durB)))
	return append(events, animcore.AsliceEventSource{Anim: idxB, Map: animcore.CevxWindow(0, durB, -(durA - overlap))})
}

func ablnBuildBlendedClip(
	doc *gltf.Document,
	animA, animB gltf.Animation,
	outName string,
	mode AnimBlendMode,
	blendSec, weight float64,
	masks []string,
	fps float64,
) (animcore.AsliceClip, float64) {
	durA := ablnAnimDuration(animA)
	durB := ablnAnimDuration(animB)

	var totalDur float64
	var overlap float64
	var fadeStart float64
	if mode == AnimBlendCrossfade {
		overlap = math.Min(blendSec, math.Min(durA, durB))
		if overlap < 0 {
			overlap = 0
		}
		totalDur = durA + durB - overlap
		fadeStart = durA - overlap
	} else {
		totalDur = math.Max(durA, durB)
	}

	times := ablnBuildSampleTimes(totalDur, fps)

	mapA := ablnIndexChannels(animA)
	mapB := ablnIndexChannels(animB)
	keys := ablnSortedChannelKeys(mapA, mapB)

	outChannels := make([]animcore.AsliceChannel, 0, len(keys))
	for _, key := range keys {
		chA, hasA := mapA[key]
		chB, hasB := mapB[key]

		stride := 0
		if hasA {
			stride = chA.Stride
		} else {
			stride = chB.Stride
		}
		if stride <= 0 {
			continue
		}

		// In mix mode with mask prefixes, non-matching nodes keep 100% clip A.
		nodeWeight := weight
		if mode == AnimBlendMix && len(masks) > 0 {
			if !ablnNodeMatchesPrefixes(doc, key.node, masks) {
				nodeWeight = 0.0
			}
		}
		if mode == AnimBlendMix && !hasA && nodeWeight == 0 {
			continue
		}

		rest := ablnRestValue(doc, key.node, key.path, stride)
		vals := make([]float32, 0, len(times)*stride)

		for _, tf32 := range times {
			t := float64(tf32)
			var vA, vB []float32
			var alpha float64

			if mode == AnimBlendCrossfade {
				switch {
				case overlap <= 0:
					if t < durA {
						alpha = 0
						vA = ablnSampleOrRest(chA, hasA, tf32, rest)
					} else {
						alpha = 1
						vB = ablnSampleOrRest(chB, hasB, float32(t-durA), rest)
					}
				case t <= fadeStart:
					alpha = 0
					vA = ablnSampleOrRest(chA, hasA, tf32, rest)
				case t >= durA:
					alpha = 1
					vB = ablnSampleOrRest(chB, hasB, float32(t-fadeStart), rest)
				default:
					u := (t - fadeStart) / overlap
					if u < 0 {
						u = 0
					} else if u > 1 {
						u = 1
					}
					alpha = 0.5 * (1.0 - math.Cos(math.Pi*u))
					vA = ablnSampleOrRest(chA, hasA, tf32, rest)
					vB = ablnSampleOrRest(chB, hasB, float32(t-fadeStart), rest)
				}
			} else {
				alpha = nodeWeight
				if alpha <= 0 {
					vA = ablnSampleOrRest(chA, hasA, tf32, rest)
				} else if alpha >= 1 {
					vB = ablnSampleOrRest(chB, hasB, tf32, rest)
				} else {
					vA = ablnSampleOrRest(chA, hasA, tf32, rest)
					vB = ablnSampleOrRest(chB, hasB, tf32, rest)
				}
			}

			var sample []float32
			switch {
			case alpha <= 0:
				sample = ablnCleanSlice(vA)
			case alpha >= 1:
				sample = ablnCleanSlice(vB)
			default:
				sample = ablnBlendValues(key.path, stride, vA, vB, alpha)
			}
			vals = append(vals, sample...)
		}

		if key.path == gltf.PathRotation {
			ablnUnwrapQuats(vals)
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

func ablnBuildSampleTimes(duration, fps float64) []float32 {
	if duration <= 0 {
		return []float32{0}
	}
	steps := max(1, int(math.Round(duration*fps)))
	times := make([]float32, steps+1)
	for k := 0; k <= steps; k++ {
		if k == steps {
			times[k] = float32(duration)
		} else {
			times[k] = float32(float64(k) * duration / float64(steps))
		}
	}
	return times
}

func ablnAnimDuration(a gltf.Animation) float64 {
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

func ablnMaxKeyframes(c *animcore.AsliceClip) int {
	maxKeys := 0
	for _, ch := range c.Channels {
		if len(ch.Times) > maxKeys {
			maxKeys = len(ch.Times)
		}
	}
	return maxKeys
}

func ablnIndexChannels(a gltf.Animation) map[ablnChannelKey]gltf.AnimationChannel {
	m := make(map[ablnChannelKey]gltf.AnimationChannel, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		k := ablnChannelKey{node: ch.TargetNode, path: ch.Path}
		if _, exists := m[k]; !exists {
			m[k] = ch
		}
	}
	return m
}

func ablnPathOrder(p gltf.TargetPath) int {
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

func ablnSortedChannelKeys(mapA, mapB map[ablnChannelKey]gltf.AnimationChannel) []ablnChannelKey {
	seen := make(map[ablnChannelKey]struct{}, len(mapA)+len(mapB))
	keys := make([]ablnChannelKey, 0, len(mapA)+len(mapB))
	for k := range mapA {
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for k := range mapB {
		if _, ok := seen[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b ablnChannelKey) int {
		if a.node != b.node {
			if a.node < b.node {
				return -1
			}
			return 1
		}
		oa, ob := ablnPathOrder(a.path), ablnPathOrder(b.path)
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

func ablnCleanPrefixes(prefixes []string) []string {
	out := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, strings.ToLower(trimmed))
		}
	}
	return out
}

func ablnNodeMatchesPrefixes(doc *gltf.Document, nodeIdx int, lowerPrefixes []string) bool {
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

func ablnRestValue(doc *gltf.Document, nodeIdx int, path gltf.TargetPath, stride int) []float32 {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		n := doc.Nodes[nodeIdx]
		switch path {
		case gltf.PathTranslation:
			return []float32{n.Translation.X, n.Translation.Y, n.Translation.Z}
		case gltf.PathRotation:
			q := ablnQuatNorm(ablnQuat{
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

func ablnSampleOrRest(ch gltf.AnimationChannel, has bool, t float32, rest []float32) []float32 {
	if !has {
		return rest
	}
	return animcore.SampleOrigChannelFlat(ch, t)
}

func ablnBlendValues(path gltf.TargetPath, stride int, vA, vB []float32, alpha float64) []float32 {
	if path == gltf.PathRotation && len(vA) >= 4 && len(vB) >= 4 {
		qA := ablnReadQuat(vA)
		qB := ablnReadQuat(vB)
		q := ablnQuatSlerp(qA, qB, alpha)
		return []float32{
			ablnCleanZero(float32(q.X)),
			ablnCleanZero(float32(q.Y)),
			ablnCleanZero(float32(q.Z)),
			ablnCleanZero(float32(q.W)),
		}
	}
	out := make([]float32, stride)
	oneMinus := 1.0 - alpha
	for i := 0; i < stride && i < len(vA) && i < len(vB); i++ {
		out[i] = ablnCleanZero(float32(oneMinus*float64(vA[i]) + alpha*float64(vB[i])))
	}
	return out
}

func ablnReadQuat(v []float32) ablnQuat {
	return ablnQuatNorm(ablnQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	})
}

func ablnQuatNorm(q ablnQuat) ablnQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return ablnQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return ablnQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func ablnQuatSlerp(a, b ablnQuat, t float64) ablnQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		b = ablnQuat{-b.X, -b.Y, -b.Z, -b.W}
		dot = -dot
	}
	if dot > 0.999999 {
		return ablnQuatNorm(ablnQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		})
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return ablnQuatNorm(ablnQuat{
		X: wa*a.X + wb*b.X,
		Y: wa*a.Y + wb*b.Y,
		Z: wa*a.Z + wb*b.Z,
		W: wa*a.W + wb*b.W,
	})
}

func ablnUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = ablnCleanZero(-vals[i])
			vals[i+1] = ablnCleanZero(-vals[i+1])
			vals[i+2] = ablnCleanZero(-vals[i+2])
			vals[i+3] = ablnCleanZero(-vals[i+3])
		}
	}
}

func ablnCleanSlice(src []float32) []float32 {
	out := make([]float32, len(src))
	for i, v := range src {
		out[i] = ablnCleanZero(v)
	}
	return out
}

func ablnCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func ablnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animblend-*.tmp")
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
