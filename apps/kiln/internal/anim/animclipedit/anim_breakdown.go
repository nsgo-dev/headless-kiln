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

// Pose sliding modes for BreakdownAnimGLB, after Blender's Pose Breakdowner, Push Pose from Breakdown and Relax Pose to Breakdown, and the Graph Editor's Blend to Neighbor and Ease.
const (
	AnimBreakdownModeBreakdown = "breakdown"
	AnimBreakdownModePush      = "push"
	AnimBreakdownModeRelax     = "relax"
	AnimBreakdownModeNeighbor  = "neighbor"
	AnimBreakdownModeEase      = "ease"
)

// abkdTimeEps is how close, in seconds, a key must be to a requested time to count as the key at that time.
const abkdTimeEps = 1e-4

// AnimBreakdownOptions configures BreakdownAnimGLB.
type AnimBreakdownOptions struct {
	// Clip names the clip to edit; it may be empty only when the GLB has exactly one clip.
	Clip string
	// Mode is one of the AnimBreakdownMode* constants.
	Mode string
	// Factor is the slider value. breakdown: 0 is the previous key, 1 the next. push and relax: in [0,1), push by f undoes relax by f and relax by 1 lands on the breakdown. neighbor and ease: in [-1,1], negative leans to the left neighbour or eases out.
	Factor float64
	// Start and End select the keys to edit, in seconds and inclusive; breakdown needs Start == End, the time of the new key.
	Start, End float64
	// Joints limits editing to channels that target nodes matching these joint globs (animcore.MatchJoint); empty edits every node.
	Joints []string
	// Channels is a comma-separated subset of translation, rotation, scale, weights, or all (the default).
	Channels string
}

// AnimBreakdownReport summarizes the result of BreakdownAnimGLB.
type AnimBreakdownReport struct {
	Input               string   `json:"input"`
	Output              string   `json:"output"`
	Clip                string   `json:"clip"`
	Mode                string   `json:"mode"`
	Factor              float64  `json:"factor"`
	Start               float64  `json:"start"`
	End                 float64  `json:"end"`
	Joints              []string `json:"joints,omitempty"`
	Channels            string   `json:"channels"`
	ChannelsEdited      int      `json:"channelsEdited"`
	KeysEdited          int      `json:"keysEdited"`
	KeysInserted        int      `json:"keysInserted"`
	ChannelsSkipped     int      `json:"channelsSkipped"`
	MaxPositionDelta    float64  `json:"maxPositionDelta"`
	MaxRotationDegDelta float64  `json:"maxRotationDegDelta"`
}

type abkdStats struct {
	edited, inserted int
	skipped          bool
	maxPos, maxRot   float64
}

// ValidateAnimBreakdownFactor reports whether factor is in range for mode.
func ValidateAnimBreakdownFactor(mode string, factor float64) error {
	if math.IsNaN(factor) || math.IsInf(factor, 0) {
		return fmt.Errorf("factor must be finite, got %v", factor)
	}
	switch mode {
	case AnimBreakdownModeBreakdown:
		if factor < 0 || factor > 1 {
			return fmt.Errorf("breakdown factor must be in [0,1], got %v", factor)
		}
	case AnimBreakdownModeRelax:
		if factor < 0 || factor > 1 {
			return fmt.Errorf("relax factor must be in [0,1], got %v", factor)
		}
	case AnimBreakdownModePush:
		if factor < 0 || factor >= 1 {
			return fmt.Errorf("push factor must be in [0,1), got %v", factor)
		}
	case AnimBreakdownModeNeighbor, AnimBreakdownModeEase:
		if factor < -1 || factor > 1 {
			return fmt.Errorf("%s factor must be in [-1,1], got %v", mode, factor)
		}
	default:
		return fmt.Errorf("unknown mode %q (want breakdown, push, relax, neighbor, or ease)", mode)
	}
	return nil
}

