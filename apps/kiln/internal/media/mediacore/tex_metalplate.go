package mediacore

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexMetalPlatePattern names a procedural hard-surface metal plate pattern.
type TexMetalPlatePattern string

const (
	TexMetalPlateTreadplate TexMetalPlatePattern = "treadplate"
	TexMetalPlateRiveted    TexMetalPlatePattern = "riveted"
	TexMetalPlateSciFi      TexMetalPlatePattern = "scifi"
	TexMetalPlateCorrugated TexMetalPlatePattern = "corrugated"
	TexMetalPlateGrate      TexMetalPlatePattern = "grate"
)

// TexMetalPlateMode names a PBR output channel for the metal plate synthesizer.
type TexMetalPlateMode string

const (
	TexMetalPlateAlbedo    TexMetalPlateMode = "albedo"
	TexMetalPlateHeight    TexMetalPlateMode = "height"
	TexMetalPlateRoughness TexMetalPlateMode = "roughness"
	TexMetalPlateMetallic  TexMetalPlateMode = "metallic"
)

const (
	DefaultTexMetalPlatePattern   = TexMetalPlateRiveted
	DefaultTexMetalPlateMode      = TexMetalPlateAlbedo
	DefaultTexMetalPlateWidth     = 512
	DefaultTexMetalPlateHeight    = 512
	MinTexMetalPlateDim           = 1
	MaxTexMetalPlateDim           = 4096
	DefaultTexMetalPlateRows      = 4
	DefaultTexMetalPlateCols      = 4
	MinTexMetalPlateGrid          = 1
	MaxTexMetalPlateGrid          = 64
	DefaultTexMetalPlateSeam      = 0.025
	MinTexMetalPlateSeam          = 0.0
	MaxTexMetalPlateSeam          = 0.15
	DefaultTexMetalPlateRust      = 0.15
	MinTexMetalPlateRust          = 0.0
	MaxTexMetalPlateRust          = 1.0
	DefaultTexMetalPlateScratches = 0.25
	MinTexMetalPlateScratches     = 0.0
	MaxTexMetalPlateScratches     = 1.0
	DefaultTexMetalPlateBaseColor = "#7a848e"
	DefaultTexMetalPlateRustColor = "#8c3d1e"
	DefaultTexMetalPlateSeed      = int64(1)
)

// ListTexMetalPlatePatterns returns all supported metal plate pattern names in canonical order.
func ListTexMetalPlatePatterns() []string {
	return []string{
		string(TexMetalPlateTreadplate),
		string(TexMetalPlateRiveted),
		string(TexMetalPlateSciFi),
		string(TexMetalPlateCorrugated),
		string(TexMetalPlateGrate),
	}
}

// ParseTexMetalPlatePattern validates and normalizes a metal plate pattern name.
func ParseTexMetalPlatePattern(raw string) (TexMetalPlatePattern, error) {
	p := TexMetalPlatePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMetalPlateTreadplate, TexMetalPlateRiveted, TexMetalPlateSciFi, TexMetalPlateCorrugated, TexMetalPlateGrate:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex metalplate pattern %q (want %s)", raw, strings.Join(ListTexMetalPlatePatterns(), ", "))
	}
}

// ListTexMetalPlateModes returns all supported output channel mode names in canonical order.
func ListTexMetalPlateModes() []string {
	return []string{
		string(TexMetalPlateAlbedo),
		string(TexMetalPlateHeight),
		string(TexMetalPlateRoughness),
		string(TexMetalPlateMetallic),
	}
}

// ParseTexMetalPlateMode validates and normalizes a metal plate output mode name.
func ParseTexMetalPlateMode(raw string) (TexMetalPlateMode, error) {
	m := TexMetalPlateMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMetalPlateAlbedo, TexMetalPlateHeight, TexMetalPlateRoughness, TexMetalPlateMetallic:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex metalplate mode %q (want %s)", raw, strings.Join(ListTexMetalPlateModes(), ", "))
	}
}

// TexMetalPlateOptions configures procedural metal plate texture synthesis.
type TexMetalPlateOptions struct {
	Pattern    TexMetalPlatePattern
	Mode       TexMetalPlateMode
	Width      int
	Height     int
	Rows       int
	Cols       int
	Seam       float64
	SeamSet    bool
	Rivets     bool
	RivetsSet  bool
	Rust       float64
	RustSet    bool
	Scratches  float64
	ScratchSet bool
	BaseColor  string
	RustColor  string
	Seed       int64
}

// DefaultTexMetalPlateOptions returns TexMetalPlateOptions populated with defaults.
func DefaultTexMetalPlateOptions() TexMetalPlateOptions {
	return TexMetalPlateOptions{
		Pattern:    DefaultTexMetalPlatePattern,
		Mode:       DefaultTexMetalPlateMode,
		Width:      DefaultTexMetalPlateWidth,
		Height:     DefaultTexMetalPlateHeight,
		Rows:       DefaultTexMetalPlateRows,
		Cols:       DefaultTexMetalPlateCols,
		Seam:       DefaultTexMetalPlateSeam,
		SeamSet:    true,
		Rivets:     true,
		RivetsSet:  false,
		Rust:       DefaultTexMetalPlateRust,
		RustSet:    true,
		Scratches:  DefaultTexMetalPlateScratches,
		ScratchSet: true,
		BaseColor:  DefaultTexMetalPlateBaseColor,
		RustColor:  DefaultTexMetalPlateRustColor,
		Seed:       DefaultTexMetalPlateSeed,
	}
}

// TexMetalPlateAuxPaths holds optional secondary PBR PNG output paths.
type TexMetalPlateAuxPaths struct {
	Height    string
	Roughness string
	Metallic  string
}

// TexMetalPlateSet holds the primary rendered image and optional auxiliary PBR maps.
type TexMetalPlateSet struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Metallic  *image.NRGBA
}

