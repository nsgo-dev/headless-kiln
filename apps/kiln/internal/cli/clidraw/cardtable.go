package clidraw

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cardface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cardtable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// CardtableCommand lays out a card game's table as an NSGo Game board file and draws its playmat.
var CardtableCommand = &cliassemble2.Command{
	Name:    "cardtable",
	Args:    "[zones.cardtable.yaml]",
	Summary: "Lay out a card game's table as an NSGo Game board file (pkg/cards BoardDoc) from a preset (solitaire, duel, tabletop, poker) or a zone list, and draw its playmat at the slot rectangles the board's layouts use: felt, per-player areas, card-sized slots and labels, with an optional preview dealing kiln cardface images into the slots",
	Define:  defineCardtable,
}

// Names kiln cardtable writes in its output directory.
const (
	CardtableBoardFile   = "board.yaml"
	CardtableZonesFile   = "table.cardtable.yaml"
	CardtablePlaymatFile = "playmat.png"
	CardtablePreviewFile = "preview.png"
)

// CardtableResult is kiln cardtable's -json document.
type CardtableResult struct {
	clicore.JSONResult
	Preset      string             `json:"preset,omitempty"`
	Zones       string             `json:"zones,omitempty"` // the zone list read, without -preset
	OutDir      string             `json:"outDir,omitempty"`
	Board       string             `json:"board,omitempty"`
	ZonesOut    string             `json:"zonesOut,omitempty"`
	Playmat     string             `json:"playmat,omitempty"`
	Preview     string             `json:"preview,omitempty"`
	CardSize    [2]int             `json:"cardSize"`
	TableSize   [2]int             `json:"tableSize"`
	Players     []int              `json:"players,omitempty"`
	Slots       []CardtableSlot    `json:"slots,omitempty"`
	PixelHash   string             `json:"pixelHash,omitempty"`
	PreviewHash string             `json:"previewHash,omitempty"`
	Cards       []string           `json:"cards,omitempty"` // the faces -with-cards dealt from, by file name
	Areas       map[int][4]float32 `json:"areas,omitempty"`
	GOARCH      string             `json:"goarch"`
}

// CardtableSlot is one slot of the board kiln cardtable wrote, as the parsed board file holds it.
type CardtableSlot struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Label    string     `json:"label"`
	Player   int        `json:"player,omitempty"`
	Rect     [4]float32 `json:"rect"`
	Layout   string     `json:"layout"`
	Cards    int        `json:"cards"`
	Capacity int        `json:"capacity,omitempty"`
	Grab     string     `json:"grab"`
	Hidden   bool       `json:"hidden,omitempty"`
	Dealt    int        `json:"dealt"`
}

