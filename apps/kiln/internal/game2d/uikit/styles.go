package uikit

import (
	"image"
	"math"
)

// ringRoom is the transparent margin around a focusable control's body, room for the focus ring (2 units, 1 unit off the body) and a soft drop shadow.
const ringRoom = 3

// centre is the side of a 9-slice sprite's middle, in units: the middle is one flat colour, so it only needs to be wide enough that engines sampling bilinearly never read across into the borders.
const centre = 4

// layer is one look drawn into a box of a sprite.
type layer struct {
	l          look
	x, y, w, h float64
}

// partDraw is everything needed to draw one sprite and describe it to engines. Sizes are in units, which are pixels at scale 1.
type partDraw struct {
	w, h    int
	border  [4]int     // 9-slice insets: left, top, right, bottom; all zero for an icon
	pad     [4]float64 // how far the drawing reaches past the body, which engines lay out by
	content [4]float64 // text padding from the body's edges
	text    rgba       // colour of text drawn on it, zero alpha for none
	offset  float64    // how far its text moves down, for a pressed button
	layers  []layer
	glyphs  []func(x, y, px float64, p *premul)
}

func (d *partDraw) render(scale int) *image.NRGBA {
	return render(d.w, d.h, scale, d.shade)
}

func (d *partDraw) shade(x, y, px float64) premul {
	var p premul
	for i := range d.layers {
		ly := &d.layers[i]
		if x < ly.x || y < ly.y || x > ly.x+ly.w || y > ly.y+ly.h {
			continue
		}
		p.overPremul(ly.l.draw(ly.w, ly.h, x-ly.x, y-ly.y, px))
	}
	for _, g := range d.glyphs {
		g(x, y, px, &p)
	}
	return p
}

// renderStretched draws a 9-slice part's look directly at w x h units, which a correct 9-slice sprite stretched to that size reproduces.
func (d *partDraw) renderStretched(w, h, scale int) *image.NRGBA {
	l := d.layers[0].l
	return render(w, h, scale, func(x, y, px float64) premul { return l.draw(float64(w), float64(h), x, y, px) })
}

// builder draws one style in one palette.
type builder struct {
	style string
	c     colors
}

// box makes a 9-slice part of one look, border units from each edge.
func (b *builder) box(l look, border [4]int, content [4]float64, text rgba) partDraw {
	w, h := border[0]+centre+border[2], border[1]+centre+border[3]
	return partDraw{w: w, h: h, border: border, pad: l.pad, content: content, text: text, layers: []layer{{l: l, w: float64(w), h: float64(h)}}}
}

func borders(l, t, r, b int) [4]int { return [4]int{l, t, r, b} }

func (b *builder) ringColor() rgba {
	c := b.c
	switch b.style {
	case "fantasy":
		return c.trim.lighten(0.3)
	case "scifi":
		return c.accent.lighten(0.45).withAlpha(0.95)
	}
	if c.dark {
		return c.accent.lighten(0.3)
	}
	return c.accent
}

// focus adds the focus ring for the focused state.
func (b *builder) focus(l *look, state string) {
	if state == "focused" {
		l.ring, l.ringW, l.ringGap = b.ringColor(), 2, 1
	}
}

// outlineOn is a quiet outline for a face on the surface.
func (b *builder) outlineOn(face rgba) rgba {
	if b.c.dark {
		return face.lighten(0.12)
	}
	return face.darken(0.22)
}

var (
	white  = rgba{1, 1, 1, 1}
	shadow = rgba{0, 0, 0, 1}
)

