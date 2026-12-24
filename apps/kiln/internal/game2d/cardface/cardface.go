// Package cardface draws a card game's card faces from its NSGo Game card set, as nanDECK, Squib and Component.Studio merge a data sheet into a template: a *.cardface.yaml layout places a frame coloured by a card field, art from an image or a rendered model, and text boxes for the title, cost and stat badges and the rules, which wrap and shrink to fit. It backs kiln cardface.
package cardface

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// Names kiln cardface writes beside the faces, which no card id may take.
const (
	NameBack  = "back"
	NameAtlas = "atlas"
)

// embeddedFonts are the Go fonts (BSD licence) a layout names without a file.
var embeddedFonts = map[string][]byte{"regular": goregular.TTF, "bold": gobold.TTF, "italic": goitalic.TTF, "bolditalic": gobolditalic.TTF, "mono": gomono.TTF, "monobold": gomonobold.TTF}

// cardID is what a card id must look like to name its file.
var cardID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// ArtLoader loads the art at path for a w by h pixel region. A path that does not exist returns an error wrapping fs.ErrNotExist, which Build reports as missing art; diagnostics are the loader's findings, such as a model's build warnings.
type ArtLoader func(path string, w, h int) (image.Image, []diag.Diagnostic, error)

// LoadImage is the ArtLoader for image files: PNG or JPEG, decoded as is.
func LoadImage(path string, _, _ int) (image.Image, []diag.Diagnostic, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil, nil
}

// Options are what Build draws.
type Options struct {
	Layout *Layout
	// LayoutFile names the layout in diagnostics and LayoutData is its text, for their lines; an empty LayoutFile is the built-in layout, whose findings point at the deck instead.
	LayoutFile string
	LayoutData []byte
	// BaseDir is the directory the layout's paths resolve against.
	BaseDir  string
	Deck     *deck.CardSet
	DeckFile string
	DeckData []byte
	// Strings are more string tables, after the layout's; Locale replaces the layout's.
	Strings []string
	Locale  string
	// Only draws just these card ids, in the deck's order.
	Only []string
	// Art loads art files; nil loads images only.
	Art ArtLoader
}

// BoxReport is how one text box of one card came out.
type BoxReport struct {
	Name     string  `json:"name"`
	Text     string  `json:"text"`
	Size     float64 `json:"size"` // fitted em size in layout pixels
	Lines    int     `json:"lines"`
	Overflow bool    `json:"overflow,omitempty"`
	Reason   string  `json:"reason,omitempty"`
}

// CardReport is how one card came out.
type CardReport struct {
	ID         string      `json:"id"`
	File       string      `json:"file,omitempty"`
	Frame      string      `json:"frame"` // '#rrggbb'
	Art        string      `json:"art,omitempty"`
	ArtMissing bool        `json:"artMissing,omitempty"`
	Boxes      []BoxReport `json:"boxes"`
	PixelHash  string      `json:"pixelHash,omitempty"`
}

// Face is one card's drawn face.
type Face struct {
	ID     string
	Image  *image.NRGBA
	Report CardReport
}

// Result is a drawn deck.
type Result struct {
	Faces  []Face
	Back   *image.NRGBA // nil without a back in the layout
	Locale string
	// Diagnostics are located findings: text that overflows its box, missing art, strings and glyphs.
	Diagnostics []diag.Diagnostic

	r *renderer
}

// renderer holds what drawing a card needs once loaded: fonts, strings and art.
type renderer struct {
	o      Options
	l      *Layout
	chains map[string]*localize.Chain
	table  *localize.Table
	locale string
	cards  []card
	art    map[string]artEntry
}

// card is one card to draw with its fields.
type card struct {
	index  int // in the deck
	def    *deck.Definition
	fields map[string]string
}

type artEntry struct {
	img image.Image
	ds  []diag.Diagnostic
	err error
}

