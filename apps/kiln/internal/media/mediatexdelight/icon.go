package mediatexdelight

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// Icon rarity tiers for RPG/inventory item frames.
const (
	IconRarityNone      = "none"
	IconRarityCommon    = "common"
	IconRarityUncommon  = "uncommon"
	IconRarityRare      = "rare"
	IconRarityEpic      = "epic"
	IconRarityLegendary = "legendary"
)

// ParseIconRarity validates and normalizes an RPG item rarity name.
func ParseIconRarity(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", IconRarityNone:
		return IconRarityNone, nil
	case IconRarityCommon:
		return IconRarityCommon, nil
	case IconRarityUncommon:
		return IconRarityUncommon, nil
	case IconRarityRare:
		return IconRarityRare, nil
	case IconRarityEpic:
		return IconRarityEpic, nil
	case IconRarityLegendary:
		return IconRarityLegendary, nil
	default:
		return "", fmt.Errorf("must be none, common, uncommon, rare, epic or legendary, got %q", s)
	}
}

// IconOptions configures 2D inventory icon framing and UI post-processing.
type IconOptions struct {
	Size         int        // target square canvas edge in pixels
	Trim         bool       // auto-crop alpha bounding box and scale/center into (1 - 2*Pad)
	Pad          float64    // fractional margin on each side in [0, 0.45]
	Outline      int        // silhouette ink outline thickness in pixels (0 disables)
	OutlineColor color.RGBA // outline color (alpha ignored, drawn opaque over dilated mask)
	DropShadow   bool       // soft offset drop shadow behind the item
	Rarity       string     // none, common, uncommon, rare, epic or legendary
}

// IconStats reports framing metrics for a composed icon.
type IconStats struct {
	// FillRatio is the fraction of icon canvas pixels covered by non-transparent item silhouette pixels in [0, 1].
	FillRatio float64
	// TrimRect is the detected non-transparent alpha bounding box in the source image.
	TrimRect image.Rectangle
}

// AlphaBounds returns the tightest bounding rectangle containing pixels with alpha > threshold.
// If no pixel exceeds threshold, it falls back to alpha > 0; if completely empty, returns image.Rectangle{}.
func AlphaBounds(img *image.RGBA, threshold uint8) image.Rectangle {
	if img == nil || img.Bounds().Empty() {
		return image.Rectangle{}
	}
	b := img.Bounds()
	scan := func(thresh uint8) image.Rectangle {
		minX, minY := b.Max.X, b.Max.Y
		maxX, maxY := b.Min.X-1, b.Min.Y-1
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := img.Pix[img.PixOffset(b.Min.X, y):]
			for x := 0; x < b.Dx(); x++ {
				if row[x*4+3] > thresh {
					px := b.Min.X + x
					if px < minX {
						minX = px
					}
					if px > maxX {
						maxX = px
					}
					if y < minY {
						minY = y
					}
					if y > maxY {
						maxY = y
					}
				}
			}
		}
		if maxX < minX || maxY < minY {
			return image.Rectangle{}
		}
		return image.Rect(minX, minY, maxX+1, maxY+1)
	}
	r := scan(threshold)
	if r.Empty() && threshold > 0 {
		r = scan(0)
	}
	return r
}

