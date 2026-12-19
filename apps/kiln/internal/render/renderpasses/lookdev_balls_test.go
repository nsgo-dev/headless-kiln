package renderpasses

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildLookdevTestScene(lightColor string, lightDir math3d.Vec3, skyColor math3d.Vec3) (*scenemodel.Built, *scene3d.Camera) {
	lightNode := scene3d.NewNode("key")
	// Scene lights shine along local -Z; orient the node so local -Z points along lightDir.
	q := math3d.LookRotation(lightDir.Norm(), math3d.Vec3{Y: 1})
	lightNode.SetRotation(q)
	intensity := float32(4.0)

	b := &scenemodel.Built{
		Lights: []*scenemodel.Light{
			{
				Object: "key",
				Node:   lightNode,
				Doc: sceneformat.LightDoc{
					Kind:      sceneformat.LightDirectional,
					Color:     lightColor,
					Intensity: &intensity,
				},
			},
		},
		Environment: scenemodel.Environment{
			Present:  true,
			SkyKind:  sceneformat.SkyColor,
			SkyColor: skyColor,
			Ambient:  render3d.AmbientLight{Color: math3d.Vec3{X: 1, Y: 1, Z: 1}, Intensity: 0.15},
			ToneMap:  render3d.ToneMapOptions{Operator: render3d.ToneMapAgX, Exposure: 1.0},
		},
	}

	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0, Z: 4}, math3d.DegToRad(40), 160.0/120.0, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	return b, cam
}

func TestLookdevBallsDeterministicAndLayout(t *testing.T) {
	b, cam := buildLookdevTestScene("#ffffff", math3d.Vec3{X: -1, Y: -1, Z: -1}, math3d.Vec3{X: 0.2, Y: 0.4, Z: 0.8})

	makeCanvas := func() *image.RGBA {
		im := image.NewRGBA(image.Rect(0, 0, 160, 120))
		for i := 0; i < len(im.Pix); i += 4 {
			im.Pix[i+0], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = 24, 28, 32, 255
		}
		return im
	}

	img1 := makeCanvas()
	img2 := makeCanvas()
	opts := renderlookdev.LookdevBallsOptions{Look: rendercore.LookNone}
	DrawLookdevBalls(img1, b, cam, opts)
	DrawLookdevBalls(img2, b, cam, opts)

	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatal("DrawLookdevBalls is not deterministic")
	}

	// Top-left corner must remain untouched.
	tl := img1.RGBAAt(2, 2)
	if tl != (color.RGBA{R: 24, G: 28, B: 32, A: 255}) {
		t.Errorf("top-left pixel modified: got %v, want {24 28 32 255}", tl)
	}

	// Bottom-right panel must contain modified pixels.
	layout := renderlookdev.ComputeLookdevBallsLayout(160, 120)
	if !layout.Valid {
		t.Fatal("expected valid layout for 160x120")
	}
	chromePix := img1.RGBAAt(int(layout.ChromeCX), int(layout.ChromeCY))
	mattePix := img1.RGBAAt(int(layout.MatteCX), int(layout.MatteCY))
	if chromePix == (color.RGBA{R: 24, G: 28, B: 32, A: 255}) {
		t.Errorf("chrome sphere center was not drawn")
	}
	if mattePix == (color.RGBA{R: 24, G: 28, B: 32, A: 255}) {
		t.Errorf("matte sphere center was not drawn")
	}

	// RGBA64 support check (no panic and modifies bottom-right).
	im64 := image.NewRGBA64(image.Rect(0, 0, 160, 120))
	DrawLookdevBalls(im64, b, cam, opts)
	c64 := im64.RGBA64At(int(layout.ChromeCX), int(layout.ChromeCY))
	if c64.A == 0 {
		t.Errorf("expected non-zero alpha on RGBA64 chrome sphere center")
	}

	// Tiny image and nil Built must not panic.
	tiny := image.NewRGBA(image.Rect(0, 0, 16, 16))
	DrawLookdevBalls(tiny, nil, nil, opts)
}

