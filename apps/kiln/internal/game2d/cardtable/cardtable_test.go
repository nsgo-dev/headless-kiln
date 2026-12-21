package cardtable

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/cards"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	xdraw "golang.org/x/image/draw"
)

// small is the card the drawing tests use, so a table stays a few hundred pixels across.
var small = [2]int{60, 84}

type presetCase struct {
	name             string
	preset           string
	players, field   int
	card             [2]int
	symmetric, seats bool
}

var presetCases = []presetCase{
	{name: "solitaire", preset: PresetSolitaire},
	{name: "duel", preset: PresetDuel, symmetric: true},
	{name: "duel-1", preset: PresetDuel, field: 1, symmetric: true},
	{name: "duel-10", preset: PresetDuel, field: 10, symmetric: true},
	{name: "tabletop-1", preset: PresetTabletop, players: 1},
	{name: "tabletop", preset: PresetTabletop, symmetric: true},
	{name: "tabletop-3", preset: PresetTabletop, players: 3},
	{name: "tabletop-4", preset: PresetTabletop, players: 4, symmetric: true},
	{name: "poker-2", preset: PresetPoker, players: 2, seats: true},
	{name: "poker", preset: PresetPoker, seats: true},
	{name: "poker-9", preset: PresetPoker, players: 9, seats: true},
	{name: "solitaire-small", preset: PresetSolitaire, card: small},
	{name: "duel-small", preset: PresetDuel, card: small, symmetric: true},
	{name: "poker-small", preset: PresetPoker, card: small, players: 7, seats: true},
	{name: "poker-odd", preset: PresetPoker, card: [2]int{63, 88}, players: 5, seats: true},
}

func preset(t *testing.T, c presetCase) *Table {
	t.Helper()
	tb, err := Preset(c.preset, PresetOptions{Players: c.players, Field: c.field, Card: c.card})
	if err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
	return tb
}

// cardBox is the axis-aligned box of a card of size card turned to pose p.
func cardBox(p cards.Pose, card math2d.Vec2) (x0, y0, x1, y1 float64) {
	c, s := math.Abs(math.Cos(float64(p.Rot))), math.Abs(math.Sin(float64(p.Rot)))
	hw := (float64(card.X)*c + float64(card.Y)*s) / 2
	hh := (float64(card.X)*s + float64(card.Y)*c) / 2
	return float64(p.Pos.X) - hw, float64(p.Pos.Y) - hh, float64(p.Pos.X) + hw, float64(p.Pos.Y) + hh
}

// TestPresetsParseAndLayOut holds every preset's board file to pkg/cards: it parses and loads again and encodes to the same bytes, every slot lies inside the table without overlapping another, and every slot's layout places as many cards as the zone is sized for, turned as a fan turns them, inside the slot.
func TestPresetsParseAndLayOut(t *testing.T) {
	for _, c := range presetCases {
		tb := preset(t, c)
		doc, err := cards.ParseBoardDoc(tb.BoardYAML)
		if err != nil {
			t.Fatalf("%s: the board file does not parse: %v", c.name, err)
		}
		again, err := cards.EncodeBoardDoc(doc)
		if err != nil || !bytes.Equal(again, tb.BoardYAML) {
			t.Errorf("%s: the board file does not encode back to its bytes (%v)", c.name, err)
		}
		board, err := cards.LoadBoard(doc)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		card := board.Size()
		if want := tb.Card; card != (math2d.Vec2{X: float32(want[0]), Y: float32(want[1])}) {
			t.Errorf("%s: card size %v, want %v", c.name, card, want)
		}
		slots := board.Slots()
		if len(slots) != len(tb.Zones) {
			t.Fatalf("%s: %d slots for %d zones", c.name, len(slots), len(tb.Zones))
		}
		W, H := float32(tb.Size[0]), float32(tb.Size[1])
		for i, s := range slots {
			z := tb.Zones[i]
			if s.ID != z.ID || s.Rect != z.Area {
				t.Errorf("%s: slot %s at %v, zone %s at %v", c.name, s.ID, s.Rect, z.ID, z.Area)
			}
			r := s.Rect
			if r.X < 0 || r.Y < 0 || r.X+r.W > W || r.Y+r.H > H {
				t.Errorf("%s: %s at %v is off the %vx%v table", c.name, s.ID, r, W, H)
			}
			for _, o := range slots[:i] {
				q := o.Rect
				if r.X < q.X+q.W && q.X < r.X+r.W && r.Y < q.Y+q.H && q.Y < r.Y+r.H {
					t.Errorf("%s: %s at %v overlaps %s at %v", c.name, s.ID, r, o.ID, q)
				}
			}
			for n := 1; n <= z.Cards; n++ {
				for k, p := range s.Layout.Arrange(r, card, n, nil) {
					x0, y0, x1, y1 := cardBox(p, card)
					const eps = 1e-3
					if x0 < float64(r.X)-eps || y0 < float64(r.Y)-eps || x1 > float64(r.X+r.W)+eps || y1 > float64(r.Y+r.H)+eps {
						t.Errorf("%s: card %d of %d in %s spans (%.2f, %.2f)-(%.2f, %.2f), outside %v", c.name, k, n, s.ID, x0, y0, x1, y1, r)
					}
				}
			}
		}
	}
}

