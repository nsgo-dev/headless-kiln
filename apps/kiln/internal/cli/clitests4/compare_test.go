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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func TestCompareSculptDisc(t *testing.T) {
	dir := t.TempDir()
	clitest3.WriteDiscReference(t, dir, "front.png", 128, 128, 64, 64, 0.01, clitest1.Disc{X: 0, Y: 0, R: 0.5})
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [64, 64]}\n")
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, radius: 0.5}\n")
	out := filepath.Join(dir, "cmp.png")
	code, doc, stderr := clitest3.RunCompare(t, sculpt, ref, "-o", out)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc)
	}
	if len(doc.Views) != 1 {
		t.Fatalf("views: %+v", doc.Views)
	}
	v := doc.Views[0]
	if v.IoU < 0.95 || len(v.Regions) != 0 || v.Axes != (clibakemaps.CompareAxes{Right: "+x", Up: "+y"}) {
		t.Fatalf("view %+v", v)
	}
	if math.Abs(v.Area.Reference-math.Pi*0.25) > 0.01 || math.Abs(v.Area.DeltaPercent) > 2 {
		t.Errorf("area %+v", v.Area)
	}
	if e := v.Extent["x"]; e.Model == nil || math.Abs(e.Model[0]+0.5) > 0.011 || math.Abs(e.Model[1]-0.5) > 0.011 {
		t.Errorf("extent %+v", v.Extent)
	}
	if doc.File != out || doc.PixelSHA256 == "" {
		t.Errorf("overlay %q %q", doc.File, doc.PixelSHA256)
	}
	// The text form names the overlay and summarises the view.
	code, stdout, _ := clitest1.RunApp(t, nil, "compare", sculpt, ref, "-o", out)
	if code != clicore.ExitOK || !strings.HasPrefix(stdout, out+"\nfront iou ") {
		t.Errorf("text output: %q", stdout)
	}
}

func TestCompareSculptUnderRegion(t *testing.T) {
	dir := t.TempDir()
	clitest3.WriteDiscReference(t, dir, "front.png", 200, 120, 100, 60, 0.01, clitest1.Disc{X: -0.4, Y: 0, R: 0.3}, clitest1.Disc{X: 0.45, Y: 0, R: 0.4})
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "pair.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [100, 60]}\n")
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "pair.sculpt.yaml"), "version: 1\nresolution: 64\nsmoothness: 0.01\nprimitives:\n  - {shape: sphere, pos: [-0.4, 0, 0], radius: 0.3}\n  - {shape: sphere, pos: [0.45, 0, 0], radius: 0.3}\n")
	code, doc, stderr := clitest3.RunCompare(t, sculpt, ref, "-o", filepath.Join(dir, "cmp.png"))
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	v := doc.Views[0]
	if len(v.Regions) != 1 {
		t.Fatalf("regions %+v", v.Regions)
	}
	r := v.Regions[0]
	if r.Kind != "under" || math.Abs(r.Depth-0.1) > 0.011 || r.Part == nil || len(r.Part.Primitives) != 2 {
		t.Fatalf("region %+v", r)
	}
	if p := r.Part.Primitives[0]; p.Path != "primitives[1]" || p.Line != 6 || math.Abs(p.Distance) > 0.01 {
		t.Errorf("attributed to %+v", r.Part.Primitives)
	}
	// The direction points away from the right sphere's centre, the way the model must grow.
	dx, dy := r.Centroid["x"]-0.45, r.Centroid["y"]
	px, py := (float64(r.Pixel[0])+0.5-100)*0.01-0.45, (60-float64(r.Pixel[1])-0.5)*0.01
	if r.Direction["x"]*px+r.Direction["y"]*py <= 0 || math.Hypot(r.Direction["x"], r.Direction["y"]) < 0.999 {
		t.Errorf("direction %v at deepest offset (%v, %v), centroid offset (%v, %v)", r.Direction, px, py, dx, dy)
	}
	if v.Edges["+x"] > -0.09 || v.Size["x"] >= 1 {
		t.Errorf("edges %v size %v", v.Edges, v.Size)
	}
}

