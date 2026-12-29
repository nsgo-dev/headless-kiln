package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexCircuitPreset names a built-in PCB / sci-fi circuit palette preset.
type TexCircuitPreset string

const (
	TexCircuitPresetPCBGreen    TexCircuitPreset = "pcb-green"
	TexCircuitPresetCyberCyan   TexCircuitPreset = "cyber-cyan"
	TexCircuitPresetCrimsonCore TexCircuitPreset = "crimson-core"
	TexCircuitPresetGoldWafer   TexCircuitPreset = "gold-wafer"
	TexCircuitPresetBlueprint   TexCircuitPreset = "blueprint"
)

const (
	DefaultTexCircuitPreset     = TexCircuitPresetPCBGreen
	DefaultTexCircuitWidth      = 512
	DefaultTexCircuitHeight     = 512
	MinTexCircuitDim            = 16
	MaxTexCircuitDim            = 4096
	DefaultTexCircuitGrid       = 24
	MinTexCircuitGrid           = 8
	MaxTexCircuitGrid           = 128
	DefaultTexCircuitDensity    = 0.7
	MinTexCircuitDensity        = 0.1
	MaxTexCircuitDensity        = 1.0
	DefaultTexCircuitTraceWidth = 2.5
	MinTexCircuitTraceWidth     = 0.8
	MaxTexCircuitTraceWidth     = 16.0
	DefaultTexCircuitChips      = 4
	MinTexCircuitChips          = 0
	MaxTexCircuitChips          = 32
	DefaultTexCircuitGlow       = 0.0
	MinTexCircuitGlow           = 0.0
	MaxTexCircuitGlow           = 12.0
	DefaultTexCircuitSeed       = int64(1)
)

const tcrcDistInf = float32(1e9)

// ListTexCircuitPresets returns all supported circuit presets in canonical order.
func ListTexCircuitPresets() []string {
	return []string{
		string(TexCircuitPresetPCBGreen),
		string(TexCircuitPresetCyberCyan),
		string(TexCircuitPresetCrimsonCore),
		string(TexCircuitPresetGoldWafer),
		string(TexCircuitPresetBlueprint),
	}
}

// ParseTexCircuitPreset validates and normalizes a circuit preset name.
func ParseTexCircuitPreset(raw string) (TexCircuitPreset, error) {
	p := TexCircuitPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCircuitPresetPCBGreen,
		TexCircuitPresetCyberCyan,
		TexCircuitPresetCrimsonCore,
		TexCircuitPresetGoldWafer,
		TexCircuitPresetBlueprint:
		return p, nil
	default:
		return "", fmt.Errorf("unknown circuit preset %q (want %s)", raw, strings.Join(ListTexCircuitPresets(), ", "))
	}
}

// TexCircuitOptions configures GenerateTexCircuit and GenerateTexCircuitFile.
// Zero-value fields use defaults; set the corresponding *Set boolean when
// explicitly passing zero for Density, TraceWidth, Chips, or Seed.
type TexCircuitOptions struct {
	Width         int
	Height        int
	Preset        TexCircuitPreset
	Grid          int
	Density       float64
	DensitySet    bool
	TraceWidth    float64
	TraceWidthSet bool
	Chips         int
	ChipsSet      bool
	Glow          float64
	BgColor       string
	TraceColor    string
	PadColor      string
	HeightMap     bool
	Seed          int64
	SeedSet       bool
}

// DefaultTexCircuitOptions returns TexCircuitOptions populated with defaults.
func DefaultTexCircuitOptions() TexCircuitOptions {
	return TexCircuitOptions{
		Width:         DefaultTexCircuitWidth,
		Height:        DefaultTexCircuitHeight,
		Preset:        DefaultTexCircuitPreset,
		Grid:          DefaultTexCircuitGrid,
		Density:       DefaultTexCircuitDensity,
		DensitySet:    true,
		TraceWidth:    DefaultTexCircuitTraceWidth,
		TraceWidthSet: true,
		Chips:         DefaultTexCircuitChips,
		ChipsSet:      true,
		Glow:          DefaultTexCircuitGlow,
		HeightMap:     false,
		Seed:          DefaultTexCircuitSeed,
		SeedSet:       true,
	}
}

