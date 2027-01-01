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
	asclMinScale = 1e-6
	asclEps      = 1e-12
)

// AnimScaleOptions configures ScaleAnimGLB, the spatial translation and rotation-amplitude
// scaler for game animation retargeting and motion stylization.
type AnimScaleOptions struct {
	// Clip names the target animation clip in the GLB; when empty, all clips are processed.
	Clip string
	// Node optionally filters target nodes by comma-separated joint globs (animcore.MatchJoint).
	Node string
	// PosScale multiplies translation tracks (default 1.0; 0.0 zeroes translation or freezes at rest with AroundRest).
	PosScale float64
	// RotScale scales rotation amplitude around each node's rest quaternion (default 1.0; 0.0 freezes at rest).
	RotScale float64
	// ScaleAmp scales scale-channel deviation around each node's rest scale (default 1.0; 0.0 freezes at rest).
	ScaleAmp float64
	// WeightScale multiplies morph-target weight tracks (default 1.0).
	WeightScale float64
	// AroundRest scales translation displacement around each node's rest translation instead of scaling raw positions.
	AroundRest bool
	// ClampWeights clamps scaled morph-target weights to [0, 1].
	ClampWeights bool
}

// DefaultAnimScaleOptions returns identity scale factors (1.0 for all channels).
func DefaultAnimScaleOptions() AnimScaleOptions {
	return AnimScaleOptions{
		PosScale:    1.0,
		RotScale:    1.0,
		ScaleAmp:    1.0,
		WeightScale: 1.0,
	}
}

// AnimScaleClipReport summarizes scaling results for one processed animation clip.
type AnimScaleClipReport struct {
	Name                 string  `json:"name"`
	ChannelsTotal        int     `json:"channelsTotal"`
	ChannelsModified     int     `json:"channelsModified"`
	TranslationModified  int     `json:"translationModified"`
	RotationModified     int     `json:"rotationModified"`
	ScaleModified        int     `json:"scaleModified"`
	WeightsModified      int     `json:"weightsModified"`
	MaxRotationDegBefore float64 `json:"maxRotationDegBefore"`
	MaxRotationDegAfter  float64 `json:"maxRotationDegAfter"`
	MaxTranslationBefore float64 `json:"maxTranslationBefore"`
	MaxTranslationAfter  float64 `json:"maxTranslationAfter"`
}

// AnimScaleReport summarizes the result of ScaleAnimGLB.
type AnimScaleReport struct {
	Input          string                `json:"input"`
	Output         string                `json:"output"`
	ClipsProcessed int                   `json:"clipsProcessed"`
	PosScale       float64               `json:"posScale"`
	RotScale       float64               `json:"rotScale"`
	ScaleAmp       float64               `json:"scaleAmp"`
	WeightScale    float64               `json:"weightScale"`
	AroundRest     bool                  `json:"aroundRest"`
	ClampWeights   bool                  `json:"clampWeights"`
	ClipReports    []AnimScaleClipReport `json:"clipReports"`
}

type asclQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ScaleAnimGLB scales translation, rotation amplitude, scale deviation, and morph-target weight
// tracks in a binary glTF (.glb) file while preserving meshes, materials, skins, node hierarchies,
// untouched clips, keyframe timestamps, and channel interpolation modes.
func ScaleAnimGLB(inPath, outPath string, opts AnimScaleOptions) (AnimScaleReport, error) {
	var rep AnimScaleReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animscale: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animscale: output path is required")
	}
	if err := asclValidateScale("pos-scale", opts.PosScale); err != nil {
		return rep, err
	}
	if err := asclValidateScale("rot-scale", opts.RotScale); err != nil {
		return rep, err
	}
	if err := asclValidateScale("scale-amp", opts.ScaleAmp); err != nil {
		return rep, err
	}
	if err := asclValidateScale("weight-scale", opts.WeightScale); err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animscale: read input: %w", err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animscale: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animscale: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetClips := make(map[int]bool, len(doc.Animations))
	if clipFilter != "" {
		idx := animcore.FindClipIndex(doc, clipFilter)
		if idx < 0 {
			return rep, diag.Usagef("animscale: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetClips[idx] = true
	} else {
		for ai := range doc.Animations {
			targetClips[ai] = true
		}
	}

	nodeFilter := animcore.SplitJoints(opts.Node)
	if len(nodeFilter) > 0 {
		matchedAny := false
		for ni := range doc.Nodes {
			if asclNodeMatches(doc, ni, nodeFilter) {
				matchedAny = true
				break
			}
		}
		if !matchedAny {
			return rep, fmt.Errorf("animscale: no nodes match filter %q", opts.Node)
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimScaleClipReport, 0, len(targetClips))

	for ai, srcAnim := range doc.Animations {
		if !targetClips[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clip := asclExtractClip(srcAnim)
		clipRep := asclProcessClip(doc, &clip, nodeFilter, opts)
		if clipRep.Name == "" {
			clipRep.Name = fmt.Sprintf("anim_%d", ai)
		}
		clipReports = append(clipReports, clipRep)

		c := clip
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animscale: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animscale: verify output glb: %w", err)
	}
	if err := asclWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animscale: write output: %w", err)
	}

	rep = AnimScaleReport{
		Input:          inPath,
		Output:         outPath,
		ClipsProcessed: len(clipReports),
		PosScale:       animcore.R6(opts.PosScale),
		RotScale:       animcore.R6(opts.RotScale),
		ScaleAmp:       animcore.R6(opts.ScaleAmp),
		WeightScale:    animcore.R6(opts.WeightScale),
		AroundRest:     opts.AroundRest,
		ClampWeights:   opts.ClampWeights,
		ClipReports:    clipReports,
	}
	return rep, nil
}

func asclValidateScale(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return fmt.Errorf("animscale: %s must be finite and >= 0, got %v", name, v)
	}
	return nil
}

func asclNodeMatches(doc *gltf.Document, nodeIdx int, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return false
	}
	return animcore.MatchAnyJoint(patterns, doc.Nodes[nodeIdx].Name)
}

