package render

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"image"
	"image/color"
	"testing"
)

func TestFastPreviewTransmission(t *testing.T) {
	pane := glassPanel(.1, .65, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	pane.Material.AlphaMode = render3d.AlphaOpaque
	pane.Material.Transmission = 1
	pane.Material.IOR = 1
	mat := &pane.Material
	bg := glassPanel(-.8, -.8, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	bg.Material.AlphaMode = render3d.AlphaOpaque
	stripe := image.NewNRGBA(image.Rect(0, 0, 16, 1))
	for x := range 16 {
		if x%2 == 0 {
			stripe.SetNRGBA(x, 0, color.NRGBA{R: 255, A: 255})
		} else {
			stripe.SetNRGBA(x, 0, color.NRGBA{B: 255, A: 255})
		}
	}
	bg.Material.BaseColorTexture = &scenemodel.Texture{Image: stripe}
	bg.Mesh.UVs[1].X = 1
	bg.Mesh.UVs[2].X = 1
	b := makeBuiltSceneFromMesh(pane.Mesh, *mat)
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3.5}, 2.6, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := FastPreviewOptions{W: 128, H: 128, Shading: ShadingLit, Workers: 1, Cavity: &off}
	draw := func(parts ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b.Drawables[0].Parts = parts
		out, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	background := draw(bg)
	clear := draw(pane, bg)
	if clear.RGBAAt(64, 64) != background.RGBAAt(64, 64) {
		t.Errorf("unit IOR changed background: %v vs %v", clear.RGBAAt(64, 64), background.RGBAAt(64, 64))
	}
	mat.IOR = 1.5
	glass := draw(bg, pane)
	if PixelHash(glass) == PixelHash(clear) {
		t.Error("ignored IOR")
	}
	opts.Workers = 4
	if PixelHash(draw(pane, bg)) != PixelHash(glass) {
		t.Error("worker or submission dependent glass")
	}
	mat.Roughness = 1
	frosted := draw(pane, bg)
	if PixelHash(frosted) == PixelHash(glass) {
		t.Error("roughness did not blur transmission")
	}
	mat.Roughness = 0
	mat.Transmission = 0
	solid := draw(pane, bg)
	mat.Transmission = 1
	mat.Metallic = 1
	if PixelHash(solid) != PixelHash(draw(pane, bg)) {
		t.Error("metal transmitted light")
	}
	pane.Mesh.UVs[1].X, pane.Mesh.UVs[2].X = 1, 1
	packed := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	packed.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	packed.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	packed.SetNRGBA(2, 0, color.NRGBA{B: 255, A: 255})
	mat.MetallicRoughnessTexture = &scenemodel.Texture{Image: packed}
	mat.RoughnessTexture = mat.MetallicRoughnessTexture
	mat.Roughness = 1
	mixed := draw(pane, bg)
	for i, want := range []*image.RGBA{glass, frosted, solid} {
		x := 31 + 33*i
		if got := mixed.RGBAAt(x, 64); got != want.RGBAAt(x, 64) {
			t.Errorf("packed zone %d: %v, want %v", i, got, want.RGBAAt(x, 64))
		}
	}
	mat.MetallicRoughnessTexture = nil
	mat.Metallic = 0
	rough := draw(pane, bg)
	if rough.RGBAAt(31, 64) != frosted.RGBAAt(31, 64) || rough.RGBAAt(64, 64) != glass.RGBAAt(64, 64) {
		t.Error("standalone roughness must use red")
	}
	mat.RoughnessTexture = nil
	mat.Roughness = 0
	mask := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mask.SetNRGBA(0, 0, color.NRGBA{G: 255, A: 255})
	mat.TransmissionTexture = &scenemodel.Texture{Image: mask}
	if PixelHash(solid) != PixelHash(draw(pane, bg)) {
		t.Error("transmission ignored zero red channel")
	}
	mask.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	if PixelHash(glass) != PixelHash(draw(pane, bg)) {
		t.Error("transmission ignored red channel")
	}
	opts.Shading = ShadingAnime
	mat.Transmission = 0
	plain := draw(pane, bg)
	mat.Metallic, mat.Roughness = 1, 1
	mat.MetallicRoughnessTexture = &scenemodel.Texture{Image: mask}
	if PixelHash(plain) != PixelHash(draw(pane, bg)) {
		t.Error("anime ignored packed metal and roughness factors")
	}
	mat.MetallicRoughnessTexture = &scenemodel.Texture{Image: packed}
	mat.Transmission = 1
	full := draw(pane, bg)
	opts.Region = image.Rect(45, 36, 92, 81)
	crop := draw(bg, pane)
	for y := range crop.Rect.Dy() {
		for x := range crop.Rect.Dx() {
			if full.RGBAAt(x+45, y+36) != crop.RGBAAt(x, y) {
				t.Fatalf("cropped refraction changed at %d,%d", x, y)
			}
		}
	}
}

func TestTransmissionDeflection(t *testing.T) {
	const size = 128
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3}, 4, 1, .1, 20)
	f := newTransmissionFrame(cam, size, size)
	f.background = image.NewRGBA(image.Rect(0, 0, size, size))
	z := f.proj.TransformPoint(math3d.Vec3{Z: -3}).Z
	bg := f.proj.TransformPoint(math3d.Vec3{Z: -4}).Z
	idx := 64*size + 64
	f.depth[idx] = bg
	normal := math3d.Vec3{X: .5, Z: .8660254}
	u, v, _ := f.refract(64, 64, z, normal, 1.5)
	// A 30 degree incidence angle in air bends to asin(1/3) in glass. At one metre this moves the sample 0.186 metres left.
	if u < 57.95 || u > 58.1 || v != 64 {
		t.Fatalf("unexpected refraction %g,%g", u, v)
	}
	f.depth[idx] = 2
	if u, v, _ := f.refract(64, 64, z, normal, 1.5); u != 64 || v != 64 {
		t.Fatal("invented depth for sky")
	}
	f.background.SetRGBA(64, 64, color.RGBA{B: 255, A: 255})
	f.background.SetRGBA(58, 64, color.RGBA{R: 255, A: 255})
	f.depth[idx-6] = z - .01
	if c := f.sample(58, 64, z, 64, 64, 0); c.Z != 1 || c.X != 0 {
		t.Fatalf("foreground leaked through glass: %v", c)
	}
}

func TestTransmissionCutoutAndAlpha(t *testing.T) {
	pane := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: .25})
	pane.Material.Transmission = .75
	b := makeBuiltSceneFromMesh(pane.Mesh, pane.Material)
	mat := &b.Drawables[0].Parts[0].Material
	draw := func() (*image.RGBA, error) {
		out, _, err := FastPreview(b, makeTestCamera(false, 1), FastPreviewOptions{W: 96, H: 96, Shading: ShadingLit, Transparent: true})
		return out, err
	}
	out, err := draw()
	if err != nil {
		t.Fatal(err)
	}
	if c := out.RGBAAt(48, 48); c.A != 64 || c.R > 64 || c.B > 64 || c.G > 64 {
		t.Fatalf("lost alpha coverage %v", c)
	}
	mat.AlphaMode = render3d.AlphaMask
	mat.AlphaCutoff = .5
	if _, err := draw(); err != ErrEmptyRender {
		t.Fatalf("glass filled cutout: %v", err)
	}
	mat.AlphaCutoff = .2
	out, err = draw()
	if err != nil || out.RGBAAt(48, 48).A != 255 {
		t.Fatalf("mask did not keep full coverage: %v", err)
	}
}
