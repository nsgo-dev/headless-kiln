package authorglb

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func lmuvTestCubeMesh(half float32, uvScale float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	h := half
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}
	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	quadUVs := [4]math3d.Vec2{
		{X: 0, Y: 0},
		{X: uvScale, Y: 0},
		{X: uvScale, Y: uvScale},
		{X: 0, Y: uvScale},
	}
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, quadUVs[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

func lmuvTestBuiltFromMeshes(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh_node")
	n.SetParent(root, false)
	parts := make([]scenemodel.Part, len(meshes))
	for i, m := range meshes {
		parts[i] = scenemodel.Part{
			MeshID:     uint32(i + 1),
			MaterialID: uint32(i + 1),
			Material: scenemodel.Material{
				Name:      "mat",
				BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
				Roughness: 0.5,
			},
			Mesh: m,
		}
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh_node": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "mesh_node",
			Parts:  parts,
		}},
		Meshes:    len(meshes),
		Materials: len(meshes),
	}
}

func lmuvChartAABBsFromMesh(m *render3d.Mesh) [][4]float64 {
	// Group vertices into connected components by UV2 triangles.
	tris := authormeshbook.LmuvExtractTriangles(m)
	n := len(m.Positions)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	for _, tri := range tris {
		union(tri[0], tri[1])
		union(tri[0], tri[2])
	}
	byRoot := map[int][4]float64{}
	var roots []int
	for _, tri := range tris {
		r := find(tri[0])
		box, ok := byRoot[r]
		if !ok {
			box = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
			roots = append(roots, r)
		}
		for _, vi := range tri {
			uv := m.UV2s[vi]
			box[0] = min(box[0], float64(uv.X))
			box[1] = min(box[1], float64(uv.Y))
			box[2] = max(box[2], float64(uv.X))
			box[3] = max(box[3], float64(uv.Y))
		}
		byRoot[r] = box
	}
	boxes := make([][4]float64, 0, len(roots))
	for _, r := range roots {
		boxes = append(boxes, byRoot[r])
	}
	return boxes
}

func lmuvAssertNoBoxOverlaps(t *testing.T, boxes [][4]float64) {
	t.Helper()
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			a, b := boxes[i], boxes[j]
			overlapX := a[0] < b[2]-1e-6 && b[0] < a[2]-1e-6
			overlapY := a[1] < b[3]-1e-6 && b[1] < a[3]-1e-6
			if overlapX && overlapY {
				t.Fatalf("chart AABBs %d %v and %d %v overlap", i, a, j, b)
			}
		}
	}
}

func TestLightmapUVUnitCube(t *testing.T) {
	// Use tiled UV0 (0..3) to verify TEXCOORD_0 is left 100% untouched.
	cube := lmuvTestCubeMesh(0.5, 3.0)
	origUV0 := append([]math3d.Vec2(nil), cube.UVs...)
	b := lmuvTestBuiltFromMeshes(cube)

	rep, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.DefaultLightmapUVOptions())
	if err != nil {
		t.Fatalf("GenerateLightmapUV2: %v", err)
	}
	if rep.Charts != 6 {
		t.Fatalf("Charts = %d, want 6", rep.Charts)
	}
	if rep.OutOfBoundsVerts != 0 {
		t.Fatalf("OutOfBoundsVerts = %d, want 0", rep.OutOfBoundsVerts)
	}
	if rep.Coverage <= 0.5 {
		t.Fatalf("Coverage = %.4f, want > 0.5", rep.Coverage)
	}
	if rep.MinChartTexelGapPx < 5.9 {
		t.Fatalf("MinChartTexelGapPx = %.3f, want >= 5.9: a 4 texel gutter plus 2 for bilinear reach", rep.MinChartTexelGapPx)
	}
	if rep.Triangles != 12 {
		t.Fatalf("Triangles = %d, want 12", rep.Triangles)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != len(m.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(m.UV2s), len(m.Positions))
	}
	for i, uv2 := range m.UV2s {
		if uv2.X < 0 || uv2.X > 1 || uv2.Y < 0 || uv2.Y > 1 {
			t.Fatalf("UV2[%d] = %v out of [0,1]", i, uv2)
		}
	}
	// Verify TEXCOORD_0 is 100% untouched.
	if len(m.UVs) != len(origUV0) {
		t.Fatalf("UV0 len changed: %d -> %d", len(origUV0), len(m.UVs))
	}
	for i := range origUV0 {
		if m.UVs[i] != origUV0[i] {
			t.Fatalf("UV0[%d] modified: got %v, want %v", i, m.UVs[i], origUV0[i])
		}
	}

	boxes := lmuvChartAABBsFromMesh(m)
	if len(boxes) != 6 {
		t.Fatalf("UV2 chart AABBs = %d, want 6", len(boxes))
	}
	lmuvAssertNoBoxOverlaps(t, boxes)
}

