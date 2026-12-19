package render

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
)

func TestGlassSpherePath(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	bg := glassPanel(-1.4, -1.4, white)
	bg.Material.AlphaMode = render3d.AlphaOpaque
	mask := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	mask.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	glass := scenemodel.Part{Mesh: makeTestSphereMesh(64, 32, 1), Material: scenemodel.Material{BaseColor: white, Transmission: 1, IOR: 1, ThicknessTexture: &scenemodel.Texture{Image: mask}, Volume: scenemodel.MaterialVolume{ThicknessFactor: .25, AttenuationDistance: 1, AttenuationColor: math3d.Vec3{X: .5, Y: 1, Z: 1}}}}
	b := makeBuiltSceneFromMesh(bg.Mesh, bg.Material)
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	off := false
	opts := FastPreviewOptions{W: 125, H: 125, Shading: ShadingLit, Workers: 1, Cavity: &off}
	draw := func(parts ...scenemodel.Part) *image.RGBA {
		t.Helper()
		b.Drawables[0].Parts = parts
		img, _, err := FastPreview(b, cam, opts)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	blank := draw(bg)
	got := draw(bg, glass)
	for _, x := range []int{62, 87, 102} {
		radius := float64(x-62) / 50
		chord := 2 * math.Sqrt(1-radius*radius)
		r := previewLinear[got.RGBAAt(x, 62).R] / previewLinear[blank.RGBAAt(x, 62).R]
		if math.Abs(r-math.Pow(.5, chord)) > .025 {
			t.Errorf("x=%d: red transmittance %g, want %g for chord %g", x, r, math.Pow(.5, chord), chord)
		}
	}
	glass.Material.DoubleSided = true
	opts.Workers = 4
	if PixelHash(draw(glass, bg)) != PixelHash(got) {
		t.Error("double-sided glass shaded the exit twice")
	}
	b.Drawables[0].Node.SetScale(math3d.Vec3{X: -1, Y: 1, Z: .5})
	scaled := draw(glass, bg)
	if r := previewLinear[scaled.RGBAAt(62, 62).R] / previewLinear[blank.RGBAAt(62, 62).R]; math.Abs(r-.5) > .015 {
		t.Errorf("mirrored half-depth red transmittance %g, want 0.5", r)
	}
	glass.Material.IOR = 1.5
	opts.Shading = ShadingAnime
	full := draw(glass, bg)
	opts.Region = image.Rect(48, 33, 104, 95)
	crop := draw(bg, glass)
	for y := range crop.Rect.Dy() {
		for x := range crop.Rect.Dx() {
			if crop.RGBAAt(x, y) != full.RGBAAt(x+48, y+33) {
				t.Fatalf("glass crop mismatch at %d,%d", x, y)
			}
		}
	}
}

func TestGlassCurvedExit(t *testing.T) {
	mesh := makeTestSphereMesh(128, 64, 1)
	for i := range mesh.Positions {
		mesh.Positions[i].Z -= 4
	}
	shell := newGlassShell(mesh.Positions, mesh.Normals, mesh.Indices)
	if shell == nil {
		t.Fatal("closed sphere with a UV seam was rejected")
	}
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.5, 1, .1, 20)
	f := newTransmissionFrame(cam, 125, 125)
	f.background = image.NewRGBA(image.Rect(0, 0, 125, 125))
	z := f.proj.TransformPoint(math3d.Vec3{Z: -4 + float32(math.Sqrt(.75))}).Z
	for i := range f.depth {
		f.depth[i] = f.proj.TransformPoint(math3d.Vec3{Z: -6}).Z
	}
	// The original pixel looks at a closer stripe that the deflected ray misses.
	f.depth[62*125+87] = f.proj.TransformPoint(math3d.Vec3{Z: -5.8}).Z
	hit := f.refract(87, 62, z, math3d.Vec3{X: .5, Z: float32(math.Sqrt(.75))}, 1.5, .25, shell)
	u, v, path := hit.u, hit.v, hit.path
	// Entry at 30 degrees. The two interfaces of a sphere deflect the ray by twice the difference in angles.
	angle := math.Pi/6 - math.Asin(1./3)
	chord := 2 * math.Sqrt(8./9)
	exitX := .5 - chord*math.Sin(angle)
	exitZ := math.Sqrt(.75) - chord*math.Cos(angle)
	want := 62 + 50*(exitX-(exitZ+2)*math.Tan(2*angle))
	if math.Abs(float64(path)-chord) > .002 || math.Abs(float64(u)-want) > .12 || math.Abs(float64(v)-62) > .02 {
		t.Fatalf("sample (%g,%g), path %g, want (%g,62), %g", u, v, path, want, chord)
	}
}

func TestGlassInternalReflection(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	var points []math3d.Vec3
	for _, tri := range box.Triangles() {
		for _, v := range tri {
			points = append(points, glassVec(v).Add(math3d.Vec3{Z: -4}))
		}
	}
	if newGlassShell(points[3:], nil, nil) != nil {
		t.Fatal("open mesh accepted as a solid")
	}
	s := newGlassShell(points, nil, nil)
	if s == nil {
		t.Fatal("triangle soup rejected")
	}
	// Reflect off +Z above the critical angle, then leave through +X.
	p, d, path, ok := s.trace(math3d.Vec3{Z: -3.2}, math3d.Vec3{X: .8, Z: .6}, 1.5)
	if !ok || math.Abs(float64(path)-1.25) > 1e-5 || math.Abs(float64(p.Z)+3.55) > 1e-5 || math.Abs(float64(d.Z)+.9) > 1e-5 || d.X <= 0 {
		t.Fatalf("point %v direction %v path %g", p, d, path)
	}
	_, d, _, ok = s.trace(math3d.Vec3{Z: -4, X: .05, Y: .15}, math3d.Vec3{X: 1, Y: 1, Z: 1}, 1.5)
	if !ok || d.LenSq() != 0 {
		t.Fatalf("bounce limit leaked %v", d)
	}
	_, d, _, ok = s.trace(math3d.Vec3{Z: -4}, math3d.Vec3{X: 1, Y: 1, Z: 1}, 1.5)
	if !ok || d.LenSq() != 0 {
		t.Fatalf("trapped ray leaked: %v", d)
	}
}

func BenchmarkGlassExitRay(b *testing.B) {
	mesh := makeTestSphereMesh(64, 32, 1)
	for i := range mesh.Positions {
		mesh.Positions[i].Z -= 4
	}
	shell := newGlassShell(mesh.Positions, mesh.Normals, mesh.Indices)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, _, ok := shell.trace(math3d.Vec3{Z: -3}, math3d.Vec3{X: .15, Y: .05, Z: -1}, 1.5); !ok {
			b.Fatal("no exit")
		}
	}
}
