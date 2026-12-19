package scenespline

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildTestUVSphereScene(center [3]float64, radius float64, stacks, slices int) *sceneclothedit1.Scene {
	positions := make([]math3d.Vec3, 0, (stacks+1)*(slices+1))
	normals := make([]math3d.Vec3, 0, (stacks+1)*(slices+1))
	uvs := make([]math3d.Vec2, 0, (stacks+1)*(slices+1))
	indices := make([]uint32, 0, stacks*slices*6)

	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(center[0] + radius*nx),
				Y: float32(center[1] + radius*ny),
				Z: float32(center[2] + radius*nz),
			})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(slices + 1)
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			// CCW outward winding for (phi, theta) parameterization.
			indices = append(indices, a, d, b, d, c, b)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sphere")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sphere",
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.6, Z: 0.5, W: 1},
					Roughness: 0.6,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          "sphere.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "sphere_mat"},
	}
}

func buildHardEdgedCubeScene(half float32) *sceneclothedit1.Scene {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	h := half
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{v3(0, 0, 1), [4]math3d.Vec3{v3(-h, -h, h), v3(h, -h, h), v3(h, h, h), v3(-h, h, h)}},
		{v3(0, 0, -1), [4]math3d.Vec3{v3(h, -h, -h), v3(-h, -h, -h), v3(-h, h, -h), v3(h, h, -h)}},
		{v3(1, 0, 0), [4]math3d.Vec3{v3(h, -h, h), v3(h, -h, -h), v3(h, h, -h), v3(h, h, h)}},
		{v3(-1, 0, 0), [4]math3d.Vec3{v3(-h, -h, -h), v3(-h, -h, h), v3(-h, h, h), v3(-h, h, -h)}},
		{v3(0, 1, 0), [4]math3d.Vec3{v3(-h, h, h), v3(h, h, h), v3(h, h, -h), v3(-h, h, -h)}},
		{v3(0, -1, 0), [4]math3d.Vec3{v3(-h, -h, -h), v3(h, -h, -h), v3(h, -h, h), v3(-h, -h, h)}},
	}
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	fUV := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, fUV[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "cube.glb", Built: built, MaterialNames: map[uint32]string{1: "cube_mat"}}
}

