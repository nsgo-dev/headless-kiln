package mediatexdelight

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// MipChainOptions configures GenerateMipChain and GenerateMipChainFile.
type MipChainOptions struct {
	// Filter selects the downsampling kernel: "box" (default), "bilinear", or "lanczos".
	Filter string
	// ColorSpace selects how RGB channels are filtered:
	// "srgb" (default) converts sRGB to linear light before downsampling and back to sRGB;
	// "linear" filters channels directly (roughness, metallic, AO, data maps);
	// "normal" unpacks tangent-space XYZ vectors, averages them, and renormalizes to unit length.
	ColorSpace string
	// MinSize is the minimum mip dimension (>= 1, default 1).
	MinSize int
	// MaxLevels caps the number of mip levels (0 generates the full chain down to MinSize).
	MaxLevels int
	// AlphaCutoff in [0, 1]; when > 0, each lower mip searches an alpha scale multiplier
	// so the fraction of pixels with alpha >= AlphaCutoff matches mip 0.
	AlphaCutoff float64
	// StripPath optionally writes a horizontal contact sheet PNG of all mips side-by-side.
	StripPath string
}

// MipLevelInfo describes one generated mip level.
type MipLevelInfo struct {
	Level      int     `json:"level"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	File       string  `json:"file,omitempty"`
	AlphaScale float64 `json:"alphaScale"`
	Coverage   float64 `json:"coverage"`
}

// MipChainReport summarizes a completed mipmap chain generation pass.
type MipChainReport struct {
	Input      string         `json:"input,omitempty"`
	OutDir     string         `json:"outDir,omitempty"`
	StripPath  string         `json:"stripPath,omitempty"`
	Filter     string         `json:"filter"`
	ColorSpace string         `json:"colorSpace"`
	Levels     []MipLevelInfo `json:"levels"`
	TotalBytes int64          `json:"totalBytes"`
}

type mipcResolved struct {
	filter      string
	colorSpace  string
	minSize     int
	maxLevels   int
	alphaCutoff float64
	stripPath   string
}

// GenerateMipChain generates a deterministic CPU mipmap chain from src.
func GenerateMipChain(src image.Image, opts MipChainOptions) ([]*image.NRGBA, MipChainReport, error) {
	if src == nil {
		return nil, MipChainReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := mipcResolveOptions(opts)
	if err != nil {
		return nil, MipChainReport{}, err
	}

	base := mipcToNRGBACopy(src)
	w0, h0 := base.Bounds().Dx(), base.Bounds().Dy()
	if w0 <= 0 || h0 <= 0 {
		return nil, MipChainReport{}, fmt.Errorf("media: input image is empty")
	}

	curBuf := mipcDecodeToWorkBuf(base, cfg.colorSpace)
	curW, curH := w0, h0

	targetCov := mipcMeasureImageCoverage(base, cfg.alphaCutoff)

	mips := []*image.NRGBA{base}
	levels := []MipLevelInfo{
		{
			Level:      0,
			Width:      w0,
			Height:     h0,
			AlphaScale: 1.0,
			Coverage:   mipcRound6(targetCov),
		},
	}

	for level := 1; cfg.maxLevels == 0 || len(mips) < cfg.maxLevels; level++ {
		nw, nh := mipcNextSize(curW, curH, cfg.minSize)
		if nw == curW && nh == curH {
			break
		}

		nextBuf := mipcDownsample(curBuf, curW, curH, nw, nh, cfg.filter)
		if cfg.colorSpace == "normal" {
			mipcNormalizeWorkBuf(nextBuf, nw, nh)
		}

		alphaScale := 1.0
		if cfg.alphaCutoff > 0 {
			alphaScale = mipcFindAlphaScale(nextBuf, nw, nh, targetCov, cfg.alphaCutoff)
		}

		mipImg := mipcEncodeFromWorkBuf(nextBuf, nw, nh, cfg.colorSpace, alphaScale)
		cov := mipcMeasureImageCoverage(mipImg, cfg.alphaCutoff)

		mips = append(mips, mipImg)
		levels = append(levels, MipLevelInfo{
			Level:      level,
			Width:      nw,
			Height:     nh,
			AlphaScale: mipcRound6(alphaScale),
			Coverage:   mipcRound6(cov),
		})

		curBuf = nextBuf
		curW, curH = nw, nh
	}

	report := MipChainReport{
		StripPath:  cfg.stripPath,
		Filter:     cfg.filter,
		ColorSpace: cfg.colorSpace,
		Levels:     levels,
	}
	return mips, report, nil
}

// GenerateMipChainFile reads inPath, generates its mipmap chain, writes mip_00.png,
// mip_01.png, ..., mipchain.json into outDir, and optionally writes opts.StripPath.
func GenerateMipChainFile(inPath, outDir string, opts MipChainOptions) (MipChainReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MipChainReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return MipChainReport{}, fmt.Errorf("media: output directory is empty")
	}
	if _, err := mipcResolveOptions(opts); err != nil {
		return MipChainReport{}, err
	}

	src, err := mipcDecodeImage(inPath)
	if err != nil {
		return MipChainReport{}, err
	}

	mips, report, err := GenerateMipChain(src, opts)
	if err != nil {
		return MipChainReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return MipChainReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	var totalBytes int64
	for i, mip := range mips {
		name := fmt.Sprintf("mip_%02d.png", i)
		outPath := filepath.Join(outDir, name)
		if err := mediaexr.WritePNG(outPath, mip); err != nil {
			return MipChainReport{}, err
		}
		info, err := os.Stat(outPath)
		if err != nil {
			return MipChainReport{}, fmt.Errorf("media: stat %s: %w", outPath, err)
		}
		report.Levels[i].File = name
		totalBytes += info.Size()
	}

	if strings.TrimSpace(opts.StripPath) != "" {
		strip := mipcComposeStrip(mips)
		if err := os.MkdirAll(filepath.Dir(opts.StripPath), 0o755); err != nil {
			return MipChainReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(opts.StripPath), err)
		}
		if err := mediaexr.WritePNG(opts.StripPath, strip); err != nil {
			return MipChainReport{}, err
		}
		info, err := os.Stat(opts.StripPath)
		if err != nil {
			return MipChainReport{}, fmt.Errorf("media: stat %s: %w", opts.StripPath, err)
		}
		totalBytes += info.Size()
	}

	report.Input = inPath
	report.OutDir = outDir
	report.TotalBytes = totalBytes

	manifestPath := filepath.Join(outDir, "mipchain.json")
	if err := mediaexr.WriteFileAtomic(manifestPath, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(report)
	}); err != nil {
		return MipChainReport{}, err
	}

	return report, nil
}

func mipcResolveOptions(opts MipChainOptions) (mipcResolved, error) {
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))
	if filter == "" {
		filter = "box"
	}
	switch filter {
	case "box", "bilinear", "lanczos":
	default:
		return mipcResolved{}, fmt.Errorf("media: unknown mip filter %q (want box, bilinear or lanczos)", opts.Filter)
	}

	cs := strings.ToLower(strings.TrimSpace(opts.ColorSpace))
	if cs == "" {
		cs = "srgb"
	}
	switch cs {
	case "srgb", "linear", "normal":
	default:
		return mipcResolved{}, fmt.Errorf("media: unknown colorspace %q (want srgb, linear or normal)", opts.ColorSpace)
	}

	minSize := opts.MinSize
	if minSize == 0 {
		minSize = 1
	}
	if minSize < 1 {
		return mipcResolved{}, fmt.Errorf("media: min-size must be >= 1, got %d", opts.MinSize)
	}

	if opts.MaxLevels < 0 {
		return mipcResolved{}, fmt.Errorf("media: max-levels must be >= 0, got %d", opts.MaxLevels)
	}

	if math.IsNaN(opts.AlphaCutoff) || math.IsInf(opts.AlphaCutoff, 0) || opts.AlphaCutoff < 0 || opts.AlphaCutoff > 1 {
		return mipcResolved{}, fmt.Errorf("media: alpha-cutoff must be in [0, 1], got %v", opts.AlphaCutoff)
	}

	return mipcResolved{
		filter:      filter,
		colorSpace:  cs,
		minSize:     minSize,
		maxLevels:   opts.MaxLevels,
		alphaCutoff: opts.AlphaCutoff,
		stripPath:   strings.TrimSpace(opts.StripPath),
	}, nil
}

func mipcNextSize(w, h, minSize int) (int, int) {
	nw := w / 2
	if nw < minSize {
		if w < minSize {
			nw = w
		} else {
			nw = minSize
		}
	}
	if nw < 1 {
		nw = 1
	}
	nh := h / 2
	if nh < minSize {
		if h < minSize {
			nh = h
		} else {
			nh = minSize
		}
	}
	if nh < 1 {
		nh = 1
	}
	return nw, nh
}

func mipcDecodeToWorkBuf(img *image.NRGBA, colorSpace string) []float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	buf := make([]float64, w*h*4)
	for y := range h {
		sRow := y * img.Stride
		dRow := y * w * 4
		for x := range w {
			so := sRow + x*4
			do := dRow + x*4
			r := float64(img.Pix[so+0]) / 255.0
			g := float64(img.Pix[so+1]) / 255.0
			b := float64(img.Pix[so+2]) / 255.0
			a := float64(img.Pix[so+3]) / 255.0
			switch colorSpace {
			case "srgb":
				buf[do+0] = mipcSRGBToLinear(r)
				buf[do+1] = mipcSRGBToLinear(g)
				buf[do+2] = mipcSRGBToLinear(b)
			case "normal":
				buf[do+0] = r*2.0 - 1.0
				buf[do+1] = g*2.0 - 1.0
				buf[do+2] = b*2.0 - 1.0
			default:
				buf[do+0] = r
				buf[do+1] = g
				buf[do+2] = b
			}
			buf[do+3] = a
		}
	}
	return buf
}

func mipcNormalizeWorkBuf(buf []float64, w, h int) {
	n := w * h * 4
	for i := 0; i < n; i += 4 {
		x, y, z := buf[i+0], buf[i+1], buf[i+2]
		l := math.Sqrt(x*x + y*y + z*z)
		if l <= 1e-6 {
			buf[i+0], buf[i+1], buf[i+2] = 0, 0, 1
		} else {
			inv := 1.0 / l
			buf[i+0] = x * inv
			buf[i+1] = y * inv
			buf[i+2] = z * inv
		}
	}
}

func mipcEncodeFromWorkBuf(buf []float64, w, h int, colorSpace string, alphaScale float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sRow := y * w * 4
		dRow := y * out.Stride
		for x := range w {
			so := sRow + x*4
			do := dRow + x*4
			c0, c1, c2, a := buf[so+0], buf[so+1], buf[so+2], buf[so+3]
			var r, g, b float64
			switch colorSpace {
			case "srgb":
				r = mipcLinearToSRGB(c0)
				g = mipcLinearToSRGB(c1)
				b = mipcLinearToSRGB(c2)
			case "normal":
				r = c0*0.5 + 0.5
				g = c1*0.5 + 0.5
				b = c2*0.5 + 0.5
			default:
				r, g, b = c0, c1, c2
			}
			out.Pix[do+0] = mipcToU8(r)
			out.Pix[do+1] = mipcToU8(g)
			out.Pix[do+2] = mipcToU8(b)
			out.Pix[do+3] = mipcToU8(a * alphaScale)
		}
	}
	return out
}

type mipcTap struct {
	idx int
	wt  float64
}

func mipcBuildWeights(srcLen, dstLen int, filter string) [][]mipcTap {
	weights := make([][]mipcTap, dstLen)
	scale := float64(srcLen) / float64(dstLen)

	switch filter {
	case "box":
		for i := range dstLen {
			start := float64(i) * scale
			end := float64(i+1) * scale
			first := int(math.Floor(start))
			last := int(math.Ceil(end)) - 1
			if first < 0 {
				first = 0
			}
			if last >= srcLen {
				last = srcLen - 1
			}
			taps := make([]mipcTap, 0, last-first+1)
			var sum float64
			for s := first; s <= last; s++ {
				lo := math.Max(start, float64(s))
				hi := math.Min(end, float64(s+1))
				ov := hi - lo
				if ov > 0 {
					taps = append(taps, mipcTap{idx: s, wt: ov})
					sum += ov
				}
			}
			if sum > 0 {
				inv := 1.0 / sum
				for k := range taps {
					taps[k].wt *= inv
				}
			} else {
				idx := mipcClampInt(int(math.Floor(0.5*(start+end))), srcLen)
				taps = append(taps, mipcTap{idx: idx, wt: 1.0})
			}
			weights[i] = taps
		}

	case "bilinear":
		radius := math.Max(1.0, scale)
		for i := range dstLen {
			center := (float64(i)+0.5)*scale - 0.5
			first := int(math.Ceil(center - radius))
			last := int(math.Floor(center + radius))
			taps := make([]mipcTap, 0, last-first+1)
			var sum float64
			for s := first; s <= last; s++ {
				d := math.Abs(float64(s)-center) / radius
				if d < 1.0 {
					w := 1.0 - d
					taps = append(taps, mipcTap{idx: mipcClampInt(s, srcLen), wt: w})
					sum += w
				}
			}
			if sum > 0 {
				inv := 1.0 / sum
				for k := range taps {
					taps[k].wt *= inv
				}
			} else {
				idx := mipcClampInt(int(math.Round(center)), srcLen)
				taps = append(taps, mipcTap{idx: idx, wt: 1.0})
			}
			weights[i] = taps
		}

	case "lanczos":
		const a = 3.0
		support := math.Max(1.0, scale)
		radius := a * support
		for i := range dstLen {
			center := (float64(i)+0.5)*scale - 0.5
			first := int(math.Ceil(center - radius))
			last := int(math.Floor(center + radius))
			taps := make([]mipcTap, 0, last-first+1)
			var sum float64
			for s := first; s <= last; s++ {
				x := (float64(s) - center) / support
				if math.Abs(x) < a {
					w := mipcSinc(x) * mipcSinc(x/a)
					taps = append(taps, mipcTap{idx: mipcClampInt(s, srcLen), wt: w})
					sum += w
				}
			}
			if math.Abs(sum) > 1e-12 {
				inv := 1.0 / sum
				for k := range taps {
					taps[k].wt *= inv
				}
			} else {
				idx := mipcClampInt(int(math.Round(center)), srcLen)
				taps = append(taps, mipcTap{idx: idx, wt: 1.0})
			}
			weights[i] = taps
		}
	}

	return weights
}

func mipcDownsample(src []float64, srcW, srcH, dstW, dstH int, filter string) []float64 {
	// Horizontal pass: srcW x srcH -> dstW x srcH.
	tmp := make([]float64, dstW*srcH*4)
	if dstW == srcW {
		copy(tmp, src)
	} else {
		xWeights := mipcBuildWeights(srcW, dstW, filter)
		for y := range srcH {
			sRow := y * srcW * 4
			dRow := y * dstW * 4
			for x := range dstW {
				var c0, c1, c2, c3 float64
				for _, tap := range xWeights[x] {
					off := sRow + tap.idx*4
					c0 += src[off+0] * tap.wt
					c1 += src[off+1] * tap.wt
					c2 += src[off+2] * tap.wt
					c3 += src[off+3] * tap.wt
				}
				do := dRow + x*4
				tmp[do+0] = c0
				tmp[do+1] = c1
				tmp[do+2] = c2
				tmp[do+3] = c3
			}
		}
	}

	// Vertical pass: dstW x srcH -> dstW x dstH.
	if dstH == srcH {
		return tmp
	}
	dst := make([]float64, dstW*dstH*4)
	yWeights := mipcBuildWeights(srcH, dstH, filter)
	for y := range dstH {
		dRow := y * dstW * 4
		taps := yWeights[y]
		for x := range dstW {
			var c0, c1, c2, c3 float64
			for _, tap := range taps {
				off := (tap.idx*dstW + x) * 4
				c0 += tmp[off+0] * tap.wt
				c1 += tmp[off+1] * tap.wt
				c2 += tmp[off+2] * tap.wt
				c3 += tmp[off+3] * tap.wt
			}
			do := dRow + x*4
			dst[do+0] = c0
			dst[do+1] = c1
			dst[do+2] = c2
			dst[do+3] = c3
		}
	}
	return dst
}

func mipcMeasureImageCoverage(img *image.NRGBA, cutoff float64) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	total := w * h
	if total == 0 {
		return 0
	}
	var pass int
	for y := range h {
		row := y * img.Stride
		for x := range w {
			a := img.Pix[row+x*4+3]
			if cutoff > 0 {
				if float64(a)/255.0 >= cutoff {
					pass++
				}
			} else if a > 0 {
				pass++
			}
		}
	}
	return float64(pass) / float64(total)
}

func mipcMeasureBufCoverage(buf []float64, nPixels int, scale, cutoff float64) float64 {
	if nPixels == 0 {
		return 0
	}
	var pass int
	for i := range nPixels {
		a := mipcToU8(buf[i*4+3] * scale)
		if float64(a)/255.0 >= cutoff {
			pass++
		}
	}
	return float64(pass) / float64(nPixels)
}

func mipcFindAlphaScale(buf []float64, w, h int, targetCov, cutoff float64) float64 {
	nPixels := w * h
	if nPixels == 0 || targetCov <= 0 {
		return 1.0
	}

	bestScale := 1.0
	bestCov := mipcMeasureBufCoverage(buf, nPixels, 1.0, cutoff)
	bestErr := math.Abs(bestCov - targetCov)
	if bestErr == 0 {
		return 1.0
	}

	lo, hi := 0.0, 16.0
	for range 32 {
		mid := 0.5 * (lo + hi)
		cov := mipcMeasureBufCoverage(buf, nPixels, mid, cutoff)
		err := math.Abs(cov - targetCov)
		if err < bestErr || (err == bestErr && math.Abs(mid-1.0) < math.Abs(bestScale-1.0)) {
			bestErr = err
			bestScale = mid
			bestCov = cov
		}
		if cov < targetCov {
			lo = mid
		} else {
			hi = mid
		}
	}
	return bestScale
}

func mipcComposeStrip(mips []*image.NRGBA) *image.NRGBA {
	if len(mips) == 0 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	var totalW, maxH int
	for _, m := range mips {
		b := m.Bounds()
		totalW += b.Dx()
		if b.Dy() > maxH {
			maxH = b.Dy()
		}
	}
	strip := image.NewNRGBA(image.Rect(0, 0, totalW, maxH))
	xOff := 0
	for _, m := range mips {
		b := m.Bounds()
		mw, mh := b.Dx(), b.Dy()
		for y := range mh {
			srcRow := y * m.Stride
			dstRow := y*strip.Stride + xOff*4
			copy(strip.Pix[dstRow:dstRow+mw*4], m.Pix[srcRow:srcRow+mw*4])
		}
		xOff += mw
	}
	return strip
}

func mipcSRGBToLinear(c float64) float64 {
	c = mipcClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mipcLinearToSRGB(c float64) float64 {
	c = mipcClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func mipcSinc(x float64) float64 {
	if math.Abs(x) < 1e-12 {
		return 1.0
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

func mipcClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func mipcToU8(v float64) uint8 {
	return uint8(math.Round(mipcClamp01(v) * 255.0))
}

func mipcClampInt(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func mipcRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func mipcToNRGBACopy(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if nrgba, ok := src.(*image.NRGBA); ok {
		for y := range h {
			sRow := (b.Min.Y+y-nrgba.Rect.Min.Y)*nrgba.Stride + (b.Min.X-nrgba.Rect.Min.X)*4
			dRow := y * dst.Stride
			copy(dst.Pix[dRow:dRow+w*4], nrgba.Pix[sRow:sRow+w*4])
		}
		return dst
	}
	for y := range h {
		for x := range w {
			dst.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func mipcDecodeImage(path string) (image.Image, error) {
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
