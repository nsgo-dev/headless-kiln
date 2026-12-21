package clitests10

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestShrinkwrapCLI(t *testing.T) {
	dir := t.TempDir()
	spherePath := filepath.Join(dir, "sphere.glb")
	rampPath := filepath.Join(dir, "ramp.glb")
	gridPath := filepath.Join(dir, "grid.glb")
	boxPath := filepath.Join(dir, "box.glb")

	clitest3.WriteTestGLB(t, spherePath, "sphere", clitest3.MakeShrinkwrapSphere(1.0, 24, 32), nil)

	ramp := clitest3.MakeShrinkwrapGrid(-2, 2, -2, 2, 0, 6, 6)
	rampLen := float32(math.Sqrt(0.5*0.5 + 1.0*1.0))
	rampNorm := math3d.Vec3{X: -0.5 / rampLen, Y: 1.0 / rampLen, Z: 0}
	for i, p := range ramp.Positions {
		ramp.Positions[i].Y = float32(1.0 + 0.5*float64(p.X))
		ramp.Normals[i] = rampNorm
	}
	clitest3.WriteTestGLB(t, rampPath, "ramp", ramp, nil)

	clitest3.WriteTestGLB(t, gridPath, "grid", clitest3.MakeShrinkwrapGrid(-1, 1, -1, 1, 4.0, 4, 4), nil)
	clitest3.WriteTestGLB(t, boxPath, "box", clitest2.MakeMeshDiffBoxMesh([3]float32{-1.2, -1.2, -1.2}, [3]float32{1.2, 1.2, 1.2}), nil)

	// 1. Nearest mode + GLB round-trip + determinism.
	outA := filepath.Join(dir, "nearest-a.glb")
	outB := filepath.Join(dir, "nearest-b.glb")
	code, stA, stderr := clitest1.RunCapture(t, "shrinkwrap", boxPath, spherePath, "-mode", "nearest", "-offset", "0.02", "-recalc-normals", "-o", outA, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("shrinkwrap nearest A: exit %d, stderr=%s", code, stderr)
	}
	var resA clirestored.ShrinkwrapResult
	clitest1.DecodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "shrinkwrap" || resA.Mode != "nearest" {
		t.Fatalf("unexpected nearest result: %+v", resA)
	}
	if resA.VerticesTotal == 0 || resA.VerticesWrapped != resA.VerticesTotal || resA.VerticesMissed != 0 {
		t.Fatalf("unexpected nearest counts: %+v", resA)
	}
	if resA.Bounds.Size[0] <= 0 || resA.Bounds.Size[1] <= 0 || resA.Bounds.Size[2] <= 0 {
		t.Fatalf("expected non-empty bounds, got %+v", resA.Bounds)
	}

	code, _, stderr = clitest1.RunCapture(t, "shrinkwrap", boxPath, spherePath, "-mode", "nearest", "-offset", "0.02", "-recalc-normals", "-o", outB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("shrinkwrap nearest B: exit %d, stderr=%s", code, stderr)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Reload GLB and verify vertices lie on sphere radius 1.0 + 0.02.
	reloaded, ds, err := climesh.LoadMeshInput(outA)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload nearest glb: %v", err)
	}
	for i, p := range reloaded.Built.Drawables[0].Parts[0].Mesh.Positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if math.Abs(r-1.02) > 0.03 {
			t.Fatalf("reloaded vertex %d radius = %.4f, want ~1.02", i, r)
		}
	}

	// 2. Project mode (-axis -y) + -transfer-normals + -blend 0.5.
	outProj := filepath.Join(dir, "proj.glb")
	code, stProj, stderr := clitest1.RunCapture(t, "shrinkwrap", gridPath, rampPath, "-mode", "project", "-axis", "-y", "-offset", "0", "-blend", "0.5", "-transfer-normals", "-o", outProj, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("shrinkwrap project: exit %d, stderr=%s", code, stderr)
	}
	var resProj clirestored.ShrinkwrapResult
	clitest1.DecodeOne(t, stProj, &resProj)
	if !resProj.OK || resProj.Mode != "project" || resProj.Axis != "-y" || resProj.VerticesMissed != 0 {
		t.Fatalf("unexpected project result: %+v", resProj)
	}
	reloadedProj, _, err := climesh.LoadMeshInput(outProj)
	if err != nil || reloadedProj == nil {
		t.Fatalf("reload proj glb: %v", err)
	}
	projPart := reloadedProj.Built.Drawables[0].Parts[0]
	if len(projPart.Mesh.UVs) != len(projPart.Mesh.Positions) {
		t.Fatalf("expected UVs preserved after GLB round-trip")
	}
	// At x=0, ramp y=1.0, grid y=4.0, blend=0.5 -> y=2.5.
	foundCenter := false
	for _, p := range projPart.Mesh.Positions {
		if math.Abs(float64(p.X)) < 1e-4 && math.Abs(float64(p.Z)) < 1e-4 {
			foundCenter = true
			if math.Abs(float64(p.Y)-2.5) > 1e-3 {
				t.Fatalf("center vertex Y = %v, want 2.5", p.Y)
			}
		}
	}
	if !foundCenter {
		t.Fatalf("center vertex not found in reloaded grid")
	}

	// 3. Usage errors.
	code, _, _ = clitest1.RunCapture(t, "shrinkwrap", gridPath)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for 1 arg, got %d", code)
	}
	code, _, _ = clitest1.RunCapture(t, "shrinkwrap", gridPath, rampPath, "-mode", "bogus")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for bogus mode, got %d", code)
	}
	code, _, _ = clitest1.RunCapture(t, "shrinkwrap", gridPath, rampPath, "-blend", "1.5")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for blend > 1, got %d", code)
	}
}

