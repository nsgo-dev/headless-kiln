package mediatexheight2normal

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexGammaOp names a color-space or transfer-function operation supported by ConvertTextureGamma.
type TexGammaOp string

const (
	TexGammaSRGBToLinear TexGammaOp = "srgb-to-linear"
	TexGammaLinearToSRGB TexGammaOp = "linear-to-srgb"
	TexGammaPow          TexGammaOp = "pow"
	TexGammaExposure     TexGammaOp = "exposure"
	TexGammaLuma         TexGammaOp = "luma"
	TexGammaRec709ToSRGB TexGammaOp = "rec709-to-srgb"
)

// ListTexGammaOps returns all supported transfer-function operations in deterministic order.
func ListTexGammaOps() []TexGammaOp {
	return []TexGammaOp{
		TexGammaSRGBToLinear,
		TexGammaLinearToSRGB,
		TexGammaPow,
		TexGammaExposure,
		TexGammaLuma,
		TexGammaRec709ToSRGB,
	}
}

// ParseTexGammaOp parses a color-space or transfer-function operation name.
func ParseTexGammaOp(s string) (TexGammaOp, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case string(TexGammaSRGBToLinear):
		return TexGammaSRGBToLinear, nil
	case string(TexGammaLinearToSRGB):
		return TexGammaLinearToSRGB, nil
	case string(TexGammaPow):
		return TexGammaPow, nil
	case string(TexGammaExposure):
		return TexGammaExposure, nil
	case string(TexGammaLuma), "rgb-to-luma":
		return TexGammaLuma, nil
	case string(TexGammaRec709ToSRGB):
		return TexGammaRec709ToSRGB, nil
	default:
		return "", fmt.Errorf("unknown texgamma op %q (want srgb-to-linear, linear-to-srgb, pow, exposure, luma or rec709-to-srgb)", s)
	}
}