// Build draws every card of the deck, or those of o.Only, and the back.
func Build(o Options) (*Result, error) {
	if o.Layout == nil || o.Deck == nil {
		return nil, errors.New("cardface: a layout and a deck are required")
	}
	if o.Art == nil {
		o.Art = LoadImage
	}
	r := &renderer{o: o, l: o.Layout, chains: map[string]*localize.Chain{}, art: map[string]artEntry{}}
	res := &Result{r: r}
	if err := r.loadStrings(); err != nil {
		return nil, err
	}
	res.Locale = r.locale
	for _, id := range o.Only {
		if !slices.ContainsFunc(o.Deck.Cards, func(d deck.Definition) bool { return d.ID == id }) {
			return nil, fmt.Errorf("cardface: the deck has no card %q", id)
		}
	}
	for _, id := range sortedKeys(r.l.Cards) {
		if !slices.ContainsFunc(o.Deck.Cards, func(d deck.Definition) bool { return d.ID == id }) {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCardfaceUnknownCard, Stage: diag.StageParse, File: o.LayoutFile, Field: loaderr.Join("cards", id), Object: id,
				Message: fmt.Sprintf("the layout sets fields of card %q, which the deck does not have", id), Fix: "correct the id or remove the entry"}
			d.Locate(o.LayoutData)
			res.Diagnostics = append(res.Diagnostics, d)
		}
	}
	for i := range o.Deck.Cards {
		def := &o.Deck.Cards[i]
		if len(o.Only) > 0 && !slices.Contains(o.Only, def.ID) {
			continue
		}
		if !cardID.MatchString(def.ID) || def.ID == NameBack || def.ID == NameAtlas || strings.HasPrefix(def.ID, "print-") {
			return nil, fmt.Errorf("cardface: card id %q cannot name its file: use letters, digits, '_', '.' or '-', and not back, atlas or print-*", def.ID)
		}
		name := def.Name
		if r.table != nil {
			if s, ok := r.table.Lookup(r.locale, def.Name); ok {
				name = s
			} else if _, over := r.l.Cards[def.ID][FieldName]; !over {
				d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCardfaceMissingString, Stage: diag.StageBuild, File: o.DeckFile, Field: fmt.Sprintf("cards[%d].name", i), Object: def.ID,
					Message: fmt.Sprintf("%s: no string for the name %q; the card shows the key", r.locale, def.Name), Fix: "add the key to a string table"}
				d.Locate(o.DeckData)
				res.Diagnostics = append(res.Diagnostics, d)
			}
		}
		fields, err := cardFields(def, name, r.translate, r.l.Cards[def.ID])
		if err != nil {
			return nil, err
		}
		r.cards = append(r.cards, card{index: i, def: def, fields: fields})
	}
	for _, c := range r.cards {
		img, rep, ds, err := r.face(c, 1, false)
		if err != nil {
			return nil, err
		}
		res.Faces = append(res.Faces, Face{ID: c.def.ID, Image: img, Report: rep})
		res.Diagnostics = append(res.Diagnostics, ds...)
	}
	if r.l.Back != nil {
		img, ds, err := r.back(1, false)
		if err != nil {
			return nil, err
		}
		res.Back = img
		res.Diagnostics = append(res.Diagnostics, ds...)
	}
	diag.Sort(res.Diagnostics)
	return res, nil
}

// loadStrings reads the string tables and picks the locale.
func (r *renderer) loadStrings() error {
	var paths []string
	for _, p := range r.l.Strings {
		paths = append(paths, r.path(p))
	}
	paths = append(paths, r.o.Strings...)
	r.locale = r.l.Locale
	if r.o.Locale != "" {
		r.locale = r.o.Locale
	}
	if len(paths) == 0 {
		return nil
	}
	r.table = localize.NewTable()
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		t, err := localize.ParseTable(p, data)
		if err != nil {
			return err
		}
		r.table.Merge(t)
	}
	if len(r.table.Locales) == 0 {
		return errors.New("cardface: the string tables hold no locale")
	}
	if r.locale == "" {
		r.locale = r.table.Locales[0]
	}
	if !slices.Contains(r.table.Locales, r.locale) {
		return fmt.Errorf("cardface: locale %q is in no string table (have %s)", r.locale, strings.Join(r.table.Locales, ", "))
	}
	return nil
}

// path resolves a layout path against the base directory.
// translate returns the string tables' text for key in the locale, or key when they have none.
func (r *renderer) translate(key string) string {
	if r.table != nil {
		if s, ok := r.table.Lookup(r.locale, key); ok {
			return s
		}
	}
	return key
}

func (r *renderer) path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.o.BaseDir, filepath.FromSlash(p))
}

