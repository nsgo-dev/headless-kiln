package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mcrsMakeBuilt(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mcrsMakeSharedCube builds a unit cube [-1,1]^3 with only 8 shared vertices and 12 triangles (CCW outward).
func mcrsMakeSharedCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -1, Y: -1, Z: -1}, // 0
		{X: 1, Y: -1, Z: -1},  // 1
		{X: 1, Y: 1, Z: -1},   // 2
		{X: -1, Y: 1, Z: -1},  // 3
		{X: -1, Y: -1, Z: 1},  // 4
		{X: 1, Y: -1, Z: 1},   // 5
		{X: 1, Y: 1, Z: 1},    // 6
		{X: -1, Y: 1, Z: 1},   // 7
	}
	idx := []uint32{
		// +Z (front)
		4, 5, 6, 4, 6, 7,
		// -Z (back)
		1, 0, 3, 1, 3, 2,
		// +X (right)
		5, 1, 2, 5, 2, 6,
		// -X (left)
		0, 4, 7, 0, 7, 3,
		// +Y (top)
		7, 6, 2, 7, 2, 3,
		// -Y (bottom)
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions: pos,
		Indices:   idx,
	}
}

// mcrsMakeClosedCylinder builds a closed cylinder centered at the origin along Y with shared rim vertices.
func mcrsMakeClosedCylinder(segs int, radius, height float64) render3d.Mesh {
	halfH := float32(height * 0.5)
	pos := make([]math3d.Vec3, 0, segs*2+2)
	// 0..segs-1: bottom ring; segs..2*segs-1: top ring
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		x := float32(radius * math.Cos(a))
		z := float32(radius * math.Sin(a))
		pos = append(pos, math3d.Vec3{X: x, Y: -halfH, Z: z})
	}
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		x := float32(radius * math.Cos(a))
		z := float32(radius * math.Sin(a))
		pos = append(pos, math3d.Vec3{X: x, Y: halfH, Z: z})
	}
	botCenter := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: -halfH, Z: 0})
	topCenter := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: halfH, Z: 0})

	idx := make([]uint32, 0, segs*12)
	for i := range segs {
		next := (i + 1) % segs
		b0 := uint32(i)
		b1 := uint32(next)
		t0 := uint32(segs + i)
		t1 := uint32(segs + next)

		// Side wall (CCW outward: normal points radially outward)
		idx = append(idx, b0, t0, t1, b0, t1, b1)
		// Top cap (CCW looking from +Y -> normal +Y)
		idx = append(idx, topCenter, t1, t0)
		// Bottom cap (CCW looking from -Y -> normal -Y)
		idx = append(idx, botCenter, b0, b1)
	}
	return render3d.Mesh{
		Positions: pos,
		Indices:   idx,
	}
}

func TestMeshCreaseCubeSharpAndSmooth(t *testing.T) {
	// 1. Cube with AngleDeg = 30: sharp 90-degree edges, smooth diagonals, strictly axis-aligned normals.
	bSharp := mcrsMakeBuilt(mcrsMakeSharedCube())
	opts := DefaultMeshCreaseOptions()
	opts.AngleDeg = 30.0
	rep, err := CreaseMeshBuilt(bSharp, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt sharp: %v", err)
	}
	if rep.PrimitivesProcessed != 1 || rep.Triangles != 12 || rep.VerticesBefore != 8 || rep.VerticesAfter != 24 {
		t.Fatalf("unexpected sharp cube report: %+v", rep)
	}
	if rep.CreaseEdges != 12 || rep.SmoothEdges != 6 {
		t.Fatalf("want CreaseEdges=12 SmoothEdges=6, got crease=%d smooth=%d", rep.CreaseEdges, rep.SmoothEdges)
	}

	mesh := &bSharp.Drawables[0].Parts[0].Mesh
	if len(mesh.Normals) != len(mesh.Positions) {
		t.Fatalf("normals length %d != positions %d", len(mesh.Normals), len(mesh.Positions))
	}
	for i, nv := range mesh.Normals {
		ax := math.Abs(float64(nv.X))
		ay := math.Abs(float64(nv.Y))
		az := math.Abs(float64(nv.Z))
		// Strictly axis-aligned: one component == 1, the other two == 0.
		ones := 0
		zeros := 0
		for _, c := range []float64{ax, ay, az} {
			if math.Abs(c-1.0) < 1e-5 {
				ones++
			} else if c < 1e-5 {
				zeros++
			}
		}
		if ones != 1 || zeros != 2 {
			t.Fatalf("vertex %d normal (%v,%v,%v) is not strictly axis-aligned", i, nv.X, nv.Y, nv.Z)
		}
	}

	// 2. Same cube with AngleDeg = 180: zero crease edges, 8 vertices, smooth diagonal normals.
	bSmooth := mcrsMakeBuilt(mcrsMakeSharedCube())
	opts.AngleDeg = 180.0
	repSmooth, err := CreaseMeshBuilt(bSmooth, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt smooth: %v", err)
	}
	if repSmooth.CreaseEdges != 0 || repSmooth.SmoothEdges != 18 {
		t.Fatalf("want CreaseEdges=0 SmoothEdges=18, got crease=%d smooth=%d", repSmooth.CreaseEdges, repSmooth.SmoothEdges)
	}
	if repSmooth.VerticesAfter != 8 {
		t.Fatalf("want 8 smooth cube vertices, got %d", repSmooth.VerticesAfter)
	}
	invSqrt3 := 1.0 / math.Sqrt(3.0)
	sMesh := &bSmooth.Drawables[0].Parts[0].Mesh
	for i, nv := range sMesh.Normals {
		p := sMesh.Positions[i]
		wantX := math.Copysign(invSqrt3, float64(p.X))
		wantY := math.Copysign(invSqrt3, float64(p.Y))
		wantZ := math.Copysign(invSqrt3, float64(p.Z))
		if math.Abs(float64(nv.X)-wantX) > 1e-4 || math.Abs(float64(nv.Y)-wantY) > 1e-4 || math.Abs(float64(nv.Z)-wantZ) > 1e-4 {
			t.Fatalf("vertex %d smooth normal (%v,%v,%v), want (%.4f,%.4f,%.4f)", i, nv.X, nv.Y, nv.Z, wantX, wantY, wantZ)
		}
	}
}

