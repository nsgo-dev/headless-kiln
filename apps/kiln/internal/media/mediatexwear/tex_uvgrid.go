package mediatexwear

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// DefaultTexUVGridSize is the default square resolution of a UV calibration grid texture.
	DefaultTexUVGridSize = 512
	// MinTexUVGridSize is the minimum allowed UV calibration grid resolution.
	MinTexUVGridSize = 64
	// MaxTexUVGridSize is the maximum allowed UV calibration grid resolution.
	MaxTexUVGridSize = 4096

	// DefaultTexUVGridTiles is the default number of major grid divisions per axis (8x8 = A1..H8).
	DefaultTexUVGridTiles = 8
	// MinTexUVGridTiles is the minimum allowed number of major grid divisions per axis.
	MinTexUVGridTiles = 2
	// MaxTexUVGridTiles is the maximum allowed number of major grid divisions per axis (A..Z).
	MaxTexUVGridTiles = 26

	// DefaultTexUVGridSubDiv is the default sub-checker divisions per major tile.
	DefaultTexUVGridSubDiv = 2
	// MinTexUVGridSubDiv is the minimum allowed sub-checker divisions per major tile.
	MinTexUVGridSubDiv = 1
	// MaxTexUVGridSubDiv is the maximum allowed sub-checker divisions per major tile.
	MaxTexUVGridSubDiv = 8

	// DefaultTexUVGridStyle is the default UV calibration grid visual style.
	DefaultTexUVGridStyle = "color"
)

const (
	tuvgStyleColor = "color"
	tuvgStyleMono  = "mono"
	tuvgStyleTexel = "texel"
)

// ListTexUVGridStyles returns all supported UV calibration grid styles in canonical order.
func ListTexUVGridStyles() []string {
	return append([]string{tuvgStyleColor, tuvgStyleMono, tuvgStyleTexel}, mediacore.UVCheckerTypes()...)
}

// MaxTexUVGridStyleTiles is the most major divisions per axis style takes: the checker styles go past the letter Z.
func MaxTexUVGridStyleTiles(style string) int {
	if TexUVGridIsChecker(style) {
		return mediacore.MaxUVCheckerTiles
	}
	return MaxTexUVGridTiles
}

// TexUVGridIsChecker reports whether style is one of mediacore's UV checker patterns, which draw no circles or arrows.
func TexUVGridIsChecker(style string) bool {
	return slices.Contains(mediacore.UVCheckerTypes(), style)
}

// ParseTexUVGridStyle validates and normalizes a UV calibration grid style name.
func ParseTexUVGridStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if slices.Contains(ListTexUVGridStyles(), s) {
		return s, nil
	}
	return "", fmt.Errorf("unknown gen tex uvgrid style %q (want %s)", raw, strings.Join(ListTexUVGridStyles(), ", "))
}

// TexUVGridOptions configures UV calibration grid generation.
type TexUVGridOptions struct {
	Size    int
	Tiles   int
	SubDiv  int
	Style   string
	Labels  bool
	Circles bool
	Arrows  bool
}

// DefaultTexUVGridOptions returns TexUVGridOptions populated with defaults.
func DefaultTexUVGridOptions() TexUVGridOptions {
	return TexUVGridOptions{
		Size:    DefaultTexUVGridSize,
		Tiles:   DefaultTexUVGridTiles,
		SubDiv:  DefaultTexUVGridSubDiv,
		Style:   DefaultTexUVGridStyle,
		Labels:  true,
		Circles: true,
		Arrows:  true,
	}
}

// TexUVGridReport summarizes a generated UV calibration grid texture.
type TexUVGridReport struct {
	Output       string  `json:"output,omitempty"`
	Size         int     `json:"size"`
	Tiles        int     `json:"tiles"`
	SubDiv       int     `json:"subDiv"`
	Style        string  `json:"style"`
	TilePixels   float64 `json:"tilePixels"`
	Labels       bool    `json:"labels"`
	Circles      bool    `json:"circles"`
	Arrows       bool    `json:"arrows"`
	UniqueColors int     `json:"uniqueColors"`
}

