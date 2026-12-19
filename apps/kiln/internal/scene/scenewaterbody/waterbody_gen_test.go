package scenewaterbody

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestWaterbodyRiverAttributesAndBed(t *testing.T) {
	// Flat straight river along +X to test bank vs center foam, depth, opacity, UV, and flow vector.
	pts := [][3]float64{
		{0, 0, 0},
		{10, 0, 0},
		{20, 0, 0},
	}
	res, err := BuildWaterbody(WaterbodyOptions{
		Name:      "test_river",
		Type:      WaterbodyTypeRiver,
		Points:    pts,
		Width:     6.0,
		BankWidth: 1.5,
		Depth:     2.0,
		Subdiv:    24,
		WithBed:   true,
		Seed:      11,
	})
	if err != nil {
		t.Fatalf("BuildWaterbody river: %v", err)
	}
	if res.Stats.Parts != 2 || res.Stats.WaterVertices == 0 || res.Stats.BedVertices == 0 {
		t.Fatalf("unexpected river stats: %+v", res.Stats)
	}
	if !res.Stats.HasTangents || res.Stats.HasVertexColors || res.Stats.MaskAttribute != WaterMaskAttribute || !res.Stats.HasFlowUV1 {
		t.Fatalf("expected tangents, no COLOR_0, the %s mask and TEXCOORD_1: %+v", WaterMaskAttribute, res.Stats)
	}

	waterPart := res.Scene.Built.Drawables[0].Parts[0]
	bedPart := res.Scene.Built.Drawables[1].Parts[0]
	m := waterPart.Mesh
	waterMask := wbMask(t, waterPart)
	if bedMask := wbMask(t, bedPart); bedMask[0].X != 0 || bedMask[0].W != 1 {
		t.Fatalf("bed mask = %+v, want R 0 and A 1", bedMask[0])
	}

	// Infer cross-section column count (row 0 has v == 0).
	nCols := 0
	for _, uv := range m.UVs {
		if uv.Y == 0 {
			nCols++
		} else {
			break
		}
	}
	if nCols < 9 || nCols%2 == 0 {
		t.Fatalf("expected odd cross-section column count >= 9, got %d", nCols)
	}
	nRows := len(m.Positions) / nCols
	centerCol := nCols / 2

	// Check bank vs center foam, depth, opacity, and downstream flow direction.
	var bankFoamSum, centerFoamSum float64
	var bankDepthSum, centerDepthSum float64
	var prevV float32 = -1
	for r := range nRows {
		leftIdx := r * nCols
		rightIdx := r*nCols + (nCols - 1)
		midIdx := r*nCols + centerCol

		leftC := waterMask[leftIdx]
		rightC := waterMask[rightIdx]
		midC := waterMask[midIdx]

		bankFoamSum += 0.5 * float64(leftC.X+rightC.X)
		centerFoamSum += float64(midC.X)
		bankDepthSum += 0.5 * float64(leftC.Y+rightC.Y)
		centerDepthSum += float64(midC.Y)

		if leftC.W > 1e-4 || rightC.W > 1e-4 {
			t.Fatalf("row %d: bank edge opacity should be 0, got left=%.4f right=%.4f", r, leftC.W, rightC.W)
		}
		if midC.W < 0.99 {
			t.Fatalf("row %d: center opacity should be 1, got %.4f", r, midC.W)
		}

		// Continuous downstream V coordinate must strictly increase.
		v := m.UVs[midIdx].Y
		if v <= prevV {
			t.Fatalf("row %d: non-monotonic downstream UV.V: %.4f <= %.4f", r, v, prevV)
		}
		prevV = v

		// Straight +X river: TEXCOORD_1 should encode (+1, 0) -> (1.0, 0.5).
		flow := m.UV2s[midIdx]
		if math.Abs(float64(flow.X)-1.0) > 0.05 || math.Abs(float64(flow.Y)-0.5) > 0.05 {
			t.Fatalf("row %d: expected +X flow UV1 ~(1.0, 0.5), got (%.3f, %.3f)", r, flow.X, flow.Y)
		}
	}

	meanBankFoam := bankFoamSum / float64(nRows)
	meanCenterFoam := centerFoamSum / float64(nRows)
	if meanBankFoam <= meanCenterFoam+0.3 {
		t.Fatalf("expected river bank foam (%.3f) >> center foam (%.3f)", meanBankFoam, meanCenterFoam)
	}

	meanBankDepth := bankDepthSum / float64(nRows)
	meanCenterDepth := centerDepthSum / float64(nRows)
	if meanCenterDepth <= meanBankDepth+0.8 {
		t.Fatalf("expected river center depth G (%.3f) >> bank depth G (%.3f)", meanCenterDepth, meanBankDepth)
	}

	// Verify normals are unit-length and upward-pointing on the water surface.
	for i, n := range m.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-3 || n.Y < 0.5 {
			t.Fatalf("water vertex %d bad normal: %v (len=%.4f)", i, n, l)
		}
	}

	// Verify riverbed sinks below water surface (negative Y) and rises at outer banks (positive Y).
	bedMinY, bedMaxY := math.Inf(1), math.Inf(-1)
	for _, p := range bedPart.Mesh.Positions {
		if float64(p.Y) < bedMinY {
			bedMinY = float64(p.Y)
		}
		if float64(p.Y) > bedMaxY {
			bedMaxY = float64(p.Y)
		}
	}
	if bedMinY > -1.5 || bedMaxY < 0.2 {
		t.Fatalf("expected sunken riverbed (< -1.5m) and raised banks (> 0.2m), got [%.3f, %.3f]", bedMinY, bedMaxY)
	}

	// Steep rapids river should have higher flow speed (B) and higher center foam than flat river.
	steepRes, err := BuildWaterbody(WaterbodyOptions{
		Type:   WaterbodyTypeRiver,
		Points: [][3]float64{{0, 6, 0}, {10, 3, 0}, {20, 0, 0}},
		Width:  6.0,
		Subdiv: 24,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("BuildWaterbody steep river: %v", err)
	}
	if steepRes.Stats.MeanFlowSpeed <= res.Stats.MeanFlowSpeed+0.1 {
		t.Fatalf("expected steep river speed (%.3f) > flat river speed (%.3f)", steepRes.Stats.MeanFlowSpeed, res.Stats.MeanFlowSpeed)
	}
	if steepRes.Stats.MeanFoam <= res.Stats.MeanFoam+0.05 {
		t.Fatalf("expected steep river foam (%.3f) > flat river foam (%.3f)", steepRes.Stats.MeanFoam, res.Stats.MeanFoam)
	}
}

