package authoruv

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
	"github.com/nsgo-dev/nsgo/core"
)

func uvunwTestBuilt(mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("prop")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "prop",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.4, W: 1}},
				Mesh:       mesh,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

// uvunwTestWeldedCylinder builds a welded Y-axis cylinder (no duplicated seam vertices).
func uvunwTestWeldedCylinder(segs int, radius, height float64) render3d.Mesh {
	var m render3d.Mesh
	halfH := height * 0.5
	for ring := range 2 {
		y := -halfH
		if ring == 1 {
			y = halfH
		}
		for s := range segs {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			x := radius * math.Sin(ang)
			z := radius * math.Cos(ang)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(math.Sin(ang)), Y: 0, Z: float32(math.Cos(ang))})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(s) * 0.01, Y: float32(ring) * 0.5})
		}
	}
	for s := range segs {
		next := (s + 1) % segs
		b0 := uint32(s)
		b1 := uint32(next)
		t0 := uint32(segs + s)
		t1 := uint32(segs + next)
		m.Indices = append(m.Indices, b0, b1, t1, b0, t1, t0)
	}
	return m
}

// uvunwTestWeldedSphere builds a welded UV sphere with shared pole vertices and no seam duplicates.
func uvunwTestWeldedSphere(lonSegs, latRings int, radius float64) render3d.Mesh {
	var m render3d.Mesh
	// Vertex 0: south pole, Vertex 1: north pole.
	m.Positions = append(m.Positions,
		math3d.Vec3{X: 0, Y: float32(-radius), Z: 0},
		math3d.Vec3{X: 0, Y: float32(radius), Z: 0},
	)
	m.Normals = append(m.Normals,
		math3d.Vec3{X: 0, Y: -1, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
	)
	m.UVs = append(m.UVs, math3d.Vec2{X: 0.1, Y: 0.1}, math3d.Vec2{X: 0.2, Y: 0.9})

	for r := 1; r < latRings; r++ {
		lat := -0.5*math.Pi + math.Pi*float64(r)/float64(latRings)
		y := radius * math.Sin(lat)
		ringR := radius * math.Cos(lat)
		for s := range lonSegs {
			ang := 2.0 * math.Pi * float64(s) / float64(lonSegs)
			x := ringR * math.Sin(ang)
			z := ringR * math.Cos(ang)
			p := math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, p.Norm())
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(s) * 0.02, Y: float32(r) * 0.05})
		}
	}

	ringStart := func(r int) uint32 {
		return uint32(2 + (r-1)*lonSegs)
	}

	// South pole cap.
	south := uint32(0)
	firstRing := ringStart(1)
	for s := range lonSegs {
		next := (s + 1) % lonSegs
		m.Indices = append(m.Indices, south, firstRing+uint32(next), firstRing+uint32(s))
	}

	// Middle quads.
	for r := 1; r < latRings-1; r++ {
		a := ringStart(r)
		b := ringStart(r + 1)
		for s := range lonSegs {
			next := (s + 1) % lonSegs
			v00 := a + uint32(s)
			v01 := a + uint32(next)
			v10 := b + uint32(s)
			v11 := b + uint32(next)
			m.Indices = append(m.Indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// North pole cap.
	north := uint32(1)
	lastRing := ringStart(latRings - 1)
	for s := range lonSegs {
		next := (s + 1) % lonSegs
		m.Indices = append(m.Indices, north, lastRing+uint32(s), lastRing+uint32(next))
	}
	return m
}

// uvunwTestXZQuad builds a 2m x 2m horizontal quad in the XZ plane.
func uvunwTestXZQuad() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: 1},
			{X: -1, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.1, Y: 0.2},
			{X: 0.3, Y: 0.4},
			{X: 0.5, Y: 0.6},
			{X: 0.7, Y: 0.8},
		},
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
}

