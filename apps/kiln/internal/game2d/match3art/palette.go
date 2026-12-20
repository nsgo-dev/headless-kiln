// Package match3art draws the tile art of a match-3 game in NSGo Game's own terms (pkg/match3) for kiln matchset: a piece per colour, each with its own silhouette, every special kind's variant, every blocker kind's hit-point stages and pop and hint animations, packed into a TexturePacker atlas that sprite.LoadAtlas reads. It also checks that the colours stay apart under colour-vision deficiencies with pkg/a11y, play-tests a level with match3.Simulate and draws a sample board.
package match3art

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
)

// Color is one piece colour: its 1-based match3 colour ID, its name (a match3 level's colors entry), its RGB and the silhouette that tells it apart without colour.
type Color struct {
	ID    int         `json:"id"`
	Name  string      `json:"name"`
	Hex   string      `json:"hex"`
	Shape Shape       `json:"shape"`
	RGB   color.NRGBA `json:"-"`
}

// hue is a built-in colour and the silhouette it is drawn with.
type hue struct {
	name  string
	rgb   uint32
	shape Shape
}

// hues are the built-in colours in the order -colors takes them. After a11y.Simulate under protanopia, deuteranopia or tritanopia the first six stay at least 55 apart in a11y.ColorDistance's sRGB units, and all eight at least 46.
var hues = []hue{
	{"red", 0xD72D2D, ShapeCircle},
	{"orange", 0xFF9F1C, ShapeSquare},
	{"yellow", 0xFFE860, ShapeStar},
	{"green", 0x1FAF6E, ShapeTriangle},
	{"blue", 0x2259D6, ShapeDiamond},
	{"purple", 0xC86AEA, ShapeHexagon},
	{"pink", 0xFFA3C8, ShapeHeart},
	{"white", 0xF2F5F8, ShapeCrescent},
}

// MaxColors is the most colours a set has: one per silhouette. match3 itself sets no upper bound.
var MaxColors = len(hues)

// ColorNames are the built-in colour names in -colors order.
func ColorNames() []string {
	out := make([]string, len(hues))
	for i, h := range hues {
		out[i] = h.name
	}
	return out
}

func rgbOf(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func hexOf(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// DefaultColors returns the first n built-in colours.
func DefaultColors(n int) ([]Color, error) {
	if n < 3 || n > MaxColors {
		return nil, fmt.Errorf("a match-3 set has 3 to %d colours (match3 needs 3, and there are %d silhouettes), got %d", MaxColors, MaxColors, n)
	}
	out := make([]Color, n)
	for i := range n {
		h := hues[i]
		out[i] = Color{ID: i + 1, Name: h.name, RGB: rgbOf(h.rgb), Hex: hexOf(rgbOf(h.rgb)), Shape: h.shape}
	}
	return out, nil
}

// NamedColors returns a colour for each of a level's colour names, in order: a name of a built-in colour takes its RGB and silhouette, and the other names take the built-in colours no name took, in order.
func NamedColors(names []string) ([]Color, error) {
	if len(names) < 3 || len(names) > MaxColors {
		return nil, fmt.Errorf("a match-3 set has 3 to %d colours, one per silhouette, got %d", MaxColors, len(names))
	}
	used := map[int]bool{}
	pick := make([]int, len(names))
	for i, n := range names {
		pick[i] = -1
		if j := slices.IndexFunc(hues, func(h hue) bool { return h.name == strings.ToLower(n) }); j >= 0 && !used[j] {
			pick[i], used[j] = j, true
		}
	}
	next := 0
	out := make([]Color, len(names))
	for i, n := range names {
		if pick[i] < 0 {
			for used[next] {
				next++
			}
			pick[i], used[next] = next, true
		}
		h := hues[pick[i]]
		out[i] = Color{ID: i + 1, Name: n, RGB: rgbOf(h.rgb), Hex: hexOf(rgbOf(h.rgb)), Shape: h.shape}
	}
	return out, nil
}

// PaletteEntry is one -palette entry: an optional name and an RGB.
type PaletteEntry struct {
	Name string
	RGB  color.NRGBA
}

// ParsePalette reads comma-separated entries, each #rrggbb or name=#rrggbb (the # optional).
func ParsePalette(s string) ([]PaletteEntry, error) {
	var out []PaletteEntry
	for f := range strings.SplitSeq(s, ",") {
		f = strings.TrimSpace(f)
		name, hex, ok := strings.Cut(f, "=")
		if !ok {
			name, hex = "", f
		}
		name = strings.TrimSpace(name)
		hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
		v, err := strconv.ParseUint(hex, 16, 32)
		if len(hex) != 6 || err != nil {
			return nil, fmt.Errorf("want #rrggbb or name=#rrggbb, got %q", f)
		}
		out = append(out, PaletteEntry{Name: name, RGB: rgbOf(uint32(v))})
	}
	return out, nil
}

// WithPalette returns colours with the entries' RGB in place of the built-in ones, each keeping its silhouette, and an entry's name in place of the colour's when it has one.
func WithPalette(colors []Color, entries []PaletteEntry) ([]Color, error) {
	if len(entries) != len(colors) {
		return nil, fmt.Errorf("-palette has %d entries for %d colours", len(entries), len(colors))
	}
	out := slices.Clone(colors)
	seen := map[string]bool{}
	for i, e := range entries {
		out[i].RGB, out[i].Hex = e.RGB, hexOf(e.RGB)
		if e.Name != "" {
			out[i].Name = e.Name
		}
		if err := validName(out[i].Name); err != nil {
			return nil, err
		}
		if seen[out[i].Name] {
			return nil, fmt.Errorf("two colours are named %q", out[i].Name)
		}
		seen[out[i].Name] = true
	}
	return out, nil
}

// validName refuses the colour names a match3 level refuses, and those that would make a frame name ambiguous.
func validName(n string) error {
	switch {
	case n == "" || n == "." || n == "?" || n == "item" || n == "special":
		return fmt.Errorf("colour name %q is reserved by match3 level layouts", n)
	case strings.ContainsAny(n, " \t\r\n:"):
		return fmt.Errorf("colour name %q has whitespace or ':', which match3 level layouts refuse", n)
	}
	return nil
}
