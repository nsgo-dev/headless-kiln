package mediacore

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// UVCheckerType selects the diagnostic UV texture pattern.
type UVCheckerType string

const (
	UVCheckerColorGrid UVCheckerType = "color-grid"
	UVCheckerUVGrid    UVCheckerType = "uv-grid"
	UVCheckerRadial    UVCheckerType = "radial"
	UVCheckerGradient  UVCheckerType = "gradient"
)

// UV checker defaults and bounds.
const (
	DefaultUVCheckerType     UVCheckerType = UVCheckerColorGrid
	DefaultUVCheckerSize     int           = 1024
	MinUVCheckerSize         int           = 64
	MaxUVCheckerSize         int           = 4096
	DefaultUVCheckerTiles    int           = 8
	MinUVCheckerTiles        int           = 2
	MaxUVCheckerTiles        int           = 32
	DefaultUVCheckerSubtiles int           = 4
	MinUVCheckerSubtiles     int           = 1
	MaxUVCheckerSubtiles     int           = 8
)

// UVCheckerTypes returns the supported UV checker pattern names in canonical order.
func UVCheckerTypes() []string {
	return []string{
		string(UVCheckerColorGrid),
		string(UVCheckerUVGrid),
		string(UVCheckerRadial),
		string(UVCheckerGradient),
	}
}

// ParseUVCheckerType parses a UV checker pattern name.
func ParseUVCheckerType(s string) (UVCheckerType, error) {
	t := UVCheckerType(strings.ToLower(strings.TrimSpace(s)))
	switch t {
	case UVCheckerColorGrid, UVCheckerUVGrid, UVCheckerRadial, UVCheckerGradient:
		return t, nil
	default:
		return "", fmt.Errorf("unknown type %q (want %s)", s, strings.Join(UVCheckerTypes(), ", "))
	}
}

// UVCheckerOptions configures GenerateUVChecker.
type UVCheckerOptions struct {
	Type     UVCheckerType
	Size     int
	Tiles    int
	Subtiles int
	Labels   bool
}

// DefaultUVCheckerOptions returns the default options for GenerateUVChecker.
func DefaultUVCheckerOptions() UVCheckerOptions {
	return UVCheckerOptions{
		Type:     DefaultUVCheckerType,
		Size:     DefaultUVCheckerSize,
		Tiles:    DefaultUVCheckerTiles,
		Subtiles: DefaultUVCheckerSubtiles,
		Labels:   true,
	}
}

// UVCheckerResult holds the generated UV diagnostic texture and resolved parameters.
type UVCheckerResult struct {
	Image    *image.RGBA
	Type     UVCheckerType
	Size     int
	Tiles    int
	Subtiles int
	Labels   bool
}

// GenerateUVChecker deterministically synthesizes a Blender-style UV diagnostic
// texture (color-grid, uv-grid, radial, or gradient) using only the Go standard library.
func GenerateUVChecker(opts UVCheckerOptions) (*UVCheckerResult, error) {
	typ := opts.Type
	if typ == "" {
		typ = DefaultUVCheckerType
	}
	parsedType, err := ParseUVCheckerType(string(typ))
	if err != nil {
		return nil, fmt.Errorf("media: uvchecker: %w", err)
	}

	size := opts.Size
	if size == 0 {
		size = DefaultUVCheckerSize
	}
	if size < MinUVCheckerSize || size > MaxUVCheckerSize {
		return nil, fmt.Errorf("media: uvchecker: size must be between %d and %d, got %d", MinUVCheckerSize, MaxUVCheckerSize, size)
	}

	tiles := opts.Tiles
	if tiles == 0 {
		tiles = DefaultUVCheckerTiles
	}
	if tiles < MinUVCheckerTiles || tiles > MaxUVCheckerTiles {
		return nil, fmt.Errorf("media: uvchecker: tiles must be between %d and %d, got %d", MinUVCheckerTiles, MaxUVCheckerTiles, tiles)
	}

	subtiles := opts.Subtiles
	if subtiles == 0 {
		subtiles = DefaultUVCheckerSubtiles
	}
	if subtiles < MinUVCheckerSubtiles || subtiles > MaxUVCheckerSubtiles {
		return nil, fmt.Errorf("media: uvchecker: subtiles must be between %d and %d, got %d", MinUVCheckerSubtiles, MaxUVCheckerSubtiles, subtiles)
	}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	switch parsedType {
	case UVCheckerColorGrid:
		uvchkRenderColorGrid(img, size, tiles, subtiles, opts.Labels)
	case UVCheckerUVGrid:
		uvchkRenderUVGrid(img, size, tiles, subtiles, opts.Labels)
	case UVCheckerRadial:
		uvchkRenderRadial(img, size, tiles, subtiles)
	case UVCheckerGradient:
		uvchkRenderGradient(img, size, tiles, subtiles)
	}

	return &UVCheckerResult{
		Image:    img,
		Type:     parsedType,
		Size:     size,
		Tiles:    tiles,
		Subtiles: subtiles,
		Labels:   opts.Labels,
	}, nil
}

