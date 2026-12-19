package clitests8

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneprojectbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runProject(t *testing.T, args ...string) (int, clitexpack.ProjectResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append(append([]string{"project"}, args...), "-json")...)
	var doc clitexpack.ProjectResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stderr
}

// TestProjectFromReference makes a reference with colour views from a sheet of discs and paints a ball of the discs' size from it: the reference points at the colour crops, every view registers closely, and the baked atlas takes the discs' ink; the same views given as -view images do the same.
func TestProjectFromReference(t *testing.T) {
	dir := t.TempDir()
	sheet := clitest2.WriteSheet(t, dir, color.NRGBA{R: 232, G: 228, B: 216, A: 255})
	ref := filepath.Join(dir, "ref", "ball.reference.yaml")
	if code, doc, stderr := clitest4.RunReference(t, sheet, "-height", "0.6", "-views", "front,right,top", "-o", ref); code != clicore.ExitOK || doc.Views[0].Color != "ball-front-color.png" {
		t.Fatalf("reference exit %d: %s %+v", code, stderr, doc)
	}
	data, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	if rd, ds := sceneparams.ParseReference(ref, data); len(ds) > 0 || rd.Views[1].Color != "ball-right-color.png" {
		t.Fatalf("reference %s: %v", data, ds)
	}
	ball := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nresolution: 48\ntriangles: 3000\nprimitives:\n  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.3}\n")
	ink := color.NRGBA{R: 40, G: 40, B: 50, A: 255}
	check := func(name string, doc clitexpack.ProjectResult, views int) {
		t.Helper()
		if len(doc.Views) != views || doc.Size != 128 || doc.Seen < 0.3 {
			t.Fatalf("%s: %+v", name, doc.ProjectResult)
		}
		for _, v := range doc.Views {
			if v.IoUAfter < 0.9 || v.IoUAfter < v.IoUBefore {
				t.Errorf("%s: %s IoU %v -> %v", name, v.View, v.IoUBefore, v.IoUAfter)
			}
		}
		for _, f := range []string{doc.File, doc.BaseColor, doc.Coverage} {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		img, err := clibakemaps.ReadImage(doc.BaseColor)
		if err != nil {
			t.Fatal(err)
		}
		c := color.NRGBAModel.Convert(img.At(64, 64)).(color.NRGBA)
		if !nearRGB(c, ink, 12) {
			t.Errorf("%s: the atlas is %v, want the discs' ink %v", name, c, ink)
		}
	}
	code, doc, stderr := runProject(t, ball, ref, "-size", "128", "-o", filepath.Join(dir, "out", "ball.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("project exit %d: %s", code, stderr)
	}
	check("reference", doc, 3)

	refDir := filepath.Dir(ref)
	code, doc, stderr = runProject(t, ball, "-view", "front="+filepath.Join(refDir, "ball-front-color.png"), "-view", "right="+filepath.Join(refDir, "ball-right-color.png"), "-mirror", "-size", "128", "-o", filepath.Join(dir, "out", "direct.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("project -view exit %d: %s", code, stderr)
	}
	check("-view -mirror", doc, 3)
	if doc.Views[2].View != "left" {
		t.Errorf("-mirror added %s, want left", doc.Views[2].View)
	}

	// -mirror over a reference's right view places the flipped left view at the reference's scale.
	code, doc, stderr = runProject(t, ball, ref, "-mirror", "-register", "translate", "-size", "128", "-o", filepath.Join(dir, "out", "mirror.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("project reference -mirror exit %d: %s", code, stderr)
	}
	check("reference -mirror", doc, 4)
	if l, r := doc.Views[3], doc.Views[1]; l.View != "left" || l.IoUBefore < 0.9 || l.Scale != 1 || l.Rotation != 0 {
		t.Errorf("-mirror left %+v, right %+v", l, r)
	}

	// A view without a colour image whose image is a mask has nothing to paint, an error at its image.
	noColor := filepath.Join(refDir, "bad-nocolor.reference.yaml")
	clitest1.WriteTestFile(t, noColor, strings.Replace(string(data), "    color: ball-front-color.png\n", "", 1))
	code, doc, _ = runProject(t, ball, noColor, "-size", "128", "-o", filepath.Join(dir, "out", "nocolor.glb"))
	if ds := doc.JSONResult.Diagnostics; code == clicore.ExitOK || len(ds) == 0 || ds[0].Code != diag.CodeReferenceInvalid || ds[0].Field != "views[0].image" || !strings.Contains(ds[0].Message, "one flat colour") {
		t.Errorf("a mask without a colour image: exit %d, %+v", code, ds)
	}

	// A colour image that cannot be read, or is not the size of the view's rectangle, is an error at its field.
	small := filepath.Join(dir, "small.png")
	if err := climesh.WritePNGFile(small, image.NewNRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, color, want string }{{"missing", "missing.png", "cannot read"}, {"size", small, "3x3"}} {
		bad := filepath.Join(refDir, "bad-"+c.name+".reference.yaml")
		clitest1.WriteTestFile(t, bad, strings.Replace(string(data), "ball-front-color.png", filepath.ToSlash(c.color), 1))
		code, doc, _ := runProject(t, ball, bad, "-size", "128", "-o", filepath.Join(dir, "out", c.name+".glb"))
		ds := doc.JSONResult.Diagnostics
		if code == clicore.ExitOK || len(ds) == 0 || ds[0].Code != diag.CodeReferenceInvalid || ds[0].Field != "views[0].color" || !strings.Contains(ds[0].Message, c.want) {
			t.Errorf("%s colour image: exit %d, %+v", c.name, code, ds)
		}
	}
}

// TestProjectMirroredViews flips a reference view placed by its anchor: the image, mask and anchor pixel turn left to right, the anchor point stays, and a side that has its own view is not replaced.
func TestProjectMirroredViews(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	mask := []bool{true, false, false, false, false, false, false, false}
	right := sceneproject.ProjectView{View: scenecore4.ViewRight, Image: img, Mask: mask, MetresPerPixel: 0.01, AnchorPixel: [2]float64{1, 2}, AnchorPoint: math3d.Vec3{X: 0.1, Z: 0.2}}
	out := clitexpack.MirroredViews([]sceneproject.ProjectView{right})
	if len(out) != 1 {
		t.Fatalf("%d views", len(out))
	}
	m := out[0]
	if m.View != scenecore4.ViewLeft || m.AnchorPixel != [2]float64{3, 2} || m.AnchorPoint != right.AnchorPoint || !m.Mask[3] || m.Mask[0] || m.Image.NRGBAAt(3, 0).R != 255 {
		t.Errorf("mirrored %+v", m)
	}
	if out := clitexpack.MirroredViews([]sceneproject.ProjectView{right, {View: scenecore4.ViewLeft, Image: img, Mask: mask}}); len(out) != 0 {
		t.Errorf("-mirror replaced a left view of its own: %+v", out)
	}
}

// TestProjectAssembly paints assemblies whose sculpt part has normal detail: alone, its baked UVs are painted over and it keeps its normal map; beside a CAD part, whose UVs overlap them, both are unwrapped and the normal map is carried into the new atlas. Either way every part samples a normal map and the atlas, and nothing warns that the detail went unbaked or a map was dropped.
func TestProjectAssembly(t *testing.T) {
	dir := t.TempDir()
	clitest1.WriteTestFile(t, filepath.Join(dir, "blob.sculpt.yaml"), clitest3.PbrSculptYAML)
	clitest1.WriteTestFile(t, filepath.Join(dir, "hat.cad.yaml"), "version: 1\nname: hat\nunits: m\nparts:\n  - name: crown\n    primitive: cylinder\n    radius: 0.05\n    height: 0.03\n    segments: 12\n")
	front := filepath.Join(dir, "front.png")
	img := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for y := 10; y < 70; y++ {
		for x := 10; x < 110; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 60, B: 40, A: 255})
		}
	}
	if err := climesh.WritePNGFile(front, img); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, parts, uv string }{
		{"blob", "  - id: body\n    sculpt: blob.sculpt.yaml\n", "kept"},
		{"hatted", "  - id: body\n    sculpt: blob.sculpt.yaml\n  - id: hat\n    cad: hat.cad.yaml\n    pos: [0, 0.3, 0]\n", "unwrapped"},
	} {
		asm := clitest1.WriteTestFile(t, filepath.Join(dir, c.name+".assembly.yaml"), "version: 1\nname: "+c.name+"\nparts:\n"+c.parts)
		out := filepath.Join(dir, "out", c.name+".glb")
		code, doc, stderr := runProject(t, asm, "-view", "front="+front, "-size", "256", "-o", out)
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d: %s %+v", c.name, code, stderr, doc.JSONResult.Diagnostics)
		}
		if doc.UV != c.uv {
			t.Errorf("%s: uv %q, want %s", c.name, doc.UV, c.uv)
		}
		for _, d := range doc.JSONResult.Diagnostics {
			if d.Code == diag.CodeSculptDetailUnbaked || d.Code == diag.CodeBakeInputIgnored {
				t.Errorf("%s: %s: %s", c.name, d.Code, d.Message)
			}
		}
		sc, ds, _, err := clibakemaps.LoadBakeInput(out)
		if err != nil || diag.HasErrors(ds) {
			t.Fatal(err, ds)
		}
		parts := 0
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				parts++
				if p.Material.NormalTexture == nil || p.Material.BaseColorTexture == nil {
					t.Errorf("%s: %s: normal map %v, base colour %v", c.name, d.Object, p.Material.NormalTexture != nil, p.Material.BaseColorTexture != nil)
				}
			}
		}
		if parts == 0 {
			t.Errorf("%s: no parts", c.name)
		}
	}
}

