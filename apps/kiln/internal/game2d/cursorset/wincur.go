package cursorset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
)

// CUR encodes images as a Windows .cur: the ICO container with resource type 2, each directory entry carrying its image's hotspot in place of the ICO planes and bit count. The layout is ICONDIR and ICONDIRENTRY from Microsoft's "Icons" documentation (learn.microsoft.com/en-us/previous-versions/ms997538(v=msdn.10)), with the hotspot fields as the .cur variant documents them (en.wikipedia.org/wiki/ICO_(file_format)).
//
// Every entry is a 32-bit BGRA device-independent bitmap (BITMAPINFOHEADER, height doubled for the AND mask, rows bottom up) with straight alpha and a 1-bit AND mask set where a pixel is fully transparent. Windows Vista and later also accept PNG-compressed entries, but the bitmap form loads in every Windows version, in Wine and SDL, and in the cursor editors that read .cur, so kiln writes that.
func CUR(imgs []*image.NRGBA, hots []image.Point) ([]byte, error) {
	if len(imgs) == 0 || len(imgs) != len(hots) {
		return nil, errors.New("cur: want one hotspot per image")
	}
	for i, img := range imgs {
		if hot := hots[i]; !hot.In(image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy())) {
			return nil, fmt.Errorf("cur: hotspot %v lies outside image %d's %dx%d", hot, i, img.Rect.Dx(), img.Rect.Dy())
		}
	}
	return container("cur", resCursor, imgs, func(i int) [2]uint16 { return [2]uint16{uint16(hots[i].X), uint16(hots[i].Y)} })
}

// ICO encodes images as a Windows .ico, the same container as CUR with resource type 1 and each directory entry's planes (1) and bit count (32) where a cursor keeps its hotspot. Entries are the same 32-bit BGRA bitmaps with an AND mask, which every Windows version and icon editor reads.
func ICO(imgs []*image.NRGBA) ([]byte, error) {
	if len(imgs) == 0 {
		return nil, errors.New("ico: no image")
	}
	return container("ico", resIcon, imgs, func(int) [2]uint16 { return [2]uint16{1, 32} })
}

// Resource types in an ICONDIR.
const (
	resIcon   = 1
	resCursor = 2
)

// container writes an ICONDIR of resource type kind, one entry per image with fields after its size bytes, and each image's bitmap.
func container(name string, kind uint16, imgs []*image.NRGBA, fields func(i int) [2]uint16) ([]byte, error) {
	var dir, body bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&dir, le, [3]uint16{0, kind, uint16(len(imgs))})
	offset := 6 + 16*len(imgs)
	for i, img := range imgs {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		if w < 1 || h < 1 || w > MaxPixels || h > MaxPixels {
			return nil, fmt.Errorf("%s: image %d is %dx%d, outside 1 to %d pixels", name, i, w, h, MaxPixels)
		}
		dib := bitmap(img)
		// A width or height of 256 is stored as 0.
		dir.Write([]byte{byte(w), byte(h), 0, 0})
		_ = binary.Write(&dir, le, fields(i))
		_ = binary.Write(&dir, le, [2]uint32{uint32(len(dib)), uint32(offset + body.Len())})
		body.Write(dib)
	}
	return append(dir.Bytes(), body.Bytes()...), nil
}

// maskStride is the bytes in one AND mask row, padded to 32 bits.
func maskStride(w int) int { return (w + 31) / 32 * 4 }

