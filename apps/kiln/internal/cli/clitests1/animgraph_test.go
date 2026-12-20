package clitests1

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func checkGraphFile(t *testing.T, path string) (int, []diag.Diagnostic) {
	t.Helper()
	code, st, _ := clitest1.RunCapture(t, "check", path, "-json")
	var r clicore.JSONResult
	clitest1.DecodeOne(t, st, &r)
	return code, r.Diagnostics
}

// TestCheckAnimGraph checks that kiln check validates an animation graph against its model with NSGo Game's loader, locating a clip the model lacks and a missing model in the graph file.
func TestCheckAnimGraph(t *testing.T) {
	dir := clitest4.GraphRig(t)
	graph := filepath.Join(dir, "hero.animgraph.yaml")
	if code, ds := checkGraphFile(t, graph); code != clicore.ExitOK || len(ds) != 0 {
		t.Fatalf("check of a valid graph: exit %d, %+v", code, ds)
	}

	bad := filepath.Join(dir, "bad.animgraph.yaml")
	clitest1.WriteTestFile(t, bad, strings.Replace(clitest1.HeroGraph, "clip: run}", "clip: jog}", 1))
	code, ds := checkGraphFile(t, bad)
	if code != clicore.ExitFailed || len(ds) != 1 || ds[0].Code != diag.CodeAnimParse || ds[0].File != bad || ds[0].Line != 19 || !strings.Contains(ds[0].Message, "jog") {
		t.Fatalf("check of a graph naming a clip the model lacks: exit %d, %+v; want one anim-parse error on line 19 naming jog", code, ds)
	}

	if err := os.Mkdir(filepath.Join(dir, "anims"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "anims", "lost.animgraph.yaml")
	clitest1.WriteTestFile(t, sub, strings.Replace(clitest1.HeroGraph, "model: rig.glb", "model: models/rig.glb", 1))
	code, ds = checkGraphFile(t, sub)
	if code != clicore.ExitFailed || len(ds) != 1 || ds[0].Code != diag.CodeMissingAsset || ds[0].Line != 3 {
		t.Fatalf("check of a graph whose model is missing: exit %d, %+v; want one missing-asset error on line 3", code, ds)
	}
	// A model path from a directory above the graph, such as the project root, resolves.
	up := filepath.Join(dir, "anims", "up.animgraph.yaml")
	clitest1.WriteTestFile(t, up, clitest1.HeroGraph)
	if code, ds := checkGraphFile(t, up); code != clicore.ExitOK || len(ds) != 0 {
		t.Fatalf("check of a graph naming its model from the directory above: exit %d, %+v", code, ds)
	}
}

// TestClipGraph checks kiln clip graph: a sweep of the speed blend space starts at the idle pose, a -state plays that state's clip, a bool parameter takes the graph's transition, and the written clip plays in a cutscene.
func TestClipGraph(t *testing.T) {
	dir := clitest4.GraphRig(t)
	graph := filepath.Join(dir, "hero.animgraph.yaml")

	sweep := clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-set", "speed=0:3", "-duration", "2", "-name", "sweep").Graph
	if sweep == nil || sweep.Frames != 61 || sweep.Duration != 2 || !slices.Equal(sweep.States["base"], []string{"locomotion"}) {
		t.Fatalf("sweep report = %+v, want 61 frames over 2 s in locomotion", sweep)
	}
	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	idle0, sweep0 := g.Pose(t, "idle", 0), g.Pose(t, "sweep", 0)
	for name, p := range idle0 {
		if !sweep0[name].ApproxEqual(p, 1e-4) {
			t.Errorf("sweep at speed 0 has %s at %v, want the idle's %v", name, sweep0[name], p)
		}
	}
	if end := g.Pose(t, "sweep", 2); end["foot_l"].ApproxEqual(g.Pose(t, "idle", 2)["foot_l"], 1e-3) {
		t.Error("sweep at speed 3 still holds the idle's left foot")
	}

	rest := clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-state", "resting", "-duration", "1").Graph
	if !slices.Equal(rest.States["base"], []string{"resting"}) {
		t.Fatalf("-state resting played %v", rest.States)
	}
	g = clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	for _, at := range []float64{0, 0.5, 1} {
		want, got := g.Pose(t, "idle", at), g.Pose(t, "resting", at)
		for name, p := range want {
			if !got[name].ApproxEqual(p, 1e-4) {
				t.Errorf("resting at %g s has %s at %v, want the idle's %v", at, name, got[name], p)
			}
		}
	}

	switched := clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-set", "rest=true", "-duration", "1", "-name", "settle").Graph
	if !slices.Equal(switched.States["base"], []string{"locomotion", "resting"}) {
		t.Fatalf("-set rest=true played %v, want locomotion then resting", switched.States)
	}

	if _, _, c := clitest3.PlayClip(t, dir, "sweep", 2*time.Second); c.Frames != 60 {
		t.Fatalf("a cutscene playing the sweep has %d frames at 30 fps, want 60", c.Frames)
	}

	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-set", "pace=1"}, `no parameter "pace"`},
		{[]string{"-set", "rest=1"}, "takes true or false"},
		{[]string{"-state", "fly"}, "no machine layer"},
	} {
		code, st, _ := clitest1.RunCapture(t, append(append([]string{"clip", "graph", "-graph", graph, "-json"}, tc.args...), rig)...)
		var r clispatial.ClipResult
		clitest1.DecodeOne(t, st, &r)
		if code != clicore.ExitFailed || !strings.Contains(r.Error, tc.want) {
			t.Errorf("clip graph %v: exit %d, error %q; want one containing %q", tc.args, code, r.Error, tc.want)
		}
	}
}

