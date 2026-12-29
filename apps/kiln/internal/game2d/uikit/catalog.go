package uikit

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
)

// Styles are the looks a kit is drawn in.
var Styles = []string{"flat", "bevel", "fantasy", "scifi"}

// Widgets are the widgets a kit holds, in the order the atlas and engine files list them.
var Widgets = []string{"button", "panel", "slider", "checkbox", "toggle", "progress", "scrollbar", "tab", "tooltip", "textfield"}

// States are the interaction states a widget part is drawn in.
var States = []string{"normal", "hover", "pressed", "disabled", "focused"}

// PaletteRoles name the palette's colours in the order -palette lists them.
var PaletteRoles = []string{"accent", "surface", "text", "trim"}

// partDef is one picture of a widget: a 9-slice box or a fixed-size icon, drawn in the states it has.
type partDef struct {
	part   string
	states []string
	icon   bool
}

var (
	allStates  = States
	staticOnly = []string{"normal"}
)

// widgetParts lists each widget's parts. A part that has only the normal state is static and is drawn whatever -states asks for.
var widgetParts = map[string][]partDef{
	"button":    {{part: "", states: allStates}},
	"panel":     {{part: "", states: staticOnly}},
	"slider":    {{part: "track", states: []string{"normal", "disabled"}}, {part: "fill", states: []string{"normal", "disabled"}}, {part: "thumb", states: allStates, icon: true}},
	"checkbox":  {{part: "off", states: allStates, icon: true}, {part: "on", states: allStates, icon: true}},
	"toggle":    {{part: "off", states: allStates, icon: true}, {part: "on", states: allStates, icon: true}},
	"progress":  {{part: "bg", states: staticOnly}, {part: "fill", states: staticOnly}, {part: "fill_danger", states: staticOnly}},
	"scrollbar": {{part: "track", states: staticOnly}, {part: "thumb", states: []string{"normal", "hover", "pressed"}}},
	"tab":       {{part: "", states: allStates}},
	"tooltip":   {{part: "", states: staticOnly}},
	"textfield": {{part: "", states: []string{"normal", "hover", "disabled", "focused"}}},
}

// ringWidgets get a ring-only focus sprite, for engines that draw focus over the widget's current state (Godot's focus style box, NSGo Game's focus box).
var ringWidgets = []string{"button", "tab", "textfield"}

// ringPart names the ring-only focus sprite's part.
const ringPart = "focusring"

// SpriteName is a sprite's name in the atlas and engine files: the widget, its part when it has several, and its state, joined by underscores.
func SpriteName(widget, part, state string) string {
	name := widget
	for _, s := range []string{part, state} {
		if s != "" {
			name += "_" + s
		}
	}
	return name
}

// ParseList splits a comma-separated list, trims and lowercases each item, drops duplicates and checks each against allowed; empty means all of allowed.
func ParseList(raw string, allowed []string, what string) ([]string, error) {
	var out []string
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		if !slices.Contains(allowed, item) {
			return nil, fmt.Errorf("unknown %s %q, want %s", what, item, strings.Join(allowed, ", "))
		}
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return slices.Clone(allowed), nil
	}
	// Keep the canonical order so output does not depend on how the list was written.
	slices.SortFunc(out, func(a, b string) int { return slices.Index(allowed, a) - slices.Index(allowed, b) })
	return out, nil
}

// MaxScale is the largest -scale.
const MaxScale = 8

// ParseScales parses a comma-separated list of integer scales from 1 to MaxScale, sorted and without duplicates.
func ParseScales(raw string) ([]int, error) {
	var out []int
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		v, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(item), "x"))
		if err != nil || v < 1 || v > MaxScale {
			return nil, fmt.Errorf("scale %q is not a whole number from 1 to %d", item, MaxScale)
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return []int{1}, nil
	}
	slices.Sort(out)
	return out, nil
}

