package mediatexfoam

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

// Supported edge-detection methods for ApplyTexEdge and ApplyTexEdgeFile.
const (
	TexEdgeMethodSobel     = "sobel"
	TexEdgeMethodScharr    = "scharr"
	TexEdgeMethodLaplacian = "laplacian"
	TexEdgeMethodDoG       = "dog"
)

// Supported output styles for ApplyTexEdge and ApplyTexEdgeFile.
const (
	TexEdgeStyleMask    = "mask"
	TexEdgeStyleInk     = "ink"
	TexEdgeStyleOverlay = "overlay"
	TexEdgeStyleAlpha   = "alpha"
)

const (
	tedgDefaultStrength  = 1.5
	tedgMinStrength      = 0.1
	tedgMaxStrength      = 20.0
	tedgDefaultThreshold = 0.0
	tedgDefaultSigma     = 1.2
	tedgMinSigma         = 0.3
	tedgMaxSigma         = 8.0
	tedgDefaultMix       = 1.0
	tedgDefaultEdgeColor = "#111111"
	tedgDefaultBgColor   = "#FFFFFF"
	tedgEdgePixelCutoff  = 0.05
)

// TexEdgeOptions configures ApplyTexEdge and ApplyTexEdgeFile.
// Use DefaultTexEdgeOptions when overriding non-zero defaults to zero or false
// (such as ColorEdges=false or Mix=0); a bare zero-value TexEdgeOptions{}
// applies all defaults (Method="sobel", Style="mask", Strength=1.5,
// Threshold=0.0, Sigma=1.2, ColorEdges=true, Wrap=false, Invert=false,
// Mix=1.0, EdgeColor="#111111", BgColor="#FFFFFF").
type TexEdgeOptions struct {
	Method        string
	Style         string
	Strength      float64
	StrengthSet   bool
	Threshold     float64
	ThresholdSet  bool
	Sigma         float64
	SigmaSet      bool
	ColorEdges    bool
	ColorEdgesSet bool
	Wrap          bool
	Invert        bool
	Mix           float64
	MixSet        bool
	EdgeColor     string
	BgColor       string
}

// DefaultTexEdgeOptions returns edge-extraction options with all defaults explicitly set.
func DefaultTexEdgeOptions() TexEdgeOptions {
	return TexEdgeOptions{
		Method:        TexEdgeMethodSobel,
		Style:         TexEdgeStyleMask,
		Strength:      tedgDefaultStrength,
		StrengthSet:   true,
		Threshold:     tedgDefaultThreshold,
		ThresholdSet:  true,
		Sigma:         tedgDefaultSigma,
		SigmaSet:      true,
		ColorEdges:    true,
		ColorEdgesSet: true,
		Wrap:          false,
		Invert:        false,
		Mix:           tedgDefaultMix,
		MixSet:        true,
		EdgeColor:     tedgDefaultEdgeColor,
		BgColor:       tedgDefaultBgColor,
	}
}

// TexEdgeReport summarizes a completed edge-extraction pass.
type TexEdgeReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	Method            string  `json:"method"`
	Style             string  `json:"style"`
	EdgePixelFraction float64 `json:"edgePixelFraction"`
	MeanStrength      float64 `json:"meanStrength"`
	PeakStrength      float64 `json:"peakStrength"`
}

type tedgRGB struct {
	r, g, b float64
}

type tedgResolved struct {
	method     string
	style      string
	strength   float64
	threshold  float64
	sigma      float64
	colorEdges bool
	wrap       bool
	invert     bool
	mix        float64
	edgeColor  tedgRGB
	bgColor    tedgRGB
}

