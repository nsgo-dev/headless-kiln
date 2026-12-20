package interact

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/ai"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// readSmartScene parses and validates the prefab scene at p as NSGo Game does and returns it with its smart objects.
func readSmartScene(t *testing.T, p string) (*sceneformat.SceneDoc, []ai.SmartObject) {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: filepath.Base(p), Components: sceneformat.SmartObjectComponentRegistry()})
	if err != nil {
		t.Fatalf("parse %s: %v\n%s", p, err, data)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatal(err)
	}
	objs, err := sceneformat.ExtractSmartObjects(doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc, objs
}

func TestWriteNSGoSmartObjectSlots(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bench.glb")
	writeGLB(t, in, bench())
	out := filepath.Join(dir, "out", "bench.glb")
	rep, err := Write(in, out, Options{Engines: []string{"nsgo"}})
	if err != nil {
		t.Fatal(err)
	}
	scene := filepath.Join(dir, "out", "bench.interact.scene.yaml")
	if !slices.Contains(rep.Written, scene) || len(rep.Anchors) != 4 {
		t.Fatalf("report = %+v", rep)
	}
	doc, objs := readSmartScene(t, scene)
	if len(objs) != 1 || objs[0].ID != SmartObjectID || !objs[0].Enabled || len(objs[0].Slots) != len(rep.Anchors) || doc.Layers[0].Objects[0].Model != "bench.glb" {
		t.Fatalf("smart objects = %+v", objs)
	}
	for i, a := range rep.Anchors {
		s := objs[0].Slots[i]
		if s.ID != a.Name || s.Behavior != KindSit || !slices.Equal(s.Tags, []string{"interact.sit"}) || s.Params["clip"] != "sit" {
			t.Errorf("slot %d = %+v for %+v", i, s, a)
		}
		// The ground frame is glTF X and Z, the facing its angle from +X toward +Z.
		if math.Abs(s.X-a.Position[0]) > 1e-4 || math.Abs(s.Y-a.Position[2]) > 1e-4 {
			t.Errorf("slot %s at (%v, %v), anchor at %v", s.ID, s.X, s.Y, a.Position)
		}
		if want := math.Atan2(a.Forward[2], a.Forward[0]); math.Abs(math.Remainder(s.Facing-want, 2*math.Pi)) > 1e-4 {
			t.Errorf("slot %s facing %v, want %v for forward %v", s.ID, s.Facing, want, a.Forward)
		}
		if h := num(s.Params["seatHeight"]); math.Abs(h-0.45) > 1e-4 {
			t.Errorf("slot %s seat height %v, want the 0.45 m bench top", s.ID, s.Params["seatHeight"])
		}
	}

	// An agent finds and claims the nearest free seat through NSGo Game's smart object behavior tree actions, and a second agent standing in the same place the next nearest.
	reg := ai.NewSmartObjects()
	for _, o := range objs {
		reg.Register(o)
	}
	at := [2]float64{1, 1.2}
	byDist := slices.Clone(rep.Anchors)
	slices.SortFunc(byDist, func(a, b Anchor) int {
		return cmpDist(math.Hypot(a.Position[0]-at[0], a.Position[2]-at[1]), math.Hypot(b.Position[0]-at[0], b.Position[2]-at[1]))
	})
	for i, agent := range []string{"npc1", "npc2"} {
		bb := ai.NewBlackboard()
		bb.Set(ai.SmartBBAgentPosKey, ai.BBVec2(math2d.V2(float32(at[0]), float32(at[1]))))
		tree := ai.Sequence(
			ai.FindSmartObjectAction(reg, bb, ai.FindSmartObjectConfig{Radius: 5, Query: ai.SmartQuery{Tags: []string{"interact.sit"}}, Nearest: true}),
			ai.ClaimSlotAction(reg, bb, agent, ai.ClaimSlotConfig{}),
		)
		if st := tree.Tick(16 * time.Millisecond); st != ai.StatusSuccess {
			t.Fatalf("%s: tree = %v", agent, st)
		}
		slot, _ := bb.Get(ai.SmartBBSlotKey)
		if slot.String != byDist[i].Name {
			t.Errorf("%s claimed %q, want the nearest free seat %q", agent, slot.String, byDist[i].Name)
		}
		if behavior, _ := bb.Get(ai.SmartBBBehaviorKey); behavior.String != KindSit {
			t.Errorf("%s behavior %q", agent, behavior.String)
		}
	}
	if got := reg.ClaimedBy("npc1"); len(got) != 1 || got[0].SlotID != byDist[0].Name {
		t.Errorf("npc1 holds %+v", got)
	}
}

// num is a YAML number as a float64, which decodes whole numbers as ints.
func num(v any) float64 {
	switch x := v.(type) {
	case int:
		return float64(x)
	case float64:
		return x
	}
	return math.NaN()
}

func cmpDist(a, b float64) int {
	switch {
	case a < b-1e-12:
		return -1
	case a > b+1e-12:
		return 1
	}
	return 0
}

func TestNSGoLadderSlotsKeepHeightAndHandTargets(t *testing.T) {
	l := ladder()
	anchors := Find(l.v, l.t, DefaultHeight)
	data, err := encodeSmartObjectScene(SmartObjectScene("ladder", "ladder.glb", anchors))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{Components: sceneformat.SmartObjectComponentRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	// ExtractSmartObjects drops offsetZ (ai.SmartSlot is 2D), so read the slot heights from the component itself.
	slots, err := sceneformat.ParseSmartSlots(doc.Layers[0].Objects[0].Components[sceneformat.SmartObjectComponentName].(map[string]any)["slots"])
	if err != nil {
		t.Fatal(err)
	}
	var top bool
	for i, s := range slots {
		a := anchors[i]
		if s.OffsetZ != round4(a.Position[1]) || s.Behavior != a.Kind {
			t.Errorf("slot %+v for anchor %+v", s, a)
		}
		if a.Kind == KindLadderTop {
			top = true
			hand, ok := s.Params["handIK"].([]any)
			if !ok || len(hand) != 3 || num(hand[0]) != round4(a.Contact[0]) || num(hand[1]) != round4(a.Contact[2]) || num(hand[2]) != round4(a.Contact[1]) || !slices.Equal(s.Tags, []string{"interact.ladder.top"}) {
				t.Errorf("ladder top slot %+v for contact %v", s, a.Contact)
			}
			if s.OffsetZ < 1.8 {
				t.Errorf("ladder top slot height %v, want the 1.9 m platform", s.OffsetZ)
			}
		}
	}
	if !top {
		t.Fatalf("no ladder top in %+v", anchors)
	}
}
