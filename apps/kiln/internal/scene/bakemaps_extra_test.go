package scene

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestParseBakeMapsExtra(t *testing.T) {
	m, err := ParseBakeMaps("thickness,bent-normal,position,id,cavity")
	if err != nil {
		t.Fatalf("ParseBakeMaps: %v", err)
	}
	if !m.Thickness || !m.BentNormal || !m.Position || !m.MaterialID || !m.Cavity {
		t.Fatalf("expected new maps enabled, got %+v", m)
	}
	if m.Curvature {
		t.Fatal("cavity must be distinct from curvature, not an alias")
	}

	m2, err := ParseBakeMaps("curvature,material-id,bent_normal,pos")
	if err != nil {
		t.Fatalf("ParseBakeMaps aliases: %v", err)
	}
	if !m2.Curvature || m2.Cavity || !m2.MaterialID || !m2.BentNormal || !m2.Position {
		t.Fatalf("unexpected alias parse: %+v", m2)
	}
}

func TestBakePartBaseName(t *testing.T) {
	cases := map[string]string{
		"Blade_High":   "blade",
		"blade_low":    "blade",
		"Guard_HP":     "guard",
		"guard_lp":     "guard",
		"Handle-High":  "handle",
		"Handle-Low":   "handle",
		"Pommel-HP":    "pommel",
		"Pommel-LP":    "pommel",
		"plain_mesh":   "plain_mesh",
		"  Trim_LOW  ": "trim",
	}
	for in, want := range cases {
		if got := bakePartBaseName(in); got != want {
			t.Errorf("bakePartBaseName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBakeMapsCyclesMapsAndDeterminism(t *testing.T) {
	baseMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.15, W: 1},
		Roughness: 0.7,
		Metallic:  0.1,
	}
	bossMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.3, W: 1},
		Roughness: 0.3,
		Metallic:  0.8,
	}

	high := makeBoxBuilt("body", 0.5, 0.5, 0.5, baseMat)
	bossNode := scene3d.NewNode("boss")
	bossNode.SetPosition(math3d.Vec3{Y: 0.52})
	_ = high.Layers["main"].AddChild(bossNode)
	high.Objects["boss"] = bossNode
	high.Drawables = append(high.Drawables, &scenemodel.Drawable{
		Node:   bossNode,
		Object: "boss",
		Parts: []scenemodel.Part{{
			Mesh:       makeUnitBoxMesh(0.2, 0.03, 0.2),
			MeshID:     2,
			Material:   bossMat,
			MaterialID: 2,
		}},
	})

	makeLow := func() *scenemodel.Built {
		low := makeBoxBuilt("low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
			t.Fatalf("unwrap low: %v", err)
		}
		return low
	}

	opts := BakeMapsOptions{
		Size: 64,
		Maps: BakeMapSet{
			Normal:     true,
			BentNormal: true,
			AO:         true,
			Cavity:     true,
			Curvature:  true,
			Thickness:  true,
			Position:   true,
			MaterialID: true,
			Height:     true,
		},
		AA:         4,
		CageOffset: 0.10,
		MaxRayDist: 0.25,
		AOSamples:  16,
		Name:       "cycles_test",
	}

	res1, err := BakeMaps(high, makeLow(), opts)
	if err != nil {
		t.Fatalf("BakeMaps run 1: %v", err)
	}

	// 1. Thickness: should have contrast (thin boss vs thicker body).
	thImg := res1.Images["thickness"]
	minTh, maxTh := uint8(255), uint8(0)
	for i := 0; i < len(thImg.Pix); i += 4 {
		v := thImg.Pix[i]
		if v < minTh {
			minTh = v
		}
		if v > maxTh {
			maxTh = v
		}
	}
	if maxTh-minTh < 30 {
		t.Fatalf("expected thickness contrast, got min=%d max=%d", minTh, maxTh)
	}

	// 2. Bent normal: should deviate from flat (128, 128, 255) near occluders.
	bnImg := res1.Images["bent-normal"]
	bentTilted := 0
	for i := 0; i < len(bnImg.Pix); i += 4 {
		if bnImg.Pix[i] < 118 || bnImg.Pix[i] > 138 || bnImg.Pix[i+1] < 118 || bnImg.Pix[i+1] > 138 {
			bentTilted++
		}
	}
	if bentTilted < 20 {
		t.Fatalf("expected bent-normal tilt near crevices, got only %d tilted texels", bentTilted)
	}

	// 3. Position: normalized XYZ gradient should span low and high values across all 3 channels.
	posImg := res1.Images["position"]
	minP := [3]uint8{255, 255, 255}
	maxP := [3]uint8{0, 0, 0}
	for i := 0; i < len(posImg.Pix); i += 4 {
		for ch := range 3 {
			v := posImg.Pix[i+ch]
			if v < minP[ch] {
				minP[ch] = v
			}
			if v > maxP[ch] {
				maxP[ch] = v
			}
		}
	}
	for ch := range 3 {
		if minP[ch] > 30 || maxP[ch] < 220 {
			t.Fatalf("position channel %d did not span [0,255]: min=%d max=%d", ch, minP[ch], maxP[ch])
		}
	}

	// 4. Material ID: flat exact colors only (no AA blending or dilation blending across IDs).
	idImg := res1.Images["material-id"]
	encColor := func(id int) color.NRGBA {
		c := materialIDColor(id)
		return color.NRGBA{
			R: uint8(math.Round(c[0] * 255)),
			G: uint8(math.Round(c[1] * 255)),
			B: uint8(math.Round(c[2] * 255)),
			A: 255,
		}
	}
	allowed := map[color.NRGBA]bool{
		{0, 0, 0, 255}: true,
		encColor(0):    true,
		encColor(1):    true,
	}
	seenID0, seenID1 := false, false
	for i := 0; i < len(idImg.Pix); i += 4 {
		c := color.NRGBA{idImg.Pix[i], idImg.Pix[i+1], idImg.Pix[i+2], idImg.Pix[i+3]}
		if !allowed[c] {
			t.Fatalf("material-id contains blended/unexpected color %v (allowed: %v)", c, allowed)
		}
		if c == encColor(0) {
			seenID0 = true
		}
		if c == encColor(1) {
			seenID1 = true
		}
	}
	if !seenID0 || !seenID1 {
		t.Fatalf("expected both high-poly material IDs in material-id map (seen0=%v seen1=%v)", seenID0, seenID1)
	}

	// 5. Cavity vs Curvature: must be distinct maps, with cavity bright on open surfaces and dark in crevices.
	cavImg := res1.Images["cavity"]
	curvImg := res1.Images["curvature"]
	if bytes.Equal(cavImg.Pix, curvImg.Pix) {
		t.Fatal("cavity and curvature maps are identical; expected distinct maps")
	}
	minCav, maxCav := uint8(255), uint8(0)
	for i := 0; i < len(cavImg.Pix); i += 4 {
		v := cavImg.Pix[i]
		if v < minCav {
			minCav = v
		}
		if v > maxCav {
			maxCav = v
		}
	}
	if minCav >= 220 || maxCav < 250 {
		t.Fatalf("expected cavity map to be bright on open faces and dark in crevices, got min=%d max=%d", minCav, maxCav)
	}

	// 6. Determinism: byte-for-byte identical on second run.
	res2, err := BakeMaps(high, makeLow(), opts)
	if err != nil {
		t.Fatalf("BakeMaps run 2: %v", err)
	}
	for _, name := range opts.Maps.Names() {
		if !bytes.Equal(res1.Images[name].Pix, res2.Images[name].Pix) {
			t.Fatalf("non-deterministic output for map %q", name)
		}
	}
}

