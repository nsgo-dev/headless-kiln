package clitests10

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawns"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
)

func TestSpawnsCLIArenaGLB(t *testing.T) {
	dir := t.TempDir()
	sc, stats, err := scenebiome.BuildArena(scenebiome.ArenaSpec{Type: "courtyard", Radius: 20, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	arena, _, err := scenebiome.ExportArenaGLB(sc, stats)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "arena.glb")
	if err := os.WriteFile(in, arena, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "level.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"spawns", in, "-o", out, "-teams", "2", "-spawns", "3", "-respawns", "1", "-pickups", "4", "-seed", "5", "-engine", "godot,unity,unreal", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitexpack.SpawnsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "spawns" || doc.Spawns == nil || doc.Markers != len(doc.Spawns.Markers) {
		t.Fatalf("envelope %+v markers %d", doc.JSONResult, doc.Markers)
	}
	// kiln arena's own spawn and pickup sockets are replaced; its boss socket stays.
	if len(doc.Replaced) != len(stats.Spawns)+len(stats.PickupPads) {
		t.Errorf("replaced %v, want the arena's %d spawns and %d pickups", doc.Replaced, len(stats.Spawns), len(stats.PickupPads))
	}
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sockets, err := authorcrowd.ListSockets(glb)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]authormeshislands.SocketEntry{}
	for _, s := range sockets {
		byName[s.Name] = s
	}
	if _, ok := byName["socket_boss"]; !ok {
		t.Error("socket_boss was removed")
	}
	if _, ok := byName["socket_spawn_00"]; ok {
		t.Error("the arena's socket_spawn_00 survived")
	}
	for _, m := range doc.Spawns.Markers {
		s, ok := byName[m.Name]
		if !ok {
			t.Errorf("%s missing from the .glb", m.Name)
			continue
		}
		for k := range 3 {
			if math.Abs(s.WorldPosition[k]-m.Position[k]) > 1e-4 {
				t.Errorf("%s at %v in the .glb, %v in the report", m.Name, s.WorldPosition, m.Position)
				break
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "level.spawns.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report spawns.Result
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Source != "arena.glb" || len(report.Markers) != 2*3+2*1+4+1 {
		t.Errorf("report source %q with %d markers", report.Source, len(report.Markers))
	}
	for _, name := range []string{"level.spawns.tscn", "level.spawns.unity.json", "level.spawns.unity.cs", "level.spawns.unreal.json", "level.spawns.unreal.py"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
	if len(doc.Files) != 5 {
		t.Errorf("files %v", doc.Files)
	}
}

func TestSpawnsCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{"spawns"},
		{"spawns", "level.glb", "-teams", "0"},
		{"spawns", "level.glb", "-engine", "cryengine"},
		{"spawns", "level.glb", "-o", "level.gltf"},
		{"spawns", "level.glb", "-min-spacing", "-1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
