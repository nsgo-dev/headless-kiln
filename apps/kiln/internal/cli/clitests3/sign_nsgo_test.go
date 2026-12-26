package clitests3

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// signNSGoOut is the part of kiln gen mesh sign -json the NSGo Game output reports.
type signNSGoOut struct {
	OK        bool    `json:"ok"`
	File      string  `json:"file"`
	Scene     string  `json:"scene"`
	LabelSize float64 `json:"labelSize"`
}

func runSignNSGo(t *testing.T, args ...string) signNSGoOut {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"gen", "mesh", "sign"}, args...), "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln gen mesh sign %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var res signNSGoOut
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	return res
}

// signView writes a scene viewing obj (a YAML flow mapping) head-on from dist metres in front of (x, y, z), lit from the front, and renders it on the CPU at 64x36.
func signView(t *testing.T, path, obj string, x, y, z float32) *image.RGBA {
	t.Helper()
	src := fmt.Sprintf(`version: 4
name: view
environment:
  ambientIntensity: 0.5
  tonemapping: none
layers:
  - name: main
    objects:
      - {id: cam, x: %g, "y": %g, posZ: %g, camera: {fov: 30, current: true}}
      - {id: sun, "y": 2, posZ: 2, rotX: -0.3, light: {kind: directional, color: '#ffffff', intensity: 0.8}}
      - %s
`, x, y, z+1.25, obj)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	png := strings.TrimSuffix(path, ".scene.yaml") + ".png"
	if code, _, stderr := clitest1.RunCapture(t, "render", path, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", path, code, stderr)
	}
	return clitest2.DecodePNGFile(t, png)
}

// redText returns the box of the pixels drawn in the signs' red text colour over their blue face, and how many there are.
func redText(img *image.RGBA) (image.Rectangle, int) {
	var box image.Rectangle
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 90 && int(c.R) > 2*int(c.G) && int(c.R) > 2*int(c.B) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
				n++
			}
		}
	}
	return box, n
}

// TestSignNSGoLabel3D writes a road sign's text as an NSGo Game label3d and holds it against the baked sign: the scene loads and builds one label in -fg-color on a blank face, and drawn on the CPU its text lands where the baked text does.
func TestSignNSGoLabel3D(t *testing.T) {
	dir := t.TempDir()
	flags := []string{"-type", "road-sign", "-text", "INN", "-fg-color", "#FF2A1A", "-bg-color", "#1a3a8a"}
	baked := filepath.Join(dir, "baked.glb")
	runSignNSGo(t, append(flags, "-o", baked)...)
	proj := filepath.Join(dir, "game")
	model := filepath.Join(proj, "sign.glb")
	res := runSignNSGo(t, append(flags, "-engine", "nsgo", "-o", model)...)
	if res.Scene != filepath.Join(proj, "sign.scene.yaml") || !(res.LabelSize > 0) {
		t.Fatalf("scene %q, label size %v", res.Scene, res.LabelSize)
	}

	raw, err := os.ReadFile(res.Scene)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: res.Scene})
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	if len(doc.Layers) != 1 || len(doc.Layers[0].Objects) != 1 {
		t.Fatalf("scene:\n%s", raw)
	}
	sign := doc.Layers[0].Objects[0]
	if sign.Model != "sign.glb" || len(sign.Children) != 1 {
		t.Fatalf("sign object:\n%s", raw)
	}
	label := sign.Children[0]
	if l := label.Label3D; l == nil || l.Text != "INN" || l.Font != "" || l.Billboard || l.Size != float32(res.LabelSize) || label.SelfModulate != "#ff2a1a" || label.RotY != 0 {
		t.Fatalf("label object:\n%s", raw)
	}

	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(proj)))
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Labels3D) != 1 {
		t.Fatalf("built %d labels, want 1", len(built.Labels3D))
	}
	v, ok := built.Labels3D[0].Value()
	if r, g, b, _ := v.Options.Color.Components(); !ok || math.Abs(r-1) > 0.01 || math.Abs(g-42.0/255) > 0.01 || math.Abs(b-26.0/255) > 0.01 {
		t.Errorf("label colour %v %v %v (ok %v), want -fg-color #ff2a1a", r, g, b, ok)
	}

	x, y, z := label.X, label.Y, label.PosZ
	bakedImg := signView(t, filepath.Join(dir, "baked.scene.yaml"), "{id: sign, model: baked.glb}", x, y, z)
	blankImg := signView(t, filepath.Join(proj, "blank.scene.yaml"), "{id: sign, model: sign.glb}", x, y, z)
	labelImg := signView(t, filepath.Join(proj, "view.scene.yaml"), "{id: placed, scene: sign.scene.yaml}", x, y, z)

	if _, n := redText(blankImg); n != 0 {
		t.Errorf("the blank face draws %d text pixels", n)
	}
	bb, bn := redText(bakedImg)
	lb, ln := redText(labelImg)
	if bn == 0 || ln == 0 {
		t.Fatalf("text pixels: baked %d, label3d %d", bn, ln)
	}
	inter := bb.Intersect(lb)
	iou := float64(inter.Dx()*inter.Dy()) / float64(bb.Dx()*bb.Dy()+lb.Dx()*lb.Dy()-inter.Dx()*inter.Dy())
	bc, lc := bb.Min.Add(bb.Max), lb.Min.Add(lb.Max)
	if iou < 0.4 || signAbs(bc.X-lc.X) > 4 || signAbs(bc.Y-lc.Y) > 4 || lb.Dx() > bb.Dx()+4 || lb.Dy() > bb.Dy()+4 {
		t.Errorf("label3d text box %v, baked %v (IoU %.2f)", lb, bb, iou)
	}
	brightest := 0
	for i := 0; i < len(labelImg.Pix); i += 4 {
		if p := labelImg.Pix[i : i+3]; int(p[0]) > 2*int(p[1]) && int(p[0]) > 2*int(p[2]) {
			brightest = max(brightest, int(p[0]))
		}
	}
	if brightest < 230 {
		t.Errorf("the label's reddest pixel has red %d, want the unlit -fg-color's 255", brightest)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests3", "testdata", "sign-label3d.png"), labelImg, clitest1.PixelTolerance)
}

