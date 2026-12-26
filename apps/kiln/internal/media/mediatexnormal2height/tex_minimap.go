package mediatexnormal2height

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	tmmpDefaultStyle       = "topo"
	tmmpDefaultWaterLevel  = 0.25
	tmmpDefaultContours    = 10
	tmmpMaxContours        = 64
	tmmpDefaultHillshade   = 0.55
	tmmpDefaultHeightScale = 16.0
	tmmpDefaultSunAzimuth  = 315.0
	tmmpDefaultGridLines   = 0
	tmmpMaxGridLines       = 32
	tmmpSunAltitudeDeg     = 45.0
)

// TexMinimapOptions configures TexMinimap and TexMinimapFile.
type TexMinimapOptions struct {
	Style       string
	WaterLevel  float64
	Contours    int
	Hillshade   float64
	HeightScale float64
	SunAzimuth  float64
	GridLines   int
}

// DefaultTexMinimapOptions returns the default 2D game minimap rendering options.
func DefaultTexMinimapOptions() TexMinimapOptions {
	return TexMinimapOptions{
		Style:       tmmpDefaultStyle,
		WaterLevel:  tmmpDefaultWaterLevel,
		Contours:    tmmpDefaultContours,
		Hillshade:   tmmpDefaultHillshade,
		HeightScale: tmmpDefaultHeightScale,
		SunAzimuth:  tmmpDefaultSunAzimuth,
		GridLines:   tmmpDefaultGridLines,
	}
}

// TexMinimapReport summarizes a rendered 2D game minimap / topographic contour map.
type TexMinimapReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	WaterLevel    float64 `json:"waterLevel"`
	Contours      int     `json:"contours"`
	LandFraction  float64 `json:"landFraction"`
	WaterFraction float64 `json:"waterFraction"`
	MeanLuma      float64 `json:"meanLuma"`
}

type tmmpRGB struct {
	r, g, b float64
}

type tmmpStop struct {
	t float64
	c tmmpRGB
}

type tmmpResolved struct {
	style       string
	waterLevel  float64
	contours    int
	hillshade   float64
	heightScale float64
	sunAzimuth  float64
	gridLines   int
}

