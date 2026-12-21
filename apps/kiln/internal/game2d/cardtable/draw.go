package cardtable

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/cards"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/vector"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
)

// DefaultFelt is the playmat's colour when none is given: a card-room green.
var DefaultFelt = color.NRGBA{0x1f, 0x5e, 0x3d, 0xff}

// PlayerColors tint each player's area, player 1 first.
var PlayerColors = []color.NRGBA{
	{0xf4, 0xa2, 0x61, 0xff}, {0x6f, 0xa8, 0xdc, 0xff}, {0xc7, 0x7d, 0xff, 0xff}, {0xef, 0x47, 0x6f, 0xff}, {0xff, 0xd1, 0x66, 0xff},
	{0x06, 0xd6, 0xa0, 0xff}, {0x8e, 0xca, 0xe6, 0xff}, {0xf2, 0x84, 0x82, 0xff}, {0xcd, 0xb4, 0xdb, 0xff},
}

// Colours of what the playmat draws over the felt.
var (
	OutlineColor = color.NRGBA{0xf2, 0xf5, 0xea, 0xc8} // each zone's rectangle
	SlotColor    = color.NRGBA{0xf2, 0xf5, 0xea, 0x70} // each card-sized slot
	slotFill     = color.NRGBA{0x00, 0x00, 0x00, 0x30}
	labelColor   = color.NRGBA{0xff, 0xff, 0xff, 0xa8}
	stitchColor  = color.NRGBA{0xff, 0xff, 0xff, 0x22}
)

type pt struct{ x, y float64 }

// roundRect is the closed outline of the rectangle x0, y0 to x1, y1 with corners of radius rad, clockwise, or anticlockwise when reverse.
func roundRect(x0, y0, x1, y1, rad float64, reverse bool) []pt {
	rad = max(0, min(rad, (x1-x0)/2, (y1-y0)/2))
	var ps []pt
	if rad == 0 {
		ps = []pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	} else {
		n := min(24, max(3, int(math.Ceil(rad/2))))
		for _, c := range []struct{ cx, cy, a0 float64 }{{x0 + rad, y0 + rad, math.Pi}, {x1 - rad, y0 + rad, 1.5 * math.Pi}, {x1 - rad, y1 - rad, 0}, {x0 + rad, y1 - rad, 0.5 * math.Pi}} {
			for i := 0; i <= n; i++ {
				a := c.a0 + 0.5*math.Pi*float64(i)/float64(n)
				ps = append(ps, pt{c.cx + rad*math.Cos(a), c.cy + rad*math.Sin(a)})
			}
		}
	}
	if reverse {
		for i, j := 0, len(ps)-1; i < j; i, j = i+1, j-1 {
			ps[i], ps[j] = ps[j], ps[i]
		}
	}
	return ps
}

// paint fills the polygons, a later one wound against the first cutting a hole, in col over dst, rasterizing only their bounds.
func paint(dst *image.NRGBA, col color.NRGBA, polys ...[]pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, q := range p {
			x0, y0, x1, y1 = min(x0, q.x), min(y0, q.y), max(x1, q.x), max(y1, q.y)
		}
	}
	b := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))).Intersect(dst.Rect)
	if b.Empty() {
		return
	}
	r := vector.NewRasterizer(b.Dx(), b.Dy())
	for _, p := range polys {
		r.MoveTo(float32(p[0].x-float64(b.Min.X)), float32(p[0].y-float64(b.Min.Y)))
		for _, q := range p[1:] {
			r.LineTo(float32(q.x-float64(b.Min.X)), float32(q.y-float64(b.Min.Y)))
		}
		r.ClosePath()
	}
	m := image.NewAlpha(image.Rect(0, 0, b.Dx(), b.Dy()))
	r.DrawOp = draw.Src
	r.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	localize.Paint(dst, m, b.Min, col)
}

