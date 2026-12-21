package clitests6

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func minsCLITestBoxMesh(half float32) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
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
	return m
}

func TestInsetCLI(t *testing.T) {
	dir := t.TempDir()
	boxPath := filepath.Join(dir, "box.glb")
	clitest2.WriteTransformedTestGLB(t, boxPath, "box", minsCLITestBoxMesh(0.5), math3d.TransformIdentity())

	// 1. Raised panel inset + JSON report + determinism.
	outA := filepath.Join(dir, "inset-a.glb")
	outB := filepath.Join(dir, "inset-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "inset", boxPath, "-thickness", "0.25", "-depth", "0.1", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inset A: exit %d, stderr=%s", code, stderr)
	}
	var resA clirestored.MinsInsetResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "inset" || resA.TrianglesBefore != 12 || resA.TrianglesAfter != 84 {
		t.Fatalf("unexpected inset result: %+v", resA)
	}
	if math.Abs(resA.BoundsMax[0]-0.6) > 1e-4 || math.Abs(resA.BoundsMin[0]+0.6) > 1e-4 {
		t.Fatalf("expected bounds expanded to [-0.6, 0.6], got min=%v max=%v", resA.BoundsMin, resA.BoundsMax)
	}
	if resA.Bytes == 0 {
		t.Fatalf("expected non-zero GLB bytes")
	}

	code, _, stderr = clitest1.RunCapture(t, "inset", boxPath, "-thickness", "0.25", "-depth", "0.1", "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inset B: exit %d, stderr=%s", code, stderr)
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
		t.Fatalf("inset CLI GLB output not byte-deterministic")
	}
	if _, err := gltf.Load(bA, nil); err != nil {
		t.Fatalf("gltf.Load outA failed: %v", err)
	}

	// 2. Open-inner wireframe rim mode + text output.
	outOpen := filepath.Join(dir, "inset-open.glb")
	code, stOpen, stderr := clitest1.RunCapture(t, "inset", boxPath, "-thickness", "0.2", "-open-inner", "-o", outOpen)
	if code != clicore.ExitOK {
		t.Fatalf("inset open-inner: exit %d, stderr=%s", code, stderr)
	}
	if stOpen == "" {
		t.Fatalf("expected text summary on stdout")
	}
	code, stOpenJSON, stderr := clitest1.RunCapture(t, "inset", boxPath, "-thickness", "0.2", "-open-inner", "-o", outOpen, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inset open-inner json: exit %d, stderr=%s", code, stderr)
	}
	var resOpen clirestored.MinsInsetResult
	clitest1.DecodeOne(t, stOpenJSON, &resOpen)
	if !resOpen.OK || !resOpen.OpenInner || resOpen.TrianglesAfter != 72 {
		t.Fatalf("unexpected open-inner result: %+v", resOpen)
	}

	// 3. Usage errors.
	badCases := [][]string{
		{"inset"},
		{"inset", boxPath, boxPath, "-o", outA},
		{"inset", boxPath},
		{"inset", boxPath, "-o", filepath.Join(dir, "bad.obj")},
		{"inset", boxPath, "-thickness", "0.01", "-o", outA},
		{"inset", boxPath, "-thickness", "0.99", "-o", outA},
		{"inset", boxPath, "-material", "-2", "-o", outA},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}

func TestInsetCLIRegion(t *testing.T) {
	dir := t.TempDir()
	boxPath := filepath.Join(dir, "box.glb")
	clitest2.WriteTransformedTestGLB(t, boxPath, "box", minsCLITestBoxMesh(0.5), math3d.TransformIdentity())

	out := filepath.Join(dir, "inset-region.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "inset", boxPath, "-region", "-faces", "normal:0,1,0", "-width", "0.1", "-depth", "-0.05", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inset -region: exit %d, stderr=%s", code, stderr)
	}
	var res clirestored.MinsRegionInsetResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "region" || res.FacesSelected != 2 || res.Regions != 1 || res.BoundaryEdges != 4 || res.TrianglesAfter != 20 || res.Bytes == 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	for _, args := range [][]string{
		{"inset", boxPath, "-region", "-o", out},
		{"inset", boxPath, "-region", "-width", "0.1", "-thickness", "0.3", "-o", out},
		{"inset", boxPath, "-faces", "box:1,0,0,0,1,1", "-width", "0.1", "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
