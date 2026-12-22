package mediatexsandstone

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported modes for TexPremul and TexPremulFile.
const (
	TexPremulModePremultiply   = "premultiply"
	TexPremulModeUnpremultiply = "unpremultiply"
	TexPremulModeBleed         = "bleed"
	TexPremulModeFlatten       = "flatten"
)

const (
	tprmDefaultBleed   = 8
	tprmDefaultBgColor = "#000000"
)

// TexPremulOptions configures alpha premultiplication, unpremultiplication,
// anti-halo color bleed, and matte flattening.
type TexPremulOptions struct {
	Mode    string
	Linear  bool
	Bleed   int
	BgColor string
}

// DefaultTexPremulOptions returns texture premultiplication options with standard defaults.
func DefaultTexPremulOptions() TexPremulOptions {
	return TexPremulOptions{
		Mode:    TexPremulModePremultiply,
		Linear:  false,
		Bleed:   0,
		BgColor: tprmDefaultBgColor,
	}
}

// TexPremulReport summarizes a completed alpha conversion, color-bleed, or flatten pass.
type TexPremulReport struct {
	Input                 string `json:"input,omitempty"`
	Output                string `json:"output,omitempty"`
	Width                 int    `json:"width"`
	Height                int    `json:"height"`
	Mode                  string `json:"mode"`
	Linear                bool   `json:"linear"`
	Bleed                 int    `json:"bleed"`
	TransparentPixels     int    `json:"transparentPixels"`
	SemiTransparentPixels int    `json:"semiTransparentPixels"`
	OpaquePixels          int    `json:"opaquePixels"`
	BledPixels            int    `json:"bledPixels"`
}

type tprmResolved struct {
	mode   string
	linear bool
	bleed  int
	bgR    uint8
	bgG    uint8
	bgB    uint8
}

type tprmPixelUpdate struct {
	idx int
	r   uint8
	g   uint8
	b   uint8
}

// ParseTexPremulMode validates and normalizes a texpremul mode name.
func ParseTexPremulMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexPremulModePremultiply, nil
	}
	switch m {
	case TexPremulModePremultiply, TexPremulModeUnpremultiply, TexPremulModeBleed, TexPremulModeFlatten:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q, %q, %q, or %q, got %q",
			TexPremulModePremultiply, TexPremulModeUnpremultiply, TexPremulModeBleed, TexPremulModeFlatten, raw)
	}
}

