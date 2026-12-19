package animbvh

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// DefaultLiveLinkFPS is the frame rate Live Link Face records at, which the frame field of its timecodes counts.
const DefaultLiveLinkFPS = 60

// maxLiveLinkKeys bounds the keys a capture clip may hold.
const maxLiveLinkKeys = 1_000_000

// The rotation columns of a Live Link Face recording, per bone, in yaw, pitch, roll order.
var liveLinkRotations = []struct {
	bone    string
	columns [3]string
}{
	{"Head", [3]string{"HeadYaw", "HeadPitch", "HeadRoll"}},
	{"LeftEye", [3]string{"LeftEyeYaw", "LeftEyePitch", "LeftEyeRoll"}},
	{"RightEye", [3]string{"RightEyeYaw", "RightEyePitch", "RightEyeRoll"}},
}

// LiveLinkTake is a parsed Live Link Face recording: each row's time in seconds from the first row, and each value column's samples.
type LiveLinkTake struct {
	Times   []float64
	Columns []string
	// Values holds one series per column, as long as Times.
	Values [][]float64
}

// ParseLiveLinkCSV reads an Apple ARKit face capture as Unreal's Live Link Face app records it: a Timecode column of SMPTE hh:mm:ss:ff.fff timecodes counted at captureFPS frames a second, a BlendShapeCount column it ignores, then numeric columns (the blend shapes, and head and eye yaw, pitch and roll in radians). Rows that repeat the previous row's time are dropped; a time running backwards is an error, except across midnight.
func ParseLiveLinkCSV(data []byte, captureFPS float64) (*LiveLinkTake, error) {
	if !(captureFPS > 0) || math.IsInf(captureFPS, 0) {
		return nil, fmt.Errorf("live link: capture frame rate must be positive, got %v", captureFPS)
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("live link: header: %w", err)
	}
	tc := -1
	var cols []int
	take := &LiveLinkTake{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		switch {
		case strings.EqualFold(h, "Timecode"):
			tc = i
		case strings.EqualFold(h, "BlendShapeCount"), h == "":
		default:
			if slices.Contains(take.Columns, h) {
				return nil, fmt.Errorf("live link: column %q appears twice", h)
			}
			cols = append(cols, i)
			take.Columns = append(take.Columns, h)
		}
	}
	if tc < 0 {
		return nil, errors.New("live link: no Timecode column")
	}
	if len(cols) == 0 {
		return nil, errors.New("live link: no value columns")
	}
	take.Values = make([][]float64, len(cols))
	var first, prev, wrap float64
	for line := 2; ; line++ {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("live link: %w", err)
		}
		t, err := ParseTimecode(rec[tc], captureFPS)
		if err != nil {
			return nil, fmt.Errorf("live link: line %d: %w", line, err)
		}
		t += wrap
		if len(take.Times) == 0 {
			first = t
		} else if t < prev {
			if prev-t < 12*3600 {
				return nil, fmt.Errorf("live link: line %d: timecode %s runs backwards", line, rec[tc])
			}
			wrap += 24 * 3600
			t += 24 * 3600
		}
		if len(take.Times) > 0 && t == prev {
			continue
		}
		prev = t
		take.Times = append(take.Times, t-first)
		for k, c := range cols {
			v, err := strconv.ParseFloat(strings.TrimSpace(rec[c]), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("live link: line %d: %s is not a finite number: %q", line, take.Columns[k], rec[c])
			}
			take.Values[k] = append(take.Values[k], v)
		}
	}
	if len(take.Times) == 0 {
		return nil, errors.New("live link: no frames")
	}
	return take, nil
}

// parseTimecode turns an SMPTE hh:mm:ss:ff timecode, whose frame field may carry a fraction (ff.fff) and follow a semicolon in drop-frame notation, into seconds at fps frames a second.
func ParseTimecode(s string, fps float64) (float64, error) {
	s = strings.TrimSpace(s)
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ':' || r == ';' })
	if len(parts) != 4 {
		return 0, fmt.Errorf("timecode %q is not hh:mm:ss:ff", s)
	}
	var v [4]float64
	for i, p := range parts {
		x, err := strconv.ParseFloat(p, 64)
		if err != nil || x < 0 || math.IsInf(x, 0) || (i < 3 && x != math.Trunc(x)) {
			return 0, fmt.Errorf("timecode %q is not hh:mm:ss:ff", s)
		}
		v[i] = x
	}
	if v[1] >= 60 || v[2] >= 60 || v[3] >= math.Ceil(fps) {
		return 0, fmt.Errorf("timecode %q is out of range at %v fps", s, fps)
	}
	return v[0]*3600 + v[1]*60 + v[2] + v[3]/fps, nil
}