// part draws widget's part in state.
func (b *builder) part(widget, part, state string) partDraw {
	if part == ringPart {
		d := b.part(widget, "", "focused")
		l := d.layers[0].l
		l.ringOnly, l.shadow = true, rgba{}
		d.layers[0].l = l
		d.text, d.offset = rgba{}, 0
		return d
	}
	switch widget {
	case "button":
		return b.button(state)
	case "panel":
		return b.panel()
	case "tooltip":
		return b.tooltip()
	case "textfield":
		return b.textfield(state)
	case "tab":
		return b.tab(state)
	case "slider":
		if part == "thumb" {
			return b.thumb(state)
		}
		return b.track(part == "fill", state)
	case "progress":
		switch part {
		case "fill":
			return b.progressFill(b.c.accent)
		case "fill_danger":
			return b.progressFill(parseHex(DangerColor))
		}
		return b.progressBg()
	case "scrollbar":
		if part == "thumb" {
			return b.scrollThumb(state)
		}
		return b.scrollTrack()
	case "checkbox":
		return b.checkbox(part == "on", state)
	case "toggle":
		return b.toggle(part == "on", state)
	}
	panic("uikit: unknown widget " + widget)
}

func (b *builder) button(state string) partDraw {
	c := b.c
	l := look{pad: uniform(ringRoom)}
	face := c.state(c.accent, state)
	text := c.onAccent
	offset := 0.0
	var inner int
	content := [4]float64{14, 7, 14, 7}
	switch b.style {
	case "flat":
		inner = 7
		l.radius = uniform(6)
		l.face, l.outline, l.outlineC = face, 1, face.darken(0.18)
		l.gloss, l.glossD = 0.14, 1.5
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.3), 1, 1
		switch state {
		case "pressed":
			l.gloss, l.shadowY = 0, 0.5
		case "disabled":
			l.shadow = rgba{}
		}
	case "bevel":
		inner = 9
		l.radius = uniform(4)
		l.face, l.outline, l.outlineC = face, 1, c.state(c.trim, state)
		l.lip, l.lipC = 3, face.darken(0.38)
		l.gloss, l.glossD = 0.2, 5
		l.bevel, l.bevelHi, l.bevelLo = 1.5, white.withAlpha(0.45), shadow.withAlpha(0.22)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.25), 1, 1
		content[3] += 3
		if state == "pressed" {
			l.pad[1] += 2
			l.lip, l.gloss = 1, 0.06
			offset = 2
		}
	case "fantasy":
		inner = 11
		trim := c.state(c.trim, state)
		l.radius = uniform(3)
		l.face, l.outline, l.outlineC = face, 1, trim.darken(0.72)
		l.rim, l.rimC, l.line, l.lineC = 2, trim, 1, face.darken(0.6)
		l.gloss, l.glossD, l.shade, l.shadeD = 0.14, 4, 0.2, 4
		l.lip, l.lipC = 2, trim.darken(0.5)
		l.shadow, l.shadowY, l.shadowSoft = rgba{0.08, 0.04, 0, 0.35}, 1, 1
		content = [4]float64{16, 8, 16, 10}
		if state == "pressed" {
			l.pad[1] += 1.5
			l.lip, l.gloss = 0.5, 0.04
			offset = 1.5
		}
	case "scifi":
		inner = 9
		l.chamfer = [4]float64{5, 1.5, 5, 1.5}
		tint, glow := 0.16, 0.3
		if state == "hover" {
			tint, glow = 0.28, 0.5
		}
		l.face = c.surface.mix(c.accent, tint).withAlpha(0.9)
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.85)
		l.glow, l.glowC = 3.5, c.accent.withAlpha(glow)
		l.bracket, l.bracketW, l.bracketC = 7, 2, c.accent.lighten(0.35)
		text = c.text
		switch state {
		case "pressed":
			l.face, l.glowC = c.accent.withAlpha(0.88), white.withAlpha(0.35)
			text = c.onAccent
		case "disabled":
			l.face = c.disabled(l.face)
			l.outlineC = c.disabled(c.accent).withAlpha(0.5)
			l.glow, l.bracket = 0, 0
		}
	}
	b.focus(&l, state)
	n := ringRoom + inner
	d := b.box(l, borders(n, n, n, n), content, c.stateText(text, state))
	d.pad = uniform(ringRoom)
	d.offset = offset
	return d
}

