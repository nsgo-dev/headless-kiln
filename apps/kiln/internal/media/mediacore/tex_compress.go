package mediacore

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// Block-compressed GPU texture formats TexMip writes to DDS and KTX2. BC1, BC3, BC7, ETC2 and ASTC 4x4 blocks come from NSGo Game's ktx2 encoders (BC7 is its mode 6 encoder, ASTC 4x4 its single-partition encoder). BC4 and BC5 blocks are BC3 alpha blocks, which the BC specification defines identically, so they come from NSGo Game's BC3 alpha encoder too. EAC R11 and RG11, which NSGo Game has no encoder for, are encoded here.
const (
	TexFormatBC1      = "bc1"
	TexFormatBC3      = "bc3"
	TexFormatBC4      = "bc4"
	TexFormatBC5      = "bc5"
	TexFormatBC7      = "bc7"
	TexFormatETC2     = "etc2"
	TexFormatETC2RGBA = "etc2-rgba"
	TexFormatEACR11   = "eac-r11"
	TexFormatEACRG11  = "eac-rg11"
	TexFormatASTC4x4  = "astc4x4"
)

// TexBlockFormats lists the block formats in the order the CLI documents them.
var TexBlockFormats = []string{TexFormatBC1, TexFormatBC3, TexFormatBC4, TexFormatBC5, TexFormatBC7, TexFormatETC2, TexFormatETC2RGBA, TexFormatEACR11, TexFormatEACRG11, TexFormatASTC4x4}

// Texture roles of TexCompressPreset.
const (
	TexRoleColor  = "color"
	TexRoleNormal = "normal"
	TexRoleMask   = "mask"
	TexRoleData   = "data"
)

// TexCompressPreset returns the block format for a texture role on desktop (DDS-capable BC formats) or mobile (ETC2, EAC and ASTC): color takes BC7 or ASTC 4x4 in sRGB, a normal map its two channels in BC5 or EAC RG11, a single-channel mask BC4 or EAC R11, and other data BC7 or ASTC 4x4 linear. srgb reports whether the role is sRGB color.
func TexCompressPreset(role string, mobile bool) (format string, srgb bool, err error) {
	pick := func(desktop, phone string) string {
		if mobile {
			return phone
		}
		return desktop
	}
	switch role {
	case TexRoleColor:
		return pick(TexFormatBC7, TexFormatASTC4x4), true, nil
	case TexRoleNormal:
		return pick(TexFormatBC5, TexFormatEACRG11), false, nil
	case TexRoleMask:
		return pick(TexFormatBC4, TexFormatEACR11), false, nil
	case TexRoleData:
		return pick(TexFormatBC7, TexFormatASTC4x4), false, nil
	}
	return "", false, fmt.Errorf("media: unknown texture role %q (want color, normal, mask or data)", role)
}

// Vulkan formats and DXGI formats of the block formats, from the Vulkan and DXGI_FORMAT enumerations.
const (
	vkBC4Unorm      = 139
	vkBC5Unorm      = 141
	vkEACR11Unorm   = 153
	vkEACRG11Unorm  = 155
	dxgiBC1Unorm    = 71
	dxgiBC1SRGB     = 72
	dxgiBC3Unorm    = 77
	dxgiBC3SRGB     = 78
	dxgiBC4Unorm    = 80
	dxgiBC5Unorm    = 83
	dxgiBC7Unorm    = 98
	dxgiBC7SRGB     = 99
	dfdModelBC4     = 131
	dfdModelBC5     = 132
	dfdChannelRed   = 0
	dfdChannelGreen = 1
	// dfdChannelETC2Color is KHR_DF_CHANNEL_ETC2_COLOR; NSGo Game's ktx2.DFDChannelETC2Color is 0, which the Khronos Data Format Specification assigns to KHR_DF_CHANNEL_ETC2_RED (https://github.com/nsgo-dev/nsgo-game/issues/4096).
	dfdChannelETC2Color = 2
)

type texBlockFormat struct {
	name       string
	nsgo       ktx2.Format // NSGo Game's encoder and decoder; empty for BC4, BC5 and EAC
	blockBytes int
	channels   string // channels the format stores, in rgba order
	vk, vkSRGB uint32 // vkSRGB is 0 without an sRGB variant
	// dxgi and dxgiSRGB are the DDS formats (0 = none: not a DDS format); fourCC is the legacy DDS FourCC of the linear format, written without a DX10 header.
	dxgi, dxgiSRGB uint32
	fourCC         string
	dfdModel       uint8
	dfdSamples     []ktx2.DFDSample
}

