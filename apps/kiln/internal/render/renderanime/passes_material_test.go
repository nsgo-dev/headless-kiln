package renderanime

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func solidTestTexture(c color.RGBA) *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			img.SetRGBA(x, y, c)
		}
	}
	return &scenemodel.Texture{Image: img}
}

func buildMaterialAOVScene() (*scenemodel.Built, *scene3d.Camera) {
	boxMesh := makeTestBoxMesh(0.8, 0.8, 0.8)

	nA := scene3d.NewNode("metalBox")
	nA.SetPosition(math3d.Vec3{X: -1.1, Y: 0, Z: 0})
	nB := scene3d.NewNode("emissiveBox")
	nB.SetPosition(math3d.Vec3{X: 0, Y: 0, Z: 0})
	nC := scene3d.NewNode("matteBox")
	nC.SetPosition(math3d.Vec3{X: 1.1, Y: 0, Z: 0})

	// ORM texture: R=255 (AO), G=128 (~0.502 roughness), B=204 (~0.8 metallic)
	ormTex := solidTestTexture(color.RGBA{R: 255, G: 128, B: 204, A: 255})
	// Separate roughness map: R=128 (~0.502 roughness)
	roughTex := solidTestTexture(color.RGBA{R: 128, G: 128, B: 128, A: 255})
	// White emissive texture so HDR Emissive factor passes through unchanged.
	emTex := solidTestTexture(color.RGBA{R: 255, G: 255, B: 255, A: 255})

	matA := scenemodel.Material{
		Name:                     "brushed_metal",
		BaseColor:                math3d.Vec4{X: 0.9, Y: 0.7, Z: 0.2, W: 1},
		Roughness:                0.2,
		Metallic:                 1.0,
		MetallicRoughnessTexture: ormTex,
	}
	matB := scenemodel.Material{
		Name:             "neon_panel",
		BaseColor:        math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.8, W: 1},
		Roughness:        0.8,
		Metallic:         0.0,
		RoughnessTexture: roughTex,
		Emissive:         math3d.Vec3{X: 3.0, Y: 1.5, Z: 0.0},
		EmissiveTexture:  emTex,
	}
	matC := scenemodel.Material{
		Name:      "matte_clay",
		BaseColor: math3d.Vec4{X: 0.2, Y: 0.75, Z: 0.3, W: 1},
		Roughness: 0.9,
		Metallic:  0.0,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Object: "metalBox", Node: nA, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: matA, MaterialID: 0}}},
			{Object: "emissiveBox", Node: nB, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: matB, MaterialID: 1}}},
			{Object: "matteBox", Node: nC, Parts: []scenemodel.Part{{Mesh: boxMesh, Material: matC, MaterialID: 2}}},
		},
	}

	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0.2, Z: 4.0}, math3d.DegToRad(40), 96.0/48.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})
	return b, cam
}

