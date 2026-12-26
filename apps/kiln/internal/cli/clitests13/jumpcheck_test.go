package clitests13

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdj"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// jumpcheckController is a controller whose jump rises 72.5 pixels and crosses 6 tiles, with no coyote time, wall jumps, air jumps or dash.
const jumpcheckController = "version: 1\njump_speed: 300\njump_cut: 1\ngravity: 600\nrun_speed: 90\n"

// jumpcheckPlan is a side-on level in kiln gen kit dungeon's characters: the chest sits on a shelf 5 tiles up, out of jump, and the pit under the floor is 5 tiles deep.
const jumpcheckPlan = `##############
#............#
#..C.........#
#####........#
#............#
#............#
#............#
#.@.......S..#
######..######
######..######
######..######
######..######
######..######
##############
`

// jumpcheckLevel lays the plan out as a Tiled map with kiln tilemap and a blob tileset's metadata, and writes the controller config beside it.
func jumpcheckLevel(t *testing.T) (dir, tmx, controller string) {
	t.Helper()
	dir = t.TempDir()
	tiles := tileset.Tiles(tileset.Blob)
	type tile struct {
		ID   int `json:"id"`
		Mask int `json:"mask"`
	}
	meta := struct {
		Layout     string `json:"layout"`
		Image      string `json:"image"`
		TileWidth  int    `json:"tileWidth"`
		TileHeight int    `json:"tileHeight"`
		Columns    int    `json:"columns"`
		Rows       int    `json:"rows"`
		Terrain    string `json:"terrain"`
		Tiles      []tile `json:"tiles"`
	}{Layout: "blob", Image: "ground.png", TileWidth: 16, TileHeight: 16, Columns: 8, Rows: (len(tiles) + 7) / 8, Terrain: "ground"}
	for i, tl := range tiles {
		meta.Tiles = append(meta.Tiles, tile{ID: i, Mask: tl.Mask})
	}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{"ground.json": data, "level.txt": []byte(jumpcheckPlan), "controller.yaml": []byte(jumpcheckController)} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tmx = filepath.Join(dir, "level.tmx")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", filepath.Join(dir, "ground.json"), "-map", filepath.Join(dir, "level.txt"), "-layers", "ground,walls,decor", "-tmx", tmx); code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	return dir, tmx, filepath.Join(dir, "controller.yaml")
}

// TestJumpcheckKilnTilemap checks the map kiln tilemap wrote: the stairs are reached, the chest is not and the pit is a trap, as diagnostics, -json and an overlay.
func TestJumpcheckKilnTilemap(t *testing.T) {
	dir, tmx, controller := jumpcheckLevel(t)
	overlay := filepath.Join(dir, "out", "overlay.png")
	code, stdout, stderr := clitest1.RunCapture(t, "jumpcheck", tmx, "-controller", controller, "-overlay", overlay, "-zoom", "4", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d\n%s\n%s", code, clicore.ExitFailed, stdout, stderr)
	}
	var doc cmdj.JumpcheckResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if doc.OK || doc.Command != "jumpcheck" || doc.Width != 14 || doc.Height != 14 || doc.Start.X != 2 || doc.Start.Y != 7 || doc.Overlay != overlay {
		t.Fatalf("unexpected document: %s", stdout)
	}
	if len(doc.Targets) != 2 || !doc.Targets[0].Reached || doc.Targets[0].Name != "stairs" || doc.Targets[1].Reached || doc.Targets[1].Name != "chest" {
		t.Errorf("targets %+v", doc.Targets)
	}
	if len(doc.Traps) != 1 || doc.Traps[0].Min.Y != 12 {
		t.Errorf("traps %+v", doc.Traps)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Code+" "+d.Severity+" "+d.Field)
	}
	want := []string{diag.CodeJumpTrap + " error tiles[6,12]", diag.CodeJumpUnreachable + " error tiles[3,2]"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("diagnostics %v, want %v", got, want)
	}
	f, err := os.Open(overlay)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 56 || b.Dy() != 56 {
		t.Errorf("overlay is %v, want 56x56 at 4 pixels a tile", b)
	}

	// The text report names each target and prints the diagnostics.
	code, stdout, _ = clitest1.RunCapture(t, "jumpcheck", tmx, "-controller", controller)
	if code != clicore.ExitFailed || !strings.Contains(stdout, `exit "stairs" at 10,7: reached`) || !strings.Contains(stdout, `pickup "chest" at 3,2: not reached`) || !strings.Contains(stdout, "error jump-trap") {
		t.Errorf("text report (%d):\n%s", code, stdout)
	}
	// NSGo Game's default controller jumps higher than the exact one, but not five tiles.
	if code, stdout, _ := clitest1.RunCapture(t, "jumpcheck", tmx, "-json"); code != clicore.ExitFailed || jumpcheckReached(t, stdout, 3, 2) {
		t.Errorf("default controller (%d):\n%s", code, stdout)
	}
}

