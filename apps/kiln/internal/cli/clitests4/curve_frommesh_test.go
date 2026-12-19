package clitests4

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
)

// writeGridOBJ writes an n x n quad grid of unit cells on the XZ plane.
func writeGridOBJ(t *testing.T, path string, n int) {
	t.Helper()
	var b strings.Builder
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			fmt.Fprintf(&b, "v %d 0 %d\n", x, z)
		}
	}
	id := func(x, z int) int { return z*(n+1) + x + 1 }
	for z := range n {
		for x := range n {
			fmt.Fprintf(&b, "f %d %d %d %d\n", id(x, z), id(x, z+1), id(x+1, z+1), id(x+1, z))
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runCurveFromMeshCLI(t *testing.T, args ...string) (int, clidraw.CurveFromMeshResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run(append([]string{"curve"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc clidraw.CurveFromMeshResult
	if code == clicore.ExitOK {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
	}
	return code, doc, errBuf.String() + out.String()
}

func TestCurveFromMeshGridBoundary(t *testing.T) {
	dir := t.TempDir()
	grid := filepath.Join(dir, "grid.obj")
	writeGridOBJ(t, grid, 3)
	curves := filepath.Join(dir, "curves")

	var glbs [][]byte
	for i := range 2 {
		out := filepath.Join(dir, fmt.Sprintf("rim%d.glb", i))
		code, doc, msg := runCurveFromMeshCLI(t, "-from-mesh", grid, "-radius", "0.05", "-save-curves", curves, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("curve -from-mesh exited %d: %s", code, msg)
		}
		fm := doc.FromMesh
		if fm.Selected != 12 || fm.Closed != 1 || fm.Open != 0 || fm.Junctions != 0 || len(fm.Paths) != 1 {
			t.Fatalf("grid boundary report = %+v, want 12 edges in one closed loop", fm)
		}
		if doc.Stats.Spline != "polyline" || !doc.Stats.Closed || doc.Stats.ArcLength != 12 {
			t.Fatalf("stats = %+v, want a closed 12 m polyline", doc.Stats)
		}
		if len(doc.Curves) != 1 || filepath.Base(doc.Curves[0]) != "grid_path0.curve.yaml" {
			t.Fatalf("saved curves = %v", doc.Curves)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		glbs = append(glbs, data)
	}
	if !bytes.Equal(glbs[0], glbs[1]) {
		t.Fatal("curve -from-mesh output differs between runs")
	}

	// The saved YAML sweeps back into the same loop.
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{"curve", filepath.Join(curves, "grid_path0.curve.yaml"), "-o", filepath.Join(dir, "again.glb"), "-json"}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("curve on saved yaml exited %d: %s %s", code, errBuf.String(), out.String())
	}
	var again clidraw.CurveResult
	if err := json.Unmarshal(out.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.Stats.ControlPoints != 12 || !again.Stats.Closed || again.Stats.ArcLength != 12 {
		t.Fatalf("saved curve stats = %+v", again.Stats)
	}
}

func TestCurveFromMeshUsageErrors(t *testing.T) {
	dir := t.TempDir()
	grid := filepath.Join(dir, "grid.obj")
	writeGridOBJ(t, grid, 1)
	out := filepath.Join(dir, "x.glb")
	for _, args := range [][]string{
		{"-from-mesh", grid, "-points", "0,0,0;1,0,0", "-o", out},
		{"-from-mesh", grid, "-closed", "-o", out},
		{"-from-mesh", grid, "-from-mesh-edges", "all", "-o", out},
		{"-from-mesh", grid, "-from-mesh-angle", "45", "-o", out},
		{"-points", "0,0,0;1,0,0", "-save-curves", dir, "-o", out},
	} {
		if code, _, _ := runCurveFromMeshCLI(t, args...); code != clicore.ExitUsage {
			t.Errorf("curve %v exited %d, want usage error", args, code)
		}
	}
}
