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
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const astrDefaultConstantTol = 1e-5

// AnimStripOptions configures StripAnimGLB.
type AnimStripOptions struct {
	// DropScale strips all scale channels.
	DropScale bool
	// DropTranslation strips all translation channels (e.g. rotation-only retarget clips).
	DropTranslation bool
	// CollapseConstant collapses any channel whose keyframes are all within ConstantTol of key 0
	// down to two endpoint keyframes [t_start, t_end].
	CollapseConstant bool
	// ConstantTol is the per-component tolerance used by CollapseConstant (0 defaults to 1e-5).
	ConstantTol float64
}

// DefaultAnimStripOptions returns the default options for StripAnimGLB.
func DefaultAnimStripOptions() AnimStripOptions {
	return AnimStripOptions{
		CollapseConstant: true,
		ConstantTol:      astrDefaultConstantTol,
	}
}

// AnimStripReport summarizes the result of StripAnimGLB.
type AnimStripReport struct {
	Input                     string `json:"input"`
	Output                    string `json:"output"`
	ClipsBefore               int    `json:"clipsBefore"`
	ClipsAfter                int    `json:"clipsAfter"`
	ChannelsBefore            int    `json:"channelsBefore"`
	ChannelsAfter             int    `json:"channelsAfter"`
	KeysBefore                int    `json:"keysBefore"`
	KeysAfter                 int    `json:"keysAfter"`
	ScaleChannelsDropped      int    `json:"scaleChannelsDropped"`
	ConstantChannelsCollapsed int    `json:"constantChannelsCollapsed"`
	BytesBefore               int    `json:"bytesBefore"`
	BytesAfter                int    `json:"bytesAfter"`
}

// StripAnimGLB strips scale and translation tracks from every clip of a .glb and collapses constant channels to their endpoint keyframes, writing the deterministic result atomically to outPath and keeping meshes, skins, materials and the node hierarchy. The keys it keeps are unchanged.
func StripAnimGLB(inPath, outPath string, opts AnimStripOptions) (AnimStripReport, error) {
	var rep AnimStripReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animstrip: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animstrip: output path must not be empty")
	}
	if math.IsNaN(opts.ConstantTol) || math.IsInf(opts.ConstantTol, 0) || opts.ConstantTol < 0 {
		return rep, fmt.Errorf("animstrip: constant tolerance must be finite and >= 0, got %v", opts.ConstantTol)
	}
	tol := opts.ConstantTol
	if tol == 0 {
		tol = astrDefaultConstantTol
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animstrip: read input: %w", err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animstrip: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animstrip: input GLB contains no animations")
	}

	var (
		channelsBefore int
		keysBefore     int
		channelsAfter  int
		keysAfter      int
		scaleDropped   int
		constCollapsed int
	)
	for _, a := range doc.Animations {
		for _, ch := range a.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			channelsBefore++
			keysBefore += len(ch.Times)
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	for ai, srcAnim := range doc.Animations {
		clip := astrExtractClip(srcAnim)
		keptChannels := make([]animcore.AsliceChannel, 0, len(clip.Channels))
		for _, ch := range clip.Channels {
			if opts.DropScale && ch.Path == "scale" {
				scaleDropped++
				continue
			}
			if opts.DropTranslation && ch.Path == "translation" {
				continue
			}
			if opts.CollapseConstant && astrCollapseConstantChannel(&ch, tol) {
				constCollapsed++
			}
			channelsAfter++
			keysAfter += len(ch.Times)
			keptChannels = append(keptChannels, ch)
		}
		clip.Channels = keptChannels
		c := clip
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animstrip: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animstrip: verify output glb: %w", err)
	}
	if err := astrWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animstrip: write output: %w", err)
	}

	rep = AnimStripReport{
		Input:                     inPath,
		Output:                    outPath,
		ClipsBefore:               len(doc.Animations),
		ClipsAfter:                len(entries),
		ChannelsBefore:            channelsBefore,
		ChannelsAfter:             channelsAfter,
		KeysBefore:                keysBefore,
		KeysAfter:                 keysAfter,
		ScaleChannelsDropped:      scaleDropped,
		ConstantChannelsCollapsed: constCollapsed,
		BytesBefore:               len(glb),
		BytesAfter:                len(outGLB),
	}
	return rep, nil
}

// astrExtractClip extracts an animation into mutable channels while preserving
// LINEAR, STEP, and CUBICSPLINE interpolation modes and unmodified keyframe values.
func astrExtractClip(a gltf.Animation) animcore.AsliceClip {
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

// astrCollapseConstantChannel collapses ch to [t_start, t_end] when it has more than 2 keys
// and every keyframe is within tol of key 0. Returns true when the channel was collapsed.
func astrCollapseConstantChannel(ch *animcore.AsliceChannel, tol float64) bool {
	n := len(ch.Times)
	if n <= 2 || ch.Stride <= 0 {
		return false
	}
	stride := ch.Stride

	if ch.Interpolation == "CUBICSPLINE" {
		keySpan := 3 * stride
		if len(ch.Values) < n*keySpan {
			return false
		}
		v0 := ch.Values[stride : 2*stride]
		for k := range n {
			base := k * keySpan
			vk := ch.Values[base+stride : base+2*stride]
			if !astrValuesWithinTol(vk, v0, ch.Path == "rotation", tol) {
				return false
			}
			// Check active tangents (in-tangent for k > 0, out-tangent for k < n-1).
			if k > 0 {
				for j := range stride {
					if math.Abs(float64(ch.Values[base+j])) > tol {
						return false
					}
				}
			}
			if k < n-1 {
				for j := range stride {
					if math.Abs(float64(ch.Values[base+2*stride+j])) > tol {
						return false
					}
				}
			}
		}
		collapsed := make([]float32, 2*stride)
		copy(collapsed[:stride], v0)
		copy(collapsed[stride:], v0)
		ch.Interpolation = "LINEAR"
		ch.Times = []float32{ch.Times[0], ch.Times[n-1]}
		ch.Values = collapsed
		return true
	}

	if len(ch.Values) < n*stride {
		return false
	}
	v0 := ch.Values[:stride]
	isRot := ch.Path == "rotation" && stride == 4
	for k := 1; k < n; k++ {
		vk := ch.Values[k*stride : (k+1)*stride]
		if !astrValuesWithinTol(vk, v0, isRot, tol) {
			return false
		}
	}
	collapsed := make([]float32, 2*stride)
	copy(collapsed[:stride], v0)
	copy(collapsed[stride:], v0)
	ch.Times = []float32{ch.Times[0], ch.Times[n-1]}
	ch.Values = collapsed
	return true
}

func astrValuesWithinTol(a, b []float32, isQuat bool, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	direct := true
	for i := range a {
		if math.Abs(float64(a[i])-float64(b[i])) > tol {
			direct = false
			break
		}
	}
	if direct {
		return true
	}
	if !isQuat {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i])+float64(b[i])) > tol {
			return false
		}
	}
	return true
}

func astrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animstrip-*.tmp")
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
