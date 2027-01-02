package clitests13

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// furBall is a ball of fur on a foot of stone, KEY standing for the fur key of its material.
const furBall = `version: 1
name: ball
resolution: 40
triangles: 4000
materials:
- {name: fur, color: '#b07030' KEY}
- {name: stone, color: '#808080', roughness: .9}
primitives:
- {shape: sphere, pos: [0,.5,0], radius: .4, material: fur}
- {shape: box, pos: [0,.06,0], size: [.5,.12,.5], material: stone, k: .02, colorBlend: 0}
`

// TestFurredSculpt follows the fur a material's name grows through kiln: a render wears it, clay and matcap ones are those of the bare model, and decimation takes whole shells of it until too few are left.
func TestFurredSculpt(t *testing.T) {
	dir := t.TempDir()
	build := func(name, key string) string {
		t.Helper()
		src, out := filepath.Join(dir, name+".sculpt.yaml"), filepath.Join(dir, name+".glb")
		if err := os.WriteFile(src, []byte(strings.Replace(furBall, " KEY", key, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", out, "-device", "cpu")
		if code != clicore.ExitOK || strings.Contains(stdout, "fur on fur: ") != (key == "") {
			t.Fatalf("sculpt %s: exit %d\n%s%s", name, code, stdout, stderr)
		}
		return out
	}
	furry, bare := build("furry", ""), build("bare", ", fur: none")
	for _, shading := range []string{"lit", "clay", "matcap"} {
		var pix [2][]byte
		for i, glb := range []string{furry, bare} {
			png := filepath.Join(dir, shading+filepath.Base(glb)+".png")
			if code, _, stderr := clitest1.RunCapture(t, "render", glb, "-shading", shading, "-size", "64x64", "-device", "cpu", "-o", png); code != clicore.ExitOK {
				t.Fatalf("render %s: exit %d\n%s", shading, code, stderr)
			}
			pix[i] = clitest2.DecodePNGFile(t, png).Pix
		}
		// The fur moves the camera's near and far planes, which rounds a pixel of a crease the other way.
		off := 0
		for i := 0; i < len(pix[0]); i += 4 {
			if max(pix[0][i], pix[1][i])-min(pix[0][i], pix[1][i]) > 8 {
				off++
			}
		}
		if alike := off <= 4; alike != (shading != "lit") {
			t.Errorf("%s: the furry model and the bare one differ in %d pixels", shading, off)
		}
	}
	decimate := func(flag, amount string) (*scenemesh.DecimationReport, string) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", furry, flag, amount, "-o", filepath.Join(dir, "less.glb"), "-json")
		var doc struct {
			Decimation *scenemesh.DecimationReport `json:"decimation"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || code != clicore.ExitOK || doc.Decimation == nil || doc.Decimation.Fur == nil {
			t.Fatalf("mesh %s %s: exit %d %v\n%s%s", flag, amount, code, err, stdout, stderr)
		}
		return doc.Decimation, stdout
	}
	half, stdout := decimate("-decimate", "0.5")
	if half.Fur.Shells != half.Fur.SourceShells/2 || strings.Contains(stdout, string(diag.CodeMeshFurDropped)) || float64(half.Triangles) > .6*float64(half.SourceTriangles) {
		t.Errorf("half the triangles: %+v, fur %+v\n%s", half, half.Fur, stdout)
	}
	few, stdout := decimate("-target-tris", "400")
	if few.Fur.Shells != 0 || !strings.Contains(stdout, string(diag.CodeMeshFurDropped)) || few.Triangles > 450 {
		t.Errorf("400 triangles: %+v, fur %+v\n%s", few, few.Fur, stdout)
	}
}

// TestPaleFur weighs balls of fur in the studio's light against bare ones of the same colour: white fur keeps nearly all of the brightness, whether the picture is rastered or traced, since pale hair passes on the light it takes from its neighbours, while brown fur stays deep. The pictures are linear, as the studio's exposure would hide what a white model loses. Light passes the backs of the shells in this path tracer; where it stops there, as in an engine's shadow map, white fur reads .6 to .7, .45 to .55 with the strands shaded twice, and .86 is the most a coat without any gap can have.
func TestPaleFur(t *testing.T) {
	dir := t.TempDir()
	shine := func(name, color, fur, renderer string) float64 {
		t.Helper()
		src, glb, hdr := filepath.Join(dir, name+".sculpt.yaml"), filepath.Join(dir, name+".glb"), filepath.Join(dir, name+"-"+renderer+".hdr")
		if _, err := os.Stat(glb); err != nil {
			doc := "version: 1\nname: ball\nresolution: 40\ntriangles: 4000\ncolor: '" + color + "'\nroughness: .8\n" + fur + "primitives:\n- {shape: sphere, pos: [0,.45,0], radius: .35}\n"
			if err := os.WriteFile(src, []byte(doc), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", glb, "-device", "cpu"); code != clicore.ExitOK {
				t.Fatalf("sculpt %s: exit %d\n%s%s", name, code, stdout, stderr)
			}
		}
		args := []string{"render", glb, "-orbit", "35,20", "-size", "48x48", "-format", "hdr", "-device", "cpu", "-renderer", renderer, "-o", hdr}
		if renderer == "pathtrace" {
			args = append(args, "-spp", "24")
		}
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s", name, code, stderr)
		}
		f, err := os.Open(hdr)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := renderpasses.DecodeHDR(f)
		if err != nil {
			t.Fatal(err)
		}
		sum, n := 0.0, 0.0
		for y := range img.Height {
			for x := range img.Width {
				if math.Hypot(float64(x)+.5-float64(img.Width)/2, float64(y)+.5-float64(img.Height)/2) < .27*float64(img.Height) {
					p := img.Pix[4*(y*img.Width+x):]
					sum, n = sum+.2126*float64(p[0])+.7152*float64(p[1])+.0722*float64(p[2]), n+1
				}
			}
		}
		return sum / n
	}
	for _, renderer := range []string{"raster", "pathtrace"} {
		white := shine("white", "#ffffff", "fur: .034\n", renderer) / shine("white-bare", "#ffffff", "", renderer)
		brown := shine("brown", "#5a3a22", "fur: .034\n", renderer) / shine("brown-bare", "#5a3a22", "", renderer)
		t.Logf("%s: white fur %.3f of bare, brown %.3f", renderer, white, brown)
		if white < .85 || white > 1.05 {
			t.Errorf("%s: white fur is %.2f as bright as a white ball, want .85 or more", renderer, white)
		}
		if brown > .8 {
			t.Errorf("%s: brown fur is %.2f as bright as a brown ball, so it has no depth", renderer, brown)
		}
	}
}