// TestPresetsSymmetric holds each player's side to the others': in a duel and an even tabletop the player across the table has every zone turned half a turn about the centre, and at a poker table seat i and seat n-i are mirror images.
func TestPresetsSymmetric(t *testing.T) {
	for _, c := range presetCases {
		tb := preset(t, c)
		W, H := float32(tb.Size[0]), float32(tb.Size[1])
		byID := map[string]Placed{}
		for _, z := range tb.Zones {
			byID[z.ID] = z
		}
		players := tb.Players()
		switch {
		case c.symmetric:
			half := len(players) / 2
			if len(players)%2 != 0 || half == 0 {
				t.Fatalf("%s: players %v", c.name, players)
			}
			for _, z := range tb.Zones {
				if z.Player == 0 || z.Player > half {
					continue
				}
				id := fmt.Sprintf("p%d.%s", z.Player+half, strings.SplitN(z.ID, ".", 2)[1])
				o, ok := byID[id]
				want := math2d.Rect{X: W - z.Area.X - z.Area.W, Y: H - z.Area.Y - z.Area.H, W: z.Area.W, H: z.Area.H}
				if !ok || o.Area != want || o.Kind != z.Kind || o.Cards != z.Cards {
					t.Errorf("%s: %s is %+v, want %s turned: %v", c.name, id, o.Area, z.ID, want)
				}
			}
		case c.seats:
			n := len(players)
			if want := max(c.players, 6*btoi(c.players == 0)); n != want {
				t.Fatalf("%s: %d seats, want %d", c.name, n, want)
			}
			for i := 1; i < n; i++ {
				a, b := byID[fmt.Sprintf("p%d.hole", i+1)], byID[fmt.Sprintf("p%d.hole", n-i+1)]
				if want := (math2d.Rect{X: W - a.Area.X - a.Area.W, Y: a.Area.Y, W: a.Area.W, H: a.Area.H}); b.Area != want {
					t.Errorf("%s: seat %d at %v is not seat %d at %v mirrored", c.name, n-i+1, b.Area, i+1, a.Area)
				}
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestPresetSizes pins the default card's tables and the presets' refusals.
func TestPresetSizes(t *testing.T) {
	for name, want := range map[string][2]int{PresetSolitaire: {2110, 1532}, PresetDuel: {2042, 1784}} {
		if tb, err := Preset(name, PresetOptions{}); err != nil || tb.Size != want || tb.Card != DefaultCard {
			t.Errorf("%s: %v, table %v, want %v", name, err, tb.Size, want)
		}
	}
	big, err := Preset(PresetDuel, PresetOptions{Card: small, Table: [2]int{900, 700}})
	if err != nil || big.Size != [2]int{900, 700} {
		t.Fatalf("a larger table: %v", err)
	}
	for _, c := range []struct {
		o    PresetOptions
		name string
		want string
	}{
		{PresetOptions{Players: 3}, PresetDuel, "seats 2 player(s), got -players 3"},
		{PresetOptions{Players: 5}, PresetTabletop, "seats 1 to 4 players"},
		{PresetOptions{Players: 1}, PresetPoker, "seats 2 to 9 players"},
		{PresetOptions{Field: 3}, PresetPoker, "has no field"},
		{PresetOptions{Field: 11}, PresetDuel, "takes 1 to 10 cards"},
		{PresetOptions{Card: [2]int{4, 4}}, PresetDuel, "under 8x8"},
		{PresetOptions{Card: small, Table: [2]int{300, 300}}, PresetSolitaire, "does not fit 300x300 with 60x84 cards (it needs at least"},
		{PresetOptions{}, "bridge", "unknown preset"},
	} {
		if _, err := Preset(c.name, c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %+v: %v, want %q", c.name, c.o, err, c.want)
		}
	}
}

func luma(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 257
}

// TestPlaymatOutlines samples the playmat at each slot's rectangle as the board holds it: the middle of its top and left edges carry the bright outline, and a few pixels outside them are darker felt.
func TestPlaymatOutlines(t *testing.T) {
	for _, c := range presetCases {
		if c.card != small {
			continue
		}
		tb := preset(t, c)
		img, err := tb.Playmat(DrawOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if img.Rect.Dx() != tb.Size[0] || img.Rect.Dy() != tb.Size[1] {
			t.Fatalf("%s: playmat %v for a %v table", c.name, img.Rect, tb.Size)
		}
		for _, z := range tb.Zones {
			r := z.Area
			mx, my := int(r.X+r.W/2), int(r.Y+r.H/2)
			for _, s := range []struct{ edge, out image.Point }{
				{image.Pt(mx, int(r.Y)), image.Pt(mx, int(r.Y)-2)},
				{image.Pt(int(r.X), my), image.Pt(int(r.X)-2, my)},
			} {
				on, off := luma(img.At(s.edge.X, s.edge.Y)), luma(img.At(s.out.X, s.out.Y))
				if on < 150 || on-off < 60 {
					t.Errorf("%s: %s edge at %v is %.0f bright, %.0f just outside at %v", c.name, z.ID, s.edge, on, off, s.out)
				}
			}
		}
	}
}

// solid is a card image of one colour.
func solid(col color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 30, 42))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col.R, col.G, col.B, col.A
	}
	return img
}

// TestPreview deals cards into a duel: a face shows on the graveyard and the first player's hand, backs on the decks and the second player's hidden hand, each at the pose the slot's layout gives its top card.
func TestPreview(t *testing.T) {
	tb := preset(t, presetCase{preset: PresetDuel, card: small})
	mat, err := tb.Playmat(DrawOptions{})
	if err != nil {
		t.Fatal(err)
	}
	red, blue := color.NRGBA{0xd0, 0x20, 0x20, 0xff}, color.NRGBA{0x20, 0x30, 0xd0, 0xff}
	deck := Deck{Faces: []image.Image{solid(red)}, Back: solid(blue)}
	a, err := tb.Preview(mat, deck)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := tb.Preview(mat, deck)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("the preview differs between runs")
	}
	card := tb.Board.Size()
	for _, c := range []struct {
		id   string
		want color.NRGBA
	}{{"p1.graveyard", red}, {"p1.hand", red}, {"p1.field", red}, {"p1.deck", blue}, {"p2.deck", blue}, {"p2.hand", blue}, {"p2.graveyard", red}} {
		var z Placed
		for _, q := range tb.Zones {
			if q.ID == c.id {
				z = q
			}
		}
		poses := z.Layout.Arrange(z.Area, card, z.Dealt, nil)
		top := poses[len(poses)-1].Pos
		if got := a.NRGBAAt(int(top.X), int(top.Y)); got != c.want {
			t.Errorf("%s: top card shows %v, want %v", c.id, got, c.want)
		}
	}
	if _, err := tb.Preview(mat, Deck{}); err == nil {
		t.Error("a preview without faces did not fail")
	}
	// Without a back, a plain one is drawn rather than nothing.
	plain, err := tb.Preview(mat, Deck{Faces: deck.Faces})
	if err != nil {
		t.Fatal(err)
	}
	p := tb.Zones[3].Layout.Arrange(tb.Zones[3].Area, card, 1, nil)[0].Pos
	if got := plain.NRGBAAt(int(p.X), int(p.Y)); got == mat.NRGBAAt(int(p.X), int(p.Y)) {
		t.Errorf("the deck shows the felt %v without a back", got)
	}
}

// thumb scales img down to fit 64x36, keeping its aspect.
func thumb(img image.Image) *image.NRGBA {
	b := img.Bounds()
	s := min(64/float64(b.Dx()), 36/float64(b.Dy()))
	out := image.NewNRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(b.Dx())*s))), max(1, int(math.Round(float64(b.Dy())*s)))))
	xdraw.CatmullRom.Scale(out, out.Rect, img, b, xdraw.Src, nil)
	return out
}

