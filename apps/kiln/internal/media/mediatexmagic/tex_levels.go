package mediatexmagic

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

// Supported channel targets for ApplyTexLevels and ApplyTexLevelsFile.
const (
	TexLevelsChannelRGB  = "rgb"
	TexLevelsChannelR    = "r"
	TexLevelsChannelG    = "g"
	TexLevelsChannelB    = "b"
	TexLevelsChannelA    = "a"
	TexLevelsChannelRGBA = "rgba"
)

// TexLevelsOptions configures ApplyTexLevels and ApplyTexLevelsFile.
// Use DefaultTexLevelsOptions when overriding fields to zero (such as OutWhite: 0,
// AutoClip: 0, or Clamp: false); a bare zero-value TexLevelsOptions{} performs an
// identity RGB pass with Clamp enabled.
type TexLevelsOptions struct {
	InBlack     float64
	InWhite     float64
	InWhiteSet  bool
	Gamma       float64
	GammaSet    bool
	OutBlack    float64
	OutWhite    float64
	OutWhiteSet bool
	Auto        bool
	AutoClip    float64
	AutoClipSet bool
	Channel     string
	Clamp       bool
	ClampSet    bool
}

// DefaultTexLevelsOptions returns histogram levels options with all defaults explicitly set.
func DefaultTexLevelsOptions() TexLevelsOptions {
	return TexLevelsOptions{
		InBlack:     0.0,
		InWhite:     1.0,
		InWhiteSet:  true,
		Gamma:       1.0,
		GammaSet:    true,
		OutBlack:    0.0,
		OutWhite:    1.0,
		OutWhiteSet: true,
		Auto:        false,
		AutoClip:    0.01,
		AutoClipSet: true,
		Channel:     TexLevelsChannelRGB,
		Clamp:       true,
		ClampSet:    true,
	}
}

// TexLevelsReport summarizes a completed histogram levels remapping pass.
type TexLevelsReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Channel         string  `json:"channel"`
	ResolvedInBlack float64 `json:"resolvedInBlack"`
	ResolvedInWhite float64 `json:"resolvedInWhite"`
	Gamma           float64 `json:"gamma"`
	OutBlack        float64 `json:"outBlack"`
	OutWhite        float64 `json:"outWhite"`
	MeanBefore      float64 `json:"meanBefore"`
	MeanAfter       float64 `json:"meanAfter"`
	MinAfter        float64 `json:"minAfter"`
	MaxAfter        float64 `json:"maxAfter"`
}

type tlvlResolved struct {
	inBlack  float64
	inWhite  float64
	gamma    float64
	outBlack float64
	outWhite float64
	auto     bool
	autoClip float64
	channel  string
	mask     [4]bool
	clamp    bool
}

// ParseTexLevelsChannel validates and normalizes a target channel selector.
func ParseTexLevelsChannel(raw string) (string, error) {
	ch := strings.ToLower(strings.TrimSpace(raw))
	if ch == "" {
		return TexLevelsChannelRGB, nil
	}
	switch ch {
	case TexLevelsChannelRGB,
		TexLevelsChannelR,
		TexLevelsChannelG,
		TexLevelsChannelB,
		TexLevelsChannelA,
		TexLevelsChannelRGBA:
		return ch, nil
	default:
		return "", fmt.Errorf("unknown channel %q (want rgb, r, g, b, a or rgba)", raw)
	}
}

// ApplyTexLevels remaps texture tonal levels using input black/white points
// (or auto-levels histogram percentiles), midtone gamma, and output range clamping.
func ApplyTexLevels(src image.Image, opts TexLevelsOptions) (*image.NRGBA, TexLevelsReport, error) {
	if src == nil {
		return nil, TexLevelsReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexLevelsReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tlvlResolveOptions(opts)
	if err != nil {
		return nil, TexLevelsReport{}, err
	}

	resolvedInBlack := cfg.inBlack
	resolvedInWhite := cfg.inWhite
	if cfg.auto {
		resolvedInBlack, resolvedInWhite = tlvlAutoBounds(in, w, h, cfg.mask, cfg.autoClip)
	}

	lut := tlvlBuildLUT(resolvedInBlack, resolvedInWhite, cfg.gamma, cfg.outBlack, cfg.outWhite, cfg.clamp)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumBefore uint64
	var sumAfter uint64
	var sampleCount uint64
	minAfter := uint8(255)
	maxAfter := uint8(0)

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			for c := range 4 {
				sv := in.Pix[sOff+c]
				if cfg.mask[c] {
					dv := lut[sv]
					out.Pix[dOff+c] = dv
					sumBefore += uint64(sv)
					sumAfter += uint64(dv)
					sampleCount++
					if dv < minAfter {
						minAfter = dv
					}
					if dv > maxAfter {
						maxAfter = dv
					}
				} else {
					out.Pix[dOff+c] = sv
				}
			}
		}
	}

	denom := float64(sampleCount) * 255.0
	report := TexLevelsReport{
		Width:           w,
		Height:          h,
		Channel:         cfg.channel,
		ResolvedInBlack: tlvlRound6(resolvedInBlack),
		ResolvedInWhite: tlvlRound6(resolvedInWhite),
		Gamma:           cfg.gamma,
		OutBlack:        cfg.outBlack,
		OutWhite:        cfg.outWhite,
		MeanBefore:      tlvlRound6(float64(sumBefore) / denom),
		MeanAfter:       tlvlRound6(float64(sumAfter) / denom),
		MinAfter:        tlvlRound6(float64(minAfter) / 255.0),
		MaxAfter:        tlvlRound6(float64(maxAfter) / 255.0),
	}
	return out, report, nil
}

