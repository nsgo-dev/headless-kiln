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

// TexBrickMode names an output channel mode for the procedural brick texture synthesizer.
type TexBrickMode string

const (
	TexBrickColor  TexBrickMode = "color"
	TexBrickHeight TexBrickMode = "height"
	TexBrickMortar TexBrickMode = "mortar"
	TexBrickID     TexBrickMode = "id"
)

const (
	DefaultTexBrickMode         = TexBrickColor
	DefaultTexBrickSize         = 512
	DefaultTexBrickWidth        = 512
	DefaultTexBrickHeight       = 512
	MinTexBrickDim              = 16
	MaxTexBrickDim              = 2048
	DefaultTexBrickCols         = 6
	MinTexBrickCols             = 1
	MaxTexBrickCols             = 128
	DefaultTexBrickRows         = 12
	MinTexBrickRows             = 1
	MaxTexBrickRows             = 128
	DefaultTexBrickOffset       = 0.5
	MinTexBrickOffset           = 0.0
	MaxTexBrickOffset           = 1.0
	DefaultTexBrickOffsetFreq   = 2
	MinTexBrickOffsetFreq       = 1
	MaxTexBrickOffsetFreq       = 64
	DefaultTexBrickSquash       = 1.0
	MinTexBrickSquash           = 0.1
	MaxTexBrickSquash           = 16.0
	DefaultTexBrickSquashFreq   = 2
	MinTexBrickSquashFreq       = 1
	MaxTexBrickSquashFreq       = 64
	DefaultTexBrickMortar       = 0.04
	MinTexBrickMortar           = 0.0
	MaxTexBrickMortar           = 0.45
	DefaultTexBrickMortarSmooth = 0.2
	MinTexBrickMortarSmooth     = 0.0
	MaxTexBrickMortarSmooth     = 1.0
	DefaultTexBrickBias         = 0.0
	MinTexBrickBias             = -1.0
	MaxTexBrickBias             = 1.0
	DefaultTexBrickColor1       = "#a64b32"
	DefaultTexBrickColor2       = "#6e2c1b"
	DefaultTexBrickMortarColor  = "#b8b2a6"
	DefaultTexBrickWear         = 0.15
	MinTexBrickWear             = 0.0
	MaxTexBrickWear             = 1.0
	DefaultTexBrickSeed         = int64(1)
)

// ListTexBrickModes returns all supported brick texture output modes in canonical order.
func ListTexBrickModes() []string {
	return []string{
		string(TexBrickColor),
		string(TexBrickHeight),
		string(TexBrickMortar),
		string(TexBrickID),
	}
}

// ParseTexBrickMode validates and normalizes a brick texture output mode name.
func ParseTexBrickMode(raw string) (TexBrickMode, error) {
	m := TexBrickMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexBrickColor, TexBrickHeight, TexBrickMortar, TexBrickID:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex brick mode %q (want %s)", raw, strings.Join(ListTexBrickModes(), ", "))
	}
}

// TexBrickOptions configures GenerateTexBrick and GenerateTexBrickFile.
type TexBrickOptions struct {
	Mode         TexBrickMode
	Width        int
	Height       int
	Cols         int
	Rows         int
	Offset       float64
	OffsetFreq   int
	Squash       float64
	SquashFreq   int
	Mortar       float64
	MortarSmooth float64
	Bias         float64
	Color1       string
	Color2       string
	MortarColor  string
	Wear         float64
	Seed         int64
}