func uvunwAssertNoWideUTris(t *testing.T, m render3d.Mesh, channel int, maxSpan float64) {
	t.Helper()
	uvs := m.UVs
	if channel == 1 {
		uvs = m.UV2s
	}
	for ti := 0; ti+2 < len(m.Indices); ti += 3 {
		u0 := float64(uvs[m.Indices[ti]].X)
		u1 := float64(uvs[m.Indices[ti+1]].X)
		u2 := float64(uvs[m.Indices[ti+2]].X)
		uMin := min(u0, min(u1, u2))
		uMax := max(u0, max(u1, u2))
		if uMax-uMin > maxSpan {
			t.Fatalf("triangle %d has U span %.4f > %.4f (us=[%.4f, %.4f, %.4f])", ti/3, uMax-uMin, maxSpan, u0, u1, u2)
		}
	}
}

func TestUVUnwrapCylinderSeamSplit(t *testing.T) {
	b := uvunwTestBuilt(uvunwTestWeldedCylinder(16, 1.0, 2.0))
	opts := DefaultUVUnwrapOptions()
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV cylinder: %v", err)
	}
	if rep.Mode != UVUnwrapModeCylinder || rep.Axis != UVUnwrapAxisY || rep.Channel != 0 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.Triangles != 32 {
		t.Fatalf("Triangles = %d, want 32", rep.Triangles)
	}
	if rep.SeamTrianglesFixed == 0 {
		t.Fatalf("SeamTrianglesFixed = 0, want > 0 for welded cylinder")
	}
	if rep.VerticesAfter <= rep.VerticesBefore {
		t.Fatalf("expected seam vertices to split: %d -> %d", rep.VerticesBefore, rep.VerticesAfter)
	}
	if math.Abs(rep.UVBoundsMin[1]-0.0) > 1e-5 || math.Abs(rep.UVBoundsMax[1]-1.0) > 1e-5 {
		t.Fatalf("cylinder V bounds = [%.6f, %.6f], want [0, 1]", rep.UVBoundsMin[1], rep.UVBoundsMax[1])
	}

	m := b.Drawables[0].Parts[0].Mesh
	uvunwAssertNoWideUTris(t, m, 0, 0.5)
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents len = %d, want %d", len(m.Tangents), len(m.Positions))
	}

	// Verify -seam-angle rotates the seam without creating wide triangles.
	bRot := uvunwTestBuilt(uvunwTestWeldedCylinder(16, 1.0, 2.0))
	rotOpts := DefaultUVUnwrapOptions()
	rotOpts.SeamAngleDeg = 90
	repRot, err := UnwrapBuiltUV(bRot, rotOpts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV cylinder seam-angle: %v", err)
	}
	if repRot.SeamTrianglesFixed == 0 {
		t.Fatalf("SeamTrianglesFixed = 0 with seam-angle=90, want > 0")
	}
	uvunwAssertNoWideUTris(t, bRot.Drawables[0].Parts[0].Mesh, 0, 0.5)

	// Verify -tile-size maps cylinder V at world scale (height=2m, tile-size=0.5m -> V in [0, 4]).
	bWorld := uvunwTestBuilt(uvunwTestWeldedCylinder(16, 1.0, 2.0))
	worldOpts := DefaultUVUnwrapOptions()
	worldOpts.TileSize = 0.5
	repWorld, err := UnwrapBuiltUV(bWorld, worldOpts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV cylinder tile-size: %v", err)
	}
	if math.Abs(repWorld.UVBoundsMax[1]-4.0) > 1e-5 {
		t.Fatalf("world-scale cylinder max V = %.6f, want 4.0", repWorld.UVBoundsMax[1])
	}
}

