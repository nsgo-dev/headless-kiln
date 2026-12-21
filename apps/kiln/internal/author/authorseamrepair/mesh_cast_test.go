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

// makeCastSubdividedCube builds a closed subdivided cube of half-extent halfExtent centered at origin.
func makeCastSubdividedCube(seg int, halfExtent float64) render3d.Mesh {
	type faceDef struct {
		normal, uAxis, vAxis [3]float64
	}
	faces := []faceDef{
		{[3]float64{0, 0, 1}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}},
		{[3]float64{0, 0, -1}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}},
		{[3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}},
		{[3]float64{-1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}},
		{[3]float64{0, 1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, -1}},
		{[3]float64{0, -1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}},
	}
	vertsPerFace := (seg + 1) * (seg + 1)
	pos := make([]math3d.Vec3, 0, len(faces)*vertsPerFace)
	nrm := make([]math3d.Vec3, 0, len(faces)*vertsPerFace)
	uvs := make([]math3d.Vec2, 0, len(faces)*vertsPerFace)
	idx := make([]uint32, 0, len(faces)*seg*seg*6)

	for _, f := range faces {
		base := uint32(len(pos))
		for iy := 0; iy <= seg; iy++ {
			v := float64(iy) / float64(seg)
			sv := (v*2 - 1) * halfExtent
			for ix := 0; ix <= seg; ix++ {
				u := float64(ix) / float64(seg)
				su := (u*2 - 1) * halfExtent
				p := [3]float64{
					f.normal[0]*halfExtent + f.uAxis[0]*su + f.vAxis[0]*sv,
					f.normal[1]*halfExtent + f.uAxis[1]*su + f.vAxis[1]*sv,
					f.normal[2]*halfExtent + f.uAxis[2]*su + f.vAxis[2]*sv,
				}
				pos = append(pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				nrm = append(nrm, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			}
		}
		stride := uint32(seg + 1)
		for iy := uint32(0); iy < uint32(seg); iy++ {
			for ix := uint32(0); ix < uint32(seg); ix++ {
				v00 := base + iy*stride + ix
				v10 := v00 + 1
				v01 := v00 + stride
				v11 := v01 + 1
				idx = append(idx, v00, v10, v11, v00, v11, v01)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func makeCastUnitSphere(subdiv int, radius float64) render3d.Mesh {
	return makeTestNoisyIcosphere(subdiv, radius, 0)
}

func TestMeshCastSphereExactRadius(t *testing.T) {
	cube := makeCastSubdividedCube(4, 0.5)
	opts := DefaultCastOptions()
	opts.Shape = CastSphere
	opts.Factor = 1.0
	opts.Radius = 1.0

	out, rep, err := CastMesh(cube, opts)
	if err != nil {
		t.Fatalf("CastMesh sphere: %v", err)
	}
	if rep.Shape != CastSphere || rep.Factor != 1.0 || math.Abs(rep.TargetRadius-1.0) > 1e-9 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.VerticesTotal != len(cube.Positions) || rep.VerticesMoved != len(cube.Positions) {
		t.Fatalf("expected all %d vertices moved, got %d/%d", len(cube.Positions), rep.VerticesMoved, rep.VerticesTotal)
	}

	for i, p := range out.Positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if math.Abs(r-1.0) > 1e-4 {
			t.Fatalf("vertex %d radius=%.6f, want 1.0 ± 1e-4 (pos=%v)", i, r, p)
		}
	}
	if len(out.Normals) != len(out.Positions) {
		t.Fatalf("expected %d recalculated normals, got %d", len(out.Positions), len(out.Normals))
	}
	for i, n := range out.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("vertex %d normal not unit length: len=%.6f (%v)", i, l, n)
		}
	}
}

func TestMeshCastCylinderExactRadius(t *testing.T) {
	cube := makeCastSubdividedCube(4, 0.6)
	opts := DefaultCastOptions()
	opts.Shape = CastCylinder
	opts.Axis = CastAxisY
	opts.Factor = 1.0
	opts.Radius = 1.0
	opts.RecalcNormals = false

	out, rep, err := CastMesh(cube, opts)
	if err != nil {
		t.Fatalf("CastMesh cylinder: %v", err)
	}
	if rep.Shape != CastCylinder || rep.VerticesMoved == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	for i, p := range out.Positions {
		orig := cube.Positions[i]
		// Y must be completely unchanged.
		if math.Abs(float64(p.Y-orig.Y)) > 1e-6 {
			t.Fatalf("vertex %d Y changed: orig=%.6f new=%.6f", i, orig.Y, p.Y)
		}
		// Vertices not sitting on the Y axis must project to radial distance 1.0.
		origR := math.Sqrt(float64(orig.X)*float64(orig.X) + float64(orig.Z)*float64(orig.Z))
		if origR > 1e-6 {
			r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Z)*float64(p.Z))
			if math.Abs(r-1.0) > 1e-4 {
				t.Fatalf("vertex %d cylinder radius=%.6f, want 1.0 ± 1e-4 (pos=%v)", i, r, p)
			}
		}
	}

	// Verify X axis cylinder preserves X and projects YZ to radius 1.0.
	optsX := opts
	optsX.Axis = CastAxisX
	outX, _, err := CastMesh(cube, optsX)
	if err != nil {
		t.Fatalf("CastMesh cylinder X: %v", err)
	}
	for i, p := range outX.Positions {
		orig := cube.Positions[i]
		if math.Abs(float64(p.X-orig.X)) > 1e-6 {
			t.Fatalf("cylinder-x vertex %d X changed: orig=%.6f new=%.6f", i, orig.X, p.X)
		}
		origR := math.Sqrt(float64(orig.Y)*float64(orig.Y) + float64(orig.Z)*float64(orig.Z))
		if origR > 1e-6 {
			r := math.Sqrt(float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
			if math.Abs(r-1.0) > 1e-4 {
				t.Fatalf("cylinder-x vertex %d radius=%.6f, want 1.0 ± 1e-4", i, r)
			}
		}
	}

	// Verify recalculated normals on cylinder cast are valid unit vectors.
	optsN := opts
	optsN.RecalcNormals = true
	outN, _, err := CastMesh(cube, optsN)
	if err != nil {
		t.Fatalf("CastMesh cylinder with normals: %v", err)
	}
	if len(outN.Normals) != len(outN.Positions) {
		t.Fatalf("normal count mismatch: %d vs %d", len(outN.Normals), len(outN.Positions))
	}
	for i, n := range outN.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("cylinder normal %d not unit length: %.6f", i, l)
		}
	}
}

