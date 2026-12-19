package mediasprite

import (
	"image"
	"image/color"
	"math"
)

// OnionSkinOptions configures animation onion-skinning compositing.
type OnionSkinOptions struct {
	// BaseOpacity is the opacity of the immediately adjacent ghost frames (+/-1). Defaults to 0.45.
	BaseOpacity float64
	// Decay is the exponential opacity falloff factor per frame step (opacity_k = BaseOpacity * Decay^(k-1)). Defaults to 0.55.
	Decay float64
	// PrevNear and PrevFar are the blue-cyan tint colours for previous frames (nearest to farthest).
	PrevNear color.RGBA
	PrevFar  color.RGBA
	// NextNear and NextFar are the green-orange tint colours for next frames (nearest to farthest).
	NextNear color.RGBA
	NextFar  color.RGBA
}

// DefaultOnionSkinOptions returns the default blue-cyan (past) and green-orange (future) onion-skinning settings.
func DefaultOnionSkinOptions() OnionSkinOptions {
	return OnionSkinOptions{
		BaseOpacity: 0.45,
		Decay:       0.55,
		PrevNear:    color.RGBA{R: 56, G: 210, B: 255, A: 255}, // cyan
		PrevFar:     color.RGBA{R: 48, G: 112, B: 255, A: 255}, // blue
		NextNear:    color.RGBA{R: 96, G: 224, B: 112, A: 255}, // green
		NextFar:     color.RGBA{R: 255, G: 152, B: 56, A: 255}, // orange
	}
}

// ComposeOnionSkin composites prev (ordered nearest -1 to farthest -N) tinted blue-cyan and next (ordered nearest +1 to farthest +N) tinted green-orange behind current with exponential opacity falloff.
// When frames carry transparency (alpha < 255), ghosts are layered strictly behind current via alpha-over compositing.
// When frames are opaque, moving regions that differ from current are blended with tinted ghosts while static background pixels remain unchanged.
func ComposeOnionSkin(current *image.RGBA, prev, next []*image.RGBA, opts OnionSkinOptions) *image.RGBA {
	if current == nil {
		return nil
	}
	bnd := current.Bounds()
	w, h := bnd.Dx(), bnd.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(out.Pix, current.Pix)
	if len(prev) == 0 && len(next) == 0 {
		return out
	}

	def := DefaultOnionSkinOptions()
	if opts.BaseOpacity <= 0 || opts.BaseOpacity > 1 {
		opts.BaseOpacity = def.BaseOpacity
	}
	if opts.Decay <= 0 || opts.Decay > 1 {
		opts.Decay = def.Decay
	}
	if opts.PrevNear.A == 0 {
		opts.PrevNear = def.PrevNear
	}
	if opts.PrevFar.A == 0 {
		opts.PrevFar = def.PrevFar
	}
	if opts.NextNear.A == 0 {
		opts.NextNear = def.NextNear
	}
	if opts.NextFar.A == 0 {
		opts.NextFar = def.NextFar
	}

	hasAlpha := imageHasTransparency(current)
	if !hasAlpha {
		for _, g := range prev {
			if imageHasTransparency(g) {
				hasAlpha = true
				break
			}
		}
	}
	if !hasAlpha {
		for _, g := range next {
			if imageHasTransparency(g) {
				hasAlpha = true
				break
			}
		}
	}

	type ghostLayer struct {
		img     *image.RGBA
		tint    color.RGBA
		opacity float64
	}
	var layers []ghostLayer
	// Build layers from farthest to nearest so closer frames sit visually ahead of older/farther frames.
	maxSteps := max(len(prev), len(next))
	for k := maxSteps; k >= 1; k-- {
		opacity := opts.BaseOpacity * math.Pow(opts.Decay, float64(k-1))
		if k <= len(prev) && prev[k-1] != nil {
			t := stepLerp(k, len(prev))
			layers = append(layers, ghostLayer{
				img:     prev[k-1],
				tint:    lerpRGBA(opts.PrevNear, opts.PrevFar, t),
				opacity: opacity,
			})
		}
		if k <= len(next) && next[k-1] != nil {
			t := stepLerp(k, len(next))
			layers = append(layers, ghostLayer{
				img:     next[k-1],
				tint:    lerpRGBA(opts.NextNear, opts.NextFar, t),
				opacity: opacity,
			})
		}
	}

	if hasAlpha {
		// Transparent compositing: layer ghosts onto empty canvas, then place current on top.
		acc := image.NewRGBA(image.Rect(0, 0, w, h))
		for _, l := range layers {
			gb := l.img.Bounds()
			mw, mh := min(w, gb.Dx()), min(h, gb.Dy())
			for y := range mh {
				for x := range mw {
					gOff := l.img.PixOffset(gb.Min.X+x, gb.Min.Y+y)
					gA := float64(l.img.Pix[gOff+3]) / 255.0
					if gA <= 0 {
						continue
					}
					tr, tg, tb := tintPixel(l.img.Pix[gOff], l.img.Pix[gOff+1], l.img.Pix[gOff+2], l.tint)
					srcA := gA * l.opacity
					dOff := acc.PixOffset(x, y)
					blendOverPixel(acc.Pix[dOff:dOff+4], tr, tg, tb, srcA)
				}
			}
		}
		// Place current frame on top of accumulated ghosts.
		for y := range h {
			for x := range w {
				cOff := current.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				dOff := acc.PixOffset(x, y)
				cA := float64(current.Pix[cOff+3]) / 255.0
				blendOverPixel(acc.Pix[dOff:dOff+4], float64(current.Pix[cOff]), float64(current.Pix[cOff+1]), float64(current.Pix[cOff+2]), cA)
			}
		}
		return acc
	}

	// Opaque compositing: blend tinted ghosts wherever a ghost frame differs from the current frame.
	for _, l := range layers {
		gb := l.img.Bounds()
		mw, mh := min(w, gb.Dx()), min(h, gb.Dy())
		for y := range mh {
			for x := range mw {
				gOff := l.img.PixOffset(gb.Min.X+x, gb.Min.Y+y)
				cOff := current.PixOffset(bnd.Min.X+x, bnd.Min.Y+y)
				dr := math.Abs(float64(l.img.Pix[gOff]) - float64(current.Pix[cOff]))
				dg := math.Abs(float64(l.img.Pix[gOff+1]) - float64(current.Pix[cOff+1]))
				db := math.Abs(float64(l.img.Pix[gOff+2]) - float64(current.Pix[cOff+2]))
				diff := (dr + dg + db) / (3.0 * 255.0)
				if diff <= 0.02 {
					continue
				}
				mask := (diff - 0.02) / 0.10
				if mask > 1 {
					mask = 1
				}
				tr, tg, tb := tintPixel(l.img.Pix[gOff], l.img.Pix[gOff+1], l.img.Pix[gOff+2], l.tint)
				a := l.opacity * mask
				inv := 1.0 - a
				dOff := out.PixOffset(x, y)
				out.Pix[dOff+0] = clampU8(tr*a + float64(out.Pix[dOff+0])*inv)
				out.Pix[dOff+1] = clampU8(tg*a + float64(out.Pix[dOff+1])*inv)
				out.Pix[dOff+2] = clampU8(tb*a + float64(out.Pix[dOff+2])*inv)
			}
		}
	}
	return out
}