func TestWaterbodyWaterfallDropAndSplashFoam(t *testing.T) {
	height := 10.0
	res, err := BuildWaterbody(WaterbodyOptions{
		Name:       "falls",
		Type:       WaterbodyTypeWaterfall,
		Height:     height,
		Width:      4.0,
		DropCurve:  0.4,
		PoolRadius: 4.5,
		Depth:      2.0,
		Subdiv:     32,
		WithBed:    true,
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("BuildWaterbody waterfall: %v", err)
	}
	if res.Stats.Parts != 3 {
		t.Fatalf("expected 3 parts (curtain, pool, bed), got %d", res.Stats.Parts)
	}

	curtain := res.Scene.Built.Drawables[0].Parts[0]
	pool := res.Scene.Built.Drawables[1].Parts[0]

	// Verify crest-to-pool drop height matches requested height.
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range curtain.Mesh.Positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
		if float64(p.Y) > maxY {
			maxY = float64(p.Y)
		}
	}
	if math.Abs(maxY-height) > 1e-3 || math.Abs(minY-0.0) > 1e-3 {
		t.Fatalf("curtain Y range [%.4f, %.4f], want [0, %.4f]", minY, maxY, height)
	}

	// Verify flow speed accelerates from top approach to bottom plunge.
	curtainMask, poolMask := wbMask(t, curtain), wbMask(t, pool)
	topSpeed := float64(curtainMask[0].Z)
	botSpeed := float64(curtainMask[len(curtainMask)-1].Z)
	if botSpeed <= topSpeed+0.3 {
		t.Fatalf("expected waterfall plunge speed (%.3f) > approach speed (%.3f)", botSpeed, topSpeed)
	}

	// Verify splash pool has very high foam at impact center (vertex 0) vs mid-pool.
	impactFoam := float64(poolMask[0].X)
	if impactFoam < 0.75 {
		t.Fatalf("expected high splash impact foam >= 0.75 at pool center, got %.3f", impactFoam)
	}
	var midPoolFoamSum float64
	var midPoolCount int
	poolCenterZ := height * 0.4
	for i, p := range pool.Mesh.Positions {
		r := math.Hypot(float64(p.X), float64(p.Z)-poolCenterZ)
		if r > 2.2 && r < 3.2 {
			midPoolFoamSum += float64(poolMask[i].X)
			midPoolCount++
		}
	}
	if midPoolCount == 0 {
		t.Fatalf("no mid-pool vertices found")
	}
	midPoolFoam := midPoolFoamSum / float64(midPoolCount)
	if impactFoam <= midPoolFoam+0.25 {
		t.Fatalf("expected impact splash foam (%.3f) >> mid-pool foam (%.3f)", impactFoam, midPoolFoam)
	}
}

