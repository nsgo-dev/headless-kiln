package blend

import (
	"math"
	"slices"
	"sort"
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
	// Curves are the slot's F-curves that play, and Muted its muted ones, which leave their property alone but still count in the action's range.
	Curves, Muted []*FCurve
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
	// Integer rounds the curve's value to a whole number, as for an integer property.
	Integer bool
	// Muted is set for a curve switched off, which has no effect.
	Muted bool
	// Driver is what sets a driver's curve, nil for an animation curve.
	Driver *Driver
	// Modifiers are the curve's F-curve modifiers, top first.
	Modifiers []FModifier
}

// Keyframe is one key of an F-curve: its point, its Bezier handles and the interpolation to the next key.
type Keyframe struct {
	Frame, Value float64
	Left, Right  [2]float64
	// Interp is the interpolation to the next key (interpConstant, interpLinear, interpBezier or an easing curve) and Easing its easing mode, numbered as bpy's Keyframe.interpolation and Keyframe.easing enums; Back, Amplitude and Period shape the Back and Elastic easings.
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
	// Drivers are the ID's driven properties' curves.
	Drivers []*FCurve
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
	Blend, Extend, Flags int
	// Influence is the influence set by hand, used when AnimInfluence is set: InfluenceCurve's value where the strip animates it. Otherwise the strip plays in full, fading in over its first BlendIn frames and out over its last BlendOut.
	Influence         float64
	AnimInfluence     bool
	InfluenceCurve    *FCurve
	BlendIn, BlendOut float64
	// TimeCurve, used when AnimTime is set, gives the action frame the strip plays at each scene frame in place of its repeats and scale, or Time gives it when that curve is muted. Both curves are read at the frame the strip plays, its end where it holds; a muted one is nil.
	AnimTime  bool
	TimeCurve *FCurve
	Time      float64
	TimeMuted bool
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

// add adds the F-curve c to the slot's Curves, or to its Muted when it is muted.
func (s *Slot) add(c *FCurve) {
	if c.Muted {
		s.Muted = append(s.Muted, c)
		return
	}
	s.Curves = append(s.Curves, c)
}

// Range returns the frames the action spans: its manual frame range, else from its first to its last key over every slot, its muted curves included as in Blender's frame_range.
func (a *Action) Range() (start, end float64) {
	if a.ManualRange {
		return a.FrameStart, a.FrameEnd
	}
	start, end = math.Inf(1), math.Inf(-1)
	for _, s := range a.Slots {
		for _, c := range slices.Concat(s.Curves, s.Muted) {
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
	fcurveMuted     = 1 << 4
	fcurveInteger   = 1 << 11
	fcurveDiscrete  = 1 << 13
	fcurveExtendLin = 1
)

// action reads the action v views as one the scene plays, listing it in the scene's Actions.
func (r *reader) action(v Value) *Action {
	a := r.actionData(v)
	if a != nil && !r.played[a] {
		if r.played == nil {
			r.played = map[*Action]bool{}
		}
		r.played[a] = true
		r.sc.Actions = append(r.sc.Actions, a)
	}
	return a
}

// constraintActions reads the actions the Action constraints in the constraint lists play into the scene's ConstraintActions.
func (r *reader) constraintActions(lists ...[]Value) {
	for _, list := range lists {
		for _, c := range list {
			if c.Int("type") != constraintAction {
				continue
			}
			if av := c.Get("data").Get("act"); av.Valid() {
				if r.sc.ConstraintActions == nil {
					r.sc.ConstraintActions = map[*Block]*Action{}
				}
				r.sc.ConstraintActions[av.Block()] = r.actionData(av)
			}
		}
	}
}

// constraintAction is an Action constraint's bConstraint.type.
const constraintAction = 12

func (r *reader) actionData(v Value) *Action {
	if !v.Valid() {
		return nil
	}
	defer r.within(v.Block())()
	if a := r.actions[v.Block()]; a != nil {
		return a
	}
	a := &Action{Name: v.IDName(), Value: v, ManualRange: v.Int("flag")&actFrameRange != 0, FrameStart: v.Float("frame_start"), FrameEnd: v.Float("frame_end")}
	r.actions[v.Block()] = a
	if v.Has("layer_array") && v.Int("layer_array_num") > 0 {
		slots := map[int]*Slot{}
		for _, sv := range v.Array("slot_array", "slot_array_num") {
			s := &Slot{Name: sv.String("name"), Handle: int(sv.Int("handle")), IDType: idTypeCode(sv.Int("idtype"))}
			slots[s.Handle] = s
			a.Slots = append(a.Slots, s)
		}
		data := v.Array("strip_keyframe_data_array", "strip_keyframe_data_array_num")
		layers := v.Array("layer_array", "layer_array_num")
		if len(layers) == 0 {
			r.warn("animation", a.Name, "the action's %d layers could not be read, and it is left out", v.Int("layer_array_num"))
			return a
		}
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
					s.add(r.fcurve(a.Name, fc))
				}
			}
		}
		return a
	}
	s := &Slot{IDType: idTypeCode(v.Int("idroot"))}
	a.Slots = []*Slot{s}
	for _, fc := range v.List("curves") {
		s.add(r.fcurve(a.Name, fc))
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

// fcurve reads an F-curve of owner, an action or the drivers of an ID, which warnings name.
func (r *reader) fcurve(owner string, v Value) *FCurve {
	c := &FCurve{Path: v.CString("rna_path"), Index: int(v.Int("array_index")), LinearExtend: v.Int("extend") == fcurveExtendLin, Discrete: v.Int("flag")&fcurveDiscrete != 0, Integer: v.Int("flag")&fcurveInteger != 0, Muted: v.Int("flag")&fcurveMuted != 0}
	for _, mv := range v.List("modifiers") {
		m := r.fmodifier(mv)
		if !c.Muted && !m.Muted && (m.Type == fmodFilter || m.Type == fmodPython || m.Type < fmodGenerator || m.Type > fmodSmooth) {
			r.warn("animation", owner, "the %s F-curve modifier on %s[%d] is not applied", fmodName(m.Type), c.Path, c.Index)
		}
		c.Modifiers = append(c.Modifiers, m)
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
	if r.animated == nil {
		r.animated = map[*Block]bool{}
	}
	r.animated[v.Block()] = true
	// ADT_NLA_SOLO_TRACK and ADT_NLA_EVAL_OFF of AnimData.flag; NLATRACK_MUTED and NLATRACK_SOLO of NlaTrack.flag.
	const (
		adtSolo, adtNLAOff     = 1 << 0, 1 << 1
		trackMuted, trackSolo  = 1 << 2, 1 << 3
		stripInfluence         = 1 << 5
		stripTime              = 1 << 6
		stripReverse, stripMut = 1 << 11, 1 << 12
	)
	flag := adt.Int("flag")
	d := &AnimData{Action: r.action(adt.Get("action")), SlotHandle: int(adt.Int("slot_handle")), ActBlend: int(adt.Int("act_blendmode")), ActInfluence: adt.Float("act_influence"), NLAOff: flag&adtNLAOff != 0, SoloTrack: flag&adtSolo != 0}
	for _, fc := range adt.List("drivers") {
		c := r.fcurve(v.IDName(), fc)
		// A muted driver leaves its property to its saved value or the animation.
		if c.Muted {
			continue
		}
		if c.Driver = r.driver(fc.Get("driver")); c.Driver != nil {
			d.Drivers = append(d.Drivers, c)
		}
	}
	// AnimData.act_extendmode: hold (0), hold forward (1) or nothing (2).
	if mode := adt.Int("act_extendmode"); mode != 0 && d.Action != nil {
		r.warn("animation", v.IDName(), "the active action %q extrapolates by %s, which is left out; it holds its ends", d.Action.Name, map[int64]string{1: "Hold Forward", 2: "Nothing"}[mode])
	}
	for _, tv := range adt.List("nla_tracks") {
		t := NLATrack{Name: tv.String("name"), Mute: tv.Int("flag")&trackMuted != 0, Solo: tv.Int("flag")&trackSolo != 0}
		for _, sv := range tv.List("strips") {
			if sv.Int("type") != 0 {
				// Transition and meta strips play no action of their own.
				r.warn("animation", t.Name, "the NLA strip %q is a transition or meta strip and is left out", sv.String("name"))
				continue
			}
			sf := sv.Int("flag")
			s := NLAStrip{
				Name: sv.String("name"), Action: r.action(sv.Get("act")), SlotHandle: int(sv.Int("action_slot_handle")),
				Start: sv.Float("start"), End: sv.Float("end"), ActStart: sv.Float("actstart"), ActEnd: sv.Float("actend"),
				Repeat: sv.Float("repeat"), Scale: sv.Float("scale"), Mute: sf&stripMut != 0, Reverse: sf&stripReverse != 0,
				Blend: int(sv.Int("blendmode")), Extend: int(sv.Int("extendmode")), Flags: int(sf),
				Influence: sv.Float("influence"), AnimInfluence: sf&stripInfluence != 0, BlendIn: sv.Float("blendin"), BlendOut: sv.Float("blendout"), AnimTime: sf&stripTime != 0, Time: sv.Float("strip_time"),
			}
			// The strip's own F-curves animate its influence and time.
			for _, fc := range sv.List("fcurves") {
				c := r.fcurve(t.Name, fc)
				switch {
				case c.Path == "influence" && !c.Muted:
					s.InfluenceCurve = c
				case c.Path == "strip_time" && c.Muted:
					s.TimeMuted = true
				case c.Path == "strip_time":
					s.TimeCurve = c
				}
			}
			t.Strips = append(t.Strips, s)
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

// ---- NLA strip lookup ----
//
// at and layer were written from the Blender manual's NLA pages and the behaviour of Blender 4.2 and 5.2 observed through bpy (the nla fixtures in testdata), without reference to Blender's source.

// NLA strip extend modes (NLAStrip.Extend), numbered as bpy's NlaStrip.extrapolation enum numbers them; the third, Nothing, holds no frame.
const (
	extendHold, extendHoldForward = 0, 1
)

// at returns what track t plays at frame. A strip plays over its frames, the earlier of two touching strips on the frame they share. Between strips, the strip just before holds its last frame when it extends forward (Hold or Hold Forward), and before every strip the first holds its first frame when it extends with Hold; nothing plays otherwise. A muted strip plays nothing, and neither the strip before it nor after it plays in its place.
func (t NLATrack) at(frame float64) (Layer, bool) {
	var s *NLAStrip
	var at float64
	for i := range t.Strips {
		x := &t.Strips[i]
		if frame >= x.Start && frame <= x.End {
			s, at = x, frame
			break
		}
		if x.End < frame {
			// The last strip ending before the frame, so far, holds it if nothing covers it.
			s, at = nil, x.End
			if x.Extend == extendHold || x.Extend == extendHoldForward {
				s = x
			}
			continue
		}
		if i == 0 && x.Extend == extendHold {
			s, at = x, x.Start
		}
		break
	}
	if s == nil || s.Mute || s.Action == nil {
		return Layer{}, false
	}
	l := s.layer(at)
	if s.AnimTime && s.TimeCurve != nil {
		l.Frame = s.TimeCurve.Eval(at)
	} else if s.AnimTime && s.TimeMuted {
		l.Frame = s.Time
	}
	l.Influence = s.influence(at)
	return l, true
}

// influence is the strip's influence where it plays at frame at, the scene frame or the end of the strip that holds it: the influence set by hand, animated or not, or else 1, faded in from 0 at the strip's start over BlendIn frames and out to 0 at its end over BlendOut.
func (s *NLAStrip) influence(at float64) float64 {
	if s.AnimInfluence {
		if s.InfluenceCurve != nil {
			return s.InfluenceCurve.Eval(at)
		}
		return s.Influence
	}
	w := 1.0
	if s.BlendIn > 0 && at < s.Start+s.BlendIn {
		w = (at - s.Start) / s.BlendIn
	}
	if s.BlendOut > 0 && at > s.End-s.BlendOut {
		w = min(w, (s.End-at)/s.BlendOut)
	}
	return max(w, 0)
}

// layer maps a scene frame from the strip's start to its end to the action frame it plays: the frames since the start, slowed by the strip's scale, wrap around the action's range for each repeat, except that the strip's end plays the end of its last repeat (the action's last frame after whole repeats) rather than wrapping back; a reversed strip plays the range backwards.
func (s *NLAStrip) layer(frame float64) Layer {
	scale := s.Scale
	if scale == 0 {
		scale = 1
	}
	length := s.ActEnd - s.ActStart
	var into float64
	if length > 0 {
		played := (frame - s.Start) / scale
		cycles := played / length
		into = played - math.Floor(cycles)*length
		if frame >= s.End && played > 0 && math.Abs(cycles-math.Round(cycles)) < 1e-6 {
			into = length
		}
	}
	f := s.ActStart + into
	if s.Reverse {
		f = s.ActEnd - into
	}
	return Layer{Action: s.Action, SlotHandle: s.SlotHandle, Frame: f, Blend: s.Blend, Influence: 1}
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
	// BBone is a pose bone's B-Bone values, which add to (and for the scales multiply) the bone's own; an object's are left as they are.
	BBone BBoneShape
}

// BBoneShape is a B-Bone's curve settings: the rolls at its head and tail (Roll in, out), the offsets of its handles along X and Z (CurveIn, CurveOut), the ease of either handle (Ease in, out) and the X, Y and Z scales at either end. A bone's own start with eases of 1 and scales of 1; a pose bone's with eases of 0 and scales of 1 (UnposedBBone).
type BBoneShape struct {
	Roll, CurveIn, CurveOut, Ease [2]float64
	ScaleIn, ScaleOut             [3]float64
}

// UnposedBBone is a pose bone's B-Bone values when its pose leaves the bone's own as they are.
func UnposedBBone() BBoneShape {
	return BBoneShape{ScaleIn: [3]float64{1, 1, 1}, ScaleOut: [3]float64{1, 1, 1}}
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
	return Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, Quat: [4]float64{1}, DQuat: [4]float64{1}, AxisAngle: [4]float64{0, 0, 1}, DAxisAngle: [4]float64{0, 0, 1}, RotMode: 1, BBone: UnposedBBone()}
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
	ch("bbone_rollin", func(t *Transform) []float64 { return t.BBone.Roll[0:1] })
	ch("bbone_rollout", func(t *Transform) []float64 { return t.BBone.Roll[1:2] })
	ch("bbone_curveinx", func(t *Transform) []float64 { return t.BBone.CurveIn[0:1] })
	ch("bbone_curveinz", func(t *Transform) []float64 { return t.BBone.CurveIn[1:2] })
	ch("bbone_curveoutx", func(t *Transform) []float64 { return t.BBone.CurveOut[0:1] })
	ch("bbone_curveoutz", func(t *Transform) []float64 { return t.BBone.CurveOut[1:2] })
	ch("bbone_easein", func(t *Transform) []float64 { return t.BBone.Ease[0:1] })
	ch("bbone_easeout", func(t *Transform) []float64 { return t.BBone.Ease[1:2] })
	ch("bbone_scalein", func(t *Transform) []float64 { return t.BBone.ScaleIn[:] })
	ch("bbone_scaleout", func(t *Transform) []float64 { return t.BBone.ScaleOut[:] })
}

// Channels indexes a slot's F-curves by owner and property: the object's own transform under "", a pose bone's under its name, a shape key's value under key_blocks and its name.
type Channels struct {
	// Object and Bones hold transform curves by property name, the muted ones too, which key their channel but which Apply skips; Keys the curve of each shape key's value by key name; Other every curve read as none of those.
	Object map[string][]*FCurve
	Bones  map[string]map[string][]*FCurve
	Keys   map[string]*FCurve
	Other  []*FCurve
}

// Channels sorts the slot's F-curves by what they animate.
func (s *Slot) Channels() Channels {
	ch := Channels{Object: map[string][]*FCurve{}, Bones: map[string]map[string][]*FCurve{}, Keys: map[string]*FCurve{}}
	for _, c := range slices.Concat(s.Curves, s.Muted) {
		owner, prop, ok := splitPath(c.Path)
		switch {
		case owner == (pathOwner{}) && transformChannels[prop] != nil:
			ch.Object[prop] = append(ch.Object[prop], c)
		case owner.kind == "pose.bones" && transformChannels[prop] != nil:
			m := ch.Bones[owner.name]
			if m == nil {
				m = map[string][]*FCurve{}
				ch.Bones[owner.name] = m
			}
			m[prop] = append(m[prop], c)
		case c.Muted:
			// Nothing else reads a muted curve.
		case !ok:
			ch.Other = append(ch.Other, c)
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

// Apply sets the channels the curves animate on t at frame, a muted one leaving its channel as t has it.
func Apply(curves map[string][]*FCurve, frame float64, t *Transform) {
	for prop, cs := range curves {
		dst := transformChannels[prop](t)
		for _, c := range cs {
			if !c.Muted && c.Index >= 0 && c.Index < len(dst) {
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
	t.BBone = readBBone(v, UnposedBBone())
	return t
}

// readBBone reads the B-Bone values of a Bone or bPoseChannel struct, each field the struct lacks (an object's has none) keeping its value in def.
func readBBone(v Value, def BBoneShape) BBoneShape {
	out := def
	read := func(dst *float64, name string) {
		if v.Has(name) {
			*dst = v.Float(name)
		}
	}
	read(&out.Roll[0], "roll1")
	read(&out.Roll[1], "roll2")
	// The handles' Z offsets keep the field names of when they were Y.
	read(&out.CurveIn[0], "curveInX")
	read(&out.CurveIn[1], "curveInY")
	read(&out.CurveOut[0], "curveOutX")
	read(&out.CurveOut[1], "curveOutY")
	read(&out.Ease[0], "ease1")
	read(&out.Ease[1], "ease2")
	if s := v.Floats("scale_in"); len(s) == 3 {
		copy(out.ScaleIn[:], s)
	}
	if s := v.Floats("scale_out"); len(s) == 3 {
		copy(out.ScaleOut[:], s)
	}
	return out
}

// ---- F-curve evaluation ----
//
// Eval and its helpers were written from the Blender manual (Graph Editor: F-Curve properties, interpolation, easing and extrapolation), Robert Penner's easing equations (BSD license, see LICENSE in this directory), textbook cubic Bezier math, and the behaviour of Blender 4.2 and 5.2 observed through bpy's FCurve.evaluate, without reference to Blender's source; the fcurve fixtures in testdata hold it to that behaviour.

// Keyframe interpolations (Keyframe.Interp), numbered as bpy's Keyframe.interpolation enum numbers them.
const (
	interpConstant = 0
	interpLinear   = 1
	interpBezier   = 2
	interpBack     = 3
	interpBounce   = 4
	interpCirc     = 5
	interpCubic    = 6
	interpElastic  = 7
	interpExpo     = 8
	interpQuad     = 9
	interpQuart    = 10
	interpQuint    = 11
	interpSine     = 12
)

// Easing modes (Keyframe.Easing), numbered as bpy's Keyframe.easing enum numbers them.
const (
	easeAuto  = 0
	easeIn    = 1
	easeOut   = 2
	easeInOut = 3
)

// Eval returns the curve's value at frame: its keyframes interpolated and extrapolated, else its baked samples joined by straight lines and held past either end, then shaped by its modifiers. A discrete curve steps from key to key, and a curve of whole numbers is rounded.
func (c *FCurve) Eval(frame float64) float64 {
	var v float64
	if len(c.Modifiers) > 0 {
		v = c.modified(frame)
	} else {
		v = c.base(frame)
	}
	if c.Integer {
		v = math.Round(v)
	}
	return v
}

// Stepped reports whether every keyframe of the curve holds its value until the next (CONSTANT interpolation), its last among them, whatever its modifiers do: Blender's glTF exporter writes a channel whose curves are all stepped as STEP, observed through its output. A curve without keyframes is not stepped.
func (c *FCurve) Stepped() bool {
	if len(c.Keys) == 0 {
		return false
	}
	for _, k := range c.Keys {
		if k.Interp != interpConstant {
			return false
		}
	}
	return true
}

// base is the curve's value at frame before its modifiers.
func (c *FCurve) base(frame float64) float64 {
	switch {
	case len(c.Keys) > 0 && c.Discrete:
		return c.Keys[max(c.keyBefore(frame), 0)].Value
	case len(c.Keys) > 0:
		return c.evalKeys(frame)
	case len(c.Samples) > 0:
		return evalSamples(c.Samples, frame)
	}
	return 0
}

// keyBefore returns the index of the last key at or before frame, -1 when frame comes before every key; of keys on one frame, the last wins.
func (c *FCurve) keyBefore(frame float64) int {
	return sort.Search(len(c.Keys), func(i int) bool { return c.Keys[i].Frame > frame }) - 1
}

func (c *FCurve) evalKeys(frame float64) float64 {
	first, last := c.Keys[0], c.Keys[len(c.Keys)-1]
	if frame <= first.Frame {
		return first.Value + c.endSlope(true)*(frame-first.Frame)
	}
	if frame >= last.Frame {
		return last.Value + c.endSlope(false)*(frame-last.Frame)
	}
	i := c.keyBefore(frame)
	if i < 0 || i+1 >= len(c.Keys) {
		// The frame, or a key's in a damaged file, is not a number or the keys are out of order.
		return first.Value
	}
	return segment(c.Keys[i], c.Keys[i+1], frame)
}

// endSlope returns how steeply the curve carries on past its first (start) or last key: flat unless it extends linearly; then flat past a constant key, along the line to its neighbour past a linear key, and along its outer handle past any other.
func (c *FCurve) endSlope(start bool) float64 {
	if !c.LinearExtend {
		return 0
	}
	n := len(c.Keys)
	k, handle := c.Keys[n-1], c.Keys[n-1].Right
	if start {
		k, handle = c.Keys[0], c.Keys[0].Left
	}
	switch k.Interp {
	case interpConstant:
		return 0
	case interpLinear:
		if n < 2 {
			return 0
		}
		a, b := c.Keys[0], c.Keys[1]
		if !start {
			a, b = c.Keys[n-2], c.Keys[n-1]
		}
		return slope(a.Frame, a.Value, b.Frame, b.Value)
	}
	return slope(handle[0], handle[1], k.Frame, k.Value)
}

// slope returns the slope of the line through two points, zero when it stands upright.
func slope(x0, y0, x1, y1 float64) float64 {
	if x1 == x0 {
		return 0
	}
	return (y1 - y0) / (x1 - x0)
}

// segment interpolates between keys a and b, a before b, at a frame between them, by a's interpolation.
func segment(a, b Keyframe, frame float64) float64 {
	t, d, c := frame-a.Frame, b.Frame-a.Frame, b.Value-a.Value
	switch a.Interp {
	case interpConstant:
		return a.Value
	case interpLinear:
		return a.Value + c*t/d
	case interpBack, interpBounce, interpCirc, interpCubic, interpElastic, interpExpo, interpQuad, interpQuart, interpQuint, interpSine:
		return a.Value + ease(a, t, c, d)
	}
	return bezier(a, b, frame)
}

// bezier evaluates the cubic Bezier segment from key a through a's right handle and b's left handle to key b at frame. A curve must not run back in time, so a handle reaching further from its key than the segment is long, forward or back, is first shortened along its direction to that length; forward handles within it keep the frame from decreasing however they cross.
func bezier(a, b Keyframe, frame float64) float64 {
	p0, p3 := [2]float64{a.Frame, a.Value}, [2]float64{b.Frame, b.Value}
	p1, p2 := clampHandle(p0, a.Right, p3[0]-p0[0]), clampHandle(p3, b.Left, p3[0]-p0[0])
	t := solveBezier(p0[0], p1[0], p2[0], p3[0], frame)
	return cubicBezier(p0[1], p1[1], p2[1], p3[1], t)
}

// clampHandle shortens the handle h of the key at p, keeping its direction, so that it reaches at most span frames from the key, forward or back.
func clampHandle(p, h [2]float64, span float64) [2]float64 {
	if reach := math.Abs(h[0] - p[0]); reach > span {
		f := span / reach
		return [2]float64{p[0] + (h[0]-p[0])*f, p[1] + (h[1]-p[1])*f}
	}
	return h
}

// cubicBezier returns the Bernstein form of a cubic with control values p0 to p3 at t.
func cubicBezier(p0, p1, p2, p3, t float64) float64 {
	s := 1 - t
	return s*s*s*p0 + 3*s*s*t*p1 + 3*s*t*t*p2 + t*t*t*p3
}

// solveBezier returns a t in [0, 1] at which the cubic with control values x0 to x3 reaches x, for x between x0 and x3: Newton's method, falling back to bisection whenever a step leaves the bracket the cubic crosses x in.
func solveBezier(x0, x1, x2, x3, x float64) float64 {
	lo, hi := 0.0, 1.0
	t := (x - x0) / (x3 - x0)
	for range 64 {
		fx := cubicBezier(x0, x1, x2, x3, t) - x
		if fx == 0 {
			return t
		}
		if fx < 0 {
			lo = t
		} else {
			hi = t
		}
		s := 1 - t
		dx := 3 * (s*s*(x1-x0) + 2*s*t*(x2-x1) + t*t*(x3-x2))
		next := t - fx/dx
		if dx <= 0 || !(next > lo && next < hi) {
			next = (lo + hi) / 2
		}
		if math.Abs(next-t) < 1e-15 {
			return next
		}
		t = next
	}
	return t
}

// evalSamples joins baked samples, one a frame in order, by straight lines and holds the end ones past either end.
func evalSamples(s [][2]float64, frame float64) float64 {
	n := len(s)
	if frame <= s[0][0] {
		return s[0][1]
	}
	if frame >= s[n-1][0] {
		return s[n-1][1]
	}
	i := sort.Search(n, func(i int) bool { return s[i][0] > frame }) - 1
	if i < 0 || i+1 >= n {
		return s[0][1]
	}
	a, b := s[i], s[i+1]
	return a[1] + (b[1]-a[1])*(frame-a[0])/(b[0]-a[0])
}

// ease returns how far a segment eased by key k has moved after t of its d frames toward a change of c, by Robert Penner's easing equations. Automatic easing eases in for the plain easings and out for the dynamic effects (Back, Bounce, Elastic), as the manual describes.
func ease(k Keyframe, t, c, d float64) float64 {
	mode := k.Easing
	if mode == easeAuto {
		mode = easeIn
		if k.Interp == interpBack || k.Interp == interpBounce || k.Interp == interpElastic {
			mode = easeOut
		}
	}
	if mode == easeInOut {
		// Penner widens Back's overshoot and Elastic's default period for easing both ways.
		k.Back *= 1.525
		if k.Period == 0 {
			k.Period = d * 0.3 * 1.5
		}
	}
	in := func(t float64) float64 { return easeInCurve(k, t, c, d) }
	switch mode {
	case easeOut:
		// Easing out runs easing in backwards: the change left to make, mirrored in time.
		return c - in(d-t)
	case easeInOut:
		// The first half eases in over half the change, the second eases out over the rest.
		if t < d/2 {
			return easeInCurve(k, 2*t, c, d) / 2
		}
		return c/2 + (c-easeInCurve(k, 2*d-2*t, c, d))/2
	}
	return in(t)
}

// easeInCurve is the ease-in form of k's easing: the change made after t of d frames toward c.
func easeInCurve(k Keyframe, t, c, d float64) float64 {
	u := t / d
	switch k.Interp {
	case interpSine:
		return c * (1 - math.Cos(u*math.Pi/2))
	case interpQuad:
		return c * u * u
	case interpCubic:
		return c * u * u * u
	case interpQuart:
		return c * u * u * u * u
	case interpQuint:
		return c * u * u * u * u * u
	case interpExpo:
		// Penner's exponential starts at 2^-10 of the change, not zero; it is stretched to start at zero and still reach the change.
		const floor = 1.0 / 1024
		return c * (math.Pow(2, 10*(u-1)) - floor) / (1 - floor)
	case interpCirc:
		return -c * (math.Sqrt(1-u*u) - 1)
	case interpBack:
		s := k.Back
		return c * u * u * ((s+1)*u - s)
	case interpBounce:
		return c - bounceOut(d-t, c, d)
	case interpElastic:
		return elasticIn(t, c, d, k.Amplitude, k.Period)
	}
	return c * u
}

// bounceOut is Penner's bounce: four parabolic arcs, each a quarter as high as the last, landing on the change c.
func bounceOut(t, c, d float64) float64 {
	u := t / d
	switch {
	case u < 1/2.75:
		return c * (7.5625 * u * u)
	case u < 2/2.75:
		u -= 1.5 / 2.75
		return c * (7.5625*u*u + 0.75)
	case u < 2.5/2.75:
		u -= 2.25 / 2.75
		return c * (7.5625*u*u + 0.9375)
	}
	u -= 2.625 / 2.75
	return c * (7.5625*u*u + 0.984375)
}

// elasticIn is Penner's elastic ease-in: a sine of period p frames, 0.3 of the segment when unset, whose amplitude grows exponentially to a and which is phased to land on the change c. An amplitude smaller than the change is kept, signed like the change, rather than raised to it as Penner does, and instead grows linearly to the change over the last quarter period, so the curve still lands on c.
func elasticIn(t, c, d, a, p float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= d {
		return c
	}
	if p == 0 {
		p = d * 0.3
	}
	s := p / 4
	small := a < math.Abs(c)
	if !small {
		s = p / (2 * math.Pi) * math.Asin(c/a)
	} else if c < 0 {
		a = -a
	}
	r := t - d // frames left, negative
	if small && r > -s {
		a += (c - a) * (r + s) / s
	}
	return -a * math.Pow(2, 10*r/d) * math.Sin((r-s)*2*math.Pi/p)
}
