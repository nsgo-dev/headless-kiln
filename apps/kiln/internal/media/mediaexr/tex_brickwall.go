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

// TexBrickWallBond names a seamless masonry bond pattern.
type TexBrickWallBond string

const (
	TexBrickWallRunning     TexBrickWallBond = "running"
	TexBrickWallFlemish     TexBrickWallBond = "flemish"
	TexBrickWallStack       TexBrickWallBond = "stack"
	TexBrickWallHerringbone TexBrickWallBond = "herringbone"
	TexBrickWallBasketweave TexBrickWallBond = "basketweave"
	TexBrickWallAshlar      TexBrickWallBond = "ashlar"
)

// TexBrickWallMode names a primary PBR output channel mode.
type TexBrickWallMode string

const (
	TexBrickWallAlbedo    TexBrickWallMode = "albedo"
	TexBrickWallHeight    TexBrickWallMode = "height"
	TexBrickWallRoughness TexBrickWallMode = "roughness"
	TexBrickWallMask      TexBrickWallMode = "mask"
)

const (
	DefaultTexBrickWallWidth       = 512
	DefaultTexBrickWallHeight      = 512
	MinTexBrickWallDim             = 1
	MaxTexBrickWallDim             = 4096
	DefaultTexBrickWallBond        = TexBrickWallRunning
	DefaultTexBrickWallMode        = TexBrickWallAlbedo
	DefaultTexBrickWallRows        = 8
	MinTexBrickWallRows            = 1
	MaxTexBrickWallRows            = 128
	DefaultTexBrickWallCols        = 4
	MinTexBrickWallCols            = 1
	MaxTexBrickWallCols            = 128
	DefaultTexBrickWallOffset      = 0.5
	MinTexBrickWallOffset          = 0.0
	MaxTexBrickWallOffset          = 1.0
	DefaultTexBrickWallMortar      = 0.04
	MinTexBrickWallMortar          = 0.0
	MaxTexBrickWallMortar          = 0.3
	DefaultTexBrickWallBevel       = 0.03
	MinTexBrickWallBevel           = 0.0
	MaxTexBrickWallBevel           = 0.2
	DefaultTexBrickWallColor1      = "#a84a32"
	DefaultTexBrickWallColor2      = "#6d2e1f"
	DefaultTexBrickWallMortarColor = "#b8b2a6"
	DefaultTexBrickWallWear        = 0.25
	MinTexBrickWallWear            = 0.0
	MaxTexBrickWallWear            = 1.0
	DefaultTexBrickWallSeed        = int64(1)
)

// ListTexBrickWallBonds returns all supported masonry bond patterns in canonical order.
func ListTexBrickWallBonds() []string {
	return []string{
		string(TexBrickWallRunning),
		string(TexBrickWallFlemish),
		string(TexBrickWallStack),
		string(TexBrickWallHerringbone),
		string(TexBrickWallBasketweave),
		string(TexBrickWallAshlar),
	}
}

// ParseTexBrickWallBond validates and normalizes a masonry bond pattern name.
func ParseTexBrickWallBond(raw string) (TexBrickWallBond, error) {
	b := TexBrickWallBond(strings.ToLower(strings.TrimSpace(raw)))
	switch b {
	case TexBrickWallRunning, TexBrickWallFlemish, TexBrickWallStack,
		TexBrickWallHerringbone, TexBrickWallBasketweave, TexBrickWallAshlar:
		return b, nil
	default:
		return "", fmt.Errorf("unknown gen tex brickwall bond %q (want %s)", raw, strings.Join(ListTexBrickWallBonds(), ", "))
	}
}

// ListTexBrickWallModes returns all supported PBR output modes in canonical order.
func ListTexBrickWallModes() []string {
	return []string{
		string(TexBrickWallAlbedo),
		string(TexBrickWallHeight),
		string(TexBrickWallRoughness),
		string(TexBrickWallMask),
	}
}

// ParseTexBrickWallMode validates and normalizes a PBR output mode name.
func ParseTexBrickWallMode(raw string) (TexBrickWallMode, error) {
	m := TexBrickWallMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexBrickWallAlbedo, TexBrickWallHeight, TexBrickWallRoughness, TexBrickWallMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex brickwall mode %q (want %s)", raw, strings.Join(ListTexBrickWallModes(), ", "))
	}
}

