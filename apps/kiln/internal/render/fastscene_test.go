package render

import (
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestGlassScene(t *testing.T) {
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := FastPreviewOptions{W: 125, H: 125, Shading: ShadingLit, Workers: 1, Cavity: &off}
	panel := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	panel.Material.AlphaMode = render3d.AlphaOpaque
	panel.Material.Transmission = 1
	panel.Material.IOR = 2
	red := math3d.Vec4{X: 1, W: 1}
	mirrorTarget := glassPanel(5, 5, red)
	mirrorTarget.Material.AlphaMode = render3d.AlphaOpaque
	draw := func(glass scenemodel.Part, targets ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b := makeBuiltSceneFromMesh(glass.Mesh, glass.Material)
		for _, p := range targets {
			d := makeBuiltSceneFromMesh(p.Mesh, p.Material).Drawables[0]
			d.Node.LocalBounds = p.Mesh.Bounds()
			b.Drawables = append(b.Drawables, d)
		}
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	if c := draw(panel, mirrorTarget).RGBAAt(62, 62); int(c.R) <= int(c.G)+8 {
		t.Errorf("missed reflection behind camera: %v", c)
	}
	opts.Shading = ShadingAnime
	if c := draw(panel, mirrorTarget).RGBAAt(62, 62); int(c.R) <= int(c.G)+8 {
		t.Errorf("missing anime reflection: %v", c)
	}
	opts.Shading = ShadingLit
	mask := glassPanel(4.5, 4.5, math3d.Vec4{Y: 1, W: 1})
	mask.Material.AlphaMode = render3d.AlphaMask
	mask.Material.AlphaCutoff = .5
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	for i := 4; i < 8; i++ {
		tex.Pix[i] = 255
	}
	mask.Material.BaseColorTexture = &scenemodel.Texture{Image: tex}
	mask.Mesh.UVs[1].X, mask.Mesh.UVs[2].X = 1, 1
	cut := draw(panel, mask, mirrorTarget)
	if l, r := cut.RGBAAt(37, 62), cut.RGBAAt(87, 62); l.R <= l.G || r.G <= r.R {
		t.Errorf("cutout reflection left %v right %v", l, r)
	}
	panel.Material.Roughness = .9
	soft := draw(panel, mask, mirrorTarget)
	if c, sharp := soft.RGBAAt(60, 62), cut.RGBAAt(60, 62); c.G <= sharp.G || c.R >= sharp.R {
		t.Errorf("rough glass retained a sharp cutout: %v vs %v", c, sharp)
	}
	panel.Material.Roughness = 0
	mask.Material.DoubleSided = false
	if PixelHash(draw(panel, mirrorTarget, mask)) != PixelHash(draw(panel, mirrorTarget)) {
		t.Error("single-sided back face blocked reflection")
	}
	mask.Material.DoubleSided = true
	mask.Material.BaseColorTexture = nil
	mask.Material.AlphaMode = render3d.AlphaBlend
	mask.Material.BaseColor.W = .5
	if c := draw(panel, mirrorTarget, mask).RGBAAt(62, 62); c.R <= c.B || c.G <= c.B {
		t.Errorf("missing blend layer: %v", c)
	}
	panel.Mesh = makeTestSphereMesh(64, 32, 1)
	panel.Material.IOR = 1.5
	panel.Material.Volume = scenemodel.MaterialVolume{ThicknessFactor: .25, AttenuationDistance: float32(math.Inf(1)), AttenuationColor: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	side := glassPanel(-3, -3, red)
	side.Material.AlphaMode = render3d.AlphaOpaque
	for i, p := range side.Mesh.Positions {
		side.Mesh.Positions[i].X = 4*p.X - 5.5
	}
	img := draw(panel, side)
	if c := img.RGBAAt(107, 62); int(c.R) <= int(c.G)+40 {
		t.Errorf("missed offscreen refraction: %v", c)
	}
	opts.Workers = 4
	if PixelHash(img) != PixelHash(draw(panel, side)) {
		t.Error("worker-dependent scene rays")
	}
}
