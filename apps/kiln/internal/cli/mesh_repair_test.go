package cli

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// writeBlockSTL writes a 20 x 20 x 10 mm block standing on Z = 0 as an ASCII STL, leaving out the faces in skip (0 bottom, 1 top, then the four sides).
func writeBlockSTL(t *testing.T, path string, skip ...int) {
	t.Helper()
	corner := func(i int) [3]float64 {
		return [3]float64{20 * float64(i&1), 20 * float64(i>>1&1), 10 * float64(i>>2&1)}
	}
	faces := [6][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	var b strings.Builder
	b.WriteString("solid block\n")
	for fi, f := range faces {
		if containsInt(skip, fi) {
			continue
		}
		for _, tri := range [][3]int{{f[0], f[1], f[2]}, {f[0], f[2], f[3]}} {
			b.WriteString(" facet normal 0 0 0\n  outer loop\n")
			for _, c := range tri {
				p := corner(c)
				fmt.Fprintf(&b, "   vertex %g %g %g\n", p[0], p[1], p[2])
			}
			b.WriteString("  endloop\n endfacet\n")
		}
	}
	b.WriteString("endsolid block\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// TestMeshRepairOpenBox closes a block missing its top: STEP refuses it until -repair fills the hole, after which the STL passes the FDM print check.
func TestMeshRepairOpenBox(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open.stl")
	writeBlockSTL(t, open, 1)
	if code, stdout, _ := runCapture(t, "mesh", open, "-o", filepath.Join(dir, "open.step"), "-json"); code == ExitOK || !strings.Contains(stdout, diag.CodeExportNotSolid) {
		t.Fatalf("open box to STEP: exit %d, want %s\n%s", code, diag.CodeExportNotSolid, stdout)
	}
	code, stdout, stderr := runCapture(t, "mesh", open, "-repair", "-o", filepath.Join(dir, "fixed.step"), "-json")
	if code != ExitOK {
		t.Fatalf("mesh -repair to STEP: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res meshResult
	decodeOne(t, stdout, &res)
	if r := res.Repair; r == nil || r.HolesFilled != 1 || r.FillTriangles != 2 || r.BoundaryEdges != 0 {
		t.Fatalf("repair report %+v, want one hole closed with two triangles", res.Repair)
	}
	fixed := filepath.Join(dir, "fixed.stl")
	if code, stdout, stderr := runCapture(t, "mesh", open, "-repair", "-o", fixed, "-json"); code != ExitOK {
		t.Fatalf("mesh -repair to STL: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if code, stdout, stderr := runCapture(t, "check", "-print", "fdm", fixed, "-json"); code != ExitOK {
		t.Fatalf("check -print fdm on the repaired box: exit %d\n%s\n%s", code, stdout, stderr)
	}
}

// TestCADMeshPartSubtract drills an STL block in a CAD file: the result is watertight with the block's volume less the hole's.
func TestCADMeshPartSubtract(t *testing.T) {
	dir := t.TempDir()
	writeBlockSTL(t, filepath.Join(dir, "block.stl"))
	writeBlockSTL(t, filepath.Join(dir, "open.stl"), 1)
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
		code, stdout, stderr := runCapture(t, "cad", cadPath, "-o", filepath.Join(dir, "drilled.stl"), "-json")
		if !tc.ok {
			if code == ExitOK || !strings.Contains(stdout, diag.CodeCADNonManifold) || !strings.Contains(stdout, "repair: true") {
				t.Errorf("%s without repair: exit %d, want %s suggesting repair\n%s", tc.file, code, diag.CodeCADNonManifold, stdout)
			}
			continue
		}
		if code != ExitOK {
			t.Fatalf("%s repair=%v: exit %d\n%s\n%s", tc.file, tc.repair, code, stdout, stderr)
		}
		var res cadResult
		decodeOne(t, stdout, &res)
		hole := 0.5 * 32 * 16 * math.Sin(2*math.Pi/32) * 10
		want := (20*20*10 - hole) * 1e-9
		if !res.Watertight || math.Abs(res.Volume-want) > 1e-10 {
			t.Errorf("%s repair=%v: watertight %v volume %g m^3, want %g", tc.file, tc.repair, res.Watertight, res.Volume, want)
		}
	}
}
