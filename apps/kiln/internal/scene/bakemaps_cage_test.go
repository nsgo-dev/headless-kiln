package scene

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestParseBakeMapsCageAndLighting(t *testing.T) {
	m, err := ParseBakeMaps("world-normal,combined,diffuse-light,shadow")
	if err != nil {
		t.Fatalf("ParseBakeMaps: %v", err)
	}
	if !m.WorldNormal || !m.Combined || !m.DiffuseLight || !m.Shadow {
		t.Fatalf("expected new maps enabled, got %+v", m)
	}
	if m.Normal || m.ObjectNormal {
		t.Fatalf("unexpected extra maps enabled: %+v", m)
	}

	m2, err := ParseBakeMaps("world_normal,diffuse,shadow")
	if err != nil {
		t.Fatalf("ParseBakeMaps aliases: %v", err)
	}
	if !m2.WorldNormal || !m2.DiffuseLight || !m2.Shadow {
		t.Fatalf("unexpected alias parse: %+v", m2)
	}

	for _, valid := range []string{"", "ao", "curvature", "thickness", "combined", " AO "} {
		if _, err := ParseBakeVColorMap(valid); err != nil {
			t.Errorf("ParseBakeVColorMap(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{"normal", "shadow", "bogus"} {
		if _, err := ParseBakeVColorMap(invalid); err == nil {
			t.Errorf("ParseBakeVColorMap(%q) expected error, got nil", invalid)
		}
	}
}

func TestBakeMapsCustomCageProjection(t *testing.T) {
	// High-poly box expanded to 0.58 half-extent so it sits 0.08m outside the 0.50 low-poly box.
	// With a tiny fallback CageOffset (0.01), normal-offset rays would miss the high-poly faces,
	// whereas a custom cage at 0.70 half-extent starts outside 0.58 and hits 100% cleanly.
	highMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.3, Z: 0.2, W: 1},
		Roughness: 0.5,
		Metallic:  0.1,
	}
	high := makeBoxBuilt("high", 0.58, 0.58, 0.58, highMat)

	makeLowAndCage := func() (*scenemodel.Built, *scenemodel.Built) {
		low := makeBoxBuilt("low", 0.50, 0.50, 0.50, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		// Use a custom cage with identical topology (24 vertices, 12 triangles) scaled outward to 0.70.
		cage := makeBoxBuilt("cage", 0.70, 0.70, 0.70, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		return low, cage
	}

	low1, cage1 := makeLowAndCage()
	opts := BakeMapsOptions{
		Size:       64,
		Maps:       BakeMapSet{Normal: true, WorldNormal: true, Height: true, BaseColor: true},
		AA:         1,
		CageOffset: 0.005, // deliberately too small without custom cage
		Cage:       cage1,
		Name:       "cage_test",
	}
	res1, err := BakeMaps(high, low1, opts)
	if err != nil {
		t.Fatalf("BakeMaps with custom cage: %v", err)
	}
	if !res1.CustomCage {
		t.Fatal("expected CustomCage=true")
	}
	if res1.RayHitRate < 0.99 || res1.Misses > 0 {
		t.Fatalf("expected 100%% hit rate with custom cage, got hitRate=%.4f misses=%d", res1.RayHitRate, res1.Misses)
	}

	// Verify determinism across runs.
	low2, cage2 := makeLowAndCage()
	opts.Cage = cage2
	res2, err := BakeMaps(high, low2, opts)
	if err != nil {
		t.Fatalf("BakeMaps run 2: %v", err)
	}
	for _, name := range opts.Maps.Names() {
		var b1, b2 bytes.Buffer
		_ = png.Encode(&b1, res1.Images[name])
		_ = png.Encode(&b2, res2.Images[name])
		if !bytes.Equal(b1.Bytes(), b2.Bytes()) {
			t.Errorf("map %q not deterministic with custom cage", name)
		}
	}

	// Verify topology validation catches vertex count mismatch.
	badCage := makeBoxBuilt("bad_cage", 0.70, 0.70, 0.70, scenemodel.Material{})
	badCage.Drawables[0].Parts[0].Mesh.Positions = badCage.Drawables[0].Parts[0].Mesh.Positions[:12]
	low3, _ := makeLowAndCage()
	opts.Cage = badCage
	if _, err := BakeMaps(high, low3, opts); err == nil {
		t.Fatal("expected error for cage vertex count mismatch, got nil")
	}

	// Verify topology validation catches part count mismatch.
	twoPartCage := makeBoxBuilt("cage_a", 0.70, 0.70, 0.70, scenemodel.Material{})
	n2 := scene3d.NewNode("cage_b")
	_ = twoPartCage.Layers["main"].AddChild(n2)
	twoPartCage.Drawables = append(twoPartCage.Drawables, &scenemodel.Drawable{
		Node:   n2,
		Object: "cage_b",
		Parts:  []scenemodel.Part{{Mesh: makeUnitBoxMesh(0.7, 0.7, 0.7)}},
	})
	low4, _ := makeLowAndCage()
	opts.Cage = twoPartCage
	if _, err := BakeMaps(high, low4, opts); err == nil {
		t.Fatal("expected error for cage part count mismatch, got nil")
	}
}

func TestBakeMapsWorldNormalCombinedDiffuseShadow(t *testing.T) {
	// High-poly: a flat floor box (top at Y=0.05) with a tall occluder pillar above one side
	// so a directional light from above-right casts a crisp shadow onto the floor.
	floorMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.85, Y: 0.25, Z: 0.20, W: 1},
		Roughness: 0.8,
		Metallic:  0.0,
	}
	pillarMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.3, Y: 0.7, Z: 0.4, W: 1},
		Roughness: 0.5,
		Metallic:  0.0,
	}
	high := makeBoxBuilt("floor", 1.0, 0.05, 1.0, floorMat)

	// Add floating occluder above the +X side to cast shadow onto the floor.
	occNode := scene3d.NewNode("occluder")
	occNode.SetPosition(math3d.Vec3{X: 0.3, Y: 0.6, Z: 0.0})
	_ = high.Layers["main"].AddChild(occNode)
	high.Objects["occluder"] = occNode
	high.Drawables = append(high.Drawables, &scenemodel.Drawable{
		Node:   occNode,
		Object: "occluder",
		Parts: []scenemodel.Part{{
			Mesh:       makeUnitBoxMesh(0.35, 0.05, 0.45),
			MeshID:     2,
			Material:   pillarMat,
			MaterialID: 2,
		}},
	})

	// Add an explicit top-down directional light casting shadows.
	lightNode := scene3d.NewNode("sun")
	lightNode.SetRotation(math3d.QuatFromEuler(-math.Pi/2, 0, 0)) // points straight down -Y
	inten := float32(3.0)
	high.Lights = []*scenemodel.Light{{
		Node:   lightNode,
		Object: "sun",
		Doc: sceneformat.LightDoc{
			Kind:      sceneformat.LightDirectional,
			Color:     "#ffffff",
			Intensity: &inten,
			Shadows:   true,
		},
	}}

	// Low-poly: just the floor box with non-overlapping UVs.
	makeLow := func() *scenemodel.Built {
		low := makeBoxBuilt("floor_low", 1.0, 0.05, 1.0, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
			t.Fatalf("unwrap low: %v", err)
		}
		return low
	}

	opts := BakeMapsOptions{
		Size: 64,
		Maps: BakeMapSet{
			WorldNormal:  true,
			Combined:     true,
			DiffuseLight: true,
			Shadow:       true,
			AO:           true,
		},
		AA:         1,
		AOSamples:  8,
		CageOffset: 0.04,
		MaxRayDist: 0.10,
		Name:       "lighting_test",
	}

	res, err := BakeMaps(high, makeLow(), opts)
	if err != nil {
		t.Fatalf("BakeMaps lighting: %v", err)
	}

	// 1. World-normal: should contain distinct axis-aligned normals (+Y green=255, +X red=255, etc.).
	wn := res.Images["world-normal"]
	if wn == nil {
		t.Fatal("missing world-normal image")
	}
	hasUpY, hasPosX := false, false
	for y := range 64 {
		for x := range 64 {
			c := wn.NRGBAAt(x, y)
			if c.G >= 250 && absDiffU8(c.R, 128) <= 4 && absDiffU8(c.B, 128) <= 4 {
				hasUpY = true
			}
			if c.R >= 250 && absDiffU8(c.G, 128) <= 4 && absDiffU8(c.B, 128) <= 4 {
				hasPosX = true
			}
		}
	}
	if !hasUpY || !hasPosX {
		t.Errorf("world-normal missing expected axis normals: hasUpY=%v hasPosX=%v", hasUpY, hasPosX)
	}

	// 2. Shadow: must have both fully lit (255) and shadowed (0) texels on the floor.
	sh := res.Images["shadow"]
	if sh == nil {
		t.Fatal("missing shadow image")
	}
	minSh, maxSh := uint8(255), uint8(0)
	for y := range 64 {
		for x := range 64 {
			v := sh.NRGBAAt(x, y).R
			if v < minSh {
				minSh = v
			}
			if v > maxSh {
				maxSh = v
			}
		}
	}
	if minSh > 10 || maxSh < 245 {
		t.Errorf("expected strong shadow contrast (0..255), got min=%d max=%d", minSh, maxSh)
	}

	// 3. Diffuse-light: should have contrast between lit and shadowed regions.
	dl := res.Images["diffuse-light"]
	if dl == nil {
		t.Fatal("missing diffuse-light image")
	}
	minDL, maxDL := uint8(255), uint8(0)
	for y := range 64 {
		for x := range 64 {
			v := dl.NRGBAAt(x, y).R
			if v < minDL {
				minDL = v
			}
			if v > maxDL {
				maxDL = v
			}
		}
	}
	if int(maxDL)-int(minDL) < 80 {
		t.Errorf("expected strong diffuse-light contrast, got min=%d max=%d", minDL, maxDL)
	}

	// 4. Combined: should reflect red floor albedo (R > G and R > B on lit texels) and shadow contrast.
	cb := res.Images["combined"]
	if cb == nil {
		t.Fatal("missing combined image")
	}
	maxR, maxG := uint8(0), uint8(0)
	minR := uint8(255)
	for y := range 64 {
		for x := range 64 {
			c := cb.NRGBAAt(x, y)
			if c.R > maxR {
				maxR = c.R
			}
			if c.R < minR {
				minR = c.R
			}
			if c.G > maxG {
				maxG = c.G
			}
		}
	}
	if maxR <= maxG+30 {
		t.Errorf("expected combined map to reflect red floor albedo (R > G), got maxR=%d maxG=%d", maxR, maxG)
	}
	if int(maxR)-int(minR) < 40 {
		t.Errorf("expected combined map to show lit vs shadow contrast, got minR=%d maxR=%d", minR, maxR)
	}

	// 5. Studio 3-point fallback when high.Lights is empty.
	highNoLights := makeBoxBuilt("floor_studio", 1.0, 0.05, 1.0, floorMat)
	resStudio, err := BakeMaps(highNoLights, makeLow(), opts)
	if err != nil {
		t.Fatalf("BakeMaps studio fallback: %v", err)
	}
	if imgNonFlat(resStudio.Images["combined"]) == false {
		t.Error("expected studio 3-point fallback combined map to have non-flat shading across box faces")
	}
}

