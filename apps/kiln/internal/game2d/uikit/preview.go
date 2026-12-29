package uikit

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Preview size in units.
const (
	previewW = 600
	previewH = 396
	// previewBarH is a progress bar's height, which holds the borders of its fill in every style.
	previewBarH = 20
)

// previewer lays the kit's sprites out as a settings screen, each 9-slice sprite stretched by its borders as an engine stretches it, at the kit's largest scale.
type previewer struct {
	k     *Kit
	a     *Atlas
	s     float64
	dst   *image.RGBA
	faces map[float64]font.Face
}

// Preview draws the kit's widgets in their states on a mock settings screen, with text in Go Medium, so a style can be judged at a glance.
func (k *Kit) Preview() *image.NRGBA {
	a := &k.Atlases[len(k.Atlases)-1]
	s := a.Scale
	p := &previewer{k: k, a: a, s: float64(s), dst: image.NewRGBA(image.Rect(0, 0, previewW*s, previewH*s)), faces: map[float64]font.Face{}}
	c := k.c
	bg := c.surface.darken(0.3)
	if c.dark {
		bg = c.surface.darken(0.45)
	}
	draw.Draw(p.dst, p.dst.Bounds(), image.NewUniform(toColor(bg)), image.Point{}, draw.Src)

	p.box("panel_normal", 12, 12, previewW-24, previewH-24)
	p.label("Settings", 36, 46, c.text, 15)

	// Buttons in every state.
	for i, st := range States {
		x := 36 + float64(i)*106
		name := SpriteName("button", "", st)
		if p.box(name, x, 62, 96, 34) {
			p.centred(map[string]string{"normal": "Play", "hover": "Hover", "pressed": "Pressed", "disabled": "Disabled", "focused": "Focused"}[st], name, x, 62, 96, 34, 13)
		}
	}

	// Tabs on an inner panel holding text fields, checkboxes and toggles.
	p.box("panel_normal", 36, 146, 360, 120)
	for i, t := range []struct{ state, text string }{{"pressed", "Audio"}, {"normal", "Video"}, {"hover", "Controls"}, {"disabled", "Online"}} {
		x := 44 + float64(i)*88
		name := SpriteName("tab", "", t.state)
		if p.box(name, x, 116, 84, 32) {
			p.centred(t.text, name, x, 116, 84, 30, 12)
		}
	}
	for i, t := range []struct{ state, text string }{{"normal", "Player name"}, {"focused", "Kiln|"}} {
		x := 56 + float64(i)*170
		name := SpriteName("textfield", "", t.state)
		if p.box(name, x, 166, 156, 30) {
			col := k.c.fieldText
			if t.state == "normal" {
				col = col.withAlpha(0.55)
			}
			p.label(t.text, x+8, 166+20, col, 12)
		}
	}
	for i, t := range []struct{ part, text string }{{"on", "Music"}, {"off", "Subtitles"}} {
		x := 56 + float64(i)*110
		if p.icon(SpriteName("checkbox", t.part, "normal"), x, 214) {
			p.label(t.text, x+24, 214+14, c.text, 12)
		}
	}
	for i, part := range []string{"on", "off"} {
		p.icon(SpriteName("toggle", part, "normal"), 286+float64(i)*50, 210)
	}

	// Checkbox, toggle and thumb states, in the right column.
	for i, st := range States {
		y := 152 + float64(i)*24
		p.icon(SpriteName("checkbox", "on", st), 424, y)
		p.icon(SpriteName("checkbox", "off", st), 448, y)
		p.icon(SpriteName("toggle", "on", st), 476, y-2)
		p.icon(SpriteName("slider", "thumb", st), 532, y)
	}

	// Slider and progress bars.
	p.label("Volume", 36, 300, c.text, 12)
	if p.box("slider_track_normal", 100, 292, 200, 6) {
		p.box("slider_fill_normal", 100, 292, 120, 6)
		p.icon("slider_thumb_normal", 220-8, 295-8)
	}
	p.label("Loading", 36, 332, c.text, 12)
	if p.box("progress_bg_normal", 100, 318, 200, previewBarH) {
		p.box("progress_fill_normal", 100, 318, 140, previewBarH)
	}
	p.label("Health", 36, 362, c.text, 12)
	if p.box("progress_bg_normal", 100, 348, 200, previewBarH) {
		p.box("progress_fill_danger_normal", 100, 348, 140, previewBarH)
	}

	// Tooltip, disabled field and scrollbars.
	if p.box("tooltip_normal", 324, 286, 120, 28) {
		p.centred("Tooltip", "tooltip_normal", 324, 286, 120, 28, 12)
	}
	if p.box("textfield_disabled", 324, 324, 120, 28) {
		p.label("Read only", 332, 343, k.c.stateText(k.c.fieldText, "disabled"), 12)
	}
	if p.box("scrollbar_track_normal", 556, 286, 12, 76) {
		p.box("scrollbar_thumb_hover", 556, 300, 12, 32)
	}
	if p.box("scrollbar_track_normal", 460, 350, 84, 12) {
		p.box("scrollbar_thumb_normal", 476, 350, 40, 12)
	}
	return toNRGBA(p.dst)
}