type tuvgRGB struct {
	r, g, b uint8
}

// TexUVGrid generates an opaque square UV unwrapping and texel-density calibration texture.
func TexUVGrid(opts TexUVGridOptions) (*image.NRGBA, TexUVGridReport, error) {
	if opts.Size < MinTexUVGridSize || opts.Size > MaxTexUVGridSize {
		return nil, TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: size must be between %d and %d, got %d", MinTexUVGridSize, MaxTexUVGridSize, opts.Size)
	}
	if opts.SubDiv < MinTexUVGridSubDiv || opts.SubDiv > MaxTexUVGridSubDiv {
		return nil, TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: subdiv must be between %d and %d, got %d", MinTexUVGridSubDiv, MaxTexUVGridSubDiv, opts.SubDiv)
	}

	styleStr := strings.TrimSpace(opts.Style)
	if styleStr == "" {
		styleStr = DefaultTexUVGridStyle
	}
	style, err := ParseTexUVGridStyle(styleStr)
	if err != nil {
		return nil, TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: %w", err)
	}

	if most := MaxTexUVGridStyleTiles(style); opts.Tiles < MinTexUVGridTiles || opts.Tiles > most {
		return nil, TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: tiles must be between %d and %d for style %s, got %d", MinTexUVGridTiles, most, style, opts.Tiles)
	}

	size := opts.Size
	tiles := opts.Tiles
	subDiv := opts.SubDiv
	if TexUVGridIsChecker(style) {
		res, err := mediacore.GenerateUVChecker(mediacore.UVCheckerOptions{Type: mediacore.UVCheckerType(style), Size: size, Tiles: tiles, Subtiles: subDiv, Labels: opts.Labels})
		if err != nil {
			return nil, TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: %w", err)
		}
		img := image.NewNRGBA(res.Image.Bounds())
		draw.Draw(img, img.Bounds(), res.Image, image.Point{}, draw.Src)
		return img, TexUVGridReport{
			Size: size, Tiles: tiles, SubDiv: subDiv, Style: style, TilePixels: float64(size) / float64(tiles),
			Labels: opts.Labels && (res.Type == mediacore.UVCheckerColorGrid || res.Type == mediacore.UVCheckerUVGrid), UniqueColors: tuvgCountUniqueColors(img),
		}, nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	for ty := range tiles {
		y0 := ty * size / tiles
		y1 := (ty + 1) * size / tiles
		for tx := range tiles {
			x0 := tx * size / tiles
			x1 := (tx + 1) * size / tiles
			tuvgDrawTile(img, tx, ty, x0, y0, x1, y1, size, tiles, subDiv, style, opts.Labels, opts.Circles, opts.Arrows)
		}
	}

	// Draw outer 1px border on right and bottom edges to frame the grid cleanly.
	outerBorder := tuvgBorderColor(style)
	for i := range size {
		tuvgSetRGB(img, size-1, i, outerBorder)
		tuvgSetRGB(img, i, size-1, outerBorder)
	}

	// Draw directional U (red) and V (green) axis ticks along the bottom and left edges.
	tuvgDrawAxisTicks(img, size, tiles, style)

	uniqueColors := tuvgCountUniqueColors(img)

	report := TexUVGridReport{
		Size:         size,
		Tiles:        tiles,
		SubDiv:       subDiv,
		Style:        style,
		TilePixels:   float64(size) / float64(tiles),
		Labels:       opts.Labels,
		Circles:      opts.Circles,
		Arrows:       opts.Arrows,
		UniqueColors: uniqueColors,
	}
	return img, report, nil
}

// TexUVGridFile generates a UV calibration grid texture and writes it atomically as PNG.
func TexUVGridFile(outPath string, opts TexUVGridOptions) (TexUVGridReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: output path is required")
	}
	img, report, err := TexUVGrid(opts)
	if err != nil {
		return TexUVGridReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexUVGridReport{}, fmt.Errorf("gen tex uvgrid: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexUVGridReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tuvgDrawTile(
	img *image.NRGBA,
	tx, ty int,
	x0, y0, x1, y1 int,
	size, tiles, subDiv int,
	style string,
	labels, circles, arrows bool,
) {
	tw := x1 - x0
	th := y1 - y0
	if tw <= 0 || th <= 0 {
		return
	}

	lightCol, darkCol := tuvgTileColors(style, tx, ty, tiles)
	borderCol := tuvgBorderColor(style)
	subLineCol := tuvgSubLineColor(style)

	// 1. Fill sub-checker base and tile borders.
	for y := y0; y < y1; y++ {
		ly := y - y0
		sy := (ly * subDiv) / th
		if sy >= subDiv {
			sy = subDiv - 1
		}
		isTopBorder := ly == 0
		isSubH := style == tuvgStyleTexel && subDiv > 1 && ly > 0 && ((ly*subDiv)/th != ((ly-1)*subDiv)/th)

		rowOff := y * img.Stride
		for x := x0; x < x1; x++ {
			lx := x - x0
			sx := (lx * subDiv) / tw
			if sx >= subDiv {
				sx = subDiv - 1
			}
			isLeftBorder := lx == 0
			isSubV := style == tuvgStyleTexel && subDiv > 1 && lx > 0 && ((lx*subDiv)/tw != ((lx-1)*subDiv)/tw)

			var col tuvgRGB
			switch {
			case isTopBorder || isLeftBorder:
				col = borderCol
			case isSubH || isSubV:
				col = subLineCol
			case (sx+sy)%2 == 0:
				col = lightCol
			default:
				col = darkCol
			}

			o := rowOff + x*4
			img.Pix[o+0] = col.r
			img.Pix[o+1] = col.g
			img.Pix[o+2] = col.b
			img.Pix[o+3] = 255
		}
	}

	minDim := tw
	if th < minDim {
		minDim = th
	}
	cx := float64(x0) + float64(tw)*0.5
	cy := float64(y0) + float64(th)*0.5

	// 2. Texel style ruler ticks along tile top and left borders.
	if style == tuvgStyleTexel && minDim >= 16 {
		tuvgDrawRulerTicks(img, x0, y0, x1, y1)
	}

	// 3. Stretch-detection anti-aliased circle(s).
	if circles && minDim >= 12 {
		switch style {
		case tuvgStyleTexel:
			tuvgDrawCircle(img, x0+1, y0+1, x1-1, y1-1, cx, cy, float64(minDim)*0.40, math.Max(0.8, float64(minDim)*0.014), tuvgRGB{92, 225, 230}, 0.72)
			tuvgDrawCircle(img, x0+1, y0+1, x1-1, y1-1, cx, cy, float64(minDim)*0.24, math.Max(0.7, float64(minDim)*0.011), tuvgRGB{56, 163, 165}, 0.62)
		case tuvgStyleMono:
			ringCol := tuvgRGB{235, 235, 235}
			if (tx+ty)%2 == 0 {
				ringCol = tuvgRGB{45, 45, 45}
			}
			tuvgDrawCircle(img, x0+1, y0+1, x1-1, y1-1, cx, cy, float64(minDim)*0.39, math.Max(0.8, float64(minDim)*0.015), ringCol, 0.52)
		default: // color
			tuvgDrawCircle(img, x0+1, y0+1, x1-1, y1-1, cx, cy, float64(minDim)*0.39, math.Max(0.8, float64(minDim)*0.015), tuvgRGB{255, 255, 255}, 0.42)
		}
	}

	// 4. Center '+' crosshair.
	if minDim >= 14 {
		arm := max(2, minDim/10)
		crossCol := tuvgCrosshairColor(style, tx, ty)
		icx := int(math.Round(cx))
		icy := int(math.Round(cy))
		for d := -arm; d <= arm; d++ {
			tuvgBlendClamped(img, icx+d, icy, x0+1, y0+1, x1-1, y1-1, crossCol, 0.65)
			tuvgBlendClamped(img, icx, icy+d, x0+1, y0+1, x1-1, y1-1, crossCol, 0.65)
		}
	}

	// 5. Upward '+V' orientation chevron near top-center of tile.
	if arrows && minDim >= 16 {
		tuvgDrawUpArrow(img, x0+1, y0+1, x1-1, y1-1, cx, float64(y0)+float64(th)*0.17, float64(minDim)*0.13, tuvgArrowColor(style, tx, ty))
	}

	// 6. Crisp 5x7 bitmap coordinate label (e.g. A1..H8).
	if labels {
		label := string(rune('A'+tx)) + strconv.Itoa(ty+1)
		tuvgDrawLabel(img, label, x0+1, y0+1, x1-1, y1-1, style, tx, ty)
	}
}

func tuvgTileColors(style string, tx, ty, tiles int) (light, dark tuvgRGB) {
	switch style {
	case tuvgStyleMono:
		if (tx+ty)%2 == 0 {
			return tuvgRGB{220, 220, 220}, tuvgRGB{188, 188, 188}
		}
		return tuvgRGB{76, 76, 76}, tuvgRGB{48, 48, 48}
	case tuvgStyleTexel:
		if (tx+ty)%2 == 0 {
			return tuvgRGB{38, 48, 58}, tuvgRGB{30, 38, 46}
		}
		return tuvgRGB{32, 41, 50}, tuvgRGB{24, 31, 39}
	default: // color
		// Smooth rainbow across U with V-row hue shift and gentle value variation per tile.
		uFrac := float64(tx) / float64(tiles)
		vFrac := float64(ty) / float64(tiles)
		hue := math.Mod(uFrac*0.85+vFrac*0.42+0.02, 1.0)
		// Subtle quadrant/row brightness modulation so every tile stands out cleanly.
		valShift := 0.08 * math.Sin(2.0*math.Pi*(uFrac-vFrac))
		vLight := tuvgClamp(0.78+valShift, 0.64, 0.88)
		vDark := tuvgClamp(0.56+valShift, 0.42, 0.68)
		return tuvgHSVToRGB(hue, 0.62, vLight), tuvgHSVToRGB(hue, 0.72, vDark)
	}
}

func tuvgBorderColor(style string) tuvgRGB {
	switch style {
	case tuvgStyleMono:
		return tuvgRGB{24, 24, 24}
	case tuvgStyleTexel:
		return tuvgRGB{78, 98, 118}
	default:
		return tuvgRGB{20, 20, 26}
	}
}

func tuvgSubLineColor(style string) tuvgRGB {
	if style == tuvgStyleTexel {
		return tuvgRGB{52, 66, 80}
	}
	return tuvgBorderColor(style)
}

func tuvgCrosshairColor(style string, tx, ty int) tuvgRGB {
	switch style {
	case tuvgStyleMono:
		if (tx+ty)%2 == 0 {
			return tuvgRGB{32, 32, 32}
		}
		return tuvgRGB{235, 235, 235}
	case tuvgStyleTexel:
		return tuvgRGB{120, 200, 215}
	default:
		return tuvgRGB{255, 255, 255}
	}
}

func tuvgArrowColor(style string, tx, ty int) tuvgRGB {
	switch style {
	case tuvgStyleMono:
		if (tx+ty)%2 == 0 {
			return tuvgRGB{24, 24, 24}
		}
		return tuvgRGB{245, 245, 245}
	case tuvgStyleTexel:
		return tuvgRGB{244, 180, 96}
	default:
		return tuvgRGB{255, 255, 255}
	}
}

func tuvgDrawRulerTicks(img *image.NRGBA, x0, y0, x1, y1 int) {
	tw := x1 - x0
	th := y1 - y0
	step := 2
	if tw >= 96 {
		step = 4
	}
	minorCol := tuvgRGB{94, 118, 140}
	midCol := tuvgRGB{130, 175, 198}
	majorCol := tuvgRGB{244, 180, 96}

	for lx := step; lx < tw-1; lx += step {
		length := 2
		col := minorCol
		if lx%16 == 0 {
			length = 6
			col = majorCol
		} else if lx%8 == 0 {
			length = 4
			col = midCol
		}
		for dy := 1; dy <= length && y0+dy < y1-1; dy++ {
			tuvgSetRGB(img, x0+lx, y0+dy, col)
		}
	}
	for ly := step; ly < th-1; ly += step {
		length := 2
		col := minorCol
		if ly%16 == 0 {
			length = 6
			col = majorCol
		} else if ly%8 == 0 {
			length = 4
			col = midCol
		}
		for dx := 1; dx <= length && x0+dx < x1-1; dx++ {
			tuvgSetRGB(img, x0+dx, y0+ly, col)
		}
	}
}

// tuvgDrawAxisTicks draws red +U ticks along the bottom edge and green +V ticks along the left edge.
func tuvgDrawAxisTicks(img *image.NRGBA, size, tiles int, style string) {
	tickDepth := max(2, min(5, size/128+2))
	uColor := tuvgRGB{224, 48, 48}
	vColor := tuvgRGB{48, 200, 72}
	if style == tuvgStyleTexel {
		uColor = tuvgRGB{235, 82, 82}
		vColor = tuvgRGB{72, 214, 112}
	}

	for t := 1; t < tiles; t++ {
		pos := t * size / tiles
		// Bottom edge +U tick (red)
		for dy := 1; dy <= tickDepth; dy++ {
			y := size - 1 - dy
			if y >= 0 {
				tuvgSetRGB(img, pos, y, uColor)
				if pos-1 >= 0 {
					tuvgSetRGB(img, pos-1, y, uColor)
				}
			}
		}
		// Left edge +V tick (green)
		for dx := 1; dx <= tickDepth; dx++ {
			if dx < size {
				tuvgSetRGB(img, dx, pos, vColor)
				if pos-1 >= 0 {
					tuvgSetRGB(img, dx, pos-1, vColor)
				}
			}
		}
	}
}

func tuvgDrawCircle(
	img *image.NRGBA,
	minX, minY, maxX, maxY int,
	cx, cy, radius, halfWidth float64,
	col tuvgRGB,
	alpha float64,
) {
	if radius <= 1 || alpha <= 0 {
		return
	}
	rMinX := max(minX, int(math.Floor(cx-radius-halfWidth-1)))
	rMaxX := min(maxX, int(math.Ceil(cx+radius+halfWidth+1)))
	rMinY := max(minY, int(math.Floor(cy-radius-halfWidth-1)))
	rMaxY := min(maxY, int(math.Ceil(cy+radius+halfWidth+1)))

	for y := rMinY; y < rMaxY; y++ {
		dy := (float64(y) + 0.5) - cy
		for x := rMinX; x < rMaxX; x++ {
			dx := (float64(x) + 0.5) - cx
			dist := math.Abs(math.Hypot(dx, dy) - radius)
			cov := tuvgClamp(1.0-(dist-halfWidth+0.5), 0.0, 1.0)
			if cov > 0 {
				tuvgBlendRGB(img, x, y, col, cov*alpha)
			}
		}
	}
}

// tuvgDrawUpArrow draws an anti-aliased upward-pointing chevron ('^') centered at (cx, cy).
func tuvgDrawUpArrow(
	img *image.NRGBA,
	minX, minY, maxX, maxY int,
	cx, cy, span float64,
	col tuvgRGB,
) {
	if span < 2.0 {
		return
	}
	halfW := span * 0.72
	halfH := span * 0.45
	thickness := math.Max(0.85, span*0.18)

	// Chevron apex at top, two legs down-left and down-right.
	ax, ay := cx, cy-halfH
	lx, ly := cx-halfW, cy+halfH
	rx, ry := cx+halfW, cy+halfH

	bMinX := max(minX, int(math.Floor(lx-thickness-1)))
	bMaxX := min(maxX, int(math.Ceil(rx+thickness+1)))
	bMinY := max(minY, int(math.Floor(ay-thickness-1)))
	bMaxY := min(maxY, int(math.Ceil(ly+thickness+1)))

	for y := bMinY; y < bMaxY; y++ {
		py := float64(y) + 0.5
		for x := bMinX; x < bMaxX; x++ {
			px := float64(x) + 0.5
			d1 := tuvgSegDist(px, py, ax, ay, lx, ly)
			d2 := tuvgSegDist(px, py, ax, ay, rx, ry)
			d := math.Min(d1, d2)
			cov := tuvgClamp(1.0-(d-thickness*0.5+0.5), 0.0, 1.0)
			if cov > 0 {
				tuvgBlendRGB(img, x, y, col, cov*0.85)
			}
		}
	}
}

func tuvgSegDist(px, py, x1, y1, x2, y2 float64) float64 {
	dx := x2 - x1
	dy := y2 - y1
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(px-x1, py-y1)
	}
	t := tuvgClamp(((px-x1)*dx+(py-y1)*dy)/l2, 0.0, 1.0)
	projX := x1 + t*dx
	projY := y1 + t*dy
	return math.Hypot(px-projX, py-projY)
}

func tuvgDrawLabel(img *image.NRGBA, text string, minX, minY, maxX, maxY int, style string, tx, ty int) {
	tw := maxX - minX
	th := maxY - minY
	if tw < 8 || th < 9 || len(text) == 0 {
		return
	}

	const glyphW = 5
	const glyphH = 7
	const spacing = 1
	textUnitsW := len(text)*glyphW + (len(text)-1)*spacing

	scaleX := int(float64(tw)*0.56) / textUnitsW
	scaleY := int(float64(th)*0.34) / glyphH
	scale := min(scaleX, scaleY)
	if scale < 1 {
		if tw >= textUnitsW+2 && th >= glyphH+2 {
			scale = 1
		} else {
			return
		}
	}

	pixelW := textUnitsW * scale
	pixelH := glyphH * scale
	startX := minX + (tw-pixelW)/2
	// Place slightly below center when room permits so the center crosshair and top arrow stay clear.
	startY := minY + (th-pixelH)/2
	if th >= pixelH*3 {
		startY = minY + int(float64(th)*0.58) - pixelH/2
	}

	var fg, shadow tuvgRGB
	drawShadow := true
	switch style {
	case tuvgStyleMono:
		if (tx+ty)%2 == 0 {
			fg = tuvgRGB{12, 12, 12}
			shadow = tuvgRGB{240, 240, 240}
		} else {
			fg = tuvgRGB{250, 250, 250}
			shadow = tuvgRGB{16, 16, 16}
		}
	case tuvgStyleTexel:
		fg = tuvgRGB{232, 244, 248}
		shadow = tuvgRGB{12, 16, 22}
	default: // color
		fg = tuvgRGB{255, 255, 255}
		shadow = tuvgRGB{16, 16, 22}
	}

	shadowOff := max(1, scale/2)
	for i := range len(text) {
		glyph, ok := tuvgFont5x7[text[i]]
		if !ok {
			continue
		}
		gx0 := startX + i*(glyphW+spacing)*scale
		if drawShadow {
			tuvgBlitGlyph(img, glyph, gx0+shadowOff, startY+shadowOff, scale, minX, minY, maxX, maxY, shadow, 0.72)
		}
		tuvgBlitGlyph(img, glyph, gx0, startY, scale, minX, minY, maxX, maxY, fg, 1.0)
	}
}

func tuvgBlitGlyph(
	img *image.NRGBA,
	glyph [7]uint8,
	x0, y0, scale int,
	minX, minY, maxX, maxY int,
	col tuvgRGB,
	alpha float64,
) {
	for row := range 7 {
		bits := glyph[row]
		for colIdx := range 5 {
			if (bits & (1 << (4 - colIdx))) == 0 {
				continue
			}
			px0 := x0 + colIdx*scale
			py0 := y0 + row*scale
			for dy := range scale {
				py := py0 + dy
				if py < minY || py >= maxY {
					continue
				}
				for dx := range scale {
					px := px0 + dx
					if px < minX || px >= maxX {
						continue
					}
					if alpha >= 1.0 {
						tuvgSetRGB(img, px, py, col)
					} else {
						tuvgBlendRGB(img, px, py, col, alpha)
					}
				}
			}
		}
	}
}

func tuvgSetRGB(img *image.NRGBA, x, y int, c tuvgRGB) {
	b := img.Bounds()
	if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
		return
	}
	o := (y-b.Min.Y)*img.Stride + (x-b.Min.X)*4
	img.Pix[o+0] = c.r
	img.Pix[o+1] = c.g
	img.Pix[o+2] = c.b
	img.Pix[o+3] = 255
}