// fillRect fills r with rounded corners.
func fillRect(dst *image.NRGBA, r math2d.Rect, rad float64, col color.NRGBA) {
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	paint(dst, col, roundRect(x, y, x+w, y+h, rad, false))
}

// strokeRect paints a ring of width lw just inside r's rounded outline, so r's own edge pixels carry it.
func strokeRect(dst *image.NRGBA, r math2d.Rect, rad, lw float64, col color.NRGBA) {
	x, y, w, h := float64(r.X), float64(r.Y), float64(r.W), float64(r.H)
	paint(dst, col, roundRect(x, y, x+w, y+h, rad, false), roundRect(x+lw, y+lw, x+w-lw, y+h-lw, max(0, rad-lw), true))
}

// hash is a deterministic integer hash of a pixel and a seed, for the felt's grain.
func hash(x, y, seed uint32) uint32 {
	h := x*374761393 + y*668265263 + seed*2246822519
	h = (h ^ h>>13) * 1274126177
	return h ^ h>>16
}

// unit maps a hash to [-0.5, 0.5).
func unit(h uint32) float64 { return float64(h&0xffff)/65536 - 0.5 }

// valueNoise is smooth noise over cells of size pixels.
func valueNoise(x, y int, size float64, seed uint32) float64 {
	fx, fy := float64(x)/size, float64(y)/size
	ix, iy := math.Floor(fx), math.Floor(fy)
	tx, ty := fx-ix, fy-iy
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	at := func(dx, dy float64) float64 { return unit(hash(uint32(int32(ix+dx)), uint32(int32(iy+dy)), seed)) }
	top := at(0, 0) + (at(1, 0)-at(0, 0))*tx
	bottom := at(0, 1) + (at(1, 1)-at(0, 1))*tx
	return top + (bottom-top)*ty
}

// felt paints the background: felt lit from the middle and darkening toward the edges, with a fine grain and a soft mottle that depend only on the pixel.
func felt(img *image.NRGBA, base color.NRGBA, cell float64) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := range h {
		ny := (float64(y)+0.5)/float64(h)*2 - 1
		for x := range w {
			nx := (float64(x)+0.5)/float64(w)*2 - 1
			k := 1.12 - 0.17*(nx*nx+ny*ny)
			k *= 1 + 0.07*unit(hash(uint32(x), uint32(y), 1)) + 0.06*valueNoise(x, y, cell, 2)
			i := img.PixOffset(x, y)
			for c, v := range [3]uint8{base.R, base.G, base.B} {
				img.Pix[i+c] = uint8(min(255, max(0, math.Round(float64(v)*k))))
			}
			img.Pix[i+3] = 255
		}
	}
}

// DrawOptions shape the playmat: Felt is its colour, DefaultFelt when zero.
type DrawOptions struct {
	Felt color.NRGBA
}

// slotPoses are the card-sized slots the playmat outlines in a zone, from its slot's layout: a deck, pile or column's first card, a row's every cell, and none for a hand, whose cards fan.
func (t *Table) slotPoses(z *Placed) []cards.Pose {
	card := t.Board.Size()
	switch z.Kind {
	case KindHand:
		return nil
	case KindRow:
		return z.Layout.Arrange(z.Area, card, z.Cards, nil)
	default:
		return z.Layout.Arrange(z.Area, card, 1, nil)
	}
}

// cardRect is the unturned card rectangle centred on a pose.
func cardRect(p cards.Pose, card math2d.Vec2) math2d.Rect {
	return math2d.Rect{X: p.Pos.X - card.X/2, Y: p.Pos.Y - card.Y/2, W: card.X, H: card.Y}
}

// PlayerArea is the rectangle round a player's zones that the playmat tints, or false when the player has none.
func (t *Table) PlayerArea(player int) (math2d.Rect, bool) {
	m := metricsOf(t.Card)
	x0, y0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, z := range t.Zones {
		if z.Player == player {
			x0, y0, x1, y1 = min(x0, z.Area.X), min(y0, z.Area.Y), max(x1, z.Area.X+z.Area.W), max(y1, z.Area.Y+z.Area.H)
		}
	}
	if x0 > x1 {
		return math2d.Rect{}, false
	}
	p := float32(m.pad)
	return math2d.Rect{X: x0 - p, Y: y0 - p, W: x1 - x0 + 2*p, H: y1 - y0 + 2*p}, true
}

