package mediacore

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// DefaultPassepartoutOpacity is the default dimming opacity outside the safe/aspect frame when passepartout is enabled.
const DefaultPassepartoutOpacity = 0.5

// GuideOptions selects which Blender-style camera composition guides to draw onto a frame.
type GuideOptions struct {
	Thirds              bool
	Golden              bool
	Diagonals           bool
	Center              bool
	Safe                bool
	Passepartout        bool
	PassepartoutOpacity float64
}

// DefaultGuideOptions returns the classic -guides preset: rule-of-thirds, center crosshair, and action/title safe frames.
func DefaultGuideOptions() GuideOptions {
	return GuideOptions{
		Thirds: true,
		Center: true,
		Safe:   true,
	}
}

// Active reports whether any composition guide or passepartout overlay is enabled.
func (o GuideOptions) Active() bool {
	return o.Thirds || o.Golden || o.Diagonals || o.Center || o.Safe || (o.Passepartout && o.PassepartoutOpacity > 0)
}

// ParseGuideStyles parses a comma-separated list of composition guide styles:
// thirds, golden, diagonals, center, safe, passepartout, or all.
func ParseGuideStyles(s string) (GuideOptions, error) {
	var opts GuideOptions
	var count int
	for part := range strings.SplitSeq(s, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		count++
		switch name {
		case "thirds":
			opts.Thirds = true
		case "golden":
			opts.Golden = true
		case "diagonals":
			opts.Diagonals = true
		case "center":
			opts.Center = true
		case "safe":
			opts.Safe = true
		case "passepartout":
			opts.Passepartout = true
			opts.PassepartoutOpacity = DefaultPassepartoutOpacity
		case "all":
			opts.Thirds = true
			opts.Golden = true
			opts.Diagonals = true
			opts.Center = true
			opts.Safe = true
			opts.Passepartout = true
			opts.PassepartoutOpacity = DefaultPassepartoutOpacity
		default:
			return GuideOptions{}, fmt.Errorf("guide-style must be a comma-separated list of thirds, golden, diagonals, center, safe, passepartout or all, got %q", name)
		}
	}
	if count == 0 {
		return GuideOptions{}, fmt.Errorf("guide-style %q names no guide", s)
	}
	return opts, nil
}

