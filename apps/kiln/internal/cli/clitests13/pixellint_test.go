package clitests13

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdp"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

var pixellintDir = filepath.Join("clitests13", "testdata", "pixellint")

// pixellintColors are the flawed sprite's colours: outline, fill, a stray red, a stray dark shade, a half-transparent outline and a blend of outline and fill.
var pixellintColors = map[byte]color.NRGBA{
	'.': {},
	'K': {20, 20, 30, 255},
	'b': {110, 80, 180, 255},
	'r': {200, 40, 40, 255},
	'a': {60, 40, 120, 255},
	'h': {20, 20, 30, 128},
	'x': {65, 50, 105, 255},
}

// pixellintFlawed is a 16x9 sprite with deliberate flaws: an orphan red pixel and an anti-aliased top outline in the box, a doubled corner in the diagonal line, a half-transparent speck and a lone dark pixel.
var pixellintFlawed = []string{
	"................",
	".KKxxKK...K.....",
	".KbbbbK....K....",
	".KbrbbK....KK...",
	".KbbbbK......K..",
	".KKKKKK.......K.",
	"................",
	"..h.........a...",
	"................",
}

func drawPixelSprite(t *testing.T, rows []string) *image.NRGBA {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x := range len(row) {
			img.SetNRGBA(x, y, pixellintColors[row[x]])
		}
	}
	return img
}

func writeSpritePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// flawedSprite returns the checked-in flawed sprite's path, rewriting it under -update and otherwise holding it to pixellintFlawed.
func flawedSprite(t *testing.T) string {
	t.Helper()
	path := filepath.Join(pixellintDir, "flawed.png")
	want := drawPixelSprite(t, pixellintFlawed)
	if *clitest1.Update {
		writeSpritePNG(t, path, want)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	for y := range want.Rect.Dy() {
		for x := range want.Rect.Dx() {
			if c := color.NRGBAModel.Convert(got.At(x, y)); c != want.NRGBAAt(x, y) {
				t.Fatalf("%s at %d,%d is %v, not pixellintFlawed's %v (rerun with -update)", path, x, y, c, want.NRGBAAt(x, y))
			}
		}
	}
	return path
}

func runPixellintJSON(t *testing.T, wantCode int, args ...string) cmdp.PixellintResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"pixellint", "-json"}, args...)...)
	var doc cmdp.PixellintResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("pixellint %v: %v\n%s\n%s", args, err, stdout, stderr)
	}
	if code != wantCode {
		t.Fatalf("pixellint %v exited %d, want %d: %s\n%s", args, code, wantCode, doc.Error, stderr)
	}
	return doc
}

