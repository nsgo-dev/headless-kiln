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

const (
	// DefaultTexCircuitryWidth is the default output width in pixels.
	DefaultTexCircuitryWidth = 512
	// DefaultTexCircuitryHeight is the default output height in pixels.
	DefaultTexCircuitryHeight = 512
	// MinTexCircuitryDim is the minimum allowed width or height in pixels.
	MinTexCircuitryDim = 1
	// MaxTexCircuitryDim is the maximum allowed width or height in pixels.
	MaxTexCircuitryDim = 4096

	// DefaultTexCircuitryGrid is the default routing grid cell count.
	DefaultTexCircuitryGrid = 24
	// MinTexCircuitryGrid is the minimum routing grid cell count.
	MinTexCircuitryGrid = 8
	// MaxTexCircuitryGrid is the maximum routing grid cell count.
	MaxTexCircuitryGrid = 64

	// DefaultTexCircuitryDensity is the default trace fill density.
	DefaultTexCircuitryDensity = 0.7
	// MinTexCircuitryDensity is the minimum trace fill density.
	MinTexCircuitryDensity = 0.2
	// MaxTexCircuitryDensity is the maximum trace fill density.
	MaxTexCircuitryDensity = 1.0

	// DefaultTexCircuitryChips is the default number of IC chip packages.
	DefaultTexCircuitryChips = 4
	// MinTexCircuitryChips is the minimum number of IC chip packages.
	MinTexCircuitryChips = 0
	// MaxTexCircuitryChips is the maximum number of IC chip packages.
	MaxTexCircuitryChips = 16

	// DefaultTexCircuitrySeed is the default deterministic layout seed.
	DefaultTexCircuitrySeed int64 = 42
)

// TexCircuitryStyle selects the visual theme and routing topology of a synthesized circuit board.
type TexCircuitryStyle string

const (
	TexCircuitryStylePCB       TexCircuitryStyle = "pcb"
	TexCircuitryStyleCyberpunk TexCircuitryStyle = "cyberpunk"
	TexCircuitryStyleGold      TexCircuitryStyle = "gold"
	TexCircuitryStyleBlueprint TexCircuitryStyle = "blueprint"
	TexCircuitryStyleAlien     TexCircuitryStyle = "alien"

	// DefaultTexCircuitryStyle is the default circuitry style.
	DefaultTexCircuitryStyle = TexCircuitryStylePCB
)

// TexCircuitryMode selects the PBR channel output synthesized by TexCircuitry.
type TexCircuitryMode string

const (
	TexCircuitryModeAlbedo   TexCircuitryMode = "albedo"
	TexCircuitryModeEmissive TexCircuitryMode = "emissive"
	TexCircuitryModeHeight   TexCircuitryMode = "height"
	TexCircuitryModeMetallic TexCircuitryMode = "metallic"

	// DefaultTexCircuitryMode is the default output channel mode.
	DefaultTexCircuitryMode = TexCircuitryModeAlbedo
)

// TexCircuitryOptions configures procedural seamless sci-fi circuitry texture synthesis.
type TexCircuitryOptions struct {
	Width      int
	Height     int
	Style      TexCircuitryStyle
	Mode       TexCircuitryMode
	Grid       int
	Density    float64
	Chips      int
	BgColor    string
	TraceColor string
	PadColor   string
	Seed       int64
}

// TexCircuitryOutputs specifies the primary output path and optional companion PBR map paths.
type TexCircuitryOutputs struct {
	Primary  string
	Emissive string
	Height   string
	Metallic string
}

// DefaultTexCircuitryOptions returns TexCircuitryOptions populated with defaults.
func DefaultTexCircuitryOptions() TexCircuitryOptions {
	return TexCircuitryOptions{
		Width:   DefaultTexCircuitryWidth,
		Height:  DefaultTexCircuitryHeight,
		Style:   DefaultTexCircuitryStyle,
		Mode:    DefaultTexCircuitryMode,
		Grid:    DefaultTexCircuitryGrid,
		Density: DefaultTexCircuitryDensity,
		Chips:   DefaultTexCircuitryChips,
		Seed:    DefaultTexCircuitrySeed,
	}
}