// TexBrickWallOptions configures GenerateTexBrickWall and GenerateTexBrickWallFiles.
type TexBrickWallOptions struct {
	Width        int
	Height       int
	Bond         TexBrickWallBond
	Mode         TexBrickWallMode
	Rows         int
	Cols         int
	Offset       float64
	Mortar       float64
	Bevel        float64
	Color1       string
	Color2       string
	MortarColor  string
	Wear         float64
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexBrickWallOptions returns TexBrickWallOptions populated with defaults.
func DefaultTexBrickWallOptions() TexBrickWallOptions {
	return TexBrickWallOptions{
		Width:       DefaultTexBrickWallWidth,
		Height:      DefaultTexBrickWallHeight,
		Bond:        DefaultTexBrickWallBond,
		Mode:        DefaultTexBrickWallMode,
		Rows:        DefaultTexBrickWallRows,
		Cols:        DefaultTexBrickWallCols,
		Offset:      DefaultTexBrickWallOffset,
		Mortar:      DefaultTexBrickWallMortar,
		Bevel:       DefaultTexBrickWallBevel,
		Color1:      DefaultTexBrickWallColor1,
		Color2:      DefaultTexBrickWallColor2,
		MortarColor: DefaultTexBrickWallMortarColor,
		Wear:        DefaultTexBrickWallWear,
		Seed:        DefaultTexBrickWallSeed,
	}
}

// TexBrickWallMaps holds the synthesized PBR map images for a brick wall.
type TexBrickWallMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexBrickWallReport summarizes a generated procedural brick wall texture.
type TexBrickWallReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Bond           string  `json:"bond"`
	Mode           string  `json:"mode"`
	Rows           int     `json:"rows"`
	Cols           int     `json:"cols"`
	Offset         float64 `json:"offset"`
	Mortar         float64 `json:"mortar"`
	Bevel          float64 `json:"bevel"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MortarFraction float64 `json:"mortarFraction"`
	MeanLuma       float64 `json:"meanLuma"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
	SeamMAE        float64 `json:"seamMAE"`
}

type tbkwAshlarCourse struct {
	y0     float64
	y1     float64
	phase  float64
	xStops []float64 // cumulative widths in [0, 1], length = numBlocks + 1
}

type tbkwParams struct {
	width       int
	height      int
	bond        TexBrickWallBond
	mode        TexBrickWallMode
	rows        int
	cols        int
	offset      float64
	mortar      float64
	bevel       float64
	color1      [3]float64
	color2      [3]float64
	mortarColor [3]float64
	wear        float64
	seed        int64
	ashlar      []tbkwAshlarCourse
}

type tbkwCell struct {
	idA       int
	idB       int
	localU    float64 // [0, 1) within brick
	localV    float64 // [0, 1) within brick
	edgeDist  float64 // isotropic distance to nearest mortar joint (in course-height units)
	edgeDistX float64 // signed-like directional hint: +1 near left/top, -1 near right/bottom
	edgeDistY float64
}

type tbkwSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexBrickWall synthesizes a strictly 2D-periodic procedural masonry texture
// for the configured bond pattern and primary mode.
func GenerateTexBrickWall(opts TexBrickWallOptions) (*image.NRGBA, TexBrickWallReport, error) {
	maps, report, err := tbkwGenerateMaps(opts, false, false, false)
	if err != nil {
		return nil, TexBrickWallReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexBrickWallSet synthesizes all four PBR channels (albedo, height, roughness, mask)
// in a single deterministic pass.
func GenerateTexBrickWallSet(opts TexBrickWallOptions) (TexBrickWallMaps, TexBrickWallReport, error) {
	return tbkwGenerateMaps(opts, true, true, true)
}

// GenerateTexBrickWallFiles synthesizes the primary mode texture to outPath and optionally
// writes companion height, roughness, and mask PNGs when configured in opts.
func GenerateTexBrickWallFiles(outPath string, opts TexBrickWallOptions) (TexBrickWallReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexBrickWallReport{}, fmt.Errorf("media: output path is required")
	}
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantRough := strings.TrimSpace(opts.OutRoughness) != ""
	wantMask := strings.TrimSpace(opts.OutMask) != ""

	maps, report, err := tbkwGenerateMaps(opts, wantHeight, wantRough, wantMask)
	if err != nil {
		return TexBrickWallReport{}, err
	}

	if err := tbkwWriteFile(outPath, maps.Primary); err != nil {
		return TexBrickWallReport{}, err
	}
	report.Output = outPath

	if wantHeight {
		if err := tbkwWriteFile(opts.OutHeight, maps.Height); err != nil {
			return TexBrickWallReport{}, err
		}
		report.OutHeight = opts.OutHeight
	}
	if wantRough {
		if err := tbkwWriteFile(opts.OutRoughness, maps.Roughness); err != nil {
			return TexBrickWallReport{}, err
		}
		report.OutRoughness = opts.OutRoughness
	}
	if wantMask {
		if err := tbkwWriteFile(opts.OutMask, maps.Mask); err != nil {
			return TexBrickWallReport{}, err
		}
		report.OutMask = opts.OutMask
	}
	return report, nil
}

func tbkwWriteFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(outPath, img)
}

