package authornormal

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestQuadMesh builds a single horizontal or vertical quad with explicit UV2 or UV0 coordinates.
func makeTestQuadMesh(p0, p1, p2, p3, n math3d.Vec3, uvs []math3d.Vec2, asUV2 bool) render3d.Mesh {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{p0, p1, p2, p3},
		Normals:   []math3d.Vec3{n, n, n, n},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	if asUV2 {
		m.UV2s = uvs
	} else {
		m.UVs = uvs
	}
	return m
}

func makeTestBoxMesh(minP, maxP math3d.Vec3, uvMin, uvMax float32, asUV2 bool) render3d.Mesh {
	x0, y0, z0 := minP.X, minP.Y, minP.Z
	x1, y1, z1 := maxP.X, maxP.Y, maxP.Z
	type face struct {
		pts [4]math3d.Vec3
		n   math3d.Vec3
	}
	v := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{pts: [4]math3d.Vec3{v(x0, y1, z0), v(x0, y1, z1), v(x1, y1, z1), v(x1, y1, z0)}, n: math3d.Vec3{Y: 1}},
		{pts: [4]math3d.Vec3{v(x0, y0, z0), v(x1, y0, z0), v(x1, y0, z1), v(x0, y0, z1)}, n: math3d.Vec3{Y: -1}},
		{pts: [4]math3d.Vec3{v(x0, y0, z1), v(x1, y0, z1), v(x1, y1, z1), v(x0, y1, z1)}, n: math3d.Vec3{Z: 1}},
		{pts: [4]math3d.Vec3{v(x1, y0, z0), v(x0, y0, z0), v(x0, y1, z0), v(x1, y1, z0)}, n: math3d.Vec3{Z: -1}},
		{pts: [4]math3d.Vec3{v(x1, y0, z1), v(x1, y0, z0), v(x1, y1, z0), v(x1, y1, z1)}, n: math3d.Vec3{X: 1}},
		{pts: [4]math3d.Vec3{v(x0, y0, z0), v(x0, y0, z1), v(x0, y1, z1), v(x0, y1, z0)}, n: math3d.Vec3{X: -1}},
	}
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		pos = append(pos, f.pts[:]...)
		nrm = append(nrm, f.n, f.n, f.n, f.n)
		uvs = append(uvs,
			math3d.Vec2{X: uvMin, Y: uvMin},
			math3d.Vec2{X: uvMax, Y: uvMin},
			math3d.Vec2{X: uvMax, Y: uvMax},
			math3d.Vec2{X: uvMin, Y: uvMax},
		)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	m := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		Indices:   idx,
	}
	if asUV2 {
		m.UV2s = uvs
	} else {
		m.UVs = uvs
	}
	return m
}

func makeBuiltFromParts(parts ...scenemodel.Part) *scenemodel.Built {
	node := scene3d.NewNode("root")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "mesh",
				Node:   node,
				Parts:  parts,
			},
		},
	}
}

