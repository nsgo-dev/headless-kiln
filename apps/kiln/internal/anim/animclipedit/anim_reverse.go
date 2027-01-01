package animclipedit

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

const arevTimeEps = 1e-6

// AnimReverseOptions configures ReverseAnimGLB.
type AnimReverseOptions struct {
	// Clip names a single animation clip to process, or gives its 0-based index; empty processes all clips in the GLB.
	Clip string
	// Name sets the output clip name when targeting a single clip (in place or appended).
	Name string
	// PingPong appends the reversed clip onto the forward clip (avoiding duplicating the shared
	// turnaround keyframe at t = dur), producing a seamless 2*dur forward-and-back loop.
	PingPong bool
	// Append keeps original clips intact and appends newly created reversed/ping-pong clip(s)
	// with Name or a <orig>_reverse / <orig>_pingpong suffix.
	Append bool
	// Replace drops, with Append, an existing clip that has an added clip's name.
	Replace bool
}

// AnimReverseClipReport describes the time-reversal or ping-pong outcome for one animation clip.
type AnimReverseClipReport struct {
	SourceClip       string  `json:"sourceClip"`
	OutputClip       string  `json:"outputClip"`
	OriginalDuration float64 `json:"originalDuration"`
	OutputDuration   float64 `json:"outputDuration"`
	KeyframesBefore  int     `json:"keyframesBefore"`
	KeyframesAfter   int     `json:"keyframesAfter"`
	Channels         int     `json:"channels"`
	PingPong         bool    `json:"pingPong"`
	Appended         bool    `json:"appended"`
}

// AnimReverseReport summarizes the result of ReverseAnimGLB.
type AnimReverseReport struct {
	Input           string                  `json:"input"`
	Output          string                  `json:"output"`
	PingPong        bool                    `json:"pingPong"`
	Append          bool                    `json:"append"`
	TotalAnimations int                     `json:"totalAnimations"`
	ClipsProcessed  int                     `json:"clipsProcessed"`
	Clips           []AnimReverseClipReport `json:"clips"`
}

// ReverseAnimGLB reverses one or all animation clips in a binary glTF (.glb) file, or builds
// seamless 2*dur ping-pong loops when opts.PingPong is true. All meshes, materials, skins, nodes,
// untouched clips, and channel interpolation modes (including CUBICSPLINE tangents) are preserved,
// and the deterministic GLB is written atomically to outPath.
func ReverseAnimGLB(inPath, outPath string, opts AnimReverseOptions) (AnimReverseReport, error) {
	var rep AnimReverseReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animreverse: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animreverse: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animreverse: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animreverse: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animreverse: input GLB contains no animations")
	}

	targetSet := make(map[int]bool, len(doc.Animations))
	if clipFilter := strings.TrimSpace(opts.Clip); clipFilter != "" {
		idx := animcore.FindClipIndex(doc, clipFilter)
		if idx < 0 {
			return rep, diag.Usagef("animreverse: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetSet[idx] = true
	} else {
		for ai := range doc.Animations {
			targetSet[ai] = true
		}
	}

	customName := strings.TrimSpace(opts.Name)
	if customName != "" && len(targetSet) > 1 {
		return rep, fmt.Errorf("animreverse: -name %q can only be used when targeting a single clip (matched %d clips)", customName, len(targetSet))
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+len(targetSet))
	appendedEntries := make([]animcore.AsliceAnimEntry, 0, len(targetSet))
	clipReports := make([]AnimReverseClipReport, 0, len(targetSet))

	for ai, srcAnim := range doc.Animations {
		if !targetSet[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		origDur := arevAnimDuration(srcAnim)
		keysBefore := arevCountAnimKeyframes(srcAnim)
		extracted := arevExtractClip(srcAnim)

		outName := arevResolveOutputName(srcAnim.Name, ai, customName, opts.PingPong, opts.Append)
		var outClip animcore.AsliceClip
		if opts.PingPong {
			outClip = arevPingPongClip(extracted, origDur, outName)
		} else {
			outClip = arevReverseClip(extracted, origDur, outName)
		}

		outDur := arevClipDuration(&outClip)
		keysAfter := arevCountClipKeyframes(&outClip)
		c := outClip
		events := []animcore.AsliceEventSource{{Anim: ai, Map: func(t float64) (float64, bool) { return max(0, origDur-t), true }}}
		pointers := []animcore.PointerSpan{{Anim: ai, From: 0, To: origDur, Scale: -1, At: origDur}}
		if opts.PingPong {
			pointers = []animcore.PointerSpan{{Anim: ai, From: 0, To: origDur, Scale: 1}, {Anim: ai, From: 0, To: origDur, Scale: -1, At: 2 * origDur}}
			// The forward half keeps each marker and the backward half mirrors it about the turnaround, except at the turnaround itself and the loop seam.
			events = []animcore.AsliceEventSource{
				{Anim: ai, Map: func(t float64) (float64, bool) { return t, true }},
				{Anim: ai, Map: func(t float64) (float64, bool) {
					return 2*origDur - t, t > animcore.CevxTimeEps && t < origDur-animcore.CevxTimeEps
				}},
			}
		}

		if opts.Append {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			appendedEntries = append(appendedEntries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: events, Pointers: pointers})
		} else {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: events, Pointers: pointers})
		}

		srcDisplay := arevClipDisplayName(srcAnim.Name, ai)
		outDisplay := outClip.Name
		if outDisplay == "" {
			outDisplay = srcDisplay
		}
		clipReports = append(clipReports, AnimReverseClipReport{
			SourceClip:       srcDisplay,
			OutputClip:       outDisplay,
			OriginalDuration: animcore.R6(origDur),
			OutputDuration:   animcore.R6(outDur),
			KeyframesBefore:  keysBefore,
			KeyframesAfter:   keysAfter,
			Channels:         len(outClip.Channels),
			PingPong:         opts.PingPong,
			Appended:         opts.Append,
		})
	}

	entries = animslice.AppendClipEntries(doc, entries, appendedEntries, opts.Replace)

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animreverse: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animreverse: verify output glb: %w", err)
	}
	if err := arevWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animreverse: write %q: %w", outPath, err)
	}

	rep = AnimReverseReport{
		Input:           inPath,
		Output:          outPath,
		PingPong:        opts.PingPong,
		Append:          opts.Append,
		TotalAnimations: len(outDoc.Animations),
		ClipsProcessed:  len(clipReports),
		Clips:           clipReports,
	}
	return rep, nil
}