func tbkwValidateParams(opts TexBrickWallOptions) (tbkwParams, error) {
	bond := opts.Bond
	if strings.TrimSpace(string(bond)) == "" {
		bond = DefaultTexBrickWallBond
	}
	bond, err := ParseTexBrickWallBond(string(bond))
	if err != nil {
		return tbkwParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexBrickWallMode
	}
	mode, err = ParseTexBrickWallMode(string(mode))
	if err != nil {
		return tbkwParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w < MinTexBrickWallDim || w > MaxTexBrickWallDim {
		return tbkwParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexBrickWallDim, MaxTexBrickWallDim, w)
	}
	h := opts.Height
	if h < MinTexBrickWallDim || h > MaxTexBrickWallDim {
		return tbkwParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexBrickWallDim, MaxTexBrickWallDim, h)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexBrickWallRows
	}
	if rows < MinTexBrickWallRows || rows > MaxTexBrickWallRows {
		return tbkwParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexBrickWallRows, MaxTexBrickWallRows, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexBrickWallCols
	}
	if cols < MinTexBrickWallCols || cols > MaxTexBrickWallCols {
		return tbkwParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexBrickWallCols, MaxTexBrickWallCols, cols)
	}

	offset := opts.Offset
	if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < MinTexBrickWallOffset || offset > MaxTexBrickWallOffset {
		return tbkwParams{}, fmt.Errorf("media: offset must be between %g and %g, got %v", MinTexBrickWallOffset, MaxTexBrickWallOffset, offset)
	}

	mortar := opts.Mortar
	if math.IsNaN(mortar) || math.IsInf(mortar, 0) || mortar < MinTexBrickWallMortar || mortar > MaxTexBrickWallMortar {
		return tbkwParams{}, fmt.Errorf("media: mortar must be between %g and %g, got %v", MinTexBrickWallMortar, MaxTexBrickWallMortar, mortar)
	}

	bevel := opts.Bevel
	if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < MinTexBrickWallBevel || bevel > MaxTexBrickWallBevel {
		return tbkwParams{}, fmt.Errorf("media: bevel must be between %g and %g, got %v", MinTexBrickWallBevel, MaxTexBrickWallBevel, bevel)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexBrickWallWear || wear > MaxTexBrickWallWear {
		return tbkwParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexBrickWallWear, MaxTexBrickWallWear, wear)
	}

	col1Str := strings.TrimSpace(opts.Color1)
	if col1Str == "" {
		col1Str = DefaultTexBrickWallColor1
	}
	col1, err := tbkwParseHexRGB(col1Str)
	if err != nil {
		return tbkwParams{}, diag.Usagef("-color1: %v", err)
	}

	col2Str := strings.TrimSpace(opts.Color2)
	if col2Str == "" {
		col2Str = DefaultTexBrickWallColor2
	}
	col2, err := tbkwParseHexRGB(col2Str)
	if err != nil {
		return tbkwParams{}, diag.Usagef("-color2: %v", err)
	}

	mortarStr := strings.TrimSpace(opts.MortarColor)
	if mortarStr == "" {
		mortarStr = DefaultTexBrickWallMortarColor
	}
	mortarCol, err := tbkwParseHexRGB(mortarStr)
	if err != nil {
		return tbkwParams{}, diag.Usagef("-mortar-color: %v", err)
	}

	p := tbkwParams{
		width:       w,
		height:      h,
		bond:        bond,
		mode:        mode,
		rows:        rows,
		cols:        cols,
		offset:      offset,
		mortar:      mortar,
		bevel:       bevel,
		color1:      col1,
		color2:      col2,
		mortarColor: mortarCol,
		wear:        wear,
		seed:        opts.Seed,
	}
	if bond == TexBrickWallAshlar {
		p.ashlar = tbkwBuildAshlarLayout(rows, cols, opts.Seed)
	}
	return p, nil
}

