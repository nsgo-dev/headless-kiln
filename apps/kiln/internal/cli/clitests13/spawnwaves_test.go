package clitests13

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/spawn"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// spawnwavesTD is the spawnwaves package's tower defence map: two roads from a north gate and a west entrance to the base.
var spawnwavesTD = filepath.Join("..", "level", "spawnwaves", "testdata", "td.tmx")

// TestSpawnwavesTD writes the td schedule, which NSGo Game's spawn.Parse reads, with paths along both roads, a -json report of the run and a preview.
func TestSpawnwavesTD(t *testing.T) {
	dir := t.TempDir()
	out, preview := filepath.Join(dir, "td.spawn.yaml"), filepath.Join(dir, "png", "td.png")
	code, stdout, stderr := clitest1.RunCapture(t, "spawnwaves", spawnwavesTD, "-o", out, "-preview", preview, "-zoom", "4", "-enemies", "bat,slime=2,golem=0.5", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cmdsp.SpawnwavesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "spawnwaves" || doc.Output != out || doc.Preview != preview || doc.Preset.Name != "td" || doc.Goal == nil || doc.Goal.Name != "base" || len(doc.Entrances) != 2 || doc.Sim == nil {
		t.Fatalf("unexpected document: %s", stdout)
	}
	if doc.Sim.Used["north"] == 0 || doc.Sim.Used["west"] == 0 || doc.Sim.PeakLive > doc.Preset.MaxLive || len(doc.Sim.PerSecond) != 300 {
		t.Errorf("run %+v", doc.Sim)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sched, err := spawn.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(sched.Paths["north"]) != 6 || len(sched.Paths["west"]) != 4 || sched.Waves[0].Groups[0].Enemy != "bat" || sched.Waves[0].Groups[0].SpawnAt.Kind != spawn.ShapePath {
		t.Errorf("schedule:\n%s", data)
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 36 {
		t.Errorf("preview is %v, want 64x36 at 4 pixels a tile", b)
	}
	// The same flags write the same bytes; the text report names each entrance and wave.
	code, stdout, _ = clitest1.RunCapture(t, "spawnwaves", spawnwavesTD, "-o", out, "-enemies", "bat,slime=2,golem=0.5")
	if again, _ := os.ReadFile(out); code != clicore.ExitOK || string(again) != string(data) {
		t.Errorf("a second run (%d) wrote other bytes", code)
	}
	for _, want := range []string{`entrance "north" at 6,0 (object), path of 6 waypoints, 224 px`, "wave-1: 8 of 8 spawned", `goal "base" at 14,6`, "schedule -> " + out} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text report lacks %q:\n%s", want, stdout)
		}
	}
}

// TestSpawnwavesKilnTilemap reads the doors of a room kiln tilemap laid out from an ASCII plan as an arena's entrances.
func TestSpawnwavesKilnTilemap(t *testing.T) {
	dir, _, _ := jumpcheckLevel(t)
	plan := "##########\n#........#\nD........D\n#........#\n#........#\n####D#####\n"
	if err := os.WriteFile(filepath.Join(dir, "arena.txt"), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	tmx := filepath.Join(dir, "arena.tmx")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", filepath.Join(dir, "ground.json"), "-map", filepath.Join(dir, "arena.txt"), "-layers", "ground,walls,decor", "-tmx", tmx); code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "spawnwaves", tmx, "-preset", "arena", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cmdsp.SpawnwavesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	var got []string
	for _, e := range doc.Entrances {
		got = append(got, e.Name+"@"+e.Tile.String())
	}
	if want := []string{"door@0,2", "door-2@9,2", "door-3@4,5"}; !slices.Equal(got, want) {
		t.Errorf("entrances %v, want %v", got, want)
	}
	if doc.Output != filepath.Join(dir, "arena.spawn.yaml") {
		t.Errorf("output %q", doc.Output)
	}
}

// TestSpawnwavesGoalOffRoad reaches a -goal anywhere once every tile is walkable, and fails on one off the road, writing no schedule.
func TestSpawnwavesGoalOffRoad(t *testing.T) {
	out := filepath.Join(t.TempDir(), "td.spawn.yaml")
	code, stdout, _ := clitest1.RunCapture(t, "spawnwaves", spawnwavesTD, "-o", out, "-goal", "15,0", "-walkable", "road,ground", "-solid", "nothing", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("the whole map walkable: exit %d\n%s", code, stdout)
	}
	code, stdout, _ = clitest1.RunCapture(t, "spawnwaves", spawnwavesTD, "-o", out+".2.yaml", "-goal", "15,0", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d\n%s", code, clicore.ExitFailed, stdout)
	}
	var doc cmdsp.SpawnwavesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.OK || doc.Output != "" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeSpawnNoGoal {
		t.Errorf("a goal off the road: %s", stdout)
	}
	if _, err := os.Stat(out + ".2.yaml"); !os.IsNotExist(err) {
		t.Errorf("a schedule was written: %v", err)
	}
}

func TestSpawnwavesRejectsBadFlags(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range [][]string{
		{},
		{spawnwavesTD, spawnwavesTD},
		{filepath.Join(dir, "level.png")},
		{spawnwavesTD, "-level", "Level_0"},
		{spawnwavesTD, "-preset", "rts"},
		{spawnwavesTD, "-waves", "0"},
		{spawnwavesTD, "-count", "0"},
		{spawnwavesTD, "-ramp", "-0.5"},
		{spawnwavesTD, "-max-live", "0"},
		{spawnwavesTD, "-enemies", "bat,bat"},
		{spawnwavesTD, "-sim-seconds", "0"},
		{spawnwavesTD, "-speed", "0"},
		{spawnwavesTD, "-lifetime", "0"},
		{spawnwavesTD, "-goal", "a,b"},
		{spawnwavesTD, "-preview", filepath.Join(dir, "p.jpg")},
		{spawnwavesTD, "-zoom", "4"},
		{spawnwavesTD, "-preview", filepath.Join(dir, "p.png"), "-zoom", "99"},
		{spawnwavesTD, "-o", filepath.Join(dir, "td.json")},
		{spawnwavesTD, "-walkable", "nothing"},
		{spawnwavesTD, "-report", "sarif", "-json"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"spawnwaves"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("spawnwaves %v exited %d, want %d\n%s", bad, code, clicore.ExitUsage, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "spawnwaves", filepath.Join(dir, "missing.tmx")); code != clicore.ExitFailed || !strings.Contains(stderr, "missing.tmx") {
		t.Errorf("spawnwaves of a missing map exited %d, want %d\n%s", code, clicore.ExitFailed, stderr)
	}
}
