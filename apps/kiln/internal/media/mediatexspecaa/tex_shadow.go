package mediatexspecaa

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

// TexShadowOptions configures TexShadow and TexShadowFile.
type TexShadowOptions struct {
	OffsetX    int
	OffsetY    int
	Blur       float64
	Spread     int
	Color      string
	Opacity    float64
	Expand     bool
	ShadowOnly bool
}

// DefaultTexShadowOptions returns drop-shadow options with all defaults explicitly set.
func DefaultTexShadowOptions() TexShadowOptions {
	return TexShadowOptions{
		OffsetX:    4,
		OffsetY:    4,
		Blur:       4.0,
		Spread:     0,
		Color:      "#000000",
		Opacity:    0.65,
		Expand:     false,
		ShadowOnly: false,
	}
}

// TexShadowReport summarizes a completed drop-shadow or outer-glow pass.
type TexShadowReport struct {
	Input        string  `json:"input,omitempty"`
	Output       string  `json:"output,omitempty"`
	SrcWidth     int     `json:"srcWidth"`
	SrcHeight    int     `json:"srcHeight"`
	OutWidth     int     `json:"outWidth"`
	OutHeight    int     `json:"outHeight"`
	OffsetX      int     `json:"offsetX"`
	OffsetY      int     `json:"offsetY"`
	Blur         float64 `json:"blur"`
	Spread       int     `json:"spread"`
	Color        string  `json:"color"`
	Opacity      float64 `json:"opacity"`
	Expand       bool    `json:"expand"`
	ShadowOnly   bool    `json:"shadowOnly"`
	ShadowPixels int     `json:"shadowPixels"`
}

type tshdResolved struct {
	offsetX    int
	offsetY    int
	blur       float64
	spread     int
	colorHex   string
	r, g, b    uint8
	opacity    float64
	expand     bool
	shadowOnly bool
}

type tshdOffset struct {
	dx, dy int
}