func tbkwGenerateMaps(opts TexBrickWallOptions, needHeight, needRough, needMask bool) (TexBrickWallMaps, TexBrickWallReport, error) {
	p, err := tbkwValidateParams(opts)
	if err != nil {
		return TexBrickWallMaps{}, TexBrickWallReport{}, err
	}

	wantAlbedo := p.mode == TexBrickWallAlbedo
	wantHeight := needHeight || p.mode == TexBrickWallHeight
	wantRough := needRough || p.mode == TexBrickWallRoughness
	wantMask := needMask || p.mode == TexBrickWallMask

	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexBrickWallMaps
	if wantAlbedo {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantHeight {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantRough {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantMask {
		maps.Mask = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	var mortarSum float64
	var lumaSum float64

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			s := tbkwEvalSample(p, u, v)
			mortarSum += 1.0 - s.mask

			if maps.Albedo != nil {
				off := maps.Albedo.PixOffset(x, y)
				maps.Albedo.Pix[off+0] = tbkwQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[off+1] = tbkwQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[off+2] = tbkwQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[off+3] = 255
			}
			if maps.Height != nil {
				q := tbkwQuantizeU8(s.height)
				off := maps.Height.PixOffset(x, y)
				maps.Height.Pix[off+0] = q
				maps.Height.Pix[off+1] = q
				maps.Height.Pix[off+2] = q
				maps.Height.Pix[off+3] = 255
			}
			if maps.Roughness != nil {
				q := tbkwQuantizeU8(s.roughness)
				off := maps.Roughness.PixOffset(x, y)
				maps.Roughness.Pix[off+0] = q
				maps.Roughness.Pix[off+1] = q
				maps.Roughness.Pix[off+2] = q
				maps.Roughness.Pix[off+3] = 255
			}
			if maps.Mask != nil {
				q := tbkwQuantizeU8(s.mask)
				off := maps.Mask.PixOffset(x, y)
				maps.Mask.Pix[off+0] = q
				maps.Mask.Pix[off+1] = q
				maps.Mask.Pix[off+2] = q
				maps.Mask.Pix[off+3] = 255
			}

			switch p.mode {
			case TexBrickWallAlbedo:
				lumaSum += 0.2126*s.albedo[0] + 0.7152*s.albedo[1] + 0.0722*s.albedo[2]
			case TexBrickWallHeight:
				lumaSum += s.height
			case TexBrickWallRoughness:
				lumaSum += s.roughness
			case TexBrickWallMask:
				lumaSum += s.mask
			}
		}
	}

	switch p.mode {
	case TexBrickWallAlbedo:
		maps.Primary = maps.Albedo
	case TexBrickWallHeight:
		maps.Primary = maps.Height
	case TexBrickWallRoughness:
		maps.Primary = maps.Roughness
	case TexBrickWallMask:
		maps.Primary = maps.Mask
	}

	totalPx := float64(p.width * p.height)
	hSeam, vSeam := tbkwSeamMAE(maps.Primary)
	report := TexBrickWallReport{
		Width:          p.width,
		Height:         p.height,
		Bond:           string(p.bond),
		Mode:           string(p.mode),
		Rows:           p.rows,
		Cols:           p.cols,
		Offset:         p.offset,
		Mortar:         p.mortar,
		Bevel:          p.bevel,
		Wear:           p.wear,
		Seed:           p.seed,
		MortarFraction: mortarSum / totalPx,
		MeanLuma:       lumaSum / totalPx,
		HorizSeamMAE:   hSeam,
		VertSeamMAE:    vSeam,
		SeamMAE:        0.5 * (hSeam + vSeam),
	}
	return maps, report, nil
}

// tbkwEvalSample computes all PBR brick wall channels at periodic UV (u, v) in [0, 1).
func tbkwEvalSample(p tbkwParams, u, v float64) tbkwSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	cell := tbkwEvalBond(p, u, v)

	// Periodic multi-octave weathering & surface grain noise.
	baseFreq := p.rows
	if baseFreq < 4 {
		baseFreq = 4
	}
	chipNoise := tbkwPeriodicFBM(u, v, baseFreq*2, baseFreq*2, 3, p.seed+101)
	brickGrain := tbkwPeriodicFBM(u, v, baseFreq*3, baseFreq*3, 4, p.seed+211)
	mortarGrain := tbkwPeriodicFBM(u, v, baseFreq*6, baseFreq*6, 3, p.seed+307)

	// Edge chipping perturbs the effective distance to the mortar joint.
	chipOffset := p.wear * 0.045 * (chipNoise - 0.5)
	effDist := cell.edgeDist + chipOffset

	mortarMargin := p.mortar
	bevelWidth := p.bevel
	if bevelWidth < 1e-6 {
		// Subtle anti-aliasing floor so mask/height edges remain clean.
		bevelWidth = 1.0 / float64(tbkwMaxInt(p.width, p.height)) * float64(p.rows) * 0.5
	}

	// mask: 0 in mortar, smooth ramp across bevel, 1 on flat brick face.
	mask := tbkwSmoothstep(mortarMargin, mortarMargin+bevelWidth, effDist)

	// Per-brick deterministic properties from canonical periodic brick ID.
	hColor := tbkwHash2F(cell.idA, cell.idB, p.seed+17)
	hTint := tbkwHash2F(cell.idA, cell.idB, p.seed+41)
	hHeight := tbkwHash2F(cell.idA, cell.idB, p.seed+73)
	hTiltX := tbkwHash2F(cell.idA, cell.idB, p.seed+109)*2.0 - 1.0
	hTiltY := tbkwHash2F(cell.idA, cell.idB, p.seed+149)*2.0 - 1.0
	hRough := tbkwHash2F(cell.idA, cell.idB, p.seed+193)

	// Albedo: mix color1 and color2 per brick, apply subtle value jitter, grain, and bevel shading.
	var brickRGB [3]float64
	valueJitter := 0.90 + 0.20*hTint
	grainDelta := (brickGrain - 0.5) * (0.06 + 0.22*p.wear)
	// Directional bevel shading: slight highlight near top/left bevel, slight shadow near bottom/right.
	bevelBand := mask * (1.0 - mask) * 4.0
	bevelLight := bevelBand * (0.07*cell.edgeDistY + 0.05*cell.edgeDistX)
	// Ambient occlusion near mortar recess.
	recessAO := tbkwLerp(0.86, 1.0, mask)

	for ch := 0; ch < 3; ch++ {
		base := tbkwLerp(p.color1[ch], p.color2[ch], hColor) * valueJitter
		brickRGB[ch] = tbkwClamp01(base + grainDelta + bevelLight)
	}

	var mortarRGB [3]float64
	mortarDelta := (mortarGrain - 0.5) * (0.08 + 0.14*p.wear)
	for ch := 0; ch < 3; ch++ {
		mortarRGB[ch] = tbkwClamp01((p.mortarColor[ch] + mortarDelta) * 0.96)
	}

	var albedo [3]float64
	for ch := 0; ch < 3; ch++ {
		albedo[ch] = tbkwClamp01(tbkwLerp(mortarRGB[ch], brickRGB[ch], mask) * recessAO)
	}

	// Height: recessed mortar (~0.15-0.25) vs raised beveled bricks (~0.65-0.95) with tilt & wear.
	mortarH := 0.16 + 0.07*mortarGrain
	brickTilt := (cell.localU-0.5)*0.05*hTiltX + (cell.localV-0.5)*0.05*hTiltY
	brickH := 0.72 + 0.14*(hHeight-0.5) + brickTilt + (brickGrain-0.5)*(0.04+0.12*p.wear)
	// Rounded bevel profile on the brick shoulder.
	bevelProfile := math.Sqrt(tbkwClamp01(mask))
	heightVal := tbkwClamp01(tbkwLerp(mortarH, brickH, bevelProfile))

	// Roughness: rough sandy mortar (~0.84-0.96) vs smoother varied brick faces (~0.42-0.78).
	mortarR := tbkwClamp01(0.86 + 0.09*mortarGrain)
	brickR := tbkwClamp01(0.48 + 0.18*hRough + 0.16*p.wear*brickGrain)
	roughVal := tbkwClamp01(tbkwLerp(mortarR, brickR, mask))

	return tbkwSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughVal,
		mask:      mask,
	}
}

