package cli

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func runProject(t *testing.T, args ...string) (int, projectResult, string) {
	t.Helper()
	code, stdout, stderr := runApp(t, nil, append(append([]string{"project"}, args...), "-json")...)
	var doc projectResult
	decodeOne(t, stdout, &doc)
	return code, doc, stderr
}

// TestProjectFromReference makes a reference with colour views from a sheet of discs and paints a ball of the discs' size from it: the reference points at the colour crops, every view registers closely, and the baked atlas takes the discs' ink; the same views given as -view images do the same.
func TestProjectFromReference(t *testing.T) {
	dir := t.TempDir()
	sheet := writeSheet(t, dir, color.NRGBA{R: 232, G: 228, B: 216, A: 255})
	ref := filepath.Join(dir, "ref", "ball.reference.yaml")
	if code, doc, stderr := runReference(t, sheet, "-height", "0.6", "-views", "front,right,top", "-o", ref); code != ExitOK || doc.Views[0].Color != "ball-front-color.png" {
		t.Fatalf("reference exit %d: %s %+v", code, stderr, doc)
	}
	data, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	if rd, ds := scene.ParseReference(ref, data); len(ds) > 0 || rd.Views[1].Color != "ball-right-color.png" {
		t.Fatalf("reference %s: %v", data, ds)
	}
	ball := writeTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nresolution: 48\ntriangles: 3000\nprimitives:\n  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.3}\n")
	ink := color.NRGBA{R: 40, G: 40, B: 50, A: 255}
	check := func(name string, doc projectResult, views int) {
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
		img, err := readImage(doc.BaseColor)
		if err != nil {
			t.Fatal(err)
		}
		c := color.NRGBAModel.Convert(img.At(64, 64)).(color.NRGBA)
		if !nearRGB(c, ink, 12) {
			t.Errorf("%s: the atlas is %v, want the discs' ink %v", name, c, ink)
		}
	}
	code, doc, stderr := runProject(t, ball, ref, "-size", "128", "-o", filepath.Join(dir, "out", "ball.glb"))
	if code != ExitOK {
		t.Fatalf("project exit %d: %s", code, stderr)
	}
	check("reference", doc, 3)

	refDir := filepath.Dir(ref)
	code, doc, stderr = runProject(t, ball, "-view", "front="+filepath.Join(refDir, "ball-front-color.png"), "-view", "right="+filepath.Join(refDir, "ball-right-color.png"), "-mirror", "-size", "128", "-o", filepath.Join(dir, "out", "direct.glb"))
	if code != ExitOK {
		t.Fatalf("project -view exit %d: %s", code, stderr)
	}
	check("-view -mirror", doc, 3)
	if doc.Views[2].View != "left" {
		t.Errorf("-mirror added %s, want left", doc.Views[2].View)
	}

	// -mirror over a reference's right view places the flipped left view at the reference's scale.
	code, doc, stderr = runProject(t, ball, ref, "-mirror", "-register", "translate", "-size", "128", "-o", filepath.Join(dir, "out", "mirror.glb"))
	if code != ExitOK {
		t.Fatalf("project reference -mirror exit %d: %s", code, stderr)
	}
	check("reference -mirror", doc, 4)
	if l, r := doc.Views[3], doc.Views[1]; l.View != "left" || l.IoUBefore < 0.9 || l.Scale != 1 || l.Rotation != 0 {
		t.Errorf("-mirror left %+v, right %+v", l, r)
	}

	// A colour image that cannot be read, or is not the size of the view's rectangle, is an error at its field.
	small := filepath.Join(dir, "small.png")
	if err := writePNGFile(small, image.NewNRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, color, want string }{{"missing", "missing.png", "cannot read"}, {"size", small, "3x3"}} {
		bad := filepath.Join(refDir, "bad-"+c.name+".reference.yaml")
		writeTestFile(t, bad, strings.Replace(string(data), "ball-front-color.png", filepath.ToSlash(c.color), 1))
		code, doc, _ := runProject(t, ball, bad, "-size", "128", "-o", filepath.Join(dir, "out", c.name+".glb"))
		ds := doc.result.Diagnostics
		if code == ExitOK || len(ds) == 0 || ds[0].Code != diag.CodeReferenceInvalid || ds[0].Field != "views[0].color" || !strings.Contains(ds[0].Message, c.want) {
			t.Errorf("%s colour image: exit %d, %+v", c.name, code, ds)
		}
	}
}

// TestProjectMirroredViews flips a reference view placed by its anchor: the image, mask and anchor pixel turn left to right, the anchor point stays, and a side that has its own view is not replaced.
func TestProjectMirroredViews(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	mask := []bool{true, false, false, false, false, false, false, false}
	right := scene.ProjectView{View: scene.ViewRight, Image: img, Mask: mask, MetresPerPixel: 0.01, AnchorPixel: [2]float64{1, 2}, AnchorPoint: math3d.Vec3{X: 0.1, Z: 0.2}}
	out := mirroredViews([]scene.ProjectView{right})
	if len(out) != 1 {
		t.Fatalf("%d views", len(out))
	}
	m := out[0]
	if m.View != scene.ViewLeft || m.AnchorPixel != [2]float64{3, 2} || m.AnchorPoint != right.AnchorPoint || !m.Mask[3] || m.Mask[0] || m.Image.NRGBAAt(3, 0).R != 255 {
		t.Errorf("mirrored %+v", m)
	}
	if out := mirroredViews([]scene.ProjectView{right, {View: scene.ViewLeft, Image: img, Mask: mask}}); len(out) != 0 {
		t.Errorf("-mirror replaced a left view of its own: %+v", out)
	}
}

// TestProjectAssembly paints an assembly whose sculpt part has normal detail: the part keeps its baked normal map, carried into the projection's atlas, and nothing warns that the detail went unbaked.
func TestProjectAssembly(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "blob.sculpt.yaml"), pbrSculptYAML)
	asm := writeTestFile(t, filepath.Join(dir, "blob.assembly.yaml"), "version: 1\nname: blob\nparts:\n  - id: body\n    sculpt: blob.sculpt.yaml\n")
	front := filepath.Join(dir, "front.png")
	img := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for y := 10; y < 70; y++ {
		for x := 10; x < 110; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 60, B: 40, A: 255})
		}
	}
	if err := writePNGFile(front, img); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out", "blob.glb")
	code, doc, stderr := runProject(t, asm, "-view", "front="+front, "-size", "256", "-o", out)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.result.Diagnostics)
	}
	for _, d := range doc.result.Diagnostics {
		if d.Code == diag.CodeSculptDetailUnbaked || d.Code == diag.CodeBakeInputIgnored {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	sc, ds, _, err := loadBakeInput(out)
	if err != nil || diag.HasErrors(ds) {
		t.Fatal(err, ds)
	}
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.NormalTexture == nil || p.Material.BaseColorTexture == nil {
				t.Errorf("%s: normal map %v, base colour %v", d.Object, p.Material.NormalTexture != nil, p.Material.BaseColorTexture != nil)
			}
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
	} {
		if code, _, stderr := runApp(t, nil, args...); code != ExitUsage {
			t.Errorf("%s: exit %d, want %d: %s", strings.Join(args, " "), code, ExitUsage, stderr)
		}
	}
}
