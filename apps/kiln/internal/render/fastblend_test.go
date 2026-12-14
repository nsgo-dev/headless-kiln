package render

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func glassPanel(left, right float32, c math3d.Vec4) scenemodel.Part {
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: -1, Y: -1, Z: left}, {X: 1, Y: -1, Z: right}, {X: 1, Y: 1, Z: right}, {X: -1, Y: 1, Z: left}}, Indices: []uint32{0, 1, 2, 0, 2, 3}, UVs: make([]math3d.Vec2, 4)}
	return scenemodel.Part{Mesh: m, Material: scenemodel.Material{BaseColor: c, DoubleSided: true, AlphaMode: render3d.AlphaBlend}}
}

func TestFastPreviewCrossingGlass(t *testing.T) {
	red := glassPanel(.5, -.5, math3d.Vec4{X: 1, W: .5})
	blue := glassPanel(-.5, .5, math3d.Vec4{Z: 1, W: .5})
	green := glassPanel(0, 0, math3d.Vec4{Y: 1, W: 1})
	green.Material.AlphaMode = render3d.AlphaOpaque
	b := makeBuiltSceneFromMesh(red.Mesh, red.Material)
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3.5}, 2.6, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	draw := func(workers int, parts ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b.Drawables[0].Parts = parts
		img, _, err := FastPreview(b, cam, FastPreviewOptions{W: 96, H: 96, Workers: workers, Shading: ShadingUnlit, Transparent: true})
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	a := draw(1, red, blue)
	if PixelHash(a) != PixelHash(draw(4, blue, red)) {
		t.Error("intersecting glass depends on submission or worker order")
	}
	for y := 20; y < 76; y++ {
		for x := 20; x < 76; x++ {
			c := a.RGBAAt(x, y)
			if c.A != 191 || c.R > c.A || c.B > c.A || c.G != 0 || c.R == 0 || c.B == 0 || (c.R > c.B) != (x < 48) {
				t.Fatalf("incorrect overlap or shared edge at %d,%d: %v", x, y, c)
			}
		}
	}
	masked := draw(2, blue, green, red)
	for _, x := range []int{26, 70} {
		c := masked.RGBAAt(x, 48)
		if c.A != 255 || c.G < 180 || c.G > 190 || (x < 48 && (c.R != c.G || c.B != 0)) || (x > 48 && (c.B != c.G || c.R != 0)) {
			t.Fatalf("opaque occlusion at %d: %v", x, c)
		}
	}
}

func TestFastPreviewGlassAlpha(t *testing.T) {
	p := glassPanel(0, 0, math3d.Vec4{X: 1, W: .5})
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	p.Material.BaseColorTexture = &scenemodel.Texture{Image: img}
	for range 4 {
		p.VertexColors = append(p.VertexColors, math3d.Vec4{X: 1, W: .5})
	}
	b := makeBuiltSceneFromMesh(p.Mesh, p.Material)
	b.Drawables[0].Parts[0] = p
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3.5}, 2.6, 1, .1, 20)
	opts := FastPreviewOptions{W: 64, H: 64, Transparent: true, Shading: ShadingUnlit}
	out, _, err := FastPreview(b, cam, opts)
	if err != nil {
		t.Fatal(err)
	}
	if c := out.RGBAAt(32, 32); c != (color.RGBA{R: 32, A: 32}) {
		t.Errorf("texture × vertex × factor alpha: %v", c)
	}
	img.SetNRGBA(0, 0, color.NRGBA{})
	if _, _, err = FastPreview(b, cam, opts); err != ErrEmptyRender {
		t.Errorf("invisible surface reported as drawn: %v", err)
	}
}

func TestFastPreviewDeepGlass(t *testing.T) {
	p := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: .125})
	b := makeBuiltSceneFromMesh(p.Mesh, p.Material)
	d := b.Drawables[0]
	d.Shadow = render3d.ShadowOn
	cam := makeTestCamera(true, 1)
	if target, err := newAnimeShadow(b, cam, render3d.DirectionalLight{Direction: math3d.Vec3{Z: -1}}, 2); err != nil || target != nil {
		t.Fatalf("glass cast an opaque shadow: %v", err)
	}
	for i := 1; i < 12; i++ {
		z := float32(i) * .025
		d.Parts = append(d.Parts, glassPanel(z, z, p.Material.BaseColor))
	}
	for _, mode := range []string{ShadingUnlit, ShadingLit, ShadingAnime} {
		opts := FastPreviewOptions{W: 97, H: 97, Workers: 4, Transparent: true, Shading: mode}
		a, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		if c := a.RGBAAt(48, 48); c.A != 204 {
			t.Errorf("%s twelve layers: %v", mode, c)
		}
		opts.Region = image.Rect(17, 15, 83, 77)
		crop, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		for y := range opts.Region.Dy() {
			for x := range opts.Region.Dx() {
				c := crop.RGBAAt(x, y)
				if c.R > c.A || c.G > c.A || c.B > c.A {
					t.Fatalf("%s invalid premultiplied color %v", mode, c)
				}
				if mode == ShadingAnime && c != a.RGBAAt(x+17, y+15) {
					t.Fatalf("anime crop mismatch at %d,%d", x, y)
				}
			}
		}
	}
}

func TestPreviewBlendModes(t *testing.T) {
	for _, tc := range []struct {
		mode scenemodel.MaterialBlend
		want color.RGBA
	}{
		{scenemodel.MaterialBlendNormal, color.RGBA{R: 186, B: 186, A: 255}},
		{scenemodel.MaterialBlendAdd, color.RGBA{R: 186, B: 255, A: 255}},
		{scenemodel.MaterialBlendMultiply, color.RGBA{A: 128}},
		{scenemodel.MaterialBlendScreen, color.RGBA{R: 255, B: 255, A: 255}},
	} {
		var dst fpComposite
		dst.over(color.RGBA{B: 255, A: 255}, 1, scenemodel.MaterialBlendNormal)
		dst.over(color.RGBA{R: 255, A: 255}, .5, tc.mode)
		if c := dst.rgba(); c != tc.want {
			t.Fatalf("%s: got %v want %v", tc.mode, c, tc.want)
		}
	}
}