// chain returns the font chain of a font name or file, with the layout's fallbacks after it.
func (r *renderer) chain(font string) (*localize.Chain, error) {
	if c, ok := r.chains[font]; ok {
		return c, nil
	}
	var fonts []*localize.Font
	for _, name := range append([]string{font}, r.l.Fallback...) {
		data, ok := embeddedFonts[name]
		label := "go:" + name
		if !ok {
			var err error
			if data, err = os.ReadFile(r.path(name)); err != nil {
				return nil, fmt.Errorf("cardface: font: %w", err)
			}
			label = filepath.Base(name)
		}
		f, err := localize.ParseFont(label, data)
		if err != nil {
			return nil, fmt.Errorf("cardface: font: %w", err)
		}
		fonts = append(fonts, f)
	}
	c, err := localize.NewChain(fonts...)
	if err != nil {
		return nil, err
	}
	r.chains[font] = c
	return c, nil
}

// layoutColor resolves a layout colour, frame meaning the card's frame colour.
func layoutColor(v string, frame color.NRGBA) color.NRGBA {
	if v == ColorFrame {
		return frame
	}
	c, _ := localize.ParseColor(v) // checked by ParseLayout
	return c
}

// frameColor is the card's frame colour: its frame.by field's entry in frame.colors, or the default.
func (r *renderer) frameColor(c card) color.NRGBA {
	f := r.l.Frame
	v := c.fields[f.By]
	if f.By == FieldKeywords {
		for _, k := range c.def.Keywords {
			if _, ok := f.Colors[k]; ok {
				v = k
				break
			}
		}
	}
	if col, ok := f.Colors[v]; ok && f.By != "" {
		return layoutColor(col, color.NRGBA{})
	}
	return layoutColor(f.Default, color.NRGBA{})
}

// locate points d at the layout field, or at the card in the deck for the built-in layout.
func (r *renderer) locate(d *diag.Diagnostic, layoutField string, c card) {
	if r.o.LayoutFile != "" {
		d.File, d.Field = r.o.LayoutFile, layoutField
		d.Locate(r.o.LayoutData)
		return
	}
	d.File, d.Field = r.o.DeckFile, fmt.Sprintf("cards[%d]", c.index)
	d.Locate(r.o.DeckData)
}