// ApplyTexEdge extracts edge-wear masks, contour ink lines, cel-shaded overlays,
// or alpha-channel line art from src using deterministic CPU image processing.
func ApplyTexEdge(src image.Image, opts TexEdgeOptions) (*image.NRGBA, TexEdgeReport, error) {
	if src == nil {
		return nil, TexEdgeReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexEdgeReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tedgResolveOptions(opts)
	if err != nil {
		return nil, TexEdgeReport{}, err
	}

	planes := tedgExtractPlanes(in, w, h, cfg.colorEdges)
	raw := tedgDetectEdges(planes, w, h, cfg)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	n := w * h
	sumStrength := 0.0
	peakStrength := 0.0
	edgePixels := 0

	edgeR8 := mediatexpack.QuantizeU8(cfg.edgeColor.r)
	edgeG8 := mediatexpack.QuantizeU8(cfg.edgeColor.g)
	edgeB8 := mediatexpack.QuantizeU8(cfg.edgeColor.b)

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		pRow := y * w
		for x := range w {
			v := mediatexpack.Clamp01(raw[pRow+x] * cfg.strength)
			if cfg.threshold > 0 {
				if cfg.threshold >= 1.0 || v <= cfg.threshold {
					v = 0
				} else {
					v = mediatexpack.Clamp01((v - cfg.threshold) / (1.0 - cfg.threshold))
				}
			}
			if cfg.invert {
				v = 1.0 - v
			}

			sumStrength += v
			if v > peakStrength {
				peakStrength = v
			}
			if v >= tedgEdgePixelCutoff {
				edgePixels++
			}

			sOff := sRow + x*4
			dOff := dRow + x*4
			origA := in.Pix[sOff+3]

			switch cfg.style {
			case TexEdgeStyleMask:
				g := mediatexpack.QuantizeU8(v)
				out.Pix[dOff+0] = g
				out.Pix[dOff+1] = g
				out.Pix[dOff+2] = g
				out.Pix[dOff+3] = origA

			case TexEdgeStyleInk:
				r := cfg.bgColor.r*(1.0-v) + cfg.edgeColor.r*v
				g := cfg.bgColor.g*(1.0-v) + cfg.edgeColor.g*v
				b := cfg.bgColor.b*(1.0-v) + cfg.edgeColor.b*v
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(r))
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(g))
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(b))
				out.Pix[dOff+3] = origA

			case TexEdgeStyleOverlay:
				a := v * cfg.mix
				if a == 0 {
					out.Pix[dOff+0] = in.Pix[sOff+0]
					out.Pix[dOff+1] = in.Pix[sOff+1]
					out.Pix[dOff+2] = in.Pix[sOff+2]
					out.Pix[dOff+3] = origA
				} else {
					origR := float64(in.Pix[sOff+0]) / 255.0
					origG := float64(in.Pix[sOff+1]) / 255.0
					origB := float64(in.Pix[sOff+2]) / 255.0
					r := origR*(1.0-a) + cfg.edgeColor.r*a
					g := origG*(1.0-a) + cfg.edgeColor.g*a
					b := origB*(1.0-a) + cfg.edgeColor.b*a
					out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(r))
					out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(g))
					out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(b))
					out.Pix[dOff+3] = origA
				}

			case TexEdgeStyleAlpha:
				out.Pix[dOff+0] = edgeR8
				out.Pix[dOff+1] = edgeG8
				out.Pix[dOff+2] = edgeB8
				out.Pix[dOff+3] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v * (float64(origA) / 255.0)))
			}
		}
	}

	report := TexEdgeReport{
		Width:             w,
		Height:            h,
		Method:            cfg.method,
		Style:             cfg.style,
		EdgePixelFraction: tedgRound6(float64(edgePixels) / float64(n)),
		MeanStrength:      tedgRound6(sumStrength / float64(n)),
		PeakStrength:      tedgRound6(peakStrength),
	}
	return out, report, nil
}

