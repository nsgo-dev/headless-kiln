package animrootmotion

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// The template's actions fired by a trigger, which return by exit time, are written as one-shot layers over the base machine, which play their clip once and return by themselves and keep the template's priority over the states below them. A combo, attack2 following attack1 inside an exit-time window, needs both attacks as machine states, so it is left out with a warning; idle_alt, which follows a finished idle cycle, is a base machine state with the template's exit time.

// Parameters of the NSGo Game graph that the Kiln JSON template declares only when their states exist, or declares differently. NSGo Game has no parameter defaults (bools start false), so the template's grounded, which defaults to true, is airborne here; blocking is the float weight of the upper-body block layer, which the game eases between 0 and 1.
const (
	NSGoParamAirborne = "airborne"
	NSGoParamBlocking = "blocking"
	NSGoParamClimbing = "climbing"
	NSGoParamInteract = "interact"
	NSGoParamJump     = "jump"
	NSGoParamLand     = "land"
)

// NSGoTerminalStates are the machine states the templates mean to have no way out of.
var NSGoTerminalStates = []string{"death"}

// NSGoAnimGraph is a template written as an NSGo Game animation graph, with the findings about it.
type NSGoAnimGraph struct {
	Graph     *resource.AnimGraph `json:"-"`
	Model     string              `json:"model"`
	Layers    []string            `json:"layers,omitempty"`
	States    []string            `json:"states,omitempty"`
	Modifiers []string            `json:"modifiers,omitempty"`
	Issues    []AnimGraphIssue    `json:"issues"`
	// ErrorCount counts the issues that keep the graph from loading in NSGo Game.
	ErrorCount   int `json:"errorCount"`
	WarningCount int `json:"warningCount"`
}

