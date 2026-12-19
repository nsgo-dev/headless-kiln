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

func TestCurveDeformCLIArrayFitAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	// First generate a 1m modular rectangular rail segment via existing kiln curve.
	segGLB := filepath.Join(dir, "rail_segment.glb")
	{
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"curve",
			"-points", "0,0,0;0,0,1",
			"-spline", "polyline",
			"-profile", "rect",
			"-width", "0.2",
			"-height", "0.4",
			"-segments", "4",
			"-o", segGLB,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("build rail segment failed (%d): %s", code, errBuf.String())
		}
	}

	outA := filepath.Join(dir, "curved_rail_a.glb")
	outB := filepath.Join(dir, "curved_rail_b.glb")

	runDeform := func(outPath string) clidraw.CurveResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"curve",
			"-points", "0,0,0;3,0.2,3;6,0,2;9,0,5",
			"-spline", "catmull-rom",
			"-segments", "12",
			"-deform", segGLB,
			"-deform-axis", "z",
			"-array-fit-curve",
			"-stretch-to-fit",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("curve -deform exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clidraw.CurveResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := runDeform(outA)
	resB := runDeform(outB)
	if !resA.OK || resA.DeformStats == nil {
		t.Fatalf("unexpected deform result: %+v", resA)
	}
	if *resA.DeformStats != *resB.DeformStats {
		t.Fatalf("non-deterministic deform stats: %+v vs %+v", *resA.DeformStats, *resB.DeformStats)
	}
	if resA.DeformStats.ArrayCount < 8 || !resA.DeformStats.StretchToFit || !resA.DeformStats.HasTangents {
		t.Fatalf("unexpected deform stats: %+v", *resA.DeformStats)
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("deformed GLB outputs are not byte-identical")
	}
}

func TestCurveDeformCLIRigidInstancesAndErrors(t *testing.T) {
	dir := t.TempDir()
	postGLB := filepath.Join(dir, "post.glb")
	{
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"curve",
			"-points", "0,0,0;0,0,0.2",
			"-spline", "polyline",
			"-profile", "circle",
			"-radius", "0.08",
			"-o", postGLB,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("build post failed (%d): %s", code, errBuf.String())
		}
	}

	outRigid := filepath.Join(dir, "posts_rigid.glb")
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"curve",
		"-points", "0,0,0;2,0,2;4,0,0",
		"-deform", postGLB,
		"-array-count", "5",
		"-array-gap", "0.5",
		"-rigid-instances",
		"-o", outRigid,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("rigid instances failed (%d): stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc clidraw.CurveResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.DeformStats == nil || !doc.DeformStats.RigidInstances || doc.DeformStats.ArrayCount != 5 {
		t.Fatalf("unexpected rigid result: %+v", doc)
	}

	// Usage error cases for deform flags.
	badCases := [][]string{
		{"curve", "-points", "0,0,0;1,0,0", "-array-fit-curve", "-o", filepath.Join(dir, "e1.glb")},
		{"curve", "-points", "0,0,0;1,0,0", "-rigid-instances", "-o", filepath.Join(dir, "e2.glb")},
		{"curve", "-points", "0,0,0;1,0,0", "-deform", postGLB, "-deform-axis", "w", "-o", filepath.Join(dir, "e3.glb")},
		{"curve", "-points", "0,0,0;1,0,0", "-deform", postGLB, "-array-count", "-2", "-o", filepath.Join(dir, "e4.glb")},
	}
	for _, args := range badCases {
		var o, e bytes.Buffer
		c := cliassetgraph.Run(args, bytes.NewReader(nil), &o, &e)
		if c != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, c, e.String())
		}
	}
}
