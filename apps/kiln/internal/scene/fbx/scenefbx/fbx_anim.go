package scenefbx

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FBX key attribute flags (FbxAnimCurveDef): the interpolation and tangent weighting of a key.
const (
	FbxInterpConstant     = 0x00000002
	fbxInterpLinear       = 0x00000004
	fbxInterpCubic        = 0x00000008
	fbxConstantNext       = 0x00000100
	fbxWeightedTangents   = 0x03000000
	fbxDefaultFrameRate   = 30
	fbxTimeMergeTolerance = 1e-7
	// fbxMaxFrames bounds the frames a stack is sampled at between its keys; a longer stack keeps only its keys.
	fbxMaxFrames = 1 << 20
)

// fbxCurve is one AnimationCurve: key times in seconds, values and, per key, how it interpolates to the next.
type fbxCurve struct {
	times, values []float64
	// interp is per key: 'c' holds the key's value, 'n' the next key's, 'l' interpolates linearly, 'h' as a cubic Hermite with right and nextLeft slopes (per second).
	interp          []byte
	right, nextLeft []float64
}

// eval returns the curve's value at t seconds, holding the first and last keys outside them.
func (c *fbxCurve) Eval(t float64) float64 {
	n := len(c.times)
	if t <= c.times[0] {
		return c.values[0]
	}
	if t >= c.times[n-1] {
		return c.values[n-1]
	}
	i := sort.SearchFloat64s(c.times, t)
	if c.times[i] == t {
		return c.values[i]
	}
	i--
	t0, t1, v0, v1 := c.times[i], c.times[i+1], c.values[i], c.values[i+1]
	dt := t1 - t0
	u := (t - t0) / dt
	switch c.interp[i] {
	case 'c':
		return v0
	case 'n':
		return v1
	case 'h':
		u2, u3 := u*u, u*u*u
		return (2*u3-3*u2+1)*v0 + (u3-2*u2+u)*dt*c.right[i] + (-2*u3+3*u2)*v1 + (u3-u2)*dt*c.nextLeft[i]
	}
	return v0 + (v1-v0)*u
}

// readCurve parses an AnimationCurve, nil when it has no keys or its arrays disagree.
func (g *fbxGraph) readCurve(id int64, target string) *fbxCurve {
	o := g.objects[id]
	times := fbxFloats(o.first("KeyTime").prop(0))
	values := o.array("KeyValueFloat")
	if len(times) == 0 {
		return nil
	}
	if len(values) != len(times) {
		g.Drop("animation_curve", target, fmt.Sprintf("%d key times for %d values; the curve is left out", len(times), len(values)))
		return nil
	}
	c := &fbxCurve{values: values, interp: make([]byte, len(times)), right: make([]float64, len(times)), nextLeft: make([]float64, len(times))}
	c.times = make([]float64, len(times))
	for i, kt := range times {
		c.times[i] = kt / FbxKTime
		if i > 0 && !(c.times[i] > c.times[i-1]) {
			g.Drop("animation_curve", target, "key times do not increase; the curve is left out")
			return nil
		}
	}
	flags := fbxInts(o.first("KeyAttrFlags").prop(0))
	data := o.array("KeyAttrDataFloat")
	refs := fbxInts(o.first("KeyAttrRefCount").prop(0))
	k := 0
	weighted := false
	for a := 0; a < len(refs) && a < len(flags) && k < len(times); a++ {
		var mode byte = 'l'
		switch f := flags[a]; {
		case f&FbxInterpConstant != 0:
			mode = 'c'
			if f&fbxConstantNext != 0 {
				mode = 'n'
			}
		case f&fbxInterpCubic != 0:
			mode = 'h'
			weighted = weighted || f&fbxWeightedTangents != 0
		}
		for r := 0; r < refs[a] && k < len(times); r++ {
			c.interp[k] = mode
			if mode == 'h' && 4*a+1 < len(data) {
				c.right[k], c.nextLeft[k] = data[4*a], data[4*a+1]
			}
			k++
		}
	}
	for ; k < len(times); k++ {
		c.interp[k] = 'l'
	}
	if weighted {
		g.Drop("weighted_tangents", target, "tangent weights are left out; the keys interpolate with their slopes alone")
	}
	return c
}

// fbxTrack gathers the curves of one model in a stack: translation, rotation and scaling per axis, nil where not keyed.
type fbxTrack struct {
	model *fbxModel
	trs   [3][3]*fbxCurve
}