// LiveLinkOptions steer LiveLinkClip.
type LiveLinkOptions struct {
	// FPS is the clip's key rate.
	FPS int
	// Start and End are the seconds of the take to keep, from its first row; End 0 keeps the rest.
	Start, End float64
	// Smooth is the passes of Gaussian smoothing over every resampled column, each SmoothWindow keys wide (default 5, made odd and at least 3).
	Smooth, SmoothWindow int
	// ShapeMap names the morph target a column drives where the mesh does not use the ARKit name.
	ShapeMap map[string]string
	// Map is the rig's bone map, or nil to guess it from its bone names.
	Map *anim3d.BoneMap
}

// LiveLinkReport is what LiveLinkClip matched and wrote.
type LiveLinkReport struct {
	Rows     int     `json:"rows"`
	Duration float64 `json:"duration"`
	Keys     int     `json:"keys"`
	// Shapes maps each matched column to the morph target it drives.
	Shapes map[string]string `json:"shapes,omitempty"`
	// Unmatched are the shape columns no mesh has a morph target for.
	Unmatched []string `json:"unmatched,omitempty"`
	// Bones maps Head, LeftEye and RightEye to the joints their rotation columns turn.
	Bones map[string]string `json:"bones,omitempty"`
	// MissingBones are the bones whose rotation columns the rig has no joint for.
	MissingBones []string `json:"missingBones,omitempty"`
	Smooth       int      `json:"smooth,omitempty"`
	SmoothWindow int      `json:"smoothWindow,omitempty"`
}

// LiveLinkClip turns a face capture into a clip of doc: each blend shape column keys the weight of the morph target of that name (exactly, then with ARKit's lower-case initial, then ignoring case, or as ShapeMap names it) on every mesh that has one, and the head and eye yaw, pitch and roll columns turn the Head, LeftEye and RightEye joints, resampled at FPS. Yaw, pitch and roll are radians about the model's up (+Y), side (+X, the character's left) and forward (+Z) axes, right-handed and applied in that order, so positive yaw looks to the character's left, positive pitch looks down and positive roll tilts toward the right shoulder; each turns its joint about its own pivot whatever the joint's rest orientation.
func LiveLinkClip(doc *gltf.Document, take *LiveLinkTake, o LiveLinkOptions) (scenecore4.GLBNodeAnimation, LiveLinkReport, error) {
	var an scenecore4.GLBNodeAnimation
	rep := LiveLinkReport{Rows: len(take.Times)}
	if o.FPS < 1 {
		return an, rep, fmt.Errorf("live link: fps must be positive, got %d", o.FPS)
	}
	if o.Smooth < 0 || o.SmoothWindow < 0 {
		return an, rep, errors.New("live link: smoothing passes and window must be nonnegative")
	}
	last := take.Times[len(take.Times)-1]
	end := o.End
	if end == 0 || end > last {
		end = last
	}
	if o.Start < 0 || o.Start >= end-1e-6 {
		return an, rep, fmt.Errorf("live link: the kept range %g to %g s is empty in a %g s take", o.Start, end, last)
	}
	dur := end - o.Start
	if dur*float64(o.FPS) > maxLiveLinkKeys {
		return an, rep, errors.New("live link: the clip would exceed one million keys")
	}
	times := animcore.FrameTimes(dur, o.FPS)
	for _, t := range times {
		an.Times = append(an.Times, float32(t))
	}
	rep.Duration, rep.Keys = animcore.R6(dur), len(times)

	win := 0
	if o.Smooth > 0 {
		win = max(o.SmoothWindow, 3)
		if o.SmoothWindow == 0 {
			win = 5
		}
		win |= 1
		rep.Smooth, rep.SmoothWindow = o.Smooth, win
	}
	series := func(col int) []float64 {
		s := make([]float64, len(times))
		for k, t := range times {
			s[k] = sampleTake(take.Times, take.Values[col], o.Start+t)
		}
		return smoothSeries(s, o.Smooth, win)
	}

	rotCol := map[string]bool{}
	for _, r := range liveLinkRotations {
		for _, c := range r.columns {
			rotCol[c] = true
		}
	}
	for ci, col := range take.Columns {
		if rotCol[col] {
			continue
		}
		name, matched := col, false
		if m, ok := o.ShapeMap[col]; ok {
			name = m
		}
		var vals []float64
		for node, n := range doc.Nodes {
			if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
				continue
			}
			names := doc.Meshes[n.Mesh].MorphTargetNames()
			ti := matchShape(names, name, o.ShapeMap[col] != "")
			if ti < 0 {
				continue
			}
			rest := gltf.ResolveWeights(doc, node)
			if ti >= len(rest) {
				continue
			}
			chi := slices.IndexFunc(an.Channels, func(c scenecore2.GLBNodeChannel) bool { return c.Path == "weights" && c.Node == node })
			if chi < 0 {
				values := make([]float32, 0, len(rest)*len(times))
				for range times {
					values = append(values, rest...)
				}
				chi = len(an.Channels)
				an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: values})
			}
			if vals == nil {
				vals = series(ci)
			}
			for k, v := range vals {
				an.Channels[chi].Values[k*len(rest)+ti] = float32(v)
			}
			if !matched {
				if rep.Shapes == nil {
					rep.Shapes = map[string]string{}
				}
				rep.Shapes[col] = names[ti]
			}
			matched = true
		}
		if !matched {
			rep.Unmatched = append(rep.Unmatched, col)
		}
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return an, rep, fmt.Errorf("live link: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	bm := o.Map
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}
	for _, r := range liveLinkRotations {
		idx := [3]int{-1, -1, -1}
		present := false
		for i, c := range r.columns {
			idx[i] = slices.Index(take.Columns, c)
			present = present || idx[i] >= 0
		}
		if !present {
			continue
		}
		j := liveLinkJoint(doc, rig, bm, r.bone)
		if j < 0 {
			rep.MissingBones = append(rep.MissingBones, r.bone)
			continue
		}
		if rep.Bones == nil {
			rep.Bones = map[string]string{}
		}
		rep.Bones[r.bone] = rig.BoneName(j)
		var ypr [3][]float64
		for i, c := range idx {
			if c >= 0 {
				ypr[i] = series(c)
			} else {
				ypr[i] = make([]float64, len(times))
			}
		}
		restL := rp.RestLocal[j].Rot.Norm()
		restG := rp.RestG[j].Rot.Norm()
		values := make([]float32, 0, 4*len(times))
		prevQ := restL
		for k := range times {
			d := animcore.RotY(ypr[0][k]).Mul(animcore.RotX(ypr[1][k])).Mul(animcore.RotZ(ypr[2][k]))
			q := restL.Mul(restG.Inverse().Mul(d).Mul(restG)).Norm()
			if q.Dot(prevQ) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			prevQ = q
			values = append(values, q.X, q.Y, q.Z, q.W)
		}
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: j, Path: "rotation", Values: values})
	}
	if len(an.Channels) == 0 {
		return an, rep, errors.New("live link: no column of the take matches a morph target or a head or eye joint of the model")
	}
	return an, rep, nil
}