// TexMetalPlateReport summarizes generated metal plate texture metadata and seam metrics.
type TexMetalPlateReport struct {
	Output          string  `json:"output,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	MetallicOutput  string  `json:"metallicOutput,omitempty"`
	Pattern         string  `json:"pattern"`
	Mode            string  `json:"mode"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Rows            int     `json:"rows"`
	Cols            int     `json:"cols"`
	Seam            float64 `json:"seam"`
	Rivets          bool    `json:"rivets"`
	Rust            float64 `json:"rust"`
	Scratches       float64 `json:"scratches"`
	Seed            int64   `json:"seed"`
	RustFraction    float64 `json:"rustFraction"`
	MeanLuma        float64 `json:"meanLuma"`
	HorizSeamMAE    float64 `json:"horizSeamMAE"`
	VertSeamMAE     float64 `json:"vertSeamMAE"`
	SeamMAE         float64 `json:"seamMAE"`
}

type tmtpParams struct {
	pattern   TexMetalPlatePattern
	mode      TexMetalPlateMode
	width     int
	height    int
	rows      int
	cols      int
	seam      float64
	rivets    bool
	rust      float64
	scratches float64
	baseColor [3]float64
	rustColor [3]float64
	seed      int64
}

type tmtpSurface struct {
	height    float64 // [0, 1] geometric elevation
	seamMask  float64 // [0, 1] recessed seam/groove mask
	crevice   float64 // [0, 1] crevice proximity where rust/grime accumulates
	holeMask  float64 // [0, 1] deep dark vent or grate perforation mask
	rivetMask float64 // [0, 1] raised dome rivet/fastener cap mask
	edgeMask  float64 // [0, 1] exposed chamfer/ridge edge highlight mask
	panelTone float64 // [-1, 1] deterministic per-panel tonal variation
	brushDir  int     // 0 = horizontal brushed grain, 1 = vertical brushed grain
}

// GenerateTexMetalPlate synthesizes a strictly 2D-periodic procedural metal plate PBR texture.
func GenerateTexMetalPlate(opts TexMetalPlateOptions) (*image.NRGBA, TexMetalPlateReport, error) {
	set, report, err := GenerateTexMetalPlateSet(opts, false, false, false)
	if err != nil {
		return nil, TexMetalPlateReport{}, err
	}
	return set.Primary, report, nil
}

// GenerateTexMetalPlateSet synthesizes the primary mode image and any requested auxiliary PBR maps in one pass.
func GenerateTexMetalPlateSet(opts TexMetalPlateOptions, wantHeight, wantRoughness, wantMetallic bool) (*TexMetalPlateSet, TexMetalPlateReport, error) {
	p, err := tmtpResolveParams(opts)
	if err != nil {
		return nil, TexMetalPlateReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	var heightImg, roughImg, metalImg *image.NRGBA
	if wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if wantRoughness {
		roughImg = image.NewNRGBA(rect)
	}
	if wantMetallic {
		metalImg = image.NewNRGBA(rect)
	}

	var rustSum, lumaSum float64
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			surf := tmtpEvalPattern(p, u, v)
			albedoRGB, heightVal, roughVal, metalVal, rustMask := tmtpShade(p, surf, u, v)

			var pr, pg, pb uint8
			switch p.mode {
			case TexMetalPlateAlbedo:
				pr = tmtpToU8(albedoRGB[0])
				pg = tmtpToU8(albedoRGB[1])
				pb = tmtpToU8(albedoRGB[2])
			case TexMetalPlateHeight:
				g := tmtpToU8(heightVal)
				pr, pg, pb = g, g, g
			case TexMetalPlateRoughness:
				g := tmtpToU8(roughVal)
				pr, pg, pb = g, g, g
			case TexMetalPlateMetallic:
				g := tmtpToU8(metalVal)
				pr, pg, pb = g, g, g
			}
			primary.SetNRGBA(x, y, color.NRGBA{R: pr, G: pg, B: pb, A: 255})

			if heightImg != nil {
				g := tmtpToU8(heightVal)
				heightImg.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: 255})
			}
			if roughImg != nil {
				g := tmtpToU8(roughVal)
				roughImg.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: 255})
			}
			if metalImg != nil {
				g := tmtpToU8(metalVal)
				metalImg.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: 255})
			}

			rustSum += rustMask
			lumaSum += (0.2126*float64(pr) + 0.7152*float64(pg) + 0.0722*float64(pb)) / 255.0
		}
	}

	hSeam, vSeam := tmtpSeamMAE(primary)
	totalPx := float64(p.width * p.height)
	report := TexMetalPlateReport{
		Pattern:      string(p.pattern),
		Mode:         string(p.mode),
		Width:        p.width,
		Height:       p.height,
		Rows:         p.rows,
		Cols:         p.cols,
		Seam:         p.seam,
		Rivets:       p.rivets,
		Rust:         p.rust,
		Scratches:    p.scratches,
		Seed:         p.seed,
		RustFraction: rustSum / totalPx,
		MeanLuma:     lumaSum / totalPx,
		HorizSeamMAE: hSeam,
		VertSeamMAE:  vSeam,
		SeamMAE:      0.5 * (hSeam + vSeam),
	}

	return &TexMetalPlateSet{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Metallic:  metalImg,
	}, report, nil
}

