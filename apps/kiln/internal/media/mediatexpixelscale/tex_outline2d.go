package mediatexpixelscale

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported outline modes for TexOutline2D and TexOutline2DFile.
const (
	TexOutline2DModeRound  = "round"
	TexOutline2DModePixel4 = "pixel4"
	TexOutline2DModePixel8 = "pixel8"
	TexOutline2DModeInner  = "inner"
)

const (
	to2dDefaultThickness      = 2.0
	to2dDefaultColor          = "#000000"
	to2dDefaultAlphaThreshold = 128
	to2dDefaultFeather        = 0.5
	to2dMinAlphaThreshold     = 1
	to2dMaxAlphaThreshold     = 255
	to2dMaxFeather            = 8.0
)

// TexOutline2DOptions configures 2D sprite outline generation.
type TexOutline2DOptions struct {
	Mode           string
	Thickness      float64
	Color          string
	AlphaThreshold int
	Feather        float64
	Expand         bool
	OutlineOnly    bool
}

// DefaultTexOutline2DOptions returns 2D sprite outline options with standard defaults.
func DefaultTexOutline2DOptions() TexOutline2DOptions {
	return TexOutline2DOptions{
		Mode:           TexOutline2DModeRound,
		Thickness:      to2dDefaultThickness,
		Color:          to2dDefaultColor,
		AlphaThreshold: to2dDefaultAlphaThreshold,
		Feather:        to2dDefaultFeather,
		Expand:         false,
		OutlineOnly:    false,
	}
}

// TexOutline2DReport summarizes a completed 2D sprite outline pass.
type TexOutline2DReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	SrcWidth      int     `json:"srcWidth"`
	SrcHeight     int     `json:"srcHeight"`
	OutWidth      int     `json:"outWidth"`
	OutHeight     int     `json:"outHeight"`
	Mode          string  `json:"mode"`
	Thickness     float64 `json:"thickness"`
	Color         string  `json:"color"`
	OutlinePixels int     `json:"outlinePixels"`
	Expand        bool    `json:"expand"`
	OutlineOnly   bool    `json:"outlineOnly"`
}

type to2dResolved struct {
	mode           string
	thickness      float64
	color          color.NRGBA
	colorHex       string
	alphaThreshold uint8
	feather        float64
	expand         bool
	outlineOnly    bool
}

// ParseTexOutline2DMode validates and normalizes an outline mode name.
func ParseTexOutline2DMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexOutline2DModeRound, nil
	}
	switch m {
	case TexOutline2DModeRound, TexOutline2DModePixel4, TexOutline2DModePixel8, TexOutline2DModeInner:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q, %q, %q, or %q, got %q",
			TexOutline2DModeRound, TexOutline2DModePixel4, TexOutline2DModePixel8, TexOutline2DModeInner, raw)
	}
}

// ParseTexOutline2DColor parses a #RRGGBB or #RRGGBBAA hex color string and
// returns the decoded NRGBA color along with its normalized lowercase hex form.
func ParseTexOutline2DColor(raw string) (color.NRGBA, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, "", fmt.Errorf("media: color must be #RRGGBB or #RRGGBBAA, got %q", raw)
	}
	hexPart := s[1:]
	if len(hexPart) != 6 && len(hexPart) != 8 {
		return color.NRGBA{}, "", fmt.Errorf("media: color must be #RRGGBB or #RRGGBBAA, got %q", raw)
	}
	v, err := strconv.ParseUint(hexPart, 16, 32)
	if err != nil {
		return color.NRGBA{}, "", fmt.Errorf("media: invalid hex color %q", raw)
	}
	if len(hexPart) == 6 {
		c := color.NRGBA{
			R: uint8((v >> 16) & 0xff),
			G: uint8((v >> 8) & 0xff),
			B: uint8(v & 0xff),
			A: 255,
		}
		return c, fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B), nil
	}
	c := color.NRGBA{
		R: uint8((v >> 24) & 0xff),
		G: uint8((v >> 16) & 0xff),
		B: uint8((v >> 8) & 0xff),
		A: uint8(v & 0xff),
	}
	return c, fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A), nil
}

