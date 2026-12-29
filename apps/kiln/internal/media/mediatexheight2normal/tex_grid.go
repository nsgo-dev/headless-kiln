package mediatexheight2normal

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

// TexGridMode names a procedural grid, blueprint, radar, or HUD reticle mode.
type TexGridMode string

const (
	TexGridModeCartesian TexGridMode = "cartesian"
	TexGridModeBlueprint TexGridMode = "blueprint"
	TexGridModePolar     TexGridMode = "polar"
	TexGridModeIsometric TexGridMode = "isometric"
	TexGridModeReticle   TexGridMode = "reticle"
)

const (
	DefaultTexGridMode         = TexGridModeCartesian
	DefaultTexGridWidth        = 512
	DefaultTexGridHeight       = 512
	MinTexGridDim              = 16
	MaxTexGridDim              = 4096
	DefaultTexGridCells        = 8
	MinTexGridCells            = 1
	MaxTexGridCells            = 128
	DefaultTexGridSubdivisions = 4
	MinTexGridSubdivisions     = 1
	MaxTexGridSubdivisions     = 32
	DefaultTexGridLineWidth    = 2.0
	MinTexGridLineWidth        = 0.25
	MaxTexGridLineWidth        = 64.0
	DefaultTexGridMinorWidth   = 1.0
	MinTexGridMinorWidth       = 0.0
	MaxTexGridMinorWidth       = 32.0
	DefaultTexGridGlow         = 0.0
	MinTexGridGlow             = 0.0
	MaxTexGridGlow             = 16.0
)

const (
	tgrdGridInf   = 1e18
	tgrdGridSqrt3 = 1.732050807568877293527446341505872367
)

// ListTexGridModes returns all supported texgrid modes in canonical order.
func ListTexGridModes() []string {
	return []string{
		string(TexGridModeCartesian),
		string(TexGridModeBlueprint),
		string(TexGridModePolar),
		string(TexGridModeIsometric),
		string(TexGridModeReticle),
	}
}

// ParseTexGridMode validates and normalizes a texgrid mode name.
func ParseTexGridMode(raw string) (TexGridMode, error) {
	m := TexGridMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGridModeCartesian, TexGridModeBlueprint, TexGridModePolar, TexGridModeIsometric, TexGridModeReticle:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex grid mode %q (want %s)", raw, strings.Join(ListTexGridModes(), ", "))
	}
}

// TexGridOptions configures GenerateTexGrid and GenerateTexGridFile.
// Zero-value fields use defaults; set MinorWidthSet to explicitly pass MinorWidth=0.
type TexGridOptions struct {
	Width         int
	Height        int
	Mode          TexGridMode
	Cells         int
	Subdivisions  int
	LineWidth     float64
	MinorWidth    float64
	MinorWidthSet bool
	Glow          float64
	BgColor       string
	MajorColor    string
	MinorColor    string
	Transparent   bool
}

// DefaultTexGridOptions returns TexGridOptions populated with defaults.
func DefaultTexGridOptions() TexGridOptions {
	return TexGridOptions{
		Width:         DefaultTexGridWidth,
		Height:        DefaultTexGridHeight,
		Mode:          DefaultTexGridMode,
		Cells:         DefaultTexGridCells,
		Subdivisions:  DefaultTexGridSubdivisions,
		LineWidth:     DefaultTexGridLineWidth,
		MinorWidth:    DefaultTexGridMinorWidth,
		MinorWidthSet: true,
		Glow:          DefaultTexGridGlow,
		Transparent:   false,
	}
}

