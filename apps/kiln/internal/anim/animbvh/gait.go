package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// isAction reports whether kind is keyed by newAction rather than generated as a walk, run or idle.
func isAction(kind string) bool {
	switch kind {
	case animcore.GaitJump, animcore.GaitHit, animcore.GaitCast, animcore.GaitIdleAlt:
		return true
	}
	return isCombatAction(kind) || isAmbientAction(kind) || isHitReaction(kind) || isTraversal(kind) || isMoveCycle(kind) || isStrike(kind) || isPairRole(kind)
}

// Gait generates a walk, run or idle clip for a humanoid rig: the hips carry the body forward (or, InPlace, hold still) with a bounce, sway and pelvis turn, the spine counters the pelvis, the arms swing opposite the legs, and two-bone IK keeps each foot flat and fixed on its plant point for the whole of its contact, then lifts it in an arc to the next. The rig faces +Z with its left on +X and stands on Y = 0, as glTF characters do; the feet keep their rest height and orientation while down. With Ground, the hips and soles follow the surface and the clip need not loop. On level ground the cycle starts at the left foot's contact and loops: every key at the end equals the first, but for the hips' travel of Cycles strides. The result is one LINEAR animation keyed at FPS whose channels name the document's nodes.
func Gait(doc *gltf.Document, o animcore.GaitOptions) (scenecore4.GLBNodeAnimation, animcore.GaitReport, error) {
	if animcore.IsTransition(o.Kind) {
		return transitionClip(doc, o)
	}
	g, times, rep, err := PrepareGait(doc, o)
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, rep, err
	}
	// The left foot strikes on frame zero. During a walk the right foot is still finishing its preceding stance.
	return g.Sample(times, o, rep, o.Kind == animcore.GaitWalk || o.Kind == animcore.GaitRun || isHeldWalk(o.Kind), [2]bool{false, true})
}

