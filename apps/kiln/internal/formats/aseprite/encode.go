package aseprite

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"math"
)

// writer appends little-endian fields to a buffer.
type writer struct{ b []byte }

func (w *writer) u8(v uint8)   { w.b = append(w.b, v) }
func (w *writer) u16(v int)    { w.b = binary.LittleEndian.AppendUint16(w.b, uint16(v)) }
func (w *writer) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) i32(v int)    { w.u32(uint32(int32(v))) }
func (w *writer) zero(n int)   { w.b = append(w.b, make([]byte, n)...) }
func (w *writer) str(s string) {
	w.u16(len(s))
	w.b = append(w.b, s...)
}

// chunk appends a chunk of typ whose body body writes.
func (w *writer) chunk(typ int, body func(w *writer)) {
	var c writer
	body(&c)
	w.u32(uint32(6 + len(c.b)))
	w.u16(typ)
	w.b = append(w.b, c.b...)
}

// Encode writes f as an .aseprite file: images as compressed cels, the palette as a new palette chunk, an sRGB colour profile, and every layer, tag, slice, tileset and their user data in the first frame. Its output decodes to f again, and the same f always encodes to the same bytes.
func Encode(f *File) ([]byte, error) {
	if err := f.checkEncodable(); err != nil {
		return nil, err
	}
	w := &writer{}
	w.u32(0) // file size, patched below
	w.u16(fileMagic)
	w.u16(len(f.Frames))
	w.u16(f.Width)
	w.u16(f.Height)
	w.u16(int(f.Mode))
	w.u32(f.Flags)
	w.u16(100) // deprecated speed; every frame has its own duration
	w.zero(8)
	w.u8(f.TransparentIndex)
	w.zero(3)
	w.u16(len(f.Palette))
	w.u8(f.PixelWidth)
	w.u8(f.PixelHeight)
	w.u16(f.GridX)
	w.u16(f.GridY)
	w.u16(f.GridWidth)
	w.u16(f.GridHeight)
	w.zero(84)
	for i, fr := range f.Frames {
		var chunks writer
		n := 0
		add := func(typ int, body func(w *writer)) {
			chunks.chunk(typ, body)
			n++
		}
		addUD := func(u UserData) { add(chunkUserData, func(w *writer) { writeUserData(w, u) }) }
		if i == 0 {
			add(chunkColorProfile, func(w *writer) {
				w.u16(1) // sRGB
				w.u16(0)
				w.u32(0)
				w.zero(8)
			})
			if len(f.Palette) > 0 {
				add(chunkPalette, func(w *writer) {
					w.u32(uint32(len(f.Palette)))
					w.u32(0)
					w.u32(uint32(len(f.Palette) - 1))
					w.zero(8)
					for _, c := range f.Palette {
						w.u16(0)
						w.b = append(w.b, c.R, c.G, c.B, c.A)
					}
				})
				if !f.UserData.Empty() {
					addUD(f.UserData)
				}
			}
			for _, t := range f.Tilesets {
				var z []byte
				if t.Pix != nil {
					var err error
					if z, err = deflate(t.Pix); err != nil {
						return nil, err
					}
				}
				add(chunkTileset, func(w *writer) {
					flags := t.Flags &^ 3
					if t.HasExternal {
						flags |= 1
					}
					if t.Pix != nil {
						flags |= 2
					}
					w.u32(uint32(t.ID))
					w.u32(flags)
					w.u32(uint32(t.Tiles))
					w.u16(t.TileW)
					w.u16(t.TileH)
					w.u16(t.BaseIndex)
					w.zero(14)
					w.str(t.Name)
					if t.HasExternal {
						w.u32(uint32(t.ExternalFile))
						w.u32(uint32(t.ExternalID))
					}
					if t.Pix != nil {
						w.u32(uint32(len(z)))
						w.b = append(w.b, z...)
					}
				})
				if !t.UserData.Empty() {
					addUD(t.UserData)
				}
			}
			for _, l := range f.Layers {
				add(chunkLayer, func(w *writer) {
					w.u16(int(l.Flags))
					w.u16(int(l.Type))
					w.u16(l.ChildLevel)
					w.u16(0)
					w.u16(0)
					w.u16(int(l.BlendMode))
					w.u8(l.Opacity)
					w.zero(3)
					w.str(l.Name)
					if l.Type == LayerTilemap {
						w.u32(uint32(l.Tileset))
					}
					if f.Flags&FlagLayerUUID != 0 {
						w.b = append(w.b, l.UUID[:]...)
					}
				})
				if !l.UserData.Empty() {
					addUD(l.UserData)
				}
			}
			if len(f.Tags) > 0 {
				add(chunkTags, func(w *writer) {
					w.u16(len(f.Tags))
					w.zero(8)
					for _, t := range f.Tags {
						w.u16(t.From)
						w.u16(t.To)
						w.u8(uint8(t.Dir))
						w.u16(t.Repeat)
						w.zero(6)
						if c := t.UserData.Color; c != nil {
							w.b = append(w.b, c.R, c.G, c.B)
						} else {
							w.zero(3)
						}
						w.u8(0)
						w.str(t.Name)
					}
				})
				// Every tag gets its user data chunk, empty or not, so they stay in step with the tags.
				for _, t := range f.Tags {
					addUD(t.UserData)
				}
			}
			for _, s := range f.Slices {
				add(chunkSlice, func(w *writer) { writeSlice(w, s) })
				if !s.UserData.Empty() {
					addUD(s.UserData)
				}
			}
		}
		for _, c := range fr.Cels {
			body, err := celBody(f, c)
			if err != nil {
				return nil, fmt.Errorf("aseprite: frame %d: %w", i, err)
			}
			add(chunkCel, func(w *writer) { w.b = append(w.b, body...) })
			if !c.UserData.Empty() {
				addUD(c.UserData)
			}
		}
		w.u32(uint32(16 + len(chunks.b)))
		w.u16(frameMagic)
		w.u16(min(n, 0xFFFF))
		w.u16(fr.Duration)
		w.zero(2)
		w.u32(uint32(n))
		w.b = append(w.b, chunks.b...)
	}
	binary.LittleEndian.PutUint32(w.b, uint32(len(w.b)))
	return w.b, nil
}

