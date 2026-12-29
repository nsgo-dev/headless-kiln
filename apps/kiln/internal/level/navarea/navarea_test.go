package navarea

import (
	"encoding/json"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestResolveAreas(t *testing.T) {
	in := scenescatter.NavMeshInput{
		Materials: []scenescatter.NavMaterial{
			{Name: "Road_Asphalt"},
			{Name: "Field", Surface: "grass"},
			{Name: "Pond", Surface: "water"},
			{Name: "Lava_Flow"},
			{Name: "Tarmac", Surface: "concrete"},
			{Name: "Ice_Sheet"},
		},
		TriMaterial: []int{0, 1, 2, 3, 4, 5},
	}
	rules, err := ParseMap("lava*=lava")
	if err != nil {
		t.Fatal(err)
	}
	costs, err := ParseCosts("road=0.5, lava=20")
	if err != nil {
		t.Fatal(err)
	}
	tags, mats, err := Resolve(in, Options{Map: rules, Costs: costs})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ area, from string }{{"road", "name"}, {"walk", "tag"}, {Unwalkable, "tag"}, {"lava", "map"}, {"road", "tag"}, {"hazard", "name"}}
	for i, w := range want {
		if mats[i].Area != w.area || mats[i].From != w.from {
			t.Errorf("material %s: area %q from %q, want %q from %q", mats[i].Name, mats[i].Area, mats[i].From, w.area, w.from)
		}
	}
	var names []string
	for _, a := range tags.Areas {
		names = append(names, a.Name+"="+strconv.FormatFloat(a.Cost, 'g', -1, 64))
	}
	if got := strings.Join(names, ","); got != "walk=1,road=0.5,hazard=5,lava=20" {
		t.Errorf("areas = %s", got)
	}
	if got := tags.Tri; got[0] != 1 || got[1] != 0 || got[2] != scenescatter.NavAreaUnwalkable || got[3] != 3 || got[4] != 1 || got[5] != 2 {
		t.Errorf("triangle areas = %v", got)
	}

	if _, _, err := Resolve(in, Options{Costs: map[string]float64{"swamp": 2}}); err == nil {
		t.Error("a cost for an unknown area passed")
	}
	for _, bad := range []string{"", "road", "=road", "[=road", "x=Bad Name"} {
		if _, err := ParseMap(bad); err == nil {
			t.Errorf("ParseMap(%q) passed", bad)
		}
	}
	for _, bad := range []string{"", "road", "road=0", "road=-1", "road=x", "unwalkable=2"} {
		if _, err := ParseCosts(bad); err == nil {
			t.Errorf("ParseCosts(%q) passed", bad)
		}
	}
}

// testMesh is a 4 x 3 m floor: a walk row, a road row and a water row, with the water left out.
func testMesh(t *testing.T) *scenescatter.NavMeshData {
	t.Helper()
	var tris [][3][3]float64
	var tri []int
	for x := range 4 {
		for z := range 3 {
			p00, p01, p11, p10 := [3]float64{float64(x), 0, float64(z)}, [3]float64{float64(x), 0, float64(z + 1)}, [3]float64{float64(x + 1), 0, float64(z + 1)}, [3]float64{float64(x + 1), 0, float64(z)}
			tris = append(tris, [3][3]float64{p00, p01, p11}, [3][3]float64{p00, p11, p10})
			area := []int{0, 1, scenescatter.NavAreaUnwalkable}[z]
			tri = append(tri, area, area)
		}
	}
	nm, err := sceneobject.BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "road", Cost: 0.5}}, Tri: tri}, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	return nm
}

var godotNumber = regexp.MustCompile(`-?[0-9.]+(?:e-?[0-9]+)?`)