// prepareGait sets up the pose of the gait o asks for on doc's rig, with the hips lowered so every foot placement is in reach, and returns it with the clip's key times and the report so far.
func PrepareGait(doc *gltf.Document, o animcore.GaitOptions) (*gaitPose, []float64, animcore.GaitReport, error) {
	rep := animcore.GaitReport{Kind: o.Kind}
	var none *gaitPose
	if o.Platform != nil && o.Ground == nil {
		return none, nil, rep, errors.New("clip: platform motion requires a support mesh")
	}
	if o.Ground != nil && (o.InPlace || (o.Kind != animcore.GaitWalk && o.Kind != animcore.GaitRun)) {
		return none, nil, rep, errors.New("clip: terrain requires a travelling walk or run")
	}
	if o.FPS <= 0 {
		return none, nil, rep, errors.New("clip: fps must be positive")
	}
	if o.Cycles <= 0 {
		o.Cycles = 1
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, nil, rep, fmt.Errorf("clip: %w", err)
	}
	m, err := animcore.BoneMap(doc, rig, o.Map, "rig")
	if err != nil {
		return none, nil, rep, err
	}
	idx := map[string]int{}
	for _, role := range anim3d.HumanoidBones {
		if b, ok := m.Bones[role]; ok {
			idx[role], _ = rig.BoneIndex(b)
			rep.Bones = append(rep.Bones, animcore.GaitBone{Role: role, Bone: b})
		} else {
			rep.Unmapped = append(rep.Unmapped, role)
		}
	}
	var missing []string
	for _, r := range animcore.GaitRoles {
		if _, ok := idx[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return none, nil, rep, fmt.Errorf("clip %s: the rig maps no bone to %s; a gait needs %s, so name them in a boneMap file passed with -map", o.Kind, strings.Join(missing, ", "), strings.Join(animcore.GaitRoles, ", "))
	}
	rp := animclipedit.NewRigPose(rig)
	hips := idx["Hips"]
	var legs [2]animcore.GaitLeg
	for i, side := range []string{"Left", "Right"} {
		l := animcore.GaitLeg{Side: 1 - 2*float64(i), Upper: idx[side+"UpperLeg"], Lower: idx[side+"LowerLeg"], Foot: idx[side+"Foot"], PhaseOffset: 0.5 * float64(i)}
		if !rig.IsDescendant(hips, l.Upper) || !rig.IsDescendant(l.Upper, l.Lower) || !rig.IsDescendant(l.Lower, l.Foot) {
			return none, nil, rep, fmt.Errorf("clip %s: %s, %s and %s must hang below Hips in a chain, each below the one before", o.Kind, m.Bones[side+"UpperLeg"], m.Bones[side+"LowerLeg"], m.Bones[side+"Foot"])
		}
		u, k, f := rp.RestG[l.Upper].Pos, rp.RestG[l.Lower].Pos, rp.RestG[l.Foot].Pos
		l.Length = float64(k.Sub(u).Len() + f.Sub(k).Len())
		l.Ankle = f
		legs[i] = l
	}
	S := (legs[0].Length + legs[1].Length) / 2
	if S <= 1e-6 {
		return none, nil, rep, fmt.Errorf("clip %s: the legs have no length", o.Kind)
	}
	if err := checkLegReach(rp, legs, m, o.Kind); err != nil {
		return none, nil, rep, err
	}
	rep.LegLength = animcore.R6(S)

	var arms []animcore.GaitArm
	for _, side := range []string{"Left", "Right"} {
		up, ok := idx[side+"UpperArm"]
		if !ok {
			continue
		}
		a := animcore.GaitArm{Side: 1, Upper: up, Shoulder: -1, Lower: -1, Hand: -1, Hang: math3d.QuatIdentity(), Fore: math3d.QuatIdentity()}
		if p := rp.Parents[up]; p >= 0 && rp.Rig.BoneName(p) == side+"Shoulder" {
			a.Shoulder = p
		}
		if side == "Right" {
			a.Side = -1
		}
		if j, ok := idx[side+"LowerArm"]; ok {
			a.Lower = j
		}
		if j, ok := idx[side+"Hand"]; ok && a.Lower >= 0 && rig.IsDescendant(a.Lower, j) {
			a.Hand = j
			a.Length = float64(rp.RestG[a.Lower].Pos.Sub(rp.RestG[up].Pos).Len() + rp.RestG[j].Pos.Sub(rp.RestG[a.Lower].Pos).Len())
		}
		arms = append(arms, a)
	}

	held := heldWeapons(doc, rp, arms)
	weapon := func(node, prim int) bool {
		for _, w := range held {
			if w != nil && w.carries(doc, node, prim) {
				return true
			}
		}
		return false
	}
	relaxArms(doc, rp, arms, S, o.Kind == GaitStand, weapon)
	if (o.Kind == GaitWave || o.Kind == GaitGuardSalute) && o.Side == "" && held[1] != nil && held[0] == nil && slices.ContainsFunc(arms, func(a animcore.GaitArm) bool { return a.Side > 0 }) {
		// The free hand waves or salutes.
		o.Side = "left"
	}
	for i := range legs {
		animclipedit.FootPivots(doc, rp, &legs[i], S)
	}
	var act *action
	step := stepLeg(S, legs)
	p := animcore.GaitDefaults(o.Kind, step)
	if p == nil && isAction(o.Kind) {
		act, p, err = newAction(o, S, arms, legs)
		if err != nil {
			return none, nil, rep, err
		}
		if isStrike(o.Kind) {
			p.Reach = 0.995
			if err := newStrike(act, o, doc, strikeRig{rp: rp, arms: arms, legs: legs}, S, math.Sqrt(S/0.9)); err != nil {
				return none, nil, rep, err
			}
		}
		if isTraversal(o.Kind) {
			if err := act.planTraversal(&gaitPose{rp: rp, legs: legs, arms: arms, S: S, hips: hips, Act: act}, o); err != nil {
				return none, nil, rep, err
			}
		}
		if isMoveCycle(o.Kind) {
			uc := -1
			if j, ok := rig.BoneIndex("UpperChest"); ok {
				uc = j
			}
			if err := act.planMove(&gaitPose{rp: rp, idx: idx, legs: legs, arms: arms, S: S, hips: hips, Act: act, det: animclipedit.NewDetail(doc, rp, arms), upperChest: uc}, o); err != nil {
				return none, nil, rep, err
			}
		}
	}
	if p == nil && isHeldWalk(o.Kind) {
		p = heldParams(o.Kind, S, o.Load)
	}
	if p == nil {
		return none, nil, rep, fmt.Errorf("clip: unknown gait %q (want walk, run, idle, idle_alt, stand, attack, attack1, attack2, guard, jump, hit, stagger, knockdown, getup, stun, cast, crouch, dodge, block, strafe_l, strafe_r, death, interact, climb, sit, wave, cheer, talk, sleep, patrol_look, guard_salute, pickup_ground, vault, mantle, ledge_hang, shimmy, swim, tread, crawl, prone, carry, push or pull)", o.Kind)
	}
	fps := float64(o.FPS)
	var total float64
	switch {
	case act != nil:
		total = act.quantize(fps)
		act.Report(&rep)
		rep.InPlace = o.InPlace && (o.Kind == animcore.GaitJump || o.Kind == GaitDodge || o.Kind == GaitStagger || o.Kind == GaitKnockdown || o.Kind == GaitStrafeL || o.Kind == GaitStrafeR || (act.Move != nil && o.Kind != GaitTread))
	case o.Kind == animcore.GaitIdle:
		if o.Duration > 0 {
			p.Duration = o.Duration
		}
		if o.Sway > 0 {
			p.Sway = o.Sway
		}
		frames := max(2, int(math.Round(p.Duration*fps)))
		p.Duration = float64(frames) / fps
		total = p.Duration
		rep.Sway = animcore.R6(p.Sway)
	default:
		p.Stride = min(p.Stride, robeStride(rp, rp.RestG[hips].Pos, float64(max(rp.RestG[legs[0].Lower].Pos.Y, rp.RestG[legs[1].Lower].Pos.Y))))
		for _, v := range []*struct {
			dst *float64
			val float64
		}{{&p.Stride, o.Stride}, {&p.Cadence, o.Cadence}, {&p.StepH, o.StepHeight}, {&p.Bounce, o.Bounce}} {
			if v.val > 0 {
				*v.dst = v.val
			}
		}
		if o.ArmSwing > 0 {
			p.Arm = o.ArmSwing * math.Pi / 180
		}
		if o.FlatFeet {
			p.Foot = nil
		} else if p.Foot != nil {
			if o.FootRoll > 0 {
				ratio := p.Foot.Heel / p.Foot.Toe
				p.Foot.Toe = o.FootRoll * math.Pi / 180
				p.Foot.Heel = ratio * p.Foot.Toe
			} else if o.Stairs {
				// A heel lifted further swings the shoe's upper into the riser ahead.
				toe := 30.0
				if p.Run {
					toe = 40
				}
				p.Foot.Toe = min(p.Foot.Toe, toe*math.Pi/180)
			}
			// A long foot rolled as far as a person's would lift the ankle, and so the knee, well past a stride's: the toe-off is held to lifting the heel, and the heel strike to lifting the toe tip, at most maxRollLift leg lengths.
			for _, l := range legs {
				toe, foot := l.ToeZ(), l.HeelZ()+l.ToeZ()
				lift := p.Foot.MaxLift
				if lift == 0 {
					lift = animcore.MaxRollLift
				}
				p.Foot.Toe = min(p.Foot.Toe, math.Asin(min(1, lift*step/toe)))
				p.Foot.Heel = min(p.Foot.Heel, math.Asin(min(1, animcore.MaxRollLift*step/foot)))
			}
			rep.HeelStrike = animcore.R6(p.Foot.Heel * 180 / math.Pi)
			rep.Heel, rep.Toe = animcore.R6(legs[0].HeelZ()), animcore.R6(legs[0].ToeZ())
		}
		if o.TravelSpeed > 0 && o.Cadence == 0 {
			// Prefer the rig's natural stride. At low speeds shorten the steps instead of stretching the cycle indefinitely.
			p.Cadence = max(p.Cadence/2, 120*o.TravelSpeed/p.Stride)
		}
		frames := max(4, int(math.Round(120/p.Cadence*fps)))
		if p.Run && o.Cadence == 0 {
			// Both feet land and leave on a frame, so the straight leg of each push-off is one the clip keys.
			frames = max(4, 2*int(math.Round(60/p.Cadence*fps)))
		}
		p.Duration = float64(frames) / fps
		p.Cadence = 120 / p.Duration
		if o.TravelSpeed > 0 {
			// Derive distance after frame quantisation so the planted foot cancels external root motion.
			p.Stride = o.TravelSpeed * p.Duration
			if p.Stride > 4*S || !(p.Stride > 0) {
				return none, nil, rep, fmt.Errorf("clip %s: -travel-speed requires a shorter stride; raise -cadence or lower -travel-speed", o.Kind)
			}
		}
		total = p.Duration * float64(o.Cycles)
		if p.Run && o.Stairs && p.Shape != nil {
			// A tread is climbed off a foot that stays on it longer, under the body.
			p.Duty, p.Shape.HipsAhead = max(p.Duty, 0.38), 0
		}
		if p.Run {
			p.Duty = min(0.45, max(1, math.Round(p.Duty*float64(frames)))/float64(frames))
		}
		rep.Stride, rep.Cadence = animcore.R6(p.Stride), animcore.R6(p.Cadence)
		rep.ArmSwing = animcore.R6(p.Arm * 180 / math.Pi)
		if !o.InPlace {
			rep.Speed = animcore.R6(p.Stride / p.Duration)
		}
		rep.InPlace = o.InPlace
		if isHeldWalk(o.Kind) {
			rep.Load = animcore.R6(o.Load)
			if o.Kind == GaitPull {
				// A pull steps backward, drawing the object after it.
				p.Stride = -p.Stride
			}
		}
	}
	times := animcore.FrameTimes(total, o.FPS)
	rep.Duration, rep.Frames = animcore.R6(total), len(times)

	g := &gaitPose{rp: rp, p: p, idx: idx, hips: hips, legs: legs, arms: arms, inPlace: o.InPlace, ground: o.Ground, S: S, Act: act, det: animclipedit.NewDetail(doc, rp, arms), upperChest: -1}
	if j, ok := rig.BoneIndex("UpperChest"); ok {
		g.upperChest = j
	}
	if isHeldWalk(o.Kind) {
		if g.held, err = newHeldWalk(g, o); err != nil {
			return none, nil, rep, err
		}
	}
	if act != nil && (o.Kind == GaitWave || o.Kind == GaitCheer || o.Kind == GaitGuardSalute) {
		act.gesture = planGesture(doc, g, act, held, weapon)
	}
	g.carries = newCarries(doc, rp, arms, held, o.Kind)
	closeFingers(doc, g, held)
	if o.Stairs {
		if o.Ground == nil {
			return none, nil, rep, errors.New("clip: stairs require a ground mesh")
		}
		if err := g.planStairs(o.Cycles); err != nil {
			return none, nil, rep, err
		}
	}
	if p.Shape != nil {
		if err := g.planShape(o); err != nil {
			return none, nil, rep, err
		}
	}
	if act == nil && !p.Idle {
		rep.StepHeight, rep.Bounce = animcore.R6(p.StepH), animcore.R6(p.Bounce)
		if g.shape != nil && g.stairs == nil {
			rep.StepHeight = animcore.R6(g.shape.lift)
		}
		if p.Foot != nil {
			rep.FootRoll = animcore.R6(p.Foot.Toe * 180 / math.Pi)
		}
	}
	// The hips sit low enough that every foot placement is in reach: the deepest any frame needs sets the drop for all, so the bounce keeps its shape. A traversal plans its hips to reach each held contact and lets the feet in the air tuck.
	maxDrop := math.Inf(1)
	if act != nil && act.strike != nil {
		act.strike.fitStance(g, times)
	}
	for _, t := range times {
		if act != nil && (act.Trav != nil || act.Move != nil) {
			break
		}
		local, feet, err := g.Body(t, 0)
		if err != nil {
			return none, nil, rep, err
		}
		gl := rp.Globals(local)
		for i, l := range legs {
			u := gl[l.Upper].Pos
			d := feet[i].Ankle.Sub(u)
			maxDrop = min(maxDrop, -float64(d.Y))
			reach := l.Length * p.Reach
			dh := math.Hypot(float64(d.X), float64(d.Z))
			if dh >= reach {
				hint := "lower -stride"
				if o.TravelSpeed > 0 {
					hint = "raise -cadence or lower -travel-speed"
				}
				return none, nil, rep, fmt.Errorf("clip %s: a foot lands %.3g m from its hip, beyond the leg's %.3g m reach; %s", o.Kind, dh, reach, hint)
			}
			if need := -float64(d.Y) - math.Sqrt(reach*reach-dh*dh); need > g.drop {
				g.drop = need
			}
		}
	}
	if o.Platform != nil && o.Ground == nil {
		return none, nil, rep, errors.New("clip: platform motion requires a support mesh")
	}
	if o.Ground != nil && g.drop >= maxDrop {
		return none, nil, rep, fmt.Errorf("clip %s: terrain would put an ankle above its hip; shorten the stride or choose a gentler route", o.Kind)
	}
	rep.HipDrop = animcore.R6(g.drop - g.shape.mean())
	if act == nil && p.Idle {
		low := 0.0
		for _, t := range times {
			b, _, err := g.Pose(t, g.drop)
			if err != nil {
				return none, nil, rep, err
			}
			low = max(low, float64(rp.RestG[g.hips].Pos.Y-b.HipsPos.Y))
		}
		rep.HipDrop = animcore.R6(low)
	}
	if act != nil && act.strike != nil {
		act.strike.plan(doc, act, g, times)
	}
	for _, c := range g.carries {
		c.plan(doc, g, times)
		rep.Carry = append(rep.Carry, c.rep)
	}
	return g, times, rep, nil
}

// minLegShare is the least share of a rig's standing height its legs may span for a gait: a human's legs are about half of it, a chibi's or a goblin's a third, and a rig fitted to a model without legs, such as a robot on treads, puts its hips, knees and ankles in the bottom few percent, where a walk would shuffle hundreds of steps a minute.
const minLegShare = 0.15

// checkLegReach fails when the legs of a rig span too little of its standing height, from the ankles to its highest joint, to walk on: the rig was fitted to a model whose legs it could not find.
func checkLegReach(rp *animclipedit.RigPose, legs [2]animcore.GaitLeg, m *anim3d.BoneMap, kind string) error {
	ground := min(legs[0].Ankle.Y, legs[1].Ankle.Y)
	top := ground
	for _, g := range rp.RestG {
		top = max(top, g.Pos.Y)
	}
	height := float64(top - ground)
	if height <= 1e-6 {
		return nil
	}
	share := (legs[0].Length + legs[1].Length) / 2 / height
	if share >= minLegShare {
		return nil
	}
	return fmt.Errorf("clip %s: the leg chains %s > %s > %s and %s > %s > %s span %.0f%% of the rig's %.3g m standing height, less than the %.0f%% a gait needs, so the rig found no legs on the model; if it has legs, rig it again with kiln rig -landmark placing crotch, hip.L, knee.L, ankle.L, hip.R, knee.R and ankle.R", kind,
		m.Bones["LeftUpperLeg"], m.Bones["LeftLowerLeg"], m.Bones["LeftFoot"], m.Bones["RightUpperLeg"], m.Bones["RightLowerLeg"], m.Bones["RightFoot"], 100*share, height, 100*minLegShare)
}

// sample poses g at times, keying the legs by IK, and returns the clip with rep completed; with footsteps it marks a footstep event as each foot lands, wasDown saying which feet are down before frame zero.
func (g *gaitPose) Sample(times []float64, o animcore.GaitOptions, rep animcore.GaitReport, footsteps bool, wasDown [2]bool) (scenecore4.GLBNodeAnimation, animcore.GaitReport, error) {
	var none scenecore4.GLBNodeAnimation
	rp, legs := g.rp, g.legs
	clip := animcore.SampledClip{Times: times}
	var states []animcore.DetailState
	var straight [2]float64
	for frame, t := range times {
		local, feet, err := g.Body(t, g.drop)
		if err != nil {
			return none, rep, err
		}
		g.SolveLegs(local, feet)
		g.det.Apply(local, g.state)
		for _, c := range g.carries {
			c.solve(g, local, g.blades[animcore.HandIndex(c.arm)])
		}
		if g.Act != nil && g.Act.Trav != nil {
			rep.HandError = max(rep.HandError, g.solveHands(local, t))
		}
		if g.Act != nil && g.Act.strike != nil {
			g.Act.strike.solve(g, local, t)
		}
		if g.Act != nil && g.Act.gesture != nil {
			g.Act.gesture.solve(g, local, t)
		}
		if g.Act != nil && g.Act.Move != nil {
			plant, hand := g.Act.Move.solve(g, local, t)
			rep.PlantError, rep.HandError = max(rep.PlantError, plant), max(rep.HandError, hand)
		}
		if g.held != nil {
			rep.HandError = max(rep.HandError, g.held.solve(g, local, t))
		}
		states = append(states, g.state)
		gl := rp.Globals(local)
		for i, l := range legs {
			if footsteps && feet[i].Down && !wasDown[i] && frame < len(times)-1 {
				rep.Events = append(rep.Events, animcore.GaitEvent{Time: t, Name: "footstep", Payload: [2]string{"left", "right"}[i]})
			}
			if feet[i].Down || wasDown[i] {
				straight[i] = max(straight[i], kneeAngle(gl, l))
			}
			wasDown[i] = feet[i].Down
			if !feet[i].Down {
				continue
			}
			at := gl[l.Foot].Pos
			if feet[i].Pivot != (math3d.Vec3{}) {
				at = gl[l.Foot].TransformPoint(feet[i].Pivot)
			}
			rep.PlantError = max(rep.PlantError, float64(at.Sub(feet[i].Contact).Len()))
		}
		if o.Platform != nil {
			delta, err := o.Platform(t)
			if err != nil {
				return none, rep, err
			}
			// Apply the same rigid change of basis to every rig root after IK, including any separate accessory roots.
			for j, parent := range rp.Parents {
				if parent < 0 {
					local[j] = delta.Mul(local[j])
				}
			}
		}
		clip.Frames = append(clip.Frames, local)
	}
	rep.PlantError, rep.HandError = animcore.R6(rep.PlantError), animcore.R6(rep.HandError)
	if o.Kind == animcore.GaitRun {
		rep.PushKnee = animcore.R6(min(straight[0], straight[1]))
	}
	an := rp.Animation("", clip)
	if ch := g.det.Weights(states); ch != nil {
		an.Channels = append(an.Channels, *ch)
	}
	for _, e := range rep.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: float32(e.Time), Name: e.Name, Payload: e.Payload})
	}
	return an, rep, nil
}

