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

// TexChainmailPattern names a procedural seamless armor weave pattern.
type TexChainmailPattern string

const (
	TexChainmailEuropean   TexChainmailPattern = "european"
	TexChainmailJapanese   TexChainmailPattern = "japanese"
	TexChainmailScale      TexChainmailPattern = "scale"
	TexChainmailBrigandine TexChainmailPattern = "brigandine"
	TexChainmailRingmesh   TexChainmailPattern = "ringmesh"
)

// TexChainmailMode names an output PBR channel or map mode.
type TexChainmailMode string

const (
	TexChainmailAlbedo    TexChainmailMode = "albedo"
	TexChainmailHeight    TexChainmailMode = "height"
	TexChainmailMetallic  TexChainmailMode = "metallic"
	TexChainmailRoughness TexChainmailMode = "roughness"
	TexChainmailMask      TexChainmailMode = "mask"
)

const (
	DefaultTexChainmailWidth      = 512
	DefaultTexChainmailHeight     = 512
	MinTexChainmailDim            = 16
	MaxTexChainmailDim            = 4096
	DefaultTexChainmailPattern    = TexChainmailEuropean
	DefaultTexChainmailMode       = TexChainmailAlbedo
	DefaultTexChainmailRows       = 12
	DefaultTexChainmailCols       = 12
	MinTexChainmailGrid           = 1
	MaxTexChainmailGrid           = 64
	DefaultTexChainmailWire       = 0.24
	MinTexChainmailWire           = 0.1
	MaxTexChainmailWire           = 0.45
	DefaultTexChainmailRust       = 0.1
	MinTexChainmailRust           = 0.0
	MaxTexChainmailRust           = 1.0
	DefaultTexChainmailMetalColor = "#B8C0C8"
	DefaultTexChainmailBgColor    = "#221D1A"
	DefaultTexChainmailRustColor  = "#8B421E"
	DefaultTexChainmailSeed       = int64(1)
)

// ListTexChainmailPatterns returns all supported armor weave patterns in canonical order.
func ListTexChainmailPatterns() []string {
	return []string{
		string(TexChainmailEuropean),
		string(TexChainmailJapanese),
		string(TexChainmailScale),
		string(TexChainmailBrigandine),
		string(TexChainmailRingmesh),
	}
}

// ParseTexChainmailPattern validates and normalizes a chainmail pattern name.
func ParseTexChainmailPattern(raw string) (TexChainmailPattern, error) {
	p := TexChainmailPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexChainmailEuropean, TexChainmailJapanese, TexChainmailScale, TexChainmailBrigandine, TexChainmailRingmesh:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex chainmail pattern %q (want %s)", raw, strings.Join(ListTexChainmailPatterns(), ", "))
	}
}

// ListTexChainmailModes returns all supported output map modes in canonical order.
func ListTexChainmailModes() []string {
	return []string{
		string(TexChainmailAlbedo),
		string(TexChainmailHeight),
		string(TexChainmailMetallic),
		string(TexChainmailRoughness),
		string(TexChainmailMask),
	}
}

// ParseTexChainmailMode validates and normalizes a chainmail output mode name.
func ParseTexChainmailMode(raw string) (TexChainmailMode, error) {
	m := TexChainmailMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexChainmailAlbedo, TexChainmailHeight, TexChainmailMetallic, TexChainmailRoughness, TexChainmailMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex chainmail mode %q (want %s)", raw, strings.Join(ListTexChainmailModes(), ", "))
	}
}

// TexChainmailOptions configures GenerateTexChainmail and its file writers.
type TexChainmailOptions struct {
	Width       int
	Height      int
	Pattern     TexChainmailPattern
	Mode        TexChainmailMode
	Rows        int
	Cols        int
	Wire        float64
	Rust        float64
	Transparent bool
	MetalColor  string
	BgColor     string
	RustColor   string
	Seed        int64
}

// TexChainmailOutputPaths specifies the primary output PNG and optional auxiliary PBR map paths.
type TexChainmailOutputPaths struct {
	Primary   string
	Height    string
	Metallic  string
	Roughness string
	Mask      string
}

// TexChainmailMaps holds the full synthesized PBR texture set.
type TexChainmailMaps struct {
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Metallic  *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// MapForMode returns the image corresponding to mode.
func (m TexChainmailMaps) MapForMode(mode TexChainmailMode) *image.NRGBA {
	switch mode {
	case TexChainmailHeight:
		return m.Height
	case TexChainmailMetallic:
		return m.Metallic
	case TexChainmailRoughness:
		return m.Roughness
	case TexChainmailMask:
		return m.Mask
	default:
		return m.Albedo
	}
}

// TexChainmailReport summarizes a generated chainmail PBR texture or texture set.
type TexChainmailReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"out_height,omitempty"`
	OutMetallic    string  `json:"out_metallic,omitempty"`
	OutRoughness   string  `json:"out_roughness,omitempty"`
	OutMask        string  `json:"out_mask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Mode           string  `json:"mode"`
	Rows           int     `json:"rows"`
	Cols           int     `json:"cols"`
	Wire           float64 `json:"wire"`
	Rust           float64 `json:"rust"`
	Transparent    bool    `json:"transparent"`
	Seed           int64   `json:"seed"`
	Coverage       float64 `json:"coverage"`
	MeanLuminance  float64 `json:"mean_luminance"`
	ContrastStdDev float64 `json:"contrast_stddev"`
}

