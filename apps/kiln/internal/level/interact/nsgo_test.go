package interact

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/ai/smart3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// readSmartScene parses and validates the prefab scene at p as NSGo Game does, components included.
func readSmartScene(t *testing.T, p string) *sceneformat.SceneDoc {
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
	if err := sceneformat.ValidateComponents(doc, sceneformat.SmartObjectComponentRegistry()); err != nil {
		t.Fatal(err)
	}
	return doc
}

// placement is where a test puts the prefab's object in the world: a translation and a turn of yaw radians about +Y.
type placement struct {
	pos vec
	yaw float64
}

// world is the world point of a prop-local glTF point p placed at pl, rotating right-handed about +Y.
func (pl placement) world(p vec) vec {
	c, s := math.Cos(pl.yaw), math.Sin(pl.yaw)
	return vec{pl.pos[0] + c*p[0] + s*p[2], pl.pos[1] + p[1], pl.pos[2] - s*p[0] + c*p[2]}
}

// placeAndPopulate places the prefab's object at pl and registers its smart objects through NSGo Game's 3D scene loader.
func placeAndPopulate(t *testing.T, doc *sceneformat.SceneDoc, pl placement) *smart3d.SmartObjects {
	t.Helper()
	o := &doc.Layers[0].Objects[0]
	o.X, o.Y, o.PosZ, o.RotY = float32(pl.pos[0]), float32(pl.pos[1]), float32(pl.pos[2]), float32(pl.yaw)
	reg := smart3d.New()
	if err := sceneformat.PopulateSmartObjects3D(&sceneformat.BuiltScene{Doc: doc}, reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

// checkSlotPose checks that slot a of the placed prop sits at the anchor's world position, facing its world forward.
func checkSlotPose(t *testing.T, reg *smart3d.SmartObjects, pl placement, a Anchor) {
	t.Helper()
	pos, facing, ok := reg.SlotWorldPose(SmartObjectID, a.Name)
	if !ok {
		t.Fatalf("no slot %q", a.Name)
	}
	got := vec{float64(pos.X), float64(pos.Y), float64(pos.Z)}
	if want := pl.world(a.Position); !near(got, want, 1e-4) {
		t.Errorf("slot %s at %v, want the anchor's world position %v", a.Name, got, want)
	}
	f := pl.world(a.Forward)
	wantF := norm(vec{f[0] - pl.pos[0], 0, f[2] - pl.pos[2]})
	if gotF := (vec{float64(facing.X), float64(facing.Y), float64(facing.Z)}); !near(gotF, wantF, 1e-4) {
		t.Errorf("slot %s faces %v, want %v", a.Name, gotF, wantF)
	}
}

func TestNSGoSmartSlotIsAtPlacedAnchor3D(t *testing.T) {
	// A chair's sit anchor 0.45 m up and 0.3 m in front, facing +Z.
	a := Anchor{Name: "sit_0", Kind: KindSit, Clip: "sit", Position: vec{0, 0.45, 0.3}, Forward: vec{0, 0, 1}, Contact: vec{0, 0.46, 0}, Height: DefaultHeight}
	data, err := encodeSmartObjectScene(SmartObjectScene("chair", "chair.glb", []Anchor{a}))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "chair.interact.scene.yaml")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, pl := range []placement{{}, {pos: vec{4, 1.5, -2}, yaw: 0.7}, {pos: vec{-3, 0, 6}, yaw: -2.2}} {
		reg := placeAndPopulate(t, readSmartScene(t, p), pl)
		checkSlotPose(t, reg, pl, a)
	}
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
	doc := readSmartScene(t, scene)
	if doc.Layers[0].Objects[0].Model != "bench.glb" {
		t.Fatalf("model = %q", doc.Layers[0].Objects[0].Model)
	}
	pl := placement{pos: vec{10, 0.2, -5}, yaw: 1.1}
	reg := placeAndPopulate(t, doc, pl)
	obj, ok := reg.Object(SmartObjectID)
	if !ok || !obj.Enabled || len(obj.Slots) != len(rep.Anchors) {
		t.Fatalf("smart object = %+v", obj)
	}
	for i, a := range rep.Anchors {
		s := obj.Slots[i]
		if s.ID != a.Name || s.Behavior != KindSit || !slices.Equal(s.Tags, []string{"interact.sit"}) || s.Params["clip"] != "sit" {
			t.Errorf("slot %d = %+v for %+v", i, s, a)
		}
		checkSlotPose(t, reg, pl, a)
		if h := num(s.Params["seatHeight"]); math.Abs(h-0.45) > 1e-4 {
			t.Errorf("slot %s seat height %v, want the 0.45 m bench top", s.ID, s.Params["seatHeight"])
		}
	}

	// An agent beside the placed bench finds every seat and claims one, and a second agent cannot claim the same seat.
	at := pl.world(vec{0, 0, 1})
	free := reg.FindInRadius(math3d.Vec3{X: float32(at[0]), Y: float32(at[1]), Z: float32(at[2])}, 3, smart3d.Query{Tags: []string{"interact.sit"}})
	if len(free) != len(rep.Anchors) {
		t.Fatalf("free seats = %+v", free)
	}
	if _, ok := reg.Claim("npc1", free[0].ObjectID, free[0].SlotID); !ok {
		t.Fatalf("npc1 cannot claim %+v", free[0])
	}
	if _, ok := reg.Claim("npc2", free[0].ObjectID, free[0].SlotID); ok {
		t.Errorf("npc2 claimed the seat npc1 holds")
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
	// Read the slots from the component itself for their raw axes and params.
	slots, err := sceneformat.ParseSmartSlots(doc.Layers[0].Objects[0].Components[sceneformat.SmartObjectComponentName].(map[string]any)["slots"])
	if err != nil {
		t.Fatal(err)
	}
	var top bool
	for i, s := range slots {
		a := anchors[i]
		// Y-up: offset holds X and the height, offsetZ holds Z.
		if s.Offset != [2]float64{round4(a.Position[0]), round4(a.Position[1])} || s.OffsetZ != round4(a.Position[2]) || s.Behavior != a.Kind {
			t.Errorf("slot %+v for anchor %+v", s, a)
		}
		if a.Kind == KindLadderTop {
			top = true
			hand, ok := s.Params["handIK"].([]any)
			if !ok || len(hand) != 3 || num(hand[0]) != round4(a.Contact[0]) || num(hand[1]) != round4(a.Contact[1]) || num(hand[2]) != round4(a.Contact[2]) || !slices.Equal(s.Tags, []string{"interact.ladder.top"}) {
				t.Errorf("ladder top slot %+v for contact %v", s, a.Contact)
			}
			if s.Offset[1] < 1.8 {
				t.Errorf("ladder top slot height %v, want the 1.9 m platform", s.Offset[1])
			}
		}
	}
	if !top {
		t.Fatalf("no ladder top in %+v", anchors)
	}
}
