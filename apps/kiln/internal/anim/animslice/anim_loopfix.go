package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	alfxDefaultMode          = "tail"
	alfxDefaultBlendFraction = 0.15
	alfxMaxBlendFraction     = 0.5
)

// AnimLoopFixOptions configures FixAnimLoopGLB and FixAnimLoopGLBBytes.
type AnimLoopFixOptions struct {
	// Mode selects how start/end pose seams are closed:
	// "tail" (default), "symmetric", or "snap".
	Mode string
	// BlendFraction is the fraction of clip duration in (0, 0.5] used for blending (default 0.15).
	BlendFraction float64
	// Clip selects a single animation clip by name or 0-based index; empty fixes all clips.
	Clip string
	// KeepRootTranslation skips loop-closing on translation channels of root nodes
	// (or nodes matching RootNode) so root-motion cycles do not snap backward.
	KeepRootTranslation bool
	// RootNode optionally names the root node whose translation channel is preserved
	// when KeepRootTranslation is true. When empty, nodes with Parent < 0 are treated as roots.
	RootNode string
}

// DefaultAnimLoopFixOptions returns the default options for FixAnimLoopGLB.
func DefaultAnimLoopFixOptions() AnimLoopFixOptions {
	return AnimLoopFixOptions{
		Mode:                alfxDefaultMode,
		BlendFraction:       alfxDefaultBlendFraction,
		KeepRootTranslation: false,
	}
}

// AnimLoopFixClipReport summarizes loop-closing results for one animation clip.
type AnimLoopFixClipReport struct {
	Name               string  `json:"name"`
	Channels           int     `json:"channels"`
	ModifiedKeyframes  int     `json:"modifiedKeyframes"`
	MaxSeamDeltaBefore float64 `json:"maxSeamDeltaBefore"`
	MaxSeamDeltaAfter  float64 `json:"maxSeamDeltaAfter"`
}

// AnimLoopFixReport summarizes the result of FixAnimLoopGLB or FixAnimLoopGLBBytes.
type AnimLoopFixReport struct {
	Input         string                  `json:"input,omitempty"`
	Output        string                  `json:"output,omitempty"`
	Mode          string                  `json:"mode"`
	BlendFraction float64                 `json:"blendFraction"`
	FixedClips    int                     `json:"fixedClips"`
	Clips         []AnimLoopFixClipReport `json:"clips"`
}

type alfxQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type alfxConfig struct {
	mode                string
	blendFraction       float64
	clip                string
	keepRootTranslation bool
	rootNode            string
}

// FixAnimLoopGLB closes start/end pose seams in one or all animation clips of inPath
// and writes the deterministic GLB atomically to outPath.
func FixAnimLoopGLB(inPath, outPath string, opts AnimLoopFixOptions) (AnimLoopFixReport, error) {
	var rep AnimLoopFixReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animloopfix: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animloopfix: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animloopfix: read %q: %w", inPath, err)
	}

	outGLB, rep, err := FixAnimLoopGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}

	if err := alfxWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animloopfix: write %q: %w", outPath, err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// FixAnimLoopGLBBytes closes start/end pose seams in one or all animation clips