// BreakdownAnimGLB slides the keys of one clip toward or away from the poses around them, or inserts a breakdown key between two poses, and writes the result to outPath. Rotations are blended by slerp, stay unit length and keep the hemisphere of the key before them; channels on other joints and paths are copied bit for bit.
func BreakdownAnimGLB(inPath, outPath string, opts AnimBreakdownOptions) (AnimBreakdownReport, error) {
	var rep AnimBreakdownReport
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if err := ValidateAnimBreakdownFactor(mode, opts.Factor); err != nil {
		return rep, fmt.Errorf("animbreakdown: %w", err)
	}
	if math.IsNaN(opts.Start) || math.IsNaN(opts.End) || math.IsInf(opts.Start, 0) || math.IsInf(opts.End, 0) || opts.End < opts.Start {
		return rep, fmt.Errorf("animbreakdown: key range [%v, %v] must be finite with start <= end", opts.Start, opts.End)
	}
	if mode == AnimBreakdownModeBreakdown && opts.Start != opts.End {
		return rep, errors.New("animbreakdown: breakdown inserts one key, so start and end must be the same time")
	}
	paths, err := ParseAnimSmoothChannels(opts.Channels)
	if err != nil {
		return rep, fmt.Errorf("animbreakdown: %w", err)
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
		return rep, fmt.Errorf("animbreakdown: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animbreakdown: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animbreakdown: input GLB contains no animations")
	}
	clipIdx := 0
	if name := strings.TrimSpace(opts.Clip); name != "" {
		if clipIdx = animcore.FindClipIndex(doc, name); clipIdx < 0 {
			return rep, diag.Usagef("animbreakdown: clip %q not found (available: %v)", name, animcore.AvailableClipNames(doc))
		}
	} else if len(doc.Animations) > 1 {
		return rep, diag.Usagef("animbreakdown: the GLB has %d clips, so name one with -clip (available: %v)", len(doc.Animations), animcore.AvailableClipNames(doc))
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
			return rep, fmt.Errorf("animbreakdown: no node matches %s", strings.Join(missing, ", "))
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
			var st abkdStats
			out, st = abkdEditChannel(out, mode, opts)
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
		if mode == AnimBreakdownModeBreakdown {
			return rep, fmt.Errorf("animbreakdown: no selected channel has keys on both sides of %gs", opts.Start)
		}
		return rep, fmt.Errorf("animbreakdown: no selected channel has keys in [%gs, %gs] with a key on each side of them", opts.Start, opts.End)
	}

	entries := make([]animcore.AsliceAnimEntry, len(doc.Animations))
	for ai := range doc.Animations {
		entries[ai] = animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1}
	}
	entries[clipIdx] = animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: clipIdx, New: &clip}
	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animbreakdown: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animbreakdown: verify output glb: %w", err)
	}
	if err := asmtWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animbreakdown: write %q: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.Clip = src.Name
	rep.Mode = mode
	rep.Factor = animcore.R6(opts.Factor)
	rep.Start = animcore.R6(opts.Start)
	rep.End = animcore.R6(opts.End)
	rep.Joints = opts.Joints
	rep.Channels = channelsSpec
	rep.MaxPositionDelta = animcore.R6(rep.MaxPositionDelta)
	rep.MaxRotationDegDelta = animcore.R6(rep.MaxRotationDegDelta)
	return rep, nil
}

func abkdInterpName(i gltf.Interpolation) string {
	switch i {
	case gltf.InterpolationCubicSpline:
		return "CUBICSPLINE"
	case gltf.InterpolationStep:
		return "STEP"
	}
	return "LINEAR"
}

