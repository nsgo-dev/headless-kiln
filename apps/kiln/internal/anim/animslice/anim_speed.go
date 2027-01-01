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

// AnimSpeedOptions configures RetimeAnimGLB, the Blender NLA Action retimer,
// speed scaler, and root-translation lock tool for glTF animations.
type AnimSpeedOptions struct {
	// Clip names the target animation clip in the GLB, or gives its 0-based index; when empty, all clips are processed.
	Clip string
	// Speed is the playback speed multiplier (> 0; 0 defaults to 1.0).
	// Values > 1 speed up playback (2.0 halves duration); values < 1 slow it down (0.5 doubles duration).
	Speed float64
	// Duration optionally sets an exact target duration in seconds (> 0).
	// Mutually exclusive with a non-1.0 Speed.
	Duration float64
	// Name renames the retimed clip when a single clip is processed, or names its copy with Append.
	Name string
	// Append keeps the original clips and adds the retimed ones at the end, named Name or <clip>_retimed.
	Append bool
	// Replace drops, with Append, an existing clip that has an added clip's name.
	Replace bool
	// ZeroStart shifts the earliest timestamp of each processed clip to 0.0.
	ZeroStart bool
	// LockRootXZ locks the root node's translation X and Z across all keyframes to its first keyframe.
	LockRootXZ bool
	// LockRootY locks the root node's translation Y across all keyframes to its first keyframe.
	LockRootY bool
	// RootNode optionally names the explicit root node for root translation locking;
	// when empty, auto-detects the skin root joint or top-most animated translation node.
	RootNode string
}

// AnimSpeedClipReport summarizes one processed animation clip.
type AnimSpeedClipReport struct {
	Name           string  `json:"name"`
	OutputClip     string  `json:"outputClip"`
	DurationBefore float64 `json:"durationBefore"`
	DurationAfter  float64 `json:"durationAfter"`
	Channels       int     `json:"channels"`
}

// AnimSpeedReport summarizes the result of RetimeAnimGLB.
type AnimSpeedReport struct {
	Input          string                `json:"input"`
	Output         string                `json:"output"`
	ClipsProcessed int                   `json:"clipsProcessed"`
	Speed          float64               `json:"speed"`
	Append         bool                  `json:"append"`
	RootLockedXZ   bool                  `json:"rootLockedXZ"`
	RootLockedY    bool                  `json:"rootLockedY"`
	ClipReports    []AnimSpeedClipReport `json:"clipReports"`
}