// DefaultTexBrickOptions returns TexBrickOptions populated with defaults.
func DefaultTexBrickOptions() TexBrickOptions {
	return TexBrickOptions{
		Mode:         DefaultTexBrickMode,
		Width:        DefaultTexBrickWidth,
		Height:       DefaultTexBrickHeight,
		Cols:         DefaultTexBrickCols,
		Rows:         DefaultTexBrickRows,
		Offset:       DefaultTexBrickOffset,
		OffsetFreq:   DefaultTexBrickOffsetFreq,
		Squash:       DefaultTexBrickSquash,
		SquashFreq:   DefaultTexBrickSquashFreq,
		Mortar:       DefaultTexBrickMortar,
		MortarSmooth: DefaultTexBrickMortarSmooth,
		Bias:         DefaultTexBrickBias,
		Color1:       DefaultTexBrickColor1,
		Color2:       DefaultTexBrickColor2,
		MortarColor:  DefaultTexBrickMortarColor,
		Wear:         DefaultTexBrickWear,
		Seed:         DefaultTexBrickSeed,
	}
}

// TexBrickReport summarizes a generated 2D-periodic masonry / brick texture.
type TexBrickReport struct {
	Output         string  `json:"output,omitempty"`
	Mode           string  `json:"mode"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Cols           int     `json:"cols"`
	Rows           int     `json:"rows"`
	Offset         float64 `json:"offset"`
	OffsetFreq     int     `json:"offsetFreq"`
	Squash         float64 `json:"squash"`
	SquashFreq     int     `json:"squashFreq"`
	Mortar         float64 `json:"mortar"`
	MortarSmooth   float64 `json:"mortarSmooth"`
	Bias           float64 `json:"bias"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MortarFraction float64 `json:"mortarFraction"`
	MeanLuma       float64 `json:"meanLuma"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
	SeamMAE        float64 `json:"seamMAE"`
}

type tbrkParams struct {
	mode         TexBrickMode
	cols         int
	rows         int
	offset       float64
	offsetFreq   int
	squash       float64
	squashFreq   int
	mortar       float64
	mortarSmooth float64
	bias         float64
	color1       [3]float64
	color2       [3]float64
	mortarColor  [3]float64
	wear         float64
	seed         int64
}

type tbrkSample struct {
	rgb       [3]float64
	mortarFac float64
	colNum    int
	rowNum    int
}

// GenerateTexBrick synthesizes a strictly 2D-periodic brick / ashlar masonry texture
// modeled after Blender's ShaderNodeTexBrick.
func GenerateTexBrick(opts TexBrickOptions) (*image.NRGBA, TexBrickReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexBrickMode
	}
	mode, err := ParseTexBrickMode(string(mode))
	if err != nil {
		return nil, TexBrickReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexBrickWidth
	}
	if w < MinTexBrickDim || w > MaxTexBrickDim {
		return nil, TexBrickReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexBrickDim, MaxTexBrickDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexBrickHeight
	}
	if h < MinTexBrickDim || h > MaxTexBrickDim {
		return nil, TexBrickReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexBrickDim, MaxTexBrickDim, h)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexBrickCols
	}
	if cols < MinTexBrickCols || cols > MaxTexBrickCols {
		return nil, TexBrickReport{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexBrickCols, MaxTexBrickCols, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexBrickRows
	}
	if rows < MinTexBrickRows || rows > MaxTexBrickRows {
		return nil, TexBrickReport{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexBrickRows, MaxTexBrickRows, rows)
	}

	offset := opts.Offset
	if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < MinTexBrickOffset || offset > MaxTexBrickOffset {
		return nil, TexBrickReport{}, fmt.Errorf("media: offset must be between %g and %g, got %v", MinTexBrickOffset, MaxTexBrickOffset, offset)
	}

	offsetFreq := opts.OffsetFreq
	if offsetFreq == 0 {
		offsetFreq = DefaultTexBrickOffsetFreq
	}
	if offsetFreq < MinTexBrickOffsetFreq || offsetFreq > MaxTexBrickOffsetFreq {
		return nil, TexBrickReport{}, fmt.Errorf("media: offset-freq must be between %d and %d, got %d", MinTexBrickOffsetFreq, MaxTexBrickOffsetFreq, offsetFreq)
	}

	squash := opts.Squash
	if squash == 0 {
		squash = DefaultTexBrickSquash
	}
	if math.IsNaN(squash) || math.IsInf(squash, 0) || squash < MinTexBrickSquash || squash > MaxTexBrickSquash {
		return nil, TexBrickReport{}, fmt.Errorf("media: squash must be between %g and %g, got %v", MinTexBrickSquash, MaxTexBrickSquash, squash)
	}

	squashFreq := opts.SquashFreq
	if squashFreq == 0 {
		squashFreq = DefaultTexBrickSquashFreq
	}
	if squashFreq < MinTexBrickSquashFreq || squashFreq > MaxTexBrickSquashFreq {
		return nil, TexBrickReport{}, fmt.Errorf("media: squash-freq must be between %d and %d, got %d", MinTexBrickSquashFreq, MaxTexBrickSquashFreq, squashFreq)
	}

	mortar := opts.Mortar
	if math.IsNaN(mortar) || math.IsInf(mortar, 0) || mortar < MinTexBrickMortar || mortar > MaxTexBrickMortar {
		return nil, TexBrickReport{}, fmt.Errorf("media: mortar must be between %g and %g, got %v", MinTexBrickMortar, MaxTexBrickMortar, mortar)
	}

	mortarSmooth := opts.MortarSmooth
	if math.IsNaN(mortarSmooth) || math.IsInf(mortarSmooth, 0) || mortarSmooth < MinTexBrickMortarSmooth || mortarSmooth > MaxTexBrickMortarSmooth {
		return nil, TexBrickReport{}, fmt.Errorf("media: mortar-smooth must be between %g and %g, got %v", MinTexBrickMortarSmooth, MaxTexBrickMortarSmooth, mortarSmooth)
	}

	bias := opts.Bias
	if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < MinTexBrickBias || bias > MaxTexBrickBias {
		return nil, TexBrickReport{}, fmt.Errorf("media: bias must be between %g and %g, got %v", MinTexBrickBias, MaxTexBrickBias, bias)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexBrickWear || wear > MaxTexBrickWear {
		return nil, TexBrickReport{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexBrickWear, MaxTexBrickWear, wear)
	}

	col1Str := strings.TrimSpace(opts.Color1)
	if col1Str == "" {
		col1Str = DefaultTexBrickColor1
	}
	col1, err := tbrkParseHexRGB(col1Str)
	if err != nil {
		return nil, TexBrickReport{}, diag.Usagef("-color1: %v", err)
	}

	col2Str := strings.TrimSpace(opts.Color2)
	if col2Str == "" {
		col2Str = DefaultTexBrickColor2
	}
	col2, err := tbrkParseHexRGB(col2Str)
	if err != nil {
		return nil, TexBrickReport{}, diag.Usagef("-color2: %v", err)
	}

	mColStr := strings.TrimSpace(opts.MortarColor)
	if mColStr == "" {
		mColStr = DefaultTexBrickMortarColor
	}
	mCol, err := tbrkParseHexRGB(mColStr)
	if err != nil {
		return nil, TexBrickReport{}, diag.Usagef("-mortar-color: %v", err)
	}

	params := tbrkParams{
		mode:         mode,
		cols:         cols,
		rows:         rows,
		offset:       offset,
		offsetFreq:   offsetFreq,
		squash:       squash,
		squashFreq:   squashFreq,
		mortar:       mortar,
		mortarSmooth: mortarSmooth,
		bias:         bias,
		color1:       col1,
		color2:       col2,
		mortarColor:  mCol,
		wear:         wear,
		seed:         opts.Seed,
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	mortarSum := 0.0
	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tbrkEval(params, u, v)

			r8 := tbrkQuantizeU8(s.rgb[0])
			g8 := tbrkQuantizeU8(s.rgb[1])
			b8 := tbrkQuantizeU8(s.rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			mortarSum += s.mortarFac
			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := tbrkSeamMAE(img)
	totalPx := float64(w * h)
	report := TexBrickReport{
		Mode:           string(mode),
		Width:          w,
		Height:         h,
		Cols:           cols,
		Rows:           rows,
		Offset:         offset,
		OffsetFreq:     offsetFreq,
		Squash:         squash,
		SquashFreq:     squashFreq,
		Mortar:         mortar,
		MortarSmooth:   mortarSmooth,
		Bias:           bias,
		Wear:           wear,
		Seed:           opts.Seed,
		MortarFraction: mortarSum / totalPx,
		MeanLuma:       lumaSum / totalPx,
		HorizSeamMAE:   hSeam,
		VertSeamMAE:    vSeam,
		SeamMAE:        0.5 * (hSeam + vSeam),
	}
	return img, report, nil
}

// GenerateTexBrickFile generates a 2D-periodic brick texture and writes it atomically as PNG.
func GenerateTexBrickFile(outPath string, opts TexBrickOptions) (TexBrickReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexBrickReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexBrick(opts)
	if err != nil {
		return TexBrickReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexBrickReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexBrickReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tbrkEval evaluates the strictly 2D-periodic brick shader at normalized UV coordinates (u, v).
func tbrkEval(p tbrkParams, u, v float64) tbrkSample {
	// Wrap (u, v) into [0, 1) so evaluation is strictly periodic on the unit torus.
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	fy := v * float64(p.rows)
	rowRaw := int(math.Floor(fy))
	rowNum := tbrkMod(rowRaw, p.rows)
	yInRow := fy - float64(rowRaw)

	// Determine integer column count for this row so every row tiles seamlessly across [0, 1).
	rowCols := p.cols
	if p.squash != 1.0 && (rowNum%p.squashFreq) == 0 {
		rowCols = int(math.Round(float64(p.cols) / p.squash))
		if rowCols < 1 {
			rowCols = 1
		}
	}

	rowOffset := 0.0
	if (rowNum % p.offsetFreq) == 0 {
		rowOffset = p.offset
	}

	fx := u*float64(rowCols) - rowOffset
	colRaw := int(math.Floor(fx))
	colNum := tbrkMod(colRaw, rowCols)
	xInBrick := fx - float64(colRaw)

	// Measure distance to the nearest mortar seam in UV space so horizontal and vertical joints
	// maintain uniform thickness regardless of brick aspect ratio.
	bw := 1.0 / float64(rowCols)
	bh := 1.0 / float64(p.rows)
	cellScale := math.Min(bw, bh)

	distX := math.Min(xInBrick, 1.0-xInBrick) * bw
	distY := math.Min(yInRow, 1.0-yInRow) * bh
	minDist := math.Min(distX, distY)

	// Compute periodic micro-grain and edge roughness when wear > 0.
	edgeJitter := 0.0
	grain := 0.0
	if p.wear > 0 {
		edgeFreqX := tbrkClampInt(p.cols*4, 4, 64)
		edgeFreqY := tbrkClampInt(p.rows*4, 4, 64)
		grainFreqX := tbrkClampInt(p.cols*12, 12, 128)
		grainFreqY := tbrkClampInt(p.rows*12, 12, 128)

		eNoise := tbrkPeriodicNoise(u, v, edgeFreqX, edgeFreqY, p.seed+911)
		gNoise := 0.65*tbrkPeriodicNoise(u, v, grainFreqX, grainFreqY, p.seed+1823) +
			0.35*tbrkPeriodicNoise(u, v, tbrkClampInt(grainFreqX*2, 16, 256), tbrkClampInt(grainFreqY*2, 16, 256), p.seed+3571)
		edgeJitter = (eNoise - 0.5) * p.wear
		grain = (gNoise - 0.5) * p.wear
	}

	mortarEdge := p.mortar * cellScale
	mortarFac := 0.0
	if mortarEdge > 0 {
		d := minDist + edgeJitter*0.35*mortarEdge
		if d < 0 {
			d = 0
		}
		if d < mortarEdge {
			if p.mortarSmooth <= 1e-6 {
				mortarFac = 1.0
			} else {
				t := 1.0 - d/mortarEdge
				mortarFac = tbrkSmoothstep(0.0, p.mortarSmooth, t)
			}
		}
	}

	var rgb [3]float64
	switch p.mode {
	case TexBrickMortar:
		rgb = [3]float64{mortarFac, mortarFac, mortarFac}

	case TexBrickHeight:
		brickBaseH := 0.80 + 0.14*tbrkHash2F(colNum, rowNum, p.seed+53)
		brickH := tbrkClamp01(brickBaseH + grain*0.18)
		mortarH := tbrkClamp01(0.12 + grain*0.08)
		hVal := tbrkLerp(brickH, mortarH, mortarFac)
		rgb = [3]float64{hVal, hVal, hVal}

	case TexBrickID:
		if mortarFac >= 0.5 {
			rgb = [3]float64{0, 0, 0}
		} else {
			rgb = tbrkBrickIDColor(colNum, rowNum, p.seed)
		}

	default: // TexBrickColor
		brickRand := tbrkHash2F(colNum, rowNum, p.seed+17)
		tint := tbrkClamp01(brickRand + p.bias)
		brickRGB := [3]float64{
			tbrkClamp01(tbrkLerp(p.color1[0], p.color2[0], tint) + grain*0.22),
			tbrkClamp01(tbrkLerp(p.color1[1], p.color2[1], tint) + grain*0.22),
			tbrkClamp01(tbrkLerp(p.color1[2], p.color2[2], tint) + grain*0.22),
		}
		mortarRGB := [3]float64{
			tbrkClamp01(p.mortarColor[0] + grain*0.12),
			tbrkClamp01(p.mortarColor[1] + grain*0.12),
			tbrkClamp01(p.mortarColor[2] + grain*0.12),
		}
		rgb = [3]float64{
			tbrkLerp(brickRGB[0], mortarRGB[0], mortarFac),
			tbrkLerp(brickRGB[1], mortarRGB[1], mortarFac),
			tbrkLerp(brickRGB[2], mortarRGB[2], mortarFac),
		}
	}

	return tbrkSample{
		rgb:       rgb,
		mortarFac: mortarFac,
		colNum:    colNum,
		rowNum:    rowNum,
	}
}

// tbrkBrickIDColor returns a vivid, deterministic per-brick RGB ID color separated from black mortar.
func tbrkBrickIDColor(col, row int, seed int64) [3]float64 {
	h := tbrkHash2F(col, row, seed+101) * 6.0
	s := 0.65 + 0.30*tbrkHash2F(col, row, seed+211)
	v := 0.60 + 0.35*tbrkHash2F(col, row, seed+307)
	return tbrkHSVToRGB(h, s, v)
}

func tbrkHSVToRGB(h6, s, v float64) [3]float64 {
	i := int(math.Floor(h6)) % 6
	if i < 0 {
		i += 6
	}
	f := h6 - math.Floor(h6)
	p := v * (1.0 - s)
	q := v * (1.0 - f*s)
	t := v * (1.0 - (1.0-f)*s)
	switch i {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	default:
		return [3]float64{v, p, q}
	}
}

// tbrkPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2 with integer frequencies.
func tbrkPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tbrkMod(ix0, freqX)
	x1 := tbrkMod(ix0+1, freqX)
	y0 := tbrkMod(iy0, freqY)
	y1 := tbrkMod(iy0+1, freqY)

	v00 := tbrkHash2F(x0, y0, seed)
	v10 := tbrkHash2F(x1, y0, seed)
	v01 := tbrkHash2F(x0, y1, seed)
	v11 := tbrkHash2F(x1, y1, seed)

	nx0 := tbrkLerp(v00, v10, sx)
	nx1 := tbrkLerp(v01, v11, sx)
	return tbrkLerp(nx0, nx1, sy)
}

// tbrkSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tbrkSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tbrkParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tbrkParseHexRGB(s string) ([3]float64, error) {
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

// tbrkHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tbrkHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbrkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbrkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbrkClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbrkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbrkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tbrkClamp01(v) * 255.0))
}