// Players lists the players that own zones, in order.
func (t *Table) Players() []int {
	var out []int
	for p := 1; p <= MaxPlayers; p++ {
		if _, ok := t.PlayerArea(p); ok {
			out = append(out, p)
		}
	}
	return out
}

// Playmat draws the table at its size, one pixel per board unit: the felt, each player's area tinted, each zone's rectangle outlined where the board's slot is, its card-sized slots at the poses the slot's layout gives, and its label.
func (t *Table) Playmat(o DrawOptions) (*image.NRGBA, error) {
	if o.Felt == (color.NRGBA{}) {
		o.Felt = DefaultFelt
	}
	m := metricsOf(t.Card)
	img := image.NewNRGBA(image.Rect(0, 0, t.Size[0], t.Size[1]))
	felt(img, o.Felt, max(4, m.cw/30))
	in := m.margin * 0.4
	paint(img, stitchColor, roundRect(in, in, float64(t.Size[0])-in, float64(t.Size[1])-in, 2*m.radius, false), roundRect(in+m.line, in+m.line, float64(t.Size[0])-in-m.line, float64(t.Size[1])-in-m.line, max(0, 2*m.radius-m.line), true))
	for _, p := range t.Players() {
		r, _ := t.PlayerArea(p)
		tint := PlayerColors[(p-1)%len(PlayerColors)]
		fillRect(img, r, 2*m.radius, color.NRGBA{tint.R, tint.G, tint.B, 0x30})
		strokeRect(img, r, 2*m.radius, m.line, color.NRGBA{tint.R, tint.G, tint.B, 0x90})
	}
	card := t.Board.Size()
	for i := range t.Zones {
		z := &t.Zones[i]
		for _, p := range t.slotPoses(z) {
			r := cardRect(p, card)
			fillRect(img, r, m.radius, slotFill)
			strokeRect(img, r, m.radius, m.line, SlotColor)
		}
		strokeRect(img, z.Area, m.radius, m.line, OutlineColor)
	}
	font, err := localize.ParseFont("go:bold", gobold.TTF)
	if err != nil {
		return nil, err
	}
	chain, err := localize.NewChain(font)
	if err != nil {
		return nil, err
	}
	for i := range t.Zones {
		z := &t.Zones[i]
		// A column is labelled in its first card's slot and a row in its last cell, which a deal fills last, so a label never shows between dealt cards.
		box := z.Area
		switch z.Kind {
		case KindColumn:
			box = cardRect(t.slotPoses(z)[0], card)
		case KindRow:
			poses := t.slotPoses(z)
			box = cardRect(poses[len(poses)-1], card)
		}
		in := float32(m.cw * 0.08)
		px := image.Rect(int(box.X+in), int(box.Y+in), int(box.X+box.W-in), int(box.Y+box.H-in))
		if px.Dx() < 8 || px.Dy() < 8 {
			continue
		}
		fit, err := localize.Layout(chain, z.DisplayLabel(), localize.Style{Width: float64(px.Dx()), Height: float64(px.Dy()), MinSize: 6, MaxSize: max(6, m.cw*0.1), Align: localize.AlignCenter, VAlign: localize.VAlignMiddle, Direction: localize.DirAuto, LineSpacing: 1})
		if err != nil {
			return nil, err
		}
		if !fit.Overflow {
			localize.Draw(chain, img, fit, px, labelColor)
		}
	}
	return img, nil
}

// Deck is what a preview deals: Faces in order, round the zones, and Back for every card dealt face down. A nil Back draws a plain one.
type Deck struct {
	Faces []image.Image
	Back  image.Image
}