const compareBoxesScene = `version: 4
name: Boxes
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera: {fov: 40, current: true}
      - id: sun
        "y": 3
        rotX: -0.9
        light: {kind: directional}
      - id: box_a
        x: -0.5
        scaleX: 0.4
        scaleY: 0.4
        scaleZ: 0.4
        mesh: box
      - id: box_b
        x: 0.5
        scaleX: 0.4
        scaleY: 0.4
        scaleZ: 0.4
        mesh: box
`

func writeBoxesReference(t *testing.T, dir string, bHalf float64) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := range 80 {
		for x := range 160 {
			wx, wy := (float64(x)+0.5-80)*0.01, (40-float64(y)-0.5)*0.01
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if math.Abs(wx+0.5) < 0.2 && math.Abs(wy) < 0.2 || math.Abs(wx-0.5) < bHalf && math.Abs(wy) < bHalf {
				c = color.RGBA{A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	if err := climesh.WritePNGFile(filepath.Join(dir, "boxes.png"), img); err != nil {
		t.Fatal(err)
	}
	return clitest1.WriteTestFile(t, filepath.Join(dir, "boxes.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: boxes.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [80, 40]}\n")
}

func TestCompareSceneOverRegion(t *testing.T) {
	dir := t.TempDir()
	sc := clitest1.WriteTestFile(t, filepath.Join(dir, "boxes.scene.yaml"), compareBoxesScene)
	ref := writeBoxesReference(t, dir, 0.15)
	out := filepath.Join(dir, "cmp.png")
	code, doc, stderr := clitest3.RunCompare(t, sc, ref, "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.Diagnostics)
	}
	v := doc.Views[0]
	if len(v.Regions) != 1 {
		t.Fatalf("regions %+v", v.Regions)
	}
	r := v.Regions[0]
	if r.Kind != "over" || r.Part == nil || r.Part.Object != "box_b" || r.Part.Point == nil {
		t.Fatalf("region %+v part %+v", r, r.Part)
	}
	if math.Abs(r.Depth-0.05*math.Sqrt2) > 0.015 {
		t.Errorf("depth %v", r.Depth)
	}
	if math.Abs(v.Edges["+x"]-0.05) > 0.011 || math.Abs(v.Edges["-x"]) > 0.011 {
		t.Errorf("edges %v", v.Edges)
	}
	if math.Abs(v.IoU-(0.16+0.09)/(0.16+0.16)) > 0.01 {
		t.Errorf("iou %v", v.IoU)
	}

	// The same run twice writes the same document and overlay.
	_, stdout1, _ := clitest1.RunApp(t, nil, "compare", sc, ref, "-o", out, "-json")
	img1 := clitest1.ReadPNG(t, out)
	_, stdout2, _ := clitest1.RunApp(t, nil, "compare", sc, ref, "-o", out, "-json")
	if stdout1 != stdout2 || renderanime.PixelHash(img1) != renderanime.PixelHash(clitest1.ReadPNG(t, out)) {
		t.Error("two runs differ")
	}

	// -target isolates one object: box_a matches, and the reference's box_b is missing from the model.
	code, doc, _ = clitest3.RunCompare(t, sc, ref, "-o", out, "-target", "box_a")
	if code != clicore.ExitOK || len(doc.Views[0].Regions) != 1 || doc.Views[0].Regions[0].Kind != "under" || doc.Views[0].Regions[0].Part.Object != "box_a" {
		t.Fatalf("-target box_a: %+v", doc.Views[0].Regions)
	}
}

func TestCompareDiagnostics(t *testing.T) {
	dir := t.TempDir()
	sc := clitest1.WriteTestFile(t, filepath.Join(dir, "boxes.scene.yaml"), compareBoxesScene)
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.5}\n")
	clitest3.WriteDiscReference(t, dir, "blank.png", 40, 40, 20, 20, 0.01)
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "blank.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: blank.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [20, 20]}\n")
	// An empty reference and a model larger than the frame warn, and still exit 0.
	code, doc, _ := clitest3.RunCompare(t, sculpt, ref, "-o", filepath.Join(dir, "a.png"))
	codes := map[string]int{}
	for _, d := range doc.Diagnostics {
		codes[d.Code] = d.Line
	}
	if code != clicore.ExitOK || codes[diag.CodeReferenceMask] != 4 || codes[diag.CodeReferenceClipped] != 3 {
		t.Fatalf("exit %d, diagnostics %+v", code, doc.Diagnostics)
	}

	// An anchor far outside the rectangle puts the whole model out of view: that warns, and no depth-0 region is listed.
	clitest3.WriteDiscReference(t, dir, "disc.png", 40, 40, 20, 20, 0.01, clitest1.Disc{X: 0, Y: 0, R: 0.1})
	away := clitest1.WriteTestFile(t, filepath.Join(dir, "away.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: disc.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [400, 20]}\n")
	code, doc, _ = clitest3.RunCompare(t, sculpt, away, "-o", filepath.Join(dir, "b.png"))
	if code != clicore.ExitOK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeReferenceClipped || doc.Diagnostics[0].Line != 3 || !strings.Contains(doc.Diagnostics[0].Message, "none of") {
		t.Fatalf("model out of view: exit %d, diagnostics %+v", code, doc.Diagnostics)
	}
	if v := doc.Views[0]; v.IoU != 0 || len(v.Regions) != 0 || v.RegionsOmitted != 0 {
		t.Fatalf("model out of view: %+v", v)
	}

	for _, tc := range []struct {
		name, ref string
		line      int
	}{
		{"iso", "version: 1\nviews:\n  - view: iso\n    image: blank.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [0, 0]}\n", 3},
		{"missing image", "version: 1\nviews:\n  - view: front\n    image: nope.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [0, 0]}\n", 4},
		{"rect outside", "version: 1\nviews:\n  - view: front\n    image: blank.png\n    rect: [30, 0, 20, 20]\n    metresPerPixel: 0.01\n    anchor: {pixel: [0, 0]}\n", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := clitest1.WriteTestFile(t, filepath.Join(dir, "bad.reference.yaml"), tc.ref)
			code, doc, _ := clitest3.RunCompare(t, sculpt, path)
			if code != clicore.ExitFailed || doc.OK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeReferenceInvalid || doc.Diagnostics[0].Line != tc.line {
				t.Fatalf("exit %d: %+v", code, doc.Diagnostics)
			}
		})
	}

	// Usage errors exit 2, with one JSON document.
	for _, args := range [][]string{
		{sculpt, ref, "-target", "ball"},
		{sculpt},
		{ref, sc},
	} {
		code, stdout, _ := clitest1.RunApp(t, nil, append(append([]string{"compare"}, args...), "-json")...)
		var doc clibakemaps.CompareResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitUsage || doc.OK {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// TestCompareOverlayGolden holds a tiny comparison sheet to a golden: a sphere against a disc that is offset and smaller, so the tile shows the shared, over and under colours and a region number.
func TestCompareOverlayGolden(t *testing.T) {
	dir := t.TempDir()
	clitest3.WriteDiscReference(t, dir, "front.png", 64, 36, 32, 18, 0.025, clitest1.Disc{X: 0.1, Y: 0.05, R: 0.3})
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "g.reference.yaml"), "version: 1\nviews:\n  - view: front\n    image: front.png\n    metresPerPixel: 0.025\n    anchor: {pixel: [32, 18]}\n")
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "g.sculpt.yaml"), "version: 1\nresolution: 32\nprimitives:\n  - {shape: sphere, radius: 0.35}\n")
	out := filepath.Join(dir, "g.png")
	if code, _, stderr := clitest3.RunCompare(t, sculpt, ref, "-o", out); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := clitest1.ReadPNG(t, out)
	if got.Rect.Dx() > 64 || got.Rect.Dy() > 36 {
		t.Fatalf("golden is %v", got.Rect)
	}
	goldenPath := filepath.Join("testdata", "golden", "compare.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(goldenPath, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenPath, got, clitest1.PixelTolerance)
}
