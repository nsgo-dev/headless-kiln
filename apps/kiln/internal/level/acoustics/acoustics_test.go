package acoustics

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var update = flag.Bool("update", false, "rewrite the engine goldens in testdata")

// surface is one object's triangles, all of one material.
type surface struct {
	object, material string
	tris             [][3][3]float64
}

// quad is the rectangle a, b, c, d as two triangles.
func quad(a, b, c, d [3]float64) [][3][3]float64 {
	return [][3][3]float64{{a, b, c}, {a, c, d}}
}

// levelScene builds a scene with one object per surface, each part named after its material.
func levelScene(surfaces []surface) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	for i, s := range surfaces {
		n := scene3d.NewNode(s.object)
		_ = root.AddChild(n)
		b.Objects[s.object] = n
		var m render3d.Mesh
		for _, t := range s.tris {
			for _, v := range t {
				m.Indices = append(m.Indices, uint32(len(m.Positions)))
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
				m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			}
		}
		id := uint32(i + 1)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: s.object, Parts: []scenemodel.Part{{
			Mesh: m, MeshID: id, MaterialID: id, Material: scenemodel.Material{Name: s.material, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		}}})
		b.Meshes++
		b.Materials++
	}
	return &sceneclothedit1.Scene{Path: "level.glb", Built: b}
}

// boxFaces are the six faces of the box lo..hi, wound to face inward.
func boxFaces(lo, hi [3]float64) (floor, ceiling, walls [][3][3]float64) {
	x0, y0, z0 := lo[0], lo[1], lo[2]
	x1, y1, z1 := hi[0], hi[1], hi[2]
	floor = quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0})
	ceiling = quad([3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	walls = append(walls, quad([3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x0, y1, z1}, [3]float64{x0, y0, z1})...)
	walls = append(walls, quad([3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0})...)
	walls = append(walls, quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})...)
	walls = append(walls, quad([3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z1})...)
	return floor, ceiling, walls
}

func analyze(t *testing.T, surfaces []surface) *Level {
	t.Helper()
	lv, err := Analyze(levelScene(surfaces), nil, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	return lv
}

func near(t *testing.T, what string, got, want, rel float64) {
	t.Helper()
	if math.Abs(got-want) > rel*math.Abs(want) {
		t.Errorf("%s = %v, want %v within %v%%", what, got, want, rel*100)
	}
}

// A closed 6 x 3 x 4 m box: V = 72 m³, S = 108 m², and the RT60 is the analytic Sabine or Eyring time of its surfaces' absorption.
func TestClosedBoxRT60(t *testing.T) {
	floor, ceiling, walls := boxFaces([3]float64{0, 0, 0}, [3]float64{6, 3, 4})
	for _, tc := range []struct {
		name, floorMat string
		formula        string
	}{
		{"concrete", "Concrete", "sabine"},
		{"carpeted", "Carpet", "eyring"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lv := analyze(t, []surface{
				{"floor", tc.floorMat, floor},
				{"shell", "Concrete", append(append([][3][3]float64{}, ceiling...), walls...)},
			})
			if !lv.Enclosed || len(lv.Rooms) != 1 || len(lv.Portals) != 0 {
				t.Fatalf("enclosed %v, %d rooms, %d portals; want one closed room", lv.Enclosed, len(lv.Rooms), len(lv.Portals))
			}
			r := lv.Rooms[0]
			const v, s, floorArea = 72.0, 108.0, 24.0
			near(t, "volume", r.Volume, v, 0.01)
			near(t, "surface area", r.SurfaceArea, s, 0.01)
			table := map[string]Preset{}
			for _, p := range Presets() {
				table[p.Name] = p
			}
			fp := table[map[string]string{"Concrete": "concrete", "Carpet": "carpet"}[tc.floorMat]]
			for k := range 3 {
				a := floorArea*fp.Absorption[k] + (s-floorArea)*table["concrete"].Absorption[k]
				sabine := 24 * math.Ln10 / SpeedOfSound * v / a
				eyring := 24 * math.Ln10 / SpeedOfSound * v / (-s * math.Log(1-a/s))
				near(t, "mean absorption", r.Absorption[k], a/s, 0.01)
				near(t, "sabine", r.Sabine[k], sabine, 0.02)
				near(t, "eyring", r.Eyring[k], eyring, 0.02)
			}
			if r.Formula != tc.formula {
				t.Errorf("formula %s, want %s", r.Formula, tc.formula)
			}
			want := r.Sabine
			if tc.formula == "eyring" {
				want = r.Eyring
			}
			if r.RT60 != want {
				t.Errorf("rt60 %v, want the %s times %v", r.RT60, tc.formula, want)
			}
			// The sanity check of Sabine's 0.161 V/A on the concrete box: 0.161 * 72 / (108 * 0.07) ≈ 1.53 s.
			if tc.name == "concrete" {
				near(t, "mid rt60", r.RT60[1], 0.161*72/(108*0.07), 0.01)
			}
		})
	}
}

