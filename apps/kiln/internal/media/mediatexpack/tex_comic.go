package mediatexpack

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexComicOptions configures StylizeComicImage and StylizeComicFile.
// Use DefaultTexComicOptions when overriding boolean or float defaults to zero
// (such as HalftoneSize: 0 or PreserveAlpha: false); a bare zero-value
// TexComicOptions{} applies the comic defaults (Levels=5, EdgeStrength=0.85,
// EdgeThreshold=0.2, InkColor="#101014", HalftoneSize=6.0, HalftoneAngleDeg=45.0,
// HalftoneStrength=0.35, Saturation=1.15, PreserveAlpha=true).
type TexComicOptions struct {
	Levels              int
	EdgeStrength        float64
	EdgeStrengthSet     bool
	EdgeThreshold       float64
	InkColor            string
	HalftoneSize        float64
	HalftoneSizeSet     bool
	HalftoneAngleDeg    float64
	HalftoneAngleSet    bool
	HalftoneStrength    float64
	HalftoneStrengthSet bool
	Saturation          float64
	SaturationSet       bool
	PreserveAlpha       bool
	PreserveAlphaSet    bool
}

// DefaultTexComicOptions returns comic stylization options with all defaults explicitly set.
func DefaultTexComicOptions() TexComicOptions {
	return TexComicOptions{
		Levels:              5,
		EdgeStrength:        0.85,
		EdgeStrengthSet:     true,
		EdgeThreshold:       0.2,
		InkColor:            "#101014",
		HalftoneSize:        6.0,
		HalftoneSizeSet:     true,
		HalftoneAngleDeg:    45.0,
		HalftoneAngleSet:    true,
		HalftoneStrength:    0.35,
		HalftoneStrengthSet: true,
		Saturation:          1.15,
		SaturationSet:       true,
		PreserveAlpha:       true,
		PreserveAlphaSet:    true,
	}
}

// TexComicReport summarizes a comic stylization pass.
type TexComicReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Levels          int     `json:"levels"`
	EdgePixels      int     `json:"edgePixels"`
	EdgeCoveragePct float64 `json:"edgeCoveragePct"`
	HalftoneSize    float64 `json:"halftoneSize"`
}

