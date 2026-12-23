package sceneterrainfoliage

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// gradientLayers paints three export layers over res's grid: ramp rises from 0 at x = 0 to 255 at the far edge, rest is the remainder, and never is 0 everywhere.
func gradientLayers(res *sceneterraingen.TerrainResult) *sceneterraingen.TerrainLayerWeights {
	w, h := res.Stats.ResX, res.Stats.ResZ
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for z := range h {
		for x := range w {
			v := uint8(math.Round(255 * float64(x) / float64(w-1)))
			o := m.PixOffset(x, z)
			m.Pix[o], m.Pix[o+1] = v, 255-v
		}
	}
	return &sceneterraingen.TerrainLayerWeights{Names: []string{"ramp", "rest", "never"}, Maps: []*image.NRGBA{m}}
}

const testRules = `layers:
  - name: ramp
    mesh: grass:tuft
    density: 2
    splat: [ramp]
    scale: [0.8, 1.2]
    drawDistance: 40
  - name: trees
    mesh: tree:pine
    spacing: 2
    splat: [rest]
    slope: [0, 20]
    altitude: [0.1, 0.6]
    alignToNormal: 0.5
    drawDistance: 300
    instances:
      - {position: [3, -4], yaw: 1.5, scale: 1.2}
      - {position: [500, 0]}
  - name: rocks
    mesh: rock:boulder
    density: 0.05
    slope: [15, 90]
  - name: none
    mesh: box
    density: 1
    splat: [never]
`

type exported struct {
	res   *sceneterraingen.TerrainResult
	files []sceneterraingen.TerrainExportFile
	rep   *Report
	ds    []diag.Diagnostic
	dir   string
}

func exportTest(t *testing.T, seed int64, rulesYAML string, opts Options) exported {
	t.Helper()
	res, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{Seed: seed, ResX: 65})
	if err != nil {
		t.Fatal(err)
	}
	lw := gradientLayers(res)
	ex, err := sceneterraingen.ExportTerrain(res, sceneterraingen.TerrainExportOptions{Format: sceneterraingen.TerrainExportNSGo, Layers: lw, Scene: true})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := ParseRules([]byte(rulesYAML))
	if err != nil {
		t.Fatal(err)
	}
	opts.Seed = seed
	rep, ds, err := Export(res, lw, ex, rules, opts)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range ex.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return exported{res: res, files: ex.Files, rep: rep, ds: ds, dir: dir}
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

func TestFoliageRoundTripsThroughNSGoGame(t *testing.T) {
	e := exportTest(t, 7, testRules, Options{Rules: "test"})
	hm, td, err := world3d.LoadTerrainFS(os.DirFS(e.dir), "terrain.terrain.yaml")
	if err != nil {
		t.Fatalf("LoadTerrainFS: %v", err)
	}
	if len(td.Foliage) != 4 || len(hm.FoliageDensity) != 3 {
		t.Fatalf("got %d foliage layers and %d density maps, want 4 and 3", len(td.Foliage), len(hm.FoliageDensity))
	}
	doc := &world3d.FoliageDoc{Version: world3d.FoliageFormatVersion, Terrain: "terrain.terrain.yaml", Layers: td.Foliage}
	data, err := world3d.EncodeFoliage(doc)
	if err != nil {
		t.Fatalf("EncodeFoliage: %v", err)
	}
	back, err := world3d.ParseFoliage(data)
	if err != nil {
		t.Fatalf("ParseFoliage: %v", err)
	}
	if !reflect.DeepEqual(back, doc) {
		t.Fatalf("foliage changed in a round trip:\n%+v\n%+v", back, doc)
	}
	again, err := world3d.EncodeFoliage(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("re-encoding differs (err %v)", err)
	}

	// Each field holds what the rules mean, in NSGo Game's terms.
	trees := td.Foliage[1]
	h := e.res.Stats.Height
	if trees.Mesh != "terrain.tree-pine.glb" || trees.Spacing != 2 || trees.Density != 0 || trees.MinSlopeDeg == nil || *trees.MinSlopeDeg != 0 || trees.MaxSlopeDeg == nil || *trees.MaxSlopeDeg != 20 || trees.AlignToNormal != 0.5 || trees.BaseMaxDistance != 300 {
		t.Fatalf("trees layer: %+v", trees)
	}
	if trees.MinHeight == nil || trees.MaxHeight == nil || *trees.MinHeight != float32(0.1*h) || *trees.MaxHeight != float32(0.6*h) {
		t.Fatalf("trees heights: %v %v, want %v and %v", trees.MinHeight, trees.MaxHeight, 0.1*h, 0.6*h)
	}
	if len(trees.Instances) != 2 || trees.Instances[0] != (world3d.FoliageInstanceDoc{Position: [2]float32{3, -4}, Yaw: 1.5, Scale: 1.2}) {
		t.Fatalf("trees instances: %+v", trees.Instances)
	}
	if ramp := td.Foliage[0]; ramp.MinScale != 0.8 || ramp.MaxScale != 1.2 || ramp.DensityMap != "terrain.ramp.density.png" || ramp.MinHeight != nil || ramp.MaxSlopeDeg != nil {
		t.Fatalf("ramp layer: %+v", ramp)
	}
	if rocks := td.Foliage[2]; rocks.DensityMap != "" || rocks.MinSlopeDeg == nil || *rocks.MinSlopeDeg != 15 || rocks.MaxSlopeDeg == nil || *rocks.MaxSlopeDeg != 90 {
		t.Fatalf("rocks layer: %+v", rocks)
	}
	// One of the two hand-placed trees stands outside the terrain, which NSGo Game skips.
	if e.rep.Layers[1].Placed != 1 {
		t.Fatalf("placed trees = %d, want 1", e.rep.Layers[1].Placed)
	}
}