func celBody(f *File, c Cel) ([]byte, error) {
	w := &writer{}
	w.u16(c.Layer)
	w.u16(c.X)
	w.u16(c.Y)
	w.u8(c.Opacity)
	switch {
	case c.Link >= 0:
		w.u16(1)
		w.u16(c.ZIndex)
		w.zero(5)
		w.u16(c.Link)
	case c.Tilemap != nil:
		tm := c.Tilemap
		w.u16(3)
		w.u16(c.ZIndex)
		w.zero(5)
		w.u16(c.W)
		w.u16(c.H)
		w.u16(tm.BitsPerTile)
		w.u32(tm.IDMask)
		w.u32(tm.XFlip)
		w.u32(tm.YFlip)
		w.u32(tm.DiagFlip)
		w.zero(10)
		var raw []byte
		for _, t := range tm.Tiles {
			switch tm.BitsPerTile {
			case 8:
				raw = append(raw, uint8(t))
			case 16:
				raw = binary.LittleEndian.AppendUint16(raw, uint16(t))
			default:
				raw = binary.LittleEndian.AppendUint32(raw, t)
			}
		}
		z, err := deflate(raw)
		if err != nil {
			return nil, err
		}
		w.b = append(w.b, z...)
	default:
		w.u16(2)
		w.u16(c.ZIndex)
		w.zero(5)
		w.u16(c.W)
		w.u16(c.H)
		z, err := deflate(c.Pix)
		if err != nil {
			return nil, err
		}
		w.b = append(w.b, z...)
	}
	return w.b, nil
}

func writeSlice(w *writer, s Slice) {
	var flags uint32
	for _, k := range s.Keys {
		if k.Center != nil {
			flags |= 1
		}
		if k.Pivot != nil {
			flags |= 2
		}
	}
	w.u32(uint32(len(s.Keys)))
	w.u32(flags)
	w.u32(0)
	w.str(s.Name)
	for _, k := range s.Keys {
		w.u32(uint32(k.Frame))
		w.i32(k.Bounds.Min.X)
		w.i32(k.Bounds.Min.Y)
		w.u32(uint32(k.Bounds.Dx()))
		w.u32(uint32(k.Bounds.Dy()))
		if flags&1 != 0 {
			c := image.Rectangle{}
			if k.Center != nil {
				c = *k.Center
			}
			w.i32(c.Min.X)
			w.i32(c.Min.Y)
			w.u32(uint32(c.Dx()))
			w.u32(uint32(c.Dy()))
		}
		if flags&2 != 0 {
			p := image.Point{}
			if k.Pivot != nil {
				p = *k.Pivot
			}
			w.i32(p.X)
			w.i32(p.Y)
		}
	}
}

func writeUserData(w *writer, u UserData) {
	var flags uint32
	if u.Text != "" {
		flags |= 1
	}
	if u.Color != nil {
		flags |= 2
	}
	if len(u.Properties) > 0 {
		flags |= 4
	}
	w.u32(flags)
	if u.Text != "" {
		w.str(u.Text)
	}
	if c := u.Color; c != nil {
		w.b = append(w.b, c.R, c.G, c.B, c.A)
	}
	if len(u.Properties) > 0 {
		w.u32(uint32(4 + len(u.Properties)))
		w.b = append(w.b, u.Properties...)
	}
}

