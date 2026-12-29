package mediatexsandstone

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexRuneStyle names a procedural rune / magic circle decal style.
type TexRuneStyle string

const (
	TexRuneStyleArcane   TexRuneStyle = "arcane"
	TexRuneStyleEldritch TexRuneStyle = "eldritch"
	TexRuneStyleHolo     TexRuneStyle = "holo"
	TexRuneStyleAlchemy  TexRuneStyle = "alchemy"
)

const (
	DefaultTexRuneStyle       = TexRuneStyleArcane
	DefaultTexRuneWidth       = 512
	DefaultTexRuneHeight      = 512
	MinTexRuneDim             = 64
	MaxTexRuneDim             = 4096
	DefaultTexRunePoints      = 6
	MinTexRunePoints          = 3
	MaxTexRunePoints          = 12
	DefaultTexRuneLineWidth   = 3.0
	MinTexRuneLineWidth       = 1.0
	MaxTexRuneLineWidth       = 16.0
	DefaultTexRuneGlow        = 6.0
	MinTexRuneGlow            = 0.0
	MaxTexRuneGlow            = 24.0
	DefaultTexRuneColor       = "#38BDF8"
	DefaultTexRuneBgColor     = "#000000"
	DefaultTexRuneTransparent = true
	DefaultTexRuneSeed        = int64(1)
)

const trunDistInf = float32(1e9)

// ListTexRuneStyles returns all supported rune decal styles in canonical order.
func ListTexRuneStyles() []string {
	return []string{
		string(TexRuneStyleArcane),
		string(TexRuneStyleEldritch),
		string(TexRuneStyleHolo),
		string(TexRuneStyleAlchemy),
	}
}

// ParseTexRuneStyle validates and normalizes a rune decal style name.
func ParseTexRuneStyle(raw string) (TexRuneStyle, error) {
	s := TexRuneStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexRuneStyleArcane,
		TexRuneStyleEldritch,
		TexRuneStyleHolo,
		TexRuneStyleAlchemy:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex rune style %q (want %s)", raw, strings.Join(ListTexRuneStyles(), ", "))
	}
}

// TexRuneOptions configures GenerateTexRune and GenerateTexRuneFile.
type TexRuneOptions struct {
	Width       int
	Height      int
	Style       TexRuneStyle
	Points      int
	LineWidth   float64
	Glow        float64
	Color       string
	BgColor     string
	Transparent bool
	Seed        int64
}

// DefaultTexRuneOptions returns TexRuneOptions populated with defaults.
func DefaultTexRuneOptions() TexRuneOptions {
	return TexRuneOptions{
		Width:       DefaultTexRuneWidth,
		Height:      DefaultTexRuneHeight,
		Style:       DefaultTexRuneStyle,
		Points:      DefaultTexRunePoints,
		LineWidth:   DefaultTexRuneLineWidth,
		Glow:        DefaultTexRuneGlow,
		Color:       DefaultTexRuneColor,
		BgColor:     DefaultTexRuneBgColor,
		Transparent: DefaultTexRuneTransparent,
		Seed:        DefaultTexRuneSeed,
	}
}