// ComposeIcon turns a transparent RGBA render into a square game inventory icon:
// optional tight alpha auto-crop & re-centering, silhouette ink outline, soft drop shadow,
// and optional RPG rarity backdrop/frame. All math is pure-Go deterministic.
func ComposeIcon(src *image.RGBA, opts IconOptions) (*image.RGBA, IconStats) {
	size := opts.Size
	if size < 1 {
		if src != nil && !src.Bounds().Empty() {
			size = max(src.Bounds().Dx(), src.Bounds().Dy())
		} else {
			size = 64
		}
	}
	pad := opts.Pad
	if pad < 0 {
		pad = 0
	}
	if pad > 0.45 {
		pad = 0.45
	}
	outline := opts.Outline
	if outline < 0 {
		outline = 0
	}
	if outline > 32 {
		outline = 32
	}
	rarity, err := ParseIconRarity(opts.Rarity)
	if err != nil {
		rarity = IconRarityNone
	}

	trimRect := AlphaBounds(src, 4)
	itemLayer := image.NewRGBA(image.Rect(0, 0, size, size))

	if src != nil && !src.Bounds().Empty() {
		if opts.Trim && !trimRect.Empty() {
			inner := float64(size) * (1.0 - 2.0*pad)
			// Keep outline inside the canvas when pad is very small.
			if outline > 0 {
				maxInner := float64(size - 2*outline)
				if maxInner >= 2 && inner > maxInner {
					inner = maxInner
				}
			}
			if inner < 1 {
				inner = 1
			}
			scale := math.Min(inner/float64(trimRect.Dx()), inner/float64(trimRect.Dy()))
			dw := max(1, int(math.Round(float64(trimRect.Dx())*scale)))
			dh := max(1, int(math.Round(float64(trimRect.Dy())*scale)))
			if dw > size {
				dw = size
			}
			if dh > size {
				dh = size
			}
			dx := (size - dw) / 2
			dy := (size - dh) / 2
			resamplePremulRGBA(itemLayer, image.Rect(dx, dy, dx+dw, dy+dh), src, trimRect)
		} else {
			sb := src.Bounds()
			if sb.Dx() == size && sb.Dy() == size {
				for y := range size {
					sOff := src.PixOffset(sb.Min.X, sb.Min.Y+y)
					dOff := itemLayer.PixOffset(0, y)
					copy(itemLayer.Pix[dOff:dOff+size*4], src.Pix[sOff:sOff+size*4])
				}
			} else {
				scale := math.Min(float64(size)/float64(sb.Dx()), float64(size)/float64(sb.Dy()))
				dw := max(1, int(math.Round(float64(sb.Dx())*scale)))
				dh := max(1, int(math.Round(float64(sb.Dy())*scale)))
				dx := (size - dw) / 2
				dy := (size - dh) / 2
				resamplePremulRGBA(itemLayer, image.Rect(dx, dy, dx+dw, dy+dh), src, sb)
			}
		}
	}

	// Measure silhouette fill ratio on the framed item layer (before rarity backdrop).
	covered := 0
	for i := 3; i < len(itemLayer.Pix); i += 4 {
		if itemLayer.Pix[i] > 4 {
			covered++
		}
	}
	fillRatio := 0.0
	if total := size * size; total > 0 {
		fillRatio = math.Round((float64(covered)/float64(total))*1e4) / 1e4
	}

	fg := itemLayer
	if outline > 0 {
		fg = applyIconOutline(fg, outline, opts.OutlineColor)
	}
	if opts.DropShadow {
		fg = applyIconDropShadow(fg)
	}

	out := fg
	if rarity != IconRarityNone {
		card := renderRarityCard(size, rarity)
		compositePremulOver(card, fg)
		out = card
	}

	return out, IconStats{
		FillRatio: fillRatio,
		TrimRect:  trimRect,
	}
}