type tchmParams struct {
	width       int
	height      int
	pattern     TexChainmailPattern
	mode        TexChainmailMode
	rows        int
	cols        int
	wire        float64
	rust        float64
	transparent bool
	metalRGB    [3]float64
	bgRGB       [3]float64
	rustRGB     [3]float64
	seed        int64
}

type tchmGeomSample struct {
	mask     float64 // 0..1 metal coverage
	height   float64 // 0..1 3D height
	ao       float64 // 0..1 ambient occlusion (1 = unoccluded, 0 = deep shadow)
	crown    float64 // 0..1 polished raised crown/specular profile
	bgHeight float64 // 0..1 backing surface height (used for brigandine quilting)
	elemHash float64 // 0..1 deterministic per-ring/per-scale variation
	isRivet  bool    // raised rivet highlight accent
}

// GenerateTexChainmail synthesizes a single procedural seamless armor texture for opts.Mode.
func GenerateTexChainmail(opts TexChainmailOptions) (*image.NRGBA, TexChainmailReport, error) {
	maps, report, err := GenerateTexChainmailSet(opts)
	if err != nil {
		return nil, TexChainmailReport{}, err
	}
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexChainmailMode
	}
	return maps.MapForMode(mode), report, nil
}

// GenerateTexChainmailSet synthesizes all five PBR maps (albedo, height, metallic, roughness, mask) in one deterministic pass.
func GenerateTexChainmailSet(opts TexChainmailOptions) (TexChainmailMaps, TexChainmailReport, error) {
	p, err := tchmResolveParams(opts)
	if err != nil {
		return TexChainmailMaps{}, TexChainmailReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	maps := TexChainmailMaps{
		Albedo:    image.NewNRGBA(rect),
		Height:    image.NewNRGBA(rect),
		Metallic:  image.NewNRGBA(rect),
		Roughness: image.NewNRGBA(rect),
		Mask:      image.NewNRGBA(rect),
	}

	// Pixel footprint in normalized cell units for smooth anti-aliasing.
	aaX := float64(p.cols) / float64(p.width)
	aaY := float64(p.rows) / float64(p.height)
	aa := math.Max(0.008, math.Min(0.06, math.Max(aaX, aaY)*0.85))

	var (
		lumaSum     float64
		lumaSqSum   float64
		coverageSum float64
	)

	rustPeriodX := p.cols * 2
	rustPeriodY := p.rows * 2
	finePeriodX := p.cols * 6
	finePeriodY := p.rows * 6

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) / float64(p.height)
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) / float64(p.width)

			var g tchmGeomSample
			switch p.pattern {
			case TexChainmailEuropean:
				g = tchmSampleEuropean(u, v, p, aa)
			case TexChainmailJapanese:
				g = tchmSampleJapanese(u, v, p, aa)
			case TexChainmailScale:
				g = tchmSampleScale(u, v, p, aa)
			case TexChainmailBrigandine:
				g = tchmSampleBrigandine(u, v, p, aa)
			case TexChainmailRingmesh:
				g = tchmSampleRingmesh(u, v, p, aa)
			}

			// Tileable multi-octave noise for rust/oxidation and brushed metal grain.
			nCoarse := tchmPeriodicFBM(u*float64(rustPeriodX), v*float64(rustPeriodY), rustPeriodX, rustPeriodY, p.seed+101, 3)
			nFine := tchmPeriodicValueNoise(u*float64(finePeriodX), v*float64(finePeriodY), finePeriodX, finePeriodY, p.seed+307)

			// Rust accumulates preferentially in crevices (low ao) and random patches per ring.
			rustFactor := 0.0
			if p.rust > 0 && g.mask > 0 {
				creviceBias := (1.0 - g.ao) * 0.55
				ringBias := (g.elemHash - 0.5) * 0.35
				field := nCoarse*0.75 + nFine*0.25 + creviceBias + ringBias
				threshold := 1.0 - p.rust*0.95
				rustFactor = tchmSmoothstep(threshold-0.22, threshold+0.18, field) * p.rust
				if p.rust > 0.75 {
					rustFactor = tchmClamp01(rustFactor + (p.rust-0.75)*1.4)
				}
				rustFactor = tchmClamp01(rustFactor)
			}

			// Compute metal albedo with per-ring tone variation, brushed micro-grain, crown highlight, AO, and rust.
			ringTone := 0.88 + 0.24*g.elemHash
			grain := 0.95 + 0.10*nFine
			shade := (0.48 + 0.52*g.ao) * (0.82 + 0.30*g.crown) * ringTone * grain
			if g.isRivet {
				shade *= 1.12
			}
			metalR := tchmClamp01(p.metalRGB[0]*shade + 0.08*g.crown*g.ao)
			metalG := tchmClamp01(p.metalRGB[1]*shade + 0.08*g.crown*g.ao)
			metalB := tchmClamp01(p.metalRGB[2]*shade + 0.09*g.crown*g.ao)

			if rustFactor > 0 {
				rustShade := (0.55 + 0.45*g.ao) * (0.85 + 0.30*nFine)
				rr := tchmClamp01(p.rustRGB[0] * rustShade)
				rg := tchmClamp01(p.rustRGB[1] * rustShade)
				rb := tchmClamp01(p.rustRGB[2] * rustShade)
				metalR = tchmLerp(metalR, rr, rustFactor)
				metalG = tchmLerp(metalG, rg, rustFactor)
				metalB = tchmLerp(metalB, rb, rustFactor)
			}

			// Compute backing albedo (leather/cloth weave with drop shadow AO).
			bgWeave := 0.90 + 0.20*nFine + 0.12*(g.bgHeight-0.5)
			bgShade := (0.42 + 0.58*g.ao) * bgWeave
			bgR := tchmClamp01(p.bgRGB[0] * bgShade)
			bgG := tchmClamp01(p.bgRGB[1] * bgShade)
			bgB := tchmClamp01(p.bgRGB[2] * bgShade)

			var albR, albG, albB, albA float64
			if p.transparent {
				albR, albG, albB = metalR, metalG, metalB
				albA = g.mask
			} else {
				albR = tchmLerp(bgR, metalR, g.mask)
				albG = tchmLerp(bgG, metalG, g.mask)
				albB = tchmLerp(bgB, metalB, g.mask)
				albA = 1.0
			}

			// Height channel: metal 3D profile over backing height.
			heightVal := tchmLerp(g.bgHeight, g.height, g.mask)
			heightVal = tchmClamp01(heightVal)

			// Metallic channel: high on clean metal, reduced by rust, near zero on backing.
			metalVal := tchmLerp(0.94, 0.14, rustFactor)
			if g.isRivet {
				metalVal = tchmClamp01(metalVal + 0.04)
			}
			metallicVal := tchmLerp(0.03, metalVal, g.mask)
			metallicVal = tchmClamp01(metallicVal)

			// Roughness channel: polished on crowns, rougher in crevices/rust/backing.
			cleanRough := tchmClamp01(0.20 + 0.28*(1.0-g.crown) + 0.16*(1.0-g.ao) + 0.06*(nFine-0.5))
			if g.isRivet {
				cleanRough *= 0.80
			}
			metalRough := tchmLerp(cleanRough, 0.84+0.10*nFine, rustFactor)
			bgRough := tchmClamp01(0.78 + 0.14*nFine)
			roughnessVal := tchmLerp(bgRough, metalRough, g.mask)
			roughnessVal = tchmClamp01(roughnessVal)

			maskVal := tchmClamp01(g.mask)

			off := maps.Albedo.PixOffset(x, y)
			r8 := tchmToByte(albR)
			g8 := tchmToByte(albG)
			b8 := tchmToByte(albB)
			a8 := tchmToByte(albA)
			maps.Albedo.Pix[off+0] = r8
			maps.Albedo.Pix[off+1] = g8
			maps.Albedo.Pix[off+2] = b8
			maps.Albedo.Pix[off+3] = a8

			h8 := tchmToByte(heightVal)
			maps.Height.Pix[off+0] = h8
			maps.Height.Pix[off+1] = h8
			maps.Height.Pix[off+2] = h8
			maps.Height.Pix[off+3] = 255

			met8 := tchmToByte(metallicVal)
			maps.Metallic.Pix[off+0] = met8
			maps.Metallic.Pix[off+1] = met8
			maps.Metallic.Pix[off+2] = met8
			maps.Metallic.Pix[off+3] = 255

			rgh8 := tchmToByte(roughnessVal)
			maps.Roughness.Pix[off+0] = rgh8
			maps.Roughness.Pix[off+1] = rgh8
			maps.Roughness.Pix[off+2] = rgh8
			maps.Roughness.Pix[off+3] = 255

			msk8 := tchmToByte(maskVal)
			maps.Mask.Pix[off+0] = msk8
			maps.Mask.Pix[off+1] = msk8
			maps.Mask.Pix[off+2] = msk8
			maps.Mask.Pix[off+3] = 255

			coverageSum += maskVal

			var luma float64
			switch p.mode {
			case TexChainmailHeight:
				luma = float64(h8) / 255.0
			case TexChainmailMetallic:
				luma = float64(met8) / 255.0
			case TexChainmailRoughness:
				luma = float64(rgh8) / 255.0
			case TexChainmailMask:
				luma = float64(msk8) / 255.0
			default:
				luma = (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			}
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexChainmailReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Mode:           string(p.mode),
		Rows:           p.rows,
		Cols:           p.cols,
		Wire:           tchmRound6(p.wire),
		Rust:           tchmRound6(p.rust),
		Transparent:    p.transparent,
		Seed:           p.seed,
		Coverage:       tchmRound6(coverageSum / totalPx),
		MeanLuminance:  tchmRound6(meanLuma),
		ContrastStdDev: tchmRound6(math.Sqrt(variance)),
	}
	return maps, report, nil
}

