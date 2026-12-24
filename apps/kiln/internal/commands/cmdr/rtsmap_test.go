package cmdr

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/rtsmap"
	"github.com/nsgo-dev/nsgo-game/pkg/fog"
	"github.com/nsgo-dev/nsgo-game/pkg/rts"
)

// rtsmapBox is a scene object: a unit box primitive scaled from lo to hi, or an empty marker at lo when hi is nil.
func rtsmapBox(id string, lo [3]float64, hi *[3]float64) string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	if hi == nil {
		return "      - id: " + id + "\n        x: " + f(lo[0]) + "\n        \"y\": " + f(lo[1]) + "\n        posZ: " + f(lo[2]) + "\n"
	}
	c := func(i int) string { return f((lo[i] + hi[i]) / 2) }
	s := func(i int) string { return f(hi[i] - lo[i]) }
	return "      - id: " + id + "\n        mesh: box\n        x: " + c(0) + "\n        \"y\": " + c(1) + "\n        posZ: " + c(2) + "\n        scaleX: " + s(0) + "\n        scaleY: " + s(1) + "\n        scaleZ: " + s(2) + "\n"
}

// writeRTSLevel writes a 12 x 8 floor with a tall wall, a 2.5 m plateau and three markers, one of them a start inside the wall.
func writeRTSLevel(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 4\nname: arena\nlayers:\n  - name: world\n    objects:\n")
	b.WriteString(rtsmapBox("ground", [3]float64{0, -1, 0}, &[3]float64{12, 0, 8}))
	b.WriteString(rtsmapBox("wall", [3]float64{4, 0, 0}, &[3]float64{5, 3, 4}))
	b.WriteString(rtsmapBox("plateau", [3]float64{8, 0, 0}, &[3]float64{12, 2.5, 8}))
	b.WriteString(rtsmapBox("start_west", [3]float64{1.5, 0, 6.5}, nil))
	b.WriteString(rtsmapBox("start_bad", [3]float64{4.5, 0, 2.5}, nil))
	b.WriteString(rtsmapBox("resource_gold", [3]float64{10.5, 2.5, 3.5}, nil))
	p := filepath.Join(dir, "arena.scene.yaml")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runRtsmap(t *testing.T, args ...string) (rtsmapResult, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"rtsmap", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc rtsmapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("exit %d, stdout %q, stderr %q: %v", code, stdout.String(), stderr.String(), err)
	}
	return doc, code
}

