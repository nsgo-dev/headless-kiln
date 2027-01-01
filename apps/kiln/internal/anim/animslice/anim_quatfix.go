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
	aqfxZeroNormEps = 1e-12
	aqfxUnitTol     = 1e-5
)

// AnimQuatFixOptions configures FixAnimQuatsGLB and FixAnimQuatsGLBBytes, which
// repair non-unit or invalid rotation quaternions and enforce shortest-arc
// hemisphere continuity across glTF/GLB skeletal animation tracks.
type AnimQuatFixOptions struct {
	// Clip optionally selects a single animation clip by exact name or 0-based index;
	// empty processes all animation clips in the GLB.
	Clip string
	// Normalize normalizes rotation quaternions to unit length and replaces zero/NaN/Inf
	// quaternions with identity (0, 0, 0, 1). Default true.
	Normalize bool
	// EnforceContinuity negates q[i] whenever dot(q[i-1], q[i]) < 0 so consecutive
	// keyframes always interpolate along the shortest rotational arc. Default true.
	EnforceContinuity bool
	// CanonicalStart ensures the first keyframe q[0] has w >= 0 before propagating
	// hemisphere continuity. Default false.
	CanonicalStart bool
}

// DefaultAnimQuatFixOptions returns the default options for FixAnimQuatsGLB.
func DefaultAnimQuatFixOptions() AnimQuatFixOptions {
	return AnimQuatFixOptions{
		Normalize:         true,
		EnforceContinuity: true,
		CanonicalStart:    false,
	}
}

// AnimQuatFixClipReport summarizes quaternion repairs for one processed animation clip.
type AnimQuatFixClipReport struct {
	Index                int    `json:"index"`
	Name                 string `json:"name"`
	RotationChannels     int    `json:"rotationChannels"`
	TotalQuaternions     int    `json:"totalQuaternions"`
	FlippedSignCount     int    `json:"flippedSignCount"`
	RenormalizedCount    int    `json:"renormalizedCount"`
	RepairedInvalidCount int    `json:"repairedInvalidCount"`
}

// AnimQuatFixReport summarizes the outcome of FixAnimQuatsGLB / FixAnimQuatsGLBBytes.
type AnimQuatFixReport struct {
	Input                string                  `json:"input,omitempty"`
	Output               string                  `json:"output,omitempty"`
	TotalAnimations      int                     `json:"totalAnimations"`
	ProcessedClips       int                     `json:"processedClips"`
	RotationChannels     int                     `json:"rotationChannels"`
	TotalQuaternions     int                     `json:"totalQuaternions"`
	FlippedSignCount     int                     `json:"flippedSignCount"`
	RenormalizedCount    int                     `json:"renormalizedCount"`
	RepairedInvalidCount int                     `json:"repairedInvalidCount"`
	Clips                []AnimQuatFixClipReport `json:"clips"`
}

type aqfxChannelStats struct {
	modified             bool
	totalQuaternions     int
	flippedSignCount     int
	renormalizedCount    int
	repairedInvalidCount int
}

// FixAnimQuatsGLB repairs rotation quaternions in one or all animation clips of inPath
// and writes the resulting deterministic GLB atomically to outPath. All non-rotation
// channels, meshes, skins, materials, and untouched clips are preserved losslessly.
func FixAnimQuatsGLB(inPath, outPath string, opts AnimQuatFixOptions) (AnimQuatFixReport, error) {
	var rep AnimQuatFixReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animquatfix: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animquatfix: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animquatfix: read %q: %w", inPath, err)
	}

	outGLB, rep, err := FixAnimQuatsGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}

	if err := aqfxWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animquatfix: write %q: %w", outPath, err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// FixAnimQuatsGLBBytes repairs rotation quaternions in one or all animation clips of