func tbkwEvalBond(p tbkwParams, u, v float64) tbkwCell {
	switch p.bond {
	case TexBrickWallStack:
		return tbkwEvalRunning(p.rows, p.cols, 0.0, u, v)
	case TexBrickWallFlemish:
		return tbkwEvalFlemish(p.rows, p.cols, u, v)
	case TexBrickWallHerringbone:
		return tbkwEvalHerringbone(p.rows, p.cols, u, v)
	case TexBrickWallBasketweave:
		return tbkwEvalBasketweave(p.rows, p.cols, u, v)
	case TexBrickWallAshlar:
		return tbkwEvalAshlar(p.ashlar, p.rows, u, v)
	default:
		return tbkwEvalRunning(p.rows, p.cols, p.offset, u, v)
	}
}

// tbkwEvalRunning evaluates running bond (and stack bond when offset == 0).
func tbkwEvalRunning(rows, cols int, offset, u, v float64) tbkwCell {
	fy := v * float64(rows)
	rowRaw := int(math.Floor(fy))
	row := tbkwMod(rowRaw, rows)
	ly := fy - float64(rowRaw)

	rowShift := 0.0
	if row%2 == 1 {
		rowShift = offset
	}
	fx := u*float64(cols) + rowShift
	colRaw := int(math.Floor(fx))
	col := tbkwMod(colRaw, cols)
	lx := fx - float64(colRaw)

	// Scale X distance into course-height units so horizontal and vertical joints match.
	aspectX := float64(rows) / float64(cols)
	dx := math.Min(lx, 1.0-lx) * aspectX
	dy := math.Min(ly, 1.0-ly)

	return tbkwCell{
		idA:       col,
		idB:       row,
		localU:    lx,
		localV:    ly,
		edgeDist:  math.Min(dx, dy),
		edgeDistX: 1.0 - 2.0*lx,
		edgeDistY: 1.0 - 2.0*ly,
	}
}

