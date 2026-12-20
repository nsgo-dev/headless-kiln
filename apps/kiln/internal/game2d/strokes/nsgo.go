package strokes

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// nsgoSceneVersion is the NSGo Game scene format version the scene is written in.
const nsgoSceneVersion = 3

// nsgoMaxStops is the most widthCurve or gradient stops NSGo Game's sprite.Line draws: it draws nothing for a line with more (pkg/sprite/mesh_common.go:23 and pkg/sprite/line.go:218 in v0.7.0), so a longer stroke's stops are resampled to this many (https://github.com/nsgo-dev/nsgo-game/issues/4245).
const nsgoMaxStops = 1024

// nsgoDotSides is the vertex count of the polygon a stroke of one distinct point becomes, since a line2d needs two.
const nsgoDotSides = 24

// NSGo writes the frame as an NSGo Game 2D scene of vectors at the document's size, in document pixels from the top left with no camera, so the virtual viewport is the canvas. Each visible layer becomes a world-space scene layer, ordered as the file draws them; in it each stroke becomes a polygon2d of its fill, then a line2d of its line, in drawing order. A line2d's width is the stroke's thickness, and its widthCurve is the pressure at each point's fraction of the line's length, which is how NSGo Game spaces the curve, so the width tapers linearly between points as the raster's does; the line's colour, strength and vertex colours become a gradient on the same stops (or one color when they do not change). Lines have round joints and round caps, or none for flat caps, and cyclic strokes are closed. The returned notes name what the scene approximates.
func (f *Frame) NSGo(name string) ([]byte, []string, error) {
	d := f.doc
	doc := &sceneformat.SceneDoc{
		Version:       nsgoSceneVersion,
		Name:          name,
		VirtualWidth:  float32(d.Width),
		VirtualHeight: float32(d.Height),
	}
	if d.Background != "" {
		doc.BackgroundColor = nsgoColor(mustColor(d.Background, ""), 1)
	}
	var notes []string
	seen := map[string]bool{}
	li := 0
	for di := range d.Layers {
		if d.Layers[di].Hide {
			continue
		}
		l := &f.layers[li]
		label := l.name
		if label == "" || seen[label] {
			label = fmt.Sprintf("layer %d", di+1)
		}
		seen[label] = true
		if l.blend != BlendRegular {
			notes = append(notes, fmt.Sprintf("layer %q: NSGo Game 2D layers have no %s blend; written as regular", label, l.blend))
		}
		ld := sceneformat.LayerDoc{Name: label, Space: sceneformat.SpaceWorld, Order: li}
		for si := range l.strokes {
			e := &l.strokes[si]
			id := fmt.Sprintf("l%d-s%d", li, si)
			// NSGo Game v0.7.0 does not apply a layer's opacity to its line2d and polygon2d objects: drawObjectsWithCullFiltered draws them through drawMesh2DObject with only the object's own alpha (pkg/sceneformat/modulate.go:774-785), so the layer's opacity goes into each object's colours instead of LayerDoc.Opacity (https://github.com/nsgo-dev/nsgo-game/issues/4245).
			if e.filled && len(e.pts) >= 3 && e.fill.A > 0 {
				ld.Objects = append(ld.Objects, nsgoObject(id+"-fill", sceneformat.Polygon2DComponentName, map[string]any{"version": 1, "points": nsgoPoints(e.pts), "color": nsgoColor(e.fill, e.fill.A*l.opacity)}))
			}
			if e.line {
				if kind, c := nsgoLine(e, l.opacity); c != nil {
					ld.Objects = append(ld.Objects, nsgoObject(id+"-line", kind, c))
				}
			}
		}
		if l.opacity < 1 && len(ld.Objects) > 1 {
			notes = append(notes, fmt.Sprintf("layer %q: its opacity %s is applied to each stroke, so where its strokes overlap they show through each other", label, num(l.opacity)))
		}
		doc.Layers = append(doc.Layers, ld)
		li++
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("strokes: nsgo scene: %w", err)
	}
	return data, notes, nil
}

func nsgoObject(id, kind string, c map[string]any) sceneformat.ObjectDoc {
	return sceneformat.ObjectDoc{ID: id, Components: map[string]any{kind: c}}
}