func TestLightmapUVWeldedCubeSplitsVertices(t *testing.T) {
	// Welded 8-vertex cube: chart boundaries must split vertices cleanly into 24 vertices.
	const h = float32(0.5)
	pos := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h},
	}
	uv0 := make([]math3d.Vec2, 8)
	for i := range uv0 {
		uv0[i] = math3d.Vec2{X: float32(i) * 0.25, Y: float32(i) * 0.5}
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7, // +Z
		1, 0, 3, 1, 3, 2, // -Z
		5, 1, 2, 5, 2, 6, // +X
		0, 4, 7, 0, 7, 3, // -X
		7, 6, 2, 7, 2, 3, // +Y
		0, 1, 5, 0, 5, 4, // -Y
	}
	b := lmuvTestBuiltFromMeshes(render3d.Mesh{Positions: pos, UVs: uv0, Indices: idx})

	rep, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.DefaultLightmapUVOptions())
	if err != nil {
		t.Fatalf("GenerateLightmapUV2 welded: %v", err)
	}
	if rep.Charts != 6 {
		t.Fatalf("Charts = %d, want 6", rep.Charts)
	}
	if rep.VerticesBefore != 8 || rep.VerticesAfter != 24 {
		t.Fatalf("Vertices %d -> %d, want 8 -> 24", rep.VerticesBefore, rep.VerticesAfter)
	}
	if rep.OutOfBoundsVerts != 0 {
		t.Fatalf("OutOfBoundsVerts = %d, want 0", rep.OutOfBoundsVerts)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	// Every triangle corner must retain its exact original TEXCOORD_0.
	for ti := range 12 {
		for k := range 3 {
			origV := idx[3*ti+k]
			newV := m.Indices[3*ti+k]
			if m.UVs[newV] != uv0[origV] {
				t.Fatalf("tri %d corner %d UV0 = %v, want %v", ti, k, m.UVs[newV], uv0[origV])
			}
		}
	}
}