// TestPixellintFlawedSprite runs every rule on the flawed sprite against a GIMP palette, and holds its overlay to a golden.
func TestPixellintFlawedSprite(t *testing.T) {
	sprite := flawedSprite(t)
	overlay := filepath.Join(t.TempDir(), "overlay.png")
	doc := runPixellintJSON(t, clicore.ExitFailed, sprite, "-palette", filepath.Join(pixellintDir, "palette.gpl"), "-overlay", overlay, "-zoom", "4")
	if len(doc.Sprites) != 1 {
		t.Fatalf("%d sprites", len(doc.Sprites))
	}
	sp := doc.Sprites[0]
	if sp.Scale != 1 || !sp.ScaleDetected || sp.W != 16 || sp.H != 9 {
		t.Errorf("sprite %+v", sp)
	}
	found := map[string][]string{}
	for _, is := range sp.Issues {
		found[is.Rule] = append(found[is.Rule], fmt.Sprintf("%d,%d", is.X, is.Y))
	}
	want := map[string][]string{
		"palette":  {"3,1", "3,3"},
		"orphans":  {"3,3", "2,7", "12,7"},
		"doubles":  {"11,3"},
		"aa-edges": {"3,1", "2,7"},
	}
	for rule, at := range want {
		if strings.Join(found[rule], " ") != strings.Join(at, " ") {
			t.Errorf("%s at %v, want %v", rule, found[rule], at)
		}
	}
	for _, rule := range []string{"jaggies", "mixels", "banding"} {
		if len(found[rule]) > 0 {
			t.Errorf("%s at %v, want none", rule, found[rule])
		}
	}
	if doc.Errors != 2 || doc.Warnings != 6 || doc.OK || doc.Overlay != overlay {
		t.Errorf("errors %d, warnings %d, ok %v, overlay %q", doc.Errors, doc.Warnings, doc.OK, doc.Overlay)
	}
	f, err := os.Open(overlay)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 64, 36) {
		t.Fatalf("overlay %v, want 64x36", img.Bounds())
	}
	gametest.AssertGoldenTolerant(t, filepath.Join(pixellintDir, "overlay.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestPixellintReportGoldens holds the flawed sprite's JUnit and SARIF reports to goldens, with pixel positions as SARIF lines and columns.
func TestPixellintReportGoldens(t *testing.T) {
	sprite := flawedSprite(t)
	args := []string{sprite, "-palette", filepath.Join(pixellintDir, "palette.gpl")}
	plain, _, _ := clitest1.RunCapture(t, append([]string{"pixellint"}, args...)...)
	if plain != clicore.ExitFailed {
		t.Fatalf("pixellint exited %d, want %d", plain, clicore.ExitFailed)
	}
	for _, tc := range []struct{ format, golden string }{
		{"junit", "pixellint.junit.xml"},
		{"sarif", "pixellint.sarif.json"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			code, stdout, stderr := clitest1.RunCapture(t, append([]string{"pixellint", "-report", tc.format}, args...)...)
			if code != plain {
				t.Fatalf("exit %d with -report, %d without\n%s", code, plain, stderr)
			}
			if !strings.Contains(stderr, "pixellint: 1 sprite, 2 errors, 6 warnings") {
				t.Errorf("stderr lacks the text output:\n%s", stderr)
			}
			golden := filepath.Join(pixellintDir, tc.golden)
			if *clitest1.Update {
				if err := os.WriteFile(golden, []byte(stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(stdout, "\r\n", "\n"); got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("report differs from %s (rerun with -update):\n%s", golden, got)
			}
			switch tc.format {
			case "junit":
				assertWellFormedXML(t, []byte(stdout))
			case "sarif":
				// the double at x 11, y 3 is column 12 of line 4
				for _, s := range []string{`"startLine": 4`, `"startColumn": 12`, `"name": "flawed.png"`, `"ruleId": "doubles"`, `"helpUri": "https://nsgo.dev/kiln/docs/authoring/#pixel-art-lint"`} {
					if !strings.Contains(stdout, s) {
						t.Errorf("SARIF lacks %s", s)
					}
				}
			}
		})
	}
}

// TestPixellintSheetsAndDirectories checks sprite sheets split by -cell or by their atlas, directories of PNGs, -strict, and the usage mistakes.
func TestPixellintSheetsAndDirectories(t *testing.T) {
	dir := t.TempDir()
	clean := drawPixelSprite(t, []string{
		"........",
		".KKKKKK.",
		".KbbbbK.",
		".KbbbbK.",
		".KbbbbK.",
		".KKKKKK.",
		"........",
	})
	flawed := drawPixelSprite(t, []string{
		"........",
		".KKKKKK.",
		".KbbbbK.",
		".KbrbbK.",
		".KbbbbK.",
		".KKKKKK.",
		"........",
	})
	// a 2x1 sheet: the clean box, then the one with an orphan
	sheet := image.NewNRGBA(image.Rect(0, 0, 16, 7))
	for y := range 7 {
		for x := range 8 {
			sheet.SetNRGBA(x, y, clean.NRGBAAt(x, y))
			sheet.SetNRGBA(8+x, y, flawed.NRGBAAt(x, y))
		}
	}
	sheetPath := filepath.Join(dir, "sheet.png")
	writeSpritePNG(t, sheetPath, sheet)
	doc := runPixellintJSON(t, clicore.ExitOK, sheetPath, "-cell", "8x7")
	if len(doc.Sprites) != 2 || doc.Sprites[0].Name != "cell 0,0" || len(doc.Sprites[0].Issues) != 0 || doc.Sprites[1].Name != "cell 1,0" || len(doc.Sprites[1].Issues) != 1 {
		t.Fatalf("cells %+v", doc.Sprites)
	}
	if is := doc.Sprites[1].Issues[0]; is.Rule != "orphans" || is.X != 11 || is.Y != 3 {
		t.Errorf("the orphan is %+v, want at 11,3 on the sheet", is)
	}
	// warnings fail only with -strict
	runPixellintJSON(t, clicore.ExitFailed, sheetPath, "-cell", "8x7", "-strict")

	atlas := filepath.Join(dir, "sheet.json")
	if err := os.WriteFile(atlas, []byte(`{"image":"sheet.png","frames":[{"name":"idle","x":0,"y":0,"w":8,"h":7},{"name":"hurt","x":8,"y":0,"w":8,"h":7}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sarif := filepath.Join(dir, "out", "pixellint.sarif")
	doc = runPixellintJSON(t, clicore.ExitOK, atlas, "-rules", "orphans,doubles", "-report", "sarif", "-report-out", sarif)
	if len(doc.Sprites) != 2 || doc.Sprites[1].Name != "hurt" || len(doc.Sprites[1].Issues) != 1 || len(doc.Rules) != 2 {
		t.Fatalf("atlas %+v", doc)
	}
	if data, err := os.ReadFile(sarif); err != nil || !bytes.Contains(data, []byte(`"fullyQualifiedName": "sheet.png/hurt"`)) {
		t.Errorf("SARIF does not name the frame (%v):\n%s", err, data)
	}

	set := filepath.Join(dir, "set")
	if err := os.MkdirAll(filepath.Join(set, "enemies"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSpritePNG(t, filepath.Join(set, "hero.png"), clean)
	writeSpritePNG(t, filepath.Join(set, "enemies", "slime.png"), flawed)
	doc = runPixellintJSON(t, clicore.ExitOK, set)
	if len(doc.Sprites) != 2 || filepath.Base(doc.Sprites[0].File) != "slime.png" || filepath.Base(doc.Sprites[1].File) != "hero.png" || doc.Warnings != 1 {
		t.Fatalf("directory %+v", doc.Sprites)
	}
	code, stdout, _ := clitest1.RunCapture(t, "pixellint", set)
	if code != clicore.ExitOK || !strings.Contains(stdout, "slime.png: 8x7, art pixels 1x detected, 3 colours, 1 issue") || !strings.Contains(stdout, "3,3: warning orphans: lone #c82828 pixel") {
		t.Errorf("text output:\n%s", stdout)
	}

	for _, bad := range [][]string{
		{set, "-overlay", filepath.Join(dir, "o.png")},
		{sheetPath, "-scale", "1.5"},
		{sheetPath, "-rules", "orphans,typo"},
		{sheetPath, "-cell", "5x7"},
		{sheetPath, "-zoom", "4"},
		{sheetPath, "-report", "sarif", "-json"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"pixellint"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("pixellint %v exited %d, want %d\n%s", bad, code, clicore.ExitUsage, stderr)
		}
	}
	// A file that cannot be read is a failure, not a wrong call.
	broken := filepath.Join(dir, "broken.png")
	if err := os.WriteFile(broken, []byte("not a PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, unread := range [][]string{
		{filepath.Join(dir, "missing.png")},
		{filepath.Join(dir, "notes.txt")},
		{broken},
		{sheetPath, "-palette", filepath.Join(dir, "missing.gpl")},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"pixellint"}, unread...)...); code != clicore.ExitFailed {
			t.Errorf("pixellint %v exited %d, want %d\n%s", unread, code, clicore.ExitFailed, stderr)
		}
	}
}