func dfdSamples(bits uint8, channels ...uint8) []ktx2.DFDSample {
	out := make([]ktx2.DFDSample, len(channels))
	for i, ch := range channels {
		out[i] = ktx2.DFDSample{BitOffset: uint16(i) * (uint16(bits) + 1), BitLength: bits, ChannelType: ch, SampleUpper: 0xFFFFFFFF}
	}
	return out
}

var texBlockFormatTable = map[string]texBlockFormat{
	TexFormatBC1: {name: TexFormatBC1, nsgo: ktx2.FormatBC1, blockBytes: 8, channels: "rgba", vk: ktx2.VkFormatBC1RGBAUnormBlock, vkSRGB: ktx2.VkFormatBC1RGBASRGBBlock,
		dxgi: dxgiBC1Unorm, dxgiSRGB: dxgiBC1SRGB, fourCC: "DXT1", dfdModel: ktx2.DFDModelBC1A, dfdSamples: dfdSamples(63, ktx2.DFDChannelBC1AColor)},
	TexFormatBC3: {name: TexFormatBC3, nsgo: ktx2.FormatBC3, blockBytes: 16, channels: "rgba", vk: ktx2.VkFormatBC3UnormBlock, vkSRGB: ktx2.VkFormatBC3SRGBBlock,
		dxgi: dxgiBC3Unorm, dxgiSRGB: dxgiBC3SRGB, fourCC: "DXT5", dfdModel: ktx2.DFDModelBC3, dfdSamples: dfdSamples(63, ktx2.DFDChannelBC3Alpha, ktx2.DFDChannelBC3Color)},
	TexFormatBC4: {name: TexFormatBC4, blockBytes: 8, channels: "r", vk: vkBC4Unorm,
		dxgi: dxgiBC4Unorm, dfdModel: dfdModelBC4, dfdSamples: dfdSamples(63, dfdChannelRed)},
	TexFormatBC5: {name: TexFormatBC5, blockBytes: 16, channels: "rg", vk: vkBC5Unorm,
		dxgi: dxgiBC5Unorm, dfdModel: dfdModelBC5, dfdSamples: dfdSamples(63, dfdChannelRed, dfdChannelGreen)},
	TexFormatBC7: {name: TexFormatBC7, nsgo: ktx2.FormatBC7, blockBytes: 16, channels: "rgba", vk: ktx2.VkFormatBC7UnormBlock, vkSRGB: ktx2.VkFormatBC7SRGBBlock,
		dxgi: dxgiBC7Unorm, dxgiSRGB: dxgiBC7SRGB, dfdModel: ktx2.DFDModelBC7, dfdSamples: dfdSamples(127, ktx2.DFDChannelBC7Color)},
	TexFormatETC2: {name: TexFormatETC2, nsgo: ktx2.FormatETC2, blockBytes: 8, channels: "rgb", vk: ktx2.VkFormatETC2R8G8B8UnormBlk, vkSRGB: ktx2.VkFormatETC2R8G8B8SRGBBlk,
		dfdModel: ktx2.DFDModelETC2, dfdSamples: dfdSamples(63, dfdChannelETC2Color)},
	TexFormatETC2RGBA: {name: TexFormatETC2RGBA, nsgo: ktx2.FormatETC2RGBA, blockBytes: 16, channels: "rgba", vk: ktx2.VkFormatETC2R8G8B8A8UnormBlk, vkSRGB: ktx2.VkFormatETC2R8G8B8A8SRGBBlk,
		dfdModel: ktx2.DFDModelETC2, dfdSamples: dfdSamples(63, ktx2.DFDChannelETC2Alpha, dfdChannelETC2Color)},
	TexFormatEACR11: {name: TexFormatEACR11, blockBytes: 8, channels: "r", vk: vkEACR11Unorm,
		dfdModel: ktx2.DFDModelETC2, dfdSamples: dfdSamples(63, dfdChannelRed)},
	TexFormatEACRG11: {name: TexFormatEACRG11, blockBytes: 16, channels: "rg", vk: vkEACRG11Unorm,
		dfdModel: ktx2.DFDModelETC2, dfdSamples: dfdSamples(63, dfdChannelRed, dfdChannelGreen)},
	TexFormatASTC4x4: {name: TexFormatASTC4x4, nsgo: ktx2.FormatASTC4x4, blockBytes: 16, channels: "rgba", vk: ktx2.VkFormatASTC4x4UnormBlock, vkSRGB: ktx2.VkFormatASTC4x4SRGBBlock,
		dfdModel: ktx2.DFDModelASTC, dfdSamples: dfdSamples(127, ktx2.DFDChannelASTCData)},
}

