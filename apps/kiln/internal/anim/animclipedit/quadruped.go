package animclipedit

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Quadruped gaits Quadruped generates. QuadAuto picks the gait a quadruped uses at TravelSpeed, by its Froude number.
const (
	QuadWalk         = "walk"
	QuadTrot         = "trot"
	QuadCanter       = "canter"
	QuadGallop       = "gallop"
	QuadRotaryGallop = "rotary_gallop"
	QuadIdle         = "idle"
	QuadAuto         = "auto"
)

// QuadrupedGaits lists the gaits Quadruped takes, QuadAuto last.
var QuadrupedGaits = []string{QuadWalk, QuadTrot, QuadCanter, QuadGallop, QuadRotaryGallop, QuadIdle, QuadAuto}

// QuadrupedFeet names the feet in the order Quadruped indexes them, as footstep payloads and in reports.
var QuadrupedFeet = [4]string{"front_left", "front_right", "hind_left", "hind_right"}

// quadLegRoles are each leg's NSGo Game quadruped role prefix, in QuadrupedFeet order.
var QuadLegRoles = [4]string{"FrontLeft", "FrontRight", "HindLeft", "HindRight"}

// QuadrupedOptions configures Quadruped. A zero stride, travel speed, step height, bounce or duration takes the gait's default, scaled to the rig's leg length.
type QuadrupedOptions struct {
	// Gait is one of QuadrupedGaits; QuadAuto needs TravelSpeed.
	Gait string
	// Map maps NSGo Game's quadruped roles, and its Tail chain, to the rig's bones; nil guesses them from the bone names.
	Map *anim3d.BoneMap
	// FPS is the key rate; a cycle or an idle is rounded to whole frames of it, so the clip loops on a frame. 0 takes 30, or for a small animal's quick gait as many times 30 as give every swing swingKeys keys.
	FPS int
	// Cycles is how many gait cycles (one footfall of each foot) the clip holds.
	Cycles int
	// Stride is the metres the body travels per cycle, TravelSpeed its metres per second, StepHeight how high a swinging paw lifts and Bounce the body's rise and fall either side of its mean.
	Stride, TravelSpeed, StepHeight, Bounce float64
	// InPlace keeps the hips over the origin, the planted paws sliding back, for engines that move the creature themselves.
	InPlace bool
	// Duration is an idle's length in seconds.
	Duration float64
	// Lead is the leading side of a canter or gallop, "left" or "right" (the default): its fore paw lands last.
	Lead string
}

// QuadrupedFootfall is when in its cycle, as a share of it, a foot lands.
type QuadrupedFootfall struct {
	Foot  string  `json:"foot"`
	Phase float64 `json:"phase"`
}

// QuadrupedReport is what Quadruped generated.
type QuadrupedReport struct {
	// Face is what the eyes do by themselves.
	Face     *animcore.FaceReport `json:"face,omitempty"`
	Gait     string               `json:"gait"`
	Duration float64              `json:"duration"`
	Frames   int                  `json:"frames"`
	// LegLength is the mean height of the hip and shoulder joints above the paws, which the defaults and the Froude number scale with.
	LegLength float64 `json:"legLength"`
	// Cycle is one gait cycle in seconds, Stride the metres travelled in it, Speed the travel in metres per second (also when InPlace, where the engine moves the creature at it) and Froude the dimensionless speed v²/(g·LegLength) gaits change at.
	Cycle  float64 `json:"cycle,omitempty"`
	Stride float64 `json:"stride,omitempty"`
	Speed  float64 `json:"speed,omitempty"`
	Froude float64 `json:"froude,omitempty"`
	// Duty is the share of a cycle each paw is down; Footfalls are when each lands, the first at phase 0.
	Duty       float64             `json:"duty,omitempty"`
	Footfalls  []QuadrupedFootfall `json:"footfalls,omitempty"`
	StepHeight float64             `json:"stepHeight,omitempty"`
	Bounce     float64             `json:"bounce,omitempty"`
	Lead       string              `json:"lead,omitempty"`
	InPlace    bool                `json:"inPlace,omitempty"`
	// HipDrop is how far the body sits below its rest height so every paw placement is in reach.
	HipDrop float64 `json:"hipDrop"`
	// PlantError is the largest distance in metres between a planted paw and the point it is planted on; Clearance the least height a paw lifts over the middle half of its swing.
	PlantError float64             `json:"plantError"`
	Clearance  float64             `json:"clearance,omitempty"`
	Bones      []animcore.GaitBone `json:"bones"`
	Tail       []string            `json:"tail,omitempty"`
	// Unmapped lists the optional quadruped roles the rig has no bone for, which the clip leaves at rest.
	Unmapped []string             `json:"unmapped,omitempty"`
	Events   []animcore.GaitEvent `json:"events,omitempty"`
}