// resamplePremulRGBA resamples srcRect from src into dstRect of dst using deterministic bilinear/area filtering on premultiplied RGBA pixels.
func resamplePremulRGBA(dst *image.RGBA, dstRect image.Rectangle, src *image.RGBA, srcRect image.Rectangle) {
	dw, dh := dstRect.Dx(), dstRect.Dy()
	sw, sh := srcRect.Dx(), srcRect.Dy()
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	scaleX := float64(sw) / float64(dw)
	scaleY := float64(sh) / float64(dh)

	// When downscaling by > 1.25x, integrate over the source footprint (box/area filter) to avoid aliasing.
	if scaleX > 1.25 || scaleY > 1.25 {
		for y := range dh {
			sy0 := float64(y) * scaleY
			sy1 := float64(y+1) * scaleY
			iy0 := max(0, int(math.Floor(sy0)))
			iy1 := min(sh-1, int(math.Ceil(sy1))-1)
			for x := range dw {
				sx0 := float64(x) * scaleX
				sx1 := float64(x+1) * scaleX
				ix0 := max(0, int(math.Floor(sx0)))
				ix1 := min(sw-1, int(math.Ceil(sx1))-1)

				var rSum, gSum, bSum, aSum, wSum float64
				for iy := iy0; iy <= iy1; iy++ {
					wy := math.Min(sy1, float64(iy+1)) - math.Max(sy0, float64(iy))
					if wy <= 0 {
						continue
					}
					for ix := ix0; ix <= ix1; ix++ {
						wx := math.Min(sx1, float64(ix+1)) - math.Max(sx0, float64(ix))
						if wx <= 0 {
							continue
						}
						w := wx * wy
						off := src.PixOffset(srcRect.Min.X+ix, srcRect.Min.Y+iy)
						rSum += float64(src.Pix[off+0]) * w
						gSum += float64(src.Pix[off+1]) * w
						bSum += float64(src.Pix[off+2]) * w
						aSum += float64(src.Pix[off+3]) * w
						wSum += w
					}
				}
				if wSum > 0 {
					a := iconClampU8(math.Round(aSum / wSum))
					r := min(a, iconClampU8(math.Round(rSum/wSum)))
					g := min(a, iconClampU8(math.Round(gSum/wSum)))
					b := min(a, iconClampU8(math.Round(bSum/wSum)))
					dOff := dst.PixOffset(dstRect.Min.X+x, dstRect.Min.Y+y)
					dst.Pix[dOff+0] = r
					dst.Pix[dOff+1] = g
					dst.Pix[dOff+2] = b
					dst.Pix[dOff+3] = a
				}
			}
		}
		return
	}

	// Bilinear sampling for upscaling or near-1:1 framing.
	for y := range dh {
		fy := (float64(y)+0.5)*scaleY - 0.5
		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		y1 := y0 + 1
		y0 = iconClampInt(y0, 0, sh-1)
		y1 = iconClampInt(y1, 0, sh-1)

		for x := range dw {
			fx := (float64(x)+0.5)*scaleX - 0.5
			x0 := int(math.Floor(fx))
			tx := fx - float64(x0)
			x1 := x0 + 1
			x0 = iconClampInt(x0, 0, sw-1)
			x1 = iconClampInt(x1, 0, sw-1)

			o00 := src.PixOffset(srcRect.Min.X+x0, srcRect.Min.Y+y0)
			o10 := src.PixOffset(srcRect.Min.X+x1, srcRect.Min.Y+y0)
			o01 := src.PixOffset(srcRect.Min.X+x0, srcRect.Min.Y+y1)
			o11 := src.PixOffset(srcRect.Min.X+x1, srcRect.Min.Y+y1)

			w00 := (1 - tx) * (1 - ty)
			w10 := tx * (1 - ty)
			w01 := (1 - tx) * ty
			w11 := tx * ty

			a := iconClampU8(math.Round(float64(src.Pix[o00+3])*w00 + float64(src.Pix[o10+3])*w10 + float64(src.Pix[o01+3])*w01 + float64(src.Pix[o11+3])*w11))
			r := min(a, iconClampU8(math.Round(float64(src.Pix[o00+0])*w00+float64(src.Pix[o10+0])*w10+float64(src.Pix[o01+0])*w01+float64(src.Pix[o11+0])*w11)))
			g := min(a, iconClampU8(math.Round(float64(src.Pix[o00+1])*w00+float64(src.Pix[o10+1])*w10+float64(src.Pix[o01+1])*w01+float64(src.Pix[o11+1])*w11)))
			b := min(a, iconClampU8(math.Round(float64(src.Pix[o00+2])*w00+float64(src.Pix[o10+2])*w10+float64(src.Pix[o01+2])*w01+float64(src.Pix[o11+2])*w11)))

			dOff := dst.PixOffset(dstRect.Min.X+x, dstRect.Min.Y+y)
			dst.Pix[dOff+0] = r
			dst.Pix[dOff+1] = g
			dst.Pix[dOff+2] = b
			dst.Pix[dOff+3] = a
		}
	}
}

type diskTap struct {
	dx, dy int
	weight float64
}

// applyIconOutline dilates the alpha channel with an anti-aliased circular disk of radius px and composites src over it.
func applyIconOutline(src *image.RGBA, radius int, col color.RGBA) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	r := float64(radius)
	ir := int(math.Ceil(r + 0.5))
	taps := make([]diskTap, 0, (2*ir+1)*(2*ir+1))
	for dy := -ir; dy <= ir; dy++ {
		for dx := -ir; dx <= ir; dx++ {
			dist := math.Hypot(float64(dx), float64(dy))
			if dist <= r+0.5 {
				weight := 1.0
				if dist > r-0.5 {
					weight = iconClamp01(r + 0.5 - dist)
				}
				taps = append(taps, diskTap{dx: dx, dy: dy, weight: weight})
			}
		}
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			maxA := 0.0
			for _, t := range taps {
				sx, sy := x+t.dx, y+t.dy
				if sx < 0 || sx >= w || sy < 0 || sy >= h {
					continue
				}
				sa := float64(src.Pix[src.PixOffset(sx, sy)+3]) * t.weight
				if sa > maxA {
					maxA = sa
					if maxA >= 255.0 {
						maxA = 255.0
						break
					}
				}
			}
			if maxA <= 0 {
				continue
			}
			a := iconClampU8(math.Round(maxA))
			off := out.PixOffset(x, y)
			out.Pix[off+0] = uint8((uint32(col.R)*uint32(a) + 127) / 255)
			out.Pix[off+1] = uint8((uint32(col.G)*uint32(a) + 127) / 255)
			out.Pix[off+2] = uint8((uint32(col.B)*uint32(a) + 127) / 255)
			out.Pix[off+3] = a
		}
	}
	compositePremulOver(out, src)
	return out
}