// ParsePaletteColors parses a comma-separated list of #RRGGBB colours in PaletteRoles order.
func ParsePaletteColors(raw string) ([]color.RGBA, error) {
	var out []color.RGBA
	for item := range strings.SplitSeq(raw, ",") {
		item = strings.TrimPrefix(strings.TrimSpace(item), "#")
		if item == "" {
			continue
		}
		v, err := strconv.ParseUint(item, 16, 32)
		if len(item) != 6 || err != nil {
			return nil, fmt.Errorf("%q is not a colour RRGGBB", item)
		}
		out = append(out, color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255})
	}
	if len(out) > len(PaletteRoles) {
		return nil, fmt.Errorf("%d colours, but a palette has at most %d (%s)", len(out), len(PaletteRoles), strings.Join(PaletteRoles, ", "))
	}
	return out, nil
}

// defaultPalettes are each style's accent, surface, text and trim.
var defaultPalettes = map[string][4]uint32{
	"flat":    {0x5b7cfa, 0x1f2430, 0xeef1f8, 0x8a93a8},
	"bevel":   {0x3a86d4, 0xd8dde4, 0x1d242e, 0x2a3442},
	"fantasy": {0x8e2b20, 0xe8d4a6, 0x3a2513, 0xc99a3b},
	"scifi":   {0x22d3ee, 0x0b1622, 0xd6f6ff, 0xff4d8d},
}

// colors are a kit's palette and the colours derived from it.
type colors struct {
	accent, surface, text, trim rgba
	onAccent                    rgba // text on the accent
	field                       rgba // text field and unchecked box face
	fieldText                   rgba
	tooltip, tooltipText        rgba
	dark                        bool // the surface is dark
}

// newColors fills the roles pal leaves out with the style's defaults and derives the rest.
func newColors(style string, pal []color.RGBA) colors {
	def := defaultPalettes[style]
	role := func(i int) rgba {
		if i < len(pal) {
			c := pal[i]
			return rgba{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, 1}
		}
		return hexColor(def[i])
	}
	c := colors{accent: role(0), surface: role(1), text: role(2), trim: role(3)}
	c.dark = c.surface.luminance() < 0.18
	white, ink := rgba{1, 1, 1, 1}, rgba{0.07, 0.08, 0.1, 1}
	// Button labels are large, medium-weight text, for which WCAG asks 3:1; white reads as the label colour of most kits, so it wins whenever it is enough.
	c.onAccent = readableOn(c.accent, white, ink)
	if contrast(c.accent, white) >= 3 {
		c.onAccent = white
	}
	if c.dark {
		c.field = c.surface.darken(0.28)
		c.tooltip = c.surface.darken(0.55)
	} else {
		c.field = c.surface.lighten(0.7)
		c.tooltip = c.text.mix(c.surface, 0.08)
	}
	c.fieldText = readableOn(c.field, c.text, readableOn(c.field, white, ink))
	c.tooltipText = readableOn(c.tooltip, white, ink)
	return c
}

// disabled greys a colour out toward the surface.
func (c colors) disabled(v rgba) rgba {
	return v.desaturate(0.8).mix(c.surface.withAlpha(v.a), 0.45)
}

// state shifts a face colour for an interaction state.
func (c colors) state(v rgba, state string) rgba {
	switch state {
	case "hover":
		if v.luminance() > 0.75 {
			return v.darken(0.05)
		}
		return v.lighten(0.12)
	case "pressed":
		return v.darken(0.16)
	case "disabled":
		return c.disabled(v)
	}
	return v
}

// stateText is the text colour of a part whose normal text is v.
func (c colors) stateText(v rgba, state string) rgba {
	if state == "disabled" {
		return c.disabled(v).mix(c.surface, 0.25)
	}
	return v
}

// Hex writes a colour as #rrggbb, or #rrggbbaa when it is not opaque.
func (v rgba) Hex() string {
	s := fmt.Sprintf("#%02x%02x%02x", to8(v.r), to8(v.g), to8(v.b))
	if a := to8(v.a); a != 255 {
		s += fmt.Sprintf("%02x", a)
	}
	return s
}