func TestUVUnwrapSphereSeamAndPoles(t *testing.T) {
	b := uvunwTestBuilt(uvunwTestWeldedSphere(16, 8, 1.0))
	opts := DefaultUVUnwrapOptions()
	opts.Mode = UVUnwrapModeSphere
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV sphere: %v", err)
	}
	if rep.Mode != UVUnwrapModeSphere {
		t.Fatalf("Mode = %q, want %q", rep.Mode, UVUnwrapModeSphere)
	}
	if rep.SeamTrianglesFixed == 0 {
		t.Fatalf("SeamTrianglesFixed = 0, want > 0 for welded sphere")
	}
	if rep.VerticesAfter <= rep.VerticesBefore {
		t.Fatalf("expected seam and pole vertices to split: %d -> %d", rep.VerticesBefore, rep.VerticesAfter)
	}
	if math.Abs(rep.UVBoundsMin[1]-0.0) > 1e-5 || math.Abs(rep.UVBoundsMax[1]-1.0) > 1e-5 {
		t.Fatalf("sphere V bounds = [%.6f, %.6f], want [0, 1]", rep.UVBoundsMin[1], rep.UVBoundsMax[1])
	}

	m := b.Drawables[0].Parts[0].Mesh
	uvunwAssertNoWideUTris(t, m, 0, 0.5)
}

func TestUVUnwrapPlanar(t *testing.T) {
	b := uvunwTestBuilt(uvunwTestXZQuad())
	opts := DefaultUVUnwrapOptions()
	opts.Mode = UVUnwrapModePlanar
	opts.Axis = UVUnwrapAxisY
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV planar: %v", err)
	}
	if rep.VerticesBefore != 4 || rep.VerticesAfter != 4 {
		t.Fatalf("planar quad verts = %d -> %d, want 4 -> 4", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.SeamTrianglesFixed != 0 {
		t.Fatalf("SeamTrianglesFixed = %d, want 0 for planar", rep.SeamTrianglesFixed)
	}
	if rep.UVBoundsMin != [2]float64{0, 0} || rep.UVBoundsMax != [2]float64{1, 1} {
		t.Fatalf("planar bounds = %v..%v, want [0,0]..[1,1]", rep.UVBoundsMin, rep.UVBoundsMax)
	}

	// Verify world-scale planar via TileSize (2m x 2m quad at tile-size=0.5m -> [0, 4] x [0, 4]).
	bWorld := uvunwTestBuilt(uvunwTestXZQuad())
	optsWorld := opts
	optsWorld.TileSize = 0.5
	repWorld, err := UnwrapBuiltUV(bWorld, optsWorld)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV planar tile-size: %v", err)
	}
	if repWorld.UVBoundsMin != [2]float64{0, 0} || repWorld.UVBoundsMax != [2]float64{4, 4} {
		t.Fatalf("world-scale planar bounds = %v..%v, want [0,0]..[4,4]", repWorld.UVBoundsMin, repWorld.UVBoundsMax)
	}
}

func TestUVUnwrapTile(t *testing.T) {
	b := uvunwTestBuilt(uvunwTestXZQuad())
	opts := DefaultUVUnwrapOptions()
	opts.Mode = UVUnwrapModePlanar
	opts.Axis = UVUnwrapAxisY
	opts.Tile = [2]float64{2, 3}
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV tile: %v", err)
	}
	if rep.UVBoundsMin != [2]float64{0, 0} || rep.UVBoundsMax != [2]float64{2, 3} {
		t.Fatalf("tiled bounds = %v..%v, want [0,0]..[2,3]", rep.UVBoundsMin, rep.UVBoundsMax)
	}
}

