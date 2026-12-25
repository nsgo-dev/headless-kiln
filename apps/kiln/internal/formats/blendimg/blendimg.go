// Package blendimg decodes the image files Blender reads that neither the image package nor NSGo Game decodes: DPX, Cineon, SGI IRIS and AVIF. Each gives the values Blender reads from it, which were measured from Blender's own output: DPX and IRIS codes as they are stored, whatever the file says of their transfer, Cineon's printing densities converted as Blender converts them, and AVIF's straight colour.
package blendimg

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
)

// Picture is a decoded image: Image holds an 8-bit or 16-bit integer one as the file stores it, else Image is nil and Float holds W*H RGBA values, top row first.
type Picture struct {
	Image image.Image
	W, H  int
	Float []float32
}

// Decode decodes data as a DPX, Cineon, IRIS or AVIF file. It returns false when data is none of them.
func Decode(data []byte) (Picture, bool, error) {
	switch {
	case len(data) >= 4 && (string(data[:4]) == "SDPX" || string(data[:4]) == "XPDS"):
		p, err := decodeDPX(data)
		return p, true, err
	case len(data) >= 4 && (binary.BigEndian.Uint32(data) == cineonMagic || binary.LittleEndian.Uint32(data) == cineonMagic):
		p, err := decodeCineon(data)
		return p, true, err
	case len(data) >= 2 && binary.BigEndian.Uint16(data) == irisMagic:
		p, err := decodeIRIS(data)
		return p, true, err
	case isAVIF(data):
		p, err := decodeAVIF(data)
		return p, true, err
	}
	return Picture{}, false, nil
}

// maxPixels bounds the size a header may claim, so a corrupt one cannot ask for gigabytes.
const maxPixels = 1 << 28

func checkSize(w, h int) error {
	if w <= 0 || h <= 0 || w > maxPixels/h {
		return fmt.Errorf("the image is %dx%d", w, h)
	}
	return nil
}

var errTruncated = errors.New("the image data is truncated")

// words reads n 32-bit words from data at off in byte order bo.
func words(data []byte, off, n int, bo binary.ByteOrder) ([]uint32, error) {
	if off < 0 || n < 0 || off+4*n > len(data) {
		return nil, errTruncated
	}
	out := make([]uint32, n)
	for i := range out {
		out[i] = bo.Uint32(data[off+4*i:])
	}
	return out, nil
}

// unpackLSB returns n values of the given bits packed into ws from each word's least significant bit up, a value running on into the next word, as DPX packs 10-bit and 12-bit codes with no fill.
func unpackLSB(ws []uint32, n, bits int) []uint32 {
	out := make([]uint32, n)
	mask := uint64(1)<<bits - 1
	for i := range out {
		bit := i * bits
		w := bit / 32
		v := uint64(ws[w])
		if w+1 < len(ws) {
			v |= uint64(ws[w+1]) << 32
		}
		out[i] = uint32(v >> (bit % 32) & mask)
	}
	return out
}

// floatPicture puts rows of n-channel codes, divided by top, into an RGBA picture: one channel as grey, three with an opaque alpha.
func floatPicture(w, h, n int, codes []uint32, top float32) Picture {
	p := Picture{W: w, H: h, Float: make([]float32, w*h*4)}
	for i := range w * h {
		c := codes[i*n : i*n+n]
		o := p.Float[i*4 : i*4+4]
		switch n {
		case 1:
			v := float32(c[0]) / top
			o[0], o[1], o[2], o[3] = v, v, v, 1
		case 3:
			o[0], o[1], o[2], o[3] = float32(c[0])/top, float32(c[1])/top, float32(c[2])/top, 1
		default:
			o[0], o[1], o[2], o[3] = float32(c[0])/top, float32(c[1])/top, float32(c[2])/top, float32(c[3])/top
		}
	}
	return p
}

