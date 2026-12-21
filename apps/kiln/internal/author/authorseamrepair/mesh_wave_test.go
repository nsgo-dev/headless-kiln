package authorseamrepair

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mwaveTestMakeGrid(minX, maxX, minZ, maxZ, y float64, nx, nz int) render3d.Mesh {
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

func mwaveTestMakeUVSphere(radius float64, rings, sectors int) render3d.Mesh {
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

func mwaveTestAssertUnitNormals(t *testing.T, m render3d.Mesh) {
	t.Helper()
	if len(m.Normals) != len(m.Positions) {
		t.Fatalf("normals count %d != positions count %d", len(m.Normals), len(m.Positions))
	}
	for i, n := range m.Normals {
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		if math.IsNaN(nx) || math.IsNaN(ny) || math.IsNaN(nz) ||
			math.IsInf(nx, 0) || math.IsInf(ny, 0) || math.IsInf(nz, 0) {
			t.Fatalf("non-finite normal at %d: %v", i, n)
		}
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("normal %d length %v not unit", i, l)
		}
	}
}

func TestMeshWaveRadial(t *testing.T) {
	const (
		nx         = 16
		nz         = 16
		amplitude  = 0.2
		wavelength = 2.0
	)
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, nx, nz)

	out, rep, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeRadial,
		Amplitude:     amplitude,
		AmplitudeSet:  true,
		Wavelength:    wavelength,
		WavelengthSet: true,
		Origin:        [3]float64{0, 0, 0},
		OriginSet:     true,
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh radial: %v", err)
	}
	if rep.Mode != WaveModeRadial || rep.Axis != WaveAxisY {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.VerticesTotal != len(grid.Positions) || rep.VerticesMoved == 0 {
		t.Fatalf("unexpected vertex counts: %+v", rep)
	}
	if rep.MaxOffset > amplitude+1e-6 || rep.MinOffset < -amplitude-1e-6 {
		t.Fatalf("offset range [%v, %v] exceeds amplitude %v", rep.MinOffset, rep.MaxOffset, amplitude)
	}

	stride := nx + 1
	// Center vertex (ix=8, iz=8) is at (0,0,0) -> d=0 -> y == 0.
	centerIdx := (nz/2)*stride + (nx / 2)
	if math.Abs(float64(out.Positions[centerIdx].Y)) > 1e-6 {
		t.Fatalf("expected center vertex y ≈ 0, got %v", out.Positions[centerIdx].Y)
	}

	// Verify exact analytical wave value and radial symmetry across all 4 quadrants.
	k := (2.0 * math.Pi) / wavelength
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			idx := iz*stride + ix
			p := out.Positions[idx]
			orig := grid.Positions[idx]
			d := math.Hypot(float64(orig.X), float64(orig.Z))
			wantY := amplitude * math.Sin(k*d)
			if math.Abs(float64(p.Y)-wantY) > 1e-5 {
				t.Fatalf("vertex (%d,%d) y=%v, want %v", ix, iz, p.Y, wantY)
			}
			// Quadrant symmetry: (ix, iz) vs (nx-ix, iz), (ix, nz-iz), (iz, ix).
			sym1 := out.Positions[iz*stride+(nx-ix)].Y
			sym2 := out.Positions[(nz-iz)*stride+ix].Y
			sym3 := out.Positions[ix*stride+iz].Y
			if math.Abs(float64(p.Y-sym1)) > 1e-5 ||
				math.Abs(float64(p.Y-sym2)) > 1e-5 ||
				math.Abs(float64(p.Y-sym3)) > 1e-5 {
				t.Fatalf("radial symmetry broken at (%d,%d): %v vs %v, %v, %v", ix, iz, p.Y, sym1, sym2, sym3)
			}
		}
	}

	mwaveTestAssertUnitNormals(t, out)
}