// BuildNSGoAnimGraph writes doc's template as an NSGo Game animation graph whose model is model, the project-relative path of rig, and checks it against rig's clips with CheckNSGoAnimGraph. Clips are bound by their glTF animation names. The graph is nil when the template has no base state to put first.
func BuildNSGoAnimGraph(doc AnimGraphDocument, rig *gltf.Document, model string) NSGoAnimGraph {
	out := NSGoAnimGraph{Model: model, Issues: []AnimGraphIssue{}}
	warn := func(code, clip, format string, args ...any) {
		out.Issues = append(out.Issues, AnimGraphIssue{Severity: "warning", Code: code, Clip: clip, Message: fmt.Sprintf(format, args...)})
	}
	clipName := map[string]string{}
	for _, c := range doc.Clips {
		clipName[c.ID] = strings.TrimSpace(c.ClipName)
	}
	states := map[string]AnimGraphState{}
	for _, st := range doc.States {
		states[st.Name] = st
	}
	blendSpaces := map[string]AnimGraphBlendSpace{}
	for _, bs := range doc.BlendSpaces {
		blendSpaces[bs.Name] = bs
	}
	// xfade is the template's blend time from one state to another, else the blend time of the state entered.
	xfade := func(from, to string) float32 {
		for _, tr := range doc.Transitions {
			if tr.From == from && tr.To == to {
				return float32(tr.BlendSec)
			}
		}
		return float32(states[to].BlendSec)
	}
	no := false

	ag := &resource.AnimGraph{Header: resource.Header{Type: resource.KindAnimGraph, Version: resource.CurrentVersion}, Name: doc.Template, Model: model}
	for _, p := range doc.Parameters {
		switch p.Name {
		case "grounded":
			ag.Params = append(ag.Params, resource.AnimGraphParam{Name: NSGoParamAirborne, Type: "bool"})
		case NSGoParamBlocking:
			ag.Params = append(ag.Params, resource.AnimGraphParam{Name: NSGoParamBlocking, Type: "float"})
		default:
			ag.Params = append(ag.Params, resource.AnimGraphParam{Name: p.Name, Type: p.Type})
		}
	}
	declare := func(name, typ string) {
		if !slices.ContainsFunc(ag.Params, func(p resource.AnimGraphParam) bool { return p.Name == name }) {
			ag.Params = append(ag.Params, resource.AnimGraphParam{Name: name, Type: typ})
		}
	}

	// The base machine: the locomotion blend space or idle, and the states the game holds with a bool.
	base := ""
	machine := &resource.AnimGraphMachine{}
	if st, ok := states["locomotion"]; ok {
		bs := blendSpaces[st.BlendSpace]
		loco := resource.AnimGraphState{Name: "locomotion"}
		if bs.Type == "2d" {
			b := &resource.AnimGraphBlend2D{ParamX: bs.ParamX, ParamY: bs.ParamY}
			for _, s := range bs.Samples {
				b.Samples = append(b.Samples, resource.AnimGraphSample2D{X: float32(s.X), Y: float32(s.Y), Clip: clipName[s.Clip]})
			}
			loco.Blend2D = b
		} else {
			b := &resource.AnimGraphBlend1D{Param: bs.Param}
			for _, s := range bs.Samples {
				at := float32(s.Threshold)
				if n := len(b.Samples); n > 0 && at <= b.Samples[n-1].At {
					warn("blend-sample-dropped", s.Clip, "clip %q sits at %s %v, no further than %q before it, and NSGo Game's 1D blend needs increasing positions, so it is left out", s.Clip, bs.Param, at, b.Samples[n-1].Clip)
					continue
				}
				b.Samples = append(b.Samples, resource.AnimGraphSample{At: at, Clip: clipName[s.Clip]})
			}
			loco.Blend1D = b
		}
		machine.States = append(machine.States, loco)
		base = "locomotion"
	} else if st, ok := states["idle"]; ok {
		machine.States = append(machine.States, resource.AnimGraphState{Name: "idle", Clip: clipName[st.Clip]})
		base = "idle"
	}
	if base == "" {
		out.Issues = append(out.Issues, AnimGraphIssue{Severity: "error", Code: "no-base-state", Message: "the clips give the template no idle or locomotion state, which the NSGo Game graph's base machine starts in"})
		out.ErrorCount = 1
		return out
	}
	machine.Entry = base
	type edge struct {
		priority int
		tr       resource.AnimGraphTransition
	}
	var edges []edge
	addState := func(name string, loop bool) {
		st := states[name]
		s := resource.AnimGraphState{Name: name, Clip: clipName[st.Clip]}
		if !loop {
			s.Loop = &no
		}
		machine.States = append(machine.States, s)
	}
	hold := func(name, when string, priority int) {
		addState(name, true)
		edges = append(edges,
			edge{priority, resource.AnimGraphTransition{From: base, To: name, When: when, XFade: xfade(base, name)}},
			edge{10, resource.AnimGraphTransition{From: name, To: base, When: "!" + when, XFade: xfade(name, base)}})
	}
	if _, ok := states["crouch"]; ok {
		hold("crouch", "crouching", 40)
	}
	if _, ok := states["climb"]; ok {
		declare(NSGoParamClimbing, "bool")
		hold("climb", NSGoParamClimbing, 40)
	}
	// Airborne plays fall, looping, or else jump, holding its last frame; with both, jump is the take-off one-shot below, since NSGo Game cannot leave jump for fall at an exit time.
	_, hasJump := states["jump"]
	_, hasFall := states["fall"]
	air := ""
	switch {
	case hasFall:
		air = "fall"
		addState(air, true)
	case hasJump:
		air = "jump"
		addState(air, false)
	}
	if air != "" {
		edges = append(edges,
			edge{50, resource.AnimGraphTransition{From: base, To: air, When: NSGoParamAirborne, XFade: xfade(base, air)}},
			edge{10, resource.AnimGraphTransition{From: air, To: base, When: "!" + NSGoParamAirborne, XFade: xfade(air, base)}})
	}
	// idle_alt follows a finished idle cycle and returns when the character moves, with the template's conditions and exit time.
	if _, ok := states["idle_alt"]; ok {
		addState("idle_alt", states["idle_alt"].Loop)
		for _, tr := range doc.Transitions {
			if (tr.From == base && tr.To == "idle_alt") || (tr.From == "idle_alt" && tr.To == base) {
				t := resource.AnimGraphTransition{From: tr.From, To: tr.To, When: tr.Condition, XFade: float32(tr.BlendSec)}
				if tr.HasExitTime {
					t.ExitTime = float32(tr.ExitTime)
				}
				edges = append(edges, edge{tr.Priority, t})
			}
		}
	}
	if _, ok := states["death"]; ok {
		addState("death", false)
		edges = append(edges, edge{100, resource.AnimGraphTransition{From: "*", To: "death", When: "dead", XFade: xfade("*", "death")}})
	}
	slices.SortStableFunc(edges, func(a, b edge) int {
		if c := cmp.Compare(b.priority, a.priority); c != 0 {
			return c
		}
		if c := cmp.Compare(a.tr.From, b.tr.From); c != 0 {
			return c
		}
		return cmp.Compare(a.tr.To, b.tr.To)
	})
	for _, e := range edges {
		machine.Transitions = append(machine.Transitions, e.tr)
	}
	ag.Root.Layers = append(ag.Root.Layers, resource.AnimGraphLayer{Name: "base", Machine: machine})

	// Upper-body layers are masked to the branch from the spine up, which is the chest, neck, head and arms.
	upper := upperBodyMask(rig)
	masked := func(name string) *resource.AnimGraphMask {
		if upper == nil {
			warn("no-upper-body", states[name].Clip, "the rig has no spine bone to mask %s to the upper body, so it plays on the whole body", name)
		}
		return upper
	}
	oneShot := func(name, fire string, mask bool) {
		st := states[name]
		l := resource.AnimGraphLayer{Name: name, OneShot: &resource.AnimGraphOneShot{Clip: clipName[st.Clip], Fire: fire, FadeIn: xfade(base, name), FadeOut: xfade(name, base)}}
		if mask {
			l.Mask = masked(name)
		}
		ag.Root.Layers = append(ag.Root.Layers, l)
	}
	// Later layers override earlier ones, so they go in the template's transition priority: interact, take-off and landing, block, cast, attack, dodge, hit.
	if _, ok := states["interact"]; ok {
		declare(NSGoParamInteract, "trigger")
		oneShot("interact", NSGoParamInteract, true)
	}
	if hasJump && hasFall {
		declare(NSGoParamJump, "trigger")
		oneShot("jump", NSGoParamJump, false)
	}
	if _, ok := states["land"]; ok {
		declare(NSGoParamLand, "trigger")
		oneShot("land", NSGoParamLand, false)
	}
	if st, ok := states["block"]; ok {
		ag.Root.Layers = append(ag.Root.Layers, resource.AnimGraphLayer{Name: "block", Clip: clipName[st.Clip], Mask: masked("block"), WeightParam: NSGoParamBlocking})
	}
	attack := ""
	for _, r := range []string{"attack", "attack1", "attack2"} {
		if _, ok := states[r]; !ok {
			continue
		}
		if attack == "" {
			attack = r
			continue
		}
		warn("combo", states[r].Clip, "%s follows %s at an exit time in the template, which only a state of the base machine can do, and attacks are a one-shot layer above it, so it is left out", r, attack)
	}
	if st, ok := states["cast"]; ok {
		if attack == "" {
			oneShot("cast", "attack", true)
		} else {
			warn("unreachable", st.Clip, "cast shares the attack trigger with %s, which takes it first, so it is left out", attack)
		}
	}
	if attack != "" {
		oneShot(attack, "attack", false)
	}
	if _, ok := states["dodge"]; ok {
		oneShot("dodge", "dodge", false)
	}
	if _, ok := states["hit"]; ok {
		oneShot("hit", "hit", false)
	}
	played := map[string]bool{}
	for _, l := range ag.Root.Layers {
		played[l.Clip] = true
		if l.OneShot != nil {
			played[l.OneShot.Clip] = true
		}
		if l.Machine != nil {
			for _, s := range l.Machine.States {
				played[s.Clip] = true
				if s.Blend1D != nil {
					for _, smp := range s.Blend1D.Samples {
						played[smp.Clip] = true
					}
				}
				if s.Blend2D != nil {
					for _, smp := range s.Blend2D.Samples {
						played[smp.Clip] = true
					}
				}
			}
		}
	}
	warned := map[string]bool{}
	for _, iss := range out.Issues {
		warned[iss.Clip] = true
	}
	for _, c := range doc.Clips {
		if !played[clipName[c.ID]] && !warned[c.ID] {
			warn("unwired-clip", c.ID, "clip %q (%s) has no state in the %s template, so the graph does not play it", c.ID, c.Role, doc.Template)
		}
	}

	out.Graph = ag
	for _, l := range ag.Root.Layers {
		out.Layers = append(out.Layers, l.Name)
	}
	for _, s := range machine.States {
		out.States = append(out.States, s.Name)
	}
	out.Issues = append(out.Issues, CheckNSGoAnimGraph(ag, rig, NSGoTerminalStates)...)
	out.tally()
	return out
}