// bytePicture puts rows of n-channel bytes into an *image.NRGBA: one channel as grey, two as grey and alpha, three with an opaque alpha.
func bytePicture(w, h, n int, codes []uint32) Picture {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		c := codes[i*n : i*n+n]
		o := img.Pix[i*4 : i*4+4]
		switch n {
		case 1:
			o[0], o[1], o[2], o[3] = uint8(c[0]), uint8(c[0]), uint8(c[0]), 255
		case 2:
			o[0], o[1], o[2], o[3] = uint8(c[0]), uint8(c[0]), uint8(c[0]), uint8(c[1])
		case 3:
			o[0], o[1], o[2], o[3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), 255
		default:
			o[0], o[1], o[2], o[3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), uint8(c[3])
		}
	}
	return Picture{Image: img, W: w, H: h}
}

// ---- DPX ----

// decodeDPX decodes the first image element of a DPX file (SMPTE 268M) of luma, RGB or RGBA codes of 8, 10, 12 or 16 bits, packed or filled, in either byte order. Blender reads the codes as they are, scaled to [0, 1], whatever transfer the file names, and draws the rows from the top whatever its orientation, so kiln does too.
func decodeDPX(data []byte) (Picture, error) {
	if len(data) < 832 {
		return Picture{}, errors.New("the DPX header is truncated")
	}
	var bo binary.ByteOrder = binary.BigEndian
	if string(data[:4]) == "XPDS" {
		bo = binary.LittleEndian
	}
	w, h := int(bo.Uint32(data[772:])), int(bo.Uint32(data[776:]))
	if err := checkSize(w, h); err != nil {
		return Picture{}, fmt.Errorf("DPX: %w", err)
	}
	// The first image element: its descriptor, bit size, packing, encoding, data offset and end-of-line padding.
	el := data[780:]
	desc, bits := el[20], int(el[23])
	packing, encoding := bo.Uint16(el[24:]), bo.Uint16(el[26:])
	off, eol := int(bo.Uint32(el[28:])), bo.Uint32(el[32:])
	if off == 0 || off == math.MaxUint32 || off >= len(data) {
		off = int(bo.Uint32(data[4:]))
	}
	n := map[uint8]int{6: 1, 50: 3, 51: 4}[desc]
	switch {
	case n == 0:
		return Picture{}, fmt.Errorf("DPX: the image element's descriptor %d is not luma, RGB or RGBA", desc)
	case encoding != 0:
		return Picture{}, errors.New("DPX: the image element is run-length encoded")
	case packing > 2:
		return Picture{}, fmt.Errorf("DPX: the packing %d is not 0, 1 or 2", packing)
	}
	pad := 0
	if eol != 0 && eol != math.MaxUint32 {
		pad = int(eol)
	}
	// Rows of 8-bit and 16-bit codes, and of 12-bit ones filled into 16-bit words, follow each other with no fill, as Blender writes them; rows of 10-bit and packed 12-bit codes start on a 32-bit word.
	rowCodes := w * n
	codes := make([]uint32, 0, rowCodes*h)
	p := off
	for range h {
		var row []uint32
		switch {
		case bits == 8:
			if p+rowCodes > len(data) {
				return Picture{}, fmt.Errorf("DPX: %w", errTruncated)
			}
			row = make([]uint32, rowCodes)
			for i := range row {
				row[i] = uint32(data[p+i])
			}
			p += rowCodes
		case bits == 16 || bits == 12 && packing != 0:
			if p+2*rowCodes > len(data) {
				return Picture{}, fmt.Errorf("DPX: %w", errTruncated)
			}
			row = make([]uint32, rowCodes)
			for i := range row {
				v := uint32(bo.Uint16(data[p+2*i:]))
				if bits == 12 {
					// Filled method A keeps the code in the word's top 12 bits, method B in its bottom 12.
					if packing == 1 {
						v >>= 4
					}
					v &= 0xfff
				}
				row[i] = v
			}
			p += 2 * rowCodes
		case bits == 10 && packing != 0:
			// Three codes a 32-bit word: method A leaves its two spare bits at the bottom, method B at the top.
			nw := (rowCodes + 2) / 3
			ws, err := words(data, p, nw, bo)
			if err != nil {
				return Picture{}, fmt.Errorf("DPX: %w", err)
			}
			shift := [3]uint{22, 12, 2}
			if packing == 2 {
				shift = [3]uint{20, 10, 0}
			}
			row = make([]uint32, 0, 3*nw)
			for _, wd := range ws {
				row = append(row, wd>>shift[0]&0x3ff, wd>>shift[1]&0x3ff, wd>>shift[2]&0x3ff)
			}
			row = row[:rowCodes]
			p += 4 * nw
		case bits == 10 || bits == 12:
			nw := (rowCodes*bits + 31) / 32
			ws, err := words(data, p, nw, bo)
			if err != nil {
				return Picture{}, fmt.Errorf("DPX: %w", err)
			}
			row = unpackLSB(ws, rowCodes, bits)
			p += 4 * nw
		default:
			return Picture{}, fmt.Errorf("DPX: the bit size %d is not 8, 10, 12 or 16", bits)
		}
		codes = append(codes, row...)
		p += pad
	}
	if bits == 8 {
		return bytePicture(w, h, n, codes), nil
	}
	return floatPicture(w, h, n, codes, float32(uint32(1)<<bits-1)), nil
}

