package mediacore

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// ScopesReport holds exposure, luminance distribution, clipping and saturation metrics for an image (PNG, EXR or HDR).
type ScopesReport struct {
	Width             int         `json:"width"`
	Height            int         `json:"height"`
	Linear            bool        `json:"linear"`
	MeanLuma          float64     `json:"meanLuma"`
	MedianLuma        float64     `json:"medianLuma"`
	P05Luma           float64     `json:"p05Luma"`
	P95Luma           float64     `json:"p95Luma"`
	MaxRadiance       float64     `json:"maxRadiance"`
	ClippedHighPct    float64     `json:"clippedHighPct"`
	CrushedBlackPct   float64     `json:"crushedBlackPct"`
	SaturationMean    float64     `json:"saturationMean"`
	DynamicRangeStops float64     `json:"dynamicRangeStops"`
	Histogram         [16]float64 `json:"histogram"`
}

// AnalyzeImageScopes computes exposure and color scope metrics plus 256-bin luminance and RGB histograms for an LDR image (8-bit or 16-bit PNG).
func AnalyzeImageScopes(img image.Image) (ScopesReport, [256]int, [256]int, [256]int, [256]int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var lHist, rHist, gHist, bHist [256]int
	if w <= 0 || h <= 0 {
		return ScopesReport{}, lHist, rHist, gHist, bHist
	}
	n := w * h
	lumas := make([]float64, 0, n)
	var sumL, sumSat, maxVal float64
	var clipped, crushed int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			rf := float64(r16) / 65535.0
			gf := float64(g16) / 65535.0
			bf := float64(b16) / 65535.0
			l := 0.2126*rf + 0.7152*gf + 0.0722*bf
			lumas = append(lumas, l)
			sumL += l
			cMax := max(rf, max(gf, bf))
			cMin := min(rf, min(gf, bf))
			if cMax > maxVal {
				maxVal = cMax
			}
			if cMax > 1e-6 {
				sumSat += (cMax - cMin) / cMax
			}
			if cMax >= 0.992 {
				clipped++
			}
			if l <= 0.01 {
				crushed++
			}
			lHist[clampBin(l)]++
			rHist[clampBin(rf)]++
			gHist[clampBin(gf)]++
			bHist[clampBin(bf)]++
		}
	}
	return finishScopes(w, h, false, lumas, sumL, sumSat, maxVal, clipped, crushed, lHist), lHist, rHist, gHist, bHist
}

// AnalyzeLinearScopes computes exposure and HDR scope metrics plus tone-mapped 256-bin histograms for a scene-referred linear RGBA image (EXR or HDR).
func AnalyzeLinearScopes(img *mediaexr.LinearImage) (ScopesReport, [256]int, [256]int, [256]int, [256]int) {
	var lHist, rHist, gHist, bHist [256]int
	if img == nil || img.Width <= 0 || img.Height <= 0 {
		return ScopesReport{}, lHist, rHist, gHist, bHist
	}
	w, h := img.Width, img.Height
	n := w * h
	lumas := make([]float64, 0, n)
	var sumL, sumSat, maxVal float64
	var clipped, crushed int
	for i := range n {
		rf := math.Max(0, float64(img.Pix[i*4+0]))
		gf := math.Max(0, float64(img.Pix[i*4+1]))
		bf := math.Max(0, float64(img.Pix[i*4+2]))
		l := 0.2126*rf + 0.7152*gf + 0.0722*bf
		lumas = append(lumas, l)
		sumL += l
		cMax := max(rf, max(gf, bf))
		cMin := min(rf, min(gf, bf))
		if cMax > maxVal {
			maxVal = cMax
		}
		if cMax > 1e-6 {
			sumSat += (cMax - cMin) / cMax
		}
		if cMax > 1.0 {
			clipped++
		}
		if l <= 0.002 {
			crushed++
		}
		// Reinhard-compress linear values into [0,1] for the visual scope histogram chart.
		lHist[clampBin(l/(1+l))]++
		rHist[clampBin(rf/(1+rf))]++
		gHist[clampBin(gf/(1+gf))]++
		bHist[clampBin(bf/(1+bf))]++
	}
	return finishScopes(w, h, true, lumas, sumL, sumSat, maxVal, clipped, crushed, lHist), lHist, rHist, gHist, bHist
}

