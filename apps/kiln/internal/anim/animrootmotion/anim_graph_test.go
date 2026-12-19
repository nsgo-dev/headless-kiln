package animrootmotion

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type testAnimClipSpec struct {
	name       string
	duration   float32
	rootSpeedZ float64 // horizontal Z travel speed in m/s
	endRotRad  float64 // spine end-key rotation mismatch in radians (0 => seamless loop)
	events     []scenecore2.GLBClipEvent
}

// makeAnimGraphTestDoc builds a minimal humanoid-like rigged glTF document with the given clips
// and optional extra/omitted bone to test skeleton compatibility.
func makeAnimGraphTestDoc(t *testing.T, clips []testAnimClipSpec, dropHead bool, extraTail bool) *gltf.Document {
	t.Helper()
	nodes := []gltf.Node{
		{Name: "Hips", Children: []int{1, 4}, Translation: math3d.Vec3{Y: 0.9}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "Spine", Children: []int{2}, Translation: math3d.Vec3{Y: 0.2}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "Chest", Children: []int{3}, Translation: math3d.Vec3{Y: 0.2}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "LeftArm", Translation: math3d.Vec3{X: 0.2, Y: 0.1}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "LeftUpperLeg", Translation: math3d.Vec3{X: 0.1, Y: -0.1}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
	}
	joints := []int{0, 1, 2, 3, 4}
	if !dropHead {
		headIdx := len(nodes)
		nodes[2].Children = append(nodes[2].Children, headIdx)
		nodes = append(nodes, gltf.Node{Name: "Head", Translation: math3d.Vec3{Y: 0.25}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()})
		joints = append(joints, headIdx)
	}
	if extraTail {
		tailIdx := len(nodes)
		nodes[0].Children = append(nodes[0].Children, tailIdx)
		nodes = append(nodes, gltf.Node{Name: "Tail", Translation: math3d.Vec3{Z: -0.2}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()})
		joints = append(joints, tailIdx)
	}

	anims := make([]gltf.Animation, 0, len(clips))
	for _, spec := range clips {
		dur := spec.duration
		if dur <= 0 {
			dur = 1.0
		}
		times := []float32{0, dur / 2, dur}
		var hipsPos, spineRot []float32
		for i, ts := range times {
			u := float64(ts) / float64(dur)
			z := spec.rootSpeedZ * float64(ts)
			// Vertical bounce returns to 0.9 at start and end.
			y := 0.9 + 0.04*math.Sin(u*math.Pi)
			hipsPos = append(hipsPos, 0, float32(y), float32(z))

			// Mid-frame sway, returning to 0 at end unless endRotRad != 0.
			ang := 0.2 * math.Sin(u*math.Pi)
			if i == len(times)-1 {
				ang = spec.endRotRad
			}
			q := animcore.RotX(ang).Norm()
			spineRot = append(spineRot, q.X, q.Y, q.Z, q.W)
		}
		var extras []byte
		if len(spec.events) > 0 {
			var err error
			extras, err = json.Marshal(map[string]any{"nsgo_events": spec.events})
			if err != nil {
				t.Fatal(err)
			}
		}
		anims = append(anims, gltf.Animation{
			Name:     spec.name,
			Duration: dur,
			Extras:   extras,
			Channels: []gltf.AnimationChannel{
				{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsPos, Stride: 3},
				{TargetNode: 1, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: spineRot, Stride: 4},
			},
		})
	}

	return &gltf.Document{
		Nodes:      nodes,
		Skins:      []gltf.Skin{{Joints: joints}},
		Animations: anims,
	}
}

func TestBuildAnimGraphFullAndTemplates(t *testing.T) {
	// Deliberately provide locomotion clips out of speed order (run before walk before idle)
	// to verify automatic speed-based sorting in the 1D blendspace.
	sources := []AnimGraphClipSource{
		{Path: "run.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "run", duration: 0.8, rootSpeedZ: 3.8}}, false, false)},
		{Path: "walk.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "walk", duration: 1.0, rootSpeedZ: 1.5, events: []scenecore2.GLBClipEvent{{Time: 0.25, Name: "footstep", Payload: "left"}}}}, false, false)},
		{Path: "idle.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "idle", duration: 2.0, rootSpeedZ: 0}}, false, false)},
		{Path: "jump.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "jump", duration: 0.9, endRotRad: 0.4}}, false, false)},
		{Path: "attack.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "attack", duration: 0.7, endRotRad: 0.5, events: []scenecore2.GLBClipEvent{{Time: 0.3, Name: "hit_start"}}}}, false, false)},
		{Path: "dodge.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "dodge", duration: 0.6, endRotRad: 0.3}}, false, false)},
		{Path: "block.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "block", duration: 1.0}}, false, false)},
		{Path: "hit.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "hit", duration: 0.4, endRotRad: 0.3}}, false, false)},
		{Path: "death.glb", Document: makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "death", duration: 1.2, endRotRad: 1.2}}, false, false)},
	}

	graph, err := BuildAnimGraph(sources, AnimGraphOptions{Template: AnimGraphTemplateFull})
	if err != nil {
		t.Fatalf("BuildAnimGraph(full): %v", err)
	}
	if !graph.Validation.Valid || graph.Validation.ErrorCount != 0 {
		t.Fatalf("expected valid clip set, got issues: %+v", graph.Validation.Issues)
	}
	if graph.Entry != "locomotion" {
		t.Fatalf("entry = %q, want locomotion", graph.Entry)
	}
	if len(graph.Parameters) != 9 {
		t.Fatalf("full template parameters = %d, want 9", len(graph.Parameters))
	}
	if len(graph.BlendSpaces) != 1 || graph.BlendSpaces[0].Type != "1d" {
		t.Fatalf("expected 1D locomotion blendspace, got %+v", graph.BlendSpaces)
	}
	samples := graph.BlendSpaces[0].Samples
	if len(samples) != 3 || samples[0].Clip != "idle" || samples[1].Clip != "walk" || samples[2].Clip != "run" {
		t.Fatalf("1D blendspace samples not sorted by speed: %+v", samples)
	}
	if !(samples[0].Threshold == 0 && math.Abs(samples[1].Threshold-1.5) < 1e-3 && math.Abs(samples[2].Threshold-3.8) < 1e-3) {
		t.Fatalf("unexpected blendspace thresholds: %+v", samples)
	}

	stateByName := map[string]AnimGraphState{}
	for _, st := range graph.States {
		stateByName[st.Name] = st
	}
	if stateByName["block"].BoneMask != "upper_body" {
		t.Errorf("block boneMask = %q, want upper_body", stateByName["block"].BoneMask)
	}
	if stateByName["attack"].BoneMask != "full_body" || len(stateByName["attack"].Events) != 1 || stateByName["attack"].Events[0].Name != "hit_start" {
		t.Errorf("unexpected attack state: %+v", stateByName["attack"])
	}
	if stateByName["death"].Interruptible {
		t.Errorf("death should not be interruptible")
	}

	// Locomotion template should exclude combat states.
	loco, err := BuildAnimGraph(sources, AnimGraphOptions{Template: AnimGraphTemplateLocomotion})
	if err != nil {
		t.Fatalf("BuildAnimGraph(locomotion): %v", err)
	}
	for _, st := range loco.States {
		if st.Name == "attack" || st.Name == "dodge" || st.Name == "death" {
			t.Errorf("locomotion template should not include combat state %q", st.Name)
		}
	}

	// Combat template should include combat states and exclude locomotion blendspace & jump.
	combat, err := BuildAnimGraph(sources, AnimGraphOptions{Template: AnimGraphTemplateCombat})
	if err != nil {
		t.Fatalf("BuildAnimGraph(combat): %v", err)
	}
	if len(combat.BlendSpaces) != 0 {
		t.Errorf("combat template should not include locomotion blendspace, got %+v", combat.BlendSpaces)
	}
	if combat.Entry != "idle" {
		t.Errorf("combat template entry = %q, want idle", combat.Entry)
	}
}

func TestBuildAnimGraph2DBlendSpace(t *testing.T) {
	doc := makeAnimGraphTestDoc(t, []testAnimClipSpec{
		{name: "idle", duration: 1.5},
		{name: "walk", duration: 1.0},
		{name: "run", duration: 0.8},
		{name: "strafe_l", duration: 1.0},
		{name: "strafe_r", duration: 1.0},
	}, false, false)

	graph, err := BuildAnimGraph([]AnimGraphClipSource{{Path: "all.glb", Document: doc}}, AnimGraphOptions{})
	if err != nil {
		t.Fatalf("BuildAnimGraph(2D): %v", err)
	}
	if len(graph.BlendSpaces) != 1 || graph.BlendSpaces[0].Type != "2d" {
		t.Fatalf("expected 2D blendspace when strafe clips exist, got %+v", graph.BlendSpaces)
	}
	bs := graph.BlendSpaces[0]
	if bs.ParamX != "strafe" || bs.ParamY != "speed" || len(bs.Samples) != 5 {
		t.Fatalf("unexpected 2D blendspace: %+v", bs)
	}
}

func TestBuildAnimGraphSkeletonMismatch(t *testing.T) {
	refDoc := makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "idle", duration: 1.0}}, false, false)
	badDoc := makeAnimGraphTestDoc(t, []testAnimClipSpec{{name: "walk", duration: 1.0}}, true, true)

	graph, err := BuildAnimGraph([]AnimGraphClipSource{
		{Path: "idle.glb", Document: refDoc},
		{Path: "walk.glb", Document: badDoc},
	}, AnimGraphOptions{})
	if err != nil {
		t.Fatalf("BuildAnimGraph: %v", err)
	}
	if graph.Validation.Valid || graph.Validation.ErrorCount == 0 {
		t.Fatalf("expected skeleton-mismatch error, got valid=%v issues=%+v", graph.Validation.Valid, graph.Validation.Issues)
	}
	found := false
	for _, iss := range graph.Validation.Issues {
		if iss.Code == "skeleton-mismatch" && iss.Severity == "error" && iss.Clip == "walk" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing skeleton-mismatch issue: %+v", graph.Validation.Issues)
	}
	if len(graph.Clips[1].MissingBones) != 1 || graph.Clips[1].MissingBones[0] != "Head" {
		t.Errorf("walk missingBones = %v, want [Head]", graph.Clips[1].MissingBones)
	}
	if len(graph.Clips[1].ExtraBones) != 1 || graph.Clips[1].ExtraBones[0] != "Tail" {
		t.Errorf("walk extraBones = %v, want [Tail]", graph.Clips[1].ExtraBones)
	}
}

func TestBuildAnimGraphLoopDiscontinuityAndRootMotionParity(t *testing.T) {
	doc := makeAnimGraphTestDoc(t, []testAnimClipSpec{
		{name: "idle", duration: 1.0, rootSpeedZ: 0, endRotRad: 0},
		{name: "walk", duration: 1.0, rootSpeedZ: 1.4, endRotRad: 0.45}, // non-seamless cyclic clip + root motion
		{name: "run", duration: 0.8, rootSpeedZ: 0, endRotRad: 0},       // in-place -> parity warning
	}, false, false)

	graph, err := BuildAnimGraph([]AnimGraphClipSource{{Path: "set.glb", Document: doc}}, AnimGraphOptions{LoopTol: 0.05})
	if err != nil {
		t.Fatalf("BuildAnimGraph: %v", err)
	}
	if graph.Validation.Valid {
		t.Fatalf("expected loop-discontinuity error, got valid=true")
	}
	var hasLoopErr, hasParityWarn bool
	for _, iss := range graph.Validation.Issues {
		if iss.Code == "loop-discontinuity" && iss.Severity == "error" && iss.Clip == "walk" {
			hasLoopErr = true
		}
		if iss.Code == "root-motion-parity" && iss.Severity == "warning" {
			hasParityWarn = true
		}
	}
	if !hasLoopErr {
		t.Errorf("expected loop-discontinuity error on walk, got %+v", graph.Validation.Issues)
	}
	if !hasParityWarn {
		t.Errorf("expected root-motion-parity warning, got %+v", graph.Validation.Issues)
	}

	// Raising LoopTol above 0.45 clears the loop error.
	relaxed, err := BuildAnimGraph([]AnimGraphClipSource{{Path: "set.glb", Document: doc}}, AnimGraphOptions{LoopTol: 0.6})
	if err != nil {
		t.Fatalf("BuildAnimGraph(relaxed): %v", err)
	}
	if !relaxed.Validation.Valid {
		t.Errorf("expected valid with LoopTol=0.6, got issues: %+v", relaxed.Validation.Issues)
	}
}

func TestBuildAnimGraphMermaidAndDeterminism(t *testing.T) {
	doc := makeAnimGraphTestDoc(t, []testAnimClipSpec{
		{name: "idle", duration: 2.0},
		{name: "walk", duration: 1.0, rootSpeedZ: 1.4},
		{name: "run", duration: 0.8, rootSpeedZ: 3.2},
		{name: "attack", duration: 0.7, endRotRad: 0.4},
		{name: "hit", duration: 0.4, endRotRad: 0.2},
		{name: "death", duration: 1.1, endRotRad: 1.0},
	}, false, false)

	g1, err := BuildAnimGraph([]AnimGraphClipSource{{Path: "hero.glb", Document: doc}}, AnimGraphOptions{})
	if err != nil {
		t.Fatalf("BuildAnimGraph #1: %v", err)
	}
	g2, err := BuildAnimGraph([]AnimGraphClipSource{{Path: "hero.glb", Document: doc}}, AnimGraphOptions{})
	if err != nil {
		t.Fatalf("BuildAnimGraph #2: %v", err)
	}

	j1, _ := json.Marshal(g1)
	j2, _ := json.Marshal(g2)
	if string(j1) != string(j2) {
		t.Fatalf("BuildAnimGraph JSON not deterministic:\n%s\nvs\n%s", j1, j2)
	}

	m1 := FormatAnimGraphMermaid(g1)
	m2 := FormatAnimGraphMermaid(g2)
	if m1 != m2 {
		t.Fatalf("FormatAnimGraphMermaid not deterministic")
	}
	for _, want := range []string{"stateDiagram-v2", "[*] --> locomotion", "locomotion --> attack", "any_state --> death", "death --> [*]"} {
		if !strings.Contains(m1, want) {
			t.Errorf("mermaid output missing %q:\n%s", want, m1)
		}
	}
}