func TestMeshCreaseFlatAngleZero(t *testing.T) {
	// Cylinder with AngleDeg = 0 produces completely flat shading: every triangle's
	// three vertex normals must match its own geometric face normal.
	b := mcrsMakeBuilt(mcrsMakeClosedCylinder(16, 1.0, 2.0))
	opts := DefaultMeshCreaseOptions()
	opts.AngleDeg = 0.0
	rep, err := CreaseMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt flat: %v", err)
	}
	if rep.CreaseEdges <= 0 {
		t.Fatalf("expected positive crease edges for flat cylinder, got %d", rep.CreaseEdges)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	tc := len(m.Indices) / 3
	for tri := range tc {
		i0, i1, i2 := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
		p0 := mcrsVec3To64(m.Positions[i0])
		p1 := mcrsVec3To64(m.Positions[i1])
		p2 := mcrsVec3To64(m.Positions[i2])
		fn, ok := mcrsNormalize3(mcrsCross3(mcrsSub3(p1, p0), mcrsSub3(p2, p0)))
		if !ok {
			continue
		}
		for _, vi := range []uint32{i0, i1, i2} {
			nv := mcrsVec3To64(m.Normals[vi])
			if mcrsDot3(nv, fn) < 0.9999 {
				t.Fatalf("tri %d vertex %d normal %v does not match flat face normal %v", tri, vi, nv, fn)
			}
		}
	}
}

func TestMeshCreaseCylinderAutoSmooth(t *testing.T) {
	const segs = 24
	b := mcrsMakeBuilt(mcrsMakeClosedCylinder(segs, 1.0, 2.0))
	opts := DefaultMeshCreaseOptions()
	opts.AngleDeg = 45.0
	rep, err := CreaseMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt cylinder: %v", err)
	}
	// Top rim (24) + bottom rim (24) = 48 crease edges; side wall (15 deg <= 45 deg) and caps (0 deg) are smooth.
	if rep.CreaseEdges != segs*2 {
		t.Fatalf("want %d rim crease edges, got %d", segs*2, rep.CreaseEdges)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	tc := len(m.Indices) / 3
	sideChecked := 0
	capChecked := 0
	for tri := range tc {
		i0, i1, i2 := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
		p0 := mcrsVec3To64(m.Positions[i0])
		p1 := mcrsVec3To64(m.Positions[i1])
		p2 := mcrsVec3To64(m.Positions[i2])
		fn, _ := mcrsNormalize3(mcrsCross3(mcrsSub3(p1, p0), mcrsSub3(p2, p0)))

		if math.Abs(fn[1]) > 0.9 {
			// Cap triangle: all 3 vertex normals must be strictly (0, ±1, 0).
			signY := math.Copysign(1.0, fn[1])
			for _, vi := range []uint32{i0, i1, i2} {
				nv := m.Normals[vi]
				if math.Abs(float64(nv.X)) > 1e-5 || math.Abs(float64(nv.Z)) > 1e-5 || math.Abs(float64(nv.Y)-signY) > 1e-5 {
					t.Fatalf("cap vertex %d normal (%v,%v,%v), want (0,%v,0)", vi, nv.X, nv.Y, nv.Z, signY)
				}
			}
			capChecked++
		} else {
			// Side wall triangle: vertex normals must be smooth radial vectors (x, 0, z) / r.
			for _, vi := range []uint32{i0, i1, i2} {
				p := m.Positions[vi]
				nv := m.Normals[vi]
				r := math.Hypot(float64(p.X), float64(p.Z))
				wantX := float64(p.X) / r
				wantZ := float64(p.Z) / r
				if math.Abs(float64(nv.Y)) > 1e-4 || math.Abs(float64(nv.X)-wantX) > 1e-3 || math.Abs(float64(nv.Z)-wantZ) > 1e-3 {
					t.Fatalf("side vertex %d normal (%v,%v,%v), want radial (%.4f,0,%.4f)", vi, nv.X, nv.Y, nv.Z, wantX, wantZ)
				}
			}
			sideChecked++
		}
	}
	if sideChecked != segs*2 || capChecked != segs*2 {
		t.Fatalf("unexpected triangle counts: side=%d cap=%d", sideChecked, capChecked)
	}
}

