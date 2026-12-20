package scatterplacement

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// hillHeight is the test terrain: rolling hills over [-30, 30]^2 steep enough for slope filters to bite.
func hillHeight(x, z float64) float64 {
	return 3*math.Sin(x/5)*math.Cos(z/6) + 0.08*x
}

// hillSurface is hillHeight as a 61x61 vertex grid mesh with a vertex colour green channel that rises along +X, for densityAttr color:g.
func hillSurface() *sceneclothedit1.Scene {
	const n = 61
	var m render3d.Mesh
	for r := range n {
		for c := range n {
			x, z := float64(c)-30, float64(r)-30
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(hillHeight(x, z)), Z: float32(z)})
			m.LinearColors = append(m.LinearColors, math3d.Vec4{X: 1, Y: float32(c) / (n - 1), Z: 1, W: 1})
		}
	}
	for r := range n - 1 {
		for c := range n - 1 {
			i := uint32(r*n + c)
			m.Indices = append(m.Indices, i, i+n, i+n+1, i, i+n+1, i+1)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ground")
	_ = root.AddChild(node)
	d := &scenemodel.Drawable{Node: node, Object: "ground", Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.4, Y: 0.5, Z: 0.3, W: 1}}}}}
	return &sceneclothedit1.Scene{Path: "hills.glb", Built: &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"ground": node},
		Drawables: []*scenemodel.Drawable{d},
	}}
}

const testRules = `
keepOut:
  - polygon: [[0, 0], [10, 0], [10, 10], [0, 10]]
    distance: 1
layers:
  - name: trees
    assets: [pine.glb, oak.glb]
    weights: [3, 1]
    count: 60
    minDist: 4
    maxSlope: 25
    footprint: 0.5
    scale: [0.8, 1.2]
    normalAlign: 1
  - name: rocks
    assets: [rock.glb]
    count: 80
    minSlope: 15
    normalAlign: 1
  - name: grass
    assets: [grass.glb]
    density: 0.4
    densityAttr: color:g
    minHeight: -2
    keepOut:
      - layer: trees
        distance: 0.5
      - spline: [[-25, -20], [25, -15]]
        width: 3
`

var testProtos = map[string]string{"pine.glb": "hills.pine.glb", "oak.glb": "hills.oak.glb", "rock.glb": "hills.rock.glb", "grass.glb": "hills.grass.glb"}