// TexGammaOptions configures ConvertTextureGamma and ConvertTextureGammaFile.
// Use DefaultTexGammaOptions when overriding PreserveAlpha to false or Gamma explicitly;
// a bare zero-value struct defaults to Op=srgb-to-linear, Gamma=2.2, EV=0.0, and PreserveAlpha=true.
type TexGammaOptions struct {
	Op               TexGammaOp
	Gamma            float64
	GammaSet         bool
	EV               float64
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultTexGammaOptions returns color-space conversion options with all defaults explicitly set.
func DefaultTexGammaOptions() TexGammaOptions {
	return TexGammaOptions{
		Op:               TexGammaSRGBToLinear,
		Gamma:            2.2,
		GammaSet:         true,
		EV:               0.0,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexGammaReport summarizes a completed color-space or transfer-function conversion pass.
type TexGammaReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Op             string  `json:"op"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
}

type tgamResolved struct {
	op            TexGammaOp
	gamma         float64
	ev            float64
	preserveAlpha bool
}

// ConvertTextureGamma applies a deterministic color-space or transfer-function conversion to src.
func ConvertTextureGamma(src image.Image, opts TexGammaOptions) (*image.NRGBA, TexGammaReport, error) {
	if src == nil {
		return nil, TexGammaReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexGammaReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tgamResolveOptions(opts)
	if err != nil {
		return nil, TexGammaReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Precompute 256-entry LUT for per-channel scalar ops so conversion is fast and exact.
	var lut [256]uint8
	useLUT := cfg.op != TexGammaLuma
	if useLUT {
		evScale := math.Exp2(cfg.ev)
		for i := range 256 {
			c := float64(i) / 255.0
			var v float64
			switch cfg.op {
			case TexGammaSRGBToLinear:
				v = tgamSRGBToLinear(c)
			case TexGammaLinearToSRGB:
				v = tgamLinearToSRGB(c)
			case TexGammaPow:
				v = math.Pow(tgamClamp01(c), cfg.gamma)
			case TexGammaExposure:
				v = tgamLinearToSRGB(tgamClamp01(tgamSRGBToLinear(c) * evScale))
			case TexGammaRec709ToSRGB:
				v = tgamLinearToSRGB(tgamRec709ToLinear(c))
			}
			lut[i] = tgamQuantizeU8(v)
		}
	}

	var sumLumaBefore, sumLumaAfter float64
	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			qo := do + x*4

			r0 := in.Pix[po+0]
			g0 := in.Pix[po+1]
			b0 := in.Pix[po+2]
			a0 := in.Pix[po+3]

			rf := float64(r0) / 255.0
			gf := float64(g0) / 255.0
			bf := float64(b0) / 255.0
			sumLumaBefore += tgamLuma(rf, gf, bf)

			var qr, qg, qb uint8
			if useLUT {
				qr = lut[r0]
				qg = lut[g0]
				qb = lut[b0]
			} else {
				yv := tgamQuantizeU8(tgamLuma(rf, gf, bf))
				qr, qg, qb = yv, yv, yv
			}

			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			if cfg.preserveAlpha {
				out.Pix[qo+3] = a0
			} else {
				out.Pix[qo+3] = 255
			}

			sumLumaAfter += tgamLuma(float64(qr)/255.0, float64(qg)/255.0, float64(qb)/255.0)
		}
	}

	n := float64(w * h)
	report := TexGammaReport{
		Op:             string(cfg.op),
		Width:          w,
		Height:         h,
		MeanLumaBefore: sumLumaBefore / n,
		MeanLumaAfter:  sumLumaAfter / n,
	}
	return out, report, nil
}

// ConvertTextureGammaFile reads a PNG or JPEG image from inPath, applies ConvertTextureGamma,
// and atomically writes the resulting PNG or JPEG to outPath.
func ConvertTextureGammaFile(inPath, outPath string, opts TexGammaOptions) (TexGammaReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexGammaReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexGammaReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tgamResolveOptions(opts); err != nil {
		return TexGammaReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexGammaReport{}, fmt.Errorf("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexGammaReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexGammaReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ConvertTextureGamma(src, opts)
	if err != nil {
		return TexGammaReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexGammaReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, outImg)
	}
	if err != nil {
		return TexGammaReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgamResolveOptions(opts TexGammaOptions) (tgamResolved, error) {
	op := opts.Op
	if strings.TrimSpace(string(op)) == "" {
		op = TexGammaSRGBToLinear
	} else {
		var err error
		op, err = ParseTexGammaOp(string(op))
		if err != nil {
			return tgamResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	gamma := opts.Gamma
	if !opts.GammaSet && gamma == 0 {
		gamma = 2.2
	}
	if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma < 0.05 || gamma > 10.0 {
		return tgamResolved{}, fmt.Errorf("media: gamma must be between 0.05 and 10.0, got %v", gamma)
	}

	ev := opts.EV
	if math.IsNaN(ev) || math.IsInf(ev, 0) || ev < -10.0 || ev > 10.0 {
		return tgamResolved{}, fmt.Errorf("media: ev must be between -10 and 10, got %v", ev)
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	return tgamResolved{
		op:            op,
		gamma:         gamma,
		ev:            ev,
		preserveAlpha: preserveAlpha,
	}, nil
}

// tgamSRGBToLinear applies the exact IEC 61966-2-1 sRGB EOTF (sRGB -> linear).
func tgamSRGBToLinear(c float64) float64 {
	c = tgamClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// tgamLinearToSRGB applies the exact IEC 61966-2-1 inverse sRGB EOTF (linear -> sRGB).
func tgamLinearToSRGB(l float64) float64 {
	l = tgamClamp01(l)
	if l <= 0.0031308 {
		return 12.92 * l
	}
	return 1.055*math.Pow(l, 1.0/2.4) - 0.055
}

// tgamRec709ToLinear applies the inverse ITU-R BT.709 OETF (Rec.709 -> linear).
func tgamRec709ToLinear(v float64) float64 {
	v = tgamClamp01(v)
	if v < 0.081 {
		return v / 4.5
	}
	return math.Pow((v+0.099)/1.099, 1.0/0.45)
}

func tgamLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tgamClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tgamQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
