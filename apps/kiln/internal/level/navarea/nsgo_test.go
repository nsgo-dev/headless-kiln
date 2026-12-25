package navarea

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// yardMesh is a 12 x 8 m level of 1 m cells: walk pads at both ends of the bottom row with a strip of the strip area between them, and a road loop round a water pool, left out, that joins the pads the long way.
func yardMesh(t *testing.T, strip scenescatter.NavArea, roadCost, radius float64) *scenescatter.NavMeshData {
	t.Helper()
	var tris [][3][3]float64
	var tri []int
	for x := range 12 {
		for z := range 8 {
			p00, p01, p11, p10 := [3]float64{float64(x), 0, float64(z)}, [3]float64{float64(x), 0, float64(z + 1)}, [3]float64{float64(x + 1), 0, float64(z + 1)}, [3]float64{float64(x + 1), 0, float64(z)}
			tris = append(tris, [3][3]float64{p00, p01, p11}, [3][3]float64{p00, p11, p10})
			area := 1
			switch {
			case z < 2 && x >= 2 && x < 10:
				area = 2
			case z < 2:
				area = 0
			case z < 6 && x >= 2 && x < 10:
				area = scenescatter.NavAreaUnwalkable
			}
			tri = append(tri, area, area)
		}
	}
	opts := scenescatter.DefaultNavMeshOptions()
	opts.AgentRadius = radius
	areas := []scenescatter.NavArea{{Name: Walk, Cost: 1}, {Name: "road", Cost: roadCost}, strip}
	if strip.Name == Walk {
		areas = areas[:2]
		for i, a := range tri {
			if a == 2 {
				tri[i] = 0
			}
		}
	}
	nm, err := sceneobject.BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: areas, Tri: tri}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return nm
}

func nsgoFile(t *testing.T, files []File, name string) []byte {
	t.Helper()
	for _, f := range files {
		if f.Name == name {
			return f.Data
		}
	}
	t.Fatalf("no %s in %d files", name, len(files))
	return nil
}

// nsgoRuntime loads the files as a game does, with no code of its own: navbake3d.Parse and File.NavMeshSet, which builds each mesh with its polygons' areas and installs the file's area costs as the set's filter.
func nsgoRuntime(t *testing.T, files []File, stem string) (*pathfind3d.NavMeshSet, *pathfind3d.NavMesh, *navbake3d.File) {
	t.Helper()
	for _, fl := range files {
		if fl.Name != stem+".navmesh.yaml" && fl.Name != stem+".navmesh.scene.yaml" {
			t.Errorf("unexpected file %s beside the mesh", fl.Name)
		}
	}
	raw := nsgoFile(t, files, stem+".navmesh.yaml")
	f, err := navbake3d.Parse(raw)
	if err != nil {
		t.Fatalf("navbake3d.Parse: %v\n%s", err, raw)
	}
	again, err := navbake3d.Encode(f)
	if err != nil || !bytes.Equal(again, raw) {
		t.Errorf("parse and encode changed the file (%v)", err)
	}
	set := f.NavMeshSet()
	rt, ok := set.Static(NSGoAgent)
	if !ok {
		t.Fatalf("no mesh for agent %q", NSGoAgent)
	}
	return set, rt, f
}

