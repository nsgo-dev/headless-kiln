package mediatexthatch

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexStatsOptions configures texture QA inspection and optional CI budget gates
// for InspectTexStats and InspectTexStatsFile.
type TexStatsOptions struct {
	// MaxSize fails the budget check when Width > MaxSize or Height > MaxSize (0 disables).
	MaxSize int
	// RequirePOT fails the budget check when either dimension is not a power of two.
	RequirePOT bool
	// RequireSquare fails the budget check when Width != Height.
	RequireSquare bool
	// RequireMultipleOf4 fails the budget check when either dimension is not divisible by 4.
	RequireMultipleOf4 bool
	// RequireOpaque fails the budget check when any pixel has A < 255.
	RequireOpaque bool
	// MaxSeamError fails the budget check when SeamError > MaxSeamError (0 disables).
	MaxSeamError float64
}

// DefaultTexStatsOptions returns texture inspection options with all budget gates disabled.
func DefaultTexStatsOptions() TexStatsOptions {
	return TexStatsOptions{}
}

// TexStatsVRAM holds estimated GPU VRAM footprints in bytes including a full
// mipmap chain (~4/3x base level), rounded to hardware compression blocks per mip.
type TexStatsVRAM struct {
	RGBA8Bytes   int64 `json:"rgba8Bytes"`
	BC1Bytes     int64 `json:"bc1Bytes"`
	BC7Bytes     int64 `json:"bc7Bytes"`
	ASTC6x6Bytes int64 `json:"astc6x6Bytes"`
}

// TexStatsReport summarizes texture dimensions, alignment, alpha usage, color
// statistics, seamlessness, estimated GPU VRAM, and budget gate results.
type TexStatsReport struct {
	Input               string       `json:"input,omitempty"`
	Width               int          `json:"width"`
	Height              int          `json:"height"`
	FileBytes           int64        `json:"fileBytes"`
	AspectRatio         float64      `json:"aspectRatio"`
	IsPowerOfTwo        bool         `json:"isPowerOfTwo"`
	IsSquare            bool         `json:"isSquare"`
	IsMultipleOf4       bool         `json:"isMultipleOf4"`
	HasTransparency     bool         `json:"hasTransparency"`
	AlphaKind           string       `json:"alphaKind"`
	OpaqueFraction      float64      `json:"opaqueFraction"`
	TransparentFraction float64      `json:"transparentFraction"`
	UniqueColors        int          `json:"uniqueColors"`
	IsGrayscale         bool         `json:"isGrayscale"`
	MinRGBA             [4]uint8     `json:"minRGBA"`
	MaxRGBA             [4]uint8     `json:"maxRGBA"`
	MeanRGBA            [4]float64   `json:"meanRGBA"`
	MeanLuma            float64      `json:"meanLuma"`
	SeamError           float64      `json:"seamError"`
	VRAM                TexStatsVRAM `json:"vram"`
	Violations          []string     `json:"violations,omitempty"`
	Pass                bool         `json:"pass"`
}

