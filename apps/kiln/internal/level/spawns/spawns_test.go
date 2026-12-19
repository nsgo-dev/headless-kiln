package spawns

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"strings"
	"testing"
)

func dungeonLevel(t *testing.T) *sceneclothedit1.Scene {
	t.Helper()
	sc, _, err := scenespline.BuildDungeon(scenespline.DungeonSpec{Rooms: 8, Width: 40, Depth: 40, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func arenaLevel(t *testing.T) *sceneclothedit1.Scene {
	t.Helper()
	cover := 0.8
	sc, _, err := scenebiome.BuildArena(scenebiome.ArenaSpec{Type: "courtyard", Radius: 22, Cover: &cover, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func countKind(res *Result, k Kind, team int) int {
	n := 0
	for _, m := range res.Markers {
		if m.Kind == k && (team < -1 || m.Team == team) {
			n++
		}
	}
	return n
}

// checkRules re-measures every rule on the markers themselves rather than trusting Checks.
func checkRules(t *testing.T, sc *sceneclothedit1.Scene, res *Result, o Options) {
	t.Helper()
	los := scenetemple.NewSightlines(sc)
	eye := func(p [3]float64) [3]float64 { return [3]float64{p[0], p[1] + o.EyeHeight, p[2]} }
	nmo := scenescatter.DefaultNavMeshOptions()
	nmo.AgentHeight = 0 // as Place builds it; the tactical sampling holds headroom
	nm, err := sceneobject.BuildNavMesh(sc, nmo)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range res.Markers {
		path := nm.FindPath(a.Position, res.Centre)
		if !path.Found || dist3(path.Waypoints[0], a.Position) > 1 {
			t.Errorf("%s at %v: no navmesh path to the centre %v", a.Name, a.Position, res.Centre)
		}
		for _, b := range res.Markers[i+1:] {
			if d := dist3(a.Position, b.Position); d < o.MinSpacing-1e-6 {
				t.Errorf("%s and %s are %.3f m apart, under %.3f", a.Name, b.Name, d, o.MinSpacing)
			}
			spawnish := func(m Marker) bool { return m.Kind == KindSpawn || m.Kind == KindRespawn }
			if spawnish(a) && spawnish(b) && a.Team != b.Team && los.Clear(eye(a.Position), eye(b.Position)) {
				t.Errorf("enemy spawns %s and %s see each other", a.Name, b.Name)
			}
		}
	}
	if res.Checks.Unreachable != 0 || res.Checks.EnemySightlines != 0 {
		t.Errorf("checks = %+v", res.Checks)
	}
}

func TestDungeonPlacement(t *testing.T) {
	sc := dungeonLevel(t)
	o := DefaultOptions()
	o.Seed = 11
	res, err := Place(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("candidates %d, navPolys %d, checks %+v, balance %+v, notes %v", res.Candidates, res.NavPolys, res.Checks, res.Balance, res.Notes)
	for team := range o.Teams {
		if n := countKind(res, KindSpawn, team); n != o.SpawnsPerTeam {
			t.Errorf("team %d: %d spawns, want %d", team, n, o.SpawnsPerTeam)
		}
		if n := countKind(res, KindRespawn, team); n != o.RespawnsPerTeam {
			t.Errorf("team %d: %d respawns, want %d", team, n, o.RespawnsPerTeam)
		}
	}
	if n := countKind(res, KindPickup, -2); n != o.Pickups {
		t.Errorf("%d pickups, want %d", n, o.Pickups)
	}
	if n := countKind(res, KindObjective, -2); n != o.Objectives {
		t.Errorf("%d objectives, want %d", n, o.Objectives)
	}
	checkRules(t, sc, res, o)
	if !res.Checks.Balanced || res.Checks.BalanceSpread > o.Tolerance {
		t.Errorf("unbalanced: spread %.3f over %.3f, %+v", res.Checks.BalanceSpread, o.Tolerance, res.Balance)
	}
	for _, m := range res.Markers {
		if m.Kind == KindPickup && m.RouteTraffic == 0 {
			t.Errorf("pickup %s is off the main routes", m.Name)
		}
	}
}

func TestArenaPlacementThreeTeams(t *testing.T) {
	sc := arenaLevel(t)
	o := DefaultOptions()
	o.Teams = 3
	o.SpawnsPerTeam = 2
	o.RespawnsPerTeam = 1
	o.Objectives = 3
	o.Pickups = 4
	o.Tolerance = 0.15
	res, err := Place(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("candidates %d, checks %+v, balance %+v, notes %v", res.Candidates, res.Checks, res.Balance, res.Notes)
	for team := range o.Teams {
		if n := countKind(res, KindSpawn, team); n != o.SpawnsPerTeam {
			t.Errorf("team %d: %d spawns, want %d", team, n, o.SpawnsPerTeam)
		}
	}
	for _, m := range res.Markers {
		if (m.Kind == KindSpawn || m.Kind == KindRespawn) && math.Abs(m.Rotation[0]*m.Rotation[0]+m.Rotation[1]*m.Rotation[1]+m.Rotation[2]*m.Rotation[2]+m.Rotation[3]*m.Rotation[3]-1) > 1e-5 {
			t.Errorf("%s rotation %v is not a unit quaternion", m.Name, m.Rotation)
		}
	}
	if res.Checks.Unreachable != 0 {
		t.Errorf("checks = %+v", res.Checks)
	}
	if !res.Checks.Balanced {
		t.Errorf("unbalanced: spread %.3f, %+v", res.Checks.BalanceSpread, res.Balance)
	}
}

func TestDeterministic(t *testing.T) {
	sc := dungeonLevel(t)
	o := DefaultOptions()
	a, err := Place(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Place(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := JSON(a)
	jb, _ := JSON(b)
	if !bytes.Equal(ja, jb) {
		t.Fatal("same seed gave different placements")
	}
	o.Seed = 99
	c, err := Place(sc, o)
	if err != nil {
		t.Fatal(err)
	}
	jc, _ := JSON(c)
	if bytes.Equal(ja, jc) {
		t.Error("a different seed gave the same placement")
	}
}

func TestEngineFiles(t *testing.T) {
	res := &Result{Markers: []Marker{
		{Name: "socket_spawn_t1_00", Kind: KindSpawn, Team: 1, Position: [3]float64{1, 0, 2}, Yaw: math.Pi / 2},
		{Name: "socket_pickup_00", Kind: KindPickup, Team: -1, Position: [3]float64{-3, 0.5, 4}, PickupKind: "ammo"},
	}}
	godot, err := EngineFiles(res, "arena", "godot")
	if err != nil {
		t.Fatal(err)
	}
	tscn := string(godot[0].Data)
	if godot[0].Name != "arena.spawns.tscn" || !strings.Contains(tscn, `[node name="socket_spawn_t1_00" type="Marker3D" parent="." groups=["kiln_spawn", "kiln_team_1"]]`) || !strings.Contains(tscn, "transform = Transform3D(0, 0, 1, 0, 1, 0, -1, 0, 0, 1, 0, 2)") {
		t.Errorf("godot scene:\n%s", tscn)
	}
	unity, err := EngineFiles(res, "arena", "unity")
	if err != nil {
		t.Fatal(err)
	}
	if len(unity) != 2 || !strings.Contains(string(unity[0].Data), `"position": [
        -1,
        0,
        2
      ],
      "yaw": -90`) || !strings.Contains(string(unity[1].Data), "class SpawnMarkers_arena") {
		t.Errorf("unity files:\n%s", unity[0].Data)
	}
	unreal, err := EngineFiles(res, "arena", "unreal")
	if err != nil {
		t.Fatal(err)
	}
	if len(unreal) != 2 || !strings.Contains(string(unreal[0].Data), `"position": [
        100,
        200,
        92
      ],
      "yaw": 0`) || !strings.Contains(string(unreal[1].Data), `"arena.spawns.unreal.json"`) || strings.Contains(string(unreal[1].Data), "__LEVEL__") {
		t.Errorf("unreal files:\n%s", unreal[0].Data)
	}
	if _, err := EngineFiles(res, "arena", "cryengine"); err == nil {
		t.Error("unknown engine accepted")
	}
}
