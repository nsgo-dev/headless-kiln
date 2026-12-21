package authorseamrepair

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func dispTestMakeGrid(minX, maxX, minZ, maxZ, y float64, nx, nz int) render3d.Mesh {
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

func dispTestMakeUVSphere(radius float64, rings, sectors int) render3d.Mesh {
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

func dispTestAssertUnitNormals(t *testing.T, m render3d.Mesh) {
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
			t.Fatalf("non-unit normal at %d: len=%v (%v)", i, l, n)
		}
	}
}

func TestDisplaceProceduralNoiseModes(t *testing.T) {
	modes := []DisplaceNoise{
		DisplaceNoiseFBM,
		DisplaceNoiseRidged,
		DisplaceNoiseVoronoi,
		DisplaceNoiseWave,
		DisplaceNoiseCellular,
		DisplaceNoiseTurbulence,
	}

	plane := dispTestMakeGrid(-1, 1, -1, 1, 0, 12, 12)
	sphere := dispTestMakeUVSphere(1.0, 12, 16)

	for _, mode := range modes {
		t.Run("plane_"+string(mode), func(t *testing.T) {
			out, rep, err := DisplaceMesh(plane, DisplaceOptions{
				Noise:       mode,
				Strength:    0.15,
				StrengthSet: true,
				Midlevel:    0.5,
				MidlevelSet: true,
				Scale:       2.5,
				ScaleSet:    true,
				Octaves:     4,
				Direction:   DisplaceDirNormal,
				Seed:        7,
				SeedSet:     true,
			})
			if err != nil {
				t.Fatalf("DisplaceMesh(%s): %v", mode, err)
			}
			if rep.Source != string(mode) || rep.Direction != "normal" {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.VerticesMoved == 0 || rep.MeanAbsOffset <= 0 {
				t.Fatalf("expected non-zero displacement for %s, got %+v", mode, rep)
			}
			if rep.MaxOffset <= rep.MinOffset {
				t.Fatalf("expected varying offset range for %s, got [%v, %v]", mode, rep.MinOffset, rep.MaxOffset)
			}
			dispTestAssertUnitNormals(t, out)
			if len(out.Tangents) != len(out.Positions) {
				t.Fatalf("expected tangents to match positions (%d vs %d)", len(out.Tangents), len(out.Positions))
			}
		})

		t.Run("sphere_"+string(mode), func(t *testing.T) {
			out, rep, err := DisplaceMesh(sphere, DisplaceOptions{
				Noise:       mode,
				Strength:    0.1,
				StrengthSet: true,
				Scale:       2.0,
				ScaleSet:    true,
				Octaves:     4,
				Direction:   DisplaceDirRadial,
				Seed:        3,
				SeedSet:     true,
			})
			if err != nil {
				t.Fatalf("DisplaceMesh sphere(%s): %v", mode, err)
			}
			if rep.VerticesMoved == 0 || rep.MeanAbsOffset <= 0 {
				t.Fatalf("expected non-zero displacement for sphere %s, got %+v", mode, rep)
			}
			dispTestAssertUnitNormals(t, out)
		})
	}
}

func TestDisplaceHeightmapPNG(t *testing.T) {
	// Left half (u in [0, 0.5)) is black (0.0), right half (u in [0.5, 1.0)) is white (1.0).
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if x < 8 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	pngPath := filepath.Join(t.TempDir(), "half.png")
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}

	// Build a grid whose UVs sample clearly inside the black half (0.15, 0.25, 0.35)
	// and clearly inside the white half (0.65, 0.75, 0.85).
	grid := dispTestMakeGrid(-1, 1, -1, 1, 0, 10, 4)
	for i := range grid.UVs {
		// Remap U from [0, 1] into [0.1, 0.9] so edge vertices avoid wrapping at u=1.0 -> u=0.0.
		grid.UVs[i].X = 0.1 + 0.8*grid.UVs[i].X
	}

	out, rep, err := DisplaceMesh(grid, DisplaceOptions{
		TexturePath:      pngPath,
		Strength:         0.2,
		StrengthSet:      true,
		Midlevel:         0.5,
		MidlevelSet:      true,
		UVScale:          1.0,
		UVScaleSet:       true,
		Direction:        DisplaceDirY,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
	})
	if err != nil {
		t.Fatalf("DisplaceMesh texture: %v", err)
	}
	if rep.Source != "texture" || rep.Direction != "y" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if math.Abs(rep.MaxOffset-0.1) > 1e-5 || math.Abs(rep.MinOffset-(-0.1)) > 1e-5 {
		t.Fatalf("expected offsets [-0.1, +0.1], got [%v, %v]", rep.MinOffset, rep.MaxOffset)
	}

	blackChecked, whiteChecked := 0, 0
	for i, uv := range out.UVs {
		y := float64(out.Positions[i].Y)
		if uv.X < 0.42 {
			if math.Abs(y-(-0.1)) > 1e-5 {
				t.Fatalf("black vertex %d (u=%v): expected y=-0.1, got %v", i, uv.X, y)
			}
			blackChecked++
		} else if uv.X > 0.58 {
			if math.Abs(y-0.1) > 1e-5 {
				t.Fatalf("white vertex %d (u=%v): expected y=+0.1, got %v", i, uv.X, y)
			}
			whiteChecked++
		}
	}
	if blackChecked == 0 || whiteChecked == 0 {
		t.Fatalf("expected both black and white vertices checked, got %d/%d", blackChecked, whiteChecked)
	}
}