// matchShape finds the morph target name drives: exactly, or, unless exact, with a lower-case initial as ARKit names them, then ignoring case.
func matchShape(names []string, name string, exact bool) int {
	if i := slices.Index(names, name); i >= 0 || exact || name == "" {
		return i
	}
	if i := slices.Index(names, strings.ToLower(name[:1])+name[1:]); i >= 0 {
		return i
	}
	return slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, name) })
}

// liveLinkJoint finds the joint of bone (Head, LeftEye or RightEye): the bone map's, the VRM humanoid's, or the joint kiln rig names so.
func liveLinkJoint(doc *gltf.Document, rig *anim3d.Rig, bm *anim3d.BoneMap, bone string) int {
	if bm != nil {
		if j, ok := rig.BoneIndex(bm.Bones[bone]); ok {
			return j
		}
	}
	if raw := doc.Extensions["VRMC_vrm"]; raw != nil {
		var ext struct {
			Humanoid struct {
				HumanBones map[string]struct{ Node *int }
			}
		}
		if json.Unmarshal(raw, &ext) == nil {
			if n := ext.Humanoid.HumanBones[strings.ToLower(bone[:1])+bone[1:]].Node; n != nil && *n >= 0 && *n < rig.JointCount() {
				return *n
			}
		}
	}
	if j, ok := rig.BoneIndex(bone); ok {
		return j
	}
	return -1
}

// sampleTake interpolates the series v, keyed at times, linearly at t, holding its ends.
func sampleTake(times, v []float64, t float64) float64 {
	i, _ := slices.BinarySearch(times, t)
	switch {
	case i == 0:
		return v[0]
	case i == len(times):
		return v[len(v)-1]
	}
	a, b := times[i-1], times[i]
	f := (t - a) / (b - a)
	return v[i-1] + (v[i]-v[i-1])*f
}

// smoothSeries runs passes of a Gaussian kernel window keys wide over s, keeping its first and last keys.
func smoothSeries(s []float64, passes, window int) []float64 {
	n := len(s)
	if passes <= 0 || n < 3 {
		return s
	}
	radius := window / 2
	kernel := gaussianWeights(radius)
	for range passes {
		next := slices.Clone(s)
		for k := 1; k < n-1; k++ {
			var sum, wsum float64
			for d := -radius; d <= radius; d++ {
				if i := k + d; i >= 0 && i < n {
					sum += kernel[d+radius] * s[i]
					wsum += kernel[d+radius]
				}
			}
			next[k] = sum / wsum
		}
		s = next
	}
	return s
}
