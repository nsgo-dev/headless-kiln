package touchkit

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

// previewGap is the points between the idle and the pressed screen.
const previewGap = 8

// Preview draws the controls placed on p's screen twice, idle above and pressed below, at ppu pixels a point over a plain game backdrop with the area outside the safe insets shaded. Each sprite is drawn at its placed size rather than stretched. Pressed, every button is held, a d-pad holds right (up and right when it has 8 ways) and a stick's knob is pushed up and to the right.
func (k *Kit) Preview(p *Placement, ppu float64) *image.NRGBA {
	w := int(math.Round(p.Screen.Width * ppu))
	h := int(math.Round(p.Screen.Height * ppu))
	gap := int(math.Round(previewGap * ppu))
	dst := image.NewRGBA(image.Rect(0, 0, w, 2*h+gap))
	draw.Draw(dst, image.Rect(0, h, w, h+gap), image.NewUniform(color.RGBA{0x0B, 0x0D, 0x12, 0xFF}), image.Point{}, draw.Src)
	for row, pressed := range []bool{false, true} {
		oy := row * (h + gap)
		k.backdrop(dst, image.Rect(0, oy, w, oy+h), p, ppu)
		for _, pc := range p.Controls {
			k.drawPlaced(dst, pc, k.Layout.Controls[pc.index], pressed, ppu, float64(oy))
		}
	}
	out := image.NewNRGBA(dst.Bounds())
	draw.Draw(out, out.Bounds(), dst, image.Point{}, draw.Src)
	return out
}

// backdrop fills r with a dusk sky over a ground band, and shades the screen outside the safe area.
func (k *Kit) backdrop(dst *image.RGBA, r image.Rectangle, p *Placement, ppu float64) {
	sky0, sky1 := rgba{0.20, 0.27, 0.40, 1}, rgba{0.42, 0.36, 0.42, 1}
	ground := rgba{0.16, 0.22, 0.17, 1}
	horizon := 0.68
	x0, y0, sw, sh := safeArea(p.Screen, p.Safe)
	for j := r.Min.Y; j < r.Max.Y; j++ {
		t := (float64(j-r.Min.Y) + 0.5) / float64(r.Dy())
		c := sky0.mix(sky1, t/horizon)
		if t > horizon {
			c = ground.darken((t - horizon) * 0.8)
		}
		yp := (float64(j-r.Min.Y) + 0.5) / ppu
		for i := r.Min.X; i < r.Max.X; i++ {
			xp := (float64(i) + 0.5) / ppu
			px := c
			if xp < float64(x0) || xp > float64(x0+sw) || yp < float64(y0) || yp > float64(y0+sh) {
				px = px.darken(0.45)
			}
			dst.SetRGBA(i, j, color.RGBA{to8(px.r), to8(px.g), to8(px.b), 0xFF})
		}
	}
}

// drawPlaced draws one control at its placed frame, oy pixels down.
func (k *Kit) drawPlaced(dst *image.RGBA, pc Placed, c input.TouchControlSpec, pressed bool, ppu, oy float64) {
	state := "_idle"
	if pressed {
		state = "_pressed"
	}
	stamp := func(name string, cx, cy, w, h float64) {
		s, ok := k.Sprite(name)
		if !ok {
			return
		}
		img := k.look.paint(s.p, w, h, ppu)
		x := int(math.Round((cx - w/2) * ppu))
		y := int(math.Round((cy-h/2)*ppu + oy))
		draw.Draw(dst, img.Bounds().Add(image.Pt(x, y)), img, image.Point{}, draw.Over)
	}
	fx, fy := pc.Frame.X+pc.Frame.W/2, pc.Frame.Y+pc.Frame.H/2
	switch pc.Kind {
	case input.TouchKindButton:
		w, h := min(pc.Frame.W, pc.Frame.H), min(pc.Frame.W, pc.Frame.H)
		if c.Shape == input.TouchShapeRect {
			w, h = pc.Frame.W, pc.Frame.H
		}
		stamp(c.ID+state, fx, fy, w, h)
	case input.TouchKindDPad:
		s := min(pc.Frame.W, pc.Frame.H)
		name := c.ID + "_idle"
		if pressed {
			name = c.ID + "_right_pressed"
			if c.Ways == 8 {
				name = c.ID + "_up_right_pressed"
			}
		}
		stamp(name, fx, fy, s, s)
	case input.TouchKindStick:
		r := pc.Knob
		stamp(c.ID+state, fx, fy, 2*r, 2*r)
		kx, ky := fx, fy
		if pressed {
			kx, ky = fx+r*0.55, fy-r*0.4
		}
		stamp(c.ID+"_knob"+state, kx, ky, 2*r*KnobRadiusRatio, 2*r*KnobRadiusRatio)
	}
}