// kneeAngle is the angle in degrees between leg l's thigh and shin in the pose gl, 180 straight.
func kneeAngle(gl []math3d.Transform, l animcore.GaitLeg) float64 {
	hip, knee, foot := gl[l.Upper].Pos, gl[l.Lower].Pos, gl[l.Foot].Pos
	c := float64(knee.Sub(hip).Norm().Dot(foot.Sub(knee).Norm()))
	return 180 - math.Acos(min(1, max(-1, c)))*180/math.Pi
}

// gaitPose poses a rig for a gait at a time.
type gaitPose struct {
	rp      *animclipedit.RigPose
	p       *animcore.GaitParams
	idx     map[string]int
	hips    int
	legs    [2]animcore.GaitLeg
	arms    []animcore.GaitArm
	inPlace bool
	ground  func(x, z float64) (float64, bool)
	stairs  []stairPlant
	S       float64
	// act is the action being posed, nil for a walk, run or idle.
	Act *action `json:"-" yaml:"-" xml:"-"`
	// tr is the locomotion transition being posed, nil for anything else.
	tr *transition
	// held is the box a carry holds or the plane a push or pull leans on, nil for anything else.
	held *heldWalk
	// det is the detail layer, upperChest the UpperChest joint or -1, and state the detail of the pose body last returned.
	det        *animclipedit.Detail
	upperChest int
	state      animcore.DetailState
	// shape is the planned hip height and leg swing of a walk or run whose parameters have a Shape, nil without.
	shape *gaitShape
	// drop is how far below its rest height the hips are lowered so every foot placement is in reach.
	drop float64
	// carries are the weapons in the hands of a clip that does not strike with them, and blades where each points in the pose body last returned.
	carries []*carry
	blades  [2][2]float64
}