// GenerateTexMetalPlateFile generates a procedural metal plate texture and writes the primary
// PNG plus any requested auxiliary PBR maps atomically.
func GenerateTexMetalPlateFile(outPath string, opts TexMetalPlateOptions, aux TexMetalPlateAuxPaths) (TexMetalPlateReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMetalPlateReport{}, fmt.Errorf("media: output path is required")
	}
	wantH := strings.TrimSpace(aux.Height) != ""
	wantR := strings.TrimSpace(aux.Roughness) != ""
	wantM := strings.TrimSpace(aux.Metallic) != ""

	set, report, err := GenerateTexMetalPlateSet(opts, wantH, wantR, wantM)
	if err != nil {
		return TexMetalPlateReport{}, err
	}

	if err := tmtpWritePNGFile(outPath, set.Primary); err != nil {
		return TexMetalPlateReport{}, err
	}
	report.Output = outPath

	if wantH {
		if err := tmtpWritePNGFile(aux.Height, set.Height); err != nil {
			return TexMetalPlateReport{}, err
		}
		report.HeightOutput = aux.Height
	}
	if wantR {
		if err := tmtpWritePNGFile(aux.Roughness, set.Roughness); err != nil {
			return TexMetalPlateReport{}, err
		}
		report.RoughnessOutput = aux.Roughness
	}
	if wantM {
		if err := tmtpWritePNGFile(aux.Metallic, set.Metallic); err != nil {
			return TexMetalPlateReport{}, err
		}
		report.MetallicOutput = aux.Metallic
	}

	return report, nil
}

func tmtpWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tmtpResolveParams(opts TexMetalPlateOptions) (tmtpParams, error) {
	pat := opts.Pattern
	if strings.TrimSpace(string(pat)) == "" {
		pat = DefaultTexMetalPlatePattern
	}
	pat, err := ParseTexMetalPlatePattern(string(pat))
	if err != nil {
		return tmtpParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMetalPlateMode
	}
	mode, err = ParseTexMetalPlateMode(string(mode))
	if err != nil {
		return tmtpParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexMetalPlateWidth
	}
	if w < MinTexMetalPlateDim || w > MaxTexMetalPlateDim {
		return tmtpParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMetalPlateDim, MaxTexMetalPlateDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMetalPlateHeight
	}
	if h < MinTexMetalPlateDim || h > MaxTexMetalPlateDim {
		return tmtpParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMetalPlateDim, MaxTexMetalPlateDim, h)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexMetalPlateRows
	}
	if rows < MinTexMetalPlateGrid || rows > MaxTexMetalPlateGrid {
		return tmtpParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexMetalPlateGrid, MaxTexMetalPlateGrid, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexMetalPlateCols
	}
	if cols < MinTexMetalPlateGrid || cols > MaxTexMetalPlateGrid {
		return tmtpParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexMetalPlateGrid, MaxTexMetalPlateGrid, cols)
	}

	seam := opts.Seam
	if !opts.SeamSet && seam == 0 {
		seam = DefaultTexMetalPlateSeam
	}
	if math.IsNaN(seam) || math.IsInf(seam, 0) || seam < MinTexMetalPlateSeam || seam > MaxTexMetalPlateSeam {
		return tmtpParams{}, fmt.Errorf("media: seam must be between %g and %g, got %v", MinTexMetalPlateSeam, MaxTexMetalPlateSeam, seam)
	}

	rivets := opts.Rivets
	if !opts.RivetsSet && !opts.Rivets {
		rivets = pat == TexMetalPlateRiveted
	}

	rust := opts.Rust
	if !opts.RustSet && rust == 0 {
		rust = DefaultTexMetalPlateRust
	}
	if math.IsNaN(rust) || math.IsInf(rust, 0) || rust < MinTexMetalPlateRust || rust > MaxTexMetalPlateRust {
		return tmtpParams{}, fmt.Errorf("media: rust must be between %g and %g, got %v", MinTexMetalPlateRust, MaxTexMetalPlateRust, rust)
	}

	scratches := opts.Scratches
	if !opts.ScratchSet && scratches == 0 {
		scratches = DefaultTexMetalPlateScratches
	}
	if math.IsNaN(scratches) || math.IsInf(scratches, 0) || scratches < MinTexMetalPlateScratches || scratches > MaxTexMetalPlateScratches {
		return tmtpParams{}, fmt.Errorf("media: scratches must be between %g and %g, got %v", MinTexMetalPlateScratches, MaxTexMetalPlateScratches, scratches)
	}

	baseStr := strings.TrimSpace(opts.BaseColor)
	if baseStr == "" {
		baseStr = DefaultTexMetalPlateBaseColor
	}
	baseCol, err := tmtpParseHexRGB(baseStr)
	if err != nil {
		return tmtpParams{}, diag.Usagef("-base-color: %v", err)
	}

	rustStr := strings.TrimSpace(opts.RustColor)
	if rustStr == "" {
		rustStr = DefaultTexMetalPlateRustColor
	}
	rustCol, err := tmtpParseHexRGB(rustStr)
	if err != nil {
		return tmtpParams{}, diag.Usagef("-rust-color: %v", err)
	}

	return tmtpParams{
		pattern:   pat,
		mode:      mode,
		width:     w,
		height:    h,
		rows:      rows,
		cols:      cols,
		seam:      seam,
		rivets:    rivets,
		rust:      rust,
		scratches: scratches,
		baseColor: baseCol,
		rustColor: rustCol,
		seed:      opts.Seed,
	}, nil
}

func tmtpEvalPattern(p tmtpParams, u, v float64) tmtpSurface {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	switch p.pattern {
	case TexMetalPlateTreadplate:
		return tmtpEvalTreadplate(p, u, v)
	case TexMetalPlateRiveted:
		return tmtpEvalRiveted(p, u, v)
	case TexMetalPlateSciFi:
		return tmtpEvalSciFi(p, u, v)
	case TexMetalPlateCorrugated:
		return tmtpEvalCorrugated(p, u, v)
	case TexMetalPlateGrate:
		return tmtpEvalGrate(p, u, v)
	default:
		return tmtpEvalRiveted(p, u, v)
	}
}