// tally sorts g's issues, errors first, and counts them.
func (g *NSGoAnimGraph) tally() {
	slices.SortStableFunc(g.Issues, func(a, b AnimGraphIssue) int {
		if c := cmp.Compare(issueSeverityRank(a.Severity), issueSeverityRank(b.Severity)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Clip, b.Clip); c != 0 {
			return c
		}
		return cmp.Compare(a.Message, b.Message)
	})
	g.ErrorCount, g.WarningCount = 0, 0
	for _, iss := range g.Issues {
		if iss.Severity == "error" {
			g.ErrorCount++
		} else {
			g.WarningCount++
		}
	}
}

func upperBodyMask(rig *gltf.Document) *resource.AnimGraphMask {
	r, err := anim3d.NewRigAllSkins(rig)
	if err != nil || r.JointCount() == 0 {
		return nil
	}
	spine, ok := animcore.InferredBoneMap(rig, r).Bones["Spine"]
	if !ok || spine == "" {
		return nil
	}
	return &resource.AnimGraphMask{Branch: spine, Weight: 1}
}

// The post-animation modifiers kiln animgraph -modifiers writes into an NSGo Game graph: foot placement on the ground the game ray-casts, IK chains with the ragdoll's joint limits from each shoulder and hip to the hand and foot, the head's look-at, and the spring bones of the rig's VRMC_springBone setup. NSGoModifierKinds lists them in the order the graph applies them, whatever order they are asked for in.
const (
	NSGoModifierFoot    = "foot"
	NSGoModifierIK      = "ik"
	NSGoModifierLookAt  = "lookat"
	NSGoModifierSprings = "springs"
)