func deflate(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// checkEncodable refuses what the format cannot hold: sizes and counts past their fields, cels whose pixels do not fill them, and references to layers, frames and tilesets that are not there.
func (f *File) checkEncodable() error {
	word := func(what string, v int) error {
		if v < 0 || v > 0xFFFF {
			return fmt.Errorf("aseprite: %s %d does not fit the file's 16-bit field", what, v)
		}
		return nil
	}
	short := func(what string, v int) error {
		if v < math.MinInt16 || v > math.MaxInt16 {
			return fmt.Errorf("aseprite: %s %d does not fit the file's 16-bit field", what, v)
		}
		return nil
	}
	switch f.Mode {
	case ModeRGBA, ModeGrayscale, ModeIndexed:
	default:
		return fmt.Errorf("aseprite: colour mode %d", int(f.Mode))
	}
	if f.Width < 1 || f.Height < 1 {
		return fmt.Errorf("aseprite: canvas %dx%d", f.Width, f.Height)
	}
	for _, e := range []error{word("width", f.Width), word("height", f.Height), word("frame count", len(f.Frames)), word("palette size", len(f.Palette)), short("grid x", f.GridX), short("grid y", f.GridY), word("grid width", f.GridWidth), word("grid height", f.GridHeight), word("tag count", len(f.Tags))} {
		if e != nil {
			return e
		}
	}
	if len(f.Frames) == 0 {
		return fmt.Errorf("aseprite: a sprite needs at least one frame")
	}
	if !f.UserData.Empty() && len(f.Palette) == 0 {
		return fmt.Errorf("aseprite: the sprite's user data follows its palette chunk, so it needs a palette")
	}
	for _, l := range f.Layers {
		if err := word("layer name length", len(l.Name)); err != nil {
			return err
		}
	}
	for _, t := range f.Tags {
		if t.From > t.To || t.From < 0 || t.To >= len(f.Frames) {
			return fmt.Errorf("aseprite: tag %q spans frames %d to %d of %d", t.Name, t.From, t.To, len(f.Frames))
		}
		if err := word("tag repeat", t.Repeat); err != nil {
			return err
		}
	}
	for _, s := range f.Slices {
		for _, k := range s.Keys {
			if k.Frame < 0 || k.Frame >= len(f.Frames) {
				return fmt.Errorf("aseprite: slice %q has a key on frame %d of %d", s.Name, k.Frame, len(f.Frames))
			}
		}
	}
	bpp := f.Mode.bytesPerPixel()
	for i, fr := range f.Frames {
		if err := word("frame duration", fr.Duration); err != nil {
			return err
		}
		for _, c := range fr.Cels {
			if c.Layer < 0 || c.Layer >= len(f.Layers) {
				return fmt.Errorf("aseprite: frame %d: cel on layer %d of %d", i, c.Layer, len(f.Layers))
			}
			for _, e := range []error{short("cel x", c.X), short("cel y", c.Y), short("cel z-index", c.ZIndex), word("cel width", c.W), word("cel height", c.H)} {
				if e != nil {
					return e
				}
			}
			switch {
			case c.Link >= 0:
				if c.Link >= len(f.Frames) {
					return fmt.Errorf("aseprite: frame %d: cel links to frame %d of %d", i, c.Link, len(f.Frames))
				}
			case c.Tilemap != nil:
				if b := c.Tilemap.BitsPerTile; b != 8 && b != 16 && b != 32 {
					return fmt.Errorf("aseprite: frame %d: tilemap of %d bits per tile", i, b)
				}
				if len(c.Tilemap.Tiles) != c.W*c.H {
					return fmt.Errorf("aseprite: frame %d: tilemap of %dx%d tiles holds %d", i, c.W, c.H, len(c.Tilemap.Tiles))
				}
			default:
				if len(c.Pix) != c.W*c.H*bpp {
					return fmt.Errorf("aseprite: frame %d: cel of %dx%d holds %d bytes, want %d", i, c.W, c.H, len(c.Pix), c.W*c.H*bpp)
				}
			}
		}
	}
	for _, t := range f.Tilesets {
		if t.Pix != nil && len(t.Pix) != t.TileW*t.TileH*t.Tiles*bpp {
			return fmt.Errorf("aseprite: tileset %q holds %d bytes, want %d", t.Name, len(t.Pix), t.TileW*t.TileH*t.Tiles*bpp)
		}
	}
	return nil
}
