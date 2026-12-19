package mediatexmagic

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported presets for InvertTex and InvertTexFile.
const (
	TexInvertPresetCustom       = "custom"
	TexInvertPresetNormalY      = "normal-y"
	TexInvertPresetRoughToGloss = "rough-to-gloss"
	TexInvertPresetGlossToRough = "gloss-to-rough"
	TexInvertPresetAlpha        = "alpha"
	TexInvertPresetRGB          = "rgb"
	TexInvertPresetRGBA         = "rgba"
)

// TexInvertOptions configures InvertTex and InvertTexFile.
// A zero-value TexInvertOptions{} defaults to Preset="custom" with
// Channels="rgb" (when Swizzle is empty), Linear=false, and
// RenormalizeNormal=false.
type TexInvertOptions struct {
	Preset            string
	Channels          string
	Swizzle           string
	Linear            bool
	RenormalizeNormal bool
}

// DefaultTexInvertOptions returns channel inversion options with defaults explicitly set.
func DefaultTexInvertOptions() TexInvertOptions {
	return TexInvertOptions{
		Preset: TexInvertPresetCustom,
	}
}

// TexInvertChannelStats holds mean normalized [0..1] RGBA channel values.
type TexInvertChannelStats struct {
	R float64 `json:"r"`
	G float64 `json:"g"`
	B float64 `json:"b"`
	A float64 `json:"a"`
}

// TexInvertReport summarizes a completed texture channel inversion and swizzle pass.
type TexInvertReport struct {
	Input             string                `json:"input,omitempty"`
	Output            string                `json:"output,omitempty"`
	Width             int                   `json:"width"`
	Height            int                   `json:"height"`
	Preset            string                `json:"preset"`
	InvertedChannels  string                `json:"invertedChannels"`
	Swizzle           string                `json:"swizzle,omitempty"`
	Linear            bool                  `json:"linear"`
	RenormalizeNormal bool                  `json:"renormalizeNormal"`
	MeanBefore        TexInvertChannelStats `json:"meanBefore"`
	MeanAfter         TexInvertChannelStats `json:"meanAfter"`
}

type tinvSwizzleOp struct {
	kind   uint8 // 0=src, 1=const0, 2=const255
	srcIdx uint8 // 0..3
	invert bool
}

type tinvResolved struct {
	preset            string
	invertedChannels  string
	swizzle           string
	ops               [4]tinvSwizzleOp
	linear            bool
	renormalizeNormal bool
}

var tinvLinearInvertLUT = tinvBuildLinearInvertLUT()

func tinvBuildLinearInvertLUT() [256]uint8 {
	var lut [256]uint8
	for i := range 256 {
		lin := tinvSRGBToLinear(float64(i) / 255.0)
		lut[i] = mediatexpack.QuantizeU8(tinvLinearToSRGB(1.0 - lin))
	}
	return lut
}

// InvertTex applies channel-selective inversion, optional 4-channel swizzling,
// optional sRGB linear-space inversion, and optional tangent-space normal
// renormalization to src.
func InvertTex(src image.Image, opts TexInvertOptions) (*image.NRGBA, TexInvertReport, error) {
	if src == nil {
		return nil, TexInvertReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexInvertReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tinvResolveOptions(opts)
	if err != nil {
		return nil, TexInvertReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumBefore [4]uint64
	var sumAfter [4]uint64

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			sr := in.Pix[sOff+0]
			sg := in.Pix[sOff+1]
			sb := in.Pix[sOff+2]
			sa := in.Pix[sOff+3]

			sumBefore[0] += uint64(sr)
			sumBefore[1] += uint64(sg)
			sumBefore[2] += uint64(sb)
			sumBefore[3] += uint64(sa)

			srcCh := [4]uint8{sr, sg, sb, sa}
			var dstCh [4]uint8
			for c := range 4 {
				op := cfg.ops[c]
				switch op.kind {
				case 1:
					dstCh[c] = 0
				case 2:
					dstCh[c] = 255
				default:
					v := srcCh[op.srcIdx]
					if op.invert {
						if cfg.linear && op.srcIdx != 3 {
							v = tinvLinearInvertLUT[v]
						} else {
							v = 255 - v
						}
					}
					dstCh[c] = v
				}
			}

			if cfg.renormalizeNormal {
				dstCh[0], dstCh[1], dstCh[2] = tinvRenormalizeNormal(dstCh[0], dstCh[1], dstCh[2])
			}

			out.Pix[dOff+0] = dstCh[0]
			out.Pix[dOff+1] = dstCh[1]
			out.Pix[dOff+2] = dstCh[2]
			out.Pix[dOff+3] = dstCh[3]

			sumAfter[0] += uint64(dstCh[0])
			sumAfter[1] += uint64(dstCh[1])
			sumAfter[2] += uint64(dstCh[2])
			sumAfter[3] += uint64(dstCh[3])
		}
	}

	denom := float64(w*h) * 255.0
	report := TexInvertReport{
		Width:             w,
		Height:            h,
		Preset:            cfg.preset,
		InvertedChannels:  cfg.invertedChannels,
		Swizzle:           cfg.swizzle,
		Linear:            cfg.linear,
		RenormalizeNormal: cfg.renormalizeNormal,
		MeanBefore: TexInvertChannelStats{
			R: tinvRound6(float64(sumBefore[0]) / denom),
			G: tinvRound6(float64(sumBefore[1]) / denom),
			B: tinvRound6(float64(sumBefore[2]) / denom),
			A: tinvRound6(float64(sumBefore[3]) / denom),
		},
		MeanAfter: TexInvertChannelStats{
			R: tinvRound6(float64(sumAfter[0]) / denom),
			G: tinvRound6(float64(sumAfter[1]) / denom),
			B: tinvRound6(float64(sumAfter[2]) / denom),
			A: tinvRound6(float64(sumAfter[3]) / denom),
		},
	}
	return out, report, nil
}

