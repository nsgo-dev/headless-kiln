package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestDeformCLIGLBRoundTripAllOps(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "beam", clitest1.MakeCLIDeformBeam(0.4, 2.0, 12), math3d.TransformIdentity())

	ops := []struct {
		name string
		args []string
	}{
		{"bend", []string{"-op", "bend", "-axis", "y", "-angle", "90"}},
		{"taper", []string{"-op", "taper", "-axis", "y", "-factor", "0.5"}},
		{"twist", []string{"-op", "twist", "-axis", "y", "-angle", "90"}},
		{"inflate", []string{"-op", "inflate", "-factor", "0.15"}},
		{"spherify", []string{"-op", "spherify", "-factor", "1.0"}},
		{"wave", []string{"-op", "wave", "-axis", "y", "-amplitude", "0.15", "-frequency", "1.0", "-phase", "0.25"}},
		{"noise", []string{"-op", "noise", "-amplitude", "0.12", "-frequency", "2.0", "-seed", "7"}},
	}

	for _, tc := range ops {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, "beam-"+tc.name+".glb")
			argv := append([]string{"deform", inPath}, tc.args...)
			argv = append(argv, "-o", outPath, "-json")

			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(argv, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln deform %s exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc clidraw.DeformResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "deform" || doc.Op != tc.name {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Parts != 1 || doc.Vertices == 0 || doc.Triangles == 0 {
				t.Fatalf("unexpected mesh counts: %+v", doc.SimpleDeformReport)
			}
			if doc.MaxDisplacement <= 1e-4 || doc.MeanDisplacement <= 1e-5 {
				t.Fatalf("expected non-zero displacement for %s, got max=%v mean=%v", tc.name, doc.MaxDisplacement, doc.MeanDisplacement)
			}
			if doc.Bytes == 0 {
				t.Fatalf("expected non-zero GLB bytes")
			}

			reloaded, ds, err := climesh.LoadMeshInput(outPath)
			if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("reload deformed GLB failed: err=%v ds=%v", err, ds)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB missing drawable parts")
			}
			mesh := reloaded.Built.Drawables[0].Parts[0].Mesh
			if len(mesh.UVs) != len(mesh.Positions) || len(mesh.Normals) != len(mesh.Positions) {
				t.Fatalf("reloaded GLB missing UVs or normals: pos=%d uv=%d nrm=%d", len(mesh.Positions), len(mesh.UVs), len(mesh.Normals))
			}
		})
	}
}

func TestDeformCLIKeepGroundedAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	outPath := filepath.Join(dir, "beam-grounded.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "beam", clitest1.MakeCLIDeformBeam(0.5, 2.0, 8), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"deform", inPath, "-op", "inflate", "-factor", "0.2", "-keep-grounded", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln deform exit=%d stderr=%s", code, stderr.String())
	}
	var doc clidraw.DeformResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.KeepGrounded {
		t.Fatalf("expected keepGrounded=true")
	}
	if math.Abs(doc.AfterBounds.Min[1]-doc.BeforeBounds.Min[1]) > 1e-4 {
		t.Fatalf("keep-grounded minY mismatch: before=%v after=%v", doc.BeforeBounds.Min[1], doc.AfterBounds.Min[1])
	}

	// Verify non-JSON text output mode.
	stdout.Reset()
	stderr.Reset()
	outText := filepath.Join(dir, "beam-bend.glb")
	code = cliassetgraph.Run([]string{"deform", inPath, "-op", "bend", "-limits", "0.25,0.75", "-o", outText}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln deform text exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "op=bend") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestDeformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "beam.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "beam", clitest1.MakeCLIDeformBeam(0.5, 1.0, 4), math3d.TransformIdentity())

	cases := [][]string{
		{"deform"},
		{"deform", inPath},
		{"deform", inPath, "-op", "bogus"},
		{"deform", inPath, "-op", "bend", "-axis", "q"},
		{"deform", inPath, "-op", "bend", "-limits", "0.8,0.2"},
		{"deform", inPath, "-op", "spherify", "-factor", "2.0"},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(argv, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", argv, code, clicore.ExitUsage, stderr.String())
		}
	}

	// Verify -json emits a valid failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"deform", inPath, "-op", "bogus", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var doc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json on error: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "deform" || doc.Error == "" {
		t.Fatalf("unexpected json error envelope: %+v", doc)
	}
}