func TestDisplacePinBoundaries(t *testing.T) {
	grid := dispTestMakeGrid(-1, 1, -1, 1, 0, 8, 8)
	orig := append([]math3d.Vec3(nil), grid.Positions...)

	out, rep, err := DisplaceMesh(grid, DisplaceOptions{
		Noise:            DisplaceNoiseFBM,
		Strength:         0.25,
		StrengthSet:      true,
		Midlevel:         0.5,
		MidlevelSet:      true,
		Scale:            3.0,
		ScaleSet:         true,
		Direction:        DisplaceDirY,
		PinBoundaries:    true,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
		Seed:             42,
		SeedSet:          true,
	})
	if err != nil {
		t.Fatalf("DisplaceMesh pin-boundaries: %v", err)
	}

	borderCount := 0
	interiorMoved := 0
	for i, p := range orig {
		isBorder := math.Abs(float64(p.X)) > 0.999 || math.Abs(float64(p.Z)) > 0.999
		if isBorder {
			borderCount++
			if out.Positions[i] != p {
				t.Fatalf("border vertex %d moved: orig=%v after=%v", i, p, out.Positions[i])
			}
		} else if out.Positions[i] != p {
			interiorMoved++
		}
	}
	if borderCount == 0 || interiorMoved == 0 {
		t.Fatalf("expected borderCount>0 and interiorMoved>0, got %d/%d", borderCount, interiorMoved)
	}
	if rep.VerticesMoved != interiorMoved {
		t.Fatalf("report VerticesMoved=%d != interiorMoved=%d", rep.VerticesMoved, interiorMoved)
	}
}

func TestDisplaceWatertightUVSeam(t *testing.T) {
	// UV sphere has coincident vertices along the longitude seam (s=0 and s=sectors) with u=0 and u=1.
	const rings, sectors = 10, 12
	sphere := dispTestMakeUVSphere(1.0, rings, sectors)
	stride := sectors + 1

	// Procedural noise mode.
	outNoise, _, err := DisplaceMesh(sphere, DisplaceOptions{
		Noise:            DisplaceNoiseVoronoi,
		Strength:         0.15,
		StrengthSet:      true,
		Scale:            2.0,
		ScaleSet:         true,
		Direction:        DisplaceDirNormal,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
		Seed:             9,
		SeedSet:          true,
	})
	if err != nil {
		t.Fatalf("DisplaceMesh UV seam noise: %v", err)
	}
	for r := 1; r < rings; r++ {
		i0 := r * stride
		i1 := r*stride + sectors
		p0, p1 := outNoise.Positions[i0], outNoise.Positions[i1]
		dx, dy, dz := float64(p0.X-p1.X), float64(p0.Y-p1.Y), float64(p0.Z-p1.Z)
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > 1e-6 {
			t.Fatalf("UV seam split in noise mode at ring %d: %v vs %v", r, p0, p1)
		}
	}

	// Texture mode with asymmetric left/right gradient so u=0 and u=1 would differ if not grouped.
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			v := uint8(x * 16)
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	outTex, _, err := DisplaceMesh(sphere, DisplaceOptions{
		Texture:          img,
		Strength:         0.2,
		StrengthSet:      true,
		Direction:        DisplaceDirNormal,
		RecalcNormals:    false,
		RecalcNormalsSet: true,
	})
	if err != nil {
		t.Fatalf("DisplaceMesh UV seam texture: %v", err)
	}
	for r := 1; r < rings; r++ {
		i0 := r * stride
		i1 := r*stride + sectors
		p0, p1 := outTex.Positions[i0], outTex.Positions[i1]
		dx, dy, dz := float64(p0.X-p1.X), float64(p0.Y-p1.Y), float64(p0.Z-p1.Z)
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > 1e-6 {
			t.Fatalf("UV seam split in texture mode at ring %d: %v vs %v", r, p0, p1)
		}
	}
}

func TestDisplacePreservesAttributesAndGLBRoundTripDeterminism(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		m := dispTestMakeUVSphere(1.0, 8, 12)
		n := len(m.Positions)
		vcols := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vcols[i] = math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1.0}
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		node := scene3d.NewNode("rock")
		mat := scenemodel.Material{
			Roughness: 0.7,
			Metallic:  0.1,
		}
		return &scenemodel.Built{
			Drawables: []*scenemodel.Drawable{{
				Node: node,
				Parts: []scenemodel.Part{{
					Mesh:         m,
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

	opts := DisplaceOptions{
		Noise:       DisplaceNoiseRidged,
		Strength:    0.12,
		StrengthSet: true,
		Midlevel:    0.5,
		MidlevelSet: true,
		Scale:       2.2,
		ScaleSet:    true,
		Octaves:     4,
		Direction:   DisplaceDirNormal,
		Seed:        11,
		SeedSet:     true,
	}

	b1 := makeBuilt()
	rep1, err := DisplaceBuilt(b1, opts)
	if err != nil {
		t.Fatalf("DisplaceBuilt 1: %v", err)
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
	if p1.Material.Roughness != 0.7 || p1.Material.Metallic != 0.1 {
		t.Fatalf("Material not preserved: %+v", p1.Material)
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no mesh primitives")
	}

	b2 := makeBuilt()
	rep2, err := DisplaceBuilt(b2, opts)
	if err != nil {
		t.Fatalf("DisplaceBuilt 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ across identical runs: %+v vs %+v", rep1, rep2)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