// swingKeys is the fewest keys a swing gets when no key rate is asked for, in steps of gaitFPS up to maxGaitFPS: between keys the joints turn evenly and the paw leaves its path, which with four keys sinks a cat's paw 5 mm into the ground.
const (
	swingKeys  = 8
	gaitFPS    = 30
	maxGaitFPS = 240
)

// quadGait is the shape of a gait. phase holds when each foot lands as a share of the cycle, in QuadrupedFeet order, with the right side leading; froude is the default speed. Lengths are in leg lengths and angles in degrees: pitch rocks the body nose up during the hind stance, flex rounds the back as the hind legs land and arches it half a cycle later, nod drops the neck over the fore stance, tail swings the tail up and down, and yaw and lateral bend and sway the body side to side once a cycle. waves is how many times the body bounces and the neck nods per cycle; peel is how far a paw pitches as it leaves the ground and curl how far further it folds in the swing.
type quadGait struct {
	duty, froude                float64
	phase                       [4]float64
	stepH, bounce, lateral      float64
	waves                       float64
	pitch, flex, nod, tail, yaw float64
	peel, curl                  float64
}

var quadGaits = map[string]quadGait{
	// Lateral sequence: each hind paw is followed by the fore paw on its own side.
	QuadWalk: {duty: 0.7, froude: 0.25, phase: [4]float64{0.25, 0.75, 0, 0.5}, stepH: 0.1, bounce: 0.012, lateral: 0.015, waves: 2, pitch: 1, flex: 2, nod: 5, tail: 6, yaw: 3, peel: 20, curl: 25},
	// Diagonal pairs land together.
	QuadTrot: {duty: 0.45, froude: 0.9, phase: [4]float64{0.5, 0, 0, 0.5}, stepH: 0.16, bounce: 0.025, lateral: 0.008, waves: 2, pitch: 1.5, flex: 3, nod: 3, tail: 8, yaw: 1.5, peel: 25, curl: 35},
	// Three beats: the trailing hind, the leading hind with the trailing fore, then the leading fore, and a moment in the air.
	QuadCanter: {duty: 0.4, froude: 1.8, phase: [4]float64{0.3, 0.55, 0, 0.3}, stepH: 0.18, bounce: 0.045, waves: 1, pitch: 5, flex: 8, nod: 8, tail: 12, peel: 30, curl: 45},
	// Transverse: the hinds then the fores land left before right, as a horse's do.
	QuadGallop: {duty: 0.3, froude: 3, phase: [4]float64{0.45, 0.57, 0, 0.12}, stepH: 0.2, bounce: 0.055, waves: 1, pitch: 6, flex: 14, nod: 10, tail: 15, peel: 35, curl: 55},
	// Rotary: the footfalls go round the body, the fores in the opposite order to the hinds, as a dog's or cheetah's do.
	QuadRotaryGallop: {duty: 0.28, froude: 3.5, phase: [4]float64{0.57, 0.45, 0, 0.12}, stepH: 0.2, bounce: 0.055, waves: 1, pitch: 6, flex: 22, nod: 10, tail: 15, peel: 35, curl: 55},
}

// quadAutoGait is the gait a quadruped takes at Froude number fr, after Alexander and Jayes: walking below 0.5, trotting to 2, cantering to 3 and galloping beyond.
func quadAutoGait(fr float64) string {
	switch {
	case fr < 0.5:
		return QuadWalk
	case fr < 2:
		return QuadTrot
	case fr < 3:
		return QuadCanter
	}
	return QuadGallop
}

// quadLeg is one leg: the two IK joints, the foot whose rest orientation it keeps planted, the joint it stands on and the rest geometry.
type quadLeg struct {
	upper, lower, foot, toe int
	// shoulder is a front leg's shoulder blade, which swings with it, or -1.
	shoulder int
	// contact is the rest model-space point the paw stands on, the toe joint or else the foot joint, and reach how far the upper joint may be from the foot joint, short of the leg straightening.
	contact math3d.Vec3
	reach   float64
	// bend is the direction the middle joint bends at rest, in model space.
	bend  math3d.Vec3
	phase float64
}

