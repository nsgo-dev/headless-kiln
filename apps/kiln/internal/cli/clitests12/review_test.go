package clitests12

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clireview"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
)

// sharpGearCAD is a steel gear without a chamfer or a fillet anywhere.
const sharpGearCAD = `version: 1
name: gear
units: mm
materials:
  steel: {color: '#b4b9c0', roughness: 0.35, metallic: 0.9}
parts:
  - {name: gear, material: steel, primitive: gear, teeth: 20, module: 2, thickness: 12, boreRadius: 5, chamfer: 0}
`

// spread is the range from the 5th to the 95th percentile of the brightness of tile's pixels that are not background, in sRGB steps.
func spread(img image.Image, tile image.Rectangle) int {
	bg := img.At(tile.Min.X+3, tile.Max.Y-3)
	var hist [256]int
	n := 0
	for y := tile.Min.Y; y < tile.Max.Y; y++ {
		for x := tile.Min.X; x < tile.Max.X; x++ {
			if c := img.At(x, y); c != bg {
				r, g, b, _ := c.RGBA()
				hist[(r*3+g*6+b)/10>>8]++
				n++
			}
		}
	}
	at := func(share float64) int {
		sum := 0
		for v, c := range hist {
			if sum += c; float64(sum) >= share*float64(n) {
				return v
			}
		}
		return 255
	}
	return at(0.95) - at(0.05)
}

// extent is the longer side of what tile shows beside its background, as a share of the tile.
func extent(img image.Image, tile image.Rectangle) float64 {
	bg := img.At(tile.Max.X-3, tile.Max.Y-3)
	box := image.Rectangle{Min: tile.Max, Max: tile.Min}
	for y := tile.Min.Y; y < tile.Max.Y; y++ {
		for x := tile.Min.X; x < tile.Max.X; x++ {
			if img.At(x, y) != bg {
				box = image.Rect(min(box.Min.X, x), min(box.Min.Y, y), max(box.Max.X, x+1), max(box.Max.Y, y+1))
			}
		}
	}
	return math.Max(float64(box.Dx())/float64(tile.Dx()), float64(box.Dy())/float64(tile.Dy()))
}

