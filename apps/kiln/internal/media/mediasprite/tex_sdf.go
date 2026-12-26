package mediasprite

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported mask source channels and distance output modes for BakeTexSDF.
const (
	TexSDFChannelAlpha = "alpha"
	TexSDFChannelLuma  = "luma"
	TexSDFChannelR     = "r"
	TexSDFChannelG     = "g"
	TexSDFChannelB     = "b"

	TexSDFModeSigned   = "signed"
	TexSDFModeUnsigned = "unsigned"
	TexSDFModeInner    = "inner"
)

const tsdfInf = 1e20

// TexSDFOptions configures BakeTexSDF and BakeTexSDFFile.
// Use DefaultTexSDFOptions when overriding Threshold to 0; a bare zero-value
// TexSDFOptions{} applies all defaults (Channel="alpha", Mode="signed",
// Threshold=0.5, Spread=16.0, Invert=false, Tileable=false, AlphaCopy=false).
type TexSDFOptions struct {
	Channel      string
	Mode         string
	Threshold    float64
	ThresholdSet bool
	Spread       float64
	SpreadSet    bool
	Invert       bool
	Tileable     bool
	AlphaCopy    bool
}

// DefaultTexSDFOptions returns SDF baking options with all defaults explicitly set.
func DefaultTexSDFOptions() TexSDFOptions {
	return TexSDFOptions{
		Channel:      TexSDFChannelAlpha,
		Mode:         TexSDFModeSigned,
		Threshold:    0.5,
		ThresholdSet: true,
		Spread:       16.0,
		SpreadSet:    true,
		Invert:       false,
		Tileable:     false,
		AlphaCopy:    false,
	}
}

// TexSDFReport summarizes a completed 2D Signed Distance Field bake.
type TexSDFReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Channel        string  `json:"channel"`
	Mode           string  `json:"mode"`
	Threshold      float64 `json:"threshold"`
	Spread         float64 `json:"spread"`
	Invert         bool    `json:"invert"`
	Tileable       bool    `json:"tileable"`
	AlphaCopy      bool    `json:"alphaCopy"`
	InsideFraction float64 `json:"insideFraction"`
	MeanSDF        float64 `json:"meanSDF"`
	MinSDF         float64 `json:"minSDF"`
	MaxSDF         float64 `json:"maxSDF"`
}

type tsdfResolved struct {
	channel   string
	mode      string
	threshold float64
	spread    float64
	invert    bool
	tileable  bool
	alphaCopy bool
}

