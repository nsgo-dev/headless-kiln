package anim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Gait kinds Gait generates.
const (
	GaitWalk = "walk"
	GaitRun  = "run"
	GaitIdle = "idle"
)

// GaitOptions configures Gait. A zero stride, cadence, step height, bounce, arm swing, duration or sway takes the kind's default, scaled to the rig's leg length.
type GaitOptions struct {
	// Kind is GaitWalk, GaitRun or GaitIdle.
	Kind string
	// Map maps the humanoid roles to the rig's bone names; nil guesses one with anim3d.GuessBoneMap.
	Map *anim3d.BoneMap
	// FPS is the key rate; a walk or run cycle and an idle are rounded to whole frames of it, so the clip loops on a frame.
	FPS int
	// Cycles is how many walk or run cycles (two steps each) the clip holds.
	Cycles int
	// Stride is the distance in metres one foot travels per cycle, Cadence the steps per minute, StepHeight how high in metres a swinging foot lifts, Bounce the hips' rise and fall in metres and ArmSwing the arms' swing either side of hanging, in degrees.
	Stride, Cadence, StepHeight, Bounce, ArmSwing float64
	// InPlace keeps the hips over the origin, so the planted feet slide back instead of the body travelling forward.
	InPlace bool
	// Duration is an idle's length in seconds, holding two breaths and one side-to-side sway of Sway metres.
	Duration, Sway float64
}

// GaitBone is a humanoid role and the rig bone it drives.
type GaitBone struct {
	Role string `json:"role"`
	Bone string `json:"bone"`
}

