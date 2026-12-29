package cardface

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
)

// FormatVersion is the only version of the *.cardface.yaml format.
const FormatVersion = 1

// Defaults of a layout that leaves them out, and the bounds of its card size.
const (
	DefaultWidth      = 250
	DefaultHeight     = 350
	MinSide           = 32
	MaxSide           = 2048
	DefaultRadius     = 12
	DefaultFrameWidth = 8
	DefaultBackground = "#f4ecd8"
	DefaultFrameColor = "#5c5c5c"
	DefaultFont       = "regular"
)

// DefaultTrim is the printed card's trim size in millimetres, the common poker card.
var DefaultTrim = [2]float64{63, 88}

// Box and art shapes.
const (
	ShapeRect   = "rect"
	ShapeRound  = "round"
	ShapeCircle = "circle"
)

// How art fills its rectangle: cover crops the image to fill it, contain fits the whole image inside it.
const (
	FitCover   = "cover"
	FitContain = "contain"
)

// ColorFrame, written where a layout takes a colour, is the card's frame colour.
const ColorFrame = "frame"

// Text filters a template field may name after a bar: {type|upper}.
const (
	FilterUpper = "upper"
	FilterLower = "lower"
	FilterTitle = "title"
)

// Fields every card has; effects.<op>.<arg>, attrs.<name> for the card set's attributes and the keys of a layout's cards overrides add more.
const (
	FieldID       = "id"
	FieldName     = "name"
	FieldCost     = "cost"
	FieldType     = "type"
	FieldRarity   = "rarity"
	FieldTarget   = "target"
	FieldKeywords = "keywords"
	FieldUpgrade  = "upgrade"
	FieldRules    = "rules"
	FieldFlavor   = "flavor"
	// FieldArt, set in a layout's cards, replaces the art path for that card.
	FieldArt = "art"
	// AttrsPrefix names a card set attribute in a template: {attrs.faction}.
	AttrsPrefix = "attrs"
)

