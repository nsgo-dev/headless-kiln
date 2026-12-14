package cli

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeShrinkwrapSphere(radius float64, rings, sectors int) render3d.Mesh {
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2.0 * math.Pi
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				indices = append(indices, a, b, c)
			}
			if r < rings-1 {
				indices = append(indices, b, d, c)
			}
		}
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

func makeShrinkwrapGrid(minX, maxX, minZ, maxZ, y float64, nx, nz int) render3d.Mesh {
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for iz := 0; iz <= nz; iz++ {
		fz := float64(iz) / float64(nz)
		z := minZ + fz*(maxZ-minZ)
		for ix := 0; ix <= nx; ix++ {
			fx := float64(ix) / float64(nx)
			x := minX + fx*(maxX-minX)
			positions = append(positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}
	stride := uint32(nx + 1)
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, d, a, d, b)
		}
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

func TestShrinkwrapCLI(t *testing.T) {
	dir := t.TempDir()
	spherePath := filepath.Join(dir, "sphere.glb")
	rampPath := filepath.Join(dir, "ramp.glb")
	gridPath := filepath.Join(dir, "grid.glb")
	boxPath := filepath.Join(dir, "box.glb")

	writeTestGLB(t, spherePath, "sphere", makeShrinkwrapSphere(1.0, 24, 32), nil)

	ramp := makeShrinkwrapGrid(-2, 2, -2, 2, 0, 6, 6)
	rampLen := float32(math.Sqrt(0.5*0.5 + 1.0*1.0))
	rampNorm := math3d.Vec3{X: -0.5 / rampLen, Y: 1.0 / rampLen, Z: 0}
	for i, p := range ramp.Positions {
		ramp.Positions[i].Y = float32(1.0 + 0.5*float64(p.X))
		ramp.Normals[i] = rampNorm
	}
	writeTestGLB(t, rampPath, "ramp", ramp, nil)

	writeTestGLB(t, gridPath, "grid", makeShrinkwrapGrid(-1, 1, -1, 1, 4.0, 4, 4), nil)
	writeTestGLB(t, boxPath, "box", makeMeshDiffBoxMesh([3]float32{-1.2, -1.2, -1.2}, [3]float32{1.2, 1.2, 1.2}), nil)

	// 1. Nearest mode + GLB round-trip + determinism.
	outA := filepath.Join(dir, "nearest-a.glb")
	outB := filepath.Join(dir, "nearest-b.glb")
	code, stA, stderr := runCapture(t, "shrinkwrap", boxPath, spherePath, "-mode", "nearest", "-offset", "0.02", "-recalc-normals", "-o", outA, "-json")
	if code != ExitOK {
		t.Fatalf("shrinkwrap nearest A: exit %d, stderr=%s", code, stderr)
	}
	var resA shrinkwrapResult
	decodeOne(t, stA, &resA)
	if !resA.OK || resA.Command != "shrinkwrap" || resA.Mode != "nearest" {
		t.Fatalf("unexpected nearest result: %+v", resA)
	}
	if resA.VerticesTotal == 0 || resA.VerticesWrapped != resA.VerticesTotal || resA.VerticesMissed != 0 {
		t.Fatalf("unexpected nearest counts: %+v", resA)
	}
	if resA.Bounds.Size[0] <= 0 || resA.Bounds.Size[1] <= 0 || resA.Bounds.Size[2] <= 0 {
		t.Fatalf("expected non-empty bounds, got %+v", resA.Bounds)
	}

	code, _, stderr = runCapture(t, "shrinkwrap", boxPath, spherePath, "-mode", "nearest", "-offset", "0.02", "-recalc-normals", "-o", outB, "-json")
	if code != ExitOK {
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
	reloaded, ds, err := loadMeshInput(outA)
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
	code, stProj, stderr := runCapture(t, "shrinkwrap", gridPath, rampPath, "-mode", "project", "-axis", "-y", "-offset", "0", "-blend", "0.5", "-transfer-normals", "-o", outProj, "-json")
	if code != ExitOK {
		t.Fatalf("shrinkwrap project: exit %d, stderr=%s", code, stderr)
	}
	var resProj shrinkwrapResult
	decodeOne(t, stProj, &resProj)
	if !resProj.OK || resProj.Mode != "project" || resProj.Axis != "-y" || resProj.VerticesMissed != 0 {
		t.Fatalf("unexpected project result: %+v", resProj)
	}
	reloadedProj, _, err := loadMeshInput(outProj)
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
	code, _, _ = runCapture(t, "shrinkwrap", gridPath)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for 1 arg, got %d", code)
	}
	code, _, _ = runCapture(t, "shrinkwrap", gridPath, rampPath, "-mode", "bogus")
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for bogus mode, got %d", code)
	}
	code, _, _ = runCapture(t, "shrinkwrap", gridPath, rampPath, "-blend", "1.5")
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for blend > 1, got %d", code)
	}
}