func TestBakeMapsBakeToVColor(t *testing.T) {
	highMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.9, Y: 0.2, Z: 0.15, W: 1},
		Roughness: 0.6,
	}
	high := makeBoxBuilt("high", 0.5, 0.5, 0.5, highMat)

	for _, mode := range []string{"ao", "curvature", "thickness", "combined"} {
		low := makeBoxBuilt("low", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		if _, err := ApplyMeshModifiers(low, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
			t.Fatalf("unwrap low (%s): %v", mode, err)
		}
		res, err := BakeMaps(high, low, BakeMapsOptions{
			Size:         64,
			Maps:         DefaultBakeMaps, // includes basecolor; verify VertexColors is preserved after basecolor
			AOSamples:    8,
			BakeToVColor: mode,
			Name:         "vc_" + mode,
		})
		if err != nil {
			t.Fatalf("BakeMaps(bake-to-vcolor=%s): %v", mode, err)
		}
		if res.BakeToVColor != mode {
			t.Errorf("res.BakeToVColor = %q, want %q", res.BakeToVColor, mode)
		}
		if res.Images[mode] == nil {
			t.Errorf("expected map %q to be auto-enabled and baked", mode)
		}
		p := &low.Drawables[0].Parts[0]
		if len(p.VertexColors) != len(p.Mesh.Positions) {
			t.Fatalf("mode %s: VertexColors len = %d, want %d", mode, len(p.VertexColors), len(p.Mesh.Positions))
		}
		for i, c := range p.VertexColors {
			if c.W != 1 {
				t.Fatalf("mode %s vtx %d: alpha = %v, want 1", mode, i, c.W)
			}
			if c.X < 0 || c.X > 1 || c.Y < 0 || c.Y > 1 || c.Z < 0 || c.Z > 1 {
				t.Fatalf("mode %s vtx %d: out-of-range color %+v", mode, i, c)
			}
		}
		if mode == "combined" {
			// Red high-poly albedo should yield R > G on vertex colors.
			var sumR, sumG float64
			for _, c := range p.VertexColors {
				sumR += float64(c.X)
				sumG += float64(c.Y)
			}
			if sumR <= sumG {
				t.Errorf("combined vcolor expected R > G for red high-poly, got sumR=%v sumG=%v", sumR, sumG)
			}
		}
		// Ensure GLB export succeeds with the baked COLOR_0 attribute.
		glbBytes, _, err := ExportGLB(low, nil)
		if err != nil || len(glbBytes) == 0 {
			t.Fatalf("ExportGLB(%s): err=%v bytes=%d", mode, err, len(glbBytes))
		}
	}
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func imgNonFlat(img *image.NRGBA) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	first := img.NRGBAAt(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y) != first {
				return true
			}
		}
	}
	return false
}
