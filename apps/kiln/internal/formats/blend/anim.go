package blend

import (
	"math"
	"slices"
	"strings"
)

// Action is a Blender action: its F-curves, each set of them for one slot. A layered action (Blender 4.4 and later) has a slot per ID it animates, such as one for an armature object and one for a mesh's shape keys; an older action has one slot with every F-curve, its ID type from the action's idroot.
type Action struct {
	Name string
	// FrameStart and FrameEnd are the action's manual frame range when ManualRange is set.
	FrameStart, FrameEnd float64
	ManualRange          bool
	Slots                []*Slot
	Value                Value
}

// Slot is the F-curves of an action that animate one ID.
type Slot struct {
	// Name is the slot's name, its ID type's two letters first (OBRig); IDType those two letters, empty for a slot that animates any ID.
	Name   string
	IDType string
	Handle int
	Curves []*FCurve
}

// FCurve animates one value, element Index of the RNA property at Path (pose.bones["spine"].rotation_quaternion, key_blocks["Smile"].value), by its keyframes or baked samples.
type FCurve struct {
	Path  string
	Index int
	Keys  []Keyframe
	// Samples are baked points (frame, value), used when the curve has no keyframes.
	Samples [][2]float64
	// LinearExtend extends the curve past its ends along its end slopes instead of holding the end values; Discrete holds each key's value until the next.
	LinearExtend bool
	Discrete     bool
	// Modifiers counts the curve's F-curve modifiers, which Eval does not apply.
	Modifiers int
}

// Keyframe is one key of an F-curve: its point, its Bezier handles and the interpolation to the next key.
type Keyframe struct {
	Frame, Value float64
	Left, Right  [2]float64
	// Interp is Blender's eBezTriple_Interpolation (0 constant, 1 linear, 2 Bezier, 3 and up the easing curves); Easing its eBezTriple_Easing.
	Interp, Easing          int
	Back, Amplitude, Period float64
}

// AnimData is what animates an ID: its active action and slot, and its NLA tracks bottom first.
type AnimData struct {
	Action     *Action
	SlotHandle int
	// ActBlend and ActInfluence are how the active action blends over the NLA's result.
	ActBlend     int
	ActInfluence float64
	Tracks       []NLATrack
	// NLAOff is set when the ID's NLA is switched off, and SoloTrack when one track plays alone (the track with Solo).
	NLAOff, SoloTrack bool
}

// NLATrack is one NLA track and its action strips.
type NLATrack struct {
	Name       string
	Mute, Solo bool
	Strips     []NLAStrip
}

// NLAStrip plays frames ActStart to ActEnd of an action's slot from scene frame Start to End.
type NLAStrip struct {
	Name                 string
	Action               *Action
	SlotHandle           int
	Start, End           float64
	ActStart, ActEnd     float64
	Repeat, Scale        float64
	Mute, Reverse        bool
	Influence            float64
	Blend, Extend, Flags int
}

// SlotFor returns the slot of a that animates an ID of type idType through handle: the slot with that handle, else, for an action from before slots, its only slot.
func (a *Action) SlotFor(handle int, idType string) *Slot {
	for _, s := range a.Slots {
		if s.Handle == handle && handle != 0 {
			return s
		}
	}
	for _, s := range a.Slots {
		if s.Handle == 0 && (s.IDType == "" || s.IDType == idType) {
			return s
		}
	}
	return nil
}

// Range returns the frames the action spans: its manual frame range, else from its first to its last key over every slot.
func (a *Action) Range() (start, end float64) {
	if a.ManualRange {
		return a.FrameStart, a.FrameEnd
	}
	start, end = math.Inf(1), math.Inf(-1)
	for _, s := range a.Slots {
		for _, c := range s.Curves {
			if n := len(c.Keys); n > 0 {
				start, end = min(start, c.Keys[0].Frame), max(end, c.Keys[n-1].Frame)
			} else if n := len(c.Samples); n > 0 {
				start, end = min(start, c.Samples[0][0]), max(end, c.Samples[n-1][0])
			}
		}
	}
	if start > end {
		return 0, 0
	}
	return start, end
}

// action flags (bAction.flag) and F-curve flags (FCurve.flag) Read uses.
const (
	actFrameRange   = 1 << 12
	fcurveDiscrete  = 1 << 13
	fcurveExtendLin = 1
)