// tmtpEvalTreadplate synthesizes alternating 90-degree diamond/lozenge industrial treadplate.
func tmtpEvalTreadplate(p tmtpParams, u, v float64) tmtpSurface {
	// Use 2*cols x 2*rows lug cells so the checkerboard parity (cx+cy)%2 is always strictly periodic.
	lugCols := p.cols * 2
	lugRows := p.rows * 2
	fx := u * float64(lugCols)
	fy := v * float64(lugRows)
	cx := tmtpMod(int(math.Floor(fx)), lugCols)
	cy := tmtpMod(int(math.Floor(fy)), lugRows)
	lx := fx - math.Floor(fx) - 0.5
	ly := fy - math.Floor(fy) - 0.5

	// Rotate alternating cells by 90 degrees.
	if (cx+cy)%2 == 1 {
		lx, ly = ly, lx
	}

	// Pointed lozenge / diamond grip lug profile.
	ax := math.Abs(lx) / 0.36
	ay := math.Abs(ly) / 0.14
	// Blend diamond (L1) and ellipse (L2) for classic pressed-steel tread lug shape.
	d1 := ax + ay
	d2 := math.Sqrt(ax*ax + ay*ay)
	dist := 0.55*d1 + 0.45*d2

	lug := 1.0 - tmtpSmoothstep(0.55, 1.0, dist)
	// Ridged crest along center of each lug.
	crest := 1.0 - tmtpSmoothstep(0.0, 0.55, dist)
	lugHeight := 0.42 + 0.42*lug + 0.10*crest
	lugCrevice := tmtpSmoothstep(0.85, 1.05, dist) * (1.0 - tmtpSmoothstep(1.05, 1.38, dist))
	lugEdge := tmtpSmoothstep(0.42, 0.65, dist) * (1.0 - tmtpSmoothstep(0.65, 0.92, dist))

	// Macro plate grid for subtle tonal variation, optional seams, and optional rivets.
	mfx := u * float64(p.cols)
	mfy := v * float64(p.rows)
	mcx := tmtpMod(int(math.Floor(mfx)), p.cols)
	mcy := tmtpMod(int(math.Floor(mfy)), p.rows)
	mlx := mfx - math.Floor(mfx)
	mly := mfy - math.Floor(mfy)

	edgeDist := math.Min(math.Min(mlx, 1.0-mlx), math.Min(mly, 1.0-mly))
	seamMask := 0.0
	seamCrevice := 0.0
	if p.seam > 0 {
		seamMask = 1.0 - tmtpSmoothstep(p.seam*0.45, p.seam, edgeDist)
		seamCrevice = 1.0 - tmtpSmoothstep(p.seam*0.5, p.seam*3.0, edgeDist)
	}

	h := lugHeight*(1.0-seamMask) + 0.12*seamMask
	crevice := tmtpClamp01(math.Max(lugCrevice*0.65, seamCrevice))
	rivetMask := 0.0
	if p.rivets {
		rh, rm, rc := tmtpPerimeterRivets(mlx, mly, p.seam, 2)
		if rm > 0 {
			h = math.Max(h, rh)
			rivetMask = rm
		}
		crevice = tmtpClamp01(math.Max(crevice, rc))
	}

	tone := tmtpHash2D(mcx, mcy, p.seed+11)*2.0 - 1.0
	return tmtpSurface{
		height:    tmtpClamp01(h),
		seamMask:  seamMask,
		crevice:   crevice,
		rivetMask: rivetMask,
		edgeMask:  tmtpClamp01(lugEdge * (1.0 - seamMask)),
		panelTone: tone * 0.65,
		brushDir:  (mcx + mcy) & 1,
	}
}

// tmtpEvalRiveted synthesizes bolted/riveted armor plates with beveled edges and dome rivets.
func tmtpEvalRiveted(p tmtpParams, u, v float64) tmtpSurface {
	fx := u * float64(p.cols)
	fy := v * float64(p.rows)
	cx := tmtpMod(int(math.Floor(fx)), p.cols)
	cy := tmtpMod(int(math.Floor(fy)), p.rows)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	edgeDist := math.Min(math.Min(lx, 1.0-lx), math.Min(ly, 1.0-ly))
	seamW := p.seam
	bevelW := math.Max(seamW*2.2, 0.03)

	seamMask := 0.0
	if seamW > 0 {
		seamMask = 1.0 - tmtpSmoothstep(seamW*0.45, seamW, edgeDist)
	}
	bevel := tmtpSmoothstep(seamW*0.8, seamW+bevelW, edgeDist)
	edgeHighlight := tmtpSmoothstep(seamW*0.9, seamW+bevelW*0.6, edgeDist) * (1.0 - tmtpSmoothstep(seamW+bevelW*0.6, seamW+bevelW*1.6, edgeDist))
	seamCrevice := 1.0 - tmtpSmoothstep(seamW*0.5, seamW+bevelW*2.4, edgeDist)

	panelRand := tmtpHash2D(cx, cy, p.seed+23)
	plateH := 0.54 + 0.08*(panelRand-0.5)
	h := 0.12 + (plateH-0.12)*bevel
	h = h*(1.0-seamMask) + 0.10*seamMask

	crevice := seamCrevice
	rivetMask := 0.0
	if p.rivets {
		rh, rm, rc := tmtpPerimeterRivets(lx, ly, seamW, 3)
		if rm > 0 {
			h = math.Max(h, rh)
			rivetMask = rm
		}
		crevice = tmtpClamp01(math.Max(crevice, rc))
	}

	return tmtpSurface{
		height:    tmtpClamp01(h),
		seamMask:  seamMask,
		crevice:   tmtpClamp01(crevice),
		rivetMask: rivetMask,
		edgeMask:  tmtpClamp01(edgeHighlight * (1.0 - seamMask)),
		panelTone: panelRand*2.0 - 1.0,
		brushDir:  int(tmtpHash2D(cx, cy, p.seed+29) * 2.0),
	}
}

