package scenewaterbody

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func renderQuadMesh(x0, z0, x1, z1, y float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: x0, Y: y, Z: z0}, {X: x0, Y: y, Z: z1}, {X: x1, Y: y, Z: z1}, {X: x1, Y: y, Z: z0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

// rulesQuad is a horizontal quad drawable over [x0, x1] x [z0, z1] at height y.
func rulesQuad(root *scene3d.Node, name string, x0, z0, x1, z1, y float32) *scenemodel.Drawable {
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	return &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
		Mesh:     renderQuadMesh(x0, z0, x1, z1, y),
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.4, W: 1}},
	}}}
}

// rulesTestSurface is a 20x20 m floor over [-10, 10]^2 with a 2x2 m shed roof at y = 0.5 over [0, 2]^2.
func rulesTestSurface() *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	floor := rulesQuad(root, "floor", -10, -10, 10, 10, 0)
	shed := rulesQuad(root, "shed", 0, 0, 2, 2, 0.5)
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"floor": floor.Node, "shed": shed.Node},
		Drawables: []*scenemodel.Drawable{floor, shed},
	}
	return &sceneclothedit1.Scene{Path: "surface.glb", Built: built}
}

func rulesTestQuadScene(name string, x0, z0, x1, z1 float32) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	d := rulesQuad(root, name, x0, z0, x1, z1, 0.05)
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: d.Node},
		Drawables: []*scenemodel.Drawable{d},
	}}
}

// rectDist is the XZ distance from (x, z) to the rectangle [x0, x1] x [z0, z1], 0 inside.
func rectDist(x, z, x0, z0, x1, z1 float64) float64 {
	dx := math.Max(math.Max(x0-x, 0), x-x1)
	dz := math.Max(math.Max(z0-z, 0), z-z1)
	return math.Hypot(dx, dz)
}

func rulesTestLoader(t *testing.T) ScatterRuleLoader {
	nav := scenescatter.NavMeshData{
		Vertices: [][3]float64{{-2, 0, 5}, {2, 0, 5}, {2, 0, 9}, {-2, 0, 9}, {2, 0, -5}, {5, 0, -5}, {5, 0, -2}, {2, 0, -2}},
		Polys: []scenescatter.NavPoly{
			{ID: 0, Vertices: []int{0, 1, 2, 3}, AreaType: "water", Cost: 3},
			{ID: 1, Vertices: []int{4, 5, 6, 7}, AreaType: "walk", Cost: 1},
		},
		Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "water", Cost: 3}},
	}
	navJSON, err := json.Marshal(nav)
	if err != nil {
		t.Fatal(err)
	}
	return ScatterRuleLoader{
		Mesh: func(p string) (*sceneclothedit1.Scene, error) {
			if p != "road.glb" {
				return nil, errors.New("unexpected mesh " + p)
			}
			return rulesTestQuadScene("road", 6, -10, 8, 10), nil
		},
		File: func(p string) ([]byte, error) {
			if p != "level.nav.json" {
				return nil, errors.New("unexpected file " + p)
			}
			return navJSON, nil
		},
	}
}

const rulesKeepOutYAML = `
keepOut:
  - spline: [[-10, -7], [10, -7]]
    width: 2
    distance: 0.5
  - mesh: road.glb
    distance: 0.5
layers:
  - name: shrubs
    assets: [a.glb, b.glb]
    weights: [2, 1]
    density: 3
    maxSlope: 30
    keepOut:
      - node: shed
        distance: 1
      - polygon: [[-8, 2], [-4, 2], [-4, 6], [-8, 6]]
      - navmesh: level.nav.json
        areas: [water]
        distance: 0.3
`

func TestScatterByRulesKeepOutZones(t *testing.T) {
	rules, err := ParseScatterRules([]byte(rulesKeepOutYAML))
	if err != nil {
		t.Fatal(err)
	}
	layers, err := ScatterByRules(rulesTestSurface(), rules, 5, rulesTestLoader(t))
	if err != nil {
		t.Fatal(err)
	}
	pts := layers[0].Points
	st := layers[0].Stats
	if len(pts) < 300 {
		t.Fatalf("placed %d points, want the allowed floor covered (stats %+v)", len(pts), st)
	}
	if st.AllowedArea <= 0 || st.AllowedArea >= st.EligibleArea {
		t.Fatalf("allowed area %v should be a share of eligible area %v", st.AllowedArea, st.EligibleArea)
	}
	// Density spreads over the allowed area, so the count follows it rather than the eligible area.
	if want := 3 * st.AllowedArea; math.Abs(float64(st.TargetCount)-want) > 1 {
		t.Fatalf("target %d, want about %v", st.TargetCount, want)
	}
	walk := 0
	for _, p := range pts {
		x, z := p.Pos[0], p.Pos[2]
		if p.Layer != "shrubs" {
			t.Fatalf("point layer %q", p.Layer)
		}
		if d := math.Abs(z + 7); d < 1.5 {
			t.Fatalf("point %v is %v m from the spline centreline, want >= 1.5", p.Pos, d)
		}
		if d := rectDist(x, z, 6, -10, 8, 10); d < 0.5 {
			t.Fatalf("point %v is %v m from the road mesh, want >= 0.5", p.Pos, d)
		}
		if d := rectDist(x, z, 0, 0, 2, 2); d < 1 {
			t.Fatalf("point %v is %v m from node shed, want >= 1", p.Pos, d)
		}
		if rectDist(x, z, -8, 2, -4, 6) == 0 {
			t.Fatalf("point %v inside the polygon", p.Pos)
		}
		if d := rectDist(x, z, -2, 5, 2, 9); d < 0.3 {
			t.Fatalf("point %v is %v m from the water area, want >= 0.3", p.Pos, d)
		}
		if rectDist(x, z, 2, -5, 5, -2) == 0 {
			walk++
		}
	}
	if walk == 0 {
		t.Fatal("no points on the walk area, which only areas: [water] should leave open")
	}
}