// body returns the local transforms of the pose at t with the hips drop metres lower and the legs still at rest, and where each foot is.
func (g *gaitPose) Body(t, drop float64) ([]math3d.Transform, [2]animcore.FootPose, error) {
	b, feet, err := g.Pose(t, drop)
	if err != nil {
		return nil, feet, err
	}
	for _, c := range g.carries {
		c.adjust(&b)
	}
	g.blades = b.Blade
	return g.Apply(b), feet, nil
}

// pose returns the body and feet of the pose at t with the hips drop metres lower.
func (g *gaitPose) Pose(t, drop float64) (animcore.BodyPose, [2]animcore.FootPose, error) {
	if g.tr != nil {
		b, feet := g.tr.Pose(t)
		return b, feet, nil
	}
	if g.Act != nil {
		b, feet := g.Act.Pose(g, t, drop)
		b.Blade = g.planned()
		return b, feet, nil
	}
	p, S := g.p, g.S
	var feet [2]animcore.FootPose
	var travelZ [2]float64
	var b animcore.BodyPose
	b.Blade = g.planned()
	hips0 := g.rp.RestG[g.hips].Pos
	if p.Idle {
		// Idle: weight shifts side to side once, settling on each leg for a moment, and the chest rises with two breaths, the upper chest most.
		tau := t / p.Duration
		breath := (1 - math.Cos(4*math.Pi*tau)) / 2
		shift := animcore.IdleShift(tau)
		b.HipsPos = hips0.Add(math3d.Vec3{X: float32(p.Sway * shift), Y: float32(-drop - 0.0015*S*breath)})
		b.HipsRot = animcore.RotZ(p.Roll * shift)
		b.HipsPos.Y += float32(g.standTall(b))
		b.Spine = animcore.RotX(-0.4 * p.Breath * breath).Mul(animcore.RotZ(-0.5 * p.Roll * shift))
		b.Chest = animcore.RotX(-p.Breath * breath)
		b.UpperChest = animcore.RotX(-1.8 * p.Breath * breath)
		b.Neck = animcore.RotX(0.3 * p.Breath * breath)
		// The head turns a little toward the leg the weight settles on, a beat after the hips.
		headYaw := 3 * math.Pi / 180 * animcore.IdleShift(tau-0.03)
		b.Head = animcore.RotY(headYaw)
		for i, l := range g.legs {
			feet[i] = animcore.FootPose{Ankle: l.Ankle, Down: true, Contact: l.Ankle}
		}
		b.ArmRot = func(a animcore.GaitArm) math3d.Quat {
			return animcore.RotZ(a.Side * (2 + 1.5*breath) * math.Pi / 180)
		}
		b.ElbowOf = func(animcore.GaitArm) float64 { return p.Elbow }
		D := p.Duration
		b.Detail = func(d *animcore.DetailState) {
			d.Hand = [2]float64{animcore.RelaxedCurl + 0.04*math.Sin(2*math.Pi*tau), animcore.RelaxedCurl + 0.04*math.Sin(2*math.Pi*tau+2)}
			// The eyes wander between a few points, blinking as the weight sets off across, and hold them against the head's turn.
			y, pt := animcore.GazeAt(t, []animcore.Fixation{{T: 0, Yaw: 0, Pitch: 0}, {T: 0.13 * D, Yaw: -4, Pitch: -1}, {T: 0.42 * D, Yaw: -1, Pitch: 0}, {T: 0.63 * D, Yaw: 3, Pitch: 1}, {T: 0.93 * D, Yaw: 0, Pitch: 0}})
			d.Yaw, d.Pitch = y-0.5*headYaw, pt
			if D >= 2 {
				d.Blink = animcore.BlinkAt(t, []float64{0.13*D - 0.02, 0.63*D - 0.02})
			}
		}
	} else {
		T := p.Duration
		v := p.Stride / T
		phi := animcore.Frac(t / T)
		for i, l := range g.legs {
			u := t/T + l.PhaseOffset
			k := math.Floor(u)
			ph := u - k
			plant := (k-l.PhaseOffset)*p.Stride + g.lead()
			travelZ[i] = plant
			if ph >= p.Duty {
				travelZ[i] += p.Stride * animcore.SmoothCycle((ph-p.Duty)/(1-p.Duty))
			}
			if g.shape != nil && g.stairs == nil && ph >= p.Duty {
				// The swinging foot hangs from the leg, posed once the hips are.
				continue
			}
			if p.Foot != nil {
				feet[i] = g.rollFoot(l, ph, plant, t)
				continue
			}
			z, y := travelZ[i], 0.0
			if ph >= p.Duty {
				s := (ph - p.Duty) / (1 - p.Duty)
				y = p.StepH * (1 - math.Cos(2*math.Pi*s)) / 2
			} else {
				feet[i].Down = true
			}
			if g.inPlace {
				z -= v * t
			}
			feet[i].Ankle = l.Ankle.Add(math3d.Vec3{X: g.track(l), Y: float32(y), Z: float32(z)})
			feet[i].Contact = feet[i].Ankle
		}
		// The hips are highest over the planted foot when walking and lowest when running, twice a cycle.
		mid := math.Cos(4 * math.Pi * (phi - p.Duty/2))
		if p.Run {
			mid = -mid
		}
		side := math.Cos(2 * math.Pi * (phi - p.Duty/2))
		travel := v * t
		if g.inPlace {
			travel = 0
		}
		b.HipsPos = hips0.Add(math3d.Vec3{X: float32(p.Lateral * side), Y: float32(p.Bounce*mid - drop), Z: float32(travel)})
		if g.shape != nil {
			b.HipsPos.Y = hips0.Y + float32(g.shape.at(phi)-drop)
		}
		// The pelvis turns its left side forward as the left foot lands and rises on the side of the planted foot; the chest counters the turn.
		yaw := -p.Yaw * math.Cos(2*math.Pi*phi)
		b.HipsRot = animcore.RotY(yaw).Mul(animcore.RotZ(p.Roll * side))
		b.Spine = animcore.RotY(0.3 * yaw).Mul(animcore.RotX(0.5 * p.Lean))
		b.Chest = animcore.RotY(-0.6 * yaw).Mul(animcore.RotX(p.Lean))
		b.Neck = animcore.RotY(-0.3 * yaw).Mul(animcore.RotX(0.4 * p.Lean))
		b.Head = math3d.QuatIdentity()
		// The upper chest counters the pelvis further and, a beat behind the hips, nods with each step's bounce.
		bob, drag, curl := 1.2*math.Pi/180, 0.35, animcore.RelaxedCurl
		if p.Run {
			bob, drag, curl = 2*math.Pi/180, 0.25, animcore.RelaxedCurl+0.5
		}
		b.UpperChest = animcore.RotY(-0.85 * yaw).Mul(animcore.RotX(p.Lean + bob*math.Cos(4*math.Pi*(phi-p.Duty/2)-0.8)))
		b.Detail = func(d *animcore.DetailState) {
			for _, a := range g.arms {
				i := 0
				if a.Side < 0 {
					i = 1
				}
				// The hands trail the arms' swing, reaching each end of it after the forearm.
				d.Wrist[i] = drag * a.Side * p.Arm * math.Sin(2*math.Pi*phi)
				d.Hand[i] = curl
			}
			if p.Run {
				d.Jaw = 2.5 * math.Pi / 180
			}
		}
		// Each arm swings back as its own side's foot lands, forward as the other's does.
		b.ArmRot = func(a animcore.GaitArm) math3d.Quat {
			return animcore.RotX(a.Side * p.Arm * math.Cos(2*math.Pi*phi))
		}
		b.ElbowOf = func(a animcore.GaitArm) float64 {
			fwd := -a.Side * math.Cos(2*math.Pi*phi)
			return p.Elbow + p.ElbowSwing*max(0, fwd)
		}
		if p.Shape != nil {
			g.shapeBody(&b, phi, yaw, side)
		}
		if g.held != nil {
			g.held.adjust(&b)
		}
		if g.shape != nil {
			g.swingLegs(t, b, &feet, &travelZ)
		}
		if g.stairs != nil {
			g.climb(t, &b, &feet)
		} else if g.ground != nil {
			if err := g.followTerrain(t, &b, &feet, travelZ); err != nil {
				return b, feet, err
			}
		}
	}
	return b, feet, nil
}

