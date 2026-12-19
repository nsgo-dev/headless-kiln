package mediacore

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// texCompressTestImage is a 32x32 RGBA image with smooth ramps, a soft disc and a translucent band, which block formats reproduce well but not exactly.
func texCompressTestImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			d := math.Hypot(float64(x)-15.5, float64(y)-15.5)
			o := y*img.Stride + x*4
			img.Pix[o+0] = uint8(x * 8)
			img.Pix[o+1] = uint8(y * 8)
			img.Pix[o+2] = uint8(max(0, 255-int(d*12)))
			img.Pix[o+3] = 255
			if y >= 24 {
				img.Pix[o+3] = uint8(64 + x*4)
			}
		}
	}
	return img
}

func texCompressTestChain(t *testing.T) []*image.NRGBA {
	t.Helper()
	return texCompressChainOf(t, texCompressTestImage())
}

func texCompressChainOf(t *testing.T, img *image.NRGBA) []*image.NRGBA {
	t.Helper()
	opts := DefaultTexMipOptions()
	opts.SRGB = false
	mips, _, err := TexMip(img, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(mips) != 6 {
		t.Fatalf("got %d levels, want 6", len(mips))
	}
	return mips
}

// Spec values the containers must carry, from the Vulkan VkFormat and DXGI_FORMAT enumerations and the Khronos Data Format Specification's color models.
var texCompressSpec = map[string]struct {
	vk, vkSRGB, dxgi, dxgiSRGB uint32
	model                      uint8
	blockBytes                 int
	channels                   []uint8
	minPSNR                    float64 // lowest stored-channel PSNR of level 0 of the test image
}{
	TexFormatBC1:      {133, 134, 71, 72, 128, 8, []uint8{0}, 30},
	TexFormatBC3:      {137, 138, 77, 78, 130, 16, []uint8{15, 0}, 30},
	TexFormatBC4:      {139, 0, 80, 0, 131, 8, []uint8{0}, 45},
	TexFormatBC5:      {141, 0, 83, 0, 132, 16, []uint8{0, 1}, 45},
	TexFormatBC7:      {145, 146, 98, 99, 134, 16, []uint8{0}, 30},
	TexFormatETC2:     {147, 148, 0, 0, 161, 8, []uint8{2}, 40},
	TexFormatETC2RGBA: {151, 152, 0, 0, 161, 16, []uint8{15, 2}, 40},
	TexFormatEACR11:   {153, 0, 0, 0, 161, 8, []uint8{0}, 50},
	TexFormatEACRG11:  {155, 0, 0, 0, 161, 16, []uint8{0, 1}, 50},
	TexFormatASTC4x4:  {157, 158, 0, 0, 162, 16, []uint8{0}, 30},
}

func TestTexCompressPSNRAndDeterminism(t *testing.T) {
	mips := texCompressTestChain(t)
	opaque := texCompressTestImage()
	for i := 3; i < len(opaque.Pix); i += 4 {
		opaque.Pix[i] = 255
	}
	opaqueMips := texCompressChainOf(t, opaque)
	for _, name := range TexBlockFormats {
		spec := texCompressSpec[name]
		src := mips
		if name == TexFormatBC1 {
			src = opaqueMips // BC1's 1-bit alpha blacks out the translucent band
		}
		levels, err := TexCompressLevels(src, name, false)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := TexCompressLevels(src, name, false)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range levels {
			want := ((l.Width + 3) / 4) * ((l.Height + 3) / 4) * spec.blockBytes
			if len(l.Data) != want {
				t.Errorf("%s level %d: %d bytes, want %d", name, i, len(l.Data), want)
			}
			if !bytes.Equal(l.Data, again[i].Data) {
				t.Errorf("%s level %d: encoding is not deterministic", name, i)
			}
		}
		p := levels[0].PSNR
		stored := map[string]bool{"r": p.R != nil, "g": p.G != nil, "b": p.B != nil, "a": p.A != nil}
		for _, c := range "rgba" {
			if want := bytes.ContainsRune([]byte(texBlockFormatTable[name].channels), c); stored[string(c)] != want {
				t.Errorf("%s: PSNR of %c reported %v, want %v", name, c, stored[string(c)], want)
			}
		}
		if p.Min() < spec.minPSNR {
			t.Errorf("%s: level 0 PSNR %+v, min %.2f < %.0f", name, texPSNRValues(p), p.Min(), spec.minPSNR)
		}
		t.Logf("%s: level 0 PSNR %v", name, texPSNRValues(p))
	}
}

func texPSNRValues(p TexChannelPSNR) []float64 {
	var out []float64
	for _, v := range []*float64{p.R, p.G, p.B, p.A} {
		if v != nil {
			out = append(out, *v)
		}
	}
	return out
}

// TestTexCompressDecodersAgainstNSGoGame holds the BC4 and EAC R11 decoders to NSGo Game's: a BC4 block is a BC3 alpha block, and an R11 block with a nonzero multiplier is an ETC2 alpha block scaled by 8 (plus 4), so both decode to the same 8-bit values within rounding.
func TestTexCompressDecodersAgainstNSGoGame(t *testing.T) {
	mips := texCompressTestChain(t)
	check := func(format string, nsgo ktx2.Format, skip func(b []byte) bool, decode func([]byte) [16]uint8) {
		levels, err := TexCompressLevels(mips[:1], format, false)
		if err != nil {
			t.Fatal(err)
		}
		data := levels[0].Data
		wrapped := make([]byte, 2*len(data))
		for i := range len(data) / 8 {
			copy(wrapped[i*16:], data[i*8:i*8+8]) // the color half stays zero
		}
		c, err := encodeBlockKTX2([]TexCompressedLevel{{Width: 32, Height: 32, Data: wrapped}}, texBlockFormatTable[string(nsgo)], false)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := ktx2.DecodeRGBA(c, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for b := range len(data) / 8 {
			blk := data[b*8 : b*8+8]
			if skip(blk) {
				continue
			}
			checked++
			got := decode(blk)
			bx, by := b%8, b/8
			for p, v := range got {
				a := ref.Pix[(by*4+p/4)*ref.Stride+(bx*4+p%4)*4+3]
				if d := int(v) - int(a); d < -1 || d > 1 {
					t.Fatalf("%s block %d texel %d: decoded %d, NSGo Game %d", format, b, p, v, a)
				}
			}
		}
		if checked < 32 {
			t.Fatalf("%s: only %d blocks checked", format, checked)
		}
	}
	check(TexFormatBC4, ktx2.FormatBC3, func([]byte) bool { return false }, decodeBC4Block)
	check(TexFormatEACR11, ktx2.FormatETC2RGBA, func(b []byte) bool { return b[1]>>4 == 0 }, decodeEACR11Block)
}

// TestTexCompressEACR11Spec decodes R11 blocks with the formula of the Khronos specification in 11 bits and holds the encoder's blocks to the source red channel.
func TestTexCompressEACR11Spec(t *testing.T) {
	mips := texCompressTestChain(t)
	levels, err := TexCompressLevels(mips[:1], TexFormatEACR11, false)
	if err != nil {
		t.Fatal(err)
	}
	data := levels[0].Data
	var sum float64
	for b := range len(data) / 8 {
		blk := data[b*8 : b*8+8]
		base, mul, tbl := int(blk[0]), int(blk[1]>>4), int(blk[1]&15)
		bits := binary.BigEndian.Uint64(blk)
		for p := range 16 {
			x, y := p/4, p%4 // indices run down the columns
			idx := (bits >> (45 - 3*p)) & 7
			m := float64(mul)
			if mul == 0 {
				m = 1.0 / 8
			}
			v := math.Min(2047, math.Max(0, float64(base*8+4)+float64(eacModifiers[tbl][idx])*m*8))
			src := float64(mips[0].Pix[(b/8*4+y)*mips[0].Stride+(b%8*4+x)*4]) * 2047 / 255
			sum += (v - src) * (v - src)
		}
	}
	if psnr := 10 * math.Log10(2047*2047/(sum/1024)); psnr < 40 {
		t.Fatalf("EAC R11 PSNR in 11 bits %.2f < 40", psnr)
	}
	// A constant block reaches an 11-bit value that is not a multiple of 8 plus 4 through the zero multiplier.
	var flat [16]int
	for i := range flat {
		flat[i] = 1023
	}
	var blk [8]byte
	encodeEACR11Block(blk[:], &flat)
	if blk[1]>>4 != 0 || eacR11Value(int(blk[0]), 0, eacModifiers[blk[1]&15][(binary.BigEndian.Uint64(blk[:])>>45)&7]) != 1023 {
		t.Fatalf("constant 1023 block encoded as %x", blk)
	}
}

func TestTexCompressKTX2Header(t *testing.T) {
	mips := texCompressTestChain(t)
	for _, name := range TexBlockFormats {
		spec := texCompressSpec[name]
		for _, srgb := range []bool{false, true} {
			if srgb && spec.vkSRGB == 0 {
				if _, err := TexCompressLevels(mips, name, true); err == nil {
					t.Errorf("%s: sRGB accepted without an sRGB variant", name)
				}
				continue
			}
			levels, err := TexCompressLevels(mips, name, srgb)
			if err != nil {
				t.Fatal(err)
			}
			data, err := EncodeBlockKTX2(levels, name, srgb)
			if err != nil {
				t.Fatal(err)
			}
			h, index, err := ktx2.DecodeHeader(data)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			wantVk, wantTransfer := spec.vk, ktx2.DFDTransferLinear
			if srgb {
				wantVk, wantTransfer = spec.vkSRGB, ktx2.DFDTransferSRGB
			}
			if h.VkFormat != wantVk || h.TypeSize != 1 || h.PixelWidth != 32 || h.PixelHeight != 32 || h.FaceCount != 1 || h.LevelCount != 6 || h.SupercompressionScheme != 0 {
				t.Errorf("%s srgb=%v: header %+v", name, srgb, h)
			}
			for i, e := range index {
				if !bytes.Equal(data[e.ByteOffset:e.ByteOffset+e.ByteLength], levels[i].Data) || e.ByteOffset%uint64(spec.blockBytes) != 0 {
					t.Errorf("%s level %d: index %+v does not hold the level aligned", name, i, e)
				}
			}
			dfd, err := ktx2.ParseDFD(data[h.DFDByteOffset : h.DFDByteOffset+h.DFDByteLength])
			if err != nil {
				t.Fatal(err)
			}
			if dfd.ColorModel != spec.model || dfd.TransferFunction != wantTransfer || dfd.BytesPlane[0] != uint8(spec.blockBytes) || dfd.TexelBlockDimensions != [4]uint8{3, 3, 0, 0} || len(dfd.Samples) != len(spec.channels) {
				t.Errorf("%s srgb=%v: DFD %+v", name, srgb, dfd)
			}
			for i, s := range dfd.Samples {
				if s.ChannelType != spec.channels[i] || int(s.BitOffset) != i*64 {
					t.Errorf("%s: DFD sample %d %+v", name, i, s)
				}
			}
			kvd, err := ktx2.DecodeKVD(data[h.KVDByteOffset : h.KVDByteOffset+h.KVDByteLength])
			if err != nil || string(kvd["KTXorientation"]) != "rd" {
				t.Errorf("%s: KVD %v, %v", name, kvd, err)
			}
			if texBlockFormatTable[name].nsgo == "" {
				continue
			}
			// NSGo Game's reader validates the container and decodes every level as TexCompressLevels measured it.
			tex, err := ktx2.Decode(data)
			if err != nil {
				t.Fatalf("%s: NSGo Game rejects the container: %v", name, err)
			}
			if string(tex.Format) != name || tex.SRGB != srgb {
				t.Errorf("%s: NSGo Game reads %s srgb=%v", name, tex.Format, tex.SRGB)
			}
			for i := range levels {
				dec, err := tex.DecodeLevelRGBA(i)
				if err != nil {
					t.Fatal(err)
				}
				if got := texChannelPSNR(mips[i], dec, texBlockFormatTable[name].channels); got.Min() != levels[i].PSNR.Min() {
					t.Errorf("%s level %d: PSNR from the container %.2f, reported %.2f", name, i, got.Min(), levels[i].PSNR.Min())
				}
			}
		}
	}
}

func TestTexCompressDDSHeader(t *testing.T) {
	mips := texCompressTestChain(t)
	for _, name := range TexBlockFormats {
		spec := texCompressSpec[name]
		for _, srgb := range []bool{false, true} {
			if srgb && spec.vkSRGB == 0 {
				continue
			}
			levels, err := TexCompressLevels(mips, name, srgb)
			if err != nil {
				t.Fatal(err)
			}
			data, err := EncodeBlockDDS(levels, name, srgb)
			if spec.dxgi == 0 {
				if err == nil {
					t.Errorf("%s: DDS accepted a non-BC format", name)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(data[off:]) }
			if string(data[:4]) != "DDS " || u32(4) != 124 || u32(4+72) != 32 || u32(4+76) != 0x4 {
				t.Fatalf("%s: bad DDS magic, header or pixel format size", name)
			}
			if flags := u32(8); flags != 0x1|0x2|0x4|0x1000|0x20000|0x80000 {
				t.Errorf("%s: flags %#x", name, flags)
			}
			if u32(12) != 32 || u32(16) != 32 || u32(20) != uint32(8*8*spec.blockBytes) || u32(28) != 6 {
				t.Errorf("%s: height %d width %d linear size %d mip count %d", name, u32(12), u32(16), u32(20), u32(28))
			}
			if caps := u32(4 + 104); caps != 0x1000|0x8|0x400000 {
				t.Errorf("%s: caps %#x", name, caps)
			}
			fourCC := string(data[4+80 : 4+84])
			payload := 128
			wantDXGI := spec.dxgi
			if srgb {
				wantDXGI = spec.dxgiSRGB
			}
			legacy := !srgb && (name == TexFormatBC1 || name == TexFormatBC3)
			switch {
			case legacy && (name == TexFormatBC1 && fourCC != "DXT1" || name == TexFormatBC3 && fourCC != "DXT5"):
				t.Errorf("%s: FourCC %q", name, fourCC)
			case !legacy:
				if fourCC != "DX10" || u32(128) != wantDXGI || u32(132) != 3 || u32(136) != 0 || u32(140) != 1 {
					t.Errorf("%s srgb=%v: FourCC %q, DX10 header %v", name, srgb, fourCC, data[128:148])
				}
				payload += 20
			}
			for _, l := range levels {
				if !bytes.Equal(data[payload:payload+len(l.Data)], l.Data) {
					t.Errorf("%s: level %dx%d is not where DDS packs it", name, l.Width, l.Height)
				}
				payload += len(l.Data)
			}
			if payload != len(data) {
				t.Errorf("%s: %d bytes, want %d", name, len(data), payload)
			}
		}
	}
}

func TestTexCompressPreset(t *testing.T) {
	for _, c := range []struct {
		role   string
		mobile bool
		format string
		srgb   bool
	}{
		{TexRoleColor, false, TexFormatBC7, true},
		{TexRoleColor, true, TexFormatASTC4x4, true},
		{TexRoleNormal, false, TexFormatBC5, false},
		{TexRoleNormal, true, TexFormatEACRG11, false},
		{TexRoleMask, false, TexFormatBC4, false},
		{TexRoleMask, true, TexFormatEACR11, false},
		{TexRoleData, false, TexFormatBC7, false},
		{TexRoleData, true, TexFormatASTC4x4, false},
	} {
		f, srgb, err := TexCompressPreset(c.role, c.mobile)
		if err != nil || f != c.format || srgb != c.srgb {
			t.Errorf("%s mobile=%v: %s srgb=%v %v", c.role, c.mobile, f, srgb, err)
		}
	}
	if _, _, err := TexCompressPreset("albedo", false); err == nil {
		t.Error("unknown role accepted")
	}
}
