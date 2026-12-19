// Package inputprompts draws the input prompt glyphs of kiln prompts: keyboard keys, mouse buttons and gamepad buttons in one style, packed into an atlas, with the NSGo Game glyph set that names them by input token.
//
// Every glyph is drawn from signed distances to generic shapes and letters, never platform logos or brand marks, and in the colours the caller picks rather than any console's button colours.
package inputprompts

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/sfnt"
)

// Styles.
const (
	StyleFlat    = "flat"
	StyleOutline = "outline"
	Style3D      = "3d"
)

// Styles lists the styles.
var Styles = []string{StyleFlat, StyleOutline, Style3D}

// Device groups, as -devices names them.
const (
	Keyboard = "keyboard"
	Mouse    = "mouse"
	Gamepad  = "gamepad"
)

// Devices lists the device groups.
var Devices = []string{Keyboard, Mouse, Gamepad}

// Sizes, in pixels.
const (
	DefaultSize = 64
	MinSize     = 12
	MaxSize     = 256
	// Pad is the empty gutter between packed sprites.
	Pad = 2
)

// PressedSuffix ends the name of a sprite's pressed variant.
const PressedSuffix = "_pressed"

// Default colours.
var (
	DefaultFG = color.NRGBA{0xF5, 0xF6, 0xF8, 0xFF}
	DefaultBG = color.NRGBA{0x2B, 0x30, 0x3B, 0xFF}
)

// Options configure Build.
type Options struct {
	Style string
	// Size is the height of a key or button in pixels; wide keys, bumpers and triggers scale with it.
	Size   int
	FG, BG color.NRGBA
	// Outline is the border colour; nil takes the style's.
	Outline *color.NRGBA
	// Font is TrueType or OpenType data for the labels; nil takes Go Bold.
	Font []byte
	// Pressed adds a pressed variant of every sprite, named with PressedSuffix.
	Pressed bool
	// Devices are device groups from Devices; empty means all.
	Devices []string
	// Tokens keep only the entries for these input tokens or sprite names; empty means all.
	Tokens []string
}

