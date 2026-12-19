package mediacore

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Video scope rendering modes supported by RenderScopeChart and kiln scopes -mode.
const (
	ScopeModeHistogram   = "histogram"
	ScopeModeWaveform    = "waveform"
	ScopeModeParade      = "parade"
	ScopeModeVectorscope = "vectorscope"
	ScopeModeAll         = "all"
)

// ValidateScopeMode normalizes and validates a scope chart mode.
// An empty string defaults to ScopeModeHistogram.
func ValidateScopeMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return ScopeModeHistogram, nil
	}
	switch m {
	case ScopeModeHistogram, ScopeModeWaveform, ScopeModeParade, ScopeModeVectorscope, ScopeModeAll:
		return m, nil
	default:
		return "", fmt.Errorf("mode must be histogram, waveform, parade, vectorscope or all, got %q", mode)
	}
}

// scopeSource abstracts normalized [0,1] RGB pixel access for LDR and tone-mapped HDR images.
type scopeSource struct {
	w, h int
	at   func(x, y int) (r, g, b float64)
}

func ldrScopeSource(img image.Image) scopeSource {
	if img == nil {
		return scopeSource{}
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return scopeSource{}
	}
	return scopeSource{
		w: w,
		h: h,
		at: func(x, y int) (float64, float64, float64) {
			r16, g16, b16, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			return float64(r16) / 65535.0, float64(g16) / 65535.0, float64(b16) / 65535.0
		},
	}
}

func linearScopeSource(img *mediaexr.LinearImage) scopeSource {
	if img == nil || img.Width <= 0 || img.Height <= 0 {
		return scopeSource{}
	}
	w, h := img.Width, img.Height
	return scopeSource{
		w: w,
		h: h,
		at: func(x, y int) (float64, float64, float64) {
			i := (y*w + x) * 4
			rf := math.Max(0, float64(img.Pix[i+0]))
			gf := math.Max(0, float64(img.Pix[i+1]))
			bf := math.Max(0, float64(img.Pix[i+2]))
			// Reinhard-compress linear radiance into [0,1] to match AnalyzeLinearScopes.
			return rf / (1 + rf), gf / (1 + gf), bf / (1 + bf)
		},
	}
}

// RenderScopeChart renders the requested video scope chart for an LDR image.
func RenderScopeChart(img image.Image, mode string) (*image.RGBA, error) {
	m, err := ValidateScopeMode(mode)
	if err != nil {
		return nil, err
	}
	src := ldrScopeSource(img)
	switch m {
	case ScopeModeHistogram:
		_, lHist, rHist, gHist, bHist := AnalyzeImageScopes(img)
		return RenderScopesChart(lHist, rHist, gHist, bHist), nil
	case ScopeModeWaveform:
		return renderWaveformSource(src), nil
	case ScopeModeParade:
		return renderParadeSource(src), nil
	case ScopeModeVectorscope:
		return renderVectorscopeSource(src), nil
	case ScopeModeAll:
		_, lHist, rHist, gHist, bHist := AnalyzeImageScopes(img)
		return renderAllScopesSource(src, RenderScopesChart(lHist, rHist, gHist, bHist)), nil
	default:
		return nil, fmt.Errorf("mode must be histogram, waveform, parade, vectorscope or all, got %q", mode)
	}
}

// RenderLinearScopeChart renders the requested video scope chart for a linear HDR image.
func RenderLinearScopeChart(img *mediaexr.LinearImage, mode string) (*image.RGBA, error) {
	m, err := ValidateScopeMode(mode)
	if err != nil {
		return nil, err
	}
	src := linearScopeSource(img)
	switch m {
	case ScopeModeHistogram:
		_, lHist, rHist, gHist, bHist := AnalyzeLinearScopes(img)
		return RenderScopesChart(lHist, rHist, gHist, bHist), nil
	case ScopeModeWaveform:
		return renderWaveformSource(src), nil
	case ScopeModeParade:
		return renderParadeSource(src), nil
	case ScopeModeVectorscope:
		return renderVectorscopeSource(src), nil
	case ScopeModeAll:
		_, lHist, rHist, gHist, bHist := AnalyzeLinearScopes(img)
		return renderAllScopesSource(src, RenderScopesChart(lHist, rHist, gHist, bHist)), nil
	default:
		return nil, fmt.Errorf("mode must be histogram, waveform, parade, vectorscope or all, got %q", mode)
	}
}