// TexCircuitryReport summarizes a synthesized circuitry PBR texture set.
type TexCircuitryReport struct {
	Output        string  `json:"output,omitempty"`
	OutEmissive   string  `json:"outEmissive,omitempty"`
	OutHeight     string  `json:"outHeight,omitempty"`
	OutMetallic   string  `json:"outMetallic,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	Mode          string  `json:"mode"`
	Grid          int     `json:"grid"`
	Density       float64 `json:"density"`
	Chips         int     `json:"chips"`
	PlacedChips   int     `json:"placedChips"`
	TraceSegments int     `json:"traceSegments"`
	ViaCount      int     `json:"viaCount"`
	Seed          int64   `json:"seed"`
	MeanLuma      float64 `json:"meanLuma"`
}

// ListTexCircuitryStyles returns all supported circuitry styles in canonical order.
func ListTexCircuitryStyles() []string {
	return []string{
		string(TexCircuitryStylePCB),
		string(TexCircuitryStyleCyberpunk),
		string(TexCircuitryStyleGold),
		string(TexCircuitryStyleBlueprint),
		string(TexCircuitryStyleAlien),
	}
}

// ParseTexCircuitryStyle validates and normalizes a circuitry style name.
func ParseTexCircuitryStyle(raw string) (TexCircuitryStyle, error) {
	s := TexCircuitryStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexCircuitryStylePCB, TexCircuitryStyleCyberpunk, TexCircuitryStyleGold, TexCircuitryStyleBlueprint, TexCircuitryStyleAlien:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex circuitry style %q (want %s)", raw, strings.Join(ListTexCircuitryStyles(), ", "))
	}
}

// ListTexCircuitryModes returns all supported circuitry PBR output modes in canonical order.
func ListTexCircuitryModes() []string {
	return []string{
		string(TexCircuitryModeAlbedo),
		string(TexCircuitryModeEmissive),
		string(TexCircuitryModeHeight),
		string(TexCircuitryModeMetallic),
	}
}

// ParseTexCircuitryMode validates and normalizes a circuitry PBR output mode name.
func ParseTexCircuitryMode(raw string) (TexCircuitryMode, error) {
	m := TexCircuitryMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCircuitryModeAlbedo, TexCircuitryModeEmissive, TexCircuitryModeHeight, TexCircuitryModeMetallic:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex circuitry mode %q (want %s)", raw, strings.Join(ListTexCircuitryModes(), ", "))
	}
}

type tcrcyRGB struct {
	r, g, b float64
}

type tcrcyPalette struct {
	bg           tcrcyRGB
	bgAlt        tcrcyRGB
	trace        tcrcyRGB
	traceAlt     tcrcyRGB
	pad          tcrcyRGB
	hole         tcrcyRGB
	chipBody     tcrcyRGB
	chipBevel    tcrcyRGB
	chipMark     tcrcyRGB
	pin          tcrcyRGB
	emissive     tcrcyRGB
	emissiveAlt  tcrcyRGB
	emissivePad  tcrcyRGB
	glowStrength float64
	traceMetal   float64
	padMetal     float64
	bgMetal      float64
}

type tcrcyParams struct {
	width   int
	height  int
	style   TexCircuitryStyle
	mode    TexCircuitryMode
	grid    int
	density float64
	chips   int
	seed    int64
	pal     tcrcyPalette
}

type tcrcyRNG struct {
	state uint64
}

func tcrcyNewRNG(seed int64) *tcrcyRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &tcrcyRNG{state: s}
}

func (r *tcrcyRNG) NextU64() uint64 {
	// SplitMix64 for fast, deterministic cross-platform PRNG.
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *tcrcyRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

func (r *tcrcyRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

type tcrcySeg struct {
	mx, my    float64 // wrapped midpoint in [0, 1)
	hx, hy    float64 // half-vector from midpoint to endpoint
	halfWidth float64 // trace half-width in UV units
	accent    bool    // secondary channel color (e.g., cyberpunk magenta)
}

type tcrcyVia struct {
	u, v   float64 // wrapped center in [0, 1)
	outerR float64 // outer pad radius in UV units
	innerR float64 // drill hole radius in UV units
	accent bool
	shape  int // 0=circle, 1=octagon, 2=hexagon, 3=diamond
}

type tcrcyChip struct {
	cu, cv   float64 // wrapped center in [0, 1)
	hu, hv   float64 // half-size in UV units
	pinStep  float64 // pin spacing along edges in UV units
	pinLen   float64 // protruding pin length in UV units
	pinHalfW float64 // half-width of each pin in UV units
	pinsX    int     // number of pins along top/bottom edges
	pinsY    int     // number of pins along left/right edges
}

type tcrcyBoard struct {
	nx, ny    int
	hexMode   bool
	chips     []tcrcyChip
	segs      []tcrcySeg
	vias      []tcrcyVia
	segBucket [][]int
	viaBucket [][]int
}

func tcrcyStylePalette(style TexCircuitryStyle) tcrcyPalette {
	switch style {
	case TexCircuitryStyleCyberpunk:
		return tcrcyPalette{
			bg:           tcrcyMustHex("#0A0D14"),
			bgAlt:        tcrcyMustHex("#111724"),
			trace:        tcrcyMustHex("#00E5FF"),
			traceAlt:     tcrcyMustHex("#FF2A85"),
			pad:          tcrcyMustHex("#7DF9FF"),
			hole:         tcrcyMustHex("#04060A"),
			chipBody:     tcrcyMustHex("#141923"),
			chipBevel:    tcrcyMustHex("#263042"),
			chipMark:     tcrcyMustHex("#3A4B66"),
			pin:          tcrcyMustHex("#8AA2BE"),
			emissive:     tcrcyMustHex("#00F0FF"),
			emissiveAlt:  tcrcyMustHex("#FF2A9D"),
			emissivePad:  tcrcyMustHex("#B8FFFF"),
			glowStrength: 0.55,
			traceMetal:   0.78,
			padMetal:     0.92,
			bgMetal:      0.06,
		}
	case TexCircuitryStyleGold:
		return tcrcyPalette{
			bg:           tcrcyMustHex("#161A20"),
			bgAlt:        tcrcyMustHex("#1E242D"),
			trace:        tcrcyMustHex("#D4A64A"),
			traceAlt:     tcrcyMustHex("#E7C26B"),
			pad:          tcrcyMustHex("#F2D27A"),
			hole:         tcrcyMustHex("#0B0D11"),
			chipBody:     tcrcyMustHex("#1B1F27"),
			chipBevel:    tcrcyMustHex("#363D4A"),
			chipMark:     tcrcyMustHex("#B99242"),
			pin:          tcrcyMustHex("#E6C46D"),
			emissive:     tcrcyMustHex("#FFBE45"),
			emissiveAlt:  tcrcyMustHex("#FFE082"),
			emissivePad:  tcrcyMustHex("#FFF0B3"),
			glowStrength: 0.22,
			traceMetal:   0.94,
			padMetal:     0.98,
			bgMetal:      0.08,
		}
	case TexCircuitryStyleBlueprint:
		return tcrcyPalette{
			bg:           tcrcyMustHex("#0C2446"),
			bgAlt:        tcrcyMustHex("#123363"),
			trace:        tcrcyMustHex("#6BC8FF"),
			traceAlt:     tcrcyMustHex("#A8E4FF"),
			pad:          tcrcyMustHex("#D8F5FF"),
			hole:         tcrcyMustHex("#07162B"),
			chipBody:     tcrcyMustHex("#0E2D56"),
			chipBevel:    tcrcyMustHex("#3B84C4"),
			chipMark:     tcrcyMustHex("#8CD4FF"),
			pin:          tcrcyMustHex("#9AD8FF"),
			emissive:     tcrcyMustHex("#4FC3FF"),
			emissiveAlt:  tcrcyMustHex("#9EE3FF"),
			emissivePad:  tcrcyMustHex("#E0F8FF"),
			glowStrength: 0.40,
			traceMetal:   0.70,
			padMetal:     0.85,
			bgMetal:      0.04,
		}
	case TexCircuitryStyleAlien:
		return tcrcyPalette{
			bg:           tcrcyMustHex("#0C1216"),
			bgAlt:        tcrcyMustHex("#132024"),
			trace:        tcrcyMustHex("#29E38C"),
			traceAlt:     tcrcyMustHex("#8CF542"),
			pad:          tcrcyMustHex("#A6FFD2"),
			hole:         tcrcyMustHex("#050A0B"),
			chipBody:     tcrcyMustHex("#141F21"),
			chipBevel:    tcrcyMustHex("#264245"),
			chipMark:     tcrcyMustHex("#49B886"),
			pin:          tcrcyMustHex("#6ED9A8"),
			emissive:     tcrcyMustHex("#2BFF99"),
			emissiveAlt:  tcrcyMustHex("#9EFF4D"),
			emissivePad:  tcrcyMustHex("#C8FFE3"),
			glowStrength: 0.58,
			traceMetal:   0.65,
			padMetal:     0.82,
			bgMetal:      0.05,
		}
	default: // TexCircuitryStylePCB
		return tcrcyPalette{
			bg:           tcrcyMustHex("#0D4A2B"),
			bgAlt:        tcrcyMustHex("#125B36"),
			trace:        tcrcyMustHex("#238A52"),
			traceAlt:     tcrcyMustHex("#2EA362"),
			pad:          tcrcyMustHex("#D7A652"),
			hole:         tcrcyMustHex("#09160E"),
			chipBody:     tcrcyMustHex("#1B1E22"),
			chipBevel:    tcrcyMustHex("#2F343B"),
			chipMark:     tcrcyMustHex("#8B959E"),
			pin:          tcrcyMustHex("#CFD5DC"),
			emissive:     tcrcyMustHex("#36D97A"),
			emissiveAlt:  tcrcyMustHex("#63F29E"),
			emissivePad:  tcrcyMustHex("#FFD166"),
			glowStrength: 0.14,
			traceMetal:   0.86,
			padMetal:     0.96,
			bgMetal:      0.03,
		}
	}
}

func tcrcyResolve(opts TexCircuitryOptions) (tcrcyParams, error) {
	if opts.Width < MinTexCircuitryDim || opts.Width > MaxTexCircuitryDim {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: width must be between %d and %d, got %d", MinTexCircuitryDim, MaxTexCircuitryDim, opts.Width)
	}
	if opts.Height < MinTexCircuitryDim || opts.Height > MaxTexCircuitryDim {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: height must be between %d and %d, got %d", MinTexCircuitryDim, MaxTexCircuitryDim, opts.Height)
	}
	styleStr := string(opts.Style)
	if strings.TrimSpace(styleStr) == "" {
		styleStr = string(DefaultTexCircuitryStyle)
	}
	style, err := ParseTexCircuitryStyle(styleStr)
	if err != nil {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: %w", err)
	}
	modeStr := string(opts.Mode)
	if strings.TrimSpace(modeStr) == "" {
		modeStr = string(DefaultTexCircuitryMode)
	}
	mode, err := ParseTexCircuitryMode(modeStr)
	if err != nil {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: %w", err)
	}
	if opts.Grid < MinTexCircuitryGrid || opts.Grid > MaxTexCircuitryGrid {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: grid must be between %d and %d, got %d", MinTexCircuitryGrid, MaxTexCircuitryGrid, opts.Grid)
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < MinTexCircuitryDensity || opts.Density > MaxTexCircuitryDensity {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: density must be between %g and %g, got %v", MinTexCircuitryDensity, MaxTexCircuitryDensity, opts.Density)
	}
	if opts.Chips < MinTexCircuitryChips || opts.Chips > MaxTexCircuitryChips {
		return tcrcyParams{}, fmt.Errorf("gen tex circuitry: chips must be between %d and %d, got %d", MinTexCircuitryChips, MaxTexCircuitryChips, opts.Chips)
	}

	pal := tcrcyStylePalette(style)
	if strings.TrimSpace(opts.BgColor) != "" {
		c, err := tcrcyParseHex(opts.BgColor)
		if err != nil {
			return tcrcyParams{}, diag.Usagef("-bg-color: %v", err)
		}
		pal.bg = c
		pal.bgAlt = tcrcyMixRGB(c, tcrcyRGB{1, 1, 1}, 0.10)
	}
	if strings.TrimSpace(opts.TraceColor) != "" {
		c, err := tcrcyParseHex(opts.TraceColor)
		if err != nil {
			return tcrcyParams{}, diag.Usagef("-trace-color: %v", err)
		}
		pal.trace = c
		pal.traceAlt = tcrcyMixRGB(c, tcrcyRGB{1, 1, 1}, 0.18)
		pal.emissive = c
		pal.emissiveAlt = tcrcyMixRGB(c, tcrcyRGB{1, 1, 1}, 0.25)
	}
	if strings.TrimSpace(opts.PadColor) != "" {
		c, err := tcrcyParseHex(opts.PadColor)
		if err != nil {
			return tcrcyParams{}, diag.Usagef("-pad-color: %v", err)
		}
		pal.pad = c
		pal.emissivePad = c
	}

	return tcrcyParams{
		width:   opts.Width,
		height:  opts.Height,
		style:   style,
		mode:    mode,
		grid:    opts.Grid,
		density: opts.Density,
		chips:   opts.Chips,
		seed:    opts.Seed,
		pal:     pal,
	}, nil
}

// TexCircuitry synthesizes a single procedural seamless circuitry PBR texture for opts.Mode.
func TexCircuitry(opts TexCircuitryOptions) (*image.NRGBA, TexCircuitryReport, error) {
	p, err := tcrcyResolve(opts)
	if err != nil {
		return nil, TexCircuitryReport{}, err
	}
	imgs, report, err := tcrcyRenderModes(p, []TexCircuitryMode{p.mode})
	if err != nil {
		return nil, TexCircuitryReport{}, err
	}
	return imgs[p.mode], report, nil
}

// TexCircuitrySet synthesizes one or more PBR channel maps from a single deterministic board layout.
func TexCircuitrySet(opts TexCircuitryOptions, modes []TexCircuitryMode) (map[TexCircuitryMode]*image.NRGBA, TexCircuitryReport, error) {
	p, err := tcrcyResolve(opts)
	if err != nil {
		return nil, TexCircuitryReport{}, err
	}
	if len(modes) == 0 {
		modes = []TexCircuitryMode{p.mode}
	}
	return tcrcyRenderModes(p, modes)
}

// TexCircuitryFile synthesizes a circuitry texture and writes it to outPath as a PNG.
func TexCircuitryFile(outPath string, opts TexCircuitryOptions) (TexCircuitryReport, error) {
	return TexCircuitryFiles(TexCircuitryOutputs{Primary: outPath}, opts)
}

// TexCircuitryFiles synthesizes the primary mode and any requested companion PBR maps and writes each PNG.
func TexCircuitryFiles(outs TexCircuitryOutputs, opts TexCircuitryOptions) (TexCircuitryReport, error) {
	if strings.TrimSpace(outs.Primary) == "" {
		return TexCircuitryReport{}, fmt.Errorf("gen tex circuitry: output path is required")
	}
	p, err := tcrcyResolve(opts)
	if err != nil {
		return TexCircuitryReport{}, err
	}

	need := make([]TexCircuitryMode, 0, 4)
	seen := make(map[TexCircuitryMode]bool, 4)
	addMode := func(m TexCircuitryMode) {
		if !seen[m] {
			seen[m] = true
			need = append(need, m)
		}
	}
	addMode(p.mode)
	if strings.TrimSpace(outs.Emissive) != "" {
		addMode(TexCircuitryModeEmissive)
	}
	if strings.TrimSpace(outs.Height) != "" {
		addMode(TexCircuitryModeHeight)
	}
	if strings.TrimSpace(outs.Metallic) != "" {
		addMode(TexCircuitryModeMetallic)
	}

	imgs, report, err := tcrcyRenderModes(p, need)
	if err != nil {
		return TexCircuitryReport{}, err
	}

	writeOne := func(path string, img *image.NRGBA) error {
		dir := filepath.Dir(path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("gen tex circuitry: create output directory %s: %w", dir, err)
			}
		}
		return WritePNG(path, img)
	}

	if err := writeOne(outs.Primary, imgs[p.mode]); err != nil {
		return TexCircuitryReport{}, err
	}
	report.Output = outs.Primary

	if strings.TrimSpace(outs.Emissive) != "" {
		if err := writeOne(outs.Emissive, imgs[TexCircuitryModeEmissive]); err != nil {
			return TexCircuitryReport{}, err
		}
		report.OutEmissive = outs.Emissive
	}
	if strings.TrimSpace(outs.Height) != "" {
		if err := writeOne(outs.Height, imgs[TexCircuitryModeHeight]); err != nil {
			return TexCircuitryReport{}, err
		}
		report.OutHeight = outs.Height
	}
	if strings.TrimSpace(outs.Metallic) != "" {
		if err := writeOne(outs.Metallic, imgs[TexCircuitryModeMetallic]); err != nil {
			return TexCircuitryReport{}, err
		}
		report.OutMetallic = outs.Metallic
	}

	return report, nil
}

func tcrcyBuildBoard(p tcrcyParams) *tcrcyBoard {
	rng := tcrcyNewRNG(p.seed ^ tcrcyStyleSalt(p.style))
	nx := p.grid
	ny := p.grid
	hexMode := p.style == TexCircuitryStyleAlien
	if hexMode && ny%2 != 0 {
		// Ensure even row count so staggered hex rows wrap seamlessly across v=1 -> v=0.
		ny--
	}

	b := &tcrcyBoard{
		nx:        nx,
		ny:        ny,
		hexMode:   hexMode,
		segBucket: make([][]int, nx*ny),
		viaBucket: make([][]int, nx*ny),
	}

	occupied := make([]bool, nx*ny)
	diagUsed := make([]bool, nx*ny)

	cellIdx := func(x, y int) int {
		return tcrcyMod(y, ny)*nx + tcrcyMod(x, nx)
	}
	nodeUV := func(x, y int) (float64, float64) {
		wx := tcrcyMod(x, nx)
		wy := tcrcyMod(y, ny)
		u := (float64(wx) + 0.5) / float64(nx)
		if hexMode && (wy&1) == 1 {
			u = tcrcyWrap01((float64(wx) + 1.0) / float64(nx))
		}
		v := (float64(wy) + 0.5) / float64(ny)
		return u, v
	}

	// Place IC chip packages on non-overlapping toroidal footprints.
	maxChipW := 3
	maxChipH := 3
	if p.grid >= 32 {
		maxChipW = 4
		maxChipH = 4
	}
	if p.grid <= 10 {
		maxChipW = 2
		maxChipH = 2
	}

	type chipSeed struct {
		x, y int
		dir  int
	}
	var pinStarts []chipSeed

	for i := 0; i < p.chips; i++ {
		placed := false
		for attempt := 0; attempt < 64; attempt++ {
			cw := 2 + rng.Intn(maxChipW-1)
			ch := 2 + rng.Intn(maxChipH-1)
			gx := rng.Intn(nx)
			gy := rng.Intn(ny)

			// Check footprint + 1-cell clearance halo on the torus.
			ok := true
			for dy := -1; dy <= ch; dy++ {
				for dx := -1; dx <= cw; dx++ {
					if occupied[cellIdx(gx+dx, gy+dy)] {
						ok = false
						break
					}
				}
				if !ok {
					break
				}
			}
			if !ok {
				continue
			}

			for dy := 0; dy < ch; dy++ {
				for dx := 0; dx < cw; dx++ {
					occupied[cellIdx(gx+dx, gy+dy)] = true
				}
			}

			cellU := 1.0 / float64(nx)
			cellV := 1.0 / float64(ny)
			cu := tcrcyWrap01((float64(gx) + 0.5*float64(cw)) * cellU)
			cv := tcrcyWrap01((float64(gy) + 0.5*float64(ch)) * cellV)
			hu := 0.5*float64(cw)*cellU - 0.14*cellU
			hv := 0.5*float64(ch)*cellV - 0.14*cellV
			minCell := math.Min(cellU, cellV)

			b.chips = append(b.chips, tcrcyChip{
				cu:       cu,
				cv:       cv,
				hu:       hu,
				hv:       hv,
				pinStep:  minCell * 0.5,
				pinLen:   minCell * 0.24,
				pinHalfW: minCell * 0.095,
				pinsX:    cw * 2,
				pinsY:    ch * 2,
			})

			// Seed trace walkers right outside the chip perimeter so traces radiate from pins.
			for dx := 0; dx < cw; dx++ {
				pinStarts = append(pinStarts, chipSeed{x: gx + dx, y: gy - 1, dir: 6})
				pinStarts = append(pinStarts, chipSeed{x: gx + dx, y: gy + ch, dir: 2})
			}
			for dy := 0; dy < ch; dy++ {
				pinStarts = append(pinStarts, chipSeed{x: gx - 1, y: gy + dy, dir: 4})
				pinStarts = append(pinStarts, chipSeed{x: gx + cw, y: gy + dy, dir: 0})
			}

			placed = true
			break
		}
		if !placed {
			break
		}
	}

	cellSize := 1.0 / float64(p.grid)
	baseHalfW := cellSize * 0.115
	switch p.style {
	case TexCircuitryStyleBlueprint:
		baseHalfW = cellSize * 0.085
	case TexCircuitryStyleGold:
		baseHalfW = cellSize * 0.125
	case TexCircuitryStyleAlien:
		baseHalfW = cellSize * 0.105
	}

	viaShape := 0
	switch p.style {
	case TexCircuitryStyleGold:
		viaShape = 1 // octagonal contact pads
	case TexCircuitryStyleAlien:
		viaShape = 2 // hexagonal bioluminescent nodes
	case TexCircuitryStyleBlueprint:
		viaShape = 3 // diamond/schematic terminal nodes
	}

	viaOuter := cellSize * 0.27
	viaInner := cellSize * 0.11
	if p.style == TexCircuitryStyleAlien {
		viaOuter = cellSize * 0.30
		viaInner = cellSize * 0.12
	}

	addSeg := func(x0, y0, x1, y1 int, widthScale float64, accent bool) {
		u0, v0 := nodeUV(x0, y0)
		u1, v1 := nodeUV(x1, y1)
		du := tcrcyWrapDelta(u1 - u0)
		dv := tcrcyWrapDelta(v1 - v0)
		mx := tcrcyWrap01(u0 + 0.5*du)
		my := tcrcyWrap01(v0 + 0.5*dv)
		seg := tcrcySeg{
			mx:        mx,
			my:        my,
			hx:        0.5 * du,
			hy:        0.5 * dv,
			halfWidth: baseHalfW * widthScale,
			accent:    accent,
		}
		idx := len(b.segs)
		b.segs = append(b.segs, seg)
		b.insertSeg(idx, x0, y0, x1, y1)
	}

	addVia := func(x, y int, accent bool, radiusScale float64) {
		u, v := nodeUV(x, y)
		via := tcrcyVia{
			u:      u,
			v:      v,
			outerR: viaOuter * radiusScale,
			innerR: viaInner * radiusScale,
			accent: accent,
			shape:  viaShape,
		}
		idx := len(b.vias)
		b.vias = append(b.vias, via)
		b.insertVia(idx, x, y)
	}

	// Count available cells for trace routing.
	freeCells := 0
	for _, occ := range occupied {
		if !occ {
			freeCells++
		}
	}
	targetFilled := int(math.Round(float64(freeCells) * p.density))
	filled := 0

	// 8 directions for square lattice: E, SE, S, SW, W, NW, N, NE.
	dirs8 := [8][2]int{
		{1, 0}, {1, 1}, {0, 1}, {-1, 1},
		{-1, 0}, {-1, -1}, {0, -1}, {1, -1},
	}

	hexNeighbors := func(y int) [6][2]int {
		if (tcrcyMod(y, ny) & 1) == 0 {
			return [6][2]int{{1, 0}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}}
		}
		return [6][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 0}, {0, -1}, {1, -1}}
	}

	canStep := func(cx, cy, dx, dy int) bool {
		tx, ty := cx+dx, cy+dy
		if occupied[cellIdx(tx, ty)] {
			return false
		}
		if !hexMode && dx != 0 && dy != 0 {
			// Prevent crossing diagonal traces inside the same unit square.
			minX := cx
			if dx < 0 {
				minX = cx - 1
			}
			minY := cy
			if dy < 0 {
				minY = cy - 1
			}
			if diagUsed[cellIdx(minX, minY)] {
				return false
			}
		}
		return true
	}

	markDiag := func(cx, cy, dx, dy int) {
		if !hexMode && dx != 0 && dy != 0 {
			minX := cx
			if dx < 0 {
				minX = cx - 1
			}
			minY := cy
			if dy < 0 {
				minY = cy - 1
			}
			diagUsed[cellIdx(minX, minY)] = true
		}
	}

	walkTrace := func(sx, sy, initDir int, accent bool, widthScale float64) {
		if occupied[cellIdx(sx, sy)] {
			return
		}
		occupied[cellIdx(sx, sy)] = true
		filled++
		addVia(sx, sy, accent, 0.92+0.18*rng.Float64())

		cx, cy := sx, sy
		curDir := initDir
		maxLen := 4 + rng.Intn(p.grid/2+4)
		steps := 0

		for step := 0; step < maxLen && filled < targetFilled; step++ {
			var candidates [][3]int // dx, dy, dirIdx
			if hexMode {
				nb := hexNeighbors(cy)
				// Prefer straight (0), slight turn (+1/-1), then wider turn (+2/-2).
				offsets := []int{0, 1, 5, 2, 4}
				if rng.Float64() < 0.35 {
					offsets[0], offsets[1] = offsets[1], offsets[0]
				}
				for _, off := range offsets {
					d := (curDir + off) % 6
					dx, dy := nb[d][0], nb[d][1]
					if canStep(cx, cy, dx, dy) {
						candidates = append(candidates, [3]int{dx, dy, d})
					}
				}
			} else if p.style == TexCircuitryStyleBlueprint {
				// Orthogonal-only routing: directions 0, 2, 4, 6.
				orthoCur := (curDir / 2) * 2
				offsets := []int{0, 2, 6}
				if rng.Float64() < 0.30 {
					offsets[0], offsets[1] = offsets[1], offsets[0]
				}
				for _, off := range offsets {
					d := (orthoCur + off) % 8
					dx, dy := dirs8[d][0], dirs8[d][1]
					if canStep(cx, cy, dx, dy) {
						candidates = append(candidates, [3]int{dx, dy, d})
					}
				}
			} else {
				// 45-degree + Manhattan routing: prefer straight or 45-deg turn, then 90-deg.
				offsets := []int{0, 1, 7, 2, 6}
				if rng.Float64() < 0.28 {
					// Occasional deliberate 45-degree chamfer turn.
					if rng.Intn(2) == 0 {
						offsets[0], offsets[1] = offsets[1], offsets[0]
					} else {
						offsets[0], offsets[2] = offsets[2], offsets[0]
					}
				}
				for _, off := range offsets {
					d := (curDir + off) % 8
					dx, dy := dirs8[d][0], dirs8[d][1]
					if canStep(cx, cy, dx, dy) {
						candidates = append(candidates, [3]int{dx, dy, d})
					}
				}
			}

			if len(candidates) == 0 {
				break
			}
			chosen := candidates[0]
			dx, dy, nextDir := chosen[0], chosen[1], chosen[2]
			markDiag(cx, cy, dx, dy)
			nxCell, nyCell := cx+dx, cy+dy
			occupied[cellIdx(nxCell, nyCell)] = true
			filled++
			addSeg(cx, cy, nxCell, nyCell, widthScale, accent)
			cx, cy = nxCell, nyCell
			curDir = nextDir
			steps++
		}

		if steps > 0 {
			addVia(cx, cy, accent, 0.90+0.20*rng.Float64())
		}
	}

	// First route traces outward from IC chip pins.
	for _, ps := range pinStarts {
		if filled >= targetFilled {
			break
		}
		if rng.Float64() > p.density {
			continue
		}
		accent := tcrcyPickAccent(p.style, rng)
		wScale := 0.85 + 0.30*rng.Float64()
		initDir := ps.dir
		if hexMode {
			initDir = rng.Intn(6)
		}
		walkTrace(ps.x, ps.y, initDir, accent, wScale)
	}

	// Shuffle all grid cells deterministically and route remaining traces up to target density.
	order := make([]int, nx*ny)
	for i := range order {
		order[i] = i
	}
	for i := len(order) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		order[i], order[j] = order[j], order[i]
	}

	for _, id := range order {
		if filled >= targetFilled {
			break
		}
		if occupied[id] {
			continue
		}
		sx := id % nx
		sy := id / nx
		accent := tcrcyPickAccent(p.style, rng)
		wScale := 0.82 + 0.38*rng.Float64()
		initDir := rng.Intn(8)
		if hexMode {
			initDir = rng.Intn(6)
		} else if p.style == TexCircuitryStyleBlueprint {
			initDir = rng.Intn(4) * 2
		}
		walkTrace(sx, sy, initDir, accent, wScale)
	}

	return b
}

func (b *tcrcyBoard) insertSeg(segIdx, x0, y0, x1, y1 int) {
	// Register segment in a 3x3 cell neighborhood around both endpoints for glow & bevel queries.
	seen := make(map[int]bool, 16)
	addAround := func(cx, cy int) {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				bi := tcrcyMod(cy+dy, b.ny)*b.nx + tcrcyMod(cx+dx, b.nx)
				if !seen[bi] {
					seen[bi] = true
					b.segBucket[bi] = append(b.segBucket[bi], segIdx)
				}
			}
		}
	}
	addAround(x0, y0)
	addAround(x1, y1)
}

func (b *tcrcyBoard) insertVia(viaIdx, cx, cy int) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			bi := tcrcyMod(cy+dy, b.ny)*b.nx + tcrcyMod(cx+dx, b.nx)
			b.viaBucket[bi] = append(b.viaBucket[bi], viaIdx)
		}
	}
}

func tcrcyPickAccent(style TexCircuitryStyle, rng *tcrcyRNG) bool {
	switch style {
	case TexCircuitryStyleCyberpunk:
		return rng.Float64() < 0.38
	case TexCircuitryStyleAlien:
		return rng.Float64() < 0.30
	default:
		return rng.Float64() < 0.22
	}
}

func tcrcyStyleSalt(style TexCircuitryStyle) int64 {
	switch style {
	case TexCircuitryStylePCB:
		return 0x101
	case TexCircuitryStyleCyberpunk:
		return 0x202
	case TexCircuitryStyleGold:
		return 0x303
	case TexCircuitryStyleBlueprint:
		return 0x404
	case TexCircuitryStyleAlien:
		return 0x505
	default:
		return 0
	}
}

func tcrcyRenderModes(p tcrcyParams, modes []TexCircuitryMode) (map[TexCircuitryMode]*image.NRGBA, TexCircuitryReport, error) {
	board := tcrcyBuildBoard(p)

	imgs := make(map[TexCircuitryMode]*image.NRGBA, len(modes))
	wantAlbedo := false
	wantEmissive := false
	wantHeight := false
	wantMetallic := false
	for _, m := range modes {
		imgs[m] = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
		switch m {
		case TexCircuitryModeAlbedo:
			wantAlbedo = true
		case TexCircuitryModeEmissive:
			wantEmissive = true
		case TexCircuitryModeHeight:
			wantHeight = true
		case TexCircuitryModeMetallic:
			wantMetallic = true
		}
	}

	minDim := float64(p.width)
	if float64(p.height) < minDim {
		minDim = float64(p.height)
	}
	aa := 1.25 / minDim
	cellU := 1.0 / float64(board.nx)
	cellV := 1.0 / float64(board.ny)
	glowRadius := math.Min(cellU, cellV) * 0.42
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var primaryLumaSum float64

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		by := int(v * float64(board.ny))
		if by >= board.ny {
			by = board.ny - 1
		}
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			bx := int(u * float64(board.nx))
			if bx >= board.nx {
				bx = board.nx - 1
			}
			bi := by*board.nx + bx

			// Evaluate substrate periodic micro-pattern in [0, 1].
			subPattern := tcrcySubstratePattern(p.style, u, v, float64(p.grid))

			// Evaluate trace segments in bucket.
			minTraceSD := 1e9
			traceAccent := false
			traceGlow := 0.0
			traceGlowAccent := false

			for _, si := range board.segBucket[bi] {
				seg := &board.segs[si]
				du := tcrcyWrapDelta(u - seg.mx)
				dv := tcrcyWrapDelta(v - seg.my)
				d := tcrcyPointSegDist(du, dv, seg.hx, seg.hy)
				sd := d - seg.halfWidth
				if sd < minTraceSD {
					minTraceSD = sd
					traceAccent = seg.accent
				}
				if d < seg.halfWidth+glowRadius {
					g := math.Exp(-math.Max(0, sd) / (glowRadius * 0.36))
					if g > traceGlow {
						traceGlow = g
						traceGlowAccent = seg.accent
					}
				}
			}
			traceMask := tcrcySmoothstep(aa, -aa, minTraceSD)
			traceBevel := tcrcySmoothstep(aa*1.8, -aa*2.2, minTraceSD)

			// Evaluate vias / pads in bucket.
			minViaPadSD := 1e9
			minViaHoleSD := 1e9
			viaAccent := false
			viaGlow := 0.0
			viaGlowAccent := false

			for _, vi := range board.viaBucket[bi] {
				via := &board.vias[vi]
				du := tcrcyWrapDelta(u - via.u)
				dv := tcrcyWrapDelta(v - via.v)
				d := tcrcyViaDist(du, dv, via.shape)
				sdPad := d - via.outerR
				if sdPad < minViaPadSD {
					minViaPadSD = sdPad
					viaAccent = via.accent
				}
				sdHole := math.Hypot(du, dv) - via.innerR
				if sdHole < minViaHoleSD {
					minViaHoleSD = sdHole
				}
				if d < via.outerR+glowRadius*1.2 {
					g := math.Exp(-math.Max(0, sdPad) / (glowRadius * 0.44))
					if g > viaGlow {
						viaGlow = g
						viaGlowAccent = via.accent
					}
				}
			}
			viaPadMask := tcrcySmoothstep(aa, -aa, minViaPadSD)
			viaHoleMask := tcrcySmoothstep(aa, -aa, minViaHoleSD)
			viaRingMask := viaPadMask * (1.0 - viaHoleMask)

			// Evaluate IC chip packages & metallic pins.
			chipBodyMask := 0.0
			chipBevelMask := 0.0
			chipMarkMask := 0.0
			pinMask := 0.0

			for ci := range board.chips {
				ch := &board.chips[ci]
				du := tcrcyWrapDelta(u - ch.cu)
				dv := tcrcyWrapDelta(v - ch.cv)

				// Rounded/chamfered box SDF for chip body.
				boxSD := tcrcyBoxSDF(du, dv, ch.hu, ch.hv)
				bm := tcrcySmoothstep(aa, -aa, boxSD)
				if bm > chipBodyMask {
					chipBodyMask = bm
					// Inner bevel ring near package perimeter.
					bevelBand := math.Min(ch.hu, ch.hv) * 0.14
					if boxSD < 0 && boxSD > -bevelBand {
						chipBevelMask = bm
					}
					// Pin-1 orientation dot in top-left corner and subtle silkscreen band.
					dotU := du + ch.hu*0.64
					dotV := dv + ch.hv*0.64
					dotR := math.Min(ch.hu, ch.hv) * 0.13
					dotM := tcrcySmoothstep(aa, -aa, math.Hypot(dotU, dotV)-dotR)
					stripeM := tcrcySmoothstep(aa, -aa, math.Abs(dv)-ch.hv*0.07) * tcrcySmoothstep(aa, -aa, math.Abs(du)-ch.hu*0.58)
					mark := math.Max(dotM, stripeM*0.65)
					if mark > chipMarkMask {
						chipMarkMask = mark
					}
				}

				// Protruding QFP metallic pins along all 4 sides.
				if math.Abs(du) <= ch.hu+ch.pinLen+aa*2 && math.Abs(dv) <= ch.hv+ch.pinLen+aa*2 {
					pm := tcrcyEvalChipPins(du, dv, ch, aa)
					if pm > pinMask {
						pinMask = pm
					}
				}
			}
			// Pins sit outside the chip body.
			pinMask *= 1.0 - chipBodyMask

			// Compute Albedo.
			var alb tcrcyRGB
			if wantAlbedo {
				alb = tcrcyMixRGB(p.pal.bg, p.pal.bgAlt, subPattern)

				// Add subtle glow tint onto substrate for glowing styles.
				if p.pal.glowStrength > 0.25 {
					if traceGlow > 0 {
						gc := p.pal.emissive
						if traceGlowAccent {
							gc = p.pal.emissiveAlt
						}
						alb = tcrcyScreenAddRGB(alb, gc, traceGlow*p.pal.glowStrength*0.28)
					}
					if viaGlow > 0 {
						gc := p.pal.emissivePad
						if viaGlowAccent {
							gc = p.pal.emissiveAlt
						}
						alb = tcrcyScreenAddRGB(alb, gc, viaGlow*p.pal.glowStrength*0.32)
					}
				}

				// Composite traces with slight highlight on center crest.
				if traceMask > 0 {
					tc := p.pal.trace
					if traceAccent {
						tc = p.pal.traceAlt
					}
					crest := tcrcyClamp01(0.85 + 0.20*traceBevel)
					alb = tcrcyMixRGB(alb, tcrcyScaleRGB(tc, crest), traceMask)
				}

				// Composite via pads and recessed drill holes.
				if viaPadMask > 0 {
					pc := p.pal.pad
					if p.style == TexCircuitryStyleCyberpunk && viaAccent {
						pc = tcrcyMixRGB(p.pal.emissiveAlt, tcrcyRGB{1, 1, 1}, 0.35)
					}
					alb = tcrcyMixRGB(alb, pc, viaPadMask)
				}
				if viaHoleMask > 0 {
					if p.style == TexCircuitryStyleAlien {
						// Bioluminescent bright nucleus in alien nodes.
						alb = tcrcyMixRGB(alb, tcrcyRGB{0.92, 1.0, 0.96}, viaHoleMask)
					} else {
						alb = tcrcyMixRGB(alb, p.pal.hole, viaHoleMask)
					}
				}

				// Composite chip pins and IC package bodies on top.
				if pinMask > 0 {
					alb = tcrcyMixRGB(alb, p.pal.pin, pinMask)
				}
				if chipBodyMask > 0 {
					cc := p.pal.chipBody
					if chipBevelMask > 0 {
						cc = tcrcyMixRGB(cc, p.pal.chipBevel, chipBevelMask*0.75)
					}
					if chipMarkMask > 0 {
						cc = tcrcyMixRGB(cc, p.pal.chipMark, chipMarkMask*0.85)
					}
					alb = tcrcyMixRGB(alb, cc, chipBodyMask)
				}

				tcrcySetPixelRGB(imgs[TexCircuitryModeAlbedo], x, y, alb)
			}

			// Compute Emissive (pure black substrate & IC chip bodies; glowing traces & pads).
			var emi tcrcyRGB
			if wantEmissive {
				// Chip body suppresses underlying glow so chips stay pure black.
				occluder := 1.0 - chipBodyMask

				if occluder > 0 {
					// Soft bloom halo around traces and vias.
					if traceGlow > 0 {
						gc := p.pal.emissive
						if traceGlowAccent {
							gc = p.pal.emissiveAlt
						}
						emi = tcrcyAddRGB(emi, tcrcyScaleRGB(gc, traceGlow*0.42))
					}
					if viaGlow > 0 {
						gc := p.pal.emissivePad
						if viaGlowAccent {
							gc = p.pal.emissiveAlt
						}
						emi = tcrcyAddRGB(emi, tcrcyScaleRGB(gc, viaGlow*0.48))
					}
					// Bright trace core.
					if traceMask > 0 {
						tc := p.pal.emissive
						if traceAccent {
							tc = p.pal.emissiveAlt
						}
						emi = tcrcyMixRGB(emi, tc, traceMask)
					}
					// Bright via pad ring (or full glowing core for alien/blueprint).
					if viaPadMask > 0 {
						pc := p.pal.emissivePad
						if viaAccent && p.style == TexCircuitryStyleCyberpunk {
							pc = p.pal.emissiveAlt
						}
						if p.style == TexCircuitryStyleAlien {
							emi = tcrcyMixRGB(emi, pc, viaPadMask)
							if viaHoleMask > 0 {
								emi = tcrcyMixRGB(emi, tcrcyRGB{1, 1, 1}, viaHoleMask)
							}
						} else {
							emi = tcrcyMixRGB(emi, pc, viaRingMask)
							if viaHoleMask > 0 {
								emi = tcrcyScaleRGB(emi, 1.0-viaHoleMask)
							}
						}
					}
					emi = tcrcyScaleRGB(emi, occluder)
				}

				tcrcySetPixelRGB(imgs[TexCircuitryModeEmissive], x, y, emi)
			}

			// Compute Height (recessed drill holes < substrate < traces/pads/pins < raised IC chips).
			var hVal float64
			if wantHeight {
				hVal = 0.28 + 0.04*subPattern
				if traceMask > 0 {
					hTrace := 0.56 + 0.08*traceBevel
					hVal = tcrcyLerp(hVal, hTrace, traceMask)
				}
				if viaPadMask > 0 {
					hVal = tcrcyLerp(hVal, 0.66, viaPadMask)
				}
				if viaHoleMask > 0 {
					hVal = tcrcyLerp(hVal, 0.06, viaHoleMask)
				}
				if pinMask > 0 {
					hVal = tcrcyLerp(hVal, 0.54, pinMask)
				}
				if chipBodyMask > 0 {
					hChip := 0.94
					if chipBevelMask > 0 {
						hChip = 0.84
					}
					hVal = tcrcyLerp(hVal, hChip, chipBodyMask)
				}
				tcrcySetPixelGray(imgs[TexCircuitryModeHeight], x, y, hVal)
			}

			// Compute Metallic (metallic traces, pads, pins vs matte dielectric substrate & chip epoxy).
			var mVal float64
			if wantMetallic {
				mVal = p.pal.bgMetal
				if traceMask > 0 {
					mVal = tcrcyLerp(mVal, p.pal.traceMetal, traceMask)
				}
				if viaPadMask > 0 {
					mVal = tcrcyLerp(mVal, p.pal.padMetal, viaPadMask)
				}
				if viaHoleMask > 0 {
					mVal = tcrcyLerp(mVal, 0.04, viaHoleMask)
				}
				if pinMask > 0 {
					mVal = tcrcyLerp(mVal, 0.94, pinMask)
				}
				if chipBodyMask > 0 {
					mVal = tcrcyLerp(mVal, 0.07, chipBodyMask)
				}
				tcrcySetPixelGray(imgs[TexCircuitryModeMetallic], x, y, mVal)
			}

			switch p.mode {
			case TexCircuitryModeAlbedo:
				primaryLumaSum += tcrcyLuma(alb)
			case TexCircuitryModeEmissive:
				primaryLumaSum += tcrcyLuma(emi)
			case TexCircuitryModeHeight:
				primaryLumaSum += tcrcyClamp01(hVal)
			case TexCircuitryModeMetallic:
				primaryLumaSum += tcrcyClamp01(mVal)
			}
		}
	}

	report := TexCircuitryReport{
		Width:         p.width,
		Height:        p.height,
		Style:         string(p.style),
		Mode:          string(p.mode),
		Grid:          p.grid,
		Density:       p.density,
		Chips:         p.chips,
		PlacedChips:   len(board.chips),
		TraceSegments: len(board.segs),
		ViaCount:      len(board.vias),
		Seed:          p.seed,
		MeanLuma:      math.Round((primaryLumaSum/float64(p.width*p.height))*1e6) / 1e6,
	}
	return imgs, report, nil
}

func tcrcySubstratePattern(style TexCircuitryStyle, u, v, grid float64) float64 {
	twoPi := 2.0 * math.Pi
	switch style {
	case TexCircuitryStyleBlueprint:
		// Crisp periodic schematic grid hairlines.
		gx := math.Abs(math.Sin(u * grid * math.Pi))
		gy := math.Abs(math.Sin(v * grid * math.Pi))
		line := math.Max(tcrcySmoothstep(0.06, 0.0, gx), tcrcySmoothstep(0.06, 0.0, gy))
		return 0.15 + 0.85*line
	case TexCircuitryStyleAlien:
		// Subtle organic periodic cellular shimmer.
		w1 := math.Sin(u*grid*twoPi + math.Sin(v*grid*twoPi)*0.5)
		w2 := math.Cos(v*grid*twoPi + math.Cos(u*grid*twoPi)*0.5)
		return 0.5 + 0.25*(w1*w2)
	case TexCircuitryStyleGold:
		// Fine brushed slate grain with integer frequency.
		g1 := math.Sin(u*grid*4.0*twoPi) * 0.5
		g2 := math.Cos(v*grid*2.0*twoPi) * 0.5
		return tcrcyClamp01(0.45 + 0.25*g1 + 0.15*g2)
	case TexCircuitryStyleCyberpunk:
		// Subtle dark carbon-fiber weave.
		w := math.Sin((u+v)*grid*2.0*twoPi) * math.Sin((u-v)*grid*2.0*twoPi)
		return tcrcyClamp01(0.4 + 0.35*w)
	default: // PCB fiberglass weave
		weave := 0.5 + 0.5*math.Sin(u*grid*3.0*twoPi)*math.Sin(v*grid*3.0*twoPi)
		return weave
	}
}

func tcrcyEvalChipPins(du, dv float64, ch *tcrcyChip, aa float64) float64 {
	best := 0.0
	// Top and bottom pins.
	if math.Abs(dv) >= ch.hv-aa && math.Abs(dv) <= ch.hv+ch.pinLen+aa && ch.pinsX > 0 {
		span := ch.hu * 1.68
		if math.Abs(du) <= span*0.5+ch.pinHalfW+aa {
			step := span / float64(ch.pinsX)
			local := du + span*0.5
			idx := math.Floor(local / step)
			if idx >= 0 && idx < float64(ch.pinsX) {
				center := (idx + 0.5) * step
				dPinU := math.Abs(local-center) - ch.pinHalfW
				dPinV := math.Abs(dv) - (ch.hv + ch.pinLen)
				m := tcrcySmoothstep(aa, -aa, math.Max(dPinU, dPinV))
				if m > best {
					best = m
				}
			}
		}
	}
	// Left and right pins.
	if math.Abs(du) >= ch.hu-aa && math.Abs(du) <= ch.hu+ch.pinLen+aa && ch.pinsY > 0 {
		span := ch.hv * 1.68
		if math.Abs(dv) <= span*0.5+ch.pinHalfW+aa {
			step := span / float64(ch.pinsY)
			local := dv + span*0.5
			idx := math.Floor(local / step)
			if idx >= 0 && idx < float64(ch.pinsY) {
				center := (idx + 0.5) * step
				dPinV := math.Abs(local-center) - ch.pinHalfW
				dPinU := math.Abs(du) - (ch.hu + ch.pinLen)
				m := tcrcySmoothstep(aa, -aa, math.Max(dPinU, dPinV))
				if m > best {
					best = m
				}
			}
		}
	}
	return best
}

func tcrcyPointSegDist(px, py, hx, hy float64) float64 {
	// Distance from (px, py) to segment (-hx, -hy) .. (hx, hy).
	lenSq := hx*hx + hy*hy
	if lenSq < 1e-18 {
		return math.Hypot(px, py)
	}
	t := (px*hx + py*hy) / lenSq
	if t < -1.0 {
		t = -1.0
	} else if t > 1.0 {
		t = 1.0
	}
	dx := px - t*hx
	dy := py - t*hy
	return math.Hypot(dx, dy)
}

func tcrcyViaDist(dx, dy float64, shape int) float64 {
	ax, ay := math.Abs(dx), math.Abs(dy)
	switch shape {
	case 1: // octagon
		return math.Max(math.Max(ax, ay), (ax+ay)*0.7071067811865476)
	case 2: // hexagon
		return math.Max(ax*0.8660254037844386+ay*0.5, ay)
	case 3: // diamond
		return (ax + ay) * 0.78
	default: // circle
		return math.Hypot(ax, ay)
	}
}

func tcrcyBoxSDF(dx, dy, hx, hy float64) float64 {
	qx := math.Abs(dx) - hx
	qy := math.Abs(dy) - hy
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0)
}

func tcrcyWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	if v >= 1.0 {
		v -= 1.0
	}
	return v
}

func tcrcyWrapDelta(d float64) float64 {
	d -= math.Round(d)
	return d
}

func tcrcyMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tcrcySmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrcyClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrcyClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tcrcyLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrcyMixRGB(a, b tcrcyRGB, t float64) tcrcyRGB {
	return tcrcyRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrcyScaleRGB(c tcrcyRGB, s float64) tcrcyRGB {
	return tcrcyRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcrcyAddRGB(a, b tcrcyRGB) tcrcyRGB {
	return tcrcyRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func tcrcyScreenAddRGB(dst, src tcrcyRGB, weight float64) tcrcyRGB {
	w := tcrcyClamp01(weight)
	sr := tcrcyClamp01(src.r * w)
	sg := tcrcyClamp01(src.g * w)
	sb := tcrcyClamp01(src.b * w)
	return tcrcyRGB{
		r: 1.0 - (1.0-tcrcyClamp01(dst.r))*(1.0-sr),
		g: 1.0 - (1.0-tcrcyClamp01(dst.g))*(1.0-sg),
		b: 1.0 - (1.0-tcrcyClamp01(dst.b))*(1.0-sb),
	}
}

func tcrcyLuma(c tcrcyRGB) float64 {
	return 0.2126*tcrcyClamp01(c.r) + 0.7152*tcrcyClamp01(c.g) + 0.0722*tcrcyClamp01(c.b)
}

func tcrcyToU8(v float64) uint8 {
	return uint8(math.Round(tcrcyClamp01(v) * 255.0))
}

func tcrcySetPixelRGB(img *image.NRGBA, x, y int, c tcrcyRGB) {
	o := y*img.Stride + x*4
	img.Pix[o+0] = tcrcyToU8(c.r)
	img.Pix[o+1] = tcrcyToU8(c.g)
	img.Pix[o+2] = tcrcyToU8(c.b)
	img.Pix[o+3] = 255
}

func tcrcySetPixelGray(img *image.NRGBA, x, y int, v float64) {
	u := tcrcyToU8(v)
	o := y*img.Stride + x*4
	img.Pix[o+0] = u
	img.Pix[o+1] = u
	img.Pix[o+2] = u
	img.Pix[o+3] = 255
}

func tcrcyParseHex(raw string) (tcrcyRGB, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tcrcyRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tcrcyRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return tcrcyRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcrcyMustHex(raw string) tcrcyRGB {
	c, err := tcrcyParseHex(raw)
	if err != nil {
		panic(err)
	}
	return c
}
