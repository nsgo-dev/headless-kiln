package mediatexmagic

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

const (
	// DefaultTexHexGridWidth is the default width in pixels.
	DefaultTexHexGridWidth = 256
	// DefaultTexHexGridHeight is the default height in pixels.
	DefaultTexHexGridHeight = 256
	// MinTexHexGridDim is the minimum allowed image dimension in pixels.
	MinTexHexGridDim = 32
	// MaxTexHexGridDim is the maximum allowed image dimension in pixels.
	MaxTexHexGridDim = 4096

	// DefaultTexHexGridStyle is the default hex-grid visual style.
	DefaultTexHexGridStyle = "shield"

	// DefaultTexHexGridCols is the default number of horizontal hex columns.
	DefaultTexHexGridCols = 8
	// DefaultTexHexGridRows is the default number of vertical hex rows.
	DefaultTexHexGridRows = 8
	// MinTexHexGridCols is the minimum allowed horizontal hex column count.
	MinTexHexGridCols = 2
	// MaxTexHexGridCols is the maximum allowed horizontal hex column count.
	MaxTexHexGridCols = 64
	// MinTexHexGridRows is the minimum allowed vertical hex row count.
	MinTexHexGridRows = 2
	// MaxTexHexGridRows is the maximum allowed vertical hex row count.
	MaxTexHexGridRows = 64

	// DefaultTexHexGridLineWidth is the default normalized groove/border width.
	DefaultTexHexGridLineWidth = 0.12
	// DefaultTexHexGridBevel is the default edge bevel/glow falloff width.
	DefaultTexHexGridBevel = 0.15
	// DefaultTexHexGridVariation is the default per-cell brightness/color variation.
	DefaultTexHexGridVariation = 0.25
	// DefaultTexHexGridSeed is the default deterministic RNG seed.
	DefaultTexHexGridSeed = int64(1)
)

const (
	thxgSqrt3     = 1.7320508075688772
	thxgHalfSqrt3 = 0.8660254037844386
)

var thxgStyleNames = []string{"shield", "armor", "honeycomb", "height", "mask"}

// ListTexHexGridStyles returns all supported hex-grid texture styles in canonical order.
func ListTexHexGridStyles() []string {
	out := make([]string, len(thxgStyleNames))
	copy(out, thxgStyleNames)
	return out
}

// ParseTexHexGridStyle validates and normalizes a hex-grid style name.
func ParseTexHexGridStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	for _, name := range thxgStyleNames {
		if s == name {
			return name, nil
		}
	}
	return "", fmt.Errorf("unknown gen tex hexgrid style %q (want %s)", raw, strings.Join(thxgStyleNames, ", "))
}

// TexHexGridOptions configures seamless hexagonal grid texture synthesis.
type TexHexGridOptions struct {
	Width     int
	Height    int
	Style     string
	Cols      int
	Rows      int
	LineWidth float64
	Bevel     float64
	Variation float64
	LineColor string
	CellColor string
	Seed      int64
}

// DefaultTexHexGridOptions returns TexHexGridOptions populated with defaults.
func DefaultTexHexGridOptions() TexHexGridOptions {
	return TexHexGridOptions{
		Width:     DefaultTexHexGridWidth,
		Height:    DefaultTexHexGridHeight,
		Style:     DefaultTexHexGridStyle,
		Cols:      DefaultTexHexGridCols,
		Rows:      DefaultTexHexGridRows,
		LineWidth: DefaultTexHexGridLineWidth,
		Bevel:     DefaultTexHexGridBevel,
		Variation: DefaultTexHexGridVariation,
		Seed:      DefaultTexHexGridSeed,
	}
}

// TexHexGridReport summarizes a synthesized seamless hex-grid texture.
type TexHexGridReport struct {
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Style     string  `json:"style"`
	Cols      int     `json:"cols"`
	Rows      int     `json:"rows"`
	Seed      int64   `json:"seed"`
	MeanLuma  float64 `json:"meanLuma"`
	SeamError float64 `json:"seamError"`
}

