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

// TexHistMapType names the PBR texture map role for histogram auditing.
const (
	TexHistMapAlbedo    = "albedo"
	TexHistMapRoughness = "roughness"
	TexHistMapMetallic  = "metallic"
	TexHistMapAO        = "ao"
	TexHistMapGeneric   = "generic"
)

// ListTexHistMapTypes returns all supported PBR map types in deterministic order.
func ListTexHistMapTypes() []string {
	return []string{
		TexHistMapAlbedo,
		TexHistMapRoughness,
		TexHistMapMetallic,
		TexHistMapAO,
		TexHistMapGeneric,
	}
}

// ParseTexHistMapType validates and normalizes a PBR texture map type name.
func ParseTexHistMapType(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case TexHistMapAlbedo,
		TexHistMapRoughness,
		TexHistMapMetallic,
		TexHistMapAO,
		TexHistMapGeneric:
		return v, nil
	default:
		return "", fmt.Errorf("unknown map type %q (want albedo, roughness, metallic, ao or generic)", s)
	}
}

// TexHistChannelStats holds per-channel or luminance histogram statistics.
type TexHistChannelStats struct {
	Min            uint8   `json:"min"`
	Max            uint8   `json:"max"`
	Mean           float64 `json:"mean"`
	StdDev         float64 `json:"stdDev"`
	P01            uint8   `json:"p01"`
	P50            uint8   `json:"p50"`
	P99            uint8   `json:"p99"`
	ClippedLowPct  float64 `json:"clippedLowPct"`
	ClippedHighPct float64 `json:"clippedHighPct"`
}

// TexHistOptions configures AnalyzeTextureHistogram and AnalyzeTextureHistogramFile.
// A bare zero-value TexHistOptions{} defaults to MapType "albedo", PBRMinSRGB 30
// and PBRMaxSRGB 240. Use DefaultTexHistOptions when overriding limits to zero.
type TexHistOptions struct {
	MapType       string
	PBRMinSRGB    int
	PBRMinSRGBSet bool
	PBRMaxSRGB    int
	PBRMaxSRGBSet bool
	FixPBR        bool
	AutoLevels    bool
	Equalize      bool
}

// DefaultTexHistOptions returns histogram audit options with all defaults explicitly set.
func DefaultTexHistOptions() TexHistOptions {
	return TexHistOptions{
		MapType:       TexHistMapAlbedo,
		PBRMinSRGB:    30,
		PBRMinSRGBSet: true,
		PBRMaxSRGB:    240,
		PBRMaxSRGBSet: true,
	}
}

// TexHistReport summarizes per-channel texture histograms, PBR physical-plausibility
// audit results and pass/fail status.
type TexHistReport struct {
	Input              string                 `json:"input,omitempty"`
	Output             string                 `json:"output,omitempty"`
	MapType            string                 `json:"mapType"`
	Width              int                    `json:"width"`
	Height             int                    `json:"height"`
	Channels           [4]TexHistChannelStats `json:"channels"`
	Luma               TexHistChannelStats    `json:"luma"`
	DarkViolationPct   float64                `json:"darkViolationPct"`
	BrightViolationPct float64                `json:"brightViolationPct"`
	ConstantChannels   []string               `json:"constantChannels"`
	Issues             []string               `json:"issues"`
	Pass               bool                   `json:"pass"`
}

type thstResolved struct {
	mapType    string
	pbrMin     int
	pbrMax     int
	fixPBR     bool
	autoLevels bool
	equalize   bool
}

const (
	thstAlbedoViolationLimitPct = 1.0
	thstClippedLimitPct         = 5.0
)