type quadPose struct {
	rp                          *RigPose
	g                           quadGait
	idle                        bool
	hips, spine, chest          int
	neck, head                  int
	tail                        []int
	legs                        [4]quadLeg
	fwd, up, side, left         math3d.Vec3
	S, T, stride, v, stepH      float64
	bounce, low                 float64
	hindMid, hindTouch, foreMid float64
	inPlace                     bool
	drop                        float64
}

// quadFoot is where a paw is at a time: its contact point, its pitch nose up in radians, the toe's pitch, and whether it is planted; s is the share of the swing done, -1 down.
type quadFoot struct {
	contact         math3d.Vec3
	pitch, toePitch float64
	down            bool
	s               float64
}

// Quadruped generates a quadruped gait or idle clip on a rig carrying NSGo Game's quadruped roles: each paw lands at its gait's phase of the cycle, stays planted by two-bone IK for its duty factor, peels off and folds through its swing to the next plant a stride ahead, while the body bounces, rocks and flexes its back, the neck nods against it and the tail follows through. The rig faces the way its chest is from its hips and stands with up along +Y. Stride and speed default from the leg length by the Froude number, the stride after Alexander's 2.3·h·Fr^0.3. The cycle starts at the first footfall and loops: every key at the end equals the first, but for the hips' travel of Cycles strides. Each landing marks a footstep event on the first frame the paw is down, its payload the foot. The result is one LINEAR animation keyed at FPS whose channels name the document's nodes.
func Quadruped(doc *gltf.Document, o QuadrupedOptions) (scenecore4.GLBNodeAnimation, QuadrupedReport, error) {
	an, rep, err := quadrupedClip(doc, o)
	if o.Stride > 0 {
		return an, rep, err
	}
	shortenStride(rep.Stride, err, func(stride float64) (float64, error) {
		o.Stride = stride
		an, rep, err = quadrupedClip(doc, o)
		return rep.HipDrop, err
	})
	return an, rep, err
}