func TestMeshCastCuboidExactExtent(t *testing.T) {
	sphere := makeCastUnitSphere(2, 0.75)
	opts := DefaultCastOptions()
	opts.Shape = CastCuboid
	opts.Factor = 1.0
	opts.Radius = 1.0

	out, rep, err := CastMesh(sphere, opts)
	if err != nil {
		t.Fatalf("CastMesh cuboid: %v", err)
	}
	if rep.Shape != CastCuboid || rep.VerticesMoved != len(sphere.Positions) {
		t.Fatalf("unexpected report: %+v", rep)
	}

	for i, p := range out.Positions {
		m := math.Max(math.Abs(float64(p.X)), math.Max(math.Abs(float64(p.Y)), math.Abs(float64(p.Z))))
		if math.Abs(m-1.0) > 1e-4 {
			t.Fatalf("vertex %d max(|x|,|y|,|z|)=%.6f, want 1.0 ± 1e-4 (pos=%v)", i, m, p)
		}
	}
}

func TestMeshCastLimitRadius(t *testing.T) {
	// Cube of half-extent 1.0 has face centers at distance 1.0 and corners at sqrt(3) ≈ 1.732.
	cube := makeCastSubdividedCube(4, 1.0)
	opts := DefaultCastOptions()
	opts.Shape = CastSphere
	opts.Factor = 1.0
	opts.Radius = 0.5
	opts.LimitRadius = 1.2
	opts.RecalcNormals = false

	out, rep, err := CastMesh(cube, opts)
	if err != nil {
		t.Fatalf("CastMesh limit-radius: %v", err)
	}
	if rep.VerticesMoved == 0 || rep.VerticesMoved == rep.VerticesTotal {
		t.Fatalf("expected partial vertex movement with limit-radius=1.2, got %d/%d", rep.VerticesMoved, rep.VerticesTotal)
	}

	outsideChecked := 0
	insideChecked := 0
	for i, orig := range cube.Positions {
		np := out.Positions[i]
		dist := math.Sqrt(float64(orig.X)*float64(orig.X) + float64(orig.Y)*float64(orig.Y) + float64(orig.Z)*float64(orig.Z))
		delta := math.Sqrt(float64(np.X-orig.X)*float64(np.X-orig.X) + float64(np.Y-orig.Y)*float64(np.Y-orig.Y) + float64(np.Z-orig.Z)*float64(np.Z-orig.Z))
		if dist > opts.LimitRadius+1e-5 {
			outsideChecked++
			if delta != 0 {
				t.Fatalf("vertex %d outside limit-radius (dist=%.4f) moved by %.6f", i, dist, delta)
			}
		} else if dist < opts.LimitRadius-1e-5 {
			insideChecked++
			newR := math.Sqrt(float64(np.X)*float64(np.X) + float64(np.Y)*float64(np.Y) + float64(np.Z)*float64(np.Z))
			if math.Abs(newR-0.5) > 1e-4 {
				t.Fatalf("vertex %d inside limit-radius expected radius 0.5, got %.6f", i, newR)
			}
		}
	}
	if outsideChecked == 0 || insideChecked == 0 {
		t.Fatalf("test geometry did not exercise both sides of limit-radius: inside=%d outside=%d", insideChecked, outsideChecked)
	}
}

