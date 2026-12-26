package mediatexdelight

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	tcrtDefaultCurvature     = 0.15
	tcrtDefaultScanlines     = 0.35
	tcrtDefaultScanlinePitch = 2.0
	tcrtDefaultPhosphor      = 0.2
	tcrtDefaultChromatic     = 1.5
	tcrtDefaultVignette      = 0.3
	tcrtDefaultBrightness    = 1.15
)

// TexCRTOptions configures TexCRT and TexCRTFile.
// Use DefaultTexCRTOptions as a starting point when overriding individual fields.
type TexCRTOptions struct {
	Curvature     float64
	Scanlines     float64
	ScanlinePitch float64
	Phosphor      float64
	Chromatic     float64
	Vignette      float64
	Brightness    float64
}

// DefaultTexCRTOptions returns retro arcade CRT post-processing defaults.
func DefaultTexCRTOptions() TexCRTOptions {
	return TexCRTOptions{
		Curvature:     tcrtDefaultCurvature,
		Scanlines:     tcrtDefaultScanlines,
		ScanlinePitch: tcrtDefaultScanlinePitch,
		Phosphor:      tcrtDefaultPhosphor,
		Chromatic:     tcrtDefaultChromatic,
		Vignette:      tcrtDefaultVignette,
		Brightness:    tcrtDefaultBrightness,
	}
}

