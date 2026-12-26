package mediasprite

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
	thblDefaultFactor   = 0.5
	thblDefaultContrast = 0.2
	thblMinContrast     = 0.001
	thblMaxContrast     = 1.0
)

// TexHeightBlendOptions configures TexHeightBlend and TexHeightBlendFile.
// Use DefaultTexHeightBlendOptions when overriding non-zero defaults to zero
// (such as Factor: 0); a bare zero-value TexHeightBlendOptions{} applies
// Factor=0.5, Contrast=0.2, Offset=0, and Linear=false.
type TexHeightBlendOptions struct {
	Factor      float64
	FactorSet   bool
	Contrast    float64
	ContrastSet bool
	Offset      float64
	Linear      bool
	HeightAPath string
	HeightBPath string
	MaskPath    string
	MaskOut     string
}

// DefaultTexHeightBlendOptions returns height-blend options with all defaults explicitly set.
func DefaultTexHeightBlendOptions() TexHeightBlendOptions {
	return TexHeightBlendOptions{
		Factor:      thblDefaultFactor,
		FactorSet:   true,
		Contrast:    thblDefaultContrast,
		ContrastSet: true,
		Offset:      0.0,
		Linear:      false,
	}
}

// TexHeightBlendReport summarizes a completed height-based two-material texture blend.
type TexHeightBlendReport struct {
	InputA      string  `json:"inputA,omitempty"`
	InputB      string  `json:"inputB,omitempty"`
	HeightA     string  `json:"heightA,omitempty"`
	HeightB     string  `json:"heightB,omitempty"`
	Mask        string  `json:"mask,omitempty"`
	Output      string  `json:"output,omitempty"`
	MaskOut     string  `json:"maskOut,omitempty"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Factor      float64 `json:"factor"`
	Contrast    float64 `json:"contrast"`
	Offset      float64 `json:"offset"`
	Linear      bool    `json:"linear"`
	UsedHeightA bool    `json:"usedHeightA"`
	UsedHeightB bool    `json:"usedHeightB"`
	UsedMask    bool    `json:"usedMask"`
	MeanBlendB  float64 `json:"meanBlendB"`
	CoverageB   float64 `json:"coverageB"`
}

type thblResolved struct {
	factor   float64
	contrast float64
	offset   float64
	linear   bool
}

type thblRGBA struct {
	r, g, b, a float64
}

// TexHeightBlend blends two material textures (imgA and imgB) using their heightmaps
// (heightA and heightB, falling back to each image's luminance when nil) and an
// optional spatial weight mask. It returns the blended NRGBA texture, the computed
// grayscale height-blend mask (0=Material A, 255=Material B), and summary metrics.
// Secondary inputs whose dimensions differ from imgA are bilinearly resampled to match.
func TexHeightBlend(imgA, imgB, heightA, heightB, mask image.Image, opts TexHeightBlendOptions) (*image.NRGBA, *image.NRGBA, TexHeightBlendReport, error) {
	if imgA == nil {
		return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: material A image is nil")
	}
	if imgB == nil {
		return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: material B image is nil")
	}

	inA := mediatexpack.InternalToNRGBA(imgA)
	w, h := inA.Bounds().Dx(), inA.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: material A image is empty")
	}

	inB := mediatexpack.InternalToNRGBA(imgB)
	if inB.Bounds().Dx() <= 0 || inB.Bounds().Dy() <= 0 {
		return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: material B image is empty")
	}

	var inHA *image.NRGBA
	if heightA != nil {
		inHA = mediatexpack.InternalToNRGBA(heightA)
		if inHA.Bounds().Dx() <= 0 || inHA.Bounds().Dy() <= 0 {
			return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: height A image is empty")
		}
	}

	var inHB *image.NRGBA
	if heightB != nil {
		inHB = mediatexpack.InternalToNRGBA(heightB)
		if inHB.Bounds().Dx() <= 0 || inHB.Bounds().Dy() <= 0 {
			return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: height B image is empty")
		}
	}

	var inMask *image.NRGBA
	if mask != nil {
		inMask = mediatexpack.InternalToNRGBA(mask)
		if inMask.Bounds().Dx() <= 0 || inMask.Bounds().Dy() <= 0 {
			return nil, nil, TexHeightBlendReport{}, fmt.Errorf("media: mask image is empty")
		}
	}

	cfg, err := thblResolveOptions(opts)
	if err != nil {
		return nil, nil, TexHeightBlendReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	maskOut := image.NewNRGBA(image.Rect(0, 0, w, h))

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	sameB := inB.Bounds().Dx() == w && inB.Bounds().Dy() == h
	sameHA := inHA != nil && inHA.Bounds().Dx() == w && inHA.Bounds().Dy() == h
	sameHB := inHB != nil && inHB.Bounds().Dx() == w && inHB.Bounds().Dy() == h
	sameMask := inMask != nil && inMask.Bounds().Dx() == w && inMask.Bounds().Dy() == h

	var sumT float64
	var countB int

	for y := range h {
		v := (float64(y) + 0.5) * invH
		aRow := y * inA.Stride
		oRow := y * out.Stride
		mRow := y * maskOut.Stride

		for x := range w {
			u := (float64(x) + 0.5) * invW
			aOff := aRow + x*4
			colA := thblRGBA{
				r: float64(inA.Pix[aOff+0]) / 255.0,
				g: float64(inA.Pix[aOff+1]) / 255.0,
				b: float64(inA.Pix[aOff+2]) / 255.0,
				a: float64(inA.Pix[aOff+3]) / 255.0,
			}

			var colB thblRGBA
			if sameB {
				bOff := y*inB.Stride + x*4
				colB = thblRGBA{
					r: float64(inB.Pix[bOff+0]) / 255.0,
					g: float64(inB.Pix[bOff+1]) / 255.0,
					b: float64(inB.Pix[bOff+2]) / 255.0,
					a: float64(inB.Pix[bOff+3]) / 255.0,
				}
			} else {
				colB = thblSampleBilinear(inB, u, v)
			}

			var hA float64
			if inHA != nil {
				if sameHA {
					hA = thblPixelLuma(inHA, x, y)
				} else {
					hA = thblLuma(thblSampleBilinear(inHA, u, v))
				}
			} else {
				hA = thblLuma(colA)
			}

			var hB float64
			if inHB != nil {
				if sameHB {
					hB = thblPixelLuma(inHB, x, y)
				} else {
					hB = thblLuma(thblSampleBilinear(inHB, u, v))
				}
			} else {
				hB = thblLuma(colB)
			}

			m := cfg.factor
			if inMask != nil {
				var ml float64
				if sameMask {
					ml = thblPixelLuma(inMask, x, y)
				} else {
					ml = thblLuma(thblSampleBilinear(inMask, u, v))
				}
				m = thblClamp01(ml + (cfg.factor-0.5)*2.0)
			}

			var t float64
			switch {
			case m <= 0 && cfg.offset >= 0:
				t = 0
			case m >= 1 && cfg.offset <= 0:
				t = 1
			default:
				eA := hA + (1.0 - m) + cfg.offset
				eB := hB + m
				ma := math.Max(eA, eB) - cfg.contrast
				wA := math.Max(eA-ma, 0)
				wB := math.Max(eB-ma, 0)
				sum := wA + wB
				if sum > 0 {
					t = wB / sum
				} else {
					t = m
				}
			}
			t = thblClamp01(t)

			sumT += t
			if t >= 0.5 {
				countB++
			}

			var outR, outG, outB float64
			if cfg.linear {
				outR = thblLinearToSRGB(thblLerp(thblSRGBToLinear(colA.r), thblSRGBToLinear(colB.r), t))
				outG = thblLinearToSRGB(thblLerp(thblSRGBToLinear(colA.g), thblSRGBToLinear(colB.g), t))
				outB = thblLinearToSRGB(thblLerp(thblSRGBToLinear(colA.b), thblSRGBToLinear(colB.b), t))
			} else {
				outR = thblLerp(colA.r, colB.r, t)
				outG = thblLerp(colA.g, colB.g, t)
				outB = thblLerp(colA.b, colB.b, t)
			}
			outA := thblLerp(colA.a, colB.a, t)

			oOff := oRow + x*4
			out.Pix[oOff+0] = thblToU8(outR)
			out.Pix[oOff+1] = thblToU8(outG)
			out.Pix[oOff+2] = thblToU8(outB)
			out.Pix[oOff+3] = thblToU8(outA)

			mv := thblToU8(t)
			mOff := mRow + x*4
			maskOut.Pix[mOff+0] = mv
			maskOut.Pix[mOff+1] = mv
			maskOut.Pix[mOff+2] = mv
			maskOut.Pix[mOff+3] = 255
		}
	}

	total := float64(w * h)
	report := TexHeightBlendReport{
		Width:       w,
		Height:      h,
		Factor:      cfg.factor,
		Contrast:    cfg.contrast,
		Offset:      cfg.offset,
		Linear:      cfg.linear,
		UsedHeightA: inHA != nil,
		UsedHeightB: inHB != nil,
		UsedMask:    inMask != nil,
		MeanBlendB:  thblRound6(sumT / total),
		CoverageB:   thblRound6(float64(countB) / total),
	}
	return out, maskOut, report, nil
}

// TexHeightBlendFile reads Material A and B textures (and optional heightmaps/mask from opts),
// runs TexHeightBlend, and atomically writes the blended PNG to outPath (and optional blend mask
// PNG to opts.MaskOut).
func TexHeightBlendFile(aPath, bPath, outPath string, opts TexHeightBlendOptions) (TexHeightBlendReport, error) {
	if strings.TrimSpace(aPath) == "" {
		return TexHeightBlendReport{}, fmt.Errorf("media: material A path is empty")
	}
	if strings.TrimSpace(bPath) == "" {
		return TexHeightBlendReport{}, fmt.Errorf("media: material B path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexHeightBlendReport{}, fmt.Errorf("media: output path is empty")
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexHeightBlendReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}
	maskOutPath := strings.TrimSpace(opts.MaskOut)
	if maskOutPath != "" {
		if ext := strings.ToLower(filepath.Ext(maskOutPath)); ext != ".png" {
			return TexHeightBlendReport{}, diag.Usagef("media: unsupported mask-out extension %q (want .png)", ext)
		}
	}
	if _, err := thblResolveOptions(opts); err != nil {
		return TexHeightBlendReport{}, err
	}

	imgA, err := thblDecodeFile(aPath)
	if err != nil {
		return TexHeightBlendReport{}, err
	}
	imgB, err := thblDecodeFile(bPath)
	if err != nil {
		return TexHeightBlendReport{}, err
	}

	var heightA image.Image
	heightAPath := strings.TrimSpace(opts.HeightAPath)
	if heightAPath != "" {
		heightA, err = thblDecodeFile(heightAPath)
		if err != nil {
			return TexHeightBlendReport{}, err
		}
	}

	var heightB image.Image
	heightBPath := strings.TrimSpace(opts.HeightBPath)
	if heightBPath != "" {
		heightB, err = thblDecodeFile(heightBPath)
		if err != nil {
			return TexHeightBlendReport{}, err
		}
	}

	var maskImg image.Image
	maskPath := strings.TrimSpace(opts.MaskPath)
	if maskPath != "" {
		maskImg, err = thblDecodeFile(maskPath)
		if err != nil {
			return TexHeightBlendReport{}, err
		}
	}

	blended, blendMask, report, err := TexHeightBlend(imgA, imgB, heightA, heightB, maskImg, opts)
	if err != nil {
		return TexHeightBlendReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexHeightBlendReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, blended); err != nil {
		return TexHeightBlendReport{}, err
	}

	if maskOutPath != "" {
		if err := os.MkdirAll(filepath.Dir(maskOutPath), 0o755); err != nil {
			return TexHeightBlendReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(maskOutPath), err)
		}
		if err := mediaexr.WritePNG(maskOutPath, blendMask); err != nil {
			return TexHeightBlendReport{}, err
		}
	}

	report.InputA = aPath
	report.InputB = bPath
	report.HeightA = heightAPath
	report.HeightB = heightBPath
	report.Mask = maskPath
	report.Output = outPath
	report.MaskOut = maskOutPath
	return report, nil
}

func thblResolveOptions(opts TexHeightBlendOptions) (thblResolved, error) {
	factor := opts.Factor
	if !opts.FactorSet && factor == 0 {
		factor = thblDefaultFactor
	}
	if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
		return thblResolved{}, fmt.Errorf("media: factor must be in [0, 1], got %v", factor)
	}

	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = thblDefaultContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < thblMinContrast || contrast > thblMaxContrast {
		return thblResolved{}, fmt.Errorf("media: contrast must be in [%g, %g], got %v", thblMinContrast, thblMaxContrast, contrast)
	}

	offset := opts.Offset
	if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -1 || offset > 1 {
		return thblResolved{}, fmt.Errorf("media: offset must be in [-1, 1], got %v", offset)
	}

	return thblResolved{
		factor:   factor,
		contrast: contrast,
		offset:   offset,
		linear:   opts.Linear,
	}, nil
}

func thblDecodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("media: decode %s: %w", path, err)
	}
	return img, nil
}

func thblSampleBilinear(img *image.NRGBA, u, v float64) thblRGBA {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()

	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	x1 := x0 + 1
	y1 := y0 + 1

	x0 = thblClampInt(x0, 0, w-1)
	x1 = thblClampInt(x1, 0, w-1)
	y0 = thblClampInt(y0, 0, h-1)
	y1 = thblClampInt(y1, 0, h-1)

	c00 := thblPixelRGBA(img, x0, y0)
	c10 := thblPixelRGBA(img, x1, y0)
	c01 := thblPixelRGBA(img, x0, y1)
	c11 := thblPixelRGBA(img, x1, y1)

	topR := thblLerp(c00.r, c10.r, tx)
	topG := thblLerp(c00.g, c10.g, tx)
	topB := thblLerp(c00.b, c10.b, tx)
	topA := thblLerp(c00.a, c10.a, tx)

	botR := thblLerp(c01.r, c11.r, tx)
	botG := thblLerp(c01.g, c11.g, tx)
	botB := thblLerp(c01.b, c11.b, tx)
	botA := thblLerp(c01.a, c11.a, tx)

	return thblRGBA{
		r: thblLerp(topR, botR, ty),
		g: thblLerp(topG, botG, ty),
		b: thblLerp(topB, botB, ty),
		a: thblLerp(topA, botA, ty),
	}
}

func thblPixelRGBA(img *image.NRGBA, x, y int) thblRGBA {
	off := y*img.Stride + x*4
	return thblRGBA{
		r: float64(img.Pix[off+0]) / 255.0,
		g: float64(img.Pix[off+1]) / 255.0,
		b: float64(img.Pix[off+2]) / 255.0,
		a: float64(img.Pix[off+3]) / 255.0,
	}
}

func thblPixelLuma(img *image.NRGBA, x, y int) float64 {
	off := y*img.Stride + x*4
	r := float64(img.Pix[off+0]) / 255.0
	g := float64(img.Pix[off+1]) / 255.0
	b := float64(img.Pix[off+2]) / 255.0
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func thblLuma(c thblRGBA) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func thblLerp(a, b, t float64) float64 {
	return a*(1.0-t) + b*t
}

func thblSRGBToLinear(c float64) float64 {
	c = thblClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func thblLinearToSRGB(c float64) float64 {
	c = thblClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func thblClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func thblClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thblToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func thblRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
