package clitests14

import (
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestDecimationReportsMissedTarget holds kiln lodgen, kiln mesh -decimate and -lods to reporting the ratio a decimation reached and to warning exactly when it is more than 10% past the ratio asked, which a tight -max-error forces here.
func TestDecimationReportsMissedTarget(t *testing.T) {
	dir := t.TempDir()
	barrel := filepath.Join(dir, "barrel.glb")
	run := func(t *testing.T, doc any, args ...string) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d\n%s", args, code, stderr)
		}
		if doc == nil {
			return
		}
		if err := json.Unmarshal([]byte(stdout), doc); err != nil {
			t.Fatalf("kiln %v: %v\n%s", args, err, stdout)
		}
	}
	run(t, nil, "gen", "mesh", "barrel", "-o", barrel)
	missed := func(ds []diag.Diagnostic) bool {
		return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeLODTargetMissed })
	}
	check := func(t *testing.T, args []string, ds []diag.Diagnostic, base, triangles, target int, reached float64, forced bool) {
		t.Helper()
		if want := float64(triangles) / float64(base); math.Abs(reached-want) > 1e-3 {
			t.Errorf("%v: ratioReached %g, want %g", args, reached, want)
		}
		want := float64(triangles) > 1.1*float64(target)
		if got := missed(ds); got != want {
			t.Errorf("%v: %d triangles of %d asked, lod-target-missed %v, want %v", args, triangles, target, got, want)
		}
		if forced && !want {
			t.Errorf("%v: reached %d of %d triangles, so the test no longer forces a miss", args, triangles, target)
		}
	}
	for _, tc := range []struct {
		ratio    string
		target   int
		maxError string
	}{{"0.5", 739, "0"}, {"0.1", 148, "0"}, {"0.1", 148, "0.00001"}} {
		forced := tc.maxError != "0"
		t.Run(tc.ratio+" within "+tc.maxError, func(t *testing.T) {
			args := []string{"lodgen", barrel, "-ratios", "1," + tc.ratio, "-max-error", tc.maxError, "-out-dir", filepath.Join(t.TempDir(), "lod"), "-json"}
			var lods cliuv.LodgenResult
			run(t, &lods, args...)
			lv := lods.Levels[1]
			if math.Abs(float64(lv.TargetTriangles-tc.target)) > 2 {
				t.Errorf("lodgen target %d, want %d", lv.TargetTriangles, tc.target)
			}
			check(t, args, lods.Diagnostics, lods.Levels[0].Triangles, lv.Triangles, lv.TargetTriangles, lv.RatioReached, forced)

			args = []string{"mesh", barrel, "-decimate", tc.ratio, "-max-error", tc.maxError, "-o", filepath.Join(t.TempDir(), "out.glb"), "-json"}
			var one climesh.MeshResult
			run(t, &one, args...)
			if one.Decimation == nil {
				t.Fatal("mesh -decimate reports no decimation")
			}
			if d := one.Decimation; d.SourceTriangles != one.BeforeTriangles || math.Abs(float64(d.TargetTriangles-tc.target)) > 2 {
				t.Errorf("mesh -decimate: decimation %+v of %d triangles, want a target near %d", *d, one.BeforeTriangles, tc.target)
			}
			check(t, args, one.Diagnostics, one.BeforeTriangles, one.AfterTriangles, one.Decimation.TargetTriangles, one.Decimation.RatioReached, forced)

			args = []string{"mesh", barrel, "-lods", "1," + tc.ratio, "-max-error", tc.maxError, "-o", filepath.Join(t.TempDir(), "chain"), "-json"}
			var chain climesh.MeshResult
			run(t, &chain, args...)
			check(t, args, chain.Diagnostics, chain.LODs[0].Triangles, chain.LODs[1].Triangles, tc.target, chain.LODs[1].RatioReached, forced)
		})
	}
}