func quadrupedClip(doc *gltf.Document, o QuadrupedOptions) (scenecore4.GLBNodeAnimation, QuadrupedReport, error) {
	var none scenecore4.GLBNodeAnimation
	rep := QuadrupedReport{Gait: o.Gait}
	if o.FPS < 0 {
		return none, rep, errors.New("clip quadruped: fps must not be negative")
	}
	if o.Cycles <= 0 {
		o.Cycles = 1
	}
	if o.Lead == "" {
		o.Lead = "right"
	}
	if o.Lead != "left" && o.Lead != "right" {
		return none, rep, fmt.Errorf("clip quadruped: lead must be left or right, got %q", o.Lead)
	}
	if !slices.Contains(QuadrupedGaits, o.Gait) {
		return none, rep, fmt.Errorf("clip quadruped: unknown gait %q (want %s)", o.Gait, strings.Join(QuadrupedGaits, ", "))
	}
	if o.Gait == QuadAuto && !(o.TravelSpeed > 0) {
		return none, rep, errors.New("clip quadruped: gait auto picks the gait for a travel speed, so it needs one")
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip quadruped: %w", err)
	}
	q, err := newQuadPose(rig, o.Map, &rep)
	if err != nil {
		return none, rep, err
	}
	S := q.S
	auto := o.FPS == 0
	if auto {
		o.FPS = gaitFPS
	}
	fps := float64(o.FPS)
	var total float64
	if o.Gait == QuadIdle {
		q.idle = true
		d := o.Duration
		if !(d > 0) {
			d = 4
		}
		frames := max(2, int(math.Round(d*fps)))
		q.T = float64(frames) / fps
		total = q.T
		q.bounce = 0.004 * S
	} else {
		const grav = 9.81
		gait := o.Gait
		if gait == QuadAuto {
			gait = quadAutoGait(o.TravelSpeed * o.TravelSpeed / (grav * S))
		}
		rep.Gait = gait
		g := quadGaits[gait]
		if o.Lead == "left" {
			g.phase[0], g.phase[1] = g.phase[1], g.phase[0]
			g.phase[2], g.phase[3] = g.phase[3], g.phase[2]
		}
		first := slices.Min(g.phase[:])
		for i := range g.phase {
			g.phase[i] -= first
		}
		q.g = g
		v := math.Sqrt(g.froude * grav * S)
		if o.TravelSpeed > 0 {
			v = o.TravelSpeed
		}
		stride := 2.3 * S * math.Pow(v*v/(grav*S), 0.3)
		if o.Stride > 0 {
			stride = o.Stride
		}
		if auto {
			for (1-g.duty)*stride/v*fps < swingKeys && fps < maxGaitFPS {
				fps += gaitFPS
			}
			o.FPS = int(fps)
		}
		frames := max(4, int(math.Round(stride/v*fps)))
		q.T = float64(frames) / fps
		if o.TravelSpeed > 0 {
			stride = v * q.T
		} else {
			v = stride / q.T
		}
		q.stride, q.v = stride, v
		q.stepH, q.bounce = g.stepH*S, g.bounce*S
		if o.StepHeight > 0 {
			q.stepH = o.StepHeight
		}
		if o.Bounce > 0 {
			q.bounce = o.Bounce
		}
		q.inPlace = o.InPlace
		// The body is lowest midway through the stances it bounces over, and the rocking, flexing and nodding follow the hind and fore stances.
		var mids, hinds, touches, fores []float64
		for i := range q.legs {
			q.legs[i].phase = g.phase[i]
			mid := g.phase[i] + g.duty/2
			mids = append(mids, mid)
			if i < 2 {
				fores = append(fores, mid)
			} else {
				hinds = append(hinds, mid)
				touches = append(touches, g.phase[i])
			}
		}
		if g.waves == 2 {
			q.low = g.duty / 2
		} else {
			q.low = circularMean(mids)
		}
		q.hindMid, q.hindTouch, q.foreMid = circularMean(hinds), circularMean(touches), circularMean(fores)
		if g.waves == 2 {
			q.foreMid = g.phase[0] + g.duty/2
		}
		total = q.T * float64(o.Cycles)
		rep.Cycle, rep.Stride, rep.Speed = animcore.R6(q.T), animcore.R6(stride), animcore.R6(v)
		rep.Froude = animcore.R6(v * v / (grav * S))
		rep.Duty, rep.StepHeight, rep.Bounce = g.duty, animcore.R6(q.stepH), animcore.R6(q.bounce)
		rep.InPlace = o.InPlace
		if gait == QuadCanter || gait == QuadGallop || gait == QuadRotaryGallop {
			rep.Lead = o.Lead
		}
		for i, f := range QuadrupedFeet {
			rep.Footfalls = append(rep.Footfalls, QuadrupedFootfall{Foot: f, Phase: animcore.R6(g.phase[i])})
		}
	}
	times := animcore.FrameTimes(total, o.FPS)
	rep.Duration, rep.Frames = animcore.R6(total), len(times)

	// The body sits low enough that every planted paw is in reach, the deepest any frame needs setting the drop for all. A swinging paw out of reach, trailing behind early in its swing, is drawn in toward the hip by the IK, which lifts it clear.
	drop := 0.0
	for _, t := range times {
		local, feet := q.Body(t)
		gl := q.rp.Globals(local)
		for i, l := range q.legs {
			if !feet[i].down {
				continue
			}
			d := q.ankle(l, feet[i]).Sub(gl[l.upper].Pos)
			dy := float64(d.Dot(q.up))
			dh := math.Sqrt(max(0, float64(d.LenSq())-dy*dy))
			if dh >= l.reach {
				return none, rep, reachError{fmt.Errorf("clip quadruped %s: the %s paw lands %.3g m from its shoulder or hip, beyond the leg's %.3g m reach; lower -stride or -travel-speed", rep.Gait, strings.ReplaceAll(QuadrupedFeet[i], "_", " "), dh, l.reach), float64(q.rp.RestG[l.upper].Pos.Sub(l.contact).Dot(q.up))}
			}
			drop = max(drop, -dy-math.Sqrt(l.reach*l.reach-dh*dh))
		}
	}
	q.drop = drop
	rep.HipDrop = animcore.R6(drop)

	clip := animcore.SampledClip{Times: times}
	var wasDown [4]bool
	for i, l := range q.legs {
		wasDown[i] = q.idle || animcore.Frac(-l.phase-1e-9) < q.g.duty
	}
	clearance := math.Inf(1)
	for frame, t := range times {
		// Every cycle is posed as the first and then carried forward by its whole strides, so the IK sees the same numbers on each cycle and the loop closes exactly; posed where it has travelled to, float32 rounding at the larger coordinates bends a nearly straight leg differently.
		c := 0.0
		if !q.idle {
			c = math.Floor(t/q.T + 1e-9)
		}
		local, feet := q.Body(t - c*q.T)
		q.SolveLegs(local, feet)
		if c > 0 && !q.inPlace {
			shift := q.fwd.Scale(float32(c * q.stride))
			gl := q.rp.Globals(local)
			local[q.hips].Pos = q.rp.ParentG(gl, q.hips).Inverse().TransformPoint(gl[q.hips].Pos.Add(shift))
			for i := range feet {
				feet[i].contact = feet[i].contact.Add(shift)
			}
		}
		gl := q.rp.Globals(local)
		for i, l := range q.legs {
			at := gl[l.foot].Pos
			if l.toe >= 0 {
				at = gl[l.toe].Pos
			}
			f := feet[i]
			if f.down && !wasDown[i] && frame < len(times)-1 {
				rep.Events = append(rep.Events, animcore.GaitEvent{Time: t, Name: "footstep", Payload: QuadrupedFeet[i]})
			}
			wasDown[i] = f.down
			if f.down {
				rep.PlantError = max(rep.PlantError, float64(at.Sub(f.contact).Len()))
			} else if f.s > 0.25 && f.s < 0.75 {
				clearance = min(clearance, float64(at.Sub(l.contact).Dot(q.up)))
			}
		}
		clip.Frames = append(clip.Frames, local)
	}
	rep.PlantError = animcore.R6(rep.PlantError)
	if !math.IsInf(clearance, 1) {
		rep.Clearance = animcore.R6(clearance)
	}
	an := q.rp.Animation("", clip)
	rep.Face = NewFaceParts(doc, rig).Liven(q.rp, o.Map, q.fwd, clip, &an, nil)
	for _, e := range rep.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: float32(e.Time), Name: e.Name, Payload: e.Payload})
	}
	return an, rep, nil
}