func TestMeshCastAxesMask(t *testing.T) {
	cube := makeCastSubdividedCube(4, 0.5)
	opts := DefaultCastOptions()
	opts.Shape = CastSphere
	opts.Factor = 1.0
	opts.Radius = 1.0
	opts.Axes = "xz"
	opts.RecalcNormals = false

	out, rep, err := CastMesh(cube, opts)
	if err != nil {
		t.Fatalf("CastMesh axes xz: %v", err)
	}
	if rep.VerticesMoved == 0 {
		t.Fatalf("expected vertices to move along xz")
	}

	movedXZ := 0
	for i, orig := range cube.Positions {
		np := out.Positions[i]
		if math.Abs(float64(np.Y-orig.Y)) != 0 {
			t.Fatalf("vertex %d Y changed under -axes xz: orig=%.6f new=%.6f", i, orig.Y, np.Y)
		}
		if math.Abs(float64(np.X-orig.X)) > 1e-4 || math.Abs(float64(np.Z-orig.Z)) > 1e-4 {
			movedXZ++
		}
	}
	if movedXZ == 0 {
		t.Fatalf("expected X/Z coordinates to deform under -axes xz")
	}
}

func TestMeshCastFactorNegativeAndOvershoot(t *testing.T) {
	cube := makeCastSubdividedCube(2, 0.5)

	// Negative factor pushes vertices away from the target sphere.
	negOpts := DefaultCastOptions()
	negOpts.Shape = CastSphere
	negOpts.Factor = -0.5
	negOpts.Radius = 1.0
	negOpts.RecalcNormals = false
	outNeg, repNeg, err := CastMesh(cube, negOpts)
	if err != nil {
		t.Fatalf("CastMesh negative factor: %v", err)
	}
	if repNeg.Factor != -0.5 || repNeg.VerticesMoved == 0 {
		t.Fatalf("unexpected negative factor report: %+v", repNeg)
	}
	// Corners of half-extent 0.5 cube have r = sqrt(0.75) ≈ 0.866 < 1.0; negative factor pulls them inward.
	for i, orig := range cube.Positions {
		rOrig := math.Sqrt(float64(orig.X)*float64(orig.X) + float64(orig.Y)*float64(orig.Y) + float64(orig.Z)*float64(orig.Z))
		np := outNeg.Positions[i]
		rNew := math.Sqrt(float64(np.X)*float64(np.X) + float64(np.Y)*float64(np.Y) + float64(np.Z)*float64(np.Z))
		wantR := rOrig + (-0.5)*(1.0-rOrig)
		if math.Abs(rNew-wantR) > 1e-4 {
			t.Fatalf("vertex %d negative factor radius=%.6f, want %.6f", i, rNew, wantR)
		}
	}

	// Overshoot factor > 1.0 extrapolates past the target radius.
	overOpts := DefaultCastOptions()
	overOpts.Shape = CastSphere
	overOpts.Factor = 1.5
	overOpts.Radius = 1.0
	overOpts.RecalcNormals = false
	outOver, _, err := CastMesh(cube, overOpts)
	if err != nil {
		t.Fatalf("CastMesh overshoot factor: %v", err)
	}
	for i, orig := range cube.Positions {
		rOrig := math.Sqrt(float64(orig.X)*float64(orig.X) + float64(orig.Y)*float64(orig.Y) + float64(orig.Z)*float64(orig.Z))
		np := outOver.Positions[i]
		rNew := math.Sqrt(float64(np.X)*float64(np.X) + float64(np.Y)*float64(np.Y) + float64(np.Z)*float64(np.Z))
		wantR := rOrig + 1.5*(1.0-rOrig)
		if math.Abs(rNew-wantR) > 1e-4 {
			t.Fatalf("vertex %d overshoot factor radius=%.6f, want %.6f", i, rNew, wantR)
		}
	}
}