// uvchkRenderColorGrid renders Blender's classic COLOR_GRID diagnostic pattern:
// distinct colored macro tiles, subtle inner sub-checker & grid lines,
// white/black corner crosshairs, and crisp 5x7 alphanumeric tile coordinates.
func uvchkRenderColorGrid(img *image.RGBA, size, tiles, subtiles int, labels bool) {
	totalSub := tiles * subtiles
	tilePx := float64(size) / float64(tiles)
	subPx := float64(size) / float64(totalSub)

	for y := 0; y < size; y++ {
		ty := (y * tiles) / size
		sy := (y * totalSub) / size
		localY := float64(y) - float64(ty)*tilePx
		localSubY := float64(y) - float64(sy)*subPx
		isMacroRowBorder := localY < 1.0 || localY >= tilePx-1.0
		isSubRowLine := subtiles > 1 && localSubY < 1.0

		for x := 0; x < size; x++ {
			tx := (x * tiles) / size
			sx := (x * totalSub) / size
			localX := float64(x) - float64(tx)*tilePx
			localSubX := float64(x) - float64(sx)*subPx
			isMacroColBorder := localX < 1.0 || localX >= tilePx-1.0
			isSubColLine := subtiles > 1 && localSubX < 1.0

			base := uvchkColorGridTileColor(tx, ty, tiles)
			if (sx+sy)%2 == 1 {
				base = uvchkScaleRGB(base, 0.86)
			}
			if isSubRowLine || isSubColLine {
				base = uvchkBlendRGB(base, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.14)
			}
			if isMacroRowBorder || isMacroColBorder {
				base = uvchkBlendRGB(base, color.RGBA{R: 18, G: 18, B: 22, A: 255}, 0.55)
			}
			uvchkSetPixel(img, x, y, base)
		}
	}

	// Draw white/black corner crosshairs at every macro tile intersection.
	crossArm := max(2, int(math.Round(tilePx*0.09)))
	for ty := 0; ty <= tiles; ty++ {
		cy := (ty * size) / tiles
		if cy >= size {
			cy = size - 1
		}
		for tx := 0; tx <= tiles; tx++ {
			cx := (tx * size) / tiles
			if cx >= size {
				cx = size - 1
			}
			uvchkDrawCrosshair(img, cx, cy, crossArm, color.RGBA{R: 250, G: 250, B: 250, A: 255}, color.RGBA{R: 16, G: 16, B: 18, A: 255})
		}
	}

	// Draw crisp 5x7 alphanumeric labels (A1..H8) centered in each macro tile.
	if labels {
		uvchkDrawAllTileLabels(img, size, tiles, false)
	}
}

