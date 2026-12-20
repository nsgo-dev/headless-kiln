// Package cursorset makes the mouse cursor sets of kiln cursor: built-in pointer, hand, grab, crosshair, attack, text, busy, forbidden and resize shapes drawn with inputprompts' signed distances and styles, or any image, each at several scales with a hotspot, written as PNGs with a JSON sidecar, Windows .cur and .ani files and an NSGo Go file of core.CustomCursor values.
package cursorset

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Size limits, in pixels at 1x. A .cur directory entry stores 256 as 0, so no scale may pass it.
const (
	DefaultSize = 32
	MinSize     = 16
	MaxSize     = 128
	MaxPixels   = 256
)

// Animation defaults: Rate is in jiffies, sixtieths of a second, as .ani stores it.
const (
	DefaultFrames = 8
	MinFrames     = 2
	MaxFrames     = 32
	DefaultRate   = 6
	MaxRate       = 600
)

// DefaultScales are the scales kiln cursor writes unless told otherwise.
var DefaultScales = []int{1, 2, 3}

// Default colours: a white body inked and outlined in near black, which reads on light and dark scenes alike.
var (
	DefaultFG = color.NRGBA{0x16, 0x18, 0x1D, 0xFF}
	DefaultBG = color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
)

// Names lists the built-in cursors in order.
func Names() []string {
	out := make([]string, len(shapes))
	for i, s := range shapes {
		out[i] = s.name
	}
	return out
}

// Options configure Build.
type Options struct {
	Style string
	// Size is the cursor edge at 1x in pixels.
	Size int
	// Scales are the integer scales to draw, 1 among them.
	Scales []int
	// FG inks the details, BG fills the body; Outline is the border colour, nil for FG.
	FG, BG  color.NRGBA
	Outline *color.NRGBA
	// Shapes are built-in names; empty means all.
	Shapes []string
	// Hotspot replaces the default hotspot at 1x; only for one shape.
	Hotspot *image.Point
	// Frames and Rate time the animated shapes.
	Frames, Rate int
}

// Cursor is one cursor of a set.
type Cursor struct {
	Name string
	// Fallback is the NSGo core.Cursor constant shown when the image cannot load, such as CursorPointer.
	Fallback string
	// Hotspot is at 1x; at scale k it is Hotspot times k.
	Hotspot image.Point
	// Frames[i][j] is frame i at the set's Scales[j]; a still cursor has one frame.
	Frames [][]*image.NRGBA
	// Rate is each frame's time in jiffies, for animated cursors.
	Rate int
}

// Animated reports whether c has more than one frame.
func (c *Cursor) Animated() bool { return len(c.Frames) > 1 }

// HotspotAt is the hotspot at scale k.
func (c *Cursor) HotspotAt(k int) image.Point { return c.Hotspot.Mul(k) }

// Set is a cursor set: every cursor at every scale of a Size-pixel base.
type Set struct {
	Style   string
	Size    int
	Scales  []int
	Cursors []Cursor
}

// ParseScales reads a comma-separated scale list such as 1,2,3.
func ParseScales(s string) ([]int, error) {
	var out []int
	for item := range strings.SplitSeq(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var k int
		if _, err := fmt.Sscanf(item, "%d", &k); err != nil || fmt.Sprint(k) != item {
			return nil, fmt.Errorf("scale %q is not a whole number", item)
		}
		out = append(out, k)
	}
	return out, nil
}

// ParseHotspot reads x,y.
func ParseHotspot(s string) (image.Point, error) {
	var p image.Point
	x, y, ok := strings.Cut(s, ",")
	_, errX := fmt.Sscanf(strings.TrimSpace(x), "%d", &p.X)
	_, errY := fmt.Sscanf(strings.TrimSpace(y), "%d", &p.Y)
	if !ok || errX != nil || errY != nil || fmt.Sprint(p.X) != strings.TrimSpace(x) || fmt.Sprint(p.Y) != strings.TrimSpace(y) {
		return p, fmt.Errorf("want x,y in whole pixels, got %q", s)
	}
	return p, nil
}

// CheckGeometry validates a size, its scales and an optional hotspot.
func CheckGeometry(size int, scales []int, hot *image.Point) error {
	if size < MinSize || size > MaxSize {
		return fmt.Errorf("-size must be between %d and %d, got %d", MinSize, MaxSize, size)
	}
	if len(scales) == 0 {
		return fmt.Errorf("-scales names no scale")
	}
	if !slices.Contains(scales, 1) {
		return fmt.Errorf("-scales must include 1, which the hotspot and NSGo's Image are at")
	}
	for i, k := range scales {
		if k < 1 || size*k > MaxPixels {
			return fmt.Errorf("scale %d of a %d-pixel cursor must be at least 1 and at most %d pixels, as .cur stores", k, size, MaxPixels)
		}
		if i > 0 && k <= scales[i-1] {
			return fmt.Errorf("-scales must rise without repeats, got %v", scales)
		}
	}
	if hot != nil && (hot.X < 0 || hot.Y < 0 || hot.X >= size || hot.Y >= size) {
		return fmt.Errorf("-hotspot %d,%d lies outside the %dx%d cursor", hot.X, hot.Y, size, size)
	}
	return nil
}

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// CheckName validates a cursor name, which names its files and its Go value.
func CheckName(name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("cursor name %q must be lower case letters, digits, - and _, starting with a letter", name)
	}
	return nil
}