func (b *builder) panel() partDraw {
	c := b.c
	l := look{pad: [4]float64{4, 4, 4, 5}, face: c.surface}
	var inner int
	switch b.style {
	case "flat":
		inner = 9
		l.radius = uniform(8)
		l.outline, l.outlineC = 1, b.outlineOn(c.surface)
		l.gloss, l.glossD = 0.04, 1.5
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.35), 2, 2.5
	case "bevel":
		inner = 8
		l.radius = uniform(5)
		l.outline, l.outlineC = 1, c.trim
		l.bevel, l.bevelHi, l.bevelLo = 2, white.withAlpha(0.7), shadow.withAlpha(0.18)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.3), 2, 2
	case "fantasy":
		inner = 11
		l.radius = uniform(4)
		l.outline, l.outlineC = 1, c.trim.darken(0.72)
		l.rim, l.rimC, l.line, l.lineC = 3, c.trim, 1, c.trim.darken(0.6)
		l.inset, l.insetC = 5, c.trim.darken(0.55).withAlpha(0.35)
		l.studR, l.studAt, l.studC = 1.8, 2.5, c.trim
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.35), 2, 2
	case "scifi":
		inner = 14
		l.chamfer = [4]float64{10, 3, 10, 3}
		l.face = c.surface.withAlpha(0.92)
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.65)
		l.glow, l.glowC = 4, c.accent.withAlpha(0.16)
		l.bracket, l.bracketW, l.bracketC = 13, 2, c.accent.lighten(0.2)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.4), 2, 2.5
	}
	d := b.box(l, borders(4+inner, 4+inner, 4+inner, 5+inner), uniform(16), c.text)
	return d
}

func (b *builder) tooltip() partDraw {
	c := b.c
	l := look{pad: [4]float64{3, 3, 3, 4}, face: c.tooltip}
	text := c.tooltipText
	var inner int
	switch b.style {
	case "flat":
		inner = 6
		l.radius = uniform(5)
		l.outline, l.outlineC = 1, c.tooltip.lighten(0.12)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.35), 1.5, 1.5
	case "bevel":
		inner = 5
		l.radius = uniform(3)
		l.outline, l.outlineC = 1, c.tooltip.darken(0.5)
		l.bevel, l.bevelHi, l.bevelLo = 1, white.withAlpha(0.22), shadow.withAlpha(0.2)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.3), 1.5, 1.5
	case "fantasy":
		inner = 7
		l.face = c.surface.lighten(0.3)
		l.radius = uniform(2)
		l.outline, l.outlineC = 1, c.trim.darken(0.72)
		l.rim, l.rimC, l.line, l.lineC = 1.5, c.trim, 1, c.trim.darken(0.6)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.35), 1.5, 1.5
		text = c.text
	case "scifi":
		inner = 6
		l.face = c.surface.darken(0.3).withAlpha(0.94)
		l.chamfer = [4]float64{4, 0, 4, 0}
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.7)
		l.glow, l.glowC = 2.5, c.accent.withAlpha(0.2)
		text = c.text
	}
	return b.box(l, borders(3+inner, 3+inner, 3+inner, 4+inner), [4]float64{8, 5, 8, 5}, text)
}