// fbxFrameRate returns GlobalSettings' frame rate, which cubic and stepped curves are sampled at.
func (g *fbxGraph) frameRate() float64 {
	rates := map[int]float64{1: 120, 2: 100, 3: 60, 4: 50, 5: 48, 6: 30, 7: 30, 8: 29.97, 9: 29.97, 10: 25, 11: 24, 13: 23.976, 15: 96, 16: 72, 17: 59.94, 18: 119.88}
	mode := int(g.settingNum("TimeMode", 0))
	if r, ok := rates[mode]; ok {
		return r
	}
	if mode == 14 {
		if r := g.settingNum("CustomFrameRate", 0); r > 0 && r <= 1000 {
			return r
		}
	}
	return fbxDefaultFrameRate
}

// buildAnimations turns each AnimationStack into a clip named after it, from its first layer: model translation, rotation and scaling curves and blend shape channels' DeformPercent. Keys are evaluated at every key time of the stack; a stack with cubic or stepped keys is also sampled at the file's frame rate, and a stepped key gains a sample just before it, as the clips are written LINEAR.
func (g *fbxGraph) buildAnimations() []scenemodel.GLBAnimation {
	var out []scenemodel.GLBAnimation
	names := map[string]bool{}
	fps := g.frameRate()
	for _, sid := range g.order {
		st := g.objects[sid]
		if st.Name != "AnimationStack" {
			continue
		}
		name := fbxObjectName(st)
		if name == "" {
			name = fmt.Sprintf("animation_%d", len(out)+1)
		}
		layers := g.linked(sid, "AnimationLayer", "")
		if len(layers) == 0 {
			continue
		}
		if len(layers) > 1 {
			g.Drop("animation_layer", name, fmt.Sprintf("%d layers; only the first is read", len(layers)))
		}
		tracks := map[int64]*fbxTrack{}
		var trackOrder []int64
		morph := map[int64]*fbxCurve{}
		var curves []*fbxCurve
		for _, cn := range g.linked(layers[0], "AnimationCurveNode", "") {
			var target int64
			var prop string
			for _, e := range g.parents[cn] {
				if e.prop != "" {
					target, prop = e.id, e.prop
					break
				}
			}
			axisCurves := map[string]*fbxCurve{}
			for _, e := range g.children[cn] {
				if o := g.objects[e.id]; o != nil && o.Name == "AnimationCurve" {
					if c := g.readCurve(e.id, name); c != nil {
						axisCurves[e.prop] = c
						curves = append(curves, c)
					}
				}
			}
			if len(axisCurves) == 0 {
				continue
			}
			if m := g.models[target]; m != nil {
				slot := map[string]int{"Lcl Translation": 0, "Lcl Rotation": 1, "Lcl Scaling": 2}
				k, ok := slot[prop]
				if !ok {
					g.Drop("animation_property", m.name, fmt.Sprintf("the %s curves are left out", prop))
					continue
				}
				tr := tracks[target]
				if tr == nil {
					tr = &fbxTrack{model: m}
					tracks[target] = tr
					trackOrder = append(trackOrder, target)
				}
				for ax, key := range []string{"d|X", "d|Y", "d|Z"} {
					if c := axisCurves[key]; c != nil {
						tr.trs[k][ax] = c
					}
				}
				continue
			}
			if _, ok := g.channels[target]; ok && prop == "DeformPercent" {
				if c := axisCurves["d|DeformPercent"]; c != nil {
					morph[target] = c
				}
				continue
			}
			if o := g.objects[target]; o != nil {
				g.Drop("animation_property", fbxObjectName(o), fmt.Sprintf("the %s curves are left out", prop))
			}
		}
		times := fbxSampleTimes(curves, fps)
		if len(times) == 0 {
			continue
		}
		a := scenemodel.GLBAnimation{Name: name}
		for base, n := name, 2; names[a.Name]; n++ {
			a.Name = fmt.Sprintf("%s_%d", base, n)
		}
		names[a.Name] = true
		shift := math.Min(times[0], 0)
		for _, t := range times {
			a.Times = append(a.Times, float32(t-shift))
		}
		keep := strictlyIncreasing(a.Times)
		a.Times = filterIdx(a.Times, keep)
		times = filterIdx(times, keep)
		for _, id := range trackOrder {
			a.Channels = append(a.Channels, g.trackChannels(tracks[id], times)...)
		}
		a.Channels = append(a.Channels, g.weightChannels(morph, times)...)
		if len(a.Channels) == 0 {
			continue
		}
		out = append(out, a)
	}
	return out
}

