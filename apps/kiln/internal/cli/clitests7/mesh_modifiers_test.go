package clitests7

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestMeshModifiersCLI(t *testing.T) {
	dir := t.TempDir()
	quad := filepath.Join(dir, "quad.obj")
	clitest2.WriteOpenQuadOBJ(t, quad, 0)
	cube := filepath.Join(dir, "cube.obj")
	clitest2.WriteSharedCubeOBJ(t, cube)
	openSTL := filepath.Join(dir, "open.stl")
	clitest4.WriteBlockSTL(t, openSTL, 1)

	t.Run("weld", func(t *testing.T) {
		out := filepath.Join(dir, "welded.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", openSTL, "-weld", "0.001", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -weld: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		// Open box has 5 faces = 10 tris, 30 unshared STL vertices -> welded to 8 vertices, still 10 tris (no hole fill).
		if res.AfterTriangles != 10 || res.AfterVertices != 8 {
			t.Fatalf("mesh -weld: got tris=%d verts=%d, want 10 tris and 8 verts", res.AfterTriangles, res.AfterVertices)
		}
	})

	t.Run("edge-split", func(t *testing.T) {
		out := filepath.Join(dir, "split.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-edge-split", "30", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -edge-split: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.AfterTriangles != 12 || res.AfterVertices != 24 {
			t.Fatalf("mesh -edge-split 30: got tris=%d verts=%d, want 12 tris and 24 verts", res.AfterTriangles, res.AfterVertices)
		}
	})

	t.Run("weighted-normal", func(t *testing.T) {
		for _, mode := range []string{"area", "angle", "area-angle"} {
			out := filepath.Join(dir, "wn-"+mode+".glb")
			code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-weighted-normal", "-weighted-normal-mode", mode, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("mesh -weighted-normal %s: exit %d\n%s\n%s", mode, code, stdout, stderr)
			}
			var res climesh.MeshResult
			clitest1.DecodeOne(t, stdout, &res)
			if res.AfterTriangles != 12 {
				t.Fatalf("mesh -weighted-normal %s: got tris=%d, want 12", mode, res.AfterTriangles)
			}
		}
	})

	t.Run("solidify", func(t *testing.T) {
		out := filepath.Join(dir, "solid.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", quad, "-solidify", "0.2", "-solidify-offset", "0", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -solidify: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.AfterTriangles != 12 {
			t.Fatalf("mesh -solidify: got tris=%d, want 12", res.AfterTriangles)
		}
		if res.Bounds == nil || math.Abs(res.Bounds.Min[1]+0.1) > 1e-3 || math.Abs(res.Bounds.Max[1]-0.1) > 1e-3 {
			t.Fatalf("mesh -solidify offset 0 bounds = %+v, want Y in [-0.1, 0.1]", res.Bounds)
		}
	})

	t.Run("array-linear", func(t *testing.T) {
		out := filepath.Join(dir, "array-lin.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-array", "3", "-array-offset", "2,0,0", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -array linear: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.AfterTriangles != 36 {
			t.Fatalf("mesh -array 3: got tris=%d, want 36", res.AfterTriangles)
		}
		if res.Bounds == nil || math.Abs(res.Bounds.Max[0]-4.5) > 1e-3 {
			t.Fatalf("mesh -array linear bounds = %+v, want maxX ~ 4.5", res.Bounds)
		}
	})

	t.Run("array-radial", func(t *testing.T) {
		out := filepath.Join(dir, "array-rad.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", quad, "-array", "4", "-array-radial", "y:90", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -array radial: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.AfterTriangles != 8 {
			t.Fatalf("mesh -array radial 4: got tris=%d, want 8", res.AfterTriangles)
		}
	})

	t.Run("displace", func(t *testing.T) {
		for _, spec := range []string{"fbm:0.05:2", "voronoi:0.05", "wave:0.05:1.5"} {
			out := filepath.Join(dir, "disp.glb")
			code, stdout, stderr := clitest1.RunCapture(t, "mesh", quad, "-subdivide", "2", "-displace", spec, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("mesh -displace %s: exit %d\n%s\n%s", spec, code, stdout, stderr)
			}
			var res climesh.MeshResult
			clitest1.DecodeOne(t, stdout, &res)
			if res.Bounds == nil || res.Bounds.Max[1]-res.Bounds.Min[1] < 1e-4 {
				t.Fatalf("mesh -displace %s did not displace Y bounds: %+v", spec, res.Bounds)
			}
		}
	})

	t.Run("shrinkwrap", func(t *testing.T) {
		target := filepath.Join(dir, "target.obj")
		clitest2.WriteOpenQuadOBJ(t, target, 1.0)
		source := filepath.Join(dir, "source.obj")
		clitest2.WriteOpenQuadOBJ(t, source, 3.0)
		out := filepath.Join(dir, "wrapped.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", source, "-shrinkwrap", target, "-shrinkwrap-offset", "0.05", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -shrinkwrap: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.Bounds == nil || math.Abs(res.Bounds.Min[1]-1.05) > 1e-3 || math.Abs(res.Bounds.Max[1]-1.05) > 1e-3 {
			t.Fatalf("mesh -shrinkwrap bounds = %+v, want Y ~ 1.05", res.Bounds)
		}
	})

	t.Run("flag-validation", func(t *testing.T) {
		out := filepath.Join(dir, "err.glb")
		badCases := [][]string{
			{"mesh", cube, "-weighted-normal-mode", "bogus", "-o", out},
			{"mesh", cube, "-edge-split", "200", "-o", out},
			{"mesh", cube, "-weld", "-0.1", "-o", out},
			{"mesh", cube, "-solidify", "-0.1", "-o", out},
			{"mesh", cube, "-solidify-offset", "0", "-o", out},
			{"mesh", cube, "-array", "1", "-o", out},
			{"mesh", cube, "-array", "3", "-array-offset", "1,0,0", "-array-radial", "y:90", "-o", out},
			{"mesh", cube, "-displace", "perlin:0.1", "-o", out},
			{"mesh", cube, "-shrinkwrap-offset", "0.1", "-o", out},
		}
		for _, args := range badCases {
			if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
			}
		}
	})
}