// tbkwEvalFlemish evaluates alternating stretcher (2 units) and header (1 unit) bricks per course.
func tbkwEvalFlemish(rows, cols int, u, v float64) tbkwCell {
	fy := v * float64(rows)
	rowRaw := int(math.Floor(fy))
	row := tbkwMod(rowRaw, rows)
	ly := fy - float64(rowRaw)

	totalSub := 3.0 * float64(cols)
	fx := u * totalSub
	if row%2 == 1 {
		fx += 1.5
	}
	fx = fx - math.Floor(fx/totalSub)*totalSub

	unitIdx := int(math.Floor(fx / 3.0))
	if unitIdx >= cols {
		unitIdx = cols - 1
	}
	sub := fx - float64(unitIdx)*3.0

	var brickIdx int
	var lx float64
	var spanSub float64
	if sub < 2.0 {
		brickIdx = unitIdx * 2
		lx = sub * 0.5
		spanSub = 2.0
	} else {
		brickIdx = unitIdx*2 + 1
		lx = sub - 2.0
		spanSub = 1.0
	}

	brickWidthInCourseH := (spanSub / totalSub) * float64(rows)
	dx := math.Min(lx, 1.0-lx) * brickWidthInCourseH
	dy := math.Min(ly, 1.0-ly)

	return tbkwCell{
		idA:       brickIdx,
		idB:       row,
		localU:    lx,
		localV:    ly,
		edgeDist:  math.Min(dx, dy),
		edgeDistX: 1.0 - 2.0*lx,
		edgeDistY: 1.0 - 2.0*ly,
	}
}