func (b *builder) textfield(state string) partDraw {
	c := b.c
	l := look{pad: uniform(ringRoom), face: c.field}
	if state == "disabled" {
		l.face = c.disabled(c.field)
	}
	var inner int
	switch b.style {
	case "flat":
		inner = 7
		l.radius = uniform(5)
		o := b.outlineOn(c.surface).mix(c.text, 0.15)
		switch state {
		case "hover":
			o = o.mix(c.text, 0.35)
		case "focused":
			o = c.accent
		case "disabled":
			o = c.disabled(o)
		}
		l.outline, l.outlineC = 1, o
		l.inset, l.insetC = 2.5, shadow.withAlpha(0.18)
	case "bevel":
		inner = 7
		l.radius = uniform(3)
		l.outline, l.outlineC = 1, c.state(c.trim, state)
		if state == "focused" {
			l.outlineC = c.accent.darken(0.2)
		}
		l.bevel, l.bevelHi, l.bevelLo, l.invert = 1.5, white.withAlpha(0.8), shadow.withAlpha(0.3), true
	case "fantasy":
		inner = 8
		l.face = c.surface.lighten(0.45)
		if state == "disabled" {
			l.face = c.disabled(l.face)
		}
		l.radius = uniform(2)
		l.outline, l.outlineC = 1, c.state(c.trim, state).darken(0.72)
		l.rim, l.rimC = 1, c.state(c.trim, state)
		if state == "hover" || state == "focused" {
			l.rimC = c.trim.lighten(0.2)
		}
		l.inset, l.insetC = 3, c.trim.darken(0.5).withAlpha(0.4)
	case "scifi":
		inner = 7
		l.face = c.surface.darken(0.35).withAlpha(0.92)
		l.chamfer = [4]float64{0, 0, 4, 0}
		a := map[string]float64{"normal": 0.4, "hover": 0.6, "focused": 0.95, "disabled": 0.2}[state]
		l.outline, l.outlineC = 1, c.accent.withAlpha(a)
		if state == "focused" {
			l.glow, l.glowC = 3, c.accent.withAlpha(0.25)
		}
	}
	b.focus(&l, state)
	n := ringRoom + inner
	d := b.box(l, borders(n, n, n, n), [4]float64{8, 6, 8, 6}, c.stateText(c.fieldText, state))
	return d
}

func (b *builder) tab(state string) partDraw {
	c := b.c
	selected := state == "pressed"
	unsel := c.surface.darken(0.1)
	if c.dark {
		unsel = c.surface.darken(0.22)
	}
	face := unsel
	switch state {
	case "hover":
		face = unsel.mix(c.surface, 0.55)
	case "pressed":
		face = c.surface
	case "disabled":
		face = c.disabled(unsel)
	}
	l := look{pad: [4]float64{ringRoom, ringRoom, ringRoom, 0}, openBottom: true, face: face}
	text := c.text.mix(c.surface, 0.35)
	if selected {
		text = c.text
	}
	var inner int
	switch b.style {
	case "flat":
		inner = 7
		l.radius = [4]float64{6, 6, 0, 0}
		l.outline, l.outlineC = 1, b.outlineOn(c.surface)
		if selected {
			l.bar, l.barC = 2, c.accent
		}
	case "bevel":
		inner = 8
		l.radius = [4]float64{4, 4, 0, 0}
		l.outline, l.outlineC = 1, c.state(c.trim, state)
		l.bevel, l.bevelHi, l.bevelLo = 1.5, white.withAlpha(0.5), shadow.withAlpha(0.15)
		if selected {
			l.gloss, l.glossD = 0.12, 4
		}
	case "fantasy":
		inner = 10
		l.radius = [4]float64{3, 3, 0, 0}
		trim := c.state(c.trim, state)
		if !selected {
			trim = trim.darken(0.25)
		}
		l.outline, l.outlineC = 1, trim.darken(0.72)
		l.rim, l.rimC, l.line, l.lineC = 2, trim, 1, trim.darken(0.6)
		if selected {
			l.gloss, l.glossD = 0.1, 4
		}
	case "scifi":
		inner = 9
		l.chamfer = [4]float64{5, 1.5, 0, 0}
		l.face = face.withAlpha(0.9)
		a := 0.5
		if selected || state == "hover" {
			a = 0.9
		}
		if state == "disabled" {
			a = 0.25
		}
		l.outline, l.outlineC = 1, c.accent.withAlpha(a)
		if selected {
			l.glow, l.glowC = 3, c.accent.withAlpha(0.25)
			l.bracket, l.bracketW, l.bracketC = 7, 2, c.accent.lighten(0.35)
		}
	}
	b.focus(&l, state)
	n := ringRoom + inner
	d := b.box(l, borders(n, n, n, 0), [4]float64{12, 6, 12, 6}, c.stateText(text, state))
	return d
}