func TestLightmapUVMultiPrimitive(t *testing.T) {
	smallCube := lmuvTestCubeMesh(0.5, 1.0) // 1x1x1 -> area 6
	bigCube := lmuvTestCubeMesh(1.0, 2.0)   // 2x2x2 -> area 24 (4x larger)
	b := lmuvTestBuiltFromMeshes(smallCube, bigCube)

	rep, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.DefaultLightmapUVOptions())
	if err != nil {
		t.Fatalf("GenerateLightmapUV2 multi-primitive: %v", err)
	}
	if rep.Charts != 12 {
		t.Fatalf("Charts = %d, want 12", rep.Charts)
	}
	if rep.OutOfBoundsVerts != 0 {
		t.Fatalf("OutOfBoundsVerts = %d, want 0", rep.OutOfBoundsVerts)
	}

	var allBoxes [][4]float64
	var uvAreas [2]float64
	for pi := range 2 {
		m := &b.Drawables[0].Parts[pi].Mesh
		if len(m.UV2s) != len(m.Positions) {
			t.Fatalf("part %d missing UV2s", pi)
		}
		allBoxes = append(allBoxes, lmuvChartAABBsFromMesh(m)...)
		for _, tri := range authormeshbook.LmuvExtractTriangles(m) {
			a, bb, c := m.UV2s[tri[0]], m.UV2s[tri[1]], m.UV2s[tri[2]]
			uvAreas[pi] += 0.5 * math.Abs(float64(bb.X-a.X)*float64(c.Y-a.Y)-float64(bb.Y-a.Y)*float64(c.X-a.X))
		}
	}
	lmuvAssertNoBoxOverlaps(t, allBoxes)

	// World-space area proportionality: 2x2x2 cube has 4x surface area of 1x1x1 cube.
	ratio := uvAreas[1] / uvAreas[0]
	if math.Abs(ratio-4.0) > 0.05 {
		t.Fatalf("UV2 area ratio big/small = %.3f, want ~4.0", ratio)
	}
}

func TestLightmapUVMarginAndCoverage(t *testing.T) {
	bTight := lmuvTestBuiltFromMeshes(lmuvTestCubeMesh(0.5, 1.0))
	bWide := lmuvTestBuiltFromMeshes(lmuvTestCubeMesh(0.5, 1.0))

	repTight, err := authormeshbook.GenerateLightmapUV2(bTight, authormeshbook.LightmapUVOptions{
		Resolution: 256,
		MarginPx:   2,
		HasMargin:  true,
		AngleDeg:   66,
		Overwrite:  true,
	})
	if err != nil {
		t.Fatalf("tight margin: %v", err)
	}
	repWide, err := authormeshbook.GenerateLightmapUV2(bWide, authormeshbook.LightmapUVOptions{
		Resolution: 256,
		MarginPx:   16,
		HasMargin:  true,
		AngleDeg:   66,
		Overwrite:  true,
	})
	if err != nil {
		t.Fatalf("wide margin: %v", err)
	}

	if repWide.MinChartTexelGapPx <= repTight.MinChartTexelGapPx {
		t.Fatalf("wide margin gap %.2fpx should exceed tight margin gap %.2fpx", repWide.MinChartTexelGapPx, repTight.MinChartTexelGapPx)
	}
	if repWide.MinChartTexelGapPx < 17.9 {
		t.Fatalf("wide margin gap = %.2fpx, want >= 17.9px", repWide.MinChartTexelGapPx)
	}
	if repWide.Coverage >= repTight.Coverage {
		t.Fatalf("wide margin coverage %.4f should be lower than tight margin coverage %.4f", repWide.Coverage, repTight.Coverage)
	}
}

func TestLightmapUVOverwriteFlag(t *testing.T) {
	cube := lmuvTestCubeMesh(0.5, 1.0)
	cube.UV2s = make([]math3d.Vec2, len(cube.Positions))
	for i := range cube.UV2s {
		cube.UV2s[i] = math3d.Vec2{X: 0.25, Y: 0.75}
	}
	b := lmuvTestBuiltFromMeshes(cube)

	repSkip, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{
		Resolution: 512,
		MarginPx:   4,
		HasMargin:  true,
		AngleDeg:   66,
		Overwrite:  false,
	})
	if err != nil {
		t.Fatalf("overwrite=false: %v", err)
	}
	if repSkip.SkippedPrimitives != 1 || repSkip.Charts != 0 {
		t.Fatalf("overwrite=false report = %+v, want SkippedPrimitives=1 Charts=0", repSkip)
	}
	if b.Drawables[0].Parts[0].Mesh.UV2s[0] != (math3d.Vec2{X: 0.25, Y: 0.75}) {
		t.Fatalf("existing UV2 was modified despite Overwrite=false")
	}

	repOver, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{
		Resolution: 512,
		MarginPx:   4,
		HasMargin:  true,
		AngleDeg:   66,
		Overwrite:  true,
	})
	if err != nil {
		t.Fatalf("overwrite=true: %v", err)
	}
	if repOver.SkippedPrimitives != 0 || repOver.Charts != 6 {
		t.Fatalf("overwrite=true report = %+v, want SkippedPrimitives=0 Charts=6", repOver)
	}
}

