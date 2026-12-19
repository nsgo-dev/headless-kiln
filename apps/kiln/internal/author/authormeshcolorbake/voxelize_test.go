package authormeshcolorbake

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildVoxelTestBoxes(boxes [][6]float32, colors []math3d.Vec4) *scenemodel.Built {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(boxes))
	drawables := make([]*scenemodel.Drawable, 0, len(boxes))

	for bi, b := range boxes {
		x0, y0, z0, x1, y1, z1 := b[0], b[1], b[2], b[3], b[4], b[5]
		pos := []math3d.Vec3{
			{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
			{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		}
		idx := []uint32{
			0, 2, 1, 0, 3, 2, // -Z
			4, 5, 6, 4, 6, 7, // +Z
			0, 1, 5, 0, 5, 4, // -Y
			3, 7, 6, 3, 6, 2, // +Y
			0, 4, 7, 0, 7, 3, // -X
			1, 2, 6, 1, 6, 5, // +X
		}
		col := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		if bi < len(colors) {
			col = colors[bi]
		}
		name := "box_" + string(rune('a'+bi))
		node := scene3d.NewNode(name)
		_ = root.AddChild(node)
		objects[name] = node
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: pos, Indices: idx},
				MeshID:     uint32(bi + 1),
				MaterialID: uint32(bi + 1),
				Material: scenemodel.Material{
					Name:      "mat_" + name,
					BaseColor: col,
					Roughness: 0.7,
				},
			}},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}
}

