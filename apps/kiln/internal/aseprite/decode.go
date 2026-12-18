package aseprite

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
)

// Chunk types.
const (
	chunkOldPalette4  = 0x0004
	chunkOldPalette11 = 0x0011
	chunkLayer        = 0x2004
	chunkCel          = 0x2005
	chunkCelExtra     = 0x2006
	chunkColorProfile = 0x2007
	chunkExternal     = 0x2008
	chunkMask         = 0x2016
	chunkPath         = 0x2017
	chunkTags         = 0x2018
	chunkPalette      = 0x2019
	chunkUserData     = 0x2020
	chunkSlice        = 0x2022
	chunkTileset      = 0x2023
)

const (
	fileMagic  = 0xA5E0
	frameMagic = 0xF1FA
	headerSize = 128
	// maxPixels bounds the pixels of any one decoded image (canvas, cel or tileset), so a malformed size cannot ask for gigabytes.
	maxPixels = 1 << 26
	// maxPropertyDepth is the nesting the specification allows inside property vectors and maps.
	maxPropertyDepth = 128
)

// ErrFormat is wrapped by every error about a malformed file.
var ErrFormat = errors.New("aseprite: malformed file")

func formatErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(format, args...))
}

// reader reads little-endian fields from a byte slice, remembering the first read past its end.
type reader struct {
	b   []byte
	off int
	err error
}

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || n > len(r.b)-r.off {
		r.err = formatErr("truncated at byte %d", r.off)
		return false
	}
	return true
}

func (r *reader) bytes(n int) []byte {
	if !r.need(n) {
		return nil
	}
	b := r.b[r.off : r.off+n]
	r.off += n
	return b
}

func (r *reader) skip(n int) { r.bytes(n) }

func (r *reader) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.off]
	r.off++
	return v
}

func (r *reader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.off:])
	r.off += 2
	return v
}

func (r *reader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.off:])
	r.off += 4
	return v
}

func (r *reader) i16() int { return int(int16(r.u16())) }
func (r *reader) i32() int { return int(int32(r.u32())) }
func (r *reader) str() string {
	n := int(r.u16())
	return string(r.bytes(n))
}

// Decode parses an .aseprite file. Every malformed or truncated input returns an error wrapping ErrFormat; features the specification marks as never used (path chunks) or that Kiln does not need (cel extras, colour profiles, external files, masks) are skipped.
func Decode(data []byte) (*File, error) {
	r := &reader{b: data}
	r.u32() // file size, which some writers get wrong; the frames' sizes are trusted instead
	if magic := r.u16(); r.err == nil && magic != fileMagic {
		return nil, formatErr("magic number %#04x, want %#04x", magic, fileMagic)
	}
	frames := int(r.u16())
	f := &File{Width: int(r.u16()), Height: int(r.u16()), Mode: Mode(r.u16())}
	f.Flags = r.u32()
	speed := int(r.u16())
	r.skip(8)
	f.TransparentIndex = r.u8()
	r.skip(3)
	r.u16() // number of colours, which the palette chunks give again
	f.PixelWidth, f.PixelHeight = r.u8(), r.u8()
	f.GridX, f.GridY = r.i16(), r.i16()
	f.GridWidth, f.GridHeight = int(r.u16()), int(r.u16())
	r.skip(84)
	if r.err != nil {
		return nil, r.err
	}
	switch f.Mode {
	case ModeRGBA, ModeGrayscale, ModeIndexed:
	default:
		return nil, formatErr("colour depth %d, want 32, 16 or 8", int(f.Mode))
	}
	if f.Width < 1 || f.Height < 1 || f.Width*f.Height > maxPixels {
		return nil, formatErr("canvas %dx%d", f.Width, f.Height)
	}
	d := &decoder{f: f, newPalette: false}
	for i := range frames {
		if err := d.frame(r, i, speed); err != nil {
			return nil, fmt.Errorf("frame %d: %w", i, err)
		}
	}
	if !d.newPalette && d.oldPalette != nil {
		f.Palette = d.oldPalette
	}
	if err := f.validate(); err != nil {
		return nil, err
	}
	return f, nil
}

// decoder holds what chunks refer back to: the object the next user data chunk belongs to.
type decoder struct {
	f          *File
	newPalette bool
	oldPalette []color.NRGBA
	// ud is where the next user data chunk goes, nil when nothing takes one.
	ud *UserData
	// tagUD counts the tags of the last tags chunk still waiting for their user data.
	tagUD, tagNext int
}

