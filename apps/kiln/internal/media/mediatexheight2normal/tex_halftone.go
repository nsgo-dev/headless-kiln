package mediatexheight2normal

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported screening modes for ApplyTexHalftone and ApplyTexHalftoneFile.
const (
	TexHalftoneModeMono  = "mono"
	TexHalftoneModeCMYK  = "cmyk"
	TexHalftoneModeColor = "color"
)

// Supported dot shapes for ApplyTexHalftone and ApplyTexHalftoneFile.
const (
	TexHalftoneShapeCircle  = "circle"
	TexHalftoneShapeDiamond = "diamond"
	TexHalftoneShapeLine    = "line"
	TexHalftoneShapeSquare  = "square"
)

const (
	thlfDefaultCellSize   = 8.0
	thlfMinCellSize       = 2.0
	thlfMaxCellSize       = 128.0
	thlfDefaultAngle      = 45.0
	thlfDefaultContrast   = 1.0
	thlfMinContrast       = 0.1
	thlfMaxContrast       = 4.0
	thlfDefaultSoftness   = 0.15
	thlfDefaultMix        = 1.0
	thlfDefaultInkColor   = "#111111"
	thlfDefaultPaperColor = "#F6F2E8"
)

// TexHalftoneOptions configures ApplyTexHalftone and ApplyTexHalftoneFile.
// Use DefaultTexHalftoneOptions when explicitly overriding numeric defaults to
// zero (such as Angle=0, Softness=0, or Mix=0); a bare zero-value
// TexHalftoneOptions{} applies all defaults (Mode="mono", Shape="circle",
// CellSize=8.0, Angle=45.0, Contrast=1.0, Softness=0.15, Mix=1.0,
// InkColor="#111111", PaperColor="#F6F2E8", Invert=false).
type TexHalftoneOptions struct {
	Mode        string
	Shape       string
	CellSize    float64
	CellSizeSet bool
	Angle       float64
	AngleSet    bool
	Contrast    float64
	ContrastSet bool
	Softness    float64
	SoftnessSet bool
	Mix         float64
	MixSet      bool
	InkColor    string
	PaperColor  string
	Invert      bool
}

// DefaultTexHalftoneOptions returns halftone options with all defaults explicitly set.
func DefaultTexHalftoneOptions() TexHalftoneOptions {
	return TexHalftoneOptions{
		Mode:        TexHalftoneModeMono,
		Shape:       TexHalftoneShapeCircle,
		CellSize:    thlfDefaultCellSize,
		CellSizeSet: true,
		Angle:       thlfDefaultAngle,
		AngleSet:    true,
		Contrast:    thlfDefaultContrast,
		ContrastSet: true,
		Softness:    thlfDefaultSoftness,
		SoftnessSet: true,
		Mix:         thlfDefaultMix,
		MixSet:      true,
		InkColor:    thlfDefaultInkColor,
		PaperColor:  thlfDefaultPaperColor,
		Invert:      false,
	}
}

// TexHalftoneReport summarizes a completed halftone screening pass.
type TexHalftoneReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Mode            string  `json:"mode"`
	Shape           string  `json:"shape"`
	CellSize        float64 `json:"cellSize"`
	Angle           float64 `json:"angle"`
	MeanInkCoverage float64 `json:"meanInkCoverage"`
}

type thlfRGB struct {
	r, g, b float64
}

type thlfResolved struct {
	mode     string
	shape    string
	cellSize float64
	angle    float64
	contrast float64
	softness float64
	mix      float64
	ink      thlfRGB
	paper    thlfRGB
	invert   bool
}

type thlfScreen struct {
	cosA float64
	sinA float64
}

func thlfMakeScreen(angleDeg float64) thlfScreen {
	rad := angleDeg * math.Pi / 180.0
	return thlfScreen{
		cosA: math.Cos(rad),
		sinA: math.Sin(rad),
	}
}

