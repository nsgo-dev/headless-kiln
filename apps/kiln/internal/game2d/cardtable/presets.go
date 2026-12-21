package cardtable

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Presets are the tables kiln cardtable lays out without a zone list.
const (
	PresetSolitaire = "solitaire"
	PresetDuel      = "duel"
	PresetTabletop  = "tabletop"
	PresetPoker     = "poker"
)

// PresetNames lists the presets.
var PresetNames = []string{PresetSolitaire, PresetDuel, PresetTabletop, PresetPoker}

// PresetOptions shape a preset: Players and Field are 0 for the preset's default; Table is 0x0 for the smallest table that holds it.
type PresetOptions struct {
	Players int
	Field   int
	Card    [2]int
	Table   [2]int
}

// presetRule is what a preset accepts and how it lays itself out on a table of a given size: natural is the smallest table it fits, or nil to search for one at aspect; field is 0 when it has no field.
type presetRule struct {
	players, minPlayers, maxPlayers int
	field, minField, maxField       int
	natural                         func(m metrics, players, field int) [2]int
	aspect                          float64
	place                           func(m metrics, w, h float64, players, field int) []Zone
}

var presetRules = map[string]presetRule{
	PresetSolitaire: {players: 1, minPlayers: 1, maxPlayers: 1, natural: solitaireSize, place: solitaire},
	PresetDuel:      {players: 2, minPlayers: 2, maxPlayers: 2, field: 5, minField: 1, maxField: 10, natural: duelSize, place: duel},
	PresetTabletop:  {players: 2, minPlayers: 1, maxPlayers: 4, field: 4, minField: 1, maxField: 8, natural: tabletopSize, place: tabletop},
	PresetPoker:     {players: 6, minPlayers: 2, maxPlayers: 9, aspect: 1.6, place: poker},
}

// Preset lays out a named preset table.
func Preset(name string, o PresetOptions) (*Table, error) {
	r, ok := presetRules[name]
	if !ok {
		return nil, fmt.Errorf("cardtable: unknown preset %q (want %s)", name, strings.Join(PresetNames, ", "))
	}
	if o.Card == ([2]int{}) {
		o.Card = DefaultCard
	}
	if o.Card[0] < 8 || o.Card[1] < 8 {
		return nil, fmt.Errorf("cardtable: card size %dx%d is under 8x8", o.Card[0], o.Card[1])
	}
	players := o.Players
	if players == 0 {
		players = r.players
	}
	if players < r.minPlayers || players > r.maxPlayers {
		if r.minPlayers == r.maxPlayers {
			return nil, fmt.Errorf("cardtable: the %s table seats %d player(s), got -players %d", name, r.minPlayers, players)
		}
		return nil, fmt.Errorf("cardtable: the %s table seats %d to %d players, got -players %d", name, r.minPlayers, r.maxPlayers, players)
	}
	field := o.Field
	if r.field == 0 && field != 0 {
		return nil, fmt.Errorf("cardtable: the %s table has no field to size", name)
	}
	if field == 0 {
		field = r.field
	}
	if r.field != 0 && (field < r.minField || field > r.maxField) {
		return nil, fmt.Errorf("cardtable: the %s table's field takes %d to %d cards, got %d", name, r.minField, r.maxField, field)
	}
	m := metricsOf(o.Card)
	natural, err := r.size(m, players, field)
	if err != nil {
		return nil, err
	}
	table := o.Table
	if table == ([2]int{}) {
		table = natural
	}
	zones := r.place(m, float64(table[0]), float64(table[1]), players, field)
	t, err := Build(&File{Version: FormatVersion, Zones: zones}, o.Card, table)
	if err != nil {
		return nil, fmt.Errorf("cardtable: the %s table does not fit %dx%d with %dx%d cards (it needs at least %dx%d): %w", name, table[0], table[1], o.Card[0], o.Card[1], natural[0], natural[1], err)
	}
	return t, nil
}

// size is the smallest table the preset fits: its natural size, or for a preset laid out on an ellipse, the first size at its aspect, growing a card's tenth at a time, whose zones stay a gap apart.
func (r presetRule) size(m metrics, players, field int) ([2]int, error) {
	if r.natural != nil {
		return r.natural(m, players, field), nil
	}
	step := max(1, math.Round(m.ch/10))
	for h := 3 * m.ch; h < 40*m.ch; h += step {
		w := math.Round(h * r.aspect)
		zones := r.place(m, w, h, players, field)
		if spaced(m, zones, w, h) {
			return [2]int{int(w), int(h)}, nil
		}
	}
	return [2]int{}, fmt.Errorf("cardtable: no table fits %d players", players)
}

// spaced reports whether zones, with their defaults' sizes, lie inside a w by h table and at least a gap apart.
func spaced(m metrics, zones []Zone, w, h float64) bool {
	for i, z := range zones {
		r := z.Rect
		if r[0] < m.margin/2 || r[1] < m.margin/2 || r[0]+r[2] > w-m.margin/2 || r[1]+r[3] > h-m.margin/2 {
			return false
		}
		if slices.ContainsFunc(zones[:i], func(o Zone) bool { return overlap(r, o.Rect, m.gap/2) }) {
			return false
		}
	}
	return true
}

