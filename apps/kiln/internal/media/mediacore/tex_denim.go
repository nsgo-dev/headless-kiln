package mediacore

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

// TexDenimStyle names a seamless procedural woven textile style.
type TexDenimStyle string

const (
	TexDenimStyleDenim   TexDenimStyle = "denim"
	TexDenimStyleCanvas  TexDenimStyle = "canvas"
	TexDenimStyleRipstop TexDenimStyle = "ripstop"
	TexDenimStyleTweed   TexDenimStyle = "tweed"
	TexDenimStyleBurlap  TexDenimStyle = "burlap"
)

// TexDenimMode names the primary output channel produced by texdenim.
type TexDenimMode string

const (
	TexDenimModeAlbedo    TexDenimMode = "albedo"
	TexDenimModeHeight    TexDenimMode = "height"
	TexDenimModeRoughness TexDenimMode = "roughness"
	TexDenimModeMask      TexDenimMode = "mask"
)

const (
	DefaultTexDenimWidth     = 512
	DefaultTexDenimHeight    = 512
	MinTexDenimDim           = 1
	MaxTexDenimDim           = 4096
	DefaultTexDenimStyle     = TexDenimStyleDenim
	DefaultTexDenimMode      = TexDenimModeAlbedo
	DefaultTexDenimScale     = 32
	TwillTexDenimScale       = 96 // for denim, whose yarns are finer than those of the other weaves
	MinTexDenimScale         = 4
	MaxTexDenimScale         = 256
	DefaultTexDenimWear      = 0.2
	MinTexDenimWear          = 0.0
	MaxTexDenimWear          = 1.0
	DefaultTexDenimWarpColor = "#1f3557"
	DefaultTexDenimWeftColor = "#9aa7bc"
	DefaultTexDenimSeed      = int64(1)
)

// ListTexDenimStyles returns all supported woven textile styles in canonical order.
func ListTexDenimStyles() []string {
	return []string{
		string(TexDenimStyleDenim),
		string(TexDenimStyleCanvas),
		string(TexDenimStyleRipstop),
		string(TexDenimStyleTweed),
		string(TexDenimStyleBurlap),
	}
}

// ParseTexDenimStyle validates and normalizes a woven textile style name.
func ParseTexDenimStyle(raw string) (TexDenimStyle, error) {
	s := TexDenimStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexDenimStyleDenim, TexDenimStyleCanvas, TexDenimStyleRipstop, TexDenimStyleTweed, TexDenimStyleBurlap:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex denim style %q (want %s)", raw, strings.Join(ListTexDenimStyles(), ", "))
	}
}

// ListTexDenimModes returns all supported output modes in canonical order.
func ListTexDenimModes() []string {
	return []string{
		string(TexDenimModeAlbedo),
		string(TexDenimModeHeight),
		string(TexDenimModeRoughness),
		string(TexDenimModeMask),
	}
}

// ParseTexDenimMode validates and normalizes a texdenim output mode name.
func ParseTexDenimMode(raw string) (TexDenimMode, error) {
	m := TexDenimMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexDenimModeAlbedo, TexDenimModeHeight, TexDenimModeRoughness, TexDenimModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex denim mode %q (want %s)", raw, strings.Join(ListTexDenimModes(), ", "))
	}
}

// DefaultTexDenimColors returns the default warp and weft hex colors for a style.
func DefaultTexDenimColors(style TexDenimStyle) (warpHex, weftHex string) {
	switch style {
	case TexDenimStyleCanvas:
		return "#c4b08c", "#b09a74"
	case TexDenimStyleRipstop:
		return "#4b563c", "#3d4731"
	case TexDenimStyleTweed:
		return "#4a4640", "#a89d8a"
	case TexDenimStyleBurlap:
		return "#9c7e52", "#856840"
	default: // TexDenimStyleDenim
		return DefaultTexDenimWarpColor, DefaultTexDenimWeftColor
	}
}

