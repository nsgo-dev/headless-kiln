package animcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Gait kinds Gait generates.
const (
	GaitWalk = "walk"
	GaitRun  = "run"
	GaitIdle = "idle"
	// GaitIdleAlt is a second idle loop, a look round with a weight shift each way.
	GaitIdleAlt = "idle_alt"
	// GaitAttack, GaitAttack1, GaitAttack2, GaitJump, GaitHit and GaitCast are one-shot actions: a melee swing (attack and attack1 are the same horizontal swing), an overhead chop, a crouch, takeoff, flight and landing, a reaction to a blow from the front or the -dir side, and a two-handed spell thrown forward.
	GaitAttack  = "attack"
	GaitAttack1 = "attack1"
	GaitAttack2 = "attack2"
	GaitJump    = "jump"
	GaitHit     = "hit"
	GaitCast    = "cast"
)

// GaitOptions configures Gait. A zero stride, cadence, step height, bounce, arm swing, foot roll, duration, sway, intensity, height or distance takes the kind's default, scaled to the rig's leg length.
type GaitOptions struct {
	// Kind is GaitWalk, GaitRun, GaitIdle, GaitIdleAlt or an action.
	Kind string
	// Map maps the humanoid roles to the rig's bone names; nil uses VRM 1.0 roles with name inference for missing joints.
	Map *anim3d.BoneMap
	// FPS is the key rate; a walk or run cycle and an idle are rounded to whole frames of it, so the clip loops on a frame.
	FPS int
	// Cycles is how many walk or run cycles (two steps each) the clip holds.
	Cycles int
	// Stride is the distance in metres one foot travels per cycle, Cadence the steps per minute, StepHeight how high in metres a swinging foot lifts, Bounce the hips' rise and fall in metres and ArmSwing the arms' swing either side of hanging, in degrees.
	Stride, Cadence, StepHeight, Bounce, ArmSwing float64
	// TravelSpeed targets metres per second before in-place removal. Zero preserves the authored stride.
	TravelSpeed float64
	// Ground returns the static terrain height at world X,Z for travelling walks and runs.
	Ground func(x, z float64) (float64, bool)
	// Stairs fits each plant to a level tread instead of a tangent plane.
	Stairs bool
	// Platform maps the support mesh's rest world space to its rigid pose at each key time in seconds.
	Platform func(seconds float64) (math3d.Transform, error)
	// InPlace keeps the hips over the origin, so the planted feet slide back instead of the body travelling forward.
	InPlace bool
	// FootRoll is the walk's or run's toe-off pitch in degrees: each foot strikes with its heel, rolls flat and peels off its toe. FlatFeet instead keeps each foot flat for its whole contact.
	FootRoll float64
	FlatFeet bool
	// Duration is an idle's or action's length in seconds; an idle holds two breaths and one side-to-side sway of Sway metres, held a moment on each leg.
	Duration, Sway float64
	// Intensity scales how far an attack or jump moves from standing, 1 by default.
	Intensity float64
	// Side is the arm an attack swings, or the foot a one-footed jump lands on first: "left" or "right" (the default, but for attack2's left).
	Side string
	// Weapon is what an attack or guard holds, auto, one-hand, two-hand, spear, dagger or unarmed: auto, or empty, takes what hangs from the hand, else a one-handed blade a game would attach. Style is how an attack strikes: slash, horizontal, backhand, overhead, thrust or combo, by default the one its kind and weapon suit.
	Weapon, Style string
	// Dir is the side the blow a hit, stagger or knockdown reacts to comes from, or for a getup the side the knockdown's blow came from: "front" (the default), "back", "left" or "right".
	Dir string
	// Land is how a jump lands: "both" feet together (the default), or "one", the Side foot first and the other a few frames later.
	Land string
	// Height is how far in metres a jump lifts the hips above where they leave the ground, and Distance how far forward it lands; InPlace jumps straight up.
	Height, Distance float64
	// ObstacleHeight and ObstacleDepth are a traversal's obstacle: how far its top is above the ground and how deep it is along +Z, in metres.
	ObstacleHeight, ObstacleDepth float64
	// Angle is how far in degrees a turn or pivot turns, toward the character's left when positive, in Steps steps (0: two a quarter turn).
	Angle float64
	Steps int
	// Stand is the standing pose a turn, start or stop leaves from or comes to rest in, GaitIdle (the default) or GaitIdleAlt, and Gait the walk or run a start, stop or pivot moves in, GaitWalk by default; both take the options above as Gait would generate them.
	Stand, Gait string
	// WaterHeight is how high in metres above the ground the surface of the water a swim or tread floats in is, and Stroke a swim's stroke, "freestyle" (the default) or "breaststroke".
	WaterHeight float64
	Stroke      string
	// Load is how heavy the box a carry holds, or the object a push or pull moves, is, from 0, weightless, to 1, as heavy as the body manages: it leans the body and shortens and slows the steps.
	Load float64
}

