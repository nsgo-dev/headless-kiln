package animrootmotion

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// knightPath is NSGo Game's CC0 knight, a 12-bone humanoid with Idle, Walk, Run, Jump, Attack, AttackHeavy, Block, Dodge, Hit, Death, Defeat and Victory clips.
var knightPath = filepath.Join("..", "..", "cli", "testdata", "retarget", "knight.gltf")

func loadKnight(t *testing.T) *gltf.Document {
	t.Helper()
	doc, err := gltf.LoadModelFS(os.DirFS(filepath.Dir(knightPath)), filepath.Base(knightPath))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// knightNSGoGraph builds tmpl from the knight's own clips and writes it as an NSGo Game graph, failing on any error.
func knightNSGoGraph(t *testing.T, rig *gltf.Document, tmpl string) (NSGoAnimGraph, []byte) {
	t.Helper()
	doc, err := BuildAnimGraph([]AnimGraphClipSource{{Path: knightPath, Document: rig}}, AnimGraphOptions{Template: tmpl})
	if err != nil {
		t.Fatal(err)
	}
	g := BuildNSGoAnimGraph(doc, rig, "knight.gltf")
	if g.ErrorCount != 0 || g.Graph == nil {
		t.Fatalf("%s: %d errors: %+v", tmpl, g.ErrorCount, g.Issues)
	}
	data, err := resource.Encode(g.Graph)
	if err != nil {
		t.Fatalf("%s: encode: %v", tmpl, err)
	}
	return g, data
}

func issueCodes(issues []AnimGraphIssue) []string {
	var codes []string
	for _, iss := range issues {
		codes = append(codes, iss.Severity+" "+iss.Code+" "+iss.Clip)
	}
	return codes
}

// TestNSGoAnimGraphTemplates round-trips every template through NSGo Game's parser and validator, loads it with anim3d.LoadGraph against the knight, and checks that a rebuild writes the same bytes.
func TestNSGoAnimGraphTemplates(t *testing.T) {
	rig := loadKnight(t)
	want := map[string]struct {
		layers, states []string
		issues         []string
	}{
		AnimGraphTemplateFull: {
			layers: []string{"base", "block", "attack", "dodge", "hit"},
			states: []string{"locomotion", "jump", "death"},
			issues: []string{"warning unread-param ", "warning unread-param ", "warning unwired-clip AttackHeavy", "warning unwired-clip Defeat", "warning unwired-clip Victory"},
		},
		AnimGraphTemplateLocomotion: {
			layers: []string{"base"},
			states: []string{"locomotion", "jump"},
			issues: []string{"warning unread-param ", "warning unread-param ", "warning unwired-clip Attack", "warning unwired-clip AttackHeavy", "warning unwired-clip Block", "warning unwired-clip Death", "warning unwired-clip Defeat", "warning unwired-clip Dodge", "warning unwired-clip Hit", "warning unwired-clip Victory"},
		},
		AnimGraphTemplateCombat: {
			layers: []string{"base", "block", "attack", "dodge", "hit"},
			states: []string{"idle", "death"},
			issues: []string{"warning unread-param ", "warning unwired-clip AttackHeavy", "warning unwired-clip Defeat", "warning unwired-clip Jump", "warning unwired-clip Run", "warning unwired-clip Victory", "warning unwired-clip Walk"},
		},
	}
	for tmpl, w := range want {
		t.Run(tmpl, func(t *testing.T) {
			g, data := knightNSGoGraph(t, rig, tmpl)
			if !slices.Equal(g.Layers, w.layers) || !slices.Equal(g.States, w.states) {
				t.Fatalf("layers %v states %v, want %v and %v", g.Layers, g.States, w.layers, w.states)
			}
			if got := issueCodes(g.Issues); !slices.Equal(got, w.issues) {
				t.Fatalf("issues %q, want %q\n%+v", got, w.issues, g.Issues)
			}
			parsed, err := resource.ParseAs[*resource.AnimGraph](data)
			if err != nil {
				t.Fatalf("parse:\n%s\n%v", data, err)
			}
			if err := parsed.Validate(); err != nil {
				t.Fatal(err)
			}
			again, err := resource.Encode(parsed)
			if err != nil || !bytes.Equal(again, data) {
				t.Fatalf("re-encoding the parsed graph changed it (%v):\n%s\nvs\n%s", err, again, data)
			}
			lib := resource.NewLibrary(fstest.MapFS{"hero.animgraph.yaml": {Data: data}})
			if _, err := anim3d.LoadGraph(lib, "hero.animgraph.yaml", rig); err != nil {
				t.Fatalf("anim3d.LoadGraph: %v\n%s", err, data)
			}
			_, data2 := knightNSGoGraph(t, rig, tmpl)
			if !bytes.Equal(data, data2) {
				t.Fatalf("a rebuild wrote different bytes:\n%s\nvs\n%s", data, data2)
			}
		})
	}
}

func poseClose(a, b anim3d.Pose) bool {
	if len(a.Joints) != len(b.Joints) {
		return false
	}
	for i := range a.Joints {
		x, y := a.Joints[i], b.Joints[i]
		if x.Pos.Sub(y.Pos).Len() > 1e-4 || abs32(x.Rot.Dot(y.Rot)) < 1-1e-5 {
			return false
		}
	}
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// clipPose is the pose of the knight's clip at time 0 as a base layer plays it.
func clipPose(t *testing.T, rig *gltf.Document, clip string) anim3d.Pose {
	t.Helper()
	g, err := anim3d.BuildGraph(&resource.AnimGraph{Header: resource.Header{Type: resource.KindAnimGraph, Version: resource.CurrentVersion}, Model: "knight.gltf", Root: resource.AnimGraphRoot{Layers: []resource.AnimGraphLayer{{Name: "base", Clip: clip}}}}, rig)
	if err != nil {
		t.Fatal(err)
	}
	return g.Update(0)
}

// TestNSGoAnimGraphDrive plays the full template on the knight headless through NSGo Game's evaluator: the locomotion blend follows speed from idle through walk to run, airborne enters and leaves jump, the attack trigger plays the attack one-shot once and returns, and dead ends in death for good.
func TestNSGoAnimGraphDrive(t *testing.T) {
	rig := loadKnight(t)
	g, data := knightNSGoGraph(t, rig, AnimGraphTemplateFull)
	graph, err := anim3d.ParseGraph(data, rig)
	if err != nil {
		t.Fatal(err)
	}
	loco := g.Graph.Root.Layers[0].Machine.States[0].Blend1D
	if loco == nil || loco.Param != "speed" || len(loco.Samples) != 3 {
		t.Fatalf("locomotion blend %+v, want idle, walk and run by speed", loco)
	}
	var names []string
	for _, s := range loco.Samples {
		names = append(names, s.Clip)
	}
	if !slices.Equal(names, []string{"Idle", "Walk", "Run"}) {
		t.Fatalf("blend samples %v, want Idle, Walk, Run", names)
	}

	// At time 0 every sample is at its first frame, so the blend is the poses of its clips at their weights.
	idle, walk, run := clipPose(t, rig, "Idle"), clipPose(t, rig, "Walk"), clipPose(t, rig, "Run")
	if poseClose(idle, walk) || poseClose(walk, run) {
		t.Fatal("the knight's Idle, Walk and Run start in the same pose, so the blend cannot be told apart")
	}
	at := func(speed float32) anim3d.Pose {
		graph.SetFloat("speed", speed)
		return graph.Update(0)
	}
	walkAt, runAt := loco.Samples[1].At, loco.Samples[2].At
	for _, c := range []struct {
		name  string
		speed float32
		want  anim3d.Pose
	}{
		{"idle", 0, idle},
		{"halfway to walk", walkAt / 2, anim3d.BlendPoses(idle, walk, 0.5)},
		{"walk", walkAt, walk},
		{"a quarter from walk to run", walkAt + (runAt-walkAt)/4, anim3d.BlendPoses(walk, run, 0.25)},
		{"run", runAt, run},
		{"past run", runAt * 2, run},
	} {
		if got := at(c.speed); !poseClose(got, c.want) {
			t.Errorf("speed %v (%s): the pose is not the blend the template intends", c.speed, c.name)
		}
		if s := graph.LayerState("base"); s != "locomotion" {
			t.Errorf("speed %v: state %s, want locomotion", c.speed, s)
		}
	}

	step := func(seconds float64) {
		for range int(seconds * 60) {
			graph.Update(time.Second / 60)
		}
	}
	graph.SetFloat("speed", walkAt)
	graph.SetBool(NSGoParamAirborne, true)
	step(0.05)
	if s := graph.LayerState("base"); s != "jump" {
		t.Fatalf("airborne: state %s, want jump", s)
	}
	graph.SetBool(NSGoParamAirborne, false)
	step(0.05)
	if s := graph.LayerState("base"); s != "locomotion" {
		t.Fatalf("landed: state %s, want locomotion", s)
	}

	shot := graph.LayerStack().Layer("attack").Sampler.(*anim3d.OneShot)
	if shot.Active() {
		t.Fatal("the attack one-shot plays before its trigger")
	}
	graph.Trigger("attack")
	step(0.2)
	if !shot.Active() || shot.Weight() != 1 {
		t.Fatalf("0.2 s after the attack trigger the one-shot is active=%v at weight %v, want playing at full weight", shot.Active(), shot.Weight())
	}
	step(shot.Clip.Duration.Seconds())
	if shot.Active() || graph.LayerState("base") != "locomotion" {
		t.Fatalf("after the attack clip the one-shot is active=%v and the base is in %s, want back to locomotion", shot.Active(), graph.LayerState("base"))
	}

	graph.SetBool("dead", true)
	step(0.05)
	graph.SetBool("dead", false)
	graph.SetBool(NSGoParamAirborne, true)
	step(0.5)
	if s := graph.LayerState("base"); s != "death" {
		t.Fatalf("after dead: state %s, want death for good", s)
	}
}

// TestCheckNSGoAnimGraph holds each finding of CheckNSGoAnimGraph to a graph that has it, and a terminal state to none.
func TestCheckNSGoAnimGraph(t *testing.T) {
	rig := loadKnight(t)
	ag, err := resource.ParseAs[*resource.AnimGraph]([]byte(`type: animgraph
version: 1
model: knight.gltf
params:
  - {name: speed, type: float}
  - {name: unused, type: bool}
  - {name: dead, type: bool}
root:
  layers:
    - name: base
      machine:
        entry: idle
        states:
          - {name: idle, clip: Idle}
          - {name: walk, clip: Walk}
          - {name: swim, clip: Swim}
          - {name: death, clip: Death}
        transitions:
          - {from: idle, to: walk, when: speed > 0.5}
          - {from: walk, to: idle, when: tired}
          - {from: idle, to: swim, when: speed > 9}
          - {from: "*", to: death, when: dead}
`))
	if err != nil {
		t.Fatal(err)
	}
	issues := CheckNSGoAnimGraph(ag, rig, NSGoTerminalStates)
	got := issueCodes(issues)
	want := []string{"error missing-clip Swim", "error undefined-param ", "warning dead-end-state Swim", "warning unread-param "}
	if !slices.Equal(got, want) {
		t.Fatalf("issues %q, want %q\n%+v", got, want, issues)
	}
	for i, frag := range []string{`"Swim"`, "tired", "swim", "unused"} {
		if !strings.Contains(issues[i].Message, frag) {
			t.Errorf("issue %d %q does not name %s", i, issues[i].Message, frag)
		}
	}
}

// TestDeclareStateParameters declares climbing and interact when a transition reads them, and only then, so the Kiln JSON graph names every parameter its conditions use.
func TestDeclareStateParameters(t *testing.T) {
	base := []AnimGraphParameter{{Name: "speed", Type: "float"}}
	tr := []AnimGraphTransition{{From: "locomotion", To: "climb", Condition: "climbing"}, {From: "climb", To: "locomotion", Condition: "!climbing"}, {From: "locomotion", To: "interact", Condition: "interact"}}
	got := declareStateParameters(slices.Clone(base), tr)
	var names []string
	for _, p := range got {
		names = append(names, p.Name+":"+p.Type)
	}
	if want := []string{"speed:float", "climbing:bool", "interact:trigger"}; !slices.Equal(names, want) {
		t.Fatalf("parameters %v, want %v", names, want)
	}
	if got := declareStateParameters(slices.Clone(base), tr[:0]); len(got) != 1 {
		t.Fatalf("declared %v with no transition reading them", got)
	}
}

// TestNSGoAnimGraphModifiers adds modifiers to the knight's graph, which has a head but no hands or feet and no spring setup: the look-at is written on the head facing the model's +Z, without limits and with a warning when no ragdoll joints are given, foot placement and spring bones are errors, IK on its arms and legs without tips is an error, and the graph still loads in anim3d with the look-at alone.
func TestNSGoAnimGraphModifiers(t *testing.T) {
	rig := loadKnight(t)
	g, _ := knightNSGoGraph(t, rig, AnimGraphTemplateLocomotion)
	base := g.WarningCount
	g.AddModifiers(rig, []string{NSGoModifierLookAt}, nil)
	if g.ErrorCount != 0 || g.WarningCount != base+1 || !slices.Contains(issueCodes(g.Issues), "warning no-joint-limits ") || !slices.Equal(g.Modifiers, []string{"lookAt"}) {
		t.Fatalf("lookat: %d errors, %d warnings, modifiers %v: %v", g.ErrorCount, g.WarningCount, g.Modifiers, issueCodes(g.Issues))
	}
	la := g.Graph.Modifiers[0].LookAt
	if la == nil || la.Bone != "Head" || len(la.Forward) != 3 || len(la.Up) != 3 || la.MaxYaw != 0 || la.MaxPitch != 0 {
		t.Fatalf("lookAt %+v", la)
	}
	data, err := resource.Encode(g.Graph)
	if err != nil {
		t.Fatal(err)
	}
	graph, err := anim3d.ParseGraph(data, rig)
	if err != nil || graph.Modifiers() == nil {
		t.Fatalf("parse the graph with a look-at: %v", err)
	}

	for kind, code := range map[string]string{NSGoModifierFoot: "no-legs", NSGoModifierIK: "no-limbs", NSGoModifierSprings: "no-spring-bones"} {
		g, _ := knightNSGoGraph(t, rig, AnimGraphTemplateLocomotion)
		g.AddModifiers(rig, []string{kind}, nil)
		if g.ErrorCount != 1 || !slices.Contains(issueCodes(g.Issues), "error "+code+" ") || len(g.Modifiers) != 0 {
			t.Errorf("%s: %d errors, modifiers %v: %v, want one %s error", kind, g.ErrorCount, g.Modifiers, issueCodes(g.Issues), code)
		}
	}
}

// TestNSGoAnimGraphIdleAlt writes idle_alt as a base machine state entered with the template's exit time once an idle cycle ends at rest, and leaves the attack1 to attack2 combo out with a warning, since the attacks are a one-shot layer.
func TestNSGoAnimGraphIdleAlt(t *testing.T) {
	rig := loadKnight(t)
	for i, a := range rig.Animations {
		switch a.Name {
		case "Victory":
			rig.Animations[i].Name = "Idle2"
		case "Attack":
			rig.Animations[i].Name = "Attack1"
		case "AttackHeavy":
			rig.Animations[i].Name = "Attack2"
		}
	}
	g, data := knightNSGoGraph(t, rig, AnimGraphTemplateFull)
	if !slices.Contains(g.States, "idle_alt") || !slices.Contains(issueCodes(g.Issues), "warning combo Attack2") {
		t.Fatalf("states %v, issues %q", g.States, issueCodes(g.Issues))
	}
	var in, out *resource.AnimGraphTransition
	for i, tr := range g.Graph.Root.Layers[0].Machine.Transitions {
		switch {
		case tr.From == "locomotion" && tr.To == "idle_alt":
			in = &g.Graph.Root.Layers[0].Machine.Transitions[i]
		case tr.From == "idle_alt" && tr.To == "locomotion":
			out = &g.Graph.Root.Layers[0].Machine.Transitions[i]
		}
	}
	if in == nil || in.When != "speed == 0" || in.ExitTime != 1 || out == nil || out.When != "speed > 0.05" || out.ExitTime != 0 {
		t.Fatalf("idle_alt transitions in %+v, out %+v", in, out)
	}
	lib := resource.NewLibrary(fstest.MapFS{"hero.animgraph.yaml": {Data: data}})
	if _, err := anim3d.LoadGraph(lib, "hero.animgraph.yaml", rig); err != nil {
		t.Fatalf("anim3d.LoadGraph: %v\n%s", err, data)
	}
}