func asclExtractClip(a gltf.Animation) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		interp := "LINEAR"
		switch ch.Interpolation {
		case gltf.InterpolationStep:
			interp = "STEP"
		case gltf.InterpolationCubicSpline:
			if len(ch.Values) == 3*ch.Stride*len(ch.Times) {
				interp = "CUBICSPLINE"
			}
		}
		times := slices.Clone(ch.Times)
		var vals []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline && interp != "CUBICSPLINE" {
			vals = make([]float32, 0, len(times)*ch.Stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
		channels = append(channels, animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}
	return animcore.AsliceClip{
		Name:     a.Name,
		Channels: channels,
	}
}

func asclProcessClip(doc *gltf.Document, clip *animcore.AsliceClip, nodeFilter []string, opts AnimScaleOptions) AnimScaleClipReport {
	rep := AnimScaleClipReport{
		Name:          clip.Name,
		ChannelsTotal: len(clip.Channels),
	}

	for ci := range clip.Channels {
		ch := &clip.Channels[ci]
		if !asclNodeMatches(doc, ch.Node, nodeFilter) {
			continue
		}

		switch gltf.TargetPath(ch.Path) {
		case gltf.PathTranslation:
			before, after, mod := asclScaleTranslationChannel(doc, ch, opts.PosScale, opts.AroundRest)
			if before > rep.MaxTranslationBefore {
				rep.MaxTranslationBefore = before
			}
			if after > rep.MaxTranslationAfter {
				rep.MaxTranslationAfter = after
			}
			if mod {
				rep.TranslationModified++
				rep.ChannelsModified++
			}
		case gltf.PathRotation:
			beforeDeg, afterDeg, mod := asclScaleRotationChannel(doc, ch, opts.RotScale)
			if beforeDeg > rep.MaxRotationDegBefore {
				rep.MaxRotationDegBefore = beforeDeg
			}
			if afterDeg > rep.MaxRotationDegAfter {
				rep.MaxRotationDegAfter = afterDeg
			}
			if mod {
				rep.RotationModified++
				rep.ChannelsModified++
			}
		case gltf.PathScale:
			if asclScaleScaleChannel(doc, ch, opts.ScaleAmp) {
				rep.ScaleModified++
				rep.ChannelsModified++
			}
		case gltf.PathWeights:
			if asclScaleWeightsChannel(ch, opts.WeightScale, opts.ClampWeights) {
				rep.WeightsModified++
				rep.ChannelsModified++
			}
		}
	}

	rep.MaxRotationDegBefore = animcore.R6(rep.MaxRotationDegBefore)
	rep.MaxRotationDegAfter = animcore.R6(rep.MaxRotationDegAfter)
	rep.MaxTranslationBefore = animcore.R6(rep.MaxTranslationBefore)
	rep.MaxTranslationAfter = animcore.R6(rep.MaxTranslationAfter)
	return rep
}

func asclScaleTranslationChannel(doc *gltf.Document, ch *animcore.AsliceChannel, posScale float64, aroundRest bool) (maxBefore, maxAfter float64, modified bool) {
	if ch.Stride != 3 || len(ch.Times) == 0 {
		return 0, 0, false
	}
	rest := asclRestTranslation(doc, ch.Node)
	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*ch.Stride*len(ch.Times)
	doScale := math.Abs(posScale-1.0) > asclEps

	numKeys := len(ch.Times)
	for k := range numKeys {
		valOff := k * 3
		if cubic {
			valOff = (3*k + 1) * 3
		}
		if valOff+2 >= len(ch.Values) {
			break
		}

		px := float64(ch.Values[valOff+0])
		py := float64(ch.Values[valOff+1])
		pz := float64(ch.Values[valOff+2])
		magBefore := math.Sqrt(px*px + py*py + pz*pz)
		if magBefore > maxBefore {
			maxBefore = magBefore
		}

		if doScale {
			var nx, ny, nz float64
			if aroundRest {
				nx = rest[0] + (px-rest[0])*posScale
				ny = rest[1] + (py-rest[1])*posScale
				nz = rest[2] + (pz-rest[2])*posScale
			} else {
				nx = px * posScale
				ny = py * posScale
				nz = pz * posScale
			}
			ch.Values[valOff+0] = asclCleanZero(float32(nx))
			ch.Values[valOff+1] = asclCleanZero(float32(ny))
			ch.Values[valOff+2] = asclCleanZero(float32(nz))

			if cubic {
				inOff := (3 * k) * 3
				outOff := (3*k + 2) * 3
				for d := range 3 {
					ch.Values[inOff+d] = asclCleanZero(float32(float64(ch.Values[inOff+d]) * posScale))
					ch.Values[outOff+d] = asclCleanZero(float32(float64(ch.Values[outOff+d]) * posScale))
				}
			}

			magAfter := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if magAfter > maxAfter {
				maxAfter = magAfter
			}
		} else if magBefore > maxAfter {
			maxAfter = magBefore
		}
	}
	return maxBefore, maxAfter, doScale
}

func asclScaleRotationChannel(doc *gltf.Document, ch *animcore.AsliceChannel, rotScale float64) (maxBeforeDeg, maxAfterDeg float64, modified bool) {
	if ch.Stride != 4 || len(ch.Times) == 0 {
		return 0, 0, false
	}
	qRest := asclRestQuat(doc, ch.Node)
	qRestInv := asclQuatConj(qRest)
	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*ch.Stride*len(ch.Times)
	doScale := math.Abs(rotScale-1.0) > asclEps

	numKeys := len(ch.Times)
	for k := range numKeys {
		valOff := k * 4
		if cubic {
			valOff = (3*k + 1) * 4
		}
		if valOff+3 >= len(ch.Values) {
			break
		}

		q := asclQuatNorm(asclQuat{
			X: float64(ch.Values[valOff+0]),
			Y: float64(ch.Values[valOff+1]),
			Z: float64(ch.Values[valOff+2]),
			W: float64(ch.Values[valOff+3]),
		})

		qDelta := asclQuatNorm(asclQuatMul(qRestInv, q))
		if qDelta.W < 0 {
			qDelta = asclQuat{-qDelta.X, -qDelta.Y, -qDelta.Z, -qDelta.W}
		}
		vLen := math.Sqrt(qDelta.X*qDelta.X + qDelta.Y*qDelta.Y + qDelta.Z*qDelta.Z)
		theta := 2.0 * math.Atan2(vLen, qDelta.W)
		degBefore := theta * 180.0 / math.Pi
		if degBefore > maxBeforeDeg {
			maxBeforeDeg = degBefore
		}

		if doScale {
			var qScaledDelta asclQuat
			if vLen < asclEps || rotScale == 0 {
				qScaledDelta = asclQuat{W: 1}
			} else {
				ax := qDelta.X / vLen
				ay := qDelta.Y / vLen
				az := qDelta.Z / vLen
				half := 0.5 * theta * rotScale
				s := math.Sin(half)
				c := math.Cos(half)
				qScaledDelta = asclQuat{X: ax * s, Y: ay * s, Z: az * s, W: c}
			}
			qOut := asclQuatNorm(asclQuatMul(qRest, qScaledDelta))
			ch.Values[valOff+0] = asclCleanZero(float32(qOut.X))
			ch.Values[valOff+1] = asclCleanZero(float32(qOut.Y))
			ch.Values[valOff+2] = asclCleanZero(float32(qOut.Z))
			ch.Values[valOff+3] = asclCleanZero(float32(qOut.W))

			if cubic {
				inOff := (3 * k) * 4
				outOff := (3*k + 2) * 4
				for d := range 4 {
					ch.Values[inOff+d] = asclCleanZero(float32(float64(ch.Values[inOff+d]) * rotScale))
					ch.Values[outOff+d] = asclCleanZero(float32(float64(ch.Values[outOff+d]) * rotScale))
				}
			}

			degAfter := asclQuatAngleDeg(qRest, qOut)
			if degAfter > maxAfterDeg {
				maxAfterDeg = degAfter
			}
		} else if degBefore > maxAfterDeg {
			maxAfterDeg = degBefore
		}
	}

	if doScale {
		if cubic {
			asclUnwrapCubicQuats(ch.Values, numKeys)
		} else {
			asclUnwrapQuats(ch.Values)
		}
	}
	return maxBeforeDeg, maxAfterDeg, doScale
}

func asclScaleScaleChannel(doc *gltf.Document, ch *animcore.AsliceChannel, scaleAmp float64) bool {
	if ch.Stride != 3 || len(ch.Times) == 0 {
		return false
	}
	if math.Abs(scaleAmp-1.0) <= asclEps {
		return false
	}
	rest := asclRestScale(doc, ch.Node)
	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*ch.Stride*len(ch.Times)

	numKeys := len(ch.Times)
	for k := range numKeys {
		valOff := k * 3
		if cubic {
			valOff = (3*k + 1) * 3
		}
		if valOff+2 >= len(ch.Values) {
			break
		}
		for d := range 3 {
			s := float64(ch.Values[valOff+d])
			ns := rest[d] + (s-rest[d])*scaleAmp
			if ns < asclMinScale {
				ns = asclMinScale
			}
			ch.Values[valOff+d] = asclCleanZero(float32(ns))
		}
		if cubic {
			inOff := (3 * k) * 3
			outOff := (3*k + 2) * 3
			for d := range 3 {
				ch.Values[inOff+d] = asclCleanZero(float32(float64(ch.Values[inOff+d]) * scaleAmp))
				ch.Values[outOff+d] = asclCleanZero(float32(float64(ch.Values[outOff+d]) * scaleAmp))
			}
		}
	}
	return true
}

func asclScaleWeightsChannel(ch *animcore.AsliceChannel, weightScale float64, clampWeights bool) bool {
	if ch.Stride <= 0 || len(ch.Times) == 0 {
		return false
	}
	doScale := math.Abs(weightScale-1.0) > asclEps
	if !doScale && !clampWeights {
		return false
	}
	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*ch.Stride*len(ch.Times)

	numKeys := len(ch.Times)
	modified := doScale
	for k := range numKeys {
		valOff := k * ch.Stride
		if cubic {
			valOff = (3*k + 1) * ch.Stride
		}
		if valOff+ch.Stride > len(ch.Values) {
			break
		}
		for d := range ch.Stride {
			orig := float64(ch.Values[valOff+d])
			nw := orig * weightScale
			if clampWeights {
				clamped := math.Max(0.0, math.Min(1.0, nw))
				if math.Abs(clamped-orig) > asclEps {
					modified = true
				}
				nw = clamped
			}
			ch.Values[valOff+d] = asclCleanZero(float32(nw))
		}
		if cubic && doScale {
			inOff := (3 * k) * ch.Stride
			outOff := (3*k + 2) * ch.Stride
			for d := range ch.Stride {
				ch.Values[inOff+d] = asclCleanZero(float32(float64(ch.Values[inOff+d]) * weightScale))
				ch.Values[outOff+d] = asclCleanZero(float32(float64(ch.Values[outOff+d]) * weightScale))
			}
		}
	}
	return modified
}

func asclRestTranslation(doc *gltf.Document, nodeIdx int) [3]float64 {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		t := doc.Nodes[nodeIdx].Translation
		return [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
	}
	return [3]float64{}
}

func asclRestQuat(doc *gltf.Document, nodeIdx int) asclQuat {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		r := doc.Nodes[nodeIdx].Rotation
		return asclQuatNorm(asclQuat{
			X: float64(r.X),
			Y: float64(r.Y),
			Z: float64(r.Z),
			W: float64(r.W),
		})
	}
	return asclQuat{W: 1}
}