// TexRuneReport summarizes a generated procedural rune / magic circle decal.
type TexRuneReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Points         int     `json:"points"`
	GlyphsDrawn    int     `json:"glyphsDrawn"`
	LineCoverage   float64 `json:"lineCoverage"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
}

// GenerateTexRune synthesizes a deterministic, anti-aliased, zero-border-clipping
// arcane magic circle, sci-fi hologram glyph, or glowing floor rune decal.
func GenerateTexRune(opts TexRuneOptions) (*image.NRGBA, TexRuneReport, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexRuneStyle
	}
	style, err := ParseTexRuneStyle(string(style))
	if err != nil {
		return nil, TexRuneReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexRuneWidth
	}
	if w < MinTexRuneDim || w > MaxTexRuneDim {
		return nil, TexRuneReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexRuneDim, MaxTexRuneDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexRuneHeight
	}
	if h < MinTexRuneDim || h > MaxTexRuneDim {
		return nil, TexRuneReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexRuneDim, MaxTexRuneDim, h)
	}

	points := opts.Points
	if points == 0 {
		points = DefaultTexRunePoints
	}
	if points < MinTexRunePoints || points > MaxTexRunePoints {
		return nil, TexRuneReport{}, fmt.Errorf("media: points must be between %d and %d, got %d", MinTexRunePoints, MaxTexRunePoints, points)
	}

	lineWidth := opts.LineWidth
	if lineWidth == 0 {
		lineWidth = DefaultTexRuneLineWidth
	}
	if math.IsNaN(lineWidth) || math.IsInf(lineWidth, 0) || lineWidth < MinTexRuneLineWidth || lineWidth > MaxTexRuneLineWidth {
		return nil, TexRuneReport{}, fmt.Errorf("media: line-width must be between %g and %g, got %v", MinTexRuneLineWidth, MaxTexRuneLineWidth, lineWidth)
	}

	glow := opts.Glow
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinTexRuneGlow || glow > MaxTexRuneGlow {
		return nil, TexRuneReport{}, fmt.Errorf("media: glow must be between %g and %g, got %v", MinTexRuneGlow, MaxTexRuneGlow, glow)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = DefaultTexRuneColor
	}
	colorRGB, err := trunParseHexRGB(colorStr)
	if err != nil {
		return nil, TexRuneReport{}, diag.Usagef("-color: %v", err)
	}

	bgStr := strings.TrimSpace(opts.BgColor)
	if bgStr == "" {
		bgStr = DefaultTexRuneBgColor
	}
	bgRGB, err := trunParseHexRGB(bgStr)
	if err != nil {
		return nil, TexRuneReport{}, diag.Usagef("-bg-color: %v", err)
	}

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}

	// Scale stroke thickness gently on tiny canvases while preserving user intent.
	effLW := math.Min(lineWidth, minDim*0.08)
	if effLW < 1.0 {
		effLW = 1.0
	}

	glowCutoff := glow * 2.4
	pad := effLW*0.5 + glowCutoff + 2.0

	// Choose outer circle radius R with breathing room for glow and zero border clipping.
	margin := math.Min(minDim*0.14, effLW*0.5+glow*1.4+4.0)
	outerR := 0.5*minDim - 2.0 - margin
	if outerR < minDim*0.30 {
		outerR = minDim * 0.30
	}
	if outerR > minDim*0.46 {
		outerR = minDim * 0.46
	}

	c := trunNewCanvas(w, h, pad)
	cx, cy := float64(w)*0.5, float64(h)*0.5
	rng := trunNewRNG(opts.Seed)

	var glyphsDrawn int
	switch style {
	case TexRuneStyleArcane:
		glyphsDrawn = trunDrawArcane(c, cx, cy, outerR, points, effLW, rng)
	case TexRuneStyleEldritch:
		glyphsDrawn = trunDrawEldritch(c, cx, cy, outerR, points, effLW, rng)
	case TexRuneStyleHolo:
		glyphsDrawn = trunDrawHolo(c, cx, cy, outerR, points, effLW, rng)
	case TexRuneStyleAlchemy:
		glyphsDrawn = trunDrawAlchemy(c, cx, cy, outerR, points, effLW, rng)
	}

	colLin := [3]float64{
		trunSRGBToLinear(colorRGB[0]),
		trunSRGBToLinear(colorRGB[1]),
		trunSRGBToLinear(colorRGB[2]),
	}
	hotLin := [3]float64{
		colLin[0] + (1.0-colLin[0])*0.75,
		colLin[1] + (1.0-colLin[1])*0.75,
		colLin[2] + (1.0-colLin[2])*0.75,
	}
	bgLin := [3]float64{
		trunSRGBToLinear(bgRGB[0]),
		trunSRGBToLinear(bgRGB[1]),
		trunSRGBToLinear(bgRGB[2]),
	}

	// rBorderMax is strictly smaller than the radial distance of every 1-pixel border sample,
	// guaranteeing BorderMaxAlpha == 0 when Transparent is true on any aspect ratio.
	rBorderMax := 0.5*minDim - 1.0
	rBorderFadeStart := math.Max(outerR, rBorderMax*0.90)
	if rBorderFadeStart >= rBorderMax {
		rBorderFadeStart = rBorderMax * 0.88
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	litPixels := 0
	borderMaxAlpha := 0.0
	glowInvSigma := 0.0
	if glow > 0 {
		glowInvSigma = 1.0 / (glow * 0.45)
	}

	for y := range h {
		py := float64(y) + 0.5
		dy := py - cy
		rowOff := y * img.Stride
		sdfRow := y * w
		isYBorder := y == 0 || y == h-1

		for x := range w {
			px := float64(x) + 0.5
			dx := px - cx
			r := math.Sqrt(dx*dx + dy*dy)

			sdf := float64(c.sdf[sdfRow+x])
			core := trunSmoothstep(0.65, -0.65, sdf)

			glowVal := 0.0
			if glow > 0 && sdf < glowCutoff {
				if sdf <= 0 {
					glowVal = 1.0
				} else {
					glowVal = 0.82 * math.Exp(-sdf*glowInvSigma) * trunSmoothstep(glowCutoff, 0.0, sdf)
				}
			}

			borderMask := trunSmoothstep(rBorderMax, rBorderFadeStart, r)
			intensity := core
			if glowVal > intensity {
				intensity = glowVal
			}
			intensity = trunClamp01(intensity * borderMask)

			if intensity > 0.02 {
				litPixels++
			}

			heat := trunClamp01(core * core * borderMask)
			emR := colLin[0] + (hotLin[0]-colLin[0])*heat
			emG := colLin[1] + (hotLin[1]-colLin[1])*heat
			emB := colLin[2] + (hotLin[2]-colLin[2])*heat

			var r8, g8, b8, a8 uint8
			if opts.Transparent {
				a8 = trunQuantizeU8(intensity)
				if a8 == 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					r8 = trunQuantizeU8(trunLinearToSRGB(emR))
					g8 = trunQuantizeU8(trunLinearToSRGB(emG))
					b8 = trunQuantizeU8(trunLinearToSRGB(emB))
				}
			} else {
				invI := 1.0 - intensity
				outR := bgLin[0]*invI + emR*intensity
				outG := bgLin[1]*invI + emG*intensity
				outB := bgLin[2]*invI + emB*intensity
				r8 = trunQuantizeU8(trunLinearToSRGB(outR))
				g8 = trunQuantizeU8(trunLinearToSRGB(outG))
				b8 = trunQuantizeU8(trunLinearToSRGB(outB))
				a8 = 255
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				ba := float64(a8) / 255.0
				if ba > borderMaxAlpha {
					borderMaxAlpha = ba
				}
			}
		}
	}

	report := TexRuneReport{
		Width:          w,
		Height:         h,
		Style:          string(style),
		Points:         points,
		GlyphsDrawn:    glyphsDrawn,
		LineCoverage:   float64(litPixels) / float64(w*h),
		BorderMaxAlpha: borderMaxAlpha,
	}
	return img, report, nil
}

// GenerateTexRuneFile generates a procedural rune decal texture and writes it atomically as PNG.
func GenerateTexRuneFile(outPath string, opts TexRuneOptions) (TexRuneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexRuneReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexRune(opts)
	if err != nil {
		return TexRuneReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexRuneReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexRuneReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// trunCanvas stores a signed distance field in pixel coordinates.
type trunCanvas struct {
	w, h int
	pad  float64
	sdf  []float32
}

func trunNewCanvas(w, h int, pad float64) *trunCanvas {
	sdf := make([]float32, w*h)
	for i := range sdf {
		sdf[i] = trunDistInf
	}
	return &trunCanvas{w: w, h: h, pad: pad, sdf: sdf}
}

func (c *trunCanvas) clampBounds(minX, minY, maxX, maxY float64) (x0, y0, x1, y1 int) {
	x0 = int(math.Floor(minX))
	y0 = int(math.Floor(minY))
	x1 = int(math.Ceil(maxX))
	y1 = int(math.Ceil(maxY))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	return x0, y0, x1, y1
}

// drawCircle strokes a full circle of radius r and stroke thickness lw.
func (c *trunCanvas) drawCircle(cx, cy, r, lw float64) {
	if r <= 0 || lw <= 0 {
		return
	}
	hw := lw * 0.5
	reach := hw + c.pad
	x0, y0, x1, y1 := c.clampBounds(cx-r-reach, cy-r-reach, cx+r+reach, cy+r+reach)
	rMin := r - reach
	if rMin < 0 {
		rMin = 0
	}
	rMinSq := rMin * rMin
	rMaxSq := (r + reach) * (r + reach)

	for y := y0; y <= y1; y++ {
		dy := (float64(y) + 0.5) - cy
		dySq := dy * dy
		row := y * c.w
		for x := x0; x <= x1; x++ {
			dx := (float64(x) + 0.5) - cx
			dSq := dx*dx + dySq
			if dSq < rMinSq || dSq > rMaxSq {
				continue
			}
			d := float32(math.Abs(math.Sqrt(dSq)-r) - hw)
			if d < c.sdf[row+x] {
				c.sdf[row+x] = d
			}
		}
	}
}

// drawArc strokes a circular arc starting at a0 with positive angular sweep.
func (c *trunCanvas) drawArc(cx, cy, r, a0, sweep, lw float64) {
	if r <= 0 || lw <= 0 || sweep <= 0 {
		return
	}
	if sweep >= 2.0*math.Pi-1e-6 {
		c.drawCircle(cx, cy, r, lw)
		return
	}
	hw := lw * 0.5
	reach := hw + c.pad
	x0, y0, x1, y1 := c.clampBounds(cx-r-reach, cy-r-reach, cx+r+reach, cy+r+reach)
	rMin := r - reach
	if rMin < 0 {
		rMin = 0
	}
	rMinSq := rMin * rMin
	rMaxSq := (r + reach) * (r + reach)

	e0x := cx + r*math.Cos(a0)
	e0y := cy + r*math.Sin(a0)
	e1x := cx + r*math.Cos(a0+sweep)
	e1y := cy + r*math.Sin(a0+sweep)

	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		dy := py - cy
		dySq := dy * dy
		row := y * c.w
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			dx := px - cx
			dSq := dx*dx + dySq
			if dSq < rMinSq || dSq > rMaxSq {
				continue
			}
			ang := math.Atan2(dy, dx)
			rel := trunWrap2Pi(ang - a0)
			var raw float64
			if rel <= sweep {
				raw = math.Abs(math.Sqrt(dSq) - r)
			} else {
				d0 := (px-e0x)*(px-e0x) + (py-e0y)*(py-e0y)
				d1 := (px-e1x)*(px-e1x) + (py-e1y)*(py-e1y)
				if d0 < d1 {
					raw = math.Sqrt(d0)
				} else {
					raw = math.Sqrt(d1)
				}
			}
			d := float32(raw - hw)
			if d < c.sdf[row+x] {
				c.sdf[row+x] = d
			}
		}
	}
}

// drawSegment strokes a line segment from (ax, ay) to (bx, by) with thickness lw.
func (c *trunCanvas) DrawSegment(ax, ay, bx, by, lw float64) {
	if lw <= 0 {
		return
	}
	hw := lw * 0.5
	reach := hw + c.pad
	minX, maxX := ax, bx
	if minX > maxX {
		minX, maxX = maxX, minX
	}
	minY, maxY := ay, by
	if minY > maxY {
		minY, maxY = maxY, minY
	}
	x0, y0, x1, y1 := c.clampBounds(minX-reach, minY-reach, maxX+reach, maxY+reach)

	vx, vy := bx-ax, by-ay
	lenSq := vx*vx + vy*vy
	invLenSq := 0.0
	if lenSq > 1e-12 {
		invLenSq = 1.0 / lenSq
	}

	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		wy := py - ay
		row := y * c.w
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			wx := px - ax
			t := 0.0
			if invLenSq > 0 {
				t = (wx*vx + wy*vy) * invLenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			dx := px - (ax + t*vx)
			dy := py - (ay + t*vy)
			d := float32(math.Sqrt(dx*dx+dy*dy) - hw)
			if d < c.sdf[row+x] {
				c.sdf[row+x] = d
			}
		}
	}
}

// drawDisc fills a solid circle of radius r.
func (c *trunCanvas) drawDisc(cx, cy, r float64) {
	if r <= 0 {
		return
	}
	reach := r + c.pad
	x0, y0, x1, y1 := c.clampBounds(cx-reach, cy-reach, cx+reach, cy+reach)
	for y := y0; y <= y1; y++ {
		dy := (float64(y) + 0.5) - cy
		dySq := dy * dy
		row := y * c.w
		for x := x0; x <= x1; x++ {
			dx := (float64(x) + 0.5) - cx
			d := float32(math.Sqrt(dx*dx+dySq) - r)
			if d < c.sdf[row+x] {
				c.sdf[row+x] = d
			}
		}
	}
}

// drawCrescent draws a crisp crescent moon oriented along angle facing.
func (c *trunCanvas) drawCrescent(cx, cy, r, facing float64) {
	if r <= 0 {
		return
	}
	ox := cx + r*0.42*math.Cos(facing)
	oy := cy + r*0.42*math.Sin(facing)
	rCut := r * 0.84
	reach := r + c.pad
	x0, y0, x1, y1 := c.clampBounds(cx-reach, cy-reach, cx+reach, cy+reach)
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		dy1 := py - cy
		dy2 := py - oy
		row := y * c.w
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			dx1 := px - cx
			dx2 := px - ox
			d1 := math.Sqrt(dx1*dx1+dy1*dy1) - r
			d2 := math.Sqrt(dx2*dx2+dy2*dy2) - rCut
			d := d1
			if -d2 > d {
				d = -d2
			}
			df := float32(d)
			if df < c.sdf[row+x] {
				c.sdf[row+x] = df
			}
		}
	}
}

// drawPolygon strokes a regular N-gon inscribed in radius r.
func (c *trunCanvas) drawPolygon(cx, cy, r float64, n int, phase, lw float64) {
	step := 2.0 * math.Pi / float64(n)
	for i := range n {
		a0 := phase + float64(i)*step
		a1 := phase + float64(i+1)*step
		c.DrawSegment(
			cx+r*math.Cos(a0), cy+r*math.Sin(a0),
			cx+r*math.Cos(a1), cy+r*math.Sin(a1),
			lw,
		)
	}
}

// drawStarPolygon strokes an inscribed N-pointed star polygon.
func (c *trunCanvas) drawStarPolygon(cx, cy, r float64, n int, phase, lw float64) {
	if n <= 4 {
		c.drawPolygon(cx, cy, r, n, phase, lw)
		c.drawPolygon(cx, cy, r, n, phase+math.Pi/float64(n), lw)
		return
	}
	k := trunStarStep(n)
	step := 2.0 * math.Pi / float64(n)
	for i := range n {
		a0 := phase + float64(i)*step
		a1 := phase + float64(i+k)*step
		c.DrawSegment(
			cx+r*math.Cos(a0), cy+r*math.Sin(a0),
			cx+r*math.Cos(a1), cy+r*math.Sin(a1),
			lw,
		)
	}
}

func trunStarStep(n int) int {
	switch n {
	case 5:
		return 2
	case 6:
		return 2
	case 7:
		return 3
	case 8:
		return 3
	case 9:
		return 4
	case 10:
		return 3
	case 11:
		return 4
	default:
		return 5
	}
}

// trunDrawArcane draws an ornate fantasy summoning circle.
func trunDrawArcane(c *trunCanvas, cx, cy, R float64, points int, lw float64, rng *trunRNG) int {
	// Double concentric outer rings and inner rune-band border.
	c.drawCircle(cx, cy, R, lw)
	c.drawCircle(cx, cy, R*0.935, lw*0.65)
	c.drawCircle(cx, cy, R*0.76, lw*0.85)
	c.drawCircle(cx, cy, R*0.715, lw*0.45)

	// Inscribed N-pointed star polygon + circumscribing polygon.
	phase := -math.Pi * 0.5
	c.drawStarPolygon(cx, cy, R*0.715, points, phase, lw*0.85)
	c.drawPolygon(cx, cy, R*0.715, points, phase, lw*0.55)

	// Inner core rings and miniature central star.
	c.drawCircle(cx, cy, R*0.30, lw*0.70)
	c.drawCircle(cx, cy, R*0.24, lw*0.45)
	c.drawStarPolygon(cx, cy, R*0.24, points, phase+math.Pi/float64(points), lw*0.50)
	c.drawDisc(cx, cy, math.Max(1.8, lw*0.85))

	// Satellite sigil circles at the N vertices of the inscribed star.
	satR := R * 0.072
	satOrbit := R * 0.715
	vStep := 2.0 * math.Pi / float64(points)
	for i := range points {
		a := phase + float64(i)*vStep
		sx := cx + satOrbit*math.Cos(a)
		sy := cy + satOrbit*math.Sin(a)
		c.drawCircle(sx, sy, satR, lw*0.60)
		c.drawDisc(sx, sy, math.Max(1.2, lw*0.50))
	}

	// Procedural Nordic/arcane rune-glyph ring band between R*0.76 and R*0.935.
	glyphCount := points * 3
	if glyphCount < 12 {
		glyphCount = 12
	}
	if glyphCount > 36 {
		glyphCount = 36
	}
	bandR := R * 0.848
	glyphH := R * 0.105
	glyphW := glyphH * 0.62
	glyphLW := math.Max(1.0, lw*0.55)
	gStep := 2.0 * math.Pi / float64(glyphCount)

	for i := range glyphCount {
		ang := phase + (float64(i)+0.5)*gStep
		gx := cx + bandR*math.Cos(ang)
		gy := cy + bandR*math.Sin(ang)
		trunDrawNordicGlyph(c, gx, gy, glyphW, glyphH, ang+math.Pi*0.5, glyphLW, rng)

		// Separator dot between glyphs.
		dotAng := phase + float64(i)*gStep
		dx := cx + bandR*math.Cos(dotAng)
		dy := cy + bandR*math.Sin(dotAng)
		c.drawDisc(dx, dy, math.Max(1.0, lw*0.38))
	}

	return glyphCount
}

// trunDrawEldritch draws jagged segmented outer arcs, crescent moons, and asymmetric rune wedges.
func trunDrawEldritch(c *trunCanvas, cx, cy, R float64, points int, lw float64, rng *trunRNG) int {
	// Chaotic segmented outer arcs with seed-driven gaps.
	arcSegs := points * 2
	arcStep := 2.0 * math.Pi / float64(arcSegs)
	for i := range arcSegs {
		a0 := float64(i)*arcStep + rng.floatRange(0.03, 0.14)*arcStep
		sweep := arcStep * rng.floatRange(0.52, 0.82)
		rJitter := R * rng.floatRange(0.95, 1.0)
		c.drawArc(cx, cy, rJitter, a0, sweep, lw*0.95)
		if rng.NextFloat() > 0.28 {
			c.drawArc(cx, cy, R*0.86, a0+0.05, sweep*0.80, lw*0.55)
		}
	}

	// Jagged tooth ring around R*0.80..R*0.92.
	teeth := points * 4
	tStep := 2.0 * math.Pi / float64(teeth)
	for i := range teeth {
		a0 := float64(i) * tStep
		a1 := a0 + tStep*0.5
		a2 := a0 + tStep
		rBase := R * 0.79
		rPeak := R * rng.floatRange(0.86, 0.93)
		c.DrawSegment(
			cx+rBase*math.Cos(a0), cy+rBase*math.Sin(a0),
			cx+rPeak*math.Cos(a1), cy+rPeak*math.Sin(a1),
			lw*0.50,
		)
		c.DrawSegment(
			cx+rPeak*math.Cos(a1), cy+rPeak*math.Sin(a1),
			cx+rBase*math.Cos(a2), cy+rBase*math.Sin(a2),
			lw*0.50,
		)
	}

	// Asymmetric fractured spokes and crescent moon motifs.
	wStep := 2.0 * math.Pi / float64(points)
	phase := -math.Pi * 0.5
	for i := range points {
		a := phase + float64(i)*wStep + rng.floatRange(-0.08, 0.08)*wStep
		aMid := a + rng.floatRange(-0.10, 0.10)
		rIn := R * 0.30
		rMid := R * 0.56
		rOut := R * 0.78
		c.DrawSegment(
			cx+rIn*math.Cos(a), cy+rIn*math.Sin(a),
			cx+rMid*math.Cos(aMid), cy+rMid*math.Sin(aMid),
			lw*0.65,
		)
		c.DrawSegment(
			cx+rMid*math.Cos(aMid), cy+rMid*math.Sin(aMid),
			cx+rOut*math.Cos(a), cy+rOut*math.Sin(a),
			lw*0.65,
		)

		// Crescent moon motif in each wedge.
		mAng := a + wStep*0.5
		mx := cx + R*0.56*math.Cos(mAng)
		my := cy + R*0.56*math.Sin(mAng)
		facing := mAng
		if i%2 == 1 {
			facing += math.Pi
		}
		c.drawCrescent(mx, my, R*0.075, facing)
	}

	// Central eldritch eye ring and vertical slit sigil.
	c.drawCircle(cx, cy, R*0.28, lw*0.80)
	c.drawArc(cx, cy-R*0.14, R*0.26, math.Pi*0.22, math.Pi*0.56, lw*0.65)
	c.drawArc(cx, cy+R*0.14, R*0.26, -math.Pi*0.78, math.Pi*0.56, lw*0.65)
	c.DrawSegment(cx, cy-R*0.11, cx, cy+R*0.11, lw*0.75)

	// Asymmetric rune glyphs in the wedge band.
	glyphCount := points * 2
	if glyphCount < 8 {
		glyphCount = 8
	}
	glyphH := R * 0.095
	glyphW := glyphH * 0.65
	glyphLW := math.Max(1.0, lw*0.55)
	gStep := 2.0 * math.Pi / float64(glyphCount)
	for i := range glyphCount {
		ang := phase + (float64(i)+0.35)*gStep + rng.floatRange(-0.08, 0.08)*gStep
		gx := cx + R*0.69*math.Cos(ang)
		gy := cy + R*0.69*math.Sin(ang)
		trunDrawNordicGlyph(c, gx, gy, glyphW, glyphH, ang+math.Pi*0.5+rng.floatRange(-0.15, 0.15), glyphLW, rng)
	}

	return glyphCount
}

// trunDrawHolo draws a clean sci-fi tactical AoE ring with dashed brackets, degree ticks, and power bars.
func trunDrawHolo(c *trunCanvas, cx, cy, R float64, points int, lw float64, rng *trunRNG) int {
	phase := -math.Pi * 0.5
	bStep := 2.0 * math.Pi / float64(points)

	// Dashed outer tactical brackets with inward end-caps.
	for i := range points {
		a0 := phase + float64(i)*bStep + bStep*0.10
		sweep := bStep * 0.80
		a1 := a0 + sweep
		c.drawArc(cx, cy, R, a0, sweep, lw)

		capIn := R * 0.925
		c.DrawSegment(cx+R*math.Cos(a0), cy+R*math.Sin(a0), cx+capIn*math.Cos(a0), cy+capIn*math.Sin(a0), lw*0.80)
		c.DrawSegment(cx+R*math.Cos(a1), cy+R*math.Sin(a1), cx+capIn*math.Cos(a1), cy+capIn*math.Sin(a1), lw*0.80)
	}

	// Degree tick marks around R*0.86..R*0.92.
	tickCount := points * 6
	if tickCount < 24 {
		tickCount = 24
	}
	if tickCount > 72 {
		tickCount = 72
	}
	tStep := 2.0 * math.Pi / float64(tickCount)
	for i := range tickCount {
		ang := phase + float64(i)*tStep
		rIn := R * 0.885
		tlw := lw * 0.42
		if i%6 == 0 {
			rIn = R * 0.845
			tlw = lw * 0.65
		}
		rOut := R * 0.925
		c.DrawSegment(
			cx+rIn*math.Cos(ang), cy+rIn*math.Sin(ang),
			cx+rOut*math.Cos(ang), cy+rOut*math.Sin(ang),
			tlw,
		)
	}

	// Segmented power bars between R*0.73 and R*0.81.
	barCount := points * 3
	barStep := 2.0 * math.Pi / float64(barCount)
	for i := range barCount {
		if rng.NextFloat() < 0.22 {
			continue
		}
		a0 := phase + float64(i)*barStep + barStep*0.14
		sweep := barStep * 0.72
		barLW := lw * (1.1 + 0.7*rng.NextFloat())
		c.drawArc(cx, cy, R*0.77, a0, sweep, barLW)
	}

	// Clean tactical reticle ring, inscribed N-gon, and rangefinder crosshairs.
	c.drawCircle(cx, cy, R*0.64, lw*0.55)
	c.drawPolygon(cx, cy, R*0.56, points, phase, lw*0.70)
	c.drawCircle(cx, cy, R*0.20, lw*0.65)
	c.drawDisc(cx, cy, math.Max(1.5, lw*0.60))

	for i := range points {
		ang := phase + float64(i)*bStep
		c.DrawSegment(
			cx+R*0.24*math.Cos(ang), cy+R*0.24*math.Sin(ang),
			cx+R*0.36*math.Cos(ang), cy+R*0.36*math.Sin(ang),
			lw*0.55,
		)
	}

	// Sci-fi tech chevron/bar glyphs around R*0.44.
	glyphCount := points * 2
	if glyphCount < 8 {
		glyphCount = 8
	}
	glyphH := R * 0.075
	glyphW := glyphH * 0.70
	glyphLW := math.Max(1.0, lw*0.50)
	gStep := 2.0 * math.Pi / float64(glyphCount)
	for i := range glyphCount {
		ang := phase + (float64(i)+0.5)*gStep
		gx := cx + R*0.44*math.Cos(ang)
		gy := cy + R*0.44*math.Sin(ang)
		trunDrawHoloGlyph(c, gx, gy, glyphW, glyphH, ang+math.Pi*0.5, glyphLW, rng)
	}

	return glyphCount
}

// trunDrawAlchemy draws sacred geometry nested triangles, inscribed hexagram, and cardinal planetary orbs.
func trunDrawAlchemy(c *trunCanvas, cx, cy, R float64, points int, lw float64, rng *trunRNG) int {
	phase := -math.Pi * 0.5

	// Outer framing circles.
	c.drawCircle(cx, cy, R, lw)
	c.drawCircle(cx, cy, R*0.86, lw*0.80)
	c.drawCircle(cx, cy, R*0.48, lw*0.60)
	c.drawCircle(cx, cy, R*0.22, lw*0.55)

	// Classic inscribed hexagram (two counter-oriented equilateral triangles).
	c.drawPolygon(cx, cy, R*0.84, 3, phase, lw*0.85)
	c.drawPolygon(cx, cy, R*0.84, 3, phase+math.Pi, lw*0.85)

	// Nested sacred geometry polygon governed by -points.
	c.drawPolygon(cx, cy, R*0.56, points, phase, lw*0.65)
	c.drawPolygon(cx, cy, R*0.42, 3, phase+math.Pi/float64(points), lw*0.55)

	// Cardinal planetary orbs (N, E, S, W) with alchemical emblems.
	orbR := R * 0.078
	orbOrbit := R * 0.86
	for i := range 4 {
		ang := phase + float64(i)*(math.Pi*0.5)
		ox := cx + orbOrbit*math.Cos(ang)
		oy := cy + orbOrbit*math.Sin(ang)
		c.drawCircle(ox, oy, orbR, lw*0.75)
		switch i {
		case 0: // Sun: central dot
			c.drawDisc(ox, oy, orbR*0.32)
		case 1: // Moon: crescent
			c.drawCrescent(ox, oy, orbR*0.52, ang)
		case 2: // Fire/Earth: inscribed triangle
			c.drawPolygon(ox, oy, orbR*0.58, 3, -math.Pi*0.5, lw*0.45)
		case 3: // Cross emblem
			c.DrawSegment(ox-orbR*0.45, oy, ox+orbR*0.45, oy, lw*0.45)
			c.DrawSegment(ox, oy-orbR*0.45, ox, oy+orbR*0.45, lw*0.45)
		}
	}

	// Small vertex orbs at the points-order sacred polygon vertices.
	vStep := 2.0 * math.Pi / float64(points)
	for i := range points {
		ang := phase + float64(i)*vStep
		vx := cx + R*0.56*math.Cos(ang)
		vy := cy + R*0.56*math.Sin(ang)
		c.drawDisc(vx, vy, math.Max(1.6, lw*0.65))
	}
	c.drawDisc(cx, cy, math.Max(1.8, lw*0.75))

	// Alchemical glyph band between R*0.86 and R*1.0, skipping the 4 cardinal orb zones.
	glyphCount := points * 2
	if glyphCount < 8 {
		glyphCount = 8
	}
	glyphH := R * 0.085
	glyphW := glyphH * 0.65
	glyphLW := math.Max(1.0, lw*0.50)
	gStep := 2.0 * math.Pi / float64(glyphCount)
	drawn := 0
	for i := range glyphCount {
		ang := phase + (float64(i)+0.5)*gStep
		// Avoid overlapping the 4 cardinal planetary orbs.
		nearCardinal := false
		for k := range 4 {
			cAng := phase + float64(k)*(math.Pi*0.5)
			diff := math.Abs(trunWrapSignedPi(ang - cAng))
			if diff < 0.14 {
				nearCardinal = true
				break
			}
		}
		if nearCardinal {
			continue
		}
		gx := cx + R*0.93*math.Cos(ang)
		gy := cy + R*0.93*math.Sin(ang)
		trunDrawNordicGlyph(c, gx, gy, glyphW, glyphH, ang+math.Pi*0.5, glyphLW, rng)
		drawn++
	}

	return drawn
}

// trunDrawNordicGlyph draws a deterministic Elder-Futhark-inspired multi-stroke rune glyph
// centered at (cx, cy) with width gw, height gh, rotated by rot radians.
func trunDrawNordicGlyph(c *trunCanvas, cx, cy, gw, gh, rot, lw float64, rng *trunRNG) {
	cosR, sinR := math.Cos(rot), math.Sin(rot)
	xf := func(lx, ly float64) (float64, float64) {
		sx := lx * gw * 0.5
		sy := ly * gh * 0.5
		return cx + sx*cosR - sy*sinR, cy + sx*sinR + sy*cosR
	}
	seg := func(x0, y0, x1, y1 float64) {
		ax, ay := xf(x0, y0)
		bx, by := xf(x1, y1)
		c.DrawSegment(ax, ay, bx, by, lw)
	}

	variant := rng.nextInt(10)
	switch variant {
	case 0: // Ansuz-like stem + two downward right branches
		seg(-0.3, -1.0, -0.3, 1.0)
		seg(-0.3, -0.8, 0.8, -0.2)
		seg(-0.3, -0.1, 0.8, 0.5)
	case 1: // Fehu-like stem + two upward right branches
		seg(-0.3, -1.0, -0.3, 1.0)
		seg(-0.3, -0.2, 0.8, -0.9)
		seg(-0.3, 0.4, 0.7, -0.2)
	case 2: // Algiz-like trident
		seg(0.0, -1.0, 0.0, 1.0)
		seg(0.0, -0.1, -0.8, -0.9)
		seg(0.0, -0.1, 0.8, -0.9)
	case 3: // Othala-like diamond with legs
		seg(0.0, -1.0, 0.7, -0.2)
		seg(0.7, -0.2, -0.6, 1.0)
		seg(0.0, -1.0, -0.7, -0.2)
		seg(-0.7, -0.2, 0.6, 1.0)
	case 4: // Raido-like flag + leg
		seg(-0.4, -1.0, -0.4, 1.0)
		seg(-0.4, -1.0, 0.6, -0.4)
		seg(0.6, -0.4, -0.4, 0.1)
		seg(-0.4, 0.1, 0.7, 1.0)
	case 5: // Sowilo-like lightning bolt
		seg(-0.6, -1.0, 0.6, -0.1)
		seg(0.6, -0.1, -0.6, 0.1)
		seg(-0.6, 0.1, 0.6, 1.0)
	case 6: // Tiwaz-like spear arrow
		seg(0.0, -1.0, 0.0, 1.0)
		seg(0.0, -1.0, -0.75, -0.25)
		seg(0.0, -1.0, 0.75, -0.25)
	case 7: // Dagaz-like hourglass
		seg(-0.7, -0.9, -0.7, 0.9)
		seg(0.7, -0.9, 0.7, 0.9)
		seg(-0.7, -0.9, 0.7, 0.9)
		seg(-0.7, 0.9, 0.7, -0.9)
	case 8: // Eihwaz-like yew hook
		seg(0.0, -1.0, 0.0, 1.0)
		seg(0.0, -1.0, 0.75, -0.4)
		seg(0.0, 1.0, -0.75, 0.4)
	default: // Gebo/Ingwaz crossed sigil
		seg(-0.7, -0.9, 0.7, 0.9)
		seg(0.7, -0.9, -0.7, 0.9)
		if rng.nextInt(2) == 0 {
			seg(0.0, -1.0, 0.0, 1.0)
		}
	}
}

// trunDrawHoloGlyph draws a clean geometric sci-fi HUD marker glyph.
func trunDrawHoloGlyph(c *trunCanvas, cx, cy, gw, gh, rot, lw float64, rng *trunRNG) {
	cosR, sinR := math.Cos(rot), math.Sin(rot)
	xf := func(lx, ly float64) (float64, float64) {
		sx := lx * gw * 0.5
		sy := ly * gh * 0.5
		return cx + sx*cosR - sy*sinR, cy + sx*sinR + sy*cosR
	}
	seg := func(x0, y0, x1, y1 float64) {
		ax, ay := xf(x0, y0)
		bx, by := xf(x1, y1)
		c.DrawSegment(ax, ay, bx, by, lw)
	}

	switch rng.nextInt(4) {
	case 0: // Double chevron
		seg(-0.8, 0.3, 0.0, -0.6)
		seg(0.0, -0.6, 0.8, 0.3)
		seg(-0.5, 0.8, 0.0, 0.1)
		seg(0.0, 0.1, 0.5, 0.8)
	case 1: // Bracketed bar
		seg(-0.8, -0.7, -0.8, 0.7)
		seg(0.8, -0.7, 0.8, 0.7)
		seg(-0.4, 0.0, 0.4, 0.0)
	case 2: // Digital diamond
		seg(0.0, -0.8, 0.7, 0.0)
		seg(0.7, 0.0, 0.0, 0.8)
		seg(0.0, 0.8, -0.7, 0.0)
		seg(-0.7, 0.0, 0.0, -0.8)
	default: // Stacked data bars
		seg(-0.8, -0.6, 0.8, -0.6)
		seg(-0.5, 0.0, 0.8, 0.0)
		seg(-0.8, 0.6, 0.4, 0.6)
	}
}

// trunRNG is a deterministic splitmix64 PRNG.
type trunRNG struct {
	state uint64
}

func trunNewRNG(seed int64) *trunRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &trunRNG{state: s}
}

func (r *trunRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *trunRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *trunRNG) floatRange(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextFloat()
}

func (r *trunRNG) nextInt(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextUint64() % uint64(n))
}

func trunWrap2Pi(a float64) float64 {
	const twoPi = 2.0 * math.Pi
	a = math.Mod(a, twoPi)
	if a < 0 {
		a += twoPi
	}
	return a
}

func trunWrapSignedPi(a float64) float64 {
	a = trunWrap2Pi(a + math.Pi)
	return a - math.Pi
}

// trunParseHexRGB parses #RGB, #RRGGBB, or #RRGGBBAA into normalized [0, 1] sRGB channels.
func trunParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
		// already RRGGBB
	case 8:
		raw = raw[:6]
	default:
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func trunSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trunClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trunSRGBToLinear(c float64) float64 {
	c = trunClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func trunLinearToSRGB(c float64) float64 {
	c = trunClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func trunClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trunQuantizeU8(v float64) uint8 {
	return uint8(math.Round(trunClamp01(v) * 255.0))
}