var NSGoModifierKinds = []string{NSGoModifierFoot, NSGoModifierIK, NSGoModifierLookAt, NSGoModifierSprings}

// AddModifiers adds the modifiers of kinds (NSGoModifierKinds) to g's graph for the humanoid rig, its bones found by animcore.InferredBoneMap, and records their names in g.Modifiers. joints are the ragdoll joints kiln collision -ragdoll fits to the rig, which give the IK chains their joint limits and the look-at its yaw and pitch; without them those are unlimited, with a warning. A kind the rig lacks the bones or spring setup for is an error. The modifiers do nothing until the game gives them what they aim for: a ground ray (anim3d.Graph.SetFootPlacementRay), a target on the tip of a chain or on the head (SetModifierTarget), or for spring bones only time.
func (g *NSGoAnimGraph) AddModifiers(rig *gltf.Document, kinds []string, joints []collision.RagdollJoint) {
	if g.Graph == nil || len(kinds) == 0 {
		return
	}
	defer g.tally()
	add := func(sev, code, format string, args ...any) {
		g.Issues = append(g.Issues, AnimGraphIssue{Severity: sev, Code: code, Message: fmt.Sprintf(format, args...)})
	}
	r, err := anim3d.NewRigAllSkins(rig)
	if err != nil || r.JointCount() == 0 {
		add("error", "no-skeleton", "the rig has no skeleton to put the %s modifiers on", strings.Join(kinds, ", "))
		return
	}
	bones := animcore.InferredBoneMap(rig, r).Bones
	bone := func(role string) (int, string, bool) {
		name := bones[role]
		idx, ok := r.BoneIndex(name)
		return idx, name, ok && name != ""
	}
	// rest is each joint's rest transform in the model, which the ragdoll's axes are in.
	rest := make([]math3d.Transform, r.JointCount())
	done := make([]bool, r.JointCount())
	var restOf func(i int) math3d.Transform
	restOf = func(i int) math3d.Transform {
		if !done[i] {
			rest[i] = r.RestTransform(i)
			if p := r.Parent(i); p >= 0 {
				rest[i] = restOf(p).Mul(rest[i])
			}
			done[i] = true
		}
		return rest[i]
	}
	// limb returns the bones of role prefix+upper, prefix+lower and prefix+tip, each a descendant of the one before.
	limb := func(prefix, upper, lower, tip string) ([3]string, [3]int, bool) {
		var names [3]string
		var idx [3]int
		for k, role := range []string{prefix + upper, prefix + lower, prefix + tip} {
			i, name, ok := bone(role)
			if !ok {
				return names, idx, false
			}
			names[k], idx[k] = name, i
		}
		return names, idx, r.IsDescendant(idx[0], idx[1]) && r.IsDescendant(idx[1], idx[2])
	}
	// Values are rounded to 1e-4 so the graph reads cleanly and stays the same across architectures.
	round := func(v float64) float32 { return float32(math.Round(v*1e4) / 1e4) }
	vec := func(v math3d.Vec3) []float32 {
		return []float32{round(float64(v.X)), round(float64(v.Y)), round(float64(v.Z))}
	}
	rad := func(deg float64) float32 { return round(deg * math.Pi / 180) }
	jointOf := map[string]collision.RagdollJoint{}
	for _, j := range joints {
		jointOf[j.Child] = j
	}
	if len(joints) == 0 && (slices.Contains(kinds, NSGoModifierIK) || slices.Contains(kinds, NSGoModifierLookAt)) {
		add("warning", "no-joint-limits", "no ragdoll could be fitted to the rig's skin, so the IK chains and the look-at turn without joint limits")
	}
	// limit is the ragdoll joint above bone k of a limb as a ChainIK limit, measured from the bone's rest rotation: at the shoulder or hip, a cone of its widest swing; at the elbow or knee, a hinge through its flexion range about the axis that swings the limb's lower bone toward flex (forward for a forearm, back for a shin, else up), which ChainIK takes in the bone's own frame. The ragdoll's own hinge axis follows any bend the limb has at rest, which for an A-pose arm is sideways, so the hinge is laid from the bones instead, as the ragdoll lays a straight limb's.
	limit := func(names [3]string, idx [3]int, k int, flex math3d.Vec3) (resource.AnimGraphJointLimit, bool) {
		name := names[k]
		j, ok := jointOf[name]
		if !ok {
			if len(joints) > 0 {
				add("warning", "no-joint-limit", "the ragdoll fitted to the rig has no joint at %s, so IK turns it without a limit", name)
			}
			return resource.AnimGraphJointLimit{}, false
		}
		if j.Type != collision.JointHinge {
			return resource.AnimGraphJointLimit{Bone: name, MaxAngle: rad(min(180, max(j.Swing1Deg, j.Swing2Deg)))}, true
		}
		upper := restOf(idx[1]).Pos.Sub(restOf(idx[0]).Pos).Norm()
		lower := restOf(idx[2]).Pos.Sub(restOf(idx[1]).Pos).Norm()
		var axis math3d.Vec3
		for _, d := range []math3d.Vec3{flex, {Y: 1}} {
			if a := lower.Cross(d); a.Len() > 0.15 {
				axis = a.Norm()
				break
			}
		}
		if axis.LenSq() == 0 {
			return resource.AnimGraphJointLimit{}, false
		}
		// bend is how far the limb is already flexed at rest, which its range counts from.
		bend := math.Atan2(float64(upper.Cross(lower).Dot(axis)), float64(upper.Dot(lower))) * 180 / math.Pi
		local := restOf(idx[k]).Rot.Inverse().RotateVec3(axis).Norm()
		return resource.AnimGraphJointLimit{Bone: name, Axis: vec(local), MinAngle: rad(min(0, -bend)), MaxAngle: rad(min(180, max(0, j.Swing1Deg-bend)))}, true
	}
	var mods []resource.AnimGraphModifier
	for _, kind := range NSGoModifierKinds {
		if !slices.Contains(kinds, kind) {
			continue
		}
		switch kind {
		case NSGoModifierFoot:
			fp := &resource.AnimGraphFootPlacement{}
			for _, side := range []string{"Left", "Right"} {
				leg, idx, ok := limb(side, "UpperLeg", "LowerLeg", "Foot")
				if !ok {
					add("warning", "no-leg", "the rig has no %s leg of upper leg, lower leg and foot bones, so foot placement leaves it be", strings.ToLower(side))
					continue
				}
				// Kiln stands a character on y = 0, so its ankle's rest height is how high the foot bone sits over the ground.
				height := max(0, round(float64(restOf(idx[2]).Pos.Y)))
				fp.Feet = append(fp.Feet, resource.AnimGraphFoot{Foot: leg[2], UpperLeg: leg[0], LowerLeg: leg[1], FootHeight: height})
			}
			if len(fp.Feet) == 0 {
				add("error", "no-legs", "foot placement needs a leg of upper leg, lower leg and foot bones, each the child of the one before, which the rig has none of")
				continue
			}
			if _, hips, ok := bone("Hips"); ok {
				fp.Pelvis = hips
			}
			mods = append(mods, resource.AnimGraphModifier{Name: "footPlacement", FootPlacement: fp})
		case NSGoModifierIK:
			n := len(mods)
			// glTF models face +Z, so an elbow flexes the forearm toward +Z and a knee the shin toward -Z.
			for _, c := range []struct {
				name, side, upper, lower, tip string
				flex                          math3d.Vec3
			}{
				{"leftHandIK", "Left", "UpperArm", "LowerArm", "Hand", math3d.Vec3{Z: 1}},
				{"rightHandIK", "Right", "UpperArm", "LowerArm", "Hand", math3d.Vec3{Z: 1}},
				{"leftFootIK", "Left", "UpperLeg", "LowerLeg", "Foot", math3d.Vec3{Z: -1}},
				{"rightFootIK", "Right", "UpperLeg", "LowerLeg", "Foot", math3d.Vec3{Z: -1}},
			} {
				names, idx, ok := limb(c.side, c.upper, c.lower, c.tip)
				if !ok {
					add("warning", "no-limb", "the rig has no %s chain of %s, %s and %s bones, so %s is left out", strings.ToLower(c.side), c.upper, c.lower, c.tip, c.name)
					continue
				}
				ch := &resource.AnimGraphChainIK{Root: names[0], Tip: names[2]}
				for k := range 2 {
					if lim, ok := limit(names, idx, k, c.flex); ok {
						ch.Limits = append(ch.Limits, lim)
					}
				}
				// NSGo Game's FABRIK solves the chain's positions unlimited and clamps each joint to its limit once afterwards (nsgo-game v0.7.0 pkg/anim3d/modifiers.go ChainIK.applyFABRIK), which leaves a hinged elbow centimetres short of a target it can reach; CCD keeps to the limits at every iteration, so limited chains use it.
				if len(ch.Limits) > 0 {
					ch.Solver = "ccd"
				}
				mods = append(mods, resource.AnimGraphModifier{Name: c.name, ChainIK: ch})
			}
			if len(mods) == n {
				add("error", "no-limbs", "IK needs an arm or leg of three bones, each the child of the one before, which the rig has none of")
			}
		case NSGoModifierLookAt:
			idx, head, ok := bone("Head")
			if !ok {
				add("error", "no-head", "look-at needs a head bone, which the rig has none of")
				continue
			}
			// glTF models face +Z with +Y up, so those, in the head's own frame, are the axes it aims and keeps up.
			inv := restOf(idx).Rot.Inverse()
			la := &resource.AnimGraphLookAt{Bone: head, Forward: vec(inv.RotateVec3(math3d.Vec3{Z: 1}).Norm()), Up: vec(inv.RotateVec3(math3d.Vec3{Y: 1}).Norm())}
			// The head's ragdoll joint twists about the neck, which turns the face, and swings, which nods it.
			if j, ok := jointOf[head]; ok && j.Type != collision.JointHinge {
				la.MaxYaw = rad(min(180, max(math.Abs(j.TwistMinDeg), math.Abs(j.TwistMaxDeg))))
				la.MaxPitch = rad(min(90, j.Swing1Deg, j.Swing2Deg))
			} else if len(joints) > 0 {
				add("warning", "no-joint-limit", "the ragdoll fitted to the rig has no joint at %s, so the look-at turns it without a limit", head)
			}
			mods = append(mods, resource.AnimGraphModifier{Name: "lookAt", LookAt: la})
		case NSGoModifierSprings:
			sb, err := rig.SpringBone()
			if err != nil || sb == nil || len(sb.Springs) == 0 {
				add("error", "no-spring-bones", "the rig has no VRMC_springBone chains for spring bones to load; add hair or skirt chains with kiln rig -chains")
				continue
			}
			mods = append(mods, resource.AnimGraphModifier{Name: "springBones", SpringBones: &resource.AnimGraphSpringBones{FromGLTF: true}})
		}
	}
	g.Graph.Modifiers = append(g.Graph.Modifiers, mods...)
	for _, m := range mods {
		g.Modifiers = append(g.Modifiers, m.Name)
	}
}