func TestHairCardAllStyles(t *testing.T) {
	styles := []string{scenescatter.HairStyleBob, scenescatter.HairStyleLong, scenescatter.HairStyleSpiky, scenescatter.HairStylePonytail, scenescatter.HairStyleMohawk}
	boundsByStyle := make(map[string]scenecore4.Box, len(styles))
	scalp := scenescatter.NewDefaultScalp()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildHairCards(scenescatter.HairCardSpec{
				Style:    style,
				Strands:  24,
				Segments: 8,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("BuildHairCards(%s): %v", style, err)
			}
			boundsByStyle[style] = stats.Bounds

			wantVerts := 24 * (8 + 1) * 3
			wantTris := 24 * 8 * 4
			if stats.Vertices != wantVerts || stats.Triangles != wantTris {
				t.Fatalf("got (%d verts, %d tris), want (%d, %d)", stats.Vertices, stats.Triangles, wantVerts, wantTris)
			}
			if !stats.HasTangents || !stats.HasVertexColors || !stats.DoubleSided {
				t.Fatalf("expected tangents, vertex colors, double-sided: %+v", stats)
			}

			part := sc.Built.Drawables[0].Parts[0]
			m := part.Mesh
			if !part.Material.DoubleSided {
				t.Fatal("material must be double-sided")
			}
			if len(m.UVs) != wantVerts || len(m.LinearColors) != wantVerts || len(part.VertexColors) != wantVerts || len(m.Tangents) != wantVerts {
				t.Fatalf("attribute length mismatch: uv=%d lc=%d vc=%d tan=%d want=%d",
					len(m.UVs), len(m.LinearColors), len(part.VertexColors), len(m.Tangents), wantVerts)
			}

			// Verify UV0 in [0,1]^2, outward canopy normals, COLOR_0 channels, and scalp clearance.
			outwardDotSum := 0.0
			strandIDs := make(map[float32]bool)
			vertsPerStrand := (8 + 1) * 3
			for sIdx := range 24 {
				base := sIdx * vertsPerStrand
				id := m.LinearColors[base].Y
				strandIDs[id] = true
				rootAO := m.LinearColors[base].Z
				tipAO := m.LinearColors[base+vertsPerStrand-1].Z
				if tipAO <= rootAO {
					t.Fatalf("strand %d expected root AO (%v) < tip AO (%v)", sIdx, rootAO, tipAO)
				}
				for k := 0; k <= 8; k++ {
					wantT := float32(k) / 8.0
					// Centerline vertex (j=1) must stay outside the default head ellipsoid.
					cVert := m.Positions[base+k*3+1]
					cp := [3]float64{float64(cVert.X), float64(cVert.Y), float64(cVert.Z)}
					if !scalp.IsOutside(cp, 1e-3) {
						t.Fatalf("style %s strand %d seg %d penetrated scalp at %v", style, sIdx, k, cp)
					}
					for j := range 3 {
						vi := base + k*3 + j
						uv := m.UVs[vi]
						if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
							t.Fatalf("UV out of [0,1]^2: %v", uv)
						}
						if math.Abs(float64(uv.Y-wantT)) > 1e-5 {
							t.Fatalf("UV.V = %v, want %v", uv.Y, wantT)
						}
						vc := m.LinearColors[vi]
						if math.Abs(float64(vc.X-wantT)) > 1e-5 {
							t.Fatalf("COLOR_0.R = %v, want %v", vc.X, wantT)
						}
						if vc.Y != id {
							t.Fatalf("COLOR_0.G changed within strand: %v vs %v", vc.Y, id)
						}
						if vc.W != 1.0 {
							t.Fatalf("COLOR_0.A = %v, want 1.0", vc.W)
						}
						n := m.Normals[vi]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("non-unit normal %v (len=%v)", n, nLen)
						}
						p := m.Positions[vi]
						outDir := scenescatter.HcNormalize([3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
						outwardDotSum += scenecore3.Dot3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)}, outDir)
					}
				}
			}
			if len(strandIDs) < 20 {
				t.Fatalf("expected distinct per-strand random IDs, got only %d unique", len(strandIDs))
			}
			if avgDot := outwardDotSum / float64(wantVerts); avgDot <= 0.3 {
				t.Fatalf("expected outward canopy-blended normals (avg dot > 0.3), got %.3f", avgDot)
			}

			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			if len(glb) < 256 {
				t.Fatalf("GLB unexpectedly small: %d bytes", len(glb))
			}
		})
	}

	// Style silhouette checks.
	if boundsByStyle[scenescatter.HairStyleLong].Min[1] >= boundsByStyle[scenescatter.HairStyleBob].Min[1] {
		t.Errorf("expected long hair min Y (%.4f) < bob min Y (%.4f)",
			boundsByStyle[scenescatter.HairStyleLong].Min[1], boundsByStyle[scenescatter.HairStyleBob].Min[1])
	}
	if boundsByStyle[scenescatter.HairStyleMohawk].Max[1] <= boundsByStyle[scenescatter.HairStyleBob].Max[1] {
		t.Errorf("expected mohawk max Y (%.4f) > bob max Y (%.4f)",
			boundsByStyle[scenescatter.HairStyleMohawk].Max[1], boundsByStyle[scenescatter.HairStyleBob].Max[1])
	}
	if boundsByStyle[scenescatter.HairStylePonytail].Min[2] >= boundsByStyle[scenescatter.HairStyleBob].Min[2] {
		t.Errorf("expected ponytail min Z (%.4f) < bob min Z (%.4f)",
			boundsByStyle[scenescatter.HairStylePonytail].Min[2], boundsByStyle[scenescatter.HairStyleBob].Min[2])
	}
}