const rulesLayersYAML = `
layers:
  - name: trees
    assets: [tree.glb]
    count: 12
    minDist: 3
    footprint: 0.5
    scale: [1, 2]
  - name: grass
    assets: [grass.glb]
    count: 400
    keepOut:
      - layer: trees
        distance: 0.8
  - name: rocks
    assets: [rock.glb]
    count: 40
    near:
      - layer: trees
        distance: 1.5
`

func TestScatterByRulesLayerDependencies(t *testing.T) {
	rules, err := ParseScatterRules([]byte(rulesLayersYAML))
	if err != nil {
		t.Fatal(err)
	}
	layers, err := ScatterByRules(rulesTestSurface(), rules, 9, ScatterRuleLoader{})
	if err != nil {
		t.Fatal(err)
	}
	trees, grass, rocks := layers[0].Points, layers[1].Points, layers[2].Points
	if len(trees) < 8 || len(grass) < 200 || len(rocks) < 20 {
		t.Fatalf("placed %d trees, %d grass, %d rocks", len(trees), len(grass), len(rocks))
	}
	for _, g := range grass {
		for _, tr := range trees {
			clear := 0.5*tr.Scale + 0.8
			if d := math.Hypot(g.Pos[0]-tr.Pos[0], g.Pos[2]-tr.Pos[2]); d < clear {
				t.Fatalf("grass %v is %v m from tree %v, want >= %v", g.Pos, d, tr.Pos, clear)
			}
		}
	}
	for _, r := range rocks {
		near := false
		for _, tr := range trees {
			if math.Hypot(r.Pos[0]-tr.Pos[0], r.Pos[2]-tr.Pos[2]) < 0.5*tr.Scale+1.5 {
				near = true
			}
		}
		if !near {
			t.Fatalf("rock %v is not within its near distance of any tree", r.Pos)
		}
	}
}

func TestScatterByRulesDeterministic(t *testing.T) {
	run := func(src string, seed int64) []scenescatter.ScatterLayerResult {
		t.Helper()
		rules, err := ParseScatterRules([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		layers, err := ScatterByRules(rulesTestSurface(), rules, seed, rulesTestLoader(t))
		if err != nil {
			t.Fatal(err)
		}
		return layers
	}
	a, b := run(rulesLayersYAML, 3), run(rulesLayersYAML, 3)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same rules and seed placed different points")
	}
	if reflect.DeepEqual(a[0].Points, run(rulesLayersYAML, 4)[0].Points) {
		t.Fatal("a different seed placed the same trees")
	}
	// A layer's points depend on its own name, rule and the layers it refers to, not on layers added after it.
	extra := run(rulesLayersYAML+"  - name: flowers\n    count: 10\n", 3)
	if !reflect.DeepEqual(a, extra[:3]) {
		t.Fatal("adding a later layer changed earlier layers")
	}
}

func TestParseScatterRulesErrors(t *testing.T) {
	cases := map[string]string{
		"layers: []":                                                                "at least one layer",
		"layers:\n  - assets: [a.glb]":                                              "needs a name",
		"layers:\n  - name: a\n  - name: a":                                         "duplicate",
		"layers:\n  - name: a\n    keepOut:\n      - layer: b":                      "listed before",
		"layers:\n  - name: a\n    keepOut:\n      - node: x\n        mesh: y":      "exactly one",
		"layers:\n  - name: a\n    keepOut:\n      - polygon: [[0, 0], [1, 1]]":     "at least 3",
		"layers:\n  - name: a\n    keepOut:\n      - node: x\n        distance: -1": "distance",
		"layers:\n  - name: a\n    spacing: 2":                                      "spacing",
		"keepOut:\n  - layer: a\nlayers:\n  - name: a":                              "layer zone",
		"layers:\n  - name: a\n    assets: [a.glb]\n    weights: [1, 2]":            "weights",
	}
	for src, want := range cases {
		if _, err := ParseScatterRules([]byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseScatterRules(%q) = %v, want an error containing %q", src, err, want)
		}
	}
	rules, err := ParseScatterRules([]byte("layers:\n  - name: a\n    keepOut:\n      - navmesh: level.nav.json\n        areas: [lava]"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ScatterByRules(rulesTestSurface(), rules, 1, rulesTestLoader(t)); err == nil || !strings.Contains(err.Error(), `no area "lava"`) {
		t.Fatalf("unknown navmesh area: %v", err)
	}
	rules, err = ParseScatterRules([]byte("layers:\n  - name: a\n    keepOut:\n      - node: barn"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ScatterByRules(rulesTestSurface(), rules, 1, rulesTestLoader(t)); err == nil || !strings.Contains(err.Error(), "matches no object") {
		t.Fatalf("unknown node: %v", err)
	}
}