func TestLightmapUVGLBRoundTripAndDeterminism(t *testing.T) {
	buildAndExport := func() ([]byte, *scenemodel.Built) {
		b := lmuvTestBuiltFromMeshes(lmuvTestCubeMesh(0.5, 2.0), lmuvTestCubeMesh(0.25, 1.0))
		if _, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.DefaultLightmapUVOptions()); err != nil {
			t.Fatalf("GenerateLightmapUV2: %v", err)
		}
		raw, exportRep, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		for _, sk := range exportRep.Skipped {
			if sk.Kind == "texcoord_1" {
				t.Fatalf("TEXCOORD_1 was skipped during GLB export: %+v", sk)
			}
		}
		return raw, b
	}

	glb1, b1 := buildAndExport()
	glb2, _ := buildAndExport()

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("loaded glTF has no meshes")
	}
	primCount := 0
	for mi, mesh := range doc.Meshes {
		for pi, prim := range mesh.Primitives {
			primCount++
			if len(prim.TexCoords1) != len(prim.Positions) {
				t.Fatalf("mesh %d prim %d missing TEXCOORD_1: got %d, want %d", mi, pi, len(prim.TexCoords1), len(prim.Positions))
			}
			for vi, uv2 := range prim.TexCoords1 {
				if uv2.X < 0 || uv2.X > 1 || uv2.Y < 0 || uv2.Y > 1 {
					t.Fatalf("mesh %d prim %d TEXCOORD_1[%d] = %v out of [0,1]", mi, pi, vi, uv2)
				}
			}
		}
	}
	if primCount != 2 {
		t.Fatalf("reloaded primitive count = %d, want 2", primCount)
	}
	// Verify reloaded TEXCOORD_1 matches in-memory UV2s on first primitive.
	wantUV2 := b1.Drawables[0].Parts[0].Mesh.UV2s
	gotUV2 := doc.Meshes[0].Primitives[0].TexCoords1
	if len(gotUV2) != len(wantUV2) {
		t.Fatalf("prim 0 TEXCOORD_1 len = %d, want %d", len(gotUV2), len(wantUV2))
	}
	for i := range wantUV2 {
		if math.Abs(float64(gotUV2[i].X-wantUV2[i].X)) > 1e-5 || math.Abs(float64(gotUV2[i].Y-wantUV2[i].Y)) > 1e-5 {
			t.Fatalf("TEXCOORD_1[%d] mismatch: got %v, want %v", i, gotUV2[i], wantUV2[i])
		}
	}
}

// lmuvTestSphereMesh is a welded UV sphere of radius r with seg longitudes and rings latitudes.
func lmuvTestSphereMesh(r float32, seg, rings int) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		phi := math.Pi * float64(i) / float64(rings)
		for j := 0; j < seg; j++ {
			th := 2 * math.Pi * float64(j) / float64(seg)
			n := math3d.Vec3{X: float32(math.Sin(phi) * math.Cos(th)), Y: float32(math.Cos(phi)), Z: float32(math.Sin(phi) * math.Sin(th))}
			m.Positions = append(m.Positions, math3d.Vec3{X: n.X * r, Y: n.Y * r, Z: n.Z * r})
			m.Normals = append(m.Normals, n)
		}
	}
	for i := range rings {
		for j := range seg {
			a := uint32(i*seg + j)
			b := uint32(i*seg + (j+1)%seg)
			c, d := a+uint32(seg), b+uint32(seg)
			if i > 0 {
				m.Indices = append(m.Indices, a, b, c)
			}
			if i < rings-1 {
				m.Indices = append(m.Indices, b, d, c)
			}
		}
	}
	return m
}

