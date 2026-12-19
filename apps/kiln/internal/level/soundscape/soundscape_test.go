package soundscape

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/acoustics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// surface is one object's triangles, all of one material.
type surface struct {
	object, material string
	tris             [][3][3]float64
}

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

// boxFaces are the six faces of the box lo..hi.
func boxFaces(lo, hi [3]float64) [][3][3]float64 {
	x0, y0, z0 := lo[0], lo[1], lo[2]
	x1, y1, z1 := hi[0], hi[1], hi[2]
	var out [][3][3]float64
	out = append(out, quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0})...)
	out = append(out, quad([3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})...)
	out = append(out, quad([3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x0, y1, z1}, [3]float64{x0, y0, z1})...)
	out = append(out, quad([3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0})...)
	out = append(out, quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})...)
	out = append(out, quad([3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z1})...)
	return out
}

// flat is the horizontal rectangle x0..x1 by z0..z1 at height y.
func flat(x0, z0, x1, z1, y float64) [][3][3]float64 {
	return quad([3]float64{x0, y, z0}, [3]float64{x0, y, z1}, [3]float64{x1, y, z1}, [3]float64{x1, y, z0})
}

func meshOf(t *testing.T, surfaces []surface) scenescatter.NavMeshInput {
	t.Helper()
	in, err := sceneobject.NavMeshInputOf(levelScene(surfaces))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func sources(res *Result, rule string) []Emitter {
	var out []Emitter
	for _, e := range res.Emitters {
		if e.Kind == KindSource && e.Rule == rule {
			out = append(out, e)
		}
	}
	return out
}

func minGap(es []Emitter) float64 {
	gap := math.Inf(1)
	for i := range es {
		for j := i + 1; j < len(es); j++ {
			gap = math.Min(gap, dist(es[i].Position, es[j].Position))
		}
	}
	return gap
}

func TestDefaultRules(t *testing.T) {
	r := DefaultRules()
	if len(r.Sources) == 0 || len(r.Beds.Rooms) == 0 || r.Beds.Outdoor == "" {
		t.Fatalf("built-in rules %+v", r)
	}
	for _, s := range r.Sources {
		if s.Category == "" {
			t.Errorf("rule %s has no category", s.Name)
		}
	}
	if r.Sources[slices.IndexFunc(r.Sources, func(s Rule) bool { return s.Name == "lamp" })].Category != "electric" {
		t.Error("lamp's category is not electric")
	}
}

func TestParseRulesErrors(t *testing.T) {
	const good = `version: 1
beds:
  volume: 0.5
  rooms:
    - size: small
      below: 50
      sound: a/small.sound.yaml
    - size: big
      sound: a/big.sound.yaml
sources:
  - name: water
    sound: a/water.sound.yaml
    surfaces: [Water]
    near: 1
    far: 10
    volume: 0.5
    spacing: 5
`
	r, err := ParseRules([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if r.Sources[0].Category != "water" || r.Sources[0].Surfaces[0] != "water" {
		t.Errorf("defaults not filled: %+v", r.Sources[0])
	}
	for _, tc := range []struct{ old, new, want string }{
		{"version: 1", "version: 2", "version"},
		{"    spacing: 5", "    spacing: 5\n    pitch: 2", "pitch"},
		{"a/water.sound.yaml", "../water.sound.yaml", "sound"},
		{"far: 10", "far: 0.5", "far"},
		{"surfaces: [Water]", "", "objects, materials or surfaces"},
		{"surfaces: [Water]", `objects: ["[x"]`, "bad glob"},
		{"below: 50\n      sound: a/small", "sound: a/small", "only the last size"},
		{"volume: 0.5\n    spacing", "volume: 2\n    spacing", "volume"},
		{"name: water", "name: Water", "name"},
	} {
		src := strings.Replace(good, tc.old, tc.new, 1)
		if src == good {
			t.Fatalf("%q not in the rules", tc.old)
		}
		if _, err := ParseRules([]byte(src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q -> %q: error %v, want one about %s", tc.old, tc.new, err, tc.want)
		}
	}
}

// A river 60 m long and 2 m wide gets emitters along it no closer than the rule's spacing, the same on every run.
func TestRiverSpacing(t *testing.T) {
	mesh := meshOf(t, []surface{
		{"ground", "Concrete", flat(-10, -10, 70, 10, 0)},
		{"river", "RiverSurface", flat(0, -1, 60, 1, 0.1)},
	})
	rules := DefaultRules()
	res := Place(Input{Mesh: mesh}, rules)
	water := sources(res, "water")
	if len(water) < 5 || len(water) > 7 {
		t.Fatalf("%d water emitters, want about 6 along 60 m at 10 m spacing: %+v", len(water), water)
	}
	if g := minGap(water); g < 10-1e-3 {
		t.Errorf("water emitters %.3f m apart, under the 10 m spacing", g)
	}
	for _, e := range water {
		if e.Position[0] < 0 || e.Position[0] > 60 || math.Abs(e.Position[2]) > 1 || e.Position[1] != 0.1 {
			t.Errorf("%s at %v, off the river", e.ID, e.Position)
		}
		if !reflect.DeepEqual(e.Sources, []string{"river"}) || e.Far != 18 || e.Sound != "audio/ambience/water.sound.yaml" {
			t.Errorf("%+v", e)
		}
	}
	var weight float64
	for _, e := range water {
		weight += e.Weight
	}
	if math.Abs(weight-120) > 1e-2 {
		t.Errorf("emitters stand for %v m², want the river's 120", weight)
	}
	rep := res.Rules[slices.IndexFunc(res.Rules, func(r RuleReport) bool { return r.Name == "water" })]
	if rep.Area != 120 || !reflect.DeepEqual(rep.Objects, []string{"river"}) || !reflect.DeepEqual(rep.Materials, []string{"RiverSurface"}) {
		t.Errorf("water report %+v", rep)
	}
	if again := Place(Input{Mesh: mesh}, rules); !reflect.DeepEqual(again, res) {
		t.Error("a second run placed different emitters")
	}
}

// Torches closer than the fire rule's spacing share one emitter between them; one far away gets its own, and a torch with triangles sits at their centre.
func TestTorchesDoNotStack(t *testing.T) {
	mesh := meshOf(t, []surface{
		{"floor", "Stone", flat(-20, -20, 40, 20, 0)},
		{"Torch_mesh", "Iron", boxFaces([3]float64{29.9, 1.9, -0.1}, [3]float64{30.1, 2.1, 0.1})},
	})
	objects := []Object{
		{ID: "floor"}, {ID: "Torch_mesh"},
		{ID: "wall_torch_a", Position: [3]float64{0, 2, 0}},
		{ID: "wall_torch_b", Position: [3]float64{1, 2, 0}},
		{ID: "lamp_post", Name: "Street lamp", Position: [3]float64{10, 3, 0}},
		{ID: "old", Name: "fire", Position: [3]float64{5, 2, 0}},
	}
	res := Place(Input{Mesh: mesh, Objects: objects, Skip: map[string]bool{"old": true}}, DefaultRules())
	fire := sources(res, "fire")
	if len(fire) != 2 {
		t.Fatalf("%d fire emitters, want 2: %+v", len(fire), fire)
	}
	pair := fire[slices.IndexFunc(fire, func(e Emitter) bool { return len(e.Sources) == 2 })]
	if pair.Position != [3]float64{0.5, 2, 0} || !reflect.DeepEqual(pair.Sources, []string{"wall_torch_a", "wall_torch_b"}) || pair.Weight != 2 {
		t.Errorf("paired torches %+v", pair)
	}
	single := fire[slices.IndexFunc(fire, func(e Emitter) bool { return len(e.Sources) == 1 })]
	for k, want := range [3]float64{30, 2, 0} {
		if math.Abs(single.Position[k]-want) > 1e-3 {
			t.Errorf("torch mesh emitter at %v, want its centre", single.Position)
			break
		}
	}
	lamp := sources(res, "lamp")
	if len(lamp) != 1 || lamp[0].Category != "electric" || lamp[0].Position != [3]float64{10, 3, 0} {
		t.Errorf("lamp %+v", lamp)
	}
}

// A source goes to the first rule that matches it, by surface tag as well as by name.
func TestRuleOrderAndSurfaceTags(t *testing.T) {
	rules, err := ParseRules([]byte(`version: 1
beds:
  volume: 1
sources:
  - name: hum
    sound: a/hum.sound.yaml
    materials: ["*glow*"]
    near: 0
    far: 5
    volume: 1
    spacing: 4
  - name: fire
    sound: a/fire.sound.yaml
    objects: ["brazier*"]
    near: 0
    far: 5
    volume: 1
    spacing: 4
  - name: grass
    sound: a/grass.sound.yaml
    surfaces: [grass]
    near: 0
    far: 5
    volume: 1
    spacing: 50
    max: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	mesh := meshOf(t, []surface{
		{"brazier_1", "GlowCoals", boxFaces([3]float64{0, 0, 0}, [3]float64{1, 1, 1})},
		{"brazier_2", "Iron", boxFaces([3]float64{10, 0, 0}, [3]float64{11, 1, 1})},
		{"field_a", "Meadow", flat(100, 0, 110, 10, 0)},
		{"field_b", "Meadow", flat(300, 0, 340, 40, 0)},
	})
	mesh.Materials[slices.IndexFunc(mesh.Materials, func(m scenescatter.NavMaterial) bool { return m.Name == "Meadow" })].Surface = "grass"
	res := Place(Input{Mesh: mesh}, rules)
	if hum := sources(res, "hum"); len(hum) != 1 || hum[0].Sources[0] != "brazier_1" {
		t.Errorf("hum %+v", hum)
	}
	if fire := sources(res, "fire"); len(fire) != 1 || fire[0].Sources[0] != "brazier_2" {
		t.Errorf("fire %+v", fire)
	}
	grass := sources(res, "grass")
	if len(grass) != 1 || grass[0].Sources[0] != "field_b" {
		t.Errorf("grass %+v, want only the larger field under max 1", grass)
	}
	if r := res.Rules[2]; r.Dropped != 1 || r.Emitters != 1 || r.Area != 1700 {
		t.Errorf("grass report %+v", r)
	}
}

// Each acoustic room gets a bed at its centre, picked by its volume; an open level gets one outdoor bed.
func TestBeds(t *testing.T) {
	surfaces := []surface{{"shell", "Concrete", boxFaces([3]float64{0, 0, 0}, [3]float64{6, 3, 4})}}
	sc := levelScene(surfaces)
	lv, err := acoustics.Analyze(sc, nil, acoustics.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	mesh := meshOf(t, surfaces)
	res := Place(Input{Mesh: mesh, Level: lv}, DefaultRules())
	if !res.Enclosed || res.Rooms != 1 || len(res.Emitters) != 1 {
		t.Fatalf("%+v", res)
	}
	bed := res.Emitters[0]
	r := lv.Rooms[0]
	if bed.Kind != KindRoom || bed.Size != "medium" || *bed.Room != 0 || bed.Position != round4v(r.Center) || bed.Sound != "audio/ambience/room_medium.sound.yaml" || bed.Bus != "ambience" || bed.Volume != 0.5 {
		t.Errorf("bed %+v", bed)
	}
	// The 6 x 3 x 4 m room: full volume within 2 m, silent 2 m beyond its half diagonal of 3.9 m.
	if math.Abs(bed.Near-2) > 0.1 || math.Abs(bed.Far-(0.5*math.Sqrt(61)+2)) > 0.1 {
		t.Errorf("near %v far %v", bed.Near, bed.Far)
	}

	open := Place(Input{Mesh: meshOf(t, []surface{{"ground", "Grass", flat(0, 0, 40, 30, 0)}}), Level: &acoustics.Level{}}, DefaultRules())
	if open.Emitters[0].Kind != KindOutdoor || open.Emitters[0].Position != [3]float64{20, 0, 15} || open.Emitters[0].Near != 25 || open.Emitters[0].Far != 27 {
		t.Errorf("outdoor bed %+v", open.Emitters[0])
	}
}

func TestApplyScene(t *testing.T) {
	doc := &sceneformat.SceneDoc{Version: 4, Name: "level", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "floor", Mesh: "box"}}}}}
	room := 0
	emitters := []Emitter{
		{ID: "soundscape_room_0", Kind: KindRoom, Category: BedCategory, Sound: "a/room.sound.yaml", Position: [3]float64{1, 2, 3}, Near: 1, Far: 4, Volume: 0.5, Bus: "ambience", Room: &room, Size: "small"},
		{ID: "soundscape_fire_1", Kind: KindSource, Rule: "fire", Category: "fire", Sound: "a/fire.sound.yaml", Position: [3]float64{4, 5, 6}, Near: 1, Far: 10, Volume: 0.8},
	}
	id, err := ApplyScene(doc, emitters)
	if err != nil || id != HolderID {
		t.Fatalf("%q %v", id, err)
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	objs := back.Layers[0].Objects
	if len(objs) != 2 || objs[1].ID != HolderID || len(objs[1].Children) != 2 {
		t.Fatalf("objects %+v", objs)
	}
	fire := objs[1].Children[1]
	if fire.X != 4 || fire.Y != 5 || fire.PosZ != 6 || fire.Sound == nil || fire.Sound.Sound != "a/fire.sound.yaml" || !fire.Sound.Loop || !fire.Sound.Autoplay || fire.Sound.Far != 10 ||
		!slices.Contains(fire.Groups, "soundscape-fire") || fire.Properties["rule"] != "fire" {
		t.Errorf("fire emitter %+v", fire)
	}
	if bed := objs[1].Children[0]; bed.Properties["size"] != "small" || bed.Sound.Bus != "ambience" {
		t.Errorf("bed %+v", bed)
	}

	// A second run replaces the first; none removes it.
	if _, err := ApplyScene(back, emitters[1:]); err != nil {
		t.Fatal(err)
	}
	if objs := back.Layers[0].Objects; len(objs) != 2 || len(objs[1].Children) != 1 {
		t.Errorf("after a rerun %+v", objs)
	}
	if id, err := ApplyScene(back, nil); err != nil || id != "" || len(back.Layers[0].Objects) != 1 {
		t.Errorf("after an empty run: %q %v %+v", id, err, back.Layers[0].Objects)
	}

	back.Layers[0].Objects = append(back.Layers[0].Objects, sceneformat.ObjectDoc{ID: "soundscape_fire_1"})
	if _, err := ApplyScene(back, emitters); err == nil || !strings.Contains(err.Error(), "soundscape_fire_1") {
		t.Errorf("an untagged object with an emitter's id: %v", err)
	}
}