// InvertTexFile reads an input image from inPath, applies InvertTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func InvertTexFile(inPath, outPath string, opts TexInvertOptions) (TexInvertReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexInvertReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexInvertReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tinvResolveOptions(opts); err != nil {
		return TexInvertReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexInvertReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexInvertReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexInvertReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := InvertTex(src, opts)
	if err != nil {
		return TexInvertReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexInvertReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexInvertReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// ParseTexInvertPreset validates and normalizes a -preset value.
func ParseTexInvertPreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return TexInvertPresetCustom, nil
	}
	switch p {
	case TexInvertPresetCustom,
		TexInvertPresetNormalY,
		TexInvertPresetRoughToGloss,
		TexInvertPresetGlossToRough,
		TexInvertPresetAlpha,
		TexInvertPresetRGB,
		TexInvertPresetRGBA:
		return p, nil
	default:
		return "", fmt.Errorf("media: preset must be one of %q, %q, %q, %q, %q, %q, %q, got %q",
			TexInvertPresetCustom, TexInvertPresetNormalY, TexInvertPresetRoughToGloss,
			TexInvertPresetGlossToRough, TexInvertPresetAlpha, TexInvertPresetRGB,
			TexInvertPresetRGBA, raw)
	}
}

// ParseTexInvertChannels validates a -channels string (subset of r, g, b, a)
// and returns it in canonical rgba order.
func ParseTexInvertChannels(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	var seen [4]bool
	for i := range len(s) {
		var idx int
		switch s[i] {
		case 'r':
			idx = 0
		case 'g':
			idx = 1
		case 'b':
			idx = 2
		case 'a':
			idx = 3
		default:
			return "", fmt.Errorf("media: channels must contain only r, g, b, a, got %q", raw)
		}
		if seen[idx] {
			return "", fmt.Errorf("media: duplicate channel %q in %q", s[i:i+1], raw)
		}
		seen[idx] = true
	}
	return tinvFormatChannels(seen), nil
}

// ParseTexInvertSwizzle validates a 4-character -swizzle mapping.
func ParseTexInvertSwizzle(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if _, err := tinvParseSwizzleOps(s); err != nil {
		return "", err
	}
	return s, nil
}