func TestMeshCastPreservesAttributesAndGLBRoundTrip(t *testing.T) {
	cube := makeCastSubdividedCube(3, 0.5)
	n := len(cube.Positions)
	vcols := make([]math3d.Vec4, n)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.25, Y: 0.5, Z: 0.75, W: 1.0}
		joints[i] = [4]uint16{0, 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
	}

	buildBuilt := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		joint := scene3d.NewNode("bone0")
		root.AddChild(joint)
		meshNode := scene3d.NewNode("cast_cube")
		root.AddChild(meshNode)

		skin := &scenemodel.Skin{
			Joints:      []*scene3d.Node{joint},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"cast_cube": meshNode},
			Drawables: []*scenemodel.Drawable{{
				Node:   meshNode,
				Object: "cast_cube",
				Skin:   skin,
				Parts: []scenemodel.Part{{
					Mesh:         cube,
					VertexColors: append([]math3d.Vec4(nil), vcols...),
					Skin: &scenemodel.PartSkin{
						Joints:  append([][4]uint16(nil), joints...),
						Weights: append([]math3d.Vec4(nil), weights...),
					},
				}},
			}},
			Skins: []*scenemodel.Skin{skin},
		}
	}

	opts := DefaultCastOptions()
	opts.Shape = CastSphere
	opts.Factor = 0.8
	opts.Radius = 1.0

	b1 := buildBuilt()
	rep1, err := CastBuilt(b1, opts)
	if err != nil {
		t.Fatalf("CastBuilt run 1: %v", err)
	}
	part := b1.Drawables[0].Parts[0]
	outN := len(part.Mesh.Positions)
	if len(part.Mesh.UVs) != outN {
		t.Fatalf("UVs count changed: got %d want %d", len(part.Mesh.UVs), outN)
	}
	if len(part.VertexColors) != outN || part.VertexColors[0] != vcols[0] {
		t.Fatalf("VertexColors not preserved")
	}
	if part.Skin == nil || len(part.Skin.Joints) != outN || len(part.Skin.Weights) != outN || part.Skin.Joints[0] != joints[0] || part.Skin.Weights[0] != weights[0] {
		t.Fatalf("Skin JOINTS_0/WEIGHTS_0 not preserved")
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2 := buildBuilt()
	rep2, err := CastBuilt(b2, opts)
	if err != nil {
		t.Fatalf("CastBuilt run 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports not deterministic: %+v vs %+v", rep1, rep2)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	loaded, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB missing mesh primitives")
	}
}

