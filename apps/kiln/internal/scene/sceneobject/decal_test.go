package sceneobject

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

func makeTestCylinderScene(name string, radius, height float64, segs int) *sceneclothedit1.Scene {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	rings := 8
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		y := (v - 0.5) * height
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			ang := u * 2 * math.Pi
			nx, nz := math.Cos(ang), math.Sin(ang)
			positions = append(positions, math3d.Vec3{X: float32(radius * nx), Y: float32(y), Z: float32(radius * nz)})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: 0, Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := uint32(iy)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, b, b, c, d)
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      "hull",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "hull"},
	}
}

func makeTestSphereScene(name string, radius float64, stacks, slices int) *sceneclothedit1.Scene {
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for iy := 0; iy <= stacks; iy++ {
		v := float64(iy) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for ix := 0; ix <= slices; ix++ {
			u := float64(ix) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(slices + 1)
	for iy := 0; iy < stacks; iy++ {
		for ix := 0; ix < slices; ix++ {
			a := uint32(iy)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, b, b, c, d)
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      "shell",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.6,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "shell"},
	}
}

func makeTestTwoPlaneScene() *sceneclothedit1.Scene {
	// Front plate [-0.25, 0.25]^2 at z = 0, back wall [-2, 2]^2 at z = -1.
	positions := []math3d.Vec3{
		{X: -0.25, Y: -0.25, Z: 0}, {X: 0.25, Y: -0.25, Z: 0}, {X: 0.25, Y: 0.25, Z: 0}, {X: -0.25, Y: 0.25, Z: 0},
		{X: -2, Y: -2, Z: -1}, {X: 2, Y: -2, Z: -1}, {X: 2, Y: 2, Z: -1}, {X: -2, Y: 2, Z: -1},
	}
	normals := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 5, 6, 4, 6, 7,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wall")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "wall",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "wall", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "wall.glb", Built: built, MaterialNames: map[uint32]string{1: "wall"}}
}

func TestDecalProjectCurvedCylinder(t *testing.T) {
	const radius = 0.5
	const offset = 0.005
	target := makeTestCylinderScene("barrel", radius, 1.2, 64)

	opts := DecalOptions{
		Pos:       [3]float64{0, 0, 1.5},
		HasPos:    true,
		Dir:       [3]float64{0, 0, -1},
		HasDir:    true,
		Size:      [2]float64{0.4, 0.4},
		Subdiv:    8,
		Offset:    offset,
		OffsetSet: true,
		DecalOnly: true,
	}

	out1, rep1, err := ProjectMeshDecal(target, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecal: %v", err)
	}
	if rep1.TotalVertices != 81 || rep1.HitVertices != 81 {
		t.Fatalf("got hits %d/%d, want 81/81", rep1.HitVertices, rep1.TotalVertices)
	}
	if rep1.Triangles != 128 {
		t.Fatalf("got %d triangles, want 128", rep1.Triangles)
	}
	if rep1.Coverage != 1 {
		t.Fatalf("got coverage %v, want 1", rep1.Coverage)
	}
	if !rep1.HasTangents {
		t.Fatalf("expected regenerated tangents")
	}
	if len(out1.Built.Drawables) != 1 || out1.Built.Drawables[0].Object != "decal" {
		t.Fatalf("expected 1 decal drawable, got %d", len(out1.Built.Drawables))
	}

	m := out1.Built.Drawables[0].Parts[0].Mesh
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents length %d != positions %d", len(m.Tangents), len(m.Positions))
	}
	var minU, maxU, minV, maxV float32 = 1, 0, 1, 0
	for i, p := range m.Positions {
		rXZ := math.Hypot(float64(p.X), float64(p.Z))
		if math.Abs(rXZ-(radius+offset)) > 2e-3 {
			t.Fatalf("vertex %d radial distance %.5f, want ~%.5f", i, rXZ, radius+offset)
		}
		n := m.Normals[i]
		dot := (float64(p.X)*float64(n.X) + float64(p.Z)*float64(n.Z)) / rXZ
		if dot < 0.99 {
			t.Fatalf("vertex %d normal (%v) not radially outward (dot=%.4f)", i, n, dot)
		}
		uv := m.UVs[i]
		minU, maxU = min(minU, uv.X), max(maxU, uv.X)
		minV, maxV = min(minV, uv.Y), max(maxV, uv.Y)
	}
	if minU != 0 || maxU != 1 || minV != 0 || maxV != 1 {
		t.Fatalf("UV0 bounds [%v,%v]x[%v,%v], want [0,1]x[0,1]", minU, maxU, minV, maxV)
	}

	// Determinism check: identical second run.
	out2, rep2, err := ProjectMeshDecal(target, opts)
	if err != nil {
		t.Fatalf("second ProjectMeshDecal: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("non-deterministic report:\n1: %+v\n2: %+v", rep1, rep2)
	}
	m2 := out2.Built.Drawables[0].Parts[0].Mesh
	for i := range m.Positions {
		if m.Positions[i] != m2.Positions[i] || m.Normals[i] != m2.Normals[i] || m.Tangents[i] != m2.Tangents[i] {
			t.Fatalf("non-deterministic vertex %d", i)
		}
	}
}

func TestDecalClipOverhangAndDepth(t *testing.T) {
	target := makeTestTwoPlaneScene()
	out, rep, err := ProjectMeshDecal(target, DecalOptions{
		Pos:       [3]float64{0, 0, 1},
		HasPos:    true,
		Dir:       [3]float64{0, 0, -1},
		HasDir:    true,
		Size:      [2]float64{1.0, 1.0},
		Subdiv:    8,
		Offset:    0.002,
		OffsetSet: true,
		Depth:     0.1,
		DecalOnly: true,
	})
	if err != nil {
		t.Fatalf("ProjectMeshDecal: %v", err)
	}
	if rep.HitVertices >= rep.TotalVertices {
		t.Fatalf("expected overhang clipped, got %d/%d hits", rep.HitVertices, rep.TotalVertices)
	}
	if rep.Coverage <= 0 || rep.Coverage >= 0.5 {
		t.Fatalf("expected partial coverage in (0, 0.5), got %v", rep.Coverage)
	}
	m := out.Built.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		if math.Abs(float64(p.Z)-0.002) > 1e-4 {
			t.Fatalf("vertex %d landed at z=%v (expected front plane z=0.002, not back wall)", i, p.Z)
		}
	}
}