// TexPremul converts img between straight and premultiplied alpha, bleeds
// foreground RGB into transparent pixels to prevent dark halos, or flattens
// transparency onto a solid matte color.
//
// The returned *image.NRGBA stores exact output RGBA bytes so png.Encode writes
// premultiplied RGB values verbatim when Mode is "premultiply".
func TexPremul(img image.Image, opts TexPremulOptions) (*image.NRGBA, TexPremulReport, error) {
	if img == nil {
		return nil, TexPremulReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tprmResolveOptions(opts)
	if err != nil {
		return nil, TexPremulReport{}, err
	}

	var in *image.NRGBA
	if cfg.mode == TexPremulModeUnpremultiply {
		in = tprmReadRawNRGBA(img)
	} else {
		in = mediatexpack.InternalToNRGBA(img)
	}

	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexPremulReport{}, fmt.Errorf("media: input image is empty")
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	bgRf := float64(cfg.bgR) / 255.0
	bgGf := float64(cfg.bgG) / 255.0
	bgBf := float64(cfg.bgB) / 255.0
	if cfg.linear {
		bgRf = tprmSRGBToLinear(bgRf)
		bgGf = tprmSRGBToLinear(bgGf)
		bgBf = tprmSRGBToLinear(bgBf)
	}

	switch cfg.mode {
	case TexPremulModePremultiply:
		for y := range h {
			so := y * in.Stride
			do := y * out.Stride
			for x := range w {
				si := so + x*4
				di := do + x*4
				r, g, b, a := in.Pix[si+0], in.Pix[si+1], in.Pix[si+2], in.Pix[si+3]
				switch a {
				case 0:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = 0, 0, 0, 0
				case 255:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = r, g, b, 255
				default:
					af := float64(a) / 255.0
					rf := float64(r) / 255.0
					gf := float64(g) / 255.0
					bf := float64(b) / 255.0
					if cfg.linear {
						rf = tprmLinearToSRGB(tprmSRGBToLinear(rf) * af)
						gf = tprmLinearToSRGB(tprmSRGBToLinear(gf) * af)
						bf = tprmLinearToSRGB(tprmSRGBToLinear(bf) * af)
					} else {
						rf *= af
						gf *= af
						bf *= af
					}
					out.Pix[di+0] = tprmQuantizeU8(rf)
					out.Pix[di+1] = tprmQuantizeU8(gf)
					out.Pix[di+2] = tprmQuantizeU8(bf)
					out.Pix[di+3] = a
				}
			}
		}

	case TexPremulModeUnpremultiply:
		for y := range h {
			so := y * in.Stride
			do := y * out.Stride
			for x := range w {
				si := so + x*4
				di := do + x*4
				r, g, b, a := in.Pix[si+0], in.Pix[si+1], in.Pix[si+2], in.Pix[si+3]
				switch a {
				case 0:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = 0, 0, 0, 0
				case 255:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = r, g, b, 255
				default:
					af := float64(a) / 255.0
					rf := float64(r) / 255.0
					gf := float64(g) / 255.0
					bf := float64(b) / 255.0
					if cfg.linear {
						rf = tprmLinearToSRGB(tprmClamp01(tprmSRGBToLinear(rf) / af))
						gf = tprmLinearToSRGB(tprmClamp01(tprmSRGBToLinear(gf) / af))
						bf = tprmLinearToSRGB(tprmClamp01(tprmSRGBToLinear(bf) / af))
					} else {
						rf = tprmClamp01(rf / af)
						gf = tprmClamp01(gf / af)
						bf = tprmClamp01(bf / af)
					}
					out.Pix[di+0] = tprmQuantizeU8(rf)
					out.Pix[di+1] = tprmQuantizeU8(gf)
					out.Pix[di+2] = tprmQuantizeU8(bf)
					out.Pix[di+3] = a
				}
			}
		}

	case TexPremulModeBleed:
		for y := range h {
			so := y * in.Stride
			do := y * out.Stride
			copy(out.Pix[do:do+w*4], in.Pix[so:so+w*4])
		}

	case TexPremulModeFlatten:
		for y := range h {
			so := y * in.Stride
			do := y * out.Stride
			for x := range w {
				si := so + x*4
				di := do + x*4
				r, g, b, a := in.Pix[si+0], in.Pix[si+1], in.Pix[si+2], in.Pix[si+3]
				switch a {
				case 0:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = cfg.bgR, cfg.bgG, cfg.bgB, 255
				case 255:
					out.Pix[di+0], out.Pix[di+1], out.Pix[di+2], out.Pix[di+3] = r, g, b, 255
				default:
					af := float64(a) / 255.0
					invA := 1.0 - af
					rf := float64(r) / 255.0
					gf := float64(g) / 255.0
					bf := float64(b) / 255.0
					if cfg.linear {
						rf = tprmLinearToSRGB(tprmSRGBToLinear(rf)*af + bgRf*invA)
						gf = tprmLinearToSRGB(tprmSRGBToLinear(gf)*af + bgGf*invA)
						bf = tprmLinearToSRGB(tprmSRGBToLinear(bf)*af + bgBf*invA)
					} else {
						rf = rf*af + bgRf*invA
						gf = gf*af + bgGf*invA
						bf = bf*af + bgBf*invA
					}
					out.Pix[di+0] = tprmQuantizeU8(rf)
					out.Pix[di+1] = tprmQuantizeU8(gf)
					out.Pix[di+2] = tprmQuantizeU8(bf)
					out.Pix[di+3] = 255
				}
			}
		}
	}

	bled := 0
	if (cfg.mode == TexPremulModeBleed || cfg.mode == TexPremulModeUnpremultiply) && cfg.bleed > 0 {
		bled = tprmBleedRGB(out, w, h, cfg.bleed)
	}

	transparent, semiTransparent, opaque := 0, 0, 0
	for y := range h {
		do := y * out.Stride
		for x := range w {
			switch out.Pix[do+x*4+3] {
			case 0:
				transparent++
			case 255:
				opaque++
			default:
				semiTransparent++
			}
		}
	}

	report := TexPremulReport{
		Width:                 w,
		Height:                h,
		Mode:                  cfg.mode,
		Linear:                cfg.linear,
		Bleed:                 cfg.bleed,
		TransparentPixels:     transparent,
		SemiTransparentPixels: semiTransparent,
		OpaquePixels:          opaque,
		BledPixels:            bled,
	}
	return out, report, nil
}

// TexPremulFile reads an input image from inPath, applies TexPremul with opts,
// and writes the deterministic 8-bit NRGBA PNG result to outPath.
func TexPremulFile(inPath, outPath string, opts TexPremulOptions) (TexPremulReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPremulReport{}, fmt.Errorf("media: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPremulReport{}, fmt.Errorf("media: output path is required")
	}
	if _, err := tprmResolveOptions(opts); err != nil {
		return TexPremulReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPremulReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPremulReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexPremul(src, opts)
	if err != nil {
		return TexPremulReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPremulReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPremulReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// TexPremulBleedReason says why a color bleed means nothing in mode, premultiply or flatten, or returns "" when mode bleeds.
func TexPremulBleedReason(mode string) string {
	switch mode {
	case TexPremulModePremultiply:
		return "premultiplied alpha writes every transparent pixel as 0,0,0,0"
	case TexPremulModeFlatten:
		return "flattening onto the matte leaves no transparent pixel"
	}
	return ""
}

func tprmResolveOptions(opts TexPremulOptions) (tprmResolved, error) {
	mode, err := ParseTexPremulMode(opts.Mode)
	if err != nil {
		return tprmResolved{}, err
	}
	if opts.Bleed < 0 {
		return tprmResolved{}, fmt.Errorf("media: bleed must be >= 0, got %d", opts.Bleed)
	}
	if opts.Bleed > 0 && (mode == TexPremulModePremultiply || mode == TexPremulModeFlatten) {
		return tprmResolved{}, fmt.Errorf("media: bleed applies to the bleed and unpremultiply modes only, not %s: %s", mode, TexPremulBleedReason(mode))
	}
	bleed := opts.Bleed
	if mode == TexPremulModeBleed && bleed == 0 {
		bleed = tprmDefaultBleed
	}
	bgStr := strings.TrimSpace(opts.BgColor)
	if bgStr == "" {
		bgStr = tprmDefaultBgColor
	}
	bgR, bgG, bgB, err := tprmParseHexColor(bgStr)
	if err != nil {
		return tprmResolved{}, err
	}
	return tprmResolved{
		mode:   mode,
		linear: opts.Linear,
		bleed:  bleed,
		bgR:    bgR,
		bgG:    bgG,
		bgB:    bgB,
	}, nil
}

func tprmParseHexColor(raw string) (uint8, uint8, uint8, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, fmt.Errorf("media: bg-color must be #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("media: invalid bg-color %q: %w", raw, err)
	}
	return uint8((v >> 16) & 0xff), uint8((v >> 8) & 0xff), uint8(v & 0xff), nil
}

// tprmReadRawNRGBA extracts raw 8-bit RGBA bytes without unpremultiplying
// *image.RGBA or *image.NRGBA inputs, so unpremultiply operates directly on
// stored premultiplied pixel values.
func tprmReadRawNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch im := src.(type) {
	case *image.NRGBA:
		for y := range h {
			so := im.PixOffset(b.Min.X, b.Min.Y+y)
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+w*4], im.Pix[so:so+w*4])
		}
		return dst
	case *image.RGBA:
		for y := range h {
			so := im.PixOffset(b.Min.X, b.Min.Y+y)
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+w*4], im.Pix[so:so+w*4])
		}
		return dst
	case *image.RGBA64:
		for y := range h {
			for x := range w {
				so := im.PixOffset(b.Min.X+x, b.Min.Y+y)
				do := y*dst.Stride + x*4
				dst.Pix[do+0] = mediatexpack.U16ToU8(uint16(im.Pix[so+0])<<8 | uint16(im.Pix[so+1]))
				dst.Pix[do+1] = mediatexpack.U16ToU8(uint16(im.Pix[so+2])<<8 | uint16(im.Pix[so+3]))
				dst.Pix[do+2] = mediatexpack.U16ToU8(uint16(im.Pix[so+4])<<8 | uint16(im.Pix[so+5]))
				dst.Pix[do+3] = mediatexpack.U16ToU8(uint16(im.Pix[so+6])<<8 | uint16(im.Pix[so+7]))
			}
		}
		return dst
	default:
		return mediatexpack.InternalToNRGBA(src)
	}
}

