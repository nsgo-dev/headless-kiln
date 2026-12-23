package mediatexpixelscale

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexPanelMode names a procedural sci-fi hull plating and bulkhead synthesis mode.
type TexPanelMode string

const (
	TexPanelHull     TexPanelMode = "hull"
	TexPanelBulkhead TexPanelMode = "bulkhead"
	TexPanelGreeble  TexPanelMode = "greeble"
	TexPanelTrim     TexPanelMode = "trim"
)

// TexPanelPreset names a curated sci-fi metallic armor and emissive color palette.
type TexPanelPreset string

const (
	TexPanelPresetTitanium      TexPanelPreset = "titanium"
	TexPanelPresetOrbitalWhite  TexPanelPreset = "orbital-white"
	TexPanelPresetMilitaryOlive TexPanelPreset = "military-olive"
	TexPanelPresetCyberDark     TexPanelPreset = "cyber-dark"
	TexPanelPresetRustFreighter TexPanelPreset = "rust-freighter"
)

const (
	DefaultTexPanelMode   = TexPanelHull
	DefaultTexPanelPreset = TexPanelPresetTitanium
	DefaultTexPanelWidth  = 512
	DefaultTexPanelHeight = 512
	MinTexPanelDim        = 64
	MaxTexPanelDim        = 4096
	DefaultTexPanelGrid   = 4
	MinTexPanelGrid       = 2
	MaxTexPanelGrid       = 16
	DefaultTexPanelBevel  = 0.06
	MinTexPanelBevel      = 0.01
	MaxTexPanelBevel      = 0.2
	DefaultTexPanelWear   = 0.2
	MinTexPanelWear       = 0.0
	MaxTexPanelWear       = 1.0
	DefaultTexPanelLights = true
	DefaultTexPanelSeed   = int64(1)
)

// ListTexPanelModes returns all supported texpanel mode names in canonical order.
func ListTexPanelModes() []string {
	return []string{
		string(TexPanelHull),
		string(TexPanelBulkhead),
		string(TexPanelGreeble),
		string(TexPanelTrim),
	}
}

// ParseTexPanelMode validates and normalizes a texpanel mode name.
func ParseTexPanelMode(raw string) (TexPanelMode, error) {
	m := TexPanelMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexPanelHull, TexPanelBulkhead, TexPanelGreeble, TexPanelTrim:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex panel mode %q (want %s)", raw, strings.Join(ListTexPanelModes(), ", "))
	}
}

// ListTexPanelPresets returns all supported texpanel preset names in canonical order.
func ListTexPanelPresets() []string {
	return []string{
		string(TexPanelPresetTitanium),
		string(TexPanelPresetOrbitalWhite),
		string(TexPanelPresetMilitaryOlive),
		string(TexPanelPresetCyberDark),
		string(TexPanelPresetRustFreighter),
	}
}

// ParseTexPanelPreset validates and normalizes a texpanel preset name.
func ParseTexPanelPreset(raw string) (TexPanelPreset, error) {
	p := TexPanelPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexPanelPresetTitanium,
		TexPanelPresetOrbitalWhite,
		TexPanelPresetMilitaryOlive,
		TexPanelPresetCyberDark,
		TexPanelPresetRustFreighter:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex panel preset %q (want %s)", raw, strings.Join(ListTexPanelPresets(), ", "))
	}
}

// TexPanelOptions configures GenerateTexPanel and GenerateTexPanelFile.
// Zero-value fields use defaults; set WearSet, LightsSet, or SeedSet when
// explicitly passing zero/false for Wear, Lights, or Seed.
type TexPanelOptions struct {
	Width        int
	Height       int
	Mode         TexPanelMode
	Preset       TexPanelPreset
	Grid         int
	Bevel        float64
	Wear         float64
	WearSet      bool
	Lights       bool
	LightsSet    bool
	HeightMap    bool
	EmissiveOnly bool
	Seed         int64
	SeedSet      bool
}

// DefaultTexPanelOptions returns TexPanelOptions populated with defaults.
func DefaultTexPanelOptions() TexPanelOptions {
	return TexPanelOptions{
		Width:        DefaultTexPanelWidth,
		Height:       DefaultTexPanelHeight,
		Mode:         DefaultTexPanelMode,
		Preset:       DefaultTexPanelPreset,
		Grid:         DefaultTexPanelGrid,
		Bevel:        DefaultTexPanelBevel,
		Wear:         DefaultTexPanelWear,
		WearSet:      true,
		Lights:       DefaultTexPanelLights,
		LightsSet:    true,
		HeightMap:    false,
		EmissiveOnly: false,
		Seed:         DefaultTexPanelSeed,
		SeedSet:      true,
	}
}

