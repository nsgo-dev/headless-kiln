package mediatexnormal2height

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

// TexMarbleTilePattern names a procedural palace marble tile layout pattern.
type TexMarbleTilePattern string

const (
	TexMarbleTileChecker TexMarbleTilePattern = "checker"
	TexMarbleTileGrid    TexMarbleTilePattern = "grid"
	TexMarbleTileOctagon TexMarbleTilePattern = "octagon"
	TexMarbleTileHex     TexMarbleTilePattern = "hex"
	TexMarbleTileBrick   TexMarbleTilePattern = "brick"
)

// TexMarbleTileMode names the primary output channel synthesized by GenerateTexMarbleTile.
type TexMarbleTileMode string

const (
	TexMarbleTileModeAlbedo    TexMarbleTileMode = "albedo"
	TexMarbleTileModeHeight    TexMarbleTileMode = "height"
	TexMarbleTileModeRoughness TexMarbleTileMode = "roughness"
	TexMarbleTileModeMask      TexMarbleTileMode = "mask"
)

const (
	DefaultTexMarbleTileWidth      = 512
	DefaultTexMarbleTileHeight     = 512
	MinTexMarbleTileDim            = 1
	MaxTexMarbleTileDim            = 4096
	DefaultTexMarbleTilePattern    = TexMarbleTileChecker
	DefaultTexMarbleTileMode       = TexMarbleTileModeAlbedo
	DefaultTexMarbleTileCols       = 4
	DefaultTexMarbleTileRows       = 4
	MinTexMarbleTileGrid           = 1
	MaxTexMarbleTileGrid           = 64
	DefaultTexMarbleTileGrout      = 0.02
	MinTexMarbleTileGrout          = 0.005
	MaxTexMarbleTileGrout          = 0.1
	DefaultTexMarbleTileVeins      = 1.0
	MinTexMarbleTileVeins          = 0.0
	MaxTexMarbleTileVeins          = 2.0
	DefaultTexMarbleTileColor1     = "#F3EFE8"
	DefaultTexMarbleTileColor2     = "#23262C"
	DefaultTexMarbleTileVeinColor  = "#8C8984"
	DefaultTexMarbleTileGroutColor = "#6E6A63"
	DefaultTexMarbleTileSeed       = int64(1)
)

// ListTexMarbleTilePatterns returns all supported marble tile patterns in canonical order.
func ListTexMarbleTilePatterns() []string {
	return []string{
		string(TexMarbleTileChecker),
		string(TexMarbleTileGrid),
		string(TexMarbleTileOctagon),
		string(TexMarbleTileHex),
		string(TexMarbleTileBrick),
	}
}

// ParseTexMarbleTilePattern validates and normalizes a marble tile pattern name.
func ParseTexMarbleTilePattern(raw string) (TexMarbleTilePattern, error) {
	p := TexMarbleTilePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMarbleTileChecker, TexMarbleTileGrid, TexMarbleTileOctagon, TexMarbleTileHex, TexMarbleTileBrick:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex marbletile pattern %q (want %s)", raw, strings.Join(ListTexMarbleTilePatterns(), ", "))
	}
}

// ListTexMarbleTileModes returns all supported output channel modes in canonical order.
func ListTexMarbleTileModes() []string {
	return []string{
		string(TexMarbleTileModeAlbedo),
		string(TexMarbleTileModeHeight),
		string(TexMarbleTileModeRoughness),
		string(TexMarbleTileModeMask),
	}
}

// ParseTexMarbleTileMode validates and normalizes a marble tile output mode.
func ParseTexMarbleTileMode(raw string) (TexMarbleTileMode, error) {
	m := TexMarbleTileMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMarbleTileModeAlbedo, TexMarbleTileModeHeight, TexMarbleTileModeRoughness, TexMarbleTileModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex marbletile mode %q (want %s)", raw, strings.Join(ListTexMarbleTileModes(), ", "))
	}
}

// TexMarbleTileOptions configures GenerateTexMarbleTile and GenerateTexMarbleTileFiles.
// Zero-value fields use defaults; set VeinsSet to explicitly pass Veins=0.
type TexMarbleTileOptions struct {
	Width      int
	Height     int
	Pattern    TexMarbleTilePattern
	Mode       TexMarbleTileMode
	Cols       int
	Rows       int
	Grout      float64
	Veins      float64
	VeinsSet   bool
	Color1     string
	Color2     string
	VeinColor  string
	GroutColor string
	Seed       int64
}

