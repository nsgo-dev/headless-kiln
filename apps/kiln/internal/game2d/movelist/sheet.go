package movelist

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
)

// Sheet sizes: the height of a direction or button glyph in pixels.
const (
	DefaultSize = 32
	MinSize     = 12
	MaxSize     = 128
)

// ButtonColors are the colours buttons take in the order the list uses them, unless buttons sets one.
var ButtonColors = []color.NRGBA{
	{0xE0, 0x45, 0x7B, 0xFF}, // pink
	{0x3D, 0x8F, 0xF0, 0xFF}, // blue
	{0x34, 0xB0, 0x5F, 0xFF}, // green
	{0xE0, 0x4A, 0x32, 0xFF}, // red
	{0xEE, 0x93, 0x22, 0xFF}, // orange
	{0x95, 0x63, 0xEE, 0xFF}, // purple
	{0x1F, 0xAE, 0xBE, 0xFF}, // teal
	{0xB8, 0xB0, 0x2A, 0xFF}, // olive
}

// Sheet colours.
var (
	sheetBG     = color.NRGBA{0x15, 0x17, 0x1D, 0xFF}
	sheetRow    = color.NRGBA{0x1D, 0x20, 0x28, 0xFF}
	sheetTitle  = color.NRGBA{0xF5, 0xF6, 0xF8, 0xFF}
	sheetName   = color.NRGBA{0xE6, 0xE8, 0xEC, 0xFF}
	sheetHeader = color.NRGBA{0x8E, 0x97, 0xA8, 0xFF}
	sheetSep    = color.NRGBA{0x9A, 0xA2, 0xB1, 0xFF}
	buttonInk   = color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
)

// SheetOptions configure Sheet.
type SheetOptions struct {
	// Size is a glyph's height in pixels, MinSize to MaxSize.
	Size int
	// Style is an inputprompts style: flat, outline or 3d.
	Style string
	// Title heads the sheet; empty draws no title row.
	Title string
}

// Validate checks the options.
func (o SheetOptions) Validate() error {
	if o.Size < MinSize || o.Size > MaxSize {
		return fmt.Errorf("size must lie in %d..%d pixels, got %d", MinSize, MaxSize, o.Size)
	}
	if !slices.Contains(inputprompts.Styles, o.Style) {
		return fmt.Errorf("unknown style %q (want %s)", o.Style, strings.Join(inputprompts.Styles, ", "))
	}
	return nil
}

func parseColor(s string) (color.NRGBA, error) { return inputprompts.ParseColor(s) }

// sheet draws one list's glyphs at one size and style.
type sheet struct {
	f      *File
	o      SheetOptions
	s      float64
	colors map[string]color.NRGBA
}

func newSheet(f *File, o SheetOptions) *sheet {
	d := &sheet{f: f, o: o, s: float64(o.Size), colors: map[string]color.NRGBA{}}
	for i, b := range f.ButtonLabels() {
		d.colors[b] = ButtonColors[i%len(ButtonColors)]
	}
	for _, b := range f.Buttons {
		if b.Color != "" {
			d.colors[b.Label], _ = parseColor(b.Color)
		}
	}
	return d
}

// piece is one drawn item of a notation: a glyph image or a separator's text.
type piece struct {
	img  *image.NRGBA
	text string
	w    int
}

// glyphH is the height of a glyph image, with room below for the 3d style's base and shadow.
func (d *sheet) glyphH() int { return int(math.Ceil(d.s * 1.2)) }

func (d *sheet) gap() int { return max(1, int(math.Round(d.s*0.08))) }

func (d *sheet) sepPx() float64 { return d.s * 0.5 }

func (d *sheet) text(t string) piece {
	return piece{text: t, w: int(math.Ceil(inputprompts.LabelWidth(d.sepPx(), t)))}
}

func (d *sheet) glyph(sh inputprompts.Shape, fg, bg color.NRGBA) piece {
	img := inputprompts.Paint(d.o.Size, d.glyphH(), d.s, 0, 0, sh, d.o.Style, fg, bg, nil)
	return piece{img: img, w: d.o.Size}
}