// TestJumpcheckReports writes the findings as JUnit and SARIF, the same bytes every run.
func TestJumpcheckReports(t *testing.T) {
	_, tmx, controller := jumpcheckLevel(t)
	for _, format := range []string{"junit", "sarif"} {
		code, stdout, stderr := clitest1.RunCapture(t, "jumpcheck", tmx, "-controller", controller, "-report", format)
		if code != clicore.ExitFailed {
			t.Fatalf("%s: exit %d\n%s", format, code, stderr)
		}
		if !strings.Contains(stderr, "jumpcheck: ") {
			t.Errorf("%s: the text report did not move to stderr:\n%s", format, stderr)
		}
		if _, again, _ := clitest1.RunCapture(t, "jumpcheck", tmx, "-controller", controller, "-report", format); again != stdout {
			t.Errorf("%s: two runs wrote different reports", format)
		}
		for _, code := range []string{diag.CodeJumpTrap, diag.CodeJumpUnreachable} {
			if !strings.Contains(stdout, code) {
				t.Errorf("%s report lacks %s:\n%s", format, code, stdout)
			}
		}
		switch format {
		case "junit":
			assertWellFormedXML(t, []byte(stdout))
			if !strings.Contains(stdout, "<failure") {
				t.Errorf("JUnit report has no failure:\n%s", stdout)
			}
		case "sarif":
			var doc map[string]any
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc["version"] != "2.1.0" {
				t.Errorf("SARIF report: %v\n%s", err, stdout)
			}
			if !strings.Contains(stdout, `"fullyQualifiedName": "tiles[3,2]"`) {
				t.Errorf("SARIF report lacks the chest's tile:\n%s", stdout)
			}
		}
	}
}

// TestJumpcheckTiled checks a Tiled map whose tiles say what they are by property and class: everything is reachable, so it passes.
func TestJumpcheckTiled(t *testing.T) {
	level := filepath.Join("..", "game2d", "jumpcheck", "testdata", "level.tmx")
	code, stdout, stderr := clitest1.RunCapture(t, "jumpcheck", level)
	if code != clicore.ExitOK || !strings.Contains(stdout, "2 of 2 targets reached, 0 traps, 0 softlocks") {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	// Without the one-way ledge the coin still lies within a jump, but a tile inside the floor never does.
	code, stdout, _ = clitest1.RunCapture(t, "jumpcheck", level, "-oneway", "none", "-start", "1,4", "-targets", "11,6", "-json")
	if code != clicore.ExitFailed || !jumpcheckReached(t, stdout, 5, 1) || jumpcheckReached(t, stdout, 11, 6) {
		t.Errorf("an unreachable -targets tile (%d):\n%s", code, stdout)
	}
}

// jumpcheckReached reports whether jumpcheck's -json document says the target at tile (x, y) is reached.
func jumpcheckReached(t *testing.T, stdout string, x, y int) bool {
	t.Helper()
	var doc cmdj.JumpcheckResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	for _, tg := range doc.Targets {
		if tg.Tile.X == x && tg.Tile.Y == y {
			return tg.Reached
		}
	}
	t.Fatalf("no target at %d,%d:\n%s", x, y, stdout)
	return false
}

func TestJumpcheckRejectsBadFlags(t *testing.T) {
	dir := t.TempDir()
	level := filepath.Join("..", "game2d", "jumpcheck", "testdata", "level.tmx")
	badController := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badController, []byte("version: 1\ngravity: -5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{
		{},
		{level, level},
		{filepath.Join(dir, "level.png")},
		{level, "-level", "Level_0"},
		{level, "-rate", "0"},
		{level, "-budget", "0"},
		{level, "-overlay", filepath.Join(dir, "o.jpg")},
		{level, "-zoom", "4"},
		{level, "-overlay", filepath.Join(dir, "o.png"), "-zoom", "99"},
		{level, "-body", "12"},
		{level, "-start", "a,b"},
		{level, "-start", "99,99"},
		{level, "-exits", "1;2"},
		{level, "-targets", "1,2;x"},
		{level, "-controller", badController},
		{level, "-report", "xml"},
		{level, "-report", "sarif", "-json"},
		{level, "-solid", "nothing", "-oneway", "nothing"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"jumpcheck"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("jumpcheck %v exited %d, want %d\n%s", bad, code, clicore.ExitUsage, stderr)
		}
	}
	for _, gone := range [][]string{{level, "-controller", filepath.Join(dir, "missing.yaml")}, {filepath.Join(dir, "missing.tmx")}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"jumpcheck"}, gone...)...); code != clicore.ExitFailed || !strings.Contains(stderr, "missing.") {
			t.Errorf("jumpcheck %v exited %d, want %d naming the missing file\n%s", gone, code, clicore.ExitFailed, stderr)
		}
	}
}
