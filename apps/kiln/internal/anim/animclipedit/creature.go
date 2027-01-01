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

// Creature body plans Creature animates, named as kiln rig -template names the skeletons it fits for them.
const (
	CreatureSerpent = "serpent"
	CreatureHexapod = "hexapod"
	CreatureSpider  = "spider"
	CreatureBird    = "bird"
	// CreatureLimbs is any other body: chains of bones of any number and name, such as an octopus's arms, a jellyfish's tentacles or a plant's stalks.
	CreatureLimbs = "limbs"
)

// Creature gaits. A serpent undulates; a hexapod walks in alternating tripods and a spider in alternating tetrapods, either in a slower metachronal wave; a bird flaps, glides or hops; each idles.
const (
	CreatureUndulate = "undulate"
	CreatureTripod   = "tripod"
	CreatureTetrapod = "tetrapod"
	CreatureWave     = "wave"
	CreatureFlap     = "flap"
	CreatureGlide    = "glide"
	CreatureHop      = "hop"
	CreatureIdle     = "idle"
	CreatureSway     = "sway"
)

// CreatureGaits lists the gaits Creature takes.
var CreatureGaits = []string{CreatureUndulate, CreatureTripod, CreatureTetrapod, CreatureWave, CreatureFlap, CreatureGlide, CreatureHop, CreatureIdle, CreatureSway}

// CreatureBodyGaits lists each body plan's gaits, the one an empty gait picks first.
var CreatureBodyGaits = map[string][]string{
	CreatureSerpent: {CreatureUndulate, CreatureIdle},
	CreatureHexapod: {CreatureTripod, CreatureWave, CreatureIdle},
	CreatureSpider:  {CreatureTetrapod, CreatureWave, CreatureIdle},
	CreatureBird:    {CreatureFlap, CreatureGlide, CreatureHop, CreatureIdle},
	CreatureLimbs:   {CreatureSway, CreatureIdle},
}

// creatureBodies lists the body plans in the order errors name them.
var creatureBodies = []string{CreatureBird, CreatureSerpent, CreatureHexapod, CreatureSpider}

// CreatureOptions configures Creature. A zero stride, travel speed, step height, bounce or duration takes the gait's default, scaled to the creature's size.
type CreatureOptions struct {
	// Gait is one of the body plan's CreatureBodyGaits; empty picks its first.
	Gait string
	// Map maps the roles of the custom profile kiln rig -map-out writes for a bird, serpent, hexapod or spider (its profile name) to the rig's bones; nil takes the rig's bone names as those roles.
	Map *anim3d.BoneMap
	// FPS is the key rate; a cycle or an idle is rounded to whole frames of it, so the clip loops on a frame.
	FPS int
	// Cycles is how many cycles a travelling gait's clip holds: wavelengths, steps of every leg, wingbeats or hops.
	Cycles int
	// Stride is the metres travelled per cycle (a serpent's wavelength), TravelSpeed the metres per second, StepHeight how high a swinging foot lifts (a hop's rise) and Bounce how far the body rises and falls either side of its mean.
	Stride, TravelSpeed, StepHeight, Bounce float64
	// InPlace keeps the root over the origin, for engines that move the creature themselves.
	InPlace bool
	// Duration is an idle's, sway's or glide's length in seconds.
	Duration float64
}