// ApplyTexLevelsFile reads a PNG or JPEG texture from inPath, applies ApplyTexLevels,
// and atomically writes the result as PNG or JPEG (based on outPath extension) to outPath.
func ApplyTexLevelsFile(inPath, outPath string, opts TexLevelsOptions) (TexLevelsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexLevelsReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexLevelsReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tlvlResolveOptions(opts); err != nil {
		return TexLevelsReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexLevelsReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexLevelsReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexLevelsReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	remapped, report, err := ApplyTexLevels(src, opts)
	if err != nil {
		return TexLevelsReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexLevelsReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, remapped, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, remapped)
	}
	if err != nil {
		return TexLevelsReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tlvlResolveOptions(opts TexLevelsOptions) (tlvlResolved, error) {
	inBlack := opts.InBlack
	inWhite := opts.InWhite
	if !opts.InWhiteSet && inWhite == 0 {
		inWhite = 1.0
	}
	if err := tlvlCheckRange("in-black", inBlack, 0.0, 1.0); err != nil {
		return tlvlResolved{}, err
	}
	if err := tlvlCheckRange("in-white", inWhite, 0.0, 1.0); err != nil {
		return tlvlResolved{}, err
	}
	if !opts.Auto && inBlack >= inWhite {
		return tlvlResolved{}, fmt.Errorf("media: in-black (%g) must be less than in-white (%g)", inBlack, inWhite)
	}

	gamma := opts.Gamma
	if !opts.GammaSet && gamma == 0 {
		gamma = 1.0
	}
	if err := tlvlCheckRange("gamma", gamma, 0.05, 10.0); err != nil {
		return tlvlResolved{}, err
	}

	outBlack := opts.OutBlack
	outWhite := opts.OutWhite
	if !opts.OutWhiteSet && outWhite == 0 && outBlack == 0 {
		outWhite = 1.0
	}
	if err := tlvlCheckRange("out-black", outBlack, 0.0, 1.0); err != nil {
		return tlvlResolved{}, err
	}
	if err := tlvlCheckRange("out-white", outWhite, 0.0, 1.0); err != nil {
		return tlvlResolved{}, err
	}

	autoClip := opts.AutoClip
	if !opts.AutoClipSet && autoClip == 0 {
		autoClip = 0.01
	}
	if err := tlvlCheckRange("auto-clip", autoClip, 0.0, 0.25); err != nil {
		return tlvlResolved{}, err
	}

	channel, err := ParseTexLevelsChannel(opts.Channel)
	if err != nil {
		return tlvlResolved{}, fmt.Errorf("media: %w", err)
	}

	clamp := opts.Clamp
	if !opts.ClampSet && !clamp {
		clamp = true
	}

	return tlvlResolved{
		inBlack:  inBlack,
		inWhite:  inWhite,
		gamma:    gamma,
		outBlack: outBlack,
		outWhite: outWhite,
		auto:     opts.Auto,
		autoClip: autoClip,
		channel:  channel,
		mask:     tlvlChannelMask(channel),
		clamp:    clamp,
	}, nil
}

func tlvlCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlvlChannelMask(channel string) [4]bool {
	switch channel {
	case TexLevelsChannelR:
		return [4]bool{true, false, false, false}
	case TexLevelsChannelG:
		return [4]bool{false, true, false, false}
	case TexLevelsChannelB:
		return [4]bool{false, false, true, false}
	case TexLevelsChannelA:
		return [4]bool{false, false, false, true}
	case TexLevelsChannelRGBA:
		return [4]bool{true, true, true, true}
	default:
		return [4]bool{true, true, true, false}
	}
}

func tlvlAutoBounds(in *image.NRGBA, w, h int, mask [4]bool, clipFrac float64) (float64, float64) {
	var hist [256]uint64
	var total uint64
	for y := range h {
		sRow := y * in.Stride
		for x := range w {
			sOff := sRow + x*4
			for c := range 4 {
				if mask[c] {
					hist[in.Pix[sOff+c]]++
					total++
				}
			}
		}
	}
	if total == 0 {
		return 0.0, 1.0
	}

	clipCount := clipFrac * float64(total)

	lo := 0
	var cum uint64
	for b := range 256 {
		cum += hist[b]
		if float64(cum) > clipCount {
			lo = b
			break
		}
	}

	hi := 255
	cum = 0
	for b := 255; b >= 0; b-- {
		cum += hist[b]
		if float64(cum) > clipCount {
			hi = b
			break
		}
	}

	if hi <= lo {
		return 0.0, 1.0
	}
	return float64(lo) / 255.0, float64(hi) / 255.0
}

func tlvlBuildLUT(inBlack, inWhite, gamma, outBlack, outWhite float64, clamp bool) [256]uint8 {
	var lut [256]uint8
	invSpan := 1.0 / (inWhite - inBlack)
	invGamma := 1.0 / gamma
	outSpan := outWhite - outBlack

	for i := range 256 {
		x := float64(i) / 255.0
		t := (x - inBlack) * invSpan
		if clamp {
			t = mediatexpack.Clamp01(t)
		}
		if t <= 0 {
			t = 0
		} else if clamp && t >= 1 {
			t = 1
		} else if gamma != 1.0 {
			t = math.Pow(t, invGamma)
		}
		y := outBlack + t*outSpan
		lut[i] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(y))
	}
	return lut
}

func tlvlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