// DefaultTexMarbleTileOptions returns TexMarbleTileOptions populated with defaults.
func DefaultTexMarbleTileOptions() TexMarbleTileOptions {
	return TexMarbleTileOptions{
		Width:      DefaultTexMarbleTileWidth,
		Height:     DefaultTexMarbleTileHeight,
		Pattern:    DefaultTexMarbleTilePattern,
		Mode:       DefaultTexMarbleTileMode,
		Cols:       DefaultTexMarbleTileCols,
		Rows:       DefaultTexMarbleTileRows,
		Grout:      DefaultTexMarbleTileGrout,
		Veins:      DefaultTexMarbleTileVeins,
		VeinsSet:   true,
		Color1:     DefaultTexMarbleTileColor1,
		Color2:     DefaultTexMarbleTileColor2,
		VeinColor:  DefaultTexMarbleTileVeinColor,
		GroutColor: DefaultTexMarbleTileGroutColor,
		Seed:       DefaultTexMarbleTileSeed,
	}
}

// TexMarbleTileOutputs specifies the primary output path and optional companion PBR map paths.
type TexMarbleTileOutputs struct {
	Primary   string
	Height    string
	Roughness string
	Mask      string
}

// TexMarbleTileMaps holds the rendered images from a single evaluation pass.
type TexMarbleTileMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexMarbleTileReport summarizes a generated procedural marble tile texture set.
type TexMarbleTileReport struct {
	Output           string  `json:"output,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutMask          string  `json:"outMask,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Mode             string  `json:"mode"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	Grout            float64 `json:"grout"`
	Veins            float64 `json:"veins"`
	Seed             int64   `json:"seed"`
	GroutFraction    float64 `json:"groutFraction"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmbtParams struct {
	width      int
	height     int
	pattern    TexMarbleTilePattern
	mode       TexMarbleTileMode
	cols       int
	rows       int
	hexRows    int
	grout      float64
	veins      float64
	color1     [3]float64
	color2     [3]float64
	veinColor  [3]float64
	groutColor [3]float64
	seed       int64
	aaWidth    float64
}

type tmbtCell struct {
	idX      int
	idY      int
	alt      bool
	localX   float64
	localY   float64
	edgeDist float64
}

type tmbtSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
	groutMask float64
}

// GenerateTexMarbleTile synthesizes a single seamless procedural marble tile map
// according to opts.Mode.
func GenerateTexMarbleTile(opts TexMarbleTileOptions) (*image.NRGBA, TexMarbleTileReport, error) {
	p, err := tmbtResolveParams(opts)
	if err != nil {
		return nil, TexMarbleTileReport{}, err
	}
	wantAlbedo := p.mode == TexMarbleTileModeAlbedo
	wantHeight := p.mode == TexMarbleTileModeHeight
	wantRoughness := p.mode == TexMarbleTileModeRoughness
	wantMask := p.mode == TexMarbleTileModeMask

	maps, report := tmbtRender(p, wantAlbedo, wantHeight, wantRoughness, wantMask)
	return maps.Primary, report, nil
}

// GenerateTexMarbleTileSet synthesizes the primary mode image plus any requested
// companion PBR maps (height, roughness, mask) in a single evaluation pass.
func GenerateTexMarbleTileSet(opts TexMarbleTileOptions, wantHeight, wantRoughness, wantMask bool) (TexMarbleTileMaps, TexMarbleTileReport, error) {
	p, err := tmbtResolveParams(opts)
	if err != nil {
		return TexMarbleTileMaps{}, TexMarbleTileReport{}, err
	}
	wantAlbedo := p.mode == TexMarbleTileModeAlbedo
	if p.mode == TexMarbleTileModeHeight {
		wantHeight = true
	}
	if p.mode == TexMarbleTileModeRoughness {
		wantRoughness = true
	}
	if p.mode == TexMarbleTileModeMask {
		wantMask = true
	}
	maps, report := tmbtRender(p, wantAlbedo, wantHeight, wantRoughness, wantMask)
	return maps, report, nil
}

// GenerateTexMarbleTileFiles generates a seamless marble tile texture and writes
// the primary PNG plus any requested companion PBR maps atomically.
func GenerateTexMarbleTileFiles(out TexMarbleTileOutputs, opts TexMarbleTileOptions) (TexMarbleTileReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexMarbleTileReport{}, fmt.Errorf("media: primary output path is required")
	}
	wantHeight := strings.TrimSpace(out.Height) != ""
	wantRoughness := strings.TrimSpace(out.Roughness) != ""
	wantMask := strings.TrimSpace(out.Mask) != ""

	maps, report, err := GenerateTexMarbleTileSet(opts, wantHeight, wantRoughness, wantMask)
	if err != nil {
		return TexMarbleTileReport{}, err
	}

	if err := tmbtWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexMarbleTileReport{}, err
	}
	report.Output = out.Primary

	if wantHeight {
		if err := tmbtWritePNGFile(out.Height, maps.Height); err != nil {
			return TexMarbleTileReport{}, err
		}
		report.OutHeight = out.Height
	}
	if wantRoughness {
		if err := tmbtWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexMarbleTileReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if wantMask {
		if err := tmbtWritePNGFile(out.Mask, maps.Mask); err != nil {
			return TexMarbleTileReport{}, err
		}
		report.OutMask = out.Mask
	}
	return report, nil
}

func tmbtWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tmbtResolveParams(opts TexMarbleTileOptions) (tmbtParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexMarbleTileWidth
	}
	if w < MinTexMarbleTileDim || w > MaxTexMarbleTileDim {
		return tmbtParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMarbleTileDim, MaxTexMarbleTileDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMarbleTileHeight
	}
	if h < MinTexMarbleTileDim || h > MaxTexMarbleTileDim {
		return tmbtParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMarbleTileDim, MaxTexMarbleTileDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexMarbleTilePattern
	}
	pattern, err := ParseTexMarbleTilePattern(string(pattern))
	if err != nil {
		return tmbtParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMarbleTileMode
	}
	mode, err = ParseTexMarbleTileMode(string(mode))
	if err != nil {
		return tmbtParams{}, fmt.Errorf("media: %w", err)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexMarbleTileCols
	}
	if cols < MinTexMarbleTileGrid || cols > MaxTexMarbleTileGrid {
		return tmbtParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexMarbleTileGrid, MaxTexMarbleTileGrid, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexMarbleTileRows
	}
	if rows < MinTexMarbleTileGrid || rows > MaxTexMarbleTileGrid {
		return tmbtParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexMarbleTileGrid, MaxTexMarbleTileGrid, rows)
	}

	grout := opts.Grout
	if grout == 0 {
		grout = DefaultTexMarbleTileGrout
	}
	if math.IsNaN(grout) || math.IsInf(grout, 0) || grout < MinTexMarbleTileGrout || grout > MaxTexMarbleTileGrout {
		return tmbtParams{}, fmt.Errorf("media: grout must be between %g and %g, got %v", MinTexMarbleTileGrout, MaxTexMarbleTileGrout, grout)
	}

	veins := opts.Veins
	if !opts.VeinsSet && veins == 0 {
		veins = DefaultTexMarbleTileVeins
	}
	if math.IsNaN(veins) || math.IsInf(veins, 0) || veins < MinTexMarbleTileVeins || veins > MaxTexMarbleTileVeins {
		return tmbtParams{}, fmt.Errorf("media: veins must be between %g and %g, got %v", MinTexMarbleTileVeins, MaxTexMarbleTileVeins, veins)
	}

	c1Str := strings.TrimSpace(opts.Color1)
	if c1Str == "" {
		c1Str = DefaultTexMarbleTileColor1
	}
	color1, err := tmbtParseHexRGB(c1Str)
	if err != nil {
		return tmbtParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Str := strings.TrimSpace(opts.Color2)
	if c2Str == "" {
		c2Str = DefaultTexMarbleTileColor2
	}
	color2, err := tmbtParseHexRGB(c2Str)
	if err != nil {
		return tmbtParams{}, diag.Usagef("-color2: %v", err)
	}

	vcStr := strings.TrimSpace(opts.VeinColor)
	if vcStr == "" {
		vcStr = DefaultTexMarbleTileVeinColor
	}
	veinColor, err := tmbtParseHexRGB(vcStr)
	if err != nil {
		return tmbtParams{}, diag.Usagef("-vein-color: %v", err)
	}

	gcStr := strings.TrimSpace(opts.GroutColor)
	if gcStr == "" {
		gcStr = DefaultTexMarbleTileGroutColor
	}
	groutColor, err := tmbtParseHexRGB(gcStr)
	if err != nil {
		return tmbtParams{}, diag.Usagef("-grout-color: %v", err)
	}

	// Hex tiling requires an even number of staggered rows for strict vertical periodicity.
	hexRows := rows
	if hexRows%2 != 0 {
		hexRows++
	}
	if hexRows < 2 {
		hexRows = 2
	}

	// Anti-aliasing width in normalized cell edgeDist units (about 0.75 pixel).
	pxCellX := float64(cols) / float64(w)
	pxCellY := float64(rows) / float64(h)
	aaWidth := math.Max(pxCellX, pxCellY) * 0.75
	if aaWidth > grout*0.45 {
		aaWidth = grout * 0.45
	}

	return tmbtParams{
		width:      w,
		height:     h,
		pattern:    pattern,
		mode:       mode,
		cols:       cols,
		rows:       rows,
		hexRows:    hexRows,
		grout:      grout,
		veins:      veins,
		color1:     color1,
		color2:     color2,
		veinColor:  veinColor,
		groutColor: groutColor,
		seed:       opts.Seed,
		aaWidth:    aaWidth,
	}, nil
}

func tmbtRender(p tmbtParams, wantAlbedo, wantHeight, wantRoughness, wantMask bool) (TexMarbleTileMaps, TexMarbleTileReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexMarbleTileMaps
	if wantAlbedo {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantHeight {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantRoughness {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantMask {
		maps.Mask = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	groutSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tmbtEval(p, u, v)
			groutSum += s.groutMask

			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tmbtQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tmbtQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tmbtQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tmbtQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tmbtQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
			if maps.Mask != nil {
				g := tmbtQuantizeU8(s.mask)
				o := y*maps.Mask.Stride + x*4
				maps.Mask.Pix[o+0] = g
				maps.Mask.Pix[o+1] = g
				maps.Mask.Pix[o+2] = g
				maps.Mask.Pix[o+3] = 255
			}
		}
	}

	switch p.mode {
	case TexMarbleTileModeHeight:
		maps.Primary = maps.Height
	case TexMarbleTileModeRoughness:
		maps.Primary = maps.Roughness
	case TexMarbleTileModeMask:
		maps.Primary = maps.Mask
	default:
		maps.Primary = maps.Albedo
	}

	totalPx := float64(p.width * p.height)
	meanLuma := tmbtMeanLuma(maps.Primary)
	hSeam, vSeam := tmbtSeamMAE(maps.Primary)

	report := TexMarbleTileReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Mode:             string(p.mode),
		Cols:             p.cols,
		Rows:             p.rows,
		Grout:            p.grout,
		Veins:            p.veins,
		Seed:             p.seed,
		GroutFraction:    tmbtRound6(groutSum / totalPx),
		MeanLuminance:    tmbtRound6(meanLuma),
		SeamlessEdgeDiff: tmbtRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tmbtEval(p tmbtParams, u, v float64) tmbtSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	var cell tmbtCell
	switch p.pattern {
	case TexMarbleTileGrid:
		cell = tmbtEvalGrid(p, u, v)
	case TexMarbleTileOctagon:
		cell = tmbtEvalOctagon(p, u, v)
	case TexMarbleTileHex:
		cell = tmbtEvalHex(p, u, v)
	case TexMarbleTileBrick:
		cell = tmbtEvalBrick(p, u, v)
	default: // TexMarbleTileChecker
		cell = tmbtEvalChecker(p, u, v)
	}

	groutHalf := p.grout * 0.5
	tileMask := tmbtSmoothstep(groutHalf-p.aaWidth, groutHalf+p.aaWidth, cell.edgeDist)
	groutMask := 1.0 - tileMask

	bevelWidth := math.Max(p.grout*0.9, 0.018)
	bevel := 1.0
	innerDist := cell.edgeDist - groutHalf
	if innerDist <= 0 {
		bevel = 0
	} else {
		bevel = tmbtSmoothstep(0.0, bevelWidth, innerDist)
	}

	// Strictly periodic fine sandy grout grain so grout seams wrap seamlessly.
	groutFreqX := tmbtClampInt(p.cols*12, 16, 128)
	groutFreqY := tmbtClampInt(p.rows*12, 16, 128)
	groutGrain := tmbtPeriodicFBM(u, v, groutFreqX, groutFreqY, 2, p.seed+4093)

	// Per-tile deterministic salt, vein rotation, offset, scale, and tonal variation.
	tileSalt := p.seed
	if cell.alt {
		tileSalt += 104729
	}
	angleRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+101)
	offXRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+211)
	offYRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+307)
	scaleRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+401)
	toneRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+509) - 0.5
	warmRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+613) - 0.5
	heightRand := tmbtHash2F(cell.idX, cell.idY, tileSalt+709) - 0.5

	// Travertine/brick tiles keep sedimentary veins mostly horizontal with gentle tilt.
	angle := angleRand * 2.0 * math.Pi
	if p.pattern == TexMarbleTileBrick {
		angle = (angleRand - 0.5) * 0.35
	}
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)
	veinScale := 0.85 + 0.35*scaleRand
	rx := (cell.localX*cosA - cell.localY*sinA) * veinScale
	ry := (cell.localX*sinA + cell.localY*cosA) * veinScale
	offX := (offXRand - 0.5) * 80.0
	offY := (offYRand - 0.5) * 80.0

	veinStrength := 0.0
	cloudShift := 0.0
	microPit := 0.0

	if p.veins > 0 {
		// Two-stage domain-warped FBM for organic branching marble veins.
		wx := tmbtFBM(rx*2.2+offX, ry*2.2+offY, 4, tileSalt+1009)
		wy := tmbtFBM(rx*2.2+offX+17.3, ry*2.2+offY-9.1, 4, tileSalt+1201)
		qx := rx + 0.65*wx
		qy := ry + 0.65*wy
		w2 := tmbtFBM(qx*3.6+offX-5.7, qy*3.6+offY+13.4, 4, tileSalt+1409)

		var primaryVein, fineVein float64
		if p.pattern == TexMarbleTileBrick {
			// Soft bedded travertine mineral strata.
			phase1 := ry*4.2 + 1.35*wx + 0.75*w2
			v1 := 1.0 - math.Abs(math.Sin(phase1*math.Pi))
			primaryVein = math.Pow(tmbtClamp01(v1), 4.0)

			phase2 := qy*7.8 + 0.5*qx + 1.1*w2
			v2 := 1.0 - math.Abs(math.Sin(phase2*math.Pi))
			fineVein = math.Pow(tmbtClamp01(v2), 7.5)
		} else {
			// Classic palace Carrara / Nero Marquina branching veins.
			phase1 := (rx*2.5 + 0.35*ry) + 2.3*wx + 1.25*w2
			v1 := 1.0 - math.Abs(math.Sin(phase1*math.Pi))
			primaryVein = math.Pow(tmbtClamp01(v1), 5.8)

			phase2 := (qx*5.2 - qy*1.8) + 1.65*w2
			v2 := 1.0 - math.Abs(math.Sin(phase2*math.Pi))
			fineVein = math.Pow(tmbtClamp01(v2), 9.5)
		}

		veinStrength = tmbtClamp01((0.72*primaryVein + 0.42*fineVein) * p.veins)

		// Subtle mineral clouding / breccia mottling.
		cloud := tmbtFBM(qx*1.9+offX+31.0, qy*1.9+offY-23.0, 3, tileSalt+1607)
		cloudShift = cloud * 0.08 * math.Min(p.veins, 1.5)
	}

	// Subtle micro-pitting on tile faces (stronger on travertine brick).
	pitNoise := tmbtFBM(rx*14.0+offX+7.1, ry*14.0+offY-11.3, 2, tileSalt+1907)
	if pitNoise > 0.35 {
		pitScale := 0.25
		if p.pattern == TexMarbleTileBrick {
			pitScale = 0.65
		}
		microPit = tmbtClamp01((pitNoise-0.35)/0.65) * pitScale
	}

	// Base slab color selection.
	baseRGB := p.color1
	if cell.alt {
		baseRGB = p.color2
	} else if p.pattern == TexMarbleTileHex {
		// Luxury hex mosaic: subtle per-tile tonal variation with occasional soft blend toward color2.
		blend := tmbtClamp01(tmbtHash2F(cell.idX, cell.idY, tileSalt+821)*0.22 - 0.04)
		baseRGB = [3]float64{
			tmbtLerp(p.color1[0], p.color2[0], blend),
			tmbtLerp(p.color1[1], p.color2[1], blend),
			tmbtLerp(p.color1[2], p.color2[2], blend),
		}
	}

	// Apply per-tile tonal variation, mineral clouding, and bevel edge darkening.
	valShift := toneRand*0.07 + cloudShift
	warmShift := warmRand * 0.03
	bevelAO := -0.065 * (1.0 - bevel)

	shadedBase := [3]float64{
		tmbtClamp01(baseRGB[0]*(1.0+valShift) + warmShift*0.5 + bevelAO),
		tmbtClamp01(baseRGB[1]*(1.0+valShift) + bevelAO),
		tmbtClamp01(baseRGB[2]*(1.0+valShift) - warmShift*0.4 + bevelAO),
	}

	tileRGB := [3]float64{
		tmbtClamp01(tmbtLerp(shadedBase[0], p.veinColor[0], veinStrength)),
		tmbtClamp01(tmbtLerp(shadedBase[1], p.veinColor[1], veinStrength)),
		tmbtClamp01(tmbtLerp(shadedBase[2], p.veinColor[2], veinStrength)),
	}

	groutRGB := [3]float64{
		tmbtClamp01(p.groutColor[0] + groutGrain*0.045),
		tmbtClamp01(p.groutColor[1] + groutGrain*0.045),
		tmbtClamp01(p.groutColor[2] + groutGrain*0.045),
	}

	albedo := [3]float64{
		tmbtLerp(groutRGB[0], tileRGB[0], tileMask),
		tmbtLerp(groutRGB[1], tileRGB[1], tileMask),
		tmbtLerp(groutRGB[2], tileRGB[2], tileMask),
	}

	// Heightmap: flat polished beveled marble faces, crisp recessed grout, subtle micro-pitting.
	groutH := tmbtClamp01(0.12 + 0.04*groutGrain)
	tileH := tmbtClamp01(0.66 + 0.28*bevel + heightRand*0.025 - 0.025*veinStrength - 0.04*microPit)
	heightVal := tmbtClamp01(tmbtLerp(groutH, tileH, tileMask))

	// Roughness: mirror-polished marble faces (~0.08), slightly rougher mineral veins, rough matte grout (~0.84).
	tileR := tmbtClamp01(0.08 + 0.16*veinStrength + 0.07*(1.0-bevel) + 0.08*microPit)
	groutR := tmbtClamp01(0.84 + 0.08*groutGrain)
	roughnessVal := tmbtClamp01(tmbtLerp(groutR, tileR, tileMask))

	return tmbtSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughnessVal,
		mask:      tileMask,
		groutMask: groutMask,
	}
}

func tmbtEvalChecker(p tmbtParams, u, v float64) tmbtCell {
	fx := u*float64(p.cols) + 0.5
	fy := v*float64(p.rows) + 0.5
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := tmbtMod(colRaw, p.cols)
	row := tmbtMod(rowRaw, p.rows)
	lx := fx - float64(colRaw)
	ly := fy - float64(rowRaw)
	alt := (col+row)%2 != 0
	return tmbtRectCell(p.cols, p.rows, col, row, lx, ly, alt)
}

func tmbtEvalGrid(p tmbtParams, u, v float64) tmbtCell {
	fx := u*float64(p.cols) + 0.5
	fy := v*float64(p.rows) + 0.5
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := tmbtMod(colRaw, p.cols)
	row := tmbtMod(rowRaw, p.rows)
	lx := fx - float64(colRaw)
	ly := fy - float64(rowRaw)
	return tmbtRectCell(p.cols, p.rows, col, row, lx, ly, false)
}

func tmbtEvalBrick(p tmbtParams, u, v float64) tmbtCell {
	fy := v*float64(p.rows) + 0.5
	rowRaw := int(math.Floor(fy))
	row := tmbtMod(rowRaw, p.rows)
	ly := fy - float64(rowRaw)

	rowOffset := 0.5 * float64(row%2)
	fx := u*float64(p.cols) + rowOffset + 0.25
	colRaw := int(math.Floor(fx))
	col := tmbtMod(colRaw, p.cols)
	lx := fx - float64(colRaw)
	return tmbtRectCell(p.cols, p.rows, col, row, lx, ly, false)
}

func tmbtRectCell(cols, rows, col, row int, lx, ly float64, alt bool) tmbtCell {
	bw := 1.0 / float64(cols)
	bh := 1.0 / float64(rows)
	cellScale := math.Min(bw, bh)

	distX := math.Min(lx, 1.0-lx) * bw / cellScale
	distY := math.Min(ly, 1.0-ly) * bh / cellScale
	edgeDist := math.Min(distX, distY)

	return tmbtCell{
		idX:      col,
		idY:      row,
		alt:      alt,
		localX:   lx - 0.5,
		localY:   ly - 0.5,
		edgeDist: edgeDist,
	}
}

// tmbtEvalOctagon evaluates classic Victorian/temple octagonal tiles with contrasting
// diamond cabochon insets at every grid vertex.
func tmbtEvalOctagon(p tmbtParams, u, v float64) tmbtCell {
	const invSqrt2 = 0.7071067811865476
	// Regular octagon corner chamfer half-diagonal: 1 / (2 + sqrt(2)).
	const diamondHalfDiag = 0.2928932188134525
	const chamferLimit = 1.0 - diamondHalfDiag

	fx := u*float64(p.cols) + 0.5
	fy := v*float64(p.rows) + 0.5
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := tmbtMod(colRaw, p.cols)
	row := tmbtMod(rowRaw, p.rows)

	cx := (fx - float64(colRaw)) - 0.5
	cy := (fy - float64(rowRaw)) - 0.5
	absX := math.Abs(cx)
	absY := math.Abs(cy)
	manhattan := absX + absY

	if manhattan <= chamferLimit {
		dOrtho := 0.5 - math.Max(absX, absY)
		dDiag := (chamferLimit - manhattan) * invSqrt2
		return tmbtCell{
			idX:      col,
			idY:      row,
			alt:      false,
			localX:   cx,
			localY:   cy,
			edgeDist: math.Min(dOrtho, dDiag),
		}
	}

	// Inside the contrasting diamond cabochon shared across 4 surrounding cells.
	sx := 0
	offX := -0.5
	if cx >= 0 {
		sx = 1
		offX = 0.5
	}
	sy := 0
	offY := -0.5
	if cy >= 0 {
		sy = 1
		offY = 0.5
	}
	vx := tmbtMod(colRaw+sx, p.cols)
	vy := tmbtMod(rowRaw+sy, p.rows)
	edgeDist := (manhattan - chamferLimit) * invSqrt2

	return tmbtCell{
		idX:      vx,
		idY:      vy,
		alt:      true,
		localX:   cx - offX,
		localY:   cy - offY,
		edgeDist: edgeDist,
	}
}

// tmbtEvalHex evaluates a strictly 2D-periodic regular hexagonal lattice on [0, 1)^2.
func tmbtEvalHex(p tmbtParams, u, v float64) tmbtCell {
	const sqrt3Half = 0.8660254037844386

	nx := p.cols
	ny := p.hexRows
	periodX := float64(nx)
	periodY := float64(ny) * sqrt3Half

	x := u * periodX
	y := v * periodY

	baseRow := int(math.Floor(y / sqrt3Half))
	baseCol := int(math.Floor(x))

	bestD2 := math.Inf(1)
	secondD2 := math.Inf(1)
	var bestDX, bestDY float64
	var secondDX, secondDY float64
	var bestI, bestJ int

	for dj := -2; dj <= 2; dj++ {
		jRaw := baseRow + dj
		jWrap := tmbtMod(jRaw, ny)
		rowOff := 0.5 * float64(jWrap&1)
		cy := float64(jWrap) * sqrt3Half
		dy := tmbtWrapDelta(y-cy, periodY)

		for di := -2; di <= 2; di++ {
			iWrap := tmbtMod(baseCol+di, nx)
			cx := float64(iWrap) + rowOff
			dx := tmbtWrapDelta(x-cx, periodX)
			d2 := dx*dx + dy*dy

			if d2 < bestD2 {
				secondD2 = bestD2
				secondDX = bestDX
				secondDY = bestDY
				bestD2 = d2
				bestDX = dx
				bestDY = dy
				bestI = iWrap
				bestJ = jWrap
			} else if d2 < secondD2 {
				secondD2 = d2
				secondDX = dx
				secondDY = dy
			}
		}
	}

	// Exact Euclidean distance to the Voronoi bisector (hex edge).
	sepX := bestDX - secondDX
	sepY := bestDY - secondDY
	sepLen := math.Hypot(sepX, sepY)
	edgeDist := 0.0
	if sepLen > 1e-12 {
		edgeDist = (secondD2 - bestD2) / (2.0 * sepLen)
	}

	return tmbtCell{
		idX:      bestI,
		idY:      bestJ,
		alt:      false,
		localX:   bestDX,
		localY:   bestDY,
		edgeDist: edgeDist,
	}
}

func tmbtWrapDelta(d, period float64) float64 {
	half := 0.5 * period
	for d > half {
		d -= period
	}
	for d < -half {
		d += period
	}
	return d
}

// tmbtFBM evaluates smooth 2D value-noise FBM in [-1, 1] for local tile coordinates.
func tmbtFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := range octaves {
		sum += amp * (2.0*tmbtValueNoise(x*freq, y*freq, seed+int64(i)*7919) - 1.0)
		norm += amp
		amp *= 0.5
		freq *= 2.02
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tmbtValueNoise(x, y float64, seed int64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	n00 := tmbtHash2F(x0, y0, seed)
	n10 := tmbtHash2F(x0+1, y0, seed)
	n01 := tmbtHash2F(x0, y0+1, seed)
	n11 := tmbtHash2F(x0+1, y0+1, seed)

	nx0 := tmbtLerp(n00, n10, ux)
	nx1 := tmbtLerp(n01, n11, ux)
	return tmbtLerp(nx0, nx1, uy)
}

// tmbtPeriodicFBM evaluates strictly periodic 2D value-noise FBM on [0, 1)^2 in [-1, 1].
func tmbtPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	for i := range octaves {
		sum += amp * (2.0*tmbtPeriodicNoise(u, v, fx, fy, seed+int64(i)*65537) - 1.0)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tmbtPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tmbtMod(x0, periodX)
	ix1 := tmbtMod(x0+1, periodX)
	iy0 := tmbtMod(y0, periodY)
	iy1 := tmbtMod(y0+1, periodY)

	n00 := tmbtHash2F(ix0, iy0, seed)
	n10 := tmbtHash2F(ix1, iy0, seed)
	n01 := tmbtHash2F(ix0, iy1, seed)
	n11 := tmbtHash2F(ix1, iy1, seed)

	nx0 := tmbtLerp(n00, n10, ux)
	nx1 := tmbtLerp(n01, n11, ux)
	return tmbtLerp(nx0, nx1, uy)
}

func tmbtHash2F(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmbtParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex RGB color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex RGB color %q: %w", raw, err)
	}
	return [3]float64{
		float64((v>>16)&0xFF) / 255.0,
		float64((v>>8)&0xFF) / 255.0,
		float64(v&0xFF) / 255.0,
	}, nil
}

func tmbtMeanLuma(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			o := row + x*4
			r := float64(img.Pix[o+0])
			g := float64(img.Pix[o+1])
			bl := float64(img.Pix[o+2])
			sum += (0.2126*r + 0.7152*g + 0.0722*bl) / 255.0
		}
	}
	return sum / float64(w*h)
}

func tmbtSeamMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	return hSum / (float64(h) * 3.0 * 255.0), vSum / (float64(w) * 3.0 * 255.0)
}

func tmbtSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tmbtClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tmbtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmbtClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmbtClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmbtMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmbtQuantizeU8(v float64) uint8 {
	v = tmbtClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmbtRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
