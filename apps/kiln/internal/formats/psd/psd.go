// Package psd reads layered Adobe Photoshop .psd files as Adobe's Photoshop File Formats Specification describes them, with the standard library only: the header, the layer records with their names, bounds, opacity, visibility, blend modes and group markers, their channel data (raw, PackBits or ZIP) and the merged composite, in RGB or grayscale at 8 or 16 bits per channel.
//
// Layer effects, adjustment and fill layers, smart objects and text are not interpreted: Layer.Kind and Layer.Effects say a layer carries one, so a caller can skip it or import the pixels Photoshop stored for it.
package psd

import (
	"errors"
	"fmt"
	"image"
	"unicode/utf16"
	"unicode/utf8"
)

// Limits on what a file may make Decode allocate.
const (
	// MaxSide is the longest side, in pixels, of the canvas and of any layer: Photoshop's own limit for .psd files.
	MaxSide = 30000
	// MaxPixels caps the pixels of every layer and the composite together, so a file claiming huge layers cannot exhaust memory.
	MaxPixels = 1 << 27
)

// ColorMode is the document's colour mode, numbered as the header stores it.
type ColorMode int

// Colour modes.
const (
	Bitmap       ColorMode = 0
	Grayscale    ColorMode = 1
	Indexed      ColorMode = 2
	RGB          ColorMode = 3
	CMYK         ColorMode = 4
	Multichannel ColorMode = 7
	Duotone      ColorMode = 8
	Lab          ColorMode = 9
)

func (m ColorMode) String() string {
	switch m {
	case Bitmap:
		return "bitmap"
	case Grayscale:
		return "grayscale"
	case Indexed:
		return "indexed"
	case RGB:
		return "rgb"
	case CMYK:
		return "cmyk"
	case Multichannel:
		return "multichannel"
	case Duotone:
		return "duotone"
	case Lab:
		return "lab"
	}
	return fmt.Sprintf("mode %d", int(m))
}

// colorChannels is how many channels hold a pixel's colour in mode m.
func (m ColorMode) colorChannels() int {
	if m == Grayscale {
		return 1
	}
	return 3
}

// Section is what a layer record is in the group tree, from its section divider setting.
type Section int

// Sections. Records run bottom to top, so a group is a SectionDivider record, the group's layers, then the group's own record, SectionOpen or SectionClosed, carrying its name, opacity, visibility and blend mode.
const (
	SectionNone Section = iota
	SectionOpen
	SectionClosed
	SectionDivider
)

// Kind is what a layer holds besides pixels.
type Kind int

// Layer kinds.
const (
	KindPixel Kind = iota
	// KindAdjustment is an adjustment or fill layer, whose pixels do not show what it does.
	KindAdjustment
	// KindSmartObject is a smart object; its pixels are Photoshop's rendering of the embedded document.
	KindSmartObject
	// KindText is a type layer; its pixels are Photoshop's rendering of the text.
	KindText
)

func (k Kind) String() string {
	switch k {
	case KindAdjustment:
		return "adjustment"
	case KindSmartObject:
		return "smart object"
	case KindText:
		return "text"
	}
	return "pixel"
}

// Layer is one layer record.
type Layer struct {
	// Name is the Unicode name when the record has one, else its Pascal name.
	Name string
	// Rect is the layer's bounds in canvas pixels; it may reach outside the canvas.
	Rect image.Rectangle
	// Opacity and FillOpacity are 0 to 255; FillOpacity is 255 unless the record sets it.
	Opacity, FillOpacity uint8
	Hidden               bool
	// Clipping says the layer is clipped to the layer below it.
	Clipping bool
	// BlendKey is the four-character blend mode key, such as "norm" or "mul "; BlendName names it.
	BlendKey string
	Section  Section
	Kind     Kind
	// Effects says the record carries layer effects; Mask that it has an enabled user mask. Decode applies neither.
	Effects, Mask bool
	// Image holds the layer's pixels, non-premultiplied, with Bounds equal to Rect; nil for an empty layer or a group record.
	Image *image.NRGBA
}

// File is a decoded document.
type File struct {
	Width, Height int
	// Depth is the bits per channel, 8 or 16; pixels are scaled to 8 bits.
	Depth     int
	ColorMode ColorMode
	// Layers are the layer records in file order, bottom to top, group records included.
	Layers []Layer
	// Composite is the merged image Photoshop saves with the file, non-premultiplied and opaque unless the file records its transparency; nil when the file has none.
	Composite *image.NRGBA
	// Warnings name what Decode read past: a damaged composite, unknown blocks out of place.
	Warnings []string
}

