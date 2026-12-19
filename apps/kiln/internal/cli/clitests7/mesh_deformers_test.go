package clitests7

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestMeshDeformersCLI(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.obj")
	clitest2.WriteSharedCubeOBJ(t, cube)
	quad := filepath.Join(dir, "quad.obj")
	clitest2.WriteOpenQuadOBJ(t, quad, 0)

	t.Run("lattice", func(t *testing.T) {
		latPath := filepath.Join(dir, "lattice.yaml")
		latYAML := `dims: [2, 2, 2]
interp: bernstein
offsets:
  - {i: 0, j: 1, k: 0, delta: [0, 0.5, 0]}
  - {i: 1, j: 1, k: 0, delta: [0, 0.5, 0]}
  - {i: 0, j: 1, k: 1, delta: [0, 0.5, 0]}
  - {i: 1, j: 1, k: 1, delta: [0, 0.5, 0]}
`
		if err := os.WriteFile(latPath, []byte(latYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "lattice.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-lattice", latPath, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -lattice: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.Bounds == nil || math.Abs(res.Bounds.Max[1]-1.0) > 1e-3 || math.Abs(res.Bounds.Min[1]+0.5) > 1e-3 {
			t.Fatalf("mesh -lattice bounds = %+v, want Y in [-0.5, 1.0]", res.Bounds)
		}
	})

	t.Run("cast", func(t *testing.T) {
		for _, spec := range []string{"sphere:1.0:0.8", "cylinder:1.0:0.6", "cuboid:1.0:0.7"} {
			out := filepath.Join(dir, "cast.glb")
			code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-subdivide", "1", "-cast", spec, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("mesh -cast %s: exit %d\n%s\n%s", spec, code, stdout, stderr)
			}
			var res climesh.MeshResult
			clitest1.DecodeOne(t, stdout, &res)
			if res.Bounds == nil || res.AfterTriangles == 0 {
				t.Fatalf("mesh -cast %s: unexpected result %+v", spec, res)
			}
		}
	})

	t.Run("wave", func(t *testing.T) {
		for _, axis := range []string{"radial", "x", "z"} {
			out := filepath.Join(dir, "wave-"+axis+".glb")
			code, stdout, stderr := clitest1.RunCapture(t, "mesh", quad, "-subdivide", "2", "-wave", "0.2:0.5:1:0.1", "-wave-axis", axis, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("mesh -wave %s: exit %d\n%s\n%s", axis, code, stdout, stderr)
			}
			var res climesh.MeshResult
			clitest1.DecodeOne(t, stdout, &res)
			if res.Bounds == nil || res.Bounds.Max[1]-res.Bounds.Min[1] < 0.05 {
				t.Fatalf("mesh -wave %s did not displace Y bounds: %+v", axis, res.Bounds)
			}
		}
	})

	t.Run("shear", func(t *testing.T) {
		out := filepath.Join(dir, "shear.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-shear", "y:x:0.4", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -shear: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.Bounds == nil || math.Abs(res.Bounds.Min[0]+0.5) > 1e-3 || math.Abs(res.Bounds.Max[0]-0.9) > 1e-3 {
			t.Fatalf("mesh -shear bounds = %+v, want X in [-0.5, 0.9]", res.Bounds)
		}
	})

	t.Run("stretch", func(t *testing.T) {
		out := filepath.Join(dir, "stretch.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", cube, "-stretch", "y:0.5", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("mesh -stretch: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var res climesh.MeshResult
		clitest1.DecodeOne(t, stdout, &res)
		if res.Bounds == nil {
			t.Fatal("missing bounds")
		}
		sy := res.Bounds.Max[1] - res.Bounds.Min[1]
		sx := res.Bounds.Max[0] - res.Bounds.Min[0]
		sz := res.Bounds.Max[2] - res.Bounds.Min[2]
		if math.Abs(sy-1.5) > 1e-3 || math.Abs(sx*sy*sz-1.0) > 1e-2 {
			t.Fatalf("mesh -stretch bounds = %+v (sizes %v,%v,%v), want sy=1.5 and volume~1.0", res.Bounds, sx, sy, sz)
		}
	})

	t.Run("flag-validation", func(t *testing.T) {
		out := filepath.Join(dir, "err.glb")
		badCases := [][]string{
			{"mesh", cube, "-cast", "cone:0.5", "-o", out},
			{"mesh", cube, "-cast", "sphere:3.0", "-o", out},
			{"mesh", cube, "-cast", "sphere:0.5:0", "-o", out},
			{"mesh", cube, "-wave", "0.2:0", "-o", out},
			{"mesh", cube, "-wave", "0.2", "-o", out},
			{"mesh", cube, "-wave-axis", "x", "-o", out},
			{"mesh", cube, "-wave", "0.2:1", "-wave-axis", "diag", "-o", out},
			{"mesh", cube, "-shear", "y:y:0.3", "-o", out},
			{"mesh", cube, "-shear", "y:x", "-o", out},
			{"mesh", cube, "-stretch", "y:-1", "-o", out},
			{"mesh", cube, "-stretch", "w:0.5", "-o", out},
		}
		for _, args := range badCases {
			if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
			}
		}
	})
}