func TestLookdevBallsLightsEnvironmentAndColorManagement(t *testing.T) {
	// Strong red key light shining from +X (traveling along -X, -Z) onto spheres, with blue sky.
	b, cam := buildLookdevTestScene("#ff2211", math3d.Vec3{X: -1, Y: 0, Z: -0.6}, math3d.Vec3{X: 0.05, Y: 0.15, Z: 0.75})
	layout := renderlookdev.ComputeLookdevBallsLayout(200, 150)
	if !layout.Valid {
		t.Fatal("expected valid layout for 200x150")
	}

	img := image.NewRGBA(image.Rect(0, 0, 200, 150))
	DrawLookdevBalls(img, b, cam, renderlookdev.LookdevBallsOptions{})

	// Chrome sphere should strongly reflect the blue sky on its unlit side.
	chromeLeft := img.RGBAAt(int(layout.ChromeCX)-layout.Radius/2, int(layout.ChromeCY))
	if chromeLeft.B <= chromeLeft.R {
		t.Errorf("chrome sphere should reflect blue sky on left side, got %v", chromeLeft)
	}

	// 18% matte grey sphere should be brighter and red-tinted on the +X (right) side facing the key light than on the -X (left) side.
	matteRight := img.RGBAAt(int(layout.MatteCX)+layout.Radius/2, int(layout.MatteCY))
	matteLeft := img.RGBAAt(int(layout.MatteCX)-layout.Radius/2, int(layout.MatteCY))
	if matteRight.R <= matteLeft.R+20 {
		t.Errorf("matte sphere right side (%v) should be noticeably redder/brighter than left side (%v)", matteRight, matteLeft)
	}

	// Color Checker strip: first chip (Red) should have R > G,B; third chip (Blue) should have B > R,G.
	sr := layout.StripRect
	chipW := sr.Dx() / len(renderlookdev.LookdevCheckerChips)
	cy := (sr.Min.Y + sr.Max.Y) / 2
	redChip := img.RGBAAt(sr.Min.X+chipW/2, cy)
	blueChip := img.RGBAAt(sr.Min.X+2*chipW+chipW/2, cy)
	if redChip.R <= redChip.G+30 || redChip.R <= redChip.B+30 {
		t.Errorf("expected red checker chip, got %v", redChip)
	}
	if blueChip.B <= blueChip.R+30 || blueChip.B <= blueChip.G+20 {
		t.Errorf("expected blue checker chip, got %v", blueChip)
	}

	// Exposure override (+2 EV) should brighten the 18% grey chip compared to 0 EV.
	nChips := len(renderlookdev.LookdevCheckerChips)
	greyX := sr.Min.X + (6*sr.Dx())/nChips + (sr.Dx()/nChips)/2 + 1
	if greyX >= sr.Max.X {
		greyX = sr.Max.X - 1
	}
	grey0 := img.RGBAAt(greyX, cy)

	imgBright := image.NewRGBA(image.Rect(0, 0, 200, 150))
	tmBright := b.Environment.ToneMap
	tmBright.Exposure = render3d.ExposureFromEV(2.0)
	DrawLookdevBalls(imgBright, b, cam, renderlookdev.LookdevBallsOptions{ToneMap: &tmBright})
	greyPlus2 := imgBright.RGBAAt(greyX, cy)
	if greyPlus2.R <= grey0.R+25 {
		t.Errorf("expected +2 EV exposure to brighten 18%% grey chip: 0EV=%v, +2EV=%v", grey0, greyPlus2)
	}

	// FalseColor mode should map 18% grey at 0 EV to mid-grey (~128).
	imgFC := image.NewRGBA(image.Rect(0, 0, 200, 150))
	DrawLookdevBalls(imgFC, b, cam, renderlookdev.LookdevBallsOptions{FalseColor: true})
	greyFC := imgFC.RGBAAt(greyX, cy)
	if greyFC.R < 110 || greyFC.R > 145 || greyFC.G < 110 || greyFC.G > 145 || greyFC.B < 110 || greyFC.B > 145 {
		t.Errorf("expected FalseColor 18%% grey chip near neutral mid-grey, got %v", greyFC)
	}
}