// abkdEditChannel applies mode to one channel. CUBICSPLINE channels keep their tangents: only key values move, and breakdown can replace a key there but not insert one, because a new key would change the meaning of the neighbouring tangents.
func abkdEditChannel(ch animcore.AsliceChannel, mode string, opts AnimBreakdownOptions) (animcore.AsliceChannel, abkdStats) {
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

	var touched []int
	if mode == AnimBreakdownModeBreakdown {
		at, prev, next := -1, -1, -1
		for k := range n {
			switch d := t(k) - opts.Start; {
			case math.Abs(d) <= abkdTimeEps:
				at = k
			case d < 0:
				prev = k
			case next < 0:
				next = k
			}
		}
		if prev < 0 || next < 0 || at < 0 && cubic {
			st.skipped = true
			return ch, st
		}
		v := abkdMix(val(prev), val(next), opts.Factor, isRot)
		if at >= 0 {
			copy(ch.Values[valOff(at):], v)
			st.edited = 1
			touched = []int{at}
		} else {
			// prev+1 == next, so the key goes between them.
			ch.Times = slices.Insert(ch.Times, next, float32(opts.Start))
			ch.Values = slices.Insert(ch.Values, next*stride, v...)
			st.inserted = 1
			touched = []int{next}
		}
	} else {
		k := 0
		for k < n {
			if t(k) < opts.Start-abkdTimeEps || t(k) > opts.End+abkdTimeEps {
				k++
				continue
			}
			first := k
			for k < n && t(k) <= opts.End+abkdTimeEps {
				k++
			}
			left, right := first-1, k
			if left < 0 || right >= n {
				st.skipped = true
				continue
			}
			span := t(right) - t(left)
			for j := first; j < right; j++ {
				x := (t(j) - t(left)) / span
				v := abkdSlide(mode, opts.Factor, x, val(left), val(right), val(j), isRot)
				copy(ch.Values[valOff(j):], v)
				touched = append(touched, j)
				st.edited++
			}
		}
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
		// An inserted key has no original value, so it is measured against the curve it replaces.
		var before []float32
		if st.inserted > 0 {
			before = animcore.EvalFlatChannel(ch.Path, ch.Interpolation, origTimes, orig, stride, float32(opts.Start))
		} else {
			before = val(k)
		}
		switch {
		case isRot:
			st.maxRot = max(st.maxRot, asmtQuatAngleDeg(asmtReadQuat(before), asmtReadQuat(v)))
		case ch.Path == string(gltf.PathTranslation) && stride >= 3:
			dx, dy, dz := float64(v[0]-before[0]), float64(v[1]-before[1]), float64(v[2]-before[2])
			st.maxPos = max(st.maxPos, math.Sqrt(dx*dx+dy*dy+dz*dz))
		}
	}
	return ch, st
}

// abkdSlide returns the new value of a key at normalized time x between its left and right bounds.
func abkdSlide(mode string, f, x float64, left, right, cur []float32, isRot bool) []float32 {
	switch mode {
	case AnimBreakdownModeNeighbor:
		if f < 0 {
			return abkdMix(cur, left, -f, isRot)
		}
		return abkdMix(cur, right, f, isRot)
	case AnimBreakdownModeEase:
		e := 1 + 4*math.Abs(f)
		if f >= 0 {
			x = math.Pow(x, e)
		} else {
			x = 1 - math.Pow(1-x, e)
		}
		return abkdMix(left, right, x, isRot)
	}
	scale := 1 - f
	if mode == AnimBreakdownModePush {
		scale = 1 / (1 - f)
	}
	base := abkdMix(left, right, x, isRot)
	if !isRot {
		out := make([]float32, len(cur))
		for c := range cur {
			b := float64(base[c])
			out[c] = float32(b + scale*(float64(cur[c])-b))
		}
		return out
	}
	b := asmtReadQuat(base)
	q := asmtReadQuat(cur)
	if asmtQuatDot(b, q) < 0 {
		q = asmtQuat{-q.X, -q.Y, -q.Z, -q.W}
	}
	r := abkdQuatMul(b, abkdQuatPow(abkdQuatMul(asmtQuat{-b.X, -b.Y, -b.Z, b.W}, q), scale))
	r = asmtNormalizeQuat(r, b)
	return []float32{float32(r.X), float32(r.Y), float32(r.Z), float32(r.W)}
}

// abkdMix interpolates a toward b by t: linearly, or by shortest-arc slerp for rotations.
func abkdMix(a, b []float32, t float64, isRot bool) []float32 {
	if isRot {
		q := asmtSlerp(asmtReadQuat(a), asmtReadQuat(b), t)
		return []float32{float32(q.X), float32(q.Y), float32(q.Z), float32(q.W)}
	}
	out := make([]float32, len(a))
	for c := range a {
		out[c] = float32(float64(a[c]) + t*(float64(b[c])-float64(a[c])))
	}
	return out
}

func abkdQuatMul(a, b asmtQuat) asmtQuat {
	return asmtQuat{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

// abkdQuatPow scales the rotation angle of unit quaternion q, which must have w >= 0, by s.
func abkdQuatPow(q asmtQuat, s float64) asmtQuat {
	sinHalf := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if sinHalf < 1e-12 {
		return asmtQuat{W: 1}
	}
	half := math.Atan2(sinHalf, q.W) * s
	k := math.Sin(half) / sinHalf
	return asmtQuat{q.X * k, q.Y * k, q.Z * k, math.Cos(half)}
}