func (d *decoder) frame(r *reader, index, speed int) error {
	start := r.off
	size := int(r.u32())
	magic := r.u16()
	oldChunks := int(r.u16())
	duration := int(r.u16())
	r.skip(2)
	newChunks := int(r.u32())
	if r.err != nil {
		return r.err
	}
	if magic != frameMagic {
		return formatErr("frame magic %#04x, want %#04x", magic, frameMagic)
	}
	if size < 16 || size > len(r.b)-start {
		return formatErr("frame size %d at byte %d", size, start)
	}
	chunks := oldChunks
	if newChunks != 0 {
		chunks = newChunks
	}
	if duration == 0 {
		duration = speed
	}
	d.f.Frames = append(d.f.Frames, Frame{Duration: duration})
	fr := &reader{b: r.b[:start+size], off: r.off}
	for c := 0; c < chunks; c++ {
		if err := d.chunk(fr, index); err != nil {
			return err
		}
	}
	r.off = start + size
	return nil
}

func (d *decoder) chunk(r *reader, frame int) error {
	start := r.off
	size := int(r.u32())
	typ := r.u16()
	if r.err != nil {
		return r.err
	}
	if size < 6 || size > len(r.b)-start {
		return formatErr("chunk %#04x size %d at byte %d", typ, size, start)
	}
	cr := &reader{b: r.b[:start+size], off: r.off}
	var err error
	if typ != chunkUserData {
		d.ud, d.tagUD = nil, 0
	}
	switch typ {
	case chunkOldPalette4, chunkOldPalette11:
		d.oldPalette, err = oldPalette(cr, d.oldPalette, typ == chunkOldPalette11)
		if err == nil && frame == 0 {
			d.ud = &d.f.UserData
		}
	case chunkPalette:
		err = d.palette(cr)
		if err == nil && frame == 0 {
			d.ud = &d.f.UserData
		}
	case chunkLayer:
		err = d.layer(cr)
	case chunkCel:
		err = d.cel(cr, frame)
	case chunkTags:
		err = d.tags(cr)
	case chunkUserData:
		err = d.userData(cr)
	case chunkSlice:
		err = d.slice(cr)
	case chunkTileset:
		err = d.tileset(cr)
	case chunkCelExtra, chunkColorProfile, chunkExternal, chunkMask, chunkPath:
	default:
		// Unknown chunks are skipped, as Aseprite skips them, so files from newer versions still load.
	}
	if err == nil {
		err = cr.err
	}
	if err != nil {
		return fmt.Errorf("chunk %#04x at byte %d: %w", typ, start, err)
	}
	r.off = start + size
	return nil
}

func oldPalette(r *reader, pal []color.NRGBA, sixBit bool) ([]color.NRGBA, error) {
	packets := int(r.u16())
	idx := 0
	for range packets {
		idx += int(r.u8())
		n := int(r.u8())
		if n == 0 {
			n = 256
		}
		for range n {
			c := r.bytes(3)
			if r.err != nil {
				return nil, r.err
			}
			if idx > 255 {
				return nil, formatErr("old palette entry %d past 255", idx)
			}
			col := color.NRGBA{c[0], c[1], c[2], 255}
			if sixBit {
				col = color.NRGBA{scale6(c[0]), scale6(c[1]), scale6(c[2]), 255}
			}
			for len(pal) <= idx {
				pal = append(pal, color.NRGBA{A: 255})
			}
			pal[idx] = col
			idx++
		}
	}
	return pal, nil
}

func scale6(v uint8) uint8 { return uint8(min(255, int(v)*255/63)) }

func (d *decoder) palette(r *reader) error {
	size := int(r.u32())
	from, to := int(r.u32()), int(r.u32())
	r.skip(8)
	if r.err != nil {
		return r.err
	}
	if size > 1<<16 || from < 0 || from > to || to >= size {
		return formatErr("palette of %d entries changing %d to %d", size, from, to)
	}
	d.newPalette = true
	pal := d.f.Palette
	for len(pal) < size {
		pal = append(pal, color.NRGBA{A: 255})
	}
	pal = pal[:size]
	for i := from; i <= to; i++ {
		flags := r.u16()
		c := r.bytes(4)
		if r.err != nil {
			return r.err
		}
		pal[i] = color.NRGBA{c[0], c[1], c[2], c[3]}
		if flags&1 != 0 {
			r.str()
		}
	}
	d.f.Palette = pal
	return nil
}