func asclRestScale(doc *gltf.Document, nodeIdx int) [3]float64 {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		s := doc.Nodes[nodeIdx].Scale
		if s.X != 0 || s.Y != 0 || s.Z != 0 {
			return [3]float64{float64(s.X), float64(s.Y), float64(s.Z)}
		}
	}
	return [3]float64{1, 1, 1}
}

func asclQuatNorm(q asclQuat) asclQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < asclEps {
		return asclQuat{W: 1}
	}
	inv := 1.0 / n
	return asclQuat{X: q.X * inv, Y: q.Y * inv, Z: q.Z * inv, W: q.W * inv}
}

func asclQuatConj(q asclQuat) asclQuat {
	return asclQuat{X: -q.X, Y: -q.Y, Z: -q.Z, W: q.W}
}

func asclQuatMul(a, b asclQuat) asclQuat {
	return asclQuat{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

func asclQuatAngleDeg(a, b asclQuat) float64 {
	d := asclQuatNorm(asclQuatMul(asclQuatConj(a), b))
	if d.W < 0 {
		d = asclQuat{-d.X, -d.Y, -d.Z, -d.W}
	}
	vLen := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	return 2.0 * math.Atan2(vLen, d.W) * 180.0 / math.Pi
}

func asclUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i+0] = asclCleanZero(-vals[i+0])
			vals[i+1] = asclCleanZero(-vals[i+1])
			vals[i+2] = asclCleanZero(-vals[i+2])
			vals[i+3] = asclCleanZero(-vals[i+3])
		}
	}
}

func asclUnwrapCubicQuats(vals []float32, numKeys int) {
	for k := 1; k < numKeys; k++ {
		prev := (3*(k-1) + 1) * 4
		cur := (3*k + 1) * 4
		if cur+3 >= len(vals) {
			break
		}
		dot := vals[prev]*vals[cur] + vals[prev+1]*vals[cur+1] + vals[prev+2]*vals[cur+2] + vals[prev+3]*vals[cur+3]
		if dot < 0 {
			inOff := (3 * k) * 4
			outOff := (3*k + 2) * 4
			for d := range 4 {
				vals[inOff+d] = asclCleanZero(-vals[inOff+d])
				vals[cur+d] = asclCleanZero(-vals[cur+d])
				vals[outOff+d] = asclCleanZero(-vals[outOff+d])
			}
		}
	}
}

func asclCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func asclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animscale-*.tmp")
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