func buildTest(t *testing.T, rulesYAML string, seed int64) *Result {
	t.Helper()
	rules, err := scenewaterbody.ParseScatterRules([]byte(rulesYAML))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(hillSurface(), rules, scenewaterbody.ScatterRuleLoader{}, Options{Seed: seed, Name: "hills", HeightmapRes: 121, Protos: testProtos})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func byStep(pts []procgen.PlacementPoint) map[string][]procgen.PlacementPoint {
	out := map[string][]procgen.PlacementPoint{}
	for _, p := range pts {
		out[p.Step] = append(out[p.Step], p)
	}
	return out
}

func segDist(px, pz, ax, az, bx, bz float64) float64 {
	abx, abz := bx-ax, bz-az
	t := math.Max(0, math.Min(1, ((px-ax)*abx+(pz-az)*abz)/(abx*abx+abz*abz)))
	return math.Hypot(px-ax-t*abx, pz-az-t*abz)
}

func rectDist(x, z, x0, z0, x1, z1 float64) float64 {
	dx := math.Max(math.Max(x0-x, 0), x-x1)
	dz := math.Max(math.Max(z0-z, 0), z-z1)
	return math.Hypot(dx, dz)
}

func slopeDeg(n math3d.Vec3) float64 {
	return math.Acos(math.Min(1, float64(n.Y))) * 180 / math.Pi
}

// TestPlacementMatchesKilnScatter writes the rules as a placement NSGo Game parses back unchanged, runs it on the baked terrain and holds its points to kiln's own scatter of the same rules: counts within 10%, spacing, slope and height filters, and empty keep-outs.
func TestPlacementMatchesKilnScatter(t *testing.T) {
	r := buildTest(t, testRules, 7)
	if r.Files[0].Role != "placement" || r.Files[0].Name != "hills.placement.yaml" {
		t.Fatalf("first file %s (%s)", r.Files[0].Name, r.Files[0].Role)
	}
	parsed, err := procgen.ParsePlacement(r.Files[0].Data)
	if err != nil {
		t.Fatalf("NSGo Game refuses the placement: %v\n%s", err, r.Files[0].Data)
	}
	again, err := procgen.EncodePlacement(parsed)
	if err != nil || !bytes.Equal(again, r.Files[0].Data) {
		t.Fatalf("placement does not round-trip through NSGo Game: %v", err)
	}
	pts, err := parsed.Points(r.Input)
	if err != nil {
		t.Fatal(err)
	}
	steps := byStep(pts)
	kiln := map[string]int{}
	for _, l := range r.Kiln {
		kiln[l.Name] = len(l.Points)
	}
	for _, lr := range r.Report.Layers {
		got, want := len(steps[lr.Name]), kiln[lr.Name]
		if want == 0 || math.Abs(float64(got-want)) > math.Max(3, 0.1*float64(want)) {
			t.Errorf("layer %s: NSGo Game places %d, kiln %d", lr.Name, got, want)
		}
		t.Logf("layer %s: NSGo Game %d, kiln %d, steps %v", lr.Name, got, want, lr.Steps)
		if lr.NSGo != got || lr.Kiln != want {
			t.Errorf("layer %s report %+v, ran %d / %d", lr.Name, lr, got, want)
		}
	}

	trees, rocks, grass := steps["trees"], steps["rocks"], steps["grass"]
	for i, a := range trees {
		for _, b := range trees[i+1:] {
			if d := math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)); d < 4-1e-4 {
				t.Fatalf("trees %s and %s are %.3f m apart, under minDist 4", a.ID, b.ID, d)
			}
		}
		if s := slopeDeg(a.Normal); s > 25+1e-3 {
			t.Fatalf("tree %s stands on a %.2f degree slope, over maxSlope 25", a.ID, s)
		}
		if !slices.Contains([]string{"hills.pine.glb", "hills.oak.glb"}, a.Mesh) || a.Scale < 0.8-1e-6 || a.Scale > 1.2+1e-6 {
			t.Fatalf("tree %s spawns %q at scale %v", a.ID, a.Mesh, a.Scale)
		}
	}
	for _, p := range rocks {
		if s := slopeDeg(p.Normal); s < 15-1e-3 {
			t.Fatalf("rock %s lies on a %.2f degree slope, under minSlope 15", p.ID, s)
		}
	}
	for _, p := range grass {
		if p.Height < -2 {
			t.Fatalf("grass %s at height %v, under minHeight -2", p.ID, p.Height)
		}
		if p.X < -30+1e-3 || p.X > 30 {
			t.Fatalf("grass %s at x %v is off the surface", p.ID, p.X)
		}
	}
	all := slices.Concat(trees, rocks, grass)
	for _, p := range all {
		if d := rectDist(float64(p.X), float64(p.Y), 0, 0, 10, 10); d < 1-1e-3 {
			t.Fatalf("%s is %.3f m from the keep-out square, inside its 1 m distance", p.ID, d)
		}
	}
	for _, p := range grass {
		if d := segDist(float64(p.X), float64(p.Y), -25, -20, 25, -15); d < 1.5-1e-3 {
			t.Fatalf("grass %s is %.3f m from the spline, inside its 3 m width", p.ID, d)
		}
		for _, tr := range trees {
			if d := math.Hypot(float64(p.X-tr.X), float64(p.Y-tr.Y)); d < 0.5*1.2+0.5-1e-3 {
				t.Fatalf("grass %s is %.3f m from tree %s, inside its clearance", p.ID, d, tr.ID)
			}
		}
	}
	// The densityAttr gradient rises along +X, so both scatters put more grass on the east half.
	east := func(xs []float64) float64 {
		n := 0
		for _, x := range xs {
			if x > 0 {
				n++
			}
		}
		return float64(n) / float64(len(xs))
	}
	var nx, kx []float64
	for _, p := range grass {
		nx = append(nx, float64(p.X))
	}
	for _, l := range r.Kiln {
		if l.Name == "grass" {
			for _, p := range l.Points {
				kx = append(kx, p.Pos[0])
			}
		}
	}
	if e, k := east(nx), east(kx); e < 0.6 || math.Abs(e-k) > 0.12 {
		t.Fatalf("east share of grass: NSGo Game %.2f, kiln %.2f", e, k)
	}
}

// TestPlacementDeterministic builds the same files twice, and a different seed moves the points.
func TestPlacementDeterministic(t *testing.T) {
	a, b := buildTest(t, testRules, 7), buildTest(t, testRules, 7)
	if len(a.Files) != len(b.Files) {
		t.Fatalf("%d files then %d", len(a.Files), len(b.Files))
	}
	for i := range a.Files {
		if a.Files[i].Name != b.Files[i].Name || !bytes.Equal(a.Files[i].Data, b.Files[i].Data) {
			t.Fatalf("file %s differs between runs", a.Files[i].Name)
		}
	}
	pa, _ := a.Placement.Points(a.Input)
	pb, _ := b.Placement.Points(b.Input)
	if !slices.Equal(pa, pb) {
		t.Fatal("points differ between runs")
	}
	c := buildTest(t, testRules, 8)
	pc, _ := c.Placement.Points(c.Input)
	if slices.EqualFunc(pa, pc, func(x, y procgen.PlacementPoint) bool { return x.X == y.X && x.Y == y.Y }) {
		t.Fatal("seed 8 places the same points as seed 7")
	}
}

