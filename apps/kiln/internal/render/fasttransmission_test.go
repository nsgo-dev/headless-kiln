package render

import (
	"bytes"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"image"
	"image/color"
	"math"
	"testing"
	"testing/fstest"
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
	first := f.refract(64, 64, z, normal, 1.5, -1, nil)
	u, v := first.u, first.v
	// A 30 degree incidence angle in air bends to asin(1/3) in glass. At one metre this moves the sample 0.186 metres left.
	if u < 57.95 || u > 58.1 || v != 64 {
		t.Fatalf("unexpected refraction %g,%g", u, v)
	}
	// The ray crosses a 0.2 m slab at cos(theta_t)=sqrt(8/9), then resumes its original direction.
	slab := f.refract(64, 64, z, normal, 1.5, .2, nil)
	u, v, path := slab.u, slab.v, slab.path
	if math.Abs(float64(path)-.2/math.Sqrt(8./9)) > 1e-5 || math.Abs(float64(u)-62.758) > 0.02 || v != 64 {
		t.Fatalf("slab sample %g,%g over %g m", u, v, path)
	}
	if hit := f.refract(64, 64, z, normal, 1.5, 0, nil); hit.u != 64 || hit.path != 0 {
		t.Fatal("zero thickness displaced the ray")
	}
	f.depth[idx] = 2
	if hit := f.refract(64, 64, z, normal, 1.5, -1, nil); hit.u != 64 || hit.v != 64 {
		t.Fatal("invented depth for sky")
	}
	f.background.SetRGBA(64, 64, color.RGBA{B: 255, A: 255})
	f.background.SetRGBA(58, 64, color.RGBA{R: 255, A: 255})
	f.depth[idx-6] = z - .01
	if c := f.sample(58, 64, z, 64, 64, 0, -1); c.Z != 1 || c.X != 0 {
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

func TestTransmissionLayerStack(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	pane := func(z float32) scenemodel.Part {
		p := glassPanel(z, z, white)
		p.Material.AlphaMode = render3d.AlphaOpaque
		p.Material.Transmission = 1
		p.Material.IOR = 1
		return p
	}
	bg := glassPanel(-1, -1, math3d.Vec4{X: 1, W: 1})
	bg.Material.AlphaMode = render3d.AlphaOpaque
	rear := glassPanel(-.6, -.6, math3d.Vec4{Z: 1, W: .55})
	middle := pane(-.3)
	middle.Material.BaseColor.X = .42
	front := pane(.4)
	veil := glassPanel(.6, .6, math3d.Vec4{Y: 1, W: .2})
	b := makeBuiltSceneFromMesh(bg.Mesh, bg.Material)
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
	equal := func(label string, a, b *image.RGBA) {
		t.Helper()
		if PixelHash(a) != PixelHash(b) {
			t.Errorf("%s: center %v want %v", label, a.RGBAAt(64, 64), b.RGBAAt(64, 64))
		}
	}
	equal("rear alpha", draw(bg, rear, front), draw(bg, rear))
	ref := draw(bg, rear, middle, veil)
	equal("tinted pane", draw(bg, rear, middle, front, veil), ref)
	if ref.RGBAAt(64, 64).B == 0 || ref.RGBAAt(64, 64).R >= draw(bg, rear, veil).RGBAAt(64, 64).R {
		t.Error("lost tint or background")
	}
	opts.Workers = 5
	equal("reverse order", draw(veil, front, middle, rear, bg), ref)
	front.Material.IOR = 1.5
	front.Mesh.Positions[1].Z += .16
	front.Mesh.Positions[2].Z += .16
	rear.Material.BaseColor.W = 1
	stripes := image.NewNRGBA(image.Rect(0, 0, 16, 1))
	for i := range 16 {
		stripes.SetNRGBA(i, 0, color.NRGBA{B: uint8(255 * (i % 2)), A: 255})
	}
	rear.Material.BaseColor = white
	rear.Material.BaseColor.X, rear.Material.BaseColor.Y = 0, 0
	rear.Material.BaseColorTexture = &scenemodel.Texture{Image: stripes}
	rear.Mesh.UVs[1].X, rear.Mesh.UVs[2].X = 1, 1
	opaque := rear
	opaque.Material.AlphaMode = render3d.AlphaOpaque
	full := draw(bg, rear, front)
	equal("displaced alpha", full, draw(bg, opaque, front))
	opts.Workers = 1
	equal("cross tile", draw(front, rear, bg), full)
	opts.Region = image.Rect(32, 43, 85, 91)
	cropped := draw(front, bg, rear)
	for y := range cropped.Rect.Dy() {
		for x := range cropped.Rect.Dx() {
			if cropped.RGBAAt(x, y) != full.RGBAAt(x+32, y+43) {
				t.Fatalf("crop mismatch at %d,%d", x, y)
			}
		}
	}
	opts.Region = image.Rectangle{}
	back := pane(-.3)
	back.Material.BaseColor.X = .6
	top := pane(.4)
	top.Material = back.Material
	joined := pane(.4)
	joined.Material = back.Material
	joined.Mesh.Positions = append(joined.Mesh.Positions, back.Mesh.Positions...)
	joined.Mesh.UVs = append(joined.Mesh.UVs, back.Mesh.UVs...)
	for _, idx := range back.Mesh.Indices {
		joined.Mesh.Indices = append(joined.Mesh.Indices, idx+4)
	}
	equal("two interfaces in one part", draw(joined, bg), draw(top, back, bg))
	joined.Material.IOR = 1.5
	joined.Material.Roughness = .5
	top.Material, back.Material = joined.Material, joined.Material
	for _, idx := range []int{1, 2} {
		joined.Mesh.Positions[idx].Z += .22
		top.Mesh.Positions[idx].Z += .22
	}
	a, both := draw(joined, bg), draw(top, back, bg)
	for y := 24; y < 104; y++ {
		for x := 24; x < 104; x++ {
			if a.RGBAAt(x, y) != both.RGBAAt(x, y) {
				t.Fatalf("tilted joined pane differs at %d,%d: %v vs %v", x, y, a.RGBAAt(x, y), both.RGBAAt(x, y))
			}
		}
	}
}

func TestTransmissionVolume(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	bg := glassPanel(-.8, -.8, white)
	bg.Material.AlphaMode = render3d.AlphaOpaque
	panel := glassPanel(0, 0, white)
	panel.Material.AlphaMode = render3d.AlphaOpaque
	panel.Material.Transmission = 1
	panel.Material.IOR = 1
	v := &panel.Material.Volume
	*v = scenemodel.MaterialVolume{ThicknessFactor: .4, AttenuationDistance: .4, AttenuationColor: math3d.Vec3{X: .25, Y: .64, Z: 1}}
	b := makeBuiltSceneFromMesh(bg.Mesh, bg.Material)
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3.5}, 2.6, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := FastPreviewOptions{W: 96, H: 96, Shading: ShadingLit, Workers: 4, Cavity: &off}
	draw := func(parts ...scenemodel.Part) color.RGBA {
		t.Helper()
		b.Drawables[0].Parts = parts
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return img.RGBAAt(48, 48)
	}
	check := func(label string, distance float64) {
		t.Helper()
		blank := draw(bg)
		got := draw(bg, panel)
		r, g := previewLinear[got.R]/previewLinear[blank.R], previewLinear[got.G]/previewLinear[blank.G]
		if math.Abs(r-math.Pow(.25, distance)) > .012 || math.Abs(g-math.Pow(.64, distance)) > .012 || got.B != blank.B {
			t.Errorf("%s: got %v over %v at %g attenuation lengths", label, got, blank, distance)
		}
	}
	check("unit", 1)
	node := b.Drawables[0].Node
	node.SetScale(math3d.Vec3{X: 1, Y: 1, Z: 2})
	check("scaled", 2)
	node.SetScale(math3d.Vec3{X: 2, Y: 1, Z: 1})
	check("tangent scale", 1)
	mask := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mask.SetNRGBA(0, 0, color.NRGBA{G: 128, A: 255})
	panel.Material.ThicknessTexture = &scenemodel.Texture{Image: mask}
	check("green channel", 128./255)
	// Round-trip the mapped pane through an actual GLB before sampling it again.
	model := makeBuiltSceneFromMesh(panel.Mesh, panel.Material)
	var data bytes.Buffer
	if err := scenemodel.ExportGLB(model, &data, scenemodel.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "pane", Model: "pane.glb"}}}}}
	loaded, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(fstest.MapFS{"pane.glb": {Data: data.Bytes()}}))
	if err != nil {
		t.Fatal(err)
	}
	restored := loaded.Drawables[0].Parts[0]
	if got, want := draw(bg, restored), draw(bg, panel); got != want {
		t.Fatalf("GLB changed attenuation: %v want %v", got, want)
	}
	mask.SetNRGBA(0, 0, color.NRGBA{R: 255, B: 255, A: 255})
	check("thin", 0)
	panel.Material.ThicknessTexture = nil
	opts.Shading = ShadingAnime
	check("anime", 1)
	v.AttenuationDistance = float32(math.Inf(1))
	check("unbounded", 0)
}