func TestWaterbodyPondShorelineFadeAndIrregularity(t *testing.T) {
	rough := 0.45
	res, err := BuildWaterbody(WaterbodyOptions{
		Name:      "forest_pond",
		Type:      WaterbodyTypePond,
		Radius:    7.5,
		Depth:     1.8,
		Roughness: &rough,
		Subdiv:    32,
		WithBed:   true,
		Seed:      99,
	})
	if err != nil {
		t.Fatalf("BuildWaterbody pond: %v", err)
	}
	if res.Stats.Parts != 2 {
		t.Fatalf("expected 2 parts (water, bed), got %d", res.Stats.Parts)
	}

	water := res.Scene.Built.Drawables[0].Parts[0]
	// Center vertex (0) must have high depth, low foam, full opacity.
	pondMask := wbMask(t, water)
	centerC := pondMask[0]
	if centerC.Y < 0.99 || centerC.W < 0.99 || centerC.X > 0.15 {
		t.Fatalf("unexpected pond center COLOR_0: %+v", centerC)
	}

	// Outer ring vertices (last sectors vertices) must have opacity 0, depth 0, high foam, and irregular radius.
	sectors := 32
	nVerts := len(water.Mesh.Positions)
	outerStart := nVerts - sectors
	minR, maxR := math.Inf(1), math.Inf(-1)
	var shoreFoamSum float64
	for i := outerStart; i < nVerts; i++ {
		p := water.Mesh.Positions[i]
		r := math.Hypot(float64(p.X), float64(p.Z))
		if r < minR {
			minR = r
		}
		if r > maxR {
			maxR = r
		}
		c := pondMask[i]
		if c.W > 1e-4 {
			t.Fatalf("pond shoreline vertex %d opacity = %.4f, want 0", i, c.W)
		}
		if c.Y > 1e-4 {
			t.Fatalf("pond shoreline vertex %d depth G = %.4f, want 0", i, c.Y)
		}
		shoreFoamSum += float64(c.X)
	}
	if maxR-minR < 1.0 {
		t.Fatalf("expected organic irregular pond shoreline (roughness=%.2f), got radius range [%.3f, %.3f]", rough, minR, maxR)
	}
	meanShoreFoam := shoreFoamSum / float64(sectors)
	if meanShoreFoam <= float64(centerC.X)+0.4 {
		t.Fatalf("expected pond shoreline foam (%.3f) >> center foam (%.3f)", meanShoreFoam, centerC.X)
	}
}