// applyIconDropShadow renders a soft offset drop shadow behind src, sized to its canvas, and composites src over it.
func applyIconDropShadow(src *image.RGBA) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	return applyIconDropShadowSized(src, IconShadowExtent(w, h))
}

// ShadowExtent is how far a drop shadow reaches past its item: the offset and blur, in pixels.
type ShadowExtent struct {
	OffX, OffY, Blur int
}

// IconShadowExtent is the drop shadow ComposeIcon draws on a w×h canvas.
func IconShadowExtent(w, h int) ShadowExtent {
	return ShadowExtent{
		OffX: max(1, int(math.Round(float64(w)*0.03))),
		OffY: max(2, int(math.Round(float64(h)*0.045))),
		Blur: max(1, int(math.Round(float64(min(w, h))*0.03))),
	}
}

// IconDropShadow is ComposeIcon's drop shadow with the given extent behind src, with src composited over it.
func IconDropShadow(src *image.RGBA, ext ShadowExtent) *image.RGBA {
	return applyIconDropShadowSized(src, ext)
}

// IconOutline is ComposeIcon's silhouette ink outline of radius pixels around src, with src composited over it.
func IconOutline(src *image.RGBA, radius int, col color.RGBA) *image.RGBA {
	return applyIconOutline(src, radius, col)
}

// ResampleRGBA resamples srcRect of the premultiplied src into dstRect of dst with ComposeIcon's area and bilinear filters; dstRect must lie inside dst.
func ResampleRGBA(dst *image.RGBA, dstRect image.Rectangle, src *image.RGBA, srcRect image.Rectangle) {
	resamplePremulRGBA(dst, dstRect, src, srcRect)
}

// CompositeOver composites the premultiplied src over dst in place where they overlap.
func CompositeOver(dst, src *image.RGBA) {
	compositePremulOver(dst, src)
}

func applyIconDropShadowSized(src *image.RGBA, ext ShadowExtent) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	offX, offY, blurR := ext.OffX, ext.OffY, ext.Blur

	mask := make([]float64, w*h)
	for y := range h {
		sy := y - offY
		if sy < 0 || sy >= h {
			continue
		}
		for x := range w {
			sx := x - offX
			if sx < 0 || sx >= w {
				continue
			}
			mask[y*w+x] = float64(src.Pix[src.PixOffset(sx, sy)+3]) / 255.0
		}
	}

	// Two-pass separable box blur for smooth Gaussian-like shadow falloff.
	tmp := make([]float64, w*h)
	for range 2 {
		boxBlurH(tmp, mask, w, h, blurR)
		boxBlurV(mask, tmp, w, h, blurR)
	}

	const shadowOpacity = 0.55
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := iconClampU8(math.Round(mask[y*w+x] * shadowOpacity * 255.0))
			if a == 0 {
				continue
			}
			off := out.PixOffset(x, y)
			// Premultiplied pure black shadow: RGB = 0, A = a.
			out.Pix[off+3] = a
		}
	}
	compositePremulOver(out, src)
	return out
}

func boxBlurH(dst, src []float64, w, h, r int) {
	inv := 1.0 / float64(2*r+1)
	for y := range h {
		row := y * w
		sum := 0.0
		for dx := -r; dx <= r; dx++ {
			sum += src[row+iconClampInt(dx, 0, w-1)]
		}
		for x := range w {
			dst[row+x] = sum * inv
			addIdx := iconClampInt(x+r+1, 0, w-1)
			subIdx := iconClampInt(x-r, 0, w-1)
			sum += src[row+addIdx] - src[row+subIdx]
		}
	}
}

