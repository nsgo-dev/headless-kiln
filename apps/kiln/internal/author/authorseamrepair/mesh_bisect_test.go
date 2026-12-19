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

// makeBisectUnitCube builds a watertight unit cube spanning [0..1]^3 with outward normals and UVs.
func makeBisectUnitCube() render3d.Mesh {
	type faceDef struct {
		normal, uAxis, vAxis [3]float64
		origin               [3]float64
	}
	faces := []faceDef{
		{[3]float64{0, 0, 1}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}},
		{[3]float64{0, 0, -1}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}},
		{[3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}, [3]float64{1, 0, 1}},
		{[3]float64{-1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, [3]float64{0, 0, 0}},
		{[3]float64{0, 1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 1}},
		{[3]float64{0, -1, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 0, 0}},
	}
	pos := make([]math3d.Vec3, 0, 24)
	nrm := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	idx := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(pos))
		corners := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
		for _, c := range corners {
			p := math3d.Vec3{
				X: float32(f.origin[0] + f.uAxis[0]*c[0] + f.vAxis[0]*c[1]),
				Y: float32(f.origin[1] + f.uAxis[1]*c[0] + f.vAxis[1]*c[1]),
				Z: float32(f.origin[2] + f.uAxis[2]*c[0] + f.vAxis[2]*c[1]),
			}
			pos = append(pos, p)
			nrm = append(nrm, math3d.Vec3{X: float32(f.normal[0]), Y: float32(f.normal[1]), Z: float32(f.normal[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(c[0]), Y: float32(c[1])})
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func bisectTestSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		vol6 += ax*(by*cz-bz*cy) - ay*(bx*cz-bz*cx) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func bisectTestWrapBuilt(m render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	d := &scenemodel.Drawable{
		Node: node,
		Parts: []scenemodel.Part{
			{
				Mesh:         m,
				VertexColors: vertexColors,
				Skin:         skin,
			},
		},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{d},
	}
}

func TestMeshBisectUnitCubeInner(t *testing.T) {
	cube := makeBisectUnitCube()
	if vol := bisectTestSignedVolume(cube); math.Abs(vol-1.0) > 1e-5 {
		t.Fatalf("input unit cube volume = %v, want 1.0", vol)
	}

	opts := DefaultBisectOptions()
	opts.Plane = BisectPlaneY
	opts.Offset = 0.5
	opts.Keep = BisectKeepInner
	opts.Fill = true

	out, rep, err := BisectMesh(cube, opts)
	if err != nil {
		t.Fatalf("BisectMesh inner: %v", err)
	}
	if rep.Keep != BisectKeepInner || !rep.Fill {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.CapTrianglesAdded < 2 {
		t.Fatalf("expected capTrianglesAdded >= 2, got %d", rep.CapTrianglesAdded)
	}
	if rep.TrianglesClipped == 0 {
		t.Fatalf("expected clipped triangles > 0")
	}
	if math.Abs(rep.BoundsAfter.Min[1]-0.0) > 1e-4 || math.Abs(rep.BoundsAfter.Max[1]-0.5) > 1e-4 {
		t.Fatalf("inner bounds Y = [%v, %v], want [0, 0.5]", rep.BoundsAfter.Min[1], rep.BoundsAfter.Max[1])
	}
	if vol := bisectTestSignedVolume(out); math.Abs(vol-0.5) > 1e-4 {
		t.Fatalf("inner watertight signed volume = %v, want 0.5", vol)
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("tangents len = %d, want %d", len(out.Tangents), len(out.Positions))
	}
}

func TestMeshBisectUnitCubeOuter(t *testing.T) {
	cube := makeBisectUnitCube()
	opts := DefaultBisectOptions()
	opts.Plane = BisectPlaneY
	opts.Offset = 0.5
	opts.Keep = BisectKeepOuter
	opts.Fill = true

	out, rep, err := BisectMesh(cube, opts)
	if err != nil {
		t.Fatalf("BisectMesh outer: %v", err)
	}
	if rep.CapTrianglesAdded < 2 {
		t.Fatalf("expected capTrianglesAdded >= 2, got %d", rep.CapTrianglesAdded)
	}
	if math.Abs(rep.BoundsAfter.Min[1]-0.5) > 1e-4 || math.Abs(rep.BoundsAfter.Max[1]-1.0) > 1e-4 {
		t.Fatalf("outer bounds Y = [%v, %v], want [0.5, 1.0]", rep.BoundsAfter.Min[1], rep.BoundsAfter.Max[1])
	}
	if vol := bisectTestSignedVolume(out); math.Abs(vol-0.5) > 1e-4 {
		t.Fatalf("outer watertight signed volume = %v, want 0.5", vol)
	}
}

func TestMeshBisectUnitCubeBothWithGap(t *testing.T) {
	cube := makeBisectUnitCube()
	opts := DefaultBisectOptions()
	opts.Plane = BisectPlaneY
	opts.Offset = 0.5
	opts.Keep = BisectKeepBoth
	opts.Gap = 0.2
	opts.Fill = true

	out, rep, err := BisectMesh(cube, opts)
	if err != nil {
		t.Fatalf("BisectMesh both: %v", err)
	}
	if rep.CapTrianglesAdded < 4 {
		t.Fatalf("expected capTrianglesAdded >= 4 (both halves capped), got %d", rep.CapTrianglesAdded)
	}
	if math.Abs(rep.BoundsAfter.Min[1]-(-0.1)) > 1e-4 || math.Abs(rep.BoundsAfter.Max[1]-1.1) > 1e-4 {
		t.Fatalf("both+gap bounds Y = [%v, %v], want [-0.1, 1.1]", rep.BoundsAfter.Min[1], rep.BoundsAfter.Max[1])
	}
	if vol := bisectTestSignedVolume(out); math.Abs(vol-1.0) > 1e-4 {
		t.Fatalf("both halves combined watertight signed volume = %v, want 1.0", vol)
	}
}

func TestMeshBisectDiagonalPlane(t *testing.T) {
	cube := makeBisectUnitCube()
	opts := DefaultBisectOptions()
	opts.Point = [3]float64{0.5, 0.5, 0.5}
	opts.PointSet = true
	opts.Normal = [3]float64{1, 1, 0}
	opts.NormalSet = true
	opts.Keep = BisectKeepInner
	opts.Fill = true

	out, rep, err := BisectMesh(cube, opts)
	if err != nil {
		t.Fatalf("BisectMesh diagonal: %v", err)
	}
	if rep.CapTrianglesAdded < 2 {
		t.Fatalf("expected capTrianglesAdded >= 2, got %d", rep.CapTrianglesAdded)
	}
	invSqrt2 := 1.0 / math.Sqrt2
	if math.Abs(rep.PlaneNormal[0]-invSqrt2) > 1e-6 || math.Abs(rep.PlaneNormal[1]-invSqrt2) > 1e-6 || math.Abs(rep.PlaneNormal[2]) > 1e-6 {
		t.Fatalf("expected normalized planeNormal (%v,%v,0), got %v", invSqrt2, invSqrt2, rep.PlaneNormal)
	}
	if vol := bisectTestSignedVolume(out); math.Abs(vol-0.5) > 1e-4 {
		t.Fatalf("diagonal half-prism signed volume = %v, want 0.5", vol)
	}
}

func TestMeshBisectFillFalse(t *testing.T) {
	cube := makeBisectUnitCube()
	opts := DefaultBisectOptions()
	opts.Plane = BisectPlaneY
	opts.Offset = 0.5
	opts.Keep = BisectKeepInner
	opts.Fill = false

	_, rep, err := BisectMesh(cube, opts)
	if err != nil {
		t.Fatalf("BisectMesh fill=false: %v", err)
	}
	if rep.CapTrianglesAdded != 0 {
		t.Fatalf("expected 0 cap triangles when fill=false, got %d", rep.CapTrianglesAdded)
	}
	if math.Abs(rep.BoundsAfter.Max[1]-0.5) > 1e-4 {
		t.Fatalf("expected max Y = 0.5, got %v", rep.BoundsAfter.Max[1])
	}
}

func TestMeshBisectRatioAndAttributeInterpolation(t *testing.T) {
	cube := makeBisectUnitCube()
	n := len(cube.Positions)
	cube.UV2s = make([]math3d.Vec2, n)
	vcols := make([]math3d.Vec4, n)
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, n),
		Weights: make([]math3d.Vec4, n),
	}
	for i, p := range cube.Positions {
		cube.UV2s[i] = math3d.Vec2{X: p.X, Y: p.Y}
		vcols[i] = math3d.Vec4{X: p.Y, Y: 1 - p.Y, Z: 0.5, W: 1}
		if p.Y < 0.5 {
			skin.Joints[i] = [4]uint16{0, 0, 0, 0}
			skin.Weights[i] = math3d.Vec4{X: 1}
		} else {
			skin.Joints[i] = [4]uint16{1, 0, 0, 0}
			skin.Weights[i] = math3d.Vec4{X: 1}
		}
	}

	b := bisectTestWrapBuilt(cube, vcols, skin)
	opts := DefaultBisectOptions()
	opts.Plane = BisectPlaneY
	opts.Ratio = 0.25
	opts.Keep = BisectKeepInner
	opts.Fill = true

	rep, err := BisectBuilt(b, opts)
	if err != nil {
		t.Fatalf("BisectBuilt ratio: %v", err)
	}
	if math.Abs(rep.PlanePoint[1]-0.25) > 1e-6 {
		t.Fatalf("ratio 0.25 planePoint.Y = %v, want 0.25", rep.PlanePoint[1])
	}

	part := b.Drawables[0].Parts[0]
	if vol := bisectTestSignedVolume(part.Mesh); math.Abs(vol-0.25) > 1e-4 {
		t.Fatalf("ratio 0.25 volume = %v, want 0.25", vol)
	}
	if len(part.Mesh.UV2s) != len(part.Mesh.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(part.Mesh.UV2s), len(part.Mesh.Positions))
	}
	if len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("VertexColors len = %d, want %d", len(part.VertexColors), len(part.Mesh.Positions))
	}
	if part.Skin == nil || len(part.Skin.Weights) != len(part.Mesh.Positions) {
		t.Fatalf("skin weights length mismatch")
	}

	// Verify interpolated seam vertex at y=0.25 has linearly interpolated color (R=0.25, G=0.75) and skin (0.75*joint0 + 0.25*joint1).
	foundSeam := false
	for i, p := range part.Mesh.Positions {
		if math.Abs(float64(p.Y)-0.25) < 1e-4 && math.Abs(float64(part.Mesh.Normals[i].Y)) < 0.5 {
			c := part.VertexColors[i]
			if math.Abs(float64(c.X)-0.25) > 1e-3 || math.Abs(float64(c.Y)-0.75) > 1e-3 {
				t.Fatalf("interpolated seam color = %+v, want (0.25, 0.75, 0.5, 1)", c)
			}
			j := part.Skin.Joints[i]
			w := part.Skin.Weights[i]
			if j[0] != 0 || j[1] != 1 || math.Abs(float64(w.X)-0.75) > 1e-3 || math.Abs(float64(w.Y)-0.25) > 1e-3 {
				t.Fatalf("interpolated seam skin joints=%v weights=%v, want joints=[0 1 ..] weights=(0.75, 0.25, 0, 0)", j, w)
			}
			foundSeam = true
			break
		}
	}
	if !foundSeam {
		t.Fatalf("did not find interpolated side-wall seam vertex at y=0.25")
	}
}

func TestMeshBisectGLBRoundTripAndDeterminism(t *testing.T) {
	runOnce := func() []byte {
		b := bisectTestWrapBuilt(makeBisectUnitCube(), nil, nil)
		opts := DefaultBisectOptions()
		opts.Point = [3]float64{0.5, 0.5, 0.5}
		opts.PointSet = true
		opts.Normal = [3]float64{1, 1, 0}
		opts.NormalSet = true
		opts.Keep = BisectKeepBoth
		opts.Gap = 0.15
		opts.Fill = true

		if _, err := BisectBuilt(b, opts); err != nil {
			t.Fatalf("BisectBuilt: %v", err)
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		return glb
	}

	glb1 := runOnce()
	glb2 := runOnce()
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BisectBuilt GLB output is non-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB missing mesh primitives")
	}
}
