package mediatexpack

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// ChannelSelect names which scalar channel to extract from an input image.
type ChannelSelect string

const (
	ChannelLuma ChannelSelect = "luma"
	ChannelR    ChannelSelect = "r"
	ChannelG    ChannelSelect = "g"
	ChannelB    ChannelSelect = "b"
	ChannelA    ChannelSelect = "a"
)

// Channel packing presets for common game engines.
const (
	TexPackPresetORM       = "orm"
	TexPackPresetRMA       = "rma"
	TexPackPresetMRA       = "mra"
	TexPackPresetUnityMask = "unity-mask"
	// TexPackPresetUnityURP is the metallic map of Unity's URP and built-in Lit shaders: metallic in RGB and smoothness in A.
	TexPackPresetUnityURP    = "unity-urp"
	TexPackPresetAlbedoAlpha = "albedo-alpha"
	// TexPackPresetHDRPDetail is the Unity HDRP detail map: desaturated albedo in R, normal Y in G, smoothness in B and normal X in A (https://docs.unity3d.com/Packages/com.unity.render-pipelines.high-definition@17.0/manual/Mask-Map-and-Detail-Map.html), imported with sRGB off; 0.5 in every channel changes nothing.
	TexPackPresetHDRPDetail = "hdrp-detail"
)

// layoutNames maps the names other tools give a channel layout to the one texpack and texunpack use.
var layoutNames = map[string]string{
	"gltf":       TexPackPresetORM,
	"arm":        TexPackPresetORM,
	"mrao":       TexPackPresetMRA,
	"unity-hdrp": TexPackPresetUnityMask,
	"maskmap":    TexPackPresetUnityMask,
}

// LayoutHint returns " (use orm)" for another name of a channel layout, such as gltf, and "" for any other name.
func LayoutHint(name string) string {
	if now, ok := layoutNames[strings.ToLower(strings.TrimSpace(name))]; ok {
		return " (use " + now + ")"
	}
	return ""
}

// ChannelSpec is a parsed channel specification from CLI flags: either a constant
// scalar in [0, 1] or an image path with an optional channel selector and inversion.
type ChannelSpec struct {
	Raw      string        `json:"raw"`
	Path     string        `json:"path,omitempty"`
	Channel  ChannelSelect `json:"channel,omitempty"`
	Invert   bool          `json:"invert,omitempty"`
	Constant *float64      `json:"constant,omitempty"`
}