// ParseTexComicInkColor parses a #RRGGBB hex color string into 8-bit RGB channels.
func ParseTexComicInkColor(s string) (uint8, uint8, uint8, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return 0, 0, 0, fmt.Errorf("invalid ink color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(trimmed[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("invalid ink color %q (want #RRGGBB)", s)
	}
	return uint8((v >> 16) & 0xff), uint8((v >> 8) & 0xff), uint8(v & 0xff), nil
}

type tcmcResolved struct {
	levels           int
	edgeStrength     float64
	edgeThreshold    float64
	inkR, inkG, inkB float64
	halftoneSize     float64
	halftoneAngleDeg float64
	halftoneStrength float64
	saturation       float64
	preserveAlpha    bool
}

// StylizeComicImage applies edge-preserving pre-smoothing, saturation boost,
// tone-band posterization, rotated Ben-Day halftone dot screening, and Sobel
// dark-ink contour outlines to src using deterministic CPU math.
func StylizeComicImage(src image.Image, opts TexComicOptions) (*image.NRGBA, TexComicReport, error) {
	if src == nil {
		return nil, TexComicReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexComicReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcmcResolveOptions(opts)
	if err != nil {
		return nil, TexComicReport{}, err
	}

	smooth := tcmcBilateral3x3(in, w, h)
	edgeMag := tcmcSobelEdges(smooth, w, h)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	scale := float64(cfg.levels - 1)
	rad := cfg.halftoneAngleDeg * math.Pi / 180.0
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)
	useHalftone := cfg.halftoneSize > 0 && cfg.halftoneStrength > 0
	var aa float64
	if useHalftone {
		aa = 0.8 / cfg.halftoneSize
		if aa < 0.03 {
			aa = 0.03
		} else if aa > 0.15 {
			aa = 0.15
		}
	}
	edgeSpan := math.Max(0.05, 0.25*(1.0-cfg.edgeThreshold))

	edgePixels := 0
	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		rowOff := y * w
		py := float64(y) + 0.5
		for x := range w {
			idx := rowOff + x
			si := idx * 3
			r := smooth[si+0]
			g := smooth[si+1]
			b := smooth[si+2]

			// Saturation boost for comic color pop.
			luma := 0.2126*r + 0.7152*g + 0.0722*b
			r = Clamp01(luma + (r-luma)*cfg.saturation)
			g = Clamp01(luma + (g-luma)*cfg.saturation)
			b = Clamp01(luma + (b-luma)*cfg.saturation)

			// Tone-band posterization per channel.
			r = math.Round(r*scale) / scale
			g = math.Round(g*scale) / scale
			b = math.Round(b*scale) / scale

			// Rotated Ben-Day / manga halftone dot screening in midtones and shadows.
			if useHalftone {
				px := float64(x) + 0.5
				u := (px*cosA + py*sinA) / cfg.halftoneSize
				v := (-px*sinA + py*cosA) / cfg.halftoneSize
				fu := u - math.Floor(u) - 0.5
				fv := v - math.Floor(v) - 0.5
				dist := math.Hypot(fu, fv)

				postLuma := 0.2126*r + 0.7152*g + 0.0722*b
				darkness := Clamp01(1.0 - postLuma)
				if darkness > 0.02 {
					dotRadius := 0.48 * math.Sqrt(darkness)
					dotMask := 1.0 - tcmcSmoothstep(dotRadius-aa, dotRadius+aa, dist)
					if dotMask > 0 {
						blend := dotMask * cfg.halftoneStrength * (0.35 + 0.65*darkness)
						r = r*(1.0-blend) + cfg.inkR*blend
						g = g*(1.0-blend) + cfg.inkG*blend
						b = b*(1.0-blend) + cfg.inkB*blend
					}
				}
			}

			// Dark-ink Sobel contour overlay.
			mag := edgeMag[idx]
			if mag >= cfg.edgeThreshold {
				edgePixels++
				if cfg.edgeStrength > 0 {
					t := Clamp01((mag - cfg.edgeThreshold) / edgeSpan)
					inkBlend := (0.35 + 0.65*t) * cfg.edgeStrength
					r = r*(1.0-inkBlend) + cfg.inkR*inkBlend
					g = g*(1.0-inkBlend) + cfg.inkG*inkBlend
					b = b*(1.0-inkBlend) + cfg.inkB*inkBlend
				}
			}

			qo := do + x*4
			out.Pix[qo+0] = QuantizeU8(r)
			out.Pix[qo+1] = QuantizeU8(g)
			out.Pix[qo+2] = QuantizeU8(b)
			if cfg.preserveAlpha {
				out.Pix[qo+3] = in.Pix[so+x*4+3]
			} else {
				out.Pix[qo+3] = 255
			}
		}
	}

	report := TexComicReport{
		Width:           w,
		Height:          h,
		Levels:          cfg.levels,
		EdgePixels:      edgePixels,
		EdgeCoveragePct: 100.0 * float64(edgePixels) / float64(w*h),
		HalftoneSize:    cfg.halftoneSize,
	}
	return out, report, nil
}