// GaitEvent is a clip event Gait marks, a footstep, an attack's hit, a cast's release and a jump's takeoff and landing, or one EditClip carries over.
type GaitEvent struct {
	Time    float64 `json:"time"`
	Name    string  `json:"name"`
	Payload string  `json:"payload,omitempty"`
}

// CarryReport is how a hand carries a weapon through a clip.
type CarryReport struct {
	// Hand is left or right, Weapon the kind of weapon and Held the node in the hand it was taken from.
	Hand   string `json:"hand"`
	Weapon string `json:"weapon"`
	Held   string `json:"held,omitempty"`
	// Pitch is how many degrees the blade points above level and Out how many it turns out to the hand's side.
	Pitch float64 `json:"pitch"`
	Out   float64 `json:"out"`
	// BodyGap and GroundGap are the least distances in metres from the blade to the body's skin, measured to capsules fitted round it, and to the ground.
	BodyGap   float64 `json:"bodyGap"`
	GroundGap float64 `json:"groundGap"`
}

// StrikeReport is how an attack or guard holds and moves its weapon.
type StrikeReport struct {
	// Weapon is the kind of weapon and Held the node in the hand it was taken from, empty for none; Style is the attack's.
	Weapon string `json:"weapon"`
	Held   string `json:"held,omitempty"`
	Style  string `json:"style,omitempty"`
	// Reach is how far in metres ahead of where the character stands the weapon's tip is at the first hit, Elbow the striking elbow's angle there in degrees, 180 straight, Lunge how far the front foot steps in, and TipSpeed the tip's highest speed in metres per second.
	Reach    float64 `json:"reach,omitempty"`
	Elbow    float64 `json:"elbow,omitempty"`
	Lunge    float64 `json:"lunge,omitempty"`
	TipSpeed float64 `json:"tipSpeed,omitempty"`
	// BodyGap and GroundGap are the least distances in metres from the blade to the body's skin, measured to capsules fitted round it, and to the ground.
	BodyGap   float64 `json:"bodyGap,omitempty"`
	GroundGap float64 `json:"groundGap,omitempty"`
	// EdgeOff is how many degrees a flat blade's edge is off the way it moves at the first hit, 0 leading squarely.
	EdgeOff float64 `json:"edgeOff,omitempty"`
	// Moments are the attack's phases in order.
	Moments []StrikeMoment `json:"moments,omitempty"`
}

// StrikeMoment is a named moment of an attack in seconds.
type StrikeMoment struct {
	Name string  `json:"name"`
	Time float64 `json:"time"`
}

// GaitBone is a humanoid role and the rig bone it drives.
type GaitBone struct {
	Role string `json:"role"`
	Bone string `json:"bone"`
}