// ParseChannelSpec parses a channel source string:
//   - Constant float in [0.0, 1.0], e.g. "1.0", "0", "0.5"
//   - Image path with optional ~ prefix (invert) and optional :r|:g|:b|:a|:luma
//     (or .r|.g|.b|.a|.luma after a file extension) channel selector,
//     e.g. "ao.png", "orm.png:g", "~roughness.png", "~orm.png:g".
func ParseChannelSpec(raw string) (ChannelSpec, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ChannelSpec{}, fmt.Errorf("empty channel specification")
	}
	invert := false
	if strings.HasPrefix(s, "~") {
		invert = true
		s = strings.TrimSpace(s[1:])
		if s == "" {
			return ChannelSpec{}, fmt.Errorf("channel specification %q has nothing after '~'", raw)
		}
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return ChannelSpec{}, fmt.Errorf("channel constant %q must be between 0.0 and 1.0", raw)
		}
		if invert {
			v = 1.0 - v
		}
		return ChannelSpec{
			Raw:      raw,
			Invert:   invert,
			Constant: &v,
		}, nil
	}

	path := s
	sel := ChannelLuma
	if idx := strings.LastIndexByte(s, ':'); idx > 0 {
		cand := strings.ToLower(s[idx+1:])
		if cs, ok := parseChannelSelect(cand); ok {
			path = s[:idx]
			sel = cs
		} else if idx > 1 && !strings.ContainsAny(cand, `/\`) {
			return ChannelSpec{}, fmt.Errorf("unknown channel selector %q in %q (want r, g, b, a or luma)", s[idx+1:], raw)
		}
	} else if idx := strings.LastIndexByte(s, '.'); idx > 0 {
		cand := strings.ToLower(s[idx+1:])
		if cs, ok := parseChannelSelect(cand); ok && strings.Contains(filepath.Base(s[:idx]), ".") {
			path = s[:idx]
			sel = cs
		}
	}
	if strings.TrimSpace(path) == "" {
		return ChannelSpec{}, fmt.Errorf("missing file path in channel specification %q", raw)
	}
	return ChannelSpec{
		Raw:     raw,
		Path:    path,
		Channel: sel,
		Invert:  invert,
	}, nil
}

func parseChannelSelect(s string) (ChannelSelect, bool) {
	switch s {
	case "r":
		return ChannelR, true
	case "g":
		return ChannelG, true
	case "b":
		return ChannelB, true
	case "a":
		return ChannelA, true
	case "luma":
		return ChannelLuma, true
	default:
		return "", false
	}
}

// ChannelSource provides the pixel data for one packed RGBA output channel.
type ChannelSource struct {
	Image    image.Image   // nil uses Constant
	Channel  ChannelSelect // r, g, b, a or luma (defaults to luma)
	Invert   bool
	Constant float64 // [0, 1], used when Image == nil
}

// TexPackOptions configures channel packing output dimensions and post-processing.
type TexPackOptions struct {
	Width  int  // 0 uses the largest input width (or 1 when all channels are constants)
	Height int  // 0 uses the largest input height (or 1 when all channels are constants)
	POT    bool // round target dimensions up to the next power of two
	Dilate int  // >0 extends non-transparent island RGB outward by Dilate pixels
}

// NextPowerOfTwo returns the smallest power of two >= n (at least 1).
func NextPowerOfTwo(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

// PackChannels packs four independent channel sources into a non-premultiplied RGBA image.
// Mismatched input dimensions are bilinearly resampled to the target dimensions.
func PackChannels(r, g, b, a ChannelSource, opts TexPackOptions) (*image.NRGBA, error) {
	sources := [4]ChannelSource{r, g, b, a}
	maxW, maxH := 0, 0
	var decoded [4]*image.NRGBA
	for i, src := range sources {
		if src.Image == nil {
			if math.IsNaN(src.Constant) || math.IsInf(src.Constant, 0) || src.Constant < 0 || src.Constant > 1 {
				return nil, fmt.Errorf("channel %d constant %v must be between 0.0 and 1.0", i, src.Constant)
			}
			continue
		}
		nrgba := InternalToNRGBA(src.Image)
		b := nrgba.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			return nil, fmt.Errorf("channel %d input image is empty", i)
		}
		if b.Dx() > maxW {
			maxW = b.Dx()
		}
		if b.Dy() > maxH {
			maxH = b.Dy()
		}
		decoded[i] = nrgba
	}

	tw, th := opts.Width, opts.Height
	if tw <= 0 {
		tw = maxW
	}
	if th <= 0 {
		th = maxH
	}
	if tw <= 0 {
		tw = 1
	}
	if th <= 0 {
		th = 1
	}
	if opts.POT {
		tw = NextPowerOfTwo(tw)
		th = NextPowerOfTwo(th)
	}

	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for ch := range 4 {
		src := sources[ch]
		im := decoded[ch]
		sel := src.Channel
		if sel == "" {
			sel = ChannelLuma
		}
		if im == nil {
			v := Clamp01(src.Constant)
			if src.Invert {
				v = 1.0 - v
			}
			bv := QuantizeU8(v)
			for off := ch; off < len(out.Pix); off += 4 {
				out.Pix[off] = bv
			}
			continue
		}
		sw, sh := im.Bounds().Dx(), im.Bounds().Dy()
		if sw == tw && sh == th {
			for y := range th {
				for x := range tw {
					v := readChannelNRGBA(im, x, y, sel)
					if src.Invert {
						v = 1.0 - v
					}
					out.Pix[y*out.Stride+x*4+ch] = QuantizeU8(v)
				}
			}
			continue
		}
		for y := range th {
			vCoord := (float64(y)+0.5)*float64(sh)/float64(th) - 0.5
			y0 := int(math.Floor(vCoord))
			fy := vCoord - float64(y0)
			y1 := min(sh-1, max(0, y0+1))
			y0 = min(sh-1, max(0, y0))
			for x := range tw {
				uCoord := (float64(x)+0.5)*float64(sw)/float64(tw) - 0.5
				x0 := int(math.Floor(uCoord))
				fx := uCoord - float64(x0)
				x1 := min(sw-1, max(0, x0+1))
				x0 = min(sw-1, max(0, x0))

				c00 := readChannelNRGBA(im, x0, y0, sel)
				c10 := readChannelNRGBA(im, x1, y0, sel)
				c01 := readChannelNRGBA(im, x0, y1, sel)
				c11 := readChannelNRGBA(im, x1, y1, sel)
				top := c00*(1-fx) + c10*fx
				bot := c01*(1-fx) + c11*fx
				v := top*(1-fy) + bot*fy
				if src.Invert {
					v = 1.0 - v
				}
				out.Pix[y*out.Stride+x*4+ch] = QuantizeU8(v)
			}
		}
	}

	if opts.Dilate > 0 {
		out = DilateAlpha(out, opts.Dilate, 0)
	}
	return out, nil
}

// NormalMapOptions configures tangent-space normal-map conversion.
type NormalMapOptions struct {
	FlipY       bool    // invert green channel (DirectX -Y <-> OpenGL +Y)
	Strength    float64 // XY tangent slope multiplier (when StrengthSet is true)
	StrengthSet bool    // distinguishes explicit Strength=0 from unset (default 1.0)
	Renormalize bool    // re-normalize every normal vector to unit length 1.0
	Width       int     // optional target width (0 keeps source width)
	Height      int     // optional target height (0 keeps source height)
	POT         bool    // round target dimensions up to the next power of two
	Dilate      int     // >0 extends non-transparent island RGB outward by Dilate pixels
}

// ConvertNormalMap converts a tangent-space normal map: DirectX/OpenGL Y-flip,
// tangent slope strength scaling, unit-length renormalization, optional resize and dilation.
func ConvertNormalMap(src image.Image, opts NormalMapOptions) (*image.NRGBA, error) {
	if src == nil {
		return nil, fmt.Errorf("normal map source image is nil")
	}
	im := InternalToNRGBA(src)
	sw, sh := im.Bounds().Dx(), im.Bounds().Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("normal map source image is empty")
	}

	strength := 1.0
	if opts.StrengthSet {
		strength = opts.Strength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
		return nil, fmt.Errorf("normal strength must be >= 0, got %v", strength)
	}

	tw, th := opts.Width, opts.Height
	if tw <= 0 {
		tw = sw
	}
	if th <= 0 {
		th = sh
	}
	if opts.POT {
		tw = NextPowerOfTwo(tw)
		th = NextPowerOfTwo(th)
	}
	if tw != sw || th != sh {
		im = ResizeBilinearNRGBA(im, tw, th)
	} else {
		im = CloneNRGBA(im)
	}

	needVecOp := opts.Renormalize || (opts.StrengthSet && strength != 1.0)
	if !needVecOp {
		if opts.FlipY {
			for i := 0; i < len(im.Pix); i += 4 {
				im.Pix[i+1] = 255 - im.Pix[i+1]
			}
		}
	} else {
		for i := 0; i < len(im.Pix); i += 4 {
			nx := (float64(im.Pix[i+0])/255.0)*2.0 - 1.0
			ny := (float64(im.Pix[i+1])/255.0)*2.0 - 1.0
			nz := (float64(im.Pix[i+2])/255.0)*2.0 - 1.0
			if opts.FlipY {
				ny = -ny
			}
			nx *= strength
			ny *= strength
			length := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if length < 1e-6 {
				nx, ny, nz = 0, 0, 1
			} else {
				nx /= length
				ny /= length
				nz /= length
			}
			im.Pix[i+0] = QuantizeU8(nx*0.5 + 0.5)
			im.Pix[i+1] = QuantizeU8(ny*0.5 + 0.5)
			im.Pix[i+2] = QuantizeU8(nz*0.5 + 0.5)
		}
	}

	if opts.Dilate > 0 {
		im = DilateAlpha(im, opts.Dilate, 0)
	}
	return im, nil
}

// DilateAlpha extends RGB colors from non-transparent pixels (A > alphaThreshold)
// outward into transparent pixels by radius pixels using synchronous 8-neighbor
// weighted averaging (cardinal weight 2, diagonal weight 1). Alpha is preserved.
func DilateAlpha(src image.Image, radius int, alphaThreshold uint8) *image.NRGBA {
	dst := CloneNRGBA(InternalToNRGBA(src))
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	if radius <= 0 || w <= 0 || h <= 0 {
		return dst
	}

	n := w * h
	valid := make([]bool, n)
	for y := range h {
		row := y * dst.Stride
		base := y * w
		for x := range w {
			if dst.Pix[row+x*4+3] > alphaThreshold {
				valid[base+x] = true
			}
		}
	}

	type offset struct {
		dx, dy, weight int
	}
	neighbors := [8]offset{
		{0, -1, 2}, {0, 1, 2}, {-1, 0, 2}, {1, 0, 2},
		{-1, -1, 1}, {1, -1, 1}, {-1, 1, 1}, {1, 1, 1},
	}

	// Seed the initial frontier with valid pixels adjacent to at least one invalid pixel.
	frontier := make([]int, 0, w+h)
	for y := range h {
		for x := range w {
			idx := y*w + x
			if !valid[idx] {
				continue
			}
			for _, nb := range neighbors {
				nx, ny := x+nb.dx, y+nb.dy
				if nx >= 0 && nx < w && ny >= 0 && ny < h && !valid[ny*w+nx] {
					frontier = append(frontier, idx)
					break
				}
			}
		}
	}
	if len(frontier) == 0 {
		return dst
	}

	seenStep := make([]int, n)
	type pendingPixel struct {
		idx     int
		r, g, b uint8
	}
	var candidates []int
	var updates []pendingPixel

	for step := 1; step <= radius && len(frontier) > 0; step++ {
		candidates = candidates[:0]
		for _, idx := range frontier {
			x, y := idx%w, idx/w
			for _, nb := range neighbors {
				nx, ny := x+nb.dx, y+nb.dy
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				nIdx := ny*w + nx
				if valid[nIdx] || seenStep[nIdx] == step {
					continue
				}
				seenStep[nIdx] = step
				candidates = append(candidates, nIdx)
			}
		}
		if len(candidates) == 0 {
			break
		}

		updates = updates[:0]
		for _, idx := range candidates {
			x, y := idx%w, idx/w
			var sumR, sumG, sumB, sumW int
			for _, nb := range neighbors {
				nx, ny := x+nb.dx, y+nb.dy
				if nx < 0 || nx >= w || ny < 0 || ny >= h {
					continue
				}
				if !valid[ny*w+nx] {
					continue
				}
				off := ny*dst.Stride + nx*4
				sumR += int(dst.Pix[off+0]) * nb.weight
				sumG += int(dst.Pix[off+1]) * nb.weight
				sumB += int(dst.Pix[off+2]) * nb.weight
				sumW += nb.weight
			}
			if sumW > 0 {
				updates = append(updates, pendingPixel{
					idx: idx,
					r:   uint8((sumR + sumW/2) / sumW),
					g:   uint8((sumG + sumW/2) / sumW),
					b:   uint8((sumB + sumW/2) / sumW),
				})
			}
		}

		frontier = frontier[:0]
		for _, u := range updates {
			x, y := u.idx%w, u.idx/w
			off := y*dst.Stride + x*4
			dst.Pix[off+0] = u.r
			dst.Pix[off+1] = u.g
			dst.Pix[off+2] = u.b
			valid[u.idx] = true
			frontier = append(frontier, u.idx)
		}
	}
	return dst
}

// ResizeBilinearNRGBA resizes src to (tw, th) using pixel-center bilinear interpolation
// on straight (non-premultiplied) RGBA channels.
func ResizeBilinearNRGBA(src image.Image, tw, th int) *image.NRGBA {
	im := InternalToNRGBA(src)
	sw, sh := im.Bounds().Dx(), im.Bounds().Dy()
	if tw <= 0 || th <= 0 || sw <= 0 || sh <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, max(0, tw), max(0, th)))
	}
	if sw == tw && sh == th {
		return CloneNRGBA(im)
	}
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		v := (float64(y)+0.5)*float64(sh)/float64(th) - 0.5
		y0 := int(math.Floor(v))
		fy := v - float64(y0)
		y1 := min(sh-1, max(0, y0+1))
		y0 = min(sh-1, max(0, y0))
		for x := range tw {
			u := (float64(x)+0.5)*float64(sw)/float64(tw) - 0.5
			x0 := int(math.Floor(u))
			fx := u - float64(x0)
			x1 := min(sw-1, max(0, x0+1))
			x0 = min(sw-1, max(0, x0))

			o00 := y0*im.Stride + x0*4
			o10 := y0*im.Stride + x1*4
			o01 := y1*im.Stride + x0*4
			o11 := y1*im.Stride + x1*4
			dstOff := y*out.Stride + x*4
			for c := range 4 {
				top := float64(im.Pix[o00+c])*(1-fx) + float64(im.Pix[o10+c])*fx
				bot := float64(im.Pix[o01+c])*(1-fx) + float64(im.Pix[o11+c])*fx
				out.Pix[dstOff+c] = QuantizeU8((top*(1-fy) + bot*fy) / 255.0)
			}
		}
	}
	return out
}

func readChannelNRGBA(im *image.NRGBA, x, y int, sel ChannelSelect) float64 {
	off := y*im.Stride + x*4
	switch sel {
	case ChannelR:
		return float64(im.Pix[off+0]) / 255.0
	case ChannelG:
		return float64(im.Pix[off+1]) / 255.0
	case ChannelB:
		return float64(im.Pix[off+2]) / 255.0
	case ChannelA:
		return float64(im.Pix[off+3]) / 255.0
	default: // ChannelLuma
		r := float64(im.Pix[off+0]) / 255.0
		g := float64(im.Pix[off+1]) / 255.0
		b := float64(im.Pix[off+2]) / 255.0
		return 0.2126*r + 0.7152*g + 0.0722*b
	}
}

func InternalToNRGBA(src image.Image) *image.NRGBA {
	if src == nil {
		return image.NewNRGBA(image.Rectangle{})
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if nrgba, ok := src.(*image.NRGBA); ok && b.Min == (image.Point{}) {
		return nrgba
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch im := src.(type) {
	case *image.NRGBA:
		for y := range h {
			srcOff := im.PixOffset(b.Min.X, b.Min.Y+y)
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+w*4], im.Pix[srcOff:srcOff+w*4])
		}
	case *image.NRGBA64:
		for y := range h {
			for x := range w {
				so := im.PixOffset(b.Min.X+x, b.Min.Y+y)
				do := y*dst.Stride + x*4
				dst.Pix[do+0] = U16ToU8(uint16(im.Pix[so+0])<<8 | uint16(im.Pix[so+1]))
				dst.Pix[do+1] = U16ToU8(uint16(im.Pix[so+2])<<8 | uint16(im.Pix[so+3]))
				dst.Pix[do+2] = U16ToU8(uint16(im.Pix[so+4])<<8 | uint16(im.Pix[so+5]))
				dst.Pix[do+3] = U16ToU8(uint16(im.Pix[so+6])<<8 | uint16(im.Pix[so+7]))
			}
		}
	case *image.Gray:
		for y := range h {
			for x := range w {
				v := im.GrayAt(b.Min.X+x, b.Min.Y+y).Y
				do := y*dst.Stride + x*4
				dst.Pix[do+0], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = v, v, v, 255
			}
		}
	case *image.Gray16:
		for y := range h {
			for x := range w {
				v := U16ToU8(im.Gray16At(b.Min.X+x, b.Min.Y+y).Y)
				do := y*dst.Stride + x*4
				dst.Pix[do+0], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = v, v, v, 255
			}
		}
	default:
		for y := range h {
			for x := range w {
				c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				do := y*dst.Stride + x*4
				dst.Pix[do+0], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = c.R, c.G, c.B, c.A
			}
		}
	}
	return dst
}

func CloneNRGBA(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		so := src.PixOffset(b.Min.X, b.Min.Y+y)
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+b.Dx()*4], src.Pix[so:so+b.Dx()*4])
	}
	return dst
}

func U16ToU8(v uint16) uint8 {
	return uint8((uint32(v)*255 + 32767) / 65535)
}

func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func QuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
