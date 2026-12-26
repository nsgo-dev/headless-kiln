package mediatexthatch

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported color-space and tone-mapping modes for TexSRGB and TexSRGBFile.
const (
	TexSRGBModeToLinear = "to-linear"
	TexSRGBModeToSRGB   = "to-srgb"
	TexSRGBModeGamma    = "gamma"
	TexSRGBModeACES     = "aces"
	TexSRGBModeReinhard = "reinhard"
	// TexSRGBModeExposure scales sRGB colours by 2^Exposure in linear light and encodes them as sRGB again.
	TexSRGBModeExposure = "exposure"
	// TexSRGBModeRec709 re-encodes colours stored with the Rec.709 camera curve as sRGB.
	TexSRGBModeRec709 = "rec709-to-srgb"
)

// TexSRGBModes returns the modes in the order help lists them.
func TexSRGBModes() []string {
	return []string{TexSRGBModeToLinear, TexSRGBModeToSRGB, TexSRGBModeGamma, TexSRGBModeExposure, TexSRGBModeRec709, TexSRGBModeACES, TexSRGBModeReinhard}
}

const (
	tsrgDefaultGamma    = 2.2
	tsrgDefaultExposure = 0.0
	tsrgMinExposure     = -10.0
	tsrgMaxExposure     = 10.0
)

// TexSRGBOptions configures TexSRGB and TexSRGBFile.
// Start from DefaultTexSRGBOptions when overriding individual fields.
type TexSRGBOptions struct {
	Mode        string
	Gamma       float64
	Exposure    float64
	AffectAlpha bool
	// OpaqueAlpha drops the alpha channel, writing 255 in its place; it excludes AffectAlpha.
	OpaqueAlpha bool
}

// DefaultTexSRGBOptions returns sRGB/linear conversion options with defaults set.
func DefaultTexSRGBOptions() TexSRGBOptions {
	return TexSRGBOptions{
		Mode:        TexSRGBModeToLinear,
		Gamma:       tsrgDefaultGamma,
		Exposure:    tsrgDefaultExposure,
		AffectAlpha: false,
	}
}

