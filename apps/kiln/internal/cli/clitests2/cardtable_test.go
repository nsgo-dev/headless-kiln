package clitests2

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/cards"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// cardtableData and cardfaceSet are the engines' samples, read from internal/cli.
var (
	cardtableData = filepath.Join("..", "game2d", "cardtable", "testdata")
	cardfaceSet   = filepath.Join("..", "game2d", "cardface", "testdata", "starter.yaml")
)

func runCardtable(t *testing.T, wantCode int, args ...string) clidraw.CardtableResult {
	t.Helper()
	args = append([]string{"cardtable"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.CardtableResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != wantCode || doc.OK != (wantCode == clicore.ExitOK) {
		t.Fatalf("kiln %s: exit %d, want %d %+v\n%s", strings.Join(args, " "), code, wantCode, doc, stderr)
	}
	return doc
}

func pngDims(t *testing.T, path string) (int, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height
}

// TestCardtableEndToEnd draws kiln cardface's faces for the sample deck and deals them onto a duel table at the faces' own size: the board file is one pkg/cards loads, with the slots the report lists, the playmat and the preview are the table's size, and a second run writes the same bytes.
func TestCardtableEndToEnd(t *testing.T) {
	root := t.TempDir()
	faces := filepath.Join(root, "faces")
	if code, _, stderr := clitest1.RunCapture(t, "cardface", cardfaceSet, "-cards", "strike,defend,prepare", "-o", faces); code != clicore.ExitOK {
		t.Fatalf("kiln cardface: exit %d\n%s", code, stderr)
	}
	var docs [2]clidraw.CardtableResult
	for i := range docs {
		docs[i] = runCardtable(t, clicore.ExitOK, "-preset", "duel", "-with-cards", faces, "-o", filepath.Join(root, "run"+string(rune('a'+i))), "-json")
	}
	doc := docs[0]
	if doc.CardSize != [2]int{250, 350} || doc.TableSize != [2]int{2042, 1784} || !slices.Equal(doc.Players, []int{1, 2}) || len(doc.Slots) != 8 || doc.PixelHash == "" || doc.PreviewHash == "" {
		t.Fatalf("report %+v", doc)
	}
	if !slices.Equal(doc.Cards, []string{"defend.png", "prepare.png", "strike.png"}) {
		t.Errorf("dealt from %v, want the faces in name order without back.png", doc.Cards)
	}
	data, err := os.ReadFile(doc.Board)
	if err != nil {
		t.Fatal(err)
	}
	board, err := cards.ParseBoardDoc(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Slots) != len(doc.Slots) || board.CardSize != (cards.SizeDoc{W: 250, H: 350}) {
		t.Fatalf("board %+v", board)
	}
	for i, s := range board.Slots {
		r := doc.Slots[i].Rect
		if s.ID != doc.Slots[i].ID || s.Rect != (cards.RectDoc{X: r[0], Y: r[1], W: r[2], H: r[3]}) {
			t.Errorf("slot %s at %+v, reported %s at %v", s.ID, s.Rect, doc.Slots[i].ID, r)
		}
	}
	if s := doc.Slots[0]; s.ID != "p1.hand" || s.Kind != "hand" || s.Layout != "fan" || s.Player != 1 || s.Label != "Hand" {
		t.Errorf("first slot %+v", s)
	}
	for _, p := range []string{doc.Playmat, doc.Preview} {
		if w, h := pngDims(t, p); w != 2042 || h != 1784 {
			t.Errorf("%s is %dx%d", p, w, h)
		}
	}
	files, _ := os.ReadDir(doc.OutDir)
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
		a, _ := os.ReadFile(filepath.Join(doc.OutDir, f.Name()))
		b, err := os.ReadFile(filepath.Join(docs[1].OutDir, f.Name()))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f.Name())
		}
	}
	if !slices.Equal(names, []string{clidraw.CardtableBoardFile, clidraw.CardtablePlaymatFile, clidraw.CardtablePreviewFile, clidraw.CardtableZonesFile}) {
		t.Errorf("wrote %v", names)
	}

	// The zone list it wrote builds the same board again.
	again := runCardtable(t, clicore.ExitOK, doc.ZonesOut, "-o", filepath.Join(root, "again"), "-json")
	b2, _ := os.ReadFile(again.Board)
	if !bytes.Equal(b2, data) || again.PixelHash != doc.PixelHash {
		t.Errorf("the written zone list builds another table: %+v", again)
	}
}

// TestCardtableZoneList lays out the sample zone list, with the flags' sizes replacing the file's, and the presets with their options.
func TestCardtableZoneList(t *testing.T) {
	root := t.TempDir()
	doc := runCardtable(t, clicore.ExitOK, filepath.Join(cardtableData, "sample.cardtable.yaml"), "-o", filepath.Join(root, "sample"), "-json")
	if doc.CardSize != [2]int{125, 175} || doc.TableSize != [2]int{1000, 640} || len(doc.Slots) != 5 || doc.Zones == "" || doc.Preview != "" {
		t.Errorf("report %+v", doc)
	}
	doc = runCardtable(t, clicore.ExitOK, filepath.Join(cardtableData, "sample.cardtable.yaml"), "-card-size", "100x140", "-table-size", "1100x700", "-o", filepath.Join(root, "sized"), "-json")
	if doc.CardSize != [2]int{100, 140} || doc.TableSize != [2]int{1100, 700} {
		t.Errorf("sizes %v %v", doc.CardSize, doc.TableSize)
	}
	doc = runCardtable(t, clicore.ExitOK, "-preset", "poker", "-players", "8", "-card-size", "63x88", "-felt", "#203a6b", "-o", filepath.Join(root, "poker"), "-json")
	if len(doc.Players) != 8 || len(doc.Slots) != 11 {
		t.Errorf("poker %+v", doc)
	}
	if w, h := pngDims(t, doc.Playmat); w != doc.TableSize[0] || h != doc.TableSize[1] {
		t.Errorf("playmat %dx%d for %v", w, h, doc.TableSize)
	}
	doc = runCardtable(t, clicore.ExitOK, "-preset", "tabletop", "-players", "3", "-field", "3", "-card-size", "63x88", "-o", filepath.Join(root, "tabletop"), "-json")
	if !slices.Equal(doc.Players, []int{1, 2, 3}) || len(doc.Slots) != 9 {
		t.Errorf("tabletop %+v", doc)
	}
}

// TestCardtableErrors holds the usage errors to exit 2, and a bad zone list to a located diagnostic.
func TestCardtableErrors(t *testing.T) {
	root := t.TempDir()
	bad := filepath.Join(root, "bad.cardtable.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nzones:\n  - {id: a, kind: pile, rect: [10, 10]}\n  - {id: b, kind: pile, rect: [40, 40]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runCardtable(t, clicore.ExitFailed, bad, "-o", filepath.Join(root, "bad"), "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 4 || doc.Diagnostics[0].File != bad || !strings.Contains(doc.Diagnostics[0].Message, "overlaps") {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
	empty := filepath.Join(root, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{},
		{"-preset", "duel", bad},
		{"-preset", "bridge"},
		{bad, "-players", "2"},
		{bad, "b.yaml"},
		{"-preset", "duel", "-players", "3"},
		{"-preset", "solitaire", "-field", "3"},
		{"-preset", "duel", "-felt", "green"},
		{"-preset", "duel", "-card-size", "60x84", "-table-size", "200x200"},
		{"-preset", "duel", "-card-size", "60x84", "-with-cards", empty, "-o", filepath.Join(root, "x")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"cardtable"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln cardtable %v: exit %d, want usage", args, code)
		}
	}
}
