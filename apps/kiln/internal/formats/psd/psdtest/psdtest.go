// Package psdtest writes small .psd files for tests, following Adobe's Photoshop File Formats Specification: RGB or grayscale at 8 or 16 bits, layers with raw or PackBits channels, group markers, Unicode names and a merged composite, with the layer info in the layer and mask section or, as Photoshop writes 16-bit files, in an Lr16 block.
package psdtest

import (
	"bytes"
	"encoding/binary"
	"image"
	"unicode/utf16"
)

// Section divider types, as lsct blocks store them.
const (
	SectionNone    = 0
	SectionOpen    = 1
	SectionClosed  = 2
	SectionDivider = 3
)

// Block is an additional layer information block.
type Block struct {
	Key  string
	Data []byte
}

// Layer is one layer record.
type Layer struct {
	// Name is the Pascal name; Unicode, when set, is written as a luni block.
	Name, Unicode string
	// Left and Top place Image's top left on the canvas.
	Left, Top int
	// Image holds the pixels, non-premultiplied: an *image.NRGBA (8-bit samples) or *image.NRGBA64 (16-bit); nil for an empty layer.
	Image image.Image
	// Opacity is 0 to 255; Fill, when above 0, is written as the iOpa fill opacity.
	Opacity, Fill uint8
	Hidden        bool
	// Blend is the blend key, "norm" when empty.
	Blend string
	// Section is the record's lsct type; SectionNone writes no block.
	Section int
	// RLE compresses the channels with PackBits instead of storing them raw.
	RLE bool
	// NoAlpha leaves out the transparency channel, as Photoshop's background layer does.
	NoAlpha bool
	Blocks  []Block
}

// File is a document to write.
type File struct {
	Width, Height int
	// Depth is 8 or 16 bits per channel.
	Depth int
	Gray  bool
	// Layers run bottom to top; Group writes a group's records.
	Layers []Layer
	// Composite is the merged image, matted against white where it is transparent; nil writes an opaque white one.
	Composite image.Image
	// MergedAlpha writes the layer count negative and the composite's alpha as its first extra channel.
	MergedAlpha bool
	// CompositeRLE compresses the merged image with PackBits.
	CompositeRLE bool
	// Lr16 puts the layer info into an Lr16 block, as Photoshop does for 16-bit documents.
	Lr16 bool
	// NoLayerSection leaves the layer and mask section empty.
	NoLayerSection bool
}

// Group returns a group's records: its divider, the children (bottom to top) and the group record named name.
func Group(name string, hidden bool, opacity uint8, children ...Layer) []Layer {
	out := []Layer{{Name: "</Layer group>", Section: SectionDivider, Opacity: 255}}
	out = append(out, children...)
	return append(out, Layer{Name: name, Section: SectionOpen, Hidden: hidden, Opacity: opacity, Blend: "pass"})
}

type buf struct{ bytes.Buffer }

func (b *buf) u8(v int)  { b.WriteByte(byte(v)) }
func (b *buf) u16(v int) { _ = binary.Write(b, binary.BigEndian, uint16(v)) }
func (b *buf) u32(v int) { _ = binary.Write(b, binary.BigEndian, uint32(v)) }

// sized writes data after its 32-bit length.
func (b *buf) sized(data []byte) {
	b.u32(len(data))
	b.Write(data)
}

func block(b *buf, key string, data []byte) {
	b.WriteString("8BIM")
	b.WriteString(key)
	if len(data)%2 == 1 {
		data = append(data, 0)
	}
	b.sized(data)
}

// samples returns channel c (0-2 colour, 3 alpha) of img as big-endian samples at depth bits; colour is the red channel for gray.
func samples(img image.Image, c, depth int) []byte {
	r := img.Bounds()
	var out []byte
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			var v uint16
			switch m := img.(type) {
			case *image.NRGBA:
				v = uint16(m.Pix[m.PixOffset(x, y)+c]) * 257
			case *image.NRGBA64:
				o := m.PixOffset(x, y) + 2*c
				v = uint16(m.Pix[o])<<8 | uint16(m.Pix[o+1])
			default:
				panic("psdtest: images must be *image.NRGBA or *image.NRGBA64")
			}
			if depth == 8 {
				out = append(out, byte(v>>8))
			} else {
				out = append(out, byte(v>>8), byte(v))
			}
		}
	}
	return out
}

// PackBits compresses one row.
func PackBits(row []byte) []byte {
	var out []byte
	for i := 0; i < len(row); {
		run := 1
		for i+run < len(row) && run < 128 && row[i+run] == row[i] {
			run++
		}
		if run >= 2 {
			out = append(out, byte(int8(1-run)), row[i])
			i += run
			continue
		}
		j := i + 1
		for j < len(row) && j-i < 128 && !(j+1 < len(row) && row[j] == row[j+1]) {
			j++
		}
		out = append(out, byte(j-i-1))
		out = append(out, row[i:j]...)
		i = j
	}
	return out
}

