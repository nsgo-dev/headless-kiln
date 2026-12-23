package clitests13

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func runHeatmap(t *testing.T, args ...string) clipose.HeatmapResult {
	t.Helper()
	args = append([]string{"heatmap", "-json"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clipose.HeatmapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc.JSONResult, stderr)
	}
	return doc
}

// heatmapLevel builds a 20 m terrain and bakes its 64 px minimap with metadata, returning the level, the minimap image and the metadata.
func heatmapLevel(t *testing.T, dir string) (string, string, string, mediatexdelight.MinimapMeta) {
	t.Helper()
	level := filepath.Join(dir, "level.glb")
	if code, _, stderr := clitest1.RunCapture(t, "terrain", "-size", "20", "-height", "2", "-resolution", "16", "-seed", "3", "-o", level); code != clicore.ExitOK {
		t.Fatalf("terrain: exit %d\n%s", code, stderr)
	}
	png, metaPath := filepath.Join(dir, "minimap.png"), filepath.Join(dir, "minimap.json")
	if code, _, stderr := clitest1.RunCapture(t, "minimap", level, "-size", "64", "-o", png, "-meta", metaPath); code != clicore.ExitOK {
		t.Fatalf("minimap: exit %d\n%s", code, stderr)
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var meta mediatexdelight.MinimapMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	return level, png, metaPath, meta
}

// TestHeatmapEndToEnd draws deaths and idles placed at the centres of known minimap pixels: the level and the minimap image routes agree with kiln minimap's metadata and with each other byte for byte, hotspots land on those pixels with their counts, per-type layers and session paths are written, and a rerun repeats every byte.
func TestHeatmapEndToEnd(t *testing.T) {
	dir := t.TempDir()
	level, png, metaPath, meta := heatmapLevel(t, dir)
	world := func(px, py float64) (float64, float64) { return meta.ProjectPixelToWorld(px+0.5, py+0.5) }
	var csv strings.Builder
	csv.WriteString("x,y,z,type,session,t\n")
	dx, dz := world(20, 40)
	for i := range 6 {
		fmt.Fprintf(&csv, "%.9f,1,%.9f,death,s%d,%d\n", dx, dz, i%2, 10+i)
	}
	ix, iz := world(44, 12)
	for i := range 3 {
		fmt.Fprintf(&csv, "%.9f,0.5,%.9f,idle,s%d,%d\n", ix, iz, i%2, i)
	}
	events := filepath.Join(dir, "events.csv")
	if err := os.WriteFile(events, []byte(csv.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	radius := fmt.Sprint(meta.MetersPerPixel)

	fromLevel := filepath.Join(dir, "level-heat.png")
	summary := filepath.Join(dir, "summary.json")
	doc := runHeatmap(t, level, "-events", events, "-size", "64", "-radius", radius, "-o", fromLevel, "-summary", summary, "-legend=false")
	if doc.Summary.Meta != meta {
		t.Fatalf("heatmap minimap metadata %+v differs from kiln minimap's %+v", doc.Summary.Meta, meta)
	}
	if len(doc.Summary.Layers) != 2 || doc.Summary.Layers[0].Type != "death" || doc.Summary.Layers[1].Type != "idle" {
		t.Fatalf("layers %+v", doc.Summary.Layers)
	}
	for i, want := range []struct {
		px, py float64
		count  int
		y      float64
	}{{20.5, 40.5, 6, 1}, {44.5, 12.5, 3, 0.5}} {
		l := doc.Summary.Layers[i]
		h := l.Hotspots[0]
		if h.PX != want.px || h.PY != want.py || h.Count != want.count || math.Abs(h.Y-want.y) > 1e-9 {
			t.Errorf("%s hotspot %+v, want pixel (%v, %v) with %d events at height %v", l.Type, h, want.px, want.py, want.count, want.y)
		}
	}
	var onDisk clipose.HeatmapSummary
	raw, err := os.ReadFile(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &onDisk); err != nil || onDisk.Layers[0].Hotspots[0] != doc.Summary.Layers[0].Hotspots[0] {
		t.Errorf("summary file %s: %v", raw, err)
	}

	fromImage := filepath.Join(dir, "image-heat.png")
	runHeatmap(t, png, "-meta", metaPath, "-events", events, "-radius", radius, "-o", fromImage, "-legend=false")
	a, _ := os.ReadFile(fromLevel)
	b, _ := os.ReadFile(fromImage)
	if !bytes.Equal(a, b) {
		t.Error("drawing over the minimap image differs from drawing over the level")
	}
	again := filepath.Join(dir, "again.png")
	runHeatmap(t, level, "-events", events, "-size", "64", "-radius", radius, "-o", again, "-legend=false")
	if c, _ := os.ReadFile(again); !bytes.Equal(a, c) {
		t.Error("a rerun wrote different bytes")
	}

	perType := runHeatmap(t, png, "-meta", metaPath, "-events", events, "-type", "idle", "-layers", "per-type", "-paths", "-o", filepath.Join(dir, "layer.png"))
	if len(perType.Outputs) != 1 || perType.Outputs[0] != filepath.Join(dir, "layer-idle.png") || perType.Summary.Sessions != 2 || perType.Summary.Layers[0].Events != 3 {
		t.Errorf("per-type run: outputs %v, sessions %d, layers %+v", perType.Outputs, perType.Summary.Sessions, perType.Summary.Layers)
	}
	img := clitest2.DecodePNGFile(t, perType.Outputs[0])
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() <= 64 {
		t.Errorf("per-type image %v, want 64 wide with a legend below", img.Bounds())
	}
}

// TestHeatmapAxesAndGolden reads a Z-up JSON Lines log through -axes x,z,-y and holds the binned heatmap of a 32 px minimap to a golden.
func TestHeatmapAxesAndGolden(t *testing.T) {
	dir := t.TempDir()
	level := filepath.Join(dir, "level.glb")
	if code, _, stderr := clitest1.RunCapture(t, "terrain", "-size", "16", "-height", "1", "-resolution", "8", "-seed", "5", "-o", level); code != clicore.ExitOK {
		t.Fatalf("terrain: exit %d\n%s", code, stderr)
	}
	var lines strings.Builder
	for i := range 12 {
		// Z-up: Kiln (x, y, z) is the log's (x, z, -y)
		fmt.Fprintf(&lines, "{\"x\":%g,\"y\":%g,\"z\":0.2,\"type\":\"death\"}\n", -2.7+0.1*float64(i%3), -2.2-0.1*float64(i%4))
	}
	for i := range 5 {
		fmt.Fprintf(&lines, "{\"x\":%g,\"y\":%g,\"z\":0,\"type\":\"pickup\"}\n", 4+0.2*float64(i), 3.0)
	}
	events := filepath.Join(dir, "events.jsonl")
	if err := os.WriteFile(events, []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "heat.png")
	doc := runHeatmap(t, level, "-events", events, "-axes", "x,z,-y", "-size", "32", "-padding", "0", "-cell", "1", "-normalize", "global", "-legend=false", "-o", out)
	d := doc.Summary.Layers[0]
	if d.Type != "death" || d.Hotspots[0].Count != 12 || math.Abs(d.Hotspots[0].Z-2.5) > 1e-6 || math.Abs(d.Hotspots[0].Y-0.2) > 1e-9 {
		t.Errorf("death layer %+v, want 12 events in the cell centred on z = 2.5 at height 0.2", d)
	}
	if doc.Summary.Axes != "x,z,-y" || doc.Summary.Mode != "cell" {
		t.Errorf("summary %+v", doc.Summary)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "heatmap-cells.png"), clitest2.DecodePNGFile(t, out), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestHeatmapRejects reports malformed rows by line and refuses calls that cannot work.
func TestHeatmapRejects(t *testing.T) {
	dir := t.TempDir()
	level, png, _, _ := heatmapLevel(t, dir)
	events := filepath.Join(dir, "bad.csv")
	if err := os.WriteFile(events, []byte("x,y,z,type\n1,0,1,death\n1,zero,1,death\n2,0,2,idle\n,0,3,idle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := clitest1.RunCapture(t, "heatmap", level, "-events", events, "-json", "-o", filepath.Join(dir, "bad.png"))
	var doc clipose.HeatmapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitFailed || doc.OK || len(doc.Diagnostics) != 2 {
		t.Fatalf("exit %d, diagnostics %+v", code, doc.Diagnostics)
	}
	for i, line := range []int{3, 5} {
		if d := doc.Diagnostics[i]; d.Line != line || d.File != events || d.Severity != "error" {
			t.Errorf("diagnostic %d: %+v, want an error at %s:%d", i, d, events, line)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.png")); err == nil {
		t.Error("a failed run wrote its image")
	}
	good := filepath.Join(dir, "good.csv")
	if err := os.WriteFile(good, []byte("x,y,z\n0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{level},
		{png, "-events", good},
		{level, "-events", good, "-cell", "1", "-radius", "1"},
		{level, "-events", good, "-axes", "x,y"},
		{level, "-events", good, "-normalize", "loud"},
		{level, "-events", good, "-ramp", "plaid"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"heatmap"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln heatmap %v: exit %d, want %d\n%s", args, code, clicore.ExitUsage, stderr)
		}
	}
}