// DrawGuidesWith draws the selected Blender-style camera composition guides onto dst (*image.RGBA or *image.RGBA64).
func DrawGuidesWith(dst image.Image, opts GuideOptions) {
	if dst == nil || !opts.Active() {
		return
	}
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return
	}
	blendPx := func(x, y int, c color.RGBA, alpha uint32) {
		if x < 0 || x >= w || y < 0 || y >= h || alpha == 0 {
			return
		}
		if alpha > 255 {
			alpha = 255
		}
		inv := 255 - alpha
		switch im := dst.(type) {
		case *image.RGBA:
			off := im.PixOffset(b.Min.X+x, b.Min.Y+y)
			im.Pix[off+0] = uint8((uint32(im.Pix[off+0])*inv + uint32(c.R)*alpha + 127) / 255)
			im.Pix[off+1] = uint8((uint32(im.Pix[off+1])*inv + uint32(c.G)*alpha + 127) / 255)
			im.Pix[off+2] = uint8((uint32(im.Pix[off+2])*inv + uint32(c.B)*alpha + 127) / 255)
		case *image.RGBA64:
			off := im.PixOffset(b.Min.X+x, b.Min.Y+y)
			for ch, cv := range [3]uint8{c.R, c.G, c.B} {
				old := uint32(im.Pix[off+2*ch])<<8 | uint32(im.Pix[off+2*ch+1])
				nv := (old*inv + uint32(cv)*257*alpha + 127) / 255
				im.Pix[off+2*ch] = uint8(nv >> 8)
				im.Pix[off+2*ch+1] = uint8(nv)
			}
		}
	}
	blendLine := func(x0, y0, x1, y1 int, c color.RGBA, alpha uint32) {
		dx := x1 - x0
		if dx < 0 {
			dx = -dx
		}
		sx := 1
		if x0 > x1 {
			sx = -1
		}
		dy := y1 - y0
		if dy > 0 {
			dy = -dy
		}
		sy := 1
		if y0 > y1 {
			sy = -1
		}
		err := dx + dy
		for {
			blendPx(x0, y0, c, alpha)
			if x0 == x1 && y0 == y1 {
				break
			}
			e2 := 2 * err
			if e2 >= dy {
				err += dy
				x0 += sx
			}
			if e2 <= dx {
				err += dx
				y0 += sy
			}
		}
	}

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	yellow := color.RGBA{R: 255, G: 225, B: 80, A: 255}
	gold := color.RGBA{R: 255, G: 205, B: 90, A: 255}
	diagCol := color.RGBA{R: 180, G: 225, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}

	// 1. Passepartout dims the outer margin outside the 90% action-safe frame.
	if opts.Passepartout && opts.PassepartoutOpacity > 0 {
		opacity := clamp01Scope(opts.PassepartoutOpacity)
		alpha := uint32(math.Round(opacity * 255))
		ix := max(1, int(float64(w)*0.05))
		iy := max(1, int(float64(h)*0.05))
		x0, x1 := ix, w-1-ix
		y0, y1 := iy, h-1-iy
		if x1 > x0 && y1 > y0 {
			for y := range h {
				if y < y0 || y > y1 {
					for x := range w {
						blendPx(x, y, black, alpha)
					}
					continue
				}
				for x := 0; x < x0; x++ {
					blendPx(x, y, black, alpha)
				}
				for x := x1 + 1; x < w; x++ {
					blendPx(x, y, black, alpha)
				}
			}
			// Crisp inner boundary frame.
			for x := x0; x <= x1; x++ {
				blendPx(x, y0, white, 90)
				blendPx(x, y1, white, 90)
			}
			for y := y0 + 1; y < y1; y++ {
				blendPx(x0, y, white, 90)
				blendPx(x1, y, white, 90)
			}
		}
	}

	// 2. Rule-of-thirds lines.
	if opts.Thirds {
		for _, x := range []int{w / 3, (2 * w) / 3} {
			for y := range h {
				blendPx(x, y, white, 110)
			}
		}
		for _, y := range []int{h / 3, (2 * h) / 3} {
			for x := range w {
				blendPx(x, y, white, 110)
			}
		}
	}

	// 3. Golden ratio lines (1 - 1/phi and 1/phi).
	if opts.Golden {
		const invPhi = 0.6180339887498949
		gx0 := int(math.Round(float64(w) * (1.0 - invPhi)))
		gx1 := int(math.Round(float64(w) * invPhi))
		gy0 := int(math.Round(float64(h) * (1.0 - invPhi)))
		gy1 := int(math.Round(float64(h) * invPhi))
		for _, x := range []int{gx0, gx1} {
			for y := range h {
				blendPx(x, y, gold, 115)
			}
		}
		for _, y := range []int{gy0, gy1} {
			for x := range w {
				blendPx(x, y, gold, 115)
			}
		}
	}

	// 4. Corner-to-corner diagonals.
	if opts.Diagonals {
		blendLine(0, 0, w-1, h-1, diagCol, 100)
		blendLine(w-1, 0, 0, h-1, diagCol, 100)
	}

	// 5. Center crosshair.
	if opts.Center {
		cx, cy := w/2, h/2
		arm := max(3, min(w, h)/24)
		for dx := -arm; dx <= arm; dx++ {
			blendPx(cx+dx, cy, yellow, 200)
		}
		for dy := -arm; dy <= arm; dy++ {
			blendPx(cx, cy+dy, yellow, 200)
		}
	}

	// 6. Action-safe (5% inset) and title-safe (10% inset) dashed borders.
	if opts.Safe {
		drawSafe := func(insetFrac float64, alpha uint32) {
			ix := max(1, int(float64(w)*insetFrac))
			iy := max(1, int(float64(h)*insetFrac))
			x0, x1 := ix, w-1-ix
			y0, y1 := iy, h-1-iy
			if x1 <= x0 || y1 <= y0 {
				return
			}
			for x := x0; x <= x1; x++ {
				if (x/3)%2 == 0 {
					blendPx(x, y0, white, alpha)
					blendPx(x, y1, white, alpha)
				}
			}
			for y := y0; y <= y1; y++ {
				if (y/3)%2 == 0 {
					blendPx(x0, y, white, alpha)
					blendPx(x1, y, white, alpha)
				}
			}
		}
		drawSafe(0.05, 115)
		drawSafe(0.10, 90)
	}
}