// ApplyTexHalftone applies an anti-aliased rotated screen-tone halftone pattern
// to src using deterministic CPU math, preserving source alpha.
func ApplyTexHalftone(src image.Image, opts TexHalftoneOptions) (*image.NRGBA, TexHalftoneReport, error) {
	if src == nil {
		return nil, TexHalftoneReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexHalftoneReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := thlfResolveOptions(opts)
	if err != nil {
		return nil, TexHalftoneReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	edge := 0.5/cfg.cellSize + cfg.softness*0.25

	baseScreen := thlfMakeScreen(cfg.angle)
	var screenC, screenM, screenY, screenK thlfScreen
	if cfg.mode == TexHalftoneModeCMYK {
		// Standard comic rosette offsets: C=15, M=75, Y=0, K=45 at default angle=45.
		baseOffset := cfg.angle - 45.0
		screenC = thlfMakeScreen(15.0 + baseOffset)
		screenM = thlfMakeScreen(75.0 + baseOffset)
		screenY = thlfMakeScreen(0.0 + baseOffset)
		screenK = thlfMakeScreen(45.0 + baseOffset)
	}

	inkSum := 0.0
	for y := range h {
		py := float64(y) + 0.5
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			px := float64(x) + 0.5
			sOff := sRow + x*4
			dOff := dRow + x*4

			origR := float64(in.Pix[sOff+0]) / 255.0
			origG := float64(in.Pix[sOff+1]) / 255.0
			origB := float64(in.Pix[sOff+2]) / 255.0
			origA := in.Pix[sOff+3]

			var hr, hg, hb, cov float64
			switch cfg.mode {
			case TexHalftoneModeMono:
				lu, lv, cx, cy := thlfCellCoords(baseScreen, px, py, cfg.cellSize)
				sr, sg, sb := thlfSampleBilinear(in, w, h, cx, cy)
				lum := thlfLuminance(sr, sg, sb)
				lum = thlfApplyContrast(lum, cfg.contrast)
				if cfg.invert {
					lum = 1.0 - lum
				}
				tone := 1.0 - lum
				cov = thlfDotCoverage(cfg.shape, lu, lv, tone, edge)
				hr = cfg.paper.r*(1.0-cov) + cfg.ink.r*cov
				hg = cfg.paper.g*(1.0-cov) + cfg.ink.g*cov
				hb = cfg.paper.b*(1.0-cov) + cfg.ink.b*cov

			case TexHalftoneModeCMYK:
				covC := thlfPlateCoverage(in, w, h, screenC, px, py, cfg.cellSize, cfg.shape, cfg.contrast, cfg.invert, edge, 0)
				covM := thlfPlateCoverage(in, w, h, screenM, px, py, cfg.cellSize, cfg.shape, cfg.contrast, cfg.invert, edge, 1)
				covY := thlfPlateCoverage(in, w, h, screenY, px, py, cfg.cellSize, cfg.shape, cfg.contrast, cfg.invert, edge, 2)
				covK := thlfPlateCoverage(in, w, h, screenK, px, py, cfg.cellSize, cfg.shape, cfg.contrast, cfg.invert, edge, 3)

				hr = (1.0 - covC) * (1.0 - covK)
				hg = (1.0 - covM) * (1.0 - covK)
				hb = (1.0 - covY) * (1.0 - covK)
				cov = mediatexpack.Clamp01(1.0 - (1.0-covC)*(1.0-covM)*(1.0-covY)*(1.0-covK))

			case TexHalftoneModeColor:
				lu, lv, cx, cy := thlfCellCoords(baseScreen, px, py, cfg.cellSize)
				sr, sg, sb := thlfSampleBilinear(in, w, h, cx, cy)
				lum := thlfLuminance(sr, sg, sb)
				lum = thlfApplyContrast(lum, cfg.contrast)
				if cfg.invert {
					lum = 1.0 - lum
				}
				tone := 1.0 - lum
				cov = thlfDotCoverage(cfg.shape, lu, lv, tone, edge)
				bg := 1.0
				if cfg.invert {
					bg = 0.0
				}
				hr = bg*(1.0-cov) + sr*cov
				hg = bg*(1.0-cov) + sg*cov
				hb = bg*(1.0-cov) + sb*cov
			}

			inkSum += cov

			if cfg.mix == 0 {
				out.Pix[dOff+0] = in.Pix[sOff+0]
				out.Pix[dOff+1] = in.Pix[sOff+1]
				out.Pix[dOff+2] = in.Pix[sOff+2]
				out.Pix[dOff+3] = origA
			} else {
				outR := origR*(1.0-cfg.mix) + hr*cfg.mix
				outG := origG*(1.0-cfg.mix) + hg*cfg.mix
				outB := origB*(1.0-cfg.mix) + hb*cfg.mix
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outR))
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outG))
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outB))
				out.Pix[dOff+3] = origA
			}
		}
	}

	report := TexHalftoneReport{
		Width:           w,
		Height:          h,
		Mode:            cfg.mode,
		Shape:           cfg.shape,
		CellSize:        cfg.cellSize,
		Angle:           cfg.angle,
		MeanInkCoverage: thlfRound6(inkSum / float64(w*h)),
	}
	return out, report, nil
}