// lmuvTestCylinderMesh is a cylinder of radius r and height h with seg sides and flat caps, its side and caps meeting at hard 90 degree edges with split vertices.
func lmuvTestCylinderMesh(r, h float32, seg int) render3d.Mesh {
	var m render3d.Mesh
	ring := func(y float32, up bool) uint32 {
		base := uint32(len(m.Positions))
		for j := range seg {
			th := 2 * math.Pi * float64(j) / float64(seg)
			x, z := float32(math.Cos(th)), float32(math.Sin(th))
			m.Positions = append(m.Positions, math3d.Vec3{X: x * r, Y: y, Z: z * r})
			if up {
				m.Normals = append(m.Normals, math3d.Vec3{Y: float32(math.Copysign(1, float64(y)))})
			} else {
				m.Normals = append(m.Normals, math3d.Vec3{X: x, Z: z})
			}
		}
		return base
	}
	lo, hi := ring(-h/2, false), ring(h/2, false)
	for j := range seg {
		k := uint32((j + 1) % seg)
		m.Indices = append(m.Indices, lo+uint32(j), hi+uint32(j), lo+k, lo+k, hi+uint32(j), hi+k)
	}
	for _, y := range []float32{-h / 2, h / 2} {
		base := ring(y, true)
		for j := 1; j+1 < seg; j++ {
			if y > 0 {
				m.Indices = append(m.Indices, base, base+uint32(j+1), base+uint32(j))
			} else {
				m.Indices = append(m.Indices, base, base+uint32(j), base+uint32(j+1))
			}
		}
	}
	return m
}

// lmuvTestCheck generates lightmap UVs for b at res and margin and measures them as kiln meshuvcheck -lightmap-res res -min-gutter-px margin does.
func lmuvTestCheck(t *testing.T, b *scenemodel.Built, res, margin int) (authormeshbook.LightmapUVReport, MeshUVCheckReport) {
	t.Helper()
	rep, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{Resolution: res, MarginPx: margin, HasMargin: true, AngleDeg: authormeshbook.DefaultLightmapUVAngleDeg, Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	opts := DefaultMeshUVCheckOptions()
	opts.UVChannel = 1
	opts.LightmapRes = res
	opts.MinGutterPx = margin
	opts.MinChartPx = 1
	opts.TextureSize = res
	check, err := CheckMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Lightmap) != 1 {
		t.Fatalf("lightmap reports = %d, want 1", len(check.Lightmap))
	}
	return rep, check
}

// TestLightmapUVGutterOnCurvedShapes holds smooth shapes to the bilinear gutter -margin promises, a texel per chart, no overlaps or flips, and the texel density spread planar charts within the angle threshold allow: density goes with the square root of the projected area, so at most 1/sqrt(cos 66 deg).
func TestLightmapUVGutterOnCurvedShapes(t *testing.T) {
	maxRatio := 1/math.Sqrt(math.Cos(authormeshbook.DefaultLightmapUVAngleDeg*math.Pi/180)) + 1e-3
	shapes := map[string]func() render3d.Mesh{
		"sphere":   func() render3d.Mesh { return lmuvTestSphereMesh(0.5, 32, 16) },
		"cylinder": func() render3d.Mesh { return lmuvTestCylinderMesh(0.25, 1, 32) },
	}
	for _, name := range []string{"sphere", "cylinder"} {
		for _, res := range []int{64, 128} {
			rep, check := lmuvTestCheck(t, lmuvTestBuiltFromMeshes(shapes[name]()), res, 2)
			lm := check.Lightmap[0]
			if rep.Charts > 6 || lm.Charts != rep.Charts {
				t.Errorf("%s at %d px: %d charts generated, %d measured, want at most 6", name, res, rep.Charts, lm.Charts)
			}
			if lm.WorstGutterPx == nil || *lm.WorstGutterPx < 2 || lm.SmallCharts != 0 || lm.OverlappingChartPairs != 0 || rep.EnlargedCharts != 0 || rep.SubTexelCharts != 0 {
				t.Errorf("%s at %d px: lightmap %+v, report %+v", name, res, lm, rep)
			}
			if check.OverlappingPairs != 0 || check.FlippedTriangles != 0 {
				t.Errorf("%s at %d px: %d overlapping pairs, %d flipped", name, res, check.OverlappingPairs, check.FlippedTriangles)
			}
			if check.TexelDensityRatio > maxRatio {
				t.Errorf("%s at %d px: texel density ratio %.3f > %.3f", name, res, check.TexelDensityRatio, maxRatio)
			}
		}
	}
}

