// Package touchkit draws the on-screen touch controls of kiln touchkit, the counterpart of Unity's On-Screen Stick and Button, Godot's TouchScreenButton and Unreal's Touch Interface: stick bases and knobs, d-pads, action buttons with letters or icons and a pause button, each idle and pressed, packed into one atlas per scale, with the NSGo Game touch layout (input.TouchLayout) that places them.
//
// Sprites are drawn as kiln uikit draws its widgets, analytically from signed distances at each scale, and the glyphs from kiln prompts' shapes and label font. The layout is checked by placing it with NSGo Game's own input.TouchControls, so the frames, hit areas and diagnostics are those the game gets.
package touchkit

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

// Presets, as -layout names them.
const (
	PresetTwinStick  = "twin-stick"
	PresetPlatformer = "platformer"
	PresetAction     = "action"
)

// Presets lists the presets.
var Presets = []string{PresetTwinStick, PresetPlatformer, PresetAction}

// presetControls are the presets as -controls lists.
var presetControls = map[string]string{
	PresetTwinStick:  "stick:move,stick:aim,pause",
	PresetPlatformer: "dpad:move,button:jump=arrowUp,button:attack=attack,pause",
	PresetAction:     "stick:move,button:jump=A,button:dodge=B,button:attack=X,button:special=Y,pause",
}

// PresetControls returns a preset as the -controls list it stands for.
func PresetControls(name string) (string, bool) {
	s, ok := presetControls[name]
	return s, ok
}

// Item kinds of a -controls list.
const (
	ItemStick  = "stick"
	ItemDPad   = "dpad"
	ItemButton = "button"
	ItemPause  = "pause"
)

// Item is one entry of a -controls list: kind[:id][=glyph].
type Item struct {
	Kind  string
	ID    string
	Glyph string
}

// MinTarget is the smallest side of a touch target, in points: NSGo Game's input.MinTouchTarget, the 44 points Apple's and Google's guidelines set.
const MinTarget = input.MinTouchTarget