// TestCastCentroidCenter holds -center centroid: the sphere is centred on the mean of the distinct vertex positions, not on the bounding-box centre, so a lopsided mesh lands on a sphere around its centroid.
func TestCastCentroidCenter(t *testing.T) {
	cube := makeCastSubdividedCube(4, 1.0)
	// Stretch the +x half so the centroid and the bounding-box centre part ways.
	for i, p := range cube.Positions {
		if p.X > 0 {
			cube.Positions[i].X = p.X * 3
		}
	}
	center, set, centroid, err := ParseCastCenter("centroid")
	if err != nil || set || !centroid {
		t.Fatalf("ParseCastCenter(centroid) = %v, %v, %v, %v", center, set, centroid, err)
	}
	opts := DefaultCastOptions()
	opts.Factor = 1
	opts.Radius = 1
	opts.Centroid = true
	out, _, err := CastMesh(cube, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := mcastCentroid([]mcastPartWork{{origPos: castWorldPositions(cube)}})
	if math.Abs(want[0]) < 0.05 {
		t.Fatalf("test mesh centroid x = %v, want it off the bounding-box centre", want[0])
	}
	for i, p := range out.Positions {
		d := math.Sqrt(math.Pow(float64(p.X)-want[0], 2) + math.Pow(float64(p.Y)-want[1], 2) + math.Pow(float64(p.Z)-want[2], 2))
		if math.Abs(d-1) > 1e-4 {
			t.Fatalf("vertex %d is %v from the centroid, want 1", i, d)
		}
	}
}

// TestParseCastCenterKeywords holds the -center keywords: bounds is the default bounding-box centre and origin a fixed point at 0,0,0.
func TestParseCastCenterKeywords(t *testing.T) {
	for _, tc := range []struct {
		in            string
		set, centroid bool
	}{{"", false, false}, {"bounds", false, false}, {"Origin", true, false}, {"centroid", false, true}, {"1,2,3", true, false}} {
		c, set, centroid, err := ParseCastCenter(tc.in)
		if err != nil || set != tc.set || centroid != tc.centroid {
			t.Errorf("ParseCastCenter(%q) = %v, %v, %v, %v", tc.in, c, set, centroid, err)
		}
		if tc.in == "Origin" && c != ([3]float64{}) {
			t.Errorf("origin centre = %v", c)
		}
	}
	if _, _, _, err := ParseCastCenter("world"); err == nil {
		t.Error("ParseCastCenter(world) succeeded")
	}
}

// TestCastBuiltDeformsLODs holds that a part's levels of detail follow the cast fitted to the part itself: a LOD holding the same mesh ends where the part ends, and stays out of the vertex counts.
func TestCastBuiltDeformsLODs(t *testing.T) {
	cube := makeCastSubdividedCube(3, 1.0)
	lod := cube
	lod.Positions = append([]math3d.Vec3(nil), cube.Positions...)
	node := scene3d.NewNode("cube")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": node},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts:  []scenemodel.Part{{Mesh: cube, LODs: []scenemodel.PartLOD{{Mesh: lod}}}},
		}},
	}
	opts := DefaultCastOptions()
	opts.Factor = 1
	opts.Radius = 0.75
	rep, err := CastBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.VerticesTotal != len(cube.Positions) {
		t.Fatalf("verticesTotal = %d, want %d (LODs stay out of the report)", rep.VerticesTotal, len(cube.Positions))
	}
	part := b.Drawables[0].Parts[0]
	for i, p := range part.LODs[0].Mesh.Positions {
		if q := part.Mesh.Positions[i]; p.Sub(q).Len() > 1e-6 {
			t.Fatalf("LOD vertex %d = %v, part vertex = %v", i, p, q)
		}
		if math.Abs(float64(p.Len())-0.75) > 1e-4 {
			t.Fatalf("LOD vertex %d is %v from the centre, want 0.75", i, p.Len())
		}
	}
}

func castWorldPositions(m render3d.Mesh) [][3]float64 {
	out := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		out[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	return out
}
