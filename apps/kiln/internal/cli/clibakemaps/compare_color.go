package clibakemaps

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaregions"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

const (
	// colorSide is the longest side of the pictures whose colours are compared: enough for a button or an eye, small enough that the lines of a drawing vanish.
	colorSide = 420
	// maxColorRegions caps the regions of colour listed per view.
	maxColorRegions = 10
	// colorLines is how many of them the text output prints.
	colorLines = 6
	// minColorIoU is the overlap of the silhouettes below which every region lies elsewhere and none says anything.
	minColorIoU = 0.5
)

// ColorRegion is a region of colour in which the model differs from the reference; lengths are in metres, keyed by world axis.
type ColorRegion struct {
	ID int `json:"id"`
	// Kind is missing, extra, color, edge, moved or shape.
	Kind string `json:"kind"`
	// Color is the region's colour in the reference and ModelColor in the model; where one of them lacks the region, what it shows there instead.
	Color      string `json:"color"`
	ModelColor string `json:"modelColor"`
	// Share is the part of the reference's silhouette that shows another colour because of it, and Places how many regions it is about.
	Share  float64 `json:"share"`
	Places int     `json:"places,omitempty"`
	// Extent is where the region begins and ends on each axis, and Edges how far each edge of the model's region lies beyond the reference's, in the edge's own direction.
	Extent map[string]extent2 `json:"extent"`
	Edges  map[string]float64 `json:"edges,omitempty"`
	// Pixel is a pixel of the reference's rectangle well inside what differs.
	Pixel [2]int `json:"pixel"`
	// Part is what gives the model's region its colour, or for a missing or extra region what the model has there.
	Part *comparePart `json:"part,omitempty"`
}

// ColorComparison is a view's regions of colour held against the reference's.
type ColorComparison struct {
	// Agree is the share of what both silhouettes cover whose colours agree.
	Agree   float64       `json:"agree"`
	Regions []ColorRegion `json:"regions"`
	Omitted int           `json:"regionsOmitted,omitempty"`
	// Overlay shows the reference where the colours agree in grey, and where they do not in the reference's colour, with each region's number.
	Overlay *image.RGBA `json:"-" yaml:"-" xml:"-"`
}

