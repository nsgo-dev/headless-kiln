package mediatexwear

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

// Supported methods, source channels, and output modes for ApplyTexThreshold
// and TexThresholdFile.
const (
	TexThresholdMethodFixed    = "fixed"
	TexThresholdMethodOtsu     = "otsu"
	TexThresholdMethodRange    = "range"
	TexThresholdMethodAdaptive = "adaptive"

	TexThresholdChannelLuma       = "luma"
	TexThresholdChannelRed        = "red"
	TexThresholdChannelGreen      = "green"
	TexThresholdChannelBlue       = "blue"
	TexThresholdChannelAlpha      = "alpha"
	TexThresholdChannelSaturation = "saturation"

	TexThresholdOutputMask    = "mask"
	TexThresholdOutputCutout  = "cutout"
	TexThresholdOutputDuotone = "duotone"
)

const (
	tthrDefaultCutoff   = 0.5
	tthrDefaultLow      = 0.25
	tthrDefaultHigh     = 0.75
	tthrDefaultSoftness = 0.0
	tthrDefaultWindow   = 15
	tthrDefaultBias     = 0.0
	tthrDefaultFgColor  = "#FFFFFF"
	tthrDefaultBgColor  = "#000000"

	tthrMinWindow   = 3
	tthrMaxWindow   = 127
	tthrMaxSoftness = 1.0
	tthrMinBias     = -0.5
	tthrMaxBias     = 0.5
)

// TexThresholdOptions configures ApplyTexThreshold and TexThresholdFile.
// Use DefaultTexThresholdOptions when overriding numeric defaults to zero
// (such as Cutoff=0); a bare zero-value TexThresholdOptions{} applies all
// defaults (Method="fixed", Channel="luma", Output="mask", Cutoff=0.5,
// Low=0.25, High=0.75, Softness=0, Window=15, Bias=0, Invert=false,
// FgColor="#FFFFFF", BgColor="#000000").
type TexThresholdOptions struct {
	Method    string
	Channel   string
	Output    string
	Cutoff    float64
	CutoffSet bool
	Low       float64
	LowSet    bool
	High      float64
	HighSet   bool
	Softness  float64
	Window    int
	WindowSet bool
	Bias      float64
	Invert    bool
	FgColor   string
	BgColor   string
}

// DefaultTexThresholdOptions returns threshold options with all defaults explicitly set.
func DefaultTexThresholdOptions() TexThresholdOptions {
	return TexThresholdOptions{
		Method:    TexThresholdMethodFixed,
		Channel:   TexThresholdChannelLuma,
		Output:    TexThresholdOutputMask,
		Cutoff:    tthrDefaultCutoff,
		CutoffSet: true,
		Low:       tthrDefaultLow,
		LowSet:    true,
		High:      tthrDefaultHigh,
		HighSet:   true,
		Softness:  tthrDefaultSoftness,
		Window:    tthrDefaultWindow,
		WindowSet: true,
		Bias:      tthrDefaultBias,
		Invert:    false,
		FgColor:   tthrDefaultFgColor,
		BgColor:   tthrDefaultBgColor,
	}
}