func (r *reader) action(v Value) *Action {
	if !v.Valid() {
		return nil
	}
	if a := r.actions[v.Block()]; a != nil {
		return a
	}
	a := &Action{Name: v.IDName(), Value: v, ManualRange: v.Int("flag")&actFrameRange != 0, FrameStart: v.Float("frame_start"), FrameEnd: v.Float("frame_end")}
	r.actions[v.Block()] = a
	r.sc.Actions = append(r.sc.Actions, a)
	if v.Has("layer_array") && v.Int("layer_array_num") > 0 {
		slots := map[int]*Slot{}
		for _, sv := range v.Array("slot_array", "slot_array_num") {
			s := &Slot{Name: sv.String("name"), Handle: int(sv.Int("handle")), IDType: idTypeCode(sv.Int("idtype"))}
			slots[s.Handle] = s
			a.Slots = append(a.Slots, s)
		}
		data := v.Array("strip_keyframe_data_array", "strip_keyframe_data_array_num")
		layers := v.Array("layer_array", "layer_array_num")
		if len(layers) > 1 {
			r.warn("animation", a.Name, "only the first of the action's %d layers is read", len(layers))
		}
		strips := layers[0].Array("strip_array", "strip_array_num")
		if len(strips) > 1 {
			r.warn("animation", a.Name, "only the first of the action's %d strips is read", len(strips))
		}
		if len(strips) == 0 {
			return a
		}
		if i := int(strips[0].Int("data_index")); i >= 0 && i < len(data) {
			for _, bag := range data[i].Array("channelbag_array", "channelbag_array_num") {
				s := slots[int(bag.Int("slot_handle"))]
				if s == nil {
					continue
				}
				for _, fc := range bag.Array("fcurve_array", "fcurve_array_num") {
					s.Curves = append(s.Curves, r.fcurve(a, fc))
				}
			}
		}
		return a
	}
	s := &Slot{IDType: idTypeCode(v.Int("idroot"))}
	a.Slots = []*Slot{s}
	for _, fc := range v.List("curves") {
		s.Curves = append(s.Curves, r.fcurve(a, fc))
	}
	return a
}

// idTypeCode turns an ID type number (ID_OB is 'O' | 'B' << 8) into its two letters.
func idTypeCode(n int64) string {
	if n == 0 {
		return ""
	}
	return string([]byte{byte(n), byte(n >> 8)})
}

func (r *reader) fcurve(a *Action, v Value) *FCurve {
	c := &FCurve{Path: v.CString("rna_path"), Index: int(v.Int("array_index")), LinearExtend: v.Int("extend") == fcurveExtendLin, Discrete: v.Int("flag")&fcurveDiscrete != 0, Modifiers: len(v.List("modifiers"))}
	if c.Modifiers > 0 {
		r.warn("animation", a.Name, "the F-curve modifiers on %s[%d] are not applied", c.Path, c.Index)
	}
	n := int(v.Int("totvert"))
	if b := v.Deref("bezt"); b != nil {
		for _, k := range r.f.ElemsAs(b, "BezTriple") {
			if len(c.Keys) == n {
				break
			}
			vec := k.Floats("vec")
			c.Keys = append(c.Keys, Keyframe{
				Left: [2]float64{at(vec, 0), at(vec, 1)}, Frame: at(vec, 3), Value: at(vec, 4), Right: [2]float64{at(vec, 6), at(vec, 7)},
				Interp: int(k.Int("ipo")), Easing: int(k.Int("easing")), Back: k.Float("back"), Amplitude: k.Float("amplitude"), Period: k.Float("period"),
			})
		}
	} else if b := v.Deref("fpt"); b != nil {
		for _, p := range r.f.ElemsAs(b, "FPoint") {
			if len(c.Samples) == n {
				break
			}
			vec := p.Floats("vec")
			c.Samples = append(c.Samples, [2]float64{at(vec, 0), at(vec, 1)})
		}
	}
	return c
}