var blendNames = map[string]string{
	"pass": "pass_through", "norm": "normal", "diss": "dissolve", "dark": "darken", "mul ": "multiply", "idiv": "color_burn", "lbrn": "linear_burn", "dkCl": "darker_color",
	"lite": "lighten", "scrn": "screen", "div ": "color_dodge", "lddg": "linear_dodge", "lgCl": "lighter_color", "over": "overlay", "sLit": "soft_light", "hLit": "hard_light",
	"vLit": "vivid_light", "lLit": "linear_light", "pLit": "pin_light", "hMix": "hard_mix", "diff": "difference", "smud": "exclusion", "fsub": "subtract", "fdiv": "divide",
	"hue ": "hue", "sat ": "saturation", "colr": "color", "lum ": "luminosity",
}

// BlendName names a blend mode key in lower snake case, such as "multiply" for "mul ", or returns the key itself when it is unknown.
func BlendName(key string) string {
	if n, ok := blendNames[key]; ok {
		return n
	}
	return key
}

// Additional layer information keys that change what a layer is.
var (
	effectKeys      = map[string]bool{"lrFX": true, "lfx2": true, "lmfx": true, "lfxs": true}
	adjustmentKeys  = map[string]bool{"levl": true, "curv": true, "brit": true, "blnc": true, "blwh": true, "hue ": true, "hue2": true, "selc": true, "mixr": true, "grdm": true, "phfl": true, "expA": true, "vibA": true, "thrs": true, "post": true, "nvrt": true, "clrL": true, "SoCo": true, "GdFl": true, "PtFl": true}
	smartObjectKeys = map[string]bool{"SoLd": true, "SoLE": true, "PlLd": true, "plLd": true}
	textKeys        = map[string]bool{"TySh": true, "tySh": true}
)

var errTruncated = errors.New("psd: truncated or damaged file")

func formatErr(format string, args ...any) error {
	return fmt.Errorf("psd: "+format, args...)
}

// reader reads big-endian fields from b, latching the first error.
type reader struct {
	b   []byte
	off int
	err error
}