// InspectTexStats analyzes img for game-asset QA metrics, GPU VRAM estimates,
// and optional budget gates. It returns (report, nil) even when report.Pass is
// false so callers can print the full report before exiting non-zero.
func InspectTexStats(img image.Image, opts TexStatsOptions) (TexStatsReport, error) {
	if img == nil {
		return TexStatsReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tstsValidateOptions(opts); err != nil {
		return TexStatsReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return TexStatsReport{}, fmt.Errorf("media: input image is empty (%dx%d)", w, h)
	}

	minRGBA := [4]uint8{255, 255, 255, 255}
	maxRGBA := [4]uint8{0, 0, 0, 0}
	var sumR, sumG, sumB, sumA uint64
	var opaqueCount, transparentCount, semiCount int
	isGrayscale := true
	colors := make(map[uint32]struct{})

	for y := range h {
		row := y * in.Stride
		for x := range w {
			off := row + x*4
			r := in.Pix[off+0]
			g := in.Pix[off+1]
			b := in.Pix[off+2]
			a := in.Pix[off+3]

			if r < minRGBA[0] {
				minRGBA[0] = r
			}
			if g < minRGBA[1] {
				minRGBA[1] = g
			}
			if b < minRGBA[2] {
				minRGBA[2] = b
			}
			if a < minRGBA[3] {
				minRGBA[3] = a
			}
			if r > maxRGBA[0] {
				maxRGBA[0] = r
			}
			if g > maxRGBA[1] {
				maxRGBA[1] = g
			}
			if b > maxRGBA[2] {
				maxRGBA[2] = b
			}
			if a > maxRGBA[3] {
				maxRGBA[3] = a
			}

			sumR += uint64(r)
			sumG += uint64(g)
			sumB += uint64(b)
			sumA += uint64(a)

			switch a {
			case 255:
				opaqueCount++
			case 0:
				transparentCount++
			default:
				semiCount++
			}

			if isGrayscale && (r != g || g != b) {
				isGrayscale = false
			}

			key := uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | uint32(a)
			colors[key] = struct{}{}
		}
	}

	total := w * h
	totalF := float64(total)
	meanRGBA := [4]float64{
		float64(sumR) / totalF,
		float64(sumG) / totalF,
		float64(sumB) / totalF,
		float64(sumA) / totalF,
	}
	meanLuma := (0.2126*meanRGBA[0] + 0.7152*meanRGBA[1] + 0.0722*meanRGBA[2]) / 255.0

	alphaKind := "opaque"
	if semiCount > 0 {
		alphaKind = "gradient"
	} else if transparentCount > 0 {
		alphaKind = "cutout"
	}

	report := TexStatsReport{
		Width:               w,
		Height:              h,
		AspectRatio:         float64(w) / float64(h),
		IsPowerOfTwo:        tstsIsPowerOfTwo(w) && tstsIsPowerOfTwo(h),
		IsSquare:            w == h,
		IsMultipleOf4:       w%4 == 0 && h%4 == 0,
		HasTransparency:     opaqueCount < total,
		AlphaKind:           alphaKind,
		OpaqueFraction:      float64(opaqueCount) / totalF,
		TransparentFraction: float64(transparentCount) / totalF,
		UniqueColors:        len(colors),
		IsGrayscale:         isGrayscale,
		MinRGBA:             minRGBA,
		MaxRGBA:             maxRGBA,
		MeanRGBA:            meanRGBA,
		MeanLuma:            meanLuma,
		SeamError:           tstsSeamError(in),
		VRAM:                tstsEstimateVRAM(w, h),
	}

	report.Violations = tstsCheckViolations(report, opts)
	report.Pass = len(report.Violations) == 0
	return report, nil
}

// InspectTexStatsFile decodes an image from inPath and inspects it with InspectTexStats.
func InspectTexStatsFile(inPath string, opts TexStatsOptions) (TexStatsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexStatsReport{}, fmt.Errorf("media: input path is empty")
	}
	if err := tstsValidateOptions(opts); err != nil {
		return TexStatsReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexStatsReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return TexStatsReport{}, fmt.Errorf("media: stat %s: %w", inPath, err)
	}

	src, _, err := image.Decode(f)
	if err != nil {
		return TexStatsReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	report, err := InspectTexStats(src, opts)
	if err != nil {
		return TexStatsReport{}, err
	}
	report.Input = inPath
	report.FileBytes = fi.Size()
	return report, nil
}

func tstsValidateOptions(opts TexStatsOptions) error {
	if opts.MaxSize < 0 {
		return fmt.Errorf("media: max-size must be >= 0, got %d", opts.MaxSize)
	}
	if math.IsNaN(opts.MaxSeamError) || math.IsInf(opts.MaxSeamError, 0) || opts.MaxSeamError < 0 || opts.MaxSeamError > 1 {
		return fmt.Errorf("media: max-seam-error must be in [0, 1], got %v", opts.MaxSeamError)
	}
	return nil
}

func tstsIsPowerOfTwo(n int) bool {
	return n > 0 && (n&(n-1)) == 0
}

// tstsSeamError computes the mean absolute RGB difference in [0, 1] across
// opposite horizontal (x=0 vs x=W-1) and vertical (y=0 vs y=H-1) wrap edges.
func tstsSeamError(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return 0
	}
	var sum float64
	for y := range h {
		row := y * img.Stride
		lOff := row
		rOff := row + (w-1)*4
		dr := math.Abs(float64(img.Pix[lOff+0])-float64(img.Pix[rOff+0])) / 255.0
		dg := math.Abs(float64(img.Pix[lOff+1])-float64(img.Pix[rOff+1])) / 255.0
		db := math.Abs(float64(img.Pix[lOff+2])-float64(img.Pix[rOff+2])) / 255.0
		sum += (dr + dg + db) / 3.0
	}
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		tOff := topRow + x*4
		bOff := botRow + x*4
		dr := math.Abs(float64(img.Pix[tOff+0])-float64(img.Pix[bOff+0])) / 255.0
		dg := math.Abs(float64(img.Pix[tOff+1])-float64(img.Pix[bOff+1])) / 255.0
		db := math.Abs(float64(img.Pix[tOff+2])-float64(img.Pix[bOff+2])) / 255.0
		sum += (dr + dg + db) / 3.0
	}
	return sum / float64(w+h)
}