func lookupTexBlockFormat(name string) (texBlockFormat, error) {
	f, ok := texBlockFormatTable[name]
	if !ok {
		return texBlockFormat{}, fmt.Errorf("media: unknown block format %q (want one of %v)", name, TexBlockFormats)
	}
	return f, nil
}

// TexFormatHasSRGB reports whether a block format has an sRGB variant; BC4, BC5 and EAC store linear data only.
func TexFormatHasSRGB(name string) bool {
	return texBlockFormatTable[name].vkSRGB != 0
}

// TexFormatInDDS reports whether DDS can hold a block format: the BC formats can, ETC2, EAC and ASTC cannot.
func TexFormatInDDS(name string) bool {
	return texBlockFormatTable[name].dxgi != 0
}

// TexChannelPSNR is the PSNR in dB of each channel a block format stores, decoded against its source; a channel the format does not store is absent, and a channel decoded exactly reads 99.99.
type TexChannelPSNR struct {
	R *float64 `json:"r,omitempty"`
	G *float64 `json:"g,omitempty"`
	B *float64 `json:"b,omitempty"`
	A *float64 `json:"a,omitempty"`
}

// Min returns the lowest PSNR of the stored channels.
func (p TexChannelPSNR) Min() float64 {
	m := math.Inf(1)
	for _, v := range []*float64{p.R, p.G, p.B, p.A} {
		if v != nil && *v < m {
			m = *v
		}
	}
	return m
}

// TexCompressedLevel is one encoded mip level.
type TexCompressedLevel struct {
	Width  int
	Height int
	Data   []byte
	PSNR   TexChannelPSNR
}

// TexCompressLevels encodes every level of a mip chain in a block format and measures each level's PSNR per stored channel against the level it encoded. srgb selects the sRGB variant of the format, which only changes the container's format tag.
func TexCompressLevels(levels []*image.NRGBA, format string, srgb bool) ([]TexCompressedLevel, error) {
	f, err := lookupTexBlockFormat(format)
	if err != nil {
		return nil, err
	}
	if srgb && f.vkSRGB == 0 {
		return nil, fmt.Errorf("media: %s stores linear data only and has no sRGB variant", format)
	}
	out := make([]TexCompressedLevel, len(levels))
	for i, lvl := range levels {
		data, err := texEncodeBlocks(lvl, f)
		if err != nil {
			return nil, fmt.Errorf("media: encode level %d as %s: %w", i, format, err)
		}
		dec, err := texDecodeBlocks(data, lvl.Bounds().Dx(), lvl.Bounds().Dy(), f, srgb)
		if err != nil {
			return nil, fmt.Errorf("media: decode level %d as %s: %w", i, format, err)
		}
		out[i] = TexCompressedLevel{Width: lvl.Bounds().Dx(), Height: lvl.Bounds().Dy(), Data: data, PSNR: texChannelPSNR(lvl, dec, f.channels)}
	}
	return out, nil
}

func texEncodeBlocks(img *image.NRGBA, f texBlockFormat) ([]byte, error) {
	switch f.name {
	case TexFormatBC4:
		return texBC3AlphaBlocks(img, 0)
	case TexFormatBC5:
		r, err := texBC3AlphaBlocks(img, 0)
		if err != nil {
			return nil, err
		}
		g, err := texBC3AlphaBlocks(img, 1)
		if err != nil {
			return nil, err
		}
		return texInterleave8(r, g), nil
	case TexFormatEACR11:
		return encodeEACR11(img, 0), nil
	case TexFormatEACRG11:
		return texInterleave8(encodeEACR11(img, 0), encodeEACR11(img, 1)), nil
	}
	data, err := ktx2.Encode(img, ktx2.Options{Format: f.nsgo})
	if err != nil {
		return nil, err
	}
	raw, _, _, err := ktx2.ReadLevel(data, 0)
	return raw, err
}