// dealt is one card of a preview.
type dealt struct {
	img  image.Image
	down bool
}

// Preview draws cards onto a copy of the playmat as the board deals them: it loads the board file again, adds each zone's dealt cards to its slot with cards.Board.Add and draws them in cards.Board.DrawOrder at their poses, turned as a fanned hand turns them. A deck's cards, a hidden zone's and the first down cards of any other zone show their backs; the faces go round in order.
func (t *Table) Preview(mat *image.NRGBA, d Deck) (*image.NRGBA, error) {
	if len(d.Faces) == 0 {
		return nil, errors.New("cardtable: no card faces to deal")
	}
	board, err := cards.LoadBoard(t.Doc)
	if err != nil {
		return nil, err
	}
	next := 0
	for _, z := range t.Zones {
		s := board.Slot(z.ID)
		for i := range z.Dealt {
			c := dealt{down: z.Kind == KindDeck || z.Hidden || i < z.Down}
			if !c.down {
				c.img = d.Faces[next%len(d.Faces)]
				next++
			}
			if err := board.Add(&cards.Card{ID: fmt.Sprintf("%s/%d", z.ID, i+1), Data: c}, s, -1); err != nil {
				return nil, err
			}
		}
	}
	m := metricsOf(t.Card)
	back := d.Back
	if back == nil {
		back = plainBack(t.Card, m)
	}
	out := image.NewNRGBA(mat.Rect)
	copy(out.Pix, mat.Pix)
	card := board.Size()
	for _, c := range board.DrawOrder(nil) {
		dc := c.Data.(dealt)
		img := dc.img
		if dc.down {
			img = back
		}
		drawCard(out, img, c.Pose(), card, m)
	}
	return out, nil
}

// plainBack is a card back for a preview without one: a deep red card with a cream border.
func plainBack(card [2]int, m metrics) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, card[0], card[1]))
	r := math2d.Rect{W: float32(card[0]), H: float32(card[1])}
	fillRect(img, r, m.radius, color.NRGBA{0xf4, 0xec, 0xd8, 0xff})
	inset := float32(max(2, m.cw*0.06))
	fillRect(img, math2d.Rect{X: inset, Y: inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, m.radius-float64(inset)), color.NRGBA{0x8c, 0x1c, 0x2b, 0xff})
	return img
}

// drawCard draws img scaled to the card, centred on the pose and turned by its rotation, over a soft shadow.
func drawCard(dst *image.NRGBA, img image.Image, p cards.Pose, card math2d.Vec2, m metrics) {
	cos, sin := math.Cos(float64(p.Rot)), math.Sin(float64(p.Rot))
	cx, cy := float64(p.Pos.X), float64(p.Pos.Y)
	hw, hh := float64(card.X)/2, float64(card.Y)/2
	turn := func(ps []pt, dx, dy float64) []pt {
		out := make([]pt, len(ps))
		for i, q := range ps {
			out[i] = pt{cx + dx + q.x*cos - q.y*sin, cy + dy + q.x*sin + q.y*cos}
		}
		return out
	}
	off := max(1, m.line*1.5)
	paint(dst, color.NRGBA{0, 0, 0, 0x50}, turn(roundRect(-hw, -hh, hw, hh, m.radius, false), off*0.5, off))
	b := img.Bounds()
	kx, ky := float64(card.X)/float64(b.Dx()), float64(card.Y)/float64(b.Dy())
	// Source pixel (sx, sy) lands at the pose's centre plus the turned, scaled offset from the source's centre.
	sx0, sy0 := float64(b.Min.X)+float64(b.Dx())/2, float64(b.Min.Y)+float64(b.Dy())/2
	a, bb, d, e := kx*cos, -ky*sin, kx*sin, ky*cos
	aff := f64.Aff3{a, bb, cx - (a*sx0 + bb*sy0), d, e, cy - (d*sx0 + e*sy0)}
	xdraw.BiLinear.Transform(dst, aff, img, b, xdraw.Over, nil)
}