func finishScopes(w, h int, linear bool, lumas []float64, sumL, sumSat, maxVal float64, clipped, crushed int, lHist [256]int) ScopesReport {
	n := float64(len(lumas))
	slices.Sort(lumas)
	pct := func(p float64) float64 {
		idx := int(math.Round(p * float64(len(lumas)-1)))
		idx = max(0, min(len(lumas)-1, idx))
		return lumas[idx]
	}
	p05 := pct(0.05)
	p50 := pct(0.50)
	p95 := pct(0.95)
	dr := 0.0
	if p95 > 1e-5 {
		dr = math.Log2(p95 / math.Max(p05, 1e-4))
	}
	var h16 [16]float64
	for i := range 256 {
		h16[i/16] += float64(lHist[i]) / n
	}
	for i := range 16 {
		h16[i] = round4Scope(h16[i])
	}
	return ScopesReport{
		Width:             w,
		Height:            h,
		Linear:            linear,
		MeanLuma:          round4Scope(sumL / n),
		MedianLuma:        round4Scope(p50),
		P05Luma:           round4Scope(p05),
		P95Luma:           round4Scope(p95),
		MaxRadiance:       round4Scope(maxVal),
		ClippedHighPct:    round4Scope(float64(clipped) * 100.0 / n),
		CrushedBlackPct:   round4Scope(float64(crushed) * 100.0 / n),
		SaturationMean:    round4Scope(sumSat / n),
		DynamicRangeStops: round4Scope(dr),
		Histogram:         h16,
	}
}

func clampBin(v float64) int {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return int(math.Round(v * 255))
}

func round4Scope(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

// RenderScopesChart draws a 512x256 Blender-style dark-mode luminance + RGB overlay histogram image.
func RenderScopesChart(lHist, rHist, gHist, bHist [256]int) *image.RGBA {
	const w, h = 512, 256
	const padL, padR, padT, padB = 16, 16, 22, 16
	plotW := w - padL - padR
	plotH := h - padT - padB
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 20, 22, 28, 255
	}
	// Grid lines (quarters).
	gridC := color.RGBA{R: 46, G: 52, B: 64, A: 255}
	for i := range 5 {
		gx := padL + plotW*i/4
		gy := padT + plotH*i/4
		for y := padT; y <= padT+plotH; y++ {
			img.SetRGBA(gx, y, gridC)
		}
		for x := padL; x <= padL+plotW; x++ {
			img.SetRGBA(x, gy, gridC)
		}
	}

	maxC := 1
	for i := range 256 {
		if lHist[i] > maxC {
			maxC = lHist[i]
		}
		if rHist[i] > maxC {
			maxC = rHist[i]
		}
		if gHist[i] > maxC {
			maxC = gHist[i]
		}
		if bHist[i] > maxC {
			maxC = bHist[i]
		}
	}
	logMax := math.Log1p(float64(maxC))

	plotBar := func(hist [256]int, col color.RGBA, fill bool) {
		for px := range plotW {
			bin := px * 255 / max(1, plotW-1)
			frac := math.Log1p(float64(hist[bin])) / logMax
			barH := int(math.Round(frac * float64(plotH)))
			topY := padT + plotH - barH
			x := padL + px
			if fill {
				for y := topY; y < padT+plotH; y++ {
					off := img.PixOffset(x, y)
					img.Pix[off+0] = uint8(min(255, int(img.Pix[off+0])+int(col.R)/3))
					img.Pix[off+1] = uint8(min(255, int(img.Pix[off+1])+int(col.G)/3))
					img.Pix[off+2] = uint8(min(255, int(img.Pix[off+2])+int(col.B)/3))
				}
			}
			if topY >= padT && topY < padT+plotH {
				img.SetRGBA(x, topY, col)
			}
		}
	}
	plotBar(lHist, color.RGBA{R: 180, G: 186, B: 196, A: 255}, true)
	plotBar(rHist, color.RGBA{R: 235, G: 78, B: 78, A: 255}, false)
	plotBar(gHist, color.RGBA{R: 82, G: 224, B: 108, A: 255}, false)
	plotBar(bHist, color.RGBA{R: 88, G: 148, B: 245, A: 255}, false)

	DrawLabel(img, image.Pt(padL, 6), "SCOPES: LUMA / RGB HISTOGRAM", 1, color.RGBA{R: 215, G: 222, B: 235, A: 255}, color.RGBA{R: 20, G: 22, B: 28, A: 255})
	return img
}

// CompositeOverColor composites a transparent foreground image (*image.RGBA or *image.RGBA64) in place over solid background color bg using straight-alpha over.
func CompositeOverColor(fg image.Image, bg color.RGBA) {
	switch im := fg.(type) {
	case *image.RGBA:
		b := im.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				off := im.PixOffset(x, y)
				a := int(im.Pix[off+3])
				if a == 255 {
					continue
				}
				inv := 255 - a
				im.Pix[off+0] = uint8((int(im.Pix[off+0])*a + int(bg.R)*inv + 127) / 255)
				im.Pix[off+1] = uint8((int(im.Pix[off+1])*a + int(bg.G)*inv + 127) / 255)
				im.Pix[off+2] = uint8((int(im.Pix[off+2])*a + int(bg.B)*inv + 127) / 255)
				im.Pix[off+3] = 255
			}
		}
	case *image.RGBA64:
		b := im.Bounds()
		bgR := uint64(bg.R) * 257
		bgG := uint64(bg.G) * 257
		bgB := uint64(bg.B) * 257
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				off := im.PixOffset(x, y)
				a := uint64(im.Pix[off+6])<<8 | uint64(im.Pix[off+7])
				if a == 65535 {
					continue
				}
				inv := 65535 - a
				fr := uint64(im.Pix[off+0])<<8 | uint64(im.Pix[off+1])
				fgC := uint64(im.Pix[off+2])<<8 | uint64(im.Pix[off+3])
				fb := uint64(im.Pix[off+4])<<8 | uint64(im.Pix[off+5])
				r := uint16((fr*a + bgR*inv + 32767) / 65535)
				g := uint16((fgC*a + bgG*inv + 32767) / 65535)
				bl := uint16((fb*a + bgB*inv + 32767) / 65535)
				im.Pix[off+0], im.Pix[off+1] = uint8(r>>8), uint8(r)
				im.Pix[off+2], im.Pix[off+3] = uint8(g>>8), uint8(g)
				im.Pix[off+4], im.Pix[off+5] = uint8(bl>>8), uint8(bl)
				im.Pix[off+6], im.Pix[off+7] = 0xff, 0xff
			}
		}
	}
}