// TexCircuitReport summarizes a generated seamless procedural PCB / sci-fi circuit texture.
type TexCircuitReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Grid             int     `json:"grid"`
	TracesRouted     int     `json:"tracesRouted"`
	ViasPlaced       int     `json:"viasPlaced"`
	ChipsPlaced      int     `json:"chipsPlaced"`
	TraceCoverage    float64 `json:"traceCoverage"`
	HeightMap        bool    `json:"heightMap"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrcRGB struct {
	r, g, b float64
}

type tcrcPalette struct {
	bg         tcrcRGB
	trace      tcrcRGB
	pad        tcrcRGB
	chipBody   tcrcRGB
	chipBorder tcrcRGB
	baseGlow   float64
}

type tcrcParams struct {
	width      int
	height     int
	preset     TexCircuitPreset
	grid       int
	density    float64
	traceWidth float64
	chips      int
	glow       float64
	effGlow    float64
	palette    tcrcPalette
	heightMap  bool
	seed       int64
}

type tcrcRNG struct {
	state uint64
}

func tcrcNewRNG(seed int64) *tcrcRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &tcrcRNG{state: s}
}

func (r *tcrcRNG) NextU64() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *tcrcRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

func (r *tcrcRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

type tcrcChip struct {
	gx, gy int // top-left cell on torus
	cw, ch int // width and height in grid cells
}

type tcrcSeg struct {
	x0, y0 float64
	x1, y1 float64
}

type tcrcVia struct {
	x, y   float64
	outerR float64
	innerR float64
}

type tcrcPin struct {
	cx, cy float64
	hx, hy float64
}

type tcrcBoard struct {
	grid      int
	occ       []uint8 // 0=empty, 1=chip, 2=trace, 3=via
	diagUsed  []uint8 // bit 0: (x,y)->(x+1,y+1), bit 1: (x+1,y)->(x,y+1)
	chips     []tcrcChip
	segs      []tcrcSeg
	vias      []tcrcVia
	pins      []tcrcPin
	traces    int
	viaSet    []bool
	pinStarts [][3]int // (gx, gy, dirIdx)
}

// 8 octilinear directions in clockwise order.
var tcrcDirs = [8][2]int{
	{1, 0},
	{1, 1},
	{0, 1},
	{-1, 1},
	{-1, 0},
	{-1, -1},
	{0, -1},
	{1, -1},
}

// GenerateTexCircuit synthesizes a seamless toroidal-routed sci-fi PCB & circuit
// board texture (or grayscale height/emissive mask when HeightMap is true).
func GenerateTexCircuit(opts TexCircuitOptions) (*image.NRGBA, TexCircuitReport, error) {
	p, err := tcrcResolve(opts)
	if err != nil {
		return nil, TexCircuitReport{}, err
	}

	board := tcrcRouteBoard(p)

	w, h := p.width, p.height
	total := w * h

	traceDist := make([]float32, total)
	viaDist := make([]float32, total)
	viaHoleDist := make([]float32, total)
	pinDist := make([]float32, total)
	for i := range total {
		traceDist[i] = tcrcDistInf
		viaDist[i] = tcrcDistInf
		viaHoleDist[i] = tcrcDistInf
		pinDist[i] = tcrcDistInf
	}

	halfTrace := p.traceWidth * 0.5
	glowPad := 0.0
	if p.effGlow > 0 {
		glowPad = p.effGlow * 3.5
	}
	segPad := halfTrace + glowPad + 2.0

	for _, seg := range board.segs {
		tcrcRasterSeg(traceDist, w, h, seg.x0, seg.y0, seg.x1, seg.y1, segPad)
	}
	for _, via := range board.vias {
		tcrcRasterCircle(viaDist, w, h, via.x, via.y, via.outerR+glowPad+2.0, via.outerR)
		tcrcRasterCircle(viaHoleDist, w, h, via.x, via.y, via.innerR+2.0, via.innerR)
	}
	for _, pin := range board.pins {
		tcrcRasterBox(pinDist, w, h, pin.cx, pin.cy, pin.hx, pin.hy, glowPad+2.0)
	}

	// Rasterize chip bodies and borders into scalar fields.
	chipBodyCov := make([]float32, total)
	chipBorderCov := make([]float32, total)
	chipDetailCov := make([]float32, total)
	cellW := float64(w) / float64(p.grid)
	cellH := float64(h) / float64(p.grid)
	borderThick := math.Max(1.0, math.Min(2.2, math.Min(cellW, cellH)*0.08))
	for _, ch := range board.chips {
		tcrcRasterChip(chipBodyCov, chipBorderCov, chipDetailCov, w, h, ch, cellW, cellH, borderThick)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	traceCovered := 0

	// Precompute periodic substrate weave frequencies (integer cycles for exact seamlessness).
	wxFreq := float64(max(p.grid*4, 32)) * 2.0 * math.Pi / float64(w)
	wyFreq := float64(max(p.grid*4, 32)) * 2.0 * math.Pi / float64(h)
	gridXFreq := float64(p.grid) * 2.0 * math.Pi / float64(w)
	gridYFreq := float64(p.grid) * 2.0 * math.Pi / float64(h)

	drillCol := tcrcScaleRGB(p.palette.bg, 0.42)
	traceHi := tcrcMixRGB(p.palette.trace, tcrcRGB{1, 1, 1}, 0.28)
	padHi := tcrcMixRGB(p.palette.pad, tcrcRGB{1, 1, 1}, 0.22)

	for y := range h {
		py := float64(y) + 0.5
		sinWY := math.Sin(py * wyFreq)
		cosGY := math.Cos(py * gridYFreq)
		rowOff := y * w
		pixRow := y * img.Stride

		for x := range w {
			px := float64(x) + 0.5
			idx := rowOff + x

			td := float64(traceDist[idx])
			vd := float64(viaDist[idx])
			hd := float64(viaHoleDist[idx])
			pd := float64(pinDist[idx])

			traceCov := tcrcClamp01(0.5 + halfTrace - td)
			viaRingCov := tcrcClamp01(0.5 - vd)
			viaHoleCov := tcrcClamp01(0.5 - hd)
			pinCov := tcrcClamp01(0.5 - pd)
			bodyCov := float64(chipBodyCov[idx])
			borderCov := float64(chipBorderCov[idx])
			detailCov := float64(chipDetailCov[idx])

			// Outer emissive glow from traces, vias, and chip pins.
			glowCov := 0.0
			if p.effGlow > 0 {
				outTrace := math.Max(0.0, td-halfTrace)
				outVia := math.Max(0.0, vd)
				outPin := math.Max(0.0, pd)
				outDist := math.Min(outTrace, math.Min(outVia, outPin))
				if outDist < glowPad {
					glowCov = 0.72 * math.Exp(-2.2*outDist/p.effGlow)
				}
			}

			if traceCov > 0.02 || viaRingCov > 0.02 || pinCov > 0.02 || glowCov > 0.02 {
				traceCovered++
			}

			var r, g, b float64
			if p.heightMap {
				// Grayscale height / emissive mask: substrate near black, features bright.
				val := 0.02
				if glowCov > 0 {
					val = math.Max(val, glowCov*0.55)
				}
				if traceCov > 0 {
					// Slight crown in trace center for PBR bump richness.
					crown := 1.0 - 0.15*tcrcClamp01(td/math.Max(halfTrace, 0.5))
					val = math.Max(val, traceCov*0.78*crown)
				}
				if pinCov > 0 {
					val = math.Max(val, pinCov*0.84)
				}
				if viaRingCov > 0 {
					val = math.Max(val, viaRingCov*0.95)
				}
				if viaHoleCov > 0 {
					val = tcrcLerp(val, 0.04, viaHoleCov)
				}
				if bodyCov > 0 {
					chipH := 0.82
					if detailCov > 0 {
						chipH = tcrcLerp(chipH, 0.92, detailCov)
					}
					if borderCov > 0 {
						chipH = tcrcLerp(chipH, 0.98, borderCov)
					}
					val = tcrcLerp(val, chipH, bodyCov)
				}
				val = tcrcClamp01(val)
				r, g, b = val, val, val
			} else {
				// Subtle periodic fiberglass weave + faint technical grid on solder mask.
				sinWX := math.Sin(px * wxFreq)
				weave := 1.0 + 0.028*sinWX*sinWY
				cosGX := math.Cos(px * gridXFreq)
				subGrid := 0.0
				if cosGX > 0.96 || cosGY > 0.96 {
					subGrid = 0.045
				}
				col := tcrcScaleRGB(p.palette.bg, weave)
				if subGrid > 0 {
					col = tcrcMixRGB(col, p.palette.trace, subGrid)
				}

				// Soft outer glow bloom.
				if glowCov > 0 {
					col = tcrcScreenAddRGB(col, p.palette.trace, glowCov*0.75)
				}

				// Copper / neon traces with subtle specular center highlight.
				if traceCov > 0 {
					centerFactor := tcrcClamp01(1.0 - td/math.Max(halfTrace, 0.5))
					tCol := tcrcMixRGB(p.palette.trace, traceHi, centerFactor*0.45)
					col = tcrcMixRGB(col, tCol, traceCov)
				}

				// Chip SMD perimeter pins.
				if pinCov > 0 {
					col = tcrcMixRGB(col, padHi, pinCov)
				}

				// Solder via annular ring and drilled center hole.
				if viaRingCov > 0 {
					col = tcrcMixRGB(col, p.palette.pad, viaRingCov)
				}
				if viaHoleCov > 0 {
					col = tcrcMixRGB(col, drillCol, viaHoleCov)
				}

				// IC microchip package body, chamfer border, and silkscreen detail.
				if bodyCov > 0 {
					cCol := p.palette.chipBody
					if detailCov > 0 {
						cCol = tcrcMixRGB(cCol, p.palette.chipBorder, detailCov*0.55)
					}
					if borderCov > 0 {
						cCol = tcrcMixRGB(cCol, p.palette.chipBorder, borderCov*0.85)
					}
					col = tcrcMixRGB(col, cCol, bodyCov)
				}

				r, g, b = col.r, col.g, col.b
			}

			po := pixRow + x*4
			img.Pix[po+0] = tcrcQuantizeU8(r)
			img.Pix[po+1] = tcrcQuantizeU8(g)
			img.Pix[po+2] = tcrcQuantizeU8(b)
			img.Pix[po+3] = 255
		}
	}

	hDiff, vDiff := tcrcSeamMAE(img)
	report := TexCircuitReport{
		Width:            w,
		Height:           h,
		Preset:           string(p.preset),
		Grid:             p.grid,
		TracesRouted:     board.traces,
		ViasPlaced:       len(board.vias),
		ChipsPlaced:      len(board.chips),
		TraceCoverage:    tcrcRound6(float64(traceCovered) / float64(total)),
		HeightMap:        p.heightMap,
		SeamlessEdgeDiff: tcrcRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexCircuitFile synthesizes a seamless PCB / sci-fi circuit texture and writes it atomically as PNG.
func GenerateTexCircuitFile(outPath string, opts TexCircuitOptions) (TexCircuitReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCircuitReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexCircuit(opts)
	if err != nil {
		return TexCircuitReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCircuitReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCircuitReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcrcPresetPalette(preset TexCircuitPreset) tcrcPalette {
	switch preset {
	case TexCircuitPresetCyberCyan:
		return tcrcPalette{
			bg:         tcrcMustHex("#090E17"),
			trace:      tcrcMustHex("#22D3EE"),
			pad:        tcrcMustHex("#67E8F9"),
			chipBody:   tcrcMustHex("#0F172A"),
			chipBorder: tcrcMustHex("#0EA5E9"),
			baseGlow:   1.5,
		}
	case TexCircuitPresetCrimsonCore:
		return tcrcPalette{
			bg:         tcrcMustHex("#120B0E"),
			trace:      tcrcMustHex("#F43F5E"),
			pad:        tcrcMustHex("#F59E0B"),
			chipBody:   tcrcMustHex("#1C1216"),
			chipBorder: tcrcMustHex("#FB7185"),
			baseGlow:   1.5,
		}
	case TexCircuitPresetGoldWafer:
		return tcrcPalette{
			bg:         tcrcMustHex("#111114"),
			trace:      tcrcMustHex("#F59E0B"),
			pad:        tcrcMustHex("#FDE68A"),
			chipBody:   tcrcMustHex("#18181D"),
			chipBorder: tcrcMustHex("#D97706"),
			baseGlow:   0.0,
		}
	case TexCircuitPresetBlueprint:
		return tcrcPalette{
			bg:         tcrcMustHex("#0F294A"),
			trace:      tcrcMustHex("#E0F2FE"),
			pad:        tcrcMustHex("#7DD3FC"),
			chipBody:   tcrcMustHex("#0B1F3A"),
			chipBorder: tcrcMustHex("#BAE6FD"),
			baseGlow:   0.0,
		}
	default: // pcb-green
		return tcrcPalette{
			bg:         tcrcMustHex("#0B3D24"),
			trace:      tcrcMustHex("#D4AF37"),
			pad:        tcrcMustHex("#CBD5E1"),
			chipBody:   tcrcMustHex("#14191F"),
			chipBorder: tcrcMustHex("#64748B"),
			baseGlow:   0.0,
		}
	}
}

func tcrcResolve(opts TexCircuitOptions) (tcrcParams, error) {
	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexCircuitPreset
	}
	preset, err := ParseTexCircuitPreset(string(preset))
	if err != nil {
		return tcrcParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexCircuitWidth
	}
	if w < MinTexCircuitDim || w > MaxTexCircuitDim {
		return tcrcParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCircuitDim, MaxTexCircuitDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCircuitHeight
	}
	if h < MinTexCircuitDim || h > MaxTexCircuitDim {
		return tcrcParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCircuitDim, MaxTexCircuitDim, h)
	}

	grid := opts.Grid
	if grid == 0 {
		grid = DefaultTexCircuitGrid
	}
	if grid < MinTexCircuitGrid || grid > MaxTexCircuitGrid {
		return tcrcParams{}, fmt.Errorf("media: grid must be between %d and %d, got %d", MinTexCircuitGrid, MaxTexCircuitGrid, grid)
	}

	density := opts.Density
	if !opts.DensitySet && density == 0 {
		density = DefaultTexCircuitDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexCircuitDensity || density > MaxTexCircuitDensity {
		return tcrcParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexCircuitDensity, MaxTexCircuitDensity, density)
	}

	traceWidth := opts.TraceWidth
	if !opts.TraceWidthSet && traceWidth == 0 {
		traceWidth = DefaultTexCircuitTraceWidth
	}
	if math.IsNaN(traceWidth) || math.IsInf(traceWidth, 0) || traceWidth < MinTexCircuitTraceWidth || traceWidth > MaxTexCircuitTraceWidth {
		return tcrcParams{}, fmt.Errorf("media: trace-width must be between %g and %g, got %v", MinTexCircuitTraceWidth, MaxTexCircuitTraceWidth, traceWidth)
	}

	chips := opts.Chips
	if !opts.ChipsSet && chips == 0 {
		chips = DefaultTexCircuitChips
	}
	if chips < MinTexCircuitChips || chips > MaxTexCircuitChips {
		return tcrcParams{}, fmt.Errorf("media: chips must be between %d and %d, got %d", MinTexCircuitChips, MaxTexCircuitChips, chips)
	}

	glow := opts.Glow
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinTexCircuitGlow || glow > MaxTexCircuitGlow {
		return tcrcParams{}, fmt.Errorf("media: glow must be between %g and %g, got %v", MinTexCircuitGlow, MaxTexCircuitGlow, glow)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = DefaultTexCircuitSeed
	}

	pal := tcrcPresetPalette(preset)
	if strings.TrimSpace(opts.BgColor) != "" {
		c, err := tcrcParseHex(opts.BgColor)
		if err != nil {
			return tcrcParams{}, diag.Usagef("-bg-color: %v", err)
		}
		pal.bg = c
	}
	if strings.TrimSpace(opts.TraceColor) != "" {
		c, err := tcrcParseHex(opts.TraceColor)
		if err != nil {
			return tcrcParams{}, diag.Usagef("-trace-color: %v", err)
		}
		pal.trace = c
	}
	if strings.TrimSpace(opts.PadColor) != "" {
		c, err := tcrcParseHex(opts.PadColor)
		if err != nil {
			return tcrcParams{}, diag.Usagef("-pad-color: %v", err)
		}
		pal.pad = c
	}

	effGlow := pal.baseGlow + glow

	return tcrcParams{
		width:      w,
		height:     h,
		preset:     preset,
		grid:       grid,
		density:    density,
		traceWidth: traceWidth,
		chips:      chips,
		glow:       glow,
		effGlow:    effGlow,
		palette:    pal,
		heightMap:  opts.HeightMap,
		seed:       seed,
	}, nil
}

func tcrcRouteBoard(p tcrcParams) *tcrcBoard {
	g := p.grid
	b := &tcrcBoard{
		grid:     g,
		occ:      make([]uint8, g*g),
		diagUsed: make([]uint8, g*g),
		viaSet:   make([]bool, g*g),
	}
	rng := tcrcNewRNG(p.seed)
	cellW := float64(p.width) / float64(g)
	cellH := float64(p.height) / float64(g)
	minCell := math.Min(cellW, cellH)

	// 1. Place IC microchip packages on the toroidal grid.
	maxChipDim := 4
	if g < 16 {
		maxChipDim = 2
	} else if g < 24 {
		maxChipDim = 3
	}
	attempts := p.chips * 40
	for len(b.chips) < p.chips && attempts > 0 {
		attempts--
		cw := 2 + rng.Intn(maxChipDim-1)
		ch := 2 + rng.Intn(maxChipDim-1)
		if cw >= g-2 || ch >= g-2 {
			cw, ch = 2, 2
		}
		gx := rng.Intn(g)
		gy := rng.Intn(g)
		if !tcrcCanPlaceChip(b, gx, gy, cw, ch, 1) {
			continue
		}
		for dy := range ch {
			for dx := range cw {
				wx := tcrcMod(gx+dx, g)
				wy := tcrcMod(gy+dy, g)
				b.occ[wy*g+wx] = 1
			}
		}
		chip := tcrcChip{gx: gx, gy: gy, cw: cw, ch: ch}
		b.chips = append(b.chips, chip)
		tcrcAddChipPins(b, chip, cellW, cellH)
	}

	viaOuter := math.Max(p.traceWidth*1.15, minCell*0.22)
	viaOuter = math.Min(viaOuter, minCell*0.40)
	viaInner := viaOuter * 0.46

	// 2. Route fan-out traces from chip perimeter pins.
	targetCells := int(math.Round(float64(g*g) * p.density))
	usedCells := 0
	for _, v := range b.occ {
		if v != 0 {
			usedCells++
		}
	}

	// Shuffle pin starts deterministically.
	for i := len(b.pinStarts) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		b.pinStarts[i], b.pinStarts[j] = b.pinStarts[j], b.pinStarts[i]
	}

	for _, ps := range b.pinStarts {
		if usedCells >= targetCells && b.traces >= max(4, p.chips*2) {
			break
		}
		sx, sy, dir := ps[0], ps[1], ps[2]
		if b.occ[sy*g+sx] != 0 {
			continue
		}
		steps := tcrcTraceWalk(b, rng, sx, sy, dir, cellW, cellH, viaOuter, viaInner, true)
		usedCells += steps
	}

	// 3. Populate remaining board area with toroidal 45-degree routed traces.
	maxSeedTries := g * g * 3
	for try := 0; try < maxSeedTries && usedCells < targetCells; try++ {
		sx := rng.Intn(g)
		sy := rng.Intn(g)
		if b.occ[sy*g+sx] != 0 {
			continue
		}
		dir := rng.Intn(8)
		steps := tcrcTraceWalk(b, rng, sx, sy, dir, cellW, cellH, viaOuter, viaInner, false)
		usedCells += steps
	}

	// 4. Guarantee at least one trace and via even on tiny/sparse grids.
	if b.traces == 0 {
		for gy := range g {
			for gx := range g {
				if b.occ[gy*g+gx] == 0 {
					nx := tcrcMod(gx+1, g)
					if b.occ[gy*g+nx] == 0 {
						b.occ[gy*g+gx] = 2
						b.occ[gy*g+nx] = 2
						x0 := (float64(gx) + 0.5) * cellW
						y0 := (float64(gy) + 0.5) * cellH
						b.segs = append(b.segs, tcrcSeg{x0: x0, y0: y0, x1: x0 + cellW, y1: y0})
						tcrcAddVia(b, gx, gy, cellW, cellH, viaOuter, viaInner)
						tcrcAddVia(b, nx, gy, cellW, cellH, viaOuter, viaInner)
						b.traces++
						break
					}
				}
			}
			if b.traces > 0 {
				break
			}
		}
	}

	return b
}

func tcrcCanPlaceChip(b *tcrcBoard, gx, gy, cw, ch, margin int) bool {
	g := b.grid
	for dy := -margin; dy < ch+margin; dy++ {
		wy := tcrcMod(gy+dy, g)
		for dx := -margin; dx < cw+margin; dx++ {
			wx := tcrcMod(gx+dx, g)
			if b.occ[wy*g+wx] != 0 {
				return false
			}
		}
	}
	return true
}

func tcrcAddChipPins(b *tcrcBoard, ch tcrcChip, cellW, cellH float64) {
	g := b.grid
	pinLenX := cellW * 0.24
	pinThickY := math.Max(1.2, cellH*0.16)
	pinLenY := cellH * 0.24
	pinThickX := math.Max(1.2, cellW*0.16)

	// Top & bottom edge pins.
	for dx := range ch.cw {
		wx := tcrcMod(ch.gx+dx, g)
		topY := tcrcMod(ch.gy-1, g)
		botY := tcrcMod(ch.gy+ch.ch, g)

		cx := (float64(wx) + 0.5) * cellW
		// Pin protruding upward from top edge of chip.
		topEdgeY := float64(ch.gy) * cellH
		b.pins = append(b.pins, tcrcPin{
			cx: cx,
			cy: topEdgeY - pinLenY*0.45,
			hx: pinThickX,
			hy: pinLenY * 0.75,
		})
		b.pinStarts = append(b.pinStarts, [3]int{wx, topY, 6}) // dir 6 = (0, -1)

		// Pin protruding downward from bottom edge of chip.
		botEdgeY := float64(ch.gy+ch.ch) * cellH
		b.pins = append(b.pins, tcrcPin{
			cx: cx,
			cy: botEdgeY + pinLenY*0.45,
			hx: pinThickX,
			hy: pinLenY * 0.75,
		})
		b.pinStarts = append(b.pinStarts, [3]int{wx, botY, 2}) // dir 2 = (0, +1)
	}

	// Left & right edge pins.
	for dy := range ch.ch {
		wy := tcrcMod(ch.gy+dy, g)
		leftX := tcrcMod(ch.gx-1, g)
		rightX := tcrcMod(ch.gx+ch.cw, g)

		cy := (float64(wy) + 0.5) * cellH
		leftEdgeX := float64(ch.gx) * cellW
		b.pins = append(b.pins, tcrcPin{
			cx: leftEdgeX - pinLenX*0.45,
			cy: cy,
			hx: pinLenX * 0.75,
			hy: pinThickY,
		})
		b.pinStarts = append(b.pinStarts, [3]int{leftX, wy, 4}) // dir 4 = (-1, 0)

		rightEdgeX := float64(ch.gx+ch.cw) * cellW
		b.pins = append(b.pins, tcrcPin{
			cx: rightEdgeX + pinLenX*0.45,
			cy: cy,
			hx: pinLenX * 0.75,
			hy: pinThickY,
		})
		b.pinStarts = append(b.pinStarts, [3]int{rightX, wy, 0}) // dir 0 = (+1, 0)
	}
}

func tcrcTraceWalk(b *tcrcBoard, rng *tcrcRNG, sx, sy, initDir int, cellW, cellH, viaOuter, viaInner float64, fromPin bool) int {
	g := b.grid
	maxSteps := 3 + rng.Intn(max(4, g/2))
	cx, cy := sx, sy
	curDir := initDir

	type node struct{ x, y, dx, dy int }
	path := make([]node, 0, maxSteps)
	b.occ[cy*g+cx] = 2

	for step := 0; step < maxSteps; step++ {
		// Prefer continuing straight, then +/-45 degree turns (octilinear routing).
		var candidates [5]int
		if rng.Float64() < 0.68 {
			if rng.Intn(2) == 0 {
				candidates = [5]int{curDir, (curDir + 1) & 7, (curDir + 7) & 7, (curDir + 2) & 7, (curDir + 6) & 7}
			} else {
				candidates = [5]int{curDir, (curDir + 7) & 7, (curDir + 1) & 7, (curDir + 6) & 7, (curDir + 2) & 7}
			}
		} else {
			if rng.Intn(2) == 0 {
				candidates = [5]int{(curDir + 1) & 7, (curDir + 7) & 7, curDir, (curDir + 2) & 7, (curDir + 6) & 7}
			} else {
				candidates = [5]int{(curDir + 7) & 7, (curDir + 1) & 7, curDir, (curDir + 6) & 7, (curDir + 2) & 7}
			}
		}

		moved := false
		for _, d := range candidates {
			dd := tcrcDirs[d]
			nx := tcrcMod(cx+dd[0], g)
			ny := tcrcMod(cy+dd[1], g)
			if b.occ[ny*g+nx] != 0 {
				continue
			}
			if !tcrcCanStepDiag(b, cx, cy, dd[0], dd[1]) {
				continue
			}
			tcrcMarkDiag(b, cx, cy, dd[0], dd[1])
			b.occ[ny*g+nx] = 2
			path = append(path, node{x: cx, y: cy, dx: dd[0], dy: dd[1]})
			cx, cy = nx, ny
			curDir = d
			moved = true
			break
		}
		if !moved {
			break
		}
	}

	if len(path) == 0 {
		// Isolated single cell: revert so another trace may use it.
		b.occ[sy*g+sx] = 0
		return 0
	}

	// If started from a chip pin, connect the pin stub into (sx, sy).
	if fromPin {
		dd := tcrcDirs[initDir]
		x1 := (float64(sx) + 0.5) * cellW
		y1 := (float64(sy) + 0.5) * cellH
		x0 := x1 - float64(dd[0])*cellW*0.5
		y0 := y1 - float64(dd[1])*cellH*0.5
		b.segs = append(b.segs, tcrcSeg{x0: x0, y0: y0, x1: x1, y1: y1})
	} else {
		tcrcAddVia(b, sx, sy, cellW, cellH, viaOuter, viaInner)
	}

	for _, n := range path {
		x0 := (float64(n.x) + 0.5) * cellW
		y0 := (float64(n.y) + 0.5) * cellH
		x1 := x0 + float64(n.dx)*cellW
		y1 := y0 + float64(n.dy)*cellH
		b.segs = append(b.segs, tcrcSeg{x0: x0, y0: y0, x1: x1, y1: y1})
	}

	// End terminal via pad.
	tcrcAddVia(b, cx, cy, cellW, cellH, viaOuter, viaInner)
	b.traces++
	return len(path) + 1
}

func tcrcAddVia(b *tcrcBoard, gx, gy int, cellW, cellH, outerR, innerR float64) {
	idx := gy*b.grid + gx
	if b.viaSet[idx] {
		return
	}
	b.viaSet[idx] = true
	b.vias = append(b.vias, tcrcVia{
		x:      (float64(gx) + 0.5) * cellW,
		y:      (float64(gy) + 0.5) * cellH,
		outerR: outerR,
		innerR: innerR,
	})
}

func tcrcCanStepDiag(b *tcrcBoard, x, y, dx, dy int) bool {
	if dx == 0 || dy == 0 {
		return true
	}
	g := b.grid
	if dx == 1 && dy == 1 {
		return (b.diagUsed[y*g+x] & 2) == 0
	}
	if dx == -1 && dy == -1 {
		px := tcrcMod(x-1, g)
		py := tcrcMod(y-1, g)
		return (b.diagUsed[py*g+px] & 2) == 0
	}
	if dx == -1 && dy == 1 {
		px := tcrcMod(x-1, g)
		return (b.diagUsed[y*g+px] & 1) == 0
	}
	// dx == 1 && dy == -1
	py := tcrcMod(y-1, g)
	return (b.diagUsed[py*g+x] & 1) == 0
}

func tcrcMarkDiag(b *tcrcBoard, x, y, dx, dy int) {
	if dx == 0 || dy == 0 {
		return
	}
	g := b.grid
	if dx == 1 && dy == 1 {
		b.diagUsed[y*g+x] |= 1
	} else if dx == -1 && dy == -1 {
		px := tcrcMod(x-1, g)
		py := tcrcMod(y-1, g)
		b.diagUsed[py*g+px] |= 1
	} else if dx == -1 && dy == 1 {
		px := tcrcMod(x-1, g)
		b.diagUsed[y*g+px] |= 2
	} else {
		py := tcrcMod(y-1, g)
		b.diagUsed[py*g+x] |= 2
	}
}

func tcrcRasterSeg(buf []float32, w, h int, x0, y0, x1, y1, pad float64) {
	minX := int(math.Floor(math.Min(x0, x1) - pad))
	maxX := int(math.Ceil(math.Max(x0, x1) + pad))
	minY := int(math.Floor(math.Min(y0, y1) - pad))
	maxY := int(math.Ceil(math.Max(y0, y1) + pad))

	if maxX-minX >= w {
		maxX = minX + w - 1
	}
	if maxY-minY >= h {
		maxY = minY + h - 1
	}

	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy

	for iy := minY; iy <= maxY; iy++ {
		py := float64(iy) + 0.5
		wy := tcrcMod(iy, h)
		rowOff := wy * w
		for ix := minX; ix <= maxX; ix++ {
			px := float64(ix) + 0.5
			var t float64
			if lenSq > 0 {
				t = ((px-x0)*dx + (py-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			cx := x0 + t*dx
			cy := y0 + t*dy
			d := float32(math.Hypot(px-cx, py-cy))
			idx := rowOff + tcrcMod(ix, w)
			if d < buf[idx] {
				buf[idx] = d
			}
		}
	}
}

func tcrcRasterCircle(buf []float32, w, h int, cx, cy, pad, radius float64) {
	minX := int(math.Floor(cx - pad))
	maxX := int(math.Ceil(cx + pad))
	minY := int(math.Floor(cy - pad))
	maxY := int(math.Ceil(cy + pad))

	if maxX-minX >= w {
		maxX = minX + w - 1
	}
	if maxY-minY >= h {
		maxY = minY + h - 1
	}

	for iy := minY; iy <= maxY; iy++ {
		py := float64(iy) + 0.5
		wy := tcrcMod(iy, h)
		rowOff := wy * w
		dy := py - cy
		for ix := minX; ix <= maxX; ix++ {
			px := float64(ix) + 0.5
			d := float32(math.Hypot(px-cx, dy) - radius)
			idx := rowOff + tcrcMod(ix, w)
			if d < buf[idx] {
				buf[idx] = d
			}
		}
	}
}

func tcrcRasterBox(buf []float32, w, h int, cx, cy, hx, hy, pad float64) {
	minX := int(math.Floor(cx - hx - pad))
	maxX := int(math.Ceil(cx + hx + pad))
	minY := int(math.Floor(cy - hy - pad))
	maxY := int(math.Ceil(cy + hy + pad))

	if maxX-minX >= w {
		maxX = minX + w - 1
	}
	if maxY-minY >= h {
		maxY = minY + h - 1
	}

	for iy := minY; iy <= maxY; iy++ {
		py := float64(iy) + 0.5
		wy := tcrcMod(iy, h)
		rowOff := wy * w
		qy := math.Abs(py-cy) - hy
		for ix := minX; ix <= maxX; ix++ {
			px := float64(ix) + 0.5
			qx := math.Abs(px-cx) - hx
			ox := math.Max(qx, 0)
			oy := math.Max(qy, 0)
			d := float32(math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0))
			idx := rowOff + tcrcMod(ix, w)
			if d < buf[idx] {
				buf[idx] = d
			}
		}
	}
}

func tcrcRasterChip(bodyBuf, borderBuf, detailBuf []float32, w, h int, ch tcrcChip, cellW, cellH, borderThick float64) {
	insetX := cellW * 0.10
	insetY := cellH * 0.10
	x0 := float64(ch.gx)*cellW + insetX
	y0 := float64(ch.gy)*cellH + insetY
	x1 := float64(ch.gx+ch.cw)*cellW - insetX
	y1 := float64(ch.gy+ch.ch)*cellH - insetY

	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	hx := math.Max(1.0, 0.5*(x1-x0))
	hy := math.Max(1.0, 0.5*(y1-y0))
	cornerR := math.Min(math.Min(hx, hy)*0.18, 4.0)

	minX := int(math.Floor(x0 - 2))
	maxX := int(math.Ceil(x1 + 2))
	minY := int(math.Floor(y0 - 2))
	maxY := int(math.Ceil(y1 + 2))

	if maxX-minX >= w {
		maxX = minX + w - 1
	}
	if maxY-minY >= h {
		maxY = minY + h - 1
	}

	// Pin-1 orientation dot near top-left corner of the IC package.
	dotX := x0 + math.Min(hx, hy)*0.34
	dotY := y0 + math.Min(hx, hy)*0.34
	dotR := math.Max(1.2, math.Min(hx, hy)*0.11)

	innerHX := hx * 0.62
	innerHY := hy * 0.62

	for iy := minY; iy <= maxY; iy++ {
		py := float64(iy) + 0.5
		wy := tcrcMod(iy, h)
		rowOff := wy * w
		for ix := minX; ix <= maxX; ix++ {
			px := float64(ix) + 0.5
			qx := math.Abs(px-cx) - (hx - cornerR)
			qy := math.Abs(py-cy) - (hy - cornerR)
			sd := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - cornerR

			body := tcrcClamp01(0.5 - sd)
			if body <= 0 {
				continue
			}

			// Rim border along the inner edge of the package.
			border := tcrcClamp01(0.5 - math.Abs(sd+borderThick*0.5) + borderThick*0.5)

			// Inner silkscreen die frame + Pin-1 indicator dot.
			iqx := math.Abs(px-cx) - innerHX
			iqy := math.Abs(py-cy) - innerHY
			isd := math.Hypot(math.Max(iqx, 0), math.Max(iqy, 0)) + math.Min(math.Max(iqx, iqy), 0)
			frame := tcrcClamp01(0.8 - math.Abs(isd))
			dot := tcrcClamp01(0.5 - (math.Hypot(px-dotX, py-dotY) - dotR))
			detail := math.Max(frame*0.65, dot)

			idx := rowOff + tcrcMod(ix, w)
			if float32(body) > bodyBuf[idx] {
				bodyBuf[idx] = float32(body)
			}
			if float32(border) > borderBuf[idx] {
				borderBuf[idx] = float32(border)
			}
			if float32(detail) > detailBuf[idx] {
				detailBuf[idx] = float32(detail)
			}
		}
	}
}

func tcrcSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

func tcrcParseHex(raw string) (tcrcRGB, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return tcrcRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	rv, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return tcrcRGB{}, fmt.Errorf("invalid hex color %q", raw)
	}
	gv, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return tcrcRGB{}, fmt.Errorf("invalid hex color %q", raw)
	}
	bv, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return tcrcRGB{}, fmt.Errorf("invalid hex color %q", raw)
	}
	if len(s) == 8 {
		if _, err := strconv.ParseUint(s[6:8], 16, 8); err != nil {
			return tcrcRGB{}, fmt.Errorf("invalid hex color %q", raw)
		}
	}
	return tcrcRGB{
		r: float64(rv) / 255.0,
		g: float64(gv) / 255.0,
		b: float64(bv) / 255.0,
	}, nil
}

func tcrcMustHex(raw string) tcrcRGB {
	c, err := tcrcParseHex(raw)
	if err != nil {
		panic(err)
	}
	return c
}

func tcrcMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tcrcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrcMixRGB(a, b tcrcRGB, t float64) tcrcRGB {
	t = tcrcClamp01(t)
	return tcrcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrcScaleRGB(c tcrcRGB, s float64) tcrcRGB {
	return tcrcRGB{
		r: tcrcClamp01(c.r * s),
		g: tcrcClamp01(c.g * s),
		b: tcrcClamp01(c.b * s),
	}
}

func tcrcScreenAddRGB(dst, src tcrcRGB, weight float64) tcrcRGB {
	w := tcrcClamp01(weight)
	return tcrcRGB{
		r: tcrcClamp01(dst.r + (1.0-dst.r)*src.r*w),
		g: tcrcClamp01(dst.g + (1.0-dst.g)*src.g*w),
		b: tcrcClamp01(dst.b + (1.0-dst.b)*src.b*w),
	}
}

func tcrcQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcrcClamp01(v) * 255.0))
}

func tcrcRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