// BakeTexSDF computes an exact O(W*H) 2D Signed Distance Field texture from src
// using the separable Felzenszwalb-Huttenlocher squared Euclidean distance transform.
func BakeTexSDF(src image.Image, opts TexSDFOptions) (*image.NRGBA, TexSDFReport, error) {
	if src == nil {
		return nil, TexSDFReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSDFReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsdfResolveOptions(opts)
	if err != nil {
		return nil, TexSDFReport{}, err
	}

	n := w * h
	inside := make([]bool, n)
	insideCount := 0
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			v := tsdfSampleChannel(in.Pix, po, cfg.channel)
			isIn := v >= cfg.threshold
			if cfg.invert {
				isIn = !isIn
			}
			inside[row+x] = isIn
			if isIn {
				insideCount++
			}
		}
	}

	var distOutSq, distInSq []float64
	if cfg.mode == TexSDFModeSigned || cfg.mode == TexSDFModeUnsigned {
		fOut := make([]float64, n)
		for i := range n {
			if inside[i] {
				fOut[i] = 0
			} else {
				fOut[i] = tsdfInf
			}
		}
		distOutSq = tsdfEDT2D(fOut, w, h, cfg.tileable)
	}
	if cfg.mode == TexSDFModeSigned || cfg.mode == TexSDFModeInner {
		fIn := make([]float64, n)
		for i := range n {
			if !inside[i] {
				fIn[i] = 0
			} else {
				fIn[i] = tsdfInf
			}
		}
		distInSq = tsdfEDT2D(fIn, w, h, cfg.tileable)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sumSDF := 0.0
	minSDF := 1.0
	maxSDF := 0.0

	invTwoSpread := 1.0 / (2.0 * cfg.spread)
	invSpread := 1.0 / cfg.spread

	for y := range h {
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			var val float64
			switch cfg.mode {
			case TexSDFModeSigned:
				dIn := math.Sqrt(distInSq[idx])
				dOut := math.Sqrt(distOutSq[idx])
				sd := dIn - dOut
				val = mediatexpack.Clamp01(0.5 + sd*invTwoSpread)
			case TexSDFModeUnsigned:
				dOut := math.Sqrt(distOutSq[idx])
				val = mediatexpack.Clamp01(1.0 - dOut*invSpread)
			case TexSDFModeInner:
				dIn := math.Sqrt(distInSq[idx])
				val = mediatexpack.Clamp01(dIn * invSpread)
			}

			q := mediatexpack.QuantizeU8(val)
			qf := float64(q) / 255.0
			sumSDF += qf
			if qf < minSDF {
				minSDF = qf
			}
			if qf > maxSDF {
				maxSDF = qf
			}

			dOff := dRow + x*4
			out.Pix[dOff+0] = q
			out.Pix[dOff+1] = q
			out.Pix[dOff+2] = q
			if cfg.alphaCopy {
				out.Pix[dOff+3] = q
			} else {
				out.Pix[dOff+3] = 255
			}
		}
	}

	report := TexSDFReport{
		Width:          w,
		Height:         h,
		Channel:        cfg.channel,
		Mode:           cfg.mode,
		Threshold:      cfg.threshold,
		Spread:         cfg.spread,
		Invert:         cfg.invert,
		Tileable:       cfg.tileable,
		AlphaCopy:      cfg.alphaCopy,
		InsideFraction: tsdfRound6(float64(insideCount) / float64(n)),
		MeanSDF:        tsdfRound6(sumSDF / float64(n)),
		MinSDF:         tsdfRound6(minSDF),
		MaxSDF:         tsdfRound6(maxSDF),
	}
	return out, report, nil
}