// uvchkRenderUVGrid renders Blender's classic UV_GRID alternating gray checkerboard
// with sub-tile grid lines, center crosshairs, colored +U (red) and +V (green)
// diagonal corner orientation markers, and optional coordinate labels.
func uvchkRenderUVGrid(img *image.RGBA, size, tiles, subtiles int, labels bool) {
	totalSub := tiles * subtiles
	tilePx := float64(size) / float64(tiles)
	subPx := float64(size) / float64(totalSub)
	markerSpan := max(3.0, tilePx*0.18)

	for y := 0; y < size; y++ {
		ty := (y * tiles) / size
		sy := (y * totalSub) / size
		localY := float64(y) - float64(ty)*tilePx
		localSubY := float64(y) - float64(sy)*subPx
		isMacroRowBorder := localY < 1.0 || localY >= tilePx-1.0
		isSubRowLine := subtiles > 1 && localSubY < 1.0

		for x := 0; x < size; x++ {
			tx := (x * tiles) / size
			sx := (x * totalSub) / size
			localX := float64(x) - float64(tx)*tilePx
			localSubX := float64(x) - float64(sx)*subPx
			isMacroColBorder := localX < 1.0 || localX >= tilePx-1.0
			isSubColLine := subtiles > 1 && localSubX < 1.0

			macroLight := (tx+ty)%2 == 0
			subOdd := (sx+sy)%2 == 1

			var v uint8
			if macroLight {
				v = 186
				if subOdd {
					v = 166
				}
			} else {
				v = 66
				if subOdd {
					v = 52
				}
			}
			c := color.RGBA{R: v, G: v, B: v, A: 255}

			if isSubRowLine || isSubColLine {
				if macroLight {
					c = uvchkBlendRGB(c, color.RGBA{R: 40, G: 40, B: 44, A: 255}, 0.20)
				} else {
					c = uvchkBlendRGB(c, color.RGBA{R: 220, G: 220, B: 224, A: 255}, 0.16)
				}
			}
			if isMacroRowBorder || isMacroColBorder {
				c = color.RGBA{R: 24, G: 24, B: 28, A: 255}
			}

			// Colored diagonal corner orientation markers inside each macro tile:
			// +U red triangle in bottom-right corner, +V green triangle in top-left corner.
			dxRight := tilePx - 1.0 - localX
			dyBottom := tilePx - 1.0 - localY
			if dxRight >= 1.0 && dyBottom >= 1.0 && (dxRight+dyBottom) < markerSpan {
				c = color.RGBA{R: 224, G: 52, B: 52, A: 255}
			} else if localX >= 1.0 && localY >= 1.0 && (localX+localY) < markerSpan {
				c = color.RGBA{R: 48, G: 196, B: 78, A: 255}
			}

			uvchkSetPixel(img, x, y, c)
		}
	}

	// Draw center crosshairs inside every macro tile.
	crossArm := max(2, int(math.Round(tilePx*0.14)))
	for ty := 0; ty < tiles; ty++ {
		cy := int(math.Round((float64(ty) + 0.5) * tilePx))
		for tx := 0; tx < tiles; tx++ {
			cx := int(math.Round((float64(tx) + 0.5) * tilePx))
			if (tx+ty)%2 == 0 {
				uvchkDrawCrosshair(img, cx, cy, crossArm, color.RGBA{R: 28, G: 28, B: 32, A: 255}, color.RGBA{R: 235, G: 235, B: 235, A: 255})
			} else {
				uvchkDrawCrosshair(img, cx, cy, crossArm, color.RGBA{R: 235, G: 235, B: 235, A: 255}, color.RGBA{R: 20, G: 20, B: 24, A: 255})
			}
		}
	}

	if labels {
		uvchkDrawAllTileLabels(img, size, tiles, true)
	}
}

