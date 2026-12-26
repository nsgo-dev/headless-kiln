package localize

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Overflow policies.
const (
	OverflowFail = "fail"
	OverflowWarn = "warn"
)

// Default em size range in pixels of a box that gives none.
const (
	DefaultMinSize = 8
	DefaultMaxSize = 64
)

// Recipe is a *.localize.yaml file: which strings to bake into which text boxes of a sign or texture, with which fonts.
type Recipe struct {
	Version  int            `yaml:"version"`
	Strings  []string       `yaml:"strings"`
	Font     string         `yaml:"font"`
	Fallback []string       `yaml:"fallback"`
	Locales  []string       `yaml:"locales"`
	Overflow string         `yaml:"overflow"`
	Sign     *SignRecipe    `yaml:"sign"`
	Texture  *TextureRecipe `yaml:"texture"`
}

// SignRecipe bakes one kiln gen mesh sign per locale, its text box filling the sign's text area.
type SignRecipe struct {
	Type     string   `yaml:"type"`
	Icon     string   `yaml:"icon"`
	BgColor  string   `yaml:"bgColor"`
	FgColor  string   `yaml:"fgColor"`
	Emissive *float64 `yaml:"emissive"`
	Width    float64  `yaml:"width"`
	Height   float64  `yaml:"height"`
	Seed     int64    `yaml:"seed"`
	Text     Box      `yaml:"text"`
}

// TextureRecipe bakes one texture per locale with text boxes over a background colour or image.
type TextureRecipe struct {
	Width      int    `yaml:"width"`
	Height     int    `yaml:"height"`
	Background string `yaml:"background"`
	Image      string `yaml:"image"`
	Boxes      []Box  `yaml:"boxes"`
}

// Box is one named text box and the string key it shows.
type Box struct {
	Name        string     `yaml:"name"`
	Key         string     `yaml:"key"`
	Rect        [4]int     `yaml:"rect"`
	Size        [2]float64 `yaml:"size"`
	Color       string     `yaml:"color"`
	Align       string     `yaml:"align"`
	VAlign      string     `yaml:"valign"`
	Direction   string     `yaml:"direction"`
	MaxLines    int        `yaml:"maxLines"`
	LineSpacing float64    `yaml:"lineSpacing"`
	Overflow    string     `yaml:"overflow"`
}

var (
	aligns     = []string{AlignStart, AlignEnd, AlignLeft, AlignRight, AlignCenter}
	valigns    = []string{VAlignTop, VAlignMiddle, VAlignBottom}
	directions = []string{DirAuto, DirLTR, DirRTL}
	overflows  = []string{OverflowFail, OverflowWarn}
)