// face draws card c at scale s, with square corners for print.
func (r *renderer) face(c card, s float64, square bool) (*image.NRGBA, CardReport, []diag.Diagnostic, error) {
	l := r.l
	w, h := int(float64(l.Size[0])*s+0.5), int(float64(l.Size[1])*s+0.5)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fc := r.frameColor(c)
	rep := CardReport{ID: c.def.ID, Frame: fmt.Sprintf("#%02x%02x%02x", fc.R, fc.G, fc.B), Boxes: []BoxReport{}}
	var ds []diag.Diagnostic
	rad := float64(*l.Radius) * s
	if square {
		rad = 0
	}
	whole := frect{0, 0, float64(w), float64(h)}
	fill(img, ShapeRound, whole, rad, fc)
	fw := float64(*l.Frame.Width) * s
	fill(img, ShapeRound, whole.inset(fw), max(0, rad-fw), layoutColor(l.Background, fc))

	if a := l.Art; a != nil {
		ar := scaled(a.Rect, s)
		bg := layoutColor(a.Background, fc)
		fill(img, ShapeRect, ar, 0, bg)
		rel := l.art.expand(c.fields)
		field := "art.path"
		file := r.path(rel)
		if c.def.Art != "" {
			rel = c.def.ArtPath(filepath.ToSlash(r.o.DeckFile))
			field, file = "", filepath.FromSlash(rel)
		}
		if p, ok := l.Cards[c.def.ID][FieldArt]; ok {
			rel, field = p, loaderr.Join("cards", c.def.ID, FieldArt)
			file = r.path(rel)
		}
		rep.Art = rel
		var missing string
		if strings.TrimSpace(rel) == "" {
			missing = "art.path is empty for this card"
		} else {
			px := ar.pixels()
			e := r.loadArt(file, px.Dx(), px.Dy())
			if s == 1 {
				ds = append(ds, e.ds...)
			}
			switch {
			case errors.Is(e.err, fs.ErrNotExist):
				missing = fmt.Sprintf("no art file %s", rel)
			case e.err != nil:
				return nil, rep, nil, fmt.Errorf("cardface: card %s: art %s: %w", c.def.ID, rel, e.err)
			case e.img == nil:
				missing = fmt.Sprintf("art %s drew nothing", rel)
			default:
				placeImage(img, px, e.img, a.Fit)
			}
		}
		if missing != "" {
			rep.ArtMissing = true
			placeholder(img, ar.inset(ar.w()*0.2), shade(bg, 1.35), max(1, 2*s))
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCardfaceArtMissing, Stage: diag.StageBuild, Object: c.def.ID,
				Message: fmt.Sprintf("card %s: %s; the art region shows a placeholder", c.def.ID, missing), Fix: "add the art file, or set the card's art in the layout's cards"}
			if field == "" {
				d.File, d.Field = r.o.DeckFile, fmt.Sprintf("cards[%d].art", c.index)
				d.Locate(r.o.DeckData)
			} else {
				r.locate(&d, field, c)
			}
			ds = append(ds, d)
		}
		stroke(img, ShapeRect, ar, 0, max(1, 1.5*s), shade(fc, 0.6))
	}

	for i, b := range l.Boxes {
		text := strings.TrimSpace(l.boxes[i].expand(c.fields))
		if text == "" {
			continue
		}
		br := scaled(b.Rect, s)
		brad := min(br.w(), br.h()) * 0.3
		if b.Fill != "" {
			fill(img, b.Shape, br, brad, layoutColor(b.Fill, fc))
		}
		if b.Stroke != "" {
			stroke(img, b.Shape, br, brad, max(1, 2*s), layoutColor(b.Stroke, fc))
		}
		inner := br
		if b.Shape == ShapeCircle {
			// The largest square inside the circle.
			inner = br.inset(min(br.w(), br.h()) * (1 - 1/math.Sqrt2) / 2)
		}
		tr := inner.inset(float64(b.Pad) * s).pixels()
		chain, err := r.chain(b.Font)
		if err != nil {
			return nil, rep, nil, err
		}
		fit, err := localize.Layout(chain, text, localize.Style{
			Width: float64(tr.Dx()), Height: float64(tr.Dy()), MinSize: b.Size[0] * s, MaxSize: b.Size[1] * s,
			Align: b.Align, VAlign: b.VAlign, Direction: localize.DirAuto, MaxLines: b.MaxLines, LineSpacing: b.LineSpacing,
		})
		if err != nil {
			return nil, rep, nil, fmt.Errorf("cardface: card %s: box %s: %w", c.def.ID, b.Name, err)
		}
		localize.Draw(chain, img, fit, tr, layoutColor(b.Color, fc))
		rep.Boxes = append(rep.Boxes, BoxReport{Name: b.Name, Text: text, Size: fit.Size / s, Lines: len(fit.Lines), Overflow: fit.Overflow, Reason: fit.Reason})
		field := fmt.Sprintf("boxes[%d]", i)
		if fit.Overflow {
			sev := diag.Error
			if b.Overflow == localize.OverflowWarn {
				sev = diag.Warning
			}
			d := diag.Diagnostic{Severity: sev, Code: diag.CodeCardfaceOverflow, Stage: diag.StageBuild, Object: c.def.ID,
				Message: fmt.Sprintf("card %s: box %s: text overflows at the minimum size %gpx: %s", c.def.ID, b.Name, b.Size[0], fit.Reason),
				Fix:     "enlarge the box, lower its minimum size, allow more lines or shorten the card's text"}
			r.locate(&d, field, c)
			ds = append(ds, d)
		}
		if len(fit.Missing) > 0 {
			var runes []string
			for _, m := range fit.Missing {
				runes = append(runes, fmt.Sprintf("U+%04X %s", m, localize.Script(m)))
			}
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeCardfaceMissingGlyph, Stage: diag.StageBuild, Object: c.def.ID,
				Message: fmt.Sprintf("card %s: box %s: no font has %s; they are left out", c.def.ID, b.Name, strings.Join(runes, ", ")),
				Fix:     "add a fallback font that covers them"}
			r.locate(&d, field, c)
			ds = append(ds, d)
		}
	}
	return img, rep, ds, nil
}

