package animclipedit

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Key selections for PropagatePoseGLB, after the modes of Blender's Propagate Pose.
const (
	// AnimPropagateModeHeld edits the next key and the keys after it that hold its value, the old pose the key at the source time was edited away from (Blender's While Held).
	AnimPropagateModeHeld = "held"
	// AnimPropagateModeNext edits the first key after the source time.
	AnimPropagateModeNext = "next"
	// AnimPropagateModeLast edits the clip's last key.
	AnimPropagateModeLast = "last"
	// AnimPropagateModeBeforeEnd edits every key after the source time except the last.
	AnimPropagateModeBeforeEnd = "before-end"
	// AnimPropagateModeTo edits every key after the source time up to an end time, inclusive (Blender's Before Frame).
	AnimPropagateModeTo = "to"
	// AnimPropagateModeKeys edits the keys at listed times (Blender's On Selected Keyframes and On Selected Markers).
	AnimPropagateModeKeys = "keys"
)

// apropHoldEps is how far, per component, a key may differ from the start of a hold and still belong to it.
const apropHoldEps = 1e-4

// AnimPropagateOptions configures PropagatePoseGLB.
type AnimPropagateOptions struct {
	// Clip names the clip to edit; it may be empty only when the GLB has exactly one clip.
	Clip string
	// Mode is one of the AnimPropagateMode* constants.
	Mode string
	// Time is the source pose time in seconds, used when HasTime is set. Its key is inserted when missing (LINEAR and STEP channels), so the source pose holds after the keys around it change.
	Time    float64
	HasTime bool
	// To is the last key time, inclusive, for AnimPropagateModeTo.
	To float64
	// At lists the key times for AnimPropagateModeKeys.
	At []float64
	// Rest writes each node's rest transform or default morph weights instead of the pose at Time, as Blender's Clear Transforms does.
	Rest bool
	// Joints limits editing to channels that target nodes matching these joint globs (animcore.MatchJoint); empty edits every node.
	Joints []string
	// Channels is a comma-separated subset of translation, rotation, scale, weights, or all (the default).
	Channels string
}

// AnimPropagateReport summarizes the result of PropagatePoseGLB.
type AnimPropagateReport struct {
	Input               string    `json:"input"`
	Output              string    `json:"output"`
	Clip                string    `json:"clip"`
	Mode                string    `json:"mode"`
	Source              string    `json:"source"`
	Time                *float64  `json:"time,omitempty"`
	To                  *float64  `json:"to,omitempty"`
	At                  []float64 `json:"at,omitempty"`
	Joints              []string  `json:"joints,omitempty"`
	Channels            string    `json:"channels"`
	ChannelsEdited      int       `json:"channelsEdited"`
	KeysEdited          int       `json:"keysEdited"`
	KeysInserted        int       `json:"keysInserted"`
	ChannelsSkipped     int       `json:"channelsSkipped"`
	MaxPositionDelta    float64   `json:"maxPositionDelta"`
	MaxRotationDegDelta float64   `json:"maxRotationDegDelta"`
}

// ValidateAnimPropagateOptions reports whether the mode and its times fit together, before any file is read.
func ValidateAnimPropagateOptions(opts AnimPropagateOptions) error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch opts.Mode {
	case AnimPropagateModeHeld, AnimPropagateModeNext, AnimPropagateModeLast, AnimPropagateModeBeforeEnd, AnimPropagateModeTo, AnimPropagateModeKeys:
	default:
		return fmt.Errorf("unknown mode %q (want held, next, last, before-end, to, or keys)", opts.Mode)
	}
	if opts.HasTime && !finite(opts.Time) {
		return fmt.Errorf("time must be finite, got %v", opts.Time)
	}
	if !opts.HasTime && !(opts.Rest && opts.Mode == AnimPropagateModeKeys) {
		return errors.New("a source time is required, except when clearing listed keys to rest")
	}
	if opts.Mode == AnimPropagateModeTo {
		if !finite(opts.To) || opts.To < opts.Time {
			return fmt.Errorf("mode to needs an end time at or after %v, got %v", opts.Time, opts.To)
		}
	}
	if (opts.Mode == AnimPropagateModeKeys) != (len(opts.At) > 0) {
		return errors.New("mode keys and a list of key times go together")
	}
	for _, t := range opts.At {
		if !finite(t) {
			return fmt.Errorf("key times must be finite, got %v", t)
		}
	}
	return nil
}