// RenderWaveformChart draws a 512x256 Blender-style luma waveform monitor (X = image column, Y = 0..100 IRE).
func RenderWaveformChart(img image.Image) *image.RGBA {
	return renderWaveformSource(ldrScopeSource(img))
}

// RenderParadeChart draws a 512x256 Blender-style RGB parade with side-by-side R, G, and B waveforms.
func RenderParadeChart(img image.Image) *image.RGBA {
	return renderParadeSource(ldrScopeSource(img))
}

// RenderVectorscopeChart draws a 512x256 Rec.709 Cb/Cr vectorscope with graticule, skin-tone line, and color targets.
func RenderVectorscopeChart(img image.Image) *image.RGBA {
	return renderVectorscopeSource(ldrScopeSource(img))
}

// RenderAllScopesChart draws a 1024x512 2x2 quad combining Histogram, Waveform, RGB Parade, and Vectorscope.
func RenderAllScopesChart(img image.Image) *image.RGBA {
	_, lHist, rHist, gHist, bHist := AnalyzeImageScopes(img)
	return renderAllScopesSource(ldrScopeSource(img), RenderScopesChart(lHist, rHist, gHist, bHist))
}

var (
	scopeBgColor    = color.RGBA{R: 20, G: 22, B: 28, A: 255}
	scopeGridColor  = color.RGBA{R: 46, G: 52, B: 64, A: 255}
	scopeLabelColor = color.RGBA{R: 215, G: 222, B: 235, A: 255}
	scopeDimLabel   = color.RGBA{R: 138, G: 148, B: 166, A: 255}
)

func newScopeCanvas(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Rect, scopeBgColor)
	return img
}

func addScopeGlow(img *image.RGBA, x, y int, c color.RGBA, intensity float64) {
	if intensity <= 0 || x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return
	}
	if intensity > 1 {
		intensity = 1
	}
	off := img.PixOffset(x, y)
	// Lift very dense traces slightly toward white like a phosphor scope.
	boost := 0.0
	if intensity > 0.7 {
		boost = (intensity - 0.7) / 0.3 * 90.0
	}
	r := int(img.Pix[off+0]) + int(math.Round(float64(c.R)*intensity+boost))
	g := int(img.Pix[off+1]) + int(math.Round(float64(c.G)*intensity+boost))
	b := int(img.Pix[off+2]) + int(math.Round(float64(c.B)*intensity+boost))
	img.Pix[off+0] = uint8(min(255, r))
	img.Pix[off+1] = uint8(min(255, g))
	img.Pix[off+2] = uint8(min(255, b))
	img.Pix[off+3] = 255
}

func drawIRELabels(img *image.RGBA, padT, plotH int) {
	ireLevels := [5]int{100, 75, 50, 25, 0}
	for i, ire := range ireLevels {
		gy := padT + plotH*i/4
		sz := numberSize(ire, 1)
		lx := max(2, 22-sz.X)
		ly := gy - sz.Y/2
		drawNumber(img, image.Pt(lx, ly), ire, 1, scopeDimLabel)
	}
}