// TexOutline2D generates a pixel-perfect (4-connected or 8-connected), smooth
// Euclidean round, or inner-rim stroke outline around the opaque silhouette of
// img, returning an 8-bit NRGBA image and summary report.
func TexOutline2D(img image.Image, opts TexOutline2DOptions) (*image.NRGBA, TexOutline2DReport, error) {
	if img == nil {
		return nil, TexOutline2DReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := to2dResolveOptions(opts)
	if err != nil {
		return nil, TexOutline2DReport{}, err
	}

	src := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexOutline2DReport{}, fmt.Errorf("media: input image is empty")
	}

	pad := 0
	if cfg.expand {
		pad = int(math.Ceil(cfg.thickness + cfg.feather))
	}
	outW := srcW + 2*pad
	outH := srcH + 2*pad

	canvas := to2dPlaceCanvas(src, outW, outH, pad)
	mask, fgCount := to2dBuildMask(canvas, cfg.alphaThreshold)

	var out *image.NRGBA
	var outlinePixels int

	switch cfg.mode {
	case TexOutline2DModeRound:
		out, outlinePixels = to2dApplyRound(canvas, mask, fgCount, cfg)
	case TexOutline2DModePixel4:
		out, outlinePixels = to2dApplyPixel(canvas, mask, fgCount, cfg, false)
	case TexOutline2DModePixel8:
		out, outlinePixels = to2dApplyPixel(canvas, mask, fgCount, cfg, true)
	case TexOutline2DModeInner:
		out, outlinePixels = to2dApplyInner(canvas, mask, fgCount, cfg)
	}

	report := TexOutline2DReport{
		SrcWidth:      srcW,
		SrcHeight:     srcH,
		OutWidth:      outW,
		OutHeight:     outH,
		Mode:          cfg.mode,
		Thickness:     cfg.thickness,
		Color:         cfg.colorHex,
		OutlinePixels: outlinePixels,
		Expand:        cfg.expand,
		OutlineOnly:   cfg.outlineOnly,
	}
	return out, report, nil
}