func TestHairCardCustomHeadBVH(t *testing.T) {
	dir := t.TempDir()
	center := [3]float64{0.45, 1.65, -0.25}
	radius := 0.14
	headScene := buildTestUVSphereScene(center, radius, 14, 20)
	glbBytes, _, err := sceneexportglb.ExportGLB(headScene.Built, nil)
	if err != nil {
		t.Fatalf("export head glb: %v", err)
	}
	headPath := filepath.Join(dir, "custom_head.glb")
	if err := os.WriteFile(headPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write head glb: %v", err)
	}

	sc, stats, err := BuildHairCards(scenescatter.HairCardSpec{
		Style:    scenescatter.HairStyleBob,
		HeadPath: headPath,
		Strands:  20,
		Segments: 8,
		Seed:     99,
	})
	if err != nil {
		t.Fatalf("BuildHairCards(custom head): %v", err)
	}
	if !stats.CustomHead {
		t.Fatal("expected stats.CustomHead == true")
	}

	// Verify roots conform near the custom head center and centerline stays outside the sphere.
	m := sc.Built.Drawables[0].Parts[0].Mesh
	vertsPerStrand := 9 * 3
	for sIdx := range 20 {
		base := sIdx * vertsPerStrand
		rootV := m.Positions[base+1]
		rootDist := scenescatter.HcLen(scenecore3.Sub3([3]float64{float64(rootV.X), float64(rootV.Y), float64(rootV.Z)}, center))
		if rootDist < radius*0.95 || rootDist > radius*1.20 {
			t.Fatalf("strand %d root dist %.4f not conformed to custom head radius %.4f", sIdx, rootDist, radius)
		}
		for k := 0; k <= 8; k++ {
			cv := m.Positions[base+k*3+1]
			d := scenescatter.HcLen(scenecore3.Sub3([3]float64{float64(cv.X), float64(cv.Y), float64(cv.Z)}, center))
			if d < radius*0.95 {
				t.Fatalf("strand %d seg %d penetrated custom head: dist=%.4f < r=%.4f", sIdx, k, d, radius)
			}
		}
	}
}

func TestHairCardDeterminism(t *testing.T) {
	curl := 0.2
	grav := 0.85
	spec := scenescatter.HairCardSpec{
		Style:    scenescatter.HairStyleLong,
		Strands:  16,
		Segments: 6,
		Curl:     &curl,
		Gravity:  &grav,
		Seed:     12345,
		Color:    "#4a3020",
	}
	s1, _, err := BuildHairCards(spec)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	s2, _, err := BuildHairCards(spec)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	b1, _, err := sceneexportglb.ExportGLB(s1.Built, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	b2, _, err := sceneexportglb.ExportGLB(s2.Built, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	if len(b1) != len(b2) {
		t.Fatalf("nondeterministic GLB length: %d vs %d", len(b1), len(b2))
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("nondeterministic GLB byte at %d: %d vs %d", i, b1[i], b2[i])
		}
	}
}

func TestHairCardValidation(t *testing.T) {
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{Style: "mullet"}); err == nil {
		t.Error("expected error for unknown style")
	}
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{Strands: -1}); err == nil {
		t.Error("expected error for negative strands")
	}
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{Segments: 1}); err == nil {
		t.Error("expected error for segments < 2")
	}
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{Color: "not-hex"}); err == nil {
		t.Error("expected error for invalid color")
	}
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{HeadPath: "/nonexistent/head.glb"}); err == nil {
		t.Error("expected error for missing head mesh")
	}
}