func renderWaveformSource(src scopeSource) *image.RGBA {
	const w, h = 512, 256
	const padL, padR, padT, padB = 26, 14, 22, 16
	plotW := w - padL - padR
	plotH := h - padT - padB
	img := newScopeCanvas(w, h)

	// 0/25/50/75/100 IRE horizontal graticule and quarter vertical lines.
	for i := range 5 {
		gy := padT + plotH*i/4
		for x := padL; x <= padL+plotW; x++ {
			img.SetRGBA(x, gy, scopeGridColor)
		}
		gx := padL + plotW*i/4
		for y := padT; y <= padT+plotH; y++ {
			img.SetRGBA(gx, y, scopeGridColor)
		}
	}
	drawIRELabels(img, padT, plotH)

	if src.w > 0 && src.h > 0 && src.at != nil {
		counts := make([]int, plotW*plotH)
		maxC := 1
		for y := range src.h {
			for x := range src.w {
				rf, gf, bf := src.at(x, y)
				l := clamp01Scope(0.2126*rf + 0.7152*gf + 0.0722*bf)
				cx := 0
				if src.w > 1 {
					cx = x * (plotW - 1) / (src.w - 1)
				} else {
					cx = plotW / 2
				}
				cy := plotH - 1 - int(math.Round(l*float64(plotH-1)))
				idx := cy*plotW + cx
				counts[idx]++
				if counts[idx] > maxC {
					maxC = counts[idx]
				}
			}
		}
		logMax := math.Log1p(float64(maxC))
		traceC := color.RGBA{R: 210, G: 228, B: 242, A: 255}
		for cy := range plotH {
			row := cy * plotW
			for cx := range plotW {
				c := counts[row+cx]
				if c == 0 {
					continue
				}
				intensity := math.Pow(math.Log1p(float64(c))/logMax, 0.72)
				addScopeGlow(img, padL+cx, padT+cy, traceC, intensity)
			}
		}
	}

	DrawLabel(img, image.Pt(padL, 6), "SCOPES: LUMA WAVEFORM", 1, scopeLabelColor, scopeBgColor)
	return img
}

func renderParadeSource(src scopeSource) *image.RGBA {
	const w, h = 512, 256
	const padL, padR, padT, padB, gap = 26, 12, 22, 16, 6
	totalW := w - padL - padR
	subW := (totalW - 2*gap) / 3
	plotH := h - padT - padB
	img := newScopeCanvas(w, h)

	starts := [3]int{
		padL,
		padL + subW + gap,
		padL + 2*(subW+gap),
	}
	chColors := [3]color.RGBA{
		{R: 242, G: 78, B: 78, A: 255},
		{R: 78, G: 228, B: 108, A: 255},
		{R: 88, G: 152, B: 248, A: 255},
	}
	chNames := [3]string{"R", "G", "B"}

	// Graticule for each of the 3 RGB parade columns.
	for _, sx := range starts {
		for i := range 5 {
			gy := padT + plotH*i/4
			for x := sx; x <= sx+subW; x++ {
				img.SetRGBA(x, gy, scopeGridColor)
			}
		}
		for _, gx := range []int{sx, sx + subW/2, sx + subW} {
			for y := padT; y <= padT+plotH; y++ {
				img.SetRGBA(gx, y, scopeGridColor)
			}
		}
	}
	drawIRELabels(img, padT, plotH)

	if src.w > 0 && src.h > 0 && src.at != nil {
		counts := [3][]int{
			make([]int, subW*plotH),
			make([]int, subW*plotH),
			make([]int, subW*plotH),
		}
		maxC := 1
		for y := range src.h {
			for x := range src.w {
				rf, gf, bf := src.at(x, y)
				cx := 0
				if src.w > 1 {
					cx = x * (subW - 1) / (src.w - 1)
				} else {
					cx = subW / 2
				}
				vals := [3]float64{clamp01Scope(rf), clamp01Scope(gf), clamp01Scope(bf)}
				for ch, v := range vals {
					cy := plotH - 1 - int(math.Round(v*float64(plotH-1)))
					idx := cy*subW + cx
					counts[ch][idx]++
					if counts[ch][idx] > maxC {
						maxC = counts[ch][idx]
					}
				}
			}
		}
		logMax := math.Log1p(float64(maxC))
		for ch := range 3 {
			sx := starts[ch]
			col := chColors[ch]
			grid := counts[ch]
			for cy := range plotH {
				row := cy * subW
				for cx := range subW {
					c := grid[row+cx]
					if c == 0 {
						continue
					}
					intensity := math.Pow(math.Log1p(float64(c))/logMax, 0.72)
					addScopeGlow(img, sx+cx, padT+cy, col, intensity)
				}
			}
		}
	}

	for ch := range 3 {
		DrawLabel(img, image.Pt(starts[ch]+3, padT+3), chNames[ch], 1, chColors[ch], scopeBgColor)
	}
	DrawLabel(img, image.Pt(padL, 6), "SCOPES: RGB PARADE", 1, scopeLabelColor, scopeBgColor)
	return img
}