// tmtpEvalSciFi synthesizes subdivided beveled sci-fi bulkhead panels with grooves, vents, and latches.
func tmtpEvalSciFi(p tmtpParams, u, v float64) tmtpSurface {
	fx := u * float64(p.cols)
	fy := v * float64(p.rows)
	cx := tmtpMod(int(math.Floor(fx)), p.cols)
	cy := tmtpMod(int(math.Floor(fy)), p.rows)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	cellRand := tmtpHash2D(cx, cy, p.seed+41)
	splitAxis := int(tmtpHash2D(cx, cy, p.seed+43)*2.0) & 1
	splitPos := 0.34 + 0.32*tmtpHash2D(cx, cy, p.seed+47)

	// Subdivide each macro cell into 2 asymmetric sub-panels, and optionally subdivide one half again.
	subID := 0
	sx, sy := lx, ly
	sw, sh := 1.0, 1.0
	if splitAxis == 0 {
		if lx < splitPos {
			sx = lx / splitPos
			sw = splitPos
			subID = 1
		} else {
			sx = (lx - splitPos) / (1.0 - splitPos)
			sw = 1.0 - splitPos
			subID = 2
		}
	} else {
		if ly < splitPos {
			sy = ly / splitPos
			sh = splitPos
			subID = 1
		} else {
			sy = (ly - splitPos) / (1.0 - splitPos)
			sh = 1.0 - splitPos
			subID = 2
		}
	}

	// Secondary split on larger half when cellRand > 0.35.
	if cellRand > 0.35 && subID == 2 {
		split2 := 0.38 + 0.24*tmtpHash2D(cx, cy, p.seed+53)
		if splitAxis == 0 {
			if sy < split2 {
				sy = sy / split2
				sh *= split2
				subID = 3
			} else {
				sy = (sy - split2) / (1.0 - split2)
				sh *= 1.0 - split2
				subID = 4
			}
		} else {
			if sx < split2 {
				sx = sx / split2
				sw *= split2
				subID = 3
			} else {
				sx = (sx - split2) / (1.0 - split2)
				sw *= 1.0 - split2
				subID = 4
			}
		}
	}

	// Distance to sub-panel boundary in macro-cell metric so seam widths stay uniform.
	dxEdge := math.Min(sx, 1.0-sx) * sw
	dyEdge := math.Min(sy, 1.0-sy) * sh
	edgeDist := math.Min(dxEdge, dyEdge)

	seamW := math.Max(p.seam, 0.008)
	bevelW := math.Max(seamW*1.8, 0.022)
	seamMask := 0.0
	if p.seam > 0 {
		seamMask = 1.0 - tmtpSmoothstep(p.seam*0.45, p.seam, edgeDist)
	}
	bevel := tmtpSmoothstep(seamW*0.7, seamW+bevelW, edgeDist)
	edgeHighlight := tmtpSmoothstep(seamW*0.8, seamW+bevelW*0.6, edgeDist) * (1.0 - tmtpSmoothstep(seamW+bevelW*0.6, seamW+bevelW*1.5, edgeDist))
	crevice := 1.0 - tmtpSmoothstep(seamW*0.5, seamW+bevelW*2.2, edgeDist)

	subRand := tmtpHash2D(cx*7+subID, cy*13+subID, p.seed+59)
	panelH := 0.48 + 0.18*subRand
	h := 0.14 + (panelH-0.14)*bevel
	h = h*(1.0-seamMask) + 0.10*seamMask

	holeMask := 0.0
	// Recessed louvered vent detail in selected sub-panels.
	if subID == 1 && cellRand < 0.48 && sx > 0.18 && sx < 0.82 && sy > 0.22 && sy < 0.78 {
		vx := (sx - 0.18) / 0.64
		vy := (sy - 0.22) / 0.56
		ventEdge := math.Min(math.Min(vx, 1.0-vx), math.Min(vy, 1.0-vy))
		ventFrame := tmtpSmoothstep(0.0, 0.08, ventEdge)
		// 5 horizontal louvered slats inside the recessed vent bay.
		slatPhase := vy * 5.0
		slatFrac := slatPhase - math.Floor(slatPhase)
		slot := tmtpSmoothstep(0.18, 0.30, slatFrac) * (1.0 - tmtpSmoothstep(0.68, 0.80, slatFrac))
		ventDepth := ventFrame * slot
		holeMask = math.Max(holeMask, ventDepth)
		h = h*(1.0-ventFrame*0.45) - 0.28*ventDepth
		crevice = tmtpClamp01(math.Max(crevice, ventFrame*0.85))
		seamMask = math.Max(seamMask, ventDepth*0.9)
	} else if subID == 3 && sx > 0.25 && sx < 0.75 && sy > 0.28 && sy < 0.72 {
		// Recessed access latch / trim plate.
		bx := (sx - 0.25) / 0.50
		by := (sy - 0.28) / 0.44
		bEdge := math.Min(math.Min(bx, 1.0-bx), math.Min(by, 1.0-by))
		latchGroove := 1.0 - tmtpSmoothstep(0.02, 0.07, bEdge)
		if bEdge < 0.07 {
			seamMask = math.Max(seamMask, latchGroove*0.85)
			h -= 0.18 * latchGroove
			crevice = tmtpClamp01(math.Max(crevice, latchGroove*0.8))
		} else {
			h += 0.05
		}
	}

	rivetMask := 0.0
	if p.rivets {
		rh, rm, rc := tmtpPerimeterRivets(lx, ly, p.seam, 2)
		if rm > 0 {
			h = math.Max(h, rh)
			rivetMask = rm
		}
		crevice = tmtpClamp01(math.Max(crevice, rc))
	}

	return tmtpSurface{
		height:    tmtpClamp01(h),
		seamMask:  tmtpClamp01(seamMask),
		crevice:   tmtpClamp01(crevice),
		holeMask:  tmtpClamp01(holeMask),
		rivetMask: rivetMask,
		edgeMask:  tmtpClamp01(edgeHighlight * (1.0 - seamMask) * (1.0 - holeMask)),
		panelTone: subRand*2.0 - 1.0,
		brushDir:  subID & 1,
	}
}