// track is the slider's groove, or with fill its filled part: a pill 6 units thick.
func (b *builder) track(fill bool, state string) partDraw {
	c := b.c
	l := look{pad: uniform(1), radius: uniform(3)}
	if fill {
		l.face = c.accent
		switch b.style {
		case "bevel":
			l.outline, l.outlineC = 1, c.accent.darken(0.45)
			l.gloss, l.glossD = 0.25, 2.5
		case "fantasy":
			l.outline, l.outlineC = 1, c.trim.darken(0.8)
			l.gloss, l.glossD = 0.2, 2.5
		case "scifi":
			l.radius = uniform(0)
			l.face = c.accent.withAlpha(0.9)
			l.glow, l.glowC = 1.5, white.withAlpha(0.35)
		}
	} else {
		switch b.style {
		case "flat":
			l.face = c.field
			if !c.dark {
				l.face = c.surface.darken(0.15)
			}
		case "bevel":
			l.face = c.surface.darken(0.3)
			l.bevel, l.bevelHi, l.bevelLo, l.invert = 1, white.withAlpha(0.6), shadow.withAlpha(0.35), true
		case "fantasy":
			l.face = c.trim.darken(0.6)
			l.outline, l.outlineC = 1, c.trim.darken(0.8)
			l.inset, l.insetC = 2, shadow.withAlpha(0.4)
		case "scifi":
			l.radius = uniform(0)
			l.face = c.surface.darken(0.3).withAlpha(0.9)
			l.outline, l.outlineC = 1, c.accent.withAlpha(0.35)
		}
	}
	if state == "disabled" {
		l.face, l.outlineC = c.disabled(l.face), c.disabled(l.outlineC)
		l.glow = 0
	}
	return b.box(l, borders(4, 4, 4, 4), [4]float64{0, 3, 0, 3}, rgba{})
}

func (b *builder) progressBg() partDraw {
	c := b.c
	l := look{pad: uniform(1)}
	var n int
	switch b.style {
	case "flat":
		n = 8
		l.radius = uniform(7)
		l.face = c.field
		if !c.dark {
			l.face = c.surface.darken(0.15)
		}
	case "bevel":
		n = 7
		l.radius = uniform(4)
		l.face = c.surface.darken(0.25)
		l.outline, l.outlineC = 1, c.trim
		l.bevel, l.bevelHi, l.bevelLo, l.invert = 1.5, white.withAlpha(0.6), shadow.withAlpha(0.3), true
	case "fantasy":
		n = 8
		l.radius = uniform(3)
		l.face = c.trim.darken(0.6)
		l.outline, l.outlineC = 1, c.trim.darken(0.75)
		l.rim, l.rimC, l.line, l.lineC = 2, c.trim, 1, c.trim.darken(0.65)
		l.inset, l.insetC = 2, shadow.withAlpha(0.4)
	case "scifi":
		n = 6
		l.chamfer = [4]float64{4, 0, 4, 0}
		l.face = c.surface.darken(0.3).withAlpha(0.9)
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.5)
	}
	return b.box(l, borders(n, n, n, n), [4]float64{6, 4, 6, 4}, c.text)
}

// DangerColor fills the danger progress bar, such as a health bar, in every style and palette.
const DangerColor = "#d64545"

// progressFill sits inside the background's frame when both are drawn across the same rectangle, as engines draw a progress bar.
func (b *builder) progressFill(face rgba) partDraw {
	l := look{face: face}
	var n int
	switch b.style {
	case "flat":
		n = 9
		l.pad = uniform(3)
		l.radius = uniform(5)
		l.gloss, l.glossD = 0.15, 2
	case "bevel":
		n = 9
		l.pad = uniform(3)
		l.radius = uniform(2)
		l.outline, l.outlineC = 1, face.darken(0.45)
		l.gloss, l.glossD = 0.3, 3
	case "fantasy":
		n = 10
		l.pad = uniform(5)
		l.radius = uniform(1)
		l.gloss, l.glossD, l.shade, l.shadeD = 0.25, 2.5, 0.2, 2.5
	case "scifi":
		n = 9
		l.pad = uniform(3)
		l.chamfer = [4]float64{3, 0, 3, 0}
		l.face = face.withAlpha(0.9)
		l.glow, l.glowC = 2, white.withAlpha(0.3)
	}
	d := b.box(l, borders(n, n, n, n), [4]float64{}, rgba{})
	// Its margin is an inset within the bar, not drawing past it.
	d.pad = [4]float64{}
	return d
}