// bitmap is img as a cursor entry's DIB: header, BGRA rows and AND mask, all bottom up.
func bitmap(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ms := maskStride(w)
	var b bytes.Buffer
	le := binary.LittleEndian
	// BITMAPINFOHEADER: size, width, height (XOR and AND halves), planes, bit count, BI_RGB, image size, resolution, palette.
	_ = binary.Write(&b, le, struct {
		Size          uint32
		Width, Height int32
		Planes, Bits  uint16
		Compression   uint32
		ImageSize     uint32
		XPPM, YPPM    int32
		Used, Imp     uint32
	}{40, int32(w), int32(2 * h), 1, 32, 0, uint32(w*h*4 + ms*h), 0, 0, 0, 0})
	mask := make([]byte, ms*h)
	for row := range h {
		y := h - 1 - row
		for x := range w {
			o := img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y)
			p := img.Pix[o : o+4]
			b.Write([]byte{p[2], p[1], p[0], p[3]})
			if p[3] == 0 {
				mask[row*ms+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	b.Write(mask)
	return b.Bytes()
}

// CurEntry is one image read back from a .cur.
type CurEntry struct {
	Width, Height int
	Hotspot       image.Point
	Image         *image.NRGBA
	// MaskOK reports whether the AND mask marks exactly the fully transparent pixels.
	MaskOK bool
}

// ParseCUR reads a .cur that CUR wrote.
func ParseCUR(data []byte) ([]CurEntry, error) { return parse("cur", resCursor, data) }

// ParseICO reads an .ico that ICO wrote; an entry's Hotspot holds its planes and bit count.
func ParseICO(data []byte) ([]CurEntry, error) { return parse("ico", resIcon, data) }

func parse(name string, kind uint16, data []byte) ([]CurEntry, error) {
	le := binary.LittleEndian
	if len(data) < 6 || le.Uint16(data) != 0 || le.Uint16(data[2:]) != kind {
		return nil, fmt.Errorf("%s: not a %s file", name, name)
	}
	n := int(le.Uint16(data[4:]))
	if len(data) < 6+16*n {
		return nil, fmt.Errorf("%s: truncated directory", name)
	}
	out := make([]CurEntry, n)
	for i := range n {
		e := data[6+16*i:]
		w, h := int(e[0]), int(e[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		size, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if off+size > len(data) || size < 40 {
			return nil, fmt.Errorf("%s: entry %d runs past the file", name, i)
		}
		dib := data[off : off+size]
		if le.Uint32(dib) != 40 || int(int32(le.Uint32(dib[4:]))) != w || int(int32(le.Uint32(dib[8:]))) != 2*h || le.Uint16(dib[14:]) != 32 || le.Uint32(dib[16:]) != 0 {
			return nil, fmt.Errorf("%s: entry %d is not a %dx%d 32-bit BI_RGB bitmap", name, i, w, h)
		}
		ms := maskStride(w)
		if len(dib) != 40+w*h*4+ms*h {
			return nil, fmt.Errorf("%s: entry %d is %d bytes, want %d", name, i, len(dib), 40+w*h*4+ms*h)
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		px, mask := dib[40:40+w*h*4], dib[40+w*h*4:]
		ok := true
		for row := range h {
			y := h - 1 - row
			for x := range w {
				s := px[(row*w+x)*4:]
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = s[2], s[1], s[0], s[3]
				if (mask[row*ms+x/8]&(0x80>>(x%8)) != 0) != (s[3] == 0) {
					ok = false
				}
			}
		}
		out[i] = CurEntry{Width: w, Height: h, Hotspot: image.Pt(int(le.Uint16(e[4:])), int(le.Uint16(e[6:]))), Image: img, MaskOK: ok}
	}
	return out, nil
}

// aniIcon is the anih flag marking frames stored as icon or cursor files rather than raw bitmaps.
const aniIcon = 1

// ANI encodes an animated Windows cursor: a RIFF form of type ACON holding an anih header, then a LIST of type fram with one icon chunk per frame, each a whole .cur file. Every frame shows for rate jiffies (sixtieths of a second) in order, so there is no rate or seq chunk. The layout follows the ANI description in Microsoft's Multimedia Programming Interface and Data Specifications 1.0 RIFF chapter, as summarised at en.wikipedia.org/wiki/ANI_(file_format); anih is ANIHEADER: cbSize (36), nFrames, nSteps, iWidth, iHeight, iBitCount, nPlanes (0 when frames are icons), iDispRate and bfAttributes.
func ANI(frames [][]byte, rate int) []byte {
	le := binary.LittleEndian
	chunk := func(b *bytes.Buffer, id string, data []byte) {
		b.WriteString(id)
		_ = binary.Write(b, le, uint32(len(data)))
		b.Write(data)
		if len(data)%2 == 1 {
			b.WriteByte(0)
		}
	}
	var anih bytes.Buffer
	_ = binary.Write(&anih, le, [9]uint32{36, uint32(len(frames)), uint32(len(frames)), 0, 0, 0, 0, uint32(rate), aniIcon})
	var fram bytes.Buffer
	fram.WriteString("fram")
	for _, f := range frames {
		chunk(&fram, "icon", f)
	}
	var form bytes.Buffer
	form.WriteString("ACON")
	chunk(&form, "anih", anih.Bytes())
	chunk(&form, "LIST", fram.Bytes())
	var out bytes.Buffer
	chunk(&out, "RIFF", form.Bytes())
	return out.Bytes()
}

// AniFile is an .ani read back: its header fields and each frame's .cur bytes.
type AniFile struct {
	Frames, Steps, Rate, Flags int
	Icons                      [][]byte
}

// ParseANI reads an .ani that ANI wrote, checking every chunk's size against its parent.
func ParseANI(data []byte) (*AniFile, error) {
	le := binary.LittleEndian
	type chunk struct {
		id   string
		data []byte
	}
	walk := func(b []byte) ([]chunk, error) {
		var out []chunk
		for len(b) > 0 {
			if len(b) < 8 {
				return nil, errors.New("ani: truncated chunk header")
			}
			n := int(le.Uint32(b[4:]))
			if 8+n > len(b) {
				return nil, fmt.Errorf("ani: chunk %q runs past its parent", b[:4])
			}
			out = append(out, chunk{string(b[:4]), b[8 : 8+n]})
			b = b[8+n+n%2:]
		}
		return out, nil
	}
	top, err := walk(data)
	if err != nil {
		return nil, err
	}
	if len(top) != 1 || top[0].id != "RIFF" || len(top[0].data) < 4 || string(top[0].data[:4]) != "ACON" {
		return nil, errors.New("ani: not a RIFF ACON file")
	}
	sub, err := walk(top[0].data[4:])
	if err != nil {
		return nil, err
	}
	a := &AniFile{}
	seenHeader := false
	for _, c := range sub {
		switch {
		case c.id == "anih":
			if len(c.data) != 36 || le.Uint32(c.data) != 36 {
				return nil, errors.New("ani: anih is not 36 bytes")
			}
			a.Frames, a.Steps = int(le.Uint32(c.data[4:])), int(le.Uint32(c.data[8:]))
			a.Rate, a.Flags = int(le.Uint32(c.data[28:])), int(le.Uint32(c.data[32:]))
			seenHeader = true
		case c.id == "LIST" && len(c.data) >= 4 && string(c.data[:4]) == "fram":
			icons, err := walk(c.data[4:])
			if err != nil {
				return nil, err
			}
			for _, ic := range icons {
				if ic.id != "icon" {
					return nil, fmt.Errorf("ani: unexpected %q chunk among the frames", ic.id)
				}
				a.Icons = append(a.Icons, ic.data)
			}
		}
	}
	if !seenHeader {
		return nil, errors.New("ani: no anih chunk")
	}
	return a, nil
}