func TestUVUnwrapChannel1PreservesChannel0(t *testing.T) {
	orig := uvunwTestXZQuad()
	origUV0 := append([]math3d.Vec2(nil), orig.UVs...)
	origIdx := append([]uint32(nil), orig.Indices...)
	b := uvunwTestBuilt(orig)

	opts := DefaultUVUnwrapOptions()
	opts.Mode = UVUnwrapModePlanar
	opts.Channel = 1
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV channel 1: %v", err)
	}
	if rep.Channel != 1 {
		t.Fatalf("Channel = %d, want 1", rep.Channel)
	}
	m := b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != len(m.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(m.UV2s), len(m.Positions))
	}
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("UVs len = %d, want %d", len(m.UVs), len(m.Positions))
	}
	if len(m.Indices) != len(origIdx) {
		t.Fatalf("Indices len = %d, want %d", len(m.Indices), len(origIdx))
	}
	for ci := range origIdx {
		gotUV0 := m.UVs[m.Indices[ci]]
		wantUV0 := origUV0[origIdx[ci]]
		if gotUV0 != wantUV0 {
			t.Fatalf("TEXCOORD_0 modified at corner %d: got %v, want %v", ci, gotUV0, wantUV0)
		}
	}
	if len(m.Tangents) != 0 {
		t.Fatalf("expected tangents not to be regenerated for channel 1, got %d", len(m.Tangents))
	}
}

func TestUVUnwrapPreservesAttributesAcrossSplit(t *testing.T) {
	mesh := uvunwTestWeldedCylinder(12, 1.0, 2.0)
	n := len(mesh.Positions)
	mesh.Colors = make([]core.Color, n)
	mesh.LinearColors = make([]math3d.Vec4, n)
	vertColors := make([]math3d.Vec4, n)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	morphPos := make([]math3d.Vec3, n)
	for i := range n {
		mesh.Colors[i] = core.RGB(uint32(i * 0x050505))
		mesh.LinearColors[i] = math3d.Vec4{X: float32(i) / float32(n), Y: 0.5, Z: 1, W: 1}
		vertColors[i] = math3d.Vec4{X: 1, Y: float32(i) / float32(n), Z: 0, W: 1}
		joints[i] = [4]uint16{uint16(i % 2), 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
		morphPos[i] = math3d.Vec3{Y: float32(i) * 0.01}
	}
	b := uvunwTestBuilt(mesh)
	b.Drawables[0].Parts[0].VertexColors = vertColors
	b.Drawables[0].Parts[0].Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	if err := b.Drawables[0].SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "stretch", Positions: morphPos}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}

	opts := DefaultUVUnwrapOptions()
	opts.RecalcTangents = false
	rep, err := UnwrapBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("UnwrapBuiltUV: %v", err)
	}

	p := &b.Drawables[0].Parts[0]
	gotN := len(p.Mesh.Positions)
	if gotN <= n || gotN != rep.VerticesAfter {
		t.Fatalf("verts = %d (report %d), want > %d", gotN, rep.VerticesAfter, n)
	}
	if len(p.Mesh.Normals) != gotN || len(p.Mesh.Colors) != gotN || len(p.Mesh.LinearColors) != gotN {
		t.Fatalf("mesh attribute counts mismatch: normals=%d colors=%d linColors=%d (want %d)",
			len(p.Mesh.Normals), len(p.Mesh.Colors), len(p.Mesh.LinearColors), gotN)
	}
	if len(p.VertexColors) != gotN {
		t.Fatalf("VertexColors len = %d, want %d", len(p.VertexColors), gotN)
	}
	if p.Skin == nil || len(p.Skin.Joints) != gotN || len(p.Skin.Weights) != gotN {
		t.Fatalf("Skin not expanded to %d vertices", gotN)
	}
	mts := b.Drawables[0].MorphTargets(0)
	if len(mts) != 1 || len(mts[0].Positions) != gotN {
		t.Fatalf("MorphTargets not expanded to %d vertices", gotN)
	}
}