// rgbToRec709CbCr converts normalized RGB in [0,1] to Rec.709 Cb and Cr in [-0.5, 0.5].
func rgbToRec709CbCr(r, g, b float64) (cb, cr float64) {
	y := 0.2126*r + 0.7152*g + 0.0722*b
	cb = (b - y) / 1.8556
	cr = (r - y) / 1.5748
	return cb, cr
}

func renderVectorscopeSource(src scopeSource) *image.RGBA {
	const w, h = 512, 256
	const padT, padB = 24, 12
	plotH := h - padT - padB
	cx := w / 2
	cy := padT + plotH/2
	rad := plotH/2 - 4
	img := newScopeCanvas(w, h)

	// Concentric saturation circles at 25%, 50%, 75%, and 100%.
	for _, frac := range []float64{0.25, 0.50, 0.75, 1.0} {
		r := int(math.Round(float64(rad) * frac))
		drawScopeCircle(img, cx, cy, r, scopeGridColor)
	}
	// Crosshair axes (Cb horizontal, Cr vertical).
	for x := cx - rad; x <= cx+rad; x++ {
		img.SetRGBA(x, cy, scopeGridColor)
	}
	for y := cy - rad; y <= cy+rad; y++ {
		img.SetRGBA(cx, y, scopeGridColor)
	}

	// Skin-tone (I-axis) reference line at ~123 degrees from +Cb.
	skinAngle := 123.0 * math.Pi / 180.0
	skinX := cx + int(math.Round(math.Cos(skinAngle)*float64(rad)))
	skinY := cy - int(math.Round(math.Sin(skinAngle)*float64(rad)))
	drawScopeLine(img, cx, cy, skinX, skinY, color.RGBA{R: 168, G: 118, B: 74, A: 255})

	// Rec.709 75% color target boxes (R, Mg, B, Cy, G, Yl).
	type vecTarget struct {
		label   string
		r, g, b float64
		col     color.RGBA
	}
	targets := []vecTarget{
		{"R", 0.75, 0, 0, color.RGBA{R: 235, G: 78, B: 78, A: 255}},
		{"MG", 0.75, 0, 0.75, color.RGBA{R: 224, G: 92, B: 224, A: 255}},
		{"B", 0, 0, 0.75, color.RGBA{R: 88, G: 148, B: 245, A: 255}},
		{"CY", 0, 0.75, 0.75, color.RGBA{R: 78, G: 224, B: 232, A: 255}},
		{"G", 0, 0.75, 0, color.RGBA{R: 82, G: 224, B: 108, A: 255}},
		{"YL", 0.75, 0.75, 0, color.RGBA{R: 238, G: 218, B: 78, A: 255}},
	}
	for _, tg := range targets {
		cb, cr := rgbToRec709CbCr(tg.r, tg.g, tg.b)
		tx := cx + int(math.Round(cb*2.0*float64(rad)))
		ty := cy - int(math.Round(cr*2.0*float64(rad)))
		drawScopeBox(img, tx, ty, 3, tg.col)
		// Place label slightly outward from center.
		lx := tx + 6
		if tx < cx {
			lx = tx - 14 - (len(tg.label)-1)*4
		}
		ly := ty - 4
		if ty > cy {
			ly = ty + 4
		}
		DrawLabel(img, image.Pt(lx, ly), tg.label, 1, tg.col, scopeBgColor)
	}

	if src.w > 0 && src.h > 0 && src.at != nil {
		counts := make([]int, w*h)
		sumR := make([]float64, w*h)
		sumG := make([]float64, w*h)
		sumB := make([]float64, w*h)
		maxC := 1
		for y := range src.h {
			for x := range src.w {
				rf, gf, bf := src.at(x, y)
				rf = clamp01Scope(rf)
				gf = clamp01Scope(gf)
				bf = clamp01Scope(bf)
				cb, cr := rgbToRec709CbCr(rf, gf, bf)
				px := cx + int(math.Round(cb*2.0*float64(rad)))
				py := cy - int(math.Round(cr*2.0*float64(rad)))
				if px < 0 || px >= w || py < 0 || py >= h {
					continue
				}
				idx := py*w + px
				counts[idx]++
				sumR[idx] += rf
				sumG[idx] += gf
				sumB[idx] += bf
				if counts[idx] > maxC {
					maxC = counts[idx]
				}
			}
		}
		logMax := math.Log1p(float64(maxC))
		for py := range h {
			row := py * w
			for px := range w {
				c := counts[row+px]
				if c == 0 {
					continue
				}
				inv := 1.0 / float64(c)
				// Lift chroma tint so dark saturated colors remain visible on the scope.
				mr := math.Max(0.25, sumR[row+px]*inv)
				mg := math.Max(0.25, sumG[row+px]*inv)
				mb := math.Max(0.25, sumB[row+px]*inv)
				col := color.RGBA{
					R: uint8(min(255, int(math.Round(mr*255)))),
					G: uint8(min(255, int(math.Round(mg*255)))),
					B: uint8(min(255, int(math.Round(mb*255)))),
					A: 255,
				}
				intensity := math.Pow(math.Log1p(float64(c))/logMax, 0.68)
				addScopeGlow(img, px, py, col, intensity)
			}
		}
	}

	DrawLabel(img, image.Pt(16, 6), "SCOPES: VECTORSCOPE", 1, scopeLabelColor, scopeBgColor)
	return img
}

