package blendimg

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"

	gavif "github.com/gen2brain/gav1d/avif"
)

// isAVIF reports whether data starts with an ftyp box naming an AVIF brand, a still image (avif) or a sequence (avis), as its major brand or a compatible one.
func isAVIF(data []byte) bool {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return false
	}
	size := int(min(binary.BigEndian.Uint32(data), uint32(len(data))))
	for off := 8; off+4 <= size; off += 4 {
		// Bytes 12 to 16 hold the minor version, not a brand.
		if b := string(data[off : off+4]); off != 12 && (b == "avif" || b == "avis") {
			return true
		}
	}
	return false
}

// decodeAVIF decodes an AVIF file's primary image, or a sequence's first frame, through gav1d (github.com/gen2brain/gav1d), a pure-Go port of dav1d, as straight colour: NRGBA for 8 bits, NRGBA64 for 10 and 12. Blender upsamples 4:2:0 and 4:2:2 chroma by nearest neighbour where gav1d interpolates it, so an 8-bit image's colour is converted again here from gav1d's planes; a deeper one keeps gav1d's until gav1d can upsample by nearest neighbour itself (https://github.com/gen2brain/gav1d/pull/6).
//
// A .blend file can come from anywhere and gav1d is young, so a panic inside it is returned as an error: the texture is reported and drawn magenta like any other undecodable image instead of ending the whole conversion.
func decodeAVIF(data []byte) (pic Picture, err error) {
	defer func() {
		if r := recover(); r != nil {
			pic, err = Picture{}, fmt.Errorf("AVIF decoder panicked: %v", r)
		}
	}()
	img, err := gavif.Decode(bytes.NewReader(data))
	if err != nil {
		return Picture{}, err
	}
	if n, ok := img.(*image.NRGBA); ok {
		if p, ci, err := gavif.DecodeColor(bytes.NewReader(data), gavif.Options{ToYCbCr: true}); err == nil {
			switch q := p.(type) {
			case *image.YCbCr:
				nearestRGB(n, q, ci)
			case *image.NYCbCrA:
				nearestRGB(n, &q.YCbCr, ci)
			}
		}
	}
	b := img.Bounds()
	return Picture{Image: img, W: b.Dx(), H: b.Dy()}, nil
}

// nearestRGB replaces the colour of dst, keeping its alpha, with that of the 8-bit 4:2:0 or 4:2:2 planes m, chroma upsampled by nearest neighbour, converted with the matrix and range ci names as gav1d converts them (avif/color_row.go, BSD-2-Clause). Other layouts, which need no upsampling, and matrices gav1d does not convert with Kr and Kb are left as gav1d decoded them.
func nearestRGB(dst *image.NRGBA, m *image.YCbCr, ci gavif.ColorInfo) {
	if m.SubsampleRatio != image.YCbCrSubsampleRatio420 && m.SubsampleRatio != image.YCbCrSubsampleRatio422 || m.Rect != dst.Rect {
		return
	}
	var kr, kb float32
	switch ci.Matrix {
	case 2, 5, 6: // unspecified, BT.470BG, BT.601
		kr, kb = 0.299, 0.114
	case 1:
		kr, kb = 0.2126, 0.0722
	case 4:
		kr, kb = 0.30, 0.11
	case 7:
		kr, kb = 0.212, 0.087
	case 9:
		kr, kb = 0.2627, 0.0593
	default:
		return
	}
	kg := 1 - kr - kb
	crCoef, cbCoef := 2*(1-kr), 2*(1-kb)
	gcr, gcb := kr*(1-kr), kb*(1-kb)
	biasY, rangeY, biasUV, rangeUV := float32(0), float32(255), float32(128), float32(255)
	if !ci.FullRange {
		biasY, rangeY, rangeUV = 16, 219, 224
	}
	level := func(v float32) uint8 { return uint8(0.5 + min(max(v, 0), 1)*255) }
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			yy := (float32(m.Y[m.YOffset(x, y)]) - biasY) / rangeY
			c := m.COffset(x, y)
			cb := (float32(m.Cb[c]) - biasUV) / rangeUV
			cr := (float32(m.Cr[c]) - biasUV) / rangeUV
			o := dst.PixOffset(x, y)
			dst.Pix[o] = level(yy + float32(crCoef*cr))
			dst.Pix[o+1] = level(yy - (2*(float32(gcr*cr)+float32(gcb*cb)))/kg)
			dst.Pix[o+2] = level(yy + float32(cbCoef*cb))
		}
	}
}