// zone returns a zone of kind with its defaults and least size at x, y.
func (m metrics) zone(id, kind string, player int, x, y float64, set func(*Zone)) Zone {
	z := Zone{ID: id, Kind: kind, Player: player}
	if set != nil {
		set(&z)
	}
	z.defaults()
	w, h := m.minSize(&z)
	z.Rect = []float64{math.Floor(x), math.Floor(y), w, h}
	return z
}

// sizeOf is the least size of a zone of kind set up by set.
func (m metrics) sizeOf(kind string, set func(*Zone)) (w, h float64) {
	z := m.zone("_", kind, 0, 0, 0, set)
	return z.Rect[2], z.Rect[3]
}

func deal(n int) *int { return &n }

// turned is z as the player across the table has it: the rectangle turned half a turn about the table's center, the id's player prefix and the player renumbered.
func turned(z Zone, w, h float64, player int) Zone {
	r := z.Rect
	z.Rect = []float64{w - r[0] - r[2], h - r[1] - r[3], r[2], r[3]}
	if z.Player > 0 {
		z.ID = fmt.Sprintf("p%d.%s", player, strings.SplitN(z.ID, ".", 2)[1])
		z.Player = player
	}
	z.Accepts = slices.Clone(z.Accepts)
	return z
}

// Klondike: the stock, the waste showing three cards and four foundations on top, seven tableau columns under them, centred on the table.
func solitaireContent(m metrics) (w, h float64) {
	_, colH := m.sizeOf(KindColumn, nil)
	return 7*m.cw + 6*m.gap, m.ch + m.gap + colH
}

func solitaireSize(m metrics, _, _ int) [2]int {
	w, h := solitaireContent(m)
	return [2]int{int(w + 2*m.margin), int(h + 2*m.margin)}
}

func solitaire(m metrics, w, h float64, _, _ int) []Zone {
	cw, ch := solitaireContent(m)
	x0, y0 := math.Floor((w-cw)/2), math.Floor((h-ch)/2)
	col := func(i int) float64 { return x0 + float64(i)*(m.cw+m.gap) }
	zones := []Zone{
		m.zone("stock", KindDeck, 0, col(0), y0, nil),
		m.zone("waste", KindPile, 0, col(1), y0, func(z *Zone) { z.Cards = 3 }),
	}
	for i := range 4 {
		zones = append(zones, m.zone(fmt.Sprintf("foundation-%d", i+1), KindPile, 0, col(3+i), y0, func(z *Zone) { z.Capacity = 13; z.Deal = deal(0) }))
	}
	for i := range 7 {
		zones = append(zones, m.zone(fmt.Sprintf("tableau-%d", i+1), KindColumn, 0, col(i), y0+m.ch+m.gap, func(z *Zone) { z.Deal = deal(i + 1); z.Down = i }))
	}
	return zones
}

// A two-player duel: each player has a hand at their edge and, on the row toward the middle, a graveyard, a field of cells and a deck; the second player's side is the first's turned half a turn.
func duelRow(m metrics, field int) (rowW, handW, handH float64) {
	fieldW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = field })
	deckW, _ := m.sizeOf(KindDeck, nil)
	handW, handH = m.sizeOf(KindHand, nil)
	return m.cw + m.gap + fieldW + m.gap + deckW, handW, handH
}

func duelSize(m metrics, _, field int) [2]int {
	rowW, handW, handH := duelRow(m, field)
	_, deckH := m.sizeOf(KindDeck, nil)
	return [2]int{int(2*m.margin + max(rowW, handW)), int(2*(m.margin+handH+m.gap+deckH) + m.gap)}
}

func duel(m metrics, w, h float64, _, field int) []Zone {
	rowW, handW, handH := duelRow(m, field)
	fieldW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = field })
	rowX, rowY := math.Floor((w-rowW)/2), math.Floor((h+m.gap)/2)
	p1 := []Zone{
		m.zone("p1.hand", KindHand, 1, (w-handW)/2, h-m.margin-handH, nil),
		m.zone("p1.graveyard", KindPile, 1, rowX, rowY, func(z *Zone) { z.Deal = deal(1) }),
		m.zone("p1.field", KindRow, 1, rowX+m.cw+m.gap, rowY, func(z *Zone) { z.Cards = field; z.Deal = deal(min(2, field)) }),
		m.zone("p1.deck", KindDeck, 1, rowX+m.cw+m.gap+fieldW+m.gap, rowY, nil),
	}
	zones := slices.Clone(p1)
	for _, z := range p1 {
		t := turned(z, w, h, 2)
		t.Hidden = z.Kind == KindHand
		zones = append(zones, t)
	}
	return zones
}