// Sprite is one packed sprite: where it is on the atlas and what it shows.
type Sprite struct {
	Name    string `json:"name"`
	Device  string `json:"device"`
	Glyph   string `json:"glyph"`
	Pressed bool   `json:"pressed,omitempty"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	// AliasOf names the sprite whose identical pixels this one shares.
	AliasOf string `json:"aliasOf,omitempty"`
}

// Atlas is a packed set of prompt glyphs.
type Atlas struct {
	Image   *image.NRGBA
	Sprites []Sprite // by name
	// Glyphs maps every device family and input token to its sprite, as input.ParseGlyphSet reads it.
	Glyphs *input.GlyphSet
	// Family is the label font's family name.
	Family string
	// Efficiency is the packed sprite area over the atlas area, in percent.
	Efficiency float64
}

// Crop returns a copy of the sprite's pixels.
func (a *Atlas) Crop(s Sprite) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, s.W, s.H))
	for y := range s.H {
		copy(out.Pix[out.PixOffset(0, y):][:s.W*4], a.Image.Pix[a.Image.PixOffset(s.X, s.Y+y):][:s.W*4])
	}
	return out
}

// ParseColor reads #rrggbb or #rrggbbaa, the # optional.
func ParseColor(s string) (color.NRGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(h, 16, 32)
	if (len(h) != 6 && len(h) != 8) || err != nil {
		return color.NRGBA{}, fmt.Errorf("want #rrggbb or #rrggbbaa, got %q", s)
	}
	if len(h) == 6 {
		v = v<<8 | 0xff
	}
	return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// Validate checks the options a caller sets, not the font data.
func Validate(opts Options) error {
	if !slices.Contains(Styles, opts.Style) {
		return fmt.Errorf("unknown style %q (want %s)", opts.Style, strings.Join(Styles, ", "))
	}
	if opts.Size < MinSize || opts.Size > MaxSize {
		return fmt.Errorf("size must lie in %d..%d pixels, got %d", MinSize, MaxSize, opts.Size)
	}
	for _, d := range opts.Devices {
		if !slices.Contains(Devices, d) {
			return fmt.Errorf("unknown device %q (want %s)", d, strings.Join(Devices, ", "))
		}
	}
	return nil
}

// drawn is one sprite drawn on its own.
type drawn struct {
	name    string
	g       *glyph
	pressed bool
	img     *image.NRGBA
}

// drawAll draws every selected glyph, and its pressed variant with Pressed, on its own.
func drawAll(opts Options) ([]drawn, []glyph, *sfnt.Font, error) {
	if err := Validate(opts); err != nil {
		return nil, nil, nil, err
	}
	data := opts.Font
	if data == nil {
		data = gobold.TTF
	}
	fnt, err := fontatlas.ParseFont(data)
	if err != nil {
		return nil, nil, nil, err
	}
	s := float64(opts.Size)
	glyphs := catalog(func(text string, em float64) float64 {
		return textWidth(newFace(fnt, em*s), text) / s
	})
	glyphs, err = selectGlyphs(glyphs, opts.Devices, opts.Tokens)
	if err != nil {
		return nil, nil, nil, err
	}
	var jobs []drawn
	for i := range glyphs {
		jobs = append(jobs, drawn{g: &glyphs[i], name: glyphs[i].icon})
		if opts.Pressed {
			jobs = append(jobs, drawn{g: &glyphs[i], pressed: true, name: glyphs[i].icon + PressedSuffix})
		}
	}
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.GOMAXPROCS(0), len(jobs)) {
		wg.Go(func() {
			faces := map[float64]font.Face{}
			face := func(px float64) font.Face {
				f, ok := faces[px]
				if !ok {
					f = newFace(fnt, px)
					faces[px] = f
				}
				return f
			}
			for i := range next {
				j := &jobs[i]
				j.img = j.g.art.render(s, newLook(opts.Style, opts.FG, opts.BG, opts.Outline, j.pressed), face)
			}
		})
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wg.Wait()
	return jobs, glyphs, fnt, nil
}

// Build draws and packs the glyphs.
func Build(opts Options) (*Atlas, error) {
	jobs, glyphs, fnt, err := drawAll(opts)
	if err != nil {
		return nil, err
	}
	inputs := make([]mediasprite.SpriteAtlasInput, len(jobs))
	for i, j := range jobs {
		inputs[i] = mediasprite.SpriteAtlasInput{Name: j.name, Image: j.img}
	}
	packed, err := mediasprite.PackSpriteAtlas(inputs, mediasprite.SpriteAtlasOptions{MaxSize: mediasprite.MaxSpriteAtlasMaxSize, Pad: Pad, Alias: true})
	if err != nil {
		return nil, err
	}
	// The packer only places the sprites: its own drawing goes through premultiplied colour, which would shift the colour of faint edge pixels, so the sprites are copied here.
	a := &Atlas{Image: image.NewNRGBA(image.Rect(0, 0, packed.Width, packed.Height)), Efficiency: packed.Efficiency}
	byName := map[string]int{}
	for i, j := range jobs {
		byName[j.name] = i
	}
	for _, e := range packed.Entries {
		i := byName[e.Name]
		j := jobs[i]
		if e.AliasOf == "" {
			src := j.img
			for y := range e.Frame.H {
				copy(a.Image.Pix[a.Image.PixOffset(e.Frame.X, e.Frame.Y+y):][:e.Frame.W*4], src.Pix[src.PixOffset(0, y):][:e.Frame.W*4])
			}
		}
		a.Sprites = append(a.Sprites, Sprite{Name: e.Name, Device: j.g.device, Glyph: j.g.label, Pressed: j.pressed, X: e.Frame.X, Y: e.Frame.Y, W: e.Frame.W, H: e.Frame.H, AliasOf: e.AliasOf})
	}
	slices.SortFunc(a.Sprites, func(x, y Sprite) int { return strings.Compare(x.Name, y.Name) })

	a.Glyphs = &input.GlyphSet{Version: input.GlyphSetVersion, Devices: map[string]map[string]input.Prompt{}}
	for _, g := range glyphs {
		for _, b := range g.binds {
			m := a.Glyphs.Devices[b.family]
			if m == nil {
				m = map[string]input.Prompt{}
				a.Glyphs.Devices[b.family] = m
			}
			if old, dup := m[b.token]; dup {
				return nil, fmt.Errorf("inputprompts: %s/%s is drawn by both %s and %s", b.family, b.token, old.Icon, g.icon)
			}
			m[b.token] = input.Prompt{Label: "[" + g.label + "]", Icon: g.icon, Glyph: g.label}
		}
	}
	if err := input.ValidateGlyphSet(a.Glyphs); err != nil {
		return nil, err
	}
	var b sfnt.Buffer
	if name, err := fnt.Name(&b, sfnt.NameIDFamily); err == nil {
		a.Family = name
	}
	return a, nil
}

// selectGlyphs keeps the glyphs of the device groups and, with tokens, only the entries for those tokens or sprite names.
func selectGlyphs(all []glyph, devices, tokens []string) ([]glyph, error) {
	if len(devices) == 0 {
		devices = Devices
	}
	want := map[string]bool{}
	for _, t := range tokens {
		want[t] = false
	}
	var out []glyph
	for _, g := range all {
		if !slices.Contains(devices, g.device) {
			continue
		}
		if len(tokens) == 0 {
			out = append(out, g)
			continue
		}
		if _, ok := want[g.icon]; ok {
			want[g.icon] = true
			out = append(out, g)
			continue
		}
		var binds []binding
		for _, b := range g.binds {
			if _, ok := want[b.token]; ok {
				want[b.token] = true
				binds = append(binds, b)
			}
		}
		if len(binds) > 0 {
			g.binds = binds
			out = append(out, g)
		}
	}
	var missing []string
	for _, t := range slices.Sorted(maps.Keys(want)) {
		if !want[t] {
			missing = append(missing, strconv.Quote(t))
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no %s glyph has the token or sprite name %s", strings.Join(devices, ", "), strings.Join(missing, ", "))
	}
	if len(out) == 0 {
		return nil, errors.New("no glyphs to draw")
	}
	return out, nil
}