func (r *reader) animData(v Value) *AnimData {
	adt := v.Get("adt")
	if !adt.Valid() {
		return nil
	}
	// ADT_NLA_SOLO_TRACK and ADT_NLA_EVAL_OFF of AnimData.flag; NLATRACK_MUTED and NLATRACK_SOLO of NlaTrack.flag.
	const (
		adtSolo, adtNLAOff     = 1 << 0, 1 << 1
		trackMuted, trackSolo  = 1 << 2, 1 << 3
		stripInfluence         = 1 << 5
		stripReverse, stripMut = 1 << 11, 1 << 12
	)
	flag := adt.Int("flag")
	d := &AnimData{Action: r.action(adt.Get("action")), SlotHandle: int(adt.Int("slot_handle")), ActBlend: int(adt.Int("act_blendmode")), ActInfluence: adt.Float("act_influence"), NLAOff: flag&adtNLAOff != 0, SoloTrack: flag&adtSolo != 0}
	for _, tv := range adt.List("nla_tracks") {
		t := NLATrack{Name: tv.String("name"), Mute: tv.Int("flag")&trackMuted != 0, Solo: tv.Int("flag")&trackSolo != 0}
		for _, sv := range tv.List("strips") {
			if sv.Int("type") != 0 {
				// Transition and meta strips play no action of their own.
				r.warn("animation", t.Name, "the NLA strip %q is a transition or meta strip and is left out", sv.String("name"))
				continue
			}
			sf := sv.Int("flag")
			// A strip's influence counts only when it is set by hand; otherwise the strip plays in full.
			influence := 1.0
			if sf&stripInfluence != 0 {
				influence = sv.Float("influence")
			}
			t.Strips = append(t.Strips, NLAStrip{
				Name: sv.String("name"), Action: r.action(sv.Get("act")), SlotHandle: int(sv.Int("action_slot_handle")),
				Start: sv.Float("start"), End: sv.Float("end"), ActStart: sv.Float("actstart"), ActEnd: sv.Float("actend"),
				Repeat: sv.Float("repeat"), Scale: sv.Float("scale"), Mute: sf&stripMut != 0, Reverse: sf&stripReverse != 0, Influence: influence,
				Blend: int(sv.Int("blendmode")), Extend: int(sv.Int("extendmode")), Flags: int(sf),
			})
		}
		d.Tracks = append(d.Tracks, t)
	}
	return d
}