func TestMaterialPropertyAOVPasses(t *testing.T) {
	b, cam := buildMaterialAOVScene()
	opts := renderpasses.PassOptions{W: 96, H: 48}
	passes := []string{renderpasses.PassRoughness, renderpasses.PassMetallic, renderpasses.PassEmission, renderpasses.PassAlbedo}

	imgs, chans, err := renderpasses.RenderSoftwarePasses(b, cam, passes, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses: %v", err)
	}
	// Determinism check.
	imgs2, _, err := renderpasses.RenderSoftwarePasses(b, cam, passes, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses second run: %v", err)
	}
	for _, p := range passes {
		if !bytes.Equal(imgs[p].Pix, imgs2[p].Pix) {
			t.Errorf("pass %q is not deterministic", p)
		}
	}

	// Verify channel layouts.
	if ch := chans[renderpasses.PassRoughness]; len(ch) != 1 || ch[0].Name != "roughness.Y" {
		t.Fatalf("unexpected roughness channels: %+v", ch)
	}
	if ch := chans[renderpasses.PassMetallic]; len(ch) != 1 || ch[0].Name != "metallic.Y" {
		t.Fatalf("unexpected metallic channels: %+v", ch)
	}
	if ch := chans[renderpasses.PassEmission]; len(ch) != 3 || ch[0].Name != "emission.R" || ch[1].Name != "emission.G" || ch[2].Name != "emission.B" {
		t.Fatalf("unexpected emission channels: %+v", ch)
	}
	if ch := chans[renderpasses.PassAlbedo]; len(ch) != 3 || ch[0].Name != "albedo.R" || ch[1].Name != "albedo.G" || ch[2].Name != "albedo.B" {
		t.Fatalf("unexpected albedo channels: %+v", ch)
	}

	gb := renderpasses.RenderGBuffer(b, cam, opts.W, opts.H, image.Rectangle{})
	roughY := chans[renderpasses.PassRoughness][0].Data
	metalY := chans[renderpasses.PassMetallic][0].Data
	emR, emG, emB := chans[renderpasses.PassEmission][0].Data, chans[renderpasses.PassEmission][1].Data, chans[renderpasses.PassEmission][2].Data
	albR, albG, albB := chans[renderpasses.PassAlbedo][0].Data, chans[renderpasses.PassAlbedo][1].Data, chans[renderpasses.PassAlbedo][2].Data

	var seenA, seenB, seenC int
	for i := range gb.Hit {
		if !gb.Hit[i] {
			if roughY[i] != 0 || metalY[i] != 0 || emR[i] != 0 || albR[i] != 0 {
				t.Fatalf("background pixel %d has non-zero material AOV", i)
			}
			continue
		}
		switch gb.ObjID[i] {
		case 1: // metalBox: rough ~ 0.2 * (128/255) = 0.1004, metal ~ 1.0 * (204/255) = 0.8
			seenA++
			if math.Abs(float64(roughY[i]-0.1004)) > 0.01 {
				t.Fatalf("metalBox roughness = %v, want ~0.10", roughY[i])
			}
			if math.Abs(float64(metalY[i]-0.8)) > 0.01 {
				t.Fatalf("metalBox metallic = %v, want ~0.80", metalY[i])
			}
			if emR[i] != 0 || emG[i] != 0 || emB[i] != 0 {
				t.Fatalf("metalBox emission = (%v,%v,%v), want 0", emR[i], emG[i], emB[i])
			}
			if math.Abs(float64(albR[i]-0.9)) > 1e-3 || math.Abs(float64(albG[i]-0.7)) > 1e-3 || math.Abs(float64(albB[i]-0.2)) > 1e-3 {
				t.Fatalf("metalBox albedo = (%v,%v,%v), want (0.9,0.7,0.2)", albR[i], albG[i], albB[i])
			}
		case 2: // emissiveBox: rough ~ 0.8 * (128/255) = 0.4016, metal = 0, HDR emission = (3.0, 1.5, 0)
			seenB++
			if math.Abs(float64(roughY[i]-0.4016)) > 0.01 {
				t.Fatalf("emissiveBox roughness = %v, want ~0.40", roughY[i])
			}
			if metalY[i] != 0 {
				t.Fatalf("emissiveBox metallic = %v, want 0", metalY[i])
			}
			if math.Abs(float64(emR[i]-3.0)) > 1e-3 || math.Abs(float64(emG[i]-1.5)) > 1e-3 || emB[i] != 0 {
				t.Fatalf("emissiveBox HDR emission = (%v,%v,%v), want (3.0,1.5,0)", emR[i], emG[i], emB[i])
			}
			// PNG clamps HDR emission >= 1.0 to 255.
			x, y := i%opts.W, i/opts.W
			c := imgs[renderpasses.PassEmission].RGBAAt(x, y)
			if c.R != 255 || c.G != 255 || c.B != 0 {
				t.Fatalf("emissiveBox PNG emission = %+v, want (255,255,0)", c)
			}
		case 3: // matteBox: rough = 0.9, metal = 0
			seenC++
			if math.Abs(float64(roughY[i]-0.9)) > 1e-3 {
				t.Fatalf("matteBox roughness = %v, want 0.9", roughY[i])
			}
			if metalY[i] != 0 {
				t.Fatalf("matteBox metallic = %v, want 0", metalY[i])
			}
		}
	}
	if seenA < 20 || seenB < 20 || seenC < 20 {
		t.Fatalf("expected all 3 boxes visible, got hits A=%d B=%d C=%d", seenA, seenB, seenC)
	}
}

