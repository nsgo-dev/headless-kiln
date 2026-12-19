package pixellint

import (
	"image"
	"image/color"
	"slices"
)

// RuleColors are the overlay's colour for each rule.
var RuleColors = map[string]color.NRGBA{
	RulePalette: {255, 0, 255, 255},  // magenta
	RuleOrphans: {255, 40, 40, 255},  // red
	RuleJaggies: {255, 150, 0, 255},  // orange
	RuleDoubles: {255, 235, 0, 255},  // yellow
	RuleMixels:  {0, 230, 255, 255},  // cyan
	RuleAAEdges: {60, 110, 255, 255}, // blue
	RuleBanding: {40, 220, 60, 255},  // green
}

// overlayChecker are the two greys of the checkerboard behind clear pixels, one square per image pixel.
var overlayChecker = [2]color.NRGBA{{40, 40, 46, 255}, {56, 56, 64, 255}}

// Overlay draws img enlarged zoom times with nearest-neighbour sampling over a checkerboard, and outlines each issue's pixels in its rule's colour, rules later in Rules on top. A mark under 3 output pixels across is filled instead.
func Overlay(img *image.NRGBA, issues []Issue, zoom int) *image.NRGBA {
	zoom = max(zoom, 1)
	b := img.Rect
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*zoom, b.Dy()*zoom))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			bg := overlayChecker[(x+y)&1]
			c := img.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			a := int(c.A)
			px := color.NRGBA{
				R: uint8((int(c.R)*a + int(bg.R)*(255-a) + 127) / 255),
				G: uint8((int(c.G)*a + int(bg.G)*(255-a) + 127) / 255),
				B: uint8((int(c.B)*a + int(bg.B)*(255-a) + 127) / 255),
				A: 255,
			}
			fill(out, image.Rect(x*zoom, y*zoom, (x+1)*zoom, (y+1)*zoom), px)
		}
	}
	sorted := slices.Clone(issues)
	slices.SortStableFunc(sorted, func(a, b Issue) int { return slices.Index(Rules, a.Rule) - slices.Index(Rules, b.Rule) })
	t := max(1, zoom/4)
	for _, is := range sorted {
		col := RuleColors[is.Rule]
		for _, m := range is.Marks {
			r := m.Sub(b.Min)
			r = image.Rect(r.Min.X*zoom, r.Min.Y*zoom, r.Max.X*zoom, r.Max.Y*zoom)
			if r.Dx() < 3 || r.Dy() < 3 {
				fill(out, r, col)
				continue
			}
			fill(out, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t), col)
			fill(out, image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y), col)
			fill(out, image.Rect(r.Min.X, r.Min.Y, r.Min.X+t, r.Max.Y), col)
			fill(out, image.Rect(r.Max.X-t, r.Min.Y, r.Max.X, r.Max.Y), col)
		}
	}
	return out
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}