// ---- Cineon ----

const cineonMagic = 0x802A5FD7

// Cineon's printing densities, as Blender converts them: a code of cineonBlack is black and one of cineonWhite white, a step of cineonGamma's negative film gamma.
const (
	cineonBlack = 95
	cineonWhite = 685
	cineonGamma = 0.6
	// cineonDensity is the density of the largest 10-bit code, which Blender takes when the first channel's maximum quantity is not a number.
	cineonDensity = 2.048
)

// decodeCineon decodes a Kodak Cineon file of three 10-bit channels filled three to a 32-bit word, in either byte order, as Blender reads it, which was measured from Blender's output: each code's density, the first channel's maximum quantity over 1023 per step, becomes linear light with the Cineon convention (10^((code - 685)·step/0.6) less the same at 95, scaled so 685 is one), clamped to [0, 1], rounded to a 10-bit code and decoded from sRGB. Blender reads the rows from the top whatever the file's orientation.
func decodeCineon(data []byte) (Picture, error) {
	if len(data) < 712 {
		return Picture{}, errors.New("the Cineon header is truncated")
	}
	var bo binary.ByteOrder = binary.BigEndian
	if binary.BigEndian.Uint32(data) != cineonMagic {
		bo = binary.LittleEndian
	}
	off := int(bo.Uint32(data[4:]))
	nch := int(data[193])
	ch := data[196:]
	bits := int(ch[2])
	w, h := int(bo.Uint32(ch[4:])), int(bo.Uint32(ch[8:]))
	maxq := float64(math.Float32frombits(bo.Uint32(ch[24:])))
	packing := data[681]
	if err := checkSize(w, h); err != nil {
		return Picture{}, fmt.Errorf("Cineon: %w", err)
	}
	if nch != 3 || bits != 10 || packing != 5 {
		return Picture{}, fmt.Errorf("Cineon: %d channels of %d bits with packing %d are not three 10-bit channels filled three to a word", nch, bits, packing)
	}
	if math.IsNaN(maxq) || math.IsInf(maxq, 0) {
		maxq = cineonDensity
	}
	// lut holds the value Blender reads for each code.
	var lut [1024]float32
	k := maxq / 1023 / cineonGamma
	black := math.Pow(10, (cineonBlack-cineonWhite)*k)
	for c := range lut {
		v := (math.Pow(10, float64(c-cineonWhite)*k) - black) / (1 - black)
		if !(v > 0) {
			v = 0
		}
		q := math.Round(min(v, 1) * 1023)
		lut[c] = srgbToLinear(float32(q / 1023))
	}
	// Each pixel's three codes fill one word.
	p := Picture{W: w, H: h, Float: make([]float32, w*h*4)}
	for y := range h {
		ws, err := words(data, off+4*w*y, w, bo)
		if err != nil {
			return Picture{}, fmt.Errorf("Cineon: %w", err)
		}
		row := make([]uint32, 0, 3*w)
		for _, wd := range ws {
			row = append(row, wd>>22&0x3ff, wd>>12&0x3ff, wd>>2&0x3ff)
		}
		for x := range w {
			o := p.Float[(y*w+x)*4:]
			o[0], o[1], o[2], o[3] = lut[row[3*x]], lut[row[3*x+1]], lut[row[3*x+2]], 1
		}
	}
	return p, nil
}