// GaitReport is what Gait generated.
type GaitReport struct {
	// Face is what the eyes do by themselves.
	Face     *FaceReport `json:"face,omitempty"`
	Kind     string      `json:"kind"`
	Duration float64     `json:"duration"`
	Frames   int         `json:"frames"`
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
	// FootRoll and HeelStrike are the walk's or run's toe-off and heel-strike pitches in degrees, 0 with flat feet; Heel and Toe are how far in metres behind and ahead of the ankle the feet roll about their heels and toes.
	FootRoll   float64 `json:"footRoll,omitempty"`
	HeelStrike float64 `json:"heelStrike,omitempty"`
	Heel       float64 `json:"heel,omitempty"`
	Toe        float64 `json:"toe,omitempty"`
	// Side, Dir, Land, Intensity, Height, Distance and AirTime are the attack's, hit reaction's or jump's parameters after defaults; a jump's height and air time are those of the whole frames it spends off the ground, until its first foot lands.
	Side      string  `json:"side,omitempty"`
	Dir       string  `json:"dir,omitempty"`
	Land      string  `json:"land,omitempty"`
	Intensity float64 `json:"intensity,omitempty"`
	Height    float64 `json:"height,omitempty"`
	Distance  float64 `json:"distance,omitempty"`
	AirTime   float64 `json:"airTime,omitempty"`
	// Carry is how each hand that holds a weapon carries it through a clip that does not strike with it.
	Carry []CarryReport `json:"carry,omitempty"`
	// Strike is what an attack or guard planned.
	Strike *StrikeReport `json:"strike,omitempty"`
	// PushKnee is how straight a run's legs get while they push off, the less straight of the knees in degrees, 180 straight.
	PushKnee float64 `json:"pushKnee,omitempty"`
	// Stand, Gait, Angle and Steps are a transition's standing pose, gait, turn in degrees and steps after defaults; Distance is how far its hips' ground point travels, and Stride to Speed are the gait's.
	Stand string  `json:"stand,omitempty"`
	Gait  string  `json:"gait,omitempty"`
	Angle float64 `json:"angle,omitempty"`
	Steps int     `json:"steps,omitempty"`
	// ObstacleHeight, ObstacleDepth and ObstacleFront are a traversal's obstacle after defaults, a box across X whose near face is ObstacleFront metres ahead of the rig's origin; Variant is a mantle's, low or high; Rise is how far the hips end above where they start; HandError is the largest distance in metres between a hand holding the obstacle and the point it holds.
	ObstacleHeight float64 `json:"obstacleHeight,omitempty"`
	ObstacleDepth  float64 `json:"obstacleDepth,omitempty"`
	ObstacleFront  float64 `json:"obstacleFront,omitempty"`
	Variant        string  `json:"variant,omitempty"`
	Rise           float64 `json:"rise,omitempty"`
	HandError      float64 `json:"handError,omitempty"`
	// WaterHeight and Stroke are a swim's or tread's water surface above the ground and a swim's stroke after defaults; Load is a carry's, push's or pull's load.
	WaterHeight float64 `json:"waterHeight,omitempty"`
	Stroke      string  `json:"stroke,omitempty"`
	Load        float64 `json:"load,omitempty"`
	// HipDrop is how far the hips sit below their rest height on average, so the legs reach every foot placement with the knees short of straight.
	HipDrop float64 `json:"hipDrop"`
	// PlantError is the largest distance in metres between a planted foot's contact (its heel, ankle or toe as it rolls) and the point it is planted on, over every frame the foot is down.
	PlantError float64    `json:"plantError"`
	Bones      []GaitBone `json:"bones"`
	// Unmapped lists the humanoid roles the rig has no bone for, which the clip leaves out.
	Unmapped []string `json:"unmapped,omitempty"`
	// Events are the clip events written with the clip, each on a frame.
	Events []GaitEvent `json:"events,omitempty"`
}

// gaitRoles are the roles every gait needs: the hips carry the body and the legs plant the feet.
var GaitRoles = []string{"Hips", "LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"}

// gaitParams are a walk's or run's shape: duty is the share of a cycle a foot is down, reach the share of the leg's length the knee may straighten to, and the angles are in radians.
type GaitParams struct {
	Duty, Reach                    float64 `json:"-" yaml:"-" xml:"-"`
	Stride, Cadence, StepH, Bounce float64 `json:"-" yaml:"-" xml:"-"`
	Arm, Elbow, ElbowSwing         float64 `json:"-" yaml:"-" xml:"-"`
	Yaw, Roll, Lean, Lateral       float64
	Run, Idle                      bool    `json:"-" yaml:"-" xml:"-"`
	Breath, Sway, Duration         float64 `json:"-" yaml:"-" xml:"-"`
	// foot is the foot roll of a walk or run, nil with flat feet.
	Foot *footRoll `json:"-" yaml:"-" xml:"-"`
	// Shape is the per-moment shape of a walk's or run's legs, hips and arms; nil carries the hips on one cosine at the height the longest reach leaves them.
	Shape *GaitShape `json:"-" yaml:"-" xml:"-"`
}