// arrowShape is a direction glyph: a rounded square with an arrow, or a dot for neutral; charged adds brackets either side, as the notation's [ ] does.
func arrowShape(dir byte, charged bool) inputprompts.Shape {
	sh := inputprompts.Shape{Body: inputprompts.Box(0.5, 0.5, 0.42, 0.42, 0.12)}
	k := 1.0
	if charged {
		k = 0.72
		for _, x := range [2]float64{0.18, 0.82} {
			in := 0.08
			if x > 0.5 {
				in = -in
			}
			sh.Marks = append(sh.Marks, inputprompts.Union(
				inputprompts.Seg(x, 0.26, x, 0.74, 0.03),
				inputprompts.Seg(x, 0.26, x+in, 0.26, 0.03),
				inputprompts.Seg(x, 0.74, x+in, 0.74, 0.03),
			))
		}
	}
	v := int(dir - '0')
	dx, dy := float64((v-1)%3-1), -float64((v-1)/3-1)
	if dx == 0 && dy == 0 {
		sh.Marks = append(sh.Marks, inputprompts.Circle(0.5, 0.5, 0.1*k))
		return sh
	}
	l := math.Hypot(dx, dy)
	ux, uy := dx/l, dy/l
	px, py := -uy, ux
	at := func(along, across float64) [2]float64 {
		return [2]float64{0.5 + (ux*along+px*across)*k, 0.5 + (uy*along+py*across)*k}
	}
	tip, l1, r1, neck, tail := at(0.31, 0), at(0.02, 0.19), at(0.02, -0.19), at(0.06, 0), at(-0.27, 0)
	sh.Marks = append(sh.Marks, inputprompts.Union(
		inputprompts.Poly(tip, l1, r1),
		inputprompts.Seg(tail[0], tail[1], neck[0], neck[1], 0.07*k),
	))
	return sh
}

func (d *sheet) arrow(dir byte, charged bool) piece {
	return d.glyph(arrowShape(dir, charged), inputprompts.DefaultFG, inputprompts.DefaultBG)
}

// button is a round button in its colour with its label.
func (d *sheet) button(label string) piece {
	p := d.glyph(inputprompts.Shape{Body: inputprompts.Circle(0.5, 0.5, 0.43)}, buttonInk, d.colors[label])
	px := d.s * 0.46
	if len(label) > 1 {
		px = d.s * 0.38
	}
	if w := inputprompts.LabelWidth(px, label); w > d.s*0.68 {
		px *= d.s * 0.68 / w
	}
	mask := inputprompts.Label(p.img.Rect.Dx(), p.img.Rect.Dy(), px, label, d.s*0.5, d.s*0.5)
	draw.DrawMask(p.img, p.img.Rect, image.NewUniform(buttonInk), image.Point{}, mask, image.Point{}, draw.Over)
	return p
}

// pieces lays out a notation: the charge, the motion, a + and the buttons joined by + or /.
func (d *sheet) pieces(n Notation) []piece {
	var out []piece
	if n.Charge != "" {
		dirs := n.Charge
		for _, c := range "4628" {
			if (Notation{Charge: string(c)}).ChargeDirs() == n.Charge {
				dirs = string(c)
			}
		}
		for i := range len(dirs) {
			out = append(out, d.arrow(dirs[i], true))
		}
	}
	for _, s := range n.Steps {
		for i := range len(s) {
			if i > 0 {
				out = append(out, d.text("/"))
			}
			out = append(out, d.arrow(s[i], false))
		}
	}
	if len(out) > 0 && len(n.Buttons) > 0 {
		out = append(out, d.text("+"))
	}
	for i, b := range n.Buttons {
		if i > 0 {
			sep := "/"
			if n.All {
				sep = "+"
			}
			out = append(out, d.text(sep))
		}
		out = append(out, d.button(b))
	}
	return out
}

func (d *sheet) width(ps []piece) int {
	w := 0
	for i, p := range ps {
		if i > 0 {
			w += d.gap()
		}
		w += p.w
	}
	return w
}

// put draws the pieces left to right from x, centred on the row whose middle is cy.
func (d *sheet) put(dst *image.NRGBA, ps []piece, x, cy int) {
	top := cy - d.o.Size/2
	for i, p := range ps {
		if i > 0 {
			x += d.gap()
		}
		if p.img != nil {
			r := p.img.Rect.Add(image.Pt(x, top))
			draw.Draw(dst, r, p.img, image.Point{}, draw.Over)
		} else {
			d.label(dst, p.text, d.sepPx(), float64(x)+float64(p.w)/2, float64(cy), sheetSep, true)
		}
		x += p.w
	}
}

