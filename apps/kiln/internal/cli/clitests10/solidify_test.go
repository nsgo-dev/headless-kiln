package clitests10

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestSolidifyCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plane.glb")
	outPath := filepath.Join(dir, "plane-solid.glb")
	outPath2 := filepath.Join(dir, "plane-solid-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "plane", clitest1.MakeCLIFlatQuad(), math3d.TransformIdentity())

	// 1. JSON run with explicit -thickness and -offset.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"solidify", inPath, "-thickness", "0.1", "-offset", "-1.0", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln solidify exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.SolidifyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "solidify" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.VerticesBefore != 4 || doc.TrianglesBefore != 2 {
		t.Fatalf("before = (%d, %d), want (4, 2)", doc.VerticesBefore, doc.TrianglesBefore)
	}
	if doc.BoundaryEdges != 4 || doc.RimQuads != 4 || doc.TrianglesAfter != 12 {
		t.Fatalf("unexpected solidify counts: %+v", doc.SolidifyReport)
	}
	if math.Abs(doc.Thickness-0.1) > 1e-6 || math.Abs(doc.Offset-(-1.0)) > 1e-6 {
		t.Fatalf("thickness=%v offset=%v, want 0.1 and -1.0", doc.Thickness, doc.Offset)
	}
	if math.Abs(doc.Bounds.Min[1]-(-0.1)) > 1e-4 || math.Abs(doc.Bounds.Max[1]-0.0) > 1e-4 {
		t.Fatalf("y bounds = [%v, %v], want [-0.1, 0.0]", doc.Bounds.Min[1], doc.Bounds.Max[1])
	}

	// Reload output GLB to verify round-trip fidelity.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload solidified GLB failed: err=%v ds=%v", err, ds)
	}

	// 2. Text run and byte determinism.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"solidify", inPath, "-thickness", "0.1", "-offset", "-1.0", "-o", outPath2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "rim-quads 4") {
		t.Fatalf("expected text summary with rim-quads 4, got:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("solidify GLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// 3. -only-rim flag via CLI.
	onlyRimPath := filepath.Join(dir, "plane-rim.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"solidify", inPath, "-thickness", "0.1", "-only-rim", "-o", onlyRimPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("only-rim exit=%d stderr=%s", code, stderr.String())
	}
	var rimDoc clitexpack.SolidifyResult
	if err := json.Unmarshal(stdout.Bytes(), &rimDoc); err != nil {
		t.Fatalf("unmarshal only-rim json: %v", err)
	}
	if rimDoc.TrianglesAfter != 8 || rimDoc.RimQuads != 4 {
		t.Fatalf("only-rim counts = (tris %d, rimQuads %d), want (8, 4)", rimDoc.TrianglesAfter, rimDoc.RimQuads)
	}
	if strings.Contains(stdout.String(), `"mode"`) {
		t.Fatalf("simple-mode JSON reports a mode: %s", stdout.String())
	}

	// 4. -mode complex on the open plane gives the same closed slab.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"solidify", inPath, "-thickness", "0.1", "-mode", "complex", "-o", filepath.Join(dir, "plane-complex.glb"), "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("complex exit=%d stderr=%s", code, stderr.String())
	}
	var cDoc clitexpack.SolidifyResult
	if err := json.Unmarshal(stdout.Bytes(), &cDoc); err != nil {
		t.Fatalf("unmarshal complex json: %v", err)
	}
	if cDoc.Mode != "complex" || cDoc.TrianglesAfter != 12 || cDoc.RimQuads != 4 || math.Abs(cDoc.Bounds.Min[1]-(-0.1)) > 1e-4 {
		t.Fatalf("complex report = %+v", cDoc.SolidifyReport)
	}
}

func TestSolidifyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plane.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "plane", clitest1.MakeCLIFlatQuad(), math3d.TransformIdentity())

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing input argument",
			args:     []string{"solidify", "-o", outPath},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "zero thickness",
			args:     []string{"solidify", inPath, "-thickness", "0", "-o", outPath},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "negative thickness",
			args:     []string{"solidify", inPath, "-thickness", "-0.05", "-o", outPath},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "offset out of range high",
			args:     []string{"solidify", inPath, "-offset", "1.5", "-o", outPath, "-json"},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "unknown mode",
			args:     []string{"solidify", inPath, "-mode", "fancy", "-o", outPath},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "offset out of range low",
			args:     []string{"solidify", inPath, "-offset", "-1.5", "-o", outPath},
			wantCode: clicore.ExitUsage,
		},
		{
			name:     "missing input file",
			args:     []string{"solidify", filepath.Join(dir, "does-not-exist.glb"), "-o", outPath, "-json"},
			wantCode: clicore.ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("args=%v exit=%d, want %d (stderr=%s stdout=%s)", tc.args, code, tc.wantCode, stderr.String(), stdout.String())
			}
			// Verify -json always writes a valid JSON error envelope.
			for _, arg := range tc.args {
				if arg == "-json" {
					var env clicore.JSONResult
					if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
						t.Fatalf("expected valid JSON error envelope: %v\n%s", err, stdout.String())
					}
					if env.OK || env.Command != "solidify" || env.Error == "" {
						t.Fatalf("unexpected error envelope: %+v", env)
					}
				}
			}
		})
	}
}
