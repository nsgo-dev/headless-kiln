// Package cardtable lays a card game's table out as an NSGo Game board, the cards.BoardDoc that pkg/cards loads, from a preset or a zone list, and draws its playmat at the rectangles the board's own layouts give, with an optional preview that deals kiln cardface images into the slots. It backs kiln cardtable.
package cardtable

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/cards"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"go.yaml.in/yaml/v3"
)

// FormatVersion is the zone list version this package reads and writes.
const FormatVersion = 1

// Zone kinds, each a pkg/cards layout sized for the card.
const (
	KindDeck   = "deck"   // a face-down draw pile: a Stack whose cards step down and right, grabbed from the top; a negative offset would leave the slot (nsgo-game#4253)
	KindPile   = "pile"   // a face-up pile, such as a discard or a foundation: a Stack, spread to the right when it shows several cards
	KindColumn = "column" // a cascade whose cards all show, as a solitaire tableau: a Stack stepping down
	KindHand   = "hand"   // a hand held in a fan: a Fan
	KindRow    = "row"    // a row of card cells, such as a field or community cards: a Grid
)

// Kinds lists the zone kinds.
var Kinds = []string{KindDeck, KindPile, KindColumn, KindHand, KindRow}

// Grab rules a zone list writes; any is the pkg/cards default, which a board file writes by leaving grab out.
const (
	GrabAny  = "any"
	GrabTop  = "top"
	GrabNone = "none"
)

// MaxPlayers is the highest player number a zone may name.
const MaxPlayers = 9

// MaxCards bounds a zone's cards, columns and deal.
const MaxCards = 104

// zoneID is what a zone id must look like, so it names a slot and a file cleanly.
var zoneID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

const fixZones = "write the zone list as version: 1 YAML with a zones list of id, kind and rect"

// File is a zone list: the table's card size and size, which kiln's -card-size and -table-size override, and its zones, bottom first.
//
//	version: 1
//	card_size: [250, 350]
//	zones:
//	  - {id: draw, kind: deck, rect: [60, 60]}
//	  - {id: p1.hand, kind: hand, player: 1, rect: [400, 900], cards: 7}
type File struct {
	Version   int    `yaml:"version"`
	CardSize  []int  `yaml:"card_size,flow,omitempty"`
	TableSize []int  `yaml:"table_size,flow,omitempty"`
	Zones     []Zone `yaml:"zones"`
}

// Zone is one slot of the board and what kiln draws for it. Rect is [x, y] or [x, y, w, h] in board units, which are playmat pixels; a missing or smaller size is the least that holds Cards cards of the kind.
type Zone struct {
	ID       string    `yaml:"id"`
	Kind     string    `yaml:"kind"`
	Label    string    `yaml:"label,omitempty"`
	Player   int       `yaml:"player,omitempty"`
	Rect     []float64 `yaml:"rect,flow"`
	Cards    int       `yaml:"cards,omitempty"`
	Columns  int       `yaml:"columns,omitempty"`
	Deal     *int      `yaml:"deal,omitempty"`
	Down     int       `yaml:"down,omitempty"`
	Hidden   bool      `yaml:"hidden,omitempty"`
	Accepts  []string  `yaml:"accepts,flow,omitempty"`
	Capacity int       `yaml:"capacity,omitempty"`
	Grab     string    `yaml:"grab,omitempty"`
}

// Placed is a zone as the board holds it: its defaults filled in, its slot's rectangle (Area) and layout read back from the parsed board file, and Dealt, how many cards the preview puts in it.
type Placed struct {
	Zone
	Area   math2d.Rect
	Layout cards.Layout
	Slot   *cards.Slot
	Dealt  int
}

// Table is a laid-out card table: the card and table sizes in board units, which are the playmat's pixels; its zones; File, the zone list with every default written out, which builds this table again; Doc and Board, the board file parsed back and the board pkg/cards loads from it; and BoardYAML, the board file as cards.EncodeBoardDoc writes it.
type Table struct {
	Card      [2]int
	Size      [2]int
	Zones     []Placed
	File      *File
	Doc       *cards.BoardDoc
	Board     *cards.Board
	BoardYAML []byte
}