func TestBakeLightmapShadowOcclusion(t *testing.T) {
	// Floor quad at y=0, x,z in [-5, 5], mapped to UV2 [0.1, 0.9]^2.
	floorUV := []math3d.Vec2{
		{X: 0.1, Y: 0.1},
		{X: 0.9, Y: 0.1},
		{X: 0.9, Y: 0.9},
		{X: 0.1, Y: 0.9},
	}
	floor := makeTestQuadMesh(
		math3d.Vec3{X: -5, Y: 0, Z: -5},
		math3d.Vec3{X: 5, Y: 0, Z: -5},
		math3d.Vec3{X: 5, Y: 0, Z: 5},
		math3d.Vec3{X: -5, Y: 0, Z: 5},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		floorUV,
		true,
	)
	// Floating blocker cube directly above floor center: x,z in [-1, 1], y in [1.5, 2.5].
	// Mapped to a tiny separate UV2 region [0.01, 0.05]^2 so it does not overlap the floor UV2.
	blocker := makeTestBoxMesh(
		math3d.Vec3{X: -1, Y: 1.5, Z: -1},
		math3d.Vec3{X: 1, Y: 2.5, Z: 1},
		0.01, 0.05,
		true,
	)
	built := makeBuiltFromParts(
		scenemodel.Part{Mesh: floor},
		scenemodel.Part{Mesh: blocker},
	)

	res, err := authormeshbook.BakeLightmap(built, authormeshbook.LightmapBakeOptions{
		Size:            64,
		SunDir:          [3]float64{0, 1, 0},
		HasSunDir:       true,
		SunColor:        [3]float64{1, 1, 1},
		HasSunColor:     true,
		SunIntensity:    1.0,
		HasSunIntensity: true,
		SunAngleDeg:     0,
		HasSunAngle:     true,
		Samples:         4,
		AOSamples:       0,
		HasAOSamples:    true,
		Dilate:          0,
		HasDilate:       true,
		Linear:          true,
		Seed:            7,
		WantDirect:      true,
	})
	if err != nil {
		t.Fatalf("BakeLightmap failed: %v", err)
	}
	if res.Report.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected UVChannel TEXCOORD_1, got %q", res.Report.UVChannel)
	}
	if res.Report.TriangleCount != 14 {
		t.Fatalf("expected 14 triangles (2 floor + 12 blocker), got %d", res.Report.TriangleCount)
	}

	// Center of floor is UV (0.5, 0.5) -> pixel (32, 32), directly under blocker cube.
	shadowPx := res.Lightmap.RGBAAt(32, 32)
	// Corner of floor at UV (0.85, 0.85) -> pixel (54, 54), well outside blocker shadow.
	litPx := res.Lightmap.RGBAAt(54, 54)

	if shadowPx.R > 5 {
		t.Fatalf("expected shadowed floor center under blocker to be dark, got RGBA=%v", shadowPx)
	}
	if litPx.R < 240 {
		t.Fatalf("expected unoccluded floor area to be brightly lit, got RGBA=%v", litPx)
	}
	if res.Direct == nil {
		t.Fatal("expected Direct image to be non-nil when WantDirect=true")
	}
	if res.Direct.RGBAAt(32, 32).R >= res.Direct.RGBAAt(54, 54).R {
		t.Fatalf("expected direct shadow map center (%v) darker than lit area (%v)", res.Direct.RGBAAt(32, 32), res.Direct.RGBAAt(54, 54))
	}
}

