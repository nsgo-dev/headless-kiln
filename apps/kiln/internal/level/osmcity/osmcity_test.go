package osmcity

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/dem"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func loadBlock(t *testing.T, name string) *osm.Data {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	d, err := osm.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func buildBlock(t *testing.T, name string, opt Options) *Result {
	t.Helper()
	res, err := Build(loadBlock(t, name), opt)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// worldPoints returns every vertex the named node of a model draws, with each part's material name.
func worldPoints(t *testing.T, b *scenemodel.Built, name string) map[string][]math3d.Vec3 {
	t.Helper()
	for _, d := range b.Drawables {
		if d.Object != name {
			continue
		}
		out := map[string][]math3d.Vec3{}
		w := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				out[p.Material.Name] = append(out[p.Material.Name], w.TransformPoint(v))
			}
		}
		return out
	}
	t.Fatalf("no node %q", name)
	return nil
}

func yRange(pts []math3d.Vec3) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		lo, hi = math.Min(lo, float64(p.Y)), math.Max(hi, float64(p.Y))
	}
	return lo, hi
}

// covers reports whether a triangle of the named node's parts in the material covers x, z seen from above.
func covers(b *scenemodel.Built, name, mat string, x, z float32) bool {
	for _, d := range b.Drawables {
		if d.Object != name {
			continue
		}
		for _, p := range d.Parts {
			if p.Material.Name != mat {
				continue
			}
			m := p.Mesh
			for i := 0; i+2 < len(m.Indices); i += 3 {
				a, c, e := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
				s1 := (c.X-a.X)*(z-a.Z) - (c.Z-a.Z)*(x-a.X)
				s2 := (e.X-c.X)*(z-c.Z) - (e.Z-c.Z)*(x-c.X)
				s3 := (a.X-e.X)*(z-e.Z) - (a.Z-e.Z)*(x-e.X)
				if (s1 >= 0 && s2 >= 0 && s3 >= 0) || (s1 <= 0 && s2 <= 0 && s3 <= 0) {
					return true
				}
			}
		}
	}
	return false
}

