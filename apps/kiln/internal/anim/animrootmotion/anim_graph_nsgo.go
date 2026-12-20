package animrootmotion

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/animclip"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// NSGo Game's animgraph transitions have no exit time: a machine leaves a state only when a transition's when condition holds, and transitions without one are skipped by Update (nsgo-game v0.7.0 pkg/resource/animgraph.go AnimGraphTransition, pkg/anim3d/statemachine.go StateMachine.Update). So the template's states that return by exit time, the actions fired by a trigger, are written as one-shot layers, which play their clip once and return by themselves, and the ones that only make sense with an exit time (idle_alt after an idle cycle, the attack1 to attack2 combo window) are left out with a warning. https://github.com/nsgo-dev/nsgo-game/issues/4167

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
	Graph  *resource.AnimGraph `json:"-"`
	Model  string              `json:"model"`
	Layers []string            `json:"layers,omitempty"`
	States []string            `json:"states,omitempty"`
	Issues []AnimGraphIssue    `json:"issues"`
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
		warn("exit-time", states[r].Clip, "%s follows %s only at an exit time in the template, which NSGo Game's graph cannot express, so it is left out", r, attack)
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
	if st, ok := states["idle_alt"]; ok {
		warn("exit-time", st.Clip, "idle_alt starts when an idle cycle ends, an exit time NSGo Game's graph cannot express, so it is left out")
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
	slices.SortStableFunc(out.Issues, func(a, b AnimGraphIssue) int {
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
	for _, iss := range out.Issues {
		if iss.Severity == "error" {
			out.ErrorCount++
		} else {
			out.WarningCount++
		}
	}
	return out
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