// nsgoLine is the component type and fields of e's line: a line2d, or a polygon2d of a dot when e has one distinct point, or nil fields when it draws nothing.
func nsgoLine(e *estroke, opacity float64) (string, map[string]any) {
	n := len(e.pts)
	if n == 0 {
		return "", nil
	}
	col := func(i int) RGBA {
		c, vc := e.color, e.pts[i].vc
		return RGBA{lerp(c.R, vc.R, vc.A), lerp(c.G, vc.G, vc.A), lerp(c.B, vc.B, vc.A), c.A * e.pts[i].strength * opacity}
	}
	distinct := false
	for _, p := range e.pts[1:] {
		if dx, dy := p.x-e.pts[0].x, p.y-e.pts[0].y; dx*dx+dy*dy > 1e-10 {
			distinct = true
			break
		}
	}
	if !distinct {
		// Every point is at the first, where the raster draws a round dot as wide as the widest point.
		r := 0.0
		for _, p := range e.pts {
			r = math.Max(r, e.thickness*p.pressure/2)
		}
		c := col(0)
		if r <= 0 || c.A <= 0 {
			return "", nil
		}
		pts := make([][2]float64, nsgoDotSides)
		for k := range pts {
			a := 2 * math.Pi * float64(k) / nsgoDotSides
			pts[k] = [2]float64{round4(e.pts[0].x + r*math.Cos(a)), round4(e.pts[0].y + r*math.Sin(a))}
		}
		return sceneformat.Polygon2DComponentName, map[string]any{"version": 1, "points": pts, "color": nsgoColor(c, c.A)}
	}
	closed := e.cyclic && n > 2
	// stops holds each point's fraction of the line's length with its pressure and colour; a closed line ends back at its first point.
	type stop struct {
		t float64
		v [5]float64
	}
	stopAt := func(i int, at float64) stop {
		c := col(i)
		return stop{at, [5]float64{math.Max(0, e.pts[i].pressure), c.R, c.G, c.B, c.A}}
	}
	cum := make([]float64, n)
	for i := 1; i < n; i++ {
		cum[i] = cum[i-1] + math.Hypot(e.pts[i].x-e.pts[i-1].x, e.pts[i].y-e.pts[i-1].y)
	}
	total := cum[n-1]
	if closed {
		total += math.Hypot(e.pts[0].x-e.pts[n-1].x, e.pts[0].y-e.pts[n-1].y)
	}
	stops := make([]stop, 0, n+1)
	for i := range n {
		stops = append(stops, stopAt(i, cum[i]/total))
	}
	if closed {
		stops = append(stops, stopAt(0, 1))
	}
	if len(stops) > nsgoMaxStops {
		// Resample piecewise linearly at evenly spaced fractions of the length.
		out := make([]stop, nsgoMaxStops)
		j := 0
		for k := range out {
			t := float64(k) / (nsgoMaxStops - 1)
			for j+2 < len(stops) && stops[j+1].t < t {
				j++
			}
			a, b := stops[j], stops[j+1]
			u := 0.0
			if b.t > a.t {
				u = math.Max(0, math.Min(1, (t-a.t)/(b.t-a.t)))
			}
			out[k].t = t
			for c := range out[k].v {
				out[k].v[c] = lerp(a.v[c], b.v[c], u)
			}
		}
		stops = out
	}
	widths, colors := true, true
	for _, s := range stops[1:] {
		widths = widths && s.v[0] == stops[0].v[0]
		colors = colors && s.v[1] == stops[0].v[1] && s.v[2] == stops[0].v[2] && s.v[3] == stops[0].v[3] && s.v[4] == stops[0].v[4]
	}
	maxA := 0.0
	for _, s := range stops {
		maxA = math.Max(maxA, s.v[4])
	}
	if maxA <= 0 {
		return "", nil
	}
	c := map[string]any{"version": 1, "points": nsgoPoints(e.pts), "width": round4(e.thickness), "joint": "round"}
	if widths {
		c["width"] = round4(e.thickness * stops[0].v[0])
	} else {
		curve := make([][2]float64, len(stops))
		for i, s := range stops {
			curve[i] = [2]float64{round4(s.t), round4(s.v[0])}
		}
		c["widthCurve"] = curve
	}
	rgba := func(s stop) RGBA { return RGBA{s.v[1], s.v[2], s.v[3], s.v[4]} }
	if colors {
		c["color"] = nsgoColor(rgba(stops[0]), stops[0].v[4])
	} else {
		grad := make([]string, len(stops))
		for i, s := range stops {
			grad[i] = strconv.FormatFloat(round4(s.t), 'f', -1, 64) + ":" + nsgoColor(rgba(s), s.v[4])
		}
		c["gradient"] = grad
	}
	if closed {
		c["closed"] = true
	} else if !e.flatCap {
		c["beginCap"], c["endCap"] = "round", "round"
	}
	return sceneformat.Line2DComponentName, c
}

func nsgoPoints(pts []vpoint) [][2]float64 {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{round4(p.x), round4(p.y)}
	}
	return out
}

// nsgoColor writes c's colour with alpha a as #rrggbbaa.
func nsgoColor(c RGBA, a float64) string {
	q := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	r, g, b, al := q(c.R), q(c.G), q(c.B), q(a)
	// NSGo Game v0.7.0 reads a packed colour of 0, transparent black, as opaque white on line2d and polygon2d meshes (normalizeVertexColor in pkg/sprite/mesh_common.go:237-242, and drawVerticesMesh in pkg/softraster/ops.go:726), so transparent black is written as the nearest colour that is not 0 (https://github.com/nsgo-dev/nsgo-game/issues/4245).
	if r == 0 && g == 0 && b == 0 && al == 0 {
		r, g, b = 1, 1, 1
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, al)
}

func round4(v float64) float64 {
	v = math.Round(v*1e4) / 1e4
	if v == 0 {
		return 0
	}
	return v
}
