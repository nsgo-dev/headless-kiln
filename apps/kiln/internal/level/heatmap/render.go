package heatmap

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// Ramps are the texgradientmap presets a layer can be coloured with.
var Ramps = []string{
	mediatrimsheet.TexGradientMapPresetThermal,
	mediatrimsheet.TexGradientMapPresetFire,
	mediatrimsheet.TexGradientMapPresetIce,
	mediatrimsheet.TexGradientMapPresetToxic,
	mediatrimsheet.TexGradientMapPresetGold,
	mediatrimsheet.TexGradientMapPresetSunset,
	mediatrimsheet.TexGradientMapPresetTerrain,
}

// SingleRamp colours a heatmap of one layer; LayerRamps colour the layers of a combined heatmap in turn, so each type has a hue of its own.
var (
	SingleRamp = []string{mediatrimsheet.TexGradientMapPresetThermal}
	LayerRamps = []string{
		mediatrimsheet.TexGradientMapPresetFire,
		mediatrimsheet.TexGradientMapPresetIce,
		mediatrimsheet.TexGradientMapPresetToxic,
		mediatrimsheet.TexGradientMapPresetGold,
		mediatrimsheet.TexGradientMapPresetSunset,
		mediatrimsheet.TexGradientMapPresetThermal,
	}
)

// ParseRamps reads a comma-separated list of ramp names.
func ParseRamps(s string) ([]string, error) {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if !slices.Contains(Ramps, p) {
			return nil, fmt.Errorf("unknown ramp %q (want %s)", p, strings.Join(Ramps, ", "))
		}
		out = append(out, p)
	}
	return out, nil
}

// Opacity is the alpha of a layer at its peak.
const Opacity = 0.85

// rampFloor is where on its ramp a layer's faintest pixel starts, so low density is tinted rather than black.
const rampFloor = 0.2

// legendRow is the height of one legend line in pixels.
const legendRow = 16

// sessionColors colour session paths in turn.
var sessionColors = []color.NRGBA{
	{255, 255, 255, 230}, {80, 220, 255, 230}, {255, 120, 220, 230}, {170, 255, 90, 230},
	{255, 210, 70, 230}, {160, 140, 255, 230}, {255, 140, 90, 230}, {90, 255, 190, 230},
}

// Path is one session's trajectory in time order.
type Path struct {
	Session string
	Points  []Event
}

// Paths groups every event that has a session and a time into per-session trajectories sorted by time, sessions in name order.
func Paths(events []Event) []Path {
	by := map[string][]Event{}
	for _, e := range events {
		if e.Session != "" && e.HasT {
			by[e.Session] = append(by[e.Session], e)
		}
	}
	names := make([]string, 0, len(by))
	for s := range by {
		names = append(names, s)
	}
	slices.Sort(names)
	out := make([]Path, 0, len(names))
	for _, s := range names {
		pts := by[s]
		slices.SortStableFunc(pts, func(a, b Event) int { return cmp.Or(cmp.Compare(a.T, b.T), cmp.Compare(a.Line, b.Line)) })
		out = append(out, Path{Session: s, Points: pts})
	}
	return out
}

// RenderOptions configures Render.
type RenderOptions struct {
	// Ramps colour the layers in turn.
	Ramps []string
	// Scales divide each layer's pixels, from Map.Scales.
	Scales []float64
	Paths  []Path
	Legend bool
}

// Render draws the layers of m over base, the minimap they were estimated on, then the paths; a legend, when asked for, goes in a strip below the map so map pixels keep the minimap's coordinates.
func Render(base image.Image, m *Map, layers []int, o RenderOptions) (*image.NRGBA, error) {
	n := m.Meta.ImageSize
	if b := base.Bounds(); b.Dx() != n || b.Dy() != n {
		return nil, fmt.Errorf("the minimap is %dx%d but its metadata says %dx%d", b.Dx(), b.Dy(), n, n)
	}
	if len(o.Ramps) == 0 {
		return nil, fmt.Errorf("no ramps")
	}
	h := n
	if o.Legend {
		h += legendHeight(len(layers), len(o.Paths) > 0)
	}
	out := image.NewNRGBA(image.Rect(0, 0, n, h))
	draw.Draw(out, image.Rect(0, 0, n, n), base, base.Bounds().Min, draw.Src)
	for k, li := range layers {
		l := m.Layers[li]
		if o.Scales[li] <= 0 {
			continue
		}
		ramp := o.Ramps[k%len(o.Ramps)]
		intensity := image.NewNRGBA(image.Rect(0, 0, n, n))
		for i, v := range l.Pix {
			t := min(v/o.Scales[li], 1)
			if t <= 0 {
				continue
			}
			var a float64
			if m.Mode == ModeCell {
				a = Opacity * (0.35 + 0.65*t)
			} else {
				// smoothstep over the lower half fades the kernel's tails out before its cut-off
				u := min(t/0.5, 1)
				a = Opacity * u * u * (3 - 2*u)
			}
			g := quantize(rampFloor + (1-rampFloor)*t)
			intensity.Pix[i*4+0], intensity.Pix[i*4+1], intensity.Pix[i*4+2], intensity.Pix[i*4+3] = g, g, g, quantize(a)
		}
		colored, err := colorize(intensity, ramp)
		if err != nil {
			return nil, err
		}
		over(out, colored)
	}
	for k, p := range o.Paths {
		c := sessionColors[k%len(sessionColors)]
		for i := 1; i < len(p.Points); i++ {
			ax, ay := m.Meta.ProjectWorldToPixel(p.Points[i-1].Pos[0], p.Points[i-1].Pos[2])
			bx, by := m.Meta.ProjectWorldToPixel(p.Points[i].Pos[0], p.Points[i].Pos[2])
			line(out, n, ax, ay, bx, by, c)
		}
	}
	if o.Legend {
		drawLegend(out, n, m, layers, o)
	}
	return out, nil
}

