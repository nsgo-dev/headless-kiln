package renderanime

import (
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestGlassEnvironment(t *testing.T) {
	panel := glassPanel(0, 0, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	panel.Material.AlphaMode = render3d.AlphaOpaque
	panel.Material.Transmission = 1
	panel.Material.IOR = 1.5
	b := makeBuiltSceneFromMesh(panel.Mesh, panel.Material)
	env, err := render3d.NewHDRCubemap(2)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		env.Faces[4][i] = [3]float32{1, 0, 0}
		env.Faces[5][i] = [3]float32{0, 0, 1}
	}
	b.Environment.SkyCubemap = env
	b.Environment.ToneMap = render3d.DefaultToneMapOptions()
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 3.5}, 2.6, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := renderlookdev.FastPreviewOptions{W: 97, H: 97, Shading: rendercore.ShadingLit, Workers: 1, Cavity: &off}
	draw := func(parts ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b.Drawables[0].Parts = parts
		out, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	clear := draw(panel)
	sky := clear.RGBAAt(0, 0)
	got := clear.RGBAAt(48, 48)
	if sky.B == 0 || got.G != 0 || math.Abs(renderlookdev.PreviewLinear[got.R]/renderlookdev.PreviewLinear[sky.B]-.04) > .005 || math.Abs(renderlookdev.PreviewLinear[got.B]/renderlookdev.PreviewLinear[sky.B]-.96) > .012 {
		t.Errorf("glass %v over %v, want 4%% red reflection and 96%% blue transmission", got, sky)
	}
	back := glassPanel(-1, -1, math3d.Vec4{Y: 1, W: 1})
	back.Material.AlphaMode = render3d.AlphaOpaque
	if c := draw(panel, back).RGBAAt(48, 48); c.G < c.B || c.B > 15 {
		t.Errorf("sky replaced visible geometry: %v", c)
	}
	opts.Transparent = true
	transparent := draw(panel)
	b.Environment.SkyCubemap = nil
	if PixelHash(transparent) != PixelHash(draw(panel)) || transparent.RGBAAt(0, 0).A != 0 {
		t.Error("sky leaked into transparent export")
	}
	b.Environment.SkyCubemap = env
	opts.Transparent = false
	cam = scene3d.NewOrthographicCamera(math3d.Vec3{Z: -3.5}, 2.6, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	if c := draw(panel).RGBAAt(48, 48); c.R != got.B || c.B != got.R || c.G != 0 {
		t.Errorf("rotated view %v did not reverse %v", c, got)
	}
	env.Mips = append(env.Mips, [6][][3]float32{})
	for i := range 6 {
		env.Mips[0][i] = [][3]float32{{0, 1, 0}}
	}
	panel.Material.Roughness = 1
	if c := draw(panel).RGBAAt(48, 48); c.G != sky.B || c.R != 0 || c.B != 0 {
		t.Errorf("rough glass ignored cubemap mip: %v", c)
	}
}

func TestGlassOffscreenSky(t *testing.T) {
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	f := renderlookdev.NewTransmissionFrame(cam, 125, 125)
	f.Background = image.NewRGBA(image.Rect(0, 0, 125, 125))
	env, err := render3d.NewHDRCubemap(2)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		env.Faces[1][i] = [3]float32{1, 0, 0}
		env.Faces[5][i] = [3]float32{0, 0, 1}
	}
	f.Environment = &scenemodel.Environment{SkyCubemap: env, ToneMap: render3d.DefaultToneMapOptions()}
	f.ToWorld = cam.ViewMatrix().Transpose()
	mesh := makeTestSphereMesh(128, 64, 1)
	for i := range mesh.Positions {
		mesh.Positions[i].Z -= 4
	}
	shell := rendercore.NewGlassShell(mesh.Positions, mesh.Normals, mesh.Indices)
	if shell == nil {
		t.Fatal("missing sphere")
	}
	n := math3d.Vec3{X: .9, Z: float32(math.Sqrt(.19))}
	z := f.Proj.TransformPoint(math3d.Vec3{Z: n.Z - 4}).Z
	for _, depth := range []float32{2, f.Proj.TransformPoint(math3d.Vec3{Z: -10}).Z} {
		f.Depth[62*125+107] = depth
		hit := f.Refract(107, 62, z, n, 1.5, 1, shell)
		c := f.GlassBackground(hit, 107, 62, z, 0, 0, true)
		if !hit.Sky || c.X < .5 || c.Y != 0 || c.Z != 0 {
			t.Fatalf("depth %g: outgoing %v should sample -X, got %v", depth, hit.Outgoing, c)
		}
	}
	// The same ray through a parallel slab leaves in the original direction.
	f.Depth[62*125+107] = 2
	slab := f.Refract(107, 62, z, n, 1.5, 1, nil)
	if c := f.GlassBackground(slab, 107, 62, z, 0, 0, false); c.Z < .5 || c.X != 0 {
		t.Fatalf("slab sampled the interior direction: %v", c)
	}
	seam := math3d.Vec3{X: -.95, Z: -1}
	if soft, sharp := f.SkyLight(seam, 1), f.SkyLight(seam, 0); soft.X <= sharp.X || soft.Z >= sharp.Z {
		t.Errorf("unfiltered sky roughness: %v vs %v", soft, sharp)
	}
	// A prefiltered sky is independent of the visible background resolution.
	pre, err := render3d.NewHDRCubemap(2)
	if err != nil {
		t.Fatal(err)
	}
	pre.Mips = append(pre.Mips, [6][][3]float32{})
	for i := range 6 {
		pre.Mips[0][i] = [][3]float32{{0, 1, 0}}
	}
	f.Environment.IBLPrefilter = pre
	if c := f.SkyLight(slab.Outgoing, 1); c.Y < .5 || c.Z != 0 {
		t.Fatalf("prefiltered sky %v", c)
	}
}