func vec(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func nsgoPathLength(pts []math3d.Vec3) float64 {
	l := 0.0
	for i := 1; i < len(pts); i++ {
		l += float64(pts[i].Dist(pts[i-1]))
	}
	return l
}

// comparePaths runs kiln's path query and NSGo Game's NavMeshSet.FindPath, under the filter the file installs, between start and goal and checks they agree: both found, the same ends, the same areas crossed, and path lengths within tol of each other, NSGo Game's funnelled path against kiln's through portal midpoints.
func comparePaths(t *testing.T, nm *scenescatter.NavMeshData, set *pathfind3d.NavMeshSet, rt *pathfind3d.NavMesh, ids map[string]int, start, goal [3]float64, tol float64) (kl, nl float64) {
	t.Helper()
	kp := nm.FindPath(start, goal)
	np, ok := set.FindPath(pathfind3d.AgentType{Name: NSGoAgent}, vec(start), vec(goal))
	if !kp.Found || !ok {
		t.Fatalf("kiln found %v, NSGo Game found %v", kp.Found, ok)
	}
	if d := float64(np[0].Dist(vec(kp.Waypoints[0]))); d > 1e-3 {
		t.Errorf("start %v, kiln %v", np[0], kp.Waypoints[0])
	}
	if d := float64(np[len(np)-1].Dist(vec(kp.Waypoints[len(kp.Waypoints)-1]))); d > 1e-3 {
		t.Errorf("goal %v, kiln %v", np[len(np)-1], kp.Waypoints[len(kp.Waypoints)-1])
	}
	var kAreas, nAreas []int
	for _, id := range kp.PolyIDs {
		if a := ids[polyArea(&nm.Polys[id])]; !slices.Contains(kAreas, a) {
			kAreas = append(kAreas, a)
		}
	}
	corridor, ok := rt.FindCorridorWithFilter(vec(start), vec(goal), set.Filter())
	if !ok {
		t.Fatal("no corridor")
	}
	for _, i := range corridor {
		if a := int(rt.PolygonArea(i)); !slices.Contains(nAreas, a) {
			nAreas = append(nAreas, a)
		}
	}
	slices.Sort(kAreas)
	slices.Sort(nAreas)
	if !slices.Equal(kAreas, nAreas) {
		t.Errorf("kiln's path crosses areas %v, NSGo Game's %v", kAreas, nAreas)
	}
	kl, nl = kp.Length, nsgoPathLength(np)
	if math.Abs(nl-kl) > tol*kl {
		t.Errorf("NSGo Game's path is %.3f m, kiln's %.3f m: want within %g of it", nl, kl, tol)
	}
	return kl, nl
}

func TestNSGoFilesPaths(t *testing.T) {
	start, goal := [3]float64{1, 0, 1}, [3]float64{11, 0, 1}
	ids := map[string]int{Walk: int(pathfind3d.NavAreaDefault), "road": int(pathfind3d.NavAreaRoad), "mud": int(pathfind3d.NavAreaMud)}
	walk := scenescatter.NavArea{Name: Walk, Cost: 1}
	for _, tc := range []struct {
		name             string
		strip            scenescatter.NavArea
		roadCost, radius float64
		road             bool
	}{
		{"default road cost takes the walk strip", walk, 0.8, 0, false},
		{"cheap road takes the loop", walk, 0.25, 0, true},
		{"cheap road with a 0.3 m agent", walk, 0.25, 0.3, true},
		{"road at 0.5 beats mud at 4", scenescatter.NavArea{Name: "mud", Cost: 4}, 0.5, 0, true},
		{"mud at 1.1 beats road at 0.9", scenescatter.NavArea{Name: "mud", Cost: 1.1}, 0.9, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nm := yardMesh(t, tc.strip, tc.roadCost, tc.radius)
			files, ds, err := NSGoFiles(nm, Agent{Radius: tc.radius, Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}, "yard")
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 2 {
				t.Fatalf("files %d, want the mesh and its scene", len(files))
			}
			set, rt, f := nsgoRuntime(t, files, "yard")
			m := f.Meshes[0]
			if m.Agent.Height != 1.8 || m.Agent.MaxClimb != 0.4 || m.Agent.MaxSlope != 45 || m.Agent.Radius != float32(tc.radius) {
				t.Errorf("agent %+v", m.Agent)
			}
			if slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return strings.HasPrefix(d.Field, "meshes[0].agent") }) {
				t.Errorf("agent diagnostics for values written as they are: %+v", ds)
			}
			if len(m.Links) != 0 {
				t.Errorf("%d links on a flat level", len(m.Links))
			}
			filter := set.Filter()
			if math.Abs(filter.AreaCost(pathfind3d.NavAreaRoad)-tc.roadCost) > 1e-6 || filter.AreaCost(pathfind3d.NavAreaDefault) != 1 || math.Abs(filter.AreaCost(pathfind3d.NavArea(ids[tc.strip.Name]))-tc.strip.Cost) > 1e-6 {
				t.Errorf("filter costs %v", filter.AreaCosts)
			}
			kl, nl := comparePaths(t, nm, set, rt, ids, start, goal, 0.15)
			if nl > kl+1e-3 {
				t.Errorf("on one floor NSGo Game's funnelled path (%.3f m) is longer than kiln's (%.3f m)", nl, kl)
			}
			if onRoad := nl > 12; onRoad != tc.road {
				t.Errorf("NSGo Game's path is %.3f m, want the road loop %v", nl, tc.road)
			}
			t.Logf("kiln %.3f m, NSGo Game %.3f m", kl, nl)
		})
	}
}