func renderAllScopesSource(src scopeSource, hist *image.RGBA) *image.RGBA {
	const panelW, panelH = 512, 256
	out := newScopeCanvas(panelW*2, panelH*2)

	wave := renderWaveformSource(src)
	parade := renderParadeSource(src)
	vec := renderVectorscopeSource(src)

	blitScopePanel(out, hist, 0, 0)
	blitScopePanel(out, wave, panelW, 0)
	blitScopePanel(out, parade, 0, panelH)
	blitScopePanel(out, vec, panelW, panelH)

	divC := color.RGBA{R: 58, G: 66, B: 80, A: 255}
	for y := range panelH * 2 {
		out.SetRGBA(panelW, y, divC)
	}
	for x := range panelW * 2 {
		out.SetRGBA(x, panelH, divC)
	}
	return out
}

func blitScopePanel(dst, src *image.RGBA, ox, oy int) {
	if src == nil {
		return
	}
	sb := src.Bounds()
	for y := range sb.Dy() {
		srcOff := src.PixOffset(sb.Min.X, sb.Min.Y+y)
		dstOff := dst.PixOffset(ox, oy+y)
		copy(dst.Pix[dstOff:dstOff+sb.Dx()*4], src.Pix[srcOff:srcOff+sb.Dx()*4])
	}
}

func clamp01Scope(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func drawScopeCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	if r <= 0 {
		return
	}
	steps := max(64, r*8)
	b := img.Bounds()
	for i := range steps {
		ang := 2 * math.Pi * float64(i) / float64(steps)
		x := cx + int(math.Round(math.Cos(ang)*float64(r)))
		y := cy + int(math.Round(math.Sin(ang)*float64(r)))
		if x >= b.Min.X && x < b.Max.X && y >= b.Min.Y && y < b.Max.Y {
			img.SetRGBA(x, y, c)
		}
	}
}

func drawScopeBox(img *image.RGBA, cx, cy, half int, c color.RGBA) {
	b := img.Bounds()
	set := func(x, y int) {
		if x >= b.Min.X && x < b.Max.X && y >= b.Min.Y && y < b.Max.Y {
			img.SetRGBA(x, y, c)
		}
	}
	for dx := -half; dx <= half; dx++ {
		set(cx+dx, cy-half)
		set(cx+dx, cy+half)
	}
	for dy := -half; dy <= half; dy++ {
		set(cx-half, cy+dy)
		set(cx+half, cy+dy)
	}
}

func drawScopeLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	b := img.Bounds()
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
		if x0 >= b.Min.X && x0 < b.Max.X && y0 >= b.Min.Y && y0 < b.Max.Y {
			img.SetRGBA(x0, y0, c)
		}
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