func TestDirectLightingAOVPasses(t *testing.T) {
	boxMesh := makeTestBoxMesh(0.9, 0.9, 0.9)
	nGlossy := scene3d.NewNode("glossyMetal")
	nGlossy.SetPosition(math3d.Vec3{X: -0.7, Y: 0, Z: 0})
	nRough := scene3d.NewNode("roughMatte")
	nRough.SetPosition(math3d.Vec3{X: 0.7, Y: 0, Z: 0})

	// Directional light shining from front-top toward the boxes.
	nSun := scene3d.NewNode("sun")
	nSun.SetRotation(math3d.QuatFromEuler(-0.35, 0.15, 0))
	sunInt := float32(3.0)
	sunLight := &scenemodel.Light{
		Object: "sun",
		Node:   nSun,
		Doc: sceneformat.LightDoc{
			Kind:      sceneformat.LightDirectional,
			Color:     "#ffffff",
			Intensity: &sunInt,
		},
	}

	// Point light near the front for strong specular highlight.
	nPt := scene3d.NewNode("keyPoint")
	nPt.SetPosition(math3d.Vec3{X: 0, Y: 0.4, Z: 2.2})
	ptInt := float32(8.0)
	ptLight := &scenemodel.Light{
		Object: "keyPoint",
		Node:   nPt,
		Doc: sceneformat.LightDoc{
			Kind:      sceneformat.LightPoint,
			Color:     "#ffffff",
			Intensity: &ptInt,
			Range:     15.0,
		},
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "glossyMetal",
				Node:   nGlossy,
				Parts: []scenemodel.Part{{
					Mesh: boxMesh,
					Material: scenemodel.Material{
						Name:      "gold",
						BaseColor: math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.25, W: 1},
						Roughness: 0.15,
						Metallic:  1.0,
					},
					MaterialID: 0,
				}},
			},
			{
				Object: "roughMatte",
				Node:   nRough,
				Parts: []scenemodel.Part{{
					Mesh: boxMesh,
					Material: scenemodel.Material{
						Name:      "chalk",
						BaseColor: math3d.Vec4{X: 0.9, Y: 0.9, Z: 0.9, W: 1},
						Roughness: 0.92,
						Metallic:  0.0,
					},
					MaterialID: 1,
				}},
			},
		},
		Lights: []*scenemodel.Light{sunLight, ptLight},
	}

	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0.3, Z: 3.6}, math3d.DegToRad(40), 64.0/48.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})

	opts := renderpasses.PassOptions{W: 64, H: 48}
	imgs, chans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassDiffuse, renderpasses.PassSpecular}, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses: %v", err)
	}
	imgs2, _, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassDiffuse, renderpasses.PassSpecular}, opts)
	if err != nil {
		t.Fatalf("RenderSoftwarePasses second run: %v", err)
	}
	if !bytes.Equal(imgs[renderpasses.PassDiffuse].Pix, imgs2[renderpasses.PassDiffuse].Pix) || !bytes.Equal(imgs[renderpasses.PassSpecular].Pix, imgs2[renderpasses.PassSpecular].Pix) {
		t.Fatal("diffuse/specular passes are not deterministic")
	}

	diffCh := chans[renderpasses.PassDiffuse]
	specCh := chans[renderpasses.PassSpecular]
	if len(diffCh) != 3 || diffCh[0].Name != "diffuse.R" || diffCh[1].Name != "diffuse.G" || diffCh[2].Name != "diffuse.B" {
		t.Fatalf("unexpected diffuse channels: %+v", diffCh)
	}
	if len(specCh) != 3 || specCh[0].Name != "specular.R" || specCh[1].Name != "specular.G" || specCh[2].Name != "specular.B" {
		t.Fatalf("unexpected specular channels: %+v", specCh)
	}

	gb := renderpasses.RenderGBuffer(b, cam, opts.W, opts.H, image.Rectangle{})
	var maxSpecGlossy, maxSpecRough float32
	var maxDiff float32
	var goldTintOK bool
	for i := range gb.Hit {
		if !gb.Hit[i] {
			continue
		}
		if d := diffCh[0].Data[i]; d > maxDiff {
			maxDiff = d
		}
		sr, sb := specCh[0].Data[i], specCh[2].Data[i]
		switch gb.ObjID[i] {
		case 1:
			if sr > maxSpecGlossy {
				maxSpecGlossy = sr
			}
			if sr > 0.05 && sr > sb*2.0 {
				goldTintOK = true
			}
		case 2:
			if sr > maxSpecRough {
				maxSpecRough = sr
			}
		}
	}
	if maxDiff < 0.5 {
		t.Errorf("expected strong direct diffuse irradiance, got max=%v", maxDiff)
	}
	if maxSpecGlossy <= maxSpecRough*2.0 {
		t.Errorf("expected glossy metal peak specular (%v) >> rough dielectric (%v)", maxSpecGlossy, maxSpecRough)
	}
	if !goldTintOK {
		t.Errorf("expected metallic gold specular to be tinted warm (R > 2*B), maxSpecGlossy=%v", maxSpecGlossy)
	}
}