// metrics are a table's spacings, all scaled from the card so a smaller card gives the same table smaller.
type metrics struct {
	cw, ch     float64
	margin     float64 // from the table's edge to the zones
	gap        float64 // between zone groups
	cell       float64 // between the cells of a row
	pad        float64 // a player's area beyond their zones
	deckStep   float64 // between a deck's cards
	pileStep   float64 // between the cards of a spread pile
	columnStep float64 // between a column's cards
	arc, sag   float64 // a hand's fan
	radius     float64 // a card's corner
	line       float64 // outline width
}

func metricsOf(card [2]int) metrics {
	cw, ch := float64(card[0]), float64(card[1])
	return metrics{
		cw: cw, ch: ch,
		margin:     math.Round(0.24 * cw),
		gap:        math.Round(0.16 * cw),
		cell:       math.Round(0.08 * cw),
		pad:        math.Round(0.06 * cw),
		deckStep:   max(1, math.Round(0.012*cw)),
		pileStep:   math.Round(0.2 * cw),
		columnStep: math.Round(0.16 * ch),
		arc:        16,
		sag:        math.Round(0.04 * ch),
		radius:     cw * 12 / 250,
		line:       max(1, math.Round(cw/125)),
	}
}

// defaults fills in what a zone leaves out: its card count, columns, deal and grab rule.
func (z *Zone) defaults() {
	if z.Cards == 0 {
		z.Cards = map[string]int{KindDeck: 5, KindPile: 1, KindColumn: 13, KindHand: 7, KindRow: 1}[z.Kind]
	}
	if z.Kind == KindRow && z.Columns == 0 {
		z.Columns = z.Cards
	}
	if z.Kind == KindRow && z.Capacity == 0 {
		z.Capacity = z.Cards
	}
	if z.Deal == nil {
		d := map[string]int{KindDeck: z.Cards, KindPile: z.Cards, KindColumn: 1, KindHand: min(z.Cards, 5), KindRow: z.Cards}[z.Kind]
		z.Deal = &d
	}
	if z.Grab == "" {
		z.Grab = GrabAny
		if z.Kind == KindDeck || z.Kind == KindPile {
			z.Grab = GrabTop
		}
	}
}

// fanTilt is half a hand's arc, in radians: the most an end card turns. cards.Fan reserves no room for that tilt or its sag (nsgo-game#4253), so minSize does.
func (m metrics) fanTilt() float64 { return m.arc / 2 * math.Pi / 180 }

// minSize is the least rectangle that holds z's cards in its layout; z has its defaults.
func (m metrics) minSize(z *Zone) (w, h float64) {
	n := float64(z.Cards)
	switch z.Kind {
	case KindDeck:
		return m.cw + m.deckStep*(n-1), m.ch + m.deckStep*(n-1)
	case KindPile:
		return m.cw + m.pileStep*(n-1), m.ch
	case KindColumn:
		return m.cw, m.ch + m.columnStep*(n-1)
	case KindHand:
		a := m.fanTilt()
		over := math.Ceil((m.cw*math.Cos(a) + m.ch*math.Sin(a) - m.cw) / 2)
		return math.Ceil(m.cw + 0.6*m.cw*(n-1) + 2*over), math.Ceil(m.ch*math.Cos(a) + m.cw*math.Sin(a) + 2*m.sag)
	default:
		rows := math.Ceil(n / float64(z.Columns))
		cols := float64(min(z.Columns, z.Cards))
		return cols*m.cw + (cols-1)*m.cell, rows*m.ch + (rows-1)*m.cell
	}
}

// layoutDoc is z's slot layout in a board file; z has its defaults.
func (m metrics) layoutDoc(z *Zone) cards.LayoutDoc {
	f32 := func(v float64) float32 { return float32(v) }
	switch z.Kind {
	case KindDeck:
		return cards.LayoutDoc{Stack: &cards.StackDoc{Offset: cards.VecDoc{X: f32(m.deckStep), Y: f32(m.deckStep)}, Depth: z.Cards}}
	case KindPile:
		if z.Cards > 1 {
			return cards.LayoutDoc{Stack: &cards.StackDoc{Offset: cards.VecDoc{X: f32(m.pileStep)}, Depth: z.Cards}}
		}
		return cards.LayoutDoc{Stack: &cards.StackDoc{}}
	case KindColumn:
		return cards.LayoutDoc{Stack: &cards.StackDoc{Offset: cards.VecDoc{Y: f32(m.columnStep)}}}
	case KindHand:
		return cards.LayoutDoc{Fan: &cards.FanDoc{Arc: f32(m.arc), Sag: f32(m.sag)}}
	default:
		return cards.LayoutDoc{Grid: &cards.GridDoc{Columns: z.Columns, Gap: cards.VecDoc{X: f32(m.cell), Y: f32(m.cell)}}}
	}
}