// TexMinimap converts a grayscale terrain heightmap into a stylized top-down 2D
// game minimap or topographic contour map with directional hillshading, crisp
// elevation contours, shoreline borders, and an optional tactical grid overlay.
func TexMinimap(heightImg image.Image, opts TexMinimapOptions) (*image.NRGBA, TexMinimapReport, error) {
	if heightImg == nil {
		return nil, TexMinimapReport{}, fmt.Errorf("media: input heightmap image is nil")
	}
	bounds := heightImg.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, TexMinimapReport{}, fmt.Errorf("media: input heightmap image is empty")
	}

	cfg, err := tmmpResolveOptions(opts)
	if err != nil {
		return nil, TexMinimapReport{}, err
	}

	heights := tmmpExtractHeights(heightImg)
	n := w * h
	isLand := make([]bool, n)
	landCount := 0
	for i, hv := range heights {
		if hv >= cfg.waterLevel {
			isLand[i] = true
			landCount++
		}
	}

	// Precompute land elevation contour bands and underwater depth bands.
	var landBand []int
	var waterBand []int
	waterContours := 0
	if cfg.contours > 0 {
		landBand = make([]int, n)
		landRange := 1.0 - cfg.waterLevel
		for i, hv := range heights {
			if !isLand[i] {
				landBand[i] = -1
				continue
			}
			elev := 0.0
			if landRange > 1e-9 {
				elev = tmmpClamp01((hv - cfg.waterLevel) / landRange)
			}
			b := int(math.Floor(elev * float64(cfg.contours)))
			if b >= cfg.contours {
				b = cfg.contours - 1
			}
			landBand[i] = b
		}
		if cfg.waterLevel > 1e-9 && (cfg.style == "topo" || cfg.style == "tactical") {
			waterContours = max(1, cfg.contours/3)
			waterBand = make([]int, n)
			for i, hv := range heights {
				if isLand[i] {
					waterBand[i] = -1
					continue
				}
				d := tmmpClamp01(hv / cfg.waterLevel)
				b := int(math.Floor(d * float64(waterContours)))
				if b >= waterContours {
					b = waterContours - 1
				}
				waterBand[i] = b
			}
		}
	}

	// Precompute directional sun vector in image coordinates (+x = East, +y = South).
	azRad := cfg.sunAzimuth * math.Pi / 180.0
	altRad := tmmpSunAltitudeDeg * math.Pi / 180.0
	cosAlt := math.Cos(altRad)
	sinAlt := math.Sin(altRad)
	sunX := cosAlt * math.Sin(azRad)
	sunY := -cosAlt * math.Cos(azRad)
	sunZ := sinAlt

	// Precompute optional tactical grid line masks.
	var gridX, gridY []bool
	if cfg.gridLines > 0 {
		gridX = tmmpGridMask(w, cfg.gridLines)
		gridY = tmmpGridMask(h, cfg.gridLines)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sumLuma := 0.0

	for y := range h {
		rowOff := y * w
		pixRow := y * out.Stride
		for x := range w {
			idx := rowOff + x
			hv := heights[idx]
			land := isLand[idx]

			gx, gy := tmmpSobel(heights, w, h, x, y)
			sx := gx * cfg.heightScale
			sy := gy * cfg.heightScale
			invLen := 1.0 / math.Sqrt(sx*sx+sy*sy+1.0)
			nx := -sx * invLen
			ny := -sy * invLen
			nz := invLen
			slopeNorm := math.Sqrt(tmmpClamp01(1.0 - nz*nz))

			ndotl := tmmpClamp01(nx*sunX + ny*sunY + nz*sunZ)
			shade := tmmpHillshadeFactor(ndotl, sinAlt, cfg.hillshade, cfg.style)

			var col tmmpRGB
			if !land {
				wt := 0.0
				if cfg.waterLevel > 1e-9 {
					wt = tmmpClamp01(hv / cfg.waterLevel)
				}
				col = tmmpWaterColor(cfg.style, wt, x, y, isLand, w, h)
				if waterBand != nil && tmmpIsContourEdge(waterBand, w, h, x, y, waterBand[idx]) {
					col = tmmpApplyWaterContour(cfg.style, col)
				}
			} else {
				elev := 0.0
				if landRange := 1.0 - cfg.waterLevel; landRange > 1e-9 {
					elev = tmmpClamp01((hv - cfg.waterLevel) / landRange)
				}
				col = tmmpLandColor(cfg.style, elev, slopeNorm, x, y)
				col = tmmpScaleRGB(col, shade)

				if landBand != nil {
					b := landBand[idx]
					if tmmpIsContourEdge(landBand, w, h, x, y, b) {
						major := b > 0 && b%5 == 0
						col = tmmpApplyLandContour(cfg.style, col, major)
					}
				}
				if tmmpIsCoastline(isLand, w, h, x, y) {
					col = tmmpApplyCoastline(cfg.style, col)
				}
			}

			if cfg.gridLines > 0 && (gridX[x] || gridY[y]) {
				col = tmmpApplyGrid(cfg.style, col)
			}

			r8 := tmmpToByte(col.r)
			g8 := tmmpToByte(col.g)
			b8 := tmmpToByte(col.b)
			po := pixRow + x*4
			out.Pix[po+0] = r8
			out.Pix[po+1] = g8
			out.Pix[po+2] = b8
			out.Pix[po+3] = 255

			sumLuma += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	invN := 1.0 / float64(n)
	landFrac := tmmpRound6(float64(landCount) * invN)
	waterFrac := tmmpRound6(1.0 - landFrac)
	if landCount == 0 {
		landFrac = 0
		waterFrac = 1
	} else if landCount == n {
		landFrac = 1
		waterFrac = 0
	}

	report := TexMinimapReport{
		Width:         w,
		Height:        h,
		Style:         cfg.style,
		WaterLevel:    cfg.waterLevel,
		Contours:      cfg.contours,
		LandFraction:  landFrac,
		WaterFraction: waterFrac,
		MeanLuma:      tmmpRound6(sumLuma * invN),
	}
	return out, report, nil
}

// TexMinimapFile reads a heightmap image from inPath, renders a stylized 2D
// minimap with TexMinimap, and writes an 8-bit opaque RGBA PNG to outPath.
func TexMinimapFile(inPath, outPath string, opts TexMinimapOptions) (TexMinimapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexMinimapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexMinimapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tmmpResolveOptions(opts); err != nil {
		return TexMinimapReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexMinimapReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexMinimapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexMinimapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexMinimap(src, opts)
	if err != nil {
		return TexMinimapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexMinimapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexMinimapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tmmpResolveOptions(opts TexMinimapOptions) (tmmpResolved, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = tmmpDefaultStyle
	}
	switch style {
	case "topo", "parchment", "tactical", "satellite":
	default:
		return tmmpResolved{}, fmt.Errorf("media: unknown minimap style %q (want topo, parchment, tactical or satellite)", opts.Style)
	}

	if math.IsNaN(opts.WaterLevel) || math.IsInf(opts.WaterLevel, 0) || opts.WaterLevel < 0 || opts.WaterLevel > 1 {
		return tmmpResolved{}, fmt.Errorf("media: waterLevel must be in [0, 1], got %v", opts.WaterLevel)
	}
	if opts.Contours < 0 || opts.Contours > tmmpMaxContours {
		return tmmpResolved{}, fmt.Errorf("media: contours must be in [0, %d], got %d", tmmpMaxContours, opts.Contours)
	}
	if math.IsNaN(opts.Hillshade) || math.IsInf(opts.Hillshade, 0) || opts.Hillshade < 0 || opts.Hillshade > 1 {
		return tmmpResolved{}, fmt.Errorf("media: hillshade must be in [0, 1], got %v", opts.Hillshade)
	}
	if math.IsNaN(opts.HeightScale) || math.IsInf(opts.HeightScale, 0) || opts.HeightScale <= 0 {
		return tmmpResolved{}, fmt.Errorf("media: heightScale must be > 0, got %v", opts.HeightScale)
	}
	if math.IsNaN(opts.SunAzimuth) || math.IsInf(opts.SunAzimuth, 0) {
		return tmmpResolved{}, fmt.Errorf("media: sunAzimuth must be finite, got %v", opts.SunAzimuth)
	}
	if opts.GridLines < 0 || opts.GridLines > tmmpMaxGridLines {
		return tmmpResolved{}, fmt.Errorf("media: gridLines must be in [0, %d], got %d", tmmpMaxGridLines, opts.GridLines)
	}

	return tmmpResolved{
		style:       style,
		waterLevel:  opts.WaterLevel,
		contours:    opts.Contours,
		hillshade:   opts.Hillshade,
		heightScale: opts.HeightScale,
		sunAzimuth:  opts.SunAzimuth,
		gridLines:   opts.GridLines,
	}, nil
}

func tmmpExtractHeights(img image.Image) []float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]float64, w*h)

	switch src := img.(type) {
	case *image.Gray16:
		for y := range h {
			row := y * w
			for x := range w {
				out[row+x] = float64(src.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 65535.0
			}
		}
	case *image.Gray:
		for y := range h {
			row := y * w
			for x := range w {
				out[row+x] = float64(src.GrayAt(b.Min.X+x, b.Min.Y+y).Y) / 255.0
			}
		}
	case *image.NRGBA:
		for y := range h {
			row := y * w
			sRow := (b.Min.Y+y-src.Rect.Min.Y)*src.Stride + (b.Min.X-src.Rect.Min.X)*4
			for x := range w {
				po := sRow + x*4
				r8, g8, b8 := src.Pix[po+0], src.Pix[po+1], src.Pix[po+2]
				if r8 == g8 && g8 == b8 {
					out[row+x] = float64(r8) / 255.0
					continue
				}
				r := float64(r8) / 255.0
				g := float64(g8) / 255.0
				bl := float64(b8) / 255.0
				out[row+x] = tmmpClamp01(0.2126*r + 0.7152*g + 0.0722*bl)
			}
		}
	default:
		for y := range h {
			row := y * w
			for x := range w {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				if r == g && g == bl {
					out[row+x] = float64(r) / 65535.0
					continue
				}
				out[row+x] = tmmpClamp01((0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535.0)
			}
		}
	}
	return out
}

func tmmpSampleClamped(heights []float64, w, h, x, y int) float64 {
	if x < 0 {
		x = 0
	} else if x >= w {
		x = w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= h {
		y = h - 1
	}
	return heights[y*w+x]
}

func tmmpSobel(heights []float64, w, h, x, y int) (float64, float64) {
	tl := tmmpSampleClamped(heights, w, h, x-1, y-1)
	tc := tmmpSampleClamped(heights, w, h, x, y-1)
	tr := tmmpSampleClamped(heights, w, h, x+1, y-1)
	ml := tmmpSampleClamped(heights, w, h, x-1, y)
	mr := tmmpSampleClamped(heights, w, h, x+1, y)
	bl := tmmpSampleClamped(heights, w, h, x-1, y+1)
	bc := tmmpSampleClamped(heights, w, h, x, y+1)
	br := tmmpSampleClamped(heights, w, h, x+1, y+1)

	gx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.125
	gy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.125
	return gx, gy
}

func tmmpHillshadeFactor(ndotl, flatDot, strength float64, style string) float64 {
	if strength <= 0 {
		return 1.0
	}
	styleGain := 1.0
	switch style {
	case "parchment":
		styleGain = 0.55
	case "tactical":
		styleGain = 0.75
	case "satellite":
		styleGain = 1.15
	}
	delta := (ndotl - flatDot) / flatDot
	scale := 0.65
	if delta > 0 {
		scale = 0.78
	}
	f := 1.0 + strength*styleGain*delta*scale
	if f < 0.25 {
		return 0.25
	}
	if f > 1.45 {
		return 1.45
	}
	return f
}

func tmmpIsCoastline(isLand []bool, w, h, x, y int) bool {
	if x > 0 && !isLand[y*w+(x-1)] {
		return true
	}
	if x+1 < w && !isLand[y*w+(x+1)] {
		return true
	}
	if y > 0 && !isLand[(y-1)*w+x] {
		return true
	}
	if y+1 < h && !isLand[(y+1)*w+x] {
		return true
	}
	return false
}

func tmmpNearLandDist(isLand []bool, w, h, x, y, maxDist int) int {
	best := maxDist + 1
	y0 := max(0, y-maxDist)
	y1 := min(h-1, y+maxDist)
	x0 := max(0, x-maxDist)
	x1 := min(w-1, x+maxDist)
	for ny := y0; ny <= y1; ny++ {
		dy := ny - y
		if dy < 0 {
			dy = -dy
		}
		row := ny * w
		for nx := x0; nx <= x1; nx++ {
			if !isLand[row+nx] {
				continue
			}
			dx := nx - x
			if dx < 0 {
				dx = -dx
			}
			d := dx + dy
			if d < best {
				best = d
			}
		}
	}
	return best
}

func tmmpIsContourEdge(bands []int, w, h, x, y, b int) bool {
	if b <= 0 {
		return false
	}
	if x > 0 {
		nb := bands[y*w+(x-1)]
		if nb >= 0 && nb < b {
			return true
		}
	}
	if x+1 < w {
		nb := bands[y*w+(x+1)]
		if nb >= 0 && nb < b {
			return true
		}
	}
	if y > 0 {
		nb := bands[(y-1)*w+x]
		if nb >= 0 && nb < b {
			return true
		}
	}
	if y+1 < h {
		nb := bands[(y+1)*w+x]
		if nb >= 0 && nb < b {
			return true
		}
	}
	return false
}

func tmmpGridMask(size, divisions int) []bool {
	mask := make([]bool, size)
	if divisions <= 0 || size <= 0 {
		return mask
	}
	if divisions == 1 {
		mask[0] = true
		mask[size-1] = true
		return mask
	}
	for i := 1; i < divisions; i++ {
		pos := int(math.Round(float64(i) * float64(size) / float64(divisions)))
		if pos >= 0 && pos < size {
			mask[pos] = true
		}
	}
	return mask
}

var (
	tmmpTopoWater = []tmmpStop{
		{0.00, tmmpHex(0x0c, 0x2c, 0x52)},
		{0.55, tmmpHex(0x17, 0x53, 0x82)},
		{0.88, tmmpHex(0x2b, 0x8c, 0x9c)},
		{1.00, tmmpHex(0x5c, 0xb8, 0xb8)},
	}
	tmmpTopoLand = []tmmpStop{
		{0.00, tmmpHex(0xe6, 0xd2, 0x9c)},
		{0.08, tmmpHex(0x7e, 0xb8, 0x65)},
		{0.28, tmmpHex(0x4c, 0x96, 0x48)},
		{0.52, tmmpHex(0xc4, 0xa8, 0x5a)},
		{0.74, tmmpHex(0x8c, 0x62, 0x44)},
		{0.90, tmmpHex(0x8a, 0x86, 0x82)},
		{1.00, tmmpHex(0xf5, 0xf7, 0xfa)},
	}
	tmmpParchmentWater = []tmmpStop{
		{0.00, tmmpHex(0xc6, 0xba, 0x9c)},
		{0.75, tmmpHex(0xd2, 0xc7, 0xab)},
		{1.00, tmmpHex(0xdc, 0xd1, 0xb6)},
	}
	tmmpParchmentLand = []tmmpStop{
		{0.00, tmmpHex(0xe8, 0xd9, 0xb8)},
		{0.45, tmmpHex(0xe1, 0xce, 0xa6)},
		{0.82, tmmpHex(0xce, 0xb6, 0x8a)},
		{1.00, tmmpHex(0xf0, 0xe5, 0xcd)},
	}
	tmmpTacticalWater = []tmmpStop{
		{0.00, tmmpHex(0x08, 0x10, 0x14)},
		{0.65, tmmpHex(0x0b, 0x15, 0x1a)},
		{1.00, tmmpHex(0x11, 0x24, 0x2c)},
	}
	tmmpTacticalLand = []tmmpStop{
		{0.00, tmmpHex(0x15, 0x2c, 0x35)},
		{0.35, tmmpHex(0x18, 0x34, 0x3e)},
		{0.72, tmmpHex(0x21, 0x48, 0x54)},
		{1.00, tmmpHex(0x2e, 0x62, 0x70)},
	}
	tmmpSatelliteWater = []tmmpStop{
		{0.00, tmmpHex(0x08, 0x1b, 0x38)},
		{0.65, tmmpHex(0x11, 0x34, 0x5c)},
		{0.92, tmmpHex(0x1e, 0x54, 0x6e)},
		{1.00, tmmpHex(0x38, 0x72, 0x7c)},
	}
	tmmpSatelliteLand = []tmmpStop{
		{0.00, tmmpHex(0xb8, 0xaa, 0x86)},
		{0.08, tmmpHex(0x56, 0x6b, 0x3a)},
		{0.38, tmmpHex(0x35, 0x4f, 0x2a)},
		{0.68, tmmpHex(0x6b, 0x64, 0x4c)},
		{0.86, tmmpHex(0x7a, 0x76, 0x72)},
		{1.00, tmmpHex(0xed, 0xf0, 0xf5)},
	}
)

func tmmpWaterColor(style string, wt float64, x, y int, isLand []bool, w, h int) tmmpRGB {
	switch style {
	case "parchment":
		c := tmmpSampleRamp(tmmpParchmentWater, wt)
		c = tmmpAddPaperGrain(c, x, y, 0.025)
		dist := tmmpNearLandDist(isLand, w, h, x, y, 4)
		if dist <= 4 && (x+y)%2 == 0 {
			alpha := 0.35 * (1.0 - float64(dist-1)/4.0)
			c = tmmpLerpRGB(c, tmmpHex(0x4a, 0x35, 0x20), alpha)
		}
		return c
	case "tactical":
		return tmmpSampleRamp(tmmpTacticalWater, wt)
	case "satellite":
		return tmmpSampleRamp(tmmpSatelliteWater, wt)
	default:
		return tmmpSampleRamp(tmmpTopoWater, wt)
	}
}

func tmmpLandColor(style string, elev, slopeNorm float64, x, y int) tmmpRGB {
	switch style {
	case "parchment":
		c := tmmpSampleRamp(tmmpParchmentLand, elev)
		return tmmpAddPaperGrain(c, x, y, 0.03)
	case "tactical":
		return tmmpSampleRamp(tmmpTacticalLand, elev)
	case "satellite":
		c := tmmpSampleRamp(tmmpSatelliteLand, elev)
		// Blend steep slopes toward exposed alpine rock (except pure snow peaks).
		rockAmt := tmmpSmoothstep(0.25, 0.65, slopeNorm) * (1.0 - tmmpSmoothstep(0.86, 0.98, elev))
		if rockAmt > 0 {
			c = tmmpLerpRGB(c, tmmpHex(0x5c, 0x58, 0x54), rockAmt*0.75)
		}
		return c
	default:
		return tmmpSampleRamp(tmmpTopoLand, elev)
	}
}

func tmmpApplyLandContour(style string, c tmmpRGB, major bool) tmmpRGB {
	switch style {
	case "parchment":
		alpha := 0.42
		if major {
			alpha = 0.68
		}
		return tmmpLerpRGB(c, tmmpHex(0x4a, 0x35, 0x20), alpha)
	case "tactical":
		alpha := 0.55
		if major {
			alpha = 0.85
		}
		return tmmpLerpRGB(c, tmmpHex(0x33, 0xdd, 0xaa), alpha)
	case "satellite":
		alpha := 0.22
		if major {
			alpha = 0.38
		}
		return tmmpLerpRGB(c, tmmpHex(0x1c, 0x20, 0x1c), alpha)
	default:
		alpha := 0.45
		if major {
			alpha = 0.70
		}
		return tmmpLerpRGB(c, tmmpHex(0x24, 0x1c, 0x14), alpha)
	}
}

func tmmpApplyWaterContour(style string, c tmmpRGB) tmmpRGB {
	switch style {
	case "tactical":
		return tmmpLerpRGB(c, tmmpHex(0x22, 0x88, 0x72), 0.32)
	default:
		return tmmpLerpRGB(c, tmmpHex(0x0a, 0x22, 0x3a), 0.28)
	}
}

func tmmpApplyCoastline(style string, c tmmpRGB) tmmpRGB {
	switch style {
	case "parchment":
		return tmmpLerpRGB(c, tmmpHex(0x2e, 0x1e, 0x10), 0.90)
	case "tactical":
		return tmmpLerpRGB(c, tmmpHex(0x33, 0xdd, 0xaa), 0.95)
	case "satellite":
		return tmmpLerpRGB(c, tmmpHex(0x18, 0x2c, 0x38), 0.45)
	default:
		return tmmpLerpRGB(c, tmmpHex(0x14, 0x32, 0x48), 0.80)
	}
}

func tmmpApplyGrid(style string, c tmmpRGB) tmmpRGB {
	switch style {
	case "parchment":
		return tmmpLerpRGB(c, tmmpHex(0x4a, 0x35, 0x20), 0.22)
	case "tactical":
		return tmmpLerpRGB(c, tmmpHex(0x33, 0xdd, 0xaa), 0.28)
	case "satellite":
		return tmmpLerpRGB(c, tmmpHex(0xe0, 0xec, 0xe8), 0.20)
	default:
		return tmmpLerpRGB(c, tmmpHex(0x1a, 0x28, 0x30), 0.22)
	}
}

func tmmpAddPaperGrain(c tmmpRGB, x, y int, amp float64) tmmpRGB {
	h := uint32(x)*374761393 + uint32(y)*668265263
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	n := (float64(h&0xffff)/65535.0 - 0.5) * 2.0 * amp
	return tmmpRGB{
		r: tmmpClamp01(c.r + n),
		g: tmmpClamp01(c.g + n*0.95),
		b: tmmpClamp01(c.b + n*0.85),
	}
}

func tmmpHex(r, g, b uint8) tmmpRGB {
	return tmmpRGB{
		r: float64(r) / 255.0,
		g: float64(g) / 255.0,
		b: float64(b) / 255.0,
	}
}

func tmmpSampleRamp(stops []tmmpStop, t float64) tmmpRGB {
	t = tmmpClamp01(t)
	if t <= stops[0].t {
		return stops[0].c
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			span := stops[i].t - stops[i-1].t
			if span <= 1e-12 {
				return stops[i].c
			}
			f := (t - stops[i-1].t) / span
			return tmmpLerpRGB(stops[i-1].c, stops[i].c, f)
		}
	}
	return stops[len(stops)-1].c
}

func tmmpLerpRGB(a, b tmmpRGB, t float64) tmmpRGB {
	t = tmmpClamp01(t)
	return tmmpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmmpScaleRGB(c tmmpRGB, s float64) tmmpRGB {
	return tmmpRGB{
		r: tmmpClamp01(c.r * s),
		g: tmmpClamp01(c.g * s),
		b: tmmpClamp01(c.b * s),
	}
}

func tmmpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmmpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmmpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmmpToByte(v float64) uint8 {
	v = tmmpClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmmpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