func TestClipGraphEvents(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "jump")
	graph := filepath.Join(dir, "jump.animgraph.yaml")
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
root:
  layers:
    - name: base
      machine:
        entry: air
        states:
          - {name: air, clip: jump, loop: true}
`)
	clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-duration", "2.5", "-fps", "10", "-name", "repeat")
	events := clitest1.ClipEvents(t, dir, "repeat")
	if len(events) != 4 {
		t.Fatalf("jump events = %+v", events)
	}
	for i, at := range []float32{.5, .9, 1.8, 2.3} {
		if events[i].Name != []string{"takeoff", "land"}[i%2] || events[i].Time != at {
			t.Fatalf("jump events = %+v", events)
		}
	}
}

func TestClipGraphLayerFootsteps(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-in-place", "-cadence", "120")
	clitest3.ClipRun(t, dir, "mirror", "-clip", "walk", "-name", "opposite")
	graph := filepath.Join(dir, "steps.animgraph.yaml")
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
root:
  layers:
    - name: base
      machine:
        entry: forward
        states:
          - {name: forward, clip: walk, speed: 2}
    - name: overlay
      machine:
        entry: other
        states:
          - {name: other, clip: opposite, speed: 2}
`)
	rep := clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-duration", "0.4", "-fps", "10", "-name", "paired").Graph
	events := clitest1.ClipEvents(t, dir, "paired")
	if len(events) != 4 || len(rep.Events) != 4 {
		t.Fatalf("steps = %+v, report %+v", events, rep.Events)
	}
	for i, side := range []string{"left", "right", "right", "left"} {
		e, r := events[i], rep.Events[i]
		if e.Name != "footstep" || e.Payload != side || e.Time != []float32{.1, .3}[i/2] || r.Name != e.Name || r.Payload != e.Payload || r.Time != e.Time {
			t.Fatalf("steps = %+v, report %+v", events, rep.Events)
		}
	}
}

