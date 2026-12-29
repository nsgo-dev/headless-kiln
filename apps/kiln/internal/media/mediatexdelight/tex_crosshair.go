package mediatexdelight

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

// Supported reticle styles for TexCrosshair and TexCrosshairFile.
const (
	TexCrosshairStyleCross   = "cross"
	TexCrosshairStyleDot     = "dot"
	TexCrosshairStyleCircle  = "circle"
	TexCrosshairStyleChevron = "chevron"
	TexCrosshairStyleShotgun = "shotgun"
	TexCrosshairStyleSniper  = "sniper"
)

const (
	tcrhDefaultSize         = 128
	tcrhMinSize             = 16
	tcrhMaxSize             = 1024
	tcrhDefaultStyle        = TexCrosshairStyleCross
	tcrhDefaultColor        = "#00ff66"
	tcrhDefaultOutlineColor = "#000000"
	tcrhDefaultThickness    = 3.0
	tcrhDefaultOutline      = 1.5
	tcrhDefaultGap          = 8.0
	tcrhDefaultLength       = 18.0
	tcrhDefaultCenterDot    = true
)

// TexCrosshairOptions configures procedural HUD crosshair and tactical reticle synthesis.
type TexCrosshairOptions struct {
	Size         int
	Style        string
	Color        string
	OutlineColor string
	Thickness    float64
	Outline      float64
	Gap          float64
	Length       float64
	CenterDot    bool
}

// DefaultTexCrosshairOptions returns TexCrosshairOptions populated with standard defaults.
func DefaultTexCrosshairOptions() TexCrosshairOptions {
	return TexCrosshairOptions{
		Size:         tcrhDefaultSize,
		Style:        tcrhDefaultStyle,
		Color:        tcrhDefaultColor,
		OutlineColor: tcrhDefaultOutlineColor,
		Thickness:    tcrhDefaultThickness,
		Outline:      tcrhDefaultOutline,
		Gap:          tcrhDefaultGap,
		Length:       tcrhDefaultLength,
		CenterDot:    tcrhDefaultCenterDot,
	}
}

// TexCrosshairReport summarizes a synthesized HUD crosshair reticle texture.
type TexCrosshairReport struct {
	Output       string  `json:"output,omitempty"`
	Size         int     `json:"size"`
	Style        string  `json:"style"`
	Color        string  `json:"color"`
	OutlineColor string  `json:"outlineColor"`
	Thickness    float64 `json:"thickness"`
	Outline      float64 `json:"outline"`
	Gap          float64 `json:"gap"`
	Length       float64 `json:"length"`
	CenterDot    bool    `json:"centerDot"`
	OpaquePixels int     `json:"opaquePixels"`
}

// ListTexCrosshairStyles returns all supported reticle styles in canonical order.
func ListTexCrosshairStyles() []string {
	return []string{
		TexCrosshairStyleCross,
		TexCrosshairStyleDot,
		TexCrosshairStyleCircle,
		TexCrosshairStyleChevron,
		TexCrosshairStyleShotgun,
		TexCrosshairStyleSniper,
	}
}

// ParseTexCrosshairStyle validates and normalizes a reticle style name.
func ParseTexCrosshairStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return tcrhDefaultStyle, nil
	}
	switch s {
	case TexCrosshairStyleCross,
		TexCrosshairStyleDot,
		TexCrosshairStyleCircle,
		TexCrosshairStyleChevron,
		TexCrosshairStyleShotgun,
		TexCrosshairStyleSniper:
		return s, nil
	default:
		return "", fmt.Errorf("media: unknown crosshair style %q (want %s)", raw, strings.Join(ListTexCrosshairStyles(), ", "))
	}
}