func TestDecalNormalAlignAndRoll(t *testing.T) {
	target := makeTestSphereScene("orb", 0.5, 24, 48)
	_, rep0, err := ProjectMeshDecal(target, DecalOptions{
		Pos:         [3]float64{0.8, 0.8, 0.8},
		HasPos:      true,
		AlignNormal: true,
		Size:        [2]float64{0.3, 0.15},
		Subdiv:      6,
		Offset:      0.003,
		OffsetSet:   true,
		DecalOnly:   true,
	})
	if err != nil {
		t.Fatalf("ProjectMeshDecal align normal: %v", err)
	}
	invSqrt3 := -1.0 / math.Sqrt(3)
	for a := range 3 {
		if math.Abs(rep0.Direction[a]-invSqrt3) > 0.05 {
			t.Fatalf("aligned direction[%d] = %v, want ~%v", a, rep0.Direction[a], invSqrt3)
		}
	}
	if rep0.Coverage < 0.9 {
		t.Fatalf("expected high coverage on sphere, got %v", rep0.Coverage)
	}

	_, rep90, err := ProjectMeshDecal(target, DecalOptions{
		Pos:       [3]float64{0, 0, 1.5},
		HasPos:    true,
		Dir:       [3]float64{0, 0, -1},
		HasDir:    true,
		Size:      [2]float64{0.4, 0.1},
		RotDeg:    90,
		Subdiv:    4,
		Offset:    0.002,
		OffsetSet: true,
		DecalOnly: true,
	})
	if err != nil {
		t.Fatalf("ProjectMeshDecal rot 90: %v", err)
	}
	spanX := rep90.Bounds.Max[0] - rep90.Bounds.Min[0]
	spanY := rep90.Bounds.Max[1] - rep90.Bounds.Min[1]
	if spanY <= spanX*2 {
		t.Fatalf("90 deg roll should orient long axis along Y: spanX=%.4f spanY=%.4f", spanX, spanY)
	}
}

