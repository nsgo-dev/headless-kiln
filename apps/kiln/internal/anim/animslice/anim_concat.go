package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	acncDefaultOutName  = "montage"
	acncDefaultBlendSec = 0.15
	acncDefaultFPS      = 30.0
)

// AnimConcatOptions configures ConcatAnimGLB.
type AnimConcatOptions struct {
	// Clips is the ordered list of 2 or more clips to concatenate, each a name or 0-based index (repeats allowed).
	Clips []string
	// OutName names the generated montage clip (empty defaults to "montage").
	OutName string
	// BlendSec is the crossfade overlap duration in seconds between consecutive clips (0 means hard cut).
	BlendSec float64
	// FPS is the uniform output frame rate in frames per second (0 defaults to 30.0).
	FPS float64
	// Anchor is ConcatAnchorTravel, which carries a rig's root travel over each seam, or ConcatAnchorNone (the default when empty).
	Anchor string
	// Only writes only the generated montage clip, dropping the document's other clips.
	Only bool
	// Replace puts the montage in the place of an existing clip named OutName instead of appending it beside.
	Replace bool
}

// DefaultAnimConcatOptions returns the default options for ConcatAnimGLB.
func DefaultAnimConcatOptions() AnimConcatOptions {
	return AnimConcatOptions{
		OutName:  acncDefaultOutName,
		BlendSec: acncDefaultBlendSec,
		FPS:      acncDefaultFPS,
		Anchor:   ConcatAnchorTravel,
	}
}