// parseGodotMesh reads back the vertices and polygons of a NavigationMesh section.
func parseGodotMesh(t *testing.T, text string) ([][3]float64, [][]int) {
	t.Helper()
	vline := regexp.MustCompile(`(?m)^vertices = PackedVector3Array\((.*)\)$`).FindStringSubmatch(text)
	pline := regexp.MustCompile(`(?m)^polygons = \[(.*)\]$`).FindStringSubmatch(text)
	if vline == nil || pline == nil {
		t.Fatalf("no vertices or polygons in\n%s", text)
	}
	nums := godotNumber.FindAllString(vline[1], -1)
	if len(nums)%3 != 0 {
		t.Fatalf("%d vertex numbers", len(nums))
	}
	var verts [][3]float64
	for i := 0; i < len(nums); i += 3 {
		var v [3]float64
		for k := range 3 {
			f, err := strconv.ParseFloat(nums[i+k], 64)
			if err != nil {
				t.Fatal(err)
			}
			v[k] = f
		}
		verts = append(verts, v)
	}
	var polys [][]int
	for _, m := range regexp.MustCompile(`PackedInt32Array\(([^)]*)\)`).FindAllStringSubmatch(pline[1], -1) {
		var p []int
		for f := range strings.SplitSeq(m[1], ",") {
			i, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || i < 0 || i >= len(verts) {
				t.Fatalf("polygon index %q of %d vertices", f, len(verts))
			}
			p = append(p, i)
		}
		polys = append(polys, p)
	}
	return verts, polys
}

func TestEngineFiles(t *testing.T) {
	nm := testMesh(t)
	if len(nm.Excluded) == 0 || nm.Areas[0].Polys == 0 || nm.Areas[1].Polys == 0 {
		t.Fatalf("test mesh: %d excluded, areas %+v", len(nm.Excluded), nm.Areas)
	}
	agent := Agent{Radius: 0, Height: 1.8, MaxClimb: 0.4, MaxSlope: 45}

	godot, err := EngineFiles(nm, agent, "yard", "godot")
	if err != nil {
		t.Fatal(err)
	}
	if len(godot) != 2 || godot[0].Name != "yard.navmesh.tres" || godot[1].Name != "yard.navmesh.tscn" {
		t.Fatalf("godot files %v", godot)
	}
	res := string(godot[0].Data)
	if !strings.HasPrefix(res, "[gd_resource type=\"NavigationMesh\" format=3]\n\n[resource]\n") || !strings.Contains(res, "agent_height = 1.8\n") {
		t.Errorf("resource header:\n%s", res)
	}
	verts, polys := parseGodotMesh(t, res)
	if len(verts) != len(nm.Vertices) || len(polys) != len(nm.Polys) {
		t.Fatalf("round trip: %d vertices, %d polygons; want %d, %d", len(verts), len(polys), len(nm.Vertices), len(nm.Polys))
	}
	for i, p := range polys {
		if len(p) != len(nm.Polys[i].Vertices) {
			t.Fatalf("polygon %d has %d vertices, want %d", i, len(p), len(nm.Polys[i].Vertices))
		}
		for k, vi := range p {
			w := nm.Vertices[nm.Polys[i].Vertices[k]]
			if math.Abs(verts[vi][0]-w[0]) > 1e-6 || math.Abs(verts[vi][1]-w[1]) > 1e-6 || math.Abs(verts[vi][2]-w[2]) > 1e-6 {
				t.Fatalf("polygon %d vertex %d = %v, want %v", i, k, verts[vi], w)
			}
		}
	}
	tscn := string(godot[1].Data)
	if strings.Count(tscn, "type=\"NavigationRegion3D\"") != 2 || !strings.Contains(tscn, "travel_cost = 2\n") || !strings.Contains(tscn, "travel_cost = 1\n") {
		t.Errorf("area scene (walk 1 and road 0.5 scale to 2 and 1):\n%s", tscn)
	}
	sections := strings.Split(tscn, "[sub_resource")
	total := 0
	for _, sec := range sections[1:] {
		_, ps := parseGodotMesh(t, sec)
		total += len(ps)
	}
	if total != len(nm.Polys) {
		t.Errorf("area scene holds %d polygons, want %d", total, len(nm.Polys))
	}

	unity, err := EngineFiles(nm, agent, "yard", "unity")
	if err != nil {
		t.Fatal(err)
	}
	var udoc unityDoc
	if err := json.Unmarshal(unity[0].Data, &udoc); err != nil {
		t.Fatal(err)
	}
	if len(udoc.Polys) != len(nm.Polys) || udoc.Areas[0].Cost != 2 || udoc.Areas[1].Cost != 1 || udoc.Areas[1].KilnCost != 0.5 {
		t.Errorf("unity json: %d polys, areas %+v", len(udoc.Polys), udoc.Areas)
	}
	if v := nm.Vertices[nm.Polys[0].Vertices[0]]; udoc.Polys[0].Vertices[0] != -v[0] || udoc.Polys[0].Vertices[2] != v[2] {
		t.Errorf("unity vertex %v from %v: X not mirrored", udoc.Polys[0].Vertices[:3], v)
	}
	if unity[1].Name != "yard.navmesh.unity.cs" || !strings.Contains(string(unity[1].Data), "class NavMeshAreas_yard") || !strings.Contains(string(unity[1].Data), "\"yard.navmesh.unity.json\"") {
		t.Errorf("unity script %s", unity[1].Name)
	}

	unreal, err := EngineFiles(nm, agent, "yard", "unreal")
	if err != nil {
		t.Fatal(err)
	}
	var rdoc unrealDoc
	if err := json.Unmarshal(unreal[0].Data, &rdoc); err != nil {
		t.Fatal(err)
	}
	if want := nm.Areas[1].Polys + len(nm.Excluded); len(rdoc.Volumes) != want {
		t.Errorf("unreal: %d volumes, want %d", len(rdoc.Volumes), want)
	}
	// The road row and the water row are 4 x 1 m rectangles: each volume's footprint is its polygon's rectangle, centred on it, in centimetres with glTF Z as Unreal Y.
	var roadArea, waterArea float64
	for _, v := range rdoc.Volumes {
		a := 4 * v.Extent[0] * v.Extent[1] / 1e4
		switch v.Area {
		case "road":
			roadArea += a
			if v.Location[1] < 100 || v.Location[1] > 200 {
				t.Errorf("road volume at %v", v.Location)
			}
		case Unwalkable:
			waterArea += a
			if v.Location[1] < 200 || v.Location[1] > 300 {
				t.Errorf("water volume at %v", v.Location)
			}
		default:
			t.Errorf("volume in area %q", v.Area)
		}
	}
	if math.Abs(roadArea-nm.Areas[1].Area) > 1e-6 || math.Abs(waterArea-4) > 1e-6 {
		t.Errorf("volume footprints: road %v m^2 (mesh %v), water %v m^2 (want 4)", roadArea, nm.Areas[1].Area, waterArea)
	}
	if !strings.Contains(string(unreal[1].Data), "unreal.NavModifierVolume") || !strings.Contains(string(unreal[1].Data), "\"yard.navmesh.unreal.json\"") {
		t.Error("unreal script")
	}
	if _, err := EngineFiles(nm, agent, "yard", "cry"); err == nil {
		t.Error("unknown engine passed")
	}
}