// GaitReport is what Gait generated.
type GaitReport struct {
	Kind     string  `json:"kind"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	// LegLength is the rigs' mean hip-to-ankle length the defaults scale with.
	LegLength float64 `json:"legLength"`
	// Stride to ArmSwing are the walk or run parameters used, after defaults and rounding the cycle to whole frames; Speed is the hips' travel in metres per second, 0 in place.
	Stride     float64 `json:"stride,omitempty"`
	Cadence    float64 `json:"cadence,omitempty"`
	Speed      float64 `json:"speed,omitempty"`
	StepHeight float64 `json:"stepHeight,omitempty"`
	Bounce     float64 `json:"bounce,omitempty"`
	ArmSwing   float64 `json:"armSwing,omitempty"`
	Sway       float64 `json:"sway,omitempty"`
	InPlace    bool    `json:"inPlace,omitempty"`
	// HipDrop is how far the hips sit below their rest height on average, so the legs reach every foot placement with the knees short of straight.
	HipDrop float64 `json:"hipDrop"`
	// PlantError is the largest distance in metres between a planted ankle and the point it is planted on, over every frame its foot is down.
	PlantError float64    `json:"plantError"`
	Bones      []GaitBone `json:"bones"`
	// Unmapped lists the humanoid roles the rig has no bone for, which the clip leaves out.
	Unmapped []string `json:"unmapped,omitempty"`
}

// gaitRoles are the roles every gait needs: the hips carry the body and the legs plant the feet.
var gaitRoles = []string{"Hips", "LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"}

// gaitParams are a walk's or run's shape: duty is the share of a cycle a foot is down, reach the share of the leg's length the knee may straighten to, and the angles are in radians.
type gaitParams struct {
	duty, reach                      float64
	stride, cadence, stepH, bounce   float64
	arm, elbow, elbowSwing           float64
	yaw, roll, lean, lateral         float64
	run, idle                        bool
	breath, sway, duration, kneeBend float64
}

// gaitLeg is one leg's joints and rest geometry.
type gaitLeg struct {
	side         float64 // +1 left (+X), -1 right
	upper, lower int
	foot         int
	length       float64
	ankle        math3d.Vec3 // rest model-space ankle
	phaseOffset  float64
}

// gaitArm is one arm's joints and the rest correction that hangs it.
type gaitArm struct {
	side         float64
	upper, lower int // lower is -1 when the rig has no LowerArm
	hang         math3d.Quat
}

// Gait generates a walk, run or idle clip for a humanoid rig: the hips carry the body forward (or, InPlace, hold still) with a bounce, sway and pelvis turn, the spine counters the pelvis, the arms swing opposite the legs, and two-bone IK keeps each foot flat and fixed on its plant point for the whole of its contact, then lifts it in an arc to the next. The rig faces +Z with its left on +X and stands on Y = 0, as glTF characters do; the feet keep their rest height and orientation while down. The cycle starts at the left foot's contact and loops: every key at the end equals the first, but for the hips' travel of Cycles strides. The result is one LINEAR animation keyed at FPS whose channels name the document's nodes.
func Gait(doc *gltf.Document, o GaitOptions) (scene.GLBNodeAnimation, GaitReport, error) {
	rep := GaitReport{Kind: o.Kind}
	var none scene.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip: fps must be positive")
	}
	if o.Cycles <= 0 {
		o.Cycles = 1
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip: %w", err)
	}
	m, err := boneMap(rig, o.Map, "rig")
	if err != nil {
		return none, rep, err
	}
	idx := map[string]int{}
	for _, role := range anim3d.HumanoidBones {
		if b, ok := m.Bones[role]; ok {
			idx[role], _ = rig.BoneIndex(b)
			rep.Bones = append(rep.Bones, GaitBone{Role: role, Bone: b})
		} else {
			rep.Unmapped = append(rep.Unmapped, role)
		}
	}
	var missing []string
	for _, r := range gaitRoles {
		if _, ok := idx[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return none, rep, fmt.Errorf("clip %s: the rig maps no bone to %s; a gait needs %s, so name them in a boneMap file passed with -map", o.Kind, strings.Join(missing, ", "), strings.Join(gaitRoles, ", "))
	}
	rp := newRigPose(rig)
	hips := idx["Hips"]
	var legs [2]gaitLeg
	for i, side := range []string{"Left", "Right"} {
		l := gaitLeg{side: 1 - 2*float64(i), upper: idx[side+"UpperLeg"], lower: idx[side+"LowerLeg"], foot: idx[side+"Foot"], phaseOffset: 0.5 * float64(i)}
		if !rig.IsDescendant(hips, l.upper) || !rig.IsDescendant(l.upper, l.lower) || !rig.IsDescendant(l.lower, l.foot) {
			return none, rep, fmt.Errorf("clip %s: %s, %s and %s must hang below Hips in a chain, each below the one before", o.Kind, m.Bones[side+"UpperLeg"], m.Bones[side+"LowerLeg"], m.Bones[side+"Foot"])
		}
		u, k, f := rp.restG[l.upper].Pos, rp.restG[l.lower].Pos, rp.restG[l.foot].Pos
		l.length = float64(k.Sub(u).Len() + f.Sub(k).Len())
		l.ankle = f
		legs[i] = l
	}
	S := (legs[0].length + legs[1].length) / 2
	if S <= 1e-6 {
		return none, rep, fmt.Errorf("clip %s: the legs have no length", o.Kind)
	}
	rep.LegLength = r6(S)

	var arms []gaitArm
	for _, side := range []string{"Left", "Right"} {
		up, ok := idx[side+"UpperArm"]
		if !ok {
			continue
		}
		a := gaitArm{side: 1, upper: up, lower: -1, hang: math3d.QuatIdentity()}
		if side == "Right" {
			a.side = -1
		}
		aim := -1
		if j, ok := idx[side+"LowerArm"]; ok {
			a.lower, aim = j, j
		} else if j, ok := idx[side+"Hand"]; ok {
			aim = j
		}
		if aim >= 0 {
			dir := rp.restG[aim].Pos.Sub(rp.restG[up].Pos)
			tilt := 8 * math.Pi / 180
			hang := math3d.Vec3{X: float32(a.side * math.Sin(tilt)), Y: float32(-math.Cos(tilt))}
			// A T-pose arm, more than 55 degrees out from hanging, is first brought down to hang at the side; an A-pose arm keeps its rest angle, which suits the body it was modelled beside.
			if dir.LenSq() > 1e-12 && float64(dir.Norm().Dot(hang)) < math.Cos(55*math.Pi/180) {
				a.hang = quatFromTo(dir, hang)
			}
		}
		arms = append(arms, a)
	}

	p := gaitDefaults(o.Kind, S)
	if p == nil {
		return none, rep, fmt.Errorf("clip: unknown gait %q (want walk, run or idle)", o.Kind)
	}
	fps := float64(o.FPS)
	var total float64
	if o.Kind == GaitIdle {
		if o.Duration > 0 {
			p.duration = o.Duration
		}
		if o.Sway > 0 {
			p.sway = o.Sway
		}
		frames := max(2, int(math.Round(p.duration*fps)))
		p.duration = float64(frames) / fps
		total = p.duration
		rep.Sway = r6(p.sway)
	} else {
		for _, v := range []*struct {
			dst *float64
			val float64
		}{{&p.stride, o.Stride}, {&p.cadence, o.Cadence}, {&p.stepH, o.StepHeight}, {&p.bounce, o.Bounce}} {
			if v.val > 0 {
				*v.dst = v.val
			}
		}
		if o.ArmSwing > 0 {
			p.arm = o.ArmSwing * math.Pi / 180
		}
		frames := max(4, int(math.Round(120/p.cadence*fps)))
		p.duration = float64(frames) / fps
		p.cadence = 120 / p.duration
		total = p.duration * float64(o.Cycles)
		rep.Stride, rep.Cadence, rep.StepHeight, rep.Bounce = r6(p.stride), r6(p.cadence), r6(p.stepH), r6(p.bounce)
		rep.ArmSwing = r6(p.arm * 180 / math.Pi)
		if !o.InPlace {
			rep.Speed = r6(p.stride / p.duration)
		}
		rep.InPlace = o.InPlace
	}
	times := frameTimes(total, o.FPS)
	rep.Duration, rep.Frames = r6(total), len(times)

	g := &gaitPose{rp: rp, p: p, idx: idx, hips: hips, legs: legs, arms: arms, inPlace: o.InPlace, S: S}
	// The hips sit low enough that every foot placement is in reach: the deepest any frame needs sets the drop for all, so the bounce keeps its shape.
	for _, t := range times {
		local, targets, _ := g.body(t, 0)
		gl := rp.globals(local)
		for i, l := range legs {
			u := gl[l.upper].Pos
			d := targets[i].Sub(u)
			reach := l.length * p.reach
			dh := math.Hypot(float64(d.X), float64(d.Z))
			if dh >= reach {
				return none, rep, fmt.Errorf("clip %s: a foot lands %.3g m from its hip, beyond the leg's %.3g m reach; lower -stride", o.Kind, dh, reach)
			}
			if need := -float64(d.Y) - math.Sqrt(reach*reach-dh*dh); need > g.drop {
				g.drop = need
			}
		}
	}
	rep.HipDrop = r6(g.drop + p.kneeBend)

	clip := sampledClip{times: times}
	for _, t := range times {
		local, targets, down := g.body(t, g.drop)
		g.solveLegs(local, targets)
		gl := rp.globals(local)
		for i, l := range legs {
			if down[i] {
				rep.PlantError = max(rep.PlantError, float64(gl[l.foot].Pos.Sub(targets[i]).Len()))
			}
		}
		clip.frames = append(clip.frames, local)
	}
	rep.PlantError = r6(rep.PlantError)
	return rp.animation("", clip), rep, nil
}

// gaitDefaults returns the default shape of a gait for legs S metres long, nil for an unknown kind. Cadence scales with the square root of leg length, as walking speed does across body sizes, from a person's 110 steps a minute walking and 165 running on 0.9 m legs.
func gaitDefaults(kind string, S float64) *gaitParams {
	deg := math.Pi / 180
	froude := math.Sqrt(0.9 / S)
	switch kind {
	case GaitWalk:
		return &gaitParams{duty: 0.6, reach: 0.985, stride: 1.3 * S, cadence: 110 * froude, stepH: 0.08 * S, bounce: 0.02 * S,
			arm: 18 * deg, elbow: 10 * deg, elbowSwing: 12 * deg, yaw: 5 * deg, roll: 3 * deg, lean: 3 * deg, lateral: 0.02 * S}
	case GaitRun:
		return &gaitParams{duty: 0.38, reach: 0.97, stride: 1.9 * S, cadence: 165 * froude, stepH: 0.22 * S, bounce: 0.04 * S,
			arm: 32 * deg, elbow: 80 * deg, elbowSwing: 10 * deg, yaw: 8 * deg, roll: 3 * deg, lean: 10 * deg, run: true}
	case GaitIdle:
		return &gaitParams{idle: true, reach: 0.99, duration: 4, sway: 0.015 * S, breath: 1.5 * deg, roll: 1.5 * deg, elbow: 8 * deg, kneeBend: 0.02 * S}
	}
	return nil
}

// gaitPose poses a rig for a gait at a time.
type gaitPose struct {
	rp      *rigPose
	p       *gaitParams
	idx     map[string]int
	hips    int
	legs    [2]gaitLeg
	arms    []gaitArm
	inPlace bool
	S       float64
	// drop is how far below its rest height, past the idle's knee bend, the hips are lowered so every foot placement is in reach.
	drop float64
}

// smoothCycle eases s in [0, 1] from 0 to 1 with zero speed at both ends.
func smoothCycle(s float64) float64 { return s - math.Sin(2*math.Pi*s)/(2*math.Pi) }

// frac returns x's fractional part in [0, 1).
func frac(x float64) float64 { return x - math.Floor(x) }

// body returns the local transforms of the pose at t with the hips drop metres lower and the legs still at rest, each foot's ankle target in model space, and whether each foot is down.
func (g *gaitPose) body(t, drop float64) ([]math3d.Transform, [2]math3d.Vec3, [2]bool) {
	p, S := g.p, g.S
	var targets [2]math3d.Vec3
	var down [2]bool
	var hipsPos math3d.Vec3
	var hipsRot, spine, chest, neck, head math3d.Quat
	var armRot func(a gaitArm) math3d.Quat
	var elbowOf func(a gaitArm) float64
	hips0 := g.rp.restG[g.hips].Pos
	if p.idle {
		// Idle: weight shifts side to side once and the chest rises with two breaths.
		tau := t / p.duration
		breath := (1 - math.Cos(4*math.Pi*tau)) / 2
		shift := math.Sin(2 * math.Pi * tau)
		hipsPos = hips0.Add(math3d.Vec3{X: float32(p.sway * shift), Y: float32(-p.kneeBend - drop - 0.003*S*breath)})
		hipsRot = rotZ(p.roll * shift)
		spine = rotX(-0.4 * p.breath * breath).Mul(rotZ(-0.5 * p.roll * shift))
		chest = rotX(-p.breath * breath)
		neck = rotX(0.3 * p.breath * breath)
		head = rotY(3 * math.Pi / 180 * math.Sin(2*math.Pi*tau+0.6))
		for i, l := range g.legs {
			targets[i], down[i] = l.ankle, true
		}
		armRot = func(a gaitArm) math3d.Quat {
			return rotZ(a.side * (2 + 1.5*breath) * math.Pi / 180)
		}
		elbowOf = func(gaitArm) float64 { return p.elbow }
	} else {
		T := p.duration
		v := p.stride / T
		phi := frac(t / T)
		for i, l := range g.legs {
			u := t/T + l.phaseOffset
			k := math.Floor(u)
			ph := u - k
			plant := (k-l.phaseOffset)*p.stride + p.duty*p.stride/2
			z, y := plant, 0.0
			if ph >= p.duty {
				s := (ph - p.duty) / (1 - p.duty)
				z = plant + p.stride*smoothCycle(s)
				y = p.stepH * (1 - math.Cos(2*math.Pi*s)) / 2
			} else {
				down[i] = true
			}
			if g.inPlace {
				z -= v * t
			}
			targets[i] = l.ankle.Add(math3d.Vec3{Y: float32(y), Z: float32(z)})
		}
		// The hips are highest over the planted foot when walking and lowest when running, twice a cycle.
		mid := math.Cos(4 * math.Pi * (phi - p.duty/2))
		if p.run {
			mid = -mid
		}
		side := math.Cos(2 * math.Pi * (phi - p.duty/2))
		travel := v * t
		if g.inPlace {
			travel = 0
		}
		hipsPos = hips0.Add(math3d.Vec3{X: float32(p.lateral * side), Y: float32(p.bounce*mid - drop), Z: float32(travel)})
		// The pelvis turns its left side forward as the left foot lands and rises on the side of the planted foot; the chest counters the turn.
		yaw := -p.yaw * math.Cos(2*math.Pi*phi)
		hipsRot = rotY(yaw).Mul(rotZ(p.roll * side))
		spine = rotY(0.3 * yaw).Mul(rotX(0.5 * p.lean))
		chest = rotY(-0.6 * yaw).Mul(rotX(p.lean))
		neck = rotY(-0.3 * yaw).Mul(rotX(0.4 * p.lean))
		head = math3d.QuatIdentity()
		// Each arm swings back as its own side's foot lands, forward as the other's does.
		armRot = func(a gaitArm) math3d.Quat {
			return rotX(a.side * p.arm * math.Cos(2*math.Pi*phi))
		}
		elbowOf = func(a gaitArm) float64 {
			fwd := -a.side * math.Cos(2*math.Pi*phi)
			return p.elbow + p.elbowSwing*max(0, fwd)
		}
	}

	type delta struct {
		q   math3d.Quat
		abs bool
	}
	set := map[int]delta{g.hips: {hipsRot, true}}
	for role, q := range map[string]math3d.Quat{"Spine": spine, "Chest": chest, "Neck": neck, "Head": head} {
		if j, ok := g.idx[role]; ok {
			set[j] = delta{q, true}
		}
	}
	for _, a := range g.arms {
		set[a.upper] = delta{armRot(a).Mul(a.hang), false}
		if a.lower >= 0 {
			set[a.lower] = delta{a.hang.Inverse().Mul(rotX(-elbowOf(a))).Mul(a.hang), false}
		}
	}
	rp := g.rp
	local := slices.Clone(rp.restLocal)
	gl := make([]math3d.Transform, len(local))
	for _, j := range rp.order {
		gp := rp.parentG(gl, j)
		if d, ok := set[j]; ok {
			q := d.q
			if !d.abs {
				// Relative to the parent's turn from its rest orientation.
				prest := math3d.QuatIdentity()
				if pj := rp.parents[j]; pj >= 0 {
					prest = rp.restG[pj].Rot
				}
				q = gp.Rot.Mul(prest.Inverse()).Mul(q)
			}
			local[j].Rot = gp.Rot.Inverse().Mul(q.Mul(rp.restG[j].Rot)).Norm()
		}
		if j == g.hips {
			local[j].Pos = gp.Inverse().TransformPoint(hipsPos)
		}
		gl[j] = gp.Mul(local[j])
	}
	return local, targets, down
}

// solveLegs turns each leg's upper and lower joints in local so its ankle reaches its target with the knee bending forward, and holds the foot at its rest orientation.
func (g *gaitPose) solveLegs(local []math3d.Transform, targets [2]math3d.Vec3) {
	rp := g.rp
	for i, l := range g.legs {
		gl := rp.globals(local)
		hipsRot := gl[g.hips].Rot.Mul(rp.restG[g.hips].Rot.Inverse())
		fwd := hipsRot.RotateVec3(math3d.Vec3{Z: 1})
		u, k, f := gl[l.upper].Pos, gl[l.lower].Pos, gl[l.foot].Pos
		pole := k.Add(fwd.Scale(float32(g.S)))
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, targets[i], pole)
		upperRot := rootRot.Mul(gl[l.upper].Rot).Norm()
		lowerRot := midRot.Mul(rootRot).Mul(gl[l.lower].Rot).Norm()
		local[l.upper].Rot = rp.parentG(gl, l.upper).Rot.Inverse().Mul(upperRot).Norm()
		gl = rp.globals(local)
		local[l.lower].Rot = rp.parentG(gl, l.lower).Rot.Inverse().Mul(lowerRot).Norm()
		gl = rp.globals(local)
		local[l.foot].Rot = rp.parentG(gl, l.foot).Rot.Inverse().Mul(rp.restG[l.foot].Rot).Norm()
	}
}

// r6 rounds x to six decimals for reports.
func r6(x float64) float64 { return math.Round(x*1e6) / 1e6 }