// planned is where each hand's weapon points through the clip.
func (g *gaitPose) planned() (blades [2][2]float64) {
	for _, c := range g.carries {
		blades[animcore.HandIndex(c.arm)] = c.blade
	}
	return blades
}

// followTerrain tilts the entire rolling pose about a fixed point under the resting ankle. Moving the reference with the rolling ankle instead would slide the planted heel and toe.
func (g *gaitPose) followTerrain(t float64, b *animcore.BodyPose, feet *[2]animcore.FootPose, travelZ [2]float64) error {
	height := func(x, z float64) (float64, error) {
		y, ok := g.ground(x, z)
		if !ok || math.IsNaN(y) || math.IsInf(y, 0) {
			return 0, fmt.Errorf("clip: no ground at x=%.4g z=%.4g at %.4g s", x, z, t)
		}
		return y, nil
	}
	y, err := height(float64(b.HipsPos.X), float64(b.HipsPos.Z))
	if err != nil {
		return err
	}
	b.HipsPos.Y += float32(y)
	for i, l := range g.legs {
		x, z := float64(l.Ankle.X), float64(l.Ankle.Z)+travelZ[i]
		back, front := max(0, l.HeelZ()), max(0, l.ToeZ())
		heel, err := height(x, z-back)
		if err != nil {
			return err
		}
		toe, err := height(x, z+front)
		if err != nil {
			return err
		}
		center, err := height(x, z)
		if err != nil {
			return err
		}
		grade := 0.0
		if back+front > 1e-6 {
			grade = (toe - heel) / (back + front)
		}
		left, err := height(x+float64(l.LeftWidth), z)
		if err != nil {
			return err
		}
		right, err := height(x-float64(l.RightWidth), z)
		if err != nil {
			return err
		}
		cross := (left - right) / (float64(l.LeftWidth) + float64(l.RightWidth))
		angle := math.Atan(grade)
		pivot := math3d.Vec3{X: l.Ankle.X, Y: l.SoleY, Z: float32(z)}
		at := pivot
		at.Y = float32(max(center, heel+grade*back, right+cross*float64(l.RightWidth)))
		// Rx(-incline) Rz(bank) maps +Y to the plane normal (-cross,1,-grade) while the foot's forward vector stays in the YZ plane.
		f := &feet[i]
		f.Incline = angle
		f.Bank = math.Atan(cross * math.Cos(angle))
		tilt := f.TerrainRotation()
		f.Ankle = at.Add(tilt.RotateVec3(f.Ankle.Sub(pivot)))
		if f.Down {
			f.Contact = at.Add(tilt.RotateVec3(f.Contact.Sub(pivot)))
		}
	}
	return nil
}