func arevResolveOutputName(origName string, idx int, customName string, pingPong, appendMode bool) string {
	if customName != "" {
		return customName
	}
	if !appendMode {
		return origName
	}
	base := animslice.ClipOrIndexName(origName, idx)
	if pingPong {
		return base + "_pingpong"
	}
	return base + "_reverse"
}

func arevClipDisplayName(name string, idx int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("#%d", idx)
}

func arevExtractClip(a gltf.Animation) animcore.AsliceClip {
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

func arevReverseClip(src animcore.AsliceClip, dur float64, outName string) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		channels = append(channels, arevReverseChannel(ch, dur))
	}
	return animcore.AsliceClip{
		Name:     outName,
		Channels: channels,
	}
}

func arevReverseChannel(ch animcore.AsliceChannel, dur float64) animcore.AsliceChannel {
	n := len(ch.Times)
	stride := ch.Stride
	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*stride*n

	revTimes := make([]float32, n)
	var revVals []float32
	if cubic {
		revVals = make([]float32, 3*stride*n)
	} else {
		revVals = make([]float32, stride*n)
	}

	for i := range n {
		src := n - 1 - i
		tNew := dur - float64(ch.Times[src])
		if tNew < 0 {
			tNew = 0
		}
		tf := arevCleanZero(float32(tNew))
		if i > 0 && tf < revTimes[i-1] {
			tf = revTimes[i-1]
		}
		revTimes[i] = tf

		if cubic {
			// Swap and negate tangents: (in', val', out') = (-out, val, -in).
			srcIn := (3 * src) * stride
			srcVal := (3*src + 1) * stride
			srcOut := (3*src + 2) * stride
			dstIn := (3 * i) * stride
			dstVal := (3*i + 1) * stride
			dstOut := (3*i + 2) * stride
			for d := range stride {
				revVals[dstIn+d] = arevCleanZero(-ch.Values[srcOut+d])
				revVals[dstVal+d] = arevCleanZero(ch.Values[srcVal+d])
				revVals[dstOut+d] = arevCleanZero(-ch.Values[srcIn+d])
			}
		} else {
			srcOff := src * stride
			dstOff := i * stride
			for d := range stride {
				revVals[dstOff+d] = arevCleanZero(ch.Values[srcOff+d])
			}
		}
	}

	if ch.Path == "rotation" {
		if cubic {
			arevUnwrapCubicQuats(revVals, n)
		} else {
			arevUnwrapQuats(revVals)
		}
	}

	return animcore.AsliceChannel{
		Node:          ch.Node,
		Path:          ch.Path,
		Interpolation: ch.Interpolation,
		Times:         revTimes,
		Values:        revVals,
		Stride:        stride,
	}
}

func arevPingPongClip(src animcore.AsliceClip, dur float64, outName string) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		channels = append(channels, arevPingPongChannel(ch, dur))
	}
	return animcore.AsliceClip{
		Name:     outName,
		Channels: channels,
	}
}