// CheckNSGoAnimGraph reports what in ag would fail to load against rig or would do nothing in NSGo Game: a clip rig has no animation of (missing-clip), a condition or binding on a parameter ag does not declare (undefined-param) or that does not compile (bad-condition), a declared parameter nothing reads (unread-param), and a machine state other than its entry, where the machine rests, and terminal ones with no condition that leaves it for a state that is not terminal (dead-end-state).
func CheckNSGoAnimGraph(ag *resource.AnimGraph, rig *gltf.Document, terminal []string) []AnimGraphIssue {
	issues := []AnimGraphIssue{}
	add := func(sev, code, clip, format string, args ...any) {
		issues = append(issues, AnimGraphIssue{Severity: sev, Code: code, Clip: clip, Message: fmt.Sprintf(format, args...)})
	}
	have := map[string]bool{}
	if rig != nil {
		for _, a := range rig.Animations {
			have[a.Name] = true
		}
	}
	clip := func(name, where string) {
		if name != "" && !have[name] {
			add("error", "missing-clip", name, "%s plays clip %q, which the rig has no animation of", where, name)
		}
	}
	types := map[string]animclip.ParamType{}
	for _, p := range ag.Params {
		switch p.Type {
		case "float":
			types[p.Name] = animclip.ParamFloat
		case "bool":
			types[p.Name] = animclip.ParamBool
		case "trigger":
			types[p.Name] = animclip.ParamTrigger
		}
	}
	read := map[string]bool{}
	param := func(name, where string) {
		if name == "" {
			return
		}
		read[name] = true
		if _, ok := types[name]; !ok {
			add("error", "undefined-param", "", "%s reads parameter %q, which the graph does not declare", where, name)
		}
	}
	blend1D := func(b *resource.AnimGraphBlend1D, where string) {
		if b == nil {
			return
		}
		param(b.Param, where)
		for _, s := range b.Samples {
			clip(s.Clip, where)
		}
	}
	blend2D := func(b *resource.AnimGraphBlend2D, where string) {
		if b == nil {
			return
		}
		param(b.ParamX, where)
		param(b.ParamY, where)
		for _, s := range b.Samples {
			clip(s.Clip, where)
		}
	}
	timing := func(ts *resource.AnimGraphTimeScale, tk *resource.AnimGraphTimeSeek, where string) {
		if ts != nil {
			param(ts.Param, where)
		}
		if tk != nil {
			param(tk.Param, where)
		}
	}
	isTerminal := func(s string) bool { return slices.Contains(terminal, s) }
	for _, l := range ag.Root.Layers {
		where := "layer " + l.Name
		param(l.WeightParam, where)
		clip(l.Clip, where)
		blend1D(l.Blend1D, where)
		blend2D(l.Blend2D, where)
		timing(l.TimeScale, l.TimeSeek, where)
		if o := l.OneShot; o != nil {
			clip(o.Clip, where)
			param(o.Fire, where)
		}
		if b := l.Blend; b != nil {
			clip(b.A, where)
			clip(b.B, where)
			param(b.Param, where)
		}
		if a := l.Add; a != nil {
			clip(a.Clip, where)
			clip(a.Ref, where)
			param(a.Param, where)
		}
		m := l.Machine
		if m == nil {
			continue
		}
		for _, st := range m.States {
			sw := fmt.Sprintf("state %s of layer %s", st.Name, l.Name)
			clip(st.Clip, sw)
			blend1D(st.Blend1D, sw)
			blend2D(st.Blend2D, sw)
			timing(st.TimeScale, st.TimeSeek, sw)
		}
		for _, tr := range m.Transitions {
			expr := strings.TrimSpace(tr.When)
			if expr == "" {
				continue
			}
			tw := fmt.Sprintf("transition %s -> %s of layer %s", tr.From, tr.To, l.Name)
			cond, err := animclip.CompileCondition(expr, types)
			if err == nil {
				for _, p := range cond.Params() {
					read[p] = true
				}
				continue
			}
			if name, ok := strings.CutPrefix(err.Error(), "unknown parameter "); ok {
				add("error", "undefined-param", "", "%s has condition %q on parameter %s, which the graph does not declare", tw, expr, name)
			} else {
				add("error", "bad-condition", "", "%s has condition %q, which NSGo Game cannot compile: %v", tw, expr, err)
			}
		}
		for _, st := range m.States {
			if isTerminal(st.Name) || st.Name == m.Entry {
				continue
			}
			out := slices.ContainsFunc(m.Transitions, func(tr resource.AnimGraphTransition) bool {
				return strings.TrimSpace(tr.When) != "" && tr.To != st.Name && !isTerminal(tr.To) && (tr.From == st.Name || tr.From == animclip.AnyState)
			})
			if !out {
				add("warning", "dead-end-state", st.Clip, "state %s of layer %s has no condition that leaves it, so once entered it plays until the game sets another state", st.Name, l.Name)
			}
		}
	}
	for _, m := range ag.Modifiers {
		param(m.InfluenceParam, "modifier "+m.Name)
	}
	for _, p := range ag.Params {
		if !read[p.Name] {
			add("warning", "unread-param", "", "parameter %s (%s) is declared but nothing in the graph reads it, so setting it does nothing", p.Name, p.Type)
		}
	}
	return issues
}