// rollFoot places a rolling foot at phase ph of its step, planted with its ankle plant metres ahead of rest while flat. Down, it rolls about its heel, stands flat, then rolls about its toe; in the swing it travels from its toe-off pose to its heel-strike pose on the next plant, lifting by the step height early in the swing.
func (g *gaitPose) rollFoot(l animcore.GaitLeg, ph, plant, t float64) animcore.FootPose {
	p, r := g.p, g.p.Foot
	var f animcore.FootPose
	shift := math3d.Vec3{X: g.track(l)}
	if g.inPlace {
		shift.Z = float32(-p.Stride / p.Duration * t)
	}
	if ph < p.Duty {
		sp := ph / p.Duty
		off := math3d.Vec3{Z: float32(plant)}.Add(shift)
		f.Down = true
		switch {
		case sp < r.HeelEnd:
			f.Pitch = r.Heel * (1 - animcore.Ease(sp/r.HeelEnd))
			f.Ankle, f.Contact, f.Pivot = l.Rolled(f.Pitch, off)
		case sp < r.ToeStart:
			f.Ankle = l.Ankle.Add(off)
			f.Contact = f.Ankle
		default:
			x := (sp - r.ToeStart) / (1 - r.ToeStart)
			f.Pitch = -r.Toe * animcore.Ease(x)
			if p.Shape != nil {
				// The heel leaves the ground gathering speed and is still rising as the toe does.
				f.Pitch = -r.Toe * x * x * (1.6 - 0.6*x)
			}
			f.Ankle, f.Contact, f.Pivot = l.Rolled(f.Pitch, off)
		}
		return f
	}
	s := (ph - p.Duty) / (1 - p.Duty)
	var from, to animcore.FootPose
	from.Ankle, _, _ = l.Rolled(-r.Toe, math3d.Vec3{Z: float32(plant)})
	to.Ankle, _, _ = l.Rolled(r.Heel, math3d.Vec3{Z: float32(plant + p.Stride)})
	from.Pitch, to.Pitch = -r.Toe, r.Heel
	f = g.swing(from, to, s)
	f.Ankle = f.Ankle.Add(shift)
	return f
}