func toColor(c rgba) color.NRGBA { return color.NRGBA{to8(c.r), to8(c.g), to8(c.b), to8(c.a)} }

func toNRGBA(src *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, image.Point{}, draw.Src)
	return out
}

func (p *previewer) px(v float64) int { return int(math.Round(v * p.s)) }

// rect is where box draws s: at least as large as its borders, which keep their size.
func (p *previewer) rect(s Sprite, x, y, w, h float64) image.Rectangle {
	x0, y0 := p.px(x-s.Pad[0]), p.px(y-s.Pad[1])
	x1, y1 := p.px(x+w+s.Pad[2]), p.px(y+h+s.Pad[3])
	bd := s.scaledBorder(p.a.Scale)
	return image.Rect(x0, y0, x0+max(x1-x0, bd[0]+bd[2]), y0+max(y1-y0, bd[1]+bd[3]))
}

// box draws a 9-slice sprite stretched so its body fills the w x h unit rectangle at (x, y); it reports false when the kit has no such sprite.
func (p *previewer) box(name string, x, y, w, h float64) bool {
	s, ok := p.k.Sprite(name)
	if !ok || s.Icon {
		return false
	}
	at := p.rect(s, x, y, w, h)
	bd := s.scaledBorder(p.a.Scale)
	img := p.a.Sprites[name]
	opts := mediatexpack.DefaultTex9SliceOptions()
	opts.Width, opts.Height = at.Dx(), at.Dy()
	opts.Left, opts.Top, opts.Right, opts.Bottom = bd[0], bd[1], bd[2], bd[3]
	opts.LeftSet, opts.TopSet, opts.RightSet, opts.BottomSet = true, true, true, true
	out, _, err := mediatexpack.Tex9Slice(img, opts)
	if err != nil {
		return false
	}
	draw.Draw(p.dst, at, out, image.Point{}, draw.Over)
	return true
}

// icon draws a sprite at its own size with its body's top left at (x, y).
func (p *previewer) icon(name string, x, y float64) bool {
	s, ok := p.k.Sprite(name)
	if !ok {
		return false
	}
	img := p.a.Sprites[name]
	x0, y0 := p.px(x-s.Pad[0]), p.px(y-s.Pad[1])
	draw.Draw(p.dst, img.Bounds().Add(image.Pt(x0, y0)), img, image.Point{}, draw.Over)
	return true
}

func (p *previewer) face(size float64) font.Face {
	if f, ok := p.faces[size]; ok {
		return f
	}
	var f font.Face
	if fnt, err := opentype.Parse(gomedium.TTF); err == nil {
		f, _ = opentype.NewFace(fnt, &opentype.FaceOptions{Size: size * p.s, DPI: 72, Hinting: font.HintingNone})
	}
	p.faces[size] = f
	return f
}

// label draws text with its baseline's left end at (x, y).
func (p *previewer) label(text string, x, y float64, col rgba, size float64) {
	f := p.face(size)
	if f == nil || text == "" {
		return
	}
	d := font.Drawer{Dst: p.dst, Src: image.NewUniform(toColor(col)), Face: f, Dot: fixed.Point26_6{X: fixed.I(p.px(x)), Y: fixed.I(p.px(y))}}
	d.DrawString(text)
}

// centred draws text centred in the w x h unit body at (x, y) in the colour and offset of sprite.
func (p *previewer) centred(text, sprite string, x, y, w, h, size float64) {
	s, _ := p.k.Sprite(sprite)
	f := p.face(size)
	if f == nil || s.Text == "" {
		return
	}
	adv := float64(font.MeasureString(f, text)) / 64 / p.s
	m := f.Metrics()
	asc := float64(m.Ascent-m.Descent) / 64 / p.s
	top, bottom := s.Content[1], s.Content[3]
	cy := y + top + (h-top-bottom)/2 + s.TextOffset
	if h-top-bottom < asc {
		cy = y + h/2 + s.TextOffset
	}
	p.label(text, x+(w-adv)/2, cy+asc/2, parseHex(s.Text), size)
}