// ParseRecipe decodes a *.localize.yaml file strictly and checks it.
func ParseRecipe(data []byte) (*Recipe, error) {
	var r Recipe
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if r.Version != 1 {
		return nil, fmt.Errorf("version must be 1, got %d", r.Version)
	}
	if (r.Sign == nil) == (r.Texture == nil) {
		return nil, errors.New("give exactly one of sign or texture")
	}
	if r.Overflow == "" {
		r.Overflow = OverflowFail
	}
	if !slices.Contains(overflows, r.Overflow) {
		return nil, fmt.Errorf("overflow must be one of %s, got %q", strings.Join(overflows, ", "), r.Overflow)
	}
	if r.Sign != nil {
		b := &r.Sign.Text
		if b.Rect != [4]int{} {
			return nil, errors.New("sign.text takes no rect: the sign's text area is the box")
		}
		if b.Name == "" {
			b.Name = "text"
		}
		if b.Align == "" {
			b.Align = AlignCenter
		}
		if err := checkBox("sign.text", b, r.Overflow); err != nil {
			return nil, err
		}
		return &r, nil
	}
	t := r.Texture
	if t.Width < 0 || t.Height < 0 || t.Width > 8192 || t.Height > 8192 {
		return nil, fmt.Errorf("texture size %dx%d must be within 8192x8192", t.Width, t.Height)
	}
	if t.Image == "" && (t.Width == 0 || t.Height == 0) {
		return nil, errors.New("texture needs width and height, or an image")
	}
	if len(t.Boxes) == 0 {
		return nil, errors.New("texture needs at least one box")
	}
	names := map[string]bool{}
	for i := range t.Boxes {
		b := &t.Boxes[i]
		field := fmt.Sprintf("texture.boxes[%d]", i)
		if b.Name == "" {
			b.Name = b.Key
		}
		if names[b.Name] {
			return nil, fmt.Errorf("%s: box name %q repeats", field, b.Name)
		}
		names[b.Name] = true
		if b.Rect[2] <= 0 || b.Rect[3] <= 0 {
			return nil, fmt.Errorf("%s: rect [x, y, w, h] needs a positive width and height", field)
		}
		if err := checkBox(field, b, r.Overflow); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

func checkBox(field string, b *Box, overflow string) error {
	if b.Key == "" {
		return fmt.Errorf("%s: key is required", field)
	}
	if b.Size == [2]float64{} {
		b.Size = [2]float64{DefaultMinSize, DefaultMaxSize}
	}
	if b.Size[0] <= 0 || b.Size[1] < b.Size[0] || b.Size[1] > 1024 {
		return fmt.Errorf("%s: size [min, max] must be positive, ascending and at most 1024, got %v", field, b.Size)
	}
	if b.Align == "" {
		b.Align = AlignStart
	}
	if b.VAlign == "" {
		b.VAlign = VAlignMiddle
	}
	if b.Direction == "" {
		b.Direction = DirAuto
	}
	if b.Overflow == "" {
		b.Overflow = overflow
	}
	if b.LineSpacing == 0 {
		b.LineSpacing = 1
	}
	for _, e := range []struct {
		name, v string
		set     []string
	}{{"align", b.Align, aligns}, {"valign", b.VAlign, valigns}, {"direction", b.Direction, directions}, {"overflow", b.Overflow, overflows}} {
		if !slices.Contains(e.set, e.v) {
			return fmt.Errorf("%s: %s must be one of %s, got %q", field, e.name, strings.Join(e.set, ", "), e.v)
		}
	}
	if b.MaxLines < 0 || b.LineSpacing < 0 {
		return fmt.Errorf("%s: maxLines and lineSpacing must not be negative", field)
	}
	return nil
}

// Style is the layout style of box b in a w by h pixel area.
func (b Box) Style(w, h float64) Style {
	return Style{Width: w, Height: h, MinSize: b.Size[0], MaxSize: b.Size[1], Align: b.Align, VAlign: b.VAlign, Direction: b.Direction, MaxLines: b.MaxLines, LineSpacing: b.LineSpacing}
}

// Format describes the *.localize.yaml format, reflected from the Go types ParseRecipe decodes, for kiln localize -spec.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[Recipe](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Recipe" {
				return "File"
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Recipe.version":           {Required: true, Doc: "1"},
			"Recipe.strings":           {Doc: "string tables, merged in order: .csv (key, then a column per locale), .po (one locale each), .xlf/.xliff (1.2 or 2.0); -strings adds more"},
			"Recipe.font":              {Default: "regular", Doc: "primary font file, or an embedded Go font (Latin, Greek, Cyrillic); -font replaces it"},
			"Recipe.fallback":          {Doc: "font files tried in order for runes the primary font lacks (CJK, Arabic, Hebrew, Thai...); -font-fallback adds more"},
			"Recipe.locales":           {Doc: "default every locale of the tables; -locales replaces it"},
			"Recipe.overflow":          {Default: OverflowFail, Enum: overflows, Doc: "what a box whose text does not fit at its minimum size does"},
			"Recipe.sign":              {Doc: "bake a kiln gen mesh sign per locale; give sign or texture"},
			"Recipe.texture":           {Doc: "bake a texture per locale"},
			"SignRecipe.type":          {Doc: "as kiln gen mesh sign -type"},
			"SignRecipe.icon":          {Doc: "as kiln gen mesh sign -icon"},
			"SignRecipe.bgColor":       {Doc: "'#rrggbb'; default per sign type"},
			"SignRecipe.fgColor":       {Doc: "'#rrggbb'; default per sign type, and the text colour"},
			"SignRecipe.emissive":      {Doc: "as kiln gen mesh sign -emissive"},
			"SignRecipe.width":         {Unit: "m"},
			"SignRecipe.height":        {Unit: "m"},
			"SignRecipe.text":          {Required: true, Doc: "the text box; it has no rect and aligns center by default"},
			"TextureRecipe.width":      {Unit: "px", Doc: "default the image's"},
			"TextureRecipe.height":     {Unit: "px", Doc: "default the image's"},
			"TextureRecipe.background": {Doc: "'#rrggbb' or '#rrggbbaa'; default transparent"},
			"TextureRecipe.image":      {Doc: "PNG the boxes are drawn over"},
			"TextureRecipe.boxes":      {Required: true},
			"Box.name":                 {Doc: "default the key"},
			"Box.key":                  {Required: true, Doc: "string table key"},
			"Box.rect":                 {Unit: "px", Doc: "[x, y, w, h], y down; textures only"},
			"Box.size":                 {Unit: "px", Default: "[8, 64]", Doc: "[min, max] em size; the largest that fits, in 0.5px steps, is used"},
			"Box.color":                {Doc: "'#rrggbb' or '#rrggbbaa'; default white, or the sign's fgColor"},
			"Box.align":                {Default: AlignStart, Enum: aligns, Doc: "start and end follow the paragraph's direction"},
			"Box.valign":               {Default: VAlignMiddle, Enum: valigns},
			"Box.direction":            {Default: DirAuto, Enum: directions, Doc: "auto takes each paragraph's first strong letter"},
			"Box.maxLines":             {Doc: "0 for as many as the height holds"},
			"Box.lineSpacing":          {Default: "1", Doc: "factor of the primary font's line height"},
			"Box.overflow":             {Enum: overflows, Doc: "default the file's"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "localize",
		Title: "kiln localize: *.localize.yaml, localized variants of a sign or texture; bake with kiln localize <file> -o <dir>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Paths are relative to the file.",
			"Text wraps at spaces, and between Han and kana characters; each paragraph is laid out right to left when its first strong letter is Arabic or Hebrew. Arabic takes its contextual forms from the Unicode presentation forms (no OpenType shaping), so a fallback font for Arabic needs U+FE70-U+FEFF.",
			"A box fails (or, with overflow: warn, warns) when its text does not fit at its minimum size; a missing string or a rune no font has always fails.",
		},
		Root:    root,
		Example: recipeExample,
	}, nil
}

const recipeExample = `version: 1
strings: [shop.csv]
fallback: [NotoSansCJKjp-Regular.otf, NotoNaskhArabic-Regular.ttf]
texture:
  width: 256
  height: 128
  background: '#1d2b3a'
  boxes:
    - {key: shop.name, rect: [16, 12, 224, 64], size: [12, 40], align: center, maxLines: 1}
    - {key: shop.hours, rect: [16, 84, 224, 32], size: [8, 18], align: center, maxLines: 2, overflow: warn}
`