// texBC3AlphaBlocks encodes channel ch of img as BC4 blocks through NSGo Game's BC3 encoder, whose first 8 bytes per block are a BC4 block of the alpha channel.
func texBC3AlphaBlocks(img *image.NRGBA, ch int) ([]byte, error) {
	b := img.Bounds()
	a := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		src := img.Pix[y*img.Stride:]
		dst := a.Pix[y*a.Stride:]
		for x := range b.Dx() {
			dst[x*4+3] = src[x*4+ch]
		}
	}
	data, err := ktx2.Encode(a, ktx2.Options{Format: ktx2.FormatBC3})
	if err != nil {
		return nil, err
	}
	raw, _, _, err := ktx2.ReadLevel(data, 0)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw)/2)
	for i := range len(out) / 8 {
		copy(out[i*8:i*8+8], raw[i*16:i*16+8])
	}
	return out, nil
}

// texInterleave8 interleaves two streams of 8-byte blocks into 16-byte blocks, as BC5 and EAC RG11 store red then green.
func texInterleave8(r, g []byte) []byte {
	out := make([]byte, 2*len(r))
	for i := range len(r) / 8 {
		copy(out[i*16:], r[i*8:i*8+8])
		copy(out[i*16+8:], g[i*8:i*8+8])
	}
	return out
}

// texDecodeBlocks decodes one level of blocks: NSGo Game's formats through its KTX2 decoder, as sRGB or linear since ASTC decodes the two differently, BC4, BC5 and EAC here, with channels the format does not store left at 0 and alpha at 255.
func texDecodeBlocks(data []byte, w, h int, f texBlockFormat, srgb bool) (*image.NRGBA, error) {
	if f.nsgo != "" {
		c, err := encodeBlockKTX2([]TexCompressedLevel{{Width: w, Height: h, Data: data}}, f, srgb)
		if err != nil {
			return nil, err
		}
		return ktx2.DecodeRGBA(c, 0)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	bw, bh := (w+3)/4, (h+3)/4
	if len(data) != bw*bh*f.blockBytes {
		return nil, fmt.Errorf("%dx%d %s needs %d bytes, got %d", w, h, f.name, bw*bh*f.blockBytes, len(data))
	}
	var vals [16]uint8
	for by := range bh {
		for bx := range bw {
			blk := data[(by*bw+bx)*f.blockBytes:]
			for ch := range len(f.channels) {
				sub := blk[ch*8 : ch*8+8]
				if f.name == TexFormatBC4 || f.name == TexFormatBC5 {
					vals = decodeBC4Block(sub)
				} else {
					vals = decodeEACR11Block(sub)
				}
				for p, v := range vals {
					x, y := bx*4+p%4, by*4+p/4
					if x < w && y < h {
						img.Pix[y*img.Stride+x*4+ch] = v
					}
				}
			}
		}
	}
	return img, nil
}

// decodeBC4Block decodes an unsigned BC4 block to 8-bit values in row-major texel order, rounding the interpolants as the BC4 UNORM reconstruction (6*r0 + r1) / 7 converted to 8 bits does.
func decodeBC4Block(b []byte) (out [16]uint8) {
	r0, r1 := int(b[0]), int(b[1])
	var pal [8]int
	pal[0], pal[1] = r0, r1
	if r0 > r1 {
		for k := 2; k < 8; k++ {
			pal[k] = ((8-k)*r0*2 + (k-1)*r1*2 + 7) / 14
		}
	} else {
		for k := 2; k < 6; k++ {
			pal[k] = ((6-k)*r0*2 + (k-1)*r1*2 + 5) / 10
		}
		pal[6], pal[7] = 0, 255
	}
	bits := uint64(b[2]) | uint64(b[3])<<8 | uint64(b[4])<<16 | uint64(b[5])<<24 | uint64(b[6])<<32 | uint64(b[7])<<40
	for i := range 16 {
		out[i] = uint8(pal[(bits>>(3*i))&7])
	}
	return out
}

// eacModifiers is the EAC modifier table (Khronos Data Format Specification, ETC2 section, EAC intensity modifier sets).
var eacModifiers = [16][8]int{
	{-3, -6, -9, -15, 2, 5, 8, 14},
	{-3, -7, -10, -13, 2, 6, 9, 12},
	{-2, -5, -8, -13, 1, 4, 7, 12},
	{-2, -4, -6, -13, 1, 3, 5, 12},
	{-3, -6, -8, -12, 2, 5, 7, 11},
	{-3, -7, -9, -11, 2, 6, 8, 10},
	{-4, -7, -8, -11, 3, 6, 7, 10},
	{-3, -5, -8, -11, 2, 4, 7, 10},
	{-2, -6, -8, -10, 1, 5, 7, 9},
	{-2, -5, -8, -10, 1, 4, 7, 9},
	{-2, -4, -8, -10, 1, 3, 7, 9},
	{-2, -5, -7, -10, 1, 4, 6, 9},
	{-3, -4, -7, -10, 2, 3, 6, 9},
	{-1, -2, -3, -10, 0, 1, 2, 9},
	{-4, -6, -8, -9, 3, 5, 7, 8},
	{-3, -5, -7, -9, 2, 4, 6, 8},
}

// eacR11Value is the 11-bit unsigned R11 reconstruction: base*8 + 4 + modifier*multiplier*8, or base*8 + 4 + modifier with a zero multiplier, clamped to [0, 2047].
func eacR11Value(base, mul, mod int) int {
	v := base*8 + 4
	if mul == 0 {
		v += mod
	} else {
		v += mod * mul * 8
	}
	return min(max(v, 0), 2047)
}

func eacTo8(v int) uint8 { return uint8((v*255 + 1023) / 2047) }

// decodeEACR11Block decodes an unsigned EAC R11 block to 8-bit values in row-major texel order; the block's 3-bit indices run down each column.
func decodeEACR11Block(b []byte) (out [16]uint8) {
	base, mul, tbl := int(b[0]), int(b[1]>>4), int(b[1]&15)
	bits := binary.BigEndian.Uint64(b[:8])
	for x := range 4 {
		for y := range 4 {
			idx := (bits >> (45 - 3*(x*4+y))) & 7
			out[y*4+x] = eacTo8(eacR11Value(base, mul, eacModifiers[tbl][idx]))
		}
	}
	return out
}

// encodeEACR11 encodes channel ch of img as unsigned EAC R11 blocks, searching every modifier table with the multipliers and base codewords that fit the block's range in 11-bit precision.
func encodeEACR11(img *image.NRGBA, ch int) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bw, bh := (w+3)/4, (h+3)/4
	out := make([]byte, bw*bh*8)
	var t [16]int
	for by := range bh {
		for bx := range bw {
			for p := range 16 {
				x, y := min(bx*4+p%4, w-1), min(by*4+p/4, h-1)
				t[p] = (int(img.Pix[y*img.Stride+x*4+ch])*2047 + 127) / 255
			}
			encodeEACR11Block(out[(by*bw+bx)*8:], &t)
		}
	}
	return out
}