func TestFurShellGeneration(t *testing.T) {
	src := buildTestUVSphereScene([3]float64{0, 0, 0}, 0.5, 10, 14)
	srcPart := src.Built.Drawables[0].Parts[0]
	nSrcV := len(srcPart.Mesh.Positions)
	nSrcT := len(srcPart.Mesh.Indices) / 3

	const (
		layers = 8
		length = 0.04
		droop  = 0.016
	)
	out, stats, err := BuildFurShells(src, scenescatter.FurShellSpec{
		Layers:       layers,
		Length:       length,
		GravityDroop: droop,
	})
	if err != nil {
		t.Fatalf("BuildFurShells: %v", err)
	}
	if stats.SourceVertices != nSrcV || stats.SourceTriangles != nSrcT {
		t.Fatalf("source counts = (%d, %d), want (%d, %d)", stats.SourceVertices, stats.SourceTriangles, nSrcV, nSrcT)
	}
	if stats.Vertices != nSrcV*layers || stats.Triangles != nSrcT*layers {
		t.Fatalf("output counts = (%d, %d), want (%d, %d)", stats.Vertices, stats.Triangles, nSrcV*layers, nSrcT*layers)
	}
	if !stats.HasTangents || !stats.HasVertexColors || !stats.DoubleSided {
		t.Fatalf("expected tangents, vertex colors, double-sided: %+v", stats)
	}

	outPart := out.Built.Drawables[0].Parts[0]
	m := outPart.Mesh
	for li := range layers {
		h := float64(li) / float64(layers-1)
		wantR := float32(h)
		wantG := float32(1.0 - h)
		wantDroop := -droop * h * h

		base := li * nSrcV
		for vi := range nSrcV {
			// Verify UV0 preserved verbatim.
			if m.UVs[base+vi] != srcPart.Mesh.UVs[vi] {
				t.Fatalf("layer %d vert %d UV mismatch: got %v want %v", li, vi, m.UVs[base+vi], srcPart.Mesh.UVs[vi])
			}
			// Verify COLOR_0.R = h, COLOR_0.G = 1 - h, COLOR_0.A = 1.
			vc := m.LinearColors[base+vi]
			if math.Abs(float64(vc.X-wantR)) > 1e-5 || math.Abs(float64(vc.Y-wantG)) > 1e-5 || vc.W != 1.0 {
				t.Fatalf("layer %d vert %d COLOR_0 = %v, want R=%.4f G=%.4f A=1", li, vi, vc, wantR, wantG)
			}
			// Verify shell offset along smooth normal + quadratic -Y droop.
			p0 := srcPart.Mesh.Positions[vi]
			pi := m.Positions[base+vi]
			n := m.Normals[base+vi]
			wantX := float64(p0.X) + float64(n.X)*h*length
			wantY := float64(p0.Y) + float64(n.Y)*h*length + wantDroop
			wantZ := float64(p0.Z) + float64(n.Z)*h*length
			errDist := scenescatter.HcLen([3]float64{float64(pi.X) - wantX, float64(pi.Y) - wantY, float64(pi.Z) - wantZ})
			if errDist > 1e-4 {
				t.Fatalf("layer %d vert %d pos err %.6f (got %v, want %.4f,%.4f,%.4f)",
					li, vi, errDist, pi, wantX, wantY, wantZ)
			}
		}
	}

	// Verify GLB export and reload round-trip.
	glbBytes, _, err := sceneexportglb.ExportGLB(out.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(fur-shells): %v", err)
	}
	tmpPath := filepath.Join(t.TempDir(), "fur.glb")
	if err := os.WriteFile(tmpPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write fur.glb: %v", err)
	}
	reloaded, err := LoadDeformMesh(tmpPath)
	if err != nil {
		t.Fatalf("reload fur.glb: %v", err)
	}
	if len(reloaded.Built.Drawables) == 0 {
		t.Fatal("reloaded fur.glb has no drawables")
	}
}

