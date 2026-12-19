// Package uikit draws game UI widget skins for kiln uikit: 9-slice sprites for buttons, panels, sliders, checkboxes, toggles, progress bars, scrollbars, tabs, tooltips and text fields in their interaction states, packed into one atlas per scale, with the Godot, Unity, Unreal and NSGo Game files that use them.
//
// Every sprite is drawn analytically, from signed distances to rounded or chamfered boxes, at each scale rather than resampled, so it is crisp at any size. Every effect fades out within the sprite's 9-slice border, so the middle is one flat colour and the edges vary only across their width: stretching a sprite reproduces, pixel for pixel, the box drawn at the larger size.
package uikit

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
	"image/color"
	"slices"
)

// Options configure a kit.
type Options struct {
	Style   string
	Palette []color.RGBA // accent, surface, text and trim, in that order; missing roles take the style's colours
	Widgets []string     // from Widgets; empty means all
	States  []string     // from States; empty means all
	Scales  []int        // empty means 1
}

// Sprite describes one sprite of the kit, in units (pixels at scale 1).
type Sprite struct {
	Name   string `json:"name"`
	Widget string `json:"widget"`
	Part   string `json:"part,omitempty"`
	State  string `json:"state,omitempty"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Border holds the 9-slice insets left, top, right and bottom; an icon, drawn at its own size, has none.
	Border [4]int `json:"border"`
	Icon   bool   `json:"icon,omitempty"`
	// Pad is how far the drawing reaches past the widget's body, for its shadow and focus ring, left, top, right and bottom: an engine that can draw a frame past a widget's rectangle grows it by this.
	Pad [4]float64 `json:"pad"`
	// Content is the text padding from the body's edges, left, top, right and bottom.
	Content [4]float64 `json:"content"`
	// Text is the colour of text on it, empty when it holds none.
	Text string `json:"text,omitempty"`
	// TextOffset is how far its text moves down, as a pressed button's does.
	TextOffset float64 `json:"textOffset,omitempty"`
}

// Atlas is the kit packed at one scale.
type Atlas struct {
	Scale  int
	Image  *image.NRGBA
	Frames map[string]mediasprite.SpriteRect // by sprite name, in pixels from the top left
	// Sprites are each sprite's own image at this scale, before packing.
	Sprites map[string]*image.NRGBA
}

// Kit is a generated UI skin.
type Kit struct {
	Style   string
	Colors  Colors
	Sprites []Sprite
	Atlases []Atlas

	draws map[string]*partDraw
	c     colors
}

// Colors are the palette a kit was drawn in and the text colours derived from it.
type Colors struct {
	Accent   string `json:"accent"`
	Surface  string `json:"surface"`
	Text     string `json:"text"`
	Trim     string `json:"trim"`
	OnAccent string `json:"onAccent"`
	Field    string `json:"field"`
}

// atlasPad and atlasExtrude keep bilinear sampling of one sprite from reading its neighbours.
const (
	atlasPad     = 2
	atlasExtrude = 1
)

// Generate draws the kit.
func Generate(opts Options) (*Kit, error) {
	if !slices.Contains(Styles, opts.Style) {
		return nil, fmt.Errorf("uikit: unknown style %q", opts.Style)
	}
	if len(opts.Palette) > len(PaletteRoles) {
		return nil, fmt.Errorf("uikit: a palette has at most %d colours, got %d", len(PaletteRoles), len(opts.Palette))
	}
	widgets := opts.Widgets
	if len(widgets) == 0 {
		widgets = Widgets
	}
	states := opts.States
	if len(states) == 0 {
		states = States
	}
	scales := opts.Scales
	if len(scales) == 0 {
		scales = []int{1}
	}
	b := &builder{style: opts.Style, c: newColors(opts.Style, opts.Palette)}
	k := &Kit{Style: opts.Style, draws: map[string]*partDraw{}, c: b.c}
	k.Colors = Colors{Accent: b.c.accent.Hex(), Surface: b.c.surface.Hex(), Text: b.c.text.Hex(), Trim: b.c.trim.Hex(), OnAccent: b.c.onAccent.Hex(), Field: b.c.field.Hex()}
	add := func(widget, part, state string, icon bool) {
		d := b.part(widget, part, state)
		name := SpriteName(widget, part, state)
		k.draws[name] = &d
		s := Sprite{Name: name, Widget: widget, Part: part, State: state, Width: d.w, Height: d.h, Border: d.border, Icon: icon, Pad: d.pad, Content: d.content, TextOffset: d.offset}
		if icon {
			s.Border = [4]int{}
		}
		if d.text.a > 0 {
			s.Text = d.text.Hex()
		}
		k.Sprites = append(k.Sprites, s)
	}
	for _, w := range widgets {
		for _, p := range widgetParts[w] {
			static := len(p.states) == 1
			for _, st := range p.states {
				if static || slices.Contains(states, st) {
					add(w, p.part, st, p.icon)
				}
			}
		}
		if slices.Contains(ringWidgets, w) && slices.Contains(states, "focused") {
			add(w, ringPart, "", false)
		}
	}
	if len(k.Sprites) == 0 {
		return nil, fmt.Errorf("uikit: no sprites: the widgets have none of the states %v", states)
	}
	for _, sc := range scales {
		if sc < 1 || sc > MaxScale {
			return nil, fmt.Errorf("uikit: scale %d is not from 1 to %d", sc, MaxScale)
		}
		a := Atlas{Scale: sc, Sprites: map[string]*image.NRGBA{}, Frames: map[string]mediasprite.SpriteRect{}}
		inputs := make([]mediasprite.SpriteAtlasInput, 0, len(k.Sprites))
		for _, s := range k.Sprites {
			img := k.draws[s.Name].render(sc)
			a.Sprites[s.Name] = img
			inputs = append(inputs, mediasprite.SpriteAtlasInput{Name: s.Name, Image: img})
		}
		packed, err := mediasprite.PackSpriteAtlas(inputs, mediasprite.SpriteAtlasOptions{MaxSize: mediasprite.MaxSpriteAtlasMaxSize, Pad: atlasPad, Extrude: atlasExtrude, Pow2: true})
		if err != nil {
			return nil, fmt.Errorf("uikit: pack the %dx atlas: %w", sc, err)
		}
		a.Image = packed.Image
		for _, e := range packed.Entries {
			a.Frames[e.Name] = e.Frame
		}
		k.Atlases = append(k.Atlases, a)
	}
	return k, nil
}

// Sprite returns the sprite named name.
func (k *Kit) Sprite(name string) (Sprite, bool) {
	i := slices.IndexFunc(k.Sprites, func(s Sprite) bool { return s.Name == name })
	if i < 0 {
		return Sprite{}, false
	}
	return k.Sprites[i], true
}

// RenderStretched draws a 9-slice sprite's box directly at w x h units and scale, which the sprite stretched by its borders to that size reproduces.
func (k *Kit) RenderStretched(name string, w, h, scale int) (*image.NRGBA, error) {
	s, ok := k.Sprite(name)
	if !ok || s.Icon {
		return nil, fmt.Errorf("uikit: %q is not a 9-slice sprite of the kit", name)
	}
	return k.draws[name].renderStretched(w, h, scale), nil
}