// tmtpEvalCorrugated synthesizes sinusoidal/trapezoidal corrugated sheet metal with overlap seams and screws.
func tmtpEvalCorrugated(p tmtpParams, u, v float64) tmtpSurface {
	// Integer corrugation cycles across U; -cos places symmetric troughs at u=0/1 so border wrap is seamless.
	ribCount := p.cols * 3
	phase := u * float64(ribCount)
	wave := -math.Cos(2.0 * math.Pi * phase)
	// Soft-clip cosine into trapezoidal rib profile.
	trap := math.Tanh(1.6*wave) / math.Tanh(1.6)
	ribH := 0.56 + 0.30*trap // [0.26, 0.86]
	troughCrevice := tmtpSmoothstep(0.1, -0.85, trap) * 0.55
	crestEdge := tmtpSmoothstep(0.55, 0.95, math.Abs(trap)) * 0.45

	// Horizontal sheet overlap seams along V.
	fy := v * float64(p.rows)
	ry := tmtpMod(int(math.Floor(fy)), p.rows)
	ly := fy - math.Floor(fy)

	// Macro column sheet ID for subtle sheet-to-sheet tone variation.
	fx := u * float64(p.cols)
	cx := tmtpMod(int(math.Floor(fx)), p.cols)

	seamW := p.seam
	overlapDist := math.Min(ly, 1.0-ly)
	seamMask := 0.0
	seamCrevice := 0.0
	if seamW > 0 {
		seamMask = 1.0 - tmtpSmoothstep(seamW*0.45, seamW, overlapDist)
		seamCrevice = 1.0 - tmtpSmoothstep(seamW*0.5, seamW*3.5, overlapDist)
	}
	// Slight stepped height shift right above the overlap edge.
	stepBoost := 0.04 * (1.0 - tmtpSmoothstep(0.0, 0.12, ly))

	h := ribH + stepBoost
	h = h*(1.0-seamMask) + 0.16*seamMask
	crevice := tmtpClamp01(math.Max(troughCrevice, seamCrevice))

	// Screw heads seated on corrugation crests along the horizontal overlap strip.
	rivetMask := 0.0
	screwY := math.Max(seamW*2.2, 0.085)
	if math.Abs(ly-screwY) < 0.055 {
		// Crest occurs at phase - floor(phase) == 0.5.
		ribLocalX := phase - math.Floor(phase) - 0.5
		// Place screws on every other rib (or every rib when rivets=true).
		ribIdx := tmtpMod(int(math.Floor(phase)), ribCount)
		if p.rivets || (ribIdx%2 == 0) {
			dx := ribLocalX / 0.16
			dy := (ly - screwY) / 0.032
			d := math.Sqrt(dx*dx + dy*dy)
			if d < 1.0 {
				dome := math.Sqrt(math.Max(0, 1.0-d*d))
				sh := 0.78 + 0.20*dome
				h = math.Max(h, sh)
				rivetMask = 1.0 - tmtpSmoothstep(0.75, 1.0, d)
			}
			collar := tmtpSmoothstep(0.85, 1.05, d) * (1.0 - tmtpSmoothstep(1.05, 1.55, d))
			crevice = tmtpClamp01(math.Max(crevice, collar*0.85))
		}
	}

	tone := tmtpHash2D(cx, ry, p.seed+71)*2.0 - 1.0
	return tmtpSurface{
		height:    tmtpClamp01(h),
		seamMask:  seamMask,
		crevice:   crevice,
		rivetMask: rivetMask,
		edgeMask:  tmtpClamp01(crestEdge * (1.0 - seamMask)),
		panelTone: tone * 0.7,
		brushDir:  1, // Vertical brushed sheen along corrugation flutes.
	}
}

// tmtpEvalGrate synthesizes industrial perforated/slotted walkway grating with dark recessed holes.
func tmtpEvalGrate(p tmtpParams, u, v float64) tmtpSurface {
	// Macro frame cells.
	mfx := u * float64(p.cols)
	mfy := v * float64(p.rows)
	mcx := tmtpMod(int(math.Floor(mfx)), p.cols)
	mcy := tmtpMod(int(math.Floor(mfy)), p.rows)
	mlx := mfx - math.Floor(mfx)
	mly := mfy - math.Floor(mfy)

	frameEdge := math.Min(math.Min(mlx, 1.0-mlx), math.Min(mly, 1.0-mly))
	seamW := p.seam
	frameBarW := math.Max(seamW*2.8, 0.075)

	seamMask := 0.0
	if seamW > 0 {
		seamMask = 1.0 - tmtpSmoothstep(seamW*0.45, seamW, frameEdge)
	}
	inFrameBar := 1.0 - tmtpSmoothstep(frameBarW*0.82, frameBarW, frameEdge)

	// Fine slotted perforation lattice inside the frame.
	slotCols := p.cols * 4
	slotRows := p.rows * 4
	sfx := u * float64(slotCols)
	sfy := v * float64(slotRows)
	slx := sfx - math.Floor(sfx) - 0.5
	sly := sfy - math.Floor(sfy) - 0.5

	// Rounded rectangle SDF for each walkway slot.
	holeSDF := tmtpRoundedRectSDF(slx, sly, 0.30, 0.22, 0.08)
	holeMask := (1.0 - tmtpSmoothstep(-0.04, 0.03, holeSDF)) * (1.0 - inFrameBar) * (1.0 - seamMask)
	webBevel := tmtpSmoothstep(-0.03, 0.08, holeSDF)
	webEdge := tmtpSmoothstep(-0.01, 0.04, holeSDF) * (1.0 - tmtpSmoothstep(0.04, 0.11, holeSDF))

	h := 0.08 + 0.74*webBevel
	if inFrameBar > 0 {
		h = h*(1.0-inFrameBar) + 0.86*inFrameBar
	}
	h = h*(1.0-seamMask) + 0.14*seamMask

	crevice := tmtpClamp01(math.Max(holeMask*0.75, (1.0-tmtpSmoothstep(0.0, 0.14, math.Abs(holeSDF)))*0.65))
	if seamW > 0 {
		crevice = tmtpClamp01(math.Max(crevice, 1.0-tmtpSmoothstep(seamW*0.5, seamW*2.5, frameEdge)))
	}

	rivetMask := 0.0
	if p.rivets {
		rh, rm, rc := tmtpPerimeterRivets(mlx, mly, seamW, 2)
		if rm > 0 {
			h = math.Max(h, rh)
			rivetMask = rm
			holeMask *= 1.0 - rm
		}
		crevice = tmtpClamp01(math.Max(crevice, rc))
	}

	tone := tmtpHash2D(mcx, mcy, p.seed+83)*2.0 - 1.0
	return tmtpSurface{
		height:    tmtpClamp01(h),
		seamMask:  tmtpClamp01(math.Max(seamMask, holeMask)),
		crevice:   crevice,
		holeMask:  tmtpClamp01(holeMask),
		rivetMask: rivetMask,
		edgeMask:  tmtpClamp01(webEdge * (1.0 - holeMask) * (1.0 - seamMask)),
		panelTone: tone * 0.5,
		brushDir:  0,
	}
}