type thxgRGB struct {
	r, g, b float64
}

type thxgParams struct {
	width     int
	height    int
	style     string
	cols      int
	rows      int
	lineWidth float64
	bevel     float64
	variation float64
	lineColor thxgRGB
	cellColor thxgRGB
	seed      int64
	aaWidth   float64
}

type thxgSample struct {
	edgeDist float64 // 0 on hex boundary, 1 at hex center
	lx       float64 // local X from hex center (circumradius = 1)
	ly       float64 // local Y from hex center (apothem = sqrt(3)/2)
	nx       float64 // outward unit normal X of nearest hex edge
	ny       float64 // outward unit normal Y of nearest hex edge
	col      int     // wrapped column index [0, cols)
	row      int     // wrapped row index [0, rows)
}

// TexHexGrid synthesizes a seamlessly tileable hexagonal honeycomb, energy-shield,
// beveled armor, heightmap, or edge-mask texture as an opaque NRGBA image.
func TexHexGrid(opts TexHexGridOptions) (*image.NRGBA, TexHexGridReport, error) {
	p, err := thxgResolveParams(opts)
	if err != nil {
		return nil, TexHexGridReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	periodX := float64(p.cols) * 1.5
	periodY := float64(p.rows) * thxgSqrt3

	lumaSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		py := v * periodY
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			px := u * periodX

			s := thxgEvalLattice(px, py, p.cols, p.rows)
			c := thxgShade(p, s)

			var r8, g8, b8 uint8
			if p.style == "height" || p.style == "mask" {
				gray := thxgQuantizeU8(c.r)
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = thxgQuantizeU8(c.r)
				g8 = thxgQuantizeU8(c.g)
				b8 = thxgQuantizeU8(c.b)
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	seamErr := thxgSeamError(img)

	report := TexHexGridReport{
		Width:     p.width,
		Height:    p.height,
		Style:     p.style,
		Cols:      p.cols,
		Rows:      p.rows,
		Seed:      p.seed,
		MeanLuma:  thxgRound6(meanLuma),
		SeamError: thxgRound6(seamErr),
	}
	return img, report, nil
}

// TexHexGridFile synthesizes a seamless hex-grid texture and writes it atomically as PNG.
func TexHexGridFile(outPath string, opts TexHexGridOptions) (TexHexGridReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexHexGridReport{}, fmt.Errorf("gen tex hexgrid: output path is required")
	}
	img, report, err := TexHexGrid(opts)
	if err != nil {
		return TexHexGridReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexHexGridReport{}, fmt.Errorf("gen tex hexgrid: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexHexGridReport{}, fmt.Errorf("gen tex hexgrid: write %s: %w", outPath, err)
	}
	report.Output = outPath
	return report, nil
}

func thxgResolveParams(opts TexHexGridOptions) (thxgParams, error) {
	if opts.Width < MinTexHexGridDim || opts.Width > MaxTexHexGridDim {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: width must be between %d and %d, got %d", MinTexHexGridDim, MaxTexHexGridDim, opts.Width)
	}
	if opts.Height < MinTexHexGridDim || opts.Height > MaxTexHexGridDim {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: height must be between %d and %d, got %d", MinTexHexGridDim, MaxTexHexGridDim, opts.Height)
	}

	styleRaw := opts.Style
	if strings.TrimSpace(styleRaw) == "" {
		styleRaw = DefaultTexHexGridStyle
	}
	style, err := ParseTexHexGridStyle(styleRaw)
	if err != nil {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: %w", err)
	}

	if opts.Cols < MinTexHexGridCols || opts.Cols > MaxTexHexGridCols {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: cols must be between %d and %d, got %d", MinTexHexGridCols, MaxTexHexGridCols, opts.Cols)
	}
	if opts.Rows < MinTexHexGridRows || opts.Rows > MaxTexHexGridRows {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: rows must be between %d and %d, got %d", MinTexHexGridRows, MaxTexHexGridRows, opts.Rows)
	}
	// Ensure cols is even so the alternating flat-top hex columns tile seamlessly across X.
	cols := opts.Cols
	if cols%2 != 0 {
		cols++
	}

	if math.IsNaN(opts.LineWidth) || math.IsInf(opts.LineWidth, 0) || opts.LineWidth <= 0 || opts.LineWidth >= 0.5 {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: line-width must be in (0, 0.5), got %v", opts.LineWidth)
	}
	if math.IsNaN(opts.Bevel) || math.IsInf(opts.Bevel, 0) || opts.Bevel < 0 || opts.Bevel > 0.5 {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: bevel must be in [0, 0.5], got %v", opts.Bevel)
	}
	if math.IsNaN(opts.Variation) || math.IsInf(opts.Variation, 0) || opts.Variation < 0 || opts.Variation > 1 {
		return thxgParams{}, fmt.Errorf("gen tex hexgrid: variation must be in [0, 1], got %v", opts.Variation)
	}

	lineCol, cellCol := thxgDefaultColors(style)
	if strings.TrimSpace(opts.LineColor) != "" {
		parsed, err := thxgParseHex(opts.LineColor)
		if err != nil {
			return thxgParams{}, diag.Usagef("-line-color: %v", err)
		}
		lineCol = parsed
	}
	if strings.TrimSpace(opts.CellColor) != "" {
		parsed, err := thxgParseHex(opts.CellColor)
		if err != nil {
			return thxgParams{}, diag.Usagef("-cell-color: %v", err)
		}
		cellCol = parsed
	}

	// Approximate 1-pixel anti-aliasing width in normalized edgeDist units.
	pxPerHexX := float64(opts.Width) / (float64(cols) * 1.5 / thxgHalfSqrt3)
	pxPerHexY := float64(opts.Height) / (float64(opts.Rows) * 2.0)
	minPx := math.Min(pxPerHexX, pxPerHexY)
	aaWidth := 1.25 / math.Max(minPx, 1.0)
	if aaWidth > 0.12 {
		aaWidth = 0.12
	}

	return thxgParams{
		width:     opts.Width,
		height:    opts.Height,
		style:     style,
		cols:      cols,
		rows:      opts.Rows,
		lineWidth: opts.LineWidth,
		bevel:     opts.Bevel,
		variation: opts.Variation,
		lineColor: lineCol,
		cellColor: cellCol,
		seed:      opts.Seed,
		aaWidth:   aaWidth,
	}, nil
}

func thxgDefaultColors(style string) (lineColor, cellColor thxgRGB) {
	switch style {
	case "shield":
		return thxgRGB{0.17, 0.96, 1.00}, thxgRGB{0.02, 0.05, 0.09}
	case "armor":
		return thxgRGB{0.05, 0.06, 0.08}, thxgRGB{0.24, 0.28, 0.33}
	case "honeycomb":
		return thxgRGB{0.96, 0.77, 0.32}, thxgRGB{0.56, 0.28, 0.03}
	case "height":
		return thxgRGB{0.0, 0.0, 0.0}, thxgRGB{1.0, 1.0, 1.0}
	case "mask":
		return thxgRGB{1.0, 1.0, 1.0}, thxgRGB{0.0, 0.0, 0.0}
	default:
		return thxgRGB{1.0, 1.0, 1.0}, thxgRGB{0.0, 0.0, 0.0}
	}
}

// thxgEvalLattice evaluates the exact periodic flat-top hexagonal lattice at (px, py)
// in [0, cols*1.5) x [0, rows*sqrt(3)). cols must be even.
func thxgEvalLattice(px, py float64, cols, rows int) thxgSample {
	// Sub-grid A: even columns at (c*3.0, r*sqrt(3)).
	cA := int(math.Floor(px/3.0 + 0.5))
	rA := int(math.Floor(py/thxgSqrt3 + 0.5))
	dxA := px - float64(cA)*3.0
	dyA := py - float64(rA)*thxgSqrt3
	distSqA := dxA*dxA + dyA*dyA

	// Sub-grid B: odd columns at (c*3.0 + 1.5, r*sqrt(3) + sqrt(3)/2).
	cB := int(math.Floor((px-1.5)/3.0 + 0.5))
	rB := int(math.Floor((py-thxgHalfSqrt3)/thxgSqrt3 + 0.5))
	dxB := px - (float64(cB)*3.0 + 1.5)
	dyB := py - (float64(rB)*thxgSqrt3 + thxgHalfSqrt3)
	distSqB := dxB*dxB + dyB*dyB

	var lx, ly float64
	var rawCol, rawRow int
	if distSqA <= distSqB {
		lx, ly = dxA, dyA
		rawCol = 2 * cA
		rawRow = rA
	} else {
		lx, ly = dxB, dyB
		rawCol = 2*cB + 1
		rawRow = rB
	}

	col := thxgWrapMod(rawCol, cols)
	row := thxgWrapMod(rawRow, rows)

	// Exact flat-top hexagon distance to nearest edge (apothem = sqrt(3)/2).
	ax := math.Abs(lx)
	ay := math.Abs(ly)
	dVert := ay
	dDiag := ax*thxgHalfSqrt3 + ay*0.5

	var dHex, nx, ny float64
	if dVert >= dDiag {
		dHex = dVert
		nx = 0.0
		if ly >= 0 {
			ny = 1.0
		} else {
			ny = -1.0
		}
	} else {
		dHex = dDiag
		if lx >= 0 {
			nx = thxgHalfSqrt3
		} else {
			nx = -thxgHalfSqrt3
		}
		if ly >= 0 {
			ny = 0.5
		} else {
			ny = -0.5
		}
	}

	edgeDist := 1.0 - dHex/thxgHalfSqrt3
	if edgeDist < 0 {
		edgeDist = 0
	} else if edgeDist > 1 {
		edgeDist = 1
	}

	return thxgSample{
		edgeDist: edgeDist,
		lx:       lx,
		ly:       ly,
		nx:       nx,
		ny:       ny,
		col:      col,
		row:      row,
	}
}

func thxgShade(p thxgParams, s thxgSample) thxgRGB {
	cellR0 := 0.5
	cellR1 := 0.5
	if p.variation > 0 {
		cellR0 = thxgCellHash(s.col, s.row, p.seed, 0)
		cellR1 = thxgCellHash(s.col, s.row, p.seed, 1)
	}
	varSigned := (cellR0 - 0.5) * 2.0 * p.variation

	switch p.style {
	case "shield":
		return thxgShadeShield(p, s, varSigned, cellR1)
	case "armor":
		return thxgShadeArmor(p, s, varSigned, cellR1)
	case "honeycomb":
		return thxgShadeHoneycomb(p, s, varSigned, cellR1)
	case "height":
		v := thxgShadeHeight(p, s, cellR0)
		return thxgRGB{v, v, v}
	case "mask":
		v := thxgShadeMask(p, s)
		return thxgRGB{v, v, v}
	default:
		return thxgRGB{}
	}
}

func thxgShadeShield(p thxgParams, s thxgSample, varSigned, cellR1 float64) thxgRGB {
	lw := p.lineWidth
	aa := p.aaWidth

	// Crisp glowing border + bright inner hot core.
	borderMask := 1.0 - thxgSmoothstep(lw-aa, lw+aa, s.edgeDist)
	coreMask := 1.0 - thxgSmoothstep(lw*0.35, lw*0.75+aa*0.5, s.edgeDist)

	// Soft holographic bloom extending into the cell interior.
	bloomSpan := math.Max(p.bevel*1.8, 0.04)
	bloomT := thxgClamp01((s.edgeDist - lw*0.7) / bloomSpan)
	bloom := math.Exp(-bloomT*3.2) * (1.0 - bloomT)

	// Subtle radial energy pulse inside each cell, uniform when variation == 0.
	pulse := 0.14 + 0.14*varSigned
	if pulse < 0.02 {
		pulse = 0.02
	}
	radial := math.Pow(1.0-s.edgeDist, 1.8)
	interiorGlow := pulse * (0.35 + 0.65*radial)

	// Subtle per-cell shimmer on border intensity when variation > 0.
	borderGain := 1.0 + 0.22*varSigned
	if p.variation > 0 {
		borderGain += (cellR1 - 0.5) * 0.12 * p.variation
	}

	// Compose cell base + interior energy + bloom + border + hot white core.
	c := p.cellColor
	c = thxgAddRGB(c, thxgScaleRGB(p.lineColor, interiorGlow))
	c = thxgAddRGB(c, thxgScaleRGB(p.lineColor, bloom*0.55*borderGain))
	c = thxgLerpRGB(c, thxgScaleRGB(p.lineColor, borderGain), borderMask)
	hotCore := thxgLerpRGB(p.lineColor, thxgRGB{1.0, 1.0, 1.0}, 0.65)
	c = thxgLerpRGB(c, hotCore, coreMask*0.75)

	return thxgClampRGB(c)
}

func thxgShadeArmor(p thxgParams, s thxgSample, varSigned, cellR1 float64) thxgRGB {
	lw := p.lineWidth
	bv := p.bevel
	aa := p.aaWidth

	// Groove vs plate transition.
	plateMask := thxgSmoothstep(lw-aa, lw+aa, s.edgeDist)

	// Bevel ramp across [lw, lw+bv].
	var bevelSlope float64
	if bv > 1e-6 {
		inBevel := (s.edgeDist >= lw-aa) && (s.edgeDist <= lw+bv+aa)
		if inBevel {
			t := thxgClamp01((s.edgeDist - lw) / bv)
			// Smooth bell peaking across the chamfer slope.
			bevelSlope = math.Sin(t * math.Pi)
		}
	}

	// Directional lighting on chamfer: light from top-left (-0.58, -0.72, 0.38).
	// Outward hex edge normal (nx, ny) points down the slope into the groove.
	ndotl := -(s.nx*0.58 + s.ny*0.72)
	bevelLight := bevelSlope * ndotl * 0.42

	// Subtle cell-local brushed metal / carbon weave micro-texture (strictly periodic).
	weave := 0.5*math.Sin(s.lx*28.0+s.ly*14.0) + 0.5*math.Cos(s.lx*14.0-s.ly*28.0)
	micro := weave * 0.035

	// Per-cell metallic tonal variation (zero when variation == 0).
	cellGain := 1.0 + 0.28*varSigned
	tintShift := 0.0
	if p.variation > 0 {
		tintShift = (cellR1 - 0.5) * 0.06 * p.variation
	}

	plate := thxgRGB{
		r: p.cellColor.r*cellGain + micro + bevelLight + tintShift,
		g: p.cellColor.g*cellGain + micro + bevelLight,
		b: p.cellColor.b*cellGain + micro + bevelLight - tintShift,
	}

	// Slight edge AO darkening inside the mortar groove.
	grooveAO := 0.72 + 0.28*thxgClamp01(s.edgeDist/math.Max(lw, 1e-4))
	groove := thxgScaleRGB(p.lineColor, grooveAO)

	c := thxgLerpRGB(groove, plate, plateMask)
	return thxgClampRGB(c)
}

func thxgShadeHoneycomb(p thxgParams, s thxgSample, varSigned, cellR1 float64) thxgRGB {
	lw := p.lineWidth
	bv := p.bevel
	aa := p.aaWidth

	// Wax wall at edgeDist < lw, transitioning through bevel into deep honey interior.
	wallEnd := lw + bv
	waxFactor := 1.0 - thxgSmoothstep(lw*0.75-aa, wallEnd+aa, s.edgeDist)

	// Raised bright wax ridge highlight near edgeDist == 0.
	ridge := 1.0 - thxgSmoothstep(0.0, lw*0.85+aa, s.edgeDist)
	waxCrest := thxgLerpRGB(p.lineColor, thxgRGB{1.0, 0.93, 0.62}, 0.55)
	waxCol := thxgLerpRGB(p.lineColor, waxCrest, ridge*0.7)

	// Honey interior: deeper amber at center, warm golden glow near walls.
	depthT := thxgClamp01((s.edgeDist - lw) / math.Max(1.0-lw, 1e-4))
	deepHoney := thxgScaleRGB(p.cellColor, 0.62)
	warmRim := thxgLerpRGB(p.cellColor, p.lineColor, 0.42)
	honeyCol := thxgLerpRGB(warmRim, deepHoney, math.Pow(depthT, 0.75))

	// Per-cell warm amber variation (zero when variation == 0).
	cellGain := 1.0 + 0.30*varSigned
	warmShift := 0.0
	if p.variation > 0 {
		warmShift = (cellR1 - 0.5) * 0.08 * p.variation
	}
	honeyCol = thxgRGB{
		r: honeyCol.r*cellGain + warmShift,
		g: honeyCol.g*cellGain + warmShift*0.4,
		b: honeyCol.b * cellGain,
	}

	c := thxgLerpRGB(honeyCol, waxCol, waxFactor)
	return thxgClampRGB(c)
}

func thxgShadeHeight(p thxgParams, s thxgSample, cellR0 float64) float64 {
	lw := p.lineWidth
	bv := p.bevel
	aa := p.aaWidth

	var h float64
	if bv > 1e-6 {
		h = thxgSmoothstep(lw, lw+bv, s.edgeDist)
	} else {
		h = thxgSmoothstep(lw-aa, lw+aa, s.edgeDist)
	}

	// Optional per-cell plate height variation (when variation == 0, plate tops are exactly 1.0).
	if p.variation > 0 {
		topScale := 1.0 - cellR0*0.20*p.variation
		h *= topScale
	}
	return thxgClamp01(h)
}

func thxgShadeMask(p thxgParams, s thxgSample) float64 {
	lw := p.lineWidth
	aa := p.aaWidth
	return 1.0 - thxgSmoothstep(lw-aa, lw+aa, s.edgeDist)
}

// thxgSeamError computes normalized RGB mean absolute error across opposite
// horizontal (x=0 vs x=W-1) and vertical (y=0 vs y=H-1) borders.
func thxgSeamError(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	hMAE := hSum / (float64(h) * 3.0 * 255.0)

	vSum := 0.0
	rowBot := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := rowBot + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vMAE := vSum / (float64(w) * 3.0 * 255.0)

	return 0.5 * (hMAE + vMAE)
}

// thxgCellHash returns a deterministic value in [0, 1] for (col, row, seed, channel).
func thxgCellHash(col, row int, seed int64, channel uint64) float64 {
	h := uint64(seed) ^ (channel * 0x9E3779B97F4A7C15)
	h ^= uint64(int64(col)) * 0xBF58476D1CE4E5B9
	h ^= uint64(int64(row)) * 0x94D049BB133111EB
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func thxgWrapMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thxgParseHex(raw string) (thxgRGB, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return thxgRGB{}, fmt.Errorf("expected #RRGGBB color, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return thxgRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return thxgRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func thxgSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := thxgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func thxgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func thxgClampRGB(c thxgRGB) thxgRGB {
	return thxgRGB{
		r: thxgClamp01(c.r),
		g: thxgClamp01(c.g),
		b: thxgClamp01(c.b),
	}
}

func thxgAddRGB(a, b thxgRGB) thxgRGB {
	return thxgRGB{a.r + b.r, a.g + b.g, a.b + b.b}
}

func thxgScaleRGB(c thxgRGB, s float64) thxgRGB {
	return thxgRGB{c.r * s, c.g * s, c.b * s}
}

func thxgLerpRGB(a, b thxgRGB, t float64) thxgRGB {
	t = thxgClamp01(t)
	return thxgRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func thxgQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func thxgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