// TexOutline2DFile reads an input image from inPath, applies TexOutline2D, and
// writes the 8-bit RGBA PNG result to outPath.
func TexOutline2DFile(inPath, outPath string, opts TexOutline2DOptions) (TexOutline2DReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexOutline2DReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexOutline2DReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := to2dResolveOptions(opts); err != nil {
		return TexOutline2DReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexOutline2DReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexOutline2DReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexOutline2DReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexOutline2D(src, opts)
	if err != nil {
		return TexOutline2DReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexOutline2DReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexOutline2DReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func to2dResolveOptions(opts TexOutline2DOptions) (to2dResolved, error) {
	mode, err := ParseTexOutline2DMode(opts.Mode)
	if err != nil {
		return to2dResolved{}, err
	}
	if math.IsNaN(opts.Thickness) || math.IsInf(opts.Thickness, 0) || opts.Thickness <= 0 {
		return to2dResolved{}, fmt.Errorf("media: thickness must be > 0, got %v", opts.Thickness)
	}
	if opts.AlphaThreshold < to2dMinAlphaThreshold || opts.AlphaThreshold > to2dMaxAlphaThreshold {
		return to2dResolved{}, fmt.Errorf("media: alpha-threshold must be in [%d, %d], got %d",
			to2dMinAlphaThreshold, to2dMaxAlphaThreshold, opts.AlphaThreshold)
	}
	if math.IsNaN(opts.Feather) || math.IsInf(opts.Feather, 0) || opts.Feather < 0 || opts.Feather > to2dMaxFeather {
		return to2dResolved{}, fmt.Errorf("media: feather must be in [0, %g], got %v", to2dMaxFeather, opts.Feather)
	}
	colorRaw := strings.TrimSpace(opts.Color)
	if colorRaw == "" {
		colorRaw = to2dDefaultColor
	}
	col, colHex, err := ParseTexOutline2DColor(colorRaw)
	if err != nil {
		return to2dResolved{}, err
	}
	return to2dResolved{
		mode:           mode,
		thickness:      opts.Thickness,
		color:          col,
		colorHex:       colHex,
		alphaThreshold: uint8(opts.AlphaThreshold),
		feather:        opts.Feather,
		expand:         opts.Expand,
		outlineOnly:    opts.OutlineOnly,
	}, nil
}

func to2dPlaceCanvas(src *image.NRGBA, outW, outH, pad int) *image.NRGBA {
	if pad == 0 {
		return src
	}
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := range srcH {
		sRow := y * src.Stride
		dRow := (y+pad)*dst.Stride + pad*4
		copy(dst.Pix[dRow:dRow+srcW*4], src.Pix[sRow:sRow+srcW*4])
	}
	return dst
}

func to2dBuildMask(img *image.NRGBA, threshold uint8) ([]bool, int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	mask := make([]bool, w*h)
	count := 0
	for y := range h {
		rowOff := y * img.Stride
		maskRow := y * w
		for x := range w {
			if img.Pix[rowOff+x*4+3] >= threshold {
				mask[maskRow+x] = true
				count++
			}
		}
	}
	return mask, count
}

func to2dApplyRound(canvas *image.NRGBA, mask []bool, fgCount int, cfg to2dResolved) (*image.NRGBA, int) {
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if fgCount == 0 {
		if !cfg.outlineOnly {
			copy(out.Pix, canvas.Pix)
		}
		return out, 0
	}

	distSq := to2dEDT2D(mask, w, h, true)
	outlinePixels := 0
	t := cfg.thickness
	f := cfg.feather
	maxDistSq := (t + f) * (t + f)

	for y := range h {
		cRow := y * canvas.Stride
		dRow := y * out.Stride
		mRow := y * w
		for x := range w {
			idx := mRow + x
			cOff := cRow + x*4
			dOff := dRow + x*4
			if mask[idx] {
				if !cfg.outlineOnly {
					copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
				}
				continue
			}
			ds := distSq[idx]
			var cov float64
			if ds <= maxDistSq {
				dist := math.Sqrt(ds)
				cov = to2dStrokeCoverage(dist, t, f)
			}
			if cov > 0 {
				outlinePixels++
				stroke := to2dScaledStroke(cfg.color, cov)
				if cfg.outlineOnly {
					to2dWritePixel(out, dOff, stroke)
				} else {
					srcPx := to2dReadPixel(canvas, cOff)
					to2dWritePixel(out, dOff, to2dCompositeOver(srcPx, stroke))
				}
			} else if !cfg.outlineOnly {
				copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
			}
		}
	}
	return out, outlinePixels
}

func to2dApplyPixel(canvas *image.NRGBA, mask []bool, fgCount int, cfg to2dResolved, diag bool) (*image.NRGBA, int) {
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if fgCount == 0 {
		if !cfg.outlineOnly {
			copy(out.Pix, canvas.Pix)
		}
		return out, 0
	}

	dist := to2dGridDist(mask, w, h, diag)
	maxDist := int(math.Ceil(cfg.thickness))
	if maxDist < 1 {
		maxDist = 1
	}

	outlinePixels := 0
	for y := range h {
		cRow := y * canvas.Stride
		dRow := y * out.Stride
		mRow := y * w
		for x := range w {
			idx := mRow + x
			cOff := cRow + x*4
			dOff := dRow + x*4
			if mask[idx] {
				if !cfg.outlineOnly {
					copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
				}
				continue
			}
			if dist[idx] <= maxDist {
				outlinePixels++
				if cfg.outlineOnly {
					to2dWritePixel(out, dOff, cfg.color)
				} else {
					srcPx := to2dReadPixel(canvas, cOff)
					to2dWritePixel(out, dOff, to2dCompositeOver(srcPx, cfg.color))
				}
			} else if !cfg.outlineOnly {
				copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
			}
		}
	}
	return out, outlinePixels
}

func to2dApplyInner(canvas *image.NRGBA, mask []bool, fgCount int, cfg to2dResolved) (*image.NRGBA, int) {
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if fgCount == 0 {
		if !cfg.outlineOnly {
			copy(out.Pix, canvas.Pix)
		}
		return out, 0
	}

	// Compute Euclidean distance from every foreground pixel to the nearest
	// background pixel (mask == false), also treating outside-canvas borders
	// as transparent exterior.
	distSq := to2dEDT2D(mask, w, h, false)
	outlinePixels := 0
	t := cfg.thickness
	f := cfg.feather

	for y := range h {
		cRow := y * canvas.Stride
		dRow := y * out.Stride
		mRow := y * w
		borderY := y + 1
		if by := h - y; by < borderY {
			borderY = by
		}
		for x := range w {
			idx := mRow + x
			cOff := cRow + x*4
			dOff := dRow + x*4
			if !mask[idx] {
				if !cfg.outlineOnly {
					copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
				}
				continue
			}

			borderDist := borderY
			if bx := x + 1; bx < borderDist {
				borderDist = bx
			}
			if bx := w - x; bx < borderDist {
				borderDist = bx
			}
			dist := float64(borderDist)
			if ds := distSq[idx]; ds < dist*dist {
				dist = math.Sqrt(ds)
			}

			cov := to2dStrokeCoverage(dist, t, f)
			if cov > 0 {
				outlinePixels++
				stroke := to2dScaledStroke(cfg.color, cov)
				if cfg.outlineOnly {
					to2dWritePixel(out, dOff, stroke)
				} else {
					srcPx := to2dReadPixel(canvas, cOff)
					to2dWritePixel(out, dOff, to2dCompositeOver(stroke, srcPx))
				}
			} else if !cfg.outlineOnly {
				copy(out.Pix[dOff:dOff+4], canvas.Pix[cOff:cOff+4])
			}
		}
	}
	return out, outlinePixels
}

func to2dStrokeCoverage(dist, thickness, feather float64) float64 {
	if feather <= 0 {
		if dist <= thickness {
			return 1.0
		}
		return 0.0
	}
	if dist <= thickness {
		return 1.0
	}
	if dist >= thickness+feather {
		return 0.0
	}
	return mediatexpack.Clamp01((thickness + feather - dist) / feather)
}

func to2dScaledStroke(c color.NRGBA, cov float64) color.NRGBA {
	if cov >= 1.0 {
		return c
	}
	return color.NRGBA{
		R: c.R,
		G: c.G,
		B: c.B,
		A: mediatexpack.QuantizeU8(mediatexpack.Clamp01((float64(c.A) / 255.0) * cov)),
	}
}

func to2dReadPixel(img *image.NRGBA, off int) color.NRGBA {
	return color.NRGBA{
		R: img.Pix[off+0],
		G: img.Pix[off+1],
		B: img.Pix[off+2],
		A: img.Pix[off+3],
	}
}

func to2dWritePixel(img *image.NRGBA, off int, c color.NRGBA) {
	img.Pix[off+0] = c.R
	img.Pix[off+1] = c.G
	img.Pix[off+2] = c.B
	img.Pix[off+3] = c.A
}

// to2dCompositeOver computes Porter-Duff source-over (top over bot) in straight alpha.
func to2dCompositeOver(top, bot color.NRGBA) color.NRGBA {
	if top.A == 255 || bot.A == 0 {
		return top
	}
	if top.A == 0 {
		return bot
	}
	ta := float64(top.A) / 255.0
	ba := float64(bot.A) / 255.0
	invTA := 1.0 - ta
	outA := ta + ba*invTA
	if outA <= 0 {
		return color.NRGBA{}
	}
	invOutA := 1.0 / outA
	r := (float64(top.R)/255.0*ta + float64(bot.R)/255.0*ba*invTA) * invOutA
	g := (float64(top.G)/255.0*ta + float64(bot.G)/255.0*ba*invTA) * invOutA
	b := (float64(top.B)/255.0*ta + float64(bot.B)/255.0*ba*invTA) * invOutA
	return color.NRGBA{
		R: mediatexpack.QuantizeU8(mediatexpack.Clamp01(r)),
		G: mediatexpack.QuantizeU8(mediatexpack.Clamp01(g)),
		B: mediatexpack.QuantizeU8(mediatexpack.Clamp01(b)),
		A: mediatexpack.QuantizeU8(mediatexpack.Clamp01(outA)),
	}
}

// to2dEDT2D computes the exact 2D squared Euclidean distance transform to all
// pixels where mask[idx] == target using Felzenszwalb & Huttenlocher's separable
// lower-envelope parabola algorithm in O(w*h).
func to2dEDT2D(mask []bool, w, h int, target bool) []float64 {
	grid := make([]float64, w*h)
	inf := math.Inf(1)
	for i, m := range mask {
		if m == target {
			grid[i] = 0
		} else {
			grid[i] = inf
		}
	}

	maxDim := w
	if h > maxDim {
		maxDim = h
	}
	fBuf := make([]float64, maxDim)
	dBuf := make([]float64, maxDim)
	vBuf := make([]int, maxDim)
	zBuf := make([]float64, maxDim+1)

	// Pass 1: transform each column.
	for x := range w {
		for y := range h {
			fBuf[y] = grid[y*w+x]
		}
		to2dEDT1D(fBuf, dBuf, vBuf, zBuf, h)
		for y := range h {
			grid[y*w+x] = dBuf[y]
		}
	}

	// Pass 2: transform each row.
	for y := range h {
		rowOff := y * w
		copy(fBuf[:w], grid[rowOff:rowOff+w])
		to2dEDT1D(fBuf, dBuf, vBuf, zBuf, w)
		copy(grid[rowOff:rowOff+w], dBuf[:w])
	}

	return grid
}

// to2dEDT1D computes the 1D squared Euclidean distance transform of f[0:n] into d[0:n].
func to2dEDT1D(f, d []float64, v []int, z []float64, n int) {
	k := 0
	v[0] = 0
	z[0] = math.Inf(-1)
	z[1] = math.Inf(1)

	for q := 1; q < n; q++ {
		fq := f[q]
		if math.IsInf(fq, 1) {
			continue
		}
		qf := float64(q)
		var s float64
		for {
			r := v[k]
			fr := f[r]
			if math.IsInf(fr, 1) {
				k = -1
				break
			}
			rf := float64(r)
			s = ((fq + qf*qf) - (fr + rf*rf)) / (2.0 * (qf - rf))
			if s <= z[k] {
				k--
				if k < 0 {
					break
				}
			} else {
				break
			}
		}
		k++
		v[k] = q
		if k == 0 {
			z[0] = math.Inf(-1)
		} else {
			z[k] = s
		}
		z[k+1] = math.Inf(1)
	}

	k = 0
	for q := range n {
		qf := float64(q)
		for z[k+1] < qf {
			k++
		}
		r := v[k]
		if math.IsInf(f[r], 1) {
			d[q] = math.Inf(1)
		} else {
			dq := qf - float64(r)
			d[q] = dq*dq + f[r]
		}
	}
}

// to2dGridDist computes the exact Manhattan (diag=false) or Chebyshev (diag=true)
// distance transform to foreground pixels (mask == true) in two linear passes.
func to2dGridDist(mask []bool, w, h int, diag bool) []int {
	inf := w + h + 1
	dist := make([]int, w*h)
	for i, m := range mask {
		if m {
			dist[i] = 0
		} else {
			dist[i] = inf
		}
	}

	// Forward pass: top-left to bottom-right.
	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			d := dist[idx]
			if d == 0 {
				continue
			}
			if y > 0 {
				if v := dist[idx-w] + 1; v < d {
					d = v
				}
				if diag {
					if x > 0 {
						if v := dist[idx-w-1] + 1; v < d {
							d = v
						}
					}
					if x+1 < w {
						if v := dist[idx-w+1] + 1; v < d {
							d = v
						}
					}
				}
			}
			if x > 0 {
				if v := dist[idx-1] + 1; v < d {
					d = v
				}
			}
			dist[idx] = d
		}
	}

	// Backward pass: bottom-right to top-left.
	for y := h - 1; y >= 0; y-- {
		row := y * w
		for x := w - 1; x >= 0; x-- {
			idx := row + x
			d := dist[idx]
			if d == 0 {
				continue
			}
			if y+1 < h {
				if v := dist[idx+w] + 1; v < d {
					d = v
				}
				if diag {
					if x > 0 {
						if v := dist[idx+w-1] + 1; v < d {
							d = v
						}
					}
					if x+1 < w {
						if v := dist[idx+w+1] + 1; v < d {
							d = v
						}
					}
				}
			}
			if x+1 < w {
				if v := dist[idx+1] + 1; v < d {
					d = v
				}
			}
			dist[idx] = d
		}
	}

	return dist
}
