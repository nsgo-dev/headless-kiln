package worldpartition

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// valley is a level along the X axis: crates every 10 m from x=5 to x=95 in two rows, a 20 m tower, a 200 m terrain, an HLOD proxy, a sun, a sky dome kept loaded by name, and an empty game manager.
func valley() *sceneformat.SceneDoc {
	var objs []sceneformat.ObjectDoc
	for i := range 10 {
		for row := range 2 {
			objs = append(objs, sceneformat.ObjectDoc{ID: fmt.Sprintf("crate_%d_%d", i, row), Model: "crate.glb", X: float32(5 + 10*i), PosZ: float32(5 + 10*row)})
		}
	}
	objs = append(objs,
		sceneformat.ObjectDoc{ID: "tower", Model: "tower.glb", X: 30, PosZ: 10},
		sceneformat.ObjectDoc{ID: "terrain", Model: "terrain.glb", X: 50, PosZ: 0},
		sceneformat.ObjectDoc{ID: "town_hlod", Model: "hlod.glb", X: 15, PosZ: 15, Groups: []string{"kiln-hlod"}},
		sceneformat.ObjectDoc{ID: "sun", Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional}},
		sceneformat.ObjectDoc{ID: "sky_dome", Model: "crate.glb", Y: 40},
		sceneformat.ObjectDoc{ID: "game_manager", Groups: []string{"managers"}, Properties: map[string]any{"mode": "story"}},
		sceneformat.ObjectDoc{ID: "camp", X: 85, PosZ: 5, Children: []sceneformat.ObjectDoc{{ID: "camp_tent", Model: "crate.glb", X: 1}, {ID: "camp_fire", Light: &sceneformat.LightDoc{Kind: sceneformat.LightPoint}}}},
	)
	return &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "valley", Layers: []sceneformat.LayerDoc{{Name: "world", Objects: objs}}}
}

var valleyModels = map[string]Model{
	"crate.glb":   {Min: [3]float64{-0.5, 0, -0.5}, Max: [3]float64{0.5, 1, 0.5}, VRAMBytes: 1000},
	"tower.glb":   {Min: [3]float64{-10, 0, -10}, Max: [3]float64{10, 30, 10}, VRAMBytes: 5000},
	"terrain.glb": {Min: [3]float64{-100, -1, -100}, Max: [3]float64{100, 0, 100}, VRAMBytes: 9000},
	"hlod.glb":    {Min: [3]float64{-4, 0, -4}, Max: [3]float64{4, 8, 4}, VRAMBytes: 700},
}

func valleySpec(t *testing.T, extra string) Spec {
	t.Helper()
	sp, err := ParseSpec("10,load=1,unload=2,far=40,always=id:sky_*" + extra)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func applyValley(t *testing.T, extra string, budget int64) (*sceneformat.SceneDoc, *Report) {
	t.Helper()
	doc := valley()
	rep, err := Apply(doc, Options{Spec: valleySpec(t, extra), Models: valleyModels, FarGroups: []string{"kiln-hlod"}, CellBudget: budget})
	if err != nil {
		t.Fatal(err)
	}
	return doc, rep
}

func findObject(doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	for i := range doc.Layers[0].Objects {
		if doc.Layers[0].Objects[i].ID == id {
			return &doc.Layers[0].Objects[i]
		}
	}
	return nil
}

func TestApplyWritesPartition(t *testing.T) {
	doc, rep := applyValley(t, "", 0)
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatal(err)
	}
	p := doc.Partition
	if p.CellSize != 10 || p.LoadRadius != 1 || p.UnloadRadius != 2 || p.Plane != sceneformat.PartitionPlaneXZ || len(p.Grids) != 1 || p.Grids[0] != (sceneformat.PartitionGrid{Name: FarGrid, CellSize: 40, LoadRadius: 1, UnloadRadius: 2}) {
		t.Fatalf("partition %+v", p)
	}
	for id, want := range map[string]string{"tower": "grid far", "town_hlod": "grid far", "terrain": "alwaysLoaded", "sun": "alwaysLoaded", "sky_dome": "alwaysLoaded", "game_manager": "alwaysLoaded", "crate_0_0": "", "camp": ""} {
		o := findObject(doc, id)
		got := ""
		switch {
		case o.AlwaysLoaded:
			got = "alwaysLoaded"
		case o.Grid != "":
			got = "grid " + o.Grid
		}
		if got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	// A child never carries its own directive: NSGo Game streams it with its parent.
	if c := findObject(doc, "camp").Children[0]; c.Grid != "" || c.AlwaysLoaded {
		t.Errorf("child %+v", c)
	}
	reasons := map[string]string{}
	for _, o := range rep.Objects {
		reasons[o.ID] = o.Reason
	}
	for id, want := range map[string]string{"tower": "larger than a cell", "terrain": "larger than a far cell", "town_hlod": "HLOD proxy", "sun": "directional light", "sky_dome": "always= option", "game_manager": "nothing placed in the world", "crate_3_1": "fits a cell"} {
		if reasons[id] != want {
			t.Errorf("%s reason %q, want %q", id, reasons[id], want)
		}
	}

	// The encoded scene parses and validates as NSGo Game reads it.
	data, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	if err := sceneformat.Validate(back); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "plane: xz") || !strings.Contains(string(data), "grid: far") || !strings.Contains(string(data), "alwaysLoaded: true") {
		t.Fatalf("encoded scene lacks the partition:\n%s", data)
	}

	// Cells: a crate in each default cell, the camp's subtree beside one, and the far cell holding the tower and the proxy.
	cells := map[string]CellReport{}
	for _, c := range rep.Cells {
		cells[fmt.Sprintf("%s %d %d", c.Grid, c.X, c.Z)] = c
	}
	if c := cells["default 0 0"]; c.Objects != 1 || c.Models != 1 || c.VRAMBytes != 1000 {
		t.Errorf("default (0,0) %+v", c)
	}
	if c := cells["default 8 0"]; c.Objects != 4 || !slices.Contains(c.ObjectIDs, "camp_fire") || c.VRAMBytes != 1000 {
		t.Errorf("default (8,0) %+v", c)
	}
	if c := cells["far 0 0"]; c.Objects != 2 || c.Models != 2 || c.VRAMBytes != 5700 {
		t.Errorf("far (0,0) %+v", c)
	}
	if a := rep.AlwaysLoaded; a.Objects != 4 || a.Models != 2 || a.VRAMBytes != 10000 {
		t.Errorf("always loaded %+v", a)
	}
	if rep.Peak.VRAMBytes != 15700 || rep.Peak.Cells == 0 {
		t.Errorf("peak %+v", rep.Peak)
	}
	if len(rep.Diagnostics) != 0 {
		t.Errorf("diagnostics %+v", rep.Diagnostics)
	}
}