// TestDeterministicAndGolden draws each preset's playmat twice to the same pixels, and holds it, scaled to fit 64x36, and a dealt duel to goldens.
func TestDeterministicAndGolden(t *testing.T) {
	tol := gametest.GoldenTolerance{Channel: 8, MaxRatio: 0.02}
	for _, p := range PresetNames {
		tb := preset(t, presetCase{preset: p, card: small})
		a, err := tb.Playmat(DrawOptions{})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := tb.Playmat(DrawOptions{})
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("%s: the playmat differs between runs", p)
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", p+".png"), thumb(a), tol)
		if p == PresetDuel {
			deck := Deck{Faces: []image.Image{solid(color.NRGBA{0xf4, 0xec, 0xd8, 0xff}), solid(color.NRGBA{0xc9, 0x96, 0x2b, 0xff})}}
			prev, err := tb.Preview(a, deck)
			if err != nil {
				t.Fatal(err)
			}
			gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "duel-preview.png"), thumb(prev), tol)
		}
	}
}

// TestZoneList loads the sample zone list, fills in its defaults, and builds the same board again from the zone list it writes.
func TestZoneList(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "sample.cardtable.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tb, err := Load("sample.cardtable.yaml", data, [2]int{}, [2]int{})
	if err != nil {
		t.Fatal(err)
	}
	if tb.Card != [2]int{125, 175} || tb.Size != [2]int{1000, 640} {
		t.Errorf("card %v, table %v", tb.Card, tb.Size)
	}
	written, err := EncodeFile(tb.File)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load("table.cardtable.yaml", written, [2]int{}, [2]int{})
	if err != nil {
		t.Fatalf("%v\n%s", err, written)
	}
	if !bytes.Equal(again.BoardYAML, tb.BoardYAML) {
		t.Errorf("the written zone list builds another board:\n%s\n%s", again.BoardYAML, tb.BoardYAML)
	}
	if w2, _ := EncodeFile(again.File); !bytes.Equal(w2, written) {
		t.Errorf("the zone list does not round-trip:\n%s\n%s", w2, written)
	}
	if got := tb.Zones[0].DisplayLabel(); got != "Draw Pile" {
		t.Errorf("label %q", got)
	}
	// The flags' sizes replace the file's.
	if tb, err := Load("sample.cardtable.yaml", data, [2]int{100, 140}, [2]int{1200, 700}); err != nil || tb.Card != [2]int{100, 140} || tb.Size != [2]int{1200, 700} {
		t.Errorf("overridden sizes: %v", err)
	}
}

