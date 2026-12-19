package clitests11

import (
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// tslSheet is a 64x32 sheet of two 32x32 frames, a disc and a rounded square, with its TexturePacker atlas.
func tslSheet(t *testing.T, dir string) (string, string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 32 {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			if dx*dx+dy*dy <= 13*13 {
				img.SetNRGBA(x, y, color.NRGBA{220, 90, 40, 255})
			}
			if x >= 4 && x < 28 && y >= 6 && y < 26 {
				img.SetNRGBA(32+x, y, color.NRGBA{60, 140, 220, 255})
			}
		}
	}
	png := filepath.Join(dir, "hero.png")
	clitest3.WriteTestNRGBA(t, png, img)
	atlas := filepath.Join(dir, "hero.json")
	doc := `{"frames":{"idle_0":{"frame":{"x":0,"y":0,"w":32,"h":32}},"idle_1":{"frame":{"x":32,"y":0,"w":32,"h":32}}},"meta":{"image":"hero.png","size":{"w":64,"h":32}}}`
	if err := os.WriteFile(atlas, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	return png, atlas
}

func TestTexSpriteLightCLI(t *testing.T) {
	dir := t.TempDir()
	png, atlas := tslSheet(t, dir)
	out := filepath.Join(dir, "maps")

	code, stdout, stderr := clitest1.RunCapture(t, "texspritelight", "-in", png, "-atlas", atlas, "-out-dir", out, "-maps", "normal,ao,specular,height", "-bevel", "4", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr)
	}
	var doc clitintmask.TslResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "texspritelight" || doc.Frames != 2 || doc.Engine != "generic" || doc.FlipY {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	for _, m := range []string{"normal", "ao", "specular", "height"} {
		want := filepath.Join(out, "hero_"+m+".png")
		if doc.Outputs[m] != want {
			t.Fatalf("output %s = %q, want %q", m, doc.Outputs[m], want)
		}
		if _, err := os.Stat(want); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := doc.Outputs["roughness"]; ok {
		t.Fatal("roughness written though -maps left it out")
	}

	normal := clitest3.ReadTestNRGBA(t, doc.Outputs["normal"])
	golden := filepath.Join("testdata", "golden", "texspritelight-normal.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, normal); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, normal, clitest1.PixelTolerance)

	// Unreal reads DirectX normals: the top of the disc faces down in green.
	code, stdout, stderr = clitest1.RunCapture(t, "texspritelight", "-in", png, "-atlas", atlas, "-out-dir", out, "-name", "unreal", "-maps", "normal", "-bevel", "4", "-engine", "unreal", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("unreal exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.FlipY {
		t.Fatal("-engine unreal did not flip green")
	}
	dx := clitest3.ReadTestNRGBA(t, doc.Outputs["normal"])
	if gl, d := normal.NRGBAAt(15, 3).G, dx.NRGBAAt(15, 3).G; gl < 180 || d > 75 {
		t.Fatalf("top rim green: OpenGL %d, DirectX %d", gl, d)
	}

	code, stdout, _ = clitest1.RunCapture(t, "texspritelight", "-in", png, "-out-dir", out)
	if code != clicore.ExitOK || !strings.Contains(stdout, filepath.Join(out, "hero_roughness.png")) {
		t.Fatalf("plain run exit %d, stdout=%s", code, stdout)
	}

	for _, args := range [][]string{
		{"-in", png},
		{"-in", png, "-out-dir", out, "-maps", "gloss"},
		{"-in", png, "-out-dir", out, "-engine", "unity3d"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"texspritelight"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
	code, stdout, _ = clitest1.RunCapture(t, "texspritelight", "-in", png, "-out-dir", out, "-profile", "cone", "-json")
	var fail map[string]any
	if err := json.Unmarshal([]byte(stdout), &fail); code == clicore.ExitOK || err != nil || fail["ok"] != false {
		t.Fatalf("bad -profile: exit %d, stdout=%s", code, stdout)
	}
}