// Validate checks Options.
func Validate(o Options) error {
	if !slices.Contains(inputprompts.Styles, o.Style) {
		return fmt.Errorf("-style must be one of %s, got %q", strings.Join(inputprompts.Styles, ", "), o.Style)
	}
	if err := CheckGeometry(o.Size, o.Scales, o.Hotspot); err != nil {
		return err
	}
	if o.Frames < MinFrames || o.Frames > MaxFrames {
		return fmt.Errorf("-frames must be between %d and %d, got %d", MinFrames, MaxFrames, o.Frames)
	}
	if o.Rate < 1 || o.Rate > MaxRate {
		return fmt.Errorf("-rate must be between 1 and %d jiffies, got %d", MaxRate, o.Rate)
	}
	for _, n := range o.Shapes {
		if !slices.Contains(Names(), n) {
			return fmt.Errorf("unknown cursor %q; built-in cursors are %s", n, strings.Join(Names(), ", "))
		}
	}
	if o.Hotspot != nil && len(o.Shapes) != 1 {
		return fmt.Errorf("-hotspot needs exactly one cursor in -shapes")
	}
	return nil
}

// Build draws the built-in cursors o names.
func Build(o Options) (*Set, error) {
	if err := Validate(o); err != nil {
		return nil, err
	}
	outline := o.Outline
	if outline == nil {
		outline = &o.FG
	}
	set := &Set{Style: o.Style, Size: o.Size, Scales: o.Scales}
	for _, sh := range shapes {
		if len(o.Shapes) > 0 && !slices.Contains(o.Shapes, sh.name) {
			continue
		}
		c := Cursor{Name: sh.name, Fallback: sh.fallback, Hotspot: defaultHotspot(sh.hot, o.Size)}
		if o.Hotspot != nil {
			c.Hotspot = *o.Hotspot
		}
		frames := 1
		if sh.animated {
			frames, c.Rate = o.Frames, o.Rate
		}
		for i := range frames {
			art := sh.draw(i, frames)
			row := make([]*image.NRGBA, len(o.Scales))
			for j, k := range o.Scales {
				px := o.Size * k
				row[j] = inputprompts.Paint(px, px, float64(px), 0, 0, art, o.Style, o.FG, o.BG, outline)
			}
			c.Frames = append(c.Frames, row)
		}
		set.Cursors = append(set.Cursors, c)
	}
	return set, nil
}

// defaultHotspot is the pixel at 1x holding the point u, in units of the edge.
func defaultHotspot(u [2]float64, size int) image.Point {
	at := func(v float64) int { return min(max(int(v*float64(size)), 0), size-1) }
	return image.Pt(at(u[0]), at(u[1]))
}

// FromImage makes a cursor from any image, fitted into the square at every scale and centred, with its hotspot at 1x.
func FromImage(name string, src image.Image, size int, scales []int, hot image.Point) (*Set, error) {
	if err := CheckName(name); err != nil {
		return nil, err
	}
	if err := CheckGeometry(size, scales, &hot); err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Empty() {
		return nil, fmt.Errorf("the image is empty")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	row := make([]*image.NRGBA, len(scales))
	for j, k := range scales {
		px := size * k
		w, h := px, px
		if b.Dx() > b.Dy() {
			h = max(1, (b.Dy()*px+b.Dx()/2)/b.Dx())
		} else if b.Dy() > b.Dx() {
			w = max(1, (b.Dx()*px+b.Dy()/2)/b.Dy())
		}
		dst := image.NewRGBA(image.Rect(0, 0, px, px))
		mediatexdelight.ResampleRGBA(dst, image.Rect((px-w)/2, (px-h)/2, (px-w)/2+w, (px-h)/2+h), rgba, rgba.Rect)
		out := image.NewNRGBA(dst.Rect)
		draw.Draw(out, out.Rect, dst, image.Point{}, draw.Src)
		row[j] = out
	}
	return &Set{Size: size, Scales: scales, Cursors: []Cursor{{Name: name, Fallback: "CursorDefault", Hotspot: hot, Frames: [][]*image.NRGBA{row}}}}, nil
}
