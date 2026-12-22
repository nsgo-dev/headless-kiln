package clitests9

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestScatterCLIPointsOnlyAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "terrain.obj", clitest3.InternalTestTerrainOBJ)

	runOnce := func() clispatial.ScatterResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"scatter", surf,
			"-points-only",
			"-count", "25",
			"-min-dist", "0.8",
			"-max-slope", "35",
			"-scale-range", "0.75,1.25",
			"-normal-align", "0.3",
			"-tilt-max", "8",
			"-sink", "0.02",
			"-seed", "42",
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("scatter exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clispatial.ScatterResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	a := runOnce()
	b := runOnce()
	if !a.OK || a.Command != "scatter" || !a.PointsOnly {
		t.Fatalf("unexpected envelope: %+v", a.JSONResult)
	}
	if len(a.Points) != 25 || a.Stats.PlacedCount != 25 {
		t.Fatalf("expected 25 points, got %d (stats %+v)", len(a.Points), a.Stats)
	}
	for i := range a.Points {
		if a.Points[i] != b.Points[i] {
			t.Fatalf("non-deterministic point %d: %+v vs %+v", i, a.Points[i], b.Points[i])
		}
		p := a.Points[i]
		if p.Scale < 0.75 || p.Scale > 1.25 {
			t.Fatalf("point %d scale out of range: %v", i, p.Scale)
		}
		// Vertical cliff must be excluded; all points must lie near y=-0.02 (sunk floor).
		if math.Abs(p.Pos[1]+0.02) > 1e-4 {
			t.Fatalf("point %d not on sunk floor: pos=%v", i, p.Pos)
		}
		for j := i + 1; j < len(a.Points); j++ {
			dx := p.Pos[0] - a.Points[j].Pos[0]
			dy := p.Pos[1] - a.Points[j].Pos[1]
			dz := p.Pos[2] - a.Points[j].Pos[2]
			if math.Sqrt(dx*dx+dy*dy+dz*dz) < 0.8-1e-4 {
				t.Fatalf("points %d and %d closer than min-dist 0.8", i, j)
			}
		}
	}
}

func TestScatterCLIExportGLBWithMultipleInstances(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "terrain.obj", clitest3.InternalTestTerrainOBJ)
	propA := clitest3.WriteTestOBJ(t, dir, "treeA.obj", clitest3.InternalTestPropOBJ)
	propB := clitest3.WriteTestOBJ(t, dir, "rockB.obj", clitest3.InternalTestPropOBJ)
	outGLB := filepath.Join(dir, "out", "forest.glb")

	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"scatter", surf,
		"-instance", propA + "," + propB,
		"-weights", "3,1",
		"-count", "20",
		"-min-dist", "0.6",
		"-max-slope", "30",
		"-include-surface",
		"-seed", "7",
		"-o", outGLB,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("scatter exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc clispatial.ScatterResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.File != outGLB || doc.Bytes == 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Meshes != 3 {
		t.Fatalf("expected 3 shared meshes (surface + 2 props), got %d", doc.Meshes)
	}
	if _, err := os.Stat(outGLB); err != nil {
		t.Fatalf("output GLB missing: %v", err)
	}

	// Verify the exported GLB reloads cleanly.
	loaded, ds, _, err := clibakemaps.LoadBakeInput(outGLB)
	if err != nil {
		t.Fatalf("reload exported GLB: %v", err)
	}
	if loaded == nil || loaded.Built == nil || len(loaded.Built.Drawables) < 21 {
		t.Fatalf("unexpected reloaded GLB: drawables=%d diags=%v", len(loaded.Built.Drawables), ds)
	}
}

func TestScatterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "terrain.obj", clitest3.InternalTestTerrainOBJ)

	cases := [][]string{
		{"scatter"},
		{"scatter", surf, "-o", filepath.Join(dir, "x.glb")},                                       // missing -instance
		{"scatter", surf, "-instance", surf},                                                       // missing -o
		{"scatter", surf, "-instance", surf, "-o", filepath.Join(dir, "x.obj")},                    // wrong ext
		{"scatter", surf, "-points-only", "-count", "10", "-density", "2"},                         // mutually exclusive
		{"scatter", surf, "-points-only", "-scale-range", "2,1"},                                   // min > max
		{"scatter", surf, "-instance", surf, "-weights", "1,2", "-o", filepath.Join(dir, "x.glb")}, // weight mismatch
		{"scatter", surf, "-points-only", "-min-height", "5", "-max-height", "2"},                  // min > max height
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, errBuf.String())
		}
	}
}

// TestScatterCLISinkAndSlopeOnPlanes keeps the checks of kiln meshscatter, merged into kiln scatter: a flat ground takes every requested instance sunk by -sink, inside -scale-range, and a vertical wall above -max-slope takes none.
func TestScatterCLISinkAndSlopeOnPlanes(t *testing.T) {
	dir := t.TempDir()
	ground := clitest3.WriteTestOBJ(t, dir, "ground.obj", "v -5 0 -5\nv 5 0 -5\nv 5 0 5\nv -5 0 5\nf 1 4 3\nf 1 3 2\n")
	wall := clitest3.WriteTestOBJ(t, dir, "wall.obj", "v -5 0 0\nv 5 0 0\nv 5 5 0\nv -5 5 0\nf 1 2 3\nf 1 3 4\n")
	run := func(surface string, args ...string) clispatial.ScatterResult {
		t.Helper()
		var out, errBuf bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"scatter", surface, "-points-only", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitOK {
			t.Fatalf("scatter exited %d: stderr=%s", code, errBuf.String())
		}
		var doc clispatial.ScatterResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	doc := run(ground, "-count", "10", "-seed", "7", "-min-dist", "0.5", "-max-slope", "45", "-min-height", "-1", "-max-height", "1", "-scale-range", "0.9,1.1", "-sink", "0.02")
	if doc.Stats.PlacedCount != 10 || len(doc.Points) != 10 {
		t.Fatalf("placed %d points, want 10: %+v", len(doc.Points), doc.Stats)
	}
	for i, p := range doc.Points {
		if math.Abs(p.Pos[1]+0.02) > 1e-9 || p.Scale < 0.9 || p.Scale > 1.1 {
			t.Errorf("point %d at y %v scale %v, want y -0.02 and scale in [0.9, 1.1]", i, p.Pos[1], p.Scale)
		}
		for j := range i {
			q := doc.Points[j]
			if math.Hypot(p.Pos[0]-q.Pos[0], p.Pos[2]-q.Pos[2]) < 0.5-1e-9 {
				t.Errorf("points %d and %d closer than -min-dist 0.5", j, i)
			}
		}
	}

	if doc := run(wall, "-count", "10", "-max-slope", "45"); doc.Stats.PlacedCount != 0 || doc.Stats.EligibleArea != 0 {
		t.Fatalf("a vertical wall above -max-slope 45 took points: %+v", doc.Stats)
	}
}