func TestBakeLightmapAOInteriorCornerVsOpenPlane(t *testing.T) {
	// Open flat plane: every upper hemisphere ray misses, so AO should be ~1.0 everywhere.
	planeUV := []math3d.Vec2{
		{X: 0.1, Y: 0.1},
		{X: 0.9, Y: 0.1},
		{X: 0.9, Y: 0.9},
		{X: 0.1, Y: 0.9},
	}
	openFloor := makeTestQuadMesh(
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{X: 4, Y: 0, Z: 0},
		math3d.Vec3{X: 4, Y: 0, Z: 4},
		math3d.Vec3{X: 0, Y: 0, Z: 4},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		planeUV,
		true,
	)
	openRes, err := authormeshbook.BakeLightmap(makeBuiltFromParts(scenemodel.Part{Mesh: openFloor}), authormeshbook.LightmapBakeOptions{
		Size:            32,
		SunIntensity:    0,
		HasSunIntensity: true,
		AOSamples:       32,
		HasAOSamples:    true,
		AORadius:        3.0,
		Dilate:          0,
		HasDilate:       true,
		Seed:            11,
		WantAO:          true,
	})
	if err != nil {
		t.Fatalf("open plane BakeLightmap failed: %v", err)
	}
	if openRes.Report.MeanAO < 0.99 {
		t.Fatalf("expected open flat plane mean AO near 1.0, got %.4f", openRes.Report.MeanAO)
	}

	// Interior corner: floor + two orthogonal walls meeting at (0, 0, 0).
	wallUV1 := []math3d.Vec2{
		{X: 0.01, Y: 0.01},
		{X: 0.05, Y: 0.01},
		{X: 0.05, Y: 0.05},
		{X: 0.01, Y: 0.05},
	}
	wallUV2 := []math3d.Vec2{
		{X: 0.01, Y: 0.06},
		{X: 0.05, Y: 0.06},
		{X: 0.05, Y: 0.09},
		{X: 0.01, Y: 0.09},
	}
	wallX := makeTestQuadMesh(
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 4},
		math3d.Vec3{X: 0, Y: 3, Z: 4},
		math3d.Vec3{X: 0, Y: 3, Z: 0},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		wallUV1,
		true,
	)
	wallZ := makeTestQuadMesh(
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{X: 4, Y: 0, Z: 0},
		math3d.Vec3{X: 4, Y: 3, Z: 0},
		math3d.Vec3{X: 0, Y: 3, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		wallUV2,
		true,
	)
	cornerBuilt := makeBuiltFromParts(
		scenemodel.Part{Mesh: openFloor},
		scenemodel.Part{Mesh: wallX},
		scenemodel.Part{Mesh: wallZ},
	)
	cornerRes, err := authormeshbook.BakeLightmap(cornerBuilt, authormeshbook.LightmapBakeOptions{
		Size:            32,
		SunIntensity:    0,
		HasSunIntensity: true,
		AOSamples:       64,
		HasAOSamples:    true,
		AORadius:        3.0,
		Dilate:          0,
		HasDilate:       true,
		Seed:            11,
		WantAO:          true,
	})
	if err != nil {
		t.Fatalf("corner BakeLightmap failed: %v", err)
	}
	if cornerRes.AO == nil {
		t.Fatal("expected AO image when WantAO=true")
	}

	// Floor corner (0,0,0) maps to UV (0.1, 0.1) -> pixel (4, 4).
	// Open outer corner (4,0,4) maps to UV (0.9, 0.9) -> pixel (27, 27).
	cornerAO := cornerRes.AO.GrayAt(4, 4).Y
	outerAO := cornerRes.AO.GrayAt(27, 27).Y
	if cornerAO >= outerAO {
		t.Fatalf("expected interior corner AO (%d) to be darker than open outer corner (%d)", cornerAO, outerAO)
	}
	if cornerAO > 140 {
		t.Fatalf("expected significant crevice darkening at interior corner, got AO=%d", cornerAO)
	}
	if cornerRes.Report.MeanAO >= openRes.Report.MeanAO-0.1 {
		t.Fatalf("expected corner scene mean AO (%.3f) significantly lower than open plane (%.3f)", cornerRes.Report.MeanAO, openRes.Report.MeanAO)
	}
}