// TexSRGBReport summarizes a completed color-space, gamma, or tone-mapping pass.
type TexSRGBReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Gamma          float64 `json:"gamma"`
	Exposure       float64 `json:"exposure"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
}

type tsrgResolved struct {
	mode        string
	gamma       float64
	exposure    float64
	affectAlpha bool
	opaqueAlpha bool
}

// TexSRGB converts img between IEC 61966-2-1 sRGB and linear light, applies a custom power curve (out = c^Gamma), changes the exposure of an sRGB image in linear light, re-encodes Rec.709 as sRGB, or applies Narkowicz ACES Filmic or Reinhard tone mapping in linear space (scaled by 2^Exposure) followed by sRGB encoding. Alpha is preserved untouched unless opts.AffectAlpha or opts.OpaqueAlpha is true.
func TexSRGB(img image.Image, opts TexSRGBOptions) (*image.NRGBA, TexSRGBReport, error) {
	if img == nil {
		return nil, TexSRGBReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSRGBReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsrgResolveOptions(opts)
	if err != nil {
		return nil, TexSRGBReport{}, err
	}

	lut := tsrgBuildLUT(cfg)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	sumBefore := 0.0
	sumAfter := 0.0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			sr := in.Pix[sOff+0]
			sg := in.Pix[sOff+1]
			sb := in.Pix[sOff+2]
			sa := in.Pix[sOff+3]

			dr := lut[sr]
			dg := lut[sg]
			db := lut[sb]
			da := sa
			if cfg.affectAlpha {
				da = lut[sa]
			} else if cfg.opaqueAlpha {
				da = 255
			}

			out.Pix[dOff+0] = dr
			out.Pix[dOff+1] = dg
			out.Pix[dOff+2] = db
			out.Pix[dOff+3] = da

			sumBefore += tsrgLuma(sr, sg, sb)
			sumAfter += tsrgLuma(dr, dg, db)
		}
	}

	n := float64(w * h)
	report := TexSRGBReport{
		Width:          w,
		Height:         h,
		Mode:           cfg.mode,
		Gamma:          cfg.gamma,
		Exposure:       cfg.exposure,
		MeanLumaBefore: tsrgRound6(sumBefore / n),
		MeanLumaAfter:  tsrgRound6(sumAfter / n),
	}
	return out, report, nil
}

// TexSRGBFile reads an input image from inPath, applies TexSRGB, and writes the 8-bit PNG or JPEG result to outPath.
func TexSRGBFile(inPath, outPath string, opts TexSRGBOptions) (TexSRGBReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSRGBReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSRGBReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsrgResolveOptions(opts); err != nil {
		return TexSRGBReport{}, err
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexSRGBReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSRGBReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSRGBReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexSRGB(src, opts)
	if err != nil {
		return TexSRGBReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSRGBReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if ext == ".png" {
		err = mediaexr.WritePNG(outPath, outImg)
	} else {
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	}
	if err != nil {
		return TexSRGBReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsrgResolveOptions(opts TexSRGBOptions) (tsrgResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexSRGBModeToLinear
	}
	if !slices.Contains(TexSRGBModes(), mode) {
		return tsrgResolved{}, fmt.Errorf("media: mode must be one of %s, got %q", strings.Join(TexSRGBModes(), ", "), opts.Mode)
	}
	if opts.AffectAlpha && opts.OpaqueAlpha {
		return tsrgResolved{}, fmt.Errorf("media: the alpha channel is either transformed or dropped, not both")
	}

	if math.IsNaN(opts.Gamma) || math.IsInf(opts.Gamma, 0) || opts.Gamma <= 0 {
		return tsrgResolved{}, fmt.Errorf("media: gamma must be > 0, got %v", opts.Gamma)
	}
	if math.IsNaN(opts.Exposure) || math.IsInf(opts.Exposure, 0) || opts.Exposure < tsrgMinExposure || opts.Exposure > tsrgMaxExposure {
		return tsrgResolved{}, fmt.Errorf("media: exposure must be in [%g, %g], got %v", tsrgMinExposure, tsrgMaxExposure, opts.Exposure)
	}

	return tsrgResolved{
		mode:        mode,
		gamma:       opts.Gamma,
		exposure:    opts.Exposure,
		affectAlpha: opts.AffectAlpha,
		opaqueAlpha: opts.OpaqueAlpha,
	}, nil
}

func tsrgBuildLUT(cfg tsrgResolved) [256]uint8 {
	var lut [256]uint8
	expScale := math.Exp2(cfg.exposure)
	for i := range 256 {
		c := float64(i) / 255.0
		var v float64
		switch cfg.mode {
		case TexSRGBModeToLinear:
			v = tsrgSRGBToLinear(c)
		case TexSRGBModeToSRGB:
			v = tsrgLinearToSRGB(c)
		case TexSRGBModeGamma:
			v = tsrgApplyGamma(c, cfg.gamma)
		case TexSRGBModeExposure:
			v = tsrgLinearToSRGB(mediatexpack.Clamp01(tsrgSRGBToLinear(c) * expScale))
		case TexSRGBModeRec709:
			v = tsrgLinearToSRGB(tsrgRec709ToLinear(c))
		case TexSRGBModeACES:
			v = tsrgLinearToSRGB(tsrgACESFilmic(c * expScale))
		case TexSRGBModeReinhard:
			v = tsrgLinearToSRGB(tsrgReinhard(c * expScale))
		}
		lut[i] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v))
	}
	return lut
}

// tsrgSRGBToLinear applies the IEC 61966-2-1 sRGB EOTF (sRGB -> linear light).
func tsrgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// tsrgLinearToSRGB applies the IEC 61966-2-1 inverse EOTF (linear light -> sRGB).
func tsrgLinearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

// tsrgRec709ToLinear applies the inverse ITU-R BT.709 OETF (Rec.709 -> linear light).
func tsrgRec709ToLinear(c float64) float64 {
	if c < 0.081 {
		return c / 4.5
	}
	return math.Pow((c+0.099)/1.099, 1.0/0.45)
}

// tsrgApplyGamma applies the explicit power curve out = c^gamma.
func tsrgApplyGamma(c, gamma float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	return math.Pow(c, gamma)
}

// tsrgACESFilmic applies Krzysztof Narkowicz's ACES Filmic tone-mapping curve.
func tsrgACESFilmic(x float64) float64 {
	const (
		a = 2.51
		b = 0.03
		c = 2.43
		d = 0.59
		e = 0.14
	)
	return mediatexpack.Clamp01((x * (a*x + b)) / (x*(c*x+d) + e))
}

// tsrgReinhard applies the Reinhard global tone-mapping operator x / (1 + x).
func tsrgReinhard(x float64) float64 {
	if x <= 0 {
		return 0
	}
	return x / (1.0 + x)
}

func tsrgLuma(r, g, b uint8) float64 {
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
}

func tsrgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