// of a GLB byte buffer and returns the repacked GLB bytes and report.
func FixAnimLoopGLBBytes(glb []byte, opts AnimLoopFixOptions) ([]byte, AnimLoopFixReport, error) {
	var rep AnimLoopFixReport

	cfg, err := alfxResolveConfig(opts)
	if err != nil {
		return nil, rep, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animloopfix: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animloopfix: input GLB contains no animations")
	}

	targetIdx := -1
	if cfg.clip != "" {
		targetIdx, err = alfxResolveClipIndex(doc, cfg.clip)
		if err != nil {
			return nil, rep, err
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimLoopFixClipReport, 0, len(doc.Animations))

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		extracted := AsliceExtractClip(srcAnim)
		outChannels := make([]animcore.AsliceChannel, 0, len(extracted.Channels))
		fixedChannels := 0
		modifiedKeys := 0
		maxBefore := 0.0
		maxAfter := 0.0

		for _, ch := range extracted.Channels {
			if cfg.keepRootTranslation && ch.Path == string(gltf.PathTranslation) && alfxIsRootNode(doc, ch.Node, cfg.rootNode) {
				outChannels = append(outChannels, animcore.AsliceChannel{
					Node:          ch.Node,
					Path:          ch.Path,
					Interpolation: ch.Interpolation,
					Times:         slices.Clone(ch.Times),
					Values:        slices.Clone(ch.Values),
					Stride:        ch.Stride,
				})
				continue
			}

			fixedChannels++
			before := alfxSeamDelta(ch)
			if before > maxBefore {
				maxBefore = before
			}

			outCh, modCount := alfxFixChannel(ch, cfg.mode, cfg.blendFraction)
			modifiedKeys += modCount

			after := alfxSeamDelta(outCh)
			if after > maxAfter {
				maxAfter = after
			}
			outChannels = append(outChannels, outCh)
		}

		c := animcore.AsliceClip{
			Name:     extracted.Name,
			Channels: outChannels,
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		clipReports = append(clipReports, AnimLoopFixClipReport{
			Name:               extracted.Name,
			Channels:           fixedChannels,
			ModifiedKeyframes:  modifiedKeys,
			MaxSeamDeltaBefore: animcore.R6(maxBefore),
			MaxSeamDeltaAfter:  animcore.R6(maxAfter),
		})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animloopfix: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animloopfix: verify output glb: %w", err)
	}

	rep = AnimLoopFixReport{
		Mode:          cfg.mode,
		BlendFraction: animcore.R6(cfg.blendFraction),
		FixedClips:    len(clipReports),
		Clips:         clipReports,
	}
	return outGLB, rep, nil
}

func alfxResolveConfig(opts AnimLoopFixOptions) (alfxConfig, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = alfxDefaultMode
	}
	switch mode {
	case "tail", "symmetric", "snap":
	default:
		return alfxConfig{}, fmt.Errorf("animloopfix: unknown mode %q (want tail, symmetric, or snap)", opts.Mode)
	}

	bf := opts.BlendFraction
	if math.IsNaN(bf) || math.IsInf(bf, 0) || bf <= 0 || bf > alfxMaxBlendFraction {
		return alfxConfig{}, fmt.Errorf("animloopfix: blend fraction must be in (0, %g], got %v", alfxMaxBlendFraction, opts.BlendFraction)
	}

	return alfxConfig{
		mode:                mode,
		blendFraction:       bf,
		clip:                strings.TrimSpace(opts.Clip),
		keepRootTranslation: opts.KeepRootTranslation,
		rootNode:            strings.TrimSpace(opts.RootNode),
	}, nil
}

func alfxResolveClipIndex(doc *gltf.Document, clip string) (int, error) {
	if idx := animcore.FindAnimationIndex(doc, clip); idx >= 0 {
		return idx, nil
	}
	if idx, err := strconv.Atoi(clip); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx, nil
	}
	return -1, fmt.Errorf("animloopfix: clip %q not found (available: %v)", clip, animcore.AvailableClipNames(doc))
}

func alfxIsRootNode(doc *gltf.Document, nodeIdx int, rootNodeName string) bool {
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return false
	}
	if rootNodeName != "" {
		return strings.EqualFold(strings.TrimSpace(doc.Nodes[nodeIdx].Name), rootNodeName)
	}
	return doc.Nodes[nodeIdx].Parent < 0
}

func alfxFixChannel(ch animcore.AsliceChannel, mode string, blendFraction float64) (animcore.AsliceChannel, int) {
	out := animcore.AsliceChannel{
		Node:          ch.Node,
		Path:          ch.Path,
		Interpolation: ch.Interpolation,
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}

	n := len(out.Times)
	stride := out.Stride
	if n < 2 || stride <= 0 || len(out.Values) < n*stride {
		return out, 0
	}

	isRot := out.Path == string(gltf.PathRotation) && stride == 4
	startVal := slices.Clone(out.Values[:stride])
	endVal := slices.Clone(out.Values[(n-1)*stride : n*stride])

	if isRot {
		q0 := alfxNormQuat(alfxReadQuat(startVal))
		qEnd := alfxNormQuat(alfxReadQuat(endVal))
		alfxWriteQuat(startVal, q0)
		alfxWriteQuat(endVal, qEnd)
	}

	modified := 0

	switch mode {
	case "snap":
		dst := out.Values[(n-1)*stride : n*stride]
		if alfxKeyDiffers(dst, startVal, isRot) {
			copy(dst, startVal)
			modified++
		}

	case "tail":
		t0 := float64(out.Times[0])
		tEnd := float64(out.Times[n-1])
		dur := tEnd - t0
		blendStart := tEnd - dur*blendFraction
		span := tEnd - blendStart

		for k := 1; k < n; k++ {
			t := float64(out.Times[k])
			if k < n-1 && (span <= 0 || t <= blendStart) {
				continue
			}
			var w float64
			if k == n-1 {
				w = 1.0
			} else {
				w = alfxSmoothstep((t - blendStart) / span)
			}
			if w <= 0 {
				continue
			}
			dst := out.Values[k*stride : (k+1)*stride]
			blended := alfxBlendKey(dst, startVal, w, isRot)
			if alfxKeyDiffers(dst, blended, isRot) {
				copy(dst, blended)
				modified++
			}
		}

	case "symmetric":
		midVal := alfxBlendKey(startVal, endVal, 0.5, isRot)
		t0 := float64(out.Times[0])
		tEnd := float64(out.Times[n-1])
		dur := tEnd - t0
		halfWin := dur * (blendFraction * 0.5)
		headEnd := t0 + halfWin
		tailStart := tEnd - halfWin

		for k := 0; k < n; k++ {
			t := float64(out.Times[k])
			var w float64
			switch {
			case k == 0 || k == n-1:
				w = 1.0
			case halfWin > 0 && t < headEnd:
				w = alfxSmoothstep((headEnd - t) / halfWin)
			case halfWin > 0 && t > tailStart:
				w = alfxSmoothstep((t - tailStart) / halfWin)
			default:
				continue
			}
			if w <= 0 {
				continue
			}
			dst := out.Values[k*stride : (k+1)*stride]
			blended := alfxBlendKey(dst, midVal, w, isRot)
			if alfxKeyDiffers(dst, blended, isRot) {
				copy(dst, blended)
				modified++
			}
		}
	}

	if isRot {
		asliceUnwrapQuats(out.Values)
	}
	return out, modified
}

