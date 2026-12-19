package clitests7

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestMeshRepairOpenBox closes a block missing its top: STEP refuses it until -repair fills the hole, after which the STL passes the FDM print check.
func TestMeshRepairOpenBox(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open.stl")
	clitest4.WriteBlockSTL(t, open, 1)
	if code, stdout, _ := clitest1.RunCapture(t, "mesh", open, "-o", filepath.Join(dir, "open.step"), "-json"); code == clicore.ExitOK || !strings.Contains(stdout, diag.CodeExportNotSolid) {
		t.Fatalf("open box to STEP: exit %d, want %s\n%s", code, diag.CodeExportNotSolid, stdout)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "mesh", open, "-repair", "-o", filepath.Join(dir, "fixed.step"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mesh -repair to STEP: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res climesh.MeshResult
	clitest1.DecodeOne(t, stdout, &res)
	if r := res.Repair; r == nil || r.HolesFilled != 1 || r.FillTriangles != 2 || r.BoundaryEdges != 0 {
		t.Fatalf("repair report %+v, want one hole closed with two triangles", res.Repair)
	}
	fixed := filepath.Join(dir, "fixed.stl")
	if code, stdout, stderr := clitest1.RunCapture(t, "mesh", open, "-repair", "-o", fixed, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -repair to STL: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", "-print", "fdm", fixed, "-json"); code != clicore.ExitOK {
		t.Fatalf("check -print fdm on the repaired box: exit %d\n%s\n%s", code, stdout, stderr)
	}
}

// TestCADMeshPartSubtract drills an STL block in a CAD file: the result is watertight with the block's volume less the hole's.
func TestCADMeshPartSubtract(t *testing.T) {
	dir := t.TempDir()
	clitest4.WriteBlockSTL(t, filepath.Join(dir, "block.stl"))
	clitest4.WriteBlockSTL(t, filepath.Join(dir, "open.stl"), 1)
	src := `version: 1
units: mm
parts:
  - name: block
    primitive: mesh
    file: %s
    repair: %v
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 4, height: 30, move: [10, 5, -10]}
`
	for _, tc := range []struct {
		file   string
		repair bool
		ok     bool
	}{{"block.stl", false, true}, {"open.stl", false, false}, {"open.stl", true, true}} {
		cadPath := filepath.Join(dir, "drilled.cad.yaml")
		if err := os.WriteFile(cadPath, fmt.Appendf(nil, src, tc.file, tc.repair), 0o644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "cad", cadPath, "-o", filepath.Join(dir, "drilled.stl"), "-json")
		if !tc.ok {
			if code == clicore.ExitOK || !strings.Contains(stdout, diag.CodeCADNonManifold) || !strings.Contains(stdout, "repair: true") {
				t.Errorf("%s without repair: exit %d, want %s suggesting repair\n%s", tc.file, code, diag.CodeCADNonManifold, stdout)
			}
			continue
		}
		if code != clicore.ExitOK {
			t.Fatalf("%s repair=%v: exit %d\n%s\n%s", tc.file, tc.repair, code, stdout, stderr)
		}
		var res clicore.CadResult
		clitest1.DecodeOne(t, stdout, &res)
		hole := 0.5 * 32 * 16 * math.Sin(2*math.Pi/32) * 10
		want := (20*20*10 - hole) * 1e-9
		if !res.Watertight || math.Abs(res.Volume-want) > 1e-10 {
			t.Errorf("%s repair=%v: watertight %v volume %g m^3, want %g", tc.file, tc.repair, res.Watertight, res.Volume, want)
		}
	}
}