// uvchkRenderRadial renders a polar/circular diagnostic grid with concentric rings,
// radial spokes, degree ticks, and alternating checkerboard bands.
func uvchkRenderRadial(img *image.RGBA, size, tiles, subtiles int) {
	half := float64(size) * 0.5
	maxR := half * math.Sqrt2
	spokes := tiles * 2
	subSpokes := spokes * subtiles
	ringWidth := half / float64(tiles)
	subRingWidth := ringWidth / float64(subtiles)
	tickInner := half * 0.94
	tickMajorInner := half * 0.90

	for y := 0; y < size; y++ {
		dy := (float64(y) + 0.5) - half
		for x := 0; x < size; x++ {
			dx := (float64(x) + 0.5) - half
			r := math.Hypot(dx, dy)
			ang := math.Atan2(dy, dx)
			if ang < 0 {
				ang += 2 * math.Pi
			}
			angFrac := ang / (2 * math.Pi)

			ringIdx := int(math.Floor(r / ringWidth))
			subRingIdx := int(math.Floor(r / subRingWidth))
			spokeIdx := int(math.Floor(angFrac * float64(spokes)))
			subSpokeIdx := int(math.Floor(angFrac * float64(subSpokes)))

			macroEven := (ringIdx+spokeIdx)%2 == 0
			subEven := (subRingIdx+subSpokeIdx)%2 == 0

			// Subtle hue tint by angle so rotational orientation around poles is clear.
			hue := angFrac * 360.0
			sat := 0.28
			val := 0.78
			if !macroEven {
				val = 0.28
			}
			if !subEven {
				val *= 0.88
			}
			if r > half {
				// Outside the inscribed unit circle, dim slightly to mark UV corners.
				sat = 0.16
				val *= 0.78
			}
			c := uvchkHSVToRGBA(hue, sat, val)

			// Concentric ring lines.
			ringRem := math.Mod(r, ringWidth)
			if ringRem < 1.2 || (ringWidth-ringRem) < 0.8 {
				c = color.RGBA{R: 240, G: 240, B: 244, A: 255}
			} else if subtiles > 1 {
				subRem := math.Mod(r, subRingWidth)
				if subRem < 0.8 {
					c = uvchkBlendRGB(c, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.22)
				}
			}

			// Radial spoke lines (width normalized in pixels using arc length r * dTheta).
			if r > 2.0 {
				spokeStep := (2 * math.Pi) / float64(spokes)
				angRem := math.Mod(ang, spokeStep)
				distToSpoke := min(angRem, spokeStep-angRem) * r
				if distToSpoke < 0.85 {
					c = color.RGBA{R: 240, G: 240, B: 244, A: 255}
				}
			}

			// Degree ticks along the inscribed circle (every 5 degrees minor, 15 degrees major).
			if r >= tickMajorInner && r <= half+1.0 {
				deg := ang * 180.0 / math.Pi
				degMod15 := math.Mod(deg, 15.0)
				dist15 := min(degMod15, 15.0-degMod15) * (math.Pi / 180.0) * r
				degMod5 := math.Mod(deg, 5.0)
				dist5 := min(degMod5, 5.0-degMod5) * (math.Pi / 180.0) * r
				if dist15 < 0.9 {
					c = color.RGBA{R: 255, G: 224, B: 64, A: 255}
				} else if r >= tickInner && dist5 < 0.75 {
					c = color.RGBA{R: 245, G: 245, B: 245, A: 255}
				}
			}

			// Cardinal +U (red) and +V (green) axis highlights.
			if math.Abs(dy) < 1.2 && dx >= 0 && r <= maxR {
				c = color.RGBA{R: 230, G: 56, B: 56, A: 255}
			} else if math.Abs(dx) < 1.2 && dy <= 0 && r <= maxR {
				c = color.RGBA{R: 52, G: 204, B: 84, A: 255}
			}

			uvchkSetPixel(img, x, y, c)
		}
	}

	// Center bullseye crosshair.
	center := size / 2
	uvchkDrawCrosshair(img, center, center, max(4, size/48), color.RGBA{R: 255, G: 255, B: 255, A: 255}, color.RGBA{R: 16, G: 16, B: 20, A: 255})
}