// fbxSampleTimes returns the times a stack's curves are sampled at: every key, the frames of fps across a stack with cubic or stepped keys, and just before each stepped key.
func fbxSampleTimes(curves []*fbxCurve, fps float64) []float64 {
	var ts []float64
	lo, hi := math.Inf(1), math.Inf(-1)
	dense := false
	for _, c := range curves {
		ts = append(ts, c.times...)
		lo, hi = math.Min(lo, c.times[0]), math.Max(hi, c.times[len(c.times)-1])
		for i := 0; i+1 < len(c.times); i++ {
			switch c.interp[i] {
			case 'h':
				dense = true
			case 'c', 'n':
				dense = true
				if lead := c.times[i+1] - StepLead; lead > c.times[i] {
					ts = append(ts, lead)
				}
			}
		}
	}
	if len(ts) == 0 {
		return nil
	}
	if dense && fps > 0 && (hi-lo)*fps <= fbxMaxFrames {
		start := math.Ceil(lo * fps)
		for k := range int((hi-lo)*fps) + 1 {
			if t := (start + float64(k)) / fps; t < hi {
				ts = append(ts, t)
			}
		}
	}
	slices.Sort(ts)
	out := ts[:1]
	for _, t := range ts[1:] {
		if t-out[len(out)-1] > fbxTimeMergeTolerance {
			out = append(out, t)
		}
	}
	return out
}

// strictlyIncreasing returns the indices of ts to keep so they increase strictly once rounded to float32.
func strictlyIncreasing(ts []float32) []int {
	var keep []int
	for i, t := range ts {
		if len(keep) == 0 || t > ts[keep[len(keep)-1]] {
			keep = append(keep, i)
		}
	}
	return keep
}

func filterIdx[T any](s []T, keep []int) []T {
	out := make([]T, len(keep))
	for i, k := range keep {
		out[i] = s[k]
	}
	return out
}

// trackChannels samples a model's curves at times through its transform chain: rotation and scaling channels where keyed, and translation where keyed or where pivots make rotation or scaling move it.
func (g *fbxGraph) trackChannels(tr *fbxTrack, times []float64) []scenemodel.GLBChannel {
	x := tr.model.xf
	keyed := [3]bool{}
	for k := range 3 {
		for ax := range 3 {
			keyed[k] = keyed[k] || tr.trs[k][ax] != nil
		}
	}
	wantT := keyed[0] || (x.pivoted() && (keyed[1] || keyed[2]))
	static := [3][3]float64{x.t, x.r, x.s}
	tch := scenemodel.GLBChannel{Node: tr.model.node, Path: scenemodel.GLBPathTranslation}
	rch := scenemodel.GLBChannel{Node: tr.model.node, Path: scenemodel.GLBPathRotation}
	sch := scenemodel.GLBChannel{Node: tr.model.node, Path: scenemodel.GLBPathScale}
	var prev math3d.Quat
	for i, t := range times {
		v := static
		for k := range 3 {
			for ax := range 3 {
				if c := tr.trs[k][ax]; c != nil {
					v[k][ax] = c.Eval(t)
				}
			}
		}
		pos, q, s := x.Local(v[0], v[1], v[2])
		if wantT {
			tch.Translations = append(tch.Translations, g.axes.Pos(pos))
		}
		if keyed[1] {
			r := g.axes.rot(q)
			// Keep successive keys in one hemisphere so the rotation interpolates the short way.
			if i > 0 && r.Dot(prev) < 0 {
				r = math3d.Quat{X: -r.X, Y: -r.Y, Z: -r.Z, W: -r.W}
			}
			prev = r
			rch.Rotations = append(rch.Rotations, r)
		}
		if keyed[2] {
			sch.Scales = append(sch.Scales, g.axes.Scale(s))
		}
	}
	var out []scenemodel.GLBChannel
	if wantT {
		out = append(out, tch)
	}
	if keyed[1] {
		out = append(out, rch)
	}
	if keyed[2] {
		out = append(out, sch)
	}
	return out
}

// weightChannels samples the DeformPercent curves of morph at times into a weights channel for each drawable whose targets they drive.
func (g *fbxGraph) weightChannels(morph map[int64]*fbxCurve, times []float64) []scenemodel.GLBChannel {
	if len(morph) == 0 {
		return nil
	}
	var out []scenemodel.GLBChannel
	for _, m := range g.morphed {
		animated := false
		for _, ch := range m.channels {
			animated = animated || morph[ch] != nil
		}
		if !animated {
			continue
		}
		ch := scenemodel.GLBChannel{Node: m.d.Node, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, len(times))}
		for i, t := range times {
			w := slices.Clone(m.defaults)
			for ti, cid := range m.channels {
				if c := morph[cid]; c != nil {
					w[ti] = float32(c.Eval(t) / 100)
				}
			}
			ch.Weights[i] = w
		}
		out = append(out, ch)
	}
	return out
}