// AnimConcatSegment describes one source clip's placement in the concatenated montage timeline.
type AnimConcatSegment struct {
	Clip     string  `json:"clip"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Duration float64 `json:"duration"`
	BlendIn  float64 `json:"blendIn"`
	// Offset is how far, in metres along x, y and z, the segment is moved to carry on from the travel before it.
	Offset []float64 `json:"offset,omitempty"`
	// From is how many seconds of the source clip a pose match skipped, and Anchor what the segment was lined up by when that is a joint or a velocity.
	From   float64 `json:"from,omitempty"`
	Anchor string  `json:"anchor,omitempty"`
}

// AnimConcatReport summarizes the result of ConcatAnimGLB.
type AnimConcatReport struct {
	Input           string              `json:"input"`
	Output          string              `json:"output"`
	OutName         string              `json:"outName"`
	Duration        float64             `json:"duration"`
	Frames          int                 `json:"frames"`
	FPS             float64             `json:"fps"`
	BlendSec        float64             `json:"blendSec"`
	Anchor          string              `json:"anchor,omitempty"`
	Channels        int                 `json:"channels"`
	TotalAnimations int                 `json:"totalAnimations"`
	Segments        []AnimConcatSegment `json:"segments"`
}

type acncChannelKey struct {
	node int
	path gltf.TargetPath
}

type acncQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type acncResolvedSegment struct {
	clipName string
	anim     gltf.Animation
	channels map[acncChannelKey]gltf.AnimationChannel
	duration float64
	start    float64
	end      float64
	blendIn  float64
}

// ConcatAnimGLB chains 2 or more animation clips inside inPath sequentially into a single montage clip
// with configurable smooth crossfade transitions, resamples onto a uniform output frame rate, and writes
// the resulting deterministic GLB atomically to outPath while preserving all meshes, materials, skins,
// and node hierarchy.
func ConcatAnimGLB(inPath, outPath string, opts AnimConcatOptions) (AnimConcatReport, error) {
	var rep AnimConcatReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animconcat: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animconcat: output path is required")
	}

	clipNames := acncCleanClips(opts.Clips)
	if len(clipNames) < 2 {
		return rep, fmt.Errorf("animconcat: at least 2 clips are required, got %d", len(clipNames))
	}

	blendSec := opts.BlendSec
	if math.IsNaN(blendSec) || math.IsInf(blendSec, 0) || blendSec < 0 {
		return rep, fmt.Errorf("animconcat: blend-sec must be finite and >= 0, got %v", opts.BlendSec)
	}

	fps := opts.FPS
	if fps == 0 {
		fps = acncDefaultFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return rep, fmt.Errorf("animconcat: fps must be finite and > 0, got %v", opts.FPS)
	}

	anchor := opts.Anchor
	if anchor == "" {
		anchor = ConcatAnchorNone
	}
	if anchor != ConcatAnchorTravel && anchor != ConcatAnchorNone {
		return rep, fmt.Errorf("animconcat: unknown anchor %q (want %s or %s)", opts.Anchor, ConcatAnchorTravel, ConcatAnchorNone)
	}

	outName := strings.TrimSpace(opts.OutName)
	if outName == "" {
		outName = acncDefaultOutName
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animconcat: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animconcat: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animconcat: input GLB contains no animations")
	}

	segments := make([]acncResolvedSegment, 0, len(clipNames))
	segAnims := make([]int, 0, len(clipNames))
	for _, name := range clipNames {
		idx := animcore.FindClipIndex(doc, name)
		if idx < 0 {
			return rep, diag.Usagef("animconcat: clip %q not found (available: %v)", name, animcore.AvailableClipNames(doc))
		}
		a := doc.Animations[idx]
		dispName := a.Name
		if dispName == "" {
			dispName = name
		}
		segAnims = append(segAnims, idx)
		segments = append(segments, acncResolvedSegment{
			clipName: dispName,
			anim:     a,
			channels: acncIndexChannels(a),
			duration: acncAnimDuration(a),
		})
	}

	built, totalDur, frameCount, repSegments := acncBuildConcatClip(doc, segments, outName, blendSec, fps, anchor)
	// Each source clip's markers follow it to where its segment starts in the montage.
	events := make([]animcore.AsliceEventSource, len(segments))
	pointers := make([]animcore.PointerSpan, len(segments))
	for i, seg := range segments {
		events[i] = animcore.AsliceEventSource{Anim: segAnims[i], Map: animcore.CevxWindow(0, seg.duration, -seg.start)}
		pointers[i] = animcore.PointerSpan{Anim: segAnims[i], From: 0, To: seg.duration, Scale: 1, At: seg.start}
	}

	var entries []animcore.AsliceAnimEntry
	if opts.Only {
		c := built
		entries = []animcore.AsliceAnimEntry{{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events, Pointers: pointers}}
	} else {
		entries = make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+1)
		c := built
		montage := animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events, Pointers: pointers}
		replaced := false
		for ai, existing := range doc.Animations {
			if opts.Replace && !replaced && existing.Name == outName {
				entries = append(entries, montage)
				replaced = true
				continue
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		}
		if !replaced {
			entries = append(entries, montage)
		}
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animconcat: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animconcat: verify output glb: %w", err)
	}
	if err := acncWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animconcat: write %q: %w", outPath, err)
	}

	rep = AnimConcatReport{
		Input:           inPath,
		Output:          outPath,
		OutName:         outName,
		Duration:        animcore.R6(totalDur),
		Frames:          frameCount,
		FPS:             fps,
		BlendSec:        animcore.R6(blendSec),
		Anchor:          anchor,
		Channels:        len(built.Channels),
		TotalAnimations: len(outDoc.Animations),
		Segments:        repSegments,
	}
	return rep, nil
}

func acncBuildConcatClip(
	doc *gltf.Document,
	segments []acncResolvedSegment,
	outName string,
	blendSec, fps float64,
	anchor string,
) (animcore.AsliceClip, float64, int, []AnimConcatSegment) {
	// Schedule segments sequentially; clamp each overlap so consecutive transition windows never collide.
	segments[0].start = 0
	segments[0].end = segments[0].duration
	segments[0].blendIn = 0

	for i := 1; i < len(segments); i++ {
		prev := &segments[i-1]
		availPrev := prev.duration - prev.blendIn
		if availPrev < 0 {
			availPrev = 0
		}
		overlap := math.Min(blendSec, math.Min(availPrev, segments[i].duration))
		if overlap < 0 {
			overlap = 0
		}
		segments[i].blendIn = overlap
		segments[i].start = prev.end - overlap
		segments[i].end = segments[i].start + segments[i].duration
	}

	totalDur := segments[len(segments)-1].end
	times := acncBuildSampleTimes(totalDur, fps)

	var travel *acncTravel
	if anchor == ConcatAnchorTravel {
		travel = acncCarryTravel(doc, segments)
	}

	keys, strides := acncSortedChannelKeys(segments)
	outChannels := make([]animcore.AsliceChannel, 0, len(keys))

	for _, key := range keys {
		stride := strides[key]
		if stride <= 0 {
			continue
		}
		rest := acncRestValue(doc, key.node, key.path, stride)
		vals := make([]float32, 0, len(times)*stride)

		for _, tf32 := range times {
			t := float64(tf32)
			sample := acncEvalChannelAt(segments, travel, key, stride, t, rest)
			vals = append(vals, sample...)
		}

		if key.path == gltf.PathRotation {
			acncUnwrapQuats(vals)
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

	repSegs := make([]AnimConcatSegment, len(segments))
	for i, seg := range segments {
		repSegs[i] = AnimConcatSegment{
			Clip:     seg.clipName,
			Start:    animcore.R6(seg.start),
			End:      animcore.R6(seg.end),
			Duration: animcore.R6(seg.duration),
			BlendIn:  animcore.R6(seg.blendIn),
		}
		if travel != nil && i > 0 {
			o := travel.offset[i]
			repSegs[i].Offset = []float64{animcore.R6(float64(o.X)), animcore.R6(float64(o.Y)), animcore.R6(float64(o.Z))}
		}
	}

	return animcore.AsliceClip{
		Name:     outName,
		Channels: outChannels,
	}, totalDur, len(times), repSegs
}

func acncEvalChannelAt(
	segments []acncResolvedSegment,
	travel *acncTravel,
	key acncChannelKey,
	stride int,
	t float64,
	rest []float32,
) []float32 {
	// Check whether t lies strictly inside a crossfade overlap window (S_k, E_{k-1}).
	for k := 1; k < len(segments); k++ {
		seg := segments[k]
		if seg.blendIn <= 0 {
			continue
		}
		prev := segments[k-1]
		if t > seg.start && t < prev.end {
			u := (t - seg.start) / seg.blendIn
			if u < 0 {
				u = 0
			} else if u > 1 {
				u = 1
			}
			alpha := 0.5 * (1.0 - math.Cos(math.Pi*u))
			vA := travel.shift(k-1, prev, key, t-prev.start, acncSampleSegment(prev, key, t-prev.start, rest))
			vB := travel.shift(k, seg, key, t-seg.start, acncSampleSegment(seg, key, t-seg.start, rest))
			return acncBlendValues(key.path, stride, vA, vB, alpha)
		}
	}

	// Otherwise, select the single owning segment.
	owner := len(segments) - 1
	for i := 0; i < len(segments)-1; i++ {
		if t < segments[i].end {
			owner = i
			break
		}
	}
	seg := segments[owner]
	localT := t - seg.start
	if localT < 0 {
		localT = 0
	} else if localT > seg.duration {
		localT = seg.duration
	}
	return acncCleanSlice(travel.shift(owner, seg, key, localT, acncSampleSegment(seg, key, localT, rest)))
}

func acncSampleSegment(seg acncResolvedSegment, key acncChannelKey, localT float64, rest []float32) []float32 {
	ch, ok := seg.channels[key]
	if !ok {
		return rest
	}
	if localT < 0 {
		localT = 0
	}
	return animcore.SampleOrigChannelFlat(ch, float32(localT))
}

func acncCleanClips(clips []string) []string {
	out := make([]string, 0, len(clips))
	for _, c := range clips {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func acncBuildSampleTimes(duration, fps float64) []float32 {
	if duration <= 0 {
		return []float32{0}
	}
	steps := max(1, int(math.Round(duration*fps)))
	times := make([]float32, steps+1)
	for k := 0; k <= steps; k++ {
		if k == steps {
			times[k] = acncCleanZero(float32(duration))
		} else {
			times[k] = acncCleanZero(float32(float64(k) * duration / float64(steps)))
		}
	}
	return times
}

func acncAnimDuration(a gltf.Animation) float64 {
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

func acncIndexChannels(a gltf.Animation) map[acncChannelKey]gltf.AnimationChannel {
	m := make(map[acncChannelKey]gltf.AnimationChannel, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		k := acncChannelKey{node: ch.TargetNode, path: ch.Path}
		if _, exists := m[k]; !exists {
			m[k] = ch
		}
	}
	return m
}

func acncPathOrder(p gltf.TargetPath) int {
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

func acncSortedChannelKeys(segments []acncResolvedSegment) ([]acncChannelKey, map[acncChannelKey]int) {
	strides := make(map[acncChannelKey]int)
	keys := make([]acncChannelKey, 0)
	for _, seg := range segments {
		for k, ch := range seg.channels {
			if _, ok := strides[k]; !ok {
				strides[k] = ch.Stride
				keys = append(keys, k)
			}
		}
	}
	slices.SortFunc(keys, func(a, b acncChannelKey) int {
		if a.node != b.node {
			if a.node < b.node {
				return -1
			}
			return 1
		}
		oa, ob := acncPathOrder(a.path), acncPathOrder(b.path)
		if oa != ob {
			if oa < ob {
				return -1
			}
			return 1
		}
		return strings.Compare(string(a.path), string(b.path))
	})
	return keys, strides
}

func acncRestValue(doc *gltf.Document, nodeIdx int, path gltf.TargetPath, stride int) []float32 {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		n := doc.Nodes[nodeIdx]
		switch path {
		case gltf.PathTranslation:
			return []float32{n.Translation.X, n.Translation.Y, n.Translation.Z}
		case gltf.PathRotation:
			q := acncQuatNorm(acncQuat{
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

func acncBlendValues(path gltf.TargetPath, stride int, vA, vB []float32, alpha float64) []float32 {
	if path == gltf.PathRotation && len(vA) >= 4 && len(vB) >= 4 {
		qA := acncReadQuat(vA)
		qB := acncReadQuat(vB)
		q := acncQuatSlerp(qA, qB, alpha)
		return []float32{
			acncCleanZero(float32(q.X)),
			acncCleanZero(float32(q.Y)),
			acncCleanZero(float32(q.Z)),
			acncCleanZero(float32(q.W)),
		}
	}
	out := make([]float32, stride)
	oneMinus := 1.0 - alpha
	for i := 0; i < stride && i < len(vA) && i < len(vB); i++ {
		out[i] = acncCleanZero(float32(oneMinus*float64(vA[i]) + alpha*float64(vB[i])))
	}
	return out
}

func acncReadQuat(v []float32) acncQuat {
	return acncQuatNorm(acncQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	})
}

func acncQuatNorm(q acncQuat) acncQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return acncQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return acncQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func acncQuatSlerp(a, b acncQuat, t float64) acncQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		b = acncQuat{-b.X, -b.Y, -b.Z, -b.W}
		dot = -dot
	}
	if dot > 0.999999 {
		return acncQuatNorm(acncQuat{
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
	return acncQuatNorm(acncQuat{
		X: wa*a.X + wb*b.X,
		Y: wa*a.Y + wb*b.Y,
		Z: wa*a.Z + wb*b.Z,
		W: wa*a.W + wb*b.W,
	})
}

func acncUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = acncCleanZero(-vals[i])
			vals[i+1] = acncCleanZero(-vals[i+1])
			vals[i+2] = acncCleanZero(-vals[i+2])
			vals[i+3] = acncCleanZero(-vals[i+3])
		}
	}
}

func acncCleanSlice(src []float32) []float32 {
	out := make([]float32, len(src))
	for i, v := range src {
		out[i] = acncCleanZero(v)
	}
	return out
}

func acncCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func acncWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animconcat-*.tmp")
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