func imageHasTransparency(im *image.RGBA) bool {
	if im == nil {
		return false
	}
	for i := 3; i < len(im.Pix); i += 4 {
		if im.Pix[i] < 255 {
			return true
		}
	}
	return false
}

func stepLerp(k, total int) float64 {
	if total <= 1 {
		return 0
	}
	return float64(k-1) / float64(total-1)
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	u := 1.0 - t
	return color.RGBA{
		R: clampU8(float64(a.R)*u + float64(b.R)*t),
		G: clampU8(float64(a.G)*u + float64(b.G)*t),
		B: clampU8(float64(a.B)*u + float64(b.B)*t),
		A: 255,
	}
}

func tintPixel(r, g, b uint8, tint color.RGBA) (float64, float64, float64) {
	luma := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255.0
	shade := 0.35 + 0.65*luma
	return float64(tint.R) * shade, float64(tint.G) * shade, float64(tint.B) * shade
}

func blendOverPixel(dst []uint8, sr, sg, sb, sa float64) {
	if sa <= 0 {
		return
	}
	da := float64(dst[3]) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 1e-6 {
		dst[0], dst[1], dst[2], dst[3] = 0, 0, 0, 0
		return
	}
	inv := 1.0 - sa
	dst[0] = clampU8((sr*sa + float64(dst[0])*da*inv) / outA)
	dst[1] = clampU8((sg*sa + float64(dst[1])*da*inv) / outA)
	dst[2] = clampU8((sb*sa + float64(dst[2])*da*inv) / outA)
	dst[3] = clampU8(outA * 255.0)
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