func boxBlurV(dst, src []float64, w, h, r int) {
	inv := 1.0 / float64(2*r+1)
	for x := range w {
		sum := 0.0
		for dy := -r; dy <= r; dy++ {
			sum += src[iconClampInt(dy, 0, h-1)*w+x]
		}
		for y := range h {
			dst[y*w+x] = sum * inv
			addIdx := iconClampInt(y+r+1, 0, h-1)
			subIdx := iconClampInt(y-r, 0, h-1)
			sum += src[addIdx*w+x] - src[subIdx*w+x]
		}
	}
}

type rarityPalette struct {
	center color.RGBA
	edge   color.RGBA
	glow   color.RGBA
	border color.RGBA
}

var rarityPalettes = map[string]rarityPalette{
	IconRarityCommon: {
		center: color.RGBA{R: 0x4a, G: 0x50, B: 0x5c, A: 255},
		edge:   color.RGBA{R: 0x1e, G: 0x22, B: 0x2a, A: 255},
		glow:   color.RGBA{R: 0xa0, G: 0xaa, B: 0xba, A: 255},
		border: color.RGBA{R: 0x8d, G: 0x97, B: 0xa8, A: 255},
	},
	IconRarityUncommon: {
		center: color.RGBA{R: 0x22, G: 0x5c, B: 0x38, A: 255},
		edge:   color.RGBA{R: 0x0c, G: 0x24, B: 0x16, A: 255},
		glow:   color.RGBA{R: 0x4b, G: 0xe0, B: 0x7a, A: 255},
		border: color.RGBA{R: 0x38, G: 0xc9, B: 0x68, A: 255},
	},
	IconRarityRare: {
		center: color.RGBA{R: 0x1d, G: 0x46, B: 0x7d, A: 255},
		edge:   color.RGBA{R: 0x0b, G: 0x1b, B: 0x36, A: 255},
		glow:   color.RGBA{R: 0x54, G: 0xa8, B: 0xff, A: 255},
		border: color.RGBA{R: 0x3b, G: 0x8e, B: 0xf5, A: 255},
	},
	IconRarityEpic: {
		center: color.RGBA{R: 0x50, G: 0x24, B: 0x7a, A: 255},
		edge:   color.RGBA{R: 0x1e, G: 0x0c, B: 0x33, A: 255},
		glow:   color.RGBA{R: 0xc4, G: 0x70, B: 0xff, A: 255},
		border: color.RGBA{R: 0xa6, G: 0x4d, B: 0xff, A: 255},
	},
	IconRarityLegendary: {
		center: color.RGBA{R: 0x7d, G: 0x50, B: 0x12, A: 255},
		edge:   color.RGBA{R: 0x2e, G: 0x1a, B: 0x05, A: 255},
		glow:   color.RGBA{R: 0xff, G: 0xd5, B: 0x52, A: 255},
		border: color.RGBA{R: 0xf5, G: 0xb8, B: 0x2e, A: 255},
	},
}

// RarityColors returns the backdrop centre, edge, glow and border colours of a rarity tier's card; ok is false for none and unknown tiers.
func RarityColors(rarity string) (center, edge, glow, border color.RGBA, ok bool) {
	pal, ok := rarityPalettes[rarity]
	return pal.center, pal.edge, pal.glow, pal.border, ok
}

// Resize resamples premultiplied src into a new w x h image with the area (downscaling) or bilinear filter ComposeIcon frames items with.
func Resize(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	resamplePremulRGBA(dst, dst.Rect, src, src.Bounds())
	return dst
}