// TexGridReport summarizes a generated procedural tech-grid, blueprint, polar radar, or reticle texture.
type TexGridReport struct {
	Output       string  `json:"output,omitempty"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Mode         string  `json:"mode"`
	Cells        int     `json:"cells"`
	Subdivisions int     `json:"subdivisions"`
	LineWidth    float64 `json:"lineWidth"`
	MinorWidth   float64 `json:"minorWidth"`
	Glow         float64 `json:"glow"`
	Transparent  bool    `json:"transparent"`
	LineCoverage float64 `json:"lineCoverage"`
}

type tgrdGridRGBA struct {
	r, g, b, a float64
}

type tgrdGridParams struct {
	width        int
	height       int
	mode         TexGridMode
	cells        int
	subdivisions int
	lineWidth    float64
	minorWidth   float64
	glow         float64
	bg           tgrdGridRGBA
	major        tgrdGridRGBA
	minor        tgrdGridRGBA
	transparent  bool
}

// GenerateTexGrid synthesizes an anti-aliased procedural game-dev grid, blueprint,
// polar radar, isometric diamond grid, or HUD targeting reticle texture.
func GenerateTexGrid(opts TexGridOptions) (*image.NRGBA, TexGridReport, error) {
	p, err := tgrdGridResolve(opts)
	if err != nil {
		return nil, TexGridReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	nonBgCount := 0

	for y := range p.height {
		py := float64(y) + 0.5
		rowOff := y * img.Stride
		for x := range p.width {
			px := float64(x) + 0.5
			dMajor, dMinor := tgrdGridEvalDist(p, px, py)

			majorCov := tgrdGridStrokeCov(dMajor, p.lineWidth)
			minorCov := 0.0
			if p.minorWidth > 0 {
				minorCov = tgrdGridStrokeCov(dMinor, p.minorWidth)
			}

			glowCov := 0.0
			if p.glow > 0 {
				outDist := math.Max(0.0, dMajor-p.lineWidth*0.5)
				if outDist < p.glow*3.5 {
					glowCov = 0.65 * math.Exp(-2.2*outDist/p.glow)
				}
			}

			if majorCov > 0.02 || minorCov > 0.02 || glowCov > 0.02 {
				nonBgCount++
			}

			col := p.bg
			if minorCov > 0 {
				col = tgrdGridBlendOver(col, tgrdGridRGBA{
					r: p.minor.r,
					g: p.minor.g,
					b: p.minor.b,
					a: p.minor.a * minorCov,
				})
			}
			if glowCov > 0 {
				col = tgrdGridBlendOver(col, tgrdGridRGBA{
					r: p.major.r,
					g: p.major.g,
					b: p.major.b,
					a: p.major.a * glowCov,
				})
			}
			if majorCov > 0 {
				col = tgrdGridBlendOver(col, tgrdGridRGBA{
					r: p.major.r,
					g: p.major.g,
					b: p.major.b,
					a: p.major.a * majorCov,
				})
			}

			o := rowOff + x*4
			img.Pix[o+0] = tgrdGridQuantizeU8(col.r)
			img.Pix[o+1] = tgrdGridQuantizeU8(col.g)
			img.Pix[o+2] = tgrdGridQuantizeU8(col.b)
			img.Pix[o+3] = tgrdGridQuantizeU8(col.a)
		}
	}

	totalPx := float64(p.width * p.height)
	report := TexGridReport{
		Width:        p.width,
		Height:       p.height,
		Mode:         string(p.mode),
		Cells:        p.cells,
		Subdivisions: p.subdivisions,
		LineWidth:    p.lineWidth,
		MinorWidth:   p.minorWidth,
		Glow:         p.glow,
		Transparent:  p.transparent,
		LineCoverage: tgrdGridRound6(float64(nonBgCount) / totalPx),
	}
	return img, report, nil
}

// GenerateTexGridFile generates a procedural grid or reticle texture and writes it atomically as PNG.
func GenerateTexGridFile(outPath string, opts TexGridOptions) (TexGridReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGridReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGrid(opts)
	if err != nil {
		return TexGridReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGridReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGridReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tgrdGridResolve(opts TexGridOptions) (tgrdGridParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGridMode
	}
	mode, err := ParseTexGridMode(string(mode))
	if err != nil {
		return tgrdGridParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexGridWidth
	}
	if w < MinTexGridDim || w > MaxTexGridDim {
		return tgrdGridParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGridDim, MaxTexGridDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGridHeight
	}
	if h < MinTexGridDim || h > MaxTexGridDim {
		return tgrdGridParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGridDim, MaxTexGridDim, h)
	}

	cells := opts.Cells
	if cells == 0 {
		cells = DefaultTexGridCells
	}
	if cells < MinTexGridCells || cells > MaxTexGridCells {
		return tgrdGridParams{}, fmt.Errorf("media: cells must be between %d and %d, got %d", MinTexGridCells, MaxTexGridCells, cells)
	}

	subs := opts.Subdivisions
	if subs == 0 {
		subs = DefaultTexGridSubdivisions
	}
	if subs < MinTexGridSubdivisions || subs > MaxTexGridSubdivisions {
		return tgrdGridParams{}, fmt.Errorf("media: subdivisions must be between %d and %d, got %d", MinTexGridSubdivisions, MaxTexGridSubdivisions, subs)
	}

	lineW := opts.LineWidth
	if lineW == 0 {
		lineW = DefaultTexGridLineWidth
	}
	if math.IsNaN(lineW) || math.IsInf(lineW, 0) || lineW < MinTexGridLineWidth || lineW > MaxTexGridLineWidth {
		return tgrdGridParams{}, fmt.Errorf("media: line-width must be between %g and %g, got %v", MinTexGridLineWidth, MaxTexGridLineWidth, lineW)
	}

	minorW := opts.MinorWidth
	if !opts.MinorWidthSet && minorW == 0 {
		minorW = DefaultTexGridMinorWidth
	}
	if math.IsNaN(minorW) || math.IsInf(minorW, 0) || minorW < MinTexGridMinorWidth || minorW > MaxTexGridMinorWidth {
		return tgrdGridParams{}, fmt.Errorf("media: minor-width must be between %g and %g, got %v", MinTexGridMinorWidth, MaxTexGridMinorWidth, minorW)
	}

	glow := opts.Glow
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinTexGridGlow || glow > MaxTexGridGlow {
		return tgrdGridParams{}, fmt.Errorf("media: glow must be between %g and %g, got %v", MinTexGridGlow, MaxTexGridGlow, glow)
	}

	defBg, defMajor, defMinor := tgrdGridModePalette(mode)

	var bg tgrdGridRGBA
	if opts.Transparent {
		bg = tgrdGridRGBA{0, 0, 0, 0}
	} else {
		bgStr := strings.TrimSpace(opts.BgColor)
		if bgStr == "" {
			bgStr = defBg
		}
		bg, err = tgrdGridParseHex(bgStr)
		if err != nil {
			return tgrdGridParams{}, diag.Usagef("-bg-color: %v", err)
		}
	}

	majorStr := strings.TrimSpace(opts.MajorColor)
	if majorStr == "" {
		majorStr = defMajor
	}
	major, err := tgrdGridParseHex(majorStr)
	if err != nil {
		return tgrdGridParams{}, diag.Usagef("-major: %v", err)
	}

	minorStr := strings.TrimSpace(opts.MinorColor)
	if minorStr == "" {
		minorStr = defMinor
	}
	minor, err := tgrdGridParseHex(minorStr)
	if err != nil {
		return tgrdGridParams{}, diag.Usagef("-minor: %v", err)
	}

	return tgrdGridParams{
		width:        w,
		height:       h,
		mode:         mode,
		cells:        cells,
		subdivisions: subs,
		lineWidth:    lineW,
		minorWidth:   minorW,
		glow:         glow,
		bg:           bg,
		major:        major,
		minor:        minor,
		transparent:  opts.Transparent,
	}, nil
}

func tgrdGridModePalette(mode TexGridMode) (bg, major, minor string) {
	switch mode {
	case TexGridModeBlueprint:
		return "#0B2545FF", "#E2F1FFFF", "#2B5B8AFF"
	case TexGridModePolar:
		return "#071612FF", "#22C55EFF", "#134E2EFF"
	case TexGridModeIsometric:
		return "#141923FF", "#F59E0BFF", "#4B3618FF"
	case TexGridModeReticle:
		return "#0A0F18FF", "#38BDF8FF", "#1E4E6EFF"
	default: // TexGridModeCartesian
		return "#141923FF", "#38BDF8FF", "#1E3A5FFF"
	}
}

func tgrdGridEvalDist(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	switch p.mode {
	case TexGridModeBlueprint:
		return tgrdGridEvalBlueprint(p, px, py)
	case TexGridModePolar:
		return tgrdGridEvalPolar(p, px, py)
	case TexGridModeIsometric:
		return tgrdGridEvalIsometric(p, px, py)
	case TexGridModeReticle:
		return tgrdGridEvalReticle(p, px, py)
	default:
		return tgrdGridEvalCartesian(p, px, py)
	}
}

// tgrdGridEvalCartesian evaluates a square major/minor grid with crosshair ticks at major intersections.
func tgrdGridEvalCartesian(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	cellW := float64(p.width) / float64(p.cells)
	cellH := float64(p.height) / float64(p.cells)

	dxMaj := tgrdGridPeriodicDist(px, cellW)
	dyMaj := tgrdGridPeriodicDist(py, cellH)
	dMajor = math.Min(dxMaj, dyMaj)

	// Add crisp crosshair accent arms at major intersections.
	tickLen := math.Min(cellW, cellH) * 0.14
	if minTick := p.lineWidth * 2.5; tickLen < minTick {
		tickLen = minTick
	}
	if maxTick := math.Min(cellW, cellH) * 0.35; tickLen > maxTick {
		tickLen = maxTick
	}
	dTickH := math.Hypot(math.Max(0.0, dxMaj-tickLen), dyMaj)
	dTickV := math.Hypot(dxMaj, math.Max(0.0, dyMaj-tickLen))
	// Slightly thicken intersection crosshairs relative to standard major lines.
	dTick := math.Min(dTickH, dTickV) - p.lineWidth*0.25
	if dTick < 0 {
		dTick = 0
	}
	if dTick < dMajor {
		dMajor = dTick
	}

	dMinor = tgrdGridInf
	if p.subdivisions > 1 {
		subW := cellW / float64(p.subdivisions)
		subH := cellH / float64(p.subdivisions)
		dxMin := tgrdGridPeriodicDist(px, subW)
		dyMin := tgrdGridPeriodicDist(py, subH)
		dMinor = math.Min(dxMin, dyMin)
	}
	return dMajor, dMinor
}

// tgrdGridEvalBlueprint evaluates an engineering blueprint grid with double border frame and corner registration marks.
func tgrdGridEvalBlueprint(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	wf := float64(p.width)
	hf := float64(p.height)
	cx := wf * 0.5
	cy := hf * 0.5
	minDim := math.Min(wf, hf)

	margin := math.Max(6.0, minDim*0.035)
	gap := math.Max(3.0, p.lineWidth*2.2)
	if margin+gap >= minDim*0.4 {
		margin = minDim * 0.1
		gap = minDim * 0.05
	}

	outerHX := cx - margin
	outerHY := cy - margin
	innerHX := outerHX - gap
	innerHY := outerHY - gap

	dx := px - cx
	dy := py - cy
	qx := math.Abs(dx)
	qy := math.Abs(dy)

	dOuter := math.Abs(tgrdGridBoxDist(qx, qy, outerHX, outerHY))
	dInnerSigned := tgrdGridBoxDist(qx, qy, innerHX, innerHY)
	dInner := math.Abs(dInnerSigned)
	dMajor = math.Min(dOuter, dInner)

	// Corner registration L-marks and corner crosshairs in the border margin.
	regLen := math.Max(4.0, math.Min(margin*0.7, minDim*0.04))
	regInset := margin * 0.5
	regX := cx - regInset
	regY := cy - regInset
	dRegH := tgrdGridSegDist(qx, qy, regX-regLen, regY, regX, regY)
	dRegV := tgrdGridSegDist(qx, qy, regX, regY-regLen, regX, regY)
	dMajor = math.Min(dMajor, math.Min(dRegH, dRegV))

	// Grid lines strictly inside the inner blueprint frame.
	dMinor = tgrdGridInf
	if dInnerSigned <= 0 {
		innerW := 2.0 * innerHX
		innerH := 2.0 * innerHY
		lx := px - (cx - innerHX)
		ly := py - (cy - innerHY)

		cellW := innerW / float64(p.cells)
		cellH := innerH / float64(p.cells)
		dGridMaj := math.Min(tgrdGridPeriodicDist(lx, cellW), tgrdGridPeriodicDist(ly, cellH))
		dMajor = math.Min(dMajor, dGridMaj)

		if p.subdivisions > 1 {
			subW := cellW / float64(p.subdivisions)
			subH := cellH / float64(p.subdivisions)
			dMinor = math.Min(tgrdGridPeriodicDist(lx, subW), tgrdGridPeriodicDist(ly, subH))
		}
	}
	return dMajor, dMinor
}

// tgrdGridEvalPolar evaluates concentric range rings, radial spokes, and a center crosshair.
func tgrdGridEvalPolar(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	cx := float64(p.width) * 0.5
	cy := float64(p.height) * 0.5
	maxR := 0.46 * math.Min(float64(p.width), float64(p.height))

	dx := px - cx
	dy := py - cy
	r := math.Hypot(dx, dy)
	theta := math.Atan2(dy, dx)

	ringStep := maxR / float64(p.cells)
	kMaj := math.Round(r / ringStep)
	if kMaj < 1 {
		kMaj = 1
	}
	if kMaj > float64(p.cells) {
		kMaj = float64(p.cells)
	}
	dMajor = math.Abs(r - kMaj*ringStep)

	// 4 cardinal spokes as major lines clipped to maxR.
	dMajor = math.Min(dMajor, tgrdGridRadialSpokesDist(r, theta, maxR, 4))

	// Center crosshair accent.
	crossLen := math.Max(4.0, math.Min(ringStep*0.45, maxR*0.18))
	dCrossH := tgrdGridSegDist(dx, dy, -crossLen, 0, crossLen, 0)
	dCrossV := tgrdGridSegDist(dx, dy, 0, -crossLen, 0, crossLen)
	dMajor = math.Min(dMajor, math.Min(dCrossH, dCrossV))

	dMinor = tgrdGridInf
	if p.subdivisions > 1 {
		minorStep := ringStep / float64(p.subdivisions)
		kMin := math.Round(r / minorStep)
		if kMin < 1 {
			kMin = 1
		}
		if kMin > float64(p.cells*p.subdivisions) {
			kMin = float64(p.cells * p.subdivisions)
		}
		dMinRing := math.Abs(r - kMin*minorStep)
		dMinSpoke := tgrdGridRadialSpokesDist(r, theta, maxR, 4*p.subdivisions)
		dMinor = math.Min(dMinRing, dMinSpoke)
	}
	return dMajor, dMinor
}

// tgrdGridEvalIsometric evaluates a 30-degree isometric diamond grid using exact unit-normal projections.
func tgrdGridEvalIsometric(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	cx := float64(p.width) * 0.5
	cy := float64(p.height) * 0.5
	dx := px - cx
	dy := py - cy

	// Unit normals for lines at +30 deg and -30 deg from horizontal.
	const ny = tgrdGridSqrt3 * 0.5
	p1 := 0.5*dx + ny*dy
	p2 := 0.5*dx - ny*dy

	spacing := math.Min(float64(p.width), float64(p.height)) / float64(p.cells)
	dMajor = math.Min(tgrdGridPeriodicDist(p1, spacing), tgrdGridPeriodicDist(p2, spacing))

	dMinor = tgrdGridInf
	if p.subdivisions > 1 {
		subSpacing := spacing / float64(p.subdivisions)
		dMinor = math.Min(tgrdGridPeriodicDist(p1, subSpacing), tgrdGridPeriodicDist(p2, subSpacing))
	}
	return dMajor, dMinor
}

// tgrdGridEvalReticle evaluates a sci-fi HUD targeting reticle with segmented outer arcs,
// radial tick marks, cardinal crosshairs, center dot, and corner framing brackets.
func tgrdGridEvalReticle(p tgrdGridParams, px, py float64) (dMajor, dMinor float64) {
	wf := float64(p.width)
	hf := float64(p.height)
	cx := wf * 0.5
	cy := hf * 0.5
	minDim := math.Min(wf, hf)

	dx := px - cx
	dy := py - cy
	qx := math.Abs(dx)
	qy := math.Abs(dy)
	r := math.Hypot(dx, dy)
	theta := math.Atan2(dy, dx)

	outerR := minDim * 0.34
	innerR := outerR * 0.62

	// 4 segmented outer arcs centered at 45, 135, 225, 315 degrees (symmetric in quadrant (qx, qy)).
	const arcCenter = math.Pi * 0.25
	const arcHalfSpan = math.Pi * 0.17 // ~61 degrees per quadrant arc
	dMajor = tgrdGridArcDist(qx, qy, outerR, arcCenter, arcHalfSpan)

	// Center targeting dot (filled circle).
	dotR := math.Max(1.5, p.lineWidth*1.1)
	dDot := math.Max(0.0, r-dotR)
	dMajor = math.Min(dMajor, dDot)

	// Cardinal axis arms outside center gap.
	armStart := outerR * 0.24
	armEnd := outerR * 1.16
	dArmH := tgrdGridSegDist(qx, qy, armStart, 0, armEnd, 0)
	dArmV := tgrdGridSegDist(qx, qy, 0, armStart, 0, armEnd)
	dMajor = math.Min(dMajor, math.Min(dArmH, dArmV))

	// 4 L-shaped corner framing brackets.
	bx := minDim * 0.43
	by := minDim * 0.43
	armLen := minDim * 0.10
	dBrkH := tgrdGridSegDist(qx, qy, bx-armLen, by, bx, by)
	dBrkV := tgrdGridSegDist(qx, qy, bx, by-armLen, bx, by)
	dMajor = math.Min(dMajor, math.Min(dBrkH, dBrkV))

	// Minor details: inner thin ring, radial graduation ticks around outerR, and cardinal hash marks.
	dMinor = math.Abs(r - innerR)

	tickCount := p.cells * 4
	if tickCount < 8 {
		tickCount = 8
	}
	tickIn := outerR * 0.84
	tickOut := outerR * 0.93
	dRadTick := tgrdGridRadialTickDist(r, theta, tickIn, tickOut, tickCount)
	dMinor = math.Min(dMinor, dRadTick)

	if p.subdivisions > 0 {
		hashCount := p.subdivisions
		hashHalf := math.Max(2.0, minDim*0.014)
		span := (outerR*0.92 - armStart)
		step := span / float64(hashCount+1)
		for i := 1; i <= hashCount; i++ {
			pos := armStart + step*float64(i)
			dHashH := tgrdGridSegDist(qx, qy, pos, -hashHalf, pos, hashHalf)
			dHashV := tgrdGridSegDist(qx, qy, -hashHalf, pos, hashHalf, pos)
			dMinor = math.Min(dMinor, math.Min(dHashH, dHashV))
		}
	}

	return dMajor, dMinor
}

// tgrdGridRadialSpokesDist returns the Euclidean distance to the nearest of n evenly spaced
// radial segments from radius 0 to maxR.
func tgrdGridRadialSpokesDist(r, theta, maxR float64, n int) float64 {
	if n < 1 {
		return tgrdGridInf
	}
	sector := 2.0 * math.Pi / float64(n)
	a := math.Mod(theta+2.0*math.Pi, sector)
	da := math.Min(a, sector-a)
	u := r * math.Cos(da)
	v := r * math.Sin(da)
	if u < 0 {
		return r
	}
	return math.Hypot(math.Max(0.0, u-maxR), v)
}

// tgrdGridRadialTickDist returns the Euclidean distance to the nearest of n radial tick segments
// spanning [rIn, rOut].
func tgrdGridRadialTickDist(r, theta, rIn, rOut float64, n int) float64 {
	if n < 1 {
		return tgrdGridInf
	}
	sector := 2.0 * math.Pi / float64(n)
	a := math.Mod(theta+2.0*math.Pi, sector)
	da := math.Min(a, sector-a)
	u := r * math.Cos(da)
	v := r * math.Sin(da)
	clampedU := u
	if clampedU < rIn {
		clampedU = rIn
	} else if clampedU > rOut {
		clampedU = rOut
	}
	return math.Hypot(u-clampedU, v)
}

// tgrdGridArcDist computes the exact Euclidean distance from (dx, dy) to a circular arc
// of given radius, center angle, and angular half-span.
func tgrdGridArcDist(dx, dy, radius, centerAngle, halfSpan float64) float64 {
	ca := math.Cos(centerAngle)
	sa := math.Sin(centerAngle)
	rx := dx*ca + dy*sa
	ry := math.Abs(-dx*sa + dy*ca)

	scx := math.Cos(halfSpan)
	scy := math.Sin(halfSpan)
	if rx*scy > ry*scx {
		return math.Abs(math.Hypot(rx, ry) - radius)
	}
	return math.Hypot(rx-radius*scx, ry-radius*scy)
}

// tgrdGridBoxDist computes the signed distance to an axis-aligned box [-hx, hx] x [-hy, hy].
func tgrdGridBoxDist(qx, qy, hx, hy float64) float64 {
	dx := qx - hx
	dy := qy - hy
	out := math.Hypot(math.Max(dx, 0.0), math.Max(dy, 0.0))
	in := math.Min(math.Max(dx, dy), 0.0)
	return out + in
}

// tgrdGridSegDist computes the exact Euclidean distance from (px, py) to segment (ax, ay)-(bx, by).
func tgrdGridSegDist(px, py, ax, ay, bx, by float64) float64 {
	pax := px - ax
	pay := py - ay
	bax := bx - ax
	bay := by - ay
	denom := bax*bax + bay*bay
	if denom <= 1e-12 {
		return math.Hypot(pax, pay)
	}
	h := tgrdGridClamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func tgrdGridPeriodicDist(val, period float64) float64 {
	if period <= 0 {
		return tgrdGridInf
	}
	m := math.Mod(val, period)
	if m < 0 {
		m += period
	}
	return math.Min(m, period-m)
}

func tgrdGridStrokeCov(dist, width float64) float64 {
	if width <= 0 || dist >= tgrdGridInf*0.5 {
		return 0
	}
	if width < 1.0 {
		return width * (1.0 - tgrdGridSmoothstep(0.0, 1.0, dist))
	}
	hw := width * 0.5
	return 1.0 - tgrdGridSmoothstep(hw-0.5, hw+0.5, dist)
}

// tgrdGridBlendOver composites straight-alpha src over straight-alpha dst (Porter-Duff source-over).
func tgrdGridBlendOver(dst, src tgrdGridRGBA) tgrdGridRGBA {
	sa := tgrdGridClamp01(src.a)
	if sa <= 0 {
		return dst
	}
	da := tgrdGridClamp01(dst.a)
	outA := sa + da*(1.0-sa)
	if outA <= 1e-9 {
		return tgrdGridRGBA{0, 0, 0, 0}
	}
	invA := 1.0 / outA
	return tgrdGridRGBA{
		r: tgrdGridClamp01((src.r*sa + dst.r*da*(1.0-sa)) * invA),
		g: tgrdGridClamp01((src.g*sa + dst.g*da*(1.0-sa)) * invA),
		b: tgrdGridClamp01((src.b*sa + dst.b*da*(1.0-sa)) * invA),
		a: tgrdGridClamp01(outA),
	}
}

// tgrdGridParseHex parses #RGB, #RGBA, #RRGGBB, or #RRGGBBAA (with or without leading #).
func tgrdGridParseHex(s string) (tgrdGridRGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], 'F', 'F'})
	case 4:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], raw[3], raw[3]})
	case 6:
		raw += "FF"
	case 8:
	default:
		return tgrdGridRGBA{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tgrdGridRGBA{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tgrdGridRGBA{
		r: float64((v>>24)&0xff) / 255.0,
		g: float64((v>>16)&0xff) / 255.0,
		b: float64((v>>8)&0xff) / 255.0,
		a: float64(v&0xff) / 255.0,
	}, nil
}

func tgrdGridSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrdGridClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgrdGridClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgrdGridQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tgrdGridClamp01(v) * 255.0))
}

func tgrdGridRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
