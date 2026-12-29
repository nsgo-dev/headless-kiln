package clitests13

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cardface"
)

// cardfaceData is the engine's sample deck, layout, string table and art, read from internal/cli.
var cardfaceData = filepath.Join("..", "game2d", "cardface", "testdata")

func runCardface(t *testing.T, wantCode int, args ...string) clidraw.CardfaceResult {
	t.Helper()
	args = append([]string{"cardface"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.CardfaceResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != wantCode || doc.OK != (wantCode == clicore.ExitOK) {
		t.Fatalf("kiln %s: exit %d, want %d %+v\n%s", strings.Join(args, " "), code, wantCode, doc, stderr)
	}
	return doc
}

// TestCardfaceEndToEnd draws the sample deck through kiln itself, with art from images and a CAD model rendered on the cpu device, an atlas and print sheets: every card has its file, the atlas names every card, a missing picture is a located warning, and a second run writes the same bytes.
func TestCardfaceEndToEnd(t *testing.T) {
	root := t.TempDir()
	var docs [2]clidraw.CardfaceResult
	for i := range docs {
		out := filepath.Join(root, "run"+string(rune('a'+i)))
		docs[i] = runCardface(t, clicore.ExitOK, filepath.Join(cardfaceData, "starter.yaml"), "-layout", filepath.Join(cardfaceData, "sample.cardface.yaml"), "-o", out, "-atlas", "-print", "-dpi", "150", "-json")
	}
	doc := docs[0]
	if doc.Locale != "en" || doc.Device != "cpu" || len(doc.Cards) != 5 || doc.Back == "" || doc.Print == nil || len(doc.Print.Faces) != 2 || len(doc.Print.Backs) != 2 {
		t.Fatalf("report %+v", doc)
	}
	var ids []string
	for i, c := range doc.Cards {
		ids = append(ids, c.ID)
		if c.File != c.ID+".png" || c.PixelHash == "" || c.PixelHash != docs[1].Cards[i].PixelHash {
			t.Errorf("card %+v, second run %s", c, docs[1].Cards[i].PixelHash)
		}
		if w, h := pngSize(t, filepath.Join(doc.OutDir, c.File)); w != 250 || h != 350 {
			t.Errorf("%s is %dx%d", c.File, w, h)
		}
	}
	if !slices.Equal(ids, []string{"strike", "strike_plus", "defend", "prepare", "cataclysm"}) {
		t.Errorf("cards %v, want the deck's order", ids)
	}
	if doc.Cards[2].Art != "art/shield.cad.yaml" || doc.Cards[2].ArtMissing {
		t.Errorf("the model art did not render: %+v", doc.Cards[2])
	}
	var missing []diag.Diagnostic
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Info {
			missing = append(missing, d)
		}
	}
	if len(missing) != 1 || missing[0].Code != diag.CodeCardfaceArtMissing || missing[0].Object != "cataclysm" || missing[0].Line != 9 || !strings.HasSuffix(missing[0].File, "sample.cardface.yaml") {
		t.Errorf("findings %v, want cataclysm's missing art at the layout's line 9", missing)
	}

	data, err := os.ReadFile(doc.AtlasData)
	if err != nil {
		t.Fatal(err)
	}
	var atlas struct {
		Image   string `json:"image"`
		Sprites []struct {
			Name  string `json:"name"`
			Frame struct{ W, H int }
		} `json:"sprites"`
	}
	if err := json.Unmarshal(data, &atlas); err != nil {
		t.Fatal(err)
	}
	var packed []string
	for _, s := range atlas.Sprites {
		packed = append(packed, s.Name)
		if s.Frame.W != 250 || s.Frame.H != 350 {
			t.Errorf("atlas %s is %dx%d", s.Name, s.Frame.W, s.Frame.H)
		}
	}
	slices.Sort(packed)
	if atlas.Image != "atlas.png" || !slices.Equal(packed, []string{"back", "cataclysm", "defend", "prepare", "strike", "strike_plus"}) {
		t.Errorf("atlas %s holds %v", atlas.Image, packed)
	}
	// 63x88 mm at 150 dpi on A4 with 3 mm of bleed is a grid of two by two, so five cards take two pages.
	if p := doc.Print; p.Columns != 2 || p.Rows != 2 || p.CardPx != [2]int{372, 520} || p.BleedPx != 18 {
		t.Errorf("print %+v", p)
	}
	if w, h := pngSize(t, doc.Print.Faces[0]); w != 1240 || h != 1754 {
		t.Errorf("print page is %dx%d", w, h)
	}
	files, _ := os.ReadDir(doc.OutDir)
	for _, f := range files {
		a, _ := os.ReadFile(filepath.Join(doc.OutDir, f.Name()))
		b, err := os.ReadFile(filepath.Join(docs[1].OutDir, f.Name()))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f.Name())
		}
	}
}