// ParseFile decodes and checks one zone list; unknown fields are refused. Errors are located in data.
func ParseFile(name string, data []byte) (*File, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, loaderr.Locate(err, name, data, fixZones)
	}
	return f, nil
}

func parseFile(data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixZones, "cardtable: empty zone list")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("cardtable: decode zones: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the zone list", "cardtable: unexpected trailing YAML document")
	}
	if f.Version != FormatVersion {
		return nil, loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "cardtable: unsupported zone list version %d (want %d)", f.Version, FormatVersion)
	}
	for field, s := range map[string][]int{"card_size": f.CardSize, "table_size": f.TableSize} {
		if s != nil && (len(s) != 2 || s[0] < 1 || s[1] < 1) {
			return nil, loaderr.Errorf(field, "give [w, h] in whole positive pixels", "cardtable: %s must be [w, h], got %v", field, s)
		}
	}
	if len(f.Zones) == 0 {
		return nil, loaderr.Errorf("zones", "list at least one zone", "cardtable: the zone list has no zones")
	}
	seen := map[string]bool{}
	for i := range f.Zones {
		z := &f.Zones[i]
		at := loaderr.Path("zones", i)
		if !zoneID.MatchString(z.ID) || seen[z.ID] {
			return nil, loaderr.Errorf(loaderr.Join(at, "id"), "give each zone a unique id of letters, digits, '_', '.' and '-'", "cardtable: zones[%d] id %q is empty, malformed or repeated", i, z.ID)
		}
		seen[z.ID] = true
		if !slices.Contains(Kinds, z.Kind) {
			return nil, loaderr.Errorf(loaderr.Join(at, "kind"), "set kind to "+strings.Join(Kinds, ", "), "cardtable: zone %q has unknown kind %q", z.ID, z.Kind)
		}
		if z.Player < 0 || z.Player > MaxPlayers {
			return nil, loaderr.Errorf(loaderr.Join(at, "player"), fmt.Sprintf("set player from 1 to %d, or leave it out for a shared zone", MaxPlayers), "cardtable: zone %q player %d is out of range", z.ID, z.Player)
		}
		if len(z.Rect) != 2 && len(z.Rect) != 4 {
			return nil, loaderr.Errorf(loaderr.Join(at, "rect"), "give rect as [x, y] or [x, y, w, h]", "cardtable: zone %q rect has %d numbers", z.ID, len(z.Rect))
		}
		for _, v := range z.Rect {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return nil, loaderr.Errorf(loaderr.Join(at, "rect"), "give rect non-negative finite numbers", "cardtable: zone %q rect %v is not finite and non-negative", z.ID, z.Rect)
			}
		}
		for _, c := range []struct {
			field string
			v     int
		}{{"cards", z.Cards}, {"columns", z.Columns}, {"down", z.Down}, {"capacity", z.Capacity}} {
			if c.v < 0 || c.v > MaxCards {
				return nil, loaderr.Errorf(loaderr.Join(at, c.field), fmt.Sprintf("set %s from 0 to %d", c.field, MaxCards), "cardtable: zone %q %s %d is out of range", z.ID, c.field, c.v)
			}
		}
		if z.Deal != nil && (*z.Deal < 0 || *z.Deal > MaxCards) {
			return nil, loaderr.Errorf(loaderr.Join(at, "deal"), fmt.Sprintf("set deal from 0 to %d", MaxCards), "cardtable: zone %q deal %d is out of range", z.ID, *z.Deal)
		}
		if z.Columns > 0 && z.Kind != KindRow {
			return nil, loaderr.Errorf(loaderr.Join(at, "columns"), "leave columns out of a zone that is not a row", "cardtable: zone %q is a %s, which has no columns", z.ID, z.Kind)
		}
		if z.Grab != "" && z.Grab != GrabAny && z.Grab != GrabTop && z.Grab != GrabNone {
			return nil, loaderr.Errorf(loaderr.Join(at, "grab"), "set grab to any, top or none", "cardtable: zone %q has unknown grab rule %q", z.ID, z.Grab)
		}
		tags := map[string]bool{}
		for ti, t := range z.Accepts {
			if t == "" || tags[t] {
				return nil, loaderr.Errorf(loaderr.Join(at, "accepts", ti), "use unique non-empty tags in accepts", "cardtable: zone %q accepts an empty or repeated tag %q", z.ID, t)
			}
			tags[t] = true
		}
		z.defaults()
		if *z.Deal > z.Cards && z.Kind != KindHand {
			return nil, loaderr.Errorf(loaderr.Join(at, "deal"), "deal at most the zone's cards", "cardtable: zone %q deals %d cards into room for %d", z.ID, *z.Deal, z.Cards)
		}
		if z.Capacity > 0 && *z.Deal > z.Capacity {
			return nil, loaderr.Errorf(loaderr.Join(at, "deal"), "deal at most the zone's capacity", "cardtable: zone %q deals %d cards past its capacity %d", z.ID, *z.Deal, z.Capacity)
		}
		if z.Down > *z.Deal {
			return nil, loaderr.Errorf(loaderr.Join(at, "down"), "deal at most as many cards face down as the zone deals", "cardtable: zone %q has %d cards face down of %d dealt", z.ID, z.Down, *z.Deal)
		}
	}
	return &f, nil
}