func (b *builder) scrollTrack() partDraw {
	c := b.c
	l := look{radius: uniform(6), face: c.surface.darken(0.08)}
	if c.dark {
		l.face = c.surface.darken(0.18)
	}
	switch b.style {
	case "bevel":
		l.radius = uniform(3)
		l.face = c.surface.darken(0.2)
		l.bevel, l.bevelHi, l.bevelLo, l.invert = 1, white.withAlpha(0.5), shadow.withAlpha(0.3), true
	case "fantasy":
		l.radius = uniform(3)
		l.face = c.trim.darken(0.65)
		l.outline, l.outlineC = 1, c.trim.darken(0.8)
		l.inset, l.insetC = 2, shadow.withAlpha(0.4)
	case "scifi":
		l.radius = uniform(0)
		l.face = c.surface.darken(0.25).withAlpha(0.7)
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.25)
	}
	return b.box(l, borders(6, 6, 6, 6), [4]float64{2, 2, 2, 2}, rgba{})
}

func (b *builder) scrollThumb(state string) partDraw {
	c := b.c
	l := look{pad: uniform(2), radius: uniform(4)}
	switch b.style {
	case "flat":
		a := map[string]float64{"normal": 0.32, "hover": 0.48, "pressed": 0.62}[state]
		l.face = c.text.withAlpha(a)
	case "bevel":
		l.face = c.state(c.surface.lighten(0.35), state)
		l.outline, l.outlineC = 1, c.trim
		l.bevel, l.bevelHi, l.bevelLo = 1, white.withAlpha(0.6), shadow.withAlpha(0.25)
	case "fantasy":
		l.face = c.state(c.trim, state)
		l.outline, l.outlineC = 1, c.trim.darken(0.75)
		l.gloss, l.glossD = 0.25, 2.5
	case "scifi":
		l.radius = uniform(0)
		a := map[string]float64{"normal": 0.45, "hover": 0.65, "pressed": 0.85}[state]
		l.face = c.accent.withAlpha(a)
		l.outline, l.outlineC = 1, c.accent.withAlpha(0.95)
	}
	d := b.box(l, borders(6, 6, 6, 6), [4]float64{}, rgba{})
	// Its margin is an inset within the track, not drawing past it.
	d.pad = [4]float64{}
	return d
}

// icon makes a fixed-size part from layers; the first is the body the focus ring goes around.
func icon(w, h int, layers ...layer) partDraw {
	return partDraw{w: w, h: h, pad: layers[0].l.pad, layers: layers}
}

// checkGlyph draws a check mark into a body of side size at (x0, y0), with a darker outline when edge is above zero.
func checkGlyph(x0, y0, size, width, edge float64, col, edgeC rgba) func(x, y, px float64, p *premul) {
	k := size / 16
	ax, ay := x0+4*k, y0+8.5*k
	bx, by := x0+7*k, y0+11.5*k
	cx, cy := x0+12.5*k, y0+4.5*k
	return func(x, y, px float64, p *premul) {
		d := min(capsule(x, y, ax, ay, bx, by, width), capsule(x, y, bx, by, cx, cy, width))
		if edge > 0 {
			p.over(edgeC, cov(d-edge, px))
		}
		p.over(col, cov(d, px))
	}
}

