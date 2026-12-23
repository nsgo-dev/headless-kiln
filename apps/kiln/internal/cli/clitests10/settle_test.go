package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestSettleCLIPointsOnlyFlatFloorAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	prop := clitest3.WriteTestOBJ(t, dir, "crate.obj", clitest3.InternalTestCrateOBJ)

	runOnce := func() clitintmask.SettleResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"settle",
			"-prop", prop,
			"-count", "10",
			"-drop-height", "1.5",
			"-spread", "1.5",
			"-scale-range", "0.7,1.2",
			"-seed", "42",
			"-steps", "120",
			"-points-only",
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("settle exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clitintmask.SettleResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	a := runOnce()
	b := runOnce()
	if !a.OK || a.Command != "settle" || !a.PointsOnly {
		t.Fatalf("unexpected envelope: %+v", a.JSONResult)
	}
	if len(a.Settled) != 10 || a.Stats.Count != 10 {
		t.Fatalf("expected 10 settled props, got %d (stats=%+v)", len(a.Settled), a.Stats)
	}
	if a.Stats.SettledCount < 8 {
		t.Fatalf("expected most props settled, got %+v", a.Stats)
	}
	for i := range a.Settled {
		if a.Settled[i] != b.Settled[i] {
			t.Fatalf("non-deterministic settled prop %d: %+v vs %+v", i, a.Settled[i], b.Settled[i])
		}
		sp := a.Settled[i]
		if sp.Scale < 0.7 || sp.Scale > 1.2 {
			t.Fatalf("prop %d scale out of range: %v", i, sp.Scale)
		}
		if sp.PropIndex != 0 {
			t.Fatalf("prop %d unexpected propIndex: %d", i, sp.PropIndex)
		}
	}
}

func TestSettleCLIExportGLBWithGroundAndMultipleProps(t *testing.T) {
	dir := t.TempDir()
	ground := clitest3.WriteTestOBJ(t, dir, "terrain.obj", clitest3.InternalTestTerrainOBJ)
	propA := clitest3.WriteTestOBJ(t, dir, "rockA.obj", clitest3.InternalTestPropOBJ)
	propB := clitest3.WriteTestOBJ(t, dir, "crateB.obj", clitest3.InternalTestCrateOBJ)
	outGLB := filepath.Join(dir, "out", "pile.glb")

	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"settle",
		"-ground", ground,
		"-prop", propA + "," + propB,
		"-weights", "2,1",
		"-count", "12",
		"-drop-height", "1.2",
		"-spread", "1.5",
		"-include-ground",
		"-seed", "7",
		"-o", outGLB,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("settle exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc clitintmask.SettleResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.File != outGLB || doc.Bytes == 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Meshes != 3 {
		t.Fatalf("expected 3 shared meshes (ground + 2 props), got %d", doc.Meshes)
	}
	if doc.Stats.GroundTris == 0 {
		t.Fatalf("expected non-zero ground triangles in stats: %+v", doc.Stats)
	}
	if _, err := os.Stat(outGLB); err != nil {
		t.Fatalf("output GLB missing: %v", err)
	}

	loaded, ds, _, err := clibakemaps.LoadBakeInput(outGLB)
	if err != nil {
		t.Fatalf("reload exported GLB: %v", err)
	}
	if loaded == nil || loaded.Built == nil || len(loaded.Built.Drawables) < 13 {
		t.Fatalf("unexpected reloaded GLB: drawables=%d diags=%v", len(loaded.Built.Drawables), ds)
	}
}

func TestSettleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	prop := clitest3.WriteTestOBJ(t, dir, "crate.obj", clitest3.InternalTestCrateOBJ)

	cases := [][]string{
		{"settle"},                // missing -prop
		{"settle", prop},          // unexpected positional arg
		{"settle", "-prop", prop}, // missing -o
		{"settle", "-prop", prop, "-o", filepath.Join(dir, "x.obj")},                    // wrong ext
		{"settle", "-prop", prop, "-points-only", "-count", "0"},                        // count <= 0
		{"settle", "-prop", prop, "-points-only", "-steps", "0"},                        // steps <= 0
		{"settle", "-prop", prop, "-points-only", "-scale-range", "2,1"},                // min > max
		{"settle", "-prop", prop, "-points-only", "-bounciness", "1.5"},                 // restitution > 1
		{"settle", "-prop", prop, "-weights", "1,2", "-o", filepath.Join(dir, "x.glb")}, // weight mismatch
		{"settle", "-prop", prop, "-points-only", "-drop-height", "-1"},                 // negative drop-height
		{"settle", "-prop", prop, "-points-only", "-spread", "-0.5"},                    // negative spread
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, errBuf.String())
		}
	}
}