// Actions returns every action d plays, the active one first and then each NLA strip's, each once, with the slot handle it plays it through.
func (d *AnimData) Actions() []NLAStrip {
	if d == nil {
		return nil
	}
	var out []NLAStrip
	seen := map[*Action]bool{}
	if d.Action != nil {
		seen[d.Action] = true
		out = append(out, NLAStrip{Name: d.Action.Name, Action: d.Action, SlotHandle: d.SlotHandle})
	}
	for _, t := range d.Tracks {
		for _, s := range t.Strips {
			if s.Action != nil && !seen[s.Action] {
				seen[s.Action] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// Layer is one action an ID plays at a scene frame: the action, the slot it plays through, the frame within the action, and how it blends over the layers below (Blender's eAnimData_BlendMode: 0 replace, 1 add, 2 subtract, 3 multiply, 4 combine) and with what influence.
type Layer struct {
	Action     *Action
	SlotHandle int
	Frame      float64
	Blend      int
	Influence  float64
}

// Layers returns what d plays at a scene frame, bottom first, as Blender evaluates an ID's animation: the strip each NLA track plays there, skipping muted tracks and strips, every track but the solo one when a track plays alone, and the NLA when it is switched off, then the active action on top at the frame itself.
func (d *AnimData) Layers(frame float64) []Layer {
	if d == nil {
		return nil
	}
	var out []Layer
	if !d.NLAOff {
		for _, t := range d.Tracks {
			if t.Mute || (d.SoloTrack && !t.Solo) {
				continue
			}
			if l, ok := t.at(frame); ok {
				out = append(out, l)
			}
		}
	}
	if d.Action != nil {
		out = append(out, Layer{Action: d.Action, SlotHandle: d.SlotHandle, Frame: frame, Blend: d.ActBlend, Influence: d.ActInfluence})
	}
	return out
}

// NLA strip extend modes (NLASTRIP_EXTEND_*).
const (
	extendHold, extendHoldForward = 0, 1
)

// at returns the strip t plays at frame: the strip over it, else the last strip before it that holds forward, else the first strip after it when that one holds backwards too, as Blender's nlastrips_ctime_get_strip finds it.
func (t NLATrack) at(frame float64) (Layer, bool) {
	var hold *NLAStrip
	for i := range t.Strips {
		s := &t.Strips[i]
		if s.Mute || s.Action == nil {
			continue
		}
		switch {
		case frame >= s.Start && frame <= s.End:
			return s.layer(frame), true
		case frame > s.End && (s.Extend == extendHold || s.Extend == extendHoldForward):
			hold = s
		case frame < s.Start && hold == nil && i == 0 && s.Extend == extendHold:
			return s.layer(s.Start), true
		}
	}
	if hold != nil {
		return hold.layer(hold.End), true
	}
	return Layer{}, false
}

// layer maps a scene frame within s to its action's frame, through the strip's scale and repeats (nlastrip_get_frame_actionclip).
func (s *NLAStrip) layer(frame float64) Layer {
	scale := s.Scale
	if scale == 0 {
		scale = 1
	}
	length := s.ActEnd - s.ActStart
	var f float64
	switch {
	case length <= 0:
		f = s.ActStart
	case frame >= s.End:
		// The end of the last repeat plays the action's last frame rather than wrapping to its first.
		f = s.ActEnd
	default:
		f = s.ActStart + math.Mod(frame-s.Start, length*scale)/scale
	}
	if s.Reverse {
		f = s.ActEnd - (f - s.ActStart)
	}
	return Layer{Action: s.Action, SlotHandle: s.SlotHandle, Frame: f, Blend: s.Blend, Influence: s.Influence}
}

// Eval returns the curve's value at frame, as Blender evaluates it (fcurve_eval_keyframes): held or extended past its ends, and between keys by the left key's interpolation.
func (c *FCurve) Eval(frame float64) float64 {
	if len(c.Keys) == 0 {
		return c.evalSamples(frame)
	}
	k := c.Keys
	first, last := k[0], k[len(k)-1]
	if frame <= first.Frame {
		return c.extrapolate(0, 1, frame)
	}
	if frame >= last.Frame {
		return c.extrapolate(len(k)-1, -1, frame)
	}
	// The first key after frame; a key within 1e-4 of frame gives its own value, as Blender's binary search does.
	i, _ := slices.BinarySearchFunc(k, frame, func(kf Keyframe, f float64) int {
		switch {
		case kf.Frame < f-1e-4:
			return -1
		case kf.Frame > f+1e-4:
			return 1
		}
		return 0
	})
	if i < len(k) && math.Abs(k[i].Frame-frame) <= 1e-4 {
		return k[i].Value
	}
	if i == 0 {
		return first.Value
	}
	prev, next := k[i-1], k[i]
	begin, change, duration, t := prev.Value, next.Value-prev.Value, next.Frame-prev.Frame, frame-prev.Frame
	if prev.Interp == ipoConst || c.Discrete || duration == 0 {
		return prev.Value
	}
	switch prev.Interp {
	case ipoBezier:
		v1, v2 := [2]float64{prev.Frame, prev.Value}, prev.Right
		v3, v4 := next.Left, [2]float64{next.Frame, next.Value}
		if math.Abs(v1[1]-v4[1]) < 1.19e-7 && math.Abs(v2[1]-v3[1]) < 1.19e-7 && math.Abs(v3[1]-v4[1]) < 1.19e-7 {
			return v1[1]
		}
		correctBezpart(v1, &v2, &v3, v4)
		u, ok := bezierRoot(frame, v1[0], v2[0], v3[0], v4[0])
		if !ok {
			return 0
		}
		return bezierAt(u, v1[1], v2[1], v3[1], v4[1])
	case ipoLinear:
		return change*t/duration + begin
	}
	return ease(prev, t, begin, change, duration)
}

func (c *FCurve) extrapolate(end, toNeighbour int, frame float64) float64 {
	e := c.Keys[end]
	if e.Interp == ipoConst || !c.LinearExtend || c.Discrete {
		return e.Value
	}
	if e.Interp == ipoLinear {
		if len(c.Keys) == 1 {
			return e.Value
		}
		n := c.Keys[end+toNeighbour]
		fac := n.Frame - e.Frame
		if fac == 0 {
			return e.Value
		}
		return e.Value - (n.Value-e.Value)/fac*(e.Frame-frame)
	}
	h := e.Left
	if toNeighbour < 0 {
		h = e.Right
	}
	fac := e.Frame - h[0]
	if fac == 0 {
		return e.Value
	}
	return e.Value - (e.Value-h[1])/fac*(e.Frame-frame)
}

func (c *FCurve) evalSamples(frame float64) float64 {
	s := c.Samples
	if len(s) == 0 {
		return 0
	}
	if frame <= s[0][0] {
		return s[0][1]
	}
	if frame >= s[len(s)-1][0] {
		return s[len(s)-1][1]
	}
	i, _ := slices.BinarySearchFunc(s, frame, func(p [2]float64, f float64) int {
		if p[0] < f {
			return -1
		}
		if p[0] > f {
			return 1
		}
		return 0
	})
	if s[i][0] == frame {
		return s[i][1]
	}
	a, b := s[i-1], s[i]
	return a[1] + (b[1]-a[1])*(frame-a[0])/(b[0]-a[0])
}

// Interpolation modes (eBezTriple_Interpolation) and easing (eBezTriple_Easing).
const (
	ipoConst = iota
	ipoLinear
	ipoBezier
	ipoBack
	ipoBounce
	ipoCirc
	ipoCubic
	ipoElastic
	ipoExpo
	ipoQuad
	ipoQuart
	ipoQuint
	ipoSine
)

const (
	easeAuto = iota
	easeIn
	easeOut
	easeInOut
)

// correctBezpart is Blender's BKE_fcurve_correct_bezpart: handles longer than the segment are shortened so the curve cannot loop back in time.
func correctBezpart(v1 [2]float64, v2, v3 *[2]float64, v4 [2]float64) {
	h1 := [2]float64{v1[0] - v2[0], v1[1] - v2[1]}
	h2 := [2]float64{v4[0] - v3[0], v4[1] - v3[1]}
	l, l1, l2 := v4[0]-v1[0], math.Abs(h1[0]), math.Abs(h2[0])
	if l1+l2 == 0 {
		return
	}
	if l1 > l {
		f := l / l1
		*v2 = [2]float64{v1[0] - f*h1[0], v1[1] - f*h1[1]}
	}
	if l2 > l {
		f := l / l2
		*v3 = [2]float64{v4[0] - f*h2[0], v4[1] - f*h2[1]}
	}
}

// bezierRoot is Blender's findzero: the first parameter in [0, 1] at which the cubic Bezier q0..q3 reaches x.
func bezierRoot(x, q0, q1, q2, q3 float64) (float64, bool) {
	c0, c1, c2, c3 := q0-x, 3*(q1-q0), 3*(q0-2*q1+q2), q3-q0+3*(q1-q2)
	ok := func(r float64) bool { return r >= -1e-10 && r <= 1.000001 }
	cbrt := math.Cbrt
	if c3 != 0 {
		a, b, c := c2/c3/3, c1/c3, c0/c3
		p := b/3 - a*a
		q := (2*a*a*a - a*b + c) / 2
		d := q*q + p*p*p
		switch {
		case d > 0:
			t := math.Sqrt(d)
			r := cbrt(-q+t) + cbrt(-q-t) - a
			return r, ok(r)
		case d == 0:
			t := cbrt(-q)
			for _, r := range []float64{2*t - a, -t - a} {
				if ok(r) {
					return r, true
				}
			}
			return 0, false
		}
		phi := math.Acos(-q / math.Sqrt(-(p * p * p)))
		t := math.Sqrt(-p)
		pc := math.Cos(phi / 3)
		qs := math.Sqrt(3 - 3*pc*pc)
		for _, r := range []float64{2*t*pc - a, -t*(pc+qs) - a, -t*(pc-qs) - a} {
			if ok(r) {
				return r, true
			}
		}
		return 0, false
	}
	if c2 != 0 {
		p := c1*c1 - 4*c2*c0
		switch {
		case p > 0:
			p = math.Sqrt(p)
			for _, r := range []float64{(-c1 - p) / (2 * c2), (-c1 + p) / (2 * c2)} {
				if ok(r) {
					return r, true
				}
			}
		case p == 0:
			if r := -c1 / (2 * c2); ok(r) {
				return r, true
			}
		}
		return 0, false
	}
	if c1 != 0 {
		r := -c0 / c1
		return r, ok(r)
	}
	return 0, c0 == 0
}

func bezierAt(t, f1, f2, f3, f4 float64) float64 {
	c1, c2, c3 := 3*(f2-f1), 3*(f1-2*f2+f3), f4-f1+3*(f2-f3)
	return f1 + t*c1 + t*t*c2 + t*t*t*c3
}

// ease is Blender's easing interpolation (BLI_easing_*) from key k over a segment of duration frames.
func ease(k Keyframe, t, b, c, d float64) float64 {
	mode := k.Easing
	in := func(def int) int {
		if mode == easeAuto {
			return def
		}
		return mode
	}
	switch k.Interp {
	case ipoBack:
		s := k.Back
		switch in(easeOut) {
		case easeIn:
			t /= d
			return c*t*t*((s+1)*t-s) + b
		case easeOut:
			t = t/d - 1
			return c*(t*t*((s+1)*t+s)+1) + b
		default:
			s *= 1.525
			if t /= d / 2; t < 1 {
				return c/2*(t*t*((s+1)*t-s)) + b
			}
			t -= 2
			return c/2*(t*t*((s+1)*t+s)+2) + b
		}
	case ipoBounce:
		switch in(easeOut) {
		case easeIn:
			return bounceIn(t, b, c, d)
		case easeOut:
			return bounceOut(t, b, c, d)
		default:
			if t < d/2 {
				return bounceIn(t*2, 0, c, d)*0.5 + b
			}
			return bounceOut(t*2-d, 0, c, d)*0.5 + c*0.5 + b
		}
	case ipoCirc:
		switch in(easeIn) {
		case easeIn:
			t /= d
			return -c*(math.Sqrt(1-t*t)-1) + b
		case easeOut:
			t = t/d - 1
			return c*math.Sqrt(1-t*t) + b
		default:
			if t /= d / 2; t < 1 {
				return -c/2*(math.Sqrt(1-t*t)-1) + b
			}
			t -= 2
			return c/2*(math.Sqrt(1-t*t)+1) + b
		}
	case ipoCubic:
		return powerEase(in(easeIn), 3, t, b, c, d)
	case ipoQuad:
		return powerEase(in(easeIn), 2, t, b, c, d)
	case ipoQuart:
		return powerEase(in(easeIn), 4, t, b, c, d)
	case ipoQuint:
		return powerEase(in(easeIn), 5, t, b, c, d)
	case ipoSine:
		switch in(easeIn) {
		case easeIn:
			return -c*math.Cos(t/d*math.Pi/2) + c + b
		case easeOut:
			return c*math.Sin(t/d*math.Pi/2) + b
		default:
			return -c/2*(math.Cos(math.Pi*t/d)-1) + b
		}
	case ipoExpo:
		const powMin, powScale = 0.0009765625, 1 / (1 - 0.0009765625)
		expoIn := func(t, b, c, d float64) float64 {
			if t == 0 {
				return b
			}
			return c*(math.Pow(2, 10*(t/d-1))-powMin)*powScale + b
		}
		expoOut := func(t, b, c, d float64) float64 {
			if t == 0 {
				return b
			}
			return c*(1-(math.Pow(2, -10*t/d)-powMin)*powScale) + b
		}
		switch in(easeIn) {
		case easeIn:
			return expoIn(t, b, c, d)
		case easeOut:
			return expoOut(t, b, c, d)
		default:
			if t <= d/2 {
				return expoIn(t, b, c/2, d/2)
			}
			return expoOut(t-d/2, b+c/2, c/2, d/2)
		}
	case ipoElastic:
		return elastic(in(easeOut), t, b, c, d, k.Amplitude, k.Period)
	}
	return k.Value
}

// powerEase is the quad, cubic, quart and quint easing of power n.
func powerEase(mode, n int, t, b, c, d float64) float64 {
	pw := func(x float64) float64 { return math.Pow(x, float64(n)) }
	switch mode {
	case easeIn:
		return c*pw(t/d) + b
	case easeOut:
		if n == 2 {
			t /= d
			return -c*t*(t-2) + b
		}
		t = t/d - 1
		if n%2 == 0 {
			return -c*(pw(t)-1) + b
		}
		return c*(pw(t)+1) + b
	}
	if t /= d / 2; t < 1 {
		return c/2*pw(t) + b
	}
	if n == 2 {
		t--
		return -c/2*(t*(t-2)-1) + b
	}
	t -= 2
	if n%2 == 0 {
		return -c/2*(pw(t)-2) + b
	}
	return c/2*(pw(t)+2) + b
}

func bounceOut(t, b, c, d float64) float64 {
	t /= d
	switch {
	case t < 1/2.75:
		return c*(7.5625*t*t) + b
	case t < 2/2.75:
		t -= 1.5 / 2.75
		return c*(7.5625*t*t+0.75) + b
	case t < 2.5/2.75:
		t -= 2.25 / 2.75
		return c*(7.5625*t*t+0.9375) + b
	}
	t -= 2.625 / 2.75
	return c*(7.5625*t*t+0.984375) + b
}

func bounceIn(t, b, c, d float64) float64 { return c - bounceOut(d-t, 0, c, d) + b }

// elastic is Blender's elastic easing, with its blend into the start of the curve when the amplitude is below the change.
func elastic(mode int, t, b, c, d, amp, period float64) float64 {
	if t == 0 {
		return b
	}
	half := 1.0
	if mode == easeInOut {
		half = 2
	}
	if t /= d / half; t == half {
		return b + c
	}
	switch mode {
	case easeIn, easeInOut:
		t--
	default:
		t = -t
	}
	if period == 0 {
		period = d * 0.3
		if mode == easeInOut {
			period = d * 0.3 * 1.5
		}
	}
	f := 1.0
	var s float64
	if amp == 0 || amp < math.Abs(c) {
		s = period / 4
		if c != 0 {
			at := math.Abs(s)
			if amp != 0 {
				f *= amp / math.Abs(c)
			} else {
				f = 0
			}
			if math.Abs(t*d) < at {
				l := math.Abs(t*d) / at
				f = f*l + (1 - l)
			}
		}
		amp = c
	} else {
		s = period / (2 * math.Pi) * math.Asin(c/amp)
	}
	wave := func(t float64) float64 { return amp * math.Pow(2, 10*t) * math.Sin((t*d-s)*(2*math.Pi)/period) }
	switch mode {
	case easeIn:
		return -f*wave(t) + b
	case easeOut:
		return f*wave(t) + c + b
	}
	if t < 0 {
		return -0.5*f*wave(t) + b
	}
	return 0.5*f*wave(-t) + c + b
}

// Transform is the location, rotation and scale channels Blender animates on an object (with its delta transform) or a pose bone, and that make its matrix.
type Transform struct {
	Loc, DLoc     [3]float64
	Scale, DScale [3]float64
	// Euler, Quat (w, x, y, z) and AxisAngle (angle, x, y, z) hold the rotation by RotMode: 1 to 6 an Euler order (XYZ ... ZYX), 0 a quaternion, -1 an axis and angle.
	Euler, DEuler         [3]float64
	Quat, DQuat           [4]float64
	AxisAngle, DAxisAngle [4]float64
	RotMode               int
}

// Matrix returns the transform's matrix: translation, then the delta rotation times the rotation, then scale, as Blender composes an object's or a pose bone's basis.
func (t Transform) Matrix() Mat4 {
	loc := [3]float64{t.Loc[0] + t.DLoc[0], t.Loc[1] + t.DLoc[1], t.Loc[2] + t.DLoc[2]}
	s := [3]float64{t.Scale[0] * t.DScale[0], t.Scale[1] * t.DScale[1], t.Scale[2] * t.DScale[2]}
	var rot, drot rot3
	switch {
	case t.RotMode > 0:
		rot, drot = eulerRot(t.Euler[:], t.RotMode), eulerRot(t.DEuler[:], t.RotMode)
	case t.RotMode == -1:
		rot, drot = axisAngleRot(t.AxisAngle[1:], t.AxisAngle[0]), axisAngleRot(t.DAxisAngle[1:], t.DAxisAngle[0])
	default:
		rot, drot = quatRot(t.Quat[:]), quatRot(t.DQuat[:])
	}
	return compose(loc, drot.mul(rot), s)
}

func identityTransform() Transform {
	return Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, Quat: [4]float64{1}, DQuat: [4]float64{1}, AxisAngle: [4]float64{0, 0, 1}, DAxisAngle: [4]float64{0, 0, 1}, RotMode: 1}
}

// transformChannels are the RNA properties of a Transform an F-curve animates, by name.
var transformChannels = map[string]func(t *Transform) []float64{}

func init() {
	ch := func(name string, f func(t *Transform) []float64) { transformChannels[name] = f }
	ch("location", func(t *Transform) []float64 { return t.Loc[:] })
	ch("delta_location", func(t *Transform) []float64 { return t.DLoc[:] })
	ch("scale", func(t *Transform) []float64 { return t.Scale[:] })
	ch("delta_scale", func(t *Transform) []float64 { return t.DScale[:] })
	ch("rotation_euler", func(t *Transform) []float64 { return t.Euler[:] })
	ch("delta_rotation_euler", func(t *Transform) []float64 { return t.DEuler[:] })
	ch("rotation_quaternion", func(t *Transform) []float64 { return t.Quat[:] })
	ch("delta_rotation_quaternion", func(t *Transform) []float64 { return t.DQuat[:] })
	ch("rotation_axis_angle", func(t *Transform) []float64 { return t.AxisAngle[:] })
}

// Channels indexes a slot's F-curves by owner and property: the object's own transform under "", a pose bone's under its name, a shape key's value under key_blocks and its name.
type Channels struct {
	// Object and Bones hold transform curves by property name; Keys the curve of each shape key's value by key name; Other every curve read as none of those.
	Object map[string][]*FCurve
	Bones  map[string]map[string][]*FCurve
	Keys   map[string]*FCurve
	Other  []*FCurve
}

// Channels sorts the slot's F-curves by what they animate.
func (s *Slot) Channels() Channels {
	ch := Channels{Object: map[string][]*FCurve{}, Bones: map[string]map[string][]*FCurve{}, Keys: map[string]*FCurve{}}
	for _, c := range s.Curves {
		owner, prop, ok := splitPath(c.Path)
		switch {
		case !ok:
			ch.Other = append(ch.Other, c)
		case owner == (pathOwner{}) && transformChannels[prop] != nil:
			ch.Object[prop] = append(ch.Object[prop], c)
		case owner.kind == "pose.bones" && transformChannels[prop] != nil:
			m := ch.Bones[owner.name]
			if m == nil {
				m = map[string][]*FCurve{}
				ch.Bones[owner.name] = m
			}
			m[prop] = append(m[prop], c)
		case owner.kind == "key_blocks" && prop == "value":
			ch.Keys[owner.name] = c
		default:
			ch.Other = append(ch.Other, c)
		}
	}
	return ch
}

type pathOwner struct{ kind, name string }

// splitPath splits an RNA path such as pose.bones["spine"].location into its collection item and property; a property of the ID itself has the zero owner.
func splitPath(p string) (owner pathOwner, prop string, ok bool) {
	i := strings.Index(p, `["`)
	if i < 0 {
		return pathOwner{}, p, !strings.ContainsAny(p, ".[")
	}
	j := strings.Index(p[i:], `"].`)
	if j < 0 {
		return pathOwner{}, "", false
	}
	name := strings.ReplaceAll(strings.ReplaceAll(p[i+2:i+j], `\"`, `"`), `\\`, `\`)
	prop = p[i+j+3:]
	return pathOwner{kind: p[:i], name: name}, prop, !strings.ContainsAny(prop, ".[")
}

// Apply sets the channels the curves animate on t at frame.
func Apply(curves map[string][]*FCurve, frame float64, t *Transform) {
	for prop, cs := range curves {
		dst := transformChannels[prop](t)
		for _, c := range cs {
			if c.Index >= 0 && c.Index < len(dst) {
				dst[c.Index] = c.Eval(frame)
			}
		}
	}
}

// readTransform reads the transform channels of an Object or bPoseChannel struct.
func readTransform(v Value) Transform {
	t := identityTransform()
	copy(t.Loc[:], v.Floats("loc"))
	copy(t.DLoc[:], v.Floats("dloc"))
	if s := v.Floats("scale", "size"); s != nil {
		copy(t.Scale[:], s)
	}
	if s := v.Floats("dscale"); s != nil {
		copy(t.DScale[:], s)
	}
	copy(t.Euler[:], v.Floats("rot", "eul"))
	copy(t.DEuler[:], v.Floats("drot"))
	if q := v.Floats("quat"); q != nil {
		copy(t.Quat[:], q)
	}
	if q := v.Floats("dquat"); q != nil {
		copy(t.DQuat[:], q)
	}
	if a := v.Floats("rotAxis"); a != nil {
		t.AxisAngle = [4]float64{v.Float("rotAngle"), at(a, 0), at(a, 1), at(a, 2)}
	}
	if a := v.Floats("drotAxis"); a != nil {
		t.DAxisAngle = [4]float64{v.Float("drotAngle"), at(a, 0), at(a, 1), at(a, 2)}
	}
	t.RotMode = int(v.Int("rotmode"))
	return t
}