func encodeEACR11Block(dst []byte, t *[16]int) {
	lo, hi := slices.Min(t[:]), slices.Max(t[:])
	best := math.MaxInt
	var bestBase, bestMul, bestTbl int
	var bestIdx [16]int
	try := func(base, mul, tbl int) {
		var pal [8]int
		for k, m := range eacModifiers[tbl] {
			pal[k] = eacR11Value(base, mul, m)
		}
		var idx [16]int
		sum := 0
		for p, v := range t {
			bd := math.MaxInt
			for k, q := range pal {
				if d := (v - q) * (v - q); d < bd {
					bd, idx[p] = d, k
				}
			}
			if sum += bd; sum >= best {
				return
			}
		}
		best, bestBase, bestMul, bestTbl, bestIdx = sum, base, mul, tbl, idx
	}
	if hi-lo < 16 {
		// A near-constant block: a zero multiplier adds the bare modifier, reaching any 11-bit value from the nearest base.
		mid := (lo + hi) / 2
		b := min(mid/8, 255) // the base whose 8*b + 4 is nearest mid
		for tbl := range 16 {
			try(b, 0, tbl)
		}
	}
	for tbl, mods := range eacModifiers {
		span := (mods[7] - mods[3]) * 8
		est := min(max((hi-lo+span/2)/span, 1), 15)
		for mul := max(1, est-1); mul <= min(15, est+1); mul++ {
			// Center the palette's range on the block's range, then try the neighboring base codewords.
			c := ((lo-mods[3]*mul*8)+(hi-mods[7]*mul*8))/2 - 4
			b0 := int(math.Round(float64(c) / 8))
			for b := b0 - 1; b <= b0+1; b++ {
				if b >= 0 && b <= 255 {
					try(b, mul, tbl)
				}
			}
		}
	}
	var bits uint64
	for x := range 4 {
		for y := range 4 {
			bits |= uint64(bestIdx[y*4+x]) << (45 - 3*(x*4+y))
		}
	}
	binary.BigEndian.PutUint64(dst[:8], bits)
	dst[0] = uint8(bestBase)
	dst[1] = uint8(bestMul<<4 | bestTbl)
}