// compareColors compares the colours of rv, or of its colour image col, with those of the model painted. paint is called only for a reference that has colours. attribute names the model's part at a pixel of the rectangle. It returns nil for a reference without colours.
func compareColors(rv ReferenceView, col image.Image, paint func() (*sceneclothedit1.Scene, error), bounds math3d.AABB, f viewFrame, attribute func(image.Point) *comparePart) (*ColorComparison, error) {
	t := NewFitTarget(rv, colorSide)
	src, rect := rv.Img, rv.Rect
	if col != nil {
		src, rect = col, col.Bounds()
	}
	ref := reduceColors(src, rect, t.f, t.W, t.H, &rv.Mask)
	if !mediaregions.Colored(ref) {
		return nil, nil
	}
	painted, err := paint()
	if err != nil || painted == nil {
		return nil, err
	}
	cam, err := rv.Camera(t.W, t.H, t.f, t.Mpp, t.anchor, bounds)
	if err != nil {
		return nil, err
	}
	// Twice the size, averaged, so that a fine texture shows the colour it has from afar.
	const over = 2
	img, _, err := renderanime.FastPreview(painted.Built, cam, renderlookdev.FastPreviewOptions{W: t.W * over, H: t.H * over, Shading: rendercore.ShadingUnlit, Transparent: true})
	if errors.Is(err, rendercore.ErrEmptyRender) || (err == nil && img == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	model := reduceColors(img, img.Rect, over, t.W, t.H, nil)
	r := mediaregions.Compare(ref, model)
	total := float64(max(1, t.Area))
	out := &ColorComparison{Agree: R4f(r.Agree), Regions: []ColorRegion{}, Omitted: max(0, len(r.Findings)-maxColorRegions)}
	k := float64(t.f)
	for i, d := range r.Findings[:min(len(r.Findings), maxColorRegions)] {
		full := func(x, y int) image.Point {
			return image.Pt(min(rv.Rect.Dx()-1, x*t.f+t.f/2), min(rv.Rect.Dy()-1, y*t.f+t.f/2))
		}
		px := full(d.X, d.Y)
		cr := ColorRegion{ID: i + 1, Kind: d.Kind, Color: hexColor(d.Ref), ModelColor: hexColor(d.Model), Share: R4f(float64(d.Pixels) / total), Places: d.Places, Extent: map[string]extent2{}, Pixel: [2]int{px.X, px.Y}, Part: attribute(full(d.ModelX, d.ModelY))}
		span := func(b mediaregions.Box) (r, u *[2]float64) {
			r0, u0 := f.world(b.X0*k, b.Y0*k)
			r1, u1 := f.world(b.X1*k, b.Y1*k)
			return &[2]float64{R4f(math.Min(r0, r1)), R4f(math.Max(r0, r1))}, &[2]float64{R4f(math.Min(u0, u1)), R4f(math.Max(u0, u1))}
		}
		rr, ru := span(d.RefBox)
		mr, mu := span(d.ModelBox)
		er, eu := extent2{Reference: rr, Model: mr}, extent2{Reference: ru, Model: mu}
		switch d.Kind {
		case mediaregions.Missing:
			er.Model, eu.Model = nil, nil
		case mediaregions.Extra:
			er.Reference, eu.Reference = nil, nil
		default:
			m, r := d.ModelBox, d.RefBox
			cr.Edges = map[string]float64{
				f.rightName: R4f((m.X1 - r.X1) * k * f.mpp), f.rightOpp: R4f((r.X0 - m.X0) * k * f.mpp),
				f.upName: R4f((r.Y0 - m.Y0) * k * f.mpp), f.upOpp: R4f((m.Y1 - r.Y1) * k * f.mpp),
			}
		}
		cr.Extent[f.rightAxis], cr.Extent[f.upAxis] = er, eu
		out.Regions = append(out.Regions, cr)
	}
	out.Overlay = drawColors(ref, r, t.f, out.Regions, rv.Rect.Dx(), rv.Rect.Dy())
	return out, nil
}

// reduceColors averages rect of img over squares of f pixels into a w x h picture. Its subject is mask, or without one what is more than half opaque.
func reduceColors(img image.Image, rect image.Rectangle, f, w, h int, mask *mediacore.Mask) mediaregions.Image {
	out := mediaregions.Image{W: w, H: h, RGB: make([][3]uint8, w*h), Mask: make([]bool, w*h)}
	for y := range h {
		for x := range w {
			var sum [3]float64
			var weight, cells float64
			for dy := range f {
				for dx := range f {
					px, py := x*f+dx, y*f+dy
					if px >= rect.Dx() || py >= rect.Dy() {
						continue
					}
					cells++
					if mask != nil && !mask.Bits[py*mask.W+px] {
						continue
					}
					r, g, b, a := img.At(rect.Min.X+px, rect.Min.Y+py).RGBA()
					if a < 0x100 {
						continue
					}
					sum[0] += float64(r)
					sum[1] += float64(g)
					sum[2] += float64(b)
					weight += float64(a) / 0xffff
				}
			}
			if cells == 0 || weight*2 < cells {
				continue
			}
			i := y*w + x
			out.Mask[i] = true
			for k := range 3 {
				out.RGB[i][k] = uint8(math.Min(255, sum[k]/weight/257+0.5))
			}
		}
	}
	return out
}

// drawColors is the overlay of a comparison at the reference's own size.
func drawColors(ref mediaregions.Image, r mediaregions.Result, f int, regions []ColorRegion, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := min(y/f, ref.H-1)*ref.W + min(x/f, ref.W-1)
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			if p := ref.RGB[i]; ref.Mask[i] {
				if r.Differs[i] {
					c = color.RGBA{R: p[0], G: p[1], B: p[2], A: 255}
				} else {
					v := uint8(200 + (299*int(p[0])+587*int(p[1])+114*int(p[2]))/1000/8)
					c = color.RGBA{R: v, G: v, B: v, A: 255}
				}
			}
			out.SetRGBA(x, y, c)
		}
	}
	LabelColors(out, out.Rect, w, h, regions)
	return out
}

// LabelColors writes each region's number, C1 and on, on img, in whose rectangle at the reference's w x h pixels are drawn.
func LabelColors(img *image.RGBA, at image.Rectangle, w, h int, regions []ColorRegion) {
	scale := max(1, min(at.Dx(), at.Dy())/260)
	for _, c := range regions {
		p := image.Pt(at.Min.X+c.Pixel[0]*at.Dx()/w-6*scale, at.Min.Y+c.Pixel[1]*at.Dy()/h-4*scale)
		p.X, p.Y = min(max(p.X, 0), max(0, img.Rect.Dx()-16*scale)), min(max(p.Y, 0), max(0, img.Rect.Dy()-10*scale))
		mediacore.DrawLabel(img, p, fmt.Sprintf("C%d", c.ID), scale, color.RGBA{R: 255, G: 255, B: 255, A: 255}, color.RGBA{R: 160, G: 60, B: 0, A: 255})
	}
}

