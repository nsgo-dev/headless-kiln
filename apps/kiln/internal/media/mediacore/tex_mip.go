package mediacore

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// TexMipOptions configures mipmap pyramid generation.
// Use DefaultTexMipOptions when overriding individual fields such as SRGB or Wrap.
type TexMipOptions struct {
	Filter      string  // downsampling filter: "box", "bilinear", or "lanczos" (default "box")
	SRGB        bool    // convert RGB sRGB <-> linear light during filtering (ignored if NormalMap is true)
	NormalMap   bool    // decode [0,255] -> [-1,1], filter linearly, and renormalize to unit length
	AlphaCutout float64 // if > 0, preserve alpha-test coverage fraction at this threshold in (0, 1]
	Wrap        bool    // toroidal border sampling for tileable textures
	MinSize     int     // stop once both width and height are <= MinSize (default 1, >= 1)
	MaxLevels   int     // maximum number of mip levels to generate (0 = full chain)
	Prefix      string  // filename prefix for written levels (default "mip_")
	StripPath   string  // optional PNG path packing all levels side-by-side horizontally
	KTX2Path    string  // optional KTX2 path holding the chain as UASTC, which must then reach 1x1, or in Format (TexMipFile only)
	DDSPath     string  // optional DDS path holding the chain in Format, a BC format (TexMipFile only)
	// Format is a block format of TexBlockFormats for KTX2Path and DDSPath, sRGB when SRGB applies; empty writes KTX2Path as UASTC (TexMipFile only).
	Format string

	// RoughnessFromNormal names a normal map whose variance raises the roughness channel of every level after the first (ApplySpecularAA); the input is then filtered as linear data, ignoring SRGB (TexMipFile only).
	RoughnessFromNormal string
	Roughness           SpecularAAOptions // channel, smoothness and strength for RoughnessFromNormal; Wrap follows Wrap
}

// DefaultTexMipOptions returns standard game-engine mipmap defaults.
func DefaultTexMipOptions() TexMipOptions {
	return TexMipOptions{
		Filter:      "box",
		SRGB:        true,
		NormalMap:   false,
		AlphaCutout: 0,
		Wrap:        true,
		MinSize:     1,
		MaxLevels:   0,
		Prefix:      "mip_",
	}
}