// twoRooms is an 8 x 3 x 4 m box split at x = 4.25, inside a column of voxels, by a thin partition with a doorway 1.46 m wide (z 1.27 to 2.73) and 2.23 m tall.
func twoRooms() []surface {
	floor, ceiling, walls := boxFaces([3]float64{0, 0, 0}, [3]float64{8, 3, 4})
	const x = 4.25
	p := func(y, z float64) [3]float64 { return [3]float64{x, y, z} }
	var part [][3][3]float64
	part = append(part, quad(p(0, 0), p(3, 0), p(3, 1.27), p(0, 1.27))...)
	part = append(part, quad(p(0, 2.73), p(3, 2.73), p(3, 4), p(0, 4))...)
	part = append(part, quad(p(2.23, 1.27), p(3, 1.27), p(3, 2.73), p(2.23, 2.73))...)
	return []surface{
		{"floor", "WoodFloor", floor},
		{"shell", "Plaster", append(append([][3][3]float64{}, ceiling...), walls...)},
		{"partition", "Brick", part},
	}
}

func TestTwoRoomsPortal(t *testing.T) {
	lv := analyze(t, twoRooms())
	if len(lv.Rooms) != 2 || len(lv.Portals) != 1 {
		t.Fatalf("%d rooms and %d portals, want 2 and 1", len(lv.Rooms), len(lv.Portals))
	}
	p := lv.Portals[0]
	if !p.Measured {
		t.Fatal("the doorway was not measured")
	}
	near(t, "portal width", p.Width, 1.46, 0.07)
	near(t, "portal height", p.Height, 2.23, 0.05)
	near(t, "portal x", p.Center[0], 4.25, 0.03)
	near(t, "portal z", p.Center[2], 2, 0.03)
	near(t, "portal y", p.Center[1], 2.23/2, 0.05)
	if math.Abs(p.Normal[0]) != 1 {
		t.Errorf("portal normal %v, want along x", p.Normal)
	}
	if p.RoomA == p.RoomB {
		t.Errorf("portal joins room %d to itself", p.RoomA)
	}
	for i, r := range lv.Rooms {
		if len(r.Portals) != 1 || r.Portals[0] != 0 {
			t.Errorf("%s portals %v, want [0]", r.Name, r.Portals)
		}
		// The halves are 4.25 and 3.75 m long, 3 m tall and 4 m deep; the doorway closes each.
		near(t, r.Name+" volume", r.Volume, []float64{51, 45}[i], 0.03)
		near(t, r.Name+" open area", r.OpenArea, 1.46*2.23, 0.1)
		if r.Bounds.Min[0] > 0.01 && r.Bounds.Max[0] < 7.99 {
			t.Errorf("%s bounds %v do not reach an end wall", r.Name, r.Bounds)
		}
	}
}

func TestMaterialBands(t *testing.T) {
	rules, err := ParseMap("Hall*=plaster")
	if err != nil {
		t.Fatal(err)
	}
	mats := Resolve([]scenescatter.NavMaterial{
		{Name: "Concrete_Wall"},
		{Name: "Living_Rug"},
		{Name: "Mystery"},
		{Name: "Panel", Surface: "metal"},
		{Name: "Hall_Wood"},
	}, rules)
	want := []struct{ preset, from string }{
		{"concrete", "surface"},
		{"carpet", "surface"},
		{Generic, "surface"},
		{"metal", "tag"},
		{"plaster", "map"},
	}
	for i, w := range want {
		if mats[i].Preset != w.preset || mats[i].From != w.from {
			t.Errorf("%s: %s from %s, want %s from %s", mats[i].Name, mats[i].Preset, mats[i].From, w.preset, w.from)
		}
	}
	if m := Resolve([]scenescatter.NavMaterial{{Name: "red_brick"}}, nil)[0]; m.Preset != "brick" || m.From != "name" {
		t.Errorf("red_brick: %s from %s, want brick from name", m.Preset, m.From)
	}
	carpet := Presets()[presetIndex("carpet")]
	if carpet.Absorption != (Bands{0.24, 0.69, 0.73}) || carpet.Transmission != (Bands{0.02, 0.005, 0.003}) || carpet.Scattering != 0.05 {
		t.Errorf("carpet %+v, want Steam Audio's", carpet)
	}
	if _, err := ParseMap("x=velvet"); err == nil {
		t.Error("ParseMap accepted an unknown preset")
	}
	// Every surface type maps to a preset in the table.
	for _, st := range authorglb.BuiltinSurfaceTypes() {
		if p, ok := surfacePresets[st.Name]; ok && presetIndex(p) < 0 {
			t.Errorf("surface %s maps to unknown preset %s", st.Name, p)
		}
	}
}

func TestOpenGeometryHasNoRoom(t *testing.T) {
	floor, _, walls := boxFaces([3]float64{0, 0, 0}, [3]float64{6, 3, 4})
	for name, surfaces := range map[string][]surface{
		"roofless box": {{"floor", "Grass", floor}, {"walls", "Stone", walls}},
		"ground":       {{"ground", "Grass", quad([3]float64{-10, 0, -10}, [3]float64{-10, 0, 10}, [3]float64{10, 0, 10}, [3]float64{10, 0, -10})}},
	} {
		lv := analyze(t, surfaces)
		if lv.Enclosed || len(lv.Rooms) != 0 || len(lv.Portals) != 0 {
			t.Errorf("%s: enclosed %v with %d rooms and %d portals, want no room", name, lv.Enclosed, len(lv.Rooms), len(lv.Portals))
		}
		if lv.MeshTriangles == 0 {
			t.Errorf("%s: no acoustic mesh", name)
		}
	}
}