// CompositeOverImage composites a transparent foreground image (*image.RGBA or *image.RGBA64) in place over backplate image bg, scaling bg bilinearly to match fg's bounds.
func CompositeOverImage(fg image.Image, bg image.Image) {
	if fg == nil || bg == nil {
		return
	}
	fb := fg.Bounds()
	bb := bg.Bounds()
	fw, fh := fb.Dx(), fb.Dy()
	bw, bh := bb.Dx(), bb.Dy()
	if fw <= 0 || fh <= 0 || bw <= 0 || bh <= 0 {
		return
	}
	sampleBG := func(x, y int) (uint16, uint16, uint16) {
		u := (float64(x)+0.5)*float64(bw)/float64(fw) - 0.5
		v := (float64(y)+0.5)*float64(bh)/float64(fh) - 0.5
		x0 := int(math.Floor(u))
		y0 := int(math.Floor(v))
		fx := u - float64(x0)
		fy := v - float64(y0)
		x1 := min(bw-1, max(0, x0+1))
		y1 := min(bh-1, max(0, y0+1))
		x0 = min(bw-1, max(0, x0))
		y0 = min(bh-1, max(0, y0))
		r00, g00, b00, _ := bg.At(bb.Min.X+x0, bb.Min.Y+y0).RGBA()
		r10, g10, b10, _ := bg.At(bb.Min.X+x1, bb.Min.Y+y0).RGBA()
		r01, g01, b01, _ := bg.At(bb.Min.X+x0, bb.Min.Y+y1).RGBA()
		r11, g11, b11, _ := bg.At(bb.Min.X+x1, bb.Min.Y+y1).RGBA()
		bilerp := func(c00, c10, c01, c11 uint32) uint16 {
			top := float64(c00)*(1-fx) + float64(c10)*fx
			bot := float64(c01)*(1-fx) + float64(c11)*fx
			return uint16(math.Round(top*(1-fy) + bot*fy))
		}
		return bilerp(r00, r10, r01, r11), bilerp(g00, g10, g01, g11), bilerp(b00, b10, b01, b11)
	}
	switch im := fg.(type) {
	case *image.RGBA:
		for y := range fh {
			for x := range fw {
				off := im.PixOffset(fb.Min.X+x, fb.Min.Y+y)
				a := int(im.Pix[off+3])
				if a == 255 {
					continue
				}
				br, bgC, bbC := sampleBG(x, y)
				inv := 255 - a
				im.Pix[off+0] = uint8((int(im.Pix[off+0])*a + int(br>>8)*inv + 127) / 255)
				im.Pix[off+1] = uint8((int(im.Pix[off+1])*a + int(bgC>>8)*inv + 127) / 255)
				im.Pix[off+2] = uint8((int(im.Pix[off+2])*a + int(bbC>>8)*inv + 127) / 255)
				im.Pix[off+3] = 255
			}
		}
	case *image.RGBA64:
		for y := range fh {
			for x := range fw {
				off := im.PixOffset(fb.Min.X+x, fb.Min.Y+y)
				a := uint64(im.Pix[off+6])<<8 | uint64(im.Pix[off+7])
				if a == 65535 {
					continue
				}
				br, bgC, bbC := sampleBG(x, y)
				inv := 65535 - a
				fr := uint64(im.Pix[off+0])<<8 | uint64(im.Pix[off+1])
				fgC := uint64(im.Pix[off+2])<<8 | uint64(im.Pix[off+3])
				fbl := uint64(im.Pix[off+4])<<8 | uint64(im.Pix[off+5])
				r := uint16((fr*a + uint64(br)*inv + 32767) / 65535)
				g := uint16((fgC*a + uint64(bgC)*inv + 32767) / 65535)
				bl := uint16((fbl*a + uint64(bbC)*inv + 32767) / 65535)
				im.Pix[off+0], im.Pix[off+1] = uint8(r>>8), uint8(r)
				im.Pix[off+2], im.Pix[off+3] = uint8(g>>8), uint8(g)
				im.Pix[off+4], im.Pix[off+5] = uint8(bl>>8), uint8(bl)
				im.Pix[off+6], im.Pix[off+7] = 0xff, 0xff
			}
		}
	}
}