// srgbToLinear decodes an sRGB value.
func srgbToLinear(v float32) float32 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow((float64(v)+0.055)/1.055, 2.4))
}

// ---- IRIS ----

const irisMagic = 474

// decodeIRIS decodes an SGI IRIS image (.rgb, .sgi, .bw) of one to four channels of 8 or 16 bits, stored verbatim or run-length encoded: one channel as grey, two as grey and alpha, three as RGB and four as RGBA, further channels left out. IRIS stores the rows from the bottom.
func decodeIRIS(data []byte) (Picture, error) {
	if len(data) < 512 {
		return Picture{}, errors.New("the IRIS header is truncated")
	}
	be := binary.BigEndian
	storage, bpc, dim := data[2], int(data[3]), be.Uint16(data[4:])
	w, h, z := int(be.Uint16(data[6:])), int(be.Uint16(data[8:])), int(be.Uint16(data[10:]))
	switch dim {
	case 1:
		h, z = 1, 1
	case 2:
		z = 1
	}
	if err := checkSize(w, h); err != nil {
		return Picture{}, fmt.Errorf("IRIS: %w", err)
	}
	if bpc != 1 && bpc != 2 || storage > 1 || z < 1 {
		return Picture{}, fmt.Errorf("IRIS: %d bytes a channel in storage %d is not 8 or 16 bits, verbatim or run-length encoded", bpc, storage)
	}
	n := min(z, 4)
	codes := make([]uint32, w*h*n)
	// A run-length encoded image starts with the offset of each row of each channel, from the bottom.
	var starts []uint32
	if storage == 1 {
		var err error
		if starts, err = words(data, 512, h*z, be); err != nil {
			return Picture{}, fmt.Errorf("IRIS: %w", err)
		}
	}
	read := func(p int) (uint32, bool) {
		if p+bpc > len(data) {
			return 0, false
		}
		if bpc == 1 {
			return uint32(data[p]), true
		}
		return uint32(be.Uint16(data[p:])), true
	}
	for c := range n {
		for y := range h {
			out := codes[(h-1-y)*w*n:]
			x := 0
			put := func(v uint32) {
				if x < w {
					out[x*n+c] = v
				}
				x++
			}
			if storage == 0 {
				p := 512 + ((c*h+y)*w)*bpc
				for range w {
					v, ok := read(p)
					if !ok {
						return Picture{}, fmt.Errorf("IRIS: %w", errTruncated)
					}
					put(v)
					p += bpc
				}
				continue
			}
			p := int(starts[c*h+y])
			for x < w {
				ctl, ok := read(p)
				if !ok {
					return Picture{}, fmt.Errorf("IRIS: %w", errTruncated)
				}
				p += bpc
				count := int(ctl & 0x7f)
				if count == 0 {
					break
				}
				if ctl&0x80 != 0 {
					for range count {
						v, ok := read(p)
						if !ok {
							return Picture{}, fmt.Errorf("IRIS: %w", errTruncated)
						}
						put(v)
						p += bpc
					}
					continue
				}
				v, ok := read(p)
				if !ok {
					return Picture{}, fmt.Errorf("IRIS: %w", errTruncated)
				}
				p += bpc
				for range count {
					put(v)
				}
			}
		}
	}
	if bpc == 1 {
		return bytePicture(w, h, n, codes), nil
	}
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for i := range w * h {
		c := codes[i*n : i*n+n]
		var r, g, b, a uint32 = c[0], c[0], c[0], 0xffff
		switch n {
		case 2:
			a = c[1]
		case 3:
			g, b = c[1], c[2]
		case 4:
			g, b, a = c[1], c[2], c[3]
		}
		o := img.Pix[i*8:]
		be.PutUint16(o, uint16(r))
		be.PutUint16(o[2:], uint16(g))
		be.PutUint16(o[4:], uint16(b))
		be.PutUint16(o[6:], uint16(a))
	}
	return Picture{Image: img, W: w, H: h}, nil
}