// tbkwEvalHerringbone evaluates a strictly periodic 45-degree interlocking 2:1 herringbone bond.
func tbkwEvalHerringbone(rows, cols int, u, v float64) tbkwCell {
	// Choose even integer lattice frequency N so both (u+1, v) and (u, v+1) preserve mod-4 parity.
	n := int(math.Round(math.Sqrt(float64(rows*cols))/2.0)) * 2
	if n < 2 {
		n = 2
	}
	nf := float64(n)

	rx := nf * (u + v)
	ry := nf * (u - v)
	ix := int(math.Floor(rx))
	iy := int(math.Floor(ry))
	fx := rx - float64(ix)
	fy := ry - float64(iy)

	m := tbkwMod(ix-iy, 4)
	var ax, ay int
	var localU, localV float64
	var dx, dy float64

	switch m {
	case 0:
		// Left half of 2x1 horizontal brick in rotated space.
		ax, ay = ix, iy
		localU = fx * 0.5
		localV = fy
		dx = fx
		dy = math.Min(fy, 1.0-fy)
	case 1:
		// Right half of 2x1 horizontal brick in rotated space.
		ax, ay = ix-1, iy
		localU = 0.5 + fx*0.5
		localV = fy
		dx = 1.0 - fx
		dy = math.Min(fy, 1.0-fy)
	case 3:
		// Top half of 1x2 vertical brick in rotated space.
		ax, ay = ix, iy
		localU = fx
		localV = fy * 0.5
		dx = math.Min(fx, 1.0-fx)
		dy = fy
	default: // case 2
		// Bottom half of 1x2 vertical brick in rotated space.
		ax, ay = ix, iy-1
		localU = fx
		localV = 0.5 + fy*0.5
		dx = math.Min(fx, 1.0-fx)
		dy = 1.0 - fy
	}

	// Canonicalize anchor (ax, ay) modulo the tile lattice Z*(N, N) + Z*(N, -N).
	period := 2 * n
	idA := tbkwMod(ax+ay, period)
	idB := tbkwMod(ax-ay, period)

	return tbkwCell{
		idA:       idA,
		idB:       idB,
		localU:    localU,
		localV:    localV,
		edgeDist:  math.Min(dx, dy),
		edgeDistX: 1.0 - 2.0*localU,
		edgeDistY: 1.0 - 2.0*localV,
	}
}

// tbkwEvalBasketweave evaluates alternating 2x2 horizontal and vertical paired brick blocks.
func tbkwEvalBasketweave(rows, cols int, u, v float64) tbkwCell {
	// Macro block counts must be even so checkerboard parity wraps seamlessly.
	blocksX := cols
	if blocksX < 2 {
		blocksX = 2
	}
	if blocksX%2 != 0 {
		blocksX++
	}
	blocksY := rows / 2
	if blocksY < 2 {
		blocksY = 2
	}
	if blocksY%2 != 0 {
		blocksY++
	}

	gx := u * float64(blocksX)
	gy := v * float64(blocksY)
	bxRaw := int(math.Floor(gx))
	byRaw := int(math.Floor(gy))
	bx := tbkwMod(bxRaw, blocksX)
	by := tbkwMod(byRaw, blocksY)
	lx := gx - float64(bxRaw)
	ly := gy - float64(byRaw)

	// Normalize distances into brick-thickness units (2 bricks per block along the split axis).
	scaleX := float64(blocksY*2) / float64(blocksX)
	var sub int
	var localU, localV float64
	var dx, dy float64

	if (bx+by)%2 == 0 {
		// Two horizontal bricks stacked vertically.
		sy := ly * 2.0
		sub = int(math.Floor(sy))
		if sub > 1 {
			sub = 1
		}
		localU = lx
		localV = sy - float64(sub)
		dx = math.Min(localU, 1.0-localU) * scaleX
		dy = math.Min(localV, 1.0-localV)
	} else {
		// Two vertical bricks side by side.
		sx := lx * 2.0
		sub = int(math.Floor(sx))
		if sub > 1 {
			sub = 1
		}
		localU = sx - float64(sub)
		localV = ly
		dx = math.Min(localU, 1.0-localU) * (scaleX * 0.5)
		dy = math.Min(localV, 1.0-localV) * 2.0
	}

	return tbkwCell{
		idA:       bx*2 + sub,
		idB:       by,
		localU:    localU,
		localV:    localV,
		edgeDist:  math.Min(dx, dy),
		edgeDistX: 1.0 - 2.0*localU,
		edgeDistY: 1.0 - 2.0*localV,
	}
}