// TexCRTReport summarizes a completed retro CRT post-processing pass.
type TexCRTReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Curvature      float64 `json:"curvature"`
	Scanlines      float64 `json:"scanlines"`
	ScanlinePitch  float64 `json:"scanlinePitch"`
	Phosphor       float64 `json:"phosphor"`
	Chromatic      float64 `json:"chromatic"`
	Vignette       float64 `json:"vignette"`
	Brightness     float64 `json:"brightness"`
	BezelPixels    int     `json:"bezelPixels"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
}

// TexCRT applies retro arcade CRT barrel curvature, horizontal scanlines, RGB
// phosphor aperture grille modulation, horizontal radial chromatic aberration,
// corner vignette, and brightness compensation to img, returning an opaque
// 8-bit NRGBA image and summary metrics.
func TexCRT(img image.Image, opts TexCRTOptions) (*image.NRGBA, TexCRTReport, error) {
	if img == nil {
		return nil, TexCRTReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexCRTReport{}, fmt.Errorf("media: input image is empty")
	}
	if err := tcrtValidateOptions(opts); err != nil {
		return nil, TexCRTReport{}, err
	}

	meanBefore := tcrtMeanLuma(in)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	maxX := float64(w - 1)
	maxY := float64(h - 1)
	curveK := opts.Curvature * 0.5
	twoPiOverPitch := 2.0 * math.Pi / opts.ScanlinePitch
	bezelPixels := 0

	for y := range h {
		v := 0.5
		if h > 1 {
			v = float64(y) / maxY
		}
		cy := v*2.0 - 1.0
		cy2 := cy * cy
		dRow := y * out.Stride

		for x := range w {
			u := 0.5
			if w > 1 {
				u = float64(x) / maxX
			}
			cx := u*2.0 - 1.0
			cx2 := cx * cx

			wx := cx * (1.0 + curveK*cy2)
			wy := cy * (1.0 + curveK*cx2)

			wu := (wx + 1.0) * 0.5
			wv := (wy + 1.0) * 0.5

			dOff := dRow + x*4
			if wu < 0.0 || wu > 1.0 || wv < 0.0 || wv > 1.0 {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 255
				bezelPixels++
				continue
			}

			sx := wu * maxX
			sy := wv * maxY

			var r, g, b float64
			if opts.Chromatic == 0 {
				r, g, b = tcrtBilinearRGB(in, sx, sy)
			} else {
				rNorm := math.Min(1.0, math.Hypot(cx, cy))
				shift := opts.Chromatic * (0.25 + 0.75*rNorm)
				r, _, _ = tcrtBilinearRGB(in, sx+shift, sy)
				_, g, _ = tcrtBilinearRGB(in, sx, sy)
				_, _, b = tcrtBilinearRGB(in, sx-shift, sy)
			}

			scanFactor := 1.0
			if opts.Scanlines > 0 {
				wave := 0.5 - 0.5*math.Cos(twoPiOverPitch*sy)
				scanFactor = 1.0 - opts.Scanlines*wave
			}

			pr, pg, pb := 1.0, 1.0, 1.0
			if opts.Phosphor > 0 {
				att := 1.0 - opts.Phosphor
				switch x % 3 {
				case 0:
					pg, pb = att, att
				case 1:
					pr, pb = att, att
				default:
					pr, pg = att, att
				}
			}

			vigFactor := 1.0
			if opts.Vignette > 0 {
				d := 0.5 * (wx*wx + wy*wy)
				vigFactor = 1.0 - opts.Vignette*d
			}

			gain := scanFactor * vigFactor * opts.Brightness
			out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(r * pr * gain))
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(g * pg * gain))
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(b * pb * gain))
			out.Pix[dOff+3] = 255
		}
	}

	meanAfter := tcrtMeanLuma(out)

	report := TexCRTReport{
		Width:          w,
		Height:         h,
		Curvature:      opts.Curvature,
		Scanlines:      opts.Scanlines,
		ScanlinePitch:  opts.ScanlinePitch,
		Phosphor:       opts.Phosphor,
		Chromatic:      opts.Chromatic,
		Vignette:       opts.Vignette,
		Brightness:     opts.Brightness,
		BezelPixels:    bezelPixels,
		MeanLumaBefore: tcrtRound6(meanBefore),
		MeanLumaAfter:  tcrtRound6(meanAfter),
	}
	return out, report, nil
}

// TexCRTFile reads an input image from inPath, applies TexCRT, and atomically
// writes the opaque 8-bit RGBA PNG result to outPath.
func TexCRTFile(inPath, outPath string, opts TexCRTOptions) (TexCRTReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCRTReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCRTReport{}, fmt.Errorf("media: output path is empty")
	}
	if err := tcrtValidateOptions(opts); err != nil {
		return TexCRTReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexCRTReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCRTReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCRTReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexCRT(src, opts)
	if err != nil {
		return TexCRTReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCRTReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexCRTReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcrtValidateOptions(opts TexCRTOptions) error {
	if math.IsNaN(opts.Curvature) || math.IsInf(opts.Curvature, 0) || opts.Curvature < 0 || opts.Curvature > 1 {
		return fmt.Errorf("media: curvature must be in [0, 1], got %v", opts.Curvature)
	}
	if math.IsNaN(opts.Scanlines) || math.IsInf(opts.Scanlines, 0) || opts.Scanlines < 0 || opts.Scanlines > 1 {
		return fmt.Errorf("media: scanlines must be in [0, 1], got %v", opts.Scanlines)
	}
	if math.IsNaN(opts.ScanlinePitch) || math.IsInf(opts.ScanlinePitch, 0) || opts.ScanlinePitch < 1.0 {
		return fmt.Errorf("media: scanline-pitch must be >= 1.0, got %v", opts.ScanlinePitch)
	}
	if math.IsNaN(opts.Phosphor) || math.IsInf(opts.Phosphor, 0) || opts.Phosphor < 0 || opts.Phosphor > 1 {
		return fmt.Errorf("media: phosphor must be in [0, 1], got %v", opts.Phosphor)
	}
	if math.IsNaN(opts.Chromatic) || math.IsInf(opts.Chromatic, 0) || opts.Chromatic < 0 || opts.Chromatic > 16 {
		return fmt.Errorf("media: chromatic must be in [0, 16], got %v", opts.Chromatic)
	}
	if math.IsNaN(opts.Vignette) || math.IsInf(opts.Vignette, 0) || opts.Vignette < 0 || opts.Vignette > 1 {
		return fmt.Errorf("media: vignette must be in [0, 1], got %v", opts.Vignette)
	}
	if math.IsNaN(opts.Brightness) || math.IsInf(opts.Brightness, 0) || opts.Brightness <= 0 || opts.Brightness > 4 {
		return fmt.Errorf("media: brightness must be in (0, 4], got %v", opts.Brightness)
	}
	return nil
}

func tcrtBilinearRGB(src *image.NRGBA, fx, fy float64) (float64, float64, float64) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	if x0 < 0 {
		x0, tx = 0, 0
	}
	if y0 < 0 {
		y0, ty = 0, 0
	}
	x1 := x0 + 1
	y1 := y0 + 1
	if x0 >= w-1 {
		x0, x1, tx = w-1, w-1, 0
	}
	if y0 >= h-1 {
		y0, y1, ty = h-1, h-1, 0
	}

	o00 := y0*src.Stride + x0*4
	o10 := y0*src.Stride + x1*4
	o01 := y1*src.Stride + x0*4
	o11 := y1*src.Stride + x1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r := (w00*float64(src.Pix[o00+0]) + w10*float64(src.Pix[o10+0]) + w01*float64(src.Pix[o01+0]) + w11*float64(src.Pix[o11+0])) / 255.0
	g := (w00*float64(src.Pix[o00+1]) + w10*float64(src.Pix[o10+1]) + w01*float64(src.Pix[o01+1]) + w11*float64(src.Pix[o11+1])) / 255.0
	b := (w00*float64(src.Pix[o00+2]) + w10*float64(src.Pix[o10+2]) + w01*float64(src.Pix[o01+2]) + w11*float64(src.Pix[o11+2])) / 255.0
	return r, g, b
}

func tcrtMeanLuma(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			off := row + x*4
			sum += (0.2126*float64(img.Pix[off+0]) + 0.7152*float64(img.Pix[off+1]) + 0.0722*float64(img.Pix[off+2])) / 255.0
		}
	}
	return sum / float64(w*h)
}

func tcrtRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