func defineCardtable(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		preset, outDir, withCards, felt string
		players, field                  int
		jsonOut                         bool
		cardSize                        = clicore.Size{W: cardface.DefaultWidth, H: cardface.DefaultHeight}
		tableSize                       clicore.Size
	)
	fs.StringVar(&preset, "preset", "", "table `name` to lay out without a zone list: "+strings.Join(cardtable.PresetNames, ", "))
	fs.IntVar(&players, "players", 0, "`count` of players for -preset: duel 2, tabletop 1 to 4 (default 2), poker 2 to 9 (default 6)")
	fs.IntVar(&field, "field", 0, "`cards` in each player's field row for -preset duel (default 5) or tabletop (default 4)")
	fs.Var(&cardSize, "card-size", "card `N|WxH` in board units, which are playmat pixels; the default is kiln cardface's face, so its images fill the slots (a zone list's card_size unless set)")
	fs.Var(&tableSize, "table-size", "table and playmat `N|WxH` in pixels (default the smallest table that holds the preset, or the zone list's table_size, else its zones' extent)")
	fs.StringVar(&withCards, "with-cards", "", "kiln cardface output `directory` to deal into the slots as preview.png: its <id>.png faces in name order and back.png for face-down cards")
	fs.StringVar(&felt, "felt", "#1f5e3d", "playmat felt `colour`, '#rrggbb'")
	fs.StringVar(&outDir, "o", "", "output `directory` for board.yaml, table.cardtable.yaml, playmat.png and preview.png (default out/<preset or zone list>-table)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) > 1 {
			return clicore.Usagef("cardtable takes at most one zone list, got %d arguments", len(args))
		}
		if (preset == "") == (len(args) == 0) {
			return clicore.Usagef("cardtable needs either -preset (%s) or a zone list, not both", strings.Join(cardtable.PresetNames, ", "))
		}
		if preset != "" && !slices.Contains(cardtable.PresetNames, preset) {
			return clicore.Usagef("-preset %q: want %s", preset, strings.Join(cardtable.PresetNames, ", "))
		}
		if len(args) == 1 && (set["players"] || set["field"]) {
			return clicore.Usagef("-players and -field shape a -preset; a zone list places its own zones")
		}
		if players < 0 || field < 0 {
			return clicore.Usagef("-players and -field must not be negative")
		}
		feltColor, err := localize.ParseColor(felt)
		if err != nil || feltColor.A != 255 {
			return clicore.Usagef("-felt %q: want an opaque '#rrggbb' colour", felt)
		}
		doc := CardtableResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cardtable", Diagnostics: []diag.Diagnostic{}},
			Preset:     preset,
			GOARCH:     runtime.GOARCH,
		}
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}
		var card, table [2]int
		if set["card-size"] || len(args) == 0 {
			card = [2]int{cardSize.W, cardSize.H}
		}
		if set["table-size"] {
			table = [2]int{tableSize.W, tableSize.H}
		}

		var t *cardtable.Table
		name := preset
		if preset != "" {
			if t, err = cardtable.Preset(preset, cardtable.PresetOptions{Players: players, Field: field, Card: card, Table: table}); err != nil {
				return clicore.Usagef("%v", err)
			}
		} else {
			path := args[0]
			doc.Zones = path
			name = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".cardtable")
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if t, err = cardtable.Load(path, data, card, table); err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					return clicore.Usagef("%v", err)
				}
				d.File = path
				doc.Diagnostics = append(doc.Diagnostics, d)
				return finish()
			}
		}

		var deck cardtable.Deck
		if withCards != "" {
			if deck, doc.Cards, err = readCardfaceDir(withCards); err != nil {
				return clicore.Usagef("-with-cards: %v", err)
			}
		}
		mat, err := t.Playmat(cardtable.DrawOptions{Felt: feltColor})
		if err != nil {
			return err
		}
		if outDir == "" {
			outDir = filepath.Join("out", name+"-table")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		zones, err := cardtable.EncodeFile(t.File)
		if err != nil {
			return err
		}
		doc.OutDir = outDir
		doc.Board = filepath.Join(outDir, CardtableBoardFile)
		doc.ZonesOut = filepath.Join(outDir, CardtableZonesFile)
		doc.Playmat = filepath.Join(outDir, CardtablePlaymatFile)
		for path, data := range map[string][]byte{doc.Board: t.BoardYAML, doc.ZonesOut: zones} {
			if err := mediaexr.WriteFileAtomic(path, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
				return err
			}
		}
		if err := mediaexr.WritePNG(doc.Playmat, mat); err != nil {
			return err
		}
		doc.PixelHash = cardface.PixelHash(mat)
		if withCards != "" {
			prev, err := t.Preview(mat, deck)
			if err != nil {
				return clicore.Usagef("-with-cards: %v", err)
			}
			doc.Preview = filepath.Join(outDir, CardtablePreviewFile)
			if err := mediaexr.WritePNG(doc.Preview, prev); err != nil {
				return err
			}
			doc.PreviewHash = cardface.PixelHash(prev)
		}
		doc.CardSize, doc.TableSize, doc.Players = t.Card, t.Size, t.Players()
		for _, p := range doc.Players {
			if doc.Areas == nil {
				doc.Areas = map[int][4]float32{}
			}
			r, _ := t.PlayerArea(p)
			doc.Areas[p] = [4]float32{r.X, r.Y, r.W, r.H}
		}
		for i, z := range t.Zones {
			sd := t.Doc.Slots[i]
			layout := "grid"
			switch {
			case sd.Layout.Fan != nil:
				layout = "fan"
			case sd.Layout.Stack != nil:
				layout = "stack"
			}
			doc.Slots = append(doc.Slots, CardtableSlot{ID: z.ID, Kind: z.Kind, Label: z.DisplayLabel(), Player: z.Player, Rect: [4]float32{z.Area.X, z.Area.Y, z.Area.W, z.Area.H}, Layout: layout, Cards: z.Cards, Capacity: z.Capacity, Grab: z.Grab, Hidden: z.Hidden, Dealt: z.Dealt})
		}
		if !jsonOut {
			fmt.Fprintf(a.Stdout, "%d slot(s) for %dx%d cards on a %dx%d table -> %s\n", len(t.Zones), t.Card[0], t.Card[1], t.Size[0], t.Size[1], outDir)
		}
		return finish()
	}
}

// readCardfaceDir reads a kiln cardface output directory: every <id>.png face in name order, leaving out back.png, the atlas and print sheets, and back.png when it is there.
func readCardfaceDir(dir string) (cardtable.Deck, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return cardtable.Deck{}, nil, err
	}
	var d cardtable.Deck
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(n), ".png") {
			continue
		}
		id := strings.TrimSuffix(n, filepath.Ext(n))
		if id == cardface.NameAtlas || strings.HasPrefix(id, "print-") {
			continue
		}
		img, _, err := cardface.LoadImage(filepath.Join(dir, n), 0, 0)
		if err != nil {
			return cardtable.Deck{}, nil, err
		}
		if id == cardface.NameBack {
			d.Back = img
			continue
		}
		d.Faces = append(d.Faces, img)
		names = append(names, n)
	}
	if len(d.Faces) == 0 {
		return cardtable.Deck{}, nil, fmt.Errorf("%s holds no card faces; write some with kiln cardface", dir)
	}
	return d, names, nil
}