// ApplyTexEdgeFile reads an input image from inPath, applies ApplyTexEdge,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexEdgeFile(inPath, outPath string, opts TexEdgeOptions) (TexEdgeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexEdgeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexEdgeReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tedgResolveOptions(opts); err != nil {
		return TexEdgeReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexEdgeReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexEdgeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexEdgeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexEdge(src, opts)
	if err != nil {
		return TexEdgeReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexEdgeReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexEdgeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tedgResolveOptions(opts TexEdgeOptions) (tedgResolved, error) {
	method := strings.ToLower(strings.TrimSpace(opts.Method))
	if method == "" {
		method = TexEdgeMethodSobel
	}
	switch method {
	case TexEdgeMethodSobel, TexEdgeMethodScharr, TexEdgeMethodLaplacian, TexEdgeMethodDoG:
	default:
		return tedgResolved{}, fmt.Errorf("media: method must be %q, %q, %q, or %q, got %q",
			TexEdgeMethodSobel, TexEdgeMethodScharr, TexEdgeMethodLaplacian, TexEdgeMethodDoG, opts.Method)
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = TexEdgeStyleMask
	}
	switch style {
	case TexEdgeStyleMask, TexEdgeStyleInk, TexEdgeStyleOverlay, TexEdgeStyleAlpha:
	default:
		return tedgResolved{}, fmt.Errorf("media: style must be %q, %q, %q, or %q, got %q",
			TexEdgeStyleMask, TexEdgeStyleInk, TexEdgeStyleOverlay, TexEdgeStyleAlpha, opts.Style)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tedgDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < tedgMinStrength || strength > tedgMaxStrength {
		return tedgResolved{}, fmt.Errorf("media: strength must be between %g and %g, got %v",
			tedgMinStrength, tedgMaxStrength, strength)
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = tedgDefaultThreshold
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return tedgResolved{}, fmt.Errorf("media: threshold must be between 0 and 1, got %v", threshold)
	}

	sigma := opts.Sigma
	if !opts.SigmaSet && sigma == 0 {
		sigma = tedgDefaultSigma
	}
	if math.IsNaN(sigma) || math.IsInf(sigma, 0) || sigma < tedgMinSigma || sigma > tedgMaxSigma {
		return tedgResolved{}, fmt.Errorf("media: sigma must be between %g and %g, got %v",
			tedgMinSigma, tedgMaxSigma, sigma)
	}

	colorEdges := opts.ColorEdges
	if !opts.ColorEdgesSet && !colorEdges {
		colorEdges = true
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = tedgDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return tedgResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	edgeSpec := strings.TrimSpace(opts.EdgeColor)
	if edgeSpec == "" {
		edgeSpec = tedgDefaultEdgeColor
	}
	edgeColor, err := tedgParseHexRGB(edgeSpec)
	if err != nil {
		return tedgResolved{}, fmt.Errorf("media: invalid edge color: %w", err)
	}

	bgSpec := strings.TrimSpace(opts.BgColor)
	if bgSpec == "" {
		bgSpec = tedgDefaultBgColor
	}
	bgColor, err := tedgParseHexRGB(bgSpec)
	if err != nil {
		return tedgResolved{}, fmt.Errorf("media: invalid background color: %w", err)
	}

	return tedgResolved{
		method:     method,
		style:      style,
		strength:   strength,
		threshold:  threshold,
		sigma:      sigma,
		colorEdges: colorEdges,
		wrap:       opts.Wrap,
		invert:     opts.Invert,
		mix:        mix,
		edgeColor:  edgeColor,
		bgColor:    bgColor,
	}, nil
}

func tedgParseHexRGB(spec string) (tedgRGB, error) {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return tedgRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", spec)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return tedgRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", spec)
	}
	return tedgRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tedgExtractPlanes(in *image.NRGBA, w, h int, colorEdges bool) [][]float64 {
	const inv255 = 1.0 / 255.0
	n := w * h
	if colorEdges {
		rPlane := make([]float64, n)
		gPlane := make([]float64, n)
		bPlane := make([]float64, n)
		for y := range h {
			sRow := y * in.Stride
			pRow := y * w
			for x := range w {
				sOff := sRow + x*4
				rPlane[pRow+x] = float64(in.Pix[sOff+0]) * inv255
				gPlane[pRow+x] = float64(in.Pix[sOff+1]) * inv255
				bPlane[pRow+x] = float64(in.Pix[sOff+2]) * inv255
			}
		}
		return [][]float64{rPlane, gPlane, bPlane}
	}

	lPlane := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		pRow := y * w
		for x := range w {
			sOff := sRow + x*4
			r := float64(in.Pix[sOff+0]) * inv255
			g := float64(in.Pix[sOff+1]) * inv255
			b := float64(in.Pix[sOff+2]) * inv255
			lPlane[pRow+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}
	return [][]float64{lPlane}
}

func tedgDetectEdges(planes [][]float64, w, h int, cfg tedgResolved) []float64 {
	out := make([]float64, w*h)
	switch cfg.method {
	case TexEdgeMethodSobel:
		for _, p := range planes {
			tedgAccumSobel(out, p, w, h, cfg.wrap)
		}
	case TexEdgeMethodScharr:
		for _, p := range planes {
			tedgAccumScharr(out, p, w, h, cfg.wrap)
		}
	case TexEdgeMethodLaplacian:
		for _, p := range planes {
			tedgAccumLaplacian(out, p, w, h, cfg.wrap)
		}
	case TexEdgeMethodDoG:
		k1 := tedgGaussianKernel(cfg.sigma)
		k2 := tedgGaussianKernel(cfg.sigma * 2.0)
		tmp := make([]float64, w*h)
		g1 := make([]float64, w*h)
		g2 := make([]float64, w*h)
		for _, p := range planes {
			tedgBlurSeparable(p, tmp, g1, w, h, k1, cfg.wrap)
			tedgBlurSeparable(p, tmp, g2, w, h, k2, cfg.wrap)
			for i := range out {
				d := math.Abs(g1[i] - g2[i])
				if d < 1e-12 {
					d = 0
				} else {
					d *= 4.0
				}
				if d > out[i] {
					out[i] = d
				}
			}
		}
	}
	return out
}

func tedgIndex(v, limit int, wrap bool) int {
	if wrap {
		r := v % limit
		if r < 0 {
			r += limit
		}
		return r
	}
	if v < 0 {
		return 0
	}
	if v >= limit {
		return limit - 1
	}
	return v
}

func tedgAccumSobel(dst, src []float64, w, h int, wrap bool) {
	for y := range h {
		ym := tedgIndex(y-1, h, wrap) * w
		y0 := y * w
		yp := tedgIndex(y+1, h, wrap) * w
		for x := range w {
			xm := tedgIndex(x-1, w, wrap)
			xp := tedgIndex(x+1, w, wrap)

			tl := src[ym+xm]
			tc := src[ym+x]
			tr := src[ym+xp]
			ml := src[y0+xm]
			mr := src[y0+xp]
			bl := src[yp+xm]
			bc := src[yp+x]
			br := src[yp+xp]

			gx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			gy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)
			mag := math.Hypot(gx, gy) * 0.25
			if mag < 1e-12 {
				mag = 0
			}
			idx := y0 + x
			if mag > dst[idx] {
				dst[idx] = mag
			}
		}
	}
}

func tedgAccumScharr(dst, src []float64, w, h int, wrap bool) {
	for y := range h {
		ym := tedgIndex(y-1, h, wrap) * w
		y0 := y * w
		yp := tedgIndex(y+1, h, wrap) * w
		for x := range w {
			xm := tedgIndex(x-1, w, wrap)
			xp := tedgIndex(x+1, w, wrap)

			tl := src[ym+xm]
			tc := src[ym+x]
			tr := src[ym+xp]
			ml := src[y0+xm]
			mr := src[y0+xp]
			bl := src[yp+xm]
			bc := src[yp+x]
			br := src[yp+xp]

			gx := (3.0*tr + 10.0*mr + 3.0*br) - (3.0*tl + 10.0*ml + 3.0*bl)
			gy := (3.0*bl + 10.0*bc + 3.0*br) - (3.0*tl + 10.0*tc + 3.0*tr)
			mag := math.Hypot(gx, gy) * (1.0 / 16.0)
			if mag < 1e-12 {
				mag = 0
			}
			idx := y0 + x
			if mag > dst[idx] {
				dst[idx] = mag
			}
		}
	}
}

func tedgAccumLaplacian(dst, src []float64, w, h int, wrap bool) {
	for y := range h {
		ym := tedgIndex(y-1, h, wrap) * w
		y0 := y * w
		yp := tedgIndex(y+1, h, wrap) * w
		for x := range w {
			xm := tedgIndex(x-1, w, wrap)
			xp := tedgIndex(x+1, w, wrap)

			sumNeighbors := src[ym+xm] + src[ym+x] + src[ym+xp] +
				src[y0+xm] + src[y0+xp] +
				src[yp+xm] + src[yp+x] + src[yp+xp]
			lap := 8.0*src[y0+x] - sumNeighbors
			mag := math.Abs(lap) * 0.25
			if mag < 1e-12 {
				mag = 0
			}
			idx := y0 + x
			if mag > dst[idx] {
				dst[idx] = mag
			}
		}
	}
}

func tedgGaussianKernel(sigma float64) []float64 {
	rad := max(1, int(math.Ceil(3.0*sigma)))
	k := make([]float64, 2*rad+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for i := -rad; i <= rad; i++ {
		w := math.Exp(-float64(i*i) * inv2s2)
		k[i+rad] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range k {
		k[i] *= invSum
	}
	return k
}

func tedgBlurSeparable(src, tmp, dst []float64, w, h int, kernel []float64, wrap bool) {
	rad := len(kernel) / 2
	// Horizontal pass: src -> tmp.
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for i := -rad; i <= rad; i++ {
				sx := tedgIndex(x+i, w, wrap)
				acc += src[row+sx] * kernel[i+rad]
			}
			tmp[row+x] = acc
		}
	}
	// Vertical pass: tmp -> dst.
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for i := -rad; i <= rad; i++ {
				sy := tedgIndex(y+i, h, wrap)
				acc += tmp[sy*w+x] * kernel[i+rad]
			}
			dst[row+x] = acc
		}
	}
}

func tedgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