// A shared table for one to four players: a draw pile, a discard pile and a market row in the middle; each player has a hand at the edge and a play row in front of it, the first half of the players along the bottom and the rest along the top, turned half a turn.
func tabletopParts(m metrics, field int) (groupW, groupH, centerW, centerH float64) {
	handW, handH := m.sizeOf(KindHand, func(z *Zone) { z.Cards = 5 })
	rowW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = field })
	deckW, deckH := m.sizeOf(KindDeck, nil)
	marketW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = 4 })
	return max(handW, rowW), handH + m.gap + m.ch, deckW + m.gap + m.cw + 2*m.gap + marketW, deckH
}

func tabletopSize(m metrics, players, field int) [2]int {
	groupW, groupH, centerW, centerH := tabletopParts(m, field)
	k := float64((players + 1) / 2)
	return [2]int{int(2*m.margin + max(centerW, k*groupW+(k-1)*2*m.gap)), int(2*m.margin + 2*groupH + 2*m.gap + centerH)}
}

func tabletop(m metrics, w, h float64, players, field int) []Zone {
	groupW, groupH, centerW, centerH := tabletopParts(m, field)
	cx, cy := math.Floor((w-centerW)/2), math.Floor((h-centerH)/2)
	deckW, _ := m.sizeOf(KindDeck, nil)
	zones := []Zone{
		m.zone("draw", KindDeck, 0, cx, cy, nil),
		m.zone("discard", KindPile, 0, cx+deckW+m.gap, cy, nil),
		m.zone("market", KindRow, 0, cx+deckW+m.gap+m.cw+2*m.gap, cy, func(z *Zone) { z.Cards = 4 }),
	}
	// side lays count players out along the bottom edge, numbered from first.
	side := func(count, first int) []Zone {
		var out []Zone
		regionW := (w - 2*m.margin - float64(count-1)*2*m.gap) / float64(count)
		for j := range count {
			p := first + j
			gx := m.margin + float64(j)*(regionW+2*m.gap) + (regionW-groupW)/2
			gy := h - m.margin - groupH
			handW, _ := m.sizeOf(KindHand, func(z *Zone) { z.Cards = 5 })
			rowW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = field })
			out = append(out,
				m.zone(fmt.Sprintf("p%d.play", p), KindRow, p, gx+(groupW-rowW)/2, gy, func(z *Zone) { z.Cards = field; z.Deal = deal(min(2, field)) }),
				m.zone(fmt.Sprintf("p%d.hand", p), KindHand, p, gx+(groupW-handW)/2, gy+m.ch+m.gap, func(z *Zone) { z.Cards = 5 }),
			)
		}
		return out
	}
	bottom := (players + 1) / 2
	zones = append(zones, side(bottom, 1)...)
	if top := players - bottom; top > 0 {
		for i, z := range side(top, bottom+1) {
			t := turned(z, w, h, bottom+1+i/2)
			t.Hidden = z.Kind == KindHand
			zones = append(zones, t)
		}
	}
	return zones
}

// Texas hold'em: the deck, five community cells and the muck in the middle, and each seat's two hole cards on an ellipse round them, seat 1 at the bottom and the rest clockwise. Seats i and n-i are mirror images about the table's vertical axis.
func poker(m metrics, w, h float64, players, _ int) []Zone {
	deckW, deckH := m.sizeOf(KindDeck, nil)
	boardW, _ := m.sizeOf(KindRow, func(z *Zone) { z.Cards = 5 })
	centerW := deckW + m.gap + boardW + m.gap + m.cw
	cx, cy := math.Floor((w-centerW)/2), math.Floor((h-deckH)/2)
	zones := []Zone{
		m.zone("deck", KindDeck, 0, cx, cy, nil),
		m.zone("board", KindRow, 0, cx+deckW+m.gap, cy, func(z *Zone) { z.Cards = 5; z.Deal = deal(3) }),
		m.zone("muck", KindPile, 0, cx+deckW+m.gap+boardW+m.gap, cy, func(z *Zone) { z.Deal = deal(0) }),
	}
	seatW, seatH := m.sizeOf(KindRow, func(z *Zone) { z.Cards = 2 })
	rx, ry := w/2-m.margin-seatW/2, h/2-m.margin-seatH/2
	seats := make([]Zone, players)
	for i := range players {
		p := i + 1
		set := func(z *Zone) { z.Cards = 2; z.Hidden = p != 1 }
		if j := players - i; i > players/2 {
			// The mirror of seat j about the vertical axis, so the pair is exactly symmetric.
			r := seats[j].Rect
			seats[i] = m.zone(fmt.Sprintf("p%d.hole", p), KindRow, p, 0, 0, set)
			seats[i].Rect = []float64{w - r[0] - r[2], r[1], r[2], r[3]}
			continue
		}
		a := math.Pi/2 + 2*math.Pi*float64(i)/float64(players)
		seats[i] = m.zone(fmt.Sprintf("p%d.hole", p), KindRow, p, math.Round(w/2+rx*math.Cos(a)-seatW/2), math.Round(h/2+ry*math.Sin(a)-seatH/2), set)
	}
	return append(zones, seats...)
}