// Load parses a zone list and lays it out; card and table, when not zero, replace the file's card_size and table_size. Errors in the file are located in data.
func Load(name string, data []byte, card, table [2]int) (*Table, error) {
	f, err := ParseFile(name, data)
	if err != nil {
		return nil, err
	}
	if card == ([2]int{}) && f.CardSize != nil {
		card = [2]int{f.CardSize[0], f.CardSize[1]}
	}
	if table == ([2]int{}) && f.TableSize != nil {
		table = [2]int{f.TableSize[0], f.TableSize[1]}
	}
	t, err := Build(f, card, table)
	if err != nil {
		return nil, loaderr.Locate(err, name, data, fixZones)
	}
	return t, nil
}

// DefaultCard is the card size a table uses when none is given: kiln cardface's default face, so its images fill the slots exactly.
var DefaultCard = [2]int{250, 350}

// Build lays out f's zones, which ParseFile has checked, for card-sized cards on a table of size table; a zero card is DefaultCard and a zero table is the zones' extent with their left and top margins repeated on the right and bottom. It writes the board file with cards.EncodeBoardDoc, parses it back with cards.ParseBoardDoc and loads it with cards.LoadBoard, so every rectangle and layout the table reports is the board's.
func Build(f *File, card, table [2]int) (*Table, error) {
	if card == ([2]int{}) {
		card = DefaultCard
	}
	if card[0] < 8 || card[1] < 8 {
		return nil, fmt.Errorf("cardtable: card size %dx%d is under 8x8", card[0], card[1])
	}
	m := metricsOf(card)
	out := &File{Version: FormatVersion, CardSize: []int{card[0], card[1]}}
	zones := make([]Zone, len(f.Zones))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), 0.0, 0.0
	for i, z := range f.Zones {
		z.defaults()
		w, h := m.minSize(&z)
		if len(z.Rect) == 4 {
			if z.Rect[2] < w || z.Rect[3] < h {
				return nil, loaderr.Errorf(loaderr.Join(loaderr.Path("zones", i), "rect"), fmt.Sprintf("give the %s at least %gx%g, or leave w and h out", z.Kind, w, h), "cardtable: zone %q is %gx%g, too small for %d %dx%d card(s) as a %s", z.ID, z.Rect[2], z.Rect[3], z.Cards, card[0], card[1], z.Kind)
			}
			w, h = z.Rect[2], z.Rect[3]
		}
		z.Rect = []float64{z.Rect[0], z.Rect[1], w, h}
		z.Accepts = slices.Clone(z.Accepts)
		zones[i] = z
		minX, minY = min(minX, z.Rect[0]), min(minY, z.Rect[1])
		maxX, maxY = max(maxX, z.Rect[0]+w), max(maxY, z.Rect[1]+h)
	}
	if table == ([2]int{}) {
		table = [2]int{int(math.Ceil(maxX + minX)), int(math.Ceil(maxY + minY))}
	}
	out.TableSize = []int{table[0], table[1]}
	out.Zones = zones
	for i, z := range zones {
		r := z.Rect
		if r[0] < 0 || r[1] < 0 || r[0]+r[2] > float64(table[0]) || r[1]+r[3] > float64(table[1]) {
			return nil, loaderr.Errorf(loaderr.Join(loaderr.Path("zones", i), "rect"), "move the zone onto the table or raise the table size", "cardtable: zone %q at %v reaches past the %dx%d table", z.ID, r, table[0], table[1])
		}
		for j, o := range zones[:i] {
			if overlap(r, o.Rect, 0) {
				return nil, loaderr.Errorf(loaderr.Join(loaderr.Path("zones", i), "rect"), "move the zones apart", "cardtable: zone %q at %v overlaps zone %q (zones[%d]) at %v", z.ID, r, o.ID, j, o.Rect)
			}
		}
	}

	doc := &cards.BoardDoc{Version: cards.FormatVersion, CardSize: cards.SizeDoc{W: float32(card[0]), H: float32(card[1])}}
	for _, z := range zones {
		sd := cards.SlotDoc{
			ID:       z.ID,
			Rect:     cards.RectDoc{X: float32(z.Rect[0]), Y: float32(z.Rect[1]), W: float32(z.Rect[2]), H: float32(z.Rect[3])},
			Layout:   m.layoutDoc(&z),
			Accepts:  slices.Clone(z.Accepts),
			Capacity: z.Capacity,
		}
		if z.Grab != GrabAny {
			sd.Grab = z.Grab
		}
		doc.Slots = append(doc.Slots, sd)
	}
	data, err := cards.EncodeBoardDoc(doc)
	if err != nil {
		return nil, err
	}
	parsed, err := cards.ParseBoardDoc(data)
	if err != nil {
		return nil, fmt.Errorf("cardtable: the board file does not parse back: %w", err)
	}
	board, err := cards.LoadBoard(parsed)
	if err != nil {
		return nil, err
	}
	t := &Table{Card: card, Size: table, File: out, Doc: parsed, Board: board, BoardYAML: data}
	slots := board.Slots()
	if len(slots) != len(zones) {
		return nil, errors.New("cardtable: the board lost slots")
	}
	for i, z := range zones {
		s := slots[i]
		t.Zones = append(t.Zones, Placed{Zone: z, Area: s.Rect, Layout: s.Layout, Slot: s, Dealt: *z.Deal})
	}
	return t, nil
}