// uvchkRenderGradient renders a smooth UV-coordinate diagnostic ramp (R=U, G=V, B=checker)
// with crisp interior grid overlay so exact (u, v) coordinates can be read directly.
func uvchkRenderGradient(img *image.RGBA, size, tiles, subtiles int) {
	totalSub := tiles * subtiles
	denom := float64(size - 1)
	tilePx := float64(size) / float64(tiles)
	subPx := float64(size) / float64(totalSub)

	for y := 0; y < size; y++ {
		v := float64(y) / denom
		g := uint8(math.Round(v * 255.0))
		ty := (y * tiles) / size
		sy := (y * totalSub) / size
		localY := float64(y) - float64(ty)*tilePx
		localSubY := float64(y) - float64(sy)*subPx
		isMacroRowLine := ty > 0 && localY < 1.0
		isSubRowLine := subtiles > 1 && sy > 0 && localSubY < 1.0

		for x := 0; x < size; x++ {
			u := float64(x) / denom
			r := uint8(math.Round(u * 255.0))
			tx := (x * tiles) / size
			sx := (x * totalSub) / size
			localX := float64(x) - float64(tx)*tilePx
			localSubX := float64(x) - float64(sx)*subPx
			isMacroColLine := tx > 0 && localX < 1.0
			isSubColLine := subtiles > 1 && sx > 0 && localSubX < 1.0

			// Encode macro + sub checker parity in the Blue channel.
			var b uint8 = 48
			if (tx+ty)%2 == 0 {
				b = 176
				if (sx+sy)%2 == 1 {
					b = 136
				}
			} else if (sx+sy)%2 == 1 {
				b = 84
			}

			c := color.RGBA{R: r, G: g, B: b, A: 255}
			if isMacroRowLine || isMacroColLine {
				c = uvchkBlendRGB(c, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.55)
			} else if isSubRowLine || isSubColLine {
				c = uvchkBlendRGB(c, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.22)
			}
			uvchkSetPixel(img, x, y, c)
		}
	}
}

// uvchkColorGridTileColor computes a distinct, high-contrast color for macro tile (tx, ty)
// so every quadrant and neighboring tile has an unmistakable hue and value.
func uvchkColorGridTileColor(tx, ty, tiles int) color.RGBA {
	// Spread hue smoothly across both axes with quadrant separation and alternating value.
	u := (float64(tx) + 0.5) / float64(tiles)
	v := (float64(ty) + 0.5) / float64(tiles)
	hue := math.Mod(u*240.0+v*150.0, 360.0)
	sat := 0.72
	val := 0.84
	if (tx+ty)%2 == 1 {
		sat = 0.62
		val = 0.52
	}
	return uvchkHSVToRGBA(hue, sat, val)
}

// uvchkHSVToRGBA converts HSV (h in [0,360), s,v in [0,1]) to an opaque RGBA color.
func uvchkHSVToRGBA(h, s, v float64) color.RGBA {
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	c := v * s
	x := c * (1.0 - math.Abs(math.Mod(h/60.0, 2.0)-1.0))
	m := v - c

	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return color.RGBA{
		R: uvchkClampU8((r + m) * 255.0),
		G: uvchkClampU8((g + m) * 255.0),
		B: uvchkClampU8((b + m) * 255.0),
		A: 255,
	}
}

func uvchkScaleRGB(c color.RGBA, factor float64) color.RGBA {
	return color.RGBA{
		R: uvchkClampU8(float64(c.R) * factor),
		G: uvchkClampU8(float64(c.G) * factor),
		B: uvchkClampU8(float64(c.B) * factor),
		A: 255,
	}
}

func uvchkBlendRGB(a, b color.RGBA, t float64) color.RGBA {
	inv := 1.0 - t
	return color.RGBA{
		R: uvchkClampU8(float64(a.R)*inv + float64(b.R)*t),
		G: uvchkClampU8(float64(a.G)*inv + float64(b.G)*t),
		B: uvchkClampU8(float64(a.B)*inv + float64(b.B)*t),
		A: 255,
	}
}

func uvchkClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func uvchkSetPixel(img *image.RGBA, x, y int, c color.RGBA) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() {
		return
	}
	o := img.PixOffset(x, y)
	img.Pix[o] = c.R
	img.Pix[o+1] = c.G
	img.Pix[o+2] = c.B
	img.Pix[o+3] = c.A
}

func uvchkDrawCrosshair(img *image.RGBA, cx, cy, arm int, fg, outline color.RGBA) {
	for d := -arm; d <= arm; d++ {
		uvchkSetPixel(img, cx+d, cy-1, outline)
		uvchkSetPixel(img, cx+d, cy+1, outline)
		uvchkSetPixel(img, cx-1, cy+d, outline)
		uvchkSetPixel(img, cx+1, cy+d, outline)
	}
	for d := -arm; d <= arm; d++ {
		uvchkSetPixel(img, cx+d, cy, fg)
		uvchkSetPixel(img, cx, cy+d, fg)
	}
}

// uvchkTileLabel formats the alphanumeric tile coordinate for column tx (0-based)
// and row ty (0-based from top; row 1 is at the bottom matching UV V=0).
func uvchkTileLabel(tx, ty, tiles int) string {
	var col string
	if tx < 26 {
		col = string(rune('A' + tx))
	} else {
		col = "A" + string(rune('A'+(tx-26)))
	}
	row := tiles - ty
	return fmt.Sprintf("%s%d", col, row)
}

func uvchkDrawAllTileLabels(img *image.RGBA, size, tiles int, cornerOffset bool) {
	tilePx := float64(size) / float64(tiles)
	fg := color.RGBA{R: 252, G: 252, B: 252, A: 255}
	outline := color.RGBA{R: 12, G: 12, B: 16, A: 255}

	for ty := 0; ty < tiles; ty++ {
		y0 := int(math.Floor(float64(ty) * tilePx))
		y1 := int(math.Floor(float64(ty+1) * tilePx))
		th := y1 - y0
		for tx := 0; tx < tiles; tx++ {
			x0 := int(math.Floor(float64(tx) * tilePx))
			x1 := int(math.Floor(float64(tx+1) * tilePx))
			tw := x1 - x0

			label := uvchkTileLabel(tx, ty, tiles)
			fontW := len(label)*6 - 1
			fontH := 7

			// Scale label to fit cleanly inside the macro tile.
			maxScaleW := (tw * 58 / 100) / fontW
			maxScaleH := (th * 42 / 100) / fontH
			scale := min(maxScaleW, maxScaleH)
			if scale < 1 {
				if tw >= fontW+2 && th >= fontH+2 {
					scale = 1
				} else {
					continue
				}
			}

			textW := fontW * scale
			textH := fontH * scale
			px := x0 + (tw-textW)/2
			py := y0 + (th-textH)/2
			if cornerOffset {
				// Place slightly above the center crosshair in uv-grid mode.
				py = y0 + max(2, (th/2-textH)/2)
			}
			uvchkDrawText5x7(img, px, py, label, scale, fg, outline)
		}
	}
}

func uvchkDrawText5x7(img *image.RGBA, x, y int, s string, scale int, fg, outline color.RGBA) {
	// Pass 1: 1px outline around each glyph pixel for high contrast on any tile color.
	cx := x
	for i := 0; i < len(s); i++ {
		g, ok := uvchkFont5x7[s[i]]
		if !ok {
			cx += 6 * scale
			continue
		}
		for row := 0; row < 7; row++ {
			bits := g[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) == 0 {
					continue
				}
				rx := cx + col*scale
				ry := y + row*scale
				for oy := -1; oy <= scale; oy++ {
					for ox := -1; ox <= scale; ox++ {
						uvchkSetPixel(img, rx+ox, ry+oy, outline)
					}
				}
			}
		}
		cx += 6 * scale
	}

	// Pass 2: crisp foreground glyph fill.
	cx = x
	for i := 0; i < len(s); i++ {
		g, ok := uvchkFont5x7[s[i]]
		if !ok {
			cx += 6 * scale
			continue
		}
		for row := 0; row < 7; row++ {
			bits := g[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) == 0 {
					continue
				}
				rx := cx + col*scale
				ry := y + row*scale
				for oy := 0; oy < scale; oy++ {
					for ox := 0; ox < scale; ox++ {
						uvchkSetPixel(img, rx+ox, ry+oy, fg)
					}
				}
			}
		}
		cx += 6 * scale
	}
}