// swing is a swinging foot s of the way from its toe-off pose from to its landing pose to, lifting by the step height early in the swing with a rolling foot, midway with flat feet.
func (g *gaitPose) swing(from, to animcore.FootPose, s float64) animcore.FootPose {
	peak := 0.5
	if g.p.Foot != nil {
		peak = g.p.Foot.LiftPeak
	}
	lift := g.p.StepH * (1 - math.Cos(2*math.Pi*math.Pow(s, math.Log(0.5)/math.Log(peak)))) / 2
	return animcore.FootPose{
		Ankle: from.Ankle.Add(to.Ankle.Sub(from.Ankle).Scale(float32(animcore.SmoothCycle(s)))).Add(math3d.Vec3{Y: float32(lift)}),
		Pitch: from.Pitch + (to.Pitch-from.Pitch)*animcore.Ease(s),
		Yaw:   from.Yaw + (to.Yaw-from.Yaw)*animcore.Ease(s),
	}
}

// apply returns the local transforms of b with the legs at rest.
func (g *gaitPose) Apply(b animcore.BodyPose) []math3d.Transform {
	type delta struct {
		q   math3d.Quat
		abs bool
	}
	set := map[int]delta{g.hips: {b.HipsRot, true}}
	for role, q := range map[string]math3d.Quat{"Spine": b.Spine, "Chest": b.Chest, "Neck": b.Neck, "Head": b.Head} {
		if j, ok := g.idx[role]; ok {
			set[j] = delta{q, true}
		}
	}
	if g.upperChest >= 0 && b.UpperChest != (math3d.Quat{}) {
		set[g.upperChest] = delta{b.UpperChest, true}
	}
	g.state = animcore.DetailState{Hand: [2]float64{animcore.RelaxedCurl, animcore.RelaxedCurl}}
	if b.Detail != nil {
		b.Detail(&g.state)
	}
	for _, a := range g.arms {
		turn := b.ArmRot(a).Mul(a.Hang)
		if a.Shoulder >= 0 && b.ShoulderRot != nil {
			// Share the lift without changing the arm's world orientation.
			lift := b.ShoulderRot(a)
			set[a.Shoulder] = delta{lift, false}
			turn = lift.Inverse().Mul(turn).Norm()
		}
		set[a.Upper] = delta{turn, false}
		if a.Lower >= 0 {
			set[a.Lower] = delta{a.Hang.Inverse().Mul(animcore.RotX(-b.ElbowOf(a))).Mul(a.Fore).Mul(a.Hang), false}
		}
	}
	rp := g.rp
	local := slices.Clone(rp.RestLocal)
	gl := make([]math3d.Transform, len(local))
	for _, j := range rp.Order {
		gp := rp.ParentG(gl, j)
		if d, ok := set[j]; ok {
			q := d.q
			if !d.abs {
				// Relative to the parent's turn from its rest orientation.
				prest := math3d.QuatIdentity()
				if pj := rp.Parents[j]; pj >= 0 {
					prest = rp.RestG[pj].Rot
				}
				q = gp.Rot.Mul(prest.Inverse()).Mul(q)
			}
			local[j].Rot = gp.Rot.Inverse().Mul(q.Mul(rp.RestG[j].Rot)).Norm()
		}
		if j == g.hips {
			local[j].Pos = gp.Inverse().TransformPoint(b.HipsPos)
		}
		gl[j] = gp.Mul(local[j])
	}
	return local
}