// GaitShape shapes a walk or run moment by moment, so the legs straighten where a person's do instead of sitting in one crouch: angles are in radians and lengths in leg lengths.
type GaitShape struct {
	// Extend is the share of the leg's length from hip to ankle over a contact, as (share of the contact, share of the length) keys; a run takes its first as the landing and its last as the push-off.
	Extend [][2]float64
	// Smooth is how far either side of a moment, as a share of the cycle, a walk's hips look ahead for the lowest height they must pass through.
	Smooth float64
	// Knee is how far the swinging knee bends at KneeAt of the swing, KneeOut when it has straightened to land, and Thigh how far forward the thigh is raised at ThighAt.
	Knee, KneeAt, KneeOut, Thigh, ThighAt float64
	// HipsPitch tips the pelvis forward, HipsAhead carries the hips ahead of midway through each contact, and Track is how far out from the body's middle the feet land, as a share of where they stand.
	HipsPitch, HipsAhead, Track float64
	// ArmLead is how much of the cycle the arms lead the legs, ArmForward the middle of their swing ahead of hanging, ArmOut how far they are held out from the body and ArmIn how far they turn in across it at the front of the swing.
	ArmLead, ArmForward, ArmOut, ArmIn float64
}

// footRoll shapes a walk's or run's foot roll: the foot lands pitched heel radians toe up and rolls flat about its heel over the first heelEnd of its contact, then from toeStart of it peels its heel up about its toe to toe radians at toe-off. In the swing the foot's lift peaks at liftPeak of it, early, as the heel kicks up behind, so the knee is low again by the time the leg reaches forward.
type footRoll struct {
	Heel, Toe         float64 `json:"-" yaml:"-" xml:"-"`
	HeelEnd, ToeStart float64
	LiftPeak          float64 `json:"-" yaml:"-" xml:"-"`
	// MaxLift is how far, in leg lengths, the roll may lift the heel at toe-off; 0 is MaxRollLift.
	MaxLift float64 `json:"-" yaml:"-" xml:"-"`
}

// maxRollLift is how far, in leg lengths, a foot roll may lift the heel at toe-off or the toe tip at heel strike: about a person's.
const MaxRollLift = 0.12

// gaitLeg is one leg's joints and rest geometry.
type GaitLeg struct {
	Side         float64 `json:"-" yaml:"-" xml:"-"` // +1 left (+X), -1 right
	Upper, Lower int     `json:"-" yaml:"-" xml:"-"`
	Foot         int
	Length       float64     `json:"-" yaml:"-" xml:"-"`
	Ankle        math3d.Vec3 // rest model-space ankle
	PhaseOffset  float64     `json:"-" yaml:"-" xml:"-"`
	// sole is the foot's side view in rest model space, the lower convex hull of its skin from heel to toe tip; soleLocal is the same points in the foot joint's frame and soleY the lowest height of them, the ground the foot stands on.
	Sole, SoleLocal       []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	SoleY                 float32       `json:"-" yaml:"-" xml:"-"`
	LeftWidth, RightWidth float32       // Lateral spans from the ankle along +X and -X.
}

// rolled returns where the ankle is when the foot is moved by off from rest and pitched pitch radians toe up, standing on the point of its sole lowest at that pitch, with that point, which stays where the foot rolls onto it, in model space and in the foot joint's frame. Each point of the sole so touches down where it lands when the foot rolls flat, and the foot never dips below the ground.
func (l GaitLeg) Rolled(pitch float64, off math3d.Vec3) (ankle, contact, pivot math3d.Vec3) {
	c, s := 0, math.Sin(pitch)
	cs := math.Cos(pitch)
	for i, p := range l.Sole {
		if float64(p.Y)*cs+float64(p.Z)*s < float64(l.Sole[c].Y)*cs+float64(l.Sole[c].Z)*s {
			c = i
		}
	}
	at := l.Sole[c]
	contact = math3d.Vec3{X: at.X, Y: l.SoleY, Z: l.rolledTo(c)}.Add(off)
	return contact.Add(RotX(-pitch).RotateVec3(l.Ankle.Sub(at))), contact, l.SoleLocal[c]
}