// RetimeAnimGLB retimes, scales playback speed, normalizes start time, and/or
// locks root translation on animation clips in a binary glTF (.glb) file, writing the
// resulting GLB atomically to outPath while preserving meshes, skins, materials, node
// hierarchy, and untouched animation clips.
func RetimeAnimGLB(inPath, outPath string, opts AnimSpeedOptions) (AnimSpeedReport, error) {
	var rep AnimSpeedReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animspeed: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animspeed: output path must not be empty")
	}

	speed := opts.Speed
	if speed == 0 {
		speed = 1.0
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
		return rep, fmt.Errorf("animspeed: speed must be finite and > 0, got %v", opts.Speed)
	}
	if math.IsNaN(opts.Duration) || math.IsInf(opts.Duration, 0) || opts.Duration < 0 {
		return rep, fmt.Errorf("animspeed: duration must be finite and >= 0, got %v", opts.Duration)
	}
	if opts.Duration > 0 && opts.Speed != 0 && math.Abs(opts.Speed-1.0) > 1e-12 {
		return rep, errors.New("animspeed: duration and non-1.0 speed are mutually exclusive")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animspeed: read input: %w", err)
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animspeed: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animspeed: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetSet := make(map[int]bool, len(doc.Animations))
	if clipFilter != "" {
		idx := animcore.FindClipIndex(doc, clipFilter)
		if idx < 0 {
			return rep, diag.Usagef("animspeed: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetSet[idx] = true
	} else {
		for ai := range doc.Animations {
			targetSet[ai] = true
		}
	}

	newName := strings.TrimSpace(opts.Name)
	if newName != "" && len(targetSet) > 1 {
		return rep, fmt.Errorf("animspeed: -name %q names one clip, but all %d are processed; pick one with -clip", newName, len(targetSet))
	}

	explicitRootIdx := -1
	rootName := strings.TrimSpace(opts.RootNode)
	if (opts.LockRootXZ || opts.LockRootY) && rootName != "" {
		explicitRootIdx = aspdFindNodeByName(doc, rootName)
		if explicitRootIdx < 0 {
			return rep, fmt.Errorf("animspeed: root node %q not found in glTF nodes", opts.RootNode)
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+len(targetSet))
	var appended []animcore.AsliceAnimEntry
	clipReports := make([]AnimSpeedClipReport, 0, len(targetSet))
	reportSpeed := speed
	reportedSpeedSet := false

	for ai, srcAnim := range doc.Animations {
		if !targetSet[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clip := aspdExtractClip(srcAnim)
		tStart, tEnd, hasKeys := aspdClipTimeRange(&clip)
		spanBefore := 0.0
		if hasKeys && tEnd > tStart {
			spanBefore = tEnd - tStart
		}

		effSpeed := speed
		if opts.Duration > 0 {
			if spanBefore <= 0 {
				return rep, fmt.Errorf("animspeed: clip %q has zero duration and cannot be retimed to -duration %g", srcAnim.Name, opts.Duration)
			}
			effSpeed = spanBefore / opts.Duration
		}
		if !reportedSpeedSet {
			reportSpeed = effSpeed
			reportedSpeedSet = true
		}

		if hasKeys {
			curStart := tStart
			if opts.ZeroStart && tStart != 0 {
				aspdShiftClipTimes(&clip, -tStart)
				curStart = 0
			}
			if math.Abs(effSpeed-1.0) > 1e-12 {
				aspdScaleClipSpeed(&clip, curStart, effSpeed)
			}
		}

		if opts.LockRootXZ || opts.LockRootY {
			rootIdx := explicitRootIdx
			if rootIdx < 0 {
				rootIdx = aspdDetectRootNode(doc, &clip)
			}
			if rootIdx >= 0 {
				aspdLockRootTranslation(&clip, rootIdx, opts.LockRootXZ, opts.LockRootY)
			}
		}

		tStartAfter, tEndAfter, hasKeysAfter := aspdClipTimeRange(&clip)
		spanAfter := 0.0
		if hasKeysAfter && tEndAfter > tStartAfter {
			spanAfter = tEndAfter - tStartAfter
		}

		if newName != "" {
			clip.Name = newName
		} else if opts.Append {
			clip.Name = ClipOrIndexName(srcAnim.Name, ai) + "_retimed"
		}

		clipReports = append(clipReports, AnimSpeedClipReport{
			Name:           srcAnim.Name,
			OutputClip:     clip.Name,
			DurationBefore: animcore.R6(spanBefore),
			DurationAfter:  animcore.R6(spanAfter),
			Channels:       len(clip.Channels),
		})

		c := clip
		retime := func(t float64) (float64, bool) {
			if !hasKeys {
				return t, true
			}
			origin := tStart
			if opts.ZeroStart && tStart != 0 {
				t -= tStart
				origin = 0
			}
			if math.Abs(effSpeed-1.0) > 1e-12 {
				t = origin + (t-origin)/effSpeed
			}
			return t, t >= -animcore.CevxTimeEps
		}
		entry := animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: []animcore.AsliceEventSource{{Anim: ai, Map: retime}}, Pointers: []animcore.PointerSpan{animcore.PointerSpanMap(ai, 0, math.Inf(1), retime)}}
		if opts.Append {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			appended = append(appended, entry)
			continue
		}
		entries = append(entries, entry)
	}
	entries = AppendClipEntries(doc, entries, appended, opts.Replace)

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animspeed: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animspeed: verify output glb: %w", err)
	}
	if err := aspdWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animspeed: write output: %w", err)
	}

	rep = AnimSpeedReport{
		Input:          inPath,
		Output:         outPath,
		ClipsProcessed: len(clipReports),
		Speed:          animcore.R6(reportSpeed),
		Append:         opts.Append,
		RootLockedXZ:   opts.LockRootXZ,
		RootLockedY:    opts.LockRootY,
		ClipReports:    clipReports,
	}
	return rep, nil
}

// ClipOrIndexName is a clip's name, or anim_<index> for an unnamed one, to build a derived clip's name on.
func ClipOrIndexName(name string, idx int) string {
	if name == "" {
		return fmt.Sprintf("anim_%d", idx)
	}
	return name
}

// AppendClipEntries adds the new clips after the entries kept of doc's own; with replace, a kept clip that has a new clip's name is dropped for it.
func AppendClipEntries(doc *gltf.Document, kept, added []animcore.AsliceAnimEntry, replace bool) []animcore.AsliceAnimEntry {
	if replace {
		kept = slices.DeleteFunc(kept, func(e animcore.AsliceAnimEntry) bool {
			return e.KeepIndex >= 0 && slices.ContainsFunc(added, func(n animcore.AsliceAnimEntry) bool { return n.New.Name == doc.Animations[e.KeepIndex].Name })
		})
	}
	return append(kept, added...)
}

// aspdExtractClip extracts an animation into mutable channels while preserving
// LINEAR, STEP, and CUBICSPLINE interpolation modes and tangent data.
func aspdExtractClip(a gltf.Animation) animcore.AsliceClip {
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
		if ch.Path == gltf.PathRotation && interp != "CUBICSPLINE" {
			aspdUnwrapQuats(vals)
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

func aspdClipTimeRange(c *animcore.AsliceClip) (minT, maxT float64, ok bool) {
	for _, ch := range c.Channels {
		for _, t := range ch.Times {
			tf := float64(t)
			if !ok {
				minT, maxT, ok = tf, tf, true
				continue
			}
			if tf < minT {
				minT = tf
			}
			if tf > maxT {
				maxT = tf
			}
		}
	}
	return minT, maxT, ok
}

func aspdShiftClipTimes(c *animcore.AsliceClip, delta float64) {
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		for k := range ch.Times {
			tNew := float64(ch.Times[k]) + delta
			if tNew < 0 && math.Abs(tNew) < 1e-6 {
				tNew = 0
			}
			ch.Times[k] = aspdCleanZero(float32(tNew))
		}
	}
}

func aspdScaleClipSpeed(c *animcore.AsliceClip, origin, speed float64) {
	inv := 1.0 / speed
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		for k := range ch.Times {
			tNew := origin + (float64(ch.Times[k])-origin)*inv
			if tNew < 0 && math.Abs(tNew) < 1e-6 {
				tNew = 0
			}
			ch.Times[k] = aspdCleanZero(float32(tNew))
		}
		if ch.Interpolation == "CUBICSPLINE" {
			// glTF CUBICSPLINE tangents are time derivatives (dv/dt);
			// scaling timestamps by 1/speed scales dv/dt' by speed so the curve shape is preserved.
			stride := ch.Stride
			keySpan := 3 * stride
			n := len(ch.Times)
			for k := range n {
				base := k * keySpan
				for j := range stride {
					ch.Values[base+j] = aspdCleanZero(float32(float64(ch.Values[base+j]) * speed))
					ch.Values[base+2*stride+j] = aspdCleanZero(float32(float64(ch.Values[base+2*stride+j]) * speed))
				}
			}
		}
	}
}

func aspdFindNodeByName(doc *gltf.Document, name string) int {
	for i, n := range doc.Nodes {
		if n.Name == name {
			return i
		}
	}
	return -1
}

func aspdNodeDepth(doc *gltf.Document, idx int) int {
	depth := 0
	seen := 0
	cur := idx
	for cur >= 0 && cur < len(doc.Nodes) && seen <= len(doc.Nodes) {
		p := doc.Nodes[cur].Parent
		if p < 0 || p >= len(doc.Nodes) || p == cur {
			break
		}
		depth++
		seen++
		cur = p
	}
	return depth
}

func aspdDetectRootNode(doc *gltf.Document, clip *animcore.AsliceClip) int {
	transNodes := make(map[int]bool)
	for _, ch := range clip.Channels {
		if ch.Path == "translation" && ch.Node >= 0 && ch.Node < len(doc.Nodes) {
			transNodes[ch.Node] = true
		}
	}
	if len(transNodes) == 0 {
		return -1
	}

	pickShallowest := func(candidates []int) int {
		if len(candidates) == 0 {
			return -1
		}
		best := candidates[0]
		bestDepth := aspdNodeDepth(doc, best)
		for _, c := range candidates[1:] {
			d := aspdNodeDepth(doc, c)
			if d < bestDepth || (d == bestDepth && c < best) {
				best = c
				bestDepth = d
			}
		}
		return best
	}

	// 1. Prefer the skin root joint(s) that have a translation channel in this clip.
	if len(doc.Skins) > 0 {
		jointSet := make(map[int]bool)
		for _, skin := range doc.Skins {
			for _, j := range skin.Joints {
				if j >= 0 && j < len(doc.Nodes) {
					jointSet[j] = true
				}
			}
		}
		var skinRootCands []int
		var anyJointCands []int
		for j := range jointSet {
			if !transNodes[j] {
				continue
			}
			anyJointCands = append(anyJointCands, j)
			if !aspdHasJointAncestor(doc, j, jointSet) {
				skinRootCands = append(skinRootCands, j)
			}
		}
		if idx := pickShallowest(skinRootCands); idx >= 0 {
			return idx
		}
		if idx := pickShallowest(anyJointCands); idx >= 0 {
			return idx
		}
	}

	// 2. Fall back to the top-most animated translation node in the hierarchy.
	allCands := make([]int, 0, len(transNodes))
	for n := range transNodes {
		allCands = append(allCands, n)
	}
	return pickShallowest(allCands)
}

func aspdHasJointAncestor(doc *gltf.Document, idx int, jointSet map[int]bool) bool {
	seen := 0
	cur := doc.Nodes[idx].Parent
	for cur >= 0 && cur < len(doc.Nodes) && seen <= len(doc.Nodes) {
		if jointSet[cur] {
			return true
		}
		next := doc.Nodes[cur].Parent
		if next == cur {
			break
		}
		cur = next
		seen++
	}
	return false
}

func aspdLockRootTranslation(clip *animcore.AsliceClip, rootIdx int, lockXZ, lockY bool) {
	for ci := range clip.Channels {
		ch := &clip.Channels[ci]
		if ch.Node != rootIdx || ch.Path != "translation" || ch.Stride < 3 || len(ch.Times) == 0 {
			continue
		}
		n := len(ch.Times)
		if ch.Interpolation == "CUBICSPLINE" {
			stride := ch.Stride
			keySpan := 3 * stride
			if len(ch.Values) < keySpan {
				continue
			}
			firstX := ch.Values[stride+0]
			firstY := ch.Values[stride+1]
			firstZ := ch.Values[stride+2]
			for k := range n {
				base := k * keySpan
				vOff := base + stride
				if lockXZ {
					ch.Values[vOff+0] = firstX
					ch.Values[vOff+2] = firstZ
					ch.Values[base+0] = 0
					ch.Values[base+2] = 0
					ch.Values[base+2*stride+0] = 0
					ch.Values[base+2*stride+2] = 0
				}
				if lockY {
					ch.Values[vOff+1] = firstY
					ch.Values[base+1] = 0
					ch.Values[base+2*stride+1] = 0
				}
			}
			continue
		}

		if len(ch.Values) < 3 {
			continue
		}
		firstX := ch.Values[0]
		firstY := ch.Values[1]
		firstZ := ch.Values[2]
		for k := range n {
			off := k * ch.Stride
			if lockXZ {
				ch.Values[off+0] = firstX
				ch.Values[off+2] = firstZ
			}
			if lockY {
				ch.Values[off+1] = firstY
			}
		}
	}
}

func aspdUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aspdCleanZero(-vals[i])
			vals[i+1] = aspdCleanZero(-vals[i+1])
			vals[i+2] = aspdCleanZero(-vals[i+2])
			vals[i+3] = aspdCleanZero(-vals[i+3])
		}
	}
}

func aspdCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aspdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animspeed-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
