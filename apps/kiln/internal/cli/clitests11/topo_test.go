package clitests11

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLITopoCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5}
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
}

func TestTopoCLI(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, cubePath, "cube", makeCLITopoCube(), math3d.TransformIdentity())

	// 1. Subdivide + JSON report + byte determinism.
	subA := filepath.Join(dir, "sub-a.glb")
	subB := filepath.Join(dir, "sub-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "topo", cubePath, "-op", "subdivide", "-levels", "2", "-o", subA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("topo subdivide A: exit %d, stderr=%s", code, stderr)
	}
	var resSub clirestored.TopoResult
	clitest1.DecodeOne(t, stA, &resSub)
	if !resSub.OK || resSub.Command != "topo" || resSub.Op != "subdivide" || resSub.Levels != 2 {
		t.Fatalf("unexpected subdivide result: %+v", resSub)
	}
	if resSub.TrianglesBefore != 12 || resSub.TrianglesAfter != 192 || resSub.Bytes == 0 {
		t.Fatalf("expected 12 -> 192 triangles, got %+v", resSub.TopoReport)
	}

	code, _, stderr = clitest1.RunCapture(t, "topo", cubePath, "-op", "subdivide", "-levels", "2", "-o", subB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("topo subdivide B: exit %d, stderr=%s", code, stderr)
	}
	bytesA, err := os.ReadFile(subA)
	if err != nil {
		t.Fatalf("read subA: %v", err)
	}
	bytesB, err := os.ReadFile(subB)
	if err != nil {
		t.Fatalf("read subB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("topo subdivide GLB output not deterministic")
	}

	// 2. Poke with offset.
	pokeOut := filepath.Join(dir, "poke.glb")
	code, stPoke, stderr := clitest1.RunCapture(t, "topo", cubePath, "-op", "poke", "-poke-offset", "0.1", "-o", pokeOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("topo poke: exit %d, stderr=%s", code, stderr)
	}
	var resPoke clirestored.TopoResult
	clitest1.DecodeOne(t, stPoke, &resPoke)
	if !resPoke.OK || resPoke.Op != "poke" || resPoke.TrianglesAfter != 36 {
		t.Fatalf("unexpected poke result: %+v", resPoke)
	}
	if math.Abs(resPoke.Bounds.Max[0]-0.6) > 1e-4 {
		t.Fatalf("expected poke maxX ~0.6, got %v", resPoke.Bounds.Max[0])
	}

	// 3. Flat shading.
	flatOut := filepath.Join(dir, "flat.glb")
	code, stFlat, stderr := clitest1.RunCapture(t, "topo", cubePath, "-op", "flat", "-o", flatOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("topo flat: exit %d, stderr=%s", code, stderr)
	}
	var resFlat clirestored.TopoResult
	clitest1.DecodeOne(t, stFlat, &resFlat)
	if !resFlat.OK || resFlat.Op != "flat" || resFlat.VerticesAfter != 36 || resFlat.TrianglesAfter != 12 {
		t.Fatalf("unexpected flat result: %+v", resFlat)
	}

	// 4. Smooth shading (from flat-shaded GLB).
	smoothOut := filepath.Join(dir, "smooth.glb")
	code, stSmooth, stderr := clitest1.RunCapture(t, "topo", flatOut, "-op", "smooth", "-o", smoothOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("topo smooth: exit %d, stderr=%s", code, stderr)
	}
	var resSmooth clirestored.TopoResult
	clitest1.DecodeOne(t, stSmooth, &resSmooth)
	if !resSmooth.OK || resSmooth.Op != "smooth" || resSmooth.TrianglesAfter != 12 {
		t.Fatalf("unexpected smooth result: %+v", resSmooth)
	}

	// 5. Flip normals + text output + reload.
	flipOut := filepath.Join(dir, "flip.glb")
	code, stFlip, stderr := clitest1.RunCapture(t, "topo", cubePath, "-op", "flip", "-recalc-tangents=false", "-o", flipOut)
	if code != clicore.ExitOK {
		t.Fatalf("topo flip: exit %d, stderr=%s", code, stderr)
	}
	if stFlip == "" {
		t.Fatalf("expected text summary on stdout")
	}
	reloaded, ds, err := climesh.LoadMeshInput(flipOut)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload flipped GLB failed: err=%v ds=%v", err, ds)
	}

	// 6. Usage errors (invalid op, levels, args, output extension).
	badCases := [][]string{
		{"topo"},
		{"topo", cubePath, cubePath},
		{"topo", cubePath, "-op", "extrude", "-o", subA},
		{"topo", cubePath, "-op", "", "-o", subA},
		{"topo", cubePath, "-op", "subdivide", "-levels", "0", "-o", subA},
		{"topo", cubePath, "-op", "subdivide", "-levels", "5", "-o", subA},
		{"topo", cubePath, "-op", "poke", "-poke-offset", "NaN", "-o", subA},
		{"topo", cubePath, "-op", "flat", "-o", filepath.Join(dir, "bad.txt")},
	}
	for _, tc := range badCases {
		code, _, _ := clitest1.RunCapture(t, tc...)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d", tc, clicore.ExitUsage, code)
		}
	}
}