// tstsEstimateVRAM sums GPU memory bytes across the full mipmap chain down to 1x1.
// Block-compressed formats round each mip level up to whole hardware blocks:
// BC1 = 4x4 @ 8 bytes (4 bpp), BC7/ASTC4x4 = 4x4 @ 16 bytes (8 bpp), ASTC6x6 = 6x6 @ 16 bytes (~3.56 bpp).
func tstsEstimateVRAM(w, h int) TexStatsVRAM {
	var v TexStatsVRAM
	lw, lh := w, h
	for {
		v.RGBA8Bytes += int64(lw) * int64(lh) * 4
		v.BC1Bytes += int64((lw+3)/4) * int64((lh+3)/4) * 8
		v.BC7Bytes += int64((lw+3)/4) * int64((lh+3)/4) * 16
		v.ASTC6x6Bytes += int64((lw+5)/6) * int64((lh+5)/6) * 16
		if lw <= 1 && lh <= 1 {
			break
		}
		lw = max(1, lw/2)
		lh = max(1, lh/2)
	}
	return v
}

func tstsCheckViolations(r TexStatsReport, opts TexStatsOptions) []string {
	var v []string
	if opts.MaxSize > 0 && (r.Width > opts.MaxSize || r.Height > opts.MaxSize) {
		v = append(v, fmt.Sprintf("dimensions %dx%d exceed max-size %d", r.Width, r.Height, opts.MaxSize))
	}
	if opts.RequirePOT && !r.IsPowerOfTwo {
		v = append(v, fmt.Sprintf("dimensions %dx%d are not power-of-two", r.Width, r.Height))
	}
	if opts.RequireSquare && !r.IsSquare {
		v = append(v, fmt.Sprintf("dimensions %dx%d are not square", r.Width, r.Height))
	}
	if opts.RequireMultipleOf4 && !r.IsMultipleOf4 {
		v = append(v, fmt.Sprintf("dimensions %dx%d are not a multiple of 4 (required for BCn/ETC2 block compression)", r.Width, r.Height))
	}
	if opts.RequireOpaque && r.HasTransparency {
		v = append(v, fmt.Sprintf("texture has transparency (alpha=%s, opaque=%.1f%%)", r.AlphaKind, r.OpaqueFraction*100.0))
	}
	if opts.MaxSeamError > 0 && r.SeamError > opts.MaxSeamError {
		v = append(v, fmt.Sprintf("seam error %.4f exceeds max-seam-error %.4f", r.SeamError, opts.MaxSeamError))
	}
	return v
}