func TestUVUnwrapGLBRoundTripAndDeterminism(t *testing.T) {
	runOnce := func() []byte {
		b := uvunwTestBuilt(uvunwTestWeldedSphere(16, 8, 1.0))
		opts := DefaultUVUnwrapOptions()
		opts.Mode = UVUnwrapModeSphere
		if _, err := UnwrapBuiltUV(b, opts); err != nil {
			t.Fatalf("UnwrapBuiltUV: %v", err)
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
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected GLB mesh structure: %d meshes", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != len(prim.Positions) {
		t.Fatalf("round-tripped GLB TexCoords0 = %d, want %d", len(prim.TexCoords0), len(prim.Positions))
	}
	if len(prim.Tangents) != len(prim.Positions) {
		t.Fatalf("round-tripped GLB Tangents = %d, want %d", len(prim.Tangents), len(prim.Positions))
	}
}

func TestUVUnwrapValidationErrors(t *testing.T) {
	b := uvunwTestBuilt(uvunwTestXZQuad())
	if _, err := UnwrapBuiltUV(nil, DefaultUVUnwrapOptions()); err == nil {
		t.Fatal("expected error for nil Built")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{Mode: "box"}); err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{Axis: "w"}); err == nil {
		t.Fatal("expected error for invalid axis")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{SeamAngleDeg: math.NaN()}); err == nil {
		t.Fatal("expected error for NaN seam-angle")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{Tile: [2]float64{-1, 1}}); err == nil {
		t.Fatal("expected error for negative tile")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{TileSize: -1}); err == nil {
		t.Fatal("expected error for negative tile-size")
	}
	if _, err := UnwrapBuiltUV(b, UVUnwrapOptions{Channel: 2}); err == nil {
		t.Fatal("expected error for channel 2")
	}
	if _, err := ParseUVUnwrapTile("0"); err == nil {
		t.Fatal("expected error for zero tile")
	}
	if _, err := ParseUVUnwrapTile("1,2,3"); err == nil {
		t.Fatal("expected error for 3-component tile")
	}
	if v, err := ParseUVUnwrapTile("2.5"); err != nil || v != [2]float64{2.5, 2.5} {
		t.Fatalf("ParseUVUnwrapTile(2.5) = %v, %v; want [2.5 2.5], nil", v, err)
	}
}

// TestUnwrapReadsUnmirrored counts mirrored triangles, whose UV area is positive because glTF's V points down, for every mode and axis: none on a solid seen from outside, and with -mode planar none on the side that faces the viewer.
func TestUnwrapReadsUnmirrored(t *testing.T) {
	for _, mode := range []string{UVUnwrapModeCylinder, UVUnwrapModeSphere, UVUnwrapModePlanar} {
		for ai, axis := range []string{UVUnwrapAxisX, UVUnwrapAxisY, UVUnwrapAxisZ} {
			mesh := uvunwTestWeldedSphere(16, 8, 1)
			b := uvunwTestBuilt(mesh)
			opts := DefaultUVUnwrapOptions()
			opts.Mode, opts.Axis = mode, axis
			if _, err := UnwrapBuiltUV(b, opts); err != nil {
				t.Fatal(err)
			}
			m := b.Drawables[0].Parts[0].Mesh
			mirrored, seen := 0, 0
			for i := 0; i < len(m.Indices); i += 3 {
				v := m.Indices[i : i+3]
				n := m.Positions[v[1]].Sub(m.Positions[v[0]]).Cross(m.Positions[v[2]].Sub(m.Positions[v[0]]))
				if mode == UVUnwrapModePlanar && [3]float32{n.X, n.Y, n.Z}[ai] <= 1e-4 {
					continue
				}
				a, p, q := m.UVs[v[0]], m.UVs[v[1]], m.UVs[v[2]]
				seen++
				if (p.X-a.X)*(q.Y-a.Y)-(p.Y-a.Y)*(q.X-a.X) > 1e-7 {
					mirrored++
				}
			}
			if mirrored > 0 || seen < 50 {
				t.Errorf("%s around %s: %d of %d triangles are mirrored", mode, axis, mirrored, seen)
			}
			// With the axis up, the top of the image is at the top of the model.
			if axis == UVUnwrapAxisY && mode != UVUnwrapModePlanar {
				for i, p := range m.Positions {
					if top := p.Y > 0; math.Abs(float64(p.Y)) > 0.1 && top != (m.UVs[i].Y < 0.5) {
						t.Fatalf("%s: height %.2f has V %.2f", mode, p.Y, m.UVs[i].Y)
					}
				}
			}
		}
	}
}