// the input GLB bytes and returns the repacked GLB bytes along with a detailed report.
func FixAnimQuatsGLBBytes(in []byte, opts AnimQuatFixOptions) ([]byte, AnimQuatFixReport, error) {
	var rep AnimQuatFixReport
	if len(in) == 0 {
		return nil, rep, errors.New("animquatfix: input GLB is empty")
	}

	doc, err := modelfile.Load(in, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animquatfix: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animquatfix: input GLB contains no animations")
	}

	targetIdx, err := aqfxFindClipIndex(doc, opts.Clip)
	if err != nil {
		return nil, rep, err
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimQuatFixClipReport, 0, len(doc.Animations))

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clipRep := AnimQuatFixClipReport{
			Index: ai,
			Name:  srcAnim.Name,
		}
		outChannels := make([]animcore.AsliceChannel, 0, len(srcAnim.Channels))
		clipModified := false

		for _, ch := range srcAnim.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			if ch.Path != gltf.PathRotation || ch.Stride != 4 {
				outChannels = append(outChannels, aqfxPassthroughChannel(ch))
				continue
			}

			outCh, st := aqfxFixRotationChannel(ch, opts)
			outChannels = append(outChannels, outCh)

			clipRep.RotationChannels++
			clipRep.TotalQuaternions += st.totalQuaternions
			clipRep.FlippedSignCount += st.flippedSignCount
			clipRep.RenormalizedCount += st.renormalizedCount
			clipRep.RepairedInvalidCount += st.repairedInvalidCount
			if st.modified {
				clipModified = true
			}
		}

		if !clipModified {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		} else {
			c := animcore.AsliceClip{
				Name:     srcAnim.Name,
				Channels: outChannels,
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}

		clipReports = append(clipReports, clipRep)
		rep.ProcessedClips++
		rep.RotationChannels += clipRep.RotationChannels
		rep.TotalQuaternions += clipRep.TotalQuaternions
		rep.FlippedSignCount += clipRep.FlippedSignCount
		rep.RenormalizedCount += clipRep.RenormalizedCount
		rep.RepairedInvalidCount += clipRep.RepairedInvalidCount
	}

	outGLB, err := AsliceRepackGLB(in, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animquatfix: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animquatfix: verify output glb: %w", err)
	}

	rep.TotalAnimations = len(outDoc.Animations)
	rep.Clips = clipReports
	return outGLB, rep, nil
}

func aqfxFindClipIndex(doc *gltf.Document, clip string) (int, error) {
	trimmed := strings.TrimSpace(clip)
	if trimmed == "" {
		return -1, nil
	}
	if idx := animcore.FindClipIndex(doc, trimmed); idx >= 0 {
		return idx, nil
	}
	return -1, diag.Usagef("animquatfix: clip %q not found (available: %v, count: %d)", trimmed, animcore.AvailableClipNames(doc), len(doc.Animations))
}

func aqfxInterpString(interp gltf.Interpolation) string {
	switch interp {
	case gltf.InterpolationCubicSpline:
		return "CUBICSPLINE"
	case gltf.InterpolationStep:
		return "STEP"
	default:
		return "LINEAR"
	}
}

func aqfxPassthroughChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: aqfxInterpString(ch.Interpolation),
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}
}

func aqfxFixRotationChannel(ch gltf.AnimationChannel, opts AnimQuatFixOptions) (animcore.AsliceChannel, aqfxChannelStats) {
	n := len(ch.Times)
	isCubic := ch.Interpolation == gltf.InterpolationCubicSpline

	if isCubic {
		if len(ch.Values) < 3*4*n {
			return aqfxPassthroughChannel(ch), aqfxChannelStats{}
		}
		outVals := slices.Clone(ch.Values[:3*4*n])
		st := aqfxFixQuatBuffer(outVals, n, true, opts)
		if !st.modified {
			return aqfxPassthroughChannel(ch), st
		}
		return animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: "CUBICSPLINE",
			Times:         slices.Clone(ch.Times),
			Values:        outVals,
			Stride:        4,
		}, st
	}

	if len(ch.Values) < 4*n {
		return aqfxPassthroughChannel(ch), aqfxChannelStats{}
	}
	outVals := slices.Clone(ch.Values[:4*n])
	st := aqfxFixQuatBuffer(outVals, n, false, opts)
	if !st.modified {
		return aqfxPassthroughChannel(ch), st
	}
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: aqfxInterpString(ch.Interpolation),
		Times:         slices.Clone(ch.Times),
		Values:        outVals,
		Stride:        4,
	}, st
}