func (b *builder) checkbox(on bool, state string) partDraw {
	c := b.c
	const size, pad = 16.0, ringRoom
	l := look{pad: uniform(pad)}
	var glyphs []func(x, y, px float64, p *premul)
	var extra []layer
	face := c.state(c.field, state)
	if on {
		face = c.state(c.accent, state)
	}
	switch b.style {
	case "flat":
		l.radius = uniform(4)
		l.face, l.outline = face, 1.5
		l.outlineC = b.outlineOn(c.surface).mix(c.text, 0.3)
		if on {
			l.outlineC = face.darken(0.15)
		} else if state == "hover" || state == "pressed" {
			l.outlineC = l.outlineC.mix(c.accent, 0.6)
		}
		if state == "disabled" {
			l.outlineC = c.disabled(l.outlineC)
		}
		if on {
			glyphs = append(glyphs, checkGlyph(pad, pad, size, 1.1, 0, c.stateText(c.onAccent, state), rgba{}))
		}
	case "bevel":
		l.radius = uniform(3)
		l.face, l.outline, l.outlineC = face, 1, c.state(c.trim, state)
		l.bevel, l.bevelHi, l.bevelLo, l.invert = 1.5, white.withAlpha(0.8), shadow.withAlpha(0.3), !on
		if on {
			l.bevelHi = white.withAlpha(0.45)
			glyphs = append(glyphs, checkGlyph(pad, pad, size, 1.2, 0, c.stateText(c.onAccent, state), rgba{}))
		}
	case "fantasy":
		trim := c.state(c.trim, state)
		l.radius = uniform(2)
		l.face = c.state(c.surface.lighten(0.3), state)
		if on {
			l.face = face
		}
		l.outline, l.outlineC = 1, trim.darken(0.72)
		l.rim, l.rimC, l.line, l.lineC = 1.5, trim, 0.5, trim.darken(0.6)
		if on {
			glyphs = append(glyphs, checkGlyph(pad, pad, size, 1.3, 0.8, trim.lighten(0.35), trim.darken(0.75)))
		}
	case "scifi":
		l.chamfer = [4]float64{3, 0, 3, 0}
		l.face = c.surface.darken(0.3).withAlpha(0.9)
		a := map[string]float64{"normal": 0.7, "hover": 1, "pressed": 1, "disabled": 0.3, "focused": 0.7}[state]
		l.outline, l.outlineC = 1, c.accent.withAlpha(a)
		if on {
			mark := look{chamfer: [4]float64{2, 0, 2, 0}, face: c.state(c.accent, state), glow: 1.5, glowC: white.withAlpha(0.4)}
			if state == "disabled" {
				mark.glow = 0
			}
			extra = append(extra, layer{l: mark, x: pad + 4, y: pad + 4, w: size - 8, h: size - 8})
		}
	}
	b.focus(&l, state)
	box := pad*2 + size
	d := icon(int(box), int(box), append([]layer{{l: l, w: box, h: box}}, extra...)...)
	d.glyphs = glyphs
	return d
}

func (b *builder) toggle(on bool, state string) partDraw {
	c := b.c
	const w, h, pad = 44.0, 24.0, ringRoom
	trackH := h - 2*pad
	track := look{pad: uniform(pad), radius: uniform(trackH / 2)}
	knobR := 7.0
	knob := look{}
	switch b.style {
	case "flat":
		track.face = c.surface.lighten(0.14)
		if !c.dark {
			track.face = c.surface.darken(0.22)
		}
		if on {
			track.face = c.accent
		}
		track.face = c.state(track.face, state)
		knob.face = c.state(rgba{0.97, 0.97, 0.98, 1}, state)
		knob.shadow, knob.shadowY, knob.shadowSoft = shadow.withAlpha(0.3), 1, 1
	case "bevel":
		track.face = c.surface.darken(0.3)
		if on {
			track.face = c.accent
		}
		track.face = c.state(track.face, state)
		track.outline, track.outlineC = 1, c.state(c.trim, state)
		track.bevel, track.bevelHi, track.bevelLo, track.invert = 1, white.withAlpha(0.5), shadow.withAlpha(0.35), true
		knob.face = c.state(c.surface.lighten(0.4), state)
		knob.outline, knob.outlineC = 1, c.state(c.trim, state)
		knob.bevel, knob.bevelHi, knob.bevelLo = 1.5, white.withAlpha(0.7), shadow.withAlpha(0.25)
	case "fantasy":
		trim := c.state(c.trim, state)
		track.face = c.trim.darken(0.6)
		if on {
			track.face = c.accent
		}
		track.face = c.state(track.face, state)
		track.outline, track.outlineC = 1, trim.darken(0.75)
		track.rim, track.rimC = 1.5, trim
		knobR = 6
		knob.face = trim
		knob.outline, knob.outlineC = 1, trim.darken(0.75)
		knob.gloss, knob.glossD = 0.35, 5
	case "scifi":
		track.radius = uniform(0)
		track.chamfer = [4]float64{4, 0, 4, 0}
		track.face = c.surface.darken(0.3).withAlpha(0.9)
		track.outline, track.outlineC = 1, c.accent.withAlpha(0.5)
		if on {
			track.face = c.surface.mix(c.accent, 0.3).withAlpha(0.9)
			track.outlineC = c.accent.withAlpha(0.95)
		}
		if state == "disabled" {
			track.face, track.outlineC = c.disabled(track.face), c.disabled(track.outlineC).withAlpha(0.4)
		}
		knob.chamfer = [4]float64{3, 0, 3, 0}
		knob.face = c.state(c.text.withAlpha(0.6), state)
		if on {
			knob.face = c.state(c.accent, state)
			knob.glow, knob.glowC = 2, white.withAlpha(0.4)
		}
	}
	if b.style != "scifi" {
		knob.radius = uniform(knobR)
	}
	b.focus(&track, state)
	// The knob's box leaves room for its shadow; its body is knobR from its centre.
	room := 2.0
	knob.pad = uniform(room)
	kx := pad + trackH/2
	if on {
		kx = w - pad - trackH/2
	}
	side := 2 * (knobR + room)
	return icon(int(w), int(h), layer{l: track, w: w, h: h}, layer{l: knob, x: kx - side/2, y: h/2 - side/2, w: side, h: side})
}