func (d *decoder) layer(r *reader) error {
	l := Layer{Flags: r.u16(), Type: LayerType(r.u16()), ChildLevel: int(r.u16())}
	r.skip(4)
	l.BlendMode = BlendMode(r.u16())
	l.Opacity = r.u8()
	r.skip(3)
	l.Name = r.str()
	if l.Type == LayerTilemap {
		l.Tileset = int(r.u32())
	}
	if d.f.Flags&FlagLayerUUID != 0 {
		copy(l.UUID[:], r.bytes(16))
	}
	if r.err != nil {
		return r.err
	}
	if l.Type < LayerImage || l.Type > LayerTilemap {
		return formatErr("layer %q of type %d", l.Name, int(l.Type))
	}
	if l.BlendMode < BlendNormal || l.BlendMode > BlendDivide {
		return formatErr("layer %q blend mode %d", l.Name, int(l.BlendMode))
	}
	if len(d.f.Layers) > 0xFFFF {
		return formatErr("more than 65536 layers")
	}
	d.f.Layers = append(d.f.Layers, l)
	d.ud = &d.f.Layers[len(d.f.Layers)-1].UserData
	return nil
}

func (d *decoder) cel(r *reader, frame int) error {
	c := Cel{Layer: int(r.u16()), X: r.i16(), Y: r.i16(), Opacity: r.u8(), Link: -1}
	typ := r.u16()
	c.ZIndex = r.i16()
	r.skip(5)
	if r.err != nil {
		return r.err
	}
	if c.Layer >= len(d.f.Layers) {
		return formatErr("cel on layer %d of %d", c.Layer, len(d.f.Layers))
	}
	bpp := d.f.Mode.bytesPerPixel()
	switch typ {
	case 0, 2:
		c.W, c.H = int(r.u16()), int(r.u16())
		if r.err != nil {
			return r.err
		}
		if c.W*c.H > maxPixels {
			return formatErr("cel of %dx%d pixels", c.W, c.H)
		}
		want := c.W * c.H * bpp
		rest := r.bytes(len(r.b) - r.off)
		if typ == 0 {
			if len(rest) < want {
				return formatErr("raw cel holds %d bytes, want %d", len(rest), want)
			}
			c.Pix = append([]byte(nil), rest[:want]...)
		} else {
			var err error
			if c.Pix, err = inflate(rest, want); err != nil {
				return err
			}
		}
	case 1:
		c.Link = int(r.u16())
	case 3:
		c.W, c.H = int(r.u16()), int(r.u16())
		tm := &Tilemap{BitsPerTile: int(r.u16()), IDMask: r.u32(), XFlip: r.u32(), YFlip: r.u32(), DiagFlip: r.u32()}
		r.skip(10)
		if r.err != nil {
			return r.err
		}
		if c.W*c.H > maxPixels {
			return formatErr("tilemap of %dx%d tiles", c.W, c.H)
		}
		bytesPer := tm.BitsPerTile / 8
		if bytesPer != 1 && bytesPer != 2 && bytesPer != 4 || tm.BitsPerTile%8 != 0 {
			return formatErr("tilemap of %d bits per tile", tm.BitsPerTile)
		}
		raw, err := inflate(r.bytes(len(r.b)-r.off), c.W*c.H*bytesPer)
		if err != nil {
			return err
		}
		tm.Tiles = make([]uint32, c.W*c.H)
		for i := range tm.Tiles {
			switch bytesPer {
			case 1:
				tm.Tiles[i] = uint32(raw[i])
			case 2:
				tm.Tiles[i] = uint32(binary.LittleEndian.Uint16(raw[2*i:]))
			default:
				tm.Tiles[i] = binary.LittleEndian.Uint32(raw[4*i:])
			}
		}
		c.Tilemap = tm
	default:
		return formatErr("cel type %d", typ)
	}
	fr := &d.f.Frames[frame]
	fr.Cels = append(fr.Cels, c)
	d.ud = &fr.Cels[len(fr.Cels)-1].UserData
	return nil
}

// inflate decompresses zlib data that must hold exactly want bytes.
func inflate(data []byte, want int) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, formatErr("compressed image: %v", err)
	}
	defer zr.Close()
	// Read no more than the image needs, growing as the data really decompresses, so a size the data cannot back allocates nothing large.
	out, err := io.ReadAll(io.LimitReader(zr, int64(want)))
	if err != nil {
		return nil, formatErr("compressed image: %v", err)
	}
	if len(out) != want {
		return nil, formatErr("compressed image holds %d bytes, want %d", len(out), want)
	}
	return out, nil
}

