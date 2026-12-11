package cli

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