// uvchkFont5x7 is an embedded 5x7 uppercase alphanumeric bitmap font (bit 4 is left column).
var uvchkFont5x7 = map[byte][7]uint8{
	'0': {0b01110, 0b10001, 0b10011, 0b10101, 0b11001, 0b10001, 0b01110},
	'1': {0b00100, 0b01100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'2': {0b01110, 0b10001, 0b00001, 0b00010, 0b00100, 0b01000, 0b11111},
	'3': {0b11110, 0b00001, 0b00001, 0b01110, 0b00001, 0b00001, 0b11110},
	'4': {0b00010, 0b00110, 0b01010, 0b10010, 0b11111, 0b00010, 0b00010},
	'5': {0b11111, 0b10000, 0b11110, 0b00001, 0b00001, 0b10001, 0b01110},
	'6': {0b00110, 0b01000, 0b10000, 0b11110, 0b10001, 0b10001, 0b01110},
	'7': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b01000, 0b01000},
	'8': {0b01110, 0b10001, 0b10001, 0b01110, 0b10001, 0b10001, 0b01110},
	'9': {0b01110, 0b10001, 0b10001, 0b01111, 0b00001, 0b00010, 0b01100},
	'A': {0b01110, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'B': {0b11110, 0b10001, 0b10001, 0b11110, 0b10001, 0b10001, 0b11110},
	'C': {0b01110, 0b10001, 0b10000, 0b10000, 0b10000, 0b10001, 0b01110},
	'D': {0b11100, 0b10010, 0b10001, 0b10001, 0b10001, 0b10010, 0b11100},
	'E': {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b11111},
	'F': {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b10000},
	'G': {0b01110, 0b10001, 0b10000, 0b10111, 0b10001, 0b10001, 0b01110},
	'H': {0b10001, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'I': {0b01110, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'J': {0b00111, 0b00010, 0b00010, 0b00010, 0b10010, 0b10010, 0b01100},
	'K': {0b10001, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0b10001},
	'L': {0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b11111},
	'M': {0b10001, 0b11011, 0b10101, 0b10101, 0b10001, 0b10001, 0b10001},
	'N': {0b10001, 0b11001, 0b10101, 0b10011, 0b10001, 0b10001, 0b10001},
	'O': {0b01110, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110},
	'P': {0b11110, 0b10001, 0b10001, 0b11110, 0b10000, 0b10000, 0b10000},
	'Q': {0b01110, 0b10001, 0b10001, 0b10001, 0b10101, 0b10010, 0b01101},
	'R': {0b11110, 0b10001, 0b10001, 0b11110, 0b10100, 0b10010, 0b10001},
	'S': {0b01111, 0b10000, 0b10000, 0b01110, 0b00001, 0b00001, 0b11110},
	'T': {0b11111, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100},
	'U': {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110},
	'V': {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01010, 0b00100},
	'W': {0b10001, 0b10001, 0b10001, 0b10101, 0b10101, 0b11011, 0b10001},
	'X': {0b10001, 0b10001, 0b01010, 0b00100, 0b01010, 0b10001, 0b10001},
	'Y': {0b10001, 0b10001, 0b01010, 0b00100, 0b00100, 0b00100, 0b00100},
	'Z': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b10000, 0b11111},
}