// AnalyzeTextureHistogram computes per-channel RGBA and Rec.709 luminance histograms,
// audits PBR physical plausibility according to opts.MapType, and returns a deterministic
// normalized image (clamped, auto-leveled or luminance-equalized when requested) along
// with the audit report of the input texture.
func AnalyzeTextureHistogram(src image.Image, opts TexHistOptions) (*image.NRGBA, TexHistReport, error) {
	if src == nil {
		return nil, TexHistReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := thstResolveOptions(opts)
	if err != nil {
		return nil, TexHistReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexHistReport{}, fmt.Errorf("media: input image is empty (%dx%d)", w, h)
	}

	var chHist [4][256]int
	var lumaHist [256]int
	var darkViolations, brightViolations int

	for y := range h {
		row := y * in.Stride
		for x := range w {
			off := row + x*4
			r := in.Pix[off+0]
			g := in.Pix[off+1]
			b := in.Pix[off+2]
			a := in.Pix[off+3]

			chHist[0][r]++
			chHist[1][g]++
			chHist[2][b]++
			chHist[3][a]++

			luma := thstLumaU8(r, g, b)
			lumaHist[luma]++

			if cfg.mapType == TexHistMapAlbedo {
				if int(r) < cfg.pbrMin || int(g) < cfg.pbrMin || int(b) < cfg.pbrMin {
					darkViolations++
				}
				if int(r) > cfg.pbrMax || int(g) > cfg.pbrMax || int(b) > cfg.pbrMax {
					brightViolations++
				}
			}
		}
	}

	total := w * h
	var channels [4]TexHistChannelStats
	for c := range 4 {
		channels[c] = thstComputeStats(&chHist[c], total)
	}
	lumaStats := thstComputeStats(&lumaHist, total)

	darkPct := float64(darkViolations) / float64(total) * 100.0
	brightPct := float64(brightViolations) / float64(total) * 100.0

	chNames := [4]string{"R", "G", "B", "A"}
	constantChannels := []string{}
	for c := range 4 {
		if channels[c].Min == channels[c].Max {
			constantChannels = append(constantChannels, chNames[c])
		}
	}

	issues := []string{}
	switch cfg.mapType {
	case TexHistMapAlbedo:
		if darkPct > thstAlbedoViolationLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of pixels below dielectric albedo floor sRGB %d", darkPct, cfg.pbrMin))
		}
		if brightPct > thstAlbedoViolationLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of pixels above dielectric albedo ceiling sRGB %d", brightPct, cfg.pbrMax))
		}
	case TexHistMapRoughness:
		if lumaStats.ClippedLowPct > thstClippedLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of roughness pixels clipped at 0", lumaStats.ClippedLowPct))
		}
		if lumaStats.ClippedHighPct > thstClippedLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of roughness pixels clipped at 255", lumaStats.ClippedHighPct))
		}
	case TexHistMapAO:
		if lumaStats.ClippedLowPct > thstClippedLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of AO pixels crushed at 0", lumaStats.ClippedLowPct))
		}
	case TexHistMapGeneric:
		if lumaStats.ClippedLowPct > thstClippedLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of pixels clipped at 0", lumaStats.ClippedLowPct))
		}
		if lumaStats.ClippedHighPct > thstClippedLimitPct {
			issues = append(issues, fmt.Sprintf("%.2f%% of pixels clipped at 255", lumaStats.ClippedHighPct))
		}
	}

	out := thstTransformImage(in, channels, &lumaHist, total, cfg)

	report := TexHistReport{
		MapType:            cfg.mapType,
		Width:              w,
		Height:             h,
		Channels:           channels,
		Luma:               lumaStats,
		DarkViolationPct:   darkPct,
		BrightViolationPct: brightPct,
		ConstantChannels:   constantChannels,
		Issues:             issues,
		Pass:               len(issues) == 0,
	}
	return out, report, nil
}

// AnalyzeTextureHistogramFile decodes a PNG or JPEG texture from inPath, analyzes its
// histogram and PBR plausibility via AnalyzeTextureHistogram, and when outPath is
// non-empty, atomically writes the resulting PNG or JPEG texture to outPath.
func AnalyzeTextureHistogramFile(inPath, outPath string, opts TexHistOptions) (TexHistReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexHistReport{}, fmt.Errorf("media: input path is empty")
	}
	if _, err := thstResolveOptions(opts); err != nil {
		return TexHistReport{}, err
	}

	var ext string
	trimmedOut := strings.TrimSpace(outPath)
	if trimmedOut != "" {
		ext = strings.ToLower(filepath.Ext(trimmedOut))
		switch ext {
		case ".png", ".jpg", ".jpeg":
		default:
			return TexHistReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
		}
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexHistReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexHistReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := AnalyzeTextureHistogram(src, opts)
	if err != nil {
		return TexHistReport{}, err
	}
	report.Input = inPath

	if trimmedOut != "" {
		if err := os.MkdirAll(filepath.Dir(trimmedOut), 0o755); err != nil {
			return TexHistReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(trimmedOut), err)
		}
		switch ext {
		case ".jpg", ".jpeg":
			err = mediaexr.WriteFileAtomic(trimmedOut, func(w io.Writer) error {
				return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
			})
		default:
			err = mediaexr.WritePNG(trimmedOut, outImg)
		}
		if err != nil {
			return TexHistReport{}, err
		}
		report.Output = trimmedOut
	}

	return report, nil
}