func TestBakeMapsMatchByName(t *testing.T) {
	// Build two overlapping/nested boxes: "partA_high" (red) and "partB_high" (blue).
	// partB_high sits slightly outside partA_low on +Y so without MatchByName, cage rays from partA_low hit partB_high (blue bleed).
	redMat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.95, Y: 0.05, Z: 0.05, W: 1}, Roughness: 0.5}
	blueMat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.95, W: 1}, Roughness: 0.5}

	rootH := scene3d.NewNode("main")
	nAH := scene3d.NewNode("partA_high")
	nBH := scene3d.NewNode("partB_high")
	nBH.SetPosition(math3d.Vec3{Y: 0.04}) // slightly above partA_high so outward cage rays hit partB_high first
	_ = rootH.AddChild(nAH)
	_ = rootH.AddChild(nBH)
	high := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": rootH},
		Objects: map[string]*scene3d.Node{"partA_high": nAH, "partB_high": nBH},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   nAH,
				Object: "partA_high",
				Parts:  []scenemodel.Part{{Mesh: makeUnitBoxMesh(0.4, 0.4, 0.4), MeshID: 0, Material: redMat, MaterialID: 0}},
			},
			{
				Node:   nBH,
				Object: "partB_high",
				Parts:  []scenemodel.Part{{Mesh: makeUnitBoxMesh(0.4, 0.4, 0.4), MeshID: 1, Material: blueMat, MaterialID: 1}},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	makeLowA := func(name string) *scenemodel.Built {
		low := makeBoxBuilt(name, 0.4, 0.4, 0.4, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
			t.Fatalf("unwrap: %v", err)
		}
		return low
	}

	// Without MatchByName: partA_low suffers blue bleeding from partB_high.
	resNoMatch, err := BakeMaps(high, makeLowA("partA_low"), BakeMapsOptions{
		Size:        64,
		Maps:        BakeMapSet{BaseColor: true},
		CageOffset:  0.10,
		MaxRayDist:  0.20,
		MatchByName: false,
	})
	if err != nil {
		t.Fatalf("BakeMaps without MatchByName: %v", err)
	}
	bleedBlue := 0
	for i := 0; i < len(resNoMatch.Images["basecolor"].Pix); i += 4 {
		r, b := resNoMatch.Images["basecolor"].Pix[i], resNoMatch.Images["basecolor"].Pix[i+2]
		if b > 180 && r < 100 {
			bleedBlue++
		}
	}
	if bleedBlue == 0 {
		t.Fatal("test setup error: expected blue cross-part bleed when MatchByName is false")
	}

	// With MatchByName: partA_low only traces against partA_high (zero blue bleed!).
	resMatch, err := BakeMaps(high, makeLowA("partA_low"), BakeMapsOptions{
		Size:        64,
		Maps:        BakeMapSet{BaseColor: true},
		CageOffset:  0.10,
		MaxRayDist:  0.20,
		MatchByName: true,
	})
	if err != nil {
		t.Fatalf("BakeMaps with MatchByName: %v", err)
	}
	for i := 0; i < len(resMatch.Images["basecolor"].Pix); i += 4 {
		r, b := resMatch.Images["basecolor"].Pix[i], resMatch.Images["basecolor"].Pix[i+2]
		if b > 120 {
			t.Fatalf("unexpected blue bleed (r=%d b=%d) when MatchByName is true", r, b)
		}
	}

	// Unmatched low-poly part falls back to full high-poly BVH without error.
	resFallback, err := BakeMaps(high, makeLowA("unmatched_low"), BakeMapsOptions{
		Size:        64,
		Maps:        BakeMapSet{BaseColor: true},
		CageOffset:  0.10,
		MaxRayDist:  0.20,
		MatchByName: true,
	})
	if err != nil {
		t.Fatalf("BakeMaps unmatched fallback: %v", err)
	}
	if resFallback.RayHitRate < 0.95 {
		t.Fatalf("expected unmatched fallback to hit full BVH, got rayHitRate=%.4f", resFallback.RayHitRate)
	}
}