// back draws the card back at scale s.
func (r *renderer) back(s float64, square bool) (*image.NRGBA, []diag.Diagnostic, error) {
	l, b := r.l, r.l.Back
	w, h := int(float64(l.Size[0])*s+0.5), int(float64(l.Size[1])*s+0.5)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fc := layoutColor(b.Frame, color.NRGBA{})
	rad := float64(*l.Radius) * s
	if square {
		rad = 0
	}
	whole := frect{0, 0, float64(w), float64(h)}
	fill(img, ShapeRound, whole, rad, fc)
	fw := float64(*l.Frame.Width) * s
	inner := whole.inset(fw)
	fill(img, ShapeRound, inner, max(0, rad-fw), layoutColor(b.Background, fc))
	ring := inner.inset(max(2, fw))
	stroke(img, ShapeRound, ring, max(0, rad-2*fw), max(1, 1.5*s), fc)
	var ds []diag.Diagnostic
	if b.Image != "" {
		px := ring.inset(max(2, fw)).pixels()
		e := r.loadArt(r.path(b.Image), px.Dx(), px.Dy())
		switch {
		case errors.Is(e.err, fs.ErrNotExist):
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCardfaceArtMissing, Stage: diag.StageBuild, File: r.o.LayoutFile, Field: "back.image", Object: NameBack,
				Message: fmt.Sprintf("the back: no image file %s", b.Image), Fix: "add the image file or remove back.image"}
			d.Locate(r.o.LayoutData)
			ds = append(ds, d)
		case e.err != nil:
			return nil, nil, fmt.Errorf("cardface: back image %s: %w", b.Image, e.err)
		case e.img != nil:
			placeImage(img, px, e.img, FitContain)
		}
	} else {
		d := ring.inset(min(ring.w(), ring.h()) * 0.18)
		cx, cy := (d.x0+d.x1)/2, (d.y0+d.y1)/2
		half := min(d.w(), d.h()) / 2
		dm := frect{cx - half*0.8, cy - half*1.1, cx + half*0.8, cy + half*1.1}
		bw, bh := img.Rect.Dx(), img.Rect.Dy()
		localize.Paint(img, mask(bw, bh, diamond(dm)), image.Point{}, shade(layoutColor(b.Background, fc), 1.25))
		in := dm.inset(max(2, 4*s))
		localize.Paint(img, mask(bw, bh, diamond(in)), image.Point{}, layoutColor(b.Background, fc))
	}
	if t := strings.TrimSpace(b.Text); t != "" {
		chain, err := r.chain(b.Font)
		if err != nil {
			return nil, nil, err
		}
		tr := ring.inset(ring.w() * 0.12).pixels()
		fit, err := localize.Layout(chain, t, localize.Style{Width: float64(tr.Dx()), Height: float64(tr.Dy()), MinSize: b.Size[0] * s, MaxSize: b.Size[1] * s, Align: localize.AlignCenter, VAlign: localize.VAlignMiddle, Direction: localize.DirAuto, LineSpacing: 1})
		if err != nil {
			return nil, nil, fmt.Errorf("cardface: back text: %w", err)
		}
		localize.Draw(chain, img, fit, tr, layoutColor(b.Color, fc))
		if fit.Overflow && s == 1 {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeCardfaceOverflow, Stage: diag.StageBuild, File: r.o.LayoutFile, Field: "back.text", Object: NameBack,
				Message: fmt.Sprintf("the back: text overflows at the minimum size %gpx: %s", b.Size[0], fit.Reason), Fix: "shorten the text or lower back.size's minimum"}
			d.Locate(r.o.LayoutData)
			ds = append(ds, d)
		}
	}
	return img, ds, nil
}

// loadArt loads and caches the art at path for a w by h region.
func (r *renderer) loadArt(path string, w, h int) artEntry {
	key := fmt.Sprintf("%s\x00%dx%d", path, w, h)
	if e, ok := r.art[key]; ok {
		return artEntry{img: e.img, err: e.err}
	}
	var e artEntry
	if _, err := os.Stat(path); err != nil {
		e.err = err
	} else {
		e.img, e.ds, e.err = r.o.Art(path, w, h)
	}
	r.art[key] = e
	return e
}

// Atlas packs the faces, then the back, into one sheet, names the card ids and back.
func (res *Result) Atlas(maxSize, pad int) (*mediasprite.SpriteAtlasResult, error) {
	var in []mediasprite.SpriteAtlasInput
	for _, f := range res.Faces {
		in = append(in, mediasprite.SpriteAtlasInput{Name: f.ID, Image: f.Image})
	}
	if res.Back != nil {
		in = append(in, mediasprite.SpriteAtlasInput{Name: NameBack, Image: res.Back})
	}
	if len(in) == 0 {
		return nil, errors.New("cardface: no card to pack")
	}
	return mediasprite.PackSpriteAtlas(in, mediasprite.SpriteAtlasOptions{MaxSize: maxSize, Pad: pad})
}

// PixelHash is the hex SHA-256 of img's NRGBA bytes row by row, so two runs compare at a glance.
func PixelHash(img *image.NRGBA) string {
	h := sha256.New()
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		h.Write(img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)])
	}
	return hex.EncodeToString(h.Sum(nil))
}