func TestBakeLightmapEdgeDilation(t *testing.T) {
	// Single quad mapped to UV [0.25, 0.75]^2 in a 64x64 atlas (pixels 16..47).
	quadUV := []math3d.Vec2{
		{X: 0.25, Y: 0.25},
		{X: 0.75, Y: 0.25},
		{X: 0.75, Y: 0.75},
		{X: 0.25, Y: 0.75},
	}
	quad := makeTestQuadMesh(
		math3d.Vec3{X: -1, Y: 0, Z: -1},
		math3d.Vec3{X: 1, Y: 0, Z: -1},
		math3d.Vec3{X: 1, Y: 0, Z: 1},
		math3d.Vec3{X: -1, Y: 0, Z: 1},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		quadUV,
		false, // Also tests TEXCOORD_0 fallback.
	)
	built := makeBuiltFromParts(scenemodel.Part{Mesh: quad})

	baseOpts := authormeshbook.LightmapBakeOptions{
		Size:            64,
		SunDir:          [3]float64{0, 1, 0},
		HasSunDir:       true,
		SunColor:        [3]float64{1, 1, 1},
		HasSunColor:     true,
		SunIntensity:    1.0,
		HasSunIntensity: true,
		Samples:         1,
		AOSamples:       0,
		HasAOSamples:    true,
		Linear:          true,
		HasDilate:       true,
	}

	noDilateOpts := baseOpts
	noDilateOpts.Dilate = 0
	res0, err := authormeshbook.BakeLightmap(built, noDilateOpts)
	if err != nil {
		t.Fatalf("BakeLightmap (dilate=0) failed: %v", err)
	}
	if res0.Report.UVChannel != "TEXCOORD_0" {
		t.Fatalf("expected TEXCOORD_0 fallback, got %q", res0.Report.UVChannel)
	}
	if res0.Report.DilatedPixels != 0 {
		t.Fatalf("expected 0 dilated pixels when dilate=0, got %d", res0.Report.DilatedPixels)
	}
	if px := res0.Lightmap.RGBAAt(14, 32); px.R != 0 {
		t.Fatalf("expected gutter pixel (14,32) to be black without dilation, got %v", px)
	}

	dilateOpts := baseOpts
	dilateOpts.Dilate = 4
	res4, err := authormeshbook.BakeLightmap(built, dilateOpts)
	if err != nil {
		t.Fatalf("BakeLightmap (dilate=4) failed: %v", err)
	}
	if res4.Report.DilatedPixels == 0 {
		t.Fatal("expected positive DilatedPixels with dilate=4")
	}
	// Pixel (14, 32) is 2 pixels left of the chart edge (px=16), so 4-px dilation must fill it.
	if px := res4.Lightmap.RGBAAt(14, 32); px.R < 240 {
		t.Fatalf("expected gutter pixel (14,32) to be filled by 4px dilation, got %v", px)
	}
	// Pixel (10, 32) is 6 pixels left of the chart edge, so 4-px dilation must leave it empty.
	if px := res4.Lightmap.RGBAAt(10, 32); px.R != 0 {
		t.Fatalf("expected far gutter pixel (10,32) to stay black after 4px dilation, got %v", px)
	}
}

func TestBakeLightmapDeterminismAndAutoUV2(t *testing.T) {
	// Box with NO UVs at all -> must error without AutoUV2, succeed with AutoUV2.
	box := makeTestBoxMesh(
		math3d.Vec3{X: -1, Y: 0, Z: -1},
		math3d.Vec3{X: 1, Y: 2, Z: 1},
		0, 1,
		false,
	)
	box.UVs = nil
	box.UV2s = nil

	if _, err := authormeshbook.BakeLightmap(makeBuiltFromParts(scenemodel.Part{Mesh: box}), authormeshbook.LightmapBakeOptions{Size: 32}); err == nil {
		t.Fatal("expected error when mesh has no UVs and AutoUV2=false")
	}

	opts := authormeshbook.LightmapBakeOptions{
		Size:         32,
		AutoUV2:      true,
		Samples:      8,
		AOSamples:    16,
		HasAOSamples: true,
		Dilate:       2,
		HasDilate:    true,
		Seed:         42,
		WantAO:       true,
		WantDirect:   true,
	}

	builtA := makeBuiltFromParts(scenemodel.Part{Mesh: box})
	builtB := makeBuiltFromParts(scenemodel.Part{Mesh: box})

	resA, err := authormeshbook.BakeLightmap(builtA, opts)
	if err != nil {
		t.Fatalf("BakeLightmap A failed: %v", err)
	}
	resB, err := authormeshbook.BakeLightmap(builtB, opts)
	if err != nil {
		t.Fatalf("BakeLightmap B failed: %v", err)
	}

	if resA.Report.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected AutoUV2 to use TEXCOORD_1, got %q", resA.Report.UVChannel)
	}
	if !bytes.Equal(resA.Lightmap.Pix, resB.Lightmap.Pix) {
		t.Fatal("lightmap pixels are not deterministic across identical runs")
	}
	if !bytes.Equal(resA.AO.Pix, resB.AO.Pix) {
		t.Fatal("AO pixels are not deterministic across identical runs")
	}
	if !bytes.Equal(resA.Direct.Pix, resB.Direct.Pix) {
		t.Fatal("direct shadow pixels are not deterministic across identical runs")
	}
	if resA.Report != resB.Report {
		t.Fatalf("reports differ across identical runs: %+v vs %+v", resA.Report, resB.Report)
	}
}