// TexShadow composites a drop shadow, outer glow, or sticker outline behind a
// transparent-background 2D sprite using circular alpha dilation, separable
// Gaussian blur, and Porter-Duff source-over straight-alpha compositing.
func TexShadow(img image.Image, opts TexShadowOptions) (*image.NRGBA, TexShadowReport, error) {
	if img == nil {
		return nil, TexShadowReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexShadowReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tshdResolveOptions(opts)
	if err != nil {
		return nil, TexShadowReport{}, err
	}

	blurRad := 0
	if cfg.blur > 0 {
		blurRad = int(math.Ceil(3.0 * cfg.blur))
	}
	halo := cfg.spread + blurRad

	var padLeft, padTop, padRight, padBottom int
	if cfg.expand {
		if v := halo - cfg.offsetX; v > 0 {
			padLeft = v
		}
		if v := halo + cfg.offsetX; v > 0 {
			padRight = v
		}
		if v := halo - cfg.offsetY; v > 0 {
			padTop = v
		}
		if v := halo + cfg.offsetY; v > 0 {
			padBottom = v
		}
	}

	outW := srcW + padLeft + padRight
	outH := srcH + padTop + padBottom

	workW := srcW + 2*halo
	workH := srcH + 2*halo
	work := make([]float64, workW*workH)
	for y := range srcH {
		so := y * in.Stride
		wo := (y+halo)*workW + halo
		for x := range srcW {
			work[wo+x] = float64(in.Pix[so+x*4+3]) / 255.0
		}
	}

	if cfg.spread > 0 {
		work = tshdDilateCircular(work, workW, workH, cfg.spread)
	}
	if cfg.blur > 0 {
		work = tshdGaussianBlur(work, workW, workH, cfg.blur, blurRad)
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	shadowPixels := 0
	shdRf := float64(cfg.r)
	shdGf := float64(cfg.g)
	shdBf := float64(cfg.b)

	for oy := range outH {
		do := oy * out.Stride
		sy := oy - padTop
		wy := oy - padTop - cfg.offsetY + halo
		inSrcY := sy >= 0 && sy < srcH
		inWorkY := wy >= 0 && wy < workH
		var srcRowOff, workRowOff int
		if inSrcY {
			srcRowOff = sy * in.Stride
		}
		if inWorkY {
			workRowOff = wy * workW
		}

		for ox := range outW {
			var fgR, fgG, fgB, fgA uint8
			sx := ox - padLeft
			if inSrcY && sx >= 0 && sx < srcW {
				po := srcRowOff + sx*4
				fgR = in.Pix[po+0]
				fgG = in.Pix[po+1]
				fgB = in.Pix[po+2]
				fgA = in.Pix[po+3]
			}

			var saFloat float64
			wx := ox - padLeft - cfg.offsetX + halo
			if inWorkY && wx >= 0 && wx < workW {
				saFloat = work[workRowOff+wx] * cfg.opacity
				if saFloat < 0 {
					saFloat = 0
				} else if saFloat > 1 {
					saFloat = 1
				}
			}
			saU8 := tshdQuantizeU8(saFloat * 255.0)

			if saU8 > 0 && fgA == 0 {
				shadowPixels++
			}

			po := do + ox*4
			if cfg.shadowOnly {
				if saU8 > 0 {
					out.Pix[po+0] = cfg.r
					out.Pix[po+1] = cfg.g
					out.Pix[po+2] = cfg.b
					out.Pix[po+3] = saU8
				}
				continue
			}

			if fgA == 255 {
				out.Pix[po+0] = fgR
				out.Pix[po+1] = fgG
				out.Pix[po+2] = fgB
				out.Pix[po+3] = 255
				continue
			}
			if fgA == 0 {
				if saU8 > 0 {
					out.Pix[po+0] = cfg.r
					out.Pix[po+1] = cfg.g
					out.Pix[po+2] = cfg.b
					out.Pix[po+3] = saU8
				}
				continue
			}
			if saU8 == 0 {
				out.Pix[po+0] = fgR
				out.Pix[po+1] = fgG
				out.Pix[po+2] = fgB
				out.Pix[po+3] = fgA
				continue
			}

			// Straight-alpha Porter-Duff source-over: foreground over shadow.
			fa := float64(fgA) / 255.0
			da := saFloat
			oneMinusFa := 1.0 - fa
			outA := fa + da*oneMinusFa
			if outA <= 0 {
				continue
			}
			outR := (float64(fgR)*fa + shdRf*da*oneMinusFa) / outA
			outG := (float64(fgG)*fa + shdGf*da*oneMinusFa) / outA
			outB := (float64(fgB)*fa + shdBf*da*oneMinusFa) / outA
			out.Pix[po+0] = tshdQuantizeU8(outR)
			out.Pix[po+1] = tshdQuantizeU8(outG)
			out.Pix[po+2] = tshdQuantizeU8(outB)
			out.Pix[po+3] = tshdQuantizeU8(outA * 255.0)
		}
	}

	report := TexShadowReport{
		SrcWidth:     srcW,
		SrcHeight:    srcH,
		OutWidth:     outW,
		OutHeight:    outH,
		OffsetX:      cfg.offsetX,
		OffsetY:      cfg.offsetY,
		Blur:         cfg.blur,
		Spread:       cfg.spread,
		Color:        cfg.colorHex,
		Opacity:      cfg.opacity,
		Expand:       cfg.expand,
		ShadowOnly:   cfg.shadowOnly,
		ShadowPixels: shadowPixels,
	}
	return out, report, nil
}

// TexShadowFile reads an image from inPath, applies TexShadow, and writes the
// resulting PNG to outPath.
func TexShadowFile(inPath, outPath string, opts TexShadowOptions) (TexShadowReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexShadowReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexShadowReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tshdResolveOptions(opts); err != nil {
		return TexShadowReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexShadowReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexShadowReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexShadowReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexShadow(src, opts)
	if err != nil {
		return TexShadowReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexShadowReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexShadowReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tshdResolveOptions(opts TexShadowOptions) (tshdResolved, error) {
	if math.IsNaN(opts.Blur) || math.IsInf(opts.Blur, 0) || opts.Blur < 0 {
		return tshdResolved{}, fmt.Errorf("media: blur must be >= 0, got %v", opts.Blur)
	}
	if opts.Spread < 0 {
		return tshdResolved{}, fmt.Errorf("media: spread must be >= 0, got %d", opts.Spread)
	}
	if math.IsNaN(opts.Opacity) || math.IsInf(opts.Opacity, 0) || opts.Opacity < 0 || opts.Opacity > 1 {
		return tshdResolved{}, fmt.Errorf("media: opacity must be between 0 and 1, got %v", opts.Opacity)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = "#000000"
	}
	r, g, b, normHex, err := tshdParseHexRGB(colorStr)
	if err != nil {
		return tshdResolved{}, err
	}

	return tshdResolved{
		offsetX:    opts.OffsetX,
		offsetY:    opts.OffsetY,
		blur:       opts.Blur,
		spread:     opts.Spread,
		colorHex:   normHex,
		r:          r,
		g:          g,
		b:          b,
		opacity:    opts.Opacity,
		expand:     opts.Expand,
		shadowOnly: opts.ShadowOnly,
	}, nil
}

func tshdParseHexRGB(s string) (uint8, uint8, uint8, string, error) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, "", fmt.Errorf("media: color must be #RRGGBB, got %q", s)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return 0, 0, 0, "", fmt.Errorf("media: invalid hex color %q", s)
	}
	r, g, b := uint8(rv), uint8(gv), uint8(bv)
	return r, g, b, fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
}

func tshdDilateCircular(src []float64, w, h, radius int) []float64 {
	r2 := radius * radius
	offsets := make([]tshdOffset, 0, (2*radius+1)*(2*radius+1))
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= r2 {
				offsets = append(offsets, tshdOffset{dx: dx, dy: dy})
			}
		}
	}

	dst := make([]float64, w*h)
	for y := range h {
		rowOff := y * w
		for x := range w {
			best := 0.0
			for _, off := range offsets {
				nx := x + off.dx
				ny := y + off.dy
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				if v := src[ny*w+nx]; v > best {
					best = v
					if best >= 1.0 {
						break
					}
				}
			}
			dst[rowOff+x] = best
		}
	}
	return dst
}

func tshdGaussianBlur(src []float64, w, h int, sigma float64, radius int) []float64 {
	if radius <= 0 || sigma <= 0 {
		out := make([]float64, len(src))
		copy(out, src)
		return out
	}

	kLen := 2*radius + 1
	kernel := make([]float64, kLen)
	twoSigma2 := 2.0 * sigma * sigma
	sum := 0.0
	for i := range kLen {
		d := float64(i - radius)
		v := math.Exp(-(d * d) / twoSigma2)
		kernel[i] = v
		sum += v
	}
	for i := range kLen {
		kernel[i] /= sum
	}

	// Horizontal pass.
	tmp := make([]float64, w*h)
	for y := range h {
		rowOff := y * w
		for x := range w {
			acc := 0.0
			for k := range kLen {
				nx := x + k - radius
				if nx >= 0 && nx < w {
					acc += src[rowOff+nx] * kernel[k]
				}
			}
			tmp[rowOff+x] = acc
		}
	}

	// Vertical pass.
	dst := make([]float64, w*h)
	for y := range h {
		rowOff := y * w
		for x := range w {
			acc := 0.0
			for k := range kLen {
				ny := y + k - radius
				if ny >= 0 && ny < h {
					acc += tmp[ny*w+x] * kernel[k]
				}
			}
			if acc < 0 {
				acc = 0
			} else if acc > 1 {
				acc = 1
			}
			dst[rowOff+x] = acc
		}
	}
	return dst
}

func tshdQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