func (d *decoder) tags(r *reader) error {
	n := int(r.u16())
	r.skip(8)
	first := len(d.f.Tags)
	for range n {
		t := Tag{From: int(r.u16()), To: int(r.u16()), Dir: Direction(r.u8()), Repeat: int(r.u16())}
		r.skip(6)
		rgb := r.bytes(3)
		r.skip(1)
		t.Name = r.str()
		if r.err != nil {
			return r.err
		}
		if t.Dir < Forward || t.Dir > PingPongReverse {
			return formatErr("tag %q direction %d", t.Name, int(t.Dir))
		}
		// The deprecated colour stands until a user data chunk gives the tag its colour.
		t.UserData.Color = &color.NRGBA{rgb[0], rgb[1], rgb[2], 255}
		d.f.Tags = append(d.f.Tags, t)
	}
	d.tagNext, d.tagUD = first, n
	return nil
}

func (d *decoder) userData(r *reader) error {
	u, err := readUserData(r)
	if err != nil {
		return err
	}
	switch {
	case d.tagUD > 0:
		d.f.Tags[d.tagNext].UserData = u
		d.tagNext++
		d.tagUD--
	case d.ud != nil:
		// Only the first user data chunk after an object is its own; after a tileset the rest are its tiles', which Kiln drops.
		*d.ud = u
		d.ud = nil
	}
	return nil
}

func readUserData(r *reader) (UserData, error) {
	var u UserData
	flags := r.u32()
	if flags&1 != 0 {
		u.Text = r.str()
	}
	if flags&2 != 0 {
		c := r.bytes(4)
		if r.err != nil {
			return u, r.err
		}
		u.Color = &color.NRGBA{c[0], c[1], c[2], c[3]}
	}
	if flags&4 != 0 {
		size := int(r.u32())
		if r.err != nil {
			return u, r.err
		}
		if size < 8 {
			return u, formatErr("user data properties of %d bytes", size)
		}
		raw := r.bytes(size - 4)
		if r.err != nil {
			return u, r.err
		}
		if err := checkProperties(raw); err != nil {
			return u, err
		}
		u.Properties = append([]byte(nil), raw...)
	}
	return u, r.err
}

// checkProperties walks raw property maps to their end, so a malformed block is refused rather than carried along.
func checkProperties(raw []byte) error {
	r := &reader{b: raw}
	maps := int(r.u32())
	for range maps {
		r.u32() // key
		if err := checkPropertyMap(r, 0); err != nil {
			return err
		}
	}
	if r.err != nil {
		return r.err
	}
	if r.off != len(raw) {
		return formatErr("user data properties end %d bytes early", len(raw)-r.off)
	}
	return nil
}

func checkPropertyMap(r *reader, depth int) error {
	n := int(r.u32())
	for range n {
		r.str()
		if err := checkPropertyValue(r, r.u16(), depth); err != nil {
			return err
		}
		if r.err != nil {
			return r.err
		}
	}
	return r.err
}

func checkPropertyValue(r *reader, typ uint16, depth int) error {
	if depth > maxPropertyDepth {
		return formatErr("user data properties nested deeper than %d", maxPropertyDepth)
	}
	switch typ {
	case 0x01, 0x02, 0x03:
		r.skip(1)
	case 0x04, 0x05:
		r.skip(2)
	case 0x06, 0x07, 0x0A, 0x0B:
		r.skip(4)
	case 0x08, 0x09, 0x0C, 0x0E, 0x0F:
		r.skip(8)
	case 0x0D:
		r.str()
	case 0x10:
		r.skip(16)
	case 0x11:
		n := int(r.u32())
		elem := r.u16()
		for range n {
			t := elem
			if elem == 0 {
				t = r.u16()
			}
			if err := checkPropertyValue(r, t, depth+1); err != nil {
				return err
			}
			if r.err != nil {
				return r.err
			}
		}
	case 0x12:
		return checkPropertyMap(r, depth+1)
	case 0x13:
		r.skip(16)
	default:
		return formatErr("user data property type %#04x", typ)
	}
	return r.err
}

func (d *decoder) slice(r *reader) error {
	n := int(r.u32())
	flags := r.u32()
	r.u32()
	s := Slice{Name: r.str()}
	if r.err != nil {
		return r.err
	}
	if n > len(r.b)-r.off {
		return formatErr("slice %q of %d keys", s.Name, n)
	}
	for range n {
		k := SliceKey{Frame: int(r.u32())}
		x, y := r.i32(), r.i32()
		w, h := r.u32(), r.u32()
		if r.err != nil {
			return r.err
		}
		if w > math.MaxInt32 || h > math.MaxInt32 {
			return formatErr("slice %q of %dx%d", s.Name, w, h)
		}
		k.Bounds = image.Rect(x, y, x+int(w), y+int(h))
		if flags&1 != 0 {
			cx, cy := r.i32(), r.i32()
			cw, ch := r.u32(), r.u32()
			if cw > math.MaxInt32 || ch > math.MaxInt32 {
				return formatErr("slice %q centre of %dx%d", s.Name, cw, ch)
			}
			c := image.Rect(cx, cy, cx+int(cw), cy+int(ch))
			k.Center = &c
		}
		if flags&2 != 0 {
			p := image.Pt(r.i32(), r.i32())
			k.Pivot = &p
		}
		s.Keys = append(s.Keys, k)
	}
	if r.err != nil {
		return r.err
	}
	d.f.Slices = append(d.f.Slices, s)
	d.ud = &d.f.Slices[len(d.f.Slices)-1].UserData
	return nil
}