// solveLegs turns each leg's upper and lower joints in local so its ankle reaches its target with the knee bending forward, and turns the foot from its rest orientation by its pitch.
func (g *gaitPose) SolveLegs(local []math3d.Transform, feet [2]animcore.FootPose) {
	rp := g.rp
	for i, l := range g.legs {
		gl := rp.Globals(local)
		hipsRot := gl[g.hips].Rot.Mul(rp.RestG[g.hips].Rot.Inverse())
		fwd := hipsRot.RotateVec3(math3d.Vec3{Z: 1})
		if feet[i].Knee != (math3d.Vec3{}) {
			fwd = feet[i].Knee
		}
		u, k, f := gl[l.Upper].Pos, gl[l.Lower].Pos, gl[l.Foot].Pos
		pole := k.Add(fwd.Scale(float32(g.S)))
		if feet[i].KneeAt != (math3d.Vec3{}) {
			pole = feet[i].KneeAt
		}
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, feet[i].Ankle, pole)
		upperRot := rootRot.Mul(gl[l.Upper].Rot).Norm()
		lowerRot := midRot.Mul(rootRot).Mul(gl[l.Lower].Rot).Norm()
		local[l.Upper].Rot = rp.ParentG(gl, l.Upper).Rot.Inverse().Mul(upperRot).Norm()
		gl = rp.Globals(local)
		local[l.Lower].Rot = rp.ParentG(gl, l.Lower).Rot.Inverse().Mul(lowerRot).Norm()
		gl = rp.Globals(local)
		footRot := rp.RestG[l.Foot].Rot
		if feet[i].Pitch != 0 {
			footRot = animcore.RotX(-feet[i].Pitch).Mul(footRot)
		}
		if feet[i].Incline != 0 || feet[i].Bank != 0 {
			footRot = feet[i].TerrainRotation().Mul(footRot)
		}
		if feet[i].Yaw != 0 {
			footRot = animcore.RotY(feet[i].Yaw).Mul(footRot)
		}
		local[l.Foot].Rot = rp.ParentG(gl, l.Foot).Rot.Inverse().Mul(footRot).Norm()
	}
}