func buildTestUVSphereBuilt(radius float32, latSegs, lonSegs int, gradientColors bool) *scenemodel.Built {
	var pos []math3d.Vec3
	var vcols []math3d.Vec4
	for iy := 0; iy <= latSegs; iy++ {
		v := float64(iy) / float64(latSegs)
		phi := v * math.Pi
		y := float32(math.Cos(phi)) * radius
		r := float32(math.Sin(phi)) * radius
		for ix := 0; ix <= lonSegs; ix++ {
			u := float64(ix) / float64(lonSegs)
			theta := u * 2 * math.Pi
			x := float32(math.Cos(theta)) * r
			z := float32(math.Sin(theta)) * r
			pos = append(pos, math3d.Vec3{X: x, Y: y, Z: z})
			if gradientColors {
				cr := float32(0.5 + 0.5*math.Sin(theta))
				cg := float32(v)
				cb := float32(0.5 + 0.5*math.Cos(theta))
				vcols = append(vcols, math3d.Vec4{X: cr, Y: cg, Z: cb, W: 1})
			}
		}
	}
	stride := lonSegs + 1
	var idx []uint32
	for iy := range latSegs {
		for ix := range lonSegs {
			a := uint32(iy*stride + ix)
			b := uint32((iy+1)*stride + ix)
			c := uint32((iy+1)*stride + ix + 1)
			d := uint32(iy*stride + ix + 1)
			if iy > 0 {
				idx = append(idx, a, b, d)
			}
			if iy < latSegs-1 {
				idx = append(idx, b, c, d)
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sphere")
	_ = root.AddChild(node)
	mesh := render3d.Mesh{Positions: pos, Indices: idx}
	if gradientColors {
		mesh.LinearColors = vcols
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		VertexColors: vcols,
		Material: scenemodel.Material{
			Name:      "sphere_mat",
			BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			Roughness: 0.6,
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "sphere", Parts: []scenemodel.Part{part}}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestVoxelizeCube_GreedyVsNonGreedy(t *testing.T) {
	red := math3d.Vec4{X: 0.85, Y: 0.15, Z: 0.10, W: 1}
	cube := buildVoxelTestBoxes([][6]float32{{-1, -1, -1, 1, 1, 1}}, []math3d.Vec4{red})

	greedyRes, err := VoxelizeBuilt(cube, VoxelizeOptions{
		Resolution: 8,
		Solid:      true,
		Greedy:     true,
		Name:       "cube",
	})
	if err != nil {
		t.Fatalf("VoxelizeBuilt(greedy): %v", err)
	}
	naiveRes, err := VoxelizeBuilt(cube, VoxelizeOptions{
		Resolution: 8,
		Solid:      true,
		Greedy:     false,
		Name:       "cube",
	})
	if err != nil {
		t.Fatalf("VoxelizeBuilt(non-greedy): %v", err)
	}

	r := greedyRes.Report
	if r.GridDims != [3]int{8, 8, 8} {
		t.Fatalf("expected gridDims [8 8 8], got %v", r.GridDims)
	}
	if r.VoxelCount != 512 || r.InteriorVoxelCount != 216 {
		t.Fatalf("expected 512 solid voxels (216 interior), got %d (interior %d)", r.VoxelCount, r.InteriorVoxelCount)
	}
	if r.OutputQuads != 6 || r.OutputTriangles != 12 {
		t.Fatalf("expected greedy cube to collapse to 6 quads / 12 tris, got %d quads / %d tris", r.OutputQuads, r.OutputTriangles)
	}
	if !(greedyRes.Report.OutputTriangles < naiveRes.Report.OutputTriangles) {
		t.Fatalf("expected greedy tris (%d) < non-greedy tris (%d)", greedyRes.Report.OutputTriangles, naiveRes.Report.OutputTriangles)
	}
	if naiveRes.Report.OutputQuads != 6*64 {
		t.Fatalf("expected non-greedy visible quads 384, got %d", naiveRes.Report.OutputQuads)
	}
	if r.PaletteSize != 1 {
		t.Fatalf("expected 1 palette color for solid red cube, got %d", r.PaletteSize)
	}

	// Verify exact axis-aligned outward normals, CCW winding, UVs, and sampled COLOR_0.
	part := greedyRes.Built.Drawables[0].Parts[0]
	m := part.Mesh
	if len(m.Positions) != 24 || len(m.Normals) != 24 || len(m.UVs) != 24 || len(part.VertexColors) != 24 {
		t.Fatalf("unexpected attribute lengths: pos=%d norm=%d uv=%d vc=%d", len(m.Positions), len(m.Normals), len(m.UVs), len(part.VertexColors))
	}
	for i := 0; i < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		n := m.Normals[m.Indices[i]]
		ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
		ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
		cr := math3d.Vec3{
			X: ab.Y*ac.Z - ab.Z*ac.Y,
			Y: ab.Z*ac.X - ab.X*ac.Z,
			Z: ab.X*ac.Y - ab.Y*ac.X,
		}
		if dot := cr.X*n.X + cr.Y*n.Y + cr.Z*n.Z; !(dot > 0) {
			t.Fatalf("triangle %d has inward winding: cross·normal = %v", i/3, dot)
		}
	}
	vc := part.VertexColors[0]
	if math.Abs(float64(vc.X-red.X)) > 0.01 || math.Abs(float64(vc.Y-red.Y)) > 0.01 || math.Abs(float64(vc.Z-red.Z)) > 0.01 {
		t.Fatalf("sampled COLOR_0 = %v, want ~%v", vc, red)
	}
}

func TestVoxelizeSolidVsHollow(t *testing.T) {
	cube := buildVoxelTestBoxes([][6]float32{{0, 0, 0, 2, 2, 2}}, nil)

	solidRes, err := VoxelizeBuilt(cube, VoxelizeOptions{Resolution: 8, Solid: true, Greedy: false})
	if err != nil {
		t.Fatalf("solid: %v", err)
	}
	hollowRes, err := VoxelizeBuilt(cube, VoxelizeOptions{Resolution: 8, Solid: false, Greedy: false})
	if err != nil {
		t.Fatalf("hollow: %v", err)
	}
	if solidRes.Report.InteriorVoxelCount == 0 {
		t.Fatalf("expected solid fill to populate interior voxels")
	}
	if hollowRes.Report.InteriorVoxelCount != 0 {
		t.Fatalf("expected hollow mode to have 0 interior voxels, got %d", hollowRes.Report.InteriorVoxelCount)
	}
	if !(solidRes.Report.VisibleQuads < hollowRes.Report.VisibleQuads) {
		t.Fatalf("expected solid cube visible quads (%d) < hollow cube visible quads (%d)", solidRes.Report.VisibleQuads, hollowRes.Report.VisibleQuads)
	}
}

func TestVoxelizeSphere_GreedyReduction(t *testing.T) {
	sphere := buildTestUVSphereBuilt(1.0, 16, 24, false)

	greedyRes, err := VoxelizeBuilt(sphere, VoxelizeOptions{Resolution: 16, Solid: true, Greedy: true})
	if err != nil {
		t.Fatalf("greedy sphere: %v", err)
	}
	nonGreedyRes, err := VoxelizeBuilt(sphere, VoxelizeOptions{Resolution: 16, Solid: true, Greedy: false})
	if err != nil {
		t.Fatalf("non-greedy sphere: %v", err)
	}
	if !(greedyRes.Report.OutputTriangles < nonGreedyRes.Report.OutputTriangles) {
		t.Fatalf("expected greedy sphere tris (%d) < non-greedy (%d)", greedyRes.Report.OutputTriangles, nonGreedyRes.Report.OutputTriangles)
	}
	if !(greedyRes.Report.TriReductionPercent > 60.0) {
		t.Fatalf("expected >60%% triangle reduction vs naive cubes, got %.2f%%", greedyRes.Report.TriReductionPercent)
	}
}

func TestVoxelizePaletteQuantization(t *testing.T) {
	sphere := buildTestUVSphereBuilt(1.0, 20, 32, true)

	exactRes, err := VoxelizeBuilt(sphere, VoxelizeOptions{Resolution: 16, Solid: true, Greedy: true, Palette: 0})
	if err != nil {
		t.Fatalf("exact palette: %v", err)
	}
	if exactRes.Report.PaletteSize <= 8 {
		t.Fatalf("expected gradient sphere to have >8 exact colors, got %d", exactRes.Report.PaletteSize)
	}

	quantRes, err := VoxelizeBuilt(sphere, VoxelizeOptions{Resolution: 16, Solid: true, Greedy: true, Palette: 8})
	if err != nil {
		t.Fatalf("quantized palette: %v", err)
	}
	if quantRes.Report.PaletteSize < 2 || quantRes.Report.PaletteSize > 8 {
		t.Fatalf("expected palette size in [2, 8], got %d", quantRes.Report.PaletteSize)
	}

	// Verify emitted vertex colors contain at most 8 distinct RGB values.
	seen := make(map[[3]uint8]struct{})
	for _, c := range quantRes.Built.Drawables[0].Parts[0].VertexColors {
		k := [3]uint8{
			uint8(math.Round(float64(c.X) * 255)),
			uint8(math.Round(float64(c.Y) * 255)),
			uint8(math.Round(float64(c.Z) * 255)),
		}
		seen[k] = struct{}{}
	}
	if len(seen) > 8 {
		t.Fatalf("expected <=8 distinct emitted RGB colors, got %d", len(seen))
	}
}

func TestVoxelizeBakedAO_ConcaveLCorner(t *testing.T) {
	// L-shaped mesh: horizontal slab + vertical wall forming a 90-degree concave inner crease.
	lShape := buildVoxelTestBoxes([][6]float32{
		{0, 0, 0, 2, 0.5, 2},
		{0, 0.5, 0, 0.5, 2, 2},
	}, []math3d.Vec4{
		{X: 1, Y: 1, Z: 1, W: 1},
		{X: 1, Y: 1, Z: 1, W: 1},
	})

	noAO, err := VoxelizeBuilt(lShape, VoxelizeOptions{Resolution: 8, Solid: true, Greedy: true, BakedAO: false})
	if err != nil {
		t.Fatalf("no-ao: %v", err)
	}
	withAO, err := VoxelizeBuilt(lShape, VoxelizeOptions{Resolution: 8, Solid: true, Greedy: true, BakedAO: true})
	if err != nil {
		t.Fatalf("with-ao: %v", err)
	}

	for i, c := range noAO.Built.Drawables[0].Parts[0].VertexColors {
		if c.X < 0.99 || c.Y < 0.99 || c.Z < 0.99 {
			t.Fatalf("without -baked-ao, expected unoccluded white at vert %d, got %v", i, c)
		}
	}

	part := withAO.Built.Drawables[0].Parts[0]
	minLuma := float32(2.0)
	maxLuma := float32(0.0)
	darkVerts := 0
	brightVerts := 0
	for _, c := range part.VertexColors {
		luma := (c.X + c.Y + c.Z) / 3.0
		if luma < minLuma {
			minLuma = luma
		}
		if luma > maxLuma {
			maxLuma = luma
		}
		if luma < 0.85 {
			darkVerts++
		}
		if luma > 0.99 {
			brightVerts++
		}
	}
	if darkVerts == 0 {
		t.Fatalf("expected concave L-corner to produce darkened AO vertices (minLuma=%v)", minLuma)
	}
	if brightVerts == 0 {
		t.Fatalf("expected outer flat faces to remain unoccluded (maxLuma=%v)", maxLuma)
	}
	if !(minLuma < maxLuma-0.15) {
		t.Fatalf("expected significant AO contrast between concave crease (%v) and flat face (%v)", minLuma, maxLuma)
	}
}

func TestVoxelizeGLBRoundTripAndDeterminism(t *testing.T) {
	sphere := buildTestUVSphereBuilt(1.0, 14, 20, true)
	opts := VoxelizeOptions{
		Resolution: 12,
		Solid:      true,
		Greedy:     true,
		Palette:    16,
		BakedAO:    true,
		Name:       "det_sphere",
	}

	res1, err := VoxelizeBuilt(sphere, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	res2, err := VoxelizeBuilt(sphere, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if res1.Report != res2.Report {
		t.Fatalf("non-deterministic report:\n1: %+v\n2: %+v", res1.Report, res2.Report)
	}

	glb1, err := EncodeVoxelGLB(res1.Built)
	if err != nil {
		t.Fatalf("encode glb 1: %v", err)
	}
	glb2, err := EncodeVoxelGLB(res2.Built)
	if err != nil {
		t.Fatalf("encode glb 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("encoded GLB is not byte-deterministic (len1=%d len2=%d)", len(glb1), len(glb2))
	}

	glbPath := filepath.Join(t.TempDir(), "det_sphere.glb")
	if err := os.WriteFile(glbPath, glb1, 0o644); err != nil {
		t.Fatalf("write GLB: %v", err)
	}
	reloaded := loadTestGLBScene(t, glbPath).Built
	if len(reloaded.Drawables) != 1 || len(reloaded.Drawables[0].Parts) != 1 {
		t.Fatalf("unexpected reloaded drawables/parts: %d", len(reloaded.Drawables))
	}
	rp := reloaded.Drawables[0].Parts[0]
	if len(rp.Mesh.Positions) != res1.Report.OutputVertices {
		t.Fatalf("reloaded vertex count %d != %d", len(rp.Mesh.Positions), res1.Report.OutputVertices)
	}
	if len(rp.Mesh.Indices)/3 != res1.Report.OutputTriangles {
		t.Fatalf("reloaded triangle count %d != %d", len(rp.Mesh.Indices)/3, res1.Report.OutputTriangles)
	}
	if len(rp.VertexColors) != len(rp.Mesh.Positions) {
		t.Fatalf("expected reloaded COLOR_0 vertex colors (%d), got %d", len(rp.Mesh.Positions), len(rp.VertexColors))
	}
}
