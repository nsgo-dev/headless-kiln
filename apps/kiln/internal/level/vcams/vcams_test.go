package vcams

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/camera"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawnwaves"
)

// quad is a floor rectangle at height y as two upward-facing triangles.
func quad(x0, z0, x1, z1, y float64) [][3][3]float64 {
	a, b, c, d := [3]float64{x0, y, z0}, [3]float64{x0, y, z1}, [3]float64{x1, y, z1}, [3]float64{x1, y, z0}
	return [][3][3]float64{{a, b, c}, {a, c, d}}
}

// hallScene is a 44 x 12 m hall in two camera zones, west and east, with the player standing in the west one.
const hallScene = `version: 4
name: hall
layers:
  - name: world
    objects:
      - id: player
        groups: [player]
        x: 5
        "y": 0.5
        posZ: 6
        components:
          body3d:
            kind: kinematic
          collider3d:
            shape: sphere
            radius: 0.4
      - id: west
        groups: [camera_zone]
        x: 11
        "y": 1.5
        posZ: 6
        scaleX: 22
        scaleY: 5
        scaleZ: 12
      - id: east
        groups: [camera_zone]
        x: 33
        "y": 1.5
        posZ: 6
        scaleX: 22
        scaleY: 5
        scaleZ: 12
`

func hallFloor(t *testing.T) *Floor {
	t.Helper()
	nm, err := NavMesh(quad(0, 0, 44, 12, 0), nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := FloorFromNavMesh(nm, DefaultSample)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// hall plans the hall scene and returns the scene with the cameras added, encoded.
func hall(t *testing.T) ([]byte, *Result, []diag.Diagnostic) {
	t.Helper()
	doc, err := sceneformat.ParseWith([]byte(hallScene), sceneformat.ParseOptions{Components: Registry()})
	if err != nil {
		t.Fatal(err)
	}
	Prune(doc)
	existing, err := ExistingTriggers(doc, Dim3D)
	if err != nil {
		t.Fatal(err)
	}
	res, ds, err := Plan(hallFloor(t), AreasFromScene(doc, DefaultZoneGroups), existing, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if placeholder, err := Apply(doc, res); err != nil || placeholder {
		t.Fatalf("Apply = %v, %v; want the scene's own player", placeholder, err)
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out, res, ds
}

func TestPlanZoneObjectsFitTheHall(t *testing.T) {
	_, res, ds := hall(t)
	if len(ds) != 0 {
		t.Fatalf("diagnostics %v, want none", ds)
	}
	if res.Split != SplitZones || len(res.Zones) != 2 {
		t.Fatalf("split %s into %d zones, want zones into 2", res.Split, len(res.Zones))
	}
	for _, z := range res.Zones {
		if !z.Fits || z.Camera.Distance != DefaultDistance || z.Reached == 0 {
			t.Errorf("zone %s: fits %v at distance %v, reached %d", z.Name, z.Fits, z.Camera.Distance, z.Reached)
		}
		if z.Camera.View[0] > z.Walk.size()[0] || z.Camera.View[1] > z.Walk.size()[1] {
			t.Errorf("zone %s shows %v of its %v walkable bounds", z.Name, z.Camera.View, z.Walk.size())
		}
	}
	if res.Zones[0].Priority == res.Zones[1].Priority {
		t.Errorf("equal zones share priority %d", res.Zones[0].Priority)
	}
}

// TestHallLoadsAndSwitchesInNSGoGame loads the written scene with NSGo Game's scene loader, physics and vcam system, walks the player from the west zone into the east one, and checks the active vcam switches and the camera stays inside the active confiner once each blend ends.
func TestHallLoadsAndSwitchesInNSGoGame(t *testing.T) {
	out, _, _ := hall(t)
	doc, err := sceneformat.ParseWith(out, sceneformat.ParseOptions{Components: Registry()})
	if err != nil {
		t.Fatalf("NSGo Game refuses the written scene: %v\n%s", err, out)
	}
	built, err := sceneformat.Build(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	node := scene3d.NewNode("player")
	node.SetPosition(math3d.Vec3{X: 5, Z: 6})
	sys, err := built.BuildVCamDirector(1280, 720, sceneformat.VCamBuildOptions{Physics: ps, Node3D: func(id string) *scene3d.Node {
		if id == "player" {
			return node
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	west, east := sys.VCams["vcam_west"], sys.VCams["vcam_east"]
	if west == nil || east == nil || west.Confiner == nil || east.Confiner == nil {
		t.Fatalf("vcams %v, want vcam_west and vcam_east with confiners", sys.VCams)
	}
	dt := time.Second / 60
	ps.Step(dt)
	sys.Step(dt)
	sys.Director.Snap()
	if sys.Director.Active() != west {
		t.Fatalf("active at the start is %v, want vcam_west", sys.Director.Active().Name)
	}
	var seen []*camera.VirtualCamera
	for i := 0; i <= 600; i++ {
		x := 5 + 34*float32(min(i, 480))/480
		ps.Bodies3D["player"].Pos = physics3d.Vec3{X: x, Y: 0.5, Z: 6}
		node.SetPosition(math3d.Vec3{X: x, Z: 6})
		ps.Step(dt)
		sys.Step(dt)
		a := sys.Director.Active()
		if len(seen) == 0 || seen[len(seen)-1] != a {
			seen = append(seen, a)
		}
		if !sys.Director.Blending() && !a.Confiner.Contains(sys.Director.Pose3D().Pos) {
			t.Fatalf("step %d: camera at %v is outside %s's confiner", i, sys.Director.Pose3D().Pos, a.Name)
		}
	}
	if !slices.Equal(seen, []*camera.VirtualCamera{west, east}) {
		t.Fatalf("active vcams in turn %v, want vcam_west then vcam_east", seen)
	}
}

func TestOutputIsDeterministic(t *testing.T) {
	a, ra, _ := hall(t)
	b, rb, _ := hall(t)
	if !bytes.Equal(a, b) {
		t.Fatalf("two runs wrote different scenes:\n%s\n---\n%s", a, b)
	}
	ja, _ := json.Marshal(ra)
	jb, _ := json.Marshal(rb)
	if !bytes.Equal(ja, jb) {
		t.Fatal("two runs reported differently")
	}
	doc, err := sceneformat.ParseWith(a, sceneformat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s1, err := Simulate(doc, ra, SimOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Simulate(doc, rb, SimOptions{})
	if err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(s1)
	j2, _ := json.Marshal(s2)
	if !bytes.Equal(j1, j2) {
		t.Fatal("two walks differ")
	}
	if len(s1.Switches) != 1 || s1.Switches[0].From != "vcam_west" || s1.Switches[0].To != "vcam_east" || s1.Outside != 0 {
		t.Fatalf("walk switches %v with %d steps outside, want one switch west to east inside", s1.Switches, s1.Outside)
	}
	if img := Preview(hallFloor(t), ra, s1, 256); img.Rect.Dx() != 256 {
		t.Fatalf("preview is %v, want 256 wide", img.Rect)
	}
}

func TestRerunReplacesTheCameras(t *testing.T) {
	out, res, _ := hall(t)
	doc, err := sceneformat.ParseWith(out, sceneformat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n := Prune(doc); n != 3*len(res.Zones) {
		t.Fatalf("Prune removed %d objects, want %d", n, 3*len(res.Zones))
	}
	if _, err := Apply(doc, res); err != nil {
		t.Fatal(err)
	}
	again, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, again) {
		t.Fatal("a rerun changed the scene")
	}
}

func TestDiagnostics(t *testing.T) {
	src := `version: 4
name: diag
layers:
  - name: world
    objects:
      - id: closet
        groups: [room]
        x: 2
        "y": 1
        posZ: 2
        scaleX: 3
        scaleY: 4
        scaleZ: 3
      - id: void
        groups: [room]
        x: 100
        "y": 1
        posZ: 6
        scaleX: 20
        scaleY: 4
        scaleZ: 12
      - id: cam_a
        components:
          vcam: {kind: fixed}
      - id: cam_b
        components:
          vcam: {kind: fixed}
      - id: trig_a
        x: 30
        "y": 1
        posZ: 6
        components:
          trigger3d: {shape: box, width: 6, height: 2, depth: 6}
          vcam_trigger: {vcam: cam_a, priority: 50}
      - id: trig_b
        x: 33
        "y": 1
        posZ: 6
        components:
          trigger3d: {shape: box, width: 6, height: 2, depth: 6}
          vcam_trigger: {vcam: cam_b, priority: 50}
`
	doc, err := sceneformat.ParseWith([]byte(src), sceneformat.ParseOptions{Components: Registry()})
	if err != nil {
		t.Fatal(err)
	}
	existing, err := ExistingTriggers(doc, Dim3D)
	if err != nil || len(existing) != 2 {
		t.Fatalf("existing triggers %v, %v", existing, err)
	}
	res, ds, err := Plan(hallFloor(t), AreasFromScene(doc, DefaultZoneGroups), existing, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string][]string{}
	for _, d := range ds {
		codes[d.Code] = append(codes[d.Code], d.Field)
	}
	if got := codes[diag.CodeVCamZoneTooSmall]; !slices.Equal(got, []string{"zones.closet"}) {
		t.Errorf("too small: %v, want zones.closet", got)
	}
	if got := codes[diag.CodeVCamZoneUnreached]; !slices.Equal(got, []string{"zones.void"}) {
		t.Errorf("unreached: %v, want zones.void", got)
	}
	if got := codes[diag.CodeVCamTriggerTie]; !slices.Equal(got, []string{"triggers.trig_b"}) || len(res.Ties) != 1 {
		t.Errorf("ties: %v (%v), want trig_a and trig_b", got, res.Ties)
	}
}

func TestGridAndRegions(t *testing.T) {
	o := DefaultOptions()
	res, _, err := Plan(hallFloor(t), nil, nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Split != SplitGrid || len(res.Zones) != 1 {
		t.Fatalf("one floor split %s into %d zones, want grid into 1 (cells twice a view)", res.Split, len(res.Zones))
	}
	nm, err := NavMesh(append(quad(0, 0, 20, 12, 0), quad(30, 0, 50, 12, 0)...), nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := FloorFromNavMesh(nm, DefaultSample)
	if err != nil {
		t.Fatal(err)
	}
	res, _, err = Plan(f, nil, nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Split != SplitRegions || len(res.Zones) != 2 {
		t.Fatalf("two floors split %s into %d zones, want regions into 2", res.Split, len(res.Zones))
	}
}

// TestMap2D splits a corridor map into two grid zones and walks NSGo Game's 2D vcam system through them.
func TestMap2D(t *testing.T) {
	m := spawnwaves.NewMap(60, 12, 16, 16)
	for x := range 60 {
		m.Walk[x], m.Walk[11*60+x] = false, false
	}
	f, err := FloorFromMap(m)
	if err != nil {
		t.Fatal(err)
	}
	o := DefaultOptions()
	o.Cell = [2]float64{480, 192}
	res, ds, err := Plan(f, nil, nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 || len(res.Zones) != 2 {
		t.Fatalf("%d zones, diagnostics %v; want 2 and none", len(res.Zones), ds)
	}
	if z := res.Zones[0]; z.Camera.Zoom != 1.125 || z.Walk.size() != [2]float64{480, 160} {
		t.Fatalf("zone 0 zoom %v over %v, want 1.125 over 480x160", z.Camera.Zoom, z.Walk.size())
	}
	doc := NewScene2D("corridor", "corridor.tmx", "", o.ViewWidth, o.ViewHeight, Rect{Max: [2]float64{960, 192}})
	if placeholder, err := Apply(doc, res); err != nil || !placeholder {
		t.Fatalf("Apply = %v, %v; want a placeholder player", placeholder, err)
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneformat.ParseWith(out, sceneformat.ParseOptions{}); err != nil {
		t.Fatalf("NSGo Game refuses the 2D scene: %v\n%s", err, out)
	}
	sim, err := Simulate(doc, res, SimOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sim.Switches) != 1 || sim.Switches[0].To != "vcam_cell_1_0" || sim.Outside != 0 {
		t.Fatalf("2D walk switches %v with %d steps outside by %v, want one switch into vcam_cell_1_0 inside", sim.Switches, sim.Outside, sim.Worst)
	}
}