// StylizeComicFile reads a PNG or JPEG image from inPath, applies StylizeComicImage,
// and atomically writes the stylized result as PNG or JPEG (based on outPath extension) to outPath.
func StylizeComicFile(inPath, outPath string, opts TexComicOptions) (TexComicReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexComicReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexComicReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcmcResolveOptions(opts); err != nil {
		return TexComicReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexComicReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexComicReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexComicReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := StylizeComicImage(src, opts)
	if err != nil {
		return TexComicReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexComicReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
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
		return TexComicReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcmcResolveOptions(opts TexComicOptions) (tcmcResolved, error) {
	levels := opts.Levels
	if levels == 0 {
		levels = 5
	}
	if levels < 2 || levels > 16 {
		return tcmcResolved{}, fmt.Errorf("media: levels must be between 2 and 16, got %d", levels)
	}

	edgeStrength := opts.EdgeStrength
	if !opts.EdgeStrengthSet && edgeStrength == 0 {
		edgeStrength = 0.85
	}
	if err := tcmcCheckRange("edge-strength", edgeStrength, 0.0, 1.0); err != nil {
		return tcmcResolved{}, err
	}

	edgeThreshold := opts.EdgeThreshold
	if edgeThreshold == 0 {
		edgeThreshold = 0.2
	}
	if err := tcmcCheckRange("edge-threshold", edgeThreshold, 0.05, 0.95); err != nil {
		return tcmcResolved{}, err
	}

	inkHex := strings.TrimSpace(opts.InkColor)
	if inkHex == "" {
		inkHex = "#101014"
	}
	inkR, inkG, inkB, err := ParseTexComicInkColor(inkHex)
	if err != nil {
		return tcmcResolved{}, fmt.Errorf("media: %w", err)
	}

	halftoneSize := opts.HalftoneSize
	if !opts.HalftoneSizeSet && halftoneSize == 0 {
		halftoneSize = 6.0
	}
	if math.IsNaN(halftoneSize) || math.IsInf(halftoneSize, 0) || (halftoneSize != 0 && (halftoneSize < 2.0 || halftoneSize > 32.0)) {
		return tcmcResolved{}, fmt.Errorf("media: halftone-size must be 0 or between 2 and 32, got %v", halftoneSize)
	}

	halftoneAngle := opts.HalftoneAngleDeg
	if !opts.HalftoneAngleSet && halftoneAngle == 0 {
		halftoneAngle = 45.0
	}
	if math.IsNaN(halftoneAngle) || math.IsInf(halftoneAngle, 0) {
		return tcmcResolved{}, fmt.Errorf("media: halftone-angle must be finite, got %v", halftoneAngle)
	}

	halftoneStrength := opts.HalftoneStrength
	if !opts.HalftoneStrengthSet && halftoneStrength == 0 {
		halftoneStrength = 0.35
	}
	if err := tcmcCheckRange("halftone-strength", halftoneStrength, 0.0, 1.0); err != nil {
		return tcmcResolved{}, err
	}

	saturation := opts.Saturation
	if !opts.SaturationSet && saturation == 0 {
		saturation = 1.15
	}
	if err := tcmcCheckRange("saturation", saturation, 0.0, 2.5); err != nil {
		return tcmcResolved{}, err
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	return tcmcResolved{
		levels:           levels,
		edgeStrength:     edgeStrength,
		edgeThreshold:    edgeThreshold,
		inkR:             float64(inkR) / 255.0,
		inkG:             float64(inkG) / 255.0,
		inkB:             float64(inkB) / 255.0,
		halftoneSize:     halftoneSize,
		halftoneAngleDeg: halftoneAngle,
		halftoneStrength: halftoneStrength,
		saturation:       saturation,
		preserveAlpha:    preserveAlpha,
	}, nil
}

func tcmcCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcmcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcmcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// tcmcBilateral3x3 applies a light edge-preserving 3x3 bilateral pass in [0,1] RGB
// so flat cel-shaded regions smooth out while hard contours remain sharp.
func tcmcBilateral3x3(in *image.NRGBA, w, h int) []float64 {
	src := make([]float64, w*h*3)
	for y := range h {
		so := y * in.Stride
		row := y * w * 3
		for x := range w {
			po := so + x*4
			si := row + x*3
			src[si+0] = float64(in.Pix[po+0]) / 255.0
			src[si+1] = float64(in.Pix[po+1]) / 255.0
			src[si+2] = float64(in.Pix[po+2]) / 255.0
		}
	}

	// Precomputed spatial weights for 3x3 offsets with sigma_s = 1.0.
	spatial := [3][3]float64{
		{math.Exp(-1.0), math.Exp(-0.5), math.Exp(-1.0)},
		{math.Exp(-0.5), 1.0, math.Exp(-0.5)},
		{math.Exp(-1.0), math.Exp(-0.5), math.Exp(-1.0)},
	}
	const invTwoSigmaR2 = 1.0 / (2.0 * 0.12 * 0.12)

	dst := make([]float64, w*h*3)
	for y := range h {
		row := y * w * 3
		for x := range w {
			ci := row + x*3
			cr, cg, cb := src[ci+0], src[ci+1], src[ci+2]
			var sumR, sumG, sumB, sumW float64
			for dy := -1; dy <= 1; dy++ {
				ny := tcmcClampInt(y+dy, 0, h-1)
				nrow := ny * w * 3
				for dx := -1; dx <= 1; dx++ {
					nx := tcmcClampInt(x+dx, 0, w-1)
					ni := nrow + nx*3
					nr, ng, nb := src[ni+0], src[ni+1], src[ni+2]
					dr, dg, db := nr-cr, ng-cg, nb-cb
					dist2 := dr*dr + dg*dg + db*db
					wt := spatial[dy+1][dx+1] * math.Exp(-dist2*invTwoSigmaR2)
					sumR += nr * wt
					sumG += ng * wt
					sumB += nb * wt
					sumW += wt
				}
			}
			invW := 1.0 / sumW
			dst[ci+0] = sumR * invW
			dst[ci+1] = sumG * invW
			dst[ci+2] = sumB * invW
		}
	}
	return dst
}

// tcmcSobelEdges computes normalized [0,1] Sobel edge magnitude from RGB and luma
// so both luminance steps and equiluminant chroma boundaries produce crisp contours.
func tcmcSobelEdges(rgb []float64, w, h int) []float64 {
	n := w * h
	luma := make([]float64, n)
	for i := range n {
		si := i * 3
		luma[i] = 0.2126*rgb[si+0] + 0.7152*rgb[si+1] + 0.0722*rgb[si+2]
	}

	out := make([]float64, n)
	for y := range h {
		ym := tcmcClampInt(y-1, 0, h-1) * w
		y0 := y * w
		yp := tcmcClampInt(y+1, 0, h-1) * w
		for x := range w {
			xm := tcmcClampInt(x-1, 0, w-1)
			xp := tcmcClampInt(x+1, 0, w-1)

			// Luma Sobel.
			gx := -luma[ym+xm] + luma[ym+xp] - 2.0*luma[y0+xm] + 2.0*luma[y0+xp] - luma[yp+xm] + luma[yp+xp]
			gy := -luma[ym+xm] - 2.0*luma[ym+x] - luma[ym+xp] + luma[yp+xm] + 2.0*luma[yp+x] + luma[yp+xp]
			best := math.Hypot(gx, gy) / 4.0

			// Per-channel RGB Sobel for chroma boundaries.
			for c := range 3 {
				tl := rgb[(ym+xm)*3+c]
				tc := rgb[(ym+x)*3+c]
				tr := rgb[(ym+xp)*3+c]
				ml := rgb[(y0+xm)*3+c]
				mr := rgb[(y0+xp)*3+c]
				bl := rgb[(yp+xm)*3+c]
				bc := rgb[(yp+x)*3+c]
				br := rgb[(yp+xp)*3+c]

				cgx := -tl + tr - 2.0*ml + 2.0*mr - bl + br
				cgy := -tl - 2.0*tc - tr + bl + 2.0*bc + br
				m := math.Hypot(cgx, cgy) / 4.0
				if m > best {
					best = m
				}
			}
			out[y0+x] = Clamp01(best)
		}
	}
	return out
}