func TestDecalMergedAndTextureAlphaBlend(t *testing.T) {
	target := makeTestCylinderScene("prop", 0.5, 1.0, 32)
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 60, B: 40, A: 200})
		}
	}
	tex := &scenemodel.Texture{Name: "logo.png", Image: img, Mipmaps: true}

	out, rep, err := ProjectMeshDecal(target, DecalOptions{
		Name:      "faction_logo",
		Pos:       [3]float64{0, 0, 1.5},
		HasPos:    true,
		Size:      [2]float64{0.3, 0.3},
		Subdiv:    4,
		Texture:   tex,
		DecalOnly: false,
	})
	if err != nil {
		t.Fatalf("ProjectMeshDecal merged: %v", err)
	}
	if rep.Name != "faction_logo" {
		t.Fatalf("got name %q, want faction_logo", rep.Name)
	}
	if len(out.Built.Drawables) != 2 {
		t.Fatalf("expected 2 drawables (target + decal), got %d", len(out.Built.Drawables))
	}
	decalPart := out.Built.Drawables[1].Parts[0]
	if decalPart.Material.AlphaMode != render3d.AlphaBlend {
		t.Fatalf("expected AlphaBlend for textured decal, got %v", decalPart.Material.AlphaMode)
	}
	if decalPart.Material.BaseColorTexture == nil {
		t.Fatalf("expected BaseColorTexture set")
	}
	if decalPart.Material.BaseColorTexture.Sampler.AddressU != gpu.AddressClampToEdge {
		t.Fatalf("expected clamp-to-edge sampler for decal texture")
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(out.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glbBytes) < 100 {
		t.Fatalf("unexpectedly small GLB output: %d bytes", len(glbBytes))
	}
}

func TestDecalColorAlphaAndMissError(t *testing.T) {
	target := makeTestTwoPlaneScene()

	outBlend, _, err := ProjectMeshDecal(target, DecalOptions{
		Pos:       [3]float64{0, 0, 1},
		HasPos:    true,
		Dir:       [3]float64{0, 0, -1},
		HasDir:    true,
		Size:      [2]float64{0.2, 0.2},
		Subdiv:    2,
		ColorHex:  "#ff334480",
		DecalOnly: true,
	})
	if err != nil {
		t.Fatalf("ProjectMeshDecal rgba color: %v", err)
	}
	if outBlend.Built.Drawables[0].Parts[0].Material.AlphaMode != render3d.AlphaBlend {
		t.Fatalf("expected AlphaBlend for #rrggbbaa with alpha < 1")
	}

	_, _, err = ProjectMeshDecal(target, DecalOptions{
		Pos:    [3]float64{0, 0, 2},
		HasPos: true,
		Dir:    [3]float64{0, 0, 1},
		HasDir: true,
		Size:   [2]float64{0.2, 0.2},
		Subdiv: 2,
	})
	if err == nil {
		t.Fatalf("expected error when decal rays miss target completely")
	}
}

// MaxAngle keeps the decal off the steep sides of a cylinder, as the former kiln meshdecal -max-angle did.
func TestDecalMaxAngleDropsSteepHits(t *testing.T) {
	target := makeTestCylinderScene("barrel", 0.5, 1.2, 64)
	opts := DecalOptions{
		Pos:       [3]float64{0, 0, 1.5},
		HasPos:    true,
		Dir:       [3]float64{0, 0, -1},
		HasDir:    true,
		Size:      [2]float64{0.96, 0.4},
		Subdiv:    16,
		Depth:     1,
		DecalOnly: true,
	}
	_, all, err := ProjectMeshDecal(target, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecal without max-angle: %v", err)
	}
	if all.AngleRejected != 0 {
		t.Fatalf("without max-angle rejected %d hits, want 0", all.AngleRejected)
	}
	opts.MaxAngle = 45
	out, rep, err := ProjectMeshDecal(target, opts)
	if err != nil {
		t.Fatalf("ProjectMeshDecal with max-angle: %v", err)
	}
	if rep.AngleRejected == 0 || rep.HitVertices+rep.AngleRejected != all.HitVertices || rep.Triangles >= all.Triangles {
		t.Fatalf("max-angle 45 kept %d hits, rejected %d, %d triangles; without it %d hits, %d triangles", rep.HitVertices, rep.AngleRejected, rep.Triangles, all.HitVertices, all.Triangles)
	}
	minZ := math.Cos(45*math.Pi/180) - 1e-4
	for i, n := range out.Built.Drawables[0].Parts[0].Mesh.Normals {
		if float64(n.Z) < minZ {
			t.Fatalf("vertex %d normal %v is more than 45 degrees from +Z", i, n)
		}
	}
	opts.MaxAngle = 181
	if _, _, err := ProjectMeshDecal(target, opts); err == nil {
		t.Fatal("max-angle 181 was accepted")
	}
}