func TestBuildBlock(t *testing.T) {
	res := buildBlock(t, "block.osm", Options{})
	rep := res.Report
	want := Counts{Buildings: 4, BuildingParts: 2, Roads: 3, Railways: 1, Water: 1, Parks: 1, Landuse: 1}
	if rep.Counts != want {
		t.Fatalf("counts %+v, want %+v", rep.Counts, want)
	}
	if rep.OriginFrom != "bounds" || rep.Replaced != 1 || rep.Unmapped["barrier"] != 1 || len(rep.Unmapped) != 1 {
		t.Fatalf("report %+v", rep)
	}
	skipped := map[string]string{}
	for _, s := range rep.Skipped {
		skipped[s.Element] = s.Reason
	}
	for el, reason := range map[string]string{"way/104": "tunnels", "way/105": "highway=footway", "way/107": "railway=abandoned"} {
		if !strings.Contains(skipped[el], reason) {
			t.Errorf("%s skipped for %q, want %q (all: %v)", el, skipped[el], reason, skipped)
		}
	}
	if len(skipped) != 3 {
		t.Errorf("skipped %v", rep.Skipped)
	}
	if r := rep.Roads; r == nil || r.Junctions["x"] != 1 || r.Junctions["t"] != 1 || r.Bridges != 1 || r.Layered != 1 || r.Edges != 6 {
		t.Fatalf("roads %+v", rep.Roads)
	}
	for _, key := range ModelOrder {
		if res.Models[key] == nil {
			t.Errorf("no %s model", key)
		}
	}
	if res.LaneGraph == nil || len(res.LaneGraph.Lanes) == 0 || len(res.Rails.Paths) != 1 || res.Rails.Paths[0].Attrs["railway"] != "rail" {
		t.Fatalf("lane graph %v, rails %+v", res.LaneGraph, res.Rails)
	}

	b := res.Models["buildings"]
	// Four levels of three metres, with a courtyard open to the sky.
	court := worldPoints(t, b, "building_r201")
	if lo, hi := yRange(court["wall"]); math.Abs(lo) > 1e-4 || math.Abs(hi-12) > 1e-4 {
		t.Fatalf("courtyard walls %v..%v", lo, hi)
	}
	if !covers(b, "building_r201", "roof_flat", -95, -70) || covers(b, "building_r201", "roof_flat", -80, -70) {
		t.Fatal("the courtyard's roof should cover its wing and leave its middle open")
	}
	// A gabled house: two levels of walls and a three metre roof whose ridge runs along its long side.
	house := worldPoints(t, b, "building_w110")
	if _, hi := yRange(house["wall"]); math.Abs(hi-6) > 1e-4 {
		t.Fatalf("house walls end at %v", hi)
	}
	_, top := yRange(house["roof"])
	if math.Abs(top-9) > 1e-3 {
		t.Fatalf("house roof top %v, want 9", top)
	}
	along := [2]float64{-math.Sin(math.Pi / 6), math.Cos(math.Pi / 6)}
	var aLo, aHi, cLo, cHi = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range house["roof"] {
		if float64(p.Y) < top-0.05 {
			continue
		}
		a := float64(p.X)*along[0] + float64(p.Z)*along[1]
		c := -float64(p.X)*along[1] + float64(p.Z)*along[0]
		aLo, aHi, cLo, cHi = math.Min(aLo, a), math.Max(aHi, a), math.Min(cLo, c), math.Max(cHi, c)
	}
	if aHi-aLo < 19 || cHi-cLo > 1 {
		t.Fatalf("ridge spans %v along the house and %v across", aHi-aLo, cHi-cLo)
	}
	if _, hi := yRange(worldPoints(t, b, "building_w111")["roof"]); hi < 6.5 {
		t.Fatalf("hipped roof top %v", hi)
	}
	if _, hi := yRange(worldPoints(t, b, "building_w112")["roof_flat"]); math.Abs(hi-30) > 1e-4 {
		t.Fatalf("tower top %v", hi)
	}
	if lo, hi := yRange(worldPoints(t, b, "building_part_w115")["wall"]); math.Abs(lo-6) > 1e-4 || math.Abs(hi-20) > 1e-4 {
		t.Fatalf("tower part %v..%v", lo, hi)
	}
	// The lake, assembled from three ways, lies flat with its island dry.
	w := res.Models["water"]
	if lo, hi := yRange(worldPoints(t, w, "water_r202")["water"]); math.Abs(lo-liftWater) > 1e-6 || math.Abs(hi-liftWater) > 1e-6 {
		t.Fatalf("water %v..%v", lo, hi)
	}
	if !covers(w, "water_r202", "water", 85, -100) || covers(w, "water_r202", "water", 108, -87) {
		t.Fatal("the lake should cover its water and not its island")
	}
	if !covers(res.Models["landuse"], "park_w120", "park", -80, 80) {
		t.Fatal("park missing")
	}
}

// TestProjectedNodes holds the fixture's nodes, written metres apart from 45N 7E with the WGS 84 degree lengths there, to where the projection puts them.
func TestProjectedNodes(t *testing.T) {
	origin := [2]float64{45, 7}
	res := buildBlock(t, "block.osm", Options{Origin: &origin})
	d := loadBlock(t, "block.osm")
	for id, want := range map[int64][2]float64{1: {-160, 0}, 5: {160, 0}, 6: {0, -160}} {
		n := d.Nodes[id]
		x, z := res.Projection.Project(n.Lat, n.Lon)
		if math.Abs(x-want[0]) > 0.01 || math.Abs(z-want[1]) > 0.01 {
			t.Errorf("node %d at %v, %v, want %v", id, x, z, want)
		}
	}
	if res.Report.OriginFrom != "flag" {
		t.Fatalf("origin from %q", res.Report.OriginFrom)
	}
}

func modelBytes(t *testing.T, res *Result) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for k, b := range res.Models {
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = glb
	}
	return out
}

// TestDeterministicAndFormatsAgree builds the block twice from OSM XML and once from the same data as Overpass JSON, and wants the same models and report each time.
func TestDeterministicAndFormatsAgree(t *testing.T) {
	a := buildBlock(t, "block.osm", Options{})
	again := buildBlock(t, "block.osm", Options{})
	js := buildBlock(t, "block.json", Options{})
	ga, gb, gj := modelBytes(t, a), modelBytes(t, again), modelBytes(t, js)
	for k := range ga {
		if !bytes.Equal(ga[k], gb[k]) {
			t.Errorf("%s differs between runs", k)
		}
		if !bytes.Equal(ga[k], gj[k]) {
			t.Errorf("%s differs between XML and JSON", k)
		}
	}
	js.Report.OriginFrom = a.Report.OriginFrom
	if !reflect.DeepEqual(a.Report, again.Report) || !reflect.DeepEqual(a.Report, js.Report) {
		t.Fatalf("reports differ:\n%+v\n%+v", a.Report, js.Report)
	}
}