func cellRun(t *testing.T, r *Result, cell float64) [][]procgen.PlacementPoint {
	t.Helper()
	part := &sceneformat.Partition{CellSize: cell, LoadRadius: 1, UnloadRadius: 1, Plane: sceneformat.PartitionPlaneXZ}
	var out [][]procgen.PlacementPoint
	for _, c := range []sceneformat.CellCoord{{X: -1, Y: -1}, {X: 0, Y: -1}, {X: -1, Y: 0}, {X: 0, Y: 0}} {
		pts, objs, err := sceneformat.RunPlacementForCell(r.Placement, r.Input, part, sceneformat.CellKey{Coord: c}, sceneformat.PlacementSceneOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(objs) != len(pts) {
			t.Fatalf("cell %v: %d objects for %d points", c, len(objs), len(pts))
		}
		out = append(out, pts)
	}
	return out
}

// TestPlacementCellsStream runs the placement per streamed cell over a 2x2 split of the terrain. A density-sampled layer with only pointwise filters is seamless: its cells together hold exactly the whole run's points, with unique IDs. Poisson layers resample each cell, so their spacing holds within a cell, which the report says.
func TestPlacementCellsStream(t *testing.T) {
	r := buildTest(t, testRules, 7)
	whole, err := r.Placement.Points(r.Input)
	if err != nil {
		t.Fatal(err)
	}
	cells := cellRun(t, r, 30)
	ids := map[string]bool{}
	key := func(p procgen.PlacementPoint) string { return fmt.Sprintf("%.6f,%.6f", p.X, p.Y) }
	var union []string
	var cellTrees [][]procgen.PlacementPoint
	for _, pts := range cells {
		var trees []procgen.PlacementPoint
		for _, p := range pts {
			if ids[p.ID] {
				t.Fatalf("point ID %s in two cells", p.ID)
			}
			ids[p.ID] = true
			switch p.Step {
			case "rocks":
				union = append(union, key(p))
			case "trees":
				trees = append(trees, p)
			}
		}
		cellTrees = append(cellTrees, trees)
	}
	var want []string
	for _, p := range whole {
		if p.Step == "rocks" {
			want = append(want, key(p))
		}
	}
	slices.Sort(union)
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(union, want) {
		t.Fatalf("rocks: the cells hold %d points, the whole run %d, and they differ", len(union), len(want))
	}
	var rocks, trees LayerReport
	for _, lr := range r.Report.Layers {
		switch lr.Name {
		case "rocks":
			rocks = lr
		case "trees":
			trees = lr
		}
	}
	if !strings.HasPrefix(rocks.Streaming, "seamless") || strings.HasPrefix(trees.Streaming, "seamless") {
		t.Fatalf("streaming: rocks %q, trees %q", rocks.Streaming, trees.Streaming)
	}
	// Within a cell the trees keep minDist; across a border they need not, and the count of such pairs is what the report warns about.
	seams := 0
	for ci, a := range cellTrees {
		for i, p := range a {
			for _, q := range a[i+1:] {
				if math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) < 4-1e-4 {
					t.Fatalf("cell %d: trees %s and %s closer than minDist", ci, p.ID, q.ID)
				}
			}
			for _, b := range cellTrees[ci+1:] {
				for _, q := range b {
					if math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) < 4-1e-4 {
						seams++
					}
				}
			}
		}
	}
	t.Logf("trees: %d pairs across cell borders closer than minDist", seams)
}

// TestPlacementNotesUnsupported reports every option NSGo Game has no equivalent for.
func TestPlacementNotesUnsupported(t *testing.T) {
	r := buildTest(t, `
layers:
  - name: props
    assets: [rock.glb]
    count: 30
    tiltMax: 10
    sink: 0.2
    maxSlope: 120
  - name: grass
    assets: [grass.glb]
    count: 50
    near:
      - polygon: [[-5, -5], [5, -5], [5, 5]]
`, 3)
	got := map[string]string{}
	for _, n := range r.Report.Notes {
		got[n.Layer+"/"+n.Option] = n.Handling
	}
	for k, want := range map[string]string{"/surface": Approximated, "props/tiltMax": Dropped, "props/sink": Dropped, "props/maxSlope": Approximated, "props/count": Approximated, "grass/near[0]": Dropped} {
		if got[k] != want {
			t.Errorf("note %s: %q, want %q (notes %v)", k, got[k], want, r.Report.Notes)
		}
	}
}

// TestPlacementApply bakes the placement into a scene through NSGo Game's ApplyPlacement, which encodes as a valid scene with one object per point.
func TestPlacementApply(t *testing.T) {
	r := buildTest(t, testRules, 7)
	doc, res, err := r.Apply("hills")
	if err != nil {
		t.Fatal(err)
	}
	pts, _ := r.Placement.Points(r.Input)
	if res.ObjectsPlaced != len(pts) || res.ObjectsPlaced == 0 {
		t.Fatalf("applied %d objects for %d points", res.ObjectsPlaced, len(pts))
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("terrain: hills.terrain.yaml")) || !bytes.Contains(data, []byte("model: hills.pine.glb")) {
		t.Fatalf("scene:\n%s", data[:min(len(data), 800)])
	}
}