var tprmDirs8 = [8][2]int{
	{-1, -1}, {0, -1}, {1, -1},
	{-1, 0}, {1, 0},
	{-1, 1}, {0, 1}, {1, 1},
}

// tprmBleedRGB dilates RGB from pixels with alpha > 0 outward into alpha == 0
// pixels for up to iterations passes, preserving alpha == 0 on all bled pixels.
func tprmBleedRGB(out *image.NRGBA, w, h, iterations int) int {
	total := w * h
	valid := make([]bool, total)
	validCount := 0
	for y := range h {
		do := y * out.Stride
		row := y * w
		for x := range w {
			if out.Pix[do+x*4+3] > 0 {
				valid[row+x] = true
				validCount++
			}
		}
	}
	if validCount == 0 || validCount == total {
		return 0
	}

	inFrontier := make([]bool, total)
	frontier := make([]int, 0, w+h)
	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			if valid[idx] {
				continue
			}
			for _, d := range tprmDirs8 {
				nx, ny := x+d[0], y+d[1]
				if nx >= 0 && nx < w && ny >= 0 && ny < h && valid[ny*w+nx] {
					inFrontier[idx] = true
					frontier = append(frontier, idx)
					break
				}
			}
		}
	}

	bled := 0
	updates := make([]tprmPixelUpdate, 0, len(frontier))
	nextFrontier := make([]int, 0, len(frontier))

	for pass := 0; pass < iterations && len(frontier) > 0; pass++ {
		updates = updates[:0]
		for _, idx := range frontier {
			x := idx % w
			y := idx / w
			var sumR, sumG, sumB, count int
			for _, d := range tprmDirs8 {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				if !valid[ny*w+nx] {
					continue
				}
				off := ny*out.Stride + nx*4
				sumR += int(out.Pix[off+0])
				sumG += int(out.Pix[off+1])
				sumB += int(out.Pix[off+2])
				count++
			}
			if count == 0 {
				continue
			}
			updates = append(updates, tprmPixelUpdate{
				idx: idx,
				r:   uint8((sumR + count/2) / count),
				g:   uint8((sumG + count/2) / count),
				b:   uint8((sumB + count/2) / count),
			})
		}

		nextFrontier = nextFrontier[:0]
		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			off := y*out.Stride + x*4
			out.Pix[off+0] = u.r
			out.Pix[off+1] = u.g
			out.Pix[off+2] = u.b
			// Preserve alpha == 0 on bled pixels.
			valid[u.idx] = true
			bled++
		}
		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			for _, d := range tprmDirs8 {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				nIdx := ny*w + nx
				if !valid[nIdx] && !inFrontier[nIdx] {
					inFrontier[nIdx] = true
					nextFrontier = append(nextFrontier, nIdx)
				}
			}
		}
		frontier, nextFrontier = nextFrontier, frontier
	}

	return bled
}

func tprmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tprmLinearToSRGB(c float64) float64 {
	c = tprmClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tprmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tprmQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