// PropagatePoseGLB copies the pose of the selected joints at one time onto later keys of a clip, or clears keys to the rest pose, and writes the result to outPath. Rotations keep the hemisphere of the key before them; channels on other joints and paths are copied bit for bit. CUBICSPLINE channels keep their tangents and need a key at the source time.
func PropagatePoseGLB(inPath, outPath string, opts AnimPropagateOptions) (AnimPropagateReport, error) {
	var rep AnimPropagateReport
	opts.Mode = strings.ToLower(strings.TrimSpace(opts.Mode))
	if err := ValidateAnimPropagateOptions(opts); err != nil {
		return rep, fmt.Errorf("animpropagate: %w", err)
	}
	paths, err := ParseAnimSmoothChannels(opts.Channels)
	if err != nil {
		return rep, fmt.Errorf("animpropagate: %w", err)
	}
	pathSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		pathSet[p] = true
	}
	channelsSpec := strings.Join(paths, ",")
	if len(paths) == len(asmtAllChannels) {
		channelsSpec = "all"
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animpropagate: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animpropagate: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animpropagate: input GLB contains no animations")
	}
	clipIdx := 0
	if name := strings.TrimSpace(opts.Clip); name != "" {
		if clipIdx = animcore.FindClipIndex(doc, name); clipIdx < 0 {
			return rep, diag.Usagef("animpropagate: clip %q not found (available: %v)", name, animcore.AvailableClipNames(doc))
		}
	} else if len(doc.Animations) > 1 {
		return rep, diag.Usagef("animpropagate: the GLB has %d clips, so name one with -clip (available: %v)", len(doc.Animations), animcore.AvailableClipNames(doc))
	}

	var nodeSet map[int]bool
	if len(opts.Joints) > 0 {
		nodeSet = make(map[int]bool)
		var missing []string
		for _, j := range opts.Joints {
			found := false
			for ni, n := range doc.Nodes {
				if animcore.MatchJoint(j, n.Name) {
					nodeSet[ni] = true
					found = true
				}
			}
			if !found {
				missing = append(missing, j)
			}
		}
		if len(missing) > 0 {
			return rep, fmt.Errorf("animpropagate: no node matches %s", strings.Join(missing, ", "))
		}
	}

	src := doc.Animations[clipIdx]
	clip := animcore.AsliceClip{Name: src.Name, Channels: make([]animcore.AsliceChannel, 0, len(src.Channels))}
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		out := asmtPassthroughChannel(ch, abkdInterpName(ch.Interpolation))
		if pathSet[string(ch.Path)] && (nodeSet == nil || nodeSet[ch.TargetNode]) {
			var rest []float32
			if opts.Rest {
				rest = apropRestValue(doc, ch)
			}
			var st abkdStats
			if !opts.Rest || rest != nil {
				out, st = apropEditChannel(out, opts, rest)
			} else {
				st.skipped = true
			}
			if st.edited+st.inserted > 0 {
				rep.ChannelsEdited++
				rep.KeysEdited += st.edited
				rep.KeysInserted += st.inserted
				rep.MaxPositionDelta = max(rep.MaxPositionDelta, st.maxPos)
				rep.MaxRotationDegDelta = max(rep.MaxRotationDegDelta, st.maxRot)
			}
			if st.skipped {
				rep.ChannelsSkipped++
			}
		}
		clip.Channels = append(clip.Channels, out)
	}
	if rep.KeysEdited+rep.KeysInserted == 0 {
		return rep, fmt.Errorf("animpropagate: mode %s selects no key on the chosen channels", opts.Mode)
	}

	entries := make([]animcore.AsliceAnimEntry, len(doc.Animations))
	for ai := range doc.Animations {
		entries[ai] = animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1}
	}
	entries[clipIdx] = animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: clipIdx, New: &clip}
	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animpropagate: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animpropagate: verify output glb: %w", err)
	}
	if err := asmtWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animpropagate: write %q: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.Clip = src.Name
	rep.Mode = opts.Mode
	rep.Source = "pose"
	if opts.Rest {
		rep.Source = "rest"
	}
	if opts.HasTime {
		t := animcore.R6(opts.Time)
		rep.Time = &t
	}
	if opts.Mode == AnimPropagateModeTo {
		t := animcore.R6(opts.To)
		rep.To = &t
	}
	for _, t := range opts.At {
		rep.At = append(rep.At, animcore.R6(t))
	}
	rep.Joints = opts.Joints
	rep.Channels = channelsSpec
	rep.MaxPositionDelta = animcore.R6(rep.MaxPositionDelta)
	rep.MaxRotationDegDelta = animcore.R6(rep.MaxRotationDegDelta)
	return rep, nil
}