func aqfxFixQuatBuffer(vals []float32, n int, isCubic bool, opts AnimQuatFixOptions) aqfxChannelStats {
	st := aqfxChannelStats{
		totalQuaternions: n,
	}
	var prev [4]float64
	hasPrev := false

	for k := range n {
		valOff := k * 4
		if isCubic {
			valOff = (3*k + 1) * 4
		}

		q := [4]float64{
			float64(vals[valOff+0]),
			float64(vals[valOff+1]),
			float64(vals[valOff+2]),
			float64(vals[valOff+3]),
		}

		if opts.Normalize {
			repaired, renormed := aqfxNormalizeQuat(&q)
			if repaired {
				st.repairedInvalidCount++
				st.modified = true
				aqfxWriteVec4(vals, valOff, q)
				if isCubic {
					// Ensure tangents are finite when repairing an invalid keyframe value.
					aqfxSanitizeTangent(vals, (3*k+0)*4)
					aqfxSanitizeTangent(vals, (3*k+2)*4)
				}
			} else if renormed {
				st.renormalizedCount++
				st.modified = true
				aqfxWriteVec4(vals, valOff, q)
			}
		}

		flip := false
		if k == 0 {
			if opts.CanonicalStart && q[3] < 0 {
				flip = true
			}
		} else if opts.EnforceContinuity && hasPrev {
			dot := prev[0]*q[0] + prev[1]*q[1] + prev[2]*q[2] + prev[3]*q[3]
			if dot < 0 {
				flip = true
			}
		}

		if flip {
			q[0] = -q[0]
			q[1] = -q[1]
			q[2] = -q[2]
			q[3] = -q[3]
			aqfxWriteVec4(vals, valOff, q)
			if isCubic {
				aqfxNegateVec4(vals, (3*k+0)*4)
				aqfxNegateVec4(vals, (3*k+2)*4)
			}
			st.flippedSignCount++
			st.modified = true
		}

		prev = q
		hasPrev = true
	}

	return st
}

func aqfxNormalizeQuat(q *[4]float64) (repaired bool, renormalized bool) {
	if !aqfxIsFinite(q[0]) || !aqfxIsFinite(q[1]) || !aqfxIsFinite(q[2]) || !aqfxIsFinite(q[3]) {
		*q = [4]float64{0, 0, 0, 1}
		return true, false
	}
	lenSq := q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]
	if !aqfxIsFinite(lenSq) {
		*q = [4]float64{0, 0, 0, 1}
		return true, false
	}
	norm := math.Sqrt(lenSq)
	if norm < aqfxZeroNormEps {
		*q = [4]float64{0, 0, 0, 1}
		return true, false
	}
	if math.Abs(norm-1.0) > aqfxUnitTol {
		inv := 1.0 / norm
		q[0] *= inv
		q[1] *= inv
		q[2] *= inv
		q[3] *= inv
		return false, true
	}
	return false, false
}

func aqfxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func aqfxCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aqfxWriteVec4(vals []float32, off int, q [4]float64) {
	vals[off+0] = aqfxCleanZero(float32(q[0]))
	vals[off+1] = aqfxCleanZero(float32(q[1]))
	vals[off+2] = aqfxCleanZero(float32(q[2]))
	vals[off+3] = aqfxCleanZero(float32(q[3]))
}

func aqfxNegateVec4(vals []float32, off int) {
	for i := range 4 {
		vals[off+i] = aqfxCleanZero(-vals[off+i])
	}
}

func aqfxSanitizeTangent(vals []float32, off int) {
	for i := range 4 {
		v := float64(vals[off+i])
		if !aqfxIsFinite(v) {
			vals[off+i] = 0
		}
	}
}

func aqfxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animquatfix-*.tmp")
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