// newQuadPose maps rig's bones to the quadruped roles and measures its legs and facing.
func newQuadPose(rig *anim3d.Rig, m *anim3d.BoneMap, rep *QuadrupedReport) (*quadPose, error) {
	if m == nil {
		p, _ := anim3d.BuiltinBoneProfile(anim3d.ProfileQuadruped)
		names := make([]string, rig.JointCount())
		for j := range names {
			names[j] = rig.BoneName(j)
		}
		g, _ := anim3d.GuessProfileBoneMap(p, names)
		m = &g
	} else if m.Profile != anim3d.ProfileQuadruped {
		return nil, fmt.Errorf("clip quadruped: the bone map's profile is %q; map the rig's bones to NSGo Game's quadruped roles with profile: quadruped", m.Profile)
	}
	idx := map[string]int{}
	for _, role := range anim3d.QuadrupedBones {
		b, ok := m.Bones[role]
		if !ok {
			rep.Unmapped = append(rep.Unmapped, role)
			continue
		}
		j, ok := rig.BoneIndex(b)
		if !ok {
			return nil, fmt.Errorf("clip quadruped: bone map role %s names bone %q, which the rig does not have", role, b)
		}
		idx[role] = j
		rep.Bones = append(rep.Bones, animcore.GaitBone{Role: role, Bone: b})
	}
	need := []string{"Hips"}
	for _, l := range QuadLegRoles {
		need = append(need, l+"UpperLeg", l+"LowerLeg", l+"Foot")
	}
	var missing []string
	for _, r := range need {
		if _, ok := idx[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("clip quadruped: the rig maps no bone to %s; a quadruped gait needs %s, so name them in a quadruped boneMap file passed with -map", strings.Join(missing, ", "), strings.Join(need, ", "))
	}
	rp := NewRigPose(rig)
	opt := func(role string) int {
		if j, ok := idx[role]; ok {
			return j
		}
		return -1
	}
	q := &quadPose{rp: rp, hips: idx["Hips"], spine: opt("Spine"), chest: opt("Chest"), neck: opt("Neck"), head: opt("Head"), up: math3d.Vec3{Y: 1}}
	for _, b := range m.Chains["Tail"] {
		j, ok := rig.BoneIndex(b)
		if !ok {
			return nil, fmt.Errorf("clip quadruped: bone map chain Tail names bone %q, which the rig does not have", b)
		}
		q.tail = append(q.tail, j)
		rep.Tail = append(rep.Tail, b)
	}
	var front, hind math3d.Vec3
	var height float64
	for i, role := range QuadLegRoles {
		l := quadLeg{upper: idx[role+"UpperLeg"], lower: idx[role+"LowerLeg"], foot: idx[role+"Foot"], toe: opt(role + "Toe"), shoulder: opt(role + "Shoulder")}
		if l.shoulder >= 0 && !rig.IsDescendant(l.shoulder, l.upper) {
			l.shoulder = -1
		}
		if !rig.IsDescendant(q.hips, l.upper) || !rig.IsDescendant(l.upper, l.lower) || !rig.IsDescendant(l.lower, l.foot) || (l.toe >= 0 && !rig.IsDescendant(l.foot, l.toe)) {
			return nil, fmt.Errorf("clip quadruped: the %s leg's bones must hang below Hips in a chain, each below the one before", strings.ReplaceAll(QuadrupedFeet[i], "_", " "))
		}
		u, k, f := rp.RestG[l.upper].Pos, rp.RestG[l.lower].Pos, rp.RestG[l.foot].Pos
		l.contact = f
		if l.toe >= 0 {
			l.contact = rp.RestG[l.toe].Pos
		}
		l.reach = quadPlantReach * float64(k.Sub(u).Len()+f.Sub(k).Len())
		if l.reach <= 1e-6 {
			return nil, fmt.Errorf("clip quadruped: the %s leg has no length", strings.ReplaceAll(QuadrupedFeet[i], "_", " "))
		}
		// The middle joint bends away from the line from the upper joint to the foot.
		axis := f.Sub(u)
		if axis.LenSq() > 1e-12 {
			l.bend = k.Sub(u.Add(axis.Scale(k.Sub(u).Dot(axis) / axis.LenSq())))
		}
		height += float64(u.Y - l.contact.Y)
		if i < 2 {
			front = front.Add(u)
		} else {
			hind = hind.Add(u)
		}
		q.legs[i] = l
	}
	q.S = height / 4
	if q.S <= 1e-6 {
		return nil, errors.New("clip quadruped: the hips and shoulders do not stand above the paws")
	}
	rep.LegLength = animcore.R6(q.S)
	q.fwd = front.Sub(hind)
	q.fwd.Y = 0
	if q.fwd.LenSq() < 1e-12 {
		return nil, errors.New("clip quadruped: the front legs do not hang ahead of the hind legs; name a quadruped's legs in a boneMap file passed with -map")
	}
	q.fwd = q.fwd.Norm()
	q.side = q.fwd.Cross(q.up)
	q.left = q.up.Cross(q.fwd)
	for i := range q.legs {
		l := &q.legs[i]
		if l.bend.LenSq() < 1e-10 {
			// A straight leg bends as a quadruped's do: the elbow back, the stifle forward.
			l.bend = q.fwd
			if i < 2 {
				l.bend = q.fwd.Scale(-1)
			}
		}
		l.bend = l.bend.Norm()
	}
	return q, nil
}

// circularMean returns the mean of phases on the unit circle, in [0, 1).
func circularMean(phases []float64) float64 {
	var x, y float64
	for _, p := range phases {
		x += math.Cos(2 * math.Pi * p)
		y += math.Sin(2 * math.Pi * p)
	}
	return animcore.Frac(math.Atan2(y, x) / (2 * math.Pi))
}

// noseUp turns about the rig's side axis, lifting its front by rad radians; turn turns about up toward its left.
func (q *quadPose) noseUp(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(q.side, float32(rad))
}

func (q *quadPose) Turn(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(q.up, float32(rad))
}

// foot returns where leg l's paw is at t.
func (q *quadPose) Foot(l quadLeg, t float64) quadFoot {
	if q.idle {
		return quadFoot{contact: l.contact, down: true, s: -1}
	}
	g, deg := q.g, math.Pi/180
	// A paw landing on a key is down on it.
	u := t/q.T - l.phase + 1e-9
	k := math.Floor(u)
	ph := u - k
	along := (k + l.phase + g.duty/2) * q.stride
	if q.inPlace {
		along -= q.v * t
	}
	var f quadFoot
	lift := 0.0
	if ph < g.duty {
		// The paw peels up off its toe over the last third of its stance.
		f.down, f.s = true, -1
		f.pitch = -g.peel * deg * animcore.Ease(max(0, (ph/g.duty-2.0/3)*3))
	} else {
		s := (ph - g.duty) / (1 - g.duty)
		f.s = s
		along += q.stride * animcore.SmoothCycle(s)
		// The paw lifts early in the swing, folding as it clears the ground, and reaches forward flat to land.
		lift = q.stepH * (1 - math.Cos(2*math.Pi*math.Pow(s, math.Log(0.5)/math.Log(0.42)))) / 2
		fold := math.Sin(math.Pi * s)
		f.pitch = -(g.peel*(1-animcore.Ease(s)) + g.curl*fold) * deg
		f.toePitch = -g.curl * deg * fold
	}
	f.contact = l.contact.Add(q.fwd.Scale(float32(along))).Add(q.up.Scale(float32(lift)))
	return f
}

// ankle is where leg l's foot joint goes for its paw to stand at f's contact pitched by f's pitch.
func (q *quadPose) ankle(l quadLeg, f quadFoot) math3d.Vec3 {
	rest := q.rp.RestG[l.foot].Pos
	return f.contact.Sub(q.noseUp(f.pitch).RotateVec3(l.contact.Sub(rest)))
}

// body returns the local transforms at t with the legs at rest and the body lowered by q.drop, and where each paw is.
func (q *quadPose) Body(t float64) ([]math3d.Transform, [4]quadFoot) {
	var feet [4]quadFoot
	for i, l := range q.legs {
		feet[i] = q.Foot(l, t)
	}
	deg := math.Pi / 180
	set := map[int]quadDelta{}
	hipsPos := q.rp.RestG[q.hips].Pos
	var tailPitch, tailYaw []float64
	if q.idle {
		// Two breaths lift the chest, the weight shifts side to side once, the head looks round and the tail wags slowly.
		tau := t / q.T
		breath := (1 - math.Cos(4*math.Pi*tau)) / 2
		shift := math.Sin(2 * math.Pi * tau)
		hipsPos = hipsPos.Add(q.left.Scale(float32(0.012 * q.S * shift))).Add(q.up.Scale(float32(-q.drop - q.bounce*breath)))
		set[q.hips] = quadDelta{q.noseUp(0.5 * deg * breath), true}
		set[q.chest] = quadDelta{q.noseUp(1.5 * deg * breath), true}
		set[q.neck] = quadDelta{q.noseUp(2 * deg * math.Sin(2*math.Pi*tau+1)), true}
		set[q.head] = quadDelta{q.Turn(12 * deg * math.Sin(2*math.Pi*tau)).Mul(q.noseUp(2 * deg * math.Sin(2*math.Pi*tau+1))), true}
		for i := range q.tail {
			tailYaw = append(tailYaw, 8*deg*math.Sin(6*math.Pi*tau-0.7*float64(i+1)))
			tailPitch = append(tailPitch, 2*deg*breath)
		}
	} else {
		g := q.g
		phi := animcore.Frac(t / q.T)
		travel := q.v * t
		if q.inPlace {
			travel = 0
		}
		wave := -math.Cos(2 * math.Pi * g.waves * (phi - q.low))
		sway := math.Cos(2 * math.Pi * (phi - q.hindMid))
		hipsPos = hipsPos.Add(q.fwd.Scale(float32(travel))).Add(q.up.Scale(float32(q.bounce*wave - q.drop))).Add(q.left.Scale(float32(g.lateral * q.S * sway)))
		pitch := g.pitch * deg * math.Cos(2*math.Pi*(phi-q.hindMid))
		flex := g.flex * deg * math.Cos(2*math.Pi*(phi-q.hindTouch))
		yaw := g.yaw * deg * math.Sin(2*math.Pi*(phi-q.hindTouch))
		// The pelvis tucks and the chest dips as the back rounds; they bend the other way as it arches, and side to side as the hind legs step.
		set[q.hips] = quadDelta{q.Turn(yaw).Mul(q.noseUp(pitch + flex/2)), true}
		set[q.spine] = quadDelta{q.noseUp(pitch), true}
		set[q.chest] = quadDelta{q.Turn(-yaw).Mul(q.noseUp(pitch - flex/2)), true}
		// The neck drops as the fore paws take the weight, holding the head steadier than the chest; it is set in world terms, so it counters the body's rocking.
		nod := -g.nod * deg * math.Cos(2*math.Pi*g.waves*(phi-q.foreMid))
		set[q.neck] = quadDelta{q.Turn(-0.5 * yaw).Mul(q.noseUp(nod)), true}
		set[q.head] = quadDelta{q.noseUp(0.3 * nod), true}
		// Each shoulder blade swings its foot of the leg toward the paw, lengthening the foreleg's reach as a quadruped's does.
		for i, l := range q.legs {
			if l.shoulder >= 0 {
				ahead := float64(feet[i].contact.Sub(l.contact).Dot(q.fwd)) - travel
				set[l.shoulder] = quadDelta{q.noseUp(0.5 * math.Atan(ahead/q.S)), false}
			}
		}
		// The tail follows the hips' bounce and turn, each bone a beat behind the one before and swinging further.
		n := float64(len(q.tail))
		for i := range q.tail {
			w := float64(i+1) / n
			lag := 0.7 * float64(i+1)
			tailPitch = append(tailPitch, g.tail*deg*(0.4+0.6*w)*math.Cos(2*math.Pi*g.waves*(phi-q.low)-lag))
			tailYaw = append(tailYaw, (g.yaw+2)*deg*w*math.Sin(2*math.Pi*(phi-q.hindTouch)-lag))
		}
	}
	for i, j := range q.tail {
		set[j] = quadDelta{q.Turn(tailYaw[i]).Mul(q.noseUp(tailPitch[i])), false}
	}
	delete(set, -1)
	return q.Apply(set, hipsPos), feet
}

// quadDelta turns a joint from its rest orientation: in model space when abs, else relative to its parent's turn.
type quadDelta struct {
	q   math3d.Quat
	abs bool
}

// apply returns the local transforms with the joints in set turned, the hips moved to hipsPos and every other joint at rest.
func (q *quadPose) Apply(set map[int]quadDelta, hipsPos math3d.Vec3) []math3d.Transform {
	return applyDeltas(q.rp, set, q.hips, hipsPos)
}

// applyDeltas returns rp's local transforms with the joints in set turned, the root joint moved to rootPos in model space and every other joint at rest.
func applyDeltas(rp *RigPose, set map[int]quadDelta, root int, rootPos math3d.Vec3) []math3d.Transform {
	local := slices.Clone(rp.RestLocal)
	gl := make([]math3d.Transform, len(local))
	for _, j := range rp.Order {
		gp := rp.ParentG(gl, j)
		if d, ok := set[j]; ok {
			r := d.q
			if !d.abs {
				prest := math3d.QuatIdentity()
				if pj := rp.Parents[j]; pj >= 0 {
					prest = rp.RestG[pj].Rot
				}
				r = gp.Rot.Mul(prest.Inverse()).Mul(r)
			}
			local[j].Rot = gp.Rot.Inverse().Mul(r.Mul(rp.RestG[j].Rot)).Norm()
		}
		if j == root {
			local[j].Pos = gp.Inverse().TransformPoint(rootPos)
		}
		gl[j] = gp.Mul(local[j])
	}
	return local
}

// quadPlantReach is the fraction of a leg's length a planted paw may be from its upper joint, and quadSwingReach the most any leg extends.
const (
	quadPlantReach = 0.985
	quadSwingReach = 0.999
)

// solveLegs turns each leg's upper and lower joints so its foot joint reaches the paw's target, bending the middle joint the way it bends at rest, and sets the foot's and toe's orientation in model space.
func (q *quadPose) SolveLegs(local []math3d.Transform, feet [4]quadFoot) {
	rp := q.rp
	for i, l := range q.legs {
		gl := rp.Globals(local)
		u, k, f := gl[l.upper].Pos, gl[l.lower].Pos, gl[l.foot].Pos
		parent := rp.Parents[l.upper]
		turn := gl[parent].Rot.Mul(rp.RestG[parent].Rot.Inverse())
		pole := k.Add(turn.RotateVec3(l.bend).Scale(float32(l.reach)))
		// A swinging paw trailing out of reach would straighten the leg, where the two-bone solve is singular and its float32 rounding differs between architectures, so the target stops just short of full extension.
		target := q.ankle(l, feet[i])
		if d, limit := target.Sub(u), float32(l.reach/quadPlantReach*quadSwingReach); d.Len() > limit {
			target = u.Add(d.Scale(limit / d.Len()))
		}
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, target, pole)
		upperRot := rootRot.Mul(gl[l.upper].Rot).Norm()
		lowerRot := midRot.Mul(rootRot).Mul(gl[l.lower].Rot).Norm()
		local[l.upper].Rot = rp.ParentG(gl, l.upper).Rot.Inverse().Mul(upperRot).Norm()
		gl = rp.Globals(local)
		local[l.lower].Rot = rp.ParentG(gl, l.lower).Rot.Inverse().Mul(lowerRot).Norm()
		gl = rp.Globals(local)
		footRot := q.noseUp(feet[i].pitch).Mul(rp.RestG[l.foot].Rot).Norm()
		local[l.foot].Rot = rp.ParentG(gl, l.foot).Rot.Inverse().Mul(footRot).Norm()
		if l.toe >= 0 {
			gl = rp.Globals(local)
			toeRot := q.noseUp(feet[i].toePitch).Mul(rp.RestG[l.toe].Rot).Norm()
			local[l.toe].Rot = rp.ParentG(gl, l.toe).Rot.Inverse().Mul(toeRot).Norm()
		}
	}
}