func arevPingPongChannel(ch animcore.AsliceChannel, dur float64) animcore.AsliceChannel {
	n := len(ch.Times)
	stride := ch.Stride
	if n <= 1 {
		return animcore.AsliceChannel{
			Node:          ch.Node,
			Path:          ch.Path,
			Interpolation: ch.Interpolation,
			Times:         slices.Clone(ch.Times),
			Values:        slices.Clone(ch.Values),
			Stride:        stride,
		}
	}

	cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*stride*n
	lastT := float64(ch.Times[n-1])
	sharedTurnaround := math.Abs(dur-lastT) <= arevTimeEps

	var outKeys int
	if sharedTurnaround {
		outKeys = 2*n - 1
	} else {
		outKeys = 2 * n
	}

	outTimes := make([]float32, 0, outKeys)
	var outVals []float32
	if cubic {
		outVals = make([]float32, 0, 3*stride*outKeys)
	} else {
		outVals = make([]float32, 0, stride*outKeys)
	}

	// 1. Forward half: keys 0..n-1.
	for i := range n {
		outTimes = append(outTimes, arevCleanZero(ch.Times[i]))
		if cubic {
			inOff := (3 * i) * stride
			valOff := (3*i + 1) * stride
			outOff := (3*i + 2) * stride
			for d := range stride {
				outVals = append(outVals, arevCleanZero(ch.Values[inOff+d]))
			}
			for d := range stride {
				outVals = append(outVals, arevCleanZero(ch.Values[valOff+d]))
			}
			if i == n-1 {
				if sharedTurnaround {
					// At the shared turnaround keyframe (t = dur), the outgoing segment is the
					// time-reversed final segment, whose start out-tangent is -in_{n-1}.
					for d := range stride {
						outVals = append(outVals, arevCleanZero(-ch.Values[inOff+d]))
					}
				} else {
					// Flat hold from lastT to 2*dur - lastT uses zero out-tangent.
					for range stride {
						outVals = append(outVals, 0)
					}
				}
			} else {
				for d := range stride {
					outVals = append(outVals, arevCleanZero(ch.Values[outOff+d]))
				}
			}
		} else {
			off := i * stride
			for d := range stride {
				outVals = append(outVals, arevCleanZero(ch.Values[off+d]))
			}
		}
	}

	// 2. Reversed half: keys startSrc down to 0, mirrored around t = dur -> t' = 2*dur - t.
	startSrc := n - 2
	if !sharedTurnaround {
		startSrc = n - 1
	}
	for src := startSrc; src >= 0; src-- {
		tNew := 2.0*dur - float64(ch.Times[src])
		if tNew < 0 {
			tNew = 0
		}
		tf := arevCleanZero(float32(tNew))
		if len(outTimes) > 0 && tf < outTimes[len(outTimes)-1] {
			tf = outTimes[len(outTimes)-1]
		}
		outTimes = append(outTimes, tf)

		if cubic {
			srcIn := (3 * src) * stride
			srcVal := (3*src + 1) * stride
			srcOut := (3*src + 2) * stride
			if src == n-1 && !sharedTurnaround {
				// End of flat hold on [lastT, 2*dur - lastT]: zero in-tangent, outgoing tangent -in_{n-1}.
				for range stride {
					outVals = append(outVals, 0)
				}
				for d := range stride {
					outVals = append(outVals, arevCleanZero(ch.Values[srcVal+d]))
				}
				for d := range stride {
					outVals = append(outVals, arevCleanZero(-ch.Values[srcIn+d]))
				}
			} else {
				// Standard reversed tangent mapping: (in', val', out') = (-out, val, -in).
				for d := range stride {
					outVals = append(outVals, arevCleanZero(-ch.Values[srcOut+d]))
				}
				for d := range stride {
					outVals = append(outVals, arevCleanZero(ch.Values[srcVal+d]))
				}
				for d := range stride {
					outVals = append(outVals, arevCleanZero(-ch.Values[srcIn+d]))
				}
			}
		} else {
			off := src * stride
			for d := range stride {
				outVals = append(outVals, arevCleanZero(ch.Values[off+d]))
			}
		}
	}

	if ch.Path == "rotation" {
		if cubic {
			arevUnwrapCubicQuats(outVals, len(outTimes))
		} else {
			arevUnwrapQuats(outVals)
		}
	}

	return animcore.AsliceChannel{
		Node:          ch.Node,
		Path:          ch.Path,
		Interpolation: ch.Interpolation,
		Times:         outTimes,
		Values:        outVals,
		Stride:        stride,
	}
}

func arevAnimDuration(a gltf.Animation) float64 {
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

func arevClipDuration(c *animcore.AsliceClip) float64 {
	var dur float64
	for _, ch := range c.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}

func arevCountAnimKeyframes(a gltf.Animation) int {
	total := 0
	for _, ch := range a.Channels {
		total += len(ch.Times)
	}
	return total
}

func arevCountClipKeyframes(c *animcore.AsliceClip) int {
	total := 0
	for _, ch := range c.Channels {
		total += len(ch.Times)
	}
	return total
}

func arevUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i+0] = arevCleanZero(-vals[i+0])
			vals[i+1] = arevCleanZero(-vals[i+1])
			vals[i+2] = arevCleanZero(-vals[i+2])
			vals[i+3] = arevCleanZero(-vals[i+3])
		}
	}
}

func arevUnwrapCubicQuats(vals []float32, numKeys int) {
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
				vals[inOff+d] = arevCleanZero(-vals[inOff+d])
				vals[cur+d] = arevCleanZero(-vals[cur+d])
				vals[outOff+d] = arevCleanZero(-vals[outOff+d])
			}
		}
	}
}

func arevCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func arevWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animreverse-*.tmp")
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
