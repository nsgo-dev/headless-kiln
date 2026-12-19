package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
)

func TestCurveCLINURBSTaperCurve(t *testing.T) {
	dir := t.TempDir()
	run := func(out string) clidraw.CurveResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"curve",
			"-points", "0,0,0;1,1.5,0;2.5,1.8,0.6;4,0.4,0",
			"-spline", "nurbs",
			"-order", "3",
			"-endpoint",
			"-taper-curve", "0,0.3;0.25,1.2;1,0",
			"-radius", "0.2",
			"-uv-scale", "2",
			"-o", out,
			"-json",
		}, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("curve exited %d: %s %s", code, stderr.String(), stdout.String())
		}
		var doc clidraw.CurveResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, stdout.String())
		}
		return doc
	}
	a := run(filepath.Join(dir, "horn_a.glb"))
	b := run(filepath.Join(dir, "horn_b.glb"))
	if a.Stats != b.Stats || a.Stats.Spline != "nurbs" || a.Stats.Order != 3 {
		t.Fatalf("stats %+v vs %+v", a.Stats, b.Stats)
	}
	// Order 3 over 4 points has 2 knot spans of the default 16 segments.
	if a.Stats.SamplePoints != 2*16+1 {
		t.Fatalf("sample points = %d, want 33", a.Stats.SamplePoints)
	}
	ga, err := os.ReadFile(a.File)
	if err != nil {
		t.Fatal(err)
	}
	gb, err := os.ReadFile(b.File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ga, gb) {
		t.Fatal("GLB bytes differ between runs")
	}
}

func TestCurveCLINURBSUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "c.glb")
	for _, args := range [][]string{
		{"curve", "-points", "0,0,0;1,0,0", "-taper-curve", "0,1;nope", "-o", out},
		{"curve", "-points", "0,0,0;1,0,0", "-taper-curve", "0,1", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want usage %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"curve", "-points", "0,0,0;1,0,0;2,1,0", "-order", "3", "-o", out}, bytes.NewReader(nil), &stdout, &stderr); code == clicore.ExitOK {
		t.Error("-order without -spline nurbs should fail")
	}
}