// Defaults of a layout.
const (
	DefaultReferenceWidth  = 844
	DefaultReferenceHeight = 390
	DefaultIdleAfter       = 4 * time.Second
	DefaultIdleAlpha       = 0.35
	DefaultMaxScale        = 1.5
	// MaxButtons is the most action buttons the right-hand cluster holds.
	MaxButtons = 4
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var letterPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,3}$`)

// ParseControls reads a comma-separated -controls list. Each item is stick, dpad, button or pause, then :id (a stick's or d-pad's axes are <id>_x and <id>_y, a d-pad's actions <id>_up and so on, a button's action is its id), then =glyph for a button or the pause button: one to three letters or digits, or an icon from Icons.
func ParseControls(raw string) ([]Item, error) {
	var items []Item
	sticks := 0
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		head, glyph, hasGlyph := strings.Cut(part, "=")
		kind, id, hasID := strings.Cut(head, ":")
		it := Item{Kind: kind, ID: id, Glyph: glyph}
		switch kind {
		case ItemStick:
			if !hasID {
				it.ID = []string{"move", "aim"}[min(sticks, 1)]
			}
			sticks++
		case ItemDPad:
			if !hasID {
				it.ID = "dpad"
			}
		case ItemButton:
			if !hasID {
				return nil, fmt.Errorf("%q: a button needs an id, its action, as in button:jump=A", part)
			}
		case ItemPause:
			if !hasID {
				it.ID = "pause"
			}
			if !hasGlyph {
				it.Glyph = IconPause
			}
		default:
			return nil, fmt.Errorf("%q: unknown kind %q; want stick, dpad, button or pause", part, kind)
		}
		if !idPattern.MatchString(it.ID) {
			return nil, fmt.Errorf("%q: id %q is not lower case letters, digits and underscores starting with a letter", part, it.ID)
		}
		if hasGlyph && (kind == ItemStick || kind == ItemDPad) {
			return nil, fmt.Errorf("%q: a %s takes no glyph", part, kind)
		}
		if it.Glyph != "" && !slices.Contains(Icons, it.Glyph) && !letterPattern.MatchString(it.Glyph) {
			return nil, fmt.Errorf("%q: glyph %q is neither one to three letters or digits nor an icon (%s)", part, it.Glyph, strings.Join(Icons, ", "))
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no controls")
	}
	return items, nil
}

// LayoutOptions configure Layout.
type LayoutOptions struct {
	Reference input.TouchSize
	MaxScale  float64
	IdleAfter time.Duration
	IdleAlpha float64
	Mirrored  bool
}

// Layout lays items out on the reference screen as a touch layout: the first stick or d-pad at the bottom left, a second one at the bottom right, otherwise the buttons at the bottom right (one large, two staggered, three or four in a diamond in the order south, east, west, north), and the pause button at the top right. Lengths follow the reference's shorter side, written for a landscape phone's 390 points.
func Layout(items []Item, o LayoutOptions) (input.TouchLayout, error) {
	l := input.TouchLayout{Version: input.TouchLayoutVersion, Reference: o.Reference, MaxScale: o.MaxScale, IdleAfter: o.IdleAfter, IdleAlpha: o.IdleAlpha, Mirrored: o.Mirrored}
	k := min(o.Reference.Width, o.Reference.Height) / 390
	pt := func(v float64) float64 { return math.Round(v * k) }
	seen := map[string]bool{}
	var pads, buttons, pauses []Item
	for _, it := range items {
		if seen[it.ID] {
			return l, fmt.Errorf("id %q is used twice", it.ID)
		}
		seen[it.ID] = true
		switch it.Kind {
		case ItemStick, ItemDPad:
			pads = append(pads, it)
		case ItemButton:
			buttons = append(buttons, it)
		case ItemPause:
			pauses = append(pauses, it)
		}
	}
	switch {
	case len(pads) > 2:
		return l, fmt.Errorf("%d sticks and d-pads; a layout holds one on each side", len(pads))
	case len(pads) == 2 && len(buttons) > 0:
		return l, fmt.Errorf("with a stick or d-pad on each side there is no room for buttons")
	case len(buttons) > MaxButtons:
		return l, fmt.Errorf("%d buttons; the cluster holds at most %d", len(buttons), MaxButtons)
	case len(pauses) > 1:
		return l, fmt.Errorf("%d pause buttons; a layout has one", len(pauses))
	}
	for i, it := range pads {
		anchor := input.AnchorBottomLeft
		if i == 1 {
			anchor = input.AnchorBottomRight
		}
		c := input.TouchControlSpec{ID: it.ID, Kind: it.Kind, Anchor: anchor, Offset: input.TouchOffset{X: pt(40), Y: pt(30)}, Size: input.TouchSize{Width: pt(150), Height: pt(150)}, Label: label(it.ID)}
		if it.Kind == ItemStick {
			c.AxisX, c.AxisY, c.DeadZone = it.ID+"_x", it.ID+"_y", 0.15
		} else {
			c.Up, c.Down, c.Left, c.Right = it.ID+"_up", it.ID+"_down", it.ID+"_left", it.ID+"_right"
			c.AxisX, c.AxisY = it.ID+"_x", it.ID+"_y"
		}
		l.Controls = append(l.Controls, c)
	}
	// slot is a button's offset from the bottom right corner and its side.
	type slot struct{ x, y, size float64 }
	var slots []slot
	switch len(buttons) {
	case 1:
		slots = []slot{{40, 40, 96}}
	case 2:
		slots = []slot{{36, 36, 96}, {148, 70, 76}}
	default:
		slots = []slot{{100, 20, 72}, {20, 100, 72}, {180, 100, 72}, {100, 180, 72}}
	}
	for i, it := range buttons {
		s := slots[i]
		c := input.TouchControlSpec{ID: it.ID, Kind: input.TouchKindButton, Anchor: input.AnchorBottomRight, Offset: input.TouchOffset{X: pt(s.x), Y: pt(s.y)}, Size: input.TouchSize{Width: pt(s.size), Height: pt(s.size)}, Label: label(it.ID), Action: it.ID}
		setGlyph(&c, it.Glyph)
		l.Controls = append(l.Controls, c)
	}
	for _, it := range pauses {
		c := input.TouchControlSpec{ID: it.ID, Kind: input.TouchKindButton, Anchor: input.AnchorTopRight, Offset: input.TouchOffset{X: pt(16), Y: pt(12)}, Size: input.TouchSize{Width: pt(52), Height: pt(52)}, Label: label(it.ID), Action: it.ID, Mode: input.TouchModeTap, Shape: input.TouchShapeRect}
		setGlyph(&c, it.Glyph)
		l.Controls = append(l.Controls, c)
	}
	if err := input.ValidateTouchLayout(l); err != nil {
		return l, err
	}
	return l, nil
}

// setGlyph writes a glyph into a button's spec as NSGo Game draws it: an icon NSGo Game registers by name, letters as text, and another Kiln icon as its fallback text, since a layout naming an icon the game has not registered does not build.
func setGlyph(c *input.TouchControlSpec, glyph string) {
	switch {
	case glyph == "":
	case slices.Contains(Icons, glyph):
		if _, ok := input.TouchIcon(glyph); ok {
			c.Icon = glyph
			return
		}
		c.Text = iconFallback[glyph]
	default:
		c.Text = glyph
	}
}

// label turns an id such as special_move into the accessibility label Special move.
func label(id string) string {
	s := strings.ReplaceAll(id, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// ParseSize reads WxH in points.
func ParseSize(raw string) (input.TouchSize, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), "x")
	var w, h float64
	if ok {
		_, errW := fmt.Sscan(ws, &w)
		_, errH := fmt.Sscan(hs, &h)
		ok = errW == nil && errH == nil
	}
	if !ok || !(w >= 100 && w <= 8192 && h >= 100 && h <= 8192) {
		return input.TouchSize{}, fmt.Errorf("want WxH in points from 100 to 8192, such as 844x390, got %q", raw)
	}
	return input.TouchSize{Width: w, Height: h}, nil
}

// Insets are the screen edges system UI covers, in points.
type Insets struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// ParseInsets reads one inset for every edge, or left,top,right,bottom.
func ParseInsets(raw string) (Insets, error) {
	var vs []float64
	for part := range strings.SplitSeq(raw, ",") {
		var v float64
		if _, err := fmt.Sscan(strings.TrimSpace(part), &v); err != nil || !(v >= 0 && v <= 1000) {
			return Insets{}, fmt.Errorf("want one inset or left,top,right,bottom in points from 0 to 1000, got %q", raw)
		}
		vs = append(vs, v)
	}
	switch len(vs) {
	case 1:
		return Insets{vs[0], vs[0], vs[0], vs[0]}, nil
	case 4:
		return Insets{vs[0], vs[1], vs[2], vs[3]}, nil
	}
	return Insets{}, fmt.Errorf("want one inset or left,top,right,bottom, got %d values in %q", len(vs), raw)
}