func TestMeshCreaseUVSeamsAndTangents(t *testing.T) {
	// Two coplanar triangles sharing an edge with split UV seam (U=0 vs U=1) and existing TANGENT.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, // coincident with 0, different UV
			{X: 1, Y: 1, Z: 0}, // coincident with 2, different UV
			{X: 0, Y: 1, Z: 0},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 0.5, Y: 0},
			{X: 0.5, Y: 1},
			{X: 1.0, Y: 0}, // UV seam
			{X: 1.0, Y: 1}, // UV seam
			{X: 0.5, Y: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}

	bKeep := mcrsMakeBuilt(m)
	opts := DefaultMeshCreaseOptions()
	opts.PreserveUVSeams = true
	opts.RecomputeTangents = true
	repKeep, err := CreaseMeshBuilt(bKeep, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt preserve UV: %v", err)
	}
	if repKeep.VerticesAfter != 6 {
		t.Fatalf("expected UV seam to keep 6 distinct vertices, got %d", repKeep.VerticesAfter)
	}
	outM := &bKeep.Drawables[0].Parts[0].Mesh
	if len(outM.Tangents) != len(outM.Positions) {
		t.Fatalf("expected tangents preserved and recomputed")
	}
	for i, tg := range outM.Tangents {
		nv := mcrsVec3To64(outM.Normals[i])
		tv := [3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}
		if math.Abs(mcrsLen3(tv)-1.0) > 1e-4 || math.Abs(mcrsDot3(nv, tv)) > 1e-4 {
			t.Fatalf("vertex %d tangent %v not orthonormal to normal %v", i, tg, nv)
		}
	}

	// With PreserveUVSeams = false, coincident vertices merge to 4.
	bMerge := mcrsMakeBuilt(m)
	opts.PreserveUVSeams = false
	repMerge, err := CreaseMeshBuilt(bMerge, opts)
	if err != nil {
		t.Fatalf("CreaseMeshBuilt merge UV: %v", err)
	}
	if repMerge.VerticesAfter != 4 {
		t.Fatalf("expected PreserveUVSeams=false to merge to 4 vertices, got %d", repMerge.VerticesAfter)
	}
}

func TestMeshCreaseDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mcrsMakeBuilt(mcrsMakeSharedCube()), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshCreaseOptions()
	opts.AngleDeg = 30.0
	opts.Weight = "area-angle"

	rep1, err := CreaseMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("CreaseMeshGLB run 1: %v", err)
	}
	rep2, err := CreaseMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("CreaseMeshGLB run 2: %v", err)
	}
	if rep1.CreaseEdges != 12 || rep1.SmoothEdges != 6 || rep1.VerticesAfter != 24 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.CreaseEdges != rep2.CreaseEdges || rep1.VerticesAfter != rep2.VerticesAfter {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic across runs")
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected output glb mesh count")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 24 || len(prim.Normals) != 24 || len(prim.Indices) != 36 {
		t.Fatalf("unexpected output glb primitive counts: pos=%d norm=%d idx=%d", len(prim.Positions), len(prim.Normals), len(prim.Indices))
	}
}

func TestMeshCreaseInvalidOptions(t *testing.T) {
	b := mcrsMakeBuilt(mcrsMakeSharedCube())

	if _, err := CreaseMeshBuilt(nil, DefaultMeshCreaseOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badAngles := []float64{-1, 181, math.NaN(), math.Inf(1)}
	for _, a := range badAngles {
		opts := DefaultMeshCreaseOptions()
		opts.AngleDeg = a
		if _, err := CreaseMeshBuilt(b, opts); err == nil {
			t.Fatalf("expected error for angle %v", a)
		}
	}

	opts := DefaultMeshCreaseOptions()
	opts.Weight = "invalid-mode"
	if _, err := CreaseMeshBuilt(b, opts); err == nil {
		t.Fatalf("expected error for invalid weight")
	}

	if _, err := CreaseMeshGLB("", "out.glb", DefaultMeshCreaseOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := CreaseMeshGLB("in.glb", "", DefaultMeshCreaseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