func thstResolveOptions(opts TexHistOptions) (thstResolved, error) {
	mapType := strings.TrimSpace(opts.MapType)
	if mapType == "" {
		mapType = TexHistMapAlbedo
	} else {
		var err error
		mapType, err = ParseTexHistMapType(mapType)
		if err != nil {
			return thstResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	pbrMin := opts.PBRMinSRGB
	if !opts.PBRMinSRGBSet && pbrMin == 0 {
		pbrMin = 30
	}
	pbrMax := opts.PBRMaxSRGB
	if !opts.PBRMaxSRGBSet && pbrMax == 0 {
		pbrMax = 240
	}
	if pbrMin < 0 || pbrMin > 254 {
		return thstResolved{}, fmt.Errorf("media: pbr-min must be between 0 and 254, got %d", pbrMin)
	}
	if pbrMax < 1 || pbrMax > 255 {
		return thstResolved{}, fmt.Errorf("media: pbr-max must be between 1 and 255, got %d", pbrMax)
	}
	if pbrMin >= pbrMax {
		return thstResolved{}, fmt.Errorf("media: pbr-min (%d) must be less than pbr-max (%d)", pbrMin, pbrMax)
	}
	if opts.AutoLevels && opts.Equalize {
		return thstResolved{}, fmt.Errorf("media: auto-levels and equalize are mutually exclusive")
	}

	return thstResolved{
		mapType:    mapType,
		pbrMin:     pbrMin,
		pbrMax:     pbrMax,
		fixPBR:     opts.FixPBR,
		autoLevels: opts.AutoLevels,
		equalize:   opts.Equalize,
	}, nil
}

func thstComputeStats(hist *[256]int, total int) TexHistChannelStats {
	minVal := uint8(255)
	maxVal := uint8(0)
	var sum float64
	for i, count := range hist {
		if count == 0 {
			continue
		}
		if uint8(i) < minVal {
			minVal = uint8(i)
		}
		if uint8(i) > maxVal {
			maxVal = uint8(i)
		}
		sum += float64(i) * float64(count)
	}
	n := float64(total)
	mean := sum / n

	var sumSq float64
	for i, count := range hist {
		if count == 0 {
			continue
		}
		d := float64(i) - mean
		sumSq += d * d * float64(count)
	}
	stdDev := math.Sqrt(sumSq / n)

	return TexHistChannelStats{
		Min:            minVal,
		Max:            maxVal,
		Mean:           mean,
		StdDev:         stdDev,
		P01:            thstPercentile(hist, total, 0.01),
		P50:            thstPercentile(hist, total, 0.50),
		P99:            thstPercentile(hist, total, 0.99),
		ClippedLowPct:  float64(hist[0]) / n * 100.0,
		ClippedHighPct: float64(hist[255]) / n * 100.0,
	}
}

func thstPercentile(hist *[256]int, total int, p float64) uint8 {
	target := int(math.Ceil(p * float64(total)))
	if target < 1 {
		target = 1
	}
	if target > total {
		target = total
	}
	cdf := 0
	for i, count := range hist {
		cdf += count
		if cdf >= target {
			return uint8(i)
		}
	}
	return 255
}

func thstLumaU8(r, g, b uint8) uint8 {
	v := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	return thstClampU8(v)
}

func thstClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func thstClampIntU8(v, lo, hi int) uint8 {
	if v < lo {
		return uint8(lo)
	}
	if v > hi {
		return uint8(hi)
	}
	return uint8(v)
}

func thstTransformImage(in *image.NRGBA, channels [4]TexHistChannelStats, lumaHist *[256]int, total int, cfg thstResolved) *image.NRGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Precompute auto-levels LUTs per RGB channel when enabled.
	var levelLUT [3][256]uint8
	if cfg.autoLevels {
		for c := range 3 {
			lo := float64(channels[c].P01)
			hi := float64(channels[c].P99)
			span := hi - lo
			for v := range 256 {
				if span > 0 {
					levelLUT[c][v] = thstClampU8((float64(v) - lo) / span * 255.0)
				} else {
					levelLUT[c][v] = uint8(v)
				}
			}
		}
	}

	// Precompute luminance CDF equalization LUT when enabled.
	var eqLUT [256]uint8
	eqActive := false
	if cfg.equalize {
		var cdf [256]int
		running := 0
		cdfMin := 0
		for i, count := range lumaHist {
			running += count
			cdf[i] = running
			if cdfMin == 0 && running > 0 {
				cdfMin = running
			}
		}
		if total > cdfMin {
			eqActive = true
			denom := float64(total - cdfMin)
			for i := range 256 {
				if cdf[i] <= cdfMin {
					eqLUT[i] = 0
				} else {
					eqLUT[i] = thstClampU8(float64(cdf[i]-cdfMin) / denom * 255.0)
				}
			}
		}
	}

	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			r := in.Pix[po+0]
			g := in.Pix[po+1]
			b := in.Pix[po+2]
			a := in.Pix[po+3]

			if cfg.autoLevels {
				r = levelLUT[0][r]
				g = levelLUT[1][g]
				b = levelLUT[2][b]
			} else if eqActive {
				yOld := thstLumaU8(r, g, b)
				yNew := eqLUT[yOld]
				if yOld == 0 {
					r, g, b = yNew, yNew, yNew
				} else {
					scale := float64(yNew) / float64(yOld)
					r = thstClampU8(float64(r) * scale)
					g = thstClampU8(float64(g) * scale)
					b = thstClampU8(float64(b) * scale)
				}
			}

			if cfg.fixPBR {
				r = thstClampIntU8(int(r), cfg.pbrMin, cfg.pbrMax)
				g = thstClampIntU8(int(g), cfg.pbrMin, cfg.pbrMax)
				b = thstClampIntU8(int(b), cfg.pbrMin, cfg.pbrMax)
			}

			qo := do + x*4
			out.Pix[qo+0] = r
			out.Pix[qo+1] = g
			out.Pix[qo+2] = b
			out.Pix[qo+3] = a
		}
	}
	return out
}