func quantize(v float64) uint8 {
	return uint8(math.Round(max(0, min(1, v)) * 255))
}

func colorize(img *image.NRGBA, ramp string) (*image.NRGBA, error) {
	opts := mediatrimsheet.DefaultTexGradientMapOptions()
	opts.Preset = ramp
	opts.Source = mediatrimsheet.TexGradientMapSourceR
	out, _, err := mediatrimsheet.TexGradientMap(img, opts)
	return out, err
}

// blend puts src with straight alpha a over dst at offset i of dst's pixels.
func blend(dst []uint8, i int, r, g, b, a uint8) {
	if a == 0 {
		return
	}
	ia := 255 - uint32(a)
	dst[i+0] = uint8((uint32(r)*uint32(a) + uint32(dst[i+0])*ia + 127) / 255)
	dst[i+1] = uint8((uint32(g)*uint32(a) + uint32(dst[i+1])*ia + 127) / 255)
	dst[i+2] = uint8((uint32(b)*uint32(a) + uint32(dst[i+2])*ia + 127) / 255)
	dst[i+3] = uint8(uint32(a) + (uint32(dst[i+3])*ia+127)/255)
}

// over composites src onto the top left of dst.
func over(dst, src *image.NRGBA) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for y := range h {
		for x := range w {
			s := src.PixOffset(x, y)
			blend(dst.Pix, dst.PixOffset(x, y), src.Pix[s], src.Pix[s+1], src.Pix[s+2], src.Pix[s+3])
		}
	}
}

// line draws a one-pixel segment between continuous pixel positions, clipped to the n by n map.
func line(dst *image.NRGBA, n int, ax, ay, bx, by float64, c color.NRGBA) {
	steps := int(math.Ceil(math.Max(math.Abs(bx-ax), math.Abs(by-ay))))
	if steps > 4*n {
		steps = 4 * n
	}
	last := -1
	for s := 0; s <= steps; s++ {
		f := 0.0
		if steps > 0 {
			f = float64(s) / float64(steps)
		}
		x := int(math.Floor(ax + (bx-ax)*f))
		y := int(math.Floor(ay + (by-ay)*f))
		if x < 0 || y < 0 || x >= n || y >= n {
			continue
		}
		if i := dst.PixOffset(x, y); i != last {
			blend(dst.Pix, i, c.R, c.G, c.B, c.A)
			last = i
		}
	}
}

func legendHeight(layers int, paths bool) int {
	rows := layers
	if paths {
		rows++
	}
	return 4 + rows*legendRow
}

// drawLegend fills the strip below the map: per layer its ramp, type, event count and peak density, then the number of session paths.
func drawLegend(out *image.NRGBA, n int, m *Map, layers []int, o RenderOptions) {
	bg := color.NRGBA{20, 22, 26, 255}
	draw.Draw(out, image.Rect(0, n, n, out.Rect.Dy()), image.NewUniform(bg), image.Point{}, draw.Src)
	d := &font.Drawer{Dst: out, Src: image.NewUniform(color.NRGBA{235, 235, 235, 255}), Face: basicfont.Face7x13}
	const barW, barH = 40, 8
	y := n + 4
	for k, li := range layers {
		l := m.Layers[li]
		ramp := o.Ramps[k%len(o.Ramps)]
		bar := image.NewNRGBA(image.Rect(0, 0, barW, barH))
		for x := range barW {
			g := quantize(rampFloor + (1-rampFloor)*float64(x)/float64(barW-1))
			for j := range barH {
				i := bar.PixOffset(x, j)
				bar.Pix[i], bar.Pix[i+1], bar.Pix[i+2], bar.Pix[i+3] = g, g, g, 255
			}
		}
		if colored, err := colorize(bar, ramp); err == nil {
			draw.Draw(out, image.Rect(4, y+4, 4+barW, y+4+barH), colored, image.Point{}, draw.Src)
		}
		d.Dot = fixed.P(4+barW+6, y+12)
		d.DrawString(fmt.Sprintf("%s  %d  peak %.3g/m2", l.Type, len(l.Events)-l.OffMap, l.Peak))
		y += legendRow
	}
	if len(o.Paths) > 0 {
		for k := range min(len(o.Paths), 5) {
			c := sessionColors[k%len(sessionColors)]
			draw.Draw(out, image.Rect(4+k*8, y+7, 4+k*8+6, y+9), image.NewUniform(color.NRGBA{c.R, c.G, c.B, 255}), image.Point{}, draw.Src)
		}
		d.Dot = fixed.P(4+barW+6, y+12)
		d.DrawString(fmt.Sprintf("paths  %d sessions", len(o.Paths)))
	}
}