// tmtpPerimeterRivets evaluates raised dome rivets inset around a unit panel [0, 1) x [0, 1).
func tmtpPerimeterRivets(lx, ly, seam float64, perEdge int) (height, mask, crevice float64) {
	if perEdge < 2 {
		perEdge = 2
	}
	inset := math.Max(seam*1.8+0.055, 0.085)
	if inset > 0.22 {
		inset = 0.22
	}
	radius := 0.028

	minDist := 1e9
	// Check nearest rivet along the 4 borders of the panel.
	span := 1.0 - 2.0*inset
	for i := 0; i < perEdge; i++ {
		t := 0.0
		if perEdge > 1 {
			t = float64(i) / float64(perEdge-1)
		}
		pos := inset + t*span
		// Top & bottom edges
		dTop := math.Hypot(lx-pos, ly-inset)
		dBot := math.Hypot(lx-pos, ly-(1.0-inset))
		if dTop < minDist {
			minDist = dTop
		}
		if dBot < minDist {
			minDist = dBot
		}
		// Left & right edges (skip corners already tested)
		if i > 0 && i < perEdge-1 {
			dLeft := math.Hypot(lx-inset, ly-pos)
			dRight := math.Hypot(lx-(1.0-inset), ly-pos)
			if dLeft < minDist {
				minDist = dLeft
			}
			if dRight < minDist {
				minDist = dRight
			}
		}
	}

	nd := minDist / radius
	if nd < 1.0 {
		dome := math.Sqrt(math.Max(0, 1.0-nd*nd))
		height = 0.62 + 0.34*dome
		mask = 1.0 - tmtpSmoothstep(0.75, 1.0, nd)
	}
	crevice = tmtpSmoothstep(0.85, 1.08, nd) * (1.0 - tmtpSmoothstep(1.08, 1.75, nd)) * 0.85
	return height, mask, crevice
}

// tmtpShade computes PBR albedo, height, roughness, metallic, and rust mask from a surface sample.
func tmtpShade(p tmtpParams, s tmtpSurface, u, v float64) (albedo [3]float64, height, roughness, metallic, rustMask float64) {
	// Anisotropic periodic brushed metal grain.
	px, py := p.cols*2, p.rows*24
	if s.brushDir == 1 {
		px, py = p.cols*24, p.rows*2
	}
	brush := tmtpPeriodicFBM(u, v, px, py, 3, p.seed+101)*2.0 - 1.0
	fineNoise := tmtpPeriodicFBM(u, v, p.cols*8, p.rows*8, 3, p.seed+131)*2.0 - 1.0

	// Periodic micro-scratches.
	scratch := 0.0
	if p.scratches > 0 {
		scratch = tmtpPeriodicScratches(u, v, p.cols*3, p.rows*3, p.seed+163) * p.scratches
	}

	// Periodic rust oxidation creeping from crevices/seams/rivets.
	if p.rust > 0 {
		rustNoise := tmtpPeriodicFBM(u, v, p.cols*3, p.rows*3, 4, p.seed+197)
		rustDetail := tmtpPeriodicFBM(u, v, p.cols*10, p.rows*10, 2, p.seed+211)
		// Bias rust toward crevices and panel seams while still allowing patches at high -rust.
		rustField := 0.58*rustNoise + 0.18*rustDetail + 0.38*s.crevice
		threshold := 1.08 - 0.98*p.rust
		rustMask = tmtpSmoothstep(threshold-0.14, threshold+0.12, rustField)
		// Rust does not float inside empty grate/vent holes.
		rustMask *= 1.0 - s.holeMask*0.85
	}

	// Height with subtle brushed relief, scratch gouges, and rust pitting.
	height = s.height + 0.015*brush*(0.3+0.7*p.scratches) - 0.055*scratch*(1.0-s.holeMask) + 0.025*rustMask*fineNoise
	height = tmtpClamp01(height)

	// Base metallic albedo with panel variation, brushed streaks, bevel edge highlights, and scratches.
	toneMul := 1.0 + 0.11*s.panelTone + 0.07*brush*(0.25+0.75*p.scratches) + 0.03*fineNoise
	ao := 0.55 + 0.45*tmtpClamp01(s.height*1.15)
	seamDark := 1.0 - 0.72*s.seamMask
	rivetLift := 1.0 + 0.12*s.rivetMask
	edgeLift := 1.0 + 0.14*s.edgeMask*(0.4+0.6*p.scratches)

	var metalCol [3]float64
	for c := 0; c < 3; c++ {
		val := p.baseColor[c] * toneMul * ao * seamDark * rivetLift * edgeLift
		// Bright exposed metal along scratches.
		val = tmtpLerp(val, math.Min(1.0, p.baseColor[c]*1.32+0.08), scratch*0.55)
		metalCol[c] = tmtpClamp01(val)
	}

	// Mottled rust color variation (warm orange-brown to dark oxide).
	rustMottle := 0.78 + 0.42*tmtpPeriodicFBM(u, v, p.cols*6, p.rows*6, 3, p.seed+239)
	var rustCol [3]float64
	for c := 0; c < 3; c++ {
		rustCol[c] = tmtpClamp01(p.rustColor[c] * rustMottle * (0.7 + 0.3*ao))
	}

	// Blend metal and rust, then darken deep holes/vents.
	for c := 0; c < 3; c++ {
		col := tmtpLerp(metalCol[c], rustCol[c], rustMask)
		col = tmtpLerp(col, 0.05, s.holeMask*0.92)
		albedo[c] = tmtpClamp01(col)
	}

	// Roughness: smooth brushed metal vs rough seams/grime/holes/rust.
	roughness = 0.31 + 0.06*brush + 0.04*fineNoise - 0.07*s.rivetMask - 0.05*s.edgeMask + 0.12*scratch
	roughness = tmtpLerp(roughness, 0.84, s.seamMask*0.85)
	roughness = tmtpLerp(roughness, 0.88+0.08*fineNoise, rustMask)
	roughness = tmtpLerp(roughness, 0.92, s.holeMask)
	roughness = tmtpClamp01(roughness)

	// Metallic: high on clean metal/rivets/scratches, low on rust, grime seams, and holes.
	metallic = 0.91 + 0.04*s.rivetMask + 0.04*scratch - 0.03*math.Abs(fineNoise)
	metallic = tmtpLerp(metallic, 0.14, s.seamMask*0.8)
	metallic = tmtpLerp(metallic, 0.12, rustMask*0.92)
	metallic = tmtpLerp(metallic, 0.05, s.holeMask)
	metallic = tmtpClamp01(metallic)

	return albedo, height, roughness, metallic, rustMask
}

