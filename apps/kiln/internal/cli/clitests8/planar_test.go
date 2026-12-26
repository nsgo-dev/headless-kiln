package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestPlanarCLIGridJSONRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	out1 := filepath.Join(dir, "grid-planar-1.glb")
	out2 := filepath.Join(dir, "grid-planar-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "grid", clitest2.MakeCLISubdivFlatGrid(4, 4), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"planar", inPath, "-angle", "5.0", "-delimit-uv", "-recalc-normals", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln planar exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PlanarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "planar" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.VerticesBefore != 25 || doc.VerticesAfter != 4 || doc.TrianglesBefore != 32 || doc.TrianglesAfter != 2 {
		t.Fatalf("unexpected planar report: %+v", doc.PlanarDecimateReport)
	}
	if doc.PlanarRegions != 1 || doc.RegionsSimplified != 1 || doc.RegionsSkipped != 0 || !doc.DelimitUV {
		t.Fatalf("unexpected region report: %+v", doc.PlanarDecimateReport)
	}

	reloaded, ds, err := climesh.LoadMeshInput(out1)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload planar GLB failed: err=%v ds=%v", err, ds)
	}

	// Second run: text mode + byte-identical GLB determinism check.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"planar", inPath, "-angle", "5.0", "-delimit-uv", "-recalc-normals", "-o", out2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tris 32->2") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestPlanarCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "grid", clitest2.MakeCLISubdivFlatGrid(2, 2), math3d.TransformIdentity())

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing args",
			args:     []string{"planar"},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "negative angle",
			args:     []string{"planar", inPath, "-angle", "-1", "-o", filepath.Join(dir, "out.glb")},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "angle over 180",
			args:     []string{"planar", inPath, "-angle", "181", "-o", filepath.Join(dir, "out.glb")},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "invalid collinear angle",
			args:     []string{"planar", inPath, "-collinear-angle", "-5", "-o", filepath.Join(dir, "out.glb")},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "missing input file",
			args:     []string{"planar", filepath.Join(dir, "does-not-exist.glb"), "-o", filepath.Join(dir, "out.glb"), "-json"},
			wantCode: clicore.ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit=%d, want %d (stderr=%s stdout=%s)", code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}

func TestDissolveCLILoopOnGrid(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "grid", clitest2.MakeCLISubdivFlatGrid(4, 4), math3d.TransformIdentity())
	seed := filepath.Join(dir, "seed.txt")
	if err := os.WriteFile(seed, []byte("# one edge of the middle row\n0.25 0 0.5  0.5 0 0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	out := filepath.Join(dir, "grid-dissolved.glb")
	if code := cliassetgraph.Run([]string{"dissolve", inPath, "-loops", seed, "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln dissolve exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.DissolveResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	// The middle row's four edges go, and its five vertices with them: the eight quads on either side merge in pairs.
	if !doc.OK || doc.Command != "dissolve" || doc.Loops != 1 || doc.DissolvedEdges != 4 || doc.DissolvedVertices != 5 || doc.VerticesAfter != 20 || doc.TrianglesAfter != 24 {
		t.Fatalf("unexpected dissolve report: %+v", doc.DissolveReport)
	}
	reloaded, ds, err := climesh.LoadMeshInput(out)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload dissolved GLB failed: err=%v ds=%v", err, ds)
	}

	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"dissolve", inPath, "-edges", seed, "-keep-verts", "-o", filepath.Join(dir, "edge.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK || !strings.Contains(stdout.String(), "dissolved-edges 1, dissolved-verts 0") {
		t.Fatalf("kiln dissolve -edges exit=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}

func TestDissolveCLIErrors(t *testing.T) {
	cases := [][]string{
		{"dissolve"},
		{"dissolve", "a.glb"},
		{"dissolve", "a.glb", "-vgroup", "Spine", "-o", "out.png"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args=%v: exit=%d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
	for _, flag := range []string{"-edges", "-verts"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"dissolve", "a.glb", flag, "missing.txt"}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), flag+": ") {
			t.Errorf("missing %s file: exit=%d, want %d (stderr=%s)", flag, code, clicore.ExitFailed, stderr.String())
		}
	}
}