// TestNSGoSceneAgent walks a path_agent without costs of its own over the yard in the scene NSGoFiles writes, with BuiltScene.NavMesh3D and NavFilter3D set from the scene's navMesh file: the file's area costs send it round the cheap road, where the mesh alone takes the walk strip.
func TestNSGoSceneAgent(t *testing.T) {
	nm := yardMesh(t, scenescatter.NavArea{Name: Walk, Cost: 1}, 0.25, 0)
	files, _, err := NSGoFiles(nm, Agent{Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}, "yard")
	if err != nil {
		t.Fatal(err)
	}
	_, rt, f := nsgoRuntime(t, files, "yard")
	goal, costs := math3d.Vec3{X: 11, Z: 1}, f.NavFilter()
	for _, tc := range []struct {
		name   string
		filter *pathfind3d.NavFilter
		road   bool
	}{{"with the file's filter", &costs, true}, {"with the mesh alone", nil, false}} {
		doc, err := sceneformat.Parse(nsgoFile(t, files, "yard.navmesh.scene.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		doc.Layers = append(doc.Layers, sceneformat.LayerDoc{Name: "agents", Objects: []sceneformat.ObjectDoc{{ID: "walker", X: 1, PosZ: 1, Components: map[string]any{
			sceneformat.PathAgentComponentName: map[string]any{"version": sceneformat.ControllerComponentVersion, "maxSpeed": 2.0},
		}}}})
		built, err := sceneformat.Build(doc, nil)
		if err != nil {
			t.Fatal(err)
		}
		built.NavMesh3D, built.NavFilter3D = rt, tc.filter
		if !built.PathAgentMoveTo3D("walker", goal) {
			t.Fatalf("%s: the scene has no 3D path_agent", tc.name)
		}
		far := float32(0)
		o := built.Object("walker").Doc
		for range 60 * 60 {
			built.Step(time.Second / 60)
			far = max(far, o.PosZ)
			if math.Hypot(float64(o.X-goal.X), float64(o.PosZ-goal.Z)) < 0.5 {
				break
			}
		}
		if math.Hypot(float64(o.X-goal.X), float64(o.PosZ-goal.Z)) >= 0.5 {
			t.Fatalf("%s: the agent stopped at %v, %v", tc.name, o.X, o.PosZ)
		}
		if road := far > 5; road != tc.road {
			t.Errorf("%s: the agent strayed to z %v, want the road loop %v", tc.name, far, tc.road)
		}
	}
}

func TestNSGoFilesSteps(t *testing.T) {
	// Two 4 x 2 m ledges side by side along z = 2, the far one 0.2 m up: kiln joins them with step connections, NSGo Game with off-mesh links.
	var tris [][3][3]float64
	for _, l := range [][2]float64{{0, 0}, {2, 0.2}} {
		z0, y := l[0], l[1]
		for x := range 4 {
			p00, p01, p11, p10 := [3]float64{float64(x), y, z0}, [3]float64{float64(x), y, z0 + 2}, [3]float64{float64(x + 1), y, z0 + 2}, [3]float64{float64(x + 1), y, z0}
			tris = append(tris, [3][3]float64{p00, p01, p11}, [3][3]float64{p00, p11, p10})
		}
	}
	opts := scenescatter.DefaultNavMeshOptions()
	opts.MinArea = 0
	nm, err := sceneobject.BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: Walk, Cost: 1}}, Tri: make([]int, len(tris))}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if nm.Stats.StepConnections == 0 {
		t.Fatal("kiln made no step connections")
	}
	files, ds, err := NSGoFiles(nm, Agent{Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}, "ledges")
	if err != nil {
		t.Fatal(err)
	}
	set, rt, f := nsgoRuntime(t, files, "ledges")
	m := f.Meshes[0]
	if len(m.Links) == 0 || len(rt.OffMeshLinks()) != len(m.Links) {
		t.Fatalf("%d links written, %d attached", len(m.Links), len(rt.OffMeshLinks()))
	}
	if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Field == "meshes[0].links" }) {
		t.Errorf("no diagnostic for the step links: %+v", ds)
	}
	comparePaths(t, nm, set, rt, map[string]int{Walk: 0}, [3]float64{2, 0, 0.5}, [3]float64{2, 0.2, 3.5}, 0.15)

	scene, err := sceneformat.Parse(nsgoFile(t, files, "ledges.navmesh.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if scene.NavMesh != "ledges.navmesh.yaml" {
		t.Errorf("scene navMesh %q", scene.NavMesh)
	}
}