// BakeTexSDFFile reads a PNG or JPEG image from inPath, bakes a 2D SDF texture
// with BakeTexSDF, and atomically writes the result to outPath.
func BakeTexSDFFile(inPath, outPath string, opts TexSDFOptions) (TexSDFReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSDFReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSDFReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsdfResolveOptions(opts); err != nil {
		return TexSDFReport{}, err
	}
	if err := tsdfCheckOutputExt(outPath); err != nil {
		return TexSDFReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSDFReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSDFReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := BakeTexSDF(src, opts)
	if err != nil {
		return TexSDFReport{}, err
	}

	if err := tsdfWriteImage(outPath, outImg); err != nil {
		return TexSDFReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsdfResolveOptions(opts TexSDFOptions) (tsdfResolved, error) {
	channel := strings.ToLower(strings.TrimSpace(opts.Channel))
	if channel == "" {
		channel = TexSDFChannelAlpha
	}
	switch channel {
	case TexSDFChannelAlpha, TexSDFChannelLuma, TexSDFChannelR, TexSDFChannelG, TexSDFChannelB:
	default:
		return tsdfResolved{}, fmt.Errorf("media: channel must be %q, %q, %q, %q, or %q, got %q",
			TexSDFChannelAlpha, TexSDFChannelLuma, TexSDFChannelR, TexSDFChannelG, TexSDFChannelB, opts.Channel)
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexSDFModeSigned
	}
	switch mode {
	case TexSDFModeSigned, TexSDFModeUnsigned, TexSDFModeInner:
	default:
		return tsdfResolved{}, fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexSDFModeSigned, TexSDFModeUnsigned, TexSDFModeInner, opts.Mode)
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = 0.5
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return tsdfResolved{}, fmt.Errorf("media: threshold must be between 0 and 1, got %v", threshold)
	}

	spread := opts.Spread
	if !opts.SpreadSet && spread == 0 {
		spread = 16.0
	}
	if math.IsNaN(spread) || math.IsInf(spread, 0) || spread <= 0 {
		return tsdfResolved{}, fmt.Errorf("media: spread must be greater than 0, got %v", spread)
	}

	return tsdfResolved{
		channel:   channel,
		mode:      mode,
		threshold: threshold,
		spread:    spread,
		invert:    opts.Invert,
		tileable:  opts.Tileable,
		alphaCopy: opts.AlphaCopy,
	}, nil
}

func tsdfSampleChannel(pix []uint8, off int, channel string) float64 {
	switch channel {
	case TexSDFChannelAlpha:
		return float64(pix[off+3]) / 255.0
	case TexSDFChannelLuma:
		r := float64(pix[off+0]) / 255.0
		g := float64(pix[off+1]) / 255.0
		b := float64(pix[off+2]) / 255.0
		return 0.2126*r + 0.7152*g + 0.0722*b
	case TexSDFChannelR:
		return float64(pix[off+0]) / 255.0
	case TexSDFChannelG:
		return float64(pix[off+1]) / 255.0
	case TexSDFChannelB:
		return float64(pix[off+2]) / 255.0
	default:
		return float64(pix[off+3]) / 255.0
	}
}

// tsdfEDT2D computes the exact 2D squared Euclidean distance transform in O(w*h)
// time via separable 1D Felzenszwalb-Huttenlocher parabolic lower envelopes.
// When tileable is true, each 1D pass evaluates periodic toroidal distances.
func tsdfEDT2D(f []float64, w, h int, tileable bool) []float64 {
	tmp := make([]float64, w*h)
	out := make([]float64, w*h)

	maxDim := max(w, h)
	bufLen := maxDim
	if tileable {
		bufLen = maxDim * 3
	}

	v := make([]int, bufLen)
	z := make([]float64, bufLen+1)
	inBuf := make([]float64, bufLen)
	outBuf := make([]float64, bufLen)

	// Horizontal pass across rows.
	for y := range h {
		row := y * w
		if tileable {
			tsdfEDT1DPeriodic(f[row:row+w], tmp[row:row+w], w, inBuf, outBuf, v, z)
		} else {
			tsdfEDT1D(f[row:row+w], tmp[row:row+w], w, v, z)
		}
	}

	// Vertical pass across columns.
	colIn := make([]float64, h)
	colOut := make([]float64, h)
	for x := range w {
		for y := range h {
			colIn[y] = tmp[y*w+x]
		}
		if tileable {
			tsdfEDT1DPeriodic(colIn, colOut, h, inBuf, outBuf, v, z)
		} else {
			tsdfEDT1D(colIn, colOut, h, v, z)
		}
		for y := range h {
			out[y*w+x] = colOut[y]
		}
	}

	return out
}

// tsdfEDT1DPeriodic computes the exact 1D periodic (toroidal) squared Euclidean
// distance transform of length n by tiling the input 3x and extracting the center period.
func tsdfEDT1DPeriodic(src, dst []float64, n int, inBuf, outBuf []float64, v []int, z []float64) {
	m := 3 * n
	copy(inBuf[0:n], src[:n])
	copy(inBuf[n:2*n], src[:n])
	copy(inBuf[2*n:m], src[:n])
	tsdfEDT1D(inBuf[:m], outBuf[:m], m, v, z)
	copy(dst[:n], outBuf[n:2*n])
}

// tsdfEDT1D computes the exact 1D squared Euclidean distance transform
// dst[p] = min_q ((p - q)^2 + src[q]) in O(n) time (Felzenszwalb & Huttenlocher, 2012).
func tsdfEDT1D(src, dst []float64, n int, v []int, z []float64) {
	k := -1
	for q := range n {
		fq := src[q]
		if fq >= tsdfInf {
			continue
		}
		if k < 0 {
			k = 0
			v[0] = q
			z[0] = math.Inf(-1)
			z[1] = math.Inf(1)
			continue
		}
		qf := float64(q)
		q2 := qf * qf
		var s float64
		for {
			vk := v[k]
			vkf := float64(vk)
			s = ((fq + q2) - (src[vk] + vkf*vkf)) / (2.0 * (qf - vkf))
			if s <= z[k] {
				k--
			} else {
				break
			}
		}
		k++
		v[k] = q
		z[k] = s
		z[k+1] = math.Inf(1)
	}

	if k < 0 {
		for p := range n {
			dst[p] = tsdfInf
		}
		return
	}

	k = 0
	for p := range n {
		pf := float64(p)
		for z[k+1] < pf {
			k++
		}
		vk := v[k]
		d := pf - float64(vk)
		dst[p] = d*d + src[vk]
	}
}

func tsdfCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tsdfWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func tsdfRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