func tinvResolveOptions(opts TexInvertOptions) (tinvResolved, error) {
	preset, err := ParseTexInvertPreset(opts.Preset)
	if err != nil {
		return tinvResolved{}, err
	}

	rawChannels := strings.TrimSpace(opts.Channels)
	if preset != TexInvertPresetCustom && rawChannels != "" {
		return tinvResolved{}, fmt.Errorf("media: cannot combine -channels %q with preset %q (use preset %q)",
			opts.Channels, preset, TexInvertPresetCustom)
	}

	swizzle, err := ParseTexInvertSwizzle(opts.Swizzle)
	if err != nil {
		return tinvResolved{}, err
	}

	var chanMask [4]bool
	switch preset {
	case TexInvertPresetCustom:
		if rawChannels == "" && swizzle == "" {
			chanMask = [4]bool{true, true, true, false}
		} else if rawChannels != "" {
			canon, err := ParseTexInvertChannels(rawChannels)
			if err != nil {
				return tinvResolved{}, err
			}
			chanMask = tinvChannelsMask(canon)
		}
	case TexInvertPresetNormalY:
		chanMask = [4]bool{false, true, false, false}
	case TexInvertPresetRoughToGloss, TexInvertPresetGlossToRough, TexInvertPresetRGB:
		chanMask = [4]bool{true, true, true, false}
	case TexInvertPresetAlpha:
		chanMask = [4]bool{false, false, false, true}
	case TexInvertPresetRGBA:
		chanMask = [4]bool{true, true, true, true}
	}

	var ops [4]tinvSwizzleOp
	if swizzle == "" {
		for i := range 4 {
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: uint8(i), invert: chanMask[i]}
		}
	} else {
		ops, err = tinvParseSwizzleOps(swizzle)
		if err != nil {
			return tinvResolved{}, err
		}
		for i := range 4 {
			if ops[i].kind == 0 {
				ops[i].invert = ops[i].invert != chanMask[ops[i].srcIdx]
			}
		}
	}

	return tinvResolved{
		preset:            preset,
		invertedChannels:  tinvFormatChannels(chanMask),
		swizzle:           swizzle,
		ops:               ops,
		linear:            opts.Linear,
		renormalizeNormal: opts.RenormalizeNormal,
	}, nil
}

func tinvParseSwizzleOps(s string) ([4]tinvSwizzleOp, error) {
	var ops [4]tinvSwizzleOp
	if len(s) != 4 {
		return ops, fmt.Errorf("media: swizzle must be 4 characters from r,g,b,a,R,G,B,A,0,1, got %q", s)
	}
	for i := range 4 {
		switch s[i] {
		case 'r':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 0, invert: false}
		case 'g':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 1, invert: false}
		case 'b':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 2, invert: false}
		case 'a':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 3, invert: false}
		case 'R':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 0, invert: true}
		case 'G':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 1, invert: true}
		case 'B':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 2, invert: true}
		case 'A':
			ops[i] = tinvSwizzleOp{kind: 0, srcIdx: 3, invert: true}
		case '0':
			ops[i] = tinvSwizzleOp{kind: 1}
		case '1':
			ops[i] = tinvSwizzleOp{kind: 2}
		default:
			return ops, fmt.Errorf("media: swizzle character %q must be one of r,g,b,a,R,G,B,A,0,1", s[i:i+1])
		}
	}
	return ops, nil
}

func tinvChannelsMask(canon string) [4]bool {
	var mask [4]bool
	for i := range len(canon) {
		switch canon[i] {
		case 'r':
			mask[0] = true
		case 'g':
			mask[1] = true
		case 'b':
			mask[2] = true
		case 'a':
			mask[3] = true
		}
	}
	return mask
}

func tinvFormatChannels(mask [4]bool) string {
	const names = "rgba"
	var b strings.Builder
	for i := range 4 {
		if mask[i] {
			b.WriteByte(names[i])
		}
	}
	return b.String()
}

func tinvSRGBToLinear(c float64) float64 {
	c = mediatexpack.Clamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tinvLinearToSRGB(c float64) float64 {
	c = mediatexpack.Clamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tinvRenormalizeNormal(r, g, b uint8) (uint8, uint8, uint8) {
	nx := (float64(r)/255.0)*2.0 - 1.0
	ny := (float64(g)/255.0)*2.0 - 1.0
	nz := (float64(b)/255.0)*2.0 - 1.0

	if nz < 0 {
		xy2 := nx*nx + ny*ny
		if xy2 < 1.0 {
			nz = math.Sqrt(1.0 - xy2)
		} else {
			nz = 0
		}
	}

	length := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if length < 1e-6 {
		nx, ny, nz = 0, 0, 1
	} else {
		inv := 1.0 / length
		nx *= inv
		ny *= inv
		nz *= inv
	}

	return mediatexpack.QuantizeU8(nx*0.5 + 0.5), mediatexpack.QuantizeU8(ny*0.5 + 0.5), mediatexpack.QuantizeU8(nz*0.5 + 0.5)
}

func tinvRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