// label draws text at px pixels per em, centred on cx when centre is set and starting at cx otherwise, its capitals centred on cy.
func (d *sheet) label(dst *image.NRGBA, text string, px, cx, cy float64, c color.NRGBA, centre bool) {
	if !centre {
		cx += inputprompts.LabelWidth(px, text) / 2
	}
	// The mask covers only the text's own box, not the whole sheet.
	lw, lh := int(math.Ceil(inputprompts.LabelWidth(px, text)+2*px)), int(math.Ceil(2*px))
	ox, oy := int(math.Floor(cx))-lw/2, int(math.Floor(cy))-lh/2
	mask := inputprompts.Label(lw, lh, px, text, cx-float64(ox), cy-float64(oy))
	draw.DrawMask(dst, image.Rect(ox, oy, ox+lw, oy+lh), image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

// row is one line of the sheet: a move or a combo, or a section header when pieces is nil.
type row struct {
	name   string
	pieces []piece
	header bool
}

// Strip draws one notation's glyphs on a clear background, as a sheet row draws them.
func (f *File) Strip(n Notation, o SheetOptions) (*image.NRGBA, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	d := newSheet(f, o)
	ps := d.pieces(n)
	img := image.NewNRGBA(image.Rect(0, 0, d.width(ps), d.glyphH()))
	d.put(img, ps, 0, o.Size/2)
	return img, nil
}

// Sheet draws the command list: the title, then each move's name with its input as direction arrows and buttons, then each combo's moves joined by >, as a game's pause-menu command list shows them.
func (f *File) Sheet(o SheetOptions) (*image.NRGBA, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	d := newSheet(f, o)
	var rows []row
	if len(f.Combos) > 0 {
		rows = append(rows, row{name: "Moves", header: true})
	}
	for i := range f.Moves {
		rows = append(rows, row{name: f.Moves[i].Name, pieces: d.pieces(f.Moves[i].notation)})
	}
	if len(f.Combos) > 0 {
		rows = append(rows, row{name: "Combos", header: true})
	}
	for i := range f.Combos {
		c := &f.Combos[i]
		var ps []piece
		for j, k := range c.moves {
			if j > 0 {
				ps = append(ps, d.text(">"))
			}
			ps = append(ps, d.pieces(f.Moves[k].notation)...)
		}
		rows = append(rows, row{name: c.Name, pieces: ps})
	}

	s := d.s
	pad := int(math.Round(s * 0.5))
	namePx, titlePx, headerPx := s*0.46, s*0.62, s*0.4
	rowH, headerH, titleH := int(math.Round(s*1.5)), int(math.Round(s*1.1)), int(math.Round(s*1.6))
	nameW, notW := 0, 0
	for _, r := range rows {
		if r.header {
			continue
		}
		nameW = max(nameW, int(math.Ceil(inputprompts.LabelWidth(namePx, r.name))))
		notW = max(notW, d.width(r.pieces))
	}
	w := pad + nameW + o.Size + notW + pad
	if o.Title != "" {
		w = max(w, 2*pad+int(math.Ceil(inputprompts.LabelWidth(titlePx, o.Title))))
	}
	h := pad
	if o.Title != "" {
		h += titleH
	}
	for _, r := range rows {
		if r.header {
			h += headerH
		} else {
			h += rowH
		}
	}
	h += pad

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(sheetBG), image.Point{}, draw.Src)
	y := pad
	if o.Title != "" {
		d.label(img, o.Title, titlePx, float64(pad), float64(y+titleH/2), sheetTitle, false)
		y += titleH
	}
	stripe := 0
	for _, r := range rows {
		if r.header {
			d.label(img, strings.ToUpper(r.name), headerPx, float64(pad), float64(y+headerH/2), sheetHeader, false)
			y += headerH
			stripe = 0
			continue
		}
		if stripe%2 == 0 {
			draw.Draw(img, image.Rect(pad/2, y, w-pad/2, y+rowH), image.NewUniform(sheetRow), image.Point{}, draw.Src)
		}
		stripe++
		cy := y + rowH/2
		d.label(img, r.name, namePx, float64(pad), float64(cy), sheetName, false)
		d.put(img, r.pieces, pad+nameW+o.Size, cy)
		y += rowH
	}
	return img, nil
}