// TestZoneListErrors holds each refusal to its message and its line in the file.
func TestZoneListErrors(t *testing.T) {
	head := "version: 1\ncard_size: [60, 84]\ntable_size: [400, 300]\nzones:\n"
	for _, c := range []struct {
		src  string
		want string
		line int
	}{
		{"", "empty zone list", 0},
		{"version: 2\nzones: []\n", "unsupported zone list version 2", 1},
		{head + "  - {id: a, kind: deck, rect: [10, 10], depth: 3}\n", "depth", 5},
		{head + "  - {id: a, kind: tray, rect: [10, 10]}\n", `unknown kind "tray"`, 5},
		{head + "  - {id: a, kind: deck, rect: [10, 10]}\n  - {id: a, kind: pile, rect: [200, 10]}\n", "malformed or repeated", 6},
		{head + "  - {id: a, kind: pile, rect: [10]}\n", "rect has 1 numbers", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10, 20, 20]}\n", "too small for 1 60x84 card(s) as a pile", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10]}\n  - {id: b, kind: pile, rect: [40, 40]}\n", `overlaps zone "a"`, 6},
		{head + "  - {id: a, kind: column, rect: [10, 100]}\n", "reaches past the 400x300 table", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10], player: 10}\n", "player 10 is out of range", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10], columns: 2}\n", "has no columns", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10], grab: all}\n", `unknown grab rule "all"`, 5},
		{head + "  - {id: a, kind: row, cards: 2, rect: [10, 10], deal: 3}\n", "deals 3 cards into room for 2", 5},
		{head + "  - {id: a, kind: column, cards: 3, rect: [10, 10], deal: 2, down: 3}\n", "3 cards face down of 2 dealt", 5},
		{head + "  - {id: a, kind: pile, rect: [10, 10], accepts: [red, red]}\n", "repeated tag", 5},
		{"version: 1\nzones: []\n", "has no zones", 2},
	} {
		_, err := Load("t.cardtable.yaml", []byte(c.src), [2]int{}, [2]int{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.src, err, c.want)
			continue
		}
		if e, ok := loaderr.As(err); !ok || e.Line != c.line || e.File != "t.cardtable.yaml" {
			t.Errorf("%q: located at %+v, want line %d", c.src, e, c.line)
		}
	}
}