func TestClipGraphMorphs(t *testing.T) {
	dir, node := clitest4.FaceClipRig(t)
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	graph := filepath.Join(dir, "face.animgraph.yaml")
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
params:
  - {name: amount, type: float}
root:
  layers:
    - name: base
      machine:
        entry: mix
        states:
          - name: mix
            blend1d:
              param: amount
              samples:
                - {at: 0, clip: idle}
                - {at: 1, clip: face}
`)
	clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-set", "amount=0:1", "-duration", "1", "-fps", "24", "-name", "ramp")
	doc := clitest2.LoadGLBDoc(t, filepath.Join(dir, "rig.glb"))
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "ramp" })
	if ai < 0 {
		t.Fatal("missing graph clip")
	}
	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	end, bind := g.Pose(t, "ramp", 1), g.Pose(t, "face", 1)
	for _, joint := range clitest1.ClipJoints {
		if !end[joint].ApproxEqual(bind[joint], 1e-5) {
			t.Fatalf("face-only endpoint moved %s from %v to %v", joint, bind[joint], end[joint])
		}
	}
	for i, want := range [][3]float32{{}, {.125, 0, .025}, {.5, 0, .1}, {.375, .1875, .45}} {
		at := float32(i) / 4
		got, ok := gltf.SampleMorphWeights(doc.Animations[ai], node, at, nil)
		if !ok || !slices.EqualFunc(got, want[:], func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-5 }) {
			t.Fatalf("at %g got %v, want %v", at, got, want)
		}
	}
}

func TestClipGraphStepHold(t *testing.T) {
	dir := clitest3.ClipRig(t)
	path := filepath.Join(dir, "rig.glb")
	doc := clitest2.LoadGLBDoc(t, path)
	pelvis := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "pelvis" })
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	head := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "head" })
	hold := scenecore4.GLBNodeAnimation{Name: "hold", Times: []float32{0, .5, 1}, Channels: []scenecore2.GLBNodeChannel{
		{Node: pelvis, Path: "translation", Interpolation: "STEP", Values: []float32{0, .92, 0, .3, .92, 0, 0, .92, 0}},
		{Node: head, Path: "translation", Interpolation: "LINEAR", Times: []float32{0, .375, 1}, Values: []float32{0, .34, 0, .12, .34, 0, 0, .34, 0}},
		{Node: pelvis, Path: "scale", Interpolation: "CUBICSPLINE", Times: []float32{0, 1}, Values: []float32{0, 0, 0, 1, 1, 1, 2, 0, 0, 0, 0, 0, 1, 1, 1, 0, 0, 0}},
	}}
	data, _, err = scenecore6.AppendGLBAnimations(data, []scenecore4.GLBNodeAnimation{hold})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	graph := filepath.Join(dir, "hold.animgraph.yaml")
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
root:
  layers:
    - name: body
      machine:
        entry: hold
        states:
          - {name: hold, clip: hold, loop: false}
`)
	clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-duration", "1", "-fps", "24", "-name", "baked")
	p := clitest4.NewGLBPoser(t, path)
	animation := func(doc *gltf.Document, name string) gltf.Animation {
		t.Helper()
		for _, a := range doc.Animations {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("missing clip %s", name)
		return gltf.Animation{}
	}
	baked := animation(p.Doc, "baked")
	for _, source := range hold.Channels {
		i := slices.IndexFunc(baked.Channels, func(c gltf.AnimationChannel) bool {
			return string(c.Path) == source.Path && c.TargetNode == source.Node
		})
		if i < 0 || string(baked.Channels[i].Interpolation) != source.Interpolation || !slices.Equal(baked.Channels[i].Values, source.Values) {
			t.Fatalf("lost original keys for %s", source.Path)
		}
	}
	for frame := range 97 {
		at := float64(frame) / 96
		want := p.Pose(t, "hold", at)["pelvis"]
		got := p.Pose(t, "baked", at)["pelvis"]
		if !got.ApproxEqual(want, 1e-5) || (frame == 24 && want.X != 0) {
			t.Fatalf("frame %d pelvis %v, want held source %v", frame, got, want)
		}
	}

	// Both half-second switches fall between samples on the 3 fps grid.
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
root:
  layers:
    - {name: body, clip: hold, loop: true}
`)
	clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-duration", "1.75", "-fps", "3", "-name", "repeat")
	p = clitest4.NewGLBPoser(t, path)
	for _, at := range []float64{.49, .5, .99, 1, 1.49, 1.5, 1.75} {
		want := p.Pose(t, "hold", math.Mod(at, 1))["pelvis"]
		if got := p.Pose(t, "repeat", at)["pelvis"]; !got.ApproxEqual(want, 1e-5) {
			t.Fatalf("loop at %g got %v, want %v", at, got, want)
		}
	}
	clitest1.WriteTestFile(t, graph, `type: animgraph
version: 1
model: rig.glb
root:
  layers:
    - name: body
      machine:
        entry: fast
        states:
          - {name: fast, clip: hold, speed: 2, loop: false}
`)
	clitest3.ClipRun(t, dir, "graph", "-graph", graph, "-duration", "1", "-fps", "24", "-name", "fast")
	p = clitest4.NewGLBPoser(t, path)
	if got := p.Pose(t, "fast", .25)["pelvis"]; !got.ApproxEqual(p.Pose(t, "hold", .5)["pelvis"], 1e-5) {
		t.Fatalf("retimed graph overwritten by source: %v", got)
	}

	clitest3.ClipRun(t, dir, "retime", "-clip", "hold", "-speed", "0.5", "-trim", "0.125,0.875", "-fps", "3", "-name", "slow")
	clitest3.ClipRun(t, dir, "retime", "-clip", "hold", "-speed", "2", "-fps", "3", "-name", "double")
	clitest3.ClipRun(t, dir, "retime", "-clip", "hold", "-trim", "0.6,0.9", "-fps", "3", "-name", "late")
	p = clitest4.NewGLBPoser(t, path)
	for _, tc := range []struct {
		name                 string
		start, speed, length float64
	}{
		{"slow", .125, .5, 1.5}, {"double", 0, 2, .5}, {"fast", 0, 2, 1}, {"late", .6, 1, .3},
	} {
		for i := range 129 {
			at := tc.length * float64(i) / 128
			sample := func(name string, at float64) (float32, float32, float32) {
				p.Pose(t, name, at)
				tr := p.Player.LocalTransform(pelvis)
				return tr.Pos.X, tr.Scale.X, p.Player.LocalTransform(head).Pos.X
			}
			x, scale, headX := sample(tc.name, at)
			wantX, wantScale, wantHead := sample("hold", tc.start+at*tc.speed)
			if math.Abs(float64(headX-wantHead)) > 1e-5 {
				t.Errorf("%s at %g: head %g, want %g", tc.name, at, headX, wantHead)
				break
			}
			if x != wantX || math.Abs(float64(scale-wantScale)) > 1e-5 {
				t.Errorf("%s at %g: pelvis (%g, %g), want (%g, %g)", tc.name, at, x, scale, wantX, wantScale)
				break
			}
		}
	}
}

// TestAnimGraphCLIDirectoryAndMermaid verifies kiln animgraph on a directory of separate
// locomotion + combat .glb files: speed-ordered 1D blendspace, combat states, -o animgraph.json,
// -mermaid stateDiagram-v2 export, and byte-exact determinism.
func TestAnimGraphCLIDirectoryAndMermaid(t *testing.T) {
	baseDir := clitest3.ClipRig(t)
	rigPath := filepath.Join(baseDir, "rig.glb")
	clipsDir := filepath.Join(t.TempDir(), "clips")
	if err := os.MkdirAll(clipsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Generate separate .glb clip files in clipsDir using kiln clip.
	genClip := func(op, filename string, extra ...string) {
		t.Helper()
		args := append([]string{"clip", op, rigPath, "-o", filepath.Join(clipsDir, filename)}, extra...)
		code, _, errOut := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v failed (exit %d): %s", args, code, errOut)
		}
	}
	genClip("idle", "idle.glb", "-duration", "2")
	genClip("walk", "walk.glb")
	genClip("run", "run.glb")
	genClip("jump", "jump.glb")
	genClip("attack", "attack.glb")
	genClip("block", "block.glb")
	genClip("dodge", "dodge.glb")
	genClip("death", "death.glb")

	outJSON1 := filepath.Join(t.TempDir(), "animgraph1.json")
	outMMD1 := filepath.Join(t.TempDir(), "graph1.mmd")
	code, st, errOut := clitest1.RunCapture(t, "animgraph", clipsDir, "-template", "full", "-o", outJSON1, "-mermaid", outMMD1, "-strict", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln animgraph failed (exit %d): stderr=%s stdout=%s", code, errOut, st)
	}
	var res clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &res)
	if !res.OK || res.AnimGraphDocument == nil {
		t.Fatalf("expected ok result, got %+v", res)
	}
	if !res.Validation.Valid || res.Validation.ErrorCount != 0 {
		t.Fatalf("expected valid clip set, got issues: %+v", res.Validation.Issues)
	}
	if res.Entry != "locomotion" {
		t.Fatalf("entry = %q, want locomotion", res.Entry)
	}
	if len(res.BlendSpaces) != 1 || res.BlendSpaces[0].Type != "1d" {
		t.Fatalf("expected 1D blendspace, got %+v", res.BlendSpaces)
	}
	samples := res.BlendSpaces[0].Samples
	if len(samples) != 3 || samples[0].Clip != "idle" || samples[1].Clip != "walk" || samples[2].Clip != "run" {
		t.Fatalf("expected speed-ordered [idle, walk, run], got %+v", samples)
	}
	if !(samples[0].Threshold < samples[1].Threshold && samples[1].Threshold < samples[2].Threshold) {
		t.Fatalf("expected strictly ascending measured speeds, got %+v", samples)
	}

	// Verify exported JSON and Mermaid files exist and are valid.
	jsonBytes1, err := os.ReadFile(outJSON1)
	if err != nil {
		t.Fatalf("read %s: %v", outJSON1, err)
	}
	var exported map[string]any
	if err := json.Unmarshal(jsonBytes1, &exported); err != nil {
		t.Fatalf("exported JSON invalid: %v", err)
	}
	mmdBytes1, err := os.ReadFile(outMMD1)
	if err != nil {
		t.Fatalf("read %s: %v", outMMD1, err)
	}
	mmdStr := string(mmdBytes1)
	for _, want := range []string{"stateDiagram-v2", "[*] --> locomotion", "locomotion --> attack", "locomotion --> jump", "any_state --> death", "death --> [*]"} {
		if !strings.Contains(mmdStr, want) {
			t.Errorf("mermaid output missing %q:\n%s", want, mmdStr)
		}
	}

	// Determinism check: second run must produce byte-identical JSON and Mermaid.
	outJSON2 := filepath.Join(t.TempDir(), "animgraph2.json")
	outMMD2 := filepath.Join(t.TempDir(), "graph2.mmd")
	code, _, errOut = clitest1.RunCapture(t, "animgraph", clipsDir, "-template", "full", "-o", outJSON2, "-mermaid", outMMD2, "-strict")
	if code != clicore.ExitOK {
		t.Fatalf("second run failed (exit %d): %s", code, errOut)
	}
	jsonBytes2, _ := os.ReadFile(outJSON2)
	mmdBytes2, _ := os.ReadFile(outMMD2)
	if string(jsonBytes1) != string(jsonBytes2) {
		t.Fatalf("exported animgraph.json is not deterministic")
	}
	if string(mmdBytes1) != string(mmdBytes2) {
		t.Fatalf("exported mermaid diagram is not deterministic")
	}
}

// TestAnimGraphCLIStrictLoopAndSkeletonMismatch verifies that kiln animgraph flags
// non-seamless cyclic clips and skeleton mismatches, and exits non-zero under -strict.
func TestAnimGraphCLIStrictLoopAndSkeletonMismatch(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rigPath := filepath.Join(dir, "rig.glb")

	// Build a valid idle clip and a broken (trimmed mid-cycle) walk clip in separate files.
	idlePath := filepath.Join(dir, "idle.glb")
	walkRawPath := filepath.Join(dir, "walk_raw.glb")
	walkBrokenPath := filepath.Join(dir, "walk.glb")

	if code, _, errOut := clitest1.RunCapture(t, "clip", "idle", rigPath, "-duration", "2", "-o", idlePath); code != clicore.ExitOK {
		t.Fatalf("clip idle failed: %s", errOut)
	}
	if code, _, errOut := clitest1.RunCapture(t, "clip", "walk", rigPath, "-in-place", "-o", walkRawPath); code != clicore.ExitOK {
		t.Fatalf("clip walk failed: %s", errOut)
	}
	// Trim walk to [0, 0.35] so its end pose does not match its start pose.
	if code, _, errOut := clitest1.RunCapture(t, "clip", "retime", walkRawPath, "-clip", "walk", "-trim", "0,0.35", "-name", "walk", "-o", walkBrokenPath); code != clicore.ExitOK {
		t.Fatalf("clip retime failed: %s", errOut)
	}

	// Without -strict: succeeds (exit 0) while reporting the loop-discontinuity error.
	code, st, errOut := clitest1.RunCapture(t, "animgraph", idlePath, walkBrokenPath, "-loop-tol", "0.05", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("non-strict animgraph exited %d: %s", code, errOut)
	}
	var res clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &res)
	if !res.OK || res.Validation.Valid || res.Validation.ErrorCount == 0 {
		t.Fatalf("expected validation error in non-strict mode, got %+v", res.Validation)
	}

	// With -strict: exits ExitFailed (1) and writes one JSON doc with ok=false.
	code, st, _ = clitest1.RunCapture(t, "animgraph", idlePath, walkBrokenPath, "-loop-tol", "0.05", "-strict", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("strict animgraph exited %d, want ExitFailed (%d)", code, clicore.ExitFailed)
	}
	var strictRes clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &strictRes)
	if strictRes.OK || strictRes.Error == "" {
		t.Fatalf("expected ok=false and error in strict mode, got %+v", strictRes.JSONResult)
	}

	// Skeleton mismatch: rename joints on walk_raw to mixamo convention and compare against idle.
	mixamoWalk := filepath.Join(dir, "walk_mixamo.glb")
	if code, _, errOut := clitest1.RunCapture(t, "retargetmap", walkRawPath, "-to", "mixamo", "-o", mixamoWalk); code != clicore.ExitOK {
		t.Fatalf("retargetmap -to mixamo failed: %s", errOut)
	}
	code, st, _ = clitest1.RunCapture(t, "animgraph", idlePath, mixamoWalk, "-strict", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("strict animgraph with skeleton mismatch exited %d, want ExitFailed", code)
	}
	var mismatchRes clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &mismatchRes)
	foundMismatch := false
	for _, iss := range mismatchRes.Validation.Issues {
		if iss.Code == "skeleton-mismatch" && iss.Severity == "error" {
			foundMismatch = true
		}
	}
	if !foundMismatch {
		t.Fatalf("expected skeleton-mismatch issue, got %+v", mismatchRes.Validation.Issues)
	}
}

// TestAnimGraphCLINSGo checks that kiln animgraph -format nsgo writes an NSGo Game graph that kiln check loads against the rig, naming the rig from the project root above the graph, and that clips the rig lacks fail without writing a graph.
func TestAnimGraphCLINSGo(t *testing.T) {
	dir := clitest4.GraphRig(t)
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "anims", "hero.animgraph.yaml")
	if err := os.Mkdir(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	code, st, errOut := clitest1.RunCapture(t, "animgraph", "-format", "nsgo", "-rig", rig, "-template", "locomotion", "-o", out, "-json")
	var res clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &res)
	if code != clicore.ExitOK || res.NSGo == nil || res.Output != out {
		t.Fatalf("animgraph -format nsgo: exit %d %+v\n%s", code, res, errOut)
	}
	if res.NSGo.Model != "rig.glb" || !slices.Equal(res.NSGo.States, []string{"locomotion"}) || res.NSGo.ErrorCount != 0 {
		t.Fatalf("nsgo graph %+v, want model rig.glb and the locomotion state", res.NSGo)
	}
	if code, ds := checkGraphFile(t, out); code != clicore.ExitOK || len(ds) != 0 {
		t.Fatalf("check of the written graph: exit %d, %+v", code, ds)
	}

	missing := filepath.Join(dir, "knight.animgraph.yaml")
	code, st, _ = clitest1.RunCapture(t, "animgraph", clitest2.RetargetKnight, "-format", "nsgo", "-rig", rig, "-template", "locomotion", "-o", missing, "-json")
	res = clicore.AnimgraphResult{}
	clitest1.DecodeOne(t, st, &res)
	if code != clicore.ExitFailed || res.NSGo == nil || res.NSGo.ErrorCount == 0 {
		t.Fatalf("clips the rig lacks: exit %d %+v, want a failure", code, res.NSGo)
	}
	for _, iss := range res.NSGo.Issues {
		if iss.Severity == "error" && iss.Code != "missing-clip" {
			t.Errorf("unexpected error %+v", iss)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("a graph with missing clips was written: %v", err)
	}

	for _, args := range [][]string{{"-format", "nsgo", rig}, {"-rig", rig, rig}, {"-format", "unity", rig}, {"-format", "nsgo", "-rig", rig, "-o", filepath.Join(dir, "x.json")}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animgraph"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("animgraph %v: exit %d, want a usage error", args, code)
		}
	}
}

// TestAnimGraphCLIModifiers writes every -modifiers kind into the graph of kiln rig's clothed humanoid with hair and skirt chains and reads it back as the game will: NSGo Game's parser and validator take it, anim3d binds it to the rig, every bone it names is in the rig, each IK chain runs from parent to child without a gap with a hinge at the elbow or knee and a cone at the shoulder or hip within the ragdoll's limits, and the springs come from the rig's VRMC_springBone setup. Played on the idle, the look-at turns the head to face a target 30 degrees to its side, foot placement lifts the foot over a 10 cm step onto it and keeps the other on the floor, both held to testdata/golden-pose/animgraph-modifiers.pose.json at 1e-4 (t 0 before the modifiers, t 1 after), and an arm's IK, solved by CCD within its limits, brings the hand to within 1 cm of a target the limits allow, its elbow inside its hinge. Without a skin's spring setup -modifiers springs is an error, and an unknown kind or -modifiers without -format nsgo is a usage error.
func TestAnimGraphCLIModifiers(t *testing.T) {
	dir := t.TempDir()
	rig, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"), "-chains", "hair,skirt")
	if code, r := clitest3.ClipOn(t, rig, "idle", "-duration", "2"); code != clicore.ExitOK {
		t.Fatalf("clip idle: exit %d %s", code, r.Error)
	}
	out := filepath.Join(dir, "hero.animgraph.yaml")
	code, st, errOut := clitest1.RunCapture(t, "animgraph", "-format", "nsgo", "-rig", rig, "-template", "locomotion", "-modifiers", "springs, lookat,ik,foot", "-o", out, "-json")
	var res clicore.AnimgraphResult
	clitest1.DecodeOne(t, st, &res)
	if code != clicore.ExitOK || res.NSGo == nil || res.Output != out {
		t.Fatalf("animgraph -modifiers: exit %d %+v\n%s", code, res.NSGo, errOut)
	}
	wantMods := []string{"footPlacement", "leftHandIK", "rightHandIK", "leftFootIK", "rightFootIK", "lookAt", "springBones"}
	if !slices.Equal(res.NSGo.Modifiers, wantMods) {
		t.Fatalf("modifiers %v, want %v", res.NSGo.Modifiers, wantMods)
	}
	for _, iss := range res.NSGo.Issues {
		if strings.Contains(iss.Code, "joint-limit") || strings.HasPrefix(iss.Code, "no-") {
			t.Errorf("unexpected issue %+v", iss)
		}
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	ag, err := resource.ParseAs[*resource.AnimGraph](data)
	if err != nil {
		t.Fatal(err)
	}
	if err := ag.Validate(); err != nil {
		t.Fatal(err)
	}
	doc := clitest1.LoadDoc(t, rig)
	r, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	idx := func(name string) int {
		t.Helper()
		i, ok := r.BoneIndex(name)
		if !ok {
			t.Fatalf("the graph names bone %q, which the rig lacks", name)
		}
		return i
	}
	var limits map[string]resource.AnimGraphJointLimit
	var lookAt *resource.AnimGraphLookAt
	for _, m := range ag.Modifiers {
		switch {
		case m.FootPlacement != nil:
			fp := m.FootPlacement
			if idx(fp.Pelvis); len(fp.Feet) != 2 {
				t.Fatalf("footPlacement %+v, want two feet", fp)
			}
			for _, f := range fp.Feet {
				if r.Parent(idx(f.Foot)) != idx(f.LowerLeg) || r.Parent(idx(f.LowerLeg)) != idx(f.UpperLeg) || f.FootHeight <= 0.02 || f.FootHeight > 0.2 {
					t.Errorf("foot %+v is not a contiguous leg with the ankle a few cm over the floor", f)
				}
			}
		case m.ChainIK != nil:
			ch := m.ChainIK
			chain, ok := r.Chain(ch.Root, ch.Tip)
			if !ok || len(chain) != 3 || r.Parent(chain[1]) != chain[0] || r.Parent(chain[2]) != chain[1] {
				t.Fatalf("%s: %s..%s is chain %v, want three contiguous bones", m.Name, ch.Root, ch.Tip, chain)
			}
			if len(ch.Limits) != 2 || ch.Limits[0].Bone != ch.Root || ch.Limits[1].Bone != r.BoneName(chain[1]) {
				t.Fatalf("%s limits %+v, want the root's and the middle bone's", m.Name, ch.Limits)
			}
			root, mid := ch.Limits[0], ch.Limits[1]
			if len(root.Axis) != 0 || root.MaxAngle <= 0.5 || root.MaxAngle > math.Pi {
				t.Errorf("%s: shoulder or hip limit %+v, want a cone", m.Name, root)
			}
			if len(mid.Axis) != 3 || math.Abs(math.Hypot(float64(mid.Axis[0]), math.Hypot(float64(mid.Axis[1]), float64(mid.Axis[2])))-1) > 1e-3 || mid.MinAngle > 0 || mid.MaxAngle < 1.5 || mid.MaxAngle > math.Pi {
				t.Errorf("%s: elbow or knee limit %+v, want a hinge bending well over 90 degrees", m.Name, mid)
			}
			if limits == nil {
				limits = map[string]resource.AnimGraphJointLimit{}
			}
			limits[m.Name] = mid
		case m.LookAt != nil:
			lookAt = m.LookAt
			idx(lookAt.Bone)
			if lookAt.MaxYaw <= 0.3 || lookAt.MaxYaw > math.Pi || lookAt.MaxPitch <= 0.2 || lookAt.MaxPitch > math.Pi/2 {
				t.Errorf("lookAt %+v, want the head's ragdoll twist and swing", lookAt)
			}
		case m.SpringBones != nil:
			if !m.SpringBones.FromGLTF {
				t.Errorf("springBones %+v, want them from the rig's VRMC_springBone", m.SpringBones)
			}
		}
	}

	g, err := anim3d.ParseGraph(data, doc)
	if err != nil {
		t.Fatal(err)
	}
	// world is each joint's world transform under pose, with the model at the origin.
	world := func(pose anim3d.Pose) []math3d.Transform {
		w := make([]math3d.Transform, len(pose.Joints))
		done := make([]bool, len(pose.Joints))
		var at func(i int) math3d.Transform
		at = func(i int) math3d.Transform {
			if !done[i] {
				w[i] = pose.Joints[i]
				if p := r.Parent(i); p >= 0 {
					w[i] = at(p).Mul(w[i])
				}
				done[i] = true
			}
			return w[i]
		}
		for i := range w {
			at(i)
		}
		return w
	}
	head := idx(lookAt.Bone)
	fwdLocal := math3d.Vec3{X: lookAt.Forward[0], Y: lookAt.Forward[1], Z: lookAt.Forward[2]}
	golden := func(tm float64, w []math3d.Transform) clitest4.RetargetPoseAt {
		at := clitest4.RetargetPoseAt{T: tm}
		for _, name := range []string{"Hips", "Head", "LeftFoot", "RightFoot"} {
			p := w[idx(name)].Pos
			at.Nodes = append(at.Nodes, clitest2.RetargetPoseNode{Name: name, Pos: [3]float32{p.X, p.Y, p.Z}})
		}
		// HeadAim is 10 cm along the way the head faces.
		aim := w[head].Pos.Add(w[head].Rot.RotateVec3(fwdLocal).Norm().Scale(0.1))
		at.Nodes = append(at.Nodes, clitest2.RetargetPoseNode{Name: "HeadAim", Pos: [3]float32{aim.X, aim.Y, aim.Z}})
		return at
	}

	idle := g.Update(0).Clone()
	before := world(idle)
	// The target is 1 m from the head at its height, 30 degrees round from the way the model faces (+Z) toward +X.
	sin, cos := float32(math.Sin(math.Pi/6)), float32(math.Cos(math.Pi/6))
	target := before[head].Pos.Add(math3d.Vec3{X: sin, Z: cos})
	g.SetModifierTarget(lookAt.Bone, target)
	// The floor is 10 cm higher on the +X side, under the left foot.
	const step = 0.1
	ground := func(x float32) float32 {
		if x > 0 {
			return step
		}
		return 0
	}
	g.SetFootPlacementRay(func(from, to math3d.Vec3) (math3d.Vec3, math3d.Vec3, bool) {
		y := ground(from.X)
		if y > from.Y || y < to.Y {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		return math3d.Vec3{X: from.X, Y: y, Z: from.Z}, math3d.Vec3{Y: 1}, true
	})
	posed := g.ApplyModifiers(idle, math3d.Mat4Identity(), 0).Clone()
	after := world(posed)

	face := after[head].Rot.RotateVec3(fwdLocal).Norm()
	if want := target.Sub(after[head].Pos).Norm(); face.Dot(want) < 0.9995 {
		t.Errorf("the head faces %v, want toward the target %v", face, want)
	}
	if rest := before[head].Rot.RotateVec3(fwdLocal).Norm(); rest.Dot(face) > 0.9 {
		t.Errorf("the head barely turned: from %v to %v", rest, face)
	}
	for _, f := range ag.Modifiers[0].FootPlacement.Feet {
		foot := idx(f.Foot)
		x := before[foot].Pos.X
		if got, want := after[foot].Pos.Y, ground(x)+f.FootHeight; math.Abs(float64(got-want)) > 1e-3 {
			t.Errorf("%s at x %.3f ends at height %.4f, want the floor's %.2f plus its foot height %.4f", f.Foot, x, got, ground(x), f.FootHeight)
		}
	}
	if lifted := after[idx("LeftFoot")].Pos.Y - before[idx("LeftFoot")].Pos.Y; before[idx("LeftFoot")].Pos.X <= 0 || lifted < step/2 {
		t.Errorf("the left foot at x %.3f lifted %.4f m, want it on the +X side and onto the step", before[idx("LeftFoot")].Pos.X, lifted)
	}
	clitest4.AssertPoseGolden(t, filepath.Join("testdata", "golden-pose", "animgraph-modifiers.pose.json"), []clitest4.RetargetPoseAt{golden(0, before), golden(1, after)})

	// The left arm's IK, alone: its hand reaches from the idle for a point with the elbow bent a little forward of the rest pose, which the shoulder's cone and the elbow's hinge, measured from the rest pose, both allow, and its elbow bends no further than its hinge allows.
	g.Modifiers().ClearTarget(lookAt.Bone)
	g.SetFootPlacementRay(nil)
	hand, elbow := idx("LeftHand"), idx("LeftLowerArm")
	rest := world(r.RestPose())
	shoulder := rest[idx("LeftUpperArm")].Pos
	reach := shoulder.Add(rest[hand].Pos.Sub(shoulder).Scale(0.8)).Add(math3d.Vec3{Z: 0.1})
	g.SetModifierTarget("LeftHand", reach)
	ikPose := g.ApplyModifiers(idle, math3d.Mat4Identity(), 0).Clone()
	ik := world(ikPose)
	if was, now := before[hand].Pos.Dist(reach), ik[hand].Pos.Dist(reach); now > 0.01 {
		t.Errorf("the left hand ended %.4f m from its target, from %.4f m", now, was)
	}
	lim := limits["leftHandIK"]
	local := ikPose.Joints[elbow].Rot.Norm()
	clamped := anim3d.ClampJointLimit(local, r.RestTransform(elbow).Rot, anim3d.JointLimit{Axis: math3d.Vec3{X: lim.Axis[0], Y: lim.Axis[1], Z: lim.Axis[2]}, MinAngle: lim.MinAngle, MaxAngle: lim.MaxAngle})
	if math.Abs(float64(local.Dot(clamped))) < 0.9999 {
		t.Errorf("the left elbow's rotation %v is outside its hinge limit %+v", local, lim)
	}

	bare := clitest4.GraphRig(t)
	bareRig := filepath.Join(bare, "rig.glb")
	code, st, _ = clitest1.RunCapture(t, "animgraph", "-format", "nsgo", "-rig", bareRig, "-template", "locomotion", "-modifiers", "springs", "-o", filepath.Join(bare, "x.animgraph.yaml"), "-json")
	res = clicore.AnimgraphResult{}
	clitest1.DecodeOne(t, st, &res)
	if code != clicore.ExitFailed || res.NSGo == nil || !slices.ContainsFunc(res.NSGo.Issues, func(iss animrootmotion.AnimGraphIssue) bool { return iss.Code == "no-spring-bones" }) {
		t.Errorf("-modifiers springs on a rig without spring bones: exit %d %+v, want a no-spring-bones error", code, res.NSGo)
	}
	for _, args := range [][]string{{"-format", "nsgo", "-rig", rig, "-modifiers", "tail"}, {"-modifiers", "foot", rig}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animgraph"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("animgraph %v: exit %d, want a usage error", args, code)
		}
	}
}