func TestMeshWaveLinear(t *testing.T) {
	const (
		nx = 12
		nz = 12
	)
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, nx, nz)

	// Travel along +X -> uniform along Z.
	outX, rep, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeLinear,
		Amplitude:     0.25,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		Dir:           "+x",
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh linear +x: %v", err)
	}
	if rep.Mode != WaveModeLinear || rep.VerticesMoved == 0 {
		t.Fatalf("unexpected linear report: %+v", rep)
	}
	stride := nx + 1
	for ix := 0; ix <= nx; ix++ {
		refY := outX.Positions[ix].Y
		for iz := 1; iz <= nz; iz++ {
			gotY := outX.Positions[iz*stride+ix].Y
			if math.Abs(float64(gotY-refY)) > 1e-5 {
				t.Fatalf("linear +x not uniform along Z at ix=%d iz=%d: %v vs %v", ix, iz, gotY, refY)
			}
		}
	}

	// Travel along angle 90 deg (+Z in XZ plane) -> uniform along X.
	outZ, _, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeLinear,
		Amplitude:     0.25,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		DirAngleDeg:   90,
		DirAngleSet:   true,
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh linear dir-angle 90: %v", err)
	}
	for iz := 0; iz <= nz; iz++ {
		refY := outZ.Positions[iz*stride].Y
		for ix := 1; ix <= nx; ix++ {
			gotY := outZ.Positions[iz*stride+ix].Y
			if math.Abs(float64(gotY-refY)) > 1e-5 {
				t.Fatalf("linear +z not uniform along X at ix=%d iz=%d: %v vs %v", ix, iz, gotY, refY)
			}
		}
	}
}

func TestMeshWaveGerstner(t *testing.T) {
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, 16, 8)

	out, rep, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeGerstner,
		Amplitude:     0.2,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		Steepness:     0.6,
		SteepnessSet:  true,
		Dir:           "+x",
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh gerstner: %v", err)
	}
	if rep.Mode != WaveModeGerstner || rep.VerticesMoved == 0 {
		t.Fatalf("unexpected gerstner report: %+v", rep)
	}

	maxAbsDX := 0.0
	maxAbsDY := 0.0
	maxAbsDZ := 0.0
	for i := range grid.Positions {
		dx := math.Abs(float64(out.Positions[i].X - grid.Positions[i].X))
		dy := math.Abs(float64(out.Positions[i].Y - grid.Positions[i].Y))
		dz := math.Abs(float64(out.Positions[i].Z - grid.Positions[i].Z))
		if dx > maxAbsDX {
			maxAbsDX = dx
		}
		if dy > maxAbsDY {
			maxAbsDY = dy
		}
		if dz > maxAbsDZ {
			maxAbsDZ = dz
		}
	}
	if maxAbsDY < 0.15 {
		t.Fatalf("expected significant vertical Gerstner displacement, got maxAbsDY=%v", maxAbsDY)
	}
	if maxAbsDX < 0.05 {
		t.Fatalf("expected significant horizontal Gerstner crest pinching, got maxAbsDX=%v", maxAbsDX)
	}
	if maxAbsDZ > 1e-6 {
		t.Fatalf("expected zero perpendicular Z displacement for +x Gerstner wave, got %v", maxAbsDZ)
	}
	mwaveTestAssertUnitNormals(t, out)
}

func TestMeshWaveDampingAndFalloff(t *testing.T) {
	// Grid along X with sampling at crests: x = 0.5 (first crest) and x = 2.5 (second crest) for wavelength 2.0.
	grid := mwaveTestMakeGrid(0, 4, -0.5, 0.5, 0, 16, 4)

	outDamp, _, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeRadial,
		Amplitude:     0.3,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		Damping:       0.5,
		Origin:        [3]float64{0, 0, 0},
		OriginSet:     true,
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh damping: %v", err)
	}

	// Row iz=2 has z=0, ix=2 has x=0.5 (d=0.5, sin=1), ix=10 has x=2.5 (d=2.5, sin=1).
	stride := 17
	nearY := float64(outDamp.Positions[2*stride+2].Y)
	farY := float64(outDamp.Positions[2*stride+10].Y)
	wantNear := 0.3 * math.Exp(-0.5*0.5)
	wantFar := 0.3 * math.Exp(-0.5*2.5)
	if math.Abs(nearY-wantNear) > 1e-5 || math.Abs(farY-wantFar) > 1e-5 {
		t.Fatalf("damping mismatch: near=%v (want %v), far=%v (want %v)", nearY, wantNear, farY, wantFar)
	}
	if farY >= nearY {
		t.Fatalf("expected damped far crest (%v) < near crest (%v)", farY, nearY)
	}

	// Falloff radius cutoff: vertices with d >= 1.5 must have exact zero displacement.
	outFalloff, _, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeRadial,
		Amplitude:     0.3,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		FalloffRadius: 1.5,
		Origin:        [3]float64{0, 0, 0},
		OriginSet:     true,
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh falloff-radius: %v", err)
	}
	for i, orig := range grid.Positions {
		d := math.Hypot(float64(orig.X), float64(orig.Z))
		if d >= 1.5 {
			if math.Abs(float64(outFalloff.Positions[i].Y-orig.Y)) > 1e-6 {
				t.Fatalf("vertex %d at d=%v outside falloff-radius 1.5 moved to y=%v", i, d, outFalloff.Positions[i].Y)
			}
		}
	}
}