// TestLiquidNames holds which materials are liquids: those named or tagged so, and not what only lies in, around or is named after one.
func TestLiquidNames(t *testing.T) {
	for _, c := range []struct{ name, tag, want string }{
		{"water", "", "water"}, {"Water.001", "", "water"}, {"island_ocean", "", "water"}, {"creek_water_mat", "", "water"}, {"pool", "water", "water"},
		{"lava", "", Lava}, {"molten_magma", "", Lava}, {"island_caldera_lava", "", Lava}, {"Acid2", "", Lava}, {"lava", "default", Lava}, {"slime", "acid", Lava},
		{"river_bed", "", ""}, {"river_rock", "", ""}, {"lava_rock", "", ""}, {"lava_crust", "", ""}, {"acid_lime", "", ""}, {"water_tank", "", ""}, {"hazard", "", ""}, {"hazard_stripes", "", ""}, {"lava", "stone", ""}, {"", "", ""},
	} {
		in := scenescatter.NavMeshInput{
			Tris:        [][3][3]float64{{{0, 0, 0}, {0, 0, 2}, {2, 0, 0}}},
			Materials:   []scenescatter.NavMaterial{{Name: c.name, Surface: c.tag}},
			TriMaterial: []int{0},
		}
		kinds, liquids := Ground(in, nil)
		got := ""
		if len(liquids) > 0 {
			got = liquids[0].Surface
			if liquids[0].Area != 2 {
				t.Errorf("%s: %g m^2, want 2", c.name, liquids[0].Area)
			}
		}
		if got != c.want || (kinds == nil) != (c.want == "") {
			t.Errorf("material %q tagged %q: liquid %q with kinds %v, want %q", c.name, c.tag, got, kinds, c.want)
		}
		if c.want == "" {
			continue
		}
		if kinds, liquids := Ground(in, []MapRule{{Glob: "*", Area: Walk}}); kinds != nil || liquids != nil {
			t.Errorf("material %q mapped to walk is still a liquid: %v %v", c.name, kinds, liquids)
		}
	}
}
