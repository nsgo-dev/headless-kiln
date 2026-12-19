package renderanime

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestGlassScene(t *testing.T) {
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := renderlookdev.FastPreviewOptions{W: 125, H: 125, Shading: rendercore.ShadingLit, Workers: 1, Cavity: &off}
	panel := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	panel.Material.AlphaMode = render3d.AlphaOpaque
	panel.Material.Transmission = 1
	panel.Material.IOR = 2
	red := math3d.Vec4{X: 1, W: 1}
	mirrorTarget := glassPanel(5, 5, red)
	mirrorTarget.Material.AlphaMode = render3d.AlphaOpaque
	draw := glassSceneRenderer(t, cam, &opts)
	if c := draw(panel, mirrorTarget).RGBAAt(62, 62); int(c.R) <= int(c.G)+8 {
		t.Errorf("missed reflection behind camera: %v", c)
	}
	opts.Shading = rendercore.ShadingAnime
	if c := draw(panel, mirrorTarget).RGBAAt(62, 62); int(c.R) <= int(c.G)+8 {
		t.Errorf("missing anime reflection: %v", c)
	}
	opts.Shading = rendercore.ShadingLit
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

func TestGlassBounces(t *testing.T) {
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := renderlookdev.FastPreviewOptions{W: 125, H: 125, Shading: rendercore.ShadingLit, Workers: 1, Cavity: &off}
	panel := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	panel.Material.AlphaMode = render3d.AlphaOpaque
	panel.Material.Transmission = 1
	draw := glassSceneRenderer(t, cam, &opts)
	// The first pane reflects toward +Z. The tilted pane behind the camera turns that ray toward +X.
	panel.Material.IOR = 4
	turn := glassPanel(5, 7, panel.Material.BaseColor)
	turn.Material = panel.Material
	target := glassPanel(0, 0, math3d.Vec4{X: 1, W: 1})
	target.Material.AlphaMode = render3d.AlphaOpaque
	for i, p := range target.Mesh.Positions {
		target.Mesh.Positions[i] = math3d.Vec3{X: 2, Y: p.Y, Z: 6 + p.X}
	}
	black := target
	black.Material.BaseColor.X = 0
	if draw(panel, target).RGBAAt(62, 62) != draw(panel, black).RGBAAt(62, 62) {
		t.Fatal("side panel visible without the turning pane")
	}
	img := draw(panel, target, turn)
	control := draw(panel, black, turn).RGBAAt(62, 62)
	c := img.RGBAAt(62, 62)
	// The two Schlick factors multiply in linear light. Subtract a black target to isolate the red contribution.
	normal := math3d.Vec3{X: -1}
	red := renderlookdev.SampleFastLit(normal, 1, 0, 0)
	dark := renderlookdev.SampleFastLit(normal, 0, 0, 0)
	want := .36 * (.36 + .64*math.Pow(1-math.Sqrt(.5), 5)) * (renderlookdev.PreviewLinear[red.R] - renderlookdev.PreviewLinear[dark.R])
	if got := renderlookdev.PreviewLinear[c.R] - renderlookdev.PreviewLinear[control.R]; math.Abs(got-want) > .005 || c.G != control.G || c.B != control.B {
		t.Errorf("reflected red contribution %g, want %g (red %v black %v)", got, want, c, control)
	}
	opts.Workers = 4
	if PixelHash(img) != PixelHash(draw(panel, turn, target)) {
		t.Error("reflection changed with worker or drawable order")
	}

	// A parallel second pane returns the reflection to the first. Its transmitted ray must sample the target behind it, including volume absorption.
	parallel := glassPanel(6, 6, panel.Material.BaseColor)
	parallel.Material = panel.Material
	back := glassPanel(8, 8, math3d.Vec4{Y: 1, W: 1})
	back.Material.AlphaMode = render3d.AlphaOpaque
	clear := draw(panel, parallel, back)
	opts.Workers = 1
	if PixelHash(clear) != PixelHash(draw(panel, back, parallel)) {
		t.Fatal("facing mirrors changed with worker or drawable order")
	}
	parallel.Material.Volume = scenemodel.MaterialVolume{ThicknessFactor: 1, AttenuationDistance: 1, AttenuationColor: math3d.Vec3{X: 1, Z: 1}}
	filtered := draw(panel, parallel, back).RGBAAt(62, 62)
	if bright := clear.RGBAAt(62, 62); bright.G <= filtered.G || bright.R != filtered.R || bright.B != filtered.B {
		t.Errorf("secondary absorption leaked across channels: %v vs %v", bright, filtered)
	}
}

func glassSceneRenderer(t *testing.T, cam *scene3d.Camera, opts *renderlookdev.FastPreviewOptions) func(scenemodel.Part, ...scenemodel.Part) *image.RGBA {
	return func(glass scenemodel.Part, targets ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b := makeBuiltSceneFromMesh(glass.Mesh, glass.Material)
		for _, p := range targets {
			d := makeBuiltSceneFromMesh(p.Mesh, p.Material).Drawables[0]
			d.Node.LocalBounds = p.Mesh.Bounds()
			b.Drawables = append(b.Drawables, d)
		}
		img, _, err := FastPreview(b, cam, *opts)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
}

func TestGlassDeepTransmission(t *testing.T) {
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 30)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := renderlookdev.FastPreviewOptions{W: 41, H: 41, Shading: rendercore.ShadingLit, Workers: 1, Cavity: &off}
	draw := glassSceneRenderer(t, cam, &opts)
	front := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	front.Material.AlphaMode = render3d.AlphaOpaque
	front.Material.Transmission = 1
	front.Material.IOR = 3
	target := glassPanel(15, 15, math3d.Vec4{Y: 1, W: 1})
	target.Material.AlphaMode = render3d.AlphaOpaque
	reference := draw(front, target)
	invisible := []scenemodel.Part{target}
	tex := &scenemodel.Texture{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	for i := range renderlookdev.GlassVisitBudget + 2 {
		z := float32(5) + float32(i)*.2
		sheet := glassPanel(z, z, front.Material.BaseColor)
		sheet.Material = front.Material
		sheet.Material.AlphaMode = render3d.AlphaBlend
		sheet.Material.BaseColorTexture = tex
		invisible = append(invisible, sheet)
	}
	if PixelHash(draw(front, invisible...)) != PixelHash(reference) {
		t.Error("zero-alpha texels exhausted the glass budget")
	}
	layers := []scenemodel.Part{target}
	for i := range 8 {
		z := float32(i + 5)
		sheet := glassPanel(z, z, front.Material.BaseColor)
		sheet.Material = front.Material
		sheet.Material.IOR = 1
		layers = append(layers, sheet)
	}
	if PixelHash(draw(front, layers...)) != PixelHash(reference) {
		t.Error("index-matched sheets hid the reflected target")
	}
	for i := 1; i < len(layers); i++ {
		layers[i].Material.IOR = 1.5
	}
	img := draw(front, layers...)
	c := img.RGBAAt(20, 20)
	if int(c.G)-int(c.R) < 30 {
		t.Errorf("green target lost through eight panes: %v", c)
	}
	opts.Workers = 4
	if PixelHash(draw(front, layers...)) != PixelHash(img) {
		t.Error("worker-dependent transmission")
	}
}

// Count actual calls through both branches, including the straight-through remainder of blended hits.
func TestGlassVisitBudget(t *testing.T) {
	for _, alpha := range []float32{1, .5} {
		scene := &renderlookdev.GlassScene{}
		frame := renderlookdev.TransmissionFrame{Scene: scene}
		glass := &rendercore.PreviewGlass{Ior: 4, AlphaBlend: alpha < 1}
		parts := make([]renderlookdev.FpPartInfo, renderlookdev.GlassVisitBudget*2+1)
		for i := range parts {
			z := float32(i-renderlookdev.GlassVisitBudget) + .5
			p := glassPanel(z, z, math3d.Vec4{X: 1, Y: 1, Z: 1, W: alpha})
			parts[i] = renderlookdev.FpPartInfo{Glass: glass, DoubleSided: true, Alpha: alpha, Blended: true}
			scene.Add(p.Mesh.Positions, make([]renderlookdev.FpVertex, len(p.Mesh.Positions)), p.Mesh.Indices, int32(i), false)
		}
		visits := 0
		scene.Prepare(parts, math3d.Mat4Identity(), func(tri renderlookdev.FpTri, u, v float32, ray renderlookdev.SceneSample) (color.RGBA, float32) {
			visits++
			if visits > renderlookdev.GlassVisitBudget {
				t.Fatal("glass branches duplicated the remaining visits")
			}
			n := math3d.Vec3{X: tri.Nx0, Y: tri.Ny0, Z: tri.Nz0}
			return frame.Transmit(0, 0, 0, n, math3d.Vec3{X: 1, Y: 1, Z: 1}, color.RGBA{A: 255}, glass, rendercore.AnimeSurface{}, 1, -1, tri.PartIdx, &ray), alpha
		})
		scene.Sample(math3d.Vec3{}, math3d.Vec3{Z: 1}, math3d.Vec3{}, 0, -1)
		if visits != renderlookdev.GlassVisitBudget {
			t.Errorf("alpha %g used %d of %d visits", alpha, visits, renderlookdev.GlassVisitBudget)
		}
	}
}