// CreatureReport is what Creature generated.
type CreatureReport struct {
	Body     string  `json:"body"`
	Gait     string  `json:"gait"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	// Size is what the defaults scale with: a serpent's body length, a hexapod's or spider's mean leg reach, a bird's wingspan, a limbs body's mean limb length.
	Size float64 `json:"size"`
	// Cycle is one cycle in seconds, Stride the metres travelled in it and Speed the travel in metres per second (also when InPlace, where the engine moves the creature at it).
	Cycle  float64 `json:"cycle,omitempty"`
	Stride float64 `json:"stride,omitempty"`
	Speed  float64 `json:"speed,omitempty"`
	// Duty is the share of a cycle each foot is down; Footfalls are when each lands, the first at phase 0.
	Duty       float64             `json:"duty,omitempty"`
	Footfalls  []QuadrupedFootfall `json:"footfalls,omitempty"`
	StepHeight float64             `json:"stepHeight,omitempty"`
	Bounce     float64             `json:"bounce,omitempty"`
	// Amplitude is how far a serpent's tail swings to either side of its path; Slip the farthest any spine joint strays sideways from the path its head traces.
	Amplitude float64 `json:"amplitude,omitempty"`
	Slip      float64 `json:"slip,omitempty"`
	// Frequency is a flap's wingbeats per second and Stroke the degrees each wing sweeps from the top of its stroke to the bottom.
	Frequency float64 `json:"frequency,omitempty"`
	Stroke    float64 `json:"stroke,omitempty"`
	InPlace   bool    `json:"inPlace,omitempty"`
	// HipDrop is how far the body sits below its rest height so every foot placement is in reach.
	HipDrop float64 `json:"hipDrop,omitempty"`
	// PlantError is the largest distance in metres between a planted foot and the point it is planted on; Clearance the least height a foot lifts over the middle half of its swing.
	PlantError float64             `json:"plantError"`
	Clearance  float64             `json:"clearance,omitempty"`
	Bones      []animcore.GaitBone `json:"bones"`
	// Unmapped lists the optional roles the rig has no bone for, which the clip leaves at rest.
	Unmapped []string `json:"unmapped,omitempty"`
	// Limbs is how many bone chains a limbs body moves.
	Limbs  int                  `json:"limbs,omitempty"`
	Events []animcore.GaitEvent `json:"events,omitempty"`
}

// creatureLeg is one leg: its IK joints, the joint it stands on, the rest geometry and when in the cycle it lands.
type creatureLeg struct {
	name               string
	upper, lower, foot int
	// contact is the rest model-space point the leg stands on: a bird's toe joint, else the foot joint, and reach how far the upper joint may be from the foot joint, short of the leg straightening.
	contact math3d.Vec3
	reach   float64
	// bend is the direction the middle joint bends at rest, in model space.
	bend  math3d.Vec3
	phase float64
}

type creaturePose struct {
	rp         *RigPose
	body, gait string
	joint      map[string]int
	root       int
	legs       []creatureLeg
	// fwd is the way the creature faces, left its left and side its right, all level; up is +Y.
	fwd, up, left, side math3d.Vec3
	size                float64
	T, stride, v        float64
	stepH, bounce, duty float64
	// waves is how many times the body bobs per cycle, lowest at phase low.
	waves, low float64
	inPlace    bool
	stepping   bool
	drop       float64
	// A serpent's chain runs from Spine1 at the neck to its tail joint, arc holding each joint's rest distance from the neck along it, restAng each bone's rest heading, length its body length; amp is its tail's swing and wavelength the path's.
	chain              []int
	arc, restAng       []float64
	length, amp, wavel float64
	// A bird flaps with its downstroke the share down of a wingbeat, its wings sweeping stroke radians in all, up above and the rest below their rest.
	down, strokeUp, strokeDown float64
}

// j returns the joint role names, or -1.
func (c *creaturePose) j(role string) int {
	if j, ok := c.joint[role]; ok {
		return j
	}
	return -1
}

func (c *creaturePose) Turn(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(c.up, float32(rad))
}

func (c *creaturePose) noseUp(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(c.side, float32(rad))
}

// roll turns about the facing axis, lifting the left side by rad radians.
func (c *creaturePose) roll(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(c.fwd, float32(rad))
}

// put sets joint j's delta in set when the rig has the joint.
func put(set map[int]quadDelta, j int, q math3d.Quat, abs bool) {
	if j >= 0 {
		set[j] = quadDelta{q, abs}
	}
}

// Creature generates a bird's, serpent's, hexapod's or spider's locomotion or idle clip on a rig fitted by kiln rig -template bird, serpent, hexapod or spider, its bones named as that template names them or mapped by its custom bone map profile. A serpent undulates: a wave travels down its spine as fast as it moves forward, so each point of the body follows the path the head traces, the swing growing toward the tail. A hexapod walks in alternating tripods (left front, right middle and left hind legs against the other three), a spider in alternating tetrapods, either in a metachronal wave from the hind legs forward instead; each foot is held by two-bone IK where it lands, the body bobbing over the stances. A bird flaps, its wings sweeping down spread and up folded with the primaries spread on the downstroke, glides with its wings held out and correcting, or hops on both feet. Speeds and strides default from the creature's size. A travelling clip's first key is its first footfall, wave crest or the top of the stroke, and its last key equals the first but for the root's travel of Cycles strides. Each landing marks a footstep event payloaded with its foot, each downstroke a wingbeat event. The rig faces +Z or the way its head is from its tail, and stands up along +Y.
func Creature(doc *gltf.Document, o CreatureOptions) (scenecore4.GLBNodeAnimation, CreatureReport, error) {
	an, rep, err := creatureClip(doc, o)
	if o.Stride > 0 {
		return an, rep, err
	}
	shortenStride(rep.Stride, err, func(stride float64) (float64, error) {
		o.Stride = stride
		an, rep, err = creatureClip(doc, o)
		return rep.HipDrop, err
	})
	return an, rep, err
}

// reachError is a planted foot out of its leg's reach; height is how high that leg's upper joint stands at rest.
type reachError struct {
	error
	height float64
}

// shortenStride runs clip with ever shorter strides, from the default stride that failed with err, until no foot lands out of reach and the body need not sink by more than a third of its height. It does nothing for any other error or none.
func shortenStride(stride float64, err error, clip func(stride float64) (drop float64, err error)) {
	var out reachError
	if !errors.As(err, &out) {
		return
	}
	for range 24 {
		stride *= 0.92
		if drop, err := clip(stride); err == nil && drop <= out.height/3 {
			return
		}
	}
}

func creatureClip(doc *gltf.Document, o CreatureOptions) (scenecore4.GLBNodeAnimation, CreatureReport, error) {
	var none scenecore4.GLBNodeAnimation
	rep := CreatureReport{Gait: o.Gait}
	if o.FPS <= 0 {
		return none, rep, errors.New("clip creature: fps must be positive")
	}
	if o.Cycles <= 0 {
		o.Cycles = 1
	}
	if o.Gait != "" && !slices.Contains(CreatureGaits, o.Gait) {
		return none, rep, fmt.Errorf("clip creature: unknown gait %q (want %s)", o.Gait, strings.Join(CreatureGaits, ", "))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip creature: %w", err)
	}
	if o.Map == nil && o.Gait == "" && IsQuadruped(rig) {
		return none, rep, errors.New("clip creature: the body plan is unknown: the rig is a quadruped, which clip quadruped animates; -gait sway moves its limbs one by one")
	}
	if o.Map == nil && (o.Gait == CreatureSway || CreatureBody(rig) == CreatureLimbs) {
		return limbsClip(rig, o)
	}
	c, err := newCreaturePose(rig, o.Map, &rep)
	if err != nil {
		return none, rep, err
	}
	gaits := CreatureBodyGaits[c.body]
	if o.Gait == "" {
		o.Gait = gaits[0]
	}
	if !slices.Contains(gaits, o.Gait) {
		return none, rep, fmt.Errorf("clip creature: a %s's gaits are %s, not %s", c.body, strings.Join(gaits, ", "), o.Gait)
	}
	c.gait, rep.Gait, c.inPlace = o.Gait, o.Gait, o.InPlace
	if err := c.legsFor(rig); err != nil {
		return none, rep, err
	}
	total, err := c.Time(o, &rep)
	if err != nil {
		return none, rep, err
	}
	times := animcore.FrameTimes(total, o.FPS)
	rep.Duration, rep.Frames, rep.Size = animcore.R6(total), len(times), animcore.R6(c.size)

	// The body sits low enough that every planted foot is in reach, as a quadruped's does.
	for _, t := range times {
		set, rootPos, feet := c.Pose(t)
		gl := c.rp.Globals(applyDeltas(c.rp, set, c.root, rootPos))
		for i, l := range c.legs {
			if !feet[i].down {
				continue
			}
			d := c.ankle(l, feet[i]).Sub(gl[l.upper].Pos)
			dy := float64(d.Dot(c.up))
			dh := math.Sqrt(max(0, float64(d.LenSq())-dy*dy))
			if dh >= l.reach {
				return none, rep, reachError{fmt.Errorf("clip creature %s: the %s foot lands %.3g m from its hip, beyond the leg's %.3g m reach; lower -stride or -travel-speed", c.gait, strings.ReplaceAll(l.name, "_", " "), dh, l.reach), float64(c.rp.RestG[l.upper].Pos.Sub(l.contact).Dot(c.up))}
			}
			c.drop = max(c.drop, -dy-math.Sqrt(l.reach*l.reach-dh*dh))
		}
	}
	rep.HipDrop = animcore.R6(c.drop)

	clip := animcore.SampledClip{Times: times}
	wasDown := make([]bool, len(c.legs))
	for i, l := range c.legs {
		wasDown[i] = !c.stepping || animcore.Frac(-l.phase-1e-9) < c.duty
	}
	clearance := math.Inf(1)
	lastBeat := -1.0
	for frame, t := range times {
		set, rootPos, feet := c.Pose(t)
		local := applyDeltas(c.rp, set, c.root, rootPos)
		c.SolveLegs(local, feet)
		gl := c.rp.Globals(local)
		for i, l := range c.legs {
			f := feet[i]
			if f.down && !wasDown[i] && frame < len(times)-1 {
				rep.Events = append(rep.Events, animcore.GaitEvent{Time: t, Name: "footstep", Payload: l.name})
			}
			wasDown[i] = f.down
			at := c.ankle(l, f)
			got := gl[l.foot].Pos
			if f.down {
				rep.PlantError = max(rep.PlantError, float64(got.Sub(at).Len()))
			} else if f.s > 0.25 && f.s < 0.75 {
				clearance = min(clearance, float64(got.Sub(c.ankle(l, quadFoot{contact: l.contact})).Dot(c.up)))
			}
		}
		if c.gait == CreatureFlap && frame < len(times)-1 {
			if beat := math.Floor(t/c.T + 1e-9); beat > lastBeat {
				rep.Events = append(rep.Events, animcore.GaitEvent{Time: t, Name: "wingbeat"})
				lastBeat = beat
			}
		}
		if c.gait == CreatureUndulate {
			rep.Slip = max(rep.Slip, c.slip(gl, t))
		}
		clip.Frames = append(clip.Frames, local)
	}
	rep.PlantError = animcore.R6(rep.PlantError)
	rep.Slip = animcore.R6(rep.Slip)
	if !math.IsInf(clearance, 1) {
		rep.Clearance = animcore.R6(clearance)
	}
	an := c.rp.Animation("", clip)
	for _, e := range rep.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: float32(e.Time), Name: e.Name, Payload: e.Payload})
	}
	return an, rep, nil
}

// creatureLegNames returns the names of a hexapod's (legs 6) or spider's (legs 8) legs from the front, left before right, as footstep payloads: left_1, right_1, left_2.
func creatureLegNames(legs int) []string {
	var out []string
	for k := 1; k <= legs/2; k++ {
		out = append(out, fmt.Sprintf("left_%d", k), fmt.Sprintf("right_%d", k))
	}
	return out
}

// creatureRoles returns the roles of body's skeleton: those a clip of any gait needs and the rest.
func creatureRoles(body string) (need, opt []string) {
	switch body {
	case CreatureSerpent:
		need = []string{"Spine1", "Spine2", "Spine3"}
		for k := 4; k <= 32; k++ {
			opt = append(opt, fmt.Sprintf("Spine%d", k))
		}
		return need, append(opt, "Tail", "Head", "Jaw")
	case CreatureHexapod, CreatureSpider:
		n := 6
		if body == CreatureSpider {
			n = 8
		}
		need = []string{"Thorax"}
		for k := 1; k <= n/2; k++ {
			for _, s := range []string{"Left", "Right"} {
				for _, b := range []string{"UpperLeg", "LowerLeg", "Foot"} {
					need = append(need, fmt.Sprintf("%s%d%s", s, k, b))
				}
			}
		}
		return need, []string{"Head", "Abdomen"}
	}
	opt = []string{"Spine", "Chest", "Neck1", "Neck2", "Neck3", "Head", "Tail", "TailFeather", "TailFeatherLeft", "TailFeatherRight"}
	for _, s := range []string{"Left", "Right"} {
		for _, b := range []string{"WingUpper", "WingLower", "WingHand", "WingPrimary1", "WingPrimary2", "UpperLeg", "LowerLeg", "Foot", "Toe"} {
			opt = append(opt, s+b)
		}
	}
	return []string{"Hips"}, opt
}

// newCreaturePose finds rig's body plan and maps its bones to the plan's roles.
func newCreaturePose(rig *anim3d.Rig, m *anim3d.BoneMap, rep *CreatureReport) (*creaturePose, error) {
	bone := func(role string) (string, bool) {
		if m != nil {
			b, ok := m.Bones[role]
			return b, ok
		}
		_, ok := rig.BoneIndex(role)
		return role, ok
	}
	var body string
	if m != nil {
		if !slices.Contains(creatureBodies, m.Profile) {
			return nil, fmt.Errorf("clip creature: the bone map's profile is %q; map the rig's bones with the bird, serpent, hexapod or spider profile kiln rig -map-out writes", m.Profile)
		}
		body = m.Profile
	} else {
		body = CreatureBody(rig)
	}
	rep.Body = body
	c := &creaturePose{rp: NewRigPose(rig), body: body, joint: map[string]int{}, up: math3d.Vec3{Y: 1}}
	need, opt := creatureRoles(body)
	var missing []string
	for _, role := range append(slices.Clone(need), opt...) {
		b, ok := bone(role)
		if !ok {
			if slices.Contains(need, role) {
				missing = append(missing, role)
			} else if !strings.HasPrefix(role, "Spine") || body != CreatureSerpent {
				rep.Unmapped = append(rep.Unmapped, role)
			}
			continue
		}
		j, ok := rig.BoneIndex(b)
		if !ok {
			return nil, fmt.Errorf("clip creature: bone map role %s names bone %q, which the rig does not have", role, b)
		}
		c.joint[role] = j
		rep.Bones = append(rep.Bones, animcore.GaitBone{Role: role, Bone: b})
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("clip creature: the %s rig maps no bone to %s, which kiln rig -template %s fits", body, strings.Join(missing, ", "), body)
	}
	restAt := func(role string) math3d.Vec3 { return c.rp.RestG[c.j(role)].Pos }
	switch body {
	case CreatureSerpent:
		c.root = c.j("Spine1")
		for k := 1; c.j(fmt.Sprintf("Spine%d", k)) >= 0; k++ {
			c.chain = append(c.chain, c.j(fmt.Sprintf("Spine%d", k)))
		}
		if t := c.j("Tail"); t >= 0 {
			c.chain = append(c.chain, t)
		}
		for i := 1; i < len(c.chain); i++ {
			if c.rp.Parents[c.chain[i]] != c.chain[i-1] {
				return nil, fmt.Errorf("clip creature: the serpent's spine bones must each be the child of the one before, but %s is not", rig.BoneName(c.chain[i]))
			}
		}
		c.fwd = c.rp.RestG[c.chain[0]].Pos.Sub(c.rp.RestG[c.chain[len(c.chain)-1]].Pos)
	case CreatureHexapod, CreatureSpider:
		c.root = c.j("Thorax")
		n := 6
		if body == CreatureSpider {
			n = 8
		}
		front := restAt("Left1UpperLeg").Add(restAt("Right1UpperLeg"))
		hind := restAt(fmt.Sprintf("Left%dUpperLeg", n/2)).Add(restAt(fmt.Sprintf("Right%dUpperLeg", n/2)))
		c.fwd = front.Sub(hind)
	default:
		c.root = c.j("Hips")
		c.fwd = math3d.Vec3{Z: 1}
		for _, r := range []string{"Head", "Neck1", "Chest"} {
			if c.j(r) >= 0 {
				if d := restAt(r).Sub(restAt("Hips")); d.X*d.X+d.Z*d.Z > 1e-8 {
					c.fwd = d
					break
				}
			}
		}
	}
	c.fwd.Y = 0
	if c.fwd.LenSq() < 1e-12 {
		return nil, fmt.Errorf("clip creature: the %s's head end and tail end are at the same place seen from above, so which way it faces is unknown", body)
	}
	c.fwd = c.fwd.Norm()
	c.side = c.fwd.Cross(c.up)
	c.left = c.up.Cross(c.fwd)
	return c, nil
}

// legsFor sets up the legs the gait stands on: every leg of a hexapod or spider, a bird's two when it hops or idles.
func (c *creaturePose) legsFor(rig *anim3d.Rig) error {
	var names []string
	var prefixes []string
	switch c.body {
	case CreatureHexapod, CreatureSpider:
		n := 6
		if c.body == CreatureSpider {
			n = 8
		}
		names = creatureLegNames(n)
		for k := 1; k <= n/2; k++ {
			prefixes = append(prefixes, fmt.Sprintf("Left%d", k), fmt.Sprintf("Right%d", k))
		}
	case CreatureBird:
		if c.gait != CreatureHop && c.gait != CreatureIdle {
			return nil
		}
		ok := true
		for _, r := range []string{"LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"} {
			ok = ok && c.j(r) >= 0
		}
		if !ok {
			if c.gait == CreatureHop {
				return errors.New("clip creature hop: the bird needs both legs' UpperLeg, LowerLeg and Foot")
			}
			return nil
		}
		names, prefixes = []string{"left", "right"}, []string{"Left", "Right"}
	default:
		return nil
	}
	rp := c.rp
	for i, p := range prefixes {
		l := creatureLeg{name: names[i], upper: c.j(p + "UpperLeg"), lower: c.j(p + "LowerLeg"), foot: c.j(p + "Foot")}
		if !rig.IsDescendant(c.root, l.upper) || !rig.IsDescendant(l.upper, l.lower) || !rig.IsDescendant(l.lower, l.foot) {
			return fmt.Errorf("clip creature: the %s leg's bones must hang below %s in a chain, each below the one before", strings.ReplaceAll(l.name, "_", " "), rig.BoneName(c.root))
		}
		u, k, f := rp.RestG[l.upper].Pos, rp.RestG[l.lower].Pos, rp.RestG[l.foot].Pos
		l.contact = f
		if t := c.j(p + "Toe"); t >= 0 && rig.IsDescendant(l.foot, t) {
			l.contact = rp.RestG[t].Pos
		}
		l.reach = 0.985 * float64(k.Sub(u).Len()+f.Sub(k).Len())
		if l.reach <= 1e-6 {
			return fmt.Errorf("clip creature: the %s leg has no length", strings.ReplaceAll(l.name, "_", " "))
		}
		axis := f.Sub(u)
		if axis.LenSq() > 1e-12 {
			l.bend = k.Sub(u.Add(axis.Scale(k.Sub(u).Dot(axis) / axis.LenSq())))
		}
		if l.bend.LenSq() < 1e-10 {
			// A straight leg bends as the body plan's do: a bird's knee forward, an arthropod's up.
			l.bend = c.up
			if c.body == CreatureBird {
				l.bend = c.fwd
			}
		}
		l.bend = l.bend.Norm()
		c.legs = append(c.legs, l)
	}
	return nil
}

// time sets the gait's cycle, stride and speed from o and the creature's size, and returns the clip's length.
func (c *creaturePose) Time(o CreatureOptions, rep *CreatureReport) (float64, error) {
	const grav = 9.81
	fps := float64(o.FPS)
	rep.InPlace = o.InPlace
	idleLength := func() float64 {
		d := o.Duration
		if !(d > 0) {
			d = 4
		}
		c.T = float64(max(2, int(math.Round(d*fps)))) / fps
		return c.T
	}
	// cycle rounds a cycle of stride metres at v metres per second to whole frames, keeping a given travel speed or else the stride.
	cycle := func(stride, v float64) {
		if o.Stride > 0 {
			stride = o.Stride
		}
		if o.TravelSpeed > 0 {
			v = o.TravelSpeed
		}
		c.T = float64(max(4, int(math.Round(stride/v*fps)))) / fps
		if o.TravelSpeed > 0 {
			stride = v * c.T
		} else {
			v = stride / c.T
		}
		c.stride, c.v = stride, v
		rep.Cycle, rep.Stride, rep.Speed = animcore.R6(c.T), animcore.R6(stride), animcore.R6(v)
	}
	pick := func(set, def float64) float64 {
		if set > 0 {
			return set
		}
		return def
	}
	switch c.body {
	case CreatureSerpent:
		// The body length runs along the spine, the tail bone taken as long as the bone before it.
		c.arc = []float64{0}
		rest := func(i int) math3d.Vec3 { return c.rp.RestG[c.chain[i]].Pos }
		horiz := func(d math3d.Vec3) math3d.Vec3 { d.Y = 0; return d }
		for i := 1; i < len(c.chain); i++ {
			d := horiz(rest(i).Sub(rest(i - 1)))
			c.arc = append(c.arc, c.arc[i-1]+float64(d.Len()))
			c.restAng = append(c.restAng, math.Atan2(float64(d.Dot(c.left)), float64(d.Dot(c.fwd))))
		}
		n := len(c.arc)
		c.restAng = append(c.restAng, c.restAng[len(c.restAng)-1])
		c.length = c.arc[n-1] + c.arc[n-1] - c.arc[n-2]
		if c.length <= 1e-6 {
			return 0, errors.New("clip creature: the serpent's spine has no length")
		}
		c.size = c.length
		if c.gait == CreatureIdle {
			c.amp = 0.04 * c.length
			return idleLength(), nil
		}
		// About 1.7 waves along the body, at a speed growing with the square root of its length; the tail swings an eighth of a wavelength either side.
		cycle(0.6*c.length, 0.3*math.Sqrt(c.length))
		c.wavel = c.stride
		c.amp = 0.13 * c.wavel
		c.stepping = true
		rep.Amplitude = animcore.R6(c.amp)
		return c.T * float64(o.Cycles), nil
	case CreatureHexapod, CreatureSpider:
		var reach, horiz float64
		for _, l := range c.legs {
			reach += l.reach
			d := l.contact.Sub(c.rp.RestG[l.upper].Pos)
			d.Y = 0
			horiz += float64(d.Len())
		}
		reach /= float64(len(c.legs))
		horiz /= float64(len(c.legs))
		c.size = reach
		base := max(horiz, 0.5*reach)
		if c.gait == CreatureIdle {
			c.bounce = pick(o.Bounce, 0.008*reach)
			return idleLength(), nil
		}
		n := len(c.legs)
		phase := make([]float64, n)
		froude, share := 0.12, 0.8
		switch c.gait {
		case CreatureTripod, CreatureTetrapod:
			// Diagonal groups alternate: left 1, right 2, left 3 (and right 4) against the others.
			c.duty, c.waves = 0.55, 2
			if c.gait == CreatureTetrapod {
				c.duty, froude = 0.6, 0.1
			}
			for i := range phase {
				pair, right := i/2, i%2
				phase[i] = 0.5 * float64((pair+right)%2)
			}
		case CreatureWave:
			// Each side's legs step from the hind pair forward, one leg in the air at a time, the right side out of step with the left.
			m := n / 2
			offset := 0.5
			if m%2 == 0 {
				offset += 1 / float64(2*m)
			}
			c.duty, c.waves, froude, share = 1-1/float64(n), 1, 0.03, 0.5
			for i := range phase {
				pair, right := i/2, i%2
				phase[i] = animcore.Frac(float64(m-1-pair)/float64(m) + offset*float64(right))
			}
		}
		for i := range c.legs {
			c.legs[i].phase = phase[i]
		}
		cycle(share*base, math.Sqrt(froude*grav*base))
		c.stepH = pick(o.StepHeight, 0.25*reach)
		c.bounce = pick(o.Bounce, map[string]float64{CreatureTripod: 0.02, CreatureTetrapod: 0.015, CreatureWave: 0.005}[c.gait]*reach)
		c.low = c.duty / 2
		c.stepping = true
		rep.Duty, rep.StepHeight, rep.Bounce = c.duty, animcore.R6(c.stepH), animcore.R6(c.bounce)
		for i, l := range c.legs {
			rep.Footfalls = append(rep.Footfalls, QuadrupedFootfall{Foot: l.name, Phase: animcore.R6(phase[i])})
		}
		return c.T * float64(o.Cycles), nil
	}
	// A bird's size is its wingspan, measured between the joints nearest the wingtips, a quarter wider for the primaries beyond them.
	span := 0.0
	for _, r := range []string{"WingPrimary1", "WingHand", "WingLower"} {
		if l, rt := c.j("Left"+r), c.j("Right"+r); l >= 0 && rt >= 0 {
			span = 1.25 * float64(c.rp.RestG[l].Pos.Sub(c.rp.RestG[rt].Pos).Len())
			break
		}
	}
	wings := c.j("LeftWingUpper") >= 0 && c.j("RightWingUpper") >= 0
	if (c.gait == CreatureFlap || c.gait == CreatureGlide) && (!wings || span <= 1e-6) {
		return 0, fmt.Errorf("clip creature %s: the bird needs both wings' WingUpper and WingHand or WingLower, spread apart", c.gait)
	}
	var height float64
	for _, l := range c.legs {
		height += float64(c.rp.RestG[l.upper].Pos.Y - l.contact.Y)
	}
	if len(c.legs) > 0 {
		height /= float64(len(c.legs))
	}
	c.size = span
	if span <= 1e-6 {
		c.size = height
	}
	switch c.gait {
	case CreatureFlap:
		// Wingbeats slow with the wingspan as birds' do, about 6.5 a second at a pigeon's 0.65 m and 3 at an eagle's 2 m.
		f := 4.8 * math.Pow(span, -0.7)
		c.T = max(4, math.Round(fps/f)) / fps
		c.v = pick(o.TravelSpeed, 8*math.Sqrt(span))
		if o.Stride > 0 {
			c.v = o.Stride / c.T
		}
		c.stride = c.v * c.T
		c.down, c.strokeUp, c.strokeDown = 0.55, 50*math.Pi/180, 40*math.Pi/180
		c.bounce = pick(o.Bounce, 0.02*span)
		rep.Cycle, rep.Stride, rep.Speed = animcore.R6(c.T), animcore.R6(c.stride), animcore.R6(c.v)
		rep.Frequency, rep.Stroke, rep.Bounce = animcore.R6(1/c.T), 90, animcore.R6(c.bounce)
		return c.T * float64(o.Cycles), nil
	case CreatureGlide:
		c.v = pick(o.TravelSpeed, 8*math.Sqrt(span))
		c.bounce = pick(o.Bounce, 0.01*span)
		total := idleLength()
		rep.Speed = animcore.R6(c.v)
		return total, nil
	case CreatureHop:
		if height <= 1e-6 {
			return 0, errors.New("clip creature hop: the bird's hips do not stand above its feet")
		}
		cycle(0.8*height, math.Sqrt(0.3*grav*height))
		c.duty, c.waves = 0.5, 1
		c.stepH = pick(o.StepHeight, 0.3*height)
		c.bounce = pick(o.Bounce, 0.1*height)
		c.stepping = true
		rep.Duty, rep.StepHeight, rep.Bounce = c.duty, animcore.R6(c.stepH), animcore.R6(c.bounce)
		for _, l := range c.legs {
			rep.Footfalls = append(rep.Footfalls, QuadrupedFootfall{Foot: l.name})
		}
		return c.T * float64(o.Cycles), nil
	}
	c.bounce = pick(o.Bounce, 0.01*max(height, 0.05*span))
	return idleLength(), nil
}

// foot returns where leg l's foot is at t: down where it lands for the duty factor, then swinging a stride ahead, lifted at most stepH.
func (c *creaturePose) Foot(l creatureLeg, t float64) quadFoot {
	if !c.stepping {
		return quadFoot{contact: l.contact, down: true, s: -1}
	}
	u := t/c.T - l.phase + 1e-9
	k := math.Floor(u)
	ph := u - k
	along := (k + l.phase + c.duty/2) * c.stride
	if c.inPlace {
		along -= c.v * t
	}
	f := quadFoot{down: true, s: -1}
	lift := 0.0
	if ph >= c.duty {
		s := (ph - c.duty) / (1 - c.duty)
		f.down, f.s = false, s
		along += c.stride * animcore.SmoothCycle(s)
		lift = c.stepH * math.Sin(math.Pi*s)
	}
	f.contact = l.contact.Add(c.fwd.Scale(float32(along))).Add(c.up.Scale(float32(lift)))
	return f
}

// ankle is where leg l's foot joint goes for it to stand on f's contact, the foot keeping its rest orientation.
func (c *creaturePose) ankle(l creatureLeg, f quadFoot) math3d.Vec3 {
	return f.contact.Sub(l.contact.Sub(c.rp.RestG[l.foot].Pos))
}

// pose returns the joint turns and the root's place at t, and where each leg's foot is.
func (c *creaturePose) Pose(t float64) (map[int]quadDelta, math3d.Vec3, []quadFoot) {
	feet := make([]quadFoot, len(c.legs))
	for i, l := range c.legs {
		feet[i] = c.Foot(l, t)
	}
	set := map[int]quadDelta{}
	rootPos := c.rp.RestG[c.root].Pos
	travel := c.v * t
	if c.inPlace {
		travel = 0
	}
	deg := math.Pi / 180
	tau := t / c.T
	breath := (1 - math.Cos(4*math.Pi*tau)) / 2
	switch c.body {
	case CreatureSerpent:
		rootPos = c.serpent(set, t, travel)
	case CreatureHexapod, CreatureSpider:
		if c.gait == CreatureIdle {
			// Two breaths lower the body and pulse the abdomen, the body shifts side to side once and the head looks round.
			rootPos = rootPos.Add(c.left.Scale(float32(0.01 * c.size * math.Sin(2*math.Pi*tau)))).Add(c.up.Scale(float32(-c.bounce*breath - c.drop)))
			put(set, c.j("Abdomen"), c.noseUp(3*deg*breath), false)
			put(set, c.j("Head"), c.Turn(10*deg*math.Sin(2*math.Pi*tau)), false)
			break
		}
		phi := animcore.Frac(tau)
		wave := -math.Cos(2 * math.Pi * c.waves * (phi - c.low))
		// The body turns a little toward each stepping group and the abdomen swings against it, the head held to the way of travel.
		yaw := 2 * deg * math.Sin(2*math.Pi*phi)
		if c.gait == CreatureWave {
			yaw /= 2
		}
		rootPos = rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(c.bounce*wave - c.drop)))
		put(set, c.root, c.Turn(yaw), true)
		put(set, c.j("Abdomen"), c.Turn(-1.5*yaw).Mul(c.noseUp(2*deg*wave)), false)
		put(set, c.j("Head"), c.Turn(-yaw), false)
	default:
		rootPos = c.bird(set, t, travel, rootPos)
	}
	return set, rootPos, feet
}

// serpent turns the serpent's spine for t and returns where its root, at the neck, goes. Undulating, the neck at forward distance x along the path sits at amp(0)·sin(2πx/λ) to the side and every joint behind it on the same wave at its distance back along the body, its swing growing toward the tail, so each point of the body follows the path the head traces; idling, the front of the body sways and the head breathes and looks round.
func (c *creaturePose) serpent(set map[int]quadDelta, t, travel float64) math3d.Vec3 {
	deg := math.Pi / 180
	n := len(c.chain)
	// target holds each joint's place and, last, a point beyond the tail joint the tail bone points at, in metres forward and to the left of the rest neck.
	type pt struct{ x, y float64 }
	target := make([]pt, n+1)
	arcs := append(slices.Clone(c.arc), c.arc[n-1]+c.arc[n-1]-c.arc[n-2])
	var headYaw float64
	if c.gait == CreatureIdle {
		tau := t / c.T
		reach := 0.4 * c.length
		for i, s := range arcs {
			w := max(0, 1-s/reach)
			target[i] = pt{-s, c.amp * w * w * math.Sin(2*math.Pi*tau)}
		}
		headYaw = 10 * deg * math.Sin(2*math.Pi*tau+0.6)
	} else {
		kw := 2 * math.Pi / c.wavel
		xh := c.v * t
		x, acc := xh, 0.0
		dx := c.wavel / 512
		for i, s := range arcs {
			for acc < s {
				slope := c.serpentAmp(acc) * kw * math.Cos(kw*x)
				ds := dx * math.Sqrt(1+slope*slope)
				if acc+ds >= s {
					x -= dx * (s - acc) / ds
					acc = s
					break
				}
				acc += ds
				x -= dx
			}
			target[i] = pt{x - xh, c.serpentAmp(s) * math.Sin(kw*x)}
		}
		headYaw = 0.6 * math.Atan(c.serpentAmp(0)*kw*math.Cos(kw*xh))
	}
	// Each joint goes a bone's length from the one before toward its place, so the bones keep their lengths.
	at := target[0]
	for i := 1; i <= n; i++ {
		dx, dy := target[i].x-at.x, target[i].y-at.y
		ang := math.Atan2(dy, dx)
		put(set, c.chain[i-1], c.Turn(math.Remainder(ang-c.restAng[i-1], 2*math.Pi)), true)
		if i < n {
			l := c.arc[i] - c.arc[i-1]
			at = pt{at.x + l*math.Cos(ang), at.y + l*math.Sin(ang)}
		}
	}
	breath := (1 - math.Cos(4*math.Pi*t/c.T)) / 2
	head := c.Turn(headYaw)
	if c.gait == CreatureIdle {
		head = head.Mul(c.noseUp(4 * deg * breath))
	}
	put(set, c.j("Head"), head, true)
	return c.rp.RestG[c.root].Pos.Add(c.fwd.Scale(float32(travel))).Add(c.left.Scale(float32(target[0].y)))
}

// serpentAmp is how far the body at s metres back from the neck swings to either side, from 70% of the tail's swing at the neck to all of it at the tail.
func (c *creaturePose) serpentAmp(s float64) float64 {
	return c.amp * (0.7 + 0.3*min(1, s/c.length))
}

// slip returns the farthest any serpent spine joint in gl at t is, sideways, from the path its neck traces, the wave y = amp(0)·sin(2πx/λ).
func (c *creaturePose) slip(gl []math3d.Transform, t float64) float64 {
	rest := c.rp.RestG[c.chain[0]].Pos
	kw := 2 * math.Pi / c.wavel
	a0 := c.serpentAmp(0)
	worst := 0.0
	for _, j := range c.chain[1:] {
		d := gl[j].Pos.Sub(rest)
		x, y := float64(d.Dot(c.fwd)), float64(d.Dot(c.left))
		if c.inPlace {
			x += c.v * t
		}
		best := math.Inf(1)
		for k := -64; k <= 64; k++ {
			cx := x + float64(k)*c.wavel/512
			best = min(best, math.Hypot(cx-x, a0*math.Sin(kw*cx)-y))
		}
		worst = max(worst, best)
	}
	return worst
}

// bird turns the bird's wings, tail, head and legs for t and returns where its hips go.
func (c *creaturePose) bird(set map[int]quadDelta, t, travel float64, rootPos math3d.Vec3) math3d.Vec3 {
	deg := math.Pi / 180
	tau := t / c.T
	phi := animcore.Frac(tau)
	sides := [2]struct {
		p string
		s float64
	}{{"Left", 1}, {"Right", -1}}
	tuck := func() {
		// The legs fold up and back under the body in flight.
		for _, sd := range sides {
			put(set, c.j(sd.p+"UpperLeg"), c.noseUp(30*deg), false)
			put(set, c.j(sd.p+"LowerLeg"), c.noseUp(-90*deg), false)
			put(set, c.j(sd.p+"Foot"), c.noseUp(-10*deg), false)
			put(set, c.j(sd.p+"Toe"), c.noseUp(50*deg), false)
		}
	}
	// wing poses one wing: raised by lift above its rest, its forearm and hand swept back by fold degrees and 1.3 times as far, the hand pitched leading edge down by pitch and the trailing primary spread back by spread.
	wing := func(p string, s, lift, fold, pitch, spread float64) {
		put(set, c.j(p+"WingUpper"), c.roll(s*lift), false)
		put(set, c.j(p+"WingLower"), c.Turn(s*fold), false)
		put(set, c.j(p+"WingHand"), c.Turn(s*1.3*fold).Mul(c.noseUp(-pitch)), false)
		put(set, c.j(p+"WingPrimary1"), c.Turn(-s*0.3*spread), false)
		put(set, c.j(p+"WingPrimary2"), c.Turn(s*spread), false)
	}
	fan := func(spread, pitch float64) {
		put(set, c.j("Tail"), c.noseUp(pitch), false)
		put(set, c.j("TailFeatherLeft"), c.Turn(-spread), false)
		put(set, c.j("TailFeatherRight"), c.Turn(spread), false)
	}
	// The head holds level whatever the body does, as a bird's does.
	put(set, c.j("Head"), math3d.QuatIdentity(), true)
	switch c.gait {
	case CreatureFlap:
		// The wings sweep down over the downstroke spread and pronated, then up folded and supinated; the body rises as they push down.
		var lift, fold, pitch float64
		if phi < c.down {
			u := animcore.Ease(phi / c.down)
			lift = c.strokeUp - (c.strokeUp+c.strokeDown)*u
			pitch = 8 * deg * math.Sin(math.Pi*phi/c.down)
		} else {
			s := (phi - c.down) / (1 - c.down)
			lift = -c.strokeDown + (c.strokeUp+c.strokeDown)*animcore.Ease(s)
			fold = math.Sin(math.Pi * s)
			pitch = -6 * deg * fold
		}
		for _, sd := range sides {
			wing(sd.p, sd.s, lift, 35*deg*fold, pitch, 15*deg*(1-fold))
		}
		fan(12*deg, 3*deg*math.Cos(2*math.Pi*phi))
		tuck()
		put(set, c.root, c.noseUp(2*deg*math.Cos(2*math.Pi*(phi-c.down))), true)
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(c.bounce * math.Cos(2*math.Pi*(phi-c.down)))))
	case CreatureGlide:
		// Wings held out with a little dihedral, the hands and tail trimming against a slow roll of the body.
		roll := 2 * deg * math.Sin(2*math.Pi*tau)
		for _, sd := range sides {
			wing(sd.p, sd.s, 4*deg+1.5*deg*math.Sin(4*math.Pi*tau), 0, 2*deg*math.Sin(6*math.Pi*tau+sd.s*0.8), 10*deg)
		}
		fan(15*deg, 2*deg*math.Sin(2*math.Pi*tau+1))
		put(set, c.j("Tail"), c.roll(-1.5*roll).Mul(c.noseUp(2*deg*math.Sin(2*math.Pi*tau+1))), false)
		tuck()
		put(set, c.root, c.roll(roll), true)
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(c.bounce * math.Sin(2*math.Pi*tau))))
	case CreatureHop:
		// Both feet push off together; the body crouches over the stance, flies a parabola and lands, the wings flicking open in the air.
		rise := 0.0
		if phi < c.duty {
			rise = -c.bounce * math.Sin(math.Pi*phi/c.duty)
		} else {
			u := (phi - c.duty) / (1 - c.duty)
			rise = 4 * c.stepH * u * (1 - u)
			for _, sd := range sides {
				wing(sd.p, sd.s, 12*deg*math.Sin(math.Pi*u), 0, 0, 0)
			}
		}
		put(set, c.root, c.noseUp(rise/c.stepH*4*deg), true)
		fan(8*deg*max(0, rise/c.stepH), 0)
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(rise - c.drop)))
	}
	// Idle: two breaths lift the chest and settle the wings, the head turns in quick glances and holds, and the tail flicks once.
	breath := (1 - math.Cos(4*math.Pi*tau)) / 2
	put(set, c.j("Chest"), c.noseUp(1.5*deg*breath), false)
	for _, sd := range sides {
		put(set, c.j(sd.p+"WingUpper"), c.roll(sd.s*1.5*deg*breath), false)
	}
	glances := []struct{ at, yaw float64 }{{0.2, 25}, {0.45, -20}, {0.7, 10}, {0.95, 0}}
	yaw, prev := 0.0, 0.0
	for _, g := range glances {
		yaw += (g.yaw - prev) * animcore.Ease(min(1, max(0, (phi-(g.at-0.05))/0.05)))
		prev = g.yaw
	}
	put(set, c.j("Head"), c.Turn(yaw*deg), true)
	flick := math.Exp(-math.Pow((phi-0.6)/0.03, 2))
	fan(6*deg*flick, 8*deg*flick)
	return rootPos.Add(c.up.Scale(float32(-c.bounce*breath - c.drop)))
}

// solveLegs turns each leg's upper and lower joints so its foot joint reaches the foot's target, bending the middle joint the way it bends at rest, and holds the foot at its rest orientation in model space.
func (c *creaturePose) SolveLegs(local []math3d.Transform, feet []quadFoot) {
	rp := c.rp
	for i, l := range c.legs {
		gl := rp.Globals(local)
		u, k, f := gl[l.upper].Pos, gl[l.lower].Pos, gl[l.foot].Pos
		parent := rp.Parents[l.upper]
		turn := gl[parent].Rot.Mul(rp.RestG[parent].Rot.Inverse())
		pole := k.Add(turn.RotateVec3(l.bend).Scale(float32(l.reach)))
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, c.ankle(l, feet[i]), pole)
		upperRot := rootRot.Mul(gl[l.upper].Rot).Norm()
		lowerRot := midRot.Mul(rootRot).Mul(gl[l.lower].Rot).Norm()
		local[l.upper].Rot = rp.ParentG(gl, l.upper).Rot.Inverse().Mul(upperRot).Norm()
		gl = rp.Globals(local)
		local[l.lower].Rot = rp.ParentG(gl, l.lower).Rot.Inverse().Mul(lowerRot).Norm()
		gl = rp.Globals(local)
		local[l.foot].Rot = rp.ParentG(gl, l.foot).Rot.Inverse().Mul(rp.RestG[l.foot].Rot).Norm()
	}
}