// tbkwBuildAshlarLayout constructs deterministic periodic multi-height stone courses.
func tbkwBuildAshlarLayout(rows, cols int, seed int64) []tbkwAshlarCourse {
	heights := make([]float64, rows)
	sumH := 0.0
	for r := 0; r < rows; r++ {
		h := 0.65 + 0.70*tbkwHash2F(r, 11, seed+503)
		heights[r] = h
		sumH += h
	}

	courses := make([]tbkwAshlarCourse, rows)
	yAcc := 0.0
	for r := 0; r < rows; r++ {
		y0 := yAcc
		y1 := yAcc + heights[r]/sumH
		if r == rows-1 {
			y1 = 1.0
		}
		yAcc = y1

		nBlocks := cols
		if cols >= 3 {
			delta := int(math.Floor(tbkwHash2F(r, 23, seed+601)*3.0)) - 1 // -1, 0, or +1
			nBlocks = cols + delta
			if nBlocks < 2 {
				nBlocks = 2
			}
		}
		widths := make([]float64, nBlocks)
		sumW := 0.0
		for c := 0; c < nBlocks; c++ {
			w := 0.55 + 0.90*tbkwHash2F(c, r, seed+709)
			widths[c] = w
			sumW += w
		}
		stops := make([]float64, nBlocks+1)
		xAcc := 0.0
		for c := 0; c < nBlocks; c++ {
			xAcc += widths[c] / sumW
			stops[c+1] = xAcc
		}
		stops[nBlocks] = 1.0

		phase := tbkwHash2F(r, 37, seed+811)
		courses[r] = tbkwAshlarCourse{
			y0:     y0,
			y1:     y1,
			phase:  phase,
			xStops: stops,
		}
	}
	return courses
}

// tbkwEvalAshlar evaluates dressed stone ashlar courses with varied heights and widths.
func tbkwEvalAshlar(courses []tbkwAshlarCourse, rows int, u, v float64) tbkwCell {
	rowIdx := len(courses) - 1
	for r := 0; r < len(courses); r++ {
		if v < courses[r].y1 {
			rowIdx = r
			break
		}
	}
	course := courses[rowIdx]
	courseH := course.y1 - course.y0
	ly := (v - course.y0) / courseH

	up := u + course.phase
	up = up - math.Floor(up)

	nBlocks := len(course.xStops) - 1
	colIdx := nBlocks - 1
	for c := 0; c < nBlocks; c++ {
		if up < course.xStops[c+1] {
			colIdx = c
			break
		}
	}
	x0 := course.xStops[colIdx]
	x1 := course.xStops[colIdx+1]
	blockW := x1 - x0
	lx := (up - x0) / blockW

	// Express both distances in average course-height units (multiply UV distances by rows).
	dx := math.Min(lx, 1.0-lx) * blockW * float64(rows)
	dy := math.Min(ly, 1.0-ly) * courseH * float64(rows)

	return tbkwCell{
		idA:       colIdx,
		idB:       rowIdx,
		localU:    lx,
		localV:    ly,
		edgeDist:  math.Min(dx, dy),
		edgeDistX: 1.0 - 2.0*lx,
		edgeDistY: 1.0 - 2.0*ly,
	}
}

// tbkwPeriodicFBM evaluates strictly 2D-periodic value fBm on [0, 1) x [0, 1).
func tbkwPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	for o := 0; o < octaves; o++ {
		sum += amp * tbkwPeriodicValueNoise(u, v, fx, fy, seed+int64(o)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tbkwPeriodicValueNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	px := u * float64(freqX)
	py := v * float64(freqY)
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	tx := px - float64(x0)
	ty := py - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tbkwMod(x0, freqX)
	ix1 := tbkwMod(x0+1, freqX)
	iy0 := tbkwMod(y0, freqY)
	iy1 := tbkwMod(y0+1, freqY)

	v00 := tbkwHash2F(ix0, iy0, seed)
	v10 := tbkwHash2F(ix1, iy0, seed)
	v01 := tbkwHash2F(ix0, iy1, seed)
	v11 := tbkwHash2F(ix1, iy1, seed)

	a := tbkwLerp(v00, v10, sx)
	b := tbkwLerp(v01, v11, sx)
	return tbkwLerp(a, b, sy)
}

func tbkwSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		oL := img.PixOffset(0, y)
		oR := img.PixOffset(w-1, y)
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	var vSum float64
	for x := 0; x < w; x++ {
		oT := img.PixOffset(x, 0)
		oB := img.PixOffset(x, h-1)
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

func tbkwParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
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

func tbkwHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbkwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbkwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbkwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbkwMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tbkwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbkwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbkwQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tbkwClamp01(v) * 255.0))
}
