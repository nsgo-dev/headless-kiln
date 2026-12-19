package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestLatticeCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-lattice.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)
	pointsFile := filepath.Join(dir, "points.json")
	if err := os.WriteFile(pointsFile, []byte(`[{"i":0,"j":0,"k":0,"offset":[-0.2,0,0]}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-res", "2,2,2", "-interp", "linear", "-points", "1,1,1:0.5,0.5,0.5", "-points-file", pointsFile, "-json", "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lattice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.LatticeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.File != outPath || doc.DisplacedPoints != 2 || doc.ControlPoints != 8 || doc.VerticesMoved == 0 || doc.Interp != "linear" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestLatticeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"lattice"},
		{"lattice", inPath, inPath},
		{"lattice", inPath, "-res", "2,2", "-o", outPath},
		{"lattice", inPath, "-res", "2,2,0", "-o", outPath},
		{"lattice", inPath, "-interp", "cubic", "-o", outPath},
		{"lattice", inPath, "-preset", "melt", "-o", outPath},
		{"lattice", inPath, "-preset", "bulge", "-o", outPath},
		{"lattice", inPath, "-axis", "w", "-o", outPath},
		{"lattice", inPath, "-strength", "NaN", "-o", outPath},
		{"lattice", inPath, "-points", "0,0,0:1", "-o", outPath},
		{"lattice", inPath, "-points", "2,0,0:1,0,0", "-o", outPath},
		{"lattice", inPath, "-points-file", filepath.Join(dir, "missing.json"), "-o", outPath},
		{"lattice", inPath, "-o", filepath.Join(dir, "out.txt")},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