// TexCrosshair synthesizes a crisp, sub-pixel anti-aliased SDF HUD crosshair or tactical reticle
// on a transparent (0, 0, 0, 0) square RGBA canvas.
func TexCrosshair(opts TexCrosshairOptions) (*image.NRGBA, TexCrosshairReport, error) {
	size := opts.Size
	if size < tcrhMinSize || size > tcrhMaxSize {
		return nil, TexCrosshairReport{}, fmt.Errorf("media: size must be in [%d, %d], got %d", tcrhMinSize, tcrhMaxSize, size)
	}

	style, err := ParseTexCrosshairStyle(opts.Style)
	if err != nil {
		return nil, TexCrosshairReport{}, err
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = tcrhDefaultColor
	}
	fillRGB, normColor, err := tcrhParseHexRGB(colorStr)
	if err != nil {
		return nil, TexCrosshairReport{}, diag.Usagef("-color: %v", err)
	}

	outlineColorStr := strings.TrimSpace(opts.OutlineColor)
	if outlineColorStr == "" {
		outlineColorStr = tcrhDefaultOutlineColor
	}
	outRGB, normOutColor, err := tcrhParseHexRGB(outlineColorStr)
	if err != nil {
		return nil, TexCrosshairReport{}, diag.Usagef("-outline-color: %v", err)
	}

	if math.IsNaN(opts.Thickness) || math.IsInf(opts.Thickness, 0) || opts.Thickness <= 0 {
		return nil, TexCrosshairReport{}, fmt.Errorf("media: thickness must be > 0, got %v", opts.Thickness)
	}
	if math.IsNaN(opts.Outline) || math.IsInf(opts.Outline, 0) || opts.Outline < 0 {
		return nil, TexCrosshairReport{}, fmt.Errorf("media: outline must be >= 0, got %v", opts.Outline)
	}
	if math.IsNaN(opts.Gap) || math.IsInf(opts.Gap, 0) || opts.Gap < 0 {
		return nil, TexCrosshairReport{}, fmt.Errorf("media: gap must be >= 0, got %v", opts.Gap)
	}
	if math.IsNaN(opts.Length) || math.IsInf(opts.Length, 0) || opts.Length <= 0 {
		return nil, TexCrosshairReport{}, fmt.Errorf("media: length must be > 0, got %v", opts.Length)
	}

	p := tcrhParams{
		size:      float64(size),
		halfSize:  float64(size) * 0.5,
		style:     style,
		thickness: opts.Thickness,
		halfT:     opts.Thickness * 0.5,
		outline:   opts.Outline,
		gap:       opts.Gap,
		length:    opts.Length,
		centerDot: opts.CenterDot,
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx := p.halfSize
	cy := p.halfSize
	opaquePixels := 0

	for y := range size {
		py := (float64(y) + 0.5) - cy
		rowOff := y * img.Stride
		for x := range size {
			px := (float64(x) + 0.5) - cx
			d := tcrhEvalSDF(px, py, p)

			fillCov := tcrhClamp01(0.5 - d)
			var outCov float64
			if p.outline > 0 {
				outCov = tcrhClamp01(0.5 - (d - p.outline))
			} else {
				outCov = fillCov
			}

			a8 := tcrhQuantizeU8(outCov)
			if a8 == 0 {
				continue
			}

			var r8, g8, b8 uint8
			if p.outline > 0 {
				t := fillCov / outCov
				if t > 1 {
					t = 1
				}
				r8 = tcrhQuantizeU8(tcrhLerp(outRGB[0], fillRGB[0], t))
				g8 = tcrhQuantizeU8(tcrhLerp(outRGB[1], fillRGB[1], t))
				b8 = tcrhQuantizeU8(tcrhLerp(outRGB[2], fillRGB[2], t))
			} else {
				r8 = tcrhQuantizeU8(fillRGB[0])
				g8 = tcrhQuantizeU8(fillRGB[1])
				b8 = tcrhQuantizeU8(fillRGB[2])
			}

			off := rowOff + x*4
			img.Pix[off+0] = r8
			img.Pix[off+1] = g8
			img.Pix[off+2] = b8
			img.Pix[off+3] = a8
			opaquePixels++
		}
	}

	report := TexCrosshairReport{
		Size:         size,
		Style:        style,
		Color:        normColor,
		OutlineColor: normOutColor,
		Thickness:    opts.Thickness,
		Outline:      opts.Outline,
		Gap:          opts.Gap,
		Length:       opts.Length,
		CenterDot:    opts.CenterDot,
		OpaquePixels: opaquePixels,
	}
	return img, report, nil
}

// TexCrosshairFile synthesizes a HUD crosshair PNG and writes it atomically to outPath.
func TexCrosshairFile(outPath string, opts TexCrosshairOptions) (TexCrosshairReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCrosshairReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexCrosshair(opts)
	if err != nil {
		return TexCrosshairReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCrosshairReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexCrosshairReport{}, err
	}
	report.Output = outPath
	return report, nil
}

type tcrhParams struct {
	size      float64
	halfSize  float64
	style     string
	thickness float64
	halfT     float64
	outline   float64
	gap       float64
	length    float64
	centerDot bool
}

func tcrhEvalSDF(px, py float64, p tcrhParams) float64 {
	switch p.style {
	case TexCrosshairStyleDot:
		return tcrhEvalDot(px, py, p)
	case TexCrosshairStyleCircle:
		return tcrhEvalCircle(px, py, p)
	case TexCrosshairStyleChevron:
		return tcrhEvalChevron(px, py, p)
	case TexCrosshairStyleShotgun:
		return tcrhEvalShotgun(px, py, p)
	case TexCrosshairStyleSniper:
		return tcrhEvalSniper(px, py, p)
	default: // TexCrosshairStyleCross
		return tcrhEvalCross(px, py, p)
	}
}

func tcrhCenterDotRadius(thickness float64) float64 {
	return math.Max(thickness*0.65, 1.3)
}

// tcrhEvalCross renders 4 orthogonal aiming bars with center gap and optional center dot.
func tcrhEvalCross(px, py float64, p tcrhParams) float64 {
	ax := math.Abs(px)
	ay := math.Abs(py)
	halfLen := p.length * 0.5
	centerOff := p.gap + halfLen

	dHoriz := tcrhSDBox(ax-centerOff, ay, halfLen, p.halfT)
	dVert := tcrhSDBox(ax, ay-centerOff, p.halfT, halfLen)
	d := math.Min(dHoriz, dVert)

	if p.centerDot {
		d = math.Min(d, tcrhSDCircle(px, py, tcrhCenterDotRadius(p.thickness)))
	}
	return d
}

// tcrhEvalDot renders a crisp centered reflex red-dot.
func tcrhEvalDot(px, py float64, p tcrhParams) float64 {
	dotR := math.Max(p.thickness*1.2, 2.0)
	return tcrhSDCircle(px, py, dotR)
}

// tcrhEvalCircle renders a tactical reflex ring with 4 short cardinal ticks and optional center dot.
func tcrhEvalCircle(px, py float64, p tcrhParams) float64 {
	ringR := p.length
	d := tcrhSDRing(px, py, ringR, p.halfT)

	tickLen := math.Max(p.length*0.35, p.thickness*2.0)
	halfTick := tickLen * 0.5
	tickCenter := ringR + halfTick

	ax := math.Abs(px)
	ay := math.Abs(py)
	dTickH := tcrhSDBox(ax-tickCenter, ay, halfTick, p.halfT)
	dTickV := tcrhSDBox(ax, ay-tickCenter, p.halfT, halfTick)
	d = math.Min(d, math.Min(dTickH, dTickV))

	if p.centerDot {
		d = math.Min(d, tcrhSDCircle(px, py, tcrhCenterDotRadius(p.thickness)))
	}
	return d
}

// tcrhEvalChevron renders an ACOG/bow aiming chevron (^) with ballistic rangefinder drop ticks.
func tcrhEvalChevron(px, py float64, p tcrhParams) float64 {
	ax := math.Abs(px)
	legW := p.length * 0.75
	legH := p.length * 0.75

	// Symmetric chevron legs meeting at apex (0, 0) and extending downward.
	d := tcrhSDSegment(ax, py, 0, 0, legW, legH) - p.halfT

	// Rangefinder drop ticks below the chevron.
	step := math.Max(p.gap*0.75, p.thickness*2.2)
	tickHalfT := math.Max(p.halfT*0.7, 0.6)
	widths := [3]float64{legW * 0.55, legW * 0.38, legW * 0.24}
	maxY := p.halfSize - p.outline - tickHalfT - 2.0
	for i, hw := range widths {
		ty := legH + step*float64(i+1)
		if ty > maxY {
			break
		}
		dTick := tcrhSDBox(ax, py-ty, hw, tickHalfT)
		d = math.Min(d, dTick)
	}

	if p.centerDot {
		d = math.Min(d, tcrhSDCircle(px, py, tcrhCenterDotRadius(p.thickness)))
	}
	return d
}

// tcrhEvalShotgun renders a wide 4-arc segmented spread circle with optional center dot.
func tcrhEvalShotgun(px, py float64, p tcrhParams) float64 {
	spreadR := math.Max(p.length, p.gap+p.thickness*2.0)
	// Map all 4 cardinal arcs into the first octant via 8-fold symmetry.
	ax := math.Abs(px)
	ay := math.Abs(py)
	u := math.Max(ax, ay)
	v := math.Min(ax, ay)

	// Gap between adjacent arcs along the diagonals.
	gapAngle := tcrhClamp(p.gap/(2.0*spreadR), 0.14, 0.55)
	halfAperture := math.Pi*0.25 - gapAngle
	if halfAperture < 0.12 {
		halfAperture = 0.12
	}

	scx := math.Cos(halfAperture)
	scy := math.Sin(halfAperture)
	var d float64
	if scy*u < scx*v {
		d = math.Hypot(u-spreadR*scx, v-spreadR*scy) - p.halfT
	} else {
		d = math.Abs(math.Hypot(u, v)-spreadR) - p.halfT
	}

	if p.centerDot {
		d = math.Min(d, tcrhSDCircle(px, py, tcrhCenterDotRadius(p.thickness)))
	}
	return d
}

// tcrhEvalSniper renders full-frame thin hairlines, outer duplex posts, and mil-dot tick marks.
func tcrhEvalSniper(px, py float64, p tcrhParams) float64 {
	ax := math.Abs(px)
	ay := math.Abs(py)

	hairHalfT := math.Max(p.halfT*0.45, 0.5)
	// Full-frame thin hairlines (corners remain far away and completely transparent).
	d := math.Min(ay-hairHalfT, ax-hairHalfT)

	// Outer heavier duplex posts starting beyond the mil-dot region.
	duplexStart := math.Min(math.Max(p.gap+p.length, p.halfSize*0.45), p.halfSize*0.75)
	if duplexStart < p.halfSize-2.0 {
		postLen := p.halfSize - duplexStart
		postHalfLen := postLen * 0.5
		postCenter := duplexStart + postHalfLen
		dPostH := tcrhSDBox(ax-postCenter, ay, postHalfLen, p.halfT)
		dPostV := tcrhSDBox(ax, ay-postCenter, p.halfT, postHalfLen)
		d = math.Min(d, math.Min(dPostH, dPostV))
	}

	// Mil-dot tick marks along horizontal and vertical axes inside the duplex region.
	tickSpacing := math.Max(p.gap, 4.0)
	baseTickHalf := math.Max(p.thickness*1.0, 2.0)
	for i := 1; ; i++ {
		pos := tickSpacing * float64(i)
		if pos >= duplexStart-hairHalfT*2.0 {
			break
		}
		tickHalf := baseTickHalf
		if i%2 == 0 {
			tickHalf = baseTickHalf * 1.35
		}
		dTickX := tcrhSDBox(ax-pos, ay, hairHalfT, tickHalf)
		dTickY := tcrhSDBox(ax, ay-pos, tickHalf, hairHalfT)
		d = math.Min(d, math.Min(dTickX, dTickY))
	}

	if p.centerDot {
		d = math.Min(d, tcrhSDCircle(px, py, math.Max(p.thickness*0.55, 1.1)))
	}
	return d
}

func tcrhSDCircle(px, py, r float64) float64 {
	return math.Hypot(px, py) - r
}

func tcrhSDRing(px, py, radius, halfThick float64) float64 {
	return math.Abs(math.Hypot(px, py)-radius) - halfThick
}

func tcrhSDBox(px, py, bx, by float64) float64 {
	dx := math.Abs(px) - bx
	dy := math.Abs(py) - by
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0)
}

func tcrhSDSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 0 {
		h = tcrhClamp01((pax*bax + pay*bay) / denom)
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func tcrhParseHexRGB(s string) ([3]float64, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	norm := fmt.Sprintf("#%06x", v)
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, norm, nil
}

func tcrhClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrhClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrhLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrhQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcrhClamp01(v) * 255.0))
}