func TestMeshWavePinBoundariesAndSeamWatertight(t *testing.T) {
	const (
		nx = 10
		nz = 10
	)
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, nx, nz)

	out, rep, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeRadial,
		Amplitude:     0.2,
		AmplitudeSet:  true,
		Wavelength:    1.5,
		WavelengthSet: true,
		Phase:         0.7,
		PinBoundaries: true,
		Axis:          WaveAxisY,
	})
	if err != nil {
		t.Fatalf("WaveMesh pin-boundaries: %v", err)
	}
	if rep.VerticesMoved == 0 || rep.VerticesMoved >= rep.VerticesTotal {
		t.Fatalf("expected some interior vertices moved and boundary vertices pinned, got %+v", rep)
	}

	stride := nx + 1
	for iz := 0; iz <= nz; iz++ {
		for ix := 0; ix <= nx; ix++ {
			idx := iz*stride + ix
			isBorder := ix == 0 || ix == nx || iz == 0 || iz == nz
			if isBorder {
				if out.Positions[idx] != grid.Positions[idx] {
					t.Fatalf("border vertex (%d,%d) moved: %v -> %v", ix, iz, grid.Positions[idx], out.Positions[idx])
				}
			}
		}
	}

	// UV sphere has coincident seam vertices at s=0 and s=sectors; verify watertightness with -axis normal.
	sphere := mwaveTestMakeUVSphere(1.0, 12, 16)
	outSphere, _, err := WaveMesh(sphere, WaveOptions{
		Mode:          WaveModeRadial,
		Amplitude:     0.1,
		AmplitudeSet:  true,
		Wavelength:    1.2,
		WavelengthSet: true,
		Axis:          WaveAxisNormal,
	})
	if err != nil {
		t.Fatalf("WaveMesh sphere normal: %v", err)
	}
	sStride := 17
	for r := 1; r < 12; r++ {
		a := outSphere.Positions[r*sStride]
		b := outSphere.Positions[r*sStride+16]
		dx := float64(a.X - b.X)
		dy := float64(a.Y - b.Y)
		dz := float64(a.Z - b.Z)
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > 1e-5 {
			t.Fatalf("UV seam split at ring %d: %v vs %v", r, a, b)
		}
	}
	mwaveTestAssertUnitNormals(t, outSphere)
}