func tuvgBlendRGB(img *image.NRGBA, x, y int, c tuvgRGB, alpha float64) {
	b := img.Bounds()
	if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
		return
	}
	a := tuvgClamp(alpha, 0.0, 1.0)
	inv := 1.0 - a
	o := (y-b.Min.Y)*img.Stride + (x-b.Min.X)*4
	img.Pix[o+0] = uint8(math.Round(float64(img.Pix[o+0])*inv + float64(c.r)*a))
	img.Pix[o+1] = uint8(math.Round(float64(img.Pix[o+1])*inv + float64(c.g)*a))
	img.Pix[o+2] = uint8(math.Round(float64(img.Pix[o+2])*inv + float64(c.b)*a))
	img.Pix[o+3] = 255
}

func tuvgBlendClamped(img *image.NRGBA, x, y, minX, minY, maxX, maxY int, c tuvgRGB, alpha float64) {
	if x < minX || x >= maxX || y < minY || y >= maxY {
		return
	}
	tuvgBlendRGB(img, x, y, c, alpha)
}

func tuvgHSVToRGB(h, s, v float64) tuvgRGB {
	h = h - math.Floor(h)
	s = tuvgClamp(s, 0.0, 1.0)
	v = tuvgClamp(v, 0.0, 1.0)

	h6 := h * 6.0
	sector := int(math.Floor(h6))
	f := h6 - float64(sector)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))

	var r, g, b float64
	switch sector % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return tuvgRGB{
		r: uint8(math.Round(tuvgClamp(r, 0.0, 1.0) * 255.0)),
		g: uint8(math.Round(tuvgClamp(g, 0.0, 1.0) * 255.0)),
		b: uint8(math.Round(tuvgClamp(b, 0.0, 1.0) * 255.0)),
	}
}

func tuvgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tuvgCountUniqueColors(img *image.NRGBA) int {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	seen := make(map[uint32]struct{}, 256)
	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			o := rowOff + x*4
			key := uint32(img.Pix[o+0])<<16 | uint32(img.Pix[o+1])<<8 | uint32(img.Pix[o+2])
			seen[key] = struct{}{}
		}
	}
	return len(seen)
}

// tuvgFont5x7 defines crisp 5x7 pixel-font bitmaps for A-Z and 0-9.
// Each row uses the lower 5 bits (bit 4 = leftmost column, bit 0 = rightmost column).
var tuvgFont5x7 = map[byte][7]uint8{
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1F, 0x02, 0x04, 0x02, 0x01, 0x11, 0x0E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x02, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
}
