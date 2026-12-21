package authornormal

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestUVSphere(radius float64, rings, sectors int) render3d.Mesh {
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

func makeShrinkwrapCube(halfExtent float64, divs int) render3d.Mesh {
	type faceSpec struct {
		origin, uAxis, vAxis, normal [3]float64
	}
	h := halfExtent
	faces := []faceSpec{
		{[3]float64{-h, -h, h}, [3]float64{2 * h, 0, 0}, [3]float64{0, 2 * h, 0}, [3]float64{0, 0, 1}},
		{[3]float64{h, -h, -h}, [3]float64{-2 * h, 0, 0}, [3]float64{0, 2 * h, 0}, [3]float64{0, 0, -1}},
		{[3]float64{h, -h, h}, [3]float64{0, 0, -2 * h}, [3]float64{0, 2 * h, 0}, [3]float64{1, 0, 0}},
		{[3]float64{-h, -h, -h}, [3]float64{0, 0, 2 * h}, [3]float64{0, 2 * h, 0}, [3]float64{-1, 0, 0}},
		{[3]float64{-h, h, h}, [3]float64{2 * h, 0, 0}, [3]float64{0, 0, -2 * h}, [3]float64{0, 1, 0}},
		{[3]float64{-h, -h, -h}, [3]float64{2 * h, 0, 0}, [3]float64{0, 0, 2 * h}, [3]float64{0, -1, 0}},
	}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for _, f := range faces {
		base := uint32(len(positions))
		for iy := 0; iy <= divs; iy++ {
			v := float64(iy) / float64(divs)
			for ix := 0; ix <= divs; ix++ {
				u := float64(ix) / float64(divs)
				p := [3]float64{
					f.origin[0] + u*f.uAxis[0] + v*f.vAxis[0],
					f.origin[1] + u*f.uAxis[1] + v*f.vAxis[1],
					f.origin[2] + u*f.uAxis[2] + v*f.vAxis[2],
				}
				positions = append(positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				normals = append(normals, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			}
		}
		stride := uint32(divs + 1)
		for iy := 0; iy < divs; iy++ {
			for ix := 0; ix < divs; ix++ {
				a := base + uint32(iy)*stride + uint32(ix)
				b := a + 1
				c := a + stride
				d := c + 1
				indices = append(indices, a, b, d, a, d, c)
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

func makeFlatGridXZ(minX, maxX, minZ, maxZ, y float64, nx, nz int) render3d.Mesh {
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
			// CCW winding for +Y normal: (a, c, d), (a, d, b)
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

func makeSlopedRamp(minX, maxX, minZ, maxZ, slopeX, slopeZ, baseY float64) render3d.Mesh {
	g := makeFlatGridXZ(minX, maxX, minZ, maxZ, 0, 8, 8)
	nVec := authormeshchair.MeshDiffNorm3([3]float64{-slopeX, 1, -slopeZ}, [3]float64{0, 1, 0})
	n32 := math3d.Vec3{X: float32(nVec[0]), Y: float32(nVec[1]), Z: float32(nVec[2])}
	for i, p := range g.Positions {
		g.Positions[i].Y = float32(baseY + slopeX*float64(p.X) + slopeZ*float64(p.Z))
		g.Normals[i] = n32
	}
	return g
}

func TestShrinkwrapNearestCubeToSphere(t *testing.T) {
	const radius = 1.0
	const offset = 0.05
	sphere := makeTestUVSphere(radius, 32, 48)
	cube := makeShrinkwrapCube(1.5, 4)

	origUVs := slices.Clone(cube.UVs)

	out, rep, err := ShrinkwrapMesh(cube, sphere, ShrinkwrapOptions{
		Mode:   ShrinkwrapNearest,
		Offset: offset,
	})
	if err != nil {
		t.Fatalf("ShrinkwrapMesh nearest: %v", err)
	}
	if rep.Mode != string(ShrinkwrapNearest) {
		t.Fatalf("mode = %q, want nearest", rep.Mode)
	}
	if rep.VerticesTotal != len(cube.Positions) || rep.VerticesWrapped != len(cube.Positions) || rep.VerticesMissed != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.MeanMoveDist <= 0 || rep.MaxMoveDist < rep.MeanMoveDist {
		t.Fatalf("unexpected move distances: mean=%v max=%v", rep.MeanMoveDist, rep.MaxMoveDist)
	}

	wantR := radius + offset
	for i, p := range out.Positions {
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if math.Abs(r-wantR) > 0.015 {
			t.Fatalf("vertex %d radius = %.5f, want %.5f (+/- 0.015)", i, r, wantR)
		}
	}
	if !slices.Equal(out.UVs, origUVs) {
		t.Fatalf("expected UVs to be preserved verbatim")
	}
}

func TestShrinkwrapProjectOntoRamp(t *testing.T) {
	const (
		slopeX = 0.5
		slopeZ = -0.25
		baseY  = 1.0
		offset = 0.02
	)
	ramp := makeSlopedRamp(-2, 2, -2, 2, slopeX, slopeZ, baseY)
	grid := makeFlatGridXZ(-1, 1, -1, 1, 5.0, 4, 4)

	out, rep, err := ShrinkwrapMesh(grid, ramp, ShrinkwrapOptions{
		Mode:            ShrinkwrapProject,
		Axis:            ShrinkwrapAxisNegY,
		Offset:          offset,
		TransferNormals: true,
	})
	if err != nil {
		t.Fatalf("ShrinkwrapMesh project: %v", err)
	}
	if rep.VerticesWrapped != len(grid.Positions) || rep.VerticesMissed != 0 {
		t.Fatalf("expected all vertices wrapped, got %+v", rep)
	}

	rampN := authormeshchair.MeshDiffNorm3([3]float64{-slopeX, 1, -slopeZ}, [3]float64{0, 1, 0})
	for i, orig := range grid.Positions {
		p := out.Positions[i]
		hitY := baseY + slopeX*float64(orig.X) + slopeZ*float64(orig.Z)
		wantX := float64(orig.X) + rampN[0]*offset
		wantY := hitY + rampN[1]*offset
		wantZ := float64(orig.Z) + rampN[2]*offset
		if math.Abs(float64(p.X)-wantX) > 1e-4 || math.Abs(float64(p.Y)-wantY) > 1e-4 || math.Abs(float64(p.Z)-wantZ) > 1e-4 {
			t.Fatalf("vertex %d pos = %v, want (%.5f, %.5f, %.5f)", i, p, wantX, wantY, wantZ)
		}
		nm := out.Normals[i]
		dot := float64(nm.X)*rampN[0] + float64(nm.Y)*rampN[1] + float64(nm.Z)*rampN[2]
		if dot < 0.999 {
			t.Fatalf("vertex %d transferred normal = %v, want %v (dot=%v)", i, nm, rampN, dot)
		}
	}
}

func TestShrinkwrapProjectMaxDistAndBothSides(t *testing.T) {
	// Flat target plane at y = 2.0.
	plane := makeFlatGridXZ(-2, 2, -2, 2, 2.0, 2, 2)
	// Source grid at y = 0.0 (below plane).
	grid := makeFlatGridXZ(-1, 1, -1, 1, 0.0, 2, 2)

	// Projecting -y should miss everything.
	_, repMiss, err := ShrinkwrapMesh(grid, plane, ShrinkwrapOptions{
		Mode: ShrinkwrapProject,
		Axis: ShrinkwrapAxisNegY,
	})
	if err != nil {
		t.Fatalf("project miss: %v", err)
	}
	if repMiss.VerticesWrapped != 0 || repMiss.VerticesMissed != len(grid.Positions) {
		t.Fatalf("expected all missed, got %+v", repMiss)
	}

	// Projecting -y with -both-sides and max-dist 1.0 still misses (plane is 2.0m away).
	_, repTooFar, err := ShrinkwrapMesh(grid, plane, ShrinkwrapOptions{
		Mode:      ShrinkwrapProject,
		Axis:      ShrinkwrapAxisNegY,
		BothSides: true,
		MaxDist:   1.0,
	})
	if err != nil {
		t.Fatalf("project max-dist: %v", err)
	}
	if repTooFar.VerticesWrapped != 0 || repTooFar.VerticesMissed != len(grid.Positions) {
		t.Fatalf("expected all missed beyond max-dist, got %+v", repTooFar)
	}

	// Projecting -y with -both-sides and max-dist 3.0 hits the plane at y=2.0.
	out, repHit, err := ShrinkwrapMesh(grid, plane, ShrinkwrapOptions{
		Mode:      ShrinkwrapProject,
		Axis:      ShrinkwrapAxisNegY,
		BothSides: true,
		MaxDist:   3.0,
		Offset:    0.0,
	})
	if err != nil {
		t.Fatalf("project both-sides: %v", err)
	}
	if repHit.VerticesWrapped != len(grid.Positions) || repHit.VerticesMissed != 0 {
		t.Fatalf("expected all wrapped with both-sides, got %+v", repHit)
	}
	for i, p := range out.Positions {
		if math.Abs(float64(p.Y)-2.0) > 1e-4 {
			t.Fatalf("vertex %d Y = %v, want 2.0", i, p.Y)
		}
	}
}

func TestShrinkwrapOutsideAndInside(t *testing.T) {
	const radius = 1.0
	const offset = 0.05
	sphere := makeTestUVSphere(radius, 32, 48)

	// Build a grid spanning x in [-1.5, 1.5], z in [-1.5, 1.5] at y = 0.
	// Center vertices have r < 1 (inside sphere); corner vertices have r > 1 (outside sphere).
	grid := makeFlatGridXZ(-1.5, 1.5, -1.5, 1.5, 0.0, 6, 6)

	var insideIdx, outsideIdx []int
	for i, p := range grid.Positions {
		r := math.Hypot(float64(p.X), float64(p.Z))
		if r < 0.9 {
			insideIdx = append(insideIdx, i)
		} else if r > 1.1 {
			outsideIdx = append(outsideIdx, i)
		}
	}
	if len(insideIdx) == 0 || len(outsideIdx) == 0 {
		t.Fatalf("test setup expected both inside and outside vertices")
	}

	// Mode: outside -> only penetrating (inside) vertices move outside to R + offset.
	outOutside, repOut, err := ShrinkwrapMesh(grid, sphere, ShrinkwrapOptions{
		Mode:   ShrinkwrapOutside,
		Offset: offset,
	})
	if err != nil {
		t.Fatalf("ShrinkwrapMesh outside: %v", err)
	}
	if repOut.VerticesWrapped == 0 || repOut.VerticesWrapped >= len(grid.Positions) {
		t.Fatalf("expected partial wrap in outside mode, got %+v", repOut)
	}
	for _, i := range insideIdx {
		p := outOutside.Positions[i]
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if math.Abs(r-(radius+offset)) > 0.02 {
			t.Fatalf("outside mode: penetrating vertex %d ended at r=%.4f, want %.4f", i, r, radius+offset)
		}
	}
	for _, i := range outsideIdx {
		if outOutside.Positions[i] != grid.Positions[i] {
			t.Fatalf("outside mode: already-outside vertex %d moved from %v to %v", i, grid.Positions[i], outOutside.Positions[i])
		}
	}

	// Mode: inside -> only outside vertices are pulled inward onto the sphere.
	outInside, repIn, err := ShrinkwrapMesh(grid, sphere, ShrinkwrapOptions{
		Mode:   ShrinkwrapInside,
		Offset: 0.0,
	})
	if err != nil {
		t.Fatalf("ShrinkwrapMesh inside: %v", err)
	}
	if repIn.VerticesWrapped == 0 || repIn.VerticesWrapped >= len(grid.Positions) {
		t.Fatalf("expected partial wrap in inside mode, got %+v", repIn)
	}
	for _, i := range outsideIdx {
		p := outInside.Positions[i]
		r := math.Sqrt(float64(p.X)*float64(p.X) + float64(p.Y)*float64(p.Y) + float64(p.Z)*float64(p.Z))
		if math.Abs(r-radius) > 0.02 {
			t.Fatalf("inside mode: outside vertex %d ended at r=%.4f, want %.4f", i, r, radius)
		}
	}
	for _, i := range insideIdx {
		if outInside.Positions[i] != grid.Positions[i] {
			t.Fatalf("inside mode: already-inside vertex %d moved from %v to %v", i, grid.Positions[i], outInside.Positions[i])
		}
	}
}

func TestShrinkwrapBlendHalf(t *testing.T) {
	plane := makeFlatGridXZ(-2, 2, -2, 2, 1.0, 2, 2)
	grid := makeFlatGridXZ(-1, 1, -1, 1, 3.0, 2, 2)

	out, rep, err := ShrinkwrapMesh(grid, plane, ShrinkwrapOptions{
		Mode:     ShrinkwrapProject,
		Axis:     ShrinkwrapAxisNegY,
		Offset:   0.0,
		Blend:    0.5,
		BlendSet: true,
	})
	if err != nil {
		t.Fatalf("ShrinkwrapMesh blend: %v", err)
	}
	if math.Abs(rep.MeanMoveDist-1.0) > 1e-4 || math.Abs(rep.MaxMoveDist-1.0) > 1e-4 {
		t.Fatalf("expected move dist 1.0, got mean=%v max=%v", rep.MeanMoveDist, rep.MaxMoveDist)
	}
	for i, p := range out.Positions {
		if math.Abs(float64(p.Y)-2.0) > 1e-4 {
			t.Fatalf("vertex %d Y = %v, want 2.0", i, p.Y)
		}
	}
}

func TestShrinkwrapBuiltPreservesAttributesAndDeterminism(t *testing.T) {
	makeBuilt := func(m render3d.Mesh, tx float32) *scenemodel.Built {
		n := len(m.Positions)
		vc := make([]math3d.Vec4, n)
		joints := make([][4]uint16, n)
		weights := make([]math3d.Vec4, n)
		for i := range n {
			vc[i] = math3d.Vec4{X: float32(i%5) * 0.2, Y: 0.5, Z: 0.8, W: 1}
			joints[i] = [4]uint16{uint16(i % 4), 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		}
		node := scene3d.NewNode("mesh")
		node.SetPosition(math3d.Vec3{X: tx, Y: 0, Z: 0})
		return &scenemodel.Built{
			Drawables: []*scenemodel.Drawable{
				{
					Node: node,
					Parts: []scenemodel.Part{
						{
							Mesh:         m,
							VertexColors: vc,
							Skin:         &scenemodel.PartSkin{Joints: joints, Weights: weights},
						},
					},
				},
			},
		}
	}

	target := makeBuilt(makeTestUVSphere(1.0, 24, 32), 0)
	srcA := makeBuilt(makeShrinkwrapCube(1.4, 3), 0.25)
	srcB := makeBuilt(makeShrinkwrapCube(1.4, 3), 0.25)

	origUVs := slices.Clone(srcA.Drawables[0].Parts[0].Mesh.UVs)
	origVC := slices.Clone(srcA.Drawables[0].Parts[0].VertexColors)
	origJoints := slices.Clone(srcA.Drawables[0].Parts[0].Skin.Joints)

	opts := ShrinkwrapOptions{
		Mode:          ShrinkwrapNearest,
		Offset:        0.01,
		RecalcNormals: true,
	}
	repA, err := ShrinkwrapBuilt(srcA, target, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapBuilt A: %v", err)
	}
	repB, err := ShrinkwrapBuilt(srcB, target, opts)
	if err != nil {
		t.Fatalf("ShrinkwrapBuilt B: %v", err)
	}
	if repA != repB {
		t.Fatalf("non-deterministic reports:\nA=%+v\nB=%+v", repA, repB)
	}

	pA := srcA.Drawables[0].Parts[0]
	pB := srcB.Drawables[0].Parts[0]
	if !slices.Equal(pA.Mesh.Positions, pB.Mesh.Positions) {
		t.Fatalf("non-deterministic positions")
	}
	if !slices.Equal(pA.Mesh.Normals, pB.Mesh.Normals) {
		t.Fatalf("non-deterministic normals")
	}
	if len(pA.Mesh.Normals) != len(pA.Mesh.Positions) {
		t.Fatalf("expected normals after -recalc-normals")
	}
	if len(pA.Mesh.Tangents) != len(pA.Mesh.Positions) {
		t.Fatalf("expected tangents after -recalc-normals with UVs")
	}
	if len(pA.VertexColors) != len(pA.Mesh.Positions) || pA.Skin == nil || len(pA.Skin.Joints) != len(pA.Mesh.Positions) {
		t.Fatalf("expected vertex colors and skinning to remain aligned with positions")
	}
	if len(origUVs) == len(pA.Mesh.UVs) && !slices.Equal(origUVs, pA.Mesh.UVs) {
		t.Fatalf("UVs changed unexpectedly")
	}
	_ = origVC
	_ = origJoints
}

func shrinkwrapTestBuilt(m render3d.Mesh, lods ...render3d.Mesh) *scenemodel.Built {
	p := scenemodel.Part{Mesh: m}
	for _, l := range lods {
		p.LODs = append(p.LODs, scenemodel.PartLOD{Mesh: l})
	}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("mesh"), Parts: []scenemodel.Part{p}}}}
}

func TestShrinkwrapBuiltWrapsLODs(t *testing.T) {
	src := shrinkwrapTestBuilt(makeFlatGridXZ(-1, 1, -1, 1, 3, 4, 4), makeFlatGridXZ(-1, 1, -1, 1, 3, 2, 2))
	target := shrinkwrapTestBuilt(makeFlatGridXZ(-3, 3, -3, 3, 0, 2, 2))
	rep, err := ShrinkwrapBuilt(src, target, ShrinkwrapOptions{Mode: ShrinkwrapProject, Axis: ShrinkwrapAxisNegY, Offset: 0.1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Parts != 1 || rep.VerticesTotal != 25 {
		t.Fatalf("report counts LODs: %+v", rep)
	}
	for _, p := range src.Drawables[0].Parts[0].LODs[0].Mesh.Positions {
		if math.Abs(float64(p.Y)-0.1) > 1e-5 {
			t.Fatalf("LOD vertex %v not wrapped to y 0.1", p)
		}
	}
}

func TestShrinkwrapProjectPreserveHeight(t *testing.T) {
	// A 0.5 m tall cube floating at y 2..2.5 projected down onto a ramp y = 1 + 0.5x keeps its height above the ramp.
	cube := makeShrinkwrapCube(0.25, 1)
	for i := range cube.Positions {
		cube.Positions[i].Y += 2.25
	}
	orig := slices.Clone(cube.Positions)
	src := shrinkwrapTestBuilt(cube)
	target := shrinkwrapTestBuilt(makeSlopedRamp(-3, 3, -3, 3, 0.5, 0, 1))
	if _, err := ShrinkwrapBuilt(src, target, ShrinkwrapOptions{Mode: ShrinkwrapProject, Axis: ShrinkwrapAxisNegY, PreserveHeight: true}); err != nil {
		t.Fatal(err)
	}
	for i, p := range src.Drawables[0].Parts[0].Mesh.Positions {
		ground := 1 + 0.5*float64(p.X)
		want := ground + float64(orig[i].Y) - 2
		if math.Abs(float64(p.Y)-want) > 1e-4 {
			t.Fatalf("vertex %d at %v, want y %v", i, p, want)
		}
	}
	for _, o := range []ShrinkwrapOptions{
		{Mode: ShrinkwrapNearest, PreserveHeight: true},
		{Mode: ShrinkwrapProject, Axis: ShrinkwrapAxisNormal, PreserveHeight: true},
	} {
		if err := o.Normalize(); err == nil {
			t.Errorf("preserve-height with %s %s: expected an error", o.Mode, o.Axis)
		}
	}
}

func TestShrinkwrapHeightmapBuilt(t *testing.T) {
	// A linear ramp along x: black at x = 0, white at x = 3.
	img := image.NewGray(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(float64(x) / 3 * 255))})
		}
	}
	box := makeShrinkwrapCube(1, 1)
	for i := range box.Positions {
		box.Positions[i].Y = (box.Positions[i].Y + 1) * 0.25
	}
	orig := slices.Clone(box.Positions)
	clone := func() render3d.Mesh {
		m := box
		m.Positions = slices.Clone(orig)
		m.Normals = slices.Clone(box.Normals)
		return m
	}
	src := shrinkwrapTestBuilt(clone(), clone())
	rep, err := ShrinkwrapHeightmapBuilt(src, ShrinkwrapHeightmap{Image: img, Height: 2}, ShrinkwrapOptions{Offset: 0.1, PreserveHeight: true, RecalcNormals: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Mode != "project" || rep.Axis != "-y" || !rep.PreserveHeight || rep.TerrainHeight != 2 || rep.VerticesWrapped != rep.VerticesTotal || rep.VerticesMissed != 0 {
		t.Fatalf("report %+v", rep)
	}
	// Left side (x = -1, black) sits at 0.1..0.6, right side (x = 1, white) at 2.1..2.6, LOD included.
	for _, m := range []render3d.Mesh{src.Drawables[0].Parts[0].Mesh, src.Drawables[0].Parts[0].LODs[0].Mesh} {
		for i, p := range m.Positions {
			want := 0.1 + float64(orig[i].Y)
			if p.X > 0 {
				want += 2
			}
			if math.Abs(float64(p.Y)-want) > 1e-4 {
				t.Fatalf("vertex %d at %v, want y %v", i, p, want)
			}
		}
		if len(m.Normals) != len(m.Positions) {
			t.Fatal("normals not recomputed")
		}
	}

	// Blend 0.5 moves halfway; without -preserve-height the box flattens onto the terrain.
	flat := shrinkwrapTestBuilt(clone())
	if _, err := ShrinkwrapHeightmapBuilt(flat, ShrinkwrapHeightmap{Image: img, Height: 2}, ShrinkwrapOptions{Blend: 0.5, BlendSet: true}); err != nil {
		t.Fatal(err)
	}
	for i, p := range flat.Drawables[0].Parts[0].Mesh.Positions {
		target := 0.0
		if p.X > 0 {
			target = 2
		}
		if want := 0.5 * (float64(orig[i].Y) + target); math.Abs(float64(p.Y)-want) > 1e-4 {
			t.Fatalf("blended vertex %d at %v, want y %v", i, p, want)
		}
	}
	if _, err := ShrinkwrapHeightmapBuilt(flat, ShrinkwrapHeightmap{Image: img, Size: -1}, ShrinkwrapOptions{}); err == nil {
		t.Fatal("negative terrain size: expected an error")
	}
}