// overlap reports whether rectangles a and b, [x, y, w, h], share more than an edge once each is grown by margin.
func overlap(a, b []float64, margin float64) bool {
	return a[0]-margin < b[0]+b[2]+margin && b[0]-margin < a[0]+a[2]+margin && a[1]-margin < b[1]+b[3]+margin && b[1]-margin < a[1]+a[3]+margin
}

// EncodeFile writes a zone list with its fields in a fixed order, each zone on one line.
func EncodeFile(f *File) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "version: %d\n", f.Version)
	if f.CardSize != nil {
		fmt.Fprintf(&b, "card_size: [%d, %d]\n", f.CardSize[0], f.CardSize[1])
	}
	if f.TableSize != nil {
		fmt.Fprintf(&b, "table_size: [%d, %d]\n", f.TableSize[0], f.TableSize[1])
	}
	b.WriteString("zones:\n")
	for _, z := range f.Zones {
		line, err := yaml.Marshal(z)
		if err != nil {
			return nil, err
		}
		// Re-emit the zone as one flow mapping, so a table reads one zone per line.
		var node yaml.Node
		if err := yaml.Unmarshal(line, &node); err != nil {
			return nil, err
		}
		setFlow(&node)
		flow, err := yaml.Marshal(&node)
		if err != nil {
			return nil, err
		}
		b.WriteString("  - ")
		b.Write(bytes.TrimSpace(flow))
		b.WriteByte('\n')
	}
	return b.Bytes(), nil
}

func setFlow(n *yaml.Node) {
	n.Style |= yaml.FlowStyle
	for _, c := range n.Content {
		setFlow(c)
	}
}

// DisplayLabel is the text the playmat writes in a zone: its label, else its id with any player prefix dropped, the rest title-cased and its separators turned to spaces.
func (z *Zone) DisplayLabel() string {
	if z.Label != "" {
		return z.Label
	}
	id := z.ID
	if i := strings.IndexByte(id, '.'); i >= 0 && z.Player > 0 {
		id = id[i+1:]
	}
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