func (r *reader) len() int { return len(r.b) - r.off }

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || n > r.len() {
		r.err = errTruncated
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
	if b := r.bytes(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.bytes(2); b != nil {
		return uint16(b[0])<<8 | uint16(b[1])
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.bytes(4); b != nil {
		return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	}
	return 0
}

func (r *reader) i32() int { return int(int32(r.u32())) }

// sub returns a reader over the next n bytes and moves past them.
func (r *reader) sub(n uint32) *reader {
	if uint64(n) > uint64(r.len()) {
		r.need(-1)
		return &reader{err: r.err}
	}
	return &reader{b: r.bytes(int(n))}
}

// signature reports whether the next four bytes start a tagged block.
func (r *reader) signature() bool {
	if r.len() < 4 {
		return false
	}
	s := string(r.b[r.off : r.off+4])
	return s == "8BIM" || s == "8B64"
}

// alignBlock skips the padding writers leave after a tagged block, up to three bytes before the next signature.
func (r *reader) alignBlock() {
	for i := 0; i < 3 && r.len() > 0 && !r.signature(); i++ {
		r.off++
	}
}

// decoder carries the file being built and its pixel budget.
type decoder struct {
	f *File
	// pixels counts the pixels allocated so far against MaxPixels.
	pixels int
	// mergedAlpha says the layer count was negative: the composite's first alpha channel is its transparency.
	mergedAlpha bool
}

func (d *decoder) spend(n int) error {
	if n > MaxPixels-d.pixels {
		return formatErr("the layers and composite hold more than %d pixels", MaxPixels)
	}
	d.pixels += n
	return nil
}

// Decode parses a .psd file.
func Decode(data []byte) (*File, error) {
	r := &reader{b: data}
	if sig := r.bytes(4); string(sig) != "8BPS" {
		return nil, formatErr("not a Photoshop document (no 8BPS signature)")
	}
	switch v := r.u16(); v {
	case 1:
	case 2:
		return nil, formatErr("large document format (.psb) is not supported; save the file as .psd")
	default:
		if r.err != nil {
			return nil, errTruncated
		}
		return nil, formatErr("unknown version %d", v)
	}
	r.skip(6)
	channels := int(r.u16())
	h, w := r.u32(), r.u32()
	depth := int(r.u16())
	mode := ColorMode(r.u16())
	if r.err != nil {
		return nil, errTruncated
	}
	if w < 1 || h < 1 || w > MaxSide || h > MaxSide {
		return nil, formatErr("canvas %dx%d is outside 1 to %d pixels a side", w, h, MaxSide)
	}
	if mode != RGB && mode != Grayscale {
		return nil, formatErr("colour mode %s is not supported (want RGB or grayscale; convert it with Image > Mode in Photoshop)", mode)
	}
	if depth != 8 && depth != 16 {
		return nil, formatErr("%d bits per channel are not supported (want 8 or 16)", depth)
	}
	if channels < mode.colorChannels() || channels > 56 {
		return nil, formatErr("%d channels for a %s document", channels, mode)
	}
	f := &File{Width: int(w), Height: int(h), Depth: depth, ColorMode: mode}
	d := &decoder{f: f}
	r.sub(r.u32()) // colour mode data: only indexed and duotone documents have any
	r.sub(r.u32()) // image resources
	lm := r.sub(r.u32())
	if r.err != nil {
		return nil, errTruncated
	}
	if err := d.layerAndMask(lm); err != nil {
		return nil, err
	}
	if r.len() > 0 {
		img, err := d.composite(r, channels)
		switch {
		case err == nil:
			f.Composite = img
		case len(f.Layers) == 0:
			return nil, err
		default:
			f.Warnings = append(f.Warnings, "the merged composite is unreadable ("+err.Error()+"); the layers are intact")
		}
	}
	if len(f.Layers) == 0 && f.Composite == nil {
		return nil, formatErr("the document has neither layers nor a merged composite")
	}
	return f, nil
}

// layerAndMask reads the layer and mask information section: the layer info, the global mask, then tagged blocks, among which 16-bit documents keep their layer info as Lr16.
func (d *decoder) layerAndMask(r *reader) error {
	if r.len() == 0 {
		return nil
	}
	li := r.sub(r.u32())
	if r.err != nil {
		return errTruncated
	}
	if li.len() > 0 {
		if err := d.layerInfo(li); err != nil {
			return err
		}
	}
	if r.len() < 4 {
		return nil
	}
	r.sub(r.u32()) // global layer mask
	for r.err == nil && r.len() >= 12 && r.signature() {
		r.skip(4)
		key := string(r.bytes(4))
		block := r.sub(r.u32())
		if r.err != nil {
			break
		}
		if (key == "Lr16" || key == "Lr32" || key == "Layr") && len(d.f.Layers) == 0 && block.len() > 0 {
			if err := d.layerInfo(block); err != nil {
				return err
			}
		}
		r.alignBlock()
	}
	return nil
}

// record is a layer record and its channels' ids and data lengths, before the channel data is read.
type record struct {
	layer   Layer
	ids     []int
	lengths []uint32
}

// minRecord is the fewest bytes a layer record takes: bounds, channel count, blend signature and key, four flag bytes and the extra data length.
const minRecord = 16 + 2 + 8 + 4 + 4

func (d *decoder) layerInfo(r *reader) error {
	count := int(int16(r.u16()))
	if count < 0 {
		count = -count
		d.mergedAlpha = true
	}
	if r.err != nil || count > r.len()/minRecord {
		return formatErr("layer count %d does not fit the layer info", count)
	}
	recs := make([]record, count)
	for i := range recs {
		if err := d.record(r, &recs[i]); err != nil {
			return fmt.Errorf("psd: layer %d: %w", i+1, err)
		}
	}
	for i := range recs {
		if err := d.channels(r, &recs[i]); err != nil {
			return fmt.Errorf("psd: layer %d %q: %w", i+1, recs[i].layer.Name, err)
		}
		d.f.Layers = append(d.f.Layers, recs[i].layer)
	}
	return nil
}

func (d *decoder) record(r *reader, rec *record) error {
	top, left, bottom, right := r.i32(), r.i32(), r.i32(), r.i32()
	n := int(r.u16())
	if r.err != nil {
		return errTruncated
	}
	const far = 1 << 24
	if top < -far || left < -far || bottom > far || right > far || bottom < top || right < left || bottom-top > MaxSide || right-left > MaxSide {
		return formatErr("bounds (%d,%d)-(%d,%d) are outside %d pixels a side", left, top, right, bottom, MaxSide)
	}
	if n > 56 {
		return formatErr("%d channels", n)
	}
	for range n {
		rec.ids = append(rec.ids, int(int16(r.u16())))
		rec.lengths = append(rec.lengths, r.u32())
	}
	if sig := r.bytes(4); r.err == nil && string(sig) != "8BIM" {
		return formatErr("blend mode signature %q is not 8BIM", sig)
	}
	l := &rec.layer
	l.Rect = image.Rect(left, top, right, bottom)
	l.BlendKey = string(r.bytes(4))
	l.Opacity = r.u8()
	l.FillOpacity = 255
	l.Clipping = r.u8() != 0
	flags := r.u8()
	l.Hidden = flags&2 != 0
	r.skip(1)
	extra := r.sub(r.u32())
	if r.err != nil {
		return errTruncated
	}
	if mask := extra.sub(extra.u32()); mask.len() >= 18 {
		mask.skip(17)
		l.Mask = mask.u8()&2 == 0 // bit 1: the mask is disabled
	}
	extra.sub(extra.u32()) // blending ranges
	nameLen := int(extra.u8())
	l.Name = latin1(extra.bytes(nameLen))
	if extra.err != nil {
		return formatErr("the layer name runs past its record")
	}
	// Some writers leave the name's padding out at the end of the record.
	extra.skip(min((4-(1+nameLen)%4)%4, extra.len()))
	for extra.err == nil && extra.len() >= 12 && extra.signature() {
		extra.skip(4)
		key := string(extra.bytes(4))
		b := extra.sub(extra.u32())
		if extra.err != nil {
			break
		}
		switch {
		case key == "luni":
			if s, ok := unicodeString(b); ok {
				l.Name = s
			}
		case key == "lsct" || key == "lsdk":
			if t := b.u32(); b.err == nil && t <= 3 {
				l.Section = Section(t)
			}
		case key == "iOpa":
			if v := b.u8(); b.err == nil {
				l.FillOpacity = v
			}
		case effectKeys[key]:
			l.Effects = true
		case adjustmentKeys[key]:
			l.Kind = KindAdjustment
		case smartObjectKeys[key]:
			l.Kind = KindSmartObject
		case textKeys[key]:
			if l.Kind == KindPixel {
				l.Kind = KindText
			}
		}
		extra.alignBlock()
	}
	return nil
}

// unicodeString reads a Unicode string: a 32-bit count of UTF-16 code units, then the units, big-endian.
func unicodeString(r *reader) (string, bool) {
	n := r.u32()
	if r.err != nil || uint64(n)*2 > uint64(r.len()) {
		return "", false
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = r.u16()
	}
	for len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	return string(utf16.Decode(units)), true
}

// latin1 returns a Pascal name as text: as UTF-8 when it is valid UTF-8, else each byte as its Latin-1 character.
func latin1(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = rune(c)
	}
	return string(rs)
}

// channels reads a record's channel data and builds its image.
func (d *decoder) channels(r *reader, rec *record) error {
	l := &rec.layer
	w, h := l.Rect.Dx(), l.Rect.Dy()
	nc := d.f.ColorMode.colorChannels()
	planes := make([][]byte, nc)
	var alpha []byte
	empty := w == 0 || h == 0
	if !empty {
		if err := d.spend(w * h); err != nil {
			return err
		}
	}
	for i, id := range rec.ids {
		data := r.sub(rec.lengths[i])
		if r.err != nil {
			return formatErr("channel %d data runs past the layer info", id)
		}
		if empty || (id >= nc) || id < -1 {
			continue // masks and extra channels
		}
		p, err := decodePlane(data, w, h, d.f.Depth)
		if err != nil {
			return fmt.Errorf("channel %d: %w", id, err)
		}
		if id == -1 {
			alpha = p
		} else {
			planes[id] = p
		}
	}
	if empty || l.Section != SectionNone {
		return nil
	}
	for _, p := range planes {
		if p == nil {
			return formatErr("a colour channel is missing")
		}
	}
	img := image.NewNRGBA(l.Rect)
	for i := range w * h {
		o := 4 * i
		if nc == 1 {
			g := planes[0][i]
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = g, g, g
		} else {
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = planes[0][i], planes[1][i], planes[2][i]
		}
		img.Pix[o+3] = 255
		if alpha != nil {
			img.Pix[o+3] = alpha[i]
		}
	}
	l.Image = img
	return nil
}

// composite reads the image data section: the merged image, every channel compressed one way. Photoshop mattes a transparent composite against white; composite removes the matte.
func (d *decoder) composite(r *reader, channels int) (*image.NRGBA, error) {
	w, h, depth := d.f.Width, d.f.Height, d.f.Depth
	nc := d.f.ColorMode.colorChannels()
	want := nc
	if d.mergedAlpha && channels > nc {
		want = nc + 1
	}
	if err := d.spend(w * h); err != nil {
		return nil, err
	}
	planes, err := decodePlanes(r, w, h, depth, channels, want)
	if err != nil {
		return nil, fmt.Errorf("composite: %w", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		o := 4 * i
		a := 255
		if want > nc {
			a = int(planes[nc][i])
		}
		for c := range 3 {
			v := int(planes[min(c, nc-1)][i])
			if a < 255 {
				v = unmatte(v, a)
			}
			img.Pix[o+c] = uint8(v)
		}
		img.Pix[o+3] = uint8(a)
	}
	return img, nil
}

// unmatte recovers a colour composited over white at alpha a.
func unmatte(v, a int) int {
	if a == 0 {
		return 0
	}
	return min(255, max(0, ((v+a-255)*255+a/2)/a))
}