func TestWaterbodyFlowmapGLBRoundTripAndDeterminism(t *testing.T) {
	opts := WaterbodyOptions{
		Name:        "det_river",
		Type:        WaterbodyTypeRiver,
		Width:       5.0,
		Depth:       1.6,
		Subdiv:      20,
		WithBed:     true,
		WantFlowmap: true,
		FlowmapSize: 64,
		Seed:        42,
	}

	resA, err := BuildWaterbody(opts)
	if err != nil {
		t.Fatalf("BuildWaterbody A: %v", err)
	}
	resB, err := BuildWaterbody(opts)
	if err != nil {
		t.Fatalf("BuildWaterbody B: %v", err)
	}

	// Flowmap PNG pixel buffer determinism and non-trivial content.
	if resA.FlowMap == nil || resA.FlowMap.Bounds().Dx() != 64 || resA.FlowMap.Bounds().Dy() != 64 {
		t.Fatalf("unexpected flowmap bounds: %v", resA.FlowMap)
	}
	if !bytes.Equal(resA.FlowMap.Pix, resB.FlowMap.Pix) {
		t.Fatalf("flowmap output is not deterministic")
	}
	nonNeutralFlow := 0
	nonZeroFoam := 0
	for y := range 64 {
		for x := range 64 {
			c := resA.FlowMap.NRGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("flowmap alpha at (%d,%d) = %d, want 255", x, y, c.A)
			}
			if math.Abs(float64(c.R)-128) > 8 || math.Abs(float64(c.G)-128) > 8 {
				nonNeutralFlow++
			}
			if c.B > 20 {
				nonZeroFoam++
			}
		}
	}
	if nonNeutralFlow == 0 || nonZeroFoam == 0 {
		t.Fatalf("flowmap missing flow/foam signal: nonNeutralFlow=%d nonZeroFoam=%d", nonNeutralFlow, nonZeroFoam)
	}

	// GLB export determinism and round-trip verification of the mask attribute and TEXCOORD_1.
	glbA, repA, err := sceneexportglb.ExportGLB(resA.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(resB.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("exported GLB bytes are not deterministic")
	}
	if repA.Meshes != 2 || repA.Materials != 2 {
		t.Fatalf("unexpected GLB report: %+v", repA)
	}

	doc, err := gltf.Load(glbA, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) != 2 {
		t.Fatalf("decoded GLB meshes = %d, want 2", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != resA.Stats.WaterVertices {
		t.Fatalf("decoded water vertices = %d, want %d", len(prim.Positions), resA.Stats.WaterVertices)
	}
	if len(prim.TexCoords0) != len(prim.Positions) {
		t.Fatalf("decoded GLB missing TEXCOORD_0 (len=%d, verts=%d)", len(prim.TexCoords0), len(prim.Positions))
	}
	if len(prim.TexCoords1) != len(prim.Positions) {
		t.Fatalf("decoded GLB missing TEXCOORD_1 (len=%d, verts=%d)", len(prim.TexCoords1), len(prim.Positions))
	}
	for i, gm := range doc.Meshes {
		p := gm.Primitives[0]
		if len(p.Colors0) != 0 {
			t.Fatalf("mesh %d exports COLOR_0, which glTF multiplies into the base colour", i)
		}
		mask, ok := p.Custom[WaterMaskAttribute]
		if !ok || mask.Components != 4 || len(mask.Data) != 4*len(p.Positions) {
			t.Fatalf("mesh %d: decoded %s = %+v, want 4 floats per vertex", i, WaterMaskAttribute, mask)
		}
	}
	if got, want := doc.Meshes[0].Primitives[0].Custom[WaterMaskAttribute].Data[:4], wbMask(t, resA.Scene.Built.Drawables[0].Parts[0])[0]; got[0] != want.X || got[1] != want.Y || got[2] != want.Z || got[3] != want.W {
		t.Fatalf("decoded water mask %v, want %+v", got, want)
	}
}

// wbMask returns part's WaterMaskAttribute values, failing when the part carries vertex colours or no four-float mask.
func wbMask(t *testing.T, part scenemodel.Part) []math3d.Vec4 {
	t.Helper()
	if len(part.VertexColors) > 0 || len(part.Mesh.LinearColors) > 0 {
		t.Fatalf("part carries vertex colours, which glTF multiplies into the base colour")
	}
	a, ok := part.Mesh.Custom[WaterMaskAttribute]
	if !ok || a.Components != 4 || a.Validate(len(part.Mesh.Positions)) != nil {
		t.Fatalf("part has no valid four-float %s attribute: %+v", WaterMaskAttribute, a.Components)
	}
	out := make([]math3d.Vec4, len(part.Mesh.Positions))
	for i := range out {
		out[i] = math3d.Vec4{X: a.Data[4*i], Y: a.Data[4*i+1], Z: a.Data[4*i+2], W: a.Data[4*i+3]}
	}
	return out
}