func TestVelocityAOVPass(t *testing.T) {
	b, cam := buildMaterialAOVScene()
	opts := renderpasses.PassOptions{W: 96, H: 48}

	// 1. Static scene (no VelocitySnapshot): zero displacement everywhere, PNG 0.5-centered (128, 128, 0).
	staticImgs, staticChans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassVelocity}, opts)
	if err != nil {
		t.Fatalf("static velocity: %v", err)
	}
	vCh := staticChans[renderpasses.PassVelocity]
	if len(vCh) != 2 || vCh[0].Name != "velocity.X" || vCh[1].Name != "velocity.Y" {
		t.Fatalf("unexpected velocity channels: %+v", vCh)
	}
	for i := range vCh[0].Data {
		if vCh[0].Data[i] != 0 || vCh[1].Data[i] != 0 {
			t.Fatalf("static velocity[%d] = (%v,%v), want (0,0)", i, vCh[0].Data[i], vCh[1].Data[i])
		}
	}
	c0 := staticImgs[renderpasses.PassVelocity].RGBAAt(48, 24)
	if c0.R != 128 || c0.G != 128 || c0.B != 0 || c0.A != 255 {
		t.Fatalf("static velocity PNG center = %+v, want (128,128,0,255)", c0)
	}

	// 2. Moving object: shift metalBox (+X) at t+dt, keep emissiveBox and matteBox stationary.
	origPos := math3d.Vec3{X: -1.1, Y: 0, Z: 0}
	b.Drawables[0].Node.SetPosition(origPos.Add(math3d.Vec3{X: 0.4, Y: 0, Z: 0}))
	snapFwd := renderpasses.CaptureVelocitySnapshot(b, cam, false)
	b.Drawables[0].Node.SetPosition(origPos)

	fwdImgs, fwdChans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassVelocity}, renderpasses.PassOptions{W: 96, H: 48, Velocity: snapFwd})
	if err != nil {
		t.Fatalf("forward velocity: %v", err)
	}
	// Alias "motion" must produce identical output.
	aliasImgs, aliasChans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassMotionAlias}, renderpasses.PassOptions{W: 96, H: 48, Velocity: snapFwd})
	if err != nil {
		t.Fatalf("motion alias: %v", err)
	}
	if !bytes.Equal(fwdImgs[renderpasses.PassVelocity].Pix, aliasImgs[renderpasses.PassMotionAlias].Pix) {
		t.Fatal("motion alias PNG differs from velocity pass")
	}
	if len(aliasChans[renderpasses.PassMotionAlias]) != 2 || aliasChans[renderpasses.PassMotionAlias][0].Name != "velocity.X" {
		t.Fatalf("unexpected motion alias channels: %+v", aliasChans[renderpasses.PassMotionAlias])
	}

	gb := renderpasses.RenderGBuffer(b, cam, opts.W, opts.H, image.Rectangle{})
	vx := fwdChans[renderpasses.PassVelocity][0].Data
	var movingHits, staticHits int
	for i := range gb.Hit {
		if !gb.Hit[i] {
			continue
		}
		switch gb.ObjID[i] {
		case 1: // metalBox moved +X -> positive screen X velocity
			movingHits++
			if vx[i] <= 1.0 {
				t.Fatalf("moving metalBox pixel %d velocity.X = %v, want > 1.0 px", i, vx[i])
			}
			x, y := i%opts.W, i/opts.W
			if c := fwdImgs[renderpasses.PassVelocity].RGBAAt(x, y); c.R <= 128 {
				t.Fatalf("moving metalBox PNG R=%d, want > 128", c.R)
			}
		case 2, 3: // stationary boxes -> zero screen velocity
			staticHits++
			if math.Abs(float64(vx[i])) > 1e-3 {
				t.Fatalf("static box pixel %d velocity.X = %v, want ~0", i, vx[i])
			}
		}
	}
	if movingHits < 20 || staticHits < 40 {
		t.Fatalf("insufficient hits: moving=%d static=%d", movingHits, staticHits)
	}

	// 3. Backward difference snapshot (t-dt at -0.4 X) produces positive forward velocity too.
	b.Drawables[0].Node.SetPosition(origPos.Add(math3d.Vec3{X: -0.4, Y: 0, Z: 0}))
	snapBwd := renderpasses.CaptureVelocitySnapshot(b, cam, true)
	b.Drawables[0].Node.SetPosition(origPos)
	_, bwdChans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassVelocity}, renderpasses.PassOptions{W: 96, H: 48, Velocity: snapBwd})
	if err != nil {
		t.Fatalf("backward velocity: %v", err)
	}
	for i := range gb.Hit {
		if gb.Hit[i] && gb.ObjID[i] == 1 && bwdChans[renderpasses.PassVelocity][0].Data[i] <= 1.0 {
			t.Fatalf("backward velocity pixel %d velocity.X = %v, want > 1.0 px", i, bwdChans[renderpasses.PassVelocity][0].Data[i])
		}
	}

	// 4. Camera pan right (+X) causes static world geometry to move left (-X) in screen space.
	cam2 := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0.4, Y: 0.2, Z: 4.0}, math3d.DegToRad(40), 96.0/48.0, 0.1, 50)
	cam2.LookAt(math3d.Vec3{X: 0.4, Y: 0, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})
	snapCam := renderpasses.CaptureVelocitySnapshot(b, cam2, false)
	_, camChans, err := renderpasses.RenderSoftwarePasses(b, cam, []string{renderpasses.PassVelocity}, renderpasses.PassOptions{W: 96, H: 48, Velocity: snapCam})
	if err != nil {
		t.Fatalf("camera velocity: %v", err)
	}
	for i := range gb.Hit {
		if gb.Hit[i] && camChans[renderpasses.PassVelocity][0].Data[i] >= -1.0 {
			t.Fatalf("camera pan pixel %d velocity.X = %v, want < -1.0 px", i, camChans[renderpasses.PassVelocity][0].Data[i])
		}
	}

	// Ensure unused import guard isn't needed (render3d is used via scene lights in other tests).
	_ = render3d.LightRig{}
}