// apropRestValue returns the rest value a channel's node holds without animation, or nil when it has none of the channel's size.
func apropRestValue(doc *gltf.Document, ch gltf.AnimationChannel) []float32 {
	if ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
		return nil
	}
	n := doc.Nodes[ch.TargetNode]
	var v []float32
	switch ch.Path {
	case gltf.PathTranslation:
		v = []float32{n.Translation.X, n.Translation.Y, n.Translation.Z}
	case gltf.PathRotation:
		v = []float32{n.Rotation.X, n.Rotation.Y, n.Rotation.Z, n.Rotation.W}
	case gltf.PathScale:
		v = []float32{n.Scale.X, n.Scale.Y, n.Scale.Z}
	case gltf.PathWeights:
		v = gltf.ResolveWeights(doc, ch.TargetNode)
	}
	if len(v) != ch.Stride {
		return nil
	}
	return v
}

// apropEditChannel writes the source value (rest, or the curve at opts.Time) onto the key at opts.Time and the keys opts.Mode selects.
func apropEditChannel(ch animcore.AsliceChannel, opts AnimPropagateOptions, rest []float32) (animcore.AsliceChannel, abkdStats) {
	var st abkdStats
	n, stride := len(ch.Times), ch.Stride
	cubic := ch.Interpolation == "CUBICSPLINE"
	valOff := func(k int) int {
		if cubic {
			return (3*k + 1) * stride
		}
		return k * stride
	}
	if cubic && len(ch.Values) < 3*n*stride || !cubic && len(ch.Values) < n*stride {
		st.skipped = true
		return ch, st
	}
	isRot := ch.Path == string(gltf.PathRotation) && stride == 4
	orig, origTimes := slices.Clone(ch.Values), slices.Clone(ch.Times)
	val := func(k int) []float32 { return orig[valOff(k) : valOff(k)+stride] }
	t := func(k int) float64 { return float64(origTimes[k]) }
	near := func(a, b float64) bool { return math.Abs(a-b) <= abkdTimeEps }

	at := -1
	if opts.HasTime {
		for k := range n {
			if near(t(k), opts.Time) {
				at = k
			}
		}
	}
	after := func(k int) bool { return !opts.HasTime || t(k) > opts.Time+abkdTimeEps }

	var targets []int
	switch opts.Mode {
	case AnimPropagateModeHeld:
		first := -1
		for k := range n {
			if after(k) {
				first = k
				break
			}
		}
		if first >= 0 {
			targets = append(targets, first)
			for k := first + 1; k < n && apropSameValue(val(k), val(first), isRot); k++ {
				targets = append(targets, k)
			}
		}
	case AnimPropagateModeNext:
		for k := range n {
			if after(k) {
				targets = []int{k}
				break
			}
		}
	case AnimPropagateModeLast:
		if after(n - 1) {
			targets = []int{n - 1}
		}
	case AnimPropagateModeBeforeEnd:
		for k := range n - 1 {
			if after(k) {
				targets = append(targets, k)
			}
		}
	case AnimPropagateModeTo:
		for k := range n {
			if after(k) && t(k) <= opts.To+abkdTimeEps {
				targets = append(targets, k)
			}
		}
	case AnimPropagateModeKeys:
		for k := range n {
			if k != at && slices.ContainsFunc(opts.At, func(a float64) bool { return near(t(k), a) }) {
				targets = append(targets, k)
			}
		}
	}

	insert := opts.HasTime && at < 0
	if len(targets) == 0 && !(opts.Rest && opts.HasTime) || insert && cubic {
		// A pose propagated nowhere changes nothing; a cubic channel cannot gain a key without changing its neighbours' tangents.
		st.skipped = len(targets) > 0
		return ch, st
	}

	source := rest
	if source == nil {
		if at >= 0 {
			source = slices.Clone(val(at))
		} else {
			source = animcore.EvalFlatChannel(ch.Path, ch.Interpolation, origTimes, orig, stride, float32(opts.Time))
		}
	}
	measure := func(before, v []float32) {
		switch {
		case isRot:
			st.maxRot = max(st.maxRot, asmtQuatAngleDeg(asmtReadQuat(before), asmtReadQuat(v)))
		case ch.Path == string(gltf.PathTranslation) && stride >= 3:
			dx, dy, dz := float64(v[0]-before[0]), float64(v[1]-before[1]), float64(v[2]-before[2])
			st.maxPos = max(st.maxPos, math.Sqrt(dx*dx+dy*dy+dz*dz))
		}
	}

	if opts.Rest && at >= 0 {
		targets = append(targets, at)
		slices.Sort(targets)
	}
	for _, k := range targets {
		measure(val(k), source)
		copy(ch.Values[valOff(k):], source)
		st.edited++
	}
	touched := targets
	if insert {
		// at < 0 here, so the new key goes before the first key after Time.
		pos := n
		for k := range n {
			if t(k) > opts.Time {
				pos = k
				break
			}
		}
		measure(animcore.EvalFlatChannel(ch.Path, ch.Interpolation, origTimes, orig, stride, float32(opts.Time)), source)
		ch.Times = slices.Insert(ch.Times, pos, float32(opts.Time))
		ch.Values = slices.Insert(ch.Values, pos*stride, source...)
		st.inserted = 1
		touched = make([]int, 0, len(targets)+1)
		touched = append(touched, pos)
		for _, k := range targets {
			if k >= pos {
				k++
			}
			touched = append(touched, k)
		}
		slices.Sort(touched)
	}

	for _, k := range touched {
		v := ch.Values[valOff(k) : valOff(k)+stride]
		if isRot && k > 0 {
			p := ch.Values[valOff(k-1) : valOff(k-1)+stride]
			if p[0]*v[0]+p[1]*v[1]+p[2]*v[2]+p[3]*v[3] < 0 {
				for c := range v {
					v[c] = -v[c]
				}
			}
		}
		for c := range v {
			v[c] = asmtCleanZero(v[c])
		}
	}
	return ch, st
}

// apropSameValue reports whether a and b hold the same value within apropHoldEps, treating q and -q as one rotation.
func apropSameValue(a, b []float32, isRot bool) bool {
	same := func(sign float32) bool {
		for c := range a {
			if math.Abs(float64(a[c]-sign*b[c])) > apropHoldEps {
				return false
			}
		}
		return true
	}
	return same(1) || isRot && same(-1)
}