func texChannelPSNR(src, dec *image.NRGBA, channels string) TexChannelPSNR {
	var out TexChannelPSNR
	slots := map[byte]**float64{'r': &out.R, 'g': &out.G, 'b': &out.B, 'a': &out.A}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	for _, c := range []byte(channels) {
		ch := strings.IndexByte("rgba", c)
		var sum float64
		for y := range h {
			s, d := src.Pix[y*src.Stride:], dec.Pix[y*dec.Stride:]
			for x := range w {
				e := float64(s[x*4+ch]) - float64(d[x*4+ch])
				sum += e * e
			}
		}
		v := tdifMaxPSNR
		if mse := sum / float64(w*h); mse > 0 {
			v = min(tdifMaxPSNR, math.Round(10*math.Log10(255*255/mse)*100)/100)
		}
		*slots[c] = &v
	}
	return out
}

// EncodeBlockKTX2 writes encoded levels as an uncompressed KTX2 v2.0 container in the format's Vulkan format, sRGB or linear, with its Basic Data Format Descriptor.
func EncodeBlockKTX2(levels []TexCompressedLevel, format string, srgb bool) ([]byte, error) {
	f, err := lookupTexBlockFormat(format)
	if err != nil {
		return nil, err
	}
	return encodeBlockKTX2(levels, f, srgb)
}

func encodeBlockKTX2(levels []TexCompressedLevel, f texBlockFormat, srgb bool) ([]byte, error) {
	if len(levels) == 0 {
		return nil, fmt.Errorf("media: no mip levels to encode")
	}
	vk := f.vk
	transfer, primaries := ktx2.DFDTransferLinear, ktx2.DFDPrimariesUnspecified
	if srgb {
		if f.vkSRGB == 0 {
			return nil, fmt.Errorf("media: %s has no sRGB variant", f.name)
		}
		vk, transfer, primaries = f.vkSRGB, ktx2.DFDTransferSRGB, ktx2.DFDPrimariesBT709
	}

	blockSize := uint32(24 + 16*len(f.dfdSamples))
	dfd := make([]byte, 4+blockSize)
	binary.LittleEndian.PutUint32(dfd[0:], 4+blockSize)
	binary.LittleEndian.PutUint32(dfd[4:], ktx2.DFDVendorKhronos|ktx2.DFDDescriptorBasicFormat<<17)
	binary.LittleEndian.PutUint32(dfd[8:], ktx2.DFDVersionNumber|blockSize<<16)
	dfd[12], dfd[13], dfd[14] = f.dfdModel, primaries, transfer
	dfd[16], dfd[17] = 3, 3 // 4x4 texel blocks, stored as dimension - 1
	dfd[20] = uint8(f.blockBytes)
	for i, s := range f.dfdSamples {
		o := 28 + 16*i
		binary.LittleEndian.PutUint16(dfd[o:], s.BitOffset)
		dfd[o+2], dfd[o+3] = s.BitLength, s.ChannelType
		binary.LittleEndian.PutUint32(dfd[o+8:], s.SampleLower)
		binary.LittleEndian.PutUint32(dfd[o+12:], s.SampleUpper)
	}

	var kvd bytes.Buffer
	for _, kv := range [][2]string{{"KTXorientation", "rd"}, {"KTXwriter", "kiln"}} { // sorted by key, as KTX2 requires
		n := len(kv[0]) + len(kv[1]) + 2
		_ = binary.Write(&kvd, binary.LittleEndian, uint32(n))
		kvd.WriteString(kv[0] + "\x00" + kv[1] + "\x00")
		kvd.Write(make([]byte, (4-n%4)%4))
	}

	n := len(levels)
	dfdOff := ktx2.HeaderSize + n*ktx2.LevelIndexEntrySize
	kvdOff := dfdOff + len(dfd)
	end := kvdOff + kvd.Len()
	align := f.blockBytes // lcm(block size, 4) for 8- and 16-byte blocks
	offsets := make([]int, n)
	for i := n - 1; i >= 0; i-- { // smallest level first
		end = (end + align - 1) / align * align
		offsets[i] = end
		end += len(levels[i].Data)
	}
	out := make([]byte, end)
	copy(out, ktx2.Identifier[:])
	h := levels[0]
	for i, v := range []uint32{vk, 1, uint32(h.Width), uint32(h.Height), 0, 0, 1, uint32(n), ktx2.SupercompressionNone, uint32(dfdOff), uint32(len(dfd)), uint32(kvdOff), uint32(kvd.Len())} {
		binary.LittleEndian.PutUint32(out[12+4*i:], v)
	}
	for i, l := range levels {
		e := out[ktx2.HeaderSize+i*ktx2.LevelIndexEntrySize:]
		binary.LittleEndian.PutUint64(e[0:], uint64(offsets[i]))
		binary.LittleEndian.PutUint64(e[8:], uint64(len(l.Data)))
		binary.LittleEndian.PutUint64(e[16:], uint64(len(l.Data)))
		copy(out[offsets[i]:], l.Data)
	}
	copy(out[dfdOff:], dfd)
	copy(out[kvdOff:], kvd.Bytes())
	return out, nil
}