func (b *builder) thumb(state string) partDraw {
	c := b.c
	const size, pad = 16.0, ringRoom
	l := look{pad: uniform(pad)}
	var extra []layer
	var glyphs []func(x, y, px float64, p *premul)
	switch b.style {
	case "flat":
		l.radius = uniform(size / 2)
		l.face = c.state(rgba{0.97, 0.97, 0.98, 1}, state)
		l.outline, l.outlineC = 2, c.state(c.accent, state)
		l.shadow, l.shadowY, l.shadowSoft = shadow.withAlpha(0.3), 1, 1
	case "bevel":
		l.radius = uniform(4)
		l.face = c.state(c.surface.lighten(0.35), state)
		l.outline, l.outlineC = 1, c.state(c.trim, state)
		l.bevel, l.bevelHi, l.bevelLo = 1.5, white.withAlpha(0.7), shadow.withAlpha(0.3)
		l.lip, l.lipC = 2, l.face.darken(0.3)
		if state == "pressed" {
			l.pad[1] += 1
			l.lip = 1
		}
	case "fantasy":
		trim := c.state(c.trim, state)
		l.chamfer = uniform(size / 2)
		l.face = trim
		l.outline, l.outlineC = 1, trim.darken(0.75)
		l.gloss, l.glossD = 0.3, 7
		gem := look{chamfer: uniform(4), face: c.state(c.accent, state), gloss: 0.45, glossD: 4, outline: 0.75, outlineC: trim.darken(0.7)}
		extra = append(extra, layer{l: gem, x: pad + 4, y: pad + 4, w: 8, h: 8})
	case "scifi":
		l.chamfer = uniform(4)
		l.face = c.surface.darken(0.2).withAlpha(0.95)
		l.outline, l.outlineC = 1.5, c.state(c.accent, state)
		l.glow, l.glowC = 3, c.accent.withAlpha(0.35)
		if state == "disabled" {
			l.glow = 0
		}
		dot := c.state(c.accent.lighten(0.3), state)
		cx := pad + size/2
		glyphs = append(glyphs, func(x, y, px float64, p *premul) {
			p.over(dot, cov(math.Hypot(x-cx, y-cx)-2, px))
		})
	}
	b.focus(&l, state)
	box := pad*2 + size
	d := icon(int(box), int(box), append([]layer{{l: l, w: box, h: box}}, extra...)...)
	d.glyphs = glyphs
	return d
}