// rolledTo is where along the ground point c of the sole comes down as the foot rolls onto it from standing flat: as far past the last point it stood on as the sole is long between them, so a sole curving up at its toe or heel does not slip.
func (l GaitLeg) rolledTo(c int) float32 {
	flat := 0
	for i, p := range l.Sole {
		if p.Y < l.Sole[flat].Y || p.Y == l.Sole[flat].Y && i <= c {
			flat = i
		}
	}
	z := float64(l.Sole[flat].Z)
	for flat < c {
		a, b := l.Sole[flat], l.Sole[flat+1]
		z += math.Hypot(float64(b.Y-a.Y), float64(b.Z-a.Z))
		flat++
	}
	for flat > c {
		a, b := l.Sole[flat], l.Sole[flat-1]
		z -= math.Hypot(float64(b.Y-a.Y), float64(b.Z-a.Z))
		flat--
	}
	return float32(z)
}

// heelZ and toeZ are how far behind and ahead of the ankle the sole reaches.
func (l GaitLeg) HeelZ() float64 { return float64(l.Ankle.Z - l.Sole[0].Z) }

func (l GaitLeg) ToeZ() float64 { return float64(l.Sole[len(l.Sole)-1].Z - l.Ankle.Z) }

// gaitArm is one arm's joints and the rest correction that hangs it.
type GaitArm struct {
	Shoulder     int     `json:"-" yaml:"-" xml:"-"`
	Side         float64 `json:"-" yaml:"-" xml:"-"`
	Upper, Lower int     `json:"-" yaml:"-" xml:"-"` // lower is -1 when the rig has no LowerArm
	Hand         int     `json:"-" yaml:"-" xml:"-"` // -1 when the rig has no Hand
	// length is the rest distance from the upper arm's joint through the elbow to the hand's, 0 without a lower arm and hand.
	Length float64     `json:"-" yaml:"-" xml:"-"`
	Hang   math3d.Quat `json:"-" yaml:"-" xml:"-"`
	// Fore turns the forearm from its rest bend at the elbow while the arm hangs, in the hanging arm's frame.
	Fore math3d.Quat `json:"-" yaml:"-" xml:"-"`
}

// walkFastest is the most steps a minute a walk takes by default, a brisk person's: two a second.
const walkFastest = 120

// GaitDefaults returns the default shape of a gait for legs S metres long, nil for an unknown kind. Cadence scales with the square root of leg length, as walking speed does across body sizes, from a person's 110 steps a minute walking and 165 running on 0.9 m legs, but a walk takes walkFastest at most: a figure with short legs under a big body, true to that scale, scurries.
func GaitDefaults(kind string, S float64) *GaitParams {
	deg := math.Pi / 180
	froude := math.Sqrt(0.9 / S)
	switch kind {
	case GaitWalk:
		return &GaitParams{Duty: 0.6, Reach: 0.998, Stride: 1.4 * S, Cadence: min(110*froude, walkFastest), StepH: 0.08 * S, Bounce: 0.02 * S,
			Arm: 20 * deg, Elbow: 14 * deg, ElbowSwing: 16 * deg, Yaw: 6 * deg, Roll: 4 * deg, Lean: 2 * deg, Lateral: 0.025 * S,
			Foot: &footRoll{Heel: 16 * deg, Toe: 45 * deg, HeelEnd: 0.16, ToeStart: 0.5, LiftPeak: 0.4, MaxLift: 0.17},
			Shape: &GaitShape{Extend: [][2]float64{{0, 0.996}, {0.22, 0.99}, {0.5, 0.995}, {0.75, 0.998}, {1, 0.998}}, Smooth: 0.05,
				Knee: 58 * deg, KneeAt: 0.36, KneeOut: 0.96, Thigh: 27 * deg, ThighAt: 0.78, Track: 0.7, ArmLead: 0.03, ArmForward: 6 * deg, ArmOut: 3 * deg, ArmIn: 6 * deg}}
	case GaitRun:
		return &GaitParams{Duty: 0.28, Reach: 0.998, Stride: 2.9 * S, Cadence: 165 * froude, StepH: 0.22 * S, Bounce: 0.04 * S,
			Arm: 42 * deg, Elbow: 88 * deg, ElbowSwing: 22 * deg, Yaw: 11 * deg, Roll: 4 * deg, Lean: 19 * deg, Lateral: 0.012 * S, Run: true,
			Foot: &footRoll{Heel: 7 * deg, Toe: 60 * deg, HeelEnd: 0.2, ToeStart: 0.35, LiftPeak: 0.4, MaxLift: 0.24},
			Shape: &GaitShape{Extend: [][2]float64{{0, 0.985}, {0.5, 0.92}, {1, 0.998}},
				Knee: 118 * deg, KneeAt: 0.42, KneeOut: 1, Thigh: 62 * deg, ThighAt: 0.7, HipsPitch: 10 * deg, HipsAhead: 0.05, Track: 0.45, ArmLead: 0.07, ArmForward: 0, ArmOut: 6 * deg, ArmIn: 14 * deg}}
	case GaitIdle:
		return &GaitParams{Idle: true, Reach: 0.998, Duration: 4, Sway: 0.03 * S, Breath: 1.5 * deg, Roll: 2.5 * deg, Elbow: 14 * deg}
	}
	return nil
}