// planes writes channels compressed: their compression, then raw samples or run lengths for every row of every channel followed by the rows.
func planes(chans [][]byte, rowBytes int, rle bool) []byte {
	var b buf
	if !rle {
		b.u16(0)
		for _, c := range chans {
			b.Write(c)
		}
		return b.Bytes()
	}
	b.u16(1)
	var rows [][]byte
	for _, c := range chans {
		for o := 0; o < len(c); o += rowBytes {
			rows = append(rows, PackBits(c[o:o+rowBytes]))
		}
	}
	for _, r := range rows {
		b.u16(len(r))
	}
	for _, r := range rows {
		b.Write(r)
	}
	return b.Bytes()
}

// Encode writes f.
func Encode(f File) []byte {
	depth := f.Depth
	if depth == 0 {
		depth = 8
	}
	colors := 3
	if f.Gray {
		colors = 1
	}
	channels := colors
	if f.MergedAlpha {
		channels++
	}
	var b buf
	b.WriteString("8BPS")
	b.u16(1)
	b.Write(make([]byte, 6))
	b.u16(channels)
	b.u32(f.Height)
	b.u32(f.Width)
	b.u16(depth)
	mode := 3
	if f.Gray {
		mode = 1
	}
	b.u16(mode)
	b.u32(0) // colour mode data
	b.u32(0) // image resources

	var lm buf
	if !f.NoLayerSection {
		info := layerInfo(f, depth, colors)
		if f.Lr16 {
			lm.u32(0)
			lm.u32(0) // global mask
			block(&lm, "Lr16", info)
		} else {
			if len(info)%2 == 1 {
				info = append(info, 0)
			}
			lm.sized(info)
			lm.u32(0)
		}
	}
	b.sized(lm.Bytes())

	comp := f.Composite
	if comp == nil {
		white := image.NewNRGBA(image.Rect(0, 0, f.Width, f.Height))
		for i := range white.Pix {
			white.Pix[i] = 255
		}
		comp = white
	}
	var chans [][]byte
	for c := range channels {
		if c == colors {
			c = 3
		}
		chans = append(chans, samples(comp, c, depth))
	}
	b.Write(planes(chans, f.Width*depth/8, f.CompositeRLE))
	return b.Bytes()
}

func layerInfo(f File, depth, colors int) []byte {
	var rec, data buf
	n := len(f.Layers)
	if f.MergedAlpha {
		n = -n
	}
	rec.u16(n)
	for _, l := range f.Layers {
		var w, h int
		if l.Image != nil {
			w, h = l.Image.Bounds().Dx(), l.Image.Bounds().Dy()
		}
		ids := []int{}
		if !l.NoAlpha {
			ids = append(ids, -1)
		}
		for c := range colors {
			ids = append(ids, c)
		}
		rowBytes := w * depth / 8
		var chData [][]byte
		for _, id := range ids {
			var s []byte
			if l.Image != nil {
				c := id
				if id == -1 {
					c = 3
				}
				s = samples(l.Image, c, depth)
			}
			chData = append(chData, planes([][]byte{s}, rowBytes, l.RLE && w > 0))
		}
		rec.u32(l.Top)
		rec.u32(l.Left)
		rec.u32(l.Top + h)
		rec.u32(l.Left + w)
		rec.u16(len(ids))
		for i, id := range ids {
			rec.u16(id)
			rec.u32(len(chData[i]))
			data.Write(chData[i])
		}
		rec.WriteString("8BIM")
		blend := l.Blend
		if blend == "" {
			blend = "norm"
		}
		rec.WriteString(blend)
		rec.u8(int(l.Opacity))
		rec.u8(0)
		flags := 8
		if l.Hidden {
			flags |= 2
		}
		rec.u8(flags)
		rec.u8(0)
		var extra buf
		extra.u32(0) // mask
		extra.u32(0) // blending ranges
		name := []byte(l.Name)
		extra.u8(len(name))
		extra.Write(name)
		for (1+len(name))%4 != 0 {
			extra.u8(0)
			name = append(name, 0)
		}
		if l.Unicode != "" {
			var u buf
			units := utf16.Encode([]rune(l.Unicode))
			u.u32(len(units))
			for _, c := range units {
				u.u16(int(c))
			}
			block(&extra, "luni", u.Bytes())
		}
		if l.Section != SectionNone {
			var s buf
			s.u32(l.Section)
			block(&extra, "lsct", s.Bytes())
		}
		if l.Fill > 0 {
			block(&extra, "iOpa", []byte{l.Fill, 0, 0, 0})
		}
		for _, bl := range l.Blocks {
			block(&extra, bl.Key, bl.Data)
		}
		rec.sized(extra.Bytes())
	}
	rec.Write(data.Bytes())
	return rec.Bytes()
}
