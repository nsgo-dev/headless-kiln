package blend

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtext"
	"golang.org/x/image/font/gofont/goregular"
)

func init() {
	objectReaders["text"] = func(r *reader, o *Object, data Value) { r.textObject(o, data) }
}

// builtinFont is the path Blender gives its built-in font.
const builtinFont = "<builtin>"

// textObject sets o.Mesh to the mesh Blender evaluates for a text object: its glyph outlines laid out by blendtext, then filled, extruded and bevelled by blendcurve as a 2D curve's are.
func (r *reader) textObject(o *Object, data Value) {
	if !data.Valid() {
		return
	}
	defer r.within(data.Block())()
	t := &blendtext.Text{
		Size:              data.Float("fsize"),
		CharSpacing:       data.Float("spacing"),
		WordSpacing:       data.Float("wordspace"),
		LineSpacing:       data.Float("linedist"),
		Shear:             data.Float("shear"),
		OffsetX:           data.Float("xof"),
		OffsetY:           data.Float("yof"),
		SmallCapsScale:    data.Float("smallcaps_scale"),
		UnderlinePosition: data.Float("ulpos"),
		UnderlineHeight:   data.Float("ulheight"),
		Align:             blendtext.Align(data.Int("spacemode")),
		AlignY:            blendtext.AlignY(data.Int("align_y")),
		Overflow:          blendtext.Overflow(data.Int("overflow")),
		Resolution:        int(data.Int("resolu")),
	}
	if res := int(data.Int("resolu_ren")); r.render() && res > 0 {
		t.Resolution = res
	}
	var info []Value
	if b := data.Deref("strinfo"); b != nil {
		info = r.f.ElemsAs(b, "CharInfo")
	}
	styles := [4]bool{true}
	for i, ch := range []rune(data.CString("str")) {
		c := blendtext.Char{Rune: ch}
		if i < len(info) {
			c.Flags, c.Material, c.Kern = int(info[i].Int("flag")), int(info[i].Int("mat_nr")), info[i].Float("kern")
		}
		styles[c.Flags&(blendtext.Bold|blendtext.Italic)] = true
		t.Chars = append(t.Chars, c)
	}
	// Only the styles the characters use are read, so an unused style's built-in font is not reported.
	for i, field := range []string{"vfont", "vfontb", "vfonti", "vfontbi"} {
		if styles[i] {
			t.Fonts[i] = r.font(o, data.Deref(field))
		}
	}
	if t.Fonts[0] == nil {
		r.warn("text", o.Name, "its font could not be read, so the text is left out%s", keepGLTF)
		return
	}
	if b := data.Deref("tb"); b != nil {
		boxes := r.f.ElemsAs(b, "TextBox")
		if len(boxes) > 0 {
			t.Box = blendtext.Box{X: boxes[0].Float("x"), Y: boxes[0].Float("y"), W: boxes[0].Float("w"), H: boxes[0].Float("h")}
		}
		if n := int(data.Int("totbox")); n > 1 {
			r.warn("text", o.Name, "the text flows through the first of its %d text boxes only%s", n, keepGLTF)
		}
	}
	if t.Overflow == blendtext.ScaleToFit && t.Box.W > 0 {
		r.warn("text", o.Name, "the text box's scale to fit is left out; the text overflows the box%s", keepGLTF)
		t.Overflow = blendtext.Overflowing
	}
	if b := data.Deref("textoncurve"); b != nil {
		if paths := r.followPaths(b, nil); len(paths) > 0 {
			t.Path = &paths[0]
		}
	}
	o.text = t
	res := t.Layout()
	if len(res.Missing) > 0 {
		r.warn("text", o.Name, "the font has no glyph for %q, left out", string(res.Missing))
	}
	if res.Truncated > 0 {
		r.warn("text", o.Name, "the text box truncates %d lines, left out as Blender leaves them out", res.Truncated)
	}
	o.glyphs = res.Splines
	c := r.curve(o, data, res.Splines)
	cm, err := c.Mesh()
	if err != nil {
		r.warn("text", o.Name, "a glyph's fill could not be triangulated and is left out (%v)%s", err, keepGLTF)
	}
	r.setCurveMesh(o, data, cm)
}

// font reads the font data-block a text object names, packed in the file or from its path through Options.Open; Blender's built-in font is replaced by Go Regular, which is reported. It returns nil for a null pointer, or a font that could not be read, which it reports.
func (r *reader) font(o *Object, b *Block) *blendtext.Font {
	if b == nil {
		return nil
	}
	if ft, ok := r.fonts[b]; ok {
		return ft
	}
	r.fonts[b] = nil
	vf := r.f.View(b)
	// A font of a library is named by a path relative to the library.
	path := vf.f.mainPath(vf.String("name", "filepath"))
	var data []byte
	if pf := vf.Get("packedfile"); pf.Valid() {
		if d := pf.Deref("data"); d != nil {
			n := min(len(d.Data), max(0, int(pf.Int("size"))))
			data = d.Data[:n]
		}
	}
	switch {
	case data != nil:
	case path == builtinFont || path == "":
		ft := r.builtinFont(o.Name)
		r.fonts[b] = ft
		return ft
	case r.open == nil:
		r.warn("text", o.Name, "the font %s is not packed and no directory was given to read it from; the text is left out%s", path, keepGLTF)
		return nil
	default:
		d, err := r.open(path)
		if err != nil {
			r.warn("text", o.Name, "the font %s could not be read (%v); the text is left out%s", path, err, keepGLTF)
			return nil
		}
		data = d
	}
	ft, err := blendtext.ParseFont(data)
	if err != nil {
		r.warn("text", o.Name, "the font %s could not be parsed (%v); the text is left out%s", fontName(vf, path), err, keepGLTF)
		return nil
	}
	r.fonts[b] = ft
	return ft
}

func fontName(vf Value, path string) string {
	if path != "" {
		return path
	}
	return vf.IDName()
}

// followPaths returns the paths of the curve object a text follows, in its own object space, as Blender lays the text along its first, from its splines moved by its modifiers, or its saved ones when moved is nil; nil when the object is not a curve.
func (r *reader) followPaths(b *Block, moved []blendcurve.Spline) []blendcurve.Path {
	ob := r.f.View(b)
	cu := ob.Get("data")
	if ob.Int("type") != 2 || !cu.Valid() {
		return nil
	}
	// A reader of its own, so the curve's settings are reported once, by the curve object itself.
	cr := &reader{f: r.f, sc: &Scene{}, seen: map[string]bool{}}
	if moved == nil {
		moved = cr.splines(cu)
	}
	return cr.curve(&Object{Name: ob.IDName()}, cu, moved).Paths()
}

// builtinFont returns Go Regular in place of Blender's built-in font, reported against target.
func (r *reader) builtinFont(target string) *blendtext.Font {
	r.warn("text", target, "Blender's built-in font is replaced by Go Regular, so its glyphs and widths differ from Blender's; set a font file to keep them")
	if r.goRegular == nil {
		ft, err := blendtext.ParseFont(goregular.TTF)
		if err != nil {
			panic("blend: Go Regular does not parse: " + err.Error())
		}
		r.goRegular = ft
	}
	return r.goRegular
}