func TestApplyBudgets(t *testing.T) {
	_, rep := applyValley(t, ",max=1", 900)
	// Each of the 20 crate cells and the far cell needs more than 900 bytes; only the camp's cell and the far cell hold more than one object.
	codes := map[string]int{}
	for _, d := range rep.Diagnostics {
		codes[d.Code]++
	}
	if codes[diag.CodeLevelPartitionCellBudget] != 21 {
		t.Errorf("budget diagnostics %d, want 21: %+v", codes[diag.CodeLevelPartitionCellBudget], rep.Diagnostics)
	}
	if codes[diag.CodeLevelPartitionCellObjects] != 2 {
		t.Errorf("object diagnostics %d, want 2: %+v", codes[diag.CodeLevelPartitionCellObjects], rep.Diagnostics)
	}
}

// TestStreamer streams the partitioned level with NSGo Game's own Streamer around a player walking along X: the near cells load and unload around them, the far grid's proxy cell stays loaded across the walk, and always-loaded objects never unload.
func TestStreamer(t *testing.T) {
	_, rep := applyValley(t, "", 0)
	var unloaded []string
	st, err := sceneformat.NewStreamer(sceneformat.StreamerConfig{
		Result: rep.Result(),
		OnCellUnloaded: func(_ sceneformat.CellKey, ids []string) {
			unloaded = append(unloaded, ids...)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	always := []string{"terrain", "sun", "sky_dome", "game_manager"}
	key := func(grid string, x, z int) sceneformat.CellKey {
		return sceneformat.CellKey{Grid: grid, Coord: sceneformat.CellCoord{X: x, Y: z}}
	}
	steps := []struct {
		x    float64
		want []sceneformat.CellKey
	}{
		// At x=5 the default cells x 0..1 load, and far cell 0 (with x -1 and 1 empty).
		{5, []sceneformat.CellKey{key("", 0, 0), key("", 1, 0), key("", 0, 1), key("", 1, 1), key(FarGrid, 0, 0)}},
		// At x=45 the near cells move to x 3..5; cells x 0..1 are outside the unload radius 2 and go, far cell 0 is within farload 1.
		{45, []sceneformat.CellKey{key("", 3, 0), key("", 4, 0), key("", 5, 0), key("", 3, 1), key("", 4, 1), key("", 5, 1), key(FarGrid, 0, 0)}},
		// At x=95 far cell 0 is two far cells away: out of farload 1 but within farunload 2, so the proxy stays loaded although LoadedAround no longer lists it.
		{95, []sceneformat.CellKey{key("", 8, 0), key("", 9, 0), key("", 8, 1), key("", 9, 1), key(FarGrid, 0, 0)}},
	}
	for _, s := range steps {
		src := []sceneformat.StreamingSource{{X: s.x, Z: 5, Wait: true}}
		for range 4 {
			st.Update(src)
		}
		if st.Waiting() {
			t.Fatalf("x=%g: still waiting on %v", s.x, st.PendingWaitCells())
		}
		got := st.LoadedCells()
		sortKeys(s.want)
		if !slices.Equal(got, s.want) {
			t.Errorf("x=%g: loaded %v, want %v", s.x, got, s.want)
		}
		for _, id := range always {
			if st.Scene().Object(id) == nil {
				t.Errorf("x=%g: always-loaded %s is not loaded", s.x, id)
			}
		}
		if st.Scene().Object("town_hlod") == nil {
			t.Errorf("x=%g: the far grid's HLOD proxy unloaded", s.x)
		}
	}
	// LoadedAround is what a Streamer settles on from nothing loaded: at x=95 that drops the far cell the walk kept.
	if got := rep.LoadedAround(95, 5); slices.Contains(got, key(FarGrid, 0, 0)) || !slices.Contains(got, key("", 9, 0)) {
		t.Errorf("LoadedAround(95, 5) = %v", got)
	}
	if !slices.Contains(unloaded, "crate_0_0") || st.Scene().Object("crate_0_0") != nil {
		t.Errorf("crate_0_0 did not unload: %v", unloaded)
	}
	for _, id := range always {
		if slices.Contains(unloaded, id) {
			t.Errorf("always-loaded %s unloaded", id)
		}
	}
}

func sortKeys(keys []sceneformat.CellKey) {
	slices.SortFunc(keys, func(a, b sceneformat.CellKey) int {
		if a.Grid != b.Grid {
			return strings.Compare(a.Grid, b.Grid)
		}
		if a.Coord.Y != b.Coord.Y {
			return a.Coord.Y - b.Coord.Y
		}
		return a.Coord.X - b.Coord.X
	})
}

func TestDeterministic(t *testing.T) {
	encode := func() ([]byte, []byte, []byte) {
		doc, rep := applyValley(t, ",source=45:5", 0)
		scene, err := sceneformat.Encode(doc)
		if err != nil {
			t.Fatal(err)
		}
		js, err := json.Marshal(rep)
		if err != nil {
			t.Fatal(err)
		}
		return scene, js, rep.Preview([2]float64{45, 5}, 256).Pix
	}
	s1, j1, p1 := encode()
	s2, j2, p2 := encode()
	if !bytes.Equal(s1, s2) || !bytes.Equal(j1, j2) || !bytes.Equal(p1, p2) {
		t.Fatal("two runs differ")
	}
}

func TestPreview(t *testing.T) {
	_, rep := applyValley(t, "", 0)
	img := rep.Preview([2]float64{45, 5}, 768)
	if b := img.Bounds(); b.Dx() != 768 || b.Dy() < 64 {
		t.Fatalf("size %v", b)
	}
	seen := map[color.RGBA]bool{}
	for i := 0; i < len(img.Pix); i += 4 {
		seen[color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}] = true
	}
	for name, c := range map[string]color.RGBA{"loaded": previewLoaded, "retained": previewRetained, "far": previewFarFill, "grid": previewGrid, "far grid": previewFarGrid, "object": previewObject, "far object": previewFarObj, "always": previewAlways, "source": previewSource} {
		if !seen[c] {
			t.Errorf("no %s pixels", name)
		}
	}
	// The terrain spans the level, so its middle is the terrain's.
	if m := rep.Middle(); m != [2]float64{50, 0} {
		t.Errorf("middle %v", m)
	}
}

func TestParseSpec(t *testing.T) {
	sp, err := ParseSpec("64")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Load != 1 || sp.Unload != 2 || sp.Far != 256 || sp.FarLoad != 1 || sp.FarUnload != 2 || sp.Source != nil {
		t.Errorf("defaults %+v", sp)
	}
	sp, err = ParseSpec("32,load=2,far=0,max=100,always=group:managers,always=layer:sky,source=-4:8.5")
	if err != nil {
		t.Fatal(err)
	}
	if sp.Unload != 3 || sp.Far != 0 || sp.MaxObjects != 100 || len(sp.Always) != 2 || *sp.Source != [2]float64{-4, 8.5} || len(sp.Partition().Grids) != 0 {
		t.Errorf("spec %+v", sp)
	}
	for _, bad := range []string{"", "0", "x", "10,load=2,unload=2", "10,load=0", "10,far=10", "10,farload=2,farunload=1", "10,size=3", "10,always=name:x", "10,always=id:[", "10,source=1", "10,max=-1"} {
		if _, err := ParseSpec(bad); err == nil {
			t.Errorf("ParseSpec(%q) took it", bad)
		}
	}
}
