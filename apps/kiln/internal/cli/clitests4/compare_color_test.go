package clitests4

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// The reference is a red block with a yellow band and a blue patch; the model's band ends 0.1 m too high and its patch is missing.
func TestCompareColors(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 240, 240))
	fill := func(x0, y0, x1, y1 float64, c color.NRGBA) {
		for y := range 240 {
			for x := range 240 {
				wx, wy := (float64(x)+0.5-120)/100, (120-float64(y)-0.5)/100
				if wx >= x0 && wx < x1 && wy >= y0 && wy < y1 {
					img.SetNRGBA(x, y, c)
				}
			}
		}
	}
	red, yellow, blue := color.NRGBA{R: 0xb0, G: 0x30, B: 0x28, A: 255}, color.NRGBA{R: 0xe8, G: 0xc0, B: 0x40, A: 255}, color.NRGBA{R: 0x28, G: 0x50, B: 0xb0, A: 255}
	fill(-0.5, -1, 0.5, 1, red)
	fill(-0.5, -0.3, 0.5, 0.4, yellow)
	fill(-0.2, -0.8, 0.2, -0.5, blue)
	if err := climesh.WritePNGFile(filepath.Join(dir, "front.png"), img); err != nil {
		t.Fatal(err)
	}
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "block.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [120, 120]}\n")
	cad := func(name, band, more string) string {
		return clitest1.WriteTestFile(t, filepath.Join(dir, name), `version: 1
units: m
materials:
  red: {color: "#b03028"}
  yellow: {color: "#e8c040"}
  blue: {color: "#2850b0"}
parts:
  - {name: body, material: red, shape: box, size: [1, 2, 0.5]}
`+band+more)
	}
	patch := "  - {name: patch, material: blue, shape: box, size: [0.4, 0.3, 0.02], pos: [0, -0.65, 0.255]}\n"
	good := cad("good.cad.yaml", "  - {name: band, material: yellow, shape: box, size: [1, 0.7, 0.02], pos: [0, 0.05, 0.255]}\n", patch)
	bad := cad("bad.cad.yaml", "  - {name: band, material: yellow, shape: box, size: [1, 0.6, 0.02], pos: [0, 0.1, 0.255]}\n", "")

	code, doc, stderr := clitest3.RunCompare(t, good, ref, "-o", filepath.Join(dir, "good.png"))
	if code != clicore.ExitOK || len(doc.Views) != 1 {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc)
	}
	if c := doc.Views[0].Colors; c == nil || c.Agree < 0.95 || len(c.Regions) != 0 {
		t.Errorf("a model like its reference: %+v", c)
	}
	_, doc, _ = clitest3.RunCompare(t, bad, ref, "-o", filepath.Join(dir, "bad.png"))
	c := doc.Views[0].Colors
	if c == nil || len(c.Regions) != 2 {
		t.Fatalf("colours %+v", c)
	}
	kinds := map[string]clibakemaps.ColorRegion{}
	for _, r := range c.Regions {
		kinds[r.Kind] = r
	}
	if r := kinds["edge"]; r.Extent["y"].Model == nil || math.Abs(r.Edges["-y"]+0.1) > 0.02 || math.Abs(r.Extent["y"].Reference[0]+0.3) > 0.02 || r.Part == nil || r.Part.Object != "band" {
		t.Errorf("band: %+v part %+v", r, r.Part)
	}
	if r := kinds["missing"]; r.Extent["y"].Reference == nil || math.Abs(r.Extent["y"].Reference[1]+0.5) > 0.02 || clibakemaps.ColorName(r.Color) != "blue" {
		t.Errorf("patch: %+v", r)
	}
	for _, cmd := range [][]string{{"compare", bad, ref, "-o", filepath.Join(dir, "c.png")}, {"views", bad, "-ref", ref, "-size", "240", "-o", filepath.Join(dir, "v.png")}} {
		_, stdout, stderr := clitest1.RunApp(t, nil, cmd...)
		if !strings.Contains(stdout, "front colours ") || !strings.Contains(stdout, " missing blue #") || !strings.Contains(stdout, "ends towards -y at -0.2, not -0.3") {
			t.Errorf("%s said %q %q", cmd[0], stdout, stderr)
		}
	}
}

// A painted region of a sculpt is reported with the paint that draws it, though the surface belongs to the ball under it.
func TestCompareColorsOfPaint(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 240, 240))
	for y := range 240 {
		for x := range 240 {
			wx, wy := (float64(x)+0.5-120)/100, (120-float64(y)-0.5)/100
			if wx*wx+wy*wy > 1 {
				continue
			}
			c := color.NRGBA{R: 0xe0, G: 0xac, B: 0x8a, A: 255}
			if wy < 0 {
				c = color.NRGBA{R: 0x5a, G: 0x30, B: 0x1c, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if err := climesh.WritePNGFile(filepath.Join(dir, "front.png"), img); err != nil {
		t.Fatal(err)
	}
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "head.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [120, 120]}\n")
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "head.sculpt.yaml"), `version: 1
resolution: 48
color: '#e0ac8a'
materials:
  - {name: hair, color: '#5a301c'}
primitives:
  - {name: head, shape: sphere, radius: 1}
  - {name: beard, shape: box, op: paint, material: hair, colorBlend: 0, pos: [0, -1.2, 0], size: [3, 2, 3]}
`)
	code, doc, stderr := clitest3.RunCompare(t, sculpt, ref, "-o", filepath.Join(dir, "cmp.png"))
	if code != clicore.ExitOK || doc.Views[0].Colors == nil {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc)
	}
	var beard *clibakemaps.ColorRegion
	for _, r := range doc.Views[0].Colors.Regions {
		if clibakemaps.ColorName(r.Color) == "dark brown" {
			beard = &r
		}
	}
	if beard == nil || beard.Kind != "edge" || math.Abs(beard.Edges["+y"]+0.2) > 0.04 || beard.Part == nil || beard.Part.Name != "beard" || beard.Part.Material != "hair" {
		t.Errorf("beard %+v in %+v", beard, doc.Views[0].Colors.Regions)
	}
	if len(doc.NoReference) != 2 {
		t.Errorf("sides without a reference: %q", doc.NoReference)
	}
}