func lmuvTestPelicanBody(t *testing.T) *scenemodel.Built {
	t.Helper()
	dir, err := filepath.Abs("../../../examples/pelican/models")
	if err != nil {
		t.Fatal(err)
	}
	sc, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "_lmuv.scene.yaml"), scenecore8.WrapModelYAML("body", "body", "body.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load pelican body: %v", err)
	}
	return sc.Built
}

// TestLightmapUVPelicanCharts covers an organic sculpt of 43 shells, where region growing used to strand hundreds of sub-texel slivers (428 charts, 349 under a texel at 128 px, a bilinear gutter of 0 at -margin 2). At 64 px the atlas has no room for a texel and a 4 texel spacing per chart, so charts stay under a texel there and are reported, but the gutter still holds.
func TestLightmapUVPelicanCharts(t *testing.T) {
	rep, check := lmuvTestCheck(t, lmuvTestPelicanBody(t), 128, 2)
	lm := check.Lightmap[0]
	if rep.Charts > 200 || !lm.Pass || lm.WorstGutterPx == nil || *lm.WorstGutterPx < 2 || rep.SubTexelCharts != 0 {
		t.Errorf("128 px: report %+v, lightmap %+v %v", rep, lm, check.Violations)
	}
	// Charts wrapping around curved regions used to overlap themselves: 2976 triangle pairs.
	if check.OverlappingPairs > 100 || check.FlippedTriangles != 0 {
		t.Errorf("128 px: %d overlapping pairs, %d flipped", check.OverlappingPairs, check.FlippedTriangles)
	}
	t.Logf("128 px: %d charts, %d enlarged to a texel, coverage %.3f, %d overlapping pairs", rep.Charts, rep.EnlargedCharts, rep.Coverage, check.OverlappingPairs)

	rep, check = lmuvTestCheck(t, lmuvTestPelicanBody(t), 64, 2)
	lm = check.Lightmap[0]
	if rep.Charts > 200 || lm.WorstGutterPx == nil || *lm.WorstGutterPx < 2 || lm.OverlappingChartPairs != 0 || rep.SubTexelCharts == 0 || lm.SmallCharts == 0 {
		t.Errorf("64 px: report %+v, lightmap %+v", rep, lm)
	}
	t.Logf("64 px: %d charts, %d under a texel (measured %d)", rep.Charts, rep.SubTexelCharts, lm.SmallCharts)
}

func TestLightmapUVPelicanDeterministic(t *testing.T) {
	var first []byte
	for range 2 {
		b := lmuvTestPelicanBody(t)
		if _, err := authormeshbook.GenerateLightmapUV2(b, authormeshbook.LightmapUVOptions{Resolution: 128, MarginPx: 2, HasMargin: true, AngleDeg: authormeshbook.DefaultLightmapUVAngleDeg, Overwrite: true}); err != nil {
			t.Fatal(err)
		}
		raw, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = raw
		} else if !bytes.Equal(first, raw) {
			t.Fatal("pelican lightmap UVs differ between runs")
		}
	}
}
