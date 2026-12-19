package clitests7

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func mnoiCLITestCubeMesh(t *testing.T) render3d.Mesh {
	t.Helper()
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 0, Z: 0.5}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	sub, _, err := authormeshcolorbake.TopoMesh(m, authormeshcolorbake.TopoOptions{
		Op:                authormeshcolorbake.TopoOpSubdivide,
		Levels:            2,
		LevelsSet:         true,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	})
	if err != nil {
		t.Fatalf("subdivide test cube: %v", err)
	}
	return sub
}

func TestMeshNoiseCLI(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", mnoiCLITestCubeMesh(t), math3d.TransformIdentity())

	// 1. Ridged noise with pin-bottom, JSON report, and byte determinism.
	outA := filepath.Join(dir, "noise-a.glb")
	outB := filepath.Join(dir, "noise-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "meshnoise", cubePath,
		"-type", "ridged", "-axis", "normal", "-amp", "0.08", "-freq", "2.5",
		"-octaves", "4", "-pin-bottom", "-pin-margin", "0.2", "-seed", "5",
		"-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshnoise A: exit %d, stderr=%s", code, stderr)
	}
	var resA clirestored.MnoiMeshNoiseResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "meshnoise" || resA.Type != authormeshcolorbake.MeshNoiseTypeRidged || resA.Axis != authormeshcolorbake.MeshNoiseAxisNormal {
		t.Fatalf("unexpected meshnoise result: %+v", resA)
	}
	if resA.Bytes == 0 || resA.Vertices == 0 || resA.Triangles == 0 {
		t.Fatalf("expected non-zero geometry and bytes: %+v", resA)
	}
	if resA.MaxDisp <= 1e-4 || resA.MaxDisp > 0.08+1e-4 {
		t.Fatalf("unexpected maxDisp: %v", resA.MaxDisp)
	}
	if math.Abs(resA.BoundsAfter[0][1]-resA.BoundsBefore[0][1]) > 1e-5 {
		t.Fatalf("expected pin-bottom to preserve minY: before=%v after=%v", resA.BoundsBefore[0][1], resA.BoundsAfter[0][1])
	}

	code, _, stderr = clitest1.RunCapture(t, "meshnoise", cubePath,
		"-type", "ridged", "-axis", "normal", "-amp", "0.08", "-freq", "2.5",
		"-octaves", "4", "-pin-bottom", "-pin-margin", "0.2", "-seed", "5",
		"-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshnoise B: exit %d, stderr=%s", code, stderr)
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("meshnoise CLI GLB output not byte-deterministic")
	}
	if _, err := gltf.Load(bA, nil); err != nil {
		t.Fatalf("gltf.Load outA failed: %v", err)
	}

	// 2. Voronoi text output mode.
	outText := filepath.Join(dir, "noise-voronoi.glb")
	code, stText, stderr := clitest1.RunCapture(t, "meshnoise", cubePath,
		"-type", "voronoi", "-axis", "radial", "-amp", "0.05", "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("meshnoise text: exit %d, stderr=%s", code, stderr)
	}
	if stText == "" {
		t.Fatalf("expected text summary on stdout")
	}

	// 3. Usage errors.
	badCases := [][]string{
		{"meshnoise"},
		{"meshnoise", cubePath, cubePath, "-o", outA},
		{"meshnoise", cubePath},
		{"meshnoise", cubePath, "-o", filepath.Join(dir, "bad.obj")},
		{"meshnoise", cubePath, "-type", "bogus", "-o", outA},
		{"meshnoise", cubePath, "-axis", "bogus", "-o", outA},
		{"meshnoise", cubePath, "-amp", "-0.1", "-o", outA},
		{"meshnoise", cubePath, "-freq", "0", "-o", outA},
		{"meshnoise", cubePath, "-octaves", "0", "-o", outA},
		{"meshnoise", cubePath, "-octaves", "9", "-o", outA},
		{"meshnoise", cubePath, "-pin-margin", "0.001", "-o", outA},
		{"meshnoise", cubePath, "-pin-margin", "0.8", "-o", outA},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