func TestFoliagePlacementFollowsLimitsAndDensity(t *testing.T) {
	e := exportTest(t, 7, testRules, Options{Rules: "test"})
	hm, td, err := world3d.LoadTerrainFS(os.DirFS(e.dir), "terrain.terrain.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := &world3d.FoliageDoc{Version: world3d.FoliageFormatVersion, Layers: td.Foliage}
	place := func() []procgen.PlacementPoint {
		p, err := procgen.PlacementFromFoliage(doc)
		if err != nil {
			t.Fatalf("PlacementFromFoliage: %v", err)
		}
		pts, err := p.Points(procgen.PlacementInput{Heightmap: hm})
		if err != nil {
			t.Fatalf("Points: %v", err)
		}
		return pts
	}
	pts := place()
	if !reflect.DeepEqual(pts, place()) {
		t.Fatalf("placement is not deterministic")
	}

	bySteps := map[string][]procgen.PlacementPoint{}
	for _, p := range pts {
		bySteps[p.Step] = append(bySteps[p.Step], p)
	}
	for _, l := range td.Foliage {
		got := bySteps[l.Name]
		if l.Name == "none" {
			if len(got) != 0 {
				t.Fatalf("layer none placed %d instances on an empty density map", len(got))
			}
			continue
		}
		if len(got) == 0 {
			t.Fatalf("layer %s placed nothing", l.Name)
		}
		for _, p := range got {
			if p.Mesh != l.Mesh {
				t.Fatalf("%s spawns %q, want %q", l.Name, p.Mesh, l.Mesh)
			}
			if l.MinSlopeDeg != nil && l.MaxSlopeDeg != nil {
				n := hm.NormalAt(p.X, p.Y)
				slope := math.Acos(math.Min(1, float64(n.Y))) * 180 / math.Pi
				if slope < float64(*l.MinSlopeDeg)-0.5 || slope > float64(*l.MaxSlopeDeg)+0.5 {
					t.Fatalf("%s instance at (%v, %v) stands on a %.2f degree slope outside [%v, %v]", l.Name, p.X, p.Y, slope, *l.MinSlopeDeg, *l.MaxSlopeDeg)
				}
			}
			y, ok := hm.HeightAt(p.X, p.Y)
			if !ok || math.Abs(float64(y-p.Height)) > 1e-3 {
				t.Fatalf("%s instance height %v, terrain %v", l.Name, p.Height, y)
			}
			if l.MinHeight != nil && p.Height < *l.MinHeight-1e-3 || l.MaxHeight != nil && p.Height > *l.MaxHeight+1e-3 {
				t.Fatalf("%s instance at height %v outside its height limits", l.Name, p.Height)
			}
			if l.DensityMap != "" {
				b := hm.Bounds()
				u := (p.X - b.Min.X) / (b.Max.X - b.Min.X)
				v := (p.Y - b.Min.Z) / (b.Max.Z - b.Min.Z)
				if w := hm.FoliageDensity[l.Name].Sample(u, v); w <= 0 {
					t.Fatalf("%s instance at (%v, %v) where its density map is 0", l.Name, p.X, p.Y)
				}
			}
		}
	}

	// The ramp layer's map rises linearly with x, so its instances follow: half of them on average, and three times as many in the right half as in the left.
	ramp := bySteps["ramp"]
	b := hm.Bounds()
	area := float64((b.Max.X - b.Min.X) * (b.Max.Z - b.Min.Z))
	want := 2 * area * 0.5
	if n := float64(len(ramp)); math.Abs(n-want) > 0.08*want {
		t.Fatalf("ramp placed %v instances, want %v within 8%%", n, want)
	}
	mid := (b.Min.X + b.Max.X) / 2
	left := 0
	for _, p := range ramp {
		if p.X < mid {
			left++
		}
	}
	if ratio := float64(len(ramp)-left) / float64(left); ratio < 2.6 || ratio > 3.4 {
		t.Fatalf("right/left = %v, want about 3 as the ramp map gives", ratio)
	}
}

func TestFoliageExportIsDeterministicPerSeed(t *testing.T) {
	a := exportTest(t, 7, testRules, Options{Rules: "test"})
	b := exportTest(t, 7, testRules, Options{Rules: "test"})
	if len(a.files) != len(b.files) {
		t.Fatalf("file counts differ")
	}
	for i := range a.files {
		if a.files[i].Name != b.files[i].Name || !bytes.Equal(a.files[i].Data, b.files[i].Data) {
			t.Fatalf("%s differs between runs", a.files[i].Name)
		}
	}
	if !reflect.DeepEqual(a.rep, b.rep) {
		t.Fatalf("reports differ")
	}
	c := exportTest(t, 8, testRules, Options{Rules: "test"})
	if c.rep.Layers[0].Seed == a.rep.Layers[0].Seed {
		t.Fatalf("another terrain seed kept the layer seed")
	}

	// NSGo Game's world3d.Scatter, which its scenemodel draws, gives the same instances for the same seed.
	hm, td, err := world3d.LoadTerrainFS(os.DirFS(a.dir), "terrain.terrain.yaml")
	if err != nil {
		t.Fatal(err)
	}
	scatter := func() []*world3d.FoliageField {
		fields, err := td.ScatterFoliage(hm, math3d.AABB{}, world3d.FoliageBuildOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return fields
	}
	first := scatter()
	if !reflect.DeepEqual(first, scatter()) {
		t.Fatalf("world3d.Scatter is not deterministic")
	}
	for i, f := range first {
		if f.TotalCount() != a.rep.Layers[i].Instances {
			t.Fatalf("layer %d scatters %d instances, the report says %d", i, f.TotalCount(), a.rep.Layers[i].Instances)
		}
	}
}

func TestFoliageMeshesLoadInTheScene(t *testing.T) {
	e := exportTest(t, 7, testRules, Options{Rules: "test"})
	if ds := CheckMeshes(os.DirFS(e.dir), e.rep, Options{}); len(ds) != 0 {
		t.Fatalf("mesh diagnostics: %+v", ds)
	}
	data, err := os.ReadFile(filepath.Join(e.dir, "terrain.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(sd, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(e.dir)))
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	if len(built.TerrainList) != 1 || len(built.TerrainList[0].Foliage) != 4 {
		t.Fatalf("built %d terrains", len(built.TerrainList))
	}
	for i, fl := range built.TerrainList[0].Foliage {
		if len(fl.Parts) == 0 {
			t.Fatalf("foliage %s has no mesh parts", fl.Name)
		}
		if got, want := fl.Field.TotalCount(), e.rep.Layers[i].Instances; got != want {
			t.Fatalf("foliage %s scatters %d instances in the scene, the report says %d", fl.Name, got, want)
		}
	}
}

func TestFoliageDiagnostics(t *testing.T) {
	e := exportTest(t, 7, testRules+"    budget: 1\n", Options{Rules: "rules.foliagerules.yaml", IsFile: true, Budget: 10})
	got := codes(e.ds)
	if !slices.Contains(got, CodeDensityEmpty) {
		t.Fatalf("no %s for the never layer: %v", CodeDensityEmpty, got)
	}
	over := 0
	for _, d := range e.ds {
		if d.Code == CodeOverBudget {
			over++
		}
		if d.File != "rules.foliagerules.yaml" || d.Severity != diag.Warning {
			t.Fatalf("diagnostic %+v", d)
		}
	}
	if over != 1 || e.rep.Instances <= 10 {
		t.Fatalf("over-budget warnings = %d with %d instances, want the total's", over, e.rep.Instances)
	}

	missing := exportTest(t, 7, "layers:\n  - {name: props, mesh: props/crate.glb, density: 0.1}\n", Options{Rules: "r.yaml", IsFile: true})
	ds := CheckMeshes(os.DirFS(missing.dir), missing.rep, Options{Rules: "r.yaml", IsFile: true})
	if len(ds) != 1 || ds[0].Code != CodeMeshUnresolved || ds[0].Severity != diag.Error || ds[0].Field != "layers[0].mesh" {
		t.Fatalf("missing mesh diagnostics: %+v", ds)
	}
}

func TestFoliageRulesRejectWhatNSGoGameReadsOtherwise(t *testing.T) {
	for _, bad := range []string{
		"layers:\n  - {name: a, mesh: tree:palm, density: 1}\n",
		"layers:\n  - {name: a, mesh: crate.fbx, density: 1}\n",
		"layers:\n  - {name: a, mesh: box, density: 1, spacing: 2}\n",
		"layers:\n  - {name: a, mesh: box, density: 1, maps: [latitude>0.5]}\n",
		"layers:\n  - {name: a b, mesh: box, density: 1}\n",
		"layers:\n  - {name: a, mesh: box, density: 1, colour: red}\n",
	} {
		if _, err := ParseRules([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	// NSGo Game reads a slope or height limit of 0 as flat or lowest ground, so ranges ending at 0 are kept.
	for _, ok := range []string{
		"layers:\n  - {name: a, mesh: box, density: 1, slope: [0, 0]}\n",
		"layers:\n  - {name: a, mesh: box, density: 1, altitude: [0, 0]}\n",
	} {
		if _, err := ParseRules([]byte(ok)); err != nil {
			t.Errorf("rejected %q: %v", ok, err)
		}
	}
	for _, p := range Presets() {
		if _, err := Preset(p); err != nil {
			t.Errorf("preset %s: %v", p, err)
		}
	}
}
