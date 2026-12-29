package spawns

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
	"slices"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/levelscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// arenaMarkers places three teams with pickups and two objectives on the arena, so every kind and pickup kind appears; the tests share one placement, read only.
func arenaMarkers(t *testing.T) *Result {
	t.Helper()
	arenaOnce.Do(func() { arenaRes = placeArenaMarkers(t) })
	if arenaRes == nil {
		t.Fatal("the shared arena placement failed")
	}
	return arenaRes
}

var (
	arenaOnce sync.Once
	arenaRes  *Result
)

func placeArenaMarkers(t *testing.T) *Result {
	t.Helper()
	o := DefaultOptions()
	o.Teams, o.SpawnsPerTeam, o.RespawnsPerTeam, o.Pickups, o.Objectives = 3, 2, 1, 4, 2
	res, err := Place(arenaLevel(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// nsgoScene writes res into a new NSGo Game scene, encodes it and parses it back strictly against NSGo Game's physics schema.
func nsgoScene(t *testing.T, res *Result) (*sceneformat.SceneDoc, []byte) {
	t.Helper()
	doc := levelscene.New("arena", "", math3d.AABB{Min: math3d.Vec3{X: -22, Z: -22}, Max: math3d.Vec3{X: 22, Y: 4, Z: 22}})
	doc.Layers[0].Objects = nil
	if n, err := ApplyNSGo(doc, res); err != nil || n != 0 {
		t.Fatalf("ApplyNSGo = %d, %v", n, err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "arena.spawns.scene.yaml", Components: NSGoRegistry()})
	if err != nil {
		t.Fatalf("NSGo Game rejects the scene: %v\n%s", err, raw)
	}
	return parsed, raw
}

// yawOf is the yaw about +Y of q's +Z forward.
func yawOf(q math3d.Quat) float64 {
	f := q.RotateVec3(math3d.Vec3{Z: 1})
	return math.Atan2(float64(f.X), float64(f.Z))
}

func TestNSGoSceneMatchesMarkers(t *testing.T) {
	res := arenaMarkers(t)
	doc, _ := nsgoScene(t, res)
	if !doc.Has3D() {
		t.Fatal("the scene is not a 3D scene")
	}
	root := scene3d.NewScene().Root()
	built, err := scenemodel.Build(doc, root, scenemodel.NewAssets(fstest.MapFS{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scenemodel.BuildPhysics(built, nil, nil); err != nil {
		t.Fatal(err)
	}
	pickupKinds := map[string]bool{}
	for _, m := range res.Markers {
		n := built.Objects[NSGoID(m)]
		if n == nil {
			t.Fatalf("no object %q for %s", NSGoID(m), m.Name)
		}
		w := n.WorldTransform()
		got := [3]float64{float64(w.Pos.X), float64(w.Pos.Y), float64(w.Pos.Z)}
		if dist3(got, m.Position) > 1e-4 {
			t.Errorf("%s at %v, want kiln's %v", m.Name, got, m.Position)
		}
		if d := math.Remainder(yawOf(w.Rot)-m.Yaw, 2*math.Pi); math.Abs(d) > 1e-4 {
			t.Errorf("%s faces yaw %g, want kiln's %g", m.Name, yawOf(w.Rot), m.Yaw)
		}
		// kiln's glTF socket rotation and the scene object turn +Z the same way.
		q := math3d.Quat{X: float32(m.Rotation[0]), Y: float32(m.Rotation[1]), Z: float32(m.Rotation[2]), W: float32(m.Rotation[3])}
		if d := math.Remainder(yawOf(q)-yawOf(w.Rot), 2*math.Pi); math.Abs(d) > 1e-4 {
			t.Errorf("%s: socket rotation yaw %g, scene yaw %g", m.Name, yawOf(q), yawOf(w.Rot))
		}
		if !slices.Equal(n.Tags, NSGoGroups(m)) {
			t.Errorf("%s tags %v, want %v", m.Name, n.Tags, NSGoGroups(m))
		}
		if m.PickupKind != "" {
			pickupKinds[m.PickupKind] = true
		}
	}
	for team := range res.Teams {
		for _, k := range []Kind{KindSpawn, KindRespawn} {
			g := fmt.Sprintf("%s_team_%d", k, team)
			if got, want := len(root.FindByTag(g)), countKind(res, k, team); got != want || want == 0 {
				t.Errorf("group %s has %d objects, want %d", g, got, want)
			}
		}
	}
	for k := range pickupKinds {
		want := 0
		for _, m := range res.Markers {
			if m.PickupKind == k {
				want++
			}
		}
		if got := len(root.FindByTag("pickup_" + k)); got != want {
			t.Errorf("group pickup_%s has %d objects, want %d", k, got, want)
		}
	}
	if got := len(root.FindByTag(NSGoGroup)); got != len(res.Markers) {
		t.Errorf("group %s has %d objects, want all %d markers", NSGoGroup, got, len(res.Markers))
	}
	if len(pickupKinds) < 2 || countKind(res, KindObjective, -2) != 2 {
		t.Fatalf("pickup kinds %v, %d objectives: want the test to cover several", pickupKinds, countKind(res, KindObjective, -2))
	}
}

func TestNSGoTriggersFireOnEnter(t *testing.T) {
	res := arenaMarkers(t)
	doc, _ := nsgoScene(t, res)
	// A kinematic probe the size of a player's foot, parked far from every marker.
	park := math3d.Vec3{X: 1000, Y: 50, Z: 1000}
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, sceneformat.ObjectDoc{ID: "probe", X: park.X, Y: park.Y, PosZ: park.Z, Components: map[string]any{
		sceneformat.Body3DComponentName:     map[string]any{"version": 1, "kind": "kinematic"},
		sceneformat.Collider3DComponentName: map[string]any{"version": 1, "shape": "sphere", "radius": 0.2},
	}})
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(fstest.MapFS{}))
	if err != nil {
		t.Fatal(err)
	}
	ph, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	probe, node := ph.Bodies["probe"], built.Objects["probe"]
	fired := 0
	for _, m := range res.Markers {
		trig := ph.Bodies[NSGoID(m)]
		if m.Kind == KindSpawn || m.Kind == KindRespawn {
			if trig != nil {
				t.Errorf("%s has a physics body, want an empty marker", m.Name)
			}
			continue
		}
		if trig == nil || !trig.IsTrigger || trig.Shape.Kind != physics3d.ShapeCylinder {
			t.Fatalf("%s: body %+v, want a trigger cylinder", m.Name, trig)
		}
		events := func() (enter bool) {
			for range 2 {
				ph.Step(scenemodel.DefaultPhysicsStep)
				for _, ev := range ph.World.ContactEvents() {
					if ev.IsTrigger && ev.Kind == physics3d.ContactEnter && (ev.BodyA == trig && ev.BodyB == probe || ev.BodyA == probe && ev.BodyB == trig) {
						enter = true
					}
				}
			}
			return enter
		}
		// Waist high inside the cylinder, just inside its rim.
		r := PickupTriggerRadius
		if m.Kind == KindObjective {
			r = ObjectiveTriggerRadius
		}
		in := math3d.Vec3{X: float32(m.Position[0] + 0.8*r), Y: float32(m.Position[1] + 1), Z: float32(m.Position[2])}
		node.SetPosition(in)
		if !events() {
			t.Errorf("%s: no trigger enter for a body moved %.2f m from its centre", m.Name, 0.8*r)
		}
		node.SetPosition(park)
		events()
		// Beside it, outside the rim, nothing enters.
		node.SetPosition(math3d.Vec3{X: float32(m.Position[0] + r + 0.5), Y: in.Y, Z: in.Z})
		if events() {
			t.Errorf("%s: trigger enter for a body outside its %g m radius", m.Name, r)
		}
		node.SetPosition(park)
		events()
		fired++
	}
	if fired != countKind(res, KindPickup, -2)+countKind(res, KindObjective, -2) {
		t.Errorf("checked %d triggers", fired)
	}
}

func TestNSGoRerunReplaces(t *testing.T) {
	res := arenaMarkers(t)
	doc, first := nsgoScene(t, res)
	// The user's own object stays.
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, sceneformat.ObjectDoc{ID: "boss_door", Groups: []string{"spawn"}, PosZ: 3})
	n, err := ApplyNSGo(doc, res)
	if err != nil || n != len(res.Markers) {
		t.Fatalf("second ApplyNSGo = %d, %v; want all %d replaced", n, err, len(res.Markers))
	}
	tagged, user := 0, 0
	for _, o := range doc.Layers[0].Objects {
		if slices.Contains(o.Groups, NSGoGroup) {
			tagged++
		} else if o.ID == "boss_door" {
			user++
		}
	}
	if tagged != len(res.Markers) || user != 1 {
		t.Errorf("after two runs: %d marker objects and %d user objects, want %d and 1", tagged, user, len(res.Markers))
	}
	// Without the user's object, the rerun encodes to the first run's bytes.
	doc.Layers[0].Objects = slices.DeleteFunc(doc.Layers[0].Objects, func(o sceneformat.ObjectDoc) bool { return o.ID == "boss_door" })
	again, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, again) {
		t.Errorf("the rerun scene differs:\n%s\nvs\n%s", first, again)
	}
	// An object of the user's with a marker's ID is an error, not overwritten.
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, sceneformat.ObjectDoc{ID: NSGoID(res.Markers[0])})
	PruneNSGo(doc)
	if _, err := ApplyNSGo(doc, res); err == nil {
		t.Error("ApplyNSGo over a user object with a marker's ID succeeded")
	}
}

func TestNSGoDeterministic(t *testing.T) {
	ra, rb := arenaMarkers(t), placeArenaMarkers(t)
	_, a := nsgoScene(t, ra)
	_, b := nsgoScene(t, rb)
	if !bytes.Equal(a, b) {
		t.Error("two placements wrote different scenes")
	}
	if pa, pb := Preview(ra, 256), Preview(rb, 256); !bytes.Equal(pa.Pix, pb.Pix) {
		t.Error("two runs drew different previews")
	}
}

func TestPreviewDrawsMarkers(t *testing.T) {
	res := arenaMarkers(t)
	img := Preview(res, 512)
	if b := img.Bounds(); max(b.Dx(), b.Dy()) != 512 {
		t.Fatalf("preview %v, want 512 on its longer side", b)
	}
	// Recover the preview's mapping from its bounds the way Preview builds them, then probe each spawn's centre.
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, poly := range res.floor {
		for _, p := range poly {
			lo = [2]float64{math.Min(lo[0], p[0]), math.Min(lo[1], p[1])}
			hi = [2]float64{math.Max(hi[0], p[0]), math.Max(hi[1], p[1])}
		}
	}
	for _, m := range res.Markers {
		r := ObjectiveTriggerRadius
		lo = [2]float64{math.Min(lo[0], m.Position[0]-r), math.Min(lo[1], m.Position[2]-r)}
		hi = [2]float64{math.Max(hi[0], m.Position[0]+r), math.Max(hi[1], m.Position[2]+r)}
	}
	pad := 0.04 * math.Max(hi[0]-lo[0], hi[1]-lo[1])
	lo, hi = [2]float64{lo[0] - pad, lo[1] - pad}, [2]float64{hi[0] + pad, hi[1] + pad}
	scale := 512 / math.Max(hi[0]-lo[0], hi[1]-lo[1])
	for _, m := range res.Markers {
		if m.Kind != KindSpawn {
			continue
		}
		x, y := int((m.Position[0]-lo[0])*scale), int((m.Position[2]-lo[1])*scale)
		if got, want := img.NRGBAAt(x, y), previewTeam[m.Team]; !near(got, want) {
			t.Errorf("%s at pixel (%d, %d) is %v, want team colour %v", m.Name, x, y, got, want)
		}
	}
}

func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) <= 8 && d(a.G, b.G) <= 8 && d(a.B, b.B) <= 8
}

// TestPreviewFloorIsTheRooms holds the preview's floor to the rooms of a dungeon: the top of its walls, which is walkable too and covers all the rest of the level, would make one plain square of it.
func TestPreviewFloorIsTheRooms(t *testing.T) {
	res, err := Place(dungeonLevel(t), DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	area := 0.0
	for _, poly := range res.floor {
		twice := 0.0
		for i, p := range poly {
			q := poly[(i+1)%len(poly)]
			twice += p[0]*q[1] - q[0]*p[1]
			lo = [2]float64{math.Min(lo[0], p[0]), math.Min(lo[1], p[1])}
			hi = [2]float64{math.Max(hi[0], p[0]), math.Max(hi[1], p[1])}
		}
		area += math.Abs(twice) / 2
	}
	if share := area / ((hi[0] - lo[0]) * (hi[1] - lo[1])); len(res.floor) == 0 || share > 0.7 {
		t.Errorf("the preview's floor covers %.0f%% of the level, more than its rooms and corridors", 100*share)
	}
}