func TestReviewNamesTheFaults(t *testing.T) {
	dir := t.TempDir()
	gear := filepath.Join(dir, "gear.cad.yaml")
	clitest2.WriteFile(t, gear, sharpGearCAD)
	sheet := filepath.Join(dir, "gear.png")
	code, stdout, stderr := clitest1.RunCapture(t, "review", gear, "-o", sheet, "-size", "48", "-device", "cpu")
	if code != clicore.ExitOK {
		t.Fatalf("review: exit %d, stderr=%s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) > 18 || lines[0] != sheet || !strings.Contains(stdout, "1. sharp-edges") || !strings.Contains(stdout, "op: bevel") {
		t.Errorf("review of a sharp steel gear printed\n%s", stdout)
	}
	img := clitest1.ReadPNG(t, sheet)
	if got := img.Bounds().Size(); got != image.Pt(4*48+6, 3*48+4) {
		t.Errorf("sheet is %v", got)
	}

	white := filepath.Join(dir, "white egg.cad.yaml")
	clitest2.WriteFile(t, white, `version: 1
name: white
materials:
  plain: {color: '#ffffff', roughness: 0.6}
parts:
  - {name: egg, material: plain, primitive: sphere, radius: 0.5}
`)
	var doc clireview.ReviewResult
	code, stdout, stderr = clitest1.RunCapture(t, "review", white, "-o", filepath.Join(dir, "white.png"), "-size", "32", "-device", "cpu", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("review white: exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Findings) != 1 || doc.Findings[0].Code != "pure-white" || doc.PixelSHA256 == "" {
		t.Fatalf("review of a white egg found %+v", doc.Findings)
	}
	// The command can be pasted into a shell although the name has a space.
	if fix := doc.Findings[0].Fix; !strings.Contains(fix, "white egg.glb' -preset") {
		t.Errorf("the fix leaves the file name unquoted: %s", fix)
	}
}

// TestViewsShowSteelAndFillTheTile holds what the default picture is for: a metal part shows light and dark, and a three-quarter view uses its tile.
func TestViewsShowSteelAndFillTheTile(t *testing.T) {
	dir := t.TempDir()
	gear := filepath.Join(dir, "gear.cad.yaml")
	clitest2.WriteFile(t, gear, sharpGearCAD)
	tiles := filepath.Join(dir, "tiles")
	code, _, stderr := clitest1.RunCapture(t, "views", gear, "-views", "iso,orbit=70,10,orbit=30,20 on=steel zoom=2", "-o", filepath.Join(dir, "sheet.png"), "-tiles-dir", tiles, "-size", "96", "-device", "cpu")
	if code != clicore.ExitOK {
		t.Fatalf("views: exit %d, stderr=%s", code, stderr)
	}
	files, err := os.ReadDir(tiles)
	if err != nil || len(files) != 3 {
		t.Fatalf("%d tiles, %v", len(files), err)
	}
	for _, f := range files {
		img := clitest1.ReadPNG(t, filepath.Join(tiles, f.Name()))
		if got := extent(img, img.Bounds()); got < 0.8 {
			t.Errorf("%s fills %.0f %% of its tile, want at least 80 %%", f.Name(), got*100)
		}
		// The key stands in front, so the faces turned to the camera share the bright end of the scale, and the card lights the flanks that mirror the floor, so they share the dark one.
		if got := spread(img, img.Bounds()); got < 50 {
			t.Errorf("%s shows steel in %d steps of brightness, want at least 50", f.Name(), got)
		}
	}

	// Several models are rows of one sheet.
	code, stdout, stderr := clitest1.RunCapture(t, "views", gear, gear, "-views", "front,iso", "-o", filepath.Join(dir, "rows.png"), "-size", "32", "-device", "cpu", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("views of two models: exit %d, stderr=%s", code, stderr)
	}
	var doc clireview.ViewsRowsResult
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Rows) != 2 || len(doc.Rows[0].Views) != 2 {
		t.Errorf("rows %+v", doc.Rows)
	}

	// Names have spaces, two versions of a model share a file name, and an .stl without a material is drawn, and judged, in grey.
	arm := filepath.Join(t.TempDir(), "gear.cad.yaml")
	clitest2.WriteFile(t, arm, strings.ReplaceAll(sharpGearCAD, "steel", "Dark Steel"))
	both := filepath.Join(dir, "both")
	code, _, stderr = clitest1.RunCapture(t, "views", arm, arm, "-views", "orbit=30,20 on=Dark Steel zoom=2", "-o", filepath.Join(dir, "rows.png"), "-tiles-dir", both, "-size", "32", "-device", "cpu")
	if code != clicore.ExitOK {
		t.Fatalf("views of a name with a space: exit %d, stderr=%s", code, stderr)
	}
	if files, err := os.ReadDir(both); err != nil || len(files) != 2 {
		t.Errorf("two models of one name left %d tiles, %v", len(files), err)
	}
	stl := filepath.Join(dir, "gear.stl")
	if code, _, stderr := clitest1.RunCapture(t, "cad", gear, "-o", stl); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d, stderr=%s", code, stderr)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "review", stl, "-o", filepath.Join(dir, "stl.png"), "-size", "32", "-device", "cpu", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("review of an .stl: exit %d, stderr=%s", code, stderr)
	}
	var found clireview.ReviewResult
	clitest1.DecodeOne(t, stdout, &found)
	if len(found.Findings) != 0 {
		t.Errorf("review of an .stl without a material found %+v", found.Findings)
	}

	if code, _, _ := clitest1.RunCapture(t, "views", gear, gear, "-cols", "2", "-size", "32", "-device", "cpu"); code != clicore.ExitUsage {
		t.Errorf("-cols with two models: exit %d, want ExitUsage", code)
	}
	for _, args := range [][]string{{gear, gear, "-ref", "gear.reference.yaml"}, {gear, "-clip", "walk", "-draft"}, {gear, "-clip", "walk,"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"views"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("views %q: exit %d, want ExitUsage", args, code)
		}
	}
	for _, bad := range []string{"orbit=40,20 on=", "iso,sideways", "orbit=40", "orbit=40,20 zoom=0", "orbit=40,20 on=nothing"} {
		if code, _, _ := clitest1.RunCapture(t, "views", gear, "-views", bad, "-o", filepath.Join(dir, "bad.png"), "-size", "32", "-device", "cpu"); code != clicore.ExitUsage {
			t.Errorf("-views %q: exit %d, want ExitUsage", bad, code)
		}
	}
}

// TestReviewNamesThePlainSide holds that a wall with bricks on one face only is clean, and that the review names its bare back for a second pass, in the text and as plainest in the JSON.
func TestReviewNamesThePlainSide(t *testing.T) {
	dir := t.TempDir()
	wall := filepath.Join(dir, "wall.cad.yaml")
	if err := os.WriteFile(wall, []byte(`version: 1
materials: {plaster: {color: '#b8b0a0', roughness: 0.9}, brick_a: {color: '#8a4a34', roughness: 0.9}, brick_b: {color: '#6a3828', roughness: 0.9}}
parts:
  - {name: wall, material: plaster, primitive: box, size: [2, 2, 0.5], pos: [0, 1, 0]}
  - {name: bricks, material: brick_a, primitive: box, size: [0.36, 0.17, 0.1], pos: [-0.8, 0.1, 0.27], pattern: [{kind: linear, count: 5, step: [0.4, 0, 0], materials: [brick_a, brick_b]}, {kind: linear, count: 10, step: [0, 0.2, 0]}]}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"review", wall, "-o", filepath.Join(dir, "look.png"), "-size", "40", "-device", "cpu"}
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK || !strings.Contains(stdout, "plainest") || !strings.Contains(stdout, "\na. BARE: ") || !strings.Contains(stdout, "what else would a strict judge mark down first?") || !strings.Contains(stdout, "- bare-side: ") || !strings.Contains(stdout, "of the back, mostly plaster, is bare") || !strings.Contains(stdout, wall) {
		t.Errorf("exit %d\n%s%s", code, stdout, stderr)
	}
	code, stdout, stderr = clitest1.RunCapture(t, append(args, "-json")...)
	if code != clicore.ExitOK {
		t.Fatal(stdout, stderr)
	}
	var doc clireview.ReviewResult
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Findings) != 0 || len(doc.Plainest) == 0 || doc.Plainest[0].Code != review.PlainSide || doc.Plainest[0].Fix == "" {
		t.Errorf("findings %+v, plainest %+v", doc.Findings, doc.Plainest)
	}
}