func signAbs(v int) int { return max(v, -v) }

// TestSignNSGoAllTypes writes every sign type for NSGo Game: each builds a label per display face (the tavern sign's two, back to back), in front of its face.
func TestSignNSGoAllTypes(t *testing.T) {
	dir := t.TempDir()
	for _, st := range sceneprop.SignTypes() {
		res := runSignNSGo(t, "-type", st, "-text", "North\nGate", "-icon", "arrow-up", "-o", filepath.Join(dir, st+".glb"), "-engine", "nsgo")
		raw, err := os.ReadFile(res.Scene)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: res.Scene})
		if err != nil {
			t.Fatal(err)
		}
		built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
		if err != nil {
			t.Fatalf("%s: %v", st, err)
		}
		want := 1
		if st == sceneprop.SignTypeTavernSign {
			want = 2
		}
		kids := doc.Layers[0].Objects[0].Children
		if len(built.Labels3D) != want || len(kids) != want {
			t.Fatalf("%s: %d labels built, %d written, want %d", st, len(built.Labels3D), len(kids), want)
		}
		if kids[0].Label3D.Text != "North\nGate" {
			t.Errorf("%s: label text %q", st, kids[0].Label3D.Text)
		}
		if want == 2 && (kids[0].PosZ <= 0 || kids[1].PosZ >= 0 || math.Abs(float64(kids[1].RotY)-math.Pi) > 1e-5) {
			t.Errorf("%s: labels at z %v and %v turned %v", st, kids[0].PosZ, kids[1].PosZ, kids[1].RotY)
		}
	}
}

func TestSignNSGoUsage(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sign.glb")
	font := filepath.Join(dir, "font.ttf")
	if err := os.WriteFile(font, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "font.ttf")
	if err := os.WriteFile(outside, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-engine", "godot", "-text", "INN", "-o", out},
		{"-engine", "nsgo", "-o", out},
		{"-engine", "nsgo", "-text", "  ", "-o", out},
		{"-font", font, "-text", "INN", "-o", out},
		{"-engine", "nsgo", "-text", "INN", "-font", dir, "-o", out},
		{"-engine", "nsgo", "-text", "INN", "-font", font, "-o", out},
		{"-engine", "nsgo", "-text", "INN", "-font", outside, "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"gen", "mesh", "sign"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("sign %v: exit %d, want usage", args, code)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "sign", "-engine", "nsgo", "-text", "INN", "-font", filepath.Join(dir, "missing.ttf"), "-o", out); code != clicore.ExitFailed || !strings.Contains(stderr, "-font: ") {
		t.Errorf("sign with a missing -font: exit %d, want %d\n%s", code, clicore.ExitFailed, stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed run wrote the .glb")
	}
}