// idleShift is where the idle's weight is at tau of its loop, from 1 over the left leg to -1 over the right: it rests on the left leg, leans a little further onto it as it gathers itself, crosses quickly past the right leg and settles back onto it, then does the same the other way.
func IdleShift(tau float64) float64 {
	keys := [][2]float64{{0, 1}, {0.12, 1.12}, {0.25, -1.08}, {0.36, -1}, {0.5, -1}, {0.62, -1.12}, {0.75, 1.08}, {0.86, 1}, {1, 1}}
	tau -= math.Floor(tau)
	for i := 1; i < len(keys); i++ {
		if a, b := keys[i-1], keys[i]; tau <= b[0] {
			return a[1] + (b[1]-a[1])*Ease((tau-a[0])/(b[0]-a[0]))
		}
	}
	return 1
}

// footPose is where a foot is at a time: its ankle target and its pitch in radians toe up; while down, the point it is held on, and that point in the foot joint's frame, zero for the ankle.
type FootPose struct {
	Ankle         math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Pitch         float64     `json:"-" yaml:"-" xml:"-"`
	Incline, Bank float64     // Terrain rotation, applied after the foot's own roll.
	// yaw turns the foot about the vertical, toward the rig's left, after its roll and the terrain's.
	Yaw     float64 `json:"-" yaml:"-" xml:"-"`
	Down    bool
	Contact math3d.Vec3
	Pivot   math3d.Vec3 `json:"-" yaml:"-" xml:"-"`

	// Knee is the model-space direction the knee bends toward, the leg IK's pole; zero bends it toward the hips' forward, as standing.
	Knee math3d.Vec3 `json:"-" yaml:"-" xml:"-"`

	// KneeAt, when not zero, is the model-space point the knee bends toward, the leg IK's pole itself: a knee held on a contact a thigh's length from the hip and a shin's from the ankle lands on it exactly.
	KneeAt math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

// bodyPose is the pose of everything above the legs: the hips' model-space position and turn, the absolute turns of the spine to the head, each arm's turn and elbow bend, and what sets the detail layer. upperChest turns the UpperChest of a rig that has one, which otherwise follows the chest; the zero quaternion leaves it following the chest.
type BodyPose struct {
	HipsPos                                       math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	HipsRot, Spine, Chest, UpperChest, Neck, Head math3d.Quat `json:"-" yaml:"-" xml:"-"`
	ArmRot, ShoulderRot                           func(a GaitArm) math3d.Quat
	ElbowOf                                       func(a GaitArm) float64 `json:"-" yaml:"-" xml:"-"`
	Detail                                        func(d *DetailState)
	// Blade is the pitch and the turn out, in radians, of the weapon each hand carries, by hand index.
	Blade [2][2]float64 `json:"-" yaml:"-" xml:"-"`
}

// smoothCycle eases s in [0, 1] from 0 to 1 with zero speed at both ends.
func SmoothCycle(s float64) float64 { return s - math.Sin(2*math.Pi*s)/(2*math.Pi) }

// ease eases x in [0, 1] from 0 to 1 along a half cosine, with zero speed at both ends.
func Ease(x float64) float64 { return (1 - math.Cos(math.Pi*x)) / 2 }

// frac returns x's fractional part in [0, 1).
func Frac(x float64) float64 { return x - math.Floor(x) }

func (f FootPose) TerrainRotation() math3d.Quat {
	return RotX(-f.Incline).Mul(RotZ(f.Bank))
}

// r6 rounds x to six decimals for reports.
func R6(x float64) float64 { return math.Round(x*1e6) / 1e6 }