// ApplyTexHalftoneFile reads an input image from inPath, applies
// ApplyTexHalftone, and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexHalftoneFile(inPath, outPath string, opts TexHalftoneOptions) (TexHalftoneReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexHalftoneReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexHalftoneReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := thlfResolveOptions(opts); err != nil {
		return TexHalftoneReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexHalftoneReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexHalftoneReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexHalftoneReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexHalftone(src, opts)
	if err != nil {
		return TexHalftoneReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexHalftoneReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexHalftoneReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func thlfResolveOptions(opts TexHalftoneOptions) (thlfResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexHalftoneModeMono
	}
	switch mode {
	case TexHalftoneModeMono, TexHalftoneModeCMYK, TexHalftoneModeColor:
	default:
		return thlfResolved{}, fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexHalftoneModeMono, TexHalftoneModeCMYK, TexHalftoneModeColor, opts.Mode)
	}

	shape := strings.ToLower(strings.TrimSpace(opts.Shape))
	if shape == "" {
		shape = TexHalftoneShapeCircle
	}
	switch shape {
	case TexHalftoneShapeCircle, TexHalftoneShapeDiamond, TexHalftoneShapeLine, TexHalftoneShapeSquare:
	default:
		return thlfResolved{}, fmt.Errorf("media: shape must be %q, %q, %q, or %q, got %q",
			TexHalftoneShapeCircle, TexHalftoneShapeDiamond, TexHalftoneShapeLine, TexHalftoneShapeSquare, opts.Shape)
	}

	cellSize := opts.CellSize
	if !opts.CellSizeSet && cellSize == 0 {
		cellSize = thlfDefaultCellSize
	}
	if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < thlfMinCellSize || cellSize > thlfMaxCellSize {
		return thlfResolved{}, fmt.Errorf("media: cellSize must be between %g and %g, got %v",
			thlfMinCellSize, thlfMaxCellSize, cellSize)
	}

	angle := opts.Angle
	if !opts.AngleSet && angle == 0 {
		angle = thlfDefaultAngle
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return thlfResolved{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}

	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = thlfDefaultContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < thlfMinContrast || contrast > thlfMaxContrast {
		return thlfResolved{}, fmt.Errorf("media: contrast must be between %g and %g, got %v",
			thlfMinContrast, thlfMaxContrast, contrast)
	}

	softness := opts.Softness
	if !opts.SoftnessSet && softness == 0 {
		softness = thlfDefaultSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1 {
		return thlfResolved{}, fmt.Errorf("media: softness must be between 0 and 1, got %v", softness)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = thlfDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return thlfResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	inkSpec := strings.TrimSpace(opts.InkColor)
	if inkSpec == "" {
		inkSpec = thlfDefaultInkColor
	}
	ink, err := thlfParseHexRGB(inkSpec)
	if err != nil {
		return thlfResolved{}, fmt.Errorf("media: invalid ink color: %w", err)
	}

	paperSpec := strings.TrimSpace(opts.PaperColor)
	if paperSpec == "" {
		paperSpec = thlfDefaultPaperColor
	}
	paper, err := thlfParseHexRGB(paperSpec)
	if err != nil {
		return thlfResolved{}, fmt.Errorf("media: invalid paper color: %w", err)
	}

	return thlfResolved{
		mode:     mode,
		shape:    shape,
		cellSize: cellSize,
		angle:    angle,
		contrast: contrast,
		softness: softness,
		mix:      mix,
		ink:      ink,
		paper:    paper,
		invert:   opts.Invert,
	}, nil
}

func thlfParseHexRGB(spec string) (thlfRGB, error) {
	trimmed := strings.TrimSpace(spec)
	hexStr := strings.TrimPrefix(trimmed, "#")
	if len(hexStr) != 6 {
		return thlfRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", spec)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return thlfRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", spec)
	}
	return thlfRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func thlfCellCoords(s thlfScreen, px, py, cellSize float64) (lu, lv, cx, cy float64) {
	u := px*s.cosA + py*s.sinA
	v := -px*s.sinA + py*s.cosA

	cu := math.Floor(u / cellSize)
	cv := math.Floor(v / cellSize)

	uCenter := (cu + 0.5) * cellSize
	vCenter := (cv + 0.5) * cellSize

	lu = (u - uCenter) / cellSize
	lv = (v - vCenter) / cellSize

	cx = uCenter*s.cosA - vCenter*s.sinA
	cy = uCenter*s.sinA + vCenter*s.cosA
	return lu, lv, cx, cy
}

func thlfSampleBilinear(in *image.NRGBA, w, h int, x, y float64) (r, g, b float64) {
	sx := x - 0.5
	sy := y - 0.5
	if sx < 0 {
		sx = 0
	} else if sx > float64(w-1) {
		sx = float64(w - 1)
	}
	if sy < 0 {
		sy = 0
	} else if sy > float64(h-1) {
		sy = float64(h - 1)
	}

	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	x1 := x0 + 1
	y1 := y0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	if y1 >= h {
		y1 = h - 1
	}

	fx := sx - float64(x0)
	fy := sy - float64(y0)
	w00 := (1.0 - fx) * (1.0 - fy)
	w10 := fx * (1.0 - fy)
	w01 := (1.0 - fx) * fy
	w11 := fx * fy

	o00 := y0*in.Stride + x0*4
	o10 := y0*in.Stride + x1*4
	o01 := y1*in.Stride + x0*4
	o11 := y1*in.Stride + x1*4

	const inv255 = 1.0 / 255.0
	r = (float64(in.Pix[o00+0])*w00 + float64(in.Pix[o10+0])*w10 + float64(in.Pix[o01+0])*w01 + float64(in.Pix[o11+0])*w11) * inv255
	g = (float64(in.Pix[o00+1])*w00 + float64(in.Pix[o10+1])*w10 + float64(in.Pix[o01+1])*w01 + float64(in.Pix[o11+1])*w11) * inv255
	b = (float64(in.Pix[o00+2])*w00 + float64(in.Pix[o10+2])*w10 + float64(in.Pix[o01+2])*w01 + float64(in.Pix[o11+2])*w11) * inv255
	return r, g, b
}

func thlfLuminance(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func thlfApplyContrast(v, contrast float64) float64 {
	return mediatexpack.Clamp01((v-0.5)*contrast + 0.5)
}

func thlfPlateCoverage(in *image.NRGBA, w, h int, s thlfScreen, px, py, cellSize float64, shape string, contrast float64, invert bool, edge float64, channel int) float64 {
	lu, lv, cx, cy := thlfCellCoords(s, px, py, cellSize)
	sr, sg, sb := thlfSampleBilinear(in, w, h, cx, cy)
	sr = thlfApplyContrast(sr, contrast)
	sg = thlfApplyContrast(sg, contrast)
	sb = thlfApplyContrast(sb, contrast)
	if invert {
		sr = 1.0 - sr
		sg = 1.0 - sg
		sb = 1.0 - sb
	}
	c, m, y, k := thlfRGBToCMYK(sr, sg, sb)
	var tone float64
	switch channel {
	case 0:
		tone = c
	case 1:
		tone = m
	case 2:
		tone = y
	default:
		tone = k
	}
	return thlfDotCoverage(shape, lu, lv, tone, edge)
}

func thlfRGBToCMYK(r, g, b float64) (c, m, y, k float64) {
	maxRGB := math.Max(r, math.Max(g, b))
	k = 1.0 - maxRGB
	if maxRGB <= 1e-9 {
		return 0, 0, 0, 1
	}
	inv := 1.0 / maxRGB
	c = mediatexpack.Clamp01((maxRGB - r) * inv)
	m = mediatexpack.Clamp01((maxRGB - g) * inv)
	y = mediatexpack.Clamp01((maxRGB - b) * inv)
	return c, m, y, mediatexpack.Clamp01(k)
}

func thlfDotCoverage(shape string, lu, lv, tone, edge float64) float64 {
	tone = mediatexpack.Clamp01(tone)
	if tone <= 1e-6 {
		return 0.0
	}
	if tone >= 1.0-1e-6 {
		return 1.0
	}

	var sdf float64
	switch shape {
	case TexHalftoneShapeCircle:
		dist := math.Hypot(lu, lv)
		radius := math.Sqrt(tone) * (math.Sqrt2 * 0.5)
		sdf = dist - radius
	case TexHalftoneShapeDiamond:
		dist := math.Abs(lu) + math.Abs(lv)
		radius := math.Sqrt(tone)
		sdf = dist - radius
	case TexHalftoneShapeLine:
		dist := math.Abs(lv)
		radius := 0.5 * tone
		sdf = dist - radius
	case TexHalftoneShapeSquare:
		dist := math.Max(math.Abs(lu), math.Abs(lv))
		radius := 0.5 * math.Sqrt(tone)
		sdf = dist - radius
	}

	return 1.0 - thlfSmoothstep(-edge, edge, sdf)
}

func thlfSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0.0
		}
		return 1.0
	}
	t := mediatexpack.Clamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func thlfRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