var (
	builtinFields = []string{FieldID, FieldName, FieldCost, FieldType, FieldRarity, FieldTarget, FieldKeywords, FieldUpgrade, FieldRules, FieldFlavor}
	shapes        = []string{ShapeRect, ShapeRound, ShapeCircle}
	fits          = []string{FitCover, FitContain}
	filters       = []string{FilterUpper, FilterLower, FilterTitle}
	aligns        = []string{localize.AlignStart, localize.AlignEnd, localize.AlignLeft, localize.AlignRight, localize.AlignCenter}
	valigns       = []string{localize.VAlignTop, localize.VAlignMiddle, localize.VAlignBottom}
	overflows     = []string{localize.OverflowFail, localize.OverflowWarn}
	fieldName     = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*$`)
	boxName       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

// Layout is a *.cardface.yaml file: where a card's frame, art and text boxes go, and which deck fields fill them.
type Layout struct {
	Version    int        `yaml:"version"`
	Size       [2]int     `yaml:"size"`
	Trim       [2]float64 `yaml:"trim"`
	Radius     *int       `yaml:"radius"`
	Background string     `yaml:"background"`
	Font       string     `yaml:"font"`
	Fallback   []string   `yaml:"fallback"`
	Strings    []string   `yaml:"strings"`
	Locale     string     `yaml:"locale"`
	Overflow   string     `yaml:"overflow"`
	Frame      Frame      `yaml:"frame"`
	Art        *Art       `yaml:"art"`
	Boxes      []Box      `yaml:"boxes"`
	Back       *Back      `yaml:"back"`
	// Cards adds or replaces fields of single cards, by card id, over what the card set gives them: a rules text, an art path, a flavour line.
	Cards map[string]map[string]string `yaml:"cards"`

	// art and boxes are the parsed templates, set by ParseLayout.
	art   template
	boxes []template
	// fields are the custom fields the cards overrides declare.
	fields []string
}

// Frame is the card's border, coloured by one of its fields.
type Frame struct {
	By      string            `yaml:"by"`
	Colors  map[string]string `yaml:"colors"`
	Default string            `yaml:"default"`
	Width   *int              `yaml:"width"`
}

// Art is the card's picture: an image file, or a model kiln renders, named by a template.
type Art struct {
	Rect       [4]int `yaml:"rect"`
	Path       string `yaml:"path"`
	Fit        string `yaml:"fit"`
	Background string `yaml:"background"`
}

// Box is one text region of the card: a title, a cost or stat badge, a rules text.
type Box struct {
	Name        string     `yaml:"name"`
	Text        string     `yaml:"text"`
	Rect        [4]int     `yaml:"rect"`
	Size        [2]float64 `yaml:"size"`
	Font        string     `yaml:"font"`
	Color       string     `yaml:"color"`
	Fill        string     `yaml:"fill"`
	Stroke      string     `yaml:"stroke"`
	Shape       string     `yaml:"shape"`
	Pad         int        `yaml:"pad"`
	Align       string     `yaml:"align"`
	VAlign      string     `yaml:"valign"`
	MaxLines    int        `yaml:"maxLines"`
	LineSpacing float64    `yaml:"lineSpacing"`
	Overflow    string     `yaml:"overflow"`
}

// Back is the card back every card shares.
type Back struct {
	Background string     `yaml:"background"`
	Frame      string     `yaml:"frame"`
	Image      string     `yaml:"image"`
	Text       string     `yaml:"text"`
	Font       string     `yaml:"font"`
	Color      string     `yaml:"color"`
	Size       [2]float64 `yaml:"size"`
}

// fixDoc is the fix a layout error suggests when it names none of its own.
const fixDoc = "correct the layout to match kiln cardface -spec"

//go:embed default.cardface.yaml
var defaultLayout []byte

// DefaultLayout returns the built-in layout kiln cardface uses without -layout, and its source.
func DefaultLayout() (*Layout, []byte) {
	l, err := ParseLayout("", defaultLayout)
	if err != nil {
		panic(err)
	}
	return l, defaultLayout
}

// ParseLayout decodes a *.cardface.yaml file strictly and checks it; an error carries the field, line and column it is about.
func ParseLayout(file string, data []byte) (*Layout, error) {
	l, err := parseLayout(data)
	if err != nil {
		return nil, loaderr.Locate(err, file, data, fixDoc)
	}
	return l, nil
}

func parseLayout(data []byte) (*Layout, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", "write a version: 1 layout", "cardface: empty layout")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var l Layout
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("cardface: decode layout: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the layout", "cardface: unexpected trailing YAML document")
	}
	if err := l.check(); err != nil {
		return nil, err
	}
	return &l, nil
}

// check validates l and fills its defaults.
func (l *Layout) check() error {
	if l.Version != FormatVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "cardface: unsupported layout version %d", l.Version)
	}
	if l.Size == [2]int{} {
		l.Size = [2]int{DefaultWidth, DefaultHeight}
	}
	if l.Size[0] < MinSide || l.Size[1] < MinSide || l.Size[0] > MaxSide || l.Size[1] > MaxSide {
		return loaderr.Errorf("size", fmt.Sprintf("give a width and height from %d to %d pixels", MinSide, MaxSide), "cardface: card size %v is out of range", l.Size)
	}
	if l.Trim == [2]float64{} {
		l.Trim = DefaultTrim
	}
	if !(l.Trim[0] > 0 && l.Trim[1] > 0 && l.Trim[0] <= 1000 && l.Trim[1] <= 1000) {
		return loaderr.Errorf("trim", "give the printed width and height in millimetres, each up to 1000", "cardface: trim %v is out of range", l.Trim)
	}
	if l.Radius == nil {
		r := DefaultRadius
		l.Radius = &r
	}
	if *l.Radius < 0 || 2**l.Radius > min(l.Size[0], l.Size[1]) {
		return loaderr.Errorf("radius", "give a corner radius from 0 to half the card's shorter side", "cardface: radius %d is out of range", *l.Radius)
	}
	if l.Background == "" {
		l.Background = DefaultBackground
	}
	if l.Font == "" {
		l.Font = DefaultFont
	}
	if l.Overflow == "" {
		l.Overflow = localize.OverflowFail
	}
	if !slices.Contains(overflows, l.Overflow) {
		return loaderr.Errorf("overflow", "use fail or warn", "cardface: unknown overflow rule %q", l.Overflow)
	}

	// Custom fields come first: templates may name them.
	custom := map[string]bool{}
	for _, id := range sortedKeys(l.Cards) {
		for _, k := range sortedKeys(l.Cards[id]) {
			if !fieldName.MatchString(k) || strings.HasPrefix(k, "effects") {
				return loaderr.Errorf(loaderr.Join("cards", id, k), "name fields with a lower-case letter, then letters, digits or '_'", "cardface: card %q overrides field %q, which is not a field name", id, k)
			}
			if !slices.Contains(builtinFields, k) {
				custom[k] = true
			}
		}
	}
	l.fields = sortedKeys(custom)

	if err := l.checkColor("background", l.Background, false); err != nil {
		return err
	}
	if err := l.checkFrame(); err != nil {
		return err
	}
	if a := l.Art; a != nil {
		if err := l.checkRect("art.rect", a.Rect); err != nil {
			return err
		}
		if a.Fit == "" {
			a.Fit = FitCover
		}
		if !slices.Contains(fits, a.Fit) {
			return loaderr.Errorf("art.fit", "use cover or contain", "cardface: unknown art fit %q", a.Fit)
		}
		if a.Background == "" {
			a.Background = "#2b2b33"
		}
		if err := l.checkColor("art.background", a.Background, true); err != nil {
			return err
		}
		if strings.TrimSpace(a.Path) == "" {
			return loaderr.Errorf("art.path", "name the art file, such as art/{id}.png", "cardface: art has no path")
		}
		t, err := l.parseTemplate("art.path", a.Path)
		if err != nil {
			return err
		}
		l.art = t
	}
	names := map[string]bool{}
	l.boxes = make([]template, len(l.Boxes))
	for i := range l.Boxes {
		b := &l.Boxes[i]
		field := fmt.Sprintf("boxes[%d]", i)
		if b.Name == "" {
			b.Name = fmt.Sprintf("box%d", i)
		}
		if !boxName.MatchString(b.Name) || names[b.Name] {
			return loaderr.Errorf(field+".name", "give every box a unique name of letters, digits, '_', '.' or '-'", "cardface: box name %q is invalid or repeats", b.Name)
		}
		names[b.Name] = true
		if err := l.checkRect(field+".rect", b.Rect); err != nil {
			return err
		}
		t, err := l.parseTemplate(field+".text", b.Text)
		if err != nil {
			return err
		}
		l.boxes[i] = t
		if err := checkSize(field+".size", &b.Size); err != nil {
			return err
		}
		if b.Font == "" {
			b.Font = l.Font
		}
		if b.Color == "" {
			b.Color = "#1b1b1b"
		}
		for _, c := range []struct {
			key, v string
			empty  bool
		}{{"color", b.Color, false}, {"fill", b.Fill, true}, {"stroke", b.Stroke, true}} {
			if err := l.checkColor(field+"."+c.key, c.v, c.empty); err != nil {
				return err
			}
		}
		if b.Shape == "" {
			b.Shape = ShapeRect
		}
		if b.Align == "" {
			b.Align = localize.AlignCenter
		}
		if b.VAlign == "" {
			b.VAlign = localize.VAlignMiddle
		}
		if b.Overflow == "" {
			b.Overflow = l.Overflow
		}
		if b.LineSpacing == 0 {
			b.LineSpacing = 1
		}
		for _, e := range []struct {
			key, v string
			set    []string
		}{{"shape", b.Shape, shapes}, {"align", b.Align, aligns}, {"valign", b.VAlign, valigns}, {"overflow", b.Overflow, overflows}} {
			if !slices.Contains(e.set, e.v) {
				return loaderr.Errorf(field+"."+e.key, "use "+strings.Join(e.set, ", "), "cardface: box %s has unknown %s %q", b.Name, e.key, e.v)
			}
		}
		if b.Pad < 0 || 2*b.Pad >= min(b.Rect[2], b.Rect[3]) {
			return loaderr.Errorf(field+".pad", "give a padding under half the box's shorter side", "cardface: box %s pad %d is out of range", b.Name, b.Pad)
		}
		if b.MaxLines < 0 || b.LineSpacing < 0 || math.IsNaN(b.LineSpacing) {
			return loaderr.Errorf(field, "make maxLines and lineSpacing non-negative", "cardface: box %s has a negative maxLines or lineSpacing", b.Name)
		}
	}
	if b := l.Back; b != nil {
		if b.Background == "" {
			b.Background = "#1d2b3a"
		}
		if b.Frame == "" {
			b.Frame = "#c9962b"
		}
		if b.Font == "" {
			b.Font = l.Font
		}
		if b.Color == "" {
			b.Color = b.Frame
		}
		for _, c := range []struct{ key, v string }{{"background", b.Background}, {"frame", b.Frame}, {"color", b.Color}} {
			if c.v == ColorFrame {
				return loaderr.Errorf("back."+c.key, "write '#rrggbb'; the back has no frame field", "cardface: back %s cannot be frame", c.key)
			}
			if err := l.checkColor("back."+c.key, c.v, false); err != nil {
				return err
			}
		}
		if err := checkSize("back.size", &b.Size); err != nil {
			return err
		}
	}
	return nil
}

func (l *Layout) checkFrame() error {
	f := &l.Frame
	if f.Width == nil {
		w := DefaultFrameWidth
		f.Width = &w
	}
	if *f.Width < 0 || 2**f.Width >= min(l.Size[0], l.Size[1]) {
		return loaderr.Errorf("frame.width", "give a border width under half the card's shorter side", "cardface: frame width %d is out of range", *f.Width)
	}
	if f.Default == "" {
		f.Default = DefaultFrameColor
	}
	if f.Default == ColorFrame {
		return loaderr.Errorf("frame.default", "write '#rrggbb'", "cardface: the frame's default colour cannot be frame")
	}
	if err := l.checkColor("frame.default", f.Default, false); err != nil {
		return err
	}
	if f.By != "" && !l.knownField(f.By) {
		return loaderr.Errorf("frame.by", "name a card field: "+strings.Join(builtinFields, ", ")+", effects.<op>.<arg> or a field the cards overrides set", "cardface: frame colours by unknown field %q", f.By)
	}
	if f.By == "" && len(f.Colors) > 0 {
		return loaderr.Errorf("frame.colors", "set frame.by to the field the colours are keyed by", "cardface: frame colours without frame.by")
	}
	for _, k := range sortedKeys(f.Colors) {
		if f.Colors[k] == ColorFrame {
			return loaderr.Errorf(loaderr.Join("frame.colors", k), "write '#rrggbb'", "cardface: a frame colour cannot be frame")
		}
		if err := l.checkColor(loaderr.Join("frame.colors", k), f.Colors[k], false); err != nil {
			return err
		}
	}
	return nil
}

func (l *Layout) checkColor(field, v string, empty bool) error {
	if v == "" && empty || v == ColorFrame {
		return nil
	}
	if _, err := localize.ParseColor(v); err != nil {
		return loaderr.Errorf(field, "write '#rrggbb', '#rrggbbaa' or frame", "cardface: %v", err)
	}
	return nil
}

func (l *Layout) checkRect(field string, r [4]int) error {
	if r[2] <= 0 || r[3] <= 0 || r[0] < 0 || r[1] < 0 || r[0]+r[2] > l.Size[0] || r[1]+r[3] > l.Size[1] {
		return loaderr.Errorf(field, fmt.Sprintf("give [x, y, w, h] with a positive size inside the %dx%d card", l.Size[0], l.Size[1]), "cardface: rect %v is not inside the card", r)
	}
	return nil
}

func checkSize(field string, s *[2]float64) error {
	if *s == [2]float64{} {
		*s = [2]float64{localize.DefaultMinSize, 24}
	}
	if !(s[0] > 0) || s[1] < s[0] || s[1] > 512 {
		return loaderr.Errorf(field, "give [min, max] em sizes in pixels, positive, ascending and at most 512", "cardface: size %v is out of range", *s)
	}
	return nil
}

// knownField reports whether a template or frame.by may name f.
func (l *Layout) knownField(f string) bool {
	if slices.Contains(builtinFields, f) || slices.Contains(l.fields, f) {
		return true
	}
	parts := strings.Split(f, ".")
	if len(parts) == 2 && parts[0] == AttrsPrefix && fieldName.MatchString(parts[1]) {
		return true
	}
	return len(parts) == 3 && parts[0] == "effects" && slices.Contains(deck.Operations(), parts[1]) && fieldName.MatchString(parts[2])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Format describes the *.cardface.yaml format, reflected from Layout, for kiln spec cardface and kiln cardface -spec.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[Layout](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Layout" {
				return "File"
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Layout.version":    {Required: true, Doc: "1"},
			"Layout.size":       {Unit: "px", Default: "[250, 350]", Doc: "[w, h]; every rect is [x, y, w, h] in it, y down"},
			"Layout.trim":       {Unit: "mm", Default: "[63, 88]", Doc: "printed size for -print, the same shape as size"},
			"Layout.radius":     {Unit: "px", Default: "12", Doc: "corner radius; print sheets cut square"},
			"Layout.background": {Default: DefaultBackground},
			"Layout.font":       {Default: DefaultFont, Doc: "font file, or regular, bold, italic, bolditalic, mono, monobold"},
			"Layout.fallback":   {Doc: "font files for runes the font lacks"},
			"Layout.strings":    {Doc: "string tables (.csv, .po, .xlf) translating card names, texts and flavours"},
			"Layout.locale":     {Doc: "default the tables' first"},
			"Layout.overflow":   {Default: localize.OverflowFail, Enum: overflows, Doc: "text that does not fit at its minimum size"},
			"Layout.cards":      {Doc: "{id: {field: text}}: set rules, flavor, art or a new field for one card, over the card set's"},
			"Frame.by":          {Doc: "the field colors are keyed by, such as rarity or type"},
			"Frame.colors":      {Doc: "{value: colour}"},
			"Frame.default":     {Default: DefaultFrameColor},
			"Frame.width":       {Unit: "px", Default: "8"},
			"Art.rect":          {Required: true, Unit: "px"},
			"Art.path":          {Required: true, Doc: "template, such as art/{id}.png; a .glb or kiln model file is rendered"},
			"Art.fit":           {Default: FitCover, Enum: fits},
			"Art.background":    {Default: "#2b2b33"},
			"Box.name":          {Default: "box<i>"},
			"Box.text":          {Doc: "template; an empty result skips the box"},
			"Box.rect":          {Required: true, Unit: "px"},
			"Box.size":          {Unit: "px", Default: "[8, 24]", Doc: "[min, max] em size; it shrinks in 0.5px steps to fit"},
			"Box.font":          {Doc: "default the file's"},
			"Box.color":         {Default: "#1b1b1b"},
			"Box.fill":          {Doc: "shape fill"},
			"Box.stroke":        {Doc: "2px shape outline"},
			"Box.shape":         {Default: ShapeRect, Enum: shapes},
			"Box.pad":           {Unit: "px", Doc: "text inset; a circle insets to its square"},
			"Box.align":         {Default: localize.AlignCenter, Enum: aligns},
			"Box.valign":        {Default: localize.VAlignMiddle, Enum: valigns},
			"Box.maxLines":      {Doc: "0 for as many as fit"},
			"Box.lineSpacing":   {Default: "1"},
			"Box.overflow":      {Enum: overflows, Doc: "default the file's"},
			"Back.background":   {Default: "#1d2b3a"},
			"Back.frame":        {Default: "#c9962b"},
			"Back.image":        {Doc: "PNG or JPEG centred inside the frame"},
			"Back.text":         {Doc: "a title, as written"},
			"Back.color":        {Doc: "default frame"},
			"Back.size":         {Unit: "px", Default: "[8, 24]"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "cardface",
		Title: "kiln cardface: *.cardface.yaml, a card face layout filled from an NSGo Game card set (kiln spec cardset); render with kiln cardface <cards.yaml> -layout <file> -o <dir>",
		Notes: []string{
			"Types: s string, i integer, n number, [t] list, {name:t} mapping. ! required, =default. Paths are relative to the file.",
			"Templates write {field} or {field|upper}, {field|lower}, {field|title}: id, name, cost, type, rarity, target, keywords, upgrade, rules (from the effects), effects.<op>.<arg> or a cards field. A colour is '#rrggbb', '#rrggbbaa' or frame.",
		},
		Root:    root,
		Example: string(defaultLayout),
	}, nil
}