func TestFurShellHardEdgeSeamContinuity(t *testing.T) {
	cube := buildHardEdgedCubeScene(0.5)
	out, _, err := BuildFurShells(cube, scenescatter.FurShellSpec{Layers: 4, Length: 0.06})
	if err != nil {
		t.Fatalf("BuildFurShells(cube): %v", err)
	}
	m := out.Built.Drawables[0].Parts[0].Mesh
	nSrcV := 24
	// On the outermost shell (layer 3), all 3 split vertices belonging to corner (+0.5, +0.5, +0.5)
	// must land on the exact same extruded position (no seam tearing).
	base := 3 * nSrcV
	srcPos := cube.Built.Drawables[0].Parts[0].Mesh.Positions
	var cornerPos []math3d.Vec3
	for vi, p := range srcPos {
		if p.X > 0 && p.Y > 0 && p.Z > 0 {
			cornerPos = append(cornerPos, m.Positions[base+vi])
		}
	}
	if len(cornerPos) != 3 {
		t.Fatalf("expected 3 split vertices at (+0.5,+0.5,+0.5), got %d", len(cornerPos))
	}
	for i := 1; i < len(cornerPos); i++ {
		d := scenescatter.HcLen([3]float64{
			float64(cornerPos[i].X - cornerPos[0].X),
			float64(cornerPos[i].Y - cornerPos[0].Y),
			float64(cornerPos[i].Z - cornerPos[0].Z),
		})
		if d > 1e-5 {
			t.Fatalf("seam tear at cube corner: vertex %d at %v vs vertex 0 at %v (dist=%v)", i, cornerPos[i], cornerPos[0], d)
		}
	}
}

func TestFurShellValidation(t *testing.T) {
	src := buildTestUVSphereScene([3]float64{0, 0, 0}, 0.5, 6, 8)
	if _, _, err := BuildFurShells(nil, scenescatter.FurShellSpec{}); err == nil {
		t.Error("expected error for nil scene")
	}
	if _, _, err := BuildFurShells(src, scenescatter.FurShellSpec{Layers: 1}); err == nil {
		t.Error("expected error for layers < 2")
	}
	if _, _, err := BuildFurShells(src, scenescatter.FurShellSpec{Length: -0.02}); err == nil {
		t.Error("expected error for negative length")
	}
	if _, _, err := BuildFurShells(src, scenescatter.FurShellSpec{Color: "xyz"}); err == nil {
		t.Error("expected error for invalid color")
	}
}

// TestHairCardAtlasTiles checks that -atlas-tiles maps every strand's U into exactly one tile, uses more than one tile, and that -atlas embeds the texture as an alpha-masked base colour.
func TestHairCardAtlasTiles(t *testing.T) {
	dir := t.TempDir()
	atlas := filepath.Join(dir, "atlas.png")
	f, err := os.Create(atlas)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	f.Close()

	const tiles = 4
	sc, stats, err := BuildHairCards(scenescatter.HairCardSpec{Strands: 24, Segments: 4, Seed: 3, AtlasTiles: tiles, AtlasPath: atlas})
	if err != nil {
		t.Fatal(err)
	}
	if stats.AtlasTiles != tiles || len(stats.TileStrands) != tiles {
		t.Fatalf("stats %+v", stats)
	}
	part := sc.Built.Drawables[0].Parts[0]
	m := part.Mesh
	per := (4 + 1) * 3
	used := map[int]bool{}
	sum := 0
	for s := range stats.Strands {
		lo, hi := float32(2), float32(-1)
		for _, uv := range m.UVs[s*per : (s+1)*per] {
			lo, hi = min(lo, uv.X), max(hi, uv.X)
		}
		tile := int(lo * tiles)
		if hi-lo > 1.0/tiles+1e-6 || float32(tile+1)/tiles < hi-1e-6 {
			t.Fatalf("strand %d U [%v, %v] spans more than tile %d", s, lo, hi, tile)
		}
		used[tile] = true
	}
	for _, n := range stats.TileStrands {
		sum += n
	}
	if sum != stats.Strands || len(used) < 2 {
		t.Fatalf("tiles used %v, counts %v", used, stats.TileStrands)
	}
	mat := part.Material
	if mat.BaseColorTexture == nil || mat.AlphaMode != render3d.AlphaMask || mat.BaseColor.X != 1 {
		t.Fatalf("atlas material %+v", mat)
	}
	if _, _, err := BuildHairCards(scenescatter.HairCardSpec{AtlasTiles: scenescatter.MaxHairCardAtlasTiles + 1}); err == nil {
		t.Fatal("no error for too many atlas tiles")
	}
}