// tmtpPeriodicScratches evaluates a strictly 2D-periodic field of crisp micro-scratch segments.
func tmtpPeriodicScratches(u, v float64, gx, gy int, seed int64) float64 {
	if gx < 1 {
		gx = 1
	}
	if gy < 1 {
		gy = 1
	}
	fx := u * float64(gx)
	fy := v * float64(gy)
	ix0 := int(math.Floor(fx))
	iy0 := int(math.Floor(fy))

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix0 + dx
			cy := iy0 + dy
			wx := tmtpMod(cx, gx)
			wy := tmtpMod(cy, gy)

			// Deterministic scratch center, angle, half-length, and width in cell space.
			px := float64(cx) + 0.15 + 0.70*tmtpHash2D(wx, wy, seed+1)
			py := float64(cy) + 0.15 + 0.70*tmtpHash2D(wx, wy, seed+3)
			ang := tmtpHash2D(wx, wy, seed+7) * math.Pi
			halfLen := 0.25 + 0.45*tmtpHash2D(wx, wy, seed+13)
			dirX := math.Cos(ang)
			dirY := math.Sin(ang)

			rx := fx - px
			ry := fy - py
			proj := rx*dirX + ry*dirY
			if proj < -halfLen {
				proj = -halfLen
			} else if proj > halfLen {
				proj = halfLen
			}
			ox := rx - proj*dirX
			oy := ry - proj*dirY
			dist := math.Sqrt(ox*ox + oy*oy)

			// Taper strength toward the segment ends.
			endFade := 1.0 - math.Abs(proj)/halfLen
			w := 0.022 + 0.018*tmtpHash2D(wx, wy, seed+19)
			val := (1.0 - tmtpSmoothstep(w*0.25, w, dist)) * (0.45 + 0.55*endFade)
			if val > best {
				best = val
			}
		}
	}
	return best
}

func tmtpPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	for o := 0; o < octaves; o++ {
		sum += amp * tmtpPeriodicNoise(u, v, px, py, seed+int64(o)*97)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tmtpPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	ix0 := int(math.Floor(fx))
	iy0 := int(math.Floor(fy))
	tx := fx - float64(ix0)
	ty := fy - float64(iy0)

	// Quintic fade curve for C2 continuity.
	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tmtpMod(ix0, px)
	x1 := tmtpMod(ix0+1, px)
	y0 := tmtpMod(iy0, py)
	y1 := tmtpMod(iy0+1, py)

	n00 := tmtpHash2D(x0, y0, seed)
	n10 := tmtpHash2D(x1, y0, seed)
	n01 := tmtpHash2D(x0, y1, seed)
	n11 := tmtpHash2D(x1, y1, seed)

	nx0 := tmtpLerp(n00, n10, sx)
	nx1 := tmtpLerp(n01, n11, sx)
	return tmtpLerp(nx0, nx1, sy)
}

func tmtpRoundedRectSDF(x, y, hx, hy, r float64) float64 {
	qx := math.Abs(x) - (hx - r)
	qy := math.Abs(y) - (hy - r)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(qx, qy), 0) - r
}

func tmtpHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tmtpParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tmtpSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 1 || h <= 1 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(b.Min.X, b.Min.Y+y)
		c1 := img.NRGBAAt(b.Max.X-1, b.Min.Y+y)
		hSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	var vSum float64
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(b.Min.X+x, b.Min.Y)
		c1 := img.NRGBAAt(b.Min.X+x, b.Max.Y-1)
		vSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return hSum / float64(h), vSum / float64(w)
}

func tmtpMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmtpSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmtpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmtpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmtpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmtpToU8(v float64) uint8 {
	c := tmtpClamp01(v)
	return uint8(math.Round(c * 255.0))
}