func TestRtsmapWritesMapFogAndMinimap(t *testing.T) {
	dir := t.TempDir()
	level := writeRTSLevel(t, dir)
	out := filepath.Join(dir, "out")
	doc, code := runRtsmap(t, level, "-o", out, "-terrain", "ground,plateau", "-minimap-cell", "3", "-tiled")
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if doc.Cols != 12 || doc.Rows != 8 || doc.Levels != 2 || len(doc.Terrain) != 2 {
		t.Fatalf("grid %dx%d, %d levels, terrain %v", doc.Cols, doc.Rows, doc.Levels, doc.Terrain)
	}
	want := map[string][2]int{"start_west": {1, 6}, "start_bad": {4, 2}, "resource_gold": {10, 3}}
	if len(doc.Markers) != 3 || doc.Markers[0].Kind != rtsmap.KindStart || doc.Markers[2].Kind != rtsmap.KindResource {
		t.Fatalf("markers %+v", doc.Markers)
	}
	for _, mk := range doc.Markers {
		if w := want[mk.Name]; mk.Col != w[0] || mk.Row != w[1] {
			t.Errorf("%s in cell (%d,%d), want %v", mk.Name, mk.Col, mk.Row, w)
		}
	}
	if gold := doc.Markers[2]; gold.Level != 1 || !gold.Buildable {
		t.Errorf("resource_gold on the plateau: level %d buildable %v", gold.Level, gold.Buildable)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeRtsmapStartBlocked || doc.Diagnostics[0].Object != "start_bad" {
		t.Fatalf("diagnostics %+v, want one rtsmap-start-blocked for start_bad", doc.Diagnostics)
	}

	data, err := os.ReadFile(doc.Tiled)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := rtsmap.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	for r := range 8 {
		for c := range 12 {
			f := tm.FlagsAt(c, r)
			wall := c == 4 && r < 4
			if (f&rtsmap.FlagObstacle != 0) != wall || (f&rtsmap.FlagVisionBlocker != 0) != wall {
				t.Errorf("cell (%d,%d) flags %b: wall %v", c, r, f, wall)
			}
			if (f&rtsmap.FlagCliff != 0) != (c == 8) {
				t.Errorf("cell (%d,%d) flags %b: cliff edge %v", c, r, f, c == 8)
			}
		}
	}

	// The rts.Map a game reads holds the same grid, the plateau a level up, and the markers.
	if filepath.Base(doc.Map) != "arena.rts.yaml" || doc.LevelHeight != rtsmap.DefaultLevelHeight || doc.Ramps != 0 || doc.SteepSteps != 0 {
		t.Errorf("map %s, level height %v, ramps %d, steep steps %d", doc.Map, doc.LevelHeight, doc.Ramps, doc.SteepSteps)
	}
	data, err = os.ReadFile(doc.Map)
	if err != nil {
		t.Fatal(err)
	}
	rm, err := rts.ParseMap(data)
	if err != nil {
		t.Fatalf("rts.ParseMap: %v\n%s", err, data)
	}
	if again, err := rm.Encode(); err != nil || !bytes.Equal(again, data) {
		t.Errorf("the rts map does not encode back to the same bytes (%v)", err)
	}
	for r := range 8 {
		for c := range 12 {
			wall, cliff := c == 4 && r < 4, c == 8
			if rm.BlocksVision(c, r) != wall || rm.IsCliff(c, r) != cliff || rm.Walkable(c, r) == (wall || cliff) {
				t.Errorf("rts cell (%d,%d) flags %v: wall %v cliff %v", c, r, rm.Flags(c, r), wall, cliff)
			}
			if want := map[bool]int{false: 0, true: 1}[c >= 8]; rm.CliffLevel(c, r) != want {
				t.Errorf("rts cell (%d,%d) level %d, want %d", c, r, rm.CliffLevel(c, r), want)
			}
		}
	}
	if len(rm.StartLocations) != 2 || rm.StartLocations[0].Name != "start_west" || len(rm.Resources) != 1 || rm.Resources[0].Name != "resource_gold" {
		t.Errorf("starts %+v resources %+v", rm.StartLocations, rm.Resources)
	}
	fogData, err := os.ReadFile(doc.Fog)
	if err != nil {
		t.Fatal(err)
	}
	var fg fog.Fog
	if err := json.Unmarshal(fogData, &fg); err != nil {
		t.Fatal(err)
	}
	if fg.Width() != 12 || fg.Height() != 8 || !fg.Opaque(4, 0) || fg.Opaque(3, 0) {
		t.Errorf("fog %dx%d, opaque wall %v, open %v", fg.Width(), fg.Height(), fg.Opaque(4, 0), fg.Opaque(3, 0))
	}
	f, err := os.Open(doc.Minimap)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 36 || b.Dy() != 24 {
		t.Errorf("minimap %v, want 36x24", b)
	}

	// A second run writes the same bytes.
	again, code := runRtsmap(t, level, "-o", filepath.Join(dir, "again"), "-terrain", "ground,plateau", "-minimap-cell", "3", "-tiled")
	if code != ExitOK {
		t.Fatalf("second run exit %d", code)
	}
	for _, pair := range [][2]string{{doc.Map, again.Map}, {doc.Tiled, again.Tiled}, {doc.Fog, again.Fog}, {doc.Minimap, again.Minimap}} {
		a, _ := os.ReadFile(pair[0])
		b, _ := os.ReadFile(pair[1])
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", filepath.Base(pair[0]))
		}
	}
}