func TestSkippedObjectsLeaveTheMesh(t *testing.T) {
	surfaces := twoRooms()
	door := quad([3]float64{4.3, 0, 1.3}, [3]float64{4.3, 2.2, 1.3}, [3]float64{4.3, 2.2, 2.7}, [3]float64{4.3, 0, 2.7})
	surfaces = append(surfaces, surface{"door", "Wood", door})
	sc := levelScene(surfaces)
	lv, err := Analyze(sc, map[string]string{"door": "dynamic body"}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(lv.Portals) != 1 {
		t.Fatalf("%d portals with the door skipped, want 1", len(lv.Portals))
	}
	full := analyze(t, twoRooms())
	if lv.Triangles != full.Triangles {
		t.Errorf("%d triangles, want the %d without the door", lv.Triangles, full.Triangles)
	}
}

func TestDeterministic(t *testing.T) {
	encode := func() []byte {
		lv := analyze(t, twoRooms())
		var all bytes.Buffer
		js, err := json.Marshal(lv)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(js)
		for _, e := range Engines {
			files, err := EngineFiles(lv, "level", e)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				all.WriteString(f.Name)
				all.Write(f.Data)
			}
		}
		for _, enc := range []func(*Level) ([]byte, error){MeshGLB, DebugGLB} {
			b, err := enc(lv)
			if err != nil {
				t.Fatal(err)
			}
			all.Write(b)
		}
		return all.Bytes()
	}
	a, b := encode(), encode()
	if !bytes.Equal(a, b) {
		t.Fatal("two runs over the same level differ")
	}
}

// goldenLevel is a fixed two-room level, so the engine goldens test the writers alone, independent of the floating point of the analysis.
func goldenLevel() *Level {
	presets := Presets()
	lv := &Level{
		Enclosed: true,
		Presets:  []Preset{presets[presetIndex("concrete")], presets[presetIndex("carpet")]},
		Mesh: &authormeshdecimate.AcousticMesh{
			Positions:   [][3]float64{{0, 0, 0}, {8, 0, 0}, {8, 0, 4}, {0, 0, 4}, {0, 3, 0}, {8, 3, 0}},
			Indices:     []uint32{0, 2, 1, 0, 3, 2, 0, 1, 5, 0, 5, 4},
			TriMaterial: []int{1, 1, 0, 0},
		},
	}
	room := func(id int, x0, x1 float64, rt Bands) Room {
		return Room{
			ID: id, Name: []string{"room_0", "room_1"}[id],
			Bounds: scenecore4.Box{Min: scenecore2.Vec{x0, 0, 0}, Max: scenecore2.Vec{x1, 3, 4}}, Center: [3]float64{(x0 + x1) / 2, 1.5, 2},
			Volume: 48, SurfaceArea: 76, OpenArea: 3.2, Absorption: Bands{0.12, 0.3, 0.33}, Transmission: Bands{0.02, 0.004, 0.002},
			RT60: rt, Formula: "eyring", Portals: []int{0}, Neighbors: []int{1 - id},
		}
	}
	lv.Rooms = []Room{room(0, 0, 4, Bands{1.1, 0.42, 0.37}), room(1, 4, 8, Bands{2.4, 1.6, 0.9})}
	lv.Portals = []Portal{{
		Name: "portal_0", Center: [3]float64{4, 1.1, 2}, Normal: [3]float64{1, 0, 0}, Right: [3]float64{0, 0, -1}, Up: [3]float64{0, 1, 0},
		Width: 1.45, Height: 2.2, Depth: 1, RoomA: 0, RoomB: 1, Measured: true,
	}}
	return lv
}

func TestEngineGoldens(t *testing.T) {
	lv := goldenLevel()
	for _, e := range Engines {
		files, err := EngineFiles(lv, "level", e)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			golden(t, f.Name, f.Data)
		}
	}
	if _, err := EngineFiles(lv, "level", "fmod"); err == nil {
		t.Error("EngineFiles accepted an unknown engine")
	}
}

func TestGodotReverbMapping(t *testing.T) {
	// Godot's comb feedback spans 0.7 to 0.98, about 0.6 to 10.7 seconds of RT60.
	if got := godotRoomSize(0.3); got != 0 {
		t.Errorf("room_size(0.3 s) = %v, want 0", got)
	}
	if got := godotRoomSize(30); got != 1 {
		t.Errorf("room_size(30 s) = %v, want 1", got)
	}
	rs := godotRoomSize(2)
	g := 0.7 + 0.28*rs
	near(t, "rt60 at the mapped room_size", -3*godotCombDelay/math.Log10(g), 2, 0.001)
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the golden:\n%s", name, got)
	}
}