func TestNSGoAreaIDs(t *testing.T) {
	nm := &scenescatter.NavMeshData{
		Vertices: [][3]float64{{0, 0, 0}, {0, 0, 1}, {1, 0, 1}, {1, 0, 0}},
		Polys:    []scenescatter.NavPoly{{Vertices: []int{0, 1, 2, 3}, AreaType: "lava", Cost: 20}},
		Areas:    []scenescatter.NavArea{{Name: Walk, Cost: 1}, {Name: "rough", Cost: 1.5}, {Name: "mud", Cost: 2}, {Name: "lava", Cost: 20}, {Name: "hazard", Cost: 5}},
	}
	files, _, err := NSGoFiles(nm, Agent{Radius: 0.3, Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}, "pit")
	if err != nil {
		t.Fatal(err)
	}
	set, rt, pit := nsgoRuntime(t, files, "pit")
	var got []string
	for _, a := range pit.Areas {
		got = append(got, fmt.Sprintf("%s=%d:%g", a.Name, a.ID, a.Cost))
	}
	// rough takes NSGo Game's mud, so the mud area named in a map and lava take the first custom ids; hazard keeps its own.
	if want := "walk=0:1,rough=3:1.5,mud=10:2,lava=11:20,hazard=6:5"; strings.Join(got, ",") != want {
		t.Errorf("areas %s, want %s", strings.Join(got, ","), want)
	}
	if len(pit.Meshes[0].Polygons) != 1 || pit.Meshes[0].Polygons[0].Area != 11 || rt.PolygonCount() != 1 || rt.PolygonArea(0) != 11 {
		t.Errorf("polygons %+v, want the square in lava", pit.Meshes[0].Polygons)
	}
	if c := set.Filter().AreaCost(11); c != 20 {
		t.Errorf("lava costs %v in the set's filter, want 20", c)
	}

	big := &scenescatter.NavMeshData{}
	var ring []int
	for i := range 30 {
		a := 2 * math.Pi * float64(i) / 30
		big.Vertices = append(big.Vertices, [3]float64{math.Cos(a), 0, -math.Sin(a)})
		ring = append(ring, i)
	}
	big.Polys = []scenescatter.NavPoly{{Vertices: ring}}
	files, ds, err := NSGoFiles(big, Agent{Radius: 0.3, Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}, "disc")
	if err != nil {
		t.Fatal(err)
	}
	f, err := navbake3d.Parse(nsgoFile(t, files, "disc.navmesh.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tris := 0
	for _, p := range f.Meshes[0].Polygons {
		tris += len(p.Triangles)
	}
	if len(f.Meshes[0].Polygons) != 3 || tris != 28 || f.Settings.MaxVertsPerPoly != navbake3d.MaxVertsPerPolyLimit || len(ds) != 1 {
		t.Errorf("30-gon: %d polygons, %d triangles, maxVertsPerPoly %d, diagnostics %+v", len(f.Meshes[0].Polygons), tris, f.Settings.MaxVertsPerPoly, ds)
	}
	if rt := f.Meshes[0].NavMesh(); rt.PolygonCount() != 3 {
		t.Errorf("runtime mesh has %d polygons, want 3", rt.PolygonCount())
	}
}