// TexDenimOptions configures GenerateTexDenim, GenerateTexDenimMaps, and
// GenerateTexDenimFile.
type TexDenimOptions struct {
	Width        int
	Height       int
	Style        TexDenimStyle
	Mode         TexDenimMode
	Scale        int
	Wear         float64
	WarpColor    string
	WeftColor    string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexDenimOptions returns TexDenimOptions populated with defaults.
func DefaultTexDenimOptions() TexDenimOptions {
	return TexDenimOptions{
		Width:     DefaultTexDenimWidth,
		Height:    DefaultTexDenimHeight,
		Style:     DefaultTexDenimStyle,
		Mode:      DefaultTexDenimMode,
		Scale:     DefaultTexDenimScale,
		Wear:      DefaultTexDenimWear,
		WarpColor: "",
		WeftColor: "",
		Seed:      DefaultTexDenimSeed,
	}
}

// TexDenimMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexDenimMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexDenimReport summarizes a generated procedural woven textile PBR set.
type TexDenimReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          int     `json:"scale"`
	Wear           float64 `json:"wear"`
	WarpColor      string  `json:"warpColor"`
	WeftColor      string  `json:"weftColor"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"meanLuminance"`
	MeanRoughness  float64 `json:"meanRoughness"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type tdnmParams struct {
	width         int
	height        int
	style         TexDenimStyle
	mode          TexDenimMode
	scale         int
	repeat        int
	wear          float64
	warpHex       string
	weftHex       string
	warpColor     [3]float64
	weftColor     [3]float64
	seed          int64
	seedU64       uint64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type tdnmSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexDenim synthesizes a single primary textile map matching opts.Mode.
func GenerateTexDenim(opts TexDenimOptions) (*image.NRGBA, TexDenimReport, error) {
	maps, report, err := GenerateTexDenimMaps(opts)
	if err != nil {
		return nil, TexDenimReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexDenimMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexDenimMaps(opts TexDenimOptions) (TexDenimMaps, TexDenimReport, error) {
	p, err := tdnmResolveParams(opts)
	if err != nil {
		return TexDenimMaps{}, TexDenimReport{}, err
	}

	primary := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	var heightImg, roughImg, maskImg *image.NRGBA
	if p.wantHeight {
		heightImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantRoughness {
		roughImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMask {
		maskImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	roughSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tdnmEval(p, u, v)

			var r8, g8, b8 uint8
			switch p.mode {
			case TexDenimModeHeight:
				q := tdnmQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexDenimModeRoughness:
				q := tdnmQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexDenimModeMask:
				q := tdnmQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexDenimModeAlbedo
				r8 = tdnmQuantizeU8(s.albedo[0])
				g8 = tdnmQuantizeU8(s.albedo[1])
				b8 = tdnmQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := tdnmQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := tdnmQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := tdnmQuantizeU8(s.mask)
				maskImg.Pix[o+0] = q
				maskImg.Pix[o+1] = q
				maskImg.Pix[o+2] = q
				maskImg.Pix[o+3] = 255
			}

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
			roughSum += tdnmClamp01(s.roughness)
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	hSeam, vSeam := tdnmSeamMAE(primary)

	report := TexDenimReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          p.scale,
		Wear:           tdnmRound6(p.wear),
		WarpColor:      p.warpHex,
		WeftColor:      p.weftHex,
		Seed:           p.seed,
		MeanLuminance:  tdnmRound6(meanLuma),
		MeanRoughness:  tdnmRound6(roughSum / totalPx),
		ContrastStdDev: tdnmRound6(math.Sqrt(variance)),
		HorizSeamMAE:   tdnmRound6(hSeam),
		VertSeamMAE:    tdnmRound6(vSeam),
	}
	return TexDenimMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexDenimFile synthesizes woven textile texture(s) and writes PNG output(s).
func GenerateTexDenimFile(outPath string, opts TexDenimOptions) (TexDenimReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexDenimReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexDenimMaps(opts)
	if err != nil {
		return TexDenimReport{}, err
	}
	if err := tdnmWritePNGFile(outPath, maps.Primary); err != nil {
		return TexDenimReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := tdnmWritePNGFile(p, maps.Height); err != nil {
			return TexDenimReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := tdnmWritePNGFile(p, maps.Roughness); err != nil {
			return TexDenimReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := tdnmWritePNGFile(p, maps.Mask); err != nil {
			return TexDenimReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tdnmWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tdnmResolveParams(opts TexDenimOptions) (tdnmParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexDenimWidth
	}
	if w < MinTexDenimDim || w > MaxTexDenimDim {
		return tdnmParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexDenimDim, MaxTexDenimDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexDenimHeight
	}
	if h < MinTexDenimDim || h > MaxTexDenimDim {
		return tdnmParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexDenimDim, MaxTexDenimDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexDenimStyle
	}
	style, err := ParseTexDenimStyle(string(style))
	if err != nil {
		return tdnmParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexDenimMode
	}
	mode, err = ParseTexDenimMode(string(mode))
	if err != nil {
		return tdnmParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		if scale = DefaultTexDenimScale; style == TexDenimStyleDenim {
			scale = TwillTexDenimScale
		}
	}
	if scale < MinTexDenimScale || scale > MaxTexDenimScale {
		return tdnmParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexDenimScale, MaxTexDenimScale, scale)
	}

	if math.IsNaN(opts.Wear) || math.IsInf(opts.Wear, 0) || opts.Wear < MinTexDenimWear || opts.Wear > MaxTexDenimWear {
		return tdnmParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexDenimWear, MaxTexDenimWear, opts.Wear)
	}

	defWarp, defWeft := DefaultTexDenimColors(style)
	warpHex := strings.TrimSpace(opts.WarpColor)
	if warpHex == "" {
		warpHex = defWarp
	}
	warpRGB, normWarpHex, err := tdnmParseHexRGB(warpHex)
	if err != nil {
		return tdnmParams{}, diag.Usagef("-warp-color: %v", err)
	}

	weftHex := strings.TrimSpace(opts.WeftColor)
	if weftHex == "" {
		weftHex = defWeft
	}
	weftRGB, normWeftHex, err := tdnmParseHexRGB(weftHex)
	if err != nil {
		return tdnmParams{}, diag.Usagef("-weft-color: %v", err)
	}

	period := tdnmStylePeriod(style)
	repeat := tdnmSnapRepeat(scale, period)

	return tdnmParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		scale:         scale,
		repeat:        repeat,
		wear:          opts.Wear,
		warpHex:       normWarpHex,
		weftHex:       normWeftHex,
		warpColor:     warpRGB,
		weftColor:     weftRGB,
		seed:          opts.Seed,
		seedU64:       tdnmMix64(uint64(opts.Seed) ^ 0x9e3779b97f4a7c15),
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

func tdnmStylePeriod(style TexDenimStyle) int {
	switch style {
	case TexDenimStyleDenim:
		return 4
	case TexDenimStyleRipstop, TexDenimStyleTweed:
		return 8
	default: // canvas, burlap
		return 2
	}
}

func tdnmSnapRepeat(scale, period int) int {
	if period <= 1 {
		return scale
	}
	rem := scale % period
	if rem == 0 {
		return scale
	}
	down := scale - rem
	up := down + period
	if down < period {
		return up
	}
	if up-scale <= scale-down {
		return up
	}
	return down
}

func tdnmWarpOver(style TexDenimStyle, col, row int) bool {
	switch style {
	case TexDenimStyleDenim:
		// 3x1 right-hand diagonal twill weave.
		return tdnmMod(col+row, 4) != 0
	case TexDenimStyleTweed:
		// 2x2 chevron herringbone twill reversing every 4 warp columns.
		if tdnmMod(col, 8) < 4 {
			return tdnmMod(col+row, 4) < 2
		}
		return tdnmMod(row-col+2, 4) < 2
	default: // canvas, ripstop, burlap: 1x1 plain weave.
		return tdnmMod(col+row, 2) == 0
	}
}

func tdnmEval(p tdnmParams, u, v float64) tdnmSample {
	n := p.repeat
	nf := float64(n)

	// Optional periodic lateral yarn wander for hand-spun burlap sacks.
	uu := u
	vv := v
	if p.style == TexDenimStyleBurlap {
		wx := (tdnmPeriodicNoise(u, v, max(2, n/4), max(2, n/4), p.seedU64^0x11a5) - 0.5) * 0.24 / nf
		wy := (tdnmPeriodicNoise(u, v, max(2, n/4), max(2, n/4), p.seedU64^0x22b7) - 0.5) * 0.24 / nf
		uu = tdnmWrap01(u + wx)
		vv = tdnmWrap01(v + wy)
	}

	fx := uu * nf
	fy := vv * nf
	col := tdnmMod(int(math.Floor(fx)), n)
	row := tdnmMod(int(math.Floor(fy)), n)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	// Per-yarn deterministic seeds and attributes.
	warpHash := tdnmMix64(p.seedU64 ^ uint64(col)*0x9e3779b185ebca87 ^ 0x517cc1b727220a95)
	weftHash := tdnmMix64(p.seedU64 ^ uint64(row)*0xc2b2ae3d27d4eb4f ^ 0x94d049bb133111eb)
	warpVar := tdnmHashFloat(warpHash) - 0.5
	weftVar := tdnmHashFloat(weftHash) - 0.5

	// Periodic 1D slubbing along each thread axis.
	slubFreq := max(2, n/4)
	warpSlub := tdnmPeriodicNoise1D(vv, slubFreq, warpHash^0x33c3)
	weftSlub := tdnmPeriodicNoise1D(uu, slubFreq, weftHash^0x44d4)
	warpSlubFine := tdnmPeriodicNoise1D(vv, slubFreq*2, warpHash^0x55e5)
	weftSlubFine := tdnmPeriodicNoise1D(uu, slubFreq*2, weftHash^0x66f6)

	// Style-specific yarn widths, arch amplitudes, slub strengths, and roughness bases.
	warpHalfW := 0.90
	weftHalfW := 0.88
	slubAmt := 0.14
	archLow := 0.26
	archHigh := 0.84
	baseRough := 0.88
	ripWarpReinforce := false
	ripWeftReinforce := false

	switch p.style {
	case TexDenimStyleDenim:
		warpHalfW = 0.93 + warpVar*0.04 + (warpSlub-0.5)*0.10
		weftHalfW = 0.88 + weftVar*0.04 + (weftSlub-0.5)*0.08
		slubAmt = 0.18
		archLow = 0.24
		archHigh = 0.86
		baseRough = 0.88
	case TexDenimStyleCanvas:
		warpHalfW = 0.91 + warpVar*0.05 + (warpSlub-0.5)*0.08
		weftHalfW = 0.91 + weftVar*0.05 + (weftSlub-0.5)*0.08
		slubAmt = 0.12
		archLow = 0.28
		archHigh = 0.84
		baseRough = 0.89
	case TexDenimStyleRipstop:
		ripWarpReinforce = tdnmMod(col, 8) == 0
		ripWeftReinforce = tdnmMod(row, 8) == 0
		warpHalfW = 0.90 + warpVar*0.02
		weftHalfW = 0.90 + weftVar*0.02
		if ripWarpReinforce {
			warpHalfW = 0.98
		}
		if ripWeftReinforce {
			weftHalfW = 0.98
		}
		slubAmt = 0.04
		archLow = 0.30
		archHigh = 0.74
		baseRough = 0.62
	case TexDenimStyleTweed:
		warpHalfW = 0.92 + warpVar*0.06 + (warpSlub-0.5)*0.10
		weftHalfW = 0.92 + weftVar*0.06 + (weftSlub-0.5)*0.10
		slubAmt = 0.16
		archLow = 0.25
		archHigh = 0.85
		baseRough = 0.90
	case TexDenimStyleBurlap:
		warpHalfW = 0.62 + warpVar*0.10 + (warpSlub-0.5)*0.20 + (warpSlubFine-0.5)*0.08
		weftHalfW = 0.60 + weftVar*0.10 + (weftSlub-0.5)*0.20 + (weftSlubFine-0.5)*0.08
		slubAmt = 0.24
		archLow = 0.22
		archHigh = 0.84
		baseRough = 0.91
	}

	warpHalfW = tdnmClamp(warpHalfW, 0.35, 0.99)
	weftHalfW = tdnmClamp(weftHalfW, 0.35, 0.99)

	// Determine over/under weave crossings for current and immediate neighbors.
	curWarpOver := tdnmWarpOver(p.style, col, row)
	prevWarpOver := tdnmWarpOver(p.style, col, tdnmMod(row-1, n))
	nextWarpOver := tdnmWarpOver(p.style, col, tdnmMod(row+1, n))

	curWeftOver := !curWarpOver
	prevWeftOver := !tdnmWarpOver(p.style, tdnmMod(col-1, n), row)
	nextWeftOver := !tdnmWarpOver(p.style, tdnmMod(col+1, n), row)

	warpArch := tdnmWeaveArch(ly, curWarpOver, prevWarpOver, nextWarpOver, archLow, archHigh)
	weftArch := tdnmWeaveArch(lx, curWeftOver, prevWeftOver, nextWeftOver, archLow, archHigh)

	// Cross-sectional yarn crown profile.
	dx := math.Abs(lx-0.5) * 2.0
	dy := math.Abs(ly-0.5) * 2.0

	warpProfile := tdnmYarnProfile(dx, warpHalfW)
	weftProfile := tdnmYarnProfile(dy, weftHalfW)

	// Spun ply twist micro-grooves along each thread.
	twistFreq := 4.0 * math.Pi
	warpTwist := 0.5 + 0.5*math.Sin((ly*2.0+lx*1.4)*twistFreq+float64(col)*0.7)
	weftTwist := 0.5 + 0.5*math.Sin((lx*2.0-ly*1.4)*twistFreq+float64(row)*0.7)
	twistAmp := 0.045
	if p.style == TexDenimStyleRipstop {
		twistAmp = 0.02
	} else if p.style == TexDenimStyleBurlap || p.style == TexDenimStyleTweed {
		twistAmp = 0.075
	}

	warpH := warpProfile * (warpArch + (warpSlub-0.5)*slubAmt + (warpTwist-0.5)*twistAmp)
	weftH := weftProfile * (weftArch + (weftSlub-0.5)*slubAmt + (weftTwist-0.5)*twistAmp)

	if ripWarpReinforce {
		warpH = warpProfile * (warpArch + 0.22 + (warpTwist-0.5)*0.02)
	}
	if ripWeftReinforce {
		weftH = weftProfile * (weftArch + 0.22 + (weftTwist-0.5)*0.02)
	}

	warpH = tdnmClamp01(warpH)
	weftH = tdnmClamp01(weftH)

	// Smoothly determine dominant yarn and combined height.
	yarnCov := math.Max(warpProfile, weftProfile)
	heightVal := math.Max(warpH, weftH)
	warpDominance := tdnmSmoothstep(-0.04, 0.04, warpH-weftH)

	// Per-yarn dye variation and fiber shading.
	warpShade := 1.0 + warpVar*0.10 + (warpSlub-0.5)*0.12 + (warpSlubFine-0.5)*0.06
	weftShade := 1.0 + weftVar*0.10 + (weftSlub-0.5)*0.12 + (weftSlubFine-0.5)*0.06

	if p.style == TexDenimStyleRipstop {
		if ripWarpReinforce {
			warpShade *= 1.12
		}
		if ripWeftReinforce {
			weftShade *= 1.12
		}
	}

	// Wool heather nep flecks for tweed.
	if p.style == TexDenimStyleTweed {
		nep := tdnmPeriodicNoise(u, v, n*2, n*2, p.seedU64^0x77a1)
		if nep > 0.82 {
			fleck := (nep - 0.82) / 0.18
			warpShade += fleck * 0.22
			weftShade -= fleck * 0.14
		}
	}

	// Crown lighting and crevice ambient occlusion.
	crownAO := 0.58 + 0.42*tdnmClamp01(heightVal*1.15)
	plyMod := tdnmLerp(weftTwist, warpTwist, warpDominance)
	crownLight := crownAO * (0.94 + 0.12*plyMod)

	warpCol := tdnmScaleRGB(p.warpColor, warpShade*crownLight)
	weftCol := tdnmScaleRGB(p.weftColor, weftShade*crownLight)
	yarnCol := tdnmLerpRGB(weftCol, warpCol, warpDominance)

	// Interstitial gap darkening (especially prominent on open-weave burlap).
	gapColor := tdnmScaleRGB(p.weftColor, 0.09)
	albedo := tdnmLerpRGB(gapColor, yarnCol, tdnmSmoothstep(0.05, 0.35, yarnCov))

	// Distress / stone-washed wear & fuzz.
	roughness := baseRough
	if p.style == TexDenimStyleRipstop {
		if ripWarpReinforce || ripWeftReinforce {
			roughness -= 0.05
		}
	}

	microFuzz := tdnmPeriodicFBM(u, v, max(4, n/2), max(4, n/2), 2, p.seedU64^0x88b2)
	roughness += (microFuzz - 0.5) * 0.08
	roughness += (1.0 - heightVal) * 0.06

	if p.wear > 0 {
		// Periodic multi-scale stonewash blotches + directional warp abrasion streaks.
		blotch := tdnmPeriodicFBM(u, v, 4, 4, 3, p.seedU64^0x99c3)
		whisker := tdnmPeriodicFBM(u, v, max(4, n/2), 2, 2, p.seedU64^0xaad4)
		wearField := tdnmClamp01(0.55*blotch + 0.45*whisker)
		// Raised yarn crowns and slub peaks abrade first.
		ridgeBoost := tdnmSmoothstep(0.35, 0.90, heightVal)
		wearAmt := tdnmClamp01(p.wear * (0.30 + 0.95*wearField) * (0.45 + 0.55*ridgeBoost))

		switch p.style {
		case TexDenimStyleDenim:
			// Indigo stonewash fades toward pale washed blue and white cotton core.
			fadeTarget := [3]float64{0.76, 0.81, 0.86}
			fadeTarget = tdnmLerpRGB(fadeTarget, p.weftColor, 0.35*wearField)
			albedo = tdnmLerpRGB(albedo, tdnmScaleRGB(fadeTarget, 0.88+0.12*crownAO), wearAmt*0.72)
			roughness += wearAmt * 0.05
		case TexDenimStyleRipstop:
			// Tactical nylon scuffs slightly duller and lighter on raised grid cords.
			scuffCol := tdnmLerpRGB(albedo, [3]float64{0.62, 0.64, 0.60}, 0.45)
			albedo = tdnmLerpRGB(albedo, scuffCol, wearAmt*0.40)
			roughness += wearAmt * 0.14
		case TexDenimStyleBurlap:
			// Sun-bleached / frayed jute fibers.
			bleach := [3]float64{0.82, 0.74, 0.58}
			albedo = tdnmLerpRGB(albedo, tdnmScaleRGB(bleach, crownLight), wearAmt*0.48*tdnmSmoothstep(0.1, 0.4, yarnCov))
			roughness += wearAmt * 0.04
		default: // canvas, tweed
			chalk := tdnmLerpRGB(p.weftColor, [3]float64{0.84, 0.82, 0.78}, 0.45)
			albedo = tdnmLerpRGB(albedo, tdnmScaleRGB(chalk, 0.85+0.15*crownAO), wearAmt*0.50)
			roughness += wearAmt * 0.05
		}
	}

	// Open-weave gap height & roughness override.
	if p.style == TexDenimStyleBurlap {
		gapMask := tdnmSmoothstep(0.05, 0.30, yarnCov)
		heightVal = tdnmLerp(0.03, heightVal, gapMask)
		roughness = tdnmLerp(0.95, roughness, gapMask)
	}

	// Mask semantics: yarn-vs-gap for open-weave burlap, warp-vs-weft for closed weaves.
	var maskVal float64
	if p.style == TexDenimStyleBurlap {
		maskVal = tdnmSmoothstep(0.08, 0.32, yarnCov)
	} else {
		maskVal = warpDominance
	}

	return tdnmSample{
		albedo: [3]float64{
			tdnmClamp01(albedo[0]),
			tdnmClamp01(albedo[1]),
			tdnmClamp01(albedo[2]),
		},
		height:    tdnmClamp01(heightVal),
		roughness: tdnmClamp(roughness, 0.15, 0.99),
		mask:      tdnmClamp01(maskVal),
	}
}

// tdnmWeaveArch computes the smooth longitudinal elevation of a yarn along t in [0, 1)
// given whether it passes over or under at the current, previous, and next crossings.
func tdnmWeaveArch(t float64, cur, prev, next bool, low, high float64) float64 {
	mid := 0.5 * (low + high)
	center := low
	if cur {
		center = high
	}
	left := center
	if cur != prev {
		left = mid
	}
	right := center
	if cur != next {
		right = mid
	}

	if t < 0.5 {
		w := tdnmSmoothstep(0.0, 0.5, t)
		return tdnmLerp(left, center, w)
	}
	w := tdnmSmoothstep(0.5, 1.0, t)
	return tdnmLerp(center, right, w)
}

// tdnmYarnProfile computes an elliptical yarn cross-section for normalized distance d from center.
func tdnmYarnProfile(d, halfWidth float64) float64 {
	if halfWidth <= 0 || d >= halfWidth {
		return 0
	}
	q := d / halfWidth
	return math.Sqrt(math.Max(0, 1.0-q*q))
}

func tdnmPeriodicNoise1D(x float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	fx := tdnmWrap01(x) * float64(period)
	i0 := tdnmMod(int(math.Floor(fx)), period)
	i1 := tdnmMod(i0+1, period)
	t := fx - math.Floor(fx)
	u := tdnmFade(t)
	v0 := tdnmHashFloat(tdnmMix64(seed ^ uint64(i0)*0x9e3779b185ebca87))
	v1 := tdnmHashFloat(tdnmMix64(seed ^ uint64(i1)*0x9e3779b185ebca87))
	return tdnmLerp(v0, v1, u)
}

func tdnmPeriodicNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := tdnmWrap01(u) * float64(periodX)
	fy := tdnmWrap01(v) * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tdnmFade(fx - float64(ix))
	ty := tdnmFade(fy - float64(iy))

	x0 := tdnmMod(ix, periodX)
	x1 := tdnmMod(ix+1, periodX)
	y0 := tdnmMod(iy, periodY)
	y1 := tdnmMod(iy+1, periodY)

	v00 := tdnmHash2D(x0, y0, seed)
	v10 := tdnmHash2D(x1, y0, seed)
	v01 := tdnmHash2D(x0, y1, seed)
	v11 := tdnmHash2D(x1, y1, seed)

	nx0 := tdnmLerp(v00, v10, tx)
	nx1 := tdnmLerp(v01, v11, tx)
	return tdnmLerp(nx0, nx1, ty)
}

func tdnmPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed uint64) float64 {
	sum := 0.0
	norm := 0.0
	amp := 1.0
	px := max(1, baseX)
	py := max(1, baseY)
	for i := range octaves {
		sum += amp * tdnmPeriodicNoise(u, v, px, py, seed^uint64(i+1)*0x517cc1b727220a95)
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

func tdnmHash2D(x, y int, seed uint64) float64 {
	h := seed ^ uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f
	return tdnmHashFloat(tdnmMix64(h))
}

func tdnmMix64(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func tdnmHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tdnmParseHexRGB(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("expected 6-digit #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{r, g, b}, "#" + strings.ToLower(s), nil
}

func tdnmSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		o0 := y * img.Stride
		o1 := o0 + (w-1)*4
		hSum += math.Abs(float64(img.Pix[o0+0])-float64(img.Pix[o1+0])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	horiz = hSum / (float64(h) * 3.0 * 255.0)

	vSum := 0.0
	lastRow := (h - 1) * img.Stride
	for x := range w {
		o0 := x * 4
		o1 := lastRow + x*4
		vSum += math.Abs(float64(img.Pix[o0+0])-float64(img.Pix[o1+0])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	vert = vSum / (float64(w) * 3.0 * 255.0)
	return horiz, vert
}

func tdnmScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tdnmLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tdnmLerp(a[0], b[0], t),
		tdnmLerp(a[1], b[1], t),
		tdnmLerp(a[2], b[2], t),
	}
}

func tdnmFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tdnmSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdnmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tdnmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdnmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tdnmClamp01(v float64) float64 {
	return tdnmClamp(v, 0, 1)
}

func tdnmWrap01(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 {
		return 0.0
	}
	return w
}

func tdnmMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdnmQuantizeU8(v float64) uint8 {
	q := math.Round(tdnmClamp01(v) * 255.0)
	if q <= 0 {
		return 0
	}
	if q >= 255 {
		return 255
	}
	return uint8(q)
}

func tdnmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