func TestRtsmapWithoutTerrainBlocksThePlateau(t *testing.T) {
	dir := t.TempDir()
	doc, code := runRtsmap(t, writeRTSLevel(t, dir), "-o", dir)
	if code != ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	// The plateau's 32 cells and the wall's 4 are obstacles on one level.
	if doc.Levels != 1 || doc.Obstacles != 36 || doc.Markers[2].Walkable {
		t.Fatalf("levels %d obstacles %d gold walkable %v", doc.Levels, doc.Obstacles, doc.Markers[2].Walkable)
	}
}

func TestRtsmapUsage(t *testing.T) {
	dir := t.TempDir()
	level := writeRTSLevel(t, dir)
	for _, args := range [][]string{
		{},
		{level, level},
		{level, "-cell", "0"},
		{level, "-build-slope", "60"},
		{level, "-minimap-cell", "0"},
		{level, "-terrain", "nothing*"},
		{level, "-name", "a/b"},
		{level, "-starts", "["},
		{level, "-cell", "0.05", "-minimap-cell", "64"},
	} {
		if _, code := runRtsmap(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

// TestRtsmapNonFiniteMarkerFails checks that a marker whose world position overflows, under a parent of finite but huge scale, fails the command instead of panicking.
func TestRtsmapNonFiniteMarkerFails(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("version: 4\nname: arena\nlayers:\n  - name: world\n    objects:\n")
	b.WriteString(rtsmapBox("ground", [3]float64{0, -1, 0}, &[3]float64{12, 0, 8}))
	b.WriteString("      - id: big\n        scaleX: 3e38\n        rotY: 0.5\n        children:\n          - id: start_nan\n            x: 2\n")
	level := filepath.Join(dir, "arena.scene.yaml")
	if err := os.WriteFile(level, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, code := runRtsmap(t, level, "-o", dir)
	if code != ExitFailed || doc.OK || !strings.Contains(doc.Error, "start_nan has a non-finite position") {
		t.Errorf("exit %d ok %v error %q", code, doc.OK, doc.Error)
	}
}

func TestRtsmapNavmesh(t *testing.T) {
	dir := t.TempDir()
	level := writeRTSLevel(t, dir)
	writeNav := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// A convex pentagon over the west of the level, a fan of three triangles: rows 0-5 of columns 0-5, columns 1-4 of row 6 and columns 2-3 of row 7 have their centres on it.
	nav := writeNav("arena.navmesh.json", `{"vertices":[[0,0,0],[6,0,0],[6,0,6],[3,0,8],[0,0,6]],"polys":[{"id":0,"vertices":[0,1,2,3,4]}]}`)
	doc, code := runRtsmap(t, level, "-o", dir, "-navmesh", nav)
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	// 42 cells lie on the navmesh, 4 of them under the wall.
	if doc.OffNav != 96-42 || doc.Walkable != 42-4 {
		t.Errorf("off the navmesh %d walkable %d, want %d and %d", doc.OffNav, doc.Walkable, 96-42, 42-4)
	}
	data, err := os.ReadFile(doc.Map)
	if err != nil {
		t.Fatal(err)
	}
	rm, err := rts.ParseMap(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range [][3]int{{0, 0, 1}, {5, 5, 1}, {1, 6, 1}, {0, 6, 0}, {3, 7, 1}, {4, 7, 0}, {6, 0, 0}} {
		if open := rm.Walkable(cell[0], cell[1]); open != (cell[2] == 1) {
			t.Errorf("cell (%d,%d) walkable %v, want %v", cell[0], cell[1], open, cell[2] == 1)
		}
	}

	bad := writeNav("bad.navmesh.json", `{"vertices":[[0,0,0],[6,0,0],[6,0,6]],"polys":[{"id":3,"vertices":[0,1,7]}]}`)
	doc, code = runRtsmap(t, level, "-o", dir, "-navmesh", bad)
	if code != ExitFailed || doc.OK || !strings.Contains(doc.Error, "polygon 3 names vertex 7 of 3") {
		t.Errorf("bad vertex index: exit %d ok %v error %q", code, doc.OK, doc.Error)
	}
}