// TestProjectMirrorPaintsTheOtherSide paints a cube from a right view, red towards its front and blue towards its back, and the left view -mirror makes of it: each side takes red towards the front and blue towards the back, which a flip the wrong way round would swap on the left side.
func TestProjectMirrorPaintsTheOtherSide(t *testing.T) {
	const cell = float32(1.0 / 3)
	type face struct {
		n [3]float32
		c [4][3]float32
	}
	// The right (+x) and left (-x) faces in UV cells 0 and 1, the rest further along; s runs from corner 0 to corner 1.
	faces := []face{
		{[3]float32{1, 0, 0}, [4][3]float32{{1, -1, 1}, {1, -1, -1}, {1, 1, -1}, {1, 1, 1}}},
		{[3]float32{-1, 0, 0}, [4][3]float32{{-1, -1, -1}, {-1, -1, 1}, {-1, 1, 1}, {-1, 1, -1}}},
		{[3]float32{0, 0, 1}, [4][3]float32{{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}},
		{[3]float32{0, 0, -1}, [4][3]float32{{1, -1, -1}, {-1, -1, -1}, {-1, 1, -1}, {1, 1, -1}}},
		{[3]float32{0, 1, 0}, [4][3]float32{{-1, 1, 1}, {1, 1, 1}, {1, 1, -1}, {-1, 1, -1}}},
		{[3]float32{0, -1, 0}, [4][3]float32{{-1, -1, -1}, {1, -1, -1}, {1, -1, 1}, {-1, -1, 1}}},
	}
	faceUV := func(f int, s, t float32) math3d.Vec2 {
		m := cell * 0.08
		return math3d.Vec2{X: float32(f%3)*cell + m + s*(cell-2*m), Y: float32(f/3)*cell + m + t*(cell-2*m)}
	}
	var mesh render3d.Mesh
	for f, fc := range faces {
		base := uint32(len(mesh.Positions))
		for k, c := range fc.c {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: c[0] / 2, Y: (c[1] + 1) / 2, Z: c[2] / 2})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{X: fc.n[0], Y: fc.n[1], Z: fc.n[2]})
			mesh.UVs = append(mesh.UVs, faceUV(f, [4]float32{0, 1, 1, 0}[k], [4]float32{1, 1, 0, 0}[k]))
		}
		mesh.Indices = append(mesh.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	built := sceneclothedit2.WrapSculptAsScene("cube", []scenemodel.Part{{Mesh: mesh, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}).Built

	red, blue := color.NRGBA{220, 30, 30, 255}, color.NRGBA{30, 40, 220, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	mask := make([]bool, 200*200)
	for y := 50; y < 150; y++ {
		for x := 50; x < 150; x++ {
			// The right view's image runs from the front (+z) on its left to the back on its right.
			c := red
			if x >= 100 {
				c = blue
			}
			img.SetNRGBA(x, y, c)
			mask[y*200+x] = true
		}
	}
	right := sceneproject.ProjectView{View: scenecore4.ViewRight, Image: img, Mask: mask}
	views := append([]sceneproject.ProjectView{right}, clitexpack.MirroredViews([]sceneproject.ProjectView{right})...)
	res, err := sceneprojectbake.ProjectBake(context.Background(), built, views, sceneproject.ProjectOptions{Size: 256, UV: sceneproject.ProjectUVKeep, Register: sceneproject.ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	at := func(uv math3d.Vec2) color.NRGBA { return res.BaseColor.NRGBAAt(int(uv.X*256), int(uv.Y*256)) }
	for _, c := range []struct {
		name string
		f    int
		s    float32
		want color.NRGBA
	}{{"right front", 0, 0.25, red}, {"right back", 0, 0.75, blue}, {"left back", 1, 0.25, blue}, {"left front", 1, 0.75, red}} {
		if got := at(faceUV(c.f, c.s, 0.5)); !nearRGB(got, c.want, 8) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func nearRGB(a, b color.NRGBA, tol int) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}

// TestProjectUsage refuses inputs and flags kiln project cannot use.
func TestProjectUsage(t *testing.T) {
	for _, args := range [][]string{
		{"project", "m.glb"},
		{"project", "m.glb", "a.reference.yaml", "-view", "front=f.png"},
		{"project", "m.glb", "notes.yaml"},
		{"project", "m.glb", "-view", "iso=f.png"},
		{"project", "m.glb", "-view", "front=a.png", "-view", "front=b.png"},
		{"project", "m.glb", "-view", "front=f.png", "-uv", "box"},
		{"project", "m.glb", "-view", "front=f.png", "-register", "affine"},
		{"project", "m.glb", "-view", "front=f.png", "-size", "100"},
		{"project", "m.glb", "-view", "front=f.png", "-posterize", "1"},
		{"project", "m.glb", "-view", "front=f.png", "-max-angle", "90"},
		{"project", "m.glb", "-view", "front=f.png", "-fill", "paint"},
		{"project", "m.glb", "-view", "front=f.png", "-delight"},
		{"project", "m.glb", "-view", "front=f.png", "-fill", "texture", "-delight=2"},
		{"project", "m.glb", "-view", "front=f.png", "-flatten=-1"},
		{"project", "m.glb", "-view", "front=f.png", "-face-density", "3"},
		{"project", "m.glb", "-view", "front=f.png", "-parts", "-face-density", "3", "-uv", "keep"},
		{"project", "m.glb", "-view", "front=f.png", "-parts", "-face-density", "20"},
		{"project", "m.glb", "-view", "front=f.png", "-fill-weight", "20"},
	} {
		if code, _, stderr := clitest1.RunApp(t, nil, args...); code != clicore.ExitUsage {
			t.Errorf("%s: exit %d, want %d: %s", strings.Join(args, " "), code, clicore.ExitUsage, stderr)
		}
	}
}

// TestProjectFillTextureFlags paints a ball from a front view with its own colour as the fill, delighted and flattened at partial strengths: the run succeeds and reports the delighting; asking for parts on a ball, which is no character, fails naming -parts.
func TestProjectFillTextureFlags(t *testing.T) {
	dir := t.TempDir()
	ball := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nresolution: 40\ntriangles: 2000\nprimitives:\n  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.3, color: '#c08060'}\n")
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.NRGBA{A: 0}
			if (x-32)*(x-32)+(y-32)*(y-32) < 30*30 {
				c = color.NRGBA{R: 200, G: 120, B: 90, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	front := filepath.Join(dir, "front.png")
	if err := climesh.WritePNGFile(front, img); err != nil {
		t.Fatal(err)
	}
	code, doc, stderr := runProject(t, ball, "-view", "front="+front, "-fill", "texture", "-delight=0.5", "-flatten=0.4", "-size", "128", "-o", filepath.Join(dir, "out", "ball.glb"))
	if code != clicore.ExitOK || doc.Delight == nil || doc.UV == "" {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.ProjectResult)
	}
	code, _, stderr = runProject(t, ball, "-view", "front="+front, "-fill", "texture", "-parts", "-size", "128", "-o", filepath.Join(dir, "out", "parts.glb"))
	if code == clicore.ExitOK || !strings.Contains(stderr, "-parts") {
		t.Errorf("-parts on a ball: exit %d: %s", code, stderr)
	}
}

// TestStrengthFlag reads a flag alone as full strength and with a value as that strength, refusing values outside 0..1.
func TestStrengthFlag(t *testing.T) {
	var s clitexpack.StrengthFlag
	for _, c := range []struct {
		in   string
		want float64
		ok   bool
	}{{"true", 1, true}, {"false", 0, true}, {"0.25", 0.25, true}, {"1", 1, true}, {"1.5", 0, false}, {"-0.1", 0, false}, {"NaN", 0, false}, {"x", 0, false}} {
		s = 0
		err := s.Set(c.in)
		if (err == nil) != c.ok || (c.ok && float64(s) != c.want) {
			t.Errorf("%q: %v, %v", c.in, float64(s), err)
		}
	}
}