// TexPanelReport summarizes a generated sci-fi hull plating, bulkhead, greeble, or trim-sheet texture.
type TexPanelReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	PanelsGenerated  int     `json:"panelsGenerated"`
	VentsGenerated   int     `json:"ventsGenerated"`
	HeightMap        bool    `json:"heightMap"`
	EmissiveOnly     bool    `json:"emissiveOnly"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tpnlPalette struct {
	plateDark  [3]float64
	plateLight [3]float64
	seam       [3]float64
	bevelHi    [3]float64
	accent     [3]float64
	hazardDark [3]float64
	grime      [3]float64
	ledA       [3]float64
	ledB       [3]float64
}

type tpnlParams struct {
	width        int
	height       int
	mode         TexPanelMode
	preset       TexPanelPreset
	palette      tpnlPalette
	grid         int
	bevel        float64
	wear         float64
	lights       bool
	heightMap    bool
	emissiveOnly bool
	seed         int64
}

type tpnlRNG struct {
	state uint64
}

func tpnlNewRNG(seed int64) *tpnlRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &tpnlRNG{state: s}
}

func (r *tpnlRNG) NextU64() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *tpnlRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

func (r *tpnlRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

// tpnlTile represents a rectangular panel on an N x N toroidal cell grid.
type tpnlTile struct {
	gx0, gy0       int
	cw, ch         int
	tone           float64 // 0..1 plate brightness variation
	heightBias     float64 // subtle per-panel height offset
	isAccent       bool
	hasBolts       bool
	hasVent        bool
	ventHorizontal bool
	hasLight       bool
	lightSide      int // 0=top, 1=bottom, 2=left, 3=right
	lightAltColor  bool
	greebleKind    int // 0=nested sub-plate, 1=conduit bars, 2=micro vent, 3=bolt grid
	brushHoriz     bool
}

type tpnlLayout struct {
	gridN     int
	cellPanel []int
	tiles     []tpnlTile
	panels    int
	vents     int
}

type tpnlSample struct {
	rgb      [3]float64
	height   float64
	emissive [3]float64
}

// GenerateTexPanel synthesizes a seamless periodic sci-fi hull plating, bulkhead,
// greeble, or trim-sheet texture (or grayscale height map / emissive LED mask).
func GenerateTexPanel(opts TexPanelOptions) (*image.NRGBA, TexPanelReport, error) {
	p, err := tpnlResolve(opts)
	if err != nil {
		return nil, TexPanelReport{}, err
	}

	layout := tpnlBuildLayout(p)

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var s tpnlSample
			switch p.mode {
			case TexPanelBulkhead:
				s = tpnlEvalBulkhead(u, v, p, layout)
			case TexPanelGreeble:
				s = tpnlEvalGreeble(u, v, p, layout)
			case TexPanelTrim:
				s = tpnlEvalTrim(u, v, p, layout)
			default: // TexPanelHull
				s = tpnlEvalHull(u, v, p, layout)
			}

			o := rowOff + x*4
			switch {
			case p.heightMap:
				g := tpnlQuantizeU8(s.height)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			case p.emissiveOnly:
				r := tpnlQuantizeU8(s.emissive[0])
				g := tpnlQuantizeU8(s.emissive[1])
				b := tpnlQuantizeU8(s.emissive[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			default:
				r := tpnlQuantizeU8(s.rgb[0] + s.emissive[0])
				g := tpnlQuantizeU8(s.rgb[1] + s.emissive[1])
				b := tpnlQuantizeU8(s.rgb[2] + s.emissive[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tpnlSeamMAE(img)
	report := TexPanelReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		PanelsGenerated:  layout.panels,
		VentsGenerated:   layout.vents,
		HeightMap:        p.heightMap,
		EmissiveOnly:     p.emissiveOnly,
		MeanLuminance:    tpnlRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tpnlRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexPanelFile generates a procedural sci-fi panel texture and writes it atomically as PNG.
func GenerateTexPanelFile(outPath string, opts TexPanelOptions) (TexPanelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPanelReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexPanel(opts)
	if err != nil {
		return TexPanelReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexPanelReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexPanelReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tpnlResolve(opts TexPanelOptions) (tpnlParams, error) {
	if opts.HeightMap && opts.EmissiveOnly {
		return tpnlParams{}, fmt.Errorf("media: heightmap and emissive-only modes are mutually exclusive")
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexPanelWidth
	}
	if w < MinTexPanelDim || w > MaxTexPanelDim {
		return tpnlParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPanelDim, MaxTexPanelDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexPanelHeight
	}
	if h < MinTexPanelDim || h > MaxTexPanelDim {
		return tpnlParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPanelDim, MaxTexPanelDim, h)
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexPanelMode
	} else {
		var err error
		mode, err = ParseTexPanelMode(string(mode))
		if err != nil {
			return tpnlParams{}, fmt.Errorf("media: %w", err)
		}
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexPanelPreset
	} else {
		var err error
		preset, err = ParseTexPanelPreset(string(preset))
		if err != nil {
			return tpnlParams{}, fmt.Errorf("media: %w", err)
		}
	}

	grid := opts.Grid
	if grid == 0 {
		grid = DefaultTexPanelGrid
	}
	if grid < MinTexPanelGrid || grid > MaxTexPanelGrid {
		return tpnlParams{}, fmt.Errorf("media: grid must be between %d and %d, got %d", MinTexPanelGrid, MaxTexPanelGrid, grid)
	}

	bevel := opts.Bevel
	if bevel == 0 {
		bevel = DefaultTexPanelBevel
	}
	if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < MinTexPanelBevel || bevel > MaxTexPanelBevel {
		return tpnlParams{}, fmt.Errorf("media: bevel must be between %g and %g, got %v", MinTexPanelBevel, MaxTexPanelBevel, bevel)
	}

	wear := opts.Wear
	if !opts.WearSet && wear == 0 {
		wear = DefaultTexPanelWear
	}
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexPanelWear || wear > MaxTexPanelWear {
		return tpnlParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexPanelWear, MaxTexPanelWear, wear)
	}

	lights := opts.Lights
	if !opts.LightsSet {
		lights = DefaultTexPanelLights
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = DefaultTexPanelSeed
	}

	return tpnlParams{
		width:        w,
		height:       h,
		mode:         mode,
		preset:       preset,
		palette:      tpnlPaletteForPreset(preset),
		grid:         grid,
		bevel:        bevel,
		wear:         wear,
		lights:       lights,
		heightMap:    opts.HeightMap,
		emissiveOnly: opts.EmissiveOnly,
		seed:         seed,
	}, nil
}

func tpnlPaletteForPreset(preset TexPanelPreset) tpnlPalette {
	switch preset {
	case TexPanelPresetOrbitalWhite:
		return tpnlPalette{
			plateDark:  [3]float64{0.78, 0.81, 0.85},
			plateLight: [3]float64{0.91, 0.93, 0.95},
			seam:       [3]float64{0.18, 0.21, 0.25},
			bevelHi:    [3]float64{0.98, 0.99, 1.00},
			accent:     [3]float64{0.90, 0.41, 0.12},
			hazardDark: [3]float64{0.16, 0.18, 0.21},
			grime:      [3]float64{0.34, 0.36, 0.39},
			ledA:       [3]float64{1.00, 0.58, 0.16},
			ledB:       [3]float64{0.25, 0.88, 1.00},
		}
	case TexPanelPresetMilitaryOlive:
		return tpnlPalette{
			plateDark:  [3]float64{0.29, 0.33, 0.23},
			plateLight: [3]float64{0.40, 0.44, 0.32},
			seam:       [3]float64{0.10, 0.12, 0.08},
			bevelHi:    [3]float64{0.58, 0.62, 0.49},
			accent:     [3]float64{0.78, 0.59, 0.15},
			hazardDark: [3]float64{0.12, 0.13, 0.10},
			grime:      [3]float64{0.21, 0.17, 0.12},
			ledA:       [3]float64{1.00, 0.68, 0.12},
			ledB:       [3]float64{1.00, 0.36, 0.10},
		}
	case TexPanelPresetCyberDark:
		return tpnlPalette{
			plateDark:  [3]float64{0.13, 0.15, 0.20},
			plateLight: [3]float64{0.20, 0.23, 0.30},
			seam:       [3]float64{0.04, 0.05, 0.08},
			bevelHi:    [3]float64{0.36, 0.42, 0.54},
			accent:     [3]float64{0.38, 0.18, 0.58},
			hazardDark: [3]float64{0.07, 0.08, 0.12},
			grime:      [3]float64{0.08, 0.09, 0.13},
			ledA:       [3]float64{1.00, 0.14, 0.62},
			ledB:       [3]float64{0.08, 0.94, 1.00},
		}
	case TexPanelPresetRustFreighter:
		return tpnlPalette{
			plateDark:  [3]float64{0.37, 0.34, 0.30},
			plateLight: [3]float64{0.49, 0.43, 0.36},
			seam:       [3]float64{0.13, 0.10, 0.09},
			bevelHi:    [3]float64{0.66, 0.59, 0.51},
			accent:     [3]float64{0.69, 0.32, 0.15},
			hazardDark: [3]float64{0.16, 0.13, 0.11},
			grime:      [3]float64{0.47, 0.21, 0.10},
			ledA:       [3]float64{1.00, 0.54, 0.14},
			ledB:       [3]float64{1.00, 0.82, 0.34},
		}
	default: // TexPanelPresetTitanium
		return tpnlPalette{
			plateDark:  [3]float64{0.40, 0.45, 0.50},
			plateLight: [3]float64{0.55, 0.60, 0.66},
			seam:       [3]float64{0.11, 0.14, 0.17},
			bevelHi:    [3]float64{0.74, 0.80, 0.86},
			accent:     [3]float64{0.25, 0.39, 0.52},
			hazardDark: [3]float64{0.13, 0.16, 0.20},
			grime:      [3]float64{0.22, 0.20, 0.18},
			ledA:       [3]float64{0.14, 0.92, 1.00},
			ledB:       [3]float64{0.42, 0.96, 1.00},
		}
	}
}

func tpnlBuildLayout(p tpnlParams) tpnlLayout {
	switch p.mode {
	case TexPanelBulkhead:
		return tpnlBuildBulkheadLayout(p)
	case TexPanelGreeble:
		return tpnlBuildToroidalLayout(p, p.grid*3, true)
	case TexPanelTrim:
		return tpnlBuildTrimLayout(p)
	default: // TexPanelHull
		return tpnlBuildToroidalLayout(p, p.grid*2, false)
	}
}

// tpnlBuildToroidalLayout partitions an N x N toroidal cell grid into varied
// rectangular armor panels that wrap seamlessly across both U and V borders.
func tpnlBuildToroidalLayout(p tpnlParams, gridN int, isGreeble bool) tpnlLayout {
	rng := tpnlNewRNG(p.seed*1315423911 + int64(gridN)*73856093 + 17)
	total := gridN * gridN
	cellPanel := make([]int, total)
	for i := range cellPanel {
		cellPanel[i] = -1
	}

	// Build a shuffled traversal order so merged panels wrap naturally across borders.
	order := make([]int, total)
	for i := range order {
		order[i] = i
	}
	for i := total - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		order[i], order[j] = order[j], order[i]
	}

	var shapes [][2]int
	if isGreeble {
		shapes = [][2]int{{2, 2}, {2, 1}, {1, 2}, {3, 1}, {1, 3}, {1, 1}}
	} else {
		shapes = [][2]int{{3, 2}, {2, 3}, {2, 2}, {3, 1}, {1, 3}, {2, 1}, {1, 2}, {1, 1}}
	}

	var tiles []tpnlTile
	vents := 0
	lightsCount := 0

	for _, idx := range order {
		if cellPanel[idx] != -1 {
			continue
		}
		gx0 := idx % gridN
		gy0 := idx / gridN

		cw, ch := 1, 1
		// Pick a candidate shape that fits in unoccupied toroidal cells.
		startChoice := rng.Intn(len(shapes))
		for attempt := range len(shapes) {
			cand := shapes[(startChoice+attempt)%len(shapes)]
			tw, th := cand[0], cand[1]
			if tw > gridN {
				tw = gridN
			}
			if th > gridN {
				th = gridN
			}
			fits := true
			for dy := range th {
				yy := (gy0 + dy) % gridN
				for dx := range tw {
					xx := (gx0 + dx) % gridN
					if cellPanel[yy*gridN+xx] != -1 {
						fits = false
						break
					}
				}
				if !fits {
					break
				}
			}
			if fits {
				cw, ch = tw, th
				break
			}
		}

		tileIdx := len(tiles)
		for dy := range ch {
			yy := (gy0 + dy) % gridN
			for dx := range cw {
				xx := (gx0 + dx) % gridN
				cellPanel[yy*gridN+xx] = tileIdx
			}
		}

		area := cw * ch
		hasVent := false
		if isGreeble {
			hasVent = rng.Float64() < 0.22
		} else {
			hasVent = (area >= 2 && rng.Float64() < 0.24) || (area == 1 && rng.Float64() < 0.12)
		}
		if hasVent {
			vents++
		}

		hasLight := false
		if p.lights && !hasVent {
			prob := 0.26
			if isGreeble {
				prob = 0.18
			}
			if rng.Float64() < prob {
				hasLight = true
				lightsCount++
			}
		}

		tile := tpnlTile{
			gx0:            gx0,
			gy0:            gy0,
			cw:             cw,
			ch:             ch,
			tone:           rng.Float64(),
			heightBias:     (rng.Float64() - 0.5) * 0.08,
			isAccent:       !hasVent && rng.Float64() < 0.14,
			hasBolts:       area >= 2 || rng.Float64() < 0.65,
			hasVent:        hasVent,
			ventHorizontal: cw >= ch,
			hasLight:       hasLight,
			lightSide:      rng.Intn(4),
			lightAltColor:  rng.Float64() < 0.4,
			greebleKind:    rng.Intn(4),
			brushHoriz:     cw >= ch,
		}
		tiles = append(tiles, tile)
	}

	// Guarantee at least one vent and (when enabled) at least one light strip.
	if vents == 0 && len(tiles) > 0 {
		tiles[0].hasVent = true
		tiles[0].isAccent = false
		vents = 1
	}
	if p.lights && lightsCount == 0 && len(tiles) > 1 {
		tiles[len(tiles)-1].hasLight = true
	} else if p.lights && lightsCount == 0 && len(tiles) == 1 {
		tiles[0].hasLight = true
	}

	return tpnlLayout{
		gridN:     gridN,
		cellPanel: cellPanel,
		tiles:     tiles,
		panels:    len(tiles),
		vents:     vents,
	}
}

// tpnlBuildBulkheadLayout constructs deterministic per-bay metadata for heavy ribbed bulkheads.
func tpnlBuildBulkheadLayout(p tpnlParams) tpnlLayout {
	rng := tpnlNewRNG(p.seed*2654435761 + int64(p.grid)*19349663 + 53)
	n := p.grid
	tiles := make([]tpnlTile, n*n)
	vents := 0
	lightsCount := 0

	for gy := range n {
		for gx := range n {
			idx := gy*n + gx
			hasVent := rng.Float64() < 0.42
			if hasVent {
				vents++
			}
			hasLight := p.lights && rng.Float64() < 0.7
			if hasLight {
				lightsCount++
			}
			tiles[idx] = tpnlTile{
				gx0:            gx,
				gy0:            gy,
				cw:             1,
				ch:             1,
				tone:           rng.Float64(),
				heightBias:     (rng.Float64() - 0.5) * 0.06,
				isAccent:       rng.Float64() < 0.55,
				hasBolts:       true,
				hasVent:        hasVent,
				ventHorizontal: true,
				hasLight:       hasLight,
				lightAltColor:  rng.Float64() < 0.4,
			}
		}
	}

	if vents == 0 && len(tiles) > 0 {
		tiles[0].hasVent = true
		vents = 1
	}
	if p.lights && lightsCount == 0 && len(tiles) > 0 {
		tiles[0].hasLight = true
	}

	return tpnlLayout{
		gridN:  n,
		tiles:  tiles,
		panels: n * n * 3, // upper armor, mid equipment bay, lower armor per bay
		vents:  vents,
	}
}

// tpnlBuildTrimLayout constructs horizontally periodic modular trim-sheet metadata.
func tpnlBuildTrimLayout(p tpnlParams) tpnlLayout {
	rng := tpnlNewRNG(p.seed*1664525 + int64(p.grid)*1013904223 + 97)
	n := p.grid
	tiles := make([]tpnlTile, n)
	for gx := range n {
		tiles[gx] = tpnlTile{
			gx0:            gx,
			gy0:            0,
			cw:             1,
			ch:             1,
			tone:           rng.Float64(),
			heightBias:     (rng.Float64() - 0.5) * 0.05,
			isAccent:       rng.Float64() < 0.3,
			hasBolts:       true,
			hasVent:        true,
			ventHorizontal: true,
			hasLight:       p.lights,
			lightAltColor:  gx%2 == 1,
		}
	}
	return tpnlLayout{
		gridN:  n,
		tiles:  tiles,
		panels: n * 6, // 6 modular horizontal trim bands across Grid columns
		vents:  n,     // 1 louvered vent bay per column in the vent band
	}
}

// tpnlEvalHull evaluates toroidal subdivided spaceship armor plates.
func tpnlEvalHull(u, v float64, p tpnlParams, layout tpnlLayout) tpnlSample {
	N := float64(layout.gridN)
	fx := u * N
	fy := v * N
	gx := tpnlWrapInt(int(math.Floor(fx)), layout.gridN)
	gy := tpnlWrapInt(int(math.Floor(fy)), layout.gridN)
	tile := layout.tiles[layout.cellPanel[gy*layout.gridN+gx]]

	dx := fx - float64(tile.gx0)
	if dx < 0 {
		dx += N
	}
	if dx >= N {
		dx -= N
	}
	dy := fy - float64(tile.gy0)
	if dy < 0 {
		dy += N
	}
	if dy >= N {
		dy -= N
	}

	cw := float64(tile.cw)
	ch := float64(tile.ch)
	pv := dy / ch

	seamW := p.bevel * 0.65
	bevelW := p.bevel
	edgeLeft := dx
	edgeRight := cw - dx
	edgeTop := dy
	edgeBottom := ch - dy
	edgeX := math.Min(edgeLeft, edgeRight)
	edgeY := math.Min(edgeTop, edgeBottom)
	edgeDist := math.Min(edgeX, edgeY)

	// Base plate color with subtle per-panel value variation.
	baseCol := tpnlLerpRGB(p.palette.plateDark, p.palette.plateLight, tile.tone)
	if tile.isAccent {
		baseCol = tpnlLerpRGB(baseCol, p.palette.accent, 0.42)
	}

	// Periodic brushed metal grain.
	brushFreqU, brushFreqV := layout.gridN*2, layout.gridN*24
	if tile.brushHoriz {
		brushFreqU, brushFreqV = layout.gridN*24, layout.gridN*2
	}
	brush := tpnlPeriodicFBM(u, v, brushFreqU, brushFreqV, 2, p.seed+101)
	baseCol = tpnlScaleRGB(baseCol, 0.94+0.12*brush)

	// Seam groove and beveled rim profile.
	plateHeight := 0.64 + tile.heightBias
	height := plateHeight
	col := baseCol
	var emissive [3]float64

	if edgeDist < seamW {
		height = 0.08
		col = p.palette.seam
	} else if edgeDist < seamW+bevelW {
		t := (edgeDist - seamW) / bevelW
		st := tpnlSmoothstep(0, 1, t)
		height = tpnlLerp(0.10, plateHeight, st)
		// Directional bevel highlight on top/left, shadow on bottom/right,
		// peaking mid-bevel and vanishing into the occluded seam groove.
		slopeWeight := 4.0 * st * (1.0 - st)
		dirShade := 0.0
		if edgeX < edgeY {
			if edgeLeft < edgeRight {
				dirShade = 0.24 * slopeWeight
			} else {
				dirShade = -0.22 * slopeWeight
			}
		} else {
			if edgeTop < edgeBottom {
				dirShade = 0.26 * slopeWeight
			} else {
				dirShade = -0.22 * slopeWeight
			}
		}
		col = tpnlLerpRGB(p.palette.seam, baseCol, tpnlSmoothstep(0.0, 0.65, t))
		if dirShade > 0 {
			col = tpnlLerpRGB(col, p.palette.bevelHi, dirShade)
		} else {
			col = tpnlLerpRGB(col, p.palette.seam, -dirShade)
		}
	}

	// Subtle interior sub-seam line on larger panels.
	if tile.cw >= 2 && tile.ch >= 2 && edgeDist > seamW+bevelW+0.06 {
		subDist := math.Abs(pv - 0.5)
		if subDist < bevelW*0.25 {
			t := subDist / (bevelW * 0.25)
			height = tpnlLerp(0.32, height, tpnlSmoothstep(0.2, 1.0, t))
			col = tpnlLerpRGB(p.palette.seam, col, tpnlSmoothstep(0.15, 1.0, t))
		}
	}

	// Corner hex fasteners.
	if tile.hasBolts {
		boltInset := math.Max(seamW+bevelW+0.08, 0.14)
		if cw > boltInset*2.6 && ch > boltInset*2.6 {
			col, height = tpnlApplyCornerBolts(dx, dy, cw, ch, boltInset, 0.042, col, height, p.palette)
		}
	}

	// Recessed louvered vent grille.
	if tile.hasVent {
		margin := math.Max(seamW+bevelW+0.12, 0.18)
		if cw > margin*2.2 && ch > margin*2.2 {
			col, height = tpnlApplyLouverVent(dx, dy, margin, margin, cw-margin, ch-margin, tile.ventHorizontal, col, height, p.palette)
		}
	}

	// Glowing status indicator strip.
	if p.lights && tile.hasLight {
		ledCol := p.palette.ledA
		if tile.lightAltColor {
			ledCol = p.palette.ledB
		}
		col, height, emissive = tpnlApplyPanelLED(dx, dy, cw, ch, seamW+bevelW, tile.lightSide, ledCol, col, height, emissive, p.palette)
	}

	// Edge scuffing and seam grime controlled by Wear.
	if p.wear > 0 {
		col, height = tpnlApplyWear(u, v, edgeDist, seamW+bevelW, layout.gridN*4, p.wear, p.seed+307, col, height, p.palette)
	}

	return tpnlSample{
		rgb:      tpnlClampRGB(col),
		height:   tpnlClamp01(height),
		emissive: tpnlClampRGB(emissive),
	}
}

// tpnlEvalBulkhead evaluates heavy ribbed structural corridor wall panels.
func tpnlEvalBulkhead(u, v float64, p tpnlParams, layout tpnlLayout) tpnlSample {
	N := float64(layout.gridN)
	fx := u * N
	fy := v * N
	gx := tpnlWrapInt(int(math.Floor(fx)), layout.gridN)
	gy := tpnlWrapInt(int(math.Floor(fy)), layout.gridN)
	lu := fx - math.Floor(fx)
	lv := fy - math.Floor(fy)
	tile := layout.tiles[gy*layout.gridN+gx]

	seamW := p.bevel * 0.30
	bevelW := p.bevel * 0.90

	baseCol := tpnlLerpRGB(p.palette.plateDark, p.palette.plateLight, tile.tone)
	ribCol := tpnlLerpRGB(p.palette.plateDark, p.palette.seam, 0.25)
	brush := tpnlPeriodicFBM(u, v, layout.gridN*16, layout.gridN*3, 2, p.seed+211)
	baseCol = tpnlScaleRGB(baseCol, 0.94+0.12*brush)

	col := baseCol
	height := 0.58 + tile.heightBias
	var emissive [3]float64

	// Vertical structural I-beam rib columns at left/right edges of each bay.
	ribW := 0.11
	distColEdge := math.Min(lu, 1.0-lu)
	if distColEdge < ribW {
		// Raised structural pillar with recessed central flange groove.
		if distColEdge < seamW*0.7 {
			height = 0.14
			col = p.palette.seam
		} else if distColEdge > ribW-bevelW*0.55 {
			t := (ribW - distColEdge) / (bevelW * 0.55)
			st := tpnlSmoothstep(0, 1, t)
			height = tpnlLerp(0.35, 0.86, st)
			col = tpnlLerpRGB(p.palette.seam, ribCol, st)
		} else {
			height = 0.86
			col = ribCol
			// Ribbed horizontal reinforcement rungs along the column.
			rung := math.Abs(math.Mod(lv*6.0+0.5, 1.0) - 0.5)
			if rung < 0.16 {
				height = 0.92
				col = tpnlLerpRGB(col, p.palette.bevelHi, 0.22)
			}
		}
		if p.wear > 0 {
			col, height = tpnlApplyWear(u, v, distColEdge, ribW, layout.gridN*4, p.wear, p.seed+409, col, height, p.palette)
		}
		return tpnlSample{rgb: tpnlClampRGB(col), height: tpnlClamp01(height), emissive: emissive}
	}

	// Interior bay coordinates normalized to [0, 1] between vertical ribs.
	bu := (lu - ribW) / (1.0 - 2.0*ribW)

	// Horizontal structural framing bars divide each bay into 3 tiers:
	//   [0.00..0.08] & [0.92..1.00]: top/bottom recessed framing beams
	//   [0.08..0.38]: upper armor plate with glowing LED status bar
	//   [0.38..0.46]: hazard accent bar
	//   [0.46..0.72]: recessed vent / equipment channel
	//   [0.72..0.92]: lower heavy bolted kick-plate
	edgeB := math.Min(math.Min(bu, 1.0-bu), math.Min(lv, 1.0-lv))

	switch {
	case lv < 0.08 || lv > 0.92:
		// Recessed horizontal framing bar with seam groove at v=0/1.
		vEdge := math.Min(lv, 1.0-lv)
		if vEdge < seamW*0.65 {
			height = 0.10
			col = p.palette.seam
		} else {
			height = 0.42
			col = tpnlLerpRGB(p.palette.seam, ribCol, 0.65)
		}
	case lv < 0.38:
		// Upper armor plate.
		localEdge := math.Min(math.Min(bu, 1.0-bu), math.Min(lv-0.08, 0.38-lv))
		col, height = tpnlBevelShade(localEdge, seamW*0.6, bevelW*0.7, baseCol, 0.68+tile.heightBias, p.palette)
		col, height = tpnlApplyCornerBolts(bu, lv-0.08, 1.0, 0.30, 0.08, 0.028, col, height, p.palette)
		// Glowing LED status strip recessed into upper panel.
		if p.lights && tile.hasLight {
			ledCol := p.palette.ledA
			if tile.lightAltColor {
				ledCol = p.palette.ledB
			}
			col, height, emissive = tpnlApplyHorizLEDStrip(bu, lv, 0.18, 0.82, 0.21, 0.26, 4, ledCol, col, height, emissive, p.palette)
		}
	case lv < 0.46:
		// Hazard accent framing bar.
		localEdge := math.Min(math.Min(bu, 1.0-bu), math.Min(lv-0.38, 0.46-lv))
		barCol := p.palette.accent
		if tile.isAccent {
			stripe := math.Mod((bu*5.0 + (lv-0.38)*6.0), 1.0)
			if stripe < 0.5 {
				barCol = p.palette.hazardDark
			}
		} else {
			barCol = tpnlLerpRGB(baseCol, p.palette.accent, 0.5)
		}
		col, height = tpnlBevelShade(localEdge, seamW*0.45, bevelW*0.5, barCol, 0.52, p.palette)
	case lv < 0.72:
		// Mid-wall recessed louver vent or recessed sub-panel.
		localEdge := math.Min(math.Min(bu, 1.0-bu), math.Min(lv-0.46, 0.72-lv))
		col, height = tpnlBevelShade(localEdge, seamW*0.6, bevelW*0.65, tpnlScaleRGB(baseCol, 0.90), 0.56, p.palette)
		if tile.hasVent {
			col, height = tpnlApplyLouverVent(bu, lv, 0.08, 0.50, 0.92, 0.68, true, col, height, p.palette)
		} else {
			col, height = tpnlApplyCornerBolts(bu, lv-0.46, 1.0, 0.26, 0.08, 0.025, col, height, p.palette)
		}
	default:
		// Lower heavy bolted bulkhead plate.
		localEdge := math.Min(math.Min(bu, 1.0-bu), math.Min(lv-0.72, 0.92-lv))
		col, height = tpnlBevelShade(localEdge, seamW*0.6, bevelW*0.7, tpnlScaleRGB(baseCol, 0.95), 0.72+tile.heightBias, p.palette)
		col, height = tpnlApplyCornerBolts(bu, lv-0.72, 1.0, 0.20, 0.07, 0.026, col, height, p.palette)
	}

	if p.wear > 0 {
		col, height = tpnlApplyWear(u, v, edgeB, bevelW, layout.gridN*4, p.wear, p.seed+521, col, height, p.palette)
	}

	return tpnlSample{
		rgb:      tpnlClampRGB(col),
		height:   tpnlClamp01(height),
		emissive: tpnlClampRGB(emissive),
	}
}

// tpnlEvalGreeble evaluates dense micro-mechanical surface detail tiles.
func tpnlEvalGreeble(u, v float64, p tpnlParams, layout tpnlLayout) tpnlSample {
	N := float64(layout.gridN)
	fx := u * N
	fy := v * N
	gx := tpnlWrapInt(int(math.Floor(fx)), layout.gridN)
	gy := tpnlWrapInt(int(math.Floor(fy)), layout.gridN)
	tile := layout.tiles[layout.cellPanel[gy*layout.gridN+gx]]

	dx := fx - float64(tile.gx0)
	if dx < 0 {
		dx += N
	}
	if dx >= N {
		dx -= N
	}
	dy := fy - float64(tile.gy0)
	if dy < 0 {
		dy += N
	}
	if dy >= N {
		dy -= N
	}

	cw := float64(tile.cw)
	ch := float64(tile.ch)

	seamW := p.bevel * 0.42
	bevelW := p.bevel * 1.1
	edgeDist := math.Min(math.Min(dx, cw-dx), math.Min(dy, ch-dy))

	baseCol := tpnlLerpRGB(p.palette.plateDark, p.palette.plateLight, tile.tone)
	if tile.isAccent {
		baseCol = tpnlLerpRGB(baseCol, p.palette.accent, 0.38)
	}
	micro := tpnlPeriodicFBM(u, v, layout.gridN*6, layout.gridN*6, 2, p.seed+613)
	baseCol = tpnlScaleRGB(baseCol, 0.92+0.16*micro)

	col, height := tpnlBevelShade(edgeDist, seamW, bevelW, baseCol, 0.54+tile.heightBias, p.palette)
	var emissive [3]float64

	inset := math.Max(seamW+bevelW+0.07, 0.14)
	if dx > inset && dx < cw-inset && dy > inset && dy < ch-inset {
		if tile.hasVent {
			col, height = tpnlApplyLouverVent(dx, dy, inset, inset, cw-inset, ch-inset, tile.ventHorizontal, col, height, p.palette)
		} else {
			switch tile.greebleKind {
			case 0:
				// Layered nested raised sub-plate.
				subEdge := math.Min(math.Min(dx-inset, cw-inset-dx), math.Min(dy-inset, ch-inset-dy))
				subCol := tpnlLerpRGB(baseCol, p.palette.bevelHi, 0.18)
				col, height = tpnlBevelShade(subEdge, 0.02, bevelW*0.7, subCol, 0.78+tile.heightBias, p.palette)
			case 1:
				// Parallel cylindrical conduit bars.
				var coord float64
				if cw >= ch {
					coord = (dy - inset) / (ch - 2*inset)
				} else {
					coord = (dx - inset) / (cw - 2*inset)
				}
				pipe := math.Mod(coord*3.0, 1.0)
				distPipe := math.Abs(pipe - 0.5)
				if distPipe < 0.34 {
					cyl := math.Sqrt(math.Max(0, 1.0-(distPipe/0.34)*(distPipe/0.34)))
					height = 0.45 + 0.45*cyl
					col = tpnlLerpRGB(p.palette.seam, p.palette.bevelHi, 0.35+0.55*cyl)
				} else {
					height = 0.22
					col = p.palette.seam
				}
			case 2:
				// Recessed micro-grid of ribs and brackets.
				subU := (dx - inset) / (cw - 2*inset)
				subV := (dy - inset) / (ch - 2*inset)
				cellU := math.Mod(subU*2.0, 1.0)
				cellV := math.Mod(subV*2.0, 1.0)
				e := math.Min(math.Min(cellU, 1.0-cellU), math.Min(cellV, 1.0-cellV))
				subCol := tpnlScaleRGB(baseCol, 0.88)
				col, height = tpnlBevelShade(e, 0.04, 0.08, subCol, 0.70, p.palette)
			default:
				// Dense bolt array on raised mounting boss.
				subU := (dx - inset) / (cw - 2*inset)
				subV := (dy - inset) / (ch - 2*inset)
				bu := math.Mod(subU*3.0, 1.0) - 0.5
				bv := math.Mod(subV*2.0, 1.0) - 0.5
				hd := tpnlHexDist(bu, bv)
				if hd < 0.26 {
					height = 0.90
					col = tpnlLerpRGB(baseCol, p.palette.bevelHi, 0.45)
					if hd < 0.11 {
						height = 0.62
						col = p.palette.seam
					}
				} else if hd < 0.33 {
					height = 0.44
					col = tpnlLerpRGB(col, p.palette.seam, 0.5)
				}
			}
		}
	}

	if p.lights && tile.hasLight {
		ledCol := p.palette.ledA
		if tile.lightAltColor {
			ledCol = p.palette.ledB
		}
		col, height, emissive = tpnlApplyPanelLED(dx, dy, cw, ch, seamW+bevelW, tile.lightSide, ledCol, col, height, emissive, p.palette)
	}

	if p.wear > 0 {
		col, height = tpnlApplyWear(u, v, edgeDist, seamW+bevelW, layout.gridN*3, p.wear, p.seed+733, col, height, p.palette)
	}

	return tpnlSample{
		rgb:      tpnlClampRGB(col),
		height:   tpnlClamp01(height),
		emissive: tpnlClampRGB(emissive),
	}
}

// tpnlEvalTrim evaluates horizontal modular trim-sheet bands (100% horizontally seamless,
// with matching dark seam channels at v=0 and v=1 for clean wrap edges).
func tpnlEvalTrim(u, v float64, p tpnlParams, layout tpnlLayout) tpnlSample {
	N := float64(layout.gridN)
	fx := u * N
	gx := tpnlWrapInt(int(math.Floor(fx)), layout.gridN)
	lu := fx - math.Floor(fx)
	tile := layout.tiles[gx]

	seamW := p.bevel * 0.25
	bevelW := p.bevel * 0.65

	baseCol := tpnlLerpRGB(p.palette.plateDark, p.palette.plateLight, tile.tone)
	brush := tpnlPeriodicFBM(u, v, layout.gridN*16, 4, 2, p.seed+823)
	baseCol = tpnlScaleRGB(baseCol, 0.95+0.10*brush)

	var col [3]float64
	var height float64
	var emissive [3]float64

	// Outer top/bottom wrap seam channel so v=0 and v=1 match cleanly.
	outerVEdge := math.Min(v, 1.0-v)
	if outerVEdge < seamW*0.45 {
		return tpnlSample{
			rgb:    p.palette.seam,
			height: 0.08,
		}
	}

	switch {
	case v < 0.14:
		// Band 0: Top ribbed structural strip.
		bv := v / 0.14
		ribFreq := N * 4.0
		ribPhase := math.Mod(u*ribFreq, 1.0)
		ribEdge := math.Min(math.Min(ribPhase, 1.0-ribPhase), math.Min(bv, 1.0-bv))
		col, height = tpnlBevelShade(ribEdge, 0.05, 0.12, tpnlLerpRGB(p.palette.plateDark, p.palette.bevelHi, 0.25), 0.78, p.palette)

	case v < 0.44:
		// Band 1: Main bolted armor plate band.
		bv := (v - 0.14) / 0.30
		edge := math.Min(math.Min(lu, 1.0-lu), math.Min(bv, 1.0-bv)*0.65)
		plateCol := baseCol
		if tile.isAccent {
			plateCol = tpnlLerpRGB(plateCol, p.palette.accent, 0.35)
		}
		col, height = tpnlBevelShade(edge, seamW, bevelW, plateCol, 0.72+tile.heightBias, p.palette)
		col, height = tpnlApplyCornerBolts(lu, bv, 1.0, 1.0, 0.14, 0.045, col, height, p.palette)

	case v < 0.62:
		// Band 2: Recessed louver vent strip.
		bv := (v - 0.44) / 0.18
		edge := math.Min(math.Min(lu, 1.0-lu), math.Min(bv, 1.0-bv)*0.55)
		col, height = tpnlBevelShade(edge, seamW*0.8, bevelW*0.7, p.palette.plateDark, 0.56, p.palette)
		col, height = tpnlApplyLouverVent(lu, bv, 0.08, 0.14, 0.92, 0.86, true, col, height, p.palette)

	case v < 0.74:
		// Band 3: Glowing LED status strip & recessed conduit channel.
		bv := (v - 0.62) / 0.12
		edge := math.Min(math.Min(lu, 1.0-lu), math.Min(bv, 1.0-bv)*0.5)
		col, height = tpnlBevelShade(edge, seamW*0.7, bevelW*0.6, tpnlLerpRGB(p.palette.seam, p.palette.plateDark, 0.55), 0.42, p.palette)
		if p.lights {
			ledCol := p.palette.ledA
			if tile.lightAltColor {
				ledCol = p.palette.ledB
			}
			col, height, emissive = tpnlApplyHorizLEDStrip(lu, bv, 0.12, 0.88, 0.28, 0.72, 3, ledCol, col, height, emissive, p.palette)
		}

	case v < 0.88:
		// Band 4: Hazard / accent fascia strip.
		bv := (v - 0.74) / 0.14
		edge := math.Min(math.Min(lu, 1.0-lu), math.Min(bv, 1.0-bv)*0.5)
		stripe := math.Mod(u*N*3.0+bv*0.6, 1.0)
		fasciaCol := p.palette.accent
		if stripe < 0.5 {
			fasciaCol = p.palette.hazardDark
		}
		col, height = tpnlBevelShade(edge, seamW*0.6, bevelW*0.6, fasciaCol, 0.60, p.palette)

	default:
		// Band 5: Bottom heavy kick-plate with rivets.
		bv := (v - 0.88) / 0.12
		edge := math.Min(math.Min(lu, 1.0-lu), math.Min(bv, 1.0-bv)*0.5)
		kickCol := tpnlScaleRGB(p.palette.plateDark, 0.92)
		col, height = tpnlBevelShade(edge, seamW*0.7, bevelW*0.6, kickCol, 0.76, p.palette)
		col, height = tpnlApplyCornerBolts(lu, bv, 1.0, 1.0, 0.12, 0.048, col, height, p.palette)
	}

	if p.wear > 0 {
		hEdge := math.Min(lu, 1.0-lu)
		col, height = tpnlApplyWear(u, v, hEdge, bevelW, layout.gridN*4, p.wear, p.seed+919, col, height, p.palette)
	}

	return tpnlSample{
		rgb:      tpnlClampRGB(col),
		height:   tpnlClamp01(height),
		emissive: tpnlClampRGB(emissive),
	}
}

func tpnlBevelShade(edgeDist, seamW, bevelW float64, baseCol [3]float64, plateauH float64, pal tpnlPalette) ([3]float64, float64) {
	if edgeDist < seamW {
		return pal.seam, 0.08
	}
	if edgeDist < seamW+bevelW {
		t := (edgeDist - seamW) / bevelW
		st := tpnlSmoothstep(0, 1, t)
		h := tpnlLerp(0.10, plateauH, st)
		c := tpnlLerpRGB(pal.seam, baseCol, tpnlSmoothstep(0.0, 0.65, t))
		// Subtle specular bevel rim right near the plateau edge.
		rim := math.Exp(-math.Pow((t-0.78)/0.22, 2.0)) * 0.22
		c = tpnlLerpRGB(c, pal.bevelHi, rim)
		return c, h
	}
	return baseCol, plateauH
}

func tpnlApplyCornerBolts(x, y, w, h, inset, radius float64, col [3]float64, height float64, pal tpnlPalette) ([3]float64, float64) {
	corners := [4][2]float64{
		{inset, inset},
		{w - inset, inset},
		{inset, h - inset},
		{w - inset, h - inset},
	}
	for _, c := range corners {
		hd := tpnlHexDist(x-c[0], y-c[1])
		if hd < radius*1.35 {
			if hd < radius*0.38 {
				// Recessed hex socket center.
				return pal.seam, math.Max(0.28, height-0.22)
			}
			if hd < radius {
				// Raised metallic hex fastener head.
				t := 1.0 - (hd / radius)
				boltCol := tpnlLerpRGB(pal.plateLight, pal.bevelHi, 0.35+0.35*t)
				return boltCol, math.Min(0.98, height+0.20)
			}
			// Dark AO washer ring around bolt.
			ringT := (hd - radius) / (radius * 0.35)
			return tpnlLerpRGB(pal.seam, col, tpnlSmoothstep(0, 1, ringT)), tpnlLerp(height-0.14, height, ringT)
		}
	}
	return col, height
}

func tpnlApplyLouverVent(x, y, x0, y0, x1, y1 float64, horiz bool, col [3]float64, height float64, pal tpnlPalette) ([3]float64, float64) {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return col, height
	}
	frameW := math.Min(x1-x0, y1-y0) * 0.10
	distFrame := math.Min(math.Min(x-x0, x1-x), math.Min(y-y0, y1-y))
	if distFrame < frameW {
		// Recessed metallic vent housing rim.
		t := distFrame / frameW
		rimCol := tpnlLerpRGB(pal.seam, pal.plateDark, 0.35+0.35*t)
		return rimCol, tpnlLerp(0.24, 0.38, t)
	}

	// Louver slats inside the vent opening.
	var coord float64
	if horiz {
		coord = (y - (y0 + frameW)) / ((y1 - y0) - 2*frameW)
	} else {
		coord = (x - (x0 + frameW)) / ((x1 - x0) - 2*frameW)
	}
	slatCount := 5.0
	phase := math.Mod(coord*slatCount, 1.0)
	if phase < 0.32 {
		// Deep dark air gap under each louver slat.
		return tpnlScaleRGB(pal.seam, 0.72), 0.06
	}
	// Angled metallic louver fin.
	finT := (phase - 0.32) / 0.68
	slatCol := tpnlLerpRGB(pal.seam, pal.plateLight, 0.25+0.55*finT)
	return slatCol, 0.18 + 0.34*finT
}

func tpnlApplyPanelLED(dx, dy, cw, ch, edgePad float64, side int, ledCol, col [3]float64, height float64, emissive [3]float64, pal tpnlPalette) ([3]float64, float64, [3]float64) {
	pad := math.Max(edgePad+0.08, 0.15)
	if cw < pad*2.4 || ch < pad*2.4 {
		return col, height, emissive
	}

	var x0, y0, x1, y1 float64
	stripLen := math.Min(cw-2*pad, 0.45)
	stripThick := 0.048
	switch side % 2 {
	case 0:
		cx := cw * 0.5
		x0, x1 = cx-stripLen*0.5, cx+stripLen*0.5
		y0, y1 = pad, pad+stripThick
	default:
		cx := cw * 0.5
		x0, x1 = cx-stripLen*0.5, cx+stripLen*0.5
		y0, y1 = ch-pad-stripThick, ch-pad
	}

	// Distance to LED rectangle for local glow halo.
	qx := math.Max(0, math.Max(x0-dx, dx-x1))
	qy := math.Max(0, math.Max(y0-dy, dy-y1))
	dist := math.Hypot(qx, qy)

	if dist == 0 {
		// Inside LED strip: segmented indicator bars.
		seg := math.Mod(((dx-x0)/(x1-x0))*3.0, 1.0)
		if seg > 0.14 && seg < 0.86 {
			emissive = tpnlAddRGB(emissive, ledCol)
			return tpnlLerpRGB(pal.seam, ledCol, 0.35), 0.48, emissive
		}
		return pal.seam, 0.34, emissive
	}
	if dist < 0.018 {
		// Dark LED bezel border.
		col = tpnlLerpRGB(pal.seam, col, dist/0.018)
		height = tpnlLerp(0.32, height, dist/0.018)
	}
	if dist < 0.09 {
		halo := math.Exp(-math.Pow(dist/0.036, 2.0)) * 0.45
		emissive = tpnlAddRGB(emissive, tpnlScaleRGB(ledCol, halo))
	}
	return col, height, emissive
}

func tpnlApplyHorizLEDStrip(u, v, x0, x1, y0, y1 float64, segs int, ledCol, col [3]float64, height float64, emissive [3]float64, pal tpnlPalette) ([3]float64, float64, [3]float64) {
	qx := math.Max(0, math.Max(x0-u, u-x1))
	qy := math.Max(0, math.Max(y0-v, v-y1))
	dist := math.Hypot(qx, qy)

	if dist == 0 {
		t := (u - x0) / (x1 - x0)
		seg := math.Mod(t*float64(segs), 1.0)
		if seg > 0.12 && seg < 0.88 {
			emissive = tpnlAddRGB(emissive, ledCol)
			return tpnlLerpRGB(pal.seam, ledCol, 0.35), 0.50, emissive
		}
		return pal.seam, 0.32, emissive
	}
	if dist < 0.025 {
		col = tpnlLerpRGB(pal.seam, col, dist/0.025)
		height = tpnlLerp(0.30, height, dist/0.025)
	}
	if dist < 0.10 {
		halo := math.Exp(-math.Pow(dist/0.04, 2.0)) * 0.42
		emissive = tpnlAddRGB(emissive, tpnlScaleRGB(ledCol, halo))
	}
	return col, height, emissive
}

func tpnlApplyWear(u, v, edgeDist, bevelBand float64, freq int, wear float64, seed int64, col [3]float64, height float64, pal tpnlPalette) ([3]float64, float64) {
	nGrime := tpnlPeriodicFBM(u, v, freq, freq, 3, seed)
	nScuff := tpnlPeriodicFBM(u, v, freq*3, freq*3, 2, seed+97)

	// Seam grime concentrated near grooves and corners.
	seamProximity := 1.0 - tpnlSmoothstep(0.0, bevelBand*2.2, edgeDist)
	grimeAmt := seamProximity * tpnlSmoothstep(0.32, 0.82, nGrime) * wear * 0.72
	col = tpnlLerpRGB(col, pal.grime, grimeAmt)

	// Bright metallic edge scuffing right along the bevel lip.
	lipDist := math.Abs(edgeDist - bevelBand)
	lipMask := 1.0 - tpnlSmoothstep(0.0, bevelBand*0.85, lipDist)
	scuffAmt := lipMask * tpnlSmoothstep(0.55, 0.88, nScuff) * wear * 0.58
	col = tpnlLerpRGB(col, pal.bevelHi, scuffAmt)

	// Subtle surface micro-pitting modulated by wear.
	height -= grimeAmt * 0.04
	return col, height
}

// tpnlHexDist computes the exact Euclidean distance to a flat-top hexagon centered at (0,0).
func tpnlHexDist(px, py float64) float64 {
	ax := math.Abs(px)
	ay := math.Abs(py)
	return math.Max(ax*0.8660254037844386+ay*0.5, ay)
}

func tpnlPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px, py := periodX, periodY
	for o := range octaves {
		sum += amp * tpnlPeriodicValueNoise(u, v, px, py, seed+int64(o)*1009)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tpnlPeriodicValueNoise(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tpnlWrapInt(x0, px)
	ix1 := tpnlWrapInt(x0+1, px)
	iy0 := tpnlWrapInt(y0, py)
	iy1 := tpnlWrapInt(y0+1, py)

	v00 := tpnlHash2D(ix0, iy0, seed)
	v10 := tpnlHash2D(ix1, iy0, seed)
	v01 := tpnlHash2D(ix0, iy1, seed)
	v11 := tpnlHash2D(ix1, iy1, seed)

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tpnlHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpnlWrapInt(v, mod int) int {
	r := v % mod
	if r < 0 {
		r += mod
	}
	return r
}

func tpnlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tpnlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tpnlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpnlLerpRGB(a, b [3]float64, t float64) [3]float64 {
	t = tpnlClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tpnlScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tpnlAddRGB(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tpnlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpnlClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tpnlClamp01(c[0]), tpnlClamp01(c[1]), tpnlClamp01(c[2])}
}

func tpnlQuantizeU8(v float64) uint8 {
	v = tpnlClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tpnlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// tpnlSeamMAE measures mean absolute RGB difference across the left-right and top-bottom wrap boundaries.
func tpnlSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	sumH := 0.0
	for y := range h {
		row := y * img.Stride
		oL := row
		oR := row + (w-1)*4
		sumH += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		sumH += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		sumH += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horiz = sumH / (3.0 * 255.0 * float64(h))

	sumV := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		sumV += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		sumV += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		sumV += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vert = sumV / (3.0 * 255.0 * float64(w))
	return horiz, vert
}