func TestShrinkwrapCLIHeightmap(t *testing.T) {
	dir := t.TempDir()
	gridPath := filepath.Join(dir, "grid.glb")
	groundPath := filepath.Join(dir, "ground.glb")
	hmPath := filepath.Join(dir, "terrain.png")
	clitest3.WriteTestGLB(t, gridPath, "grid", clitest3.MakeShrinkwrapGrid(-0.5, 0.5, -0.5, 0.5, 2.0, 2, 2), nil)
	clitest3.WriteTestGLB(t, groundPath, "ground", clitest3.MakeShrinkwrapGrid(-2, 2, -2, 2, 0, 2, 2), nil)
	white := image.NewGray(image.Rect(0, 0, 4, 4))
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	f, err := os.Create(hmPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, white); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	// A white PNG drapes the grid at -terrain-height plus -offset, in any mesh format.
	for _, out := range []string{filepath.Join(dir, "draped.glb"), filepath.Join(dir, "draped.obj")} {
		code, stdout, stderr := clitest1.RunCapture(t, "shrinkwrap", gridPath, hmPath, "-terrain-height", "3", "-offset", "0.1", "-recalc-normals", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("shrinkwrap heightmap: exit %d, stderr=%s", code, stderr)
		}
		var res clirestored.ShrinkwrapResult
		clitest1.DecodeOne(t, stdout, &res)
		if !res.OK || res.Mode != "project" || res.Axis != "-y" || res.TerrainHeight != 3 || res.HeightmapSource != nil || res.VerticesWrapped != res.VerticesTotal || res.VerticesMissed != 0 {
			t.Fatalf("unexpected heightmap result: %+v", res)
		}
		if math.Abs(res.Bounds.Min[1]-3.1) > 1e-4 || math.Abs(res.Bounds.Max[1]-3.1) > 1e-4 {
			t.Fatalf("Y bounds [%v, %v], want 3.1", res.Bounds.Min[1], res.Bounds.Max[1])
		}
		if info, err := os.Stat(out); err != nil || info.Size() == 0 {
			t.Fatalf("output %s missing: %v", out, err)
		}
	}

	// -preserve-height also drapes onto a mesh target in -mode project.
	code, stdout, stderr := clitest1.RunCapture(t, "shrinkwrap", gridPath, groundPath, "-mode", "project", "-axis", "-y", "-preserve-height", "-offset", "0", "-o", filepath.Join(dir, "kept.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("shrinkwrap -preserve-height: exit %d, stderr=%s", code, stderr)
	}
	var kept clirestored.ShrinkwrapResult
	clitest1.DecodeOne(t, stdout, &kept)
	if !kept.PreserveHeight || math.Abs(kept.Bounds.Max[1]) > 1e-5 {
		t.Fatalf("flat grid should land on the ground: %+v", kept)
	}

	for _, args := range [][]string{
		{"shrinkwrap", gridPath, hmPath, "-mode", "nearest"},
		{"shrinkwrap", gridPath, hmPath, "-axis", "+y"},
		{"shrinkwrap", gridPath, hmPath, "-both-sides"},
		{"shrinkwrap", gridPath, hmPath, "-max-dist", "1"},
		{"shrinkwrap", gridPath, hmPath, "-transfer-normals"},
		{"shrinkwrap", gridPath, hmPath, "-terrain-size", "-1"},
		{"shrinkwrap", gridPath, hmPath, "-terrain-height", "NaN"},
		{"shrinkwrap", gridPath, hmPath, "-heightmap-res", "4x4"},
		{"shrinkwrap", gridPath, groundPath, "-terrain-size", "10"},
		{"shrinkwrap", gridPath, groundPath, "-terrain-height", "2"},
		{"shrinkwrap", gridPath, groundPath, "-preserve-height"},
		{"shrinkwrap", gridPath, groundPath, "-mode", "project", "-axis", "normal", "-preserve-height"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", filepath.Join(dir, "bad.glb"))...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage; stderr=%s", args, code, stderr)
		}
	}
}