// TexThresholdReport summarizes a completed texture thresholding pass.
type TexThresholdReport struct {
	Input          string  `json:"input,omitempty"`
	OutputPath     string  `json:"outputPath,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Method         string  `json:"method"`
	Channel        string  `json:"channel"`
	Output         string  `json:"output"`
	ResolvedCutoff float64 `json:"resolvedCutoff"`
	PassFraction   float64 `json:"passFraction"`
	MeanMask       float64 `json:"meanMask"`
}

type tthrResolved struct {
	method   string
	channel  string
	output   string
	cutoff   float64
	low      float64
	high     float64
	softness float64
	window   int
	bias     float64
	invert   bool
	fgR      float64
	fgG      float64
	fgB      float64
	bgR      float64
	bgG      float64
	bgB      float64
}

// ApplyTexThreshold extracts a binary or soft-feathered mask, alpha cutout, or
// duotone image from src using fixed, Otsu, bandpass range, or local adaptive
// thresholding.
func ApplyTexThreshold(src image.Image, opts TexThresholdOptions) (*image.NRGBA, TexThresholdReport, error) {
	if src == nil {
		return nil, TexThresholdReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexThresholdReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tthrResolveOptions(opts)
	if err != nil {
		return nil, TexThresholdReport{}, err
	}

	n := w * h
	vals := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			a := float64(in.Pix[po+3]) / 255.0
			vals[row+x] = tthrExtractChannel(cfg.channel, r, g, b, a)
		}
	}

	mask := make([]float64, n)
	var resolvedCutoff float64

	switch cfg.method {
	case TexThresholdMethodFixed:
		resolvedCutoff = cfg.cutoff
		tthrApplyFixed(vals, mask, resolvedCutoff, cfg.softness)
	case TexThresholdMethodOtsu:
		resolvedCutoff = tthrComputeOtsu(vals)
		tthrApplyFixed(vals, mask, resolvedCutoff, cfg.softness)
	case TexThresholdMethodRange:
		resolvedCutoff = 0.5 * (cfg.low + cfg.high)
		tthrApplyRange(vals, mask, cfg.low, cfg.high, cfg.softness)
	case TexThresholdMethodAdaptive:
		resolvedCutoff = tthrApplyAdaptive(vals, mask, w, h, cfg.window, cfg.bias, cfg.softness)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	passCount := 0
	sumMask := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			m := mediatexpack.Clamp01(mask[idx])
			if cfg.invert {
				m = 1.0 - m
			}
			if m >= 0.5 {
				passCount++
			}
			sumMask += m

			sOff := sRow + x*4
			dOff := dRow + x*4

			switch cfg.output {
			case TexThresholdOutputMask:
				u := mediatexpack.QuantizeU8(m)
				out.Pix[dOff+0] = u
				out.Pix[dOff+1] = u
				out.Pix[dOff+2] = u
				out.Pix[dOff+3] = 255
			case TexThresholdOutputCutout:
				out.Pix[dOff+0] = in.Pix[sOff+0]
				out.Pix[dOff+1] = in.Pix[sOff+1]
				out.Pix[dOff+2] = in.Pix[sOff+2]
				out.Pix[dOff+3] = mediatexpack.QuantizeU8(m)
			case TexThresholdOutputDuotone:
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(cfg.bgR + (cfg.fgR-cfg.bgR)*m))
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(cfg.bgG + (cfg.fgG-cfg.bgG)*m))
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(cfg.bgB + (cfg.fgB-cfg.bgB)*m))
				out.Pix[dOff+3] = 255
			}
		}
	}

	report := TexThresholdReport{
		Width:          w,
		Height:         h,
		Method:         cfg.method,
		Channel:        cfg.channel,
		Output:         cfg.output,
		ResolvedCutoff: tthrRound6(resolvedCutoff),
		PassFraction:   tthrRound6(float64(passCount) / float64(n)),
		MeanMask:       tthrRound6(sumMask / float64(n)),
	}
	return out, report, nil
}

// TexThresholdFile reads an input image from inPath, applies ApplyTexThreshold,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func TexThresholdFile(inPath, outPath string, opts TexThresholdOptions) (TexThresholdReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexThresholdReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexThresholdReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tthrResolveOptions(opts); err != nil {
		return TexThresholdReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexThresholdReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexThresholdReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexThresholdReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexThreshold(src, opts)
	if err != nil {
		return TexThresholdReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexThresholdReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexThresholdReport{}, err
	}

	report.Input = inPath
	report.OutputPath = outPath
	return report, nil
}

func tthrResolveOptions(opts TexThresholdOptions) (tthrResolved, error) {
	method := strings.ToLower(strings.TrimSpace(opts.Method))
	if method == "" {
		method = TexThresholdMethodFixed
	}
	switch method {
	case TexThresholdMethodFixed, TexThresholdMethodOtsu, TexThresholdMethodRange, TexThresholdMethodAdaptive:
	default:
		return tthrResolved{}, fmt.Errorf("media: unsupported threshold method %q (want fixed, otsu, range, or adaptive)", opts.Method)
	}

	channel := strings.ToLower(strings.TrimSpace(opts.Channel))
	if channel == "" {
		channel = TexThresholdChannelLuma
	}
	switch channel {
	case TexThresholdChannelLuma, TexThresholdChannelRed, TexThresholdChannelGreen,
		TexThresholdChannelBlue, TexThresholdChannelAlpha, TexThresholdChannelSaturation:
	default:
		return tthrResolved{}, fmt.Errorf("media: unsupported threshold channel %q (want luma, red, green, blue, alpha, or saturation)", opts.Channel)
	}

	output := strings.ToLower(strings.TrimSpace(opts.Output))
	if output == "" {
		output = TexThresholdOutputMask
	}
	switch output {
	case TexThresholdOutputMask, TexThresholdOutputCutout, TexThresholdOutputDuotone:
	default:
		return tthrResolved{}, fmt.Errorf("media: unsupported threshold output %q (want mask, cutout, or duotone)", opts.Output)
	}

	cutoff := opts.Cutoff
	if !opts.CutoffSet && cutoff == 0 {
		cutoff = tthrDefaultCutoff
	}
	if math.IsNaN(cutoff) || math.IsInf(cutoff, 0) || cutoff < 0 || cutoff > 1 {
		return tthrResolved{}, fmt.Errorf("media: cutoff must be in [0, 1], got %v", cutoff)
	}

	low := opts.Low
	high := opts.High
	if !opts.LowSet && !opts.HighSet && low == 0 && high == 0 {
		low = tthrDefaultLow
		high = tthrDefaultHigh
	}
	if math.IsNaN(low) || math.IsInf(low, 0) || math.IsNaN(high) || math.IsInf(high, 0) ||
		low < 0 || high > 1 || low >= high {
		return tthrResolved{}, fmt.Errorf("media: range requires 0 <= low < high <= 1, got low=%v high=%v", low, high)
	}

	softness := opts.Softness
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > tthrMaxSoftness {
		return tthrResolved{}, fmt.Errorf("media: softness must be in [0, 1], got %v", softness)
	}

	window := opts.Window
	if !opts.WindowSet && window == 0 {
		window = tthrDefaultWindow
	}
	if window < tthrMinWindow || window > tthrMaxWindow || window%2 == 0 {
		return tthrResolved{}, fmt.Errorf("media: window must be an odd integer between %d and %d, got %d", tthrMinWindow, tthrMaxWindow, window)
	}

	bias := opts.Bias
	if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < tthrMinBias || bias > tthrMaxBias {
		return tthrResolved{}, fmt.Errorf("media: bias must be in [-0.5, 0.5], got %v", bias)
	}

	fgHex := strings.TrimSpace(opts.FgColor)
	if fgHex == "" {
		fgHex = tthrDefaultFgColor
	}
	fgR, fgG, fgB, err := tthrParseHexColor(fgHex)
	if err != nil {
		return tthrResolved{}, fmt.Errorf("media: invalid fg color %q: %w", opts.FgColor, err)
	}

	bgHex := strings.TrimSpace(opts.BgColor)
	if bgHex == "" {
		bgHex = tthrDefaultBgColor
	}
	bgR, bgG, bgB, err := tthrParseHexColor(bgHex)
	if err != nil {
		return tthrResolved{}, fmt.Errorf("media: invalid bg color %q: %w", opts.BgColor, err)
	}

	return tthrResolved{
		method:   method,
		channel:  channel,
		output:   output,
		cutoff:   cutoff,
		low:      low,
		high:     high,
		softness: softness,
		window:   window,
		bias:     bias,
		invert:   opts.Invert,
		fgR:      fgR,
		fgG:      fgG,
		fgB:      fgB,
		bgR:      bgR,
		bgG:      bgG,
		bgB:      bgB,
	}, nil
}

func tthrExtractChannel(channel string, r, g, b, a float64) float64 {
	switch channel {
	case TexThresholdChannelRed:
		return r
	case TexThresholdChannelGreen:
		return g
	case TexThresholdChannelBlue:
		return b
	case TexThresholdChannelAlpha:
		return a
	case TexThresholdChannelSaturation:
		maxC := math.Max(r, math.Max(g, b))
		if maxC <= 0 {
			return 0
		}
		minC := math.Min(r, math.Min(g, b))
		return (maxC - minC) / maxC
	default: // luma (Rec. 709)
		return 0.2126*r + 0.7152*g + 0.0722*b
	}
}

func tthrApplyFixed(vals, mask []float64, cutoff, softness float64) {
	if softness == 0 {
		for i, v := range vals {
			if v >= cutoff {
				mask[i] = 1.0
			} else {
				mask[i] = 0.0
			}
		}
		return
	}
	half := softness * 0.5
	edge0 := cutoff - half
	edge1 := cutoff + half
	for i, v := range vals {
		mask[i] = tthrSmoothstep(edge0, edge1, v)
	}
}

func tthrApplyRange(vals, mask []float64, low, high, softness float64) {
	if softness == 0 {
		for i, v := range vals {
			if v >= low && v <= high {
				mask[i] = 1.0
			} else {
				mask[i] = 0.0
			}
		}
		return
	}
	half := softness * 0.5
	for i, v := range vals {
		rise := tthrSmoothstep(low-half, low+half, v)
		fall := 1.0 - tthrSmoothstep(high-half, high+half, v)
		mask[i] = rise * fall
	}
}

// tthrComputeOtsu maximizes between-class variance on a 256-bin histogram.
// When multiple consecutive bins tie at the maximum (flat valley between clean
// bimodal peaks), it selects the midpoint of the plateau.
func tthrComputeOtsu(vals []float64) float64 {
	var hist [256]int
	for _, v := range vals {
		bin := int(math.Round(mediatexpack.Clamp01(v) * 255.0))
		if bin < 0 {
			bin = 0
		} else if bin > 255 {
			bin = 255
		}
		hist[bin]++
	}

	total := len(vals)
	if total == 0 {
		return tthrDefaultCutoff
	}

	sumTotal := 0.0
	onlyBin := -1
	nonZeroBins := 0
	for i, count := range hist {
		if count > 0 {
			sumTotal += float64(i) * float64(count)
			onlyBin = i
			nonZeroBins++
		}
	}
	if nonZeroBins <= 1 {
		if onlyBin < 0 {
			return tthrDefaultCutoff
		}
		return float64(onlyBin) / 255.0
	}

	wB := 0
	sumB := 0.0
	maxVar := -1.0
	bestSum := 0.0
	bestCount := 0

	for t := 0; t < 255; t++ {
		wB += hist[t]
		if wB == 0 {
			continue
		}
		wF := total - wB
		if wF == 0 {
			break
		}
		sumB += float64(t) * float64(hist[t])
		mB := sumB / float64(wB)
		mF := (sumTotal - sumB) / float64(wF)
		diff := mB - mF
		varBetween := float64(wB) * float64(wF) * diff * diff

		const tieEps = 1e-9
		if varBetween > maxVar*(1.0+tieEps) && varBetween > maxVar+tieEps {
			maxVar = varBetween
			bestSum = float64(t)
			bestCount = 1
		} else if math.Abs(varBetween-maxVar) <= math.Max(tieEps, maxVar*tieEps) {
			bestSum += float64(t)
			bestCount++
		}
	}

	if bestCount == 0 {
		return tthrDefaultCutoff
	}
	tBest := bestSum / float64(bestCount)
	return mediatexpack.Clamp01((tBest + 0.5) / 255.0)
}

// tthrApplyAdaptive thresholds each pixel against its local box mean plus bias,
// accelerated by a 2D summed-area table for O(W*H) runtime at any window size.
func tthrApplyAdaptive(vals, mask []float64, w, h, window int, bias, softness float64) float64 {
	stride := w + 1
	sat := make([]float64, (h+1)*stride)
	for y := range h {
		rowSum := 0.0
		vRow := y * w
		prevRow := y * stride
		curRow := (y + 1) * stride
		for x := range w {
			rowSum += vals[vRow+x]
			sat[curRow+x+1] = sat[prevRow+x+1] + rowSum
		}
	}

	radius := (window - 1) / 2
	halfSoft := softness * 0.5
	sumThresh := 0.0

	for y := range h {
		y0 := y - radius
		if y0 < 0 {
			y0 = 0
		}
		y1 := y + radius
		if y1 >= h {
			y1 = h - 1
		}
		topOff := y0 * stride
		botOff := (y1 + 1) * stride
		dy := y1 - y0 + 1
		vRow := y * w

		for x := range w {
			x0 := x - radius
			if x0 < 0 {
				x0 = 0
			}
			x1 := x + radius
			if x1 >= w {
				x1 = w - 1
			}
			dx := x1 - x0 + 1
			boxSum := sat[botOff+x1+1] - sat[topOff+x1+1] - sat[botOff+x0] + sat[topOff+x0]
			localThresh := boxSum/float64(dx*dy) + bias
			sumThresh += localThresh

			idx := vRow + x
			v := vals[idx]
			if softness == 0 {
				if v >= localThresh {
					mask[idx] = 1.0
				} else {
					mask[idx] = 0.0
				}
			} else {
				mask[idx] = tthrSmoothstep(localThresh-halfSoft, localThresh+halfSoft, v)
			}
		}
	}

	return mediatexpack.Clamp01(sumThresh / float64(w*h))
}

func tthrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge0 {
			return 1.0
		}
		return 0.0
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tthrParseHexColor(s string) (r, g, b float64, err error) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, fmt.Errorf("want #RRGGBB")
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("want #RRGGBB")
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("want #RRGGBB")
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("want #RRGGBB")
	}
	return float64(rv) / 255.0, float64(gv) / 255.0, float64(bv) / 255.0, nil
}

func tthrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