func hexColor(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// ColorName is a plain word for a colour written '#rrggbb', such as "dark brown".
func ColorName(hex string) string {
	var r, g, b float64
	var v [3]uint8
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &v[0], &v[1], &v[2]); err != nil {
		return hex
	}
	r, g, b = float64(v[0])/255, float64(v[1])/255, float64(v[2])/255
	hi, lo := max(r, g, b), min(r, g, b)
	sat := 0.0
	if hi > 0 {
		sat = (hi - lo) / hi
	}
	if sat < 0.14 || hi < 0.13 {
		switch {
		case hi < 0.2:
			return "black"
		case hi < 0.42:
			return "dark grey"
		case hi < 0.72:
			return "grey"
		case hi < 0.88:
			return "light grey"
		}
		return "white"
	}
	var hue float64
	switch d := hi - lo; hi {
	case r:
		hue = math.Mod((g-b)/d+6, 6) * 60
	case g:
		hue = ((b-r)/d + 2) * 60
	default:
		hue = ((r-g)/d + 4) * 60
	}
	name := "red"
	switch {
	case hue >= 345:
	case hue >= 310:
		name = "pink"
	case hue >= 255:
		name = "purple"
	case hue >= 195:
		name = "blue"
	case hue >= 160:
		name = "teal"
	case hue >= 75:
		name = "green"
	case hue >= 48:
		name = "yellow"
		if hi < 0.6 {
			name = "olive"
		}
	case hue >= 14:
		switch {
		case hi < 0.68:
			name = "brown"
		case sat < 0.55:
			return "tan"
		default:
			name = "orange"
		}
	}
	switch {
	case hi < 0.38:
		return "dark " + name
	case hi > 0.8 && sat < 0.4:
		return "pale " + name
	}
	return name
}

// ColorLines are what a view's colours say in kiln's text output, nothing for a view without them.
func ColorLines(v CompareView) []string {
	c := v.Colors
	if c == nil {
		return nil
	}
	all := len(c.Regions) + c.Omitted
	out := []string{fmt.Sprintf("%s colours %.0f%% agree, %d regions differ", v.View, c.Agree*100, all)}
	for _, r := range c.Regions[:min(len(c.Regions), colorLines)] {
		out = append(out, ColorLine(r))
	}
	if all > colorLines {
		out = append(out, fmt.Sprintf("  and %d smaller ones", all-colorLines))
	}
	return out
}

// ColorLine says in one line what is wrong with a region of colour, by how much and where to change it.
func ColorLine(r ColorRegion) string {
	name := func(c string) string { return ColorName(c) + " " + c }
	where := func(ref bool) string {
		var s []string
		for _, a := range clicore.SortedKeys(r.Extent) {
			e := r.Extent[a].Model
			if ref || e == nil {
				if v := r.Extent[a].Reference; v != nil {
					e = v
				}
			}
			s = append(s, fmt.Sprintf("%s %.3g to %.3g", a, e[0], e[1]))
		}
		return strings.Join(s, ", ")
	}
	// The edges that are off, worst first, in plain words.
	edges := func() string {
		var s []string
		worst := 0.0
		for _, v := range r.Edges {
			worst = max(worst, math.Abs(v))
		}
		for _, a := range clicore.SortedKeys(r.Edges) {
			v := r.Edges[a]
			if math.Abs(v) < 0.4*worst || v == 0 {
				continue
			}
			by := "over"
			if v < 0 {
				by = "short"
			}
			e, i := r.Extent[a[1:]], 1
			if a[0] == '-' {
				i = 0
			}
			s = append(s, fmt.Sprintf("%s at %.3g, not %.3g (%.3g m %s)", a, e.Model[i], e.Reference[i], math.Abs(v), by))
		}
		return strings.Join(s, " and ")
	}
	var s string
	switch r.Kind {
	case mediaregions.Missing:
		s = fmt.Sprintf("missing %s at %s; the model is %s there", name(r.Color), where(true), name(r.ModelColor))
	case mediaregions.Extra:
		s = fmt.Sprintf("extra %s at %s; the reference is %s there", name(r.ModelColor), where(false), name(r.Color))
	case mediaregions.Color:
		s = fmt.Sprintf("wrong colour at %s: %s, not %s", where(false), name(r.ModelColor), name(r.Color))
		if r.Places > 1 {
			s += fmt.Sprintf(", in %d places", r.Places)
		}
	case mediaregions.Shape:
		s = fmt.Sprintf("another shape of %s at %s", name(r.Color), where(true))
	default:
		s = fmt.Sprintf("%s ends towards %s", name(r.Color), edges())
	}
	s = fmt.Sprintf("  C%d %s", r.ID, s)
	if p := r.Part; p != nil {
		switch {
		case p.Object != "":
			s += ", at " + p.Object
		case len(p.Primitives) > 0:
			n := p.Primitives[0]
			if p.Name != "" {
				s += fmt.Sprintf(", at %s (%s, line %d)", p.Name, n.Path, n.Line)
			} else {
				s += fmt.Sprintf(", at %s, line %d", n.Path, n.Line)
			}
			if p.Material != "" {
				s += ", material " + p.Material
			}
		}
	}
	return s
}