// TestSceneLoadsInNSGoGame builds the scene doc and has NSGo Game parse and build it with the models written beside it.
func TestSceneLoadsInNSGoGame(t *testing.T) {
	res := buildBlock(t, "block.osm", Options{})
	dir := t.TempDir()
	files := map[string]string{}
	for k, glb := range modelBytes(t, res) {
		name := "block." + k + ".glb"
		if err := os.WriteFile(filepath.Join(dir, name), glb, 0o644); err != nil {
			t.Fatal(err)
		}
		files[k] = name
	}
	enc, err := sceneformat.Encode(res.Scene("block", files))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(enc, sceneformat.ParseOptions{File: "block.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range ModelOrder {
		if built.Models[key] == nil {
			t.Errorf("scene does not draw %s", key)
		}
	}
	if len(built.Drawables) < 10 {
		t.Fatalf("%d drawables", len(built.Drawables))
	}
}

// slopeASC is a geographic Esri grid over the block rising 2 m per cell eastward from 100 m.
func slopeASC(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	const cols, rows = 50, 40
	fmt.Fprintf(&b, "ncols %d\nnrows %d\nxllcorner 6.995\nyllcorner 44.996\ncellsize 0.0002\n", cols, rows)
	for range rows {
		for c := range cols {
			fmt.Fprintf(&b, "%d ", 100+2*c)
		}
		b.WriteString("\n")
	}
	p := filepath.Join(t.TempDir(), "slope.asc")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHeightmapDrape(t *testing.T) {
	g, err := sceneterraingen.LoadTerrainGrid(slopeASC(t))
	if err != nil {
		t.Fatal(err)
	}
	hm, err := NewHeightmap(g)
	if err != nil {
		t.Fatal(err)
	}
	if !hm.Geographic {
		t.Fatal("a grid in degrees is placed by its corner")
	}
	res := buildBlock(t, "block.osm", Options{Heightmap: hm})
	tr := res.Report.Ground
	if tr == nil || tr.Placed != "geographic" || tr.Outside != 0 || tr.MinY >= 0 || tr.MaxY <= 0 {
		t.Fatalf("terrain %+v", tr)
	}
	// The origin, 7E, is 24.5 cells east of the first sample's centre at 6.9951E.
	if math.Abs(tr.Reference-149) > 0.1 {
		t.Fatalf("reference %v", tr.Reference)
	}
	// About 2 m per 15.7 m cell eastward: the tower at x 110..140 stands about 14 m up.
	walls := worldPoints(t, res.Models["buildings"], "building_w112")["wall"]
	lo, hi := yRange(walls)
	slope := 2 / (0.0002 * 111412.84 * math.Cos(45*math.Pi/180))
	if math.Abs(lo-110*slope) > 0.6 || math.Abs(hi-lo-30) > 1e-3 {
		t.Fatalf("tower walls %v..%v, want from %v", lo, hi, 110*slope)
	}
	park := worldPoints(t, res.Models["landuse"], "park_w120")["park"]
	if plo, phi := yRange(park); phi-plo < 10*slope {
		t.Fatalf("park spans %v..%v, not following the slope", plo, phi)
	}
	// The lake lies on the slope, so the ground under it sinks below its surface instead of burying it uphill.
	_, level := yRange(worldPoints(t, res.Models["water"], "water_r202")["water"])
	sunk := 0
	for _, p := range worldPoints(t, res.Models["ground"], "ground")["terrain"] {
		if p.X > 70 && p.X < 100 && p.Z > -110 && p.Z < -90 {
			if float64(p.Y) > level-basinDepth-liftWater+1e-4 {
				t.Fatalf("ground at %v rises over the lake at %v", p, level)
			}
			sunk++
		}
	}
	if sunk == 0 {
		t.Fatal("no ground vertex under the lake")
	}
	if res.Report.Roads == nil || !res.Report.Roads.ConformedToTerrain {
		t.Fatalf("roads %+v", res.Report.Roads)
	}
}

func TestHeightmapNeedsPlace(t *testing.T) {
	if _, err := NewHeightmap(&dem.Grid{Metric: true, Cols: 2, Rows: 2, Heights: make([]float64, 4)}); err == nil {
		t.Fatal("a grid without a cell size")
	}
	if _, err := NewHeightmap(&dem.Grid{Metric: true, Cols: 2, Rows: 2, Heights: make([]float64, 4), CellX: 0.001, CellY: 0.001, CellUnit: dem.UnitDegree}); err == nil {
		t.Fatal("a grid in degrees without its corner")
	}
	if _, err := NewHeightmap(&dem.Grid{Cols: 2, Rows: 2, Heights: make([]float64, 4), Full: 65535}); err == nil {
		t.Fatal("heights that are not metres")
	}
}

func TestBuildErrors(t *testing.T) {
	d, err := osm.Decode([]byte(`<osm><node id="1" lat="1" lon="1"><tag k="amenity" v="bench"/></node></osm>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(d, Options{}); err == nil || !strings.Contains(err.Error(), "no buildings") {
		t.Fatalf("nothing to import: %v", err)
	}
	if _, err := Build(loadBlock(t, "block.osm"), Options{LevelHeight: -1}); err == nil {
		t.Fatal("negative level height")
	}
	bad := [2]float64{95, 0}
	if _, err := Build(loadBlock(t, "block.osm"), Options{Origin: &bad}); err == nil {
		t.Fatal("origin off the globe")
	}
	far := synthetic(t, map[int64][2]float64{1: {0, 0}, 2: {600000, 0}}, [][]any{{[]int64{1, 2}, map[string]string{"highway": "residential"}}})
	if _, err := Build(far, Options{}); err == nil || !strings.Contains(err.Error(), "builds at most 500 km a side") {
		t.Fatalf("a road of 600 km: %v", err)
	}
}

// synthetic writes an OSM XML file of ways through points given in metres from 45N 7E; each way is its node IDs and tags.
func synthetic(t *testing.T, pts map[int64][2]float64, ways [][]any) *osm.Data {
	t.Helper()
	p, err := osm.NewProjection(45, 7)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("<osm>\n")
	for id := int64(1); id <= int64(len(pts)); id++ {
		lat, lon := p.Unproject(pts[id][0], pts[id][1])
		fmt.Fprintf(&b, "<node id=\"%d\" lat=\"%.9f\" lon=\"%.9f\"/>\n", id, lat, lon)
	}
	for i, w := range ways {
		fmt.Fprintf(&b, "<way id=\"%d\">", 100+i)
		for _, n := range w[0].([]int64) {
			fmt.Fprintf(&b, "<nd ref=\"%d\"/>", n)
		}
		for k, v := range w[1].(map[string]string) {
			fmt.Fprintf(&b, "<tag k=%q v=%q/>", k, v)
		}
		b.WriteString("</way>\n")
	}
	b.WriteString("</osm>\n")
	d, err := osm.Decode([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestRoadRepairs covers what kiln roadnet cannot build as OSM draws it: two junctions 3 m apart merge into one crossing, and a road leaving another at 5 degrees is left out with the reason.
func TestRoadRepairs(t *testing.T) {
	origin := [2]float64{45, 7}
	pts := map[int64][2]float64{1: {-100, 0}, 2: {0, 0}, 3: {3, 0}, 4: {100, 0}, 5: {0, -100}, 6: {3, 100}, 7: {-100, -8.75}}
	road := map[string]string{"highway": "residential"}
	d := synthetic(t, pts, [][]any{
		{[]int64{1, 2, 3, 4}, road},
		{[]int64{5, 2}, road},
		{[]int64{3, 6}, road},
		{[]int64{2, 7}, map[string]string{"highway": "service"}},
	})
	r, err := Build(d, Options{Origin: &origin})
	if err != nil {
		t.Fatal(err)
	}
	rr := r.Report.Roads
	if rr == nil || rr.Merged != 1 || rr.Junctions["x"] != 1 {
		t.Fatalf("roads %+v", rr)
	}
	dropped := 0
	for _, s := range r.Report.Skipped {
		if s.Category == CatRoad && strings.Contains(s.Reason, "part not drawn") {
			dropped++
		}
	}
	if dropped == 0 {
		t.Fatalf("no road left out: %+v", r.Report.Skipped)
	}
}
