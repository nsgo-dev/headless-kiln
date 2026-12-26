package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	if err := os.WriteFile(pointsFile, []byte(`[{"i":0,"j":0,"k":0,"delta":[-0.2,0,0]}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-resolution", "2,2,2", "-interp", "linear", "-points", "1,1,1:0.5,0.5,0.5", "-points-file", pointsFile, "-json", "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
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
	bothKeys := filepath.Join(dir, "both.json")
	grid := filepath.Join(dir, "bend.lattice.yaml")
	badGrid := filepath.Join(dir, "bad.lattice.yaml")
	for path, body := range map[string]string{
		bothKeys: `[{"i":0,"j":0,"k":0,"delta":[1,0,0],"offset":[1,0,0]}]`,
		grid:     "dims: [2, 2, 2]\n",
		badGrid:  "dims: [1, 2, 2]\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cases := [][]string{
		{"lattice"},
		{"lattice", inPath, inPath},
		{"lattice", inPath, "-resolution", "2,2", "-o", outPath},
		{"lattice", inPath, "-resolution", "2,2,0", "-o", outPath},
		{"lattice", inPath, "-interp", "cubic", "-o", outPath},
		{"lattice", inPath, "-preset", "melt", "-o", outPath},
		{"lattice", inPath, "-preset", "bulge", "-o", outPath},
		{"lattice", inPath, "-axis", "w", "-o", outPath},
		{"lattice", inPath, "-strength", "NaN", "-o", outPath},
		{"lattice", inPath, "-points", "0,0,0:1", "-o", outPath},
		{"lattice", inPath, "-points", "2,0,0:1,0,0", "-o", outPath},
		{"lattice", inPath, "-o", filepath.Join(dir, "out.txt")},
		{"lattice", inPath, "-interp", "smoothstep", "-o", outPath},
		{"lattice", inPath, "-top-scale-x", "0", "-o", outPath},
		{"lattice", inPath, "-top-scale-z", "-1", "-o", outPath},
		{"lattice", inPath, "-bottom-scale-x", "0", "-o", outPath},
		{"lattice", inPath, "-bottom-scale-z", "-0.5", "-o", outPath},
		{"lattice", inPath, "-front-scale-y", "0", "-o", outPath},
		{"lattice", inPath, "-back-scale-y", "-2", "-o", outPath},
		{"lattice", inPath, "-top-shift-x", "NaN", "-o", outPath},
		{"lattice", inPath, "-top-shift-z", "Inf", "-o", outPath},
		{"lattice", inPath, "-points-file", bothKeys, "-o", outPath},
		{"lattice", inPath, "-lattice", badGrid, "-o", outPath},
		{"lattice", inPath, "-lattice", grid, "-resolution", "3,3,3", "-o", outPath},
		{"lattice", inPath, "-lattice", grid, "-preset", "twist", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
	for flag, file := range map[string]string{"-points-file": "missing.json", "-lattice": "missing.lattice.yaml"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"lattice", inPath, flag, filepath.Join(dir, file), "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), flag) {
			t.Errorf("missing %s file: got exit %d, want ExitFailed; stderr=%s", flag, code, stderr.String())
		}
	}
}

func TestLatticeCLICage(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)

	outPath := filepath.Join(dir, "cube-lean.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-preset", "cartoon-lean", "-top-scale-x", "1.1", "-strength", "0.8", "-interp", "smooth", "-json", "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lattice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.LatticeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Preset != "cartoon-lean" || doc.Interp != "smooth" || doc.Strength != 0.8 || doc.Cage == nil || doc.Cage.TopScaleX != 1.1 || doc.Axis != "" || doc.VerticesMoved == 0 || doc.MaxDisplacement <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Cage flags alone deform without a preset; the default lattice reports no cage.
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-top-scale-x", "2", "-strength", "1", "-interp", "linear", "-json", "-o", filepath.Join(dir, "cube-top.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lattice exit %d, stderr=%s", code, stderr.String())
	}
	doc = climatops.LatticeResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Preset != "none" || doc.Cage == nil || doc.VerticesMoved == 0 || doc.BoundsMax[0]-doc.BoundsMin[0] <= 1.5 {
		t.Fatalf("cage flags: %+v", doc)
	}
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-preset", "none", "-json", "-o", filepath.Join(dir, "cube-id.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lattice exit %d, stderr=%s", code, stderr.String())
	}
	if bytes.Contains(stdout.Bytes(), []byte(`"cage"`)) {
		t.Fatalf("default lattice reports a cage: %s", stdout.String())
	}
}

// TestLatticeCLIFile bends a cube with a *.lattice.yaml grid: the bernstein grid moves the corner under its displaced control point by exactly that point's delta.
func TestLatticeCLIFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-bent.glb")
	clitest2.MsphWriteTestCubeGLB(t, inPath)
	grid := filepath.Join(dir, "bend.lattice.yaml")
	if err := os.WriteFile(grid, []byte("dims: [2, 2, 2]\noffsets:\n  - {i: 0, j: 0, k: 0, delta: [-0.2, 0, 0]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"lattice", inPath, "-lattice", grid, "-json", "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("lattice -lattice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.LatticeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.File != outPath || doc.Interp != "bernstein" || doc.ControlPoints != 8 || doc.DisplacedPoints != 1 || doc.VerticesMoved == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if d := doc.MaxDisplacement - 0.2; d < -1e-5 || d > 1e-5 {
		t.Fatalf("max displacement %v, want 0.2", doc.MaxDisplacement)
	}
	if doc.BoundsMin[0] > doc.LatticeMin[0]-0.19 {
		t.Fatalf("bounds min x %v, want the corner pulled 0.2 past %v", doc.BoundsMin[0], doc.LatticeMin[0])
	}
}