// TexMipLevel describes one generated level in a mipmap pyramid.
type TexMipLevel struct {
	Level         int     `json:"level"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Filename      string  `json:"filename,omitempty"`
	AlphaCoverage float64 `json:"alphaCoverage,omitempty"`
	// RoughnessRaise is the mean and RoughnessRaiseMax the largest roughness increase over the level's texels with RoughnessFromNormal.
	RoughnessRaise    float64 `json:"roughnessRaise,omitempty"`
	RoughnessRaiseMax float64 `json:"roughnessRaiseMax,omitempty"`
	// PSNR compares the level written to KTX2 or DDS, decoded, with the level before compression.
	PSNR *TexChannelPSNR `json:"psnr,omitempty"`
}

// TexMipReport summarizes a generated mipmap chain.
type TexMipReport struct {
	Input     string `json:"input,omitempty"`
	OutDir    string `json:"outDir,omitempty"`
	Strip     string `json:"strip,omitempty"`
	SrcWidth  int    `json:"srcWidth"`
	SrcHeight int    `json:"srcHeight"`
	Filter    string `json:"filter"`
	SRGB      bool   `json:"srgb"`
	NormalMap bool   `json:"normalMap"`
	KTX2      string `json:"ktx2,omitempty"`
	DDS       string `json:"dds,omitempty"`
	// Format is the block format of the KTX2 or DDS output (uastc for the default KTX2), and MinPSNR the lowest channel PSNR of its first level.
	Format  string  `json:"format,omitempty"`
	MinPSNR float64 `json:"minPSNR,omitempty"`
	// RoughnessFromNormal and RoughnessChannel (r, g, b or a) echo the specular anti-aliasing inputs.
	RoughnessFromNormal string        `json:"roughnessFromNormal,omitempty"`
	RoughnessChannel    string        `json:"roughnessChannel,omitempty"`
	LevelCount          int           `json:"levelCount"`
	Levels              []TexMipLevel `json:"levels"`
}

type tmipResolved struct {
	filter      string
	srgb        bool
	normalMap   bool
	alphaCutout float64
	wrap        bool
	minSize     int
	maxLevels   int
	prefix      string
	stripPath   string
}

type tmipFloatBuf struct {
	w, h int
	Pix  []float64 `json:"-" yaml:"-" xml:"-"` // 4 float64s per pixel: R, G, B, A
}

type tmipTap struct {
	idx int
	w   float64
}

// TexMip generates a deterministic CPU mipmap pyramid from img starting at level 0.
func TexMip(img image.Image, opts TexMipOptions) ([]*image.NRGBA, TexMipReport, error) {
	if img == nil {
		return nil, TexMipReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tmipResolveOptions(opts)
	if err != nil {
		return nil, TexMipReport{}, err
	}

	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexMipReport{}, fmt.Errorf("media: input image has empty bounds %dx%d", srcW, srcH)
	}

	lvl0 := TmipCloneNRGBA(img)
	curBuf := TmipDecodeBuffer(lvl0, cfg.srgb, cfg.normalMap)

	var targetCov float64
	if cfg.alphaCutout > 0 {
		targetCov = tmipAlphaCoverageNRGBA(lvl0, cfg.alphaCutout)
	}

	images := []*image.NRGBA{lvl0}
	levels := []TexMipLevel{
		{
			Level:         0,
			Width:         srcW,
			Height:        srcH,
			Filename:      fmt.Sprintf("%s%d.png", cfg.prefix, 0),
			AlphaCoverage: targetCov,
		},
	}

	w, h := srcW, srcH
	for {
		if cfg.maxLevels > 0 && len(images) >= cfg.maxLevels {
			break
		}
		if w <= cfg.minSize && h <= cfg.minSize {
			break
		}
		nw := max(1, w/2)
		nh := max(1, h/2)
		if nw == w && nh == h {
			break
		}

		nextBuf := TmipDownsample(curBuf, nw, nh, cfg.filter, cfg.wrap)
		if cfg.normalMap {
			TmipRenormalizeNormals(nextBuf)
		} else {
			tmipClampUnit(nextBuf)
		}

		encBuf := nextBuf
		if cfg.alphaCutout > 0 {
			encBuf = tmipCloneBuf(nextBuf)
			tmipPreserveAlphaCoverage(encBuf, cfg.alphaCutout, targetCov)
		}

		mipImg := tmipEncodeBuffer(encBuf, cfg.srgb, cfg.normalMap)
		lvlIdx := len(images)
		var cov float64
		if cfg.alphaCutout > 0 {
			cov = tmipAlphaCoverageNRGBA(mipImg, cfg.alphaCutout)
		}

		images = append(images, mipImg)
		levels = append(levels, TexMipLevel{
			Level:         lvlIdx,
			Width:         nw,
			Height:        nh,
			Filename:      fmt.Sprintf("%s%d.png", cfg.prefix, lvlIdx),
			AlphaCoverage: cov,
		})

		curBuf = nextBuf
		w, h = nw, nh
	}

	report := TexMipReport{
		SrcWidth:   srcW,
		SrcHeight:  srcH,
		Filter:     cfg.filter,
		SRGB:       cfg.srgb,
		NormalMap:  cfg.normalMap,
		LevelCount: len(levels),
		Levels:     levels,
	}
	return images, report, nil
}

// tmipWriteCompressed writes the chain to the KTX2 and DDS paths that are set, in format or, for KTX2 alone without one, UASTC, and records each level's PSNR.
func TmipWriteCompressed(mips []*image.NRGBA, report *TexMipReport, ktx2Path, ddsPath, format string) error {
	if ktx2Path == "" && ddsPath == "" {
		if format != "" {
			return fmt.Errorf("media: block format %s needs a KTX2 or DDS output", format)
		}
		return nil
	}
	type output struct {
		path string
		data []byte
	}
	var (
		psnr []TexChannelPSNR
		outs []output
	)
	if format == "" {
		if ddsPath != "" {
			return fmt.Errorf("media: %s: DDS output needs a BC block format", ddsPath)
		}
		enc, err := EncodeBasisKTX2Levels(mips, report.SRGB)
		if err != nil {
			return fmt.Errorf("media: %s: %w (KTX2 needs the full chain: min-size 1 and no max-levels)", ktx2Path, err)
		}
		for i, m := range mips {
			dec, err := ktx2.DecodeRGBA(enc, i)
			if err != nil {
				return fmt.Errorf("media: %s: decode level %d: %w", ktx2Path, i, err)
			}
			psnr = append(psnr, texChannelPSNR(m, dec, "rgba"))
		}
		format = string(ktx2.FormatUASTC)
		outs = append(outs, output{ktx2Path, enc})
	} else {
		levels, err := TexCompressLevels(mips, format, report.SRGB)
		if err != nil {
			return err
		}
		for _, l := range levels {
			psnr = append(psnr, l.PSNR)
		}
		if ddsPath != "" {
			data, err := EncodeBlockDDS(levels, format, report.SRGB)
			if err != nil {
				return fmt.Errorf("media: %s: %w", ddsPath, err)
			}
			outs = append(outs, output{ddsPath, data})
		}
		if ktx2Path != "" {
			data, err := EncodeBlockKTX2(levels, format, report.SRGB)
			if err != nil {
				return fmt.Errorf("media: %s: %w", ktx2Path, err)
			}
			outs = append(outs, output{ktx2Path, data})
		}
	}
	for _, o := range outs {
		if err := mediaexr.WriteFile(o.path, o.data); err != nil {
			return err
		}
	}
	for i := range psnr {
		report.Levels[i].PSNR = &psnr[i]
	}
	report.KTX2, report.DDS, report.Format, report.MinPSNR = ktx2Path, ddsPath, format, psnr[0].Min()
	return nil
}

func TmipDecodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, lfsguard.Explain(path, fmt.Errorf("media: decode %s: %w", path, err))
	}
	return img, nil
}

func tmipResolveOptions(opts TexMipOptions) (tmipResolved, error) {
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))
	if filter == "" {
		filter = "box"
	}
	switch filter {
	case "box", "bilinear", "lanczos":
	default:
		return tmipResolved{}, fmt.Errorf("media: unknown mipmap filter %q (want box, bilinear, or lanczos)", opts.Filter)
	}

	if math.IsNaN(opts.AlphaCutout) || math.IsInf(opts.AlphaCutout, 0) || opts.AlphaCutout < 0 || opts.AlphaCutout > 1 {
		return tmipResolved{}, fmt.Errorf("media: alpha-cutout must be in [0, 1], got %v", opts.AlphaCutout)
	}

	minSize := opts.MinSize
	if minSize == 0 {
		minSize = 1
	}
	if minSize < 1 {
		return tmipResolved{}, fmt.Errorf("media: min-size must be >= 1, got %d", opts.MinSize)
	}
	if opts.MaxLevels < 0 {
		return tmipResolved{}, fmt.Errorf("media: max-levels must be >= 0, got %d", opts.MaxLevels)
	}

	prefix := opts.Prefix
	if prefix == "" {
		prefix = "mip_"
	}
	if strings.ContainsAny(prefix, `/\`) {
		return tmipResolved{}, fmt.Errorf("media: prefix must not contain path separators, got %q", opts.Prefix)
	}

	srgb := opts.SRGB
	if opts.NormalMap {
		srgb = false
	}

	return tmipResolved{
		filter:      filter,
		srgb:        srgb,
		normalMap:   opts.NormalMap,
		alphaCutout: opts.AlphaCutout,
		wrap:        opts.Wrap,
		minSize:     minSize,
		maxLevels:   opts.MaxLevels,
		prefix:      prefix,
		stripPath:   strings.TrimSpace(opts.StripPath),
	}, nil
}

func TmipCloneNRGBA(src image.Image) *image.NRGBA {
	nrgba := mediatexpack.InternalToNRGBA(src)
	b := nrgba.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		so := nrgba.PixOffset(b.Min.X, b.Min.Y+y)
		do := y * dst.Stride
		copy(dst.Pix[do:do+w*4], nrgba.Pix[so:so+w*4])
	}
	return dst
}

func TmipDecodeBuffer(src *image.NRGBA, srgb, normalMap bool) *tmipFloatBuf {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	buf := &tmipFloatBuf{w: w, h: h, Pix: make([]float64, w*h*4)}
	for y := range h {
		row := y * src.Stride
		dstRow := y * w * 4
		for x := range w {
			so := row + x*4
			do := dstRow + x*4
			r := float64(src.Pix[so+0]) / 255.0
			g := float64(src.Pix[so+1]) / 255.0
			b := float64(src.Pix[so+2]) / 255.0
			a := float64(src.Pix[so+3]) / 255.0
			if normalMap {
				buf.Pix[do+0] = r*2.0 - 1.0
				buf.Pix[do+1] = g*2.0 - 1.0
				buf.Pix[do+2] = b*2.0 - 1.0
			} else if srgb {
				buf.Pix[do+0] = tmipSRGBToLinear(r)
				buf.Pix[do+1] = tmipSRGBToLinear(g)
				buf.Pix[do+2] = tmipSRGBToLinear(b)
			} else {
				buf.Pix[do+0] = r
				buf.Pix[do+1] = g
				buf.Pix[do+2] = b
			}
			buf.Pix[do+3] = a
		}
	}
	return buf
}

func tmipEncodeBuffer(buf *tmipFloatBuf, srgb, normalMap bool) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, buf.w, buf.h))
	for y := range buf.h {
		srcRow := y * buf.w * 4
		dstRow := y * dst.Stride
		for x := range buf.w {
			so := srcRow + x*4
			do := dstRow + x*4
			r, g, b, a := buf.Pix[so+0], buf.Pix[so+1], buf.Pix[so+2], buf.Pix[so+3]
			if normalMap {
				r = r*0.5 + 0.5
				g = g*0.5 + 0.5
				b = b*0.5 + 0.5
			} else if srgb {
				r = tmipLinearToSRGB(r)
				g = tmipLinearToSRGB(g)
				b = tmipLinearToSRGB(b)
			}
			dst.Pix[do+0] = TmipClampByte(r)
			dst.Pix[do+1] = TmipClampByte(g)
			dst.Pix[do+2] = TmipClampByte(b)
			dst.Pix[do+3] = TmipClampByte(a)
		}
	}
	return dst
}

func tmipCloneBuf(src *tmipFloatBuf) *tmipFloatBuf {
	cp := make([]float64, len(src.Pix))
	copy(cp, src.Pix)
	return &tmipFloatBuf{w: src.w, h: src.h, Pix: cp}
}

func TmipDownsample(src *tmipFloatBuf, dstW, dstH int, filter string, wrap bool) *tmipFloatBuf {
	// Separable 2-pass filtering: horizontal (src.w -> dstW), then vertical (src.h -> dstH).
	tmp := &tmipFloatBuf{w: dstW, h: src.h, Pix: make([]float64, dstW*src.h*4)}
	hTaps := tmipBuildTaps(src.w, dstW, filter, wrap)
	for y := range src.h {
		srcRow := y * src.w * 4
		dstRow := y * dstW * 4
		for dx := range dstW {
			var r, g, b, a float64
			for _, tap := range hTaps[dx] {
				so := srcRow + tap.idx*4
				w := tap.w
				r += src.Pix[so+0] * w
				g += src.Pix[so+1] * w
				b += src.Pix[so+2] * w
				a += src.Pix[so+3] * w
			}
			do := dstRow + dx*4
			tmp.Pix[do+0] = r
			tmp.Pix[do+1] = g
			tmp.Pix[do+2] = b
			tmp.Pix[do+3] = a
		}
	}

	dst := &tmipFloatBuf{w: dstW, h: dstH, Pix: make([]float64, dstW*dstH*4)}
	vTaps := tmipBuildTaps(src.h, dstH, filter, wrap)
	for dy := range dstH {
		dstRow := dy * dstW * 4
		taps := vTaps[dy]
		for dx := range dstW {
			var r, g, b, a float64
			for _, tap := range taps {
				so := (tap.idx*dstW + dx) * 4
				w := tap.w
				r += tmp.Pix[so+0] * w
				g += tmp.Pix[so+1] * w
				b += tmp.Pix[so+2] * w
				a += tmp.Pix[so+3] * w
			}
			do := dstRow + dx*4
			dst.Pix[do+0] = r
			dst.Pix[do+1] = g
			dst.Pix[do+2] = b
			dst.Pix[do+3] = a
		}
	}
	return dst
}

func tmipBuildTaps(srcN, dstN int, filter string, wrap bool) [][]tmipTap {
	scale := float64(srcN) / float64(dstN)
	all := make([][]tmipTap, dstN)

	for d := range dstN {
		var taps []tmipTap
		var sum float64

		switch filter {
		case "box":
			lo := float64(d) * scale
			hi := float64(d+1) * scale
			start := int(math.Floor(lo))
			end := int(math.Ceil(hi)) - 1
			for s := start; s <= end; s++ {
				overlap := math.Min(float64(s+1), hi) - math.Max(float64(s), lo)
				if overlap <= 0 {
					continue
				}
				taps = append(taps, tmipTap{idx: tmipIndex(s, srcN, wrap), w: overlap})
				sum += overlap
			}
		case "bilinear":
			center := (float64(d)+0.5)*scale - 0.5
			support := math.Max(1.0, scale)
			start := int(math.Floor(center - support))
			end := int(math.Ceil(center + support))
			for s := start; s <= end; s++ {
				t := math.Abs(float64(s)-center) / support
				if t >= 1.0 {
					continue
				}
				w := 1.0 - t
				taps = append(taps, tmipTap{idx: tmipIndex(s, srcN, wrap), w: w})
				sum += w
			}
		case "lanczos":
			const a = 3.0
			center := (float64(d)+0.5)*scale - 0.5
			invScale := 1.0 / math.Max(1.0, scale)
			support := a * math.Max(1.0, scale)
			start := int(math.Floor(center - support))
			end := int(math.Ceil(center + support))
			for s := start; s <= end; s++ {
				t := (float64(s) - center) * invScale
				if math.Abs(t) >= a {
					continue
				}
				w := tmipSinc(t) * tmipSinc(t/a)
				if w == 0 {
					continue
				}
				taps = append(taps, tmipTap{idx: tmipIndex(s, srcN, wrap), w: w})
				sum += w
			}
		}

		if len(taps) == 0 || math.Abs(sum) < 1e-12 {
			idx := tmipIndex(int(math.Floor((float64(d)+0.5)*scale)), srcN, wrap)
			all[d] = []tmipTap{{idx: idx, w: 1.0}}
			continue
		}
		invSum := 1.0 / sum
		for i := range taps {
			taps[i].w *= invSum
		}
		all[d] = taps
	}
	return all
}

func tmipIndex(i, n int, wrap bool) int {
	if wrap {
		m := i % n
		if m < 0 {
			m += n
		}
		return m
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tmipSinc(x float64) float64 {
	if math.Abs(x) < 1e-9 {
		return 1.0
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

func TmipRenormalizeNormals(buf *tmipFloatBuf) {
	n := buf.w * buf.h
	for i := range n {
		o := i * 4
		x, y, z := buf.Pix[o+0], buf.Pix[o+1], buf.Pix[o+2]
		l := math.Sqrt(x*x + y*y + z*z)
		if l > 1e-8 {
			inv := 1.0 / l
			buf.Pix[o+0] = x * inv
			buf.Pix[o+1] = y * inv
			buf.Pix[o+2] = z * inv
		} else {
			buf.Pix[o+0] = 0
			buf.Pix[o+1] = 0
			buf.Pix[o+2] = 1
		}
		buf.Pix[o+3] = tmipClamp01(buf.Pix[o+3])
	}
}

func tmipClampUnit(buf *tmipFloatBuf) {
	for i := range buf.Pix {
		buf.Pix[i] = tmipClamp01(buf.Pix[i])
	}
}

func tmipAlphaCoverageNRGBA(img *image.NRGBA, cutout float64) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	total := w * h
	if total == 0 {
		return 0
	}
	passed := 0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			if float64(img.Pix[row+x*4+3])/255.0 >= cutout {
				passed++
			}
		}
	}
	return float64(passed) / float64(total)
}

func tmipPreserveAlphaCoverage(buf *tmipFloatBuf, cutout, targetCov float64) {
	n := buf.w * buf.h
	if n == 0 {
		return
	}

	// Binary search for a positive alpha multiplier that matches targetCov at threshold cutout.
	lo, hi := 0.0, 16.0
	bestScale := 1.0
	bestDiff := math.Inf(1)

	eval := func(scale float64) float64 {
		passed := 0
		for i := range n {
			a := tmipClamp01(buf.Pix[i*4+3] * scale)
			if a >= cutout {
				passed++
			}
		}
		return float64(passed) / float64(n)
	}

	// Start with scale=1.0 as baseline candidate.
	baseCov := eval(1.0)
	bestDiff = math.Abs(baseCov - targetCov)

	for range 28 {
		mid := 0.5 * (lo + hi)
		cov := eval(mid)
		diff := math.Abs(cov - targetCov)
		if diff < bestDiff || (diff == bestDiff && math.Abs(mid-1.0) < math.Abs(bestScale-1.0)) {
			bestDiff = diff
			bestScale = mid
		}
		if cov < targetCov {
			lo = mid
		} else {
			hi = mid
		}
	}

	for i := range n {
		buf.Pix[i*4+3] = tmipClamp01(buf.Pix[i*4+3] * bestScale)
	}
}

func TmipBuildStrip(levels []*image.NRGBA) *image.NRGBA {
	if len(levels) == 0 {
		return image.NewNRGBA(image.Rectangle{})
	}
	totalW := 0
	maxH := 0
	for _, lvl := range levels {
		b := lvl.Bounds()
		totalW += b.Dx()
		if b.Dy() > maxH {
			maxH = b.Dy()
		}
	}
	strip := image.NewNRGBA(image.Rect(0, 0, totalW, maxH))
	xOff := 0
	for _, lvl := range levels {
		b := lvl.Bounds()
		w, h := b.Dx(), b.Dy()
		for y := range h {
			so := lvl.PixOffset(b.Min.X, b.Min.Y+y)
			do := y*strip.Stride + xOff*4
			copy(strip.Pix[do:do+w*4], lvl.Pix[so:so+w*4])
		}
		xOff += w
	}
	return strip
}

func tmipSRGBToLinear(c float64) float64 {
	c = tmipClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tmipLinearToSRGB(c float64) float64 {
	c = tmipClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tmipClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func TmipClampByte(v float64) uint8 {
	v = math.Round(tmipClamp01(v) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