func TestBakeMapsMarginAndBitDepth16(t *testing.T) {
	high := makeBoxBuilt("box_high", 0.5, 0.5, 0.5, scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.3, Z: 0.2, W: 1},
		Roughness: 0.4,
	})
	makeLow := func() *scenemodel.Built {
		low := makeBoxBuilt("box_low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
			t.Fatalf("unwrap: %v", err)
		}
		return low
	}

	// Margin 0 vs Margin 8 should produce different dilated borders on material-id (background is black (0,0,0)).
	resM0, err := BakeMaps(high, makeLow(), BakeMapsOptions{
		Size:      64,
		Maps:      BakeMapSet{MaterialID: true},
		Margin:    0,
		MarginSet: true,
	})
	if err != nil {
		t.Fatalf("margin 0: %v", err)
	}
	resM8, err := BakeMaps(high, makeLow(), BakeMapsOptions{
		Size:      64,
		Maps:      BakeMapSet{MaterialID: true},
		Margin:    8,
		MarginSet: true,
	})
	if err != nil {
		t.Fatalf("margin 8: %v", err)
	}
	countNonBlack := func(img *image.NRGBA) int {
		n := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 0 || img.Pix[i+1] != 0 || img.Pix[i+2] != 0 {
				n++
			}
		}
		return n
	}
	c0, c8 := countNonBlack(resM0.Images["material-id"]), countNonBlack(resM8.Images["material-id"])
	if c8 <= c0 {
		t.Fatalf("expected margin 8 (%d non-black texels) > margin 0 (%d non-black texels)", c8, c0)
	}

	// 16-bit output: Images16 populated with NRGBA64, true 16-bit precision, valid 16-bit PNG encoding.
	res16, err := BakeMaps(high, makeLow(), BakeMapsOptions{
		Size:     64,
		Maps:     BakeMapSet{Normal: true, Height: true, Position: true},
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("bitDepth 16: %v", err)
	}
	if res16.BitDepth != 16 {
		t.Fatalf("expected res.BitDepth=16, got %d", res16.BitDepth)
	}
	for _, name := range []string{"normal", "height", "position"} {
		img16 := res16.Images16[name]
		if img16 == nil {
			t.Fatalf("missing 16-bit image %q", name)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img16); err != nil {
			t.Fatalf("encode 16-bit png %q: %v", name, err)
		}
		dec, err := png.Decode(&buf)
		if err != nil {
			t.Fatalf("decode 16-bit png %q: %v", name, err)
		}
		switch dec.(type) {
		case *image.NRGBA64, *image.RGBA64:
		default:
			t.Fatalf("decoded png %q has type %T, want 16-bit *image.NRGBA64 or *image.RGBA64", name, dec)
		}
	}
	// Position gradient should contain 16-bit values that are not just 8-bit multiples (v % 257 != 0).
	pos16 := res16.Images16["position"]
	sub8bit := 0
	for y := range 64 {
		for x := range 64 {
			c := pos16.NRGBA64At(x, y)
			if c.R%257 != 0 || c.G%257 != 0 || c.B%257 != 0 {
				sub8bit++
			}
		}
	}
	if sub8bit == 0 {
		t.Fatal("expected 16-bit position map to contain finer-than-8-bit values")
	}
}