func (d *decoder) tileset(r *reader) error {
	t := Tileset{ID: int(r.u32()), Flags: r.u32(), Tiles: int(r.u32()), TileW: int(r.u16()), TileH: int(r.u16()), BaseIndex: r.i16()}
	r.skip(14)
	t.Name = r.str()
	if r.err != nil {
		return r.err
	}
	if t.Flags&1 != 0 {
		t.HasExternal = true
		t.ExternalFile, t.ExternalID = int(r.u32()), int(r.u32())
	}
	if t.Flags&2 != 0 {
		n := int(r.u32())
		data := r.bytes(n)
		if r.err != nil {
			return r.err
		}
		if t.Tiles < 0 || t.Tiles > maxPixels || t.TileW*t.TileH > maxPixels || t.TileW*t.TileH*t.Tiles > maxPixels {
			return formatErr("tileset %q of %d %dx%d tiles", t.Name, t.Tiles, t.TileW, t.TileH)
		}
		var err error
		if t.Pix, err = inflate(data, t.TileW*t.TileH*t.Tiles*d.f.Mode.bytesPerPixel()); err != nil {
			return err
		}
	}
	d.f.Tilesets = append(d.f.Tilesets, t)
	d.ud = &d.f.Tilesets[len(d.f.Tilesets)-1].UserData
	return r.err
}

// validate checks what refers across chunks: tags and slice keys within the frames, links to cels that exist, tilemap layers to tilesets.
func (f *File) validate() error {
	if len(f.Frames) == 0 {
		return formatErr("no frames")
	}
	for _, t := range f.Tags {
		if t.From > t.To || t.To >= len(f.Frames) {
			return formatErr("tag %q spans frames %d to %d of %d", t.Name, t.From, t.To, len(f.Frames))
		}
	}
	for _, s := range f.Slices {
		for _, k := range s.Keys {
			if k.Frame < 0 || k.Frame >= len(f.Frames) {
				return formatErr("slice %q has a key on frame %d of %d", s.Name, k.Frame, len(f.Frames))
			}
		}
	}
	for fi, fr := range f.Frames {
		for _, c := range fr.Cels {
			if c.Link >= 0 {
				if _, err := f.linked(c.Layer, c.Link); err != nil {
					return fmt.Errorf("frame %d: %w", fi, err)
				}
			}
			if c.Tilemap != nil {
				l := f.Layers[c.Layer]
				if l.Type != LayerTilemap || f.tileset(l.Tileset) == nil {
					return formatErr("frame %d: tilemap cel on layer %q without a tileset", fi, l.Name)
				}
			}
		}
	}
	return nil
}

// tileset returns the tileset of id, nil when there is none.
func (f *File) tileset(id int) *Tileset {
	for i := range f.Tilesets {
		if f.Tilesets[i].ID == id {
			return &f.Tilesets[i]
		}
	}
	return nil
}

// cel returns layer's cel in frame, nil when the layer has none there.
func (f *File) cel(layer, frame int) *Cel {
	for i := range f.Frames[frame].Cels {
		if c := &f.Frames[frame].Cels[i]; c.Layer == layer {
			return c
		}
	}
	return nil
}

// linked follows a linked cel to the cel with pixels it shows.
func (f *File) linked(layer, frame int) (*Cel, error) {
	for hops := 0; hops <= len(f.Frames); hops++ {
		if frame < 0 || frame >= len(f.Frames) {
			return nil, formatErr("linked cel on layer %d refers to frame %d", layer, frame)
		}
		c := f.cel(layer, frame)
		if c == nil {
			return nil, formatErr("linked cel on layer %d refers to frame %d, which has no cel there", layer, frame)
		}
		if c.Link < 0 {
			return c, nil
		}
		frame = c.Link
	}
	return nil, formatErr("linked cels on layer %d form a cycle", layer)
}
