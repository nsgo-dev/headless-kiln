package authormorph

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makePlanarTestGrid builds an n x n subdivided flat grid on the XZ plane over [x0,x0+w] x [z0,z0+d] at y=0 with +Y normals and linear UVs.
func makePlanarTestGrid(nx, nz int, x0, z0, w, d float32) render3d.Mesh {
	vertsX := nx + 1
	vertsZ := nz + 1
	pos := make([]math3d.Vec3, 0, vertsX*vertsZ)
	nrm := make([]math3d.Vec3, 0, vertsX*vertsZ)
	uv := make([]math3d.Vec2, 0, vertsX*vertsZ)
	for iz := range vertsZ {
		fz := float32(iz) / float32(nz)
		for ix := range vertsX {
			fx := float32(ix) / float32(nx)
			pos = append(pos, math3d.Vec3{X: x0 + fx*w, Y: 0, Z: z0 + fz*d})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uv = append(uv, math3d.Vec2{X: fx, Y: fz})
		}
	}
	idx := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*vertsX + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*vertsX + ix)
			v11 := v01 + 1
			// CCW winding when viewed from +Y: (v00, v01, v11) and (v00, v11, v10).
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

// makePlanarTestSubdivCube builds a cube of side size where each of its 6 faces is an n x n grid.
func makePlanarTestSubdivCube(size float32, n int) render3d.Mesh {
	h := size * 0.5
	type faceDef struct {
		origin math3d.Vec3
		uAxis  math3d.Vec3
		vAxis  math3d.Vec3
		normal math3d.Vec3
	}
	faces := []faceDef{
		// +Y: u=+X, v=-Z -> u x v = +Y
		{math3d.Vec3{X: -h, Y: h, Z: h}, math3d.Vec3{X: size}, math3d.Vec3{Z: -size}, math3d.Vec3{Y: 1}},
		// -Y: u=+X, v=+Z -> u x v = -Y
		{math3d.Vec3{X: -h, Y: -h, Z: -h}, math3d.Vec3{X: size}, math3d.Vec3{Z: size}, math3d.Vec3{Y: -1}},
		// +Z: u=+X, v=+Y -> u x v = +Z
		{math3d.Vec3{X: -h, Y: -h, Z: h}, math3d.Vec3{X: size}, math3d.Vec3{Y: size}, math3d.Vec3{Z: 1}},
		// -Z: u=-X, v=+Y -> u x v = -Z
		{math3d.Vec3{X: h, Y: -h, Z: -h}, math3d.Vec3{X: -size}, math3d.Vec3{Y: size}, math3d.Vec3{Z: -1}},
		// +X: u=-Z, v=+Y -> u x v = +X
		{math3d.Vec3{X: h, Y: -h, Z: h}, math3d.Vec3{Z: -size}, math3d.Vec3{Y: size}, math3d.Vec3{X: 1}},
		// -X: u=+Z, v=+Y -> u x v = -X
		{math3d.Vec3{X: -h, Y: -h, Z: -h}, math3d.Vec3{Z: size}, math3d.Vec3{Y: size}, math3d.Vec3{X: -1}},
	}

	var pos, nrm []math3d.Vec3
	var uv []math3d.Vec2
	var idx []uint32

	stride := n + 1
	for _, f := range faces {
		base := uint32(len(pos))
		for iv := range stride {
			fv := float32(iv) / float32(n)
			for iu := range stride {
				fu := float32(iu) / float32(n)
				p := math3d.Vec3{
					X: f.origin.X + f.uAxis.X*fu + f.vAxis.X*fv,
					Y: f.origin.Y + f.uAxis.Y*fu + f.vAxis.Y*fv,
					Z: f.origin.Z + f.uAxis.Z*fu + f.vAxis.Z*fv,
				}
				pos = append(pos, p)
				nrm = append(nrm, f.normal)
				uv = append(uv, math3d.Vec2{X: fu, Y: fv})
			}
		}
		for iv := range n {
			for iu := range n {
				v00 := base + uint32(iv*stride+iu)
				v10 := v00 + 1
				v01 := base + uint32((iv+1)*stride+iu)
				v11 := v01 + 1
				idx = append(idx, v00, v10, v11, v00, v11, v01)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func planarTestMeshBounds(m render3d.Mesh) ([3]float64, [3]float64) {
	p0 := m.Positions[0]
	mn := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
	mx := mn
	for _, p := range m.Positions[1:] {
		mn[0], mn[1], mn[2] = min(mn[0], float64(p.X)), min(mn[1], float64(p.Y)), min(mn[2], float64(p.Z))
		mx[0], mx[1], mx[2] = max(mx[0], float64(p.X)), max(mx[1], float64(p.Y)), max(mx[2], float64(p.Z))
	}
	return mn, mx
}

func planarTestTotalArea(m render3d.Mesh) float64 {
	var total float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		_, area := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		total += area
	}
	return total
}

func TestPlanarDecimateSubdividedFlatGrid(t *testing.T) {
	grid := makePlanarTestGrid(4, 4, 0, 0, 1, 1)
	if len(grid.Positions) != 25 || len(grid.Indices)/3 != 32 {
		t.Fatalf("unexpected input grid: verts=%d tris=%d", len(grid.Positions), len(grid.Indices)/3)
	}

	out, rep, err := authormeshdecimate.PlanarDecimateMesh(grid, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: true,
	})
	if err != nil {
		t.Fatalf("PlanarDecimateMesh: %v", err)
	}
	if rep.VerticesBefore != 25 || rep.VerticesAfter != 4 {
		t.Fatalf("vertices before/after = %d -> %d, want 25 -> 4", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.TrianglesBefore != 32 || rep.TrianglesAfter != 2 {
		t.Fatalf("triangles before/after = %d -> %d, want 32 -> 2", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.PlanarRegions != 1 || rep.RegionsSimplified != 1 || rep.RegionsSkipped != 0 {
		t.Fatalf("unexpected regions: %+v", rep)
	}
	if math.Abs(rep.ReductionPct-93.75) > 1e-6 {
		t.Fatalf("reductionPct = %v, want 93.75", rep.ReductionPct)
	}

	mn, mx := planarTestMeshBounds(out)
	if math.Abs(mn[0]) > 1e-5 || math.Abs(mn[1]) > 1e-5 || math.Abs(mn[2]) > 1e-5 ||
		math.Abs(mx[0]-1) > 1e-5 || math.Abs(mx[1]) > 1e-5 || math.Abs(mx[2]-1) > 1e-5 {
		t.Fatalf("bounds changed: min=%v max=%v", mn, mx)
	}
	if area := planarTestTotalArea(out); math.Abs(area-1.0) > 1e-5 {
		t.Fatalf("area = %v, want 1.0", area)
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("tangents len=%d, want %d", len(out.Tangents), len(out.Positions))
	}

	// Verify +Y normals and exact corner UVs.
	for i, p := range out.Positions {
		n := out.Normals[i]
		if math.Abs(float64(n.X)) > 1e-5 || math.Abs(float64(n.Y)-1) > 1e-5 || math.Abs(float64(n.Z)) > 1e-5 {
			t.Fatalf("vert %d normal = %v, want (0,1,0)", i, n)
		}
		u := out.UVs[i]
		if math.Abs(float64(u.X-p.X)) > 1e-5 || math.Abs(float64(u.Y-p.Z)) > 1e-5 {
			t.Fatalf("vert %d uv = %v, want (%v,%v)", i, u, p.X, p.Z)
		}
	}
	for i := 0; i < len(out.Indices); i += 3 {
		fn, _ := authormeshchair.TriNormal64(out.Positions[out.Indices[i]], out.Positions[out.Indices[i+1]], out.Positions[out.Indices[i+2]])
		if fn[1] < 0.999 {
			t.Fatalf("tri %d geometric normal = %v, want +Y", i/3, fn)
		}
	}
}

func TestPlanarDecimateSubdividedCube(t *testing.T) {
	cube := makePlanarTestSubdivCube(2.0, 4)
	if len(cube.Indices)/3 != 192 {
		t.Fatalf("unexpected cube tris=%d, want 192", len(cube.Indices)/3)
	}

	out, rep, err := authormeshdecimate.PlanarDecimateMesh(cube, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: true,
	})
	if err != nil {
		t.Fatalf("PlanarDecimateMesh: %v", err)
	}
	if rep.TrianglesBefore != 192 || rep.TrianglesAfter != 12 {
		t.Fatalf("triangles = %d -> %d, want 192 -> 12", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.PlanarRegions != 6 || rep.RegionsSimplified != 6 || rep.RegionsSkipped != 0 {
		t.Fatalf("unexpected regions: %+v", rep)
	}
	if len(out.Positions) != 24 {
		t.Fatalf("verts = %d, want 24 (4 corners x 6 sharp faces)", len(out.Positions))
	}

	mn, mx := planarTestMeshBounds(out)
	for axis := range 3 {
		if math.Abs(mn[axis]+1) > 1e-5 || math.Abs(mx[axis]-1) > 1e-5 {
			t.Fatalf("cube bounds mismatch on axis %d: [%v, %v]", axis, mn[axis], mx[axis])
		}
	}
	if area := planarTestTotalArea(out); math.Abs(area-24.0) > 1e-4 {
		t.Fatalf("cube surface area = %v, want 24.0", area)
	}

	// Verify every triangle's geometric normal matches its vertices' outward normal.
	for i := 0; i < len(out.Indices); i += 3 {
		i0, i1, i2 := out.Indices[i], out.Indices[i+1], out.Indices[i+2]
		fn, _ := authormeshchair.TriNormal64(out.Positions[i0], out.Positions[i1], out.Positions[i2])
		vn := out.Normals[i0]
		dot := fn[0]*float64(vn.X) + fn[1]*float64(vn.Y) + fn[2]*float64(vn.Z)
		if dot < 0.999 {
			t.Fatalf("tri %d normal mismatch: fn=%v vn=%v dot=%v", i/3, fn, vn, dot)
		}
	}
}

func TestPlanarDecimateConcaveLShape(t *testing.T) {
	// Build an 8x8 grid over [0,2]x[0,2], omitting the top-right quadrant [1,2]x[1,2] to form a subdivided L-shape (area = 3.0).
	const n = 8
	const stride = n + 1
	pos := make([]math3d.Vec3, 0, stride*stride)
	nrm := make([]math3d.Vec3, 0, stride*stride)
	uv := make([]math3d.Vec2, 0, stride*stride)
	for iz := range stride {
		fz := float32(iz) / float32(n)
		for ix := range stride {
			fx := float32(ix) / float32(n)
			pos = append(pos, math3d.Vec3{X: fx * 2, Y: 0, Z: fz * 2})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uv = append(uv, math3d.Vec2{X: fx, Y: fz})
		}
	}
	var idx []uint32
	for iz := range n {
		for ix := range n {
			if ix >= n/2 && iz >= n/2 {
				continue // concave notch
			}
			v00 := uint32(iz*stride + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*stride + ix)
			v11 := v01 + 1
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	mesh := render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
	if len(idx)/3 != 96 {
		t.Fatalf("unexpected L-shape input tris=%d, want 96", len(idx)/3)
	}

	out, rep, err := authormeshdecimate.PlanarDecimateMesh(mesh, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: true,
	})
	if err != nil {
		t.Fatalf("PlanarDecimateMesh: %v", err)
	}
	// A 6-vertex L-shape triangulates cleanly to 4 triangles.
	if rep.TrianglesAfter != 4 || rep.VerticesAfter != 6 {
		t.Fatalf("L-shape after = %d verts, %d tris, want 6 verts, 4 tris (rep=%+v)", rep.VerticesAfter, rep.TrianglesAfter, rep)
	}
	if area := planarTestTotalArea(out); math.Abs(area-3.0) > 1e-5 {
		t.Fatalf("L-shape area = %v, want 3.0", area)
	}

	// Ensure no emitted triangle centroid lies inside the concave notch (x > 1 && z > 1).
	for i := 0; i < len(out.Indices); i += 3 {
		a := out.Positions[out.Indices[i]]
		b := out.Positions[out.Indices[i+1]]
		c := out.Positions[out.Indices[i+2]]
		cx := (a.X + b.X + c.X) / 3
		cz := (a.Z + b.Z + c.Z) / 3
		if cx > 1.0+1e-4 && cz > 1.0+1e-4 {
			t.Fatalf("triangle %d covers concave notch: centroid=(%v, %v)", i/3, cx, cz)
		}
		fn, _ := authormeshchair.TriNormal64(a, b, c)
		if fn[1] < 0.999 {
			t.Fatalf("triangle %d normal = %v, want +Y", i/3, fn)
		}
	}
}

func TestPlanarDecimateDelimitUVSeam(t *testing.T) {
	// Two adjacent 2x2 grids on [0, 0.5] and [0.5, 1.0] sharing the x=0.5 spatial seam,
	// with discontinuous UVs across x=0.5 (left U in [0, 0.3], right U in [0.7, 1.0]).
	left := makePlanarTestGrid(2, 2, 0, 0, 0.5, 1.0)
	for i := range left.UVs {
		left.UVs[i].X *= 0.3
	}
	right := makePlanarTestGrid(2, 2, 0.5, 0, 0.5, 1.0)
	for i := range right.UVs {
		right.UVs[i].X = 0.7 + right.UVs[i].X*0.3
	}

	offset := uint32(len(left.Positions))
	combined := render3d.Mesh{
		Positions: append(append([]math3d.Vec3{}, left.Positions...), right.Positions...),
		Normals:   append(append([]math3d.Vec3{}, left.Normals...), right.Normals...),
		UVs:       append(append([]math3d.Vec2{}, left.UVs...), right.UVs...),
		Indices:   append([]uint32{}, left.Indices...),
	}
	for _, vi := range right.Indices {
		combined.Indices = append(combined.Indices, vi+offset)
	}

	// With DelimitUV=true, the UV seam must be preserved (2 regions -> 4 triangles, 8 vertices).
	outDelim, repDelim, err := authormeshdecimate.PlanarDecimateMesh(combined, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: true,
	})
	if err != nil {
		t.Fatalf("DelimitUV=true: %v", err)
	}
	if repDelim.PlanarRegions != 2 || repDelim.RegionsSimplified != 2 || repDelim.TrianglesAfter != 4 || repDelim.VerticesAfter != 8 {
		t.Fatalf("DelimitUV=true unexpected report: %+v", repDelim)
	}
	if area := planarTestTotalArea(outDelim); math.Abs(area-1.0) > 1e-5 {
		t.Fatalf("DelimitUV=true area = %v, want 1.0", area)
	}

	// With DelimitUV=false, both halves merge across the seam (1 region -> 2 triangles, 4 vertices).
	_, repMerged, err := authormeshdecimate.PlanarDecimateMesh(combined, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: false,
	})
	if err != nil {
		t.Fatalf("DelimitUV=false: %v", err)
	}
	if repMerged.PlanarRegions != 1 || repMerged.RegionsSimplified != 1 || repMerged.TrianglesAfter != 2 || repMerged.VerticesAfter != 4 {
		t.Fatalf("DelimitUV=false unexpected report: %+v", repMerged)
	}
}

func TestPlanarDecimateRegionWithHoleFallback(t *testing.T) {
	// 3x3 grid with the center cell removed -> hollow frame with an interior hole (16 triangles).
	const n = 3
	const stride = n + 1
	pos := make([]math3d.Vec3, 0, stride*stride)
	nrm := make([]math3d.Vec3, 0, stride*stride)
	uv := make([]math3d.Vec2, 0, stride*stride)
	for iz := range stride {
		for ix := range stride {
			pos = append(pos, math3d.Vec3{X: float32(ix), Y: 0, Z: float32(iz)})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uv = append(uv, math3d.Vec2{X: float32(ix) / n, Y: float32(iz) / n})
		}
	}
	var idx []uint32
	for iz := range n {
		for ix := range n {
			if ix == 1 && iz == 1 {
				continue // interior hole
			}
			v00 := uint32(iz*stride + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*stride + ix)
			v11 := v01 + 1
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	mesh := render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}

	out, rep, err := authormeshdecimate.PlanarDecimateMesh(mesh, authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:  authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV: true,
	})
	if err != nil {
		t.Fatalf("PlanarDecimateMesh hole: %v", err)
	}
	if rep.PlanarRegions != 1 || rep.RegionsSimplified != 0 || rep.RegionsSkipped != 1 {
		t.Fatalf("expected hole region skipped, got %+v", rep)
	}
	if rep.TrianglesAfter != 16 || math.Abs(planarTestTotalArea(out)-8.0) > 1e-5 {
		t.Fatalf("hole geometry altered: tris=%d area=%v", rep.TrianglesAfter, planarTestTotalArea(out))
	}
}

func TestPlanarDecimateGLBRoundTripAndDeterminism(t *testing.T) {
	makeBuilt := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("cube")
		root.AddChild(node)
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"cube": node},
			Drawables: []*scenemodel.Drawable{
				{
					Node:   node,
					Object: "cube",
					Parts: []scenemodel.Part{
						{
							MeshID:     1,
							MaterialID: 1,
							Mesh:       makePlanarTestSubdivCube(1.0, 4),
							Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.5},
						},
					},
				},
			},
		}
	}

	opts := authormeshdecimate.PlanarDecimateOptions{
		AngleDeg:      authormeshdecimate.DefaultPlanarAngleDeg,
		DelimitUV:     true,
		RecalcNormals: true,
	}

	b1 := makeBuilt()
	rep1, err := authormeshdecimate.PlanarDecimateBuilt(b1, opts)
	if err != nil {
		t.Fatalf("PlanarDecimateBuilt 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2 := makeBuilt()
	rep2, err := authormeshdecimate.PlanarDecimateBuilt(b2, opts)
	if err != nil {
		t.Fatalf("PlanarDecimateBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB missing mesh primitives")
	}
	prim := doc.Meshes[0].Primitives[0]
	if gotTris := len(prim.Indices) / 3; gotTris != 12 {
		t.Fatalf("round-trip GLB tris = %d, want 12", gotTris)
	}
}