func TestMeshWaveGLBRoundTripAndDeterminism(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, 8, 8)
		n := len(grid.Positions)
		vcols := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 1.0}
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		node := scene3d.NewNode("water")
		mat := scenemodel.Material{
			Roughness: 0.2,
			Metallic:  0.05,
		}
		return &scenemodel.Built{
			Drawables: []*scenemodel.Drawable{{
				Node: node,
				Parts: []scenemodel.Part{{
					Mesh:         grid,
					Material:     mat,
					VertexColors: vcols,
					Skin: &scenemodel.PartSkin{
						Joints:  joints,
						Weights: weights,
					},
				}},
			}},
		}
	}

	opts := WaveOptions{
		Mode:          WaveModeGerstner,
		Amplitude:     0.15,
		AmplitudeSet:  true,
		Wavelength:    2.0,
		WavelengthSet: true,
		Phase:         0.5,
		Axis:          WaveAxisY,
	}

	b1 := makeBuilt()
	rep1, err := WaveBuilt(b1, opts)
	if err != nil {
		t.Fatalf("WaveBuilt 1: %v", err)
	}
	p1 := b1.Drawables[0].Parts[0]
	if len(p1.Mesh.UVs) != len(p1.Mesh.Positions) {
		t.Fatalf("UVs not preserved: %d vs %d", len(p1.Mesh.UVs), len(p1.Mesh.Positions))
	}
	if len(p1.VertexColors) != len(p1.Mesh.Positions) {
		t.Fatalf("VertexColors not preserved: %d vs %d", len(p1.VertexColors), len(p1.Mesh.Positions))
	}
	if p1.Skin == nil || len(p1.Skin.Joints) != len(p1.Mesh.Positions) || len(p1.Skin.Weights) != len(p1.Mesh.Positions) {
		t.Fatalf("Skin not preserved: %+v", p1.Skin)
	}
	if p1.Material.Roughness != 0.2 || p1.Material.Metallic != 0.05 {
		t.Fatalf("Material not preserved: %+v", p1.Material)
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no mesh primitives")
	}

	b2 := makeBuilt()
	rep2, err := WaveBuilt(b2, opts)
	if err != nil {
		t.Fatalf("WaveBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("WaveBuilt report not deterministic: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("ExportGLB bytes not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

// TestMeshWaveCrossed holds -mode crossed: two half-amplitude linear waves, along -dir and at right angles to it, add up to a full crest where both crest and cancel where one crests and the other troughs.
func TestMeshWaveCrossed(t *testing.T) {
	const n = 16
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, n, n)
	out, rep, err := WaveMesh(grid, WaveOptions{
		Mode:          WaveModeCrossed,
		Amplitude:     0.4,
		AmplitudeSet:  true,
		Wavelength:    4,
		WavelengthSet: true,
		Dir:           "+x",
		Axis:          WaveAxisY,
		RecalcNormals: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Mode != WaveModeCrossed {
		t.Fatalf("mode = %q", rep.Mode)
	}
	stride := n + 1
	// (x=1, z=1): 0.5*(sin(pi/2)+sin(pi/2)) = 1.
	if y := out.Positions[12*stride+12].Y; math.Abs(float64(y)-0.4) > 1e-5 {
		t.Fatalf("crest y = %v, want 0.4", y)
	}
	// (x=1, z=-1): 0.5*(sin(pi/2)+sin(-pi/2)) = 0.
	if y := out.Positions[4*stride+12].Y; math.Abs(float64(y)) > 1e-5 {
		t.Fatalf("cancelled y = %v, want 0", y)
	}
	if rep.MaxOffset > 0.4+1e-6 || rep.MinOffset < -0.4-1e-6 {
		t.Fatalf("offsets [%v, %v] exceed the amplitude", rep.MinOffset, rep.MaxOffset)
	}
}

// TestMeshWaveBuiltDeformsLODs holds that a part's levels of detail follow the wave placed on the part itself and stay out of the vertex counts.
func TestMeshWaveBuiltDeformsLODs(t *testing.T) {
	grid := mwaveTestMakeGrid(-2, 2, -2, 2, 0, 8, 8)
	lod := grid
	lod.Positions = append([]math3d.Vec3(nil), grid.Positions...)
	node := scene3d.NewNode("sheet")
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": node},
		Objects:   map[string]*scene3d.Node{"sheet": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "sheet", Parts: []scenemodel.Part{{Mesh: grid, LODs: []scenemodel.PartLOD{{Mesh: lod}}}}}},
	}
	rep, err := WaveBuilt(b, WaveOptions{Mode: WaveModeRadial, Amplitude: 0.3, AmplitudeSet: true, Wavelength: 2, WavelengthSet: true, Axis: WaveAxisY})
	if err != nil {
		t.Fatal(err)
	}
	if rep.VerticesTotal != len(grid.Positions) {
		t.Fatalf("verticesTotal = %d, want %d", rep.VerticesTotal, len(grid.Positions))
	}
	part := b.Drawables[0].Parts[0]
	moved := false
	for i, p := range part.LODs[0].Mesh.Positions {
		if q := part.Mesh.Positions[i]; p != q {
			t.Fatalf("LOD vertex %d = %v, part vertex = %v", i, p, q)
		}
		moved = moved || p.Y != 0
	}
	if !moved {
		t.Fatal("LOD was not deformed")
	}
}
