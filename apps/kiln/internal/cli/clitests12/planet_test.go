package clitests12

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func runPlanet(t *testing.T, dir string, extra ...string) cmdp.PlanetResult {
	t.Helper()
	args := append([]string{"gen", "kit", "planet", "-level", "0", "-tile-res", "8", "-lods", "2", "-seed", "7", "-preview-size", "64", "-out-dir", dir, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln gen kit planet: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var doc cmdp.PlanetResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, stdout)
	}
	return doc
}

// TestCLIPlanet generates a planet end to end, loads its scene in NSGo Game, renders it against a golden and regenerates it byte for byte.
func TestCLIPlanet(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "planet")
	doc := runPlanet(t, dir, "-atmosphere", "golden-hour")
	m := doc.Planet
	if !doc.OK || doc.Command != "gen" || doc.Generator != "kit/planet" || m.TileCount != 6 || m.LODCount != 2 || len(m.Tiles) != 6 {
		t.Fatalf("unexpected result: ok=%v command=%q tiles=%d lods=%d", doc.OK, doc.Command, m.TileCount, m.LODCount)
	}
	if m.Atmosphere == nil || m.Atmosphere.Preset != "golden-hour" || m.Atmosphere.Height <= 0 {
		t.Fatalf("atmosphere = %+v, want golden-hour scaled to the planet", m.Atmosphere)
	}
	for _, tile := range m.Tiles {
		for _, lod := range tile.LODs {
			st, err := os.Stat(filepath.Join(dir, lod.File))
			if err != nil || st.Size() != int64(lod.Bytes) {
				t.Fatalf("%s: %v, size %v, manifest %d", lod.File, err, st, lod.Bytes)
			}
		}
		for _, sp := range tile.Splatmaps {
			if _, err := os.Stat(filepath.Join(dir, sp)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, f := range []string{"planet.json", "preview.glb", "preview.png", "ocean.glb"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}

	sc, ds, err := sceneclothedit1.Load(doc.Scene, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load %s: %v", doc.Scene, err)
	}
	if diag.HasErrors(ds) {
		t.Fatalf("load %s: %+v", doc.Scene, ds)
	}
	if got := len(sc.Built.Drawables); got != 7 {
		t.Fatalf("scene has %d drawables, want 6 tiles and the ocean", got)
	}
	if _, ok := sc.Built.Objects["atmosphere"]; !ok {
		t.Fatal("scene has no atmosphere object")
	}

	shot := filepath.Join(t.TempDir(), "planet.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", doc.Scene, "-device", "cpu", "-size", "64x36", "-o", shot); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	got := clitest3.ReadTestNRGBA(t, shot)
	golden := filepath.Join("testdata", "golden", "planet.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)

	again := filepath.Join(t.TempDir(), "planet")
	runPlanet(t, again, "-atmosphere", "golden-hour")
	for _, f := range []string{"planet.json", "planet.scene.yaml", "preview.glb", "preview.png", m.Tiles[3].LODs[1].File, m.Tiles[5].Splatmaps[0]} {
		a, _ := os.ReadFile(filepath.Join(dir, f))
		b, _ := os.ReadFile(filepath.Join(again, f))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatalf("%s differs between identical runs", f)
		}
	}
}

func TestCLIPlanetUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"gen", "kit", "planet", "extra"},
		{"gen", "kit", "planet", "-tile-res", "12"},
		{"gen", "kit", "planet", "-ocean", "2"},
		{"gen", "kit", "planet", "-noise", "voronoi"},
		{"gen", "kit", "planet", "-atmosphere", "dusk"},
		{"gen", "kit", "planet", "-rules", "silt=0-0.5:0-0.3:flow>0.2"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr)
		}
	}
}