// TestCardfaceFindings fails on text that overflows its box and on a bad layout, each located in the layout, and draws the built-in layout from the deck alone.
func TestCardfaceFindings(t *testing.T) {
	root := t.TempDir()
	tight := filepath.Join(root, "tight.cardface.yaml")
	if err := os.WriteFile(tight, []byte("version: 1\nboxes:\n  - {name: rules, text: '{rules}', rect: [20, 200, 60, 16], size: [10, 12]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runCardface(t, clicore.ExitFailed, filepath.Join(cardfaceData, "starter.yaml"), "-layout", tight, "-cards", "strike", "-o", filepath.Join(root, "tight"), "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeCardfaceOverflow || doc.Diagnostics[0].Line != 3 || doc.Diagnostics[0].Field != "boxes[0]" || !doc.Cards[0].Boxes[0].Overflow {
		t.Errorf("overflow %+v", doc)
	}

	bad := filepath.Join(root, "bad.cardface.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nboxes:\n  - {text: '{cots}', rect: [0, 0, 40, 40]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc = runCardface(t, clicore.ExitFailed, filepath.Join(cardfaceData, "starter.yaml"), "-layout", bad, "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 3 || doc.Diagnostics[0].File != bad || len(doc.Cards) != 0 {
		t.Errorf("layout error %+v", doc)
	}

	doc = runCardface(t, clicore.ExitOK, filepath.Join(cardfaceData, "starter.yaml"), "-cards", "strike,prepare", "-o", filepath.Join(root, "builtin"), "-json")
	if doc.Layout != "builtin" || len(doc.Cards) != 2 || doc.Cards[0].Boxes[0].Text != "card.strike" || doc.Cards[0].ArtMissing {
		t.Errorf("built-in layout %+v", doc)
	}

	// A key the card set does not take is answered with the ones it does, at each level.
	wrong := filepath.Join(root, "wrong.yaml")
	clitest1.WriteTestFile(t, wrong, "version: 1\ncards:\n  - {id: strike, name: Strike, effects: [{op: damage, amount: 6}]}\n")
	doc = runCardface(t, clicore.ExitFailed, wrong, "-o", filepath.Join(root, "wrong"), "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Line != 3 || !strings.Contains(doc.Diagnostics[0].Fix, "effect: op, args") || !strings.Contains(doc.Diagnostics[0].Fix, "card: id, name, cost") || !strings.Contains(doc.Diagnostics[0].Fix, "kiln spec cardset") {
		t.Errorf("card set error %+v", doc.Diagnostics)
	}

	// The example of kiln spec cardset is a card set kiln cardface draws.
	format, err := cardface.CardSetFormat()
	if err != nil {
		t.Fatal(err)
	}
	example := filepath.Join(root, "example.cards.yaml")
	clitest1.WriteTestFile(t, example, format.Example)
	doc = runCardface(t, clicore.ExitOK, example, "-o", filepath.Join(root, "example"), "-json")
	if len(doc.Cards) != 2 {
		t.Errorf("the example of kiln spec cardset draws %+v", doc.Cards)
	}

	code, stdout, _ := clitest1.RunCapture(t, "cardface", "-spec")
	if code != clicore.ExitOK || !strings.Contains(stdout, "kiln cardface: *.cardface.yaml") {
		t.Errorf("-spec: exit %d\n%s", code, stdout)
	}
	for _, args := range [][]string{{}, {"a.yaml", "b.yaml"}, {"x.yaml", "-bleed", "3furlongs"}, {"x.yaml", "-atlas-format", "nope"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"cardface"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln cardface %v: exit %d, want usage", args, code)
		}
	}
}