func alfxSmoothstep(x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return x * x * (3.0 - 2.0*x)
}

func alfxBlendKey(a, b []float32, w float64, isRot bool) []float32 {
	out := make([]float32, len(a))
	if w >= 1.0 {
		copy(out, b)
		return out
	}
	if w <= 0.0 {
		copy(out, a)
		return out
	}
	if isRot && len(a) == 4 && len(b) == 4 {
		q := alfxSlerp(alfxReadQuat(a), alfxReadQuat(b), w)
		alfxWriteQuat(out, q)
		return out
	}
	omw := 1.0 - w
	for i := range a {
		out[i] = float32(omw*float64(a[i]) + w*float64(b[i]))
	}
	return out
}

func alfxKeyDiffers(a, b []float32, isRot bool) bool {
	if len(a) != len(b) {
		return true
	}
	if isRot && len(a) == 4 {
		return alfxQuatAngle(alfxReadQuat(a), alfxReadQuat(b)) > 1e-7
	}
	for i := range a {
		if math.Abs(float64(a[i])-float64(b[i])) > 1e-7 {
			return true
		}
	}
	return false
}

func alfxSeamDelta(ch animcore.AsliceChannel) float64 {
	n := len(ch.Times)
	stride := ch.Stride
	if n < 2 || stride <= 0 || len(ch.Values) < n*stride {
		return 0
	}
	a := ch.Values[:stride]
	b := ch.Values[(n-1)*stride : n*stride]
	if ch.Path == string(gltf.PathRotation) && stride == 4 {
		return alfxQuatAngle(alfxReadQuat(a), alfxReadQuat(b))
	}
	var sum float64
	for i := range stride {
		d := float64(b[i]) - float64(a[i])
		sum += d * d
	}
	return math.Sqrt(sum)
}

func alfxReadQuat(v []float32) alfxQuat {
	return alfxQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	}
}

func alfxWriteQuat(dst []float32, q alfxQuat) {
	dst[0] = float32(q.X)
	dst[1] = float32(q.Y)
	dst[2] = float32(q.Z)
	dst[3] = float32(q.W)
}

func alfxNormQuat(q alfxQuat) alfxQuat {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l < 1e-12 {
		return alfxQuat{W: 1}
	}
	inv := 1.0 / l
	return alfxQuat{X: q.X * inv, Y: q.Y * inv, Z: q.Z * inv, W: q.W * inv}
}

func alfxQuatAngle(a, b alfxQuat) float64 {
	qa := alfxNormQuat(a)
	qb := alfxNormQuat(b)
	dot := math.Abs(qa.X*qb.X + qa.Y*qb.Y + qa.Z*qb.Z + qa.W*qb.W)
	if dot > 1.0 {
		dot = 1.0
	}
	return 2.0 * math.Acos(dot)
}

func alfxSlerp(a, b alfxQuat, t float64) alfxQuat {
	qa := alfxNormQuat(a)
	qb := alfxNormQuat(b)
	dot := qa.X*qb.X + qa.Y*qb.Y + qa.Z*qb.Z + qa.W*qb.W
	if dot < 0 {
		qb = alfxQuat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
		dot = -dot
	}
	if dot > 0.999999 {
		return alfxNormQuat(alfxQuat{
			X: qa.X + t*(qb.X-qa.X),
			Y: qa.Y + t*(qb.Y-qa.Y),
			Z: qa.Z + t*(qb.Z-qa.Z),
			W: qa.W + t*(qb.W-qa.W),
		})
	}
	if dot > 1.0 {
		dot = 1.0
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return alfxNormQuat(alfxQuat{
		X: wa*qa.X + wb*qb.X,
		Y: wa*qa.Y + wb*qb.Y,
		Z: wa*qa.Z + wb*qb.Z,
		W: wa*qa.W + wb*qb.W,
	})
}

func alfxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animloopfix-*.tmp")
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