// renderRarityCard draws an anti-aliased rounded RPG inventory card with a radial gradient, inner glow, and bevelled border.
func renderRarityCard(size int, rarity string) *image.RGBA {
	pal, ok := rarityPalettes[rarity]
	if !ok {
		pal = rarityPalettes[IconRarityCommon]
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fs := float64(size)
	half := fs * 0.5
	cornerR := math.Max(3.0, fs*0.11)
	borderW := math.Max(2.0, math.Round(fs*0.028))
	inset := 0.5
	boxHalf := half - inset - cornerR
	if boxHalf < 1 {
		boxHalf = 1
	}

	for y := range size {
		py := float64(y) + 0.5 - half
		for x := range size {
			px := float64(x) + 0.5 - half

			// Signed distance to rounded square (negative inside, positive outside).
			qx := math.Abs(px) - boxHalf
			qy := math.Abs(py) - boxHalf
			outD := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
			inD := math.Min(math.Max(qx, qy), 0)
			sdf := outD + inD - cornerR

			cov := iconClamp01(0.5 - sdf)
			if cov <= 0 {
				continue
			}

			// Radial distance from center normalized to [0, 1].
			rad := iconClamp01(math.Hypot(px, py) / (half * 1.18))
			radSmooth := rad * rad * (3 - 2*rad)

			// Base radial gradient from center to edge.
			r := iconLerp(float64(pal.center.R), float64(pal.edge.R), radSmooth)
			g := iconLerp(float64(pal.center.G), float64(pal.edge.G), radSmooth)
			b := iconLerp(float64(pal.center.B), float64(pal.edge.B), radSmooth)

			// Soft central aura glow.
			centerGlow := math.Pow(1.0-rad, 2.2) * 0.24
			r = iconLerp(r, float64(pal.glow.R), centerGlow)
			g = iconLerp(g, float64(pal.glow.G), centerGlow)
			b = iconLerp(b, float64(pal.glow.B), centerGlow)

			// Subtle inner edge glow right inside the border.
			innerGlowDist := math.Abs(sdf + borderW)
			innerGlowBand := math.Max(2.0, fs*0.06)
			if sdf < -borderW && innerGlowDist < innerGlowBand {
				ig := (1.0 - innerGlowDist/innerGlowBand) * 0.28
				r = iconLerp(r, float64(pal.glow.R), ig)
				g = iconLerp(g, float64(pal.glow.G), ig)
				b = iconLerp(b, float64(pal.glow.B), ig)
			}

			// Crisp rounded border frame with top-left highlight and bottom-right shade.
			borderMix := iconClamp01(0.5 - (-borderW - sdf))
			if borderMix > 0 {
				// Subtle diagonal lighting along the border bevel.
				bevel := iconClamp01(0.5 - (px+py)/(fs*1.4))
				bR := iconClamp255(float64(pal.border.R) * (0.78 + 0.34*bevel))
				bG := iconClamp255(float64(pal.border.G) * (0.78 + 0.34*bevel))
				bB := iconClamp255(float64(pal.border.B) * (0.78 + 0.34*bevel))
				r = iconLerp(r, bR, borderMix)
				g = iconLerp(g, bG, borderMix)
				b = iconLerp(b, bB, borderMix)
			}

			a := iconClampU8(math.Round(cov * 255.0))
			off := img.PixOffset(x, y)
			img.Pix[off+0] = min(a, iconClampU8(math.Round(r*cov)))
			img.Pix[off+1] = min(a, iconClampU8(math.Round(g*cov)))
			img.Pix[off+2] = min(a, iconClampU8(math.Round(b*cov)))
			img.Pix[off+3] = a
		}
	}
	return img
}

// compositePremulOver composites premultiplied RGBA src over premultiplied RGBA dst in place.
func compositePremulOver(dst, src *image.RGBA) {
	b := dst.Rect.Intersect(src.Rect)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sOff := src.PixOffset(x, y)
			sa := uint32(src.Pix[sOff+3])
			if sa == 0 {
				continue
			}
			dOff := dst.PixOffset(x, y)
			if sa == 255 {
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = 255
				continue
			}
			inv := 255 - sa
			outA := sa + (uint32(dst.Pix[dOff+3])*inv+127)/255
			if outA > 255 {
				outA = 255
			}
			outR := uint32(src.Pix[sOff+0]) + (uint32(dst.Pix[dOff+0])*inv+127)/255
			outG := uint32(src.Pix[sOff+1]) + (uint32(dst.Pix[dOff+1])*inv+127)/255
			outB := uint32(src.Pix[sOff+2]) + (uint32(dst.Pix[dOff+2])*inv+127)/255
			dst.Pix[dOff+0] = uint8(min(outA, outR))
			dst.Pix[dOff+1] = uint8(min(outA, outG))
			dst.Pix[dOff+2] = uint8(min(outA, outB))
			dst.Pix[dOff+3] = uint8(outA)
		}
	}
}

func iconLerp(a, b, t float64) float64 { return a + (b-a)*t }

func iconClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func iconClamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func iconClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func iconClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