// GenerateTexChainmailFile generates a procedural chainmail texture and writes it atomically as PNG.
func GenerateTexChainmailFile(outPath string, opts TexChainmailOptions) (TexChainmailReport, error) {
	return GenerateTexChainmailFiles(TexChainmailOutputPaths{Primary: outPath}, opts)
}

// GenerateTexChainmailFiles generates a procedural chainmail texture set and writes the primary PNG plus any requested auxiliary PBR maps.
func GenerateTexChainmailFiles(paths TexChainmailOutputPaths, opts TexChainmailOptions) (TexChainmailReport, error) {
	if strings.TrimSpace(paths.Primary) == "" {
		return TexChainmailReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexChainmailSet(opts)
	if err != nil {
		return TexChainmailReport{}, err
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexChainmailMode
	}

	if err := tchmWritePNG(paths.Primary, maps.MapForMode(mode)); err != nil {
		return TexChainmailReport{}, err
	}
	report.Output = paths.Primary

	if p := strings.TrimSpace(paths.Height); p != "" {
		if err := tchmWritePNG(p, maps.Height); err != nil {
			return TexChainmailReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(paths.Metallic); p != "" {
		if err := tchmWritePNG(p, maps.Metallic); err != nil {
			return TexChainmailReport{}, err
		}
		report.OutMetallic = p
	}
	if p := strings.TrimSpace(paths.Roughness); p != "" {
		if err := tchmWritePNG(p, maps.Roughness); err != nil {
			return TexChainmailReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(paths.Mask); p != "" {
		if err := tchmWritePNG(p, maps.Mask); err != nil {
			return TexChainmailReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tchmWritePNG(outPath string, img image.Image) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(outPath, img)
}

func tchmResolveParams(opts TexChainmailOptions) (tchmParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexChainmailWidth
	}
	if w < MinTexChainmailDim || w > MaxTexChainmailDim {
		return tchmParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexChainmailDim, MaxTexChainmailDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexChainmailHeight
	}
	if h < MinTexChainmailDim || h > MaxTexChainmailDim {
		return tchmParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexChainmailDim, MaxTexChainmailDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexChainmailPattern
	}
	pattern, err := ParseTexChainmailPattern(string(pattern))
	if err != nil {
		return tchmParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexChainmailMode
	}
	mode, err = ParseTexChainmailMode(string(mode))
	if err != nil {
		return tchmParams{}, fmt.Errorf("media: %w", err)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexChainmailRows
	}
	if rows < MinTexChainmailGrid || rows > MaxTexChainmailGrid {
		return tchmParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexChainmailGrid, MaxTexChainmailGrid, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexChainmailCols
	}
	if cols < MinTexChainmailGrid || cols > MaxTexChainmailGrid {
		return tchmParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexChainmailGrid, MaxTexChainmailGrid, cols)
	}

	wire := opts.Wire
	if wire == 0 {
		wire = DefaultTexChainmailWire
	}
	if math.IsNaN(wire) || math.IsInf(wire, 0) || wire < MinTexChainmailWire || wire > MaxTexChainmailWire {
		return tchmParams{}, fmt.Errorf("media: wire must be between %g and %g, got %v", MinTexChainmailWire, MaxTexChainmailWire, wire)
	}

	rust := opts.Rust
	if math.IsNaN(rust) || math.IsInf(rust, 0) || rust < MinTexChainmailRust || rust > MaxTexChainmailRust {
		return tchmParams{}, fmt.Errorf("media: rust must be between %g and %g, got %v", MinTexChainmailRust, MaxTexChainmailRust, rust)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = DefaultTexChainmailMetalColor
	}
	metalRGB, err := tchmParseHexRGB(metalHex)
	if err != nil {
		return tchmParams{}, diag.Usagef("-metal-color: %v", err)
	}

	bgHex := strings.TrimSpace(opts.BgColor)
	if bgHex == "" {
		bgHex = DefaultTexChainmailBgColor
	}
	bgRGB, err := tchmParseHexRGB(bgHex)
	if err != nil {
		return tchmParams{}, diag.Usagef("-bg-color: %v", err)
	}

	rustHex := strings.TrimSpace(opts.RustColor)
	if rustHex == "" {
		rustHex = DefaultTexChainmailRustColor
	}
	rustRGB, err := tchmParseHexRGB(rustHex)
	if err != nil {
		return tchmParams{}, diag.Usagef("-rust-color: %v", err)
	}

	return tchmParams{
		width:       w,
		height:      h,
		pattern:     pattern,
		mode:        mode,
		rows:        rows,
		cols:        cols,
		wire:        wire,
		rust:        rust,
		transparent: opts.Transparent,
		metalRGB:    metalRGB,
		bgRGB:       bgRGB,
		rustRGB:     rustRGB,
		seed:        opts.Seed,
	}, nil
}

// tchmSampleEuropean evaluates classic European 4-in-1 interlocking angled chainmail rings.
// Uses 2*rows half-rows so alternating row tilt wraps seamlessly across the vertical seam.
func tchmSampleEuropean(u, v float64, p tchmParams, aa float64) tchmGeomSample {
	cols := p.cols
	halfRows := p.rows * 2
	gx := u * float64(cols)
	gy := v * float64(halfRows)

	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	halfWire := p.wire * 0.42
	rx := 0.56
	ry := 0.84

	bestZ := -1.0
	secondZ := -1.0
	bestMask := 0.0
	bestCrown := 0.0
	bestHash := 0.5
	bestRivet := false
	minGapDist := 10.0

	for dj := -1; dj <= 1; dj++ {
		rj := baseY + dj
		wrapJ := tchmMod(rj, halfRows)
		oddRow := (wrapJ & 1) == 1
		stagger := 0.0
		tiltSign := 1.0
		if oddRow {
			stagger = 0.5
			tiltSign = -1.0
		}

		for di := -1; di <= 1; di++ {
			ci := baseX + di
			wrapI := tchmMod(ci, cols)

			cx := float64(ci) + 0.5 + stagger
			cy := float64(rj) + 0.5

			// Local offset from ring center.
			dx := gx - cx
			dy := gy - cy

			// Slight slant to mimic 3D foreshortened interlocking European 4-in-1 rings.
			angle := tiltSign * 0.32
			ca, sa := math.Cos(angle), math.Sin(angle)
			lx := dx*ca - dy*sa
			ly := dx*sa + dy*ca

			// Distance to elliptical ring centerline.
			ex := lx / rx
			ey := ly / ry
			er := math.Hypot(ex, ey)
			if er < 1e-6 {
				er = 1e-6
			}
			// Approximate Euclidean distance to ellipse boundary.
			nx := ex / rx
			ny := ey / ry
			gradLen := math.Hypot(nx, ny)
			dist := math.Abs(er-1.0) / math.Max(gradLen, 1e-6)

			if dist < minGapDist {
				minGapDist = dist
			}

			cov := 1.0 - tchmSmoothstep(halfWire-aa, halfWire+aa, dist)
			if cov <= 0.001 {
				continue
			}

			// Cylindrical wire cross-section profile.
			uWire := tchmClamp01(dist / math.Max(halfWire, 1e-5))
			cyl := math.Sqrt(math.Max(0.0, 1.0-uWire*uWire))

			// Over/under tilt along the ring's tilted axis: one side arches up, the opposite dips under.
			theta := math.Atan2(ey, ex)
			tiltZ := 0.50 + 0.24*math.Sin(theta)*tiltSign + 0.08*math.Cos(2.0*theta)

			// Subtle rivet notch near top-right of each ring.
			rivetDelta := math.Abs(tchmWrapAngle(theta - 0.55*tiltSign))
			rivetBump := 0.0
			isRivet := false
			if rivetDelta < 0.16 && uWire < 0.72 {
				rivetBump = 0.05 * (1.0 - rivetDelta/0.16)
				isRivet = rivetDelta < 0.09 && uWire < 0.50
			}

			z := tchmClamp01(tiltZ*0.72 + cyl*0.26 + rivetBump)
			if z > bestZ {
				secondZ = bestZ
				bestZ = z
				bestMask = math.Max(bestMask, cov)
				bestCrown = cyl
				bestHash = tchmHash2D(wrapI, wrapJ, p.seed+17)
				bestRivet = isRivet
			} else if z > secondZ {
				secondZ = z
				bestMask = math.Max(bestMask, cov)
			}
		}
	}

	ao := 1.0
	if bestZ > 0 {
		// Crossing ambient occlusion when another ring passes close underneath.
		if secondZ > 0 {
			depthSep := bestZ - secondZ
			ao *= 0.62 + 0.38*tchmSmoothstep(0.0, 0.25, depthSep)
		}
		// Subtle lower-depth darkening.
		ao *= 0.68 + 0.32*bestZ
	} else {
		// Backing shadow near rings.
		ao = 0.45 + 0.55*tchmSmoothstep(halfWire, halfWire+0.30, minGapDist)
	}

	hVal := 0.0
	if bestZ > 0 {
		hVal = bestZ
	}
	return tchmGeomSample{
		mask:     bestMask,
		height:   hVal,
		ao:       tchmClamp01(ao),
		crown:    bestCrown,
		bgHeight: 0.02,
		elemHash: bestHash,
		isRivet:  bestRivet,
	}
}

// tchmSampleJapanese evaluates Japanese kusari: flat circular rings connected by vertical/horizontal oval link rings.
func tchmSampleJapanese(u, v float64, p tchmParams, aa float64) tchmGeomSample {
	cols := p.cols
	rows := p.rows
	gx := u * float64(cols)
	gy := v * float64(rows)

	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	halfWireFlat := p.wire * 0.40
	halfWireLink := p.wire * 0.34
	flatR := 0.34

	bestZ := -1.0
	secondZ := -1.0
	bestMask := 0.0
	bestCrown := 0.0
	bestHash := 0.5
	minGapDist := 10.0

	consider := func(dist, halfW, z, cyl, h float64) {
		if dist < minGapDist {
			minGapDist = dist
		}
		cov := 1.0 - tchmSmoothstep(halfW-aa, halfW+aa, dist)
		if cov <= 0.001 {
			return
		}
		if z > bestZ {
			secondZ = bestZ
			bestZ = z
			bestMask = math.Max(bestMask, cov)
			bestCrown = cyl
			bestHash = h
		} else if z > secondZ {
			secondZ = z
			bestMask = math.Max(bestMask, cov)
		}
	}

	for dj := -1; dj <= 1; dj++ {
		rj := baseY + dj
		wrapJ := tchmMod(rj, rows)
		for di := -1; di <= 1; di++ {
			ci := baseX + di
			wrapI := tchmMod(ci, cols)

			// 1. Flat circular ring centered at (ci + 0.5, rj + 0.5).
			dx := gx - (float64(ci) + 0.5)
			dy := gy - (float64(rj) + 0.5)
			r := math.Hypot(dx, dy)
			distFlat := math.Abs(r - flatR)
			if distFlat < halfWireFlat+aa {
				uW := tchmClamp01(distFlat / math.Max(halfWireFlat, 1e-5))
				cyl := math.Sqrt(math.Max(0.0, 1.0-uW*uW))
				z := 0.38 + 0.24*cyl
				consider(distFlat, halfWireFlat, z, cyl, tchmHash2D(wrapI, wrapJ, p.seed+31))
			} else if distFlat < minGapDist {
				minGapDist = distFlat
			}

			// 2. Horizontal oval connector link centered at (ci, rj + 0.5) bridging left/right flat rings.
			hx := gx - float64(ci)
			hy := gy - (float64(rj) + 0.5)
			distH, archH := tchmOvalLinkDist(hx, hy, 0.24, 0.09)
			if distH < halfWireLink+aa {
				uW := tchmClamp01(distH / math.Max(halfWireLink, 1e-5))
				cyl := math.Sqrt(math.Max(0.0, 1.0-uW*uW))
				// Arches over the flat rings at the bridge center (hx ~ 0) and dips under at the ends.
				z := 0.34 + 0.42*archH + 0.22*cyl
				consider(distH, halfWireLink, tchmClamp01(z), cyl, tchmHash2D(wrapI, wrapJ, p.seed+73))
			} else if distH < minGapDist {
				minGapDist = distH
			}

			// 3. Vertical oval connector link centered at (ci + 0.5, rj) bridging top/bottom flat rings.
			vx := gx - (float64(ci) + 0.5)
			vy := gy - float64(rj)
			distV, archV := tchmOvalLinkDist(vy, vx, 0.24, 0.09)
			if distV < halfWireLink+aa {
				uW := tchmClamp01(distV / math.Max(halfWireLink, 1e-5))
				cyl := math.Sqrt(math.Max(0.0, 1.0-uW*uW))
				z := 0.34 + 0.42*archV + 0.22*cyl
				consider(distV, halfWireLink, tchmClamp01(z), cyl, tchmHash2D(wrapI, wrapJ, p.seed+139))
			} else if distV < minGapDist {
				minGapDist = distV
			}
		}
	}

	ao := 1.0
	if bestZ > 0 {
		if secondZ > 0 {
			ao *= 0.60 + 0.40*tchmSmoothstep(0.0, 0.25, bestZ-secondZ)
		}
		ao *= 0.66 + 0.34*bestZ
	} else {
		ao = 0.45 + 0.55*tchmSmoothstep(halfWireFlat, halfWireFlat+0.26, minGapDist)
	}

	hVal := 0.0
	if bestZ > 0 {
		hVal = bestZ
	}
	return tchmGeomSample{
		mask:     bestMask,
		height:   hVal,
		ao:       tchmClamp01(ao),
		crown:    bestCrown,
		bgHeight: 0.02,
		elemHash: bestHash,
	}
}

// tchmOvalLinkDist computes distance to a narrow oval connector ring and an arch factor peaking at major=0.
func tchmOvalLinkDist(major, minor, rx, ry float64) (dist float64, arch float64) {
	ex := major / rx
	ey := minor / ry
	er := math.Hypot(ex, ey)
	if er < 1e-6 {
		er = 1e-6
	}
	grad := math.Hypot(ex/rx, ey/ry)
	dist = math.Abs(er-1.0) / math.Max(grad, 1e-6)
	t := tchmClamp01(math.Abs(major) / rx)
	arch = math.Cos(t * math.Pi * 0.5)
	return dist, arch
}

// tchmSampleScale evaluates overlapping medieval/dragon pointed metal scale-mail (lorica squamata).
func tchmSampleScale(u, v float64, p tchmParams, aa float64) tchmGeomSample {
	cols := p.cols
	halfRows := p.rows * 2
	gx := u * float64(cols)
	gy := v * float64(halfRows)

	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	// Rim/overlap bevel controlled by wire parameter.
	rimWidth := 0.06 + 0.28*p.wire
	scaleScale := 1.02 - 0.22*(p.wire-MinTexChainmailWire)

	bestOrder := -1e9
	bestZ := 0.0
	bestMask := 0.0
	bestCrown := 0.0
	bestAO := 1.0
	bestHash := 0.5
	upperShadow := 1.0

	// Upper rows (smaller rj) overlap on top of lower rows (larger rj).
	for dj := -2; dj <= 1; dj++ {
		rj := baseY + dj
		wrapJ := tchmMod(rj, halfRows)
		stagger := 0.0
		if (wrapJ & 1) == 1 {
			stagger = 0.5
		}

		for di := -1; di <= 1; di++ {
			ci := baseX + di
			wrapI := tchmMod(ci, cols)

			cx := float64(ci) + 0.5 + stagger
			cy := float64(rj) + 0.25

			lx := (gx - cx) / scaleScale
			ly := (gy - cy) / scaleScale

			// Scale spans ly in [-0.35, 1.15] (tucked top, pointed bottom tip).
			if ly < -0.45 || ly > 1.25 || math.Abs(lx) > 0.62 {
				continue
			}

			// Width profile: full width at top, tapering to a pointed ogive tip at ly = 1.12.
			tY := tchmClamp01((ly + 0.30) / 1.42)
			halfW := 0.49 * math.Pow(math.Max(0.0, 1.0-math.Pow(tY, 1.85)), 0.68)
			if ly < -0.25 {
				// Rounded top shoulder.
				topT := tchmClamp01((-0.25 - ly) / 0.15)
				halfW *= math.Sqrt(math.Max(0.0, 1.0-topT*topT))
			}

			// Signed distance inside scale (negative inside, positive outside).
			sdX := math.Abs(lx) - halfW
			sdTop := -0.35 - ly
			sdBot := ly - 1.12
			sd := math.Max(sdX, math.Max(sdTop, sdBot))

			// Cast dark under-overlap shadow onto scales beneath this one.
			if sd > 0 && sd < 0.22 && ly > 0.15 {
				sh := 0.38 + 0.62*tchmSmoothstep(0.0, 0.22, sd)
				if sh < upperShadow {
					upperShadow = sh
				}
			}

			cov := 1.0 - tchmSmoothstep(-aa, aa, sd)
			if cov <= 0.001 {
				continue
			}

			// Layer priority: upper row (-rj) sits on top of lower row.
			order := -float64(rj)
			if order > bestOrder {
				bestOrder = order
				bestMask = math.Max(bestMask, cov)

				// Raised central ridge peaking at lx == 0, sloping down to the beveled rim.
				normX := tchmClamp01(math.Abs(lx) / math.Max(halfW, 1e-4))
				ridge := math.Pow(1.0-normX, 1.35)
				edgeBevel := tchmSmoothstep(0.0, rimWidth, -sd)
				// Scale tilts outward toward its bottom tip so upper scale tips rise over lower scales.
				slope := 0.28 + 0.36*tY
				z := tchmClamp01((slope + 0.30*ridge) * (0.65 + 0.35*edgeBevel))

				// Under-overlap AO at the upper tucked part of the scale.
				tuckAO := 0.42 + 0.58*tchmSmoothstep(0.05, 0.55, tY)
				bestZ = z
				bestCrown = tchmClamp01(ridge*0.85 + 0.15*edgeBevel)
				bestAO = tuckAO
				bestHash = tchmHash2D(wrapI, wrapJ, p.seed+53)
			}
		}
	}

	if bestMask <= 0.001 {
		return tchmGeomSample{
			mask:     0,
			height:   0,
			ao:       0.35,
			crown:    0,
			bgHeight: 0.03,
			elemHash: 0.5,
		}
	}

	return tchmGeomSample{
		mask:     bestMask,
		height:   bestZ,
		ao:       tchmClamp01(bestAO * upperShadow),
		crown:    bestCrown,
		bgHeight: 0.03,
		elemHash: bestHash,
	}
}

// tchmSampleBrigandine evaluates quilted leather/cloth backing studded with riveted overlapping steel plates.
func tchmSampleBrigandine(u, v float64, p tchmParams, aa float64) tchmGeomSample {
	cols := p.cols
	rows := p.rows
	gx := u * float64(cols)
	gy := v * float64(rows)

	// Quilted diamond backing height (always seamless at 2x grid frequency).
	qx := math.Abs(math.Mod(gx*2.0, 1.0) - 0.5)
	qy := math.Abs(math.Mod(gy*2.0, 1.0) - 0.5)
	diamond := math.Abs(qx+qy-0.5) * 2.0
	quiltPillow := 0.08 + 0.14*tchmSmoothstep(0.05, 0.65, diamond)

	// Plate cell with brick stagger every other row (using 2*rows for seamlessness).
	halfRows := rows * 2
	pgy := v * float64(halfRows)
	rowIdx := int(math.Floor(pgy))
	wrapRow := tchmMod(rowIdx, halfRows)
	stagger := 0.0
	if (wrapRow & 1) == 1 {
		stagger = 0.5
	}
	pgx := gx - stagger
	colIdx := int(math.Floor(pgx))
	wrapCol := tchmMod(colIdx, cols)

	lx := pgx - float64(colIdx) - 0.5 // [-0.5, 0.5]
	ly := pgy - float64(rowIdx) - 0.5 // [-0.5, 0.5]

	// Plate dimensions leave a crisp quilted backing gap controlled by wire.
	gap := 0.05 + 0.16*p.wire
	halfW := 0.5 - gap
	halfH := 0.5 - gap*0.85
	cornerR := 0.08

	// Rounded rectangle signed distance for the riveted steel plate.
	ax := math.Max(math.Abs(lx)-(halfW-cornerR), 0.0)
	ay := math.Max(math.Abs(ly)-(halfH-cornerR), 0.0)
	sdPlate := math.Hypot(ax, ay) + math.Min(math.Max(math.Abs(lx)-(halfW-cornerR), math.Abs(ly)-(halfH-cornerR)), 0.0) - cornerR

	plateCov := 1.0 - tchmSmoothstep(-aa, aa, sdPlate)
	elemHash := tchmHash2D(wrapCol, wrapRow, p.seed+97)

	if plateCov <= 0.001 {
		// Exposed quilted leather/cloth backing with subtle drop shadow near plate edges.
		bgAO := 0.52 + 0.48*tchmSmoothstep(0.0, 0.14, sdPlate)
		bgAO *= 0.78 + 0.22*tchmSmoothstep(0.0, 0.25, diamond)
		return tchmGeomSample{
			mask:     0.0,
			height:   quiltPillow,
			ao:       tchmClamp01(bgAO),
			crown:    0.0,
			bgHeight: quiltPillow,
			elemHash: elemHash,
		}
	}

	// Plate bevel & slight convex curvature.
	bevel := tchmSmoothstep(0.0, 0.09, -sdPlate)
	plateCurve := 1.0 - 0.18*(lx*lx+ly*ly)
	plateZ := 0.42 + 0.20*bevel*plateCurve
	plateCrown := 0.45*bevel + 0.25*plateCurve
	plateAO := 0.78 + 0.22*bevel

	// Three domed rivet heads per brigandine plate (two left/right, one centered).
	rivetR := 0.075 + 0.08*p.wire
	rivetCenters := [3][2]float64{
		{-halfW * 0.55, 0.0},
		{0.0, 0.0},
		{halfW * 0.55, 0.0},
	}

	isRivet := false
	for _, rc := range rivetCenters {
		rd := math.Hypot(lx-rc[0], ly-rc[1])
		if rd < rivetR+0.06 {
			if rd < rivetR {
				uR := rd / rivetR
				dome := math.Sqrt(math.Max(0.0, 1.0-uR*uR))
				rz := 0.64 + 0.34*dome
				if rz > plateZ {
					plateZ = rz
					plateCrown = tchmClamp01(0.55 + 0.45*dome)
					isRivet = true
				}
			} else {
				// Dark collar AO around the rivet base.
				collar := 0.62 + 0.38*tchmSmoothstep(rivetR, rivetR+0.06, rd)
				if collar < plateAO {
					plateAO = collar
				}
			}
		}
	}

	return tchmGeomSample{
		mask:     plateCov,
		height:   tchmClamp01(plateZ),
		ao:       tchmClamp01(plateAO),
		crown:    tchmClamp01(plateCrown),
		bgHeight: quiltPillow,
		elemHash: elemHash,
		isRivet:  isRivet,
	}
}

// tchmSampleRingmesh evaluates tightly woven fine elven/mithril hexagonal circular ring mesh.
func tchmSampleRingmesh(u, v float64, p tchmParams, aa float64) tchmGeomSample {
	cols := p.cols
	halfRows := p.rows * 2
	gx := u * float64(cols)
	gy := v * float64(halfRows)

	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	// Tight hexagonal ring packing with fine wire.
	ringR := 0.48
	halfWire := p.wire * 0.36

	bestZ := -1.0
	secondZ := -1.0
	bestMask := 0.0
	bestCrown := 0.0
	bestHash := 0.5
	minGapDist := 10.0

	for dj := -1; dj <= 1; dj++ {
		rj := baseY + dj
		wrapJ := tchmMod(rj, halfRows)
		stagger := 0.0
		phase := 0.0
		if (wrapJ & 1) == 1 {
			stagger = 0.5
			phase = math.Pi / 3.0
		}

		for di := -1; di <= 1; di++ {
			ci := baseX + di
			wrapI := tchmMod(ci, cols)

			cx := float64(ci) + 0.5 + stagger
			cy := float64(rj) + 0.5

			dx := gx - cx
			// Scale Y slightly for hexagonal proportion.
			dy := (gy - cy) * 0.8660254
			r := math.Hypot(dx, dy)
			dist := math.Abs(r - ringR)

			if dist < minGapDist {
				minGapDist = dist
			}

			cov := 1.0 - tchmSmoothstep(halfWire-aa, halfWire+aa, dist)
			if cov <= 0.001 {
				continue
			}

			uW := tchmClamp01(dist / math.Max(halfWire, 1e-5))
			cyl := math.Sqrt(math.Max(0.0, 1.0-uW*uW))

			// 6-fold sinusoidal over/under weave synchronized with hexagonal neighbors.
			theta := math.Atan2(dy, dx)
			weave := 0.52 + 0.22*math.Cos(3.0*theta+phase)
			// Bright specular wire profile.
			crown := math.Pow(cyl, 0.75)
			z := tchmClamp01(weave*0.68 + cyl*0.32)

			if z > bestZ {
				secondZ = bestZ
				bestZ = z
				bestMask = math.Max(bestMask, cov)
				bestCrown = crown
				bestHash = tchmHash2D(wrapI, wrapJ, p.seed+211)
			} else if z > secondZ {
				secondZ = z
				bestMask = math.Max(bestMask, cov)
			}
		}
	}

	ao := 1.0
	if bestZ > 0 {
		if secondZ > 0 {
			ao *= 0.64 + 0.36*tchmSmoothstep(0.0, 0.22, bestZ-secondZ)
		}
		ao *= 0.72 + 0.28*bestZ
	} else {
		ao = 0.42 + 0.58*tchmSmoothstep(halfWire, halfWire+0.22, minGapDist)
	}

	hVal := 0.0
	if bestZ > 0 {
		hVal = bestZ
	}
	return tchmGeomSample{
		mask:     bestMask,
		height:   hVal,
		ao:       tchmClamp01(ao),
		crown:    bestCrown,
		bgHeight: 0.01,
		elemHash: bestHash,
	}
}

func tchmPeriodicFBM(x, y float64, periodX, periodY int, seed int64, octaves int) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1
	for o := 0; o < octaves; o++ {
		px := periodX * freq
		py := periodY * freq
		sum += amp * tchmPeriodicValueNoise(x*float64(freq), y*float64(freq), px, py, seed+int64(o)*997)
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tchmPeriodicValueNoise(x, y float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tchmMod(ix, periodX)
	x1 := tchmMod(ix+1, periodX)
	y0 := tchmMod(iy, periodY)
	y1 := tchmMod(iy+1, periodY)

	v00 := tchmHash2D(x0, y0, seed)
	v10 := tchmHash2D(x1, y0, seed)
	v01 := tchmHash2D(x0, y1, seed)
	v11 := tchmHash2D(x1, y1, seed)

	top := tchmLerp(v00, v10, sx)
	bot := tchmLerp(v01, v11, sx)
	return tchmLerp(top, bot, sy)
}

func tchmHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tchmParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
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

func tchmMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tchmWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func tchmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tchmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tchmToByte(v float64) uint8 {
	c := tchmClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tchmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