// DDS header constants (DDS_HEADER, DDS_PIXELFORMAT and DDS_HEADER_DXT10 of the DirectX documentation).
const (
	ddsFlagsCaps        = 0x1
	ddsFlagsHeight      = 0x2
	ddsFlagsWidth       = 0x4
	ddsFlagsPixelFormat = 0x1000
	ddsFlagsMipMapCount = 0x20000
	ddsFlagsLinearSize  = 0x80000
	ddsPixelFourCC      = 0x4
	ddsCapsComplex      = 0x8
	ddsCapsTexture      = 0x1000
	ddsCapsMipMap       = 0x400000
	ddsDimTexture2D     = 3
)

// EncodeBlockDDS writes encoded levels as a DDS file: linear BC1 and BC3 under their legacy DXT1 and DXT5 FourCCs, everything else (sRGB BC1 and BC3, BC4, BC5, BC7) with a DX10 header naming its DXGI format.
func EncodeBlockDDS(levels []TexCompressedLevel, format string, srgb bool) ([]byte, error) {
	f, err := lookupTexBlockFormat(format)
	if err != nil {
		return nil, err
	}
	if f.dxgi == 0 {
		return nil, fmt.Errorf("media: DDS cannot hold %s; write it to KTX2", format)
	}
	if len(levels) == 0 {
		return nil, fmt.Errorf("media: no mip levels to encode")
	}
	dxgi, fourCC := f.dxgi, f.fourCC
	if srgb {
		if f.dxgiSRGB == 0 {
			return nil, fmt.Errorf("media: %s has no sRGB variant", format)
		}
		dxgi, fourCC = f.dxgiSRGB, ""
	}
	if fourCC == "" {
		fourCC = "DX10"
	}
	top := levels[0]
	head := make([]byte, 4+124)
	copy(head, "DDS ")
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(head[4+off:], v) }
	caps := uint32(ddsCapsTexture)
	if len(levels) > 1 {
		caps |= ddsCapsComplex | ddsCapsMipMap
	}
	put(0, 124)
	put(4, ddsFlagsCaps|ddsFlagsHeight|ddsFlagsWidth|ddsFlagsPixelFormat|ddsFlagsMipMapCount|ddsFlagsLinearSize)
	put(8, uint32(top.Height))
	put(12, uint32(top.Width))
	put(16, uint32(len(top.Data))) // pitch or linear size: the bytes of the top level
	put(24, uint32(len(levels)))
	put(72, 32) // DDS_PIXELFORMAT
	put(76, ddsPixelFourCC)
	copy(head[4+80:], fourCC)
	put(104, caps)
	var buf bytes.Buffer
	buf.Write(head)
	if fourCC == "DX10" {
		var dx10 [20]byte
		binary.LittleEndian.PutUint32(dx10[0:], dxgi)
		binary.LittleEndian.PutUint32(dx10[4:], ddsDimTexture2D)
		binary.LittleEndian.PutUint32(dx10[12:], 1) // array size
		buf.Write(dx10[:])
	}
	for _, l := range levels {
		buf.Write(l.Data)
	}
	return buf.Bytes(), nil
}
