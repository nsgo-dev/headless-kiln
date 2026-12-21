package strokes

import (
	"math"
)

// DefaultThickness is a stroke's line width in pixels at pressure 1 when it sets none.
const DefaultThickness = 8

// vpoint is an evaluated stroke point; vc is its vertex colour, mixed over the stroke colour by vc.A, and w its weight on each bone of the armature, nil when the file has none.
type vpoint struct {
	x, y, pressure, strength float64
	vc                       RGBA
	w                        []float64
}

// estroke is a stroke after interpolation and modifiers, in document pixels.
type estroke struct {
	pts       []vpoint
	thickness float64
	color     RGBA
	fill      RGBA
	line      bool
	filled    bool
	cyclic    bool
	flatCap   bool
}

// elayer is one layer of an evaluated frame.
type elayer struct {
	name    string
	blend   string
	opacity float64
	strokes []estroke
}

// Frame is a document evaluated at one frame: its layers' strokes after keyframe lookup, interpolation and modifiers.
type Frame struct {
	Number int
	doc    *Doc
	layers []elayer
}

// Strokes is the number of strokes drawn at the frame.
func (f *Frame) Strokes() int {
	n := 0
	for _, l := range f.layers {
		n += len(l.strokes)
	}
	return n
}

// Evaluate evaluates d at frame number n.
func Evaluate(d *Doc, n int) *Frame {
	fr := &Frame{Number: n, doc: d}
	for li := range d.Layers {
		if !d.Layers[li].Hide {
			fr.layers = append(fr.layers, evalLayer(d, &d.Layers[li], n))
		}
	}
	return fr
}

// evalLayer evaluates layer l of d at frame number n.
func evalLayer(d *Doc, l *Layer, n int) elayer {
	el := elayer{name: l.Name, blend: l.Blend, opacity: 1}
	if el.blend == "" {
		el.blend = BlendRegular
	}
	if l.Opacity != nil {
		el.opacity = *l.Opacity
	}
	t := float64(n)
	for _, m := range l.Modifiers {
		if m.Type == ModTime {
			t = m.remap(t, d)
		}
	}
	ki := -1
	for i, k := range l.Frames {
		if float64(k.Frame) <= t+1e-9 {
			ki = i
		}
	}
	if ki >= 0 {
		r := d.layerRig(l)
		el.strokes = tweened(l, ki, t, r)
		ctx := modCtx{doc: d, frame: n, t: t, key: l.Frames[ki].Frame, rig: r}
		for _, m := range l.Modifiers {
			if m.Type != ModTime {
				el.strokes = m.apply(el.strokes, ctx)
			}
		}
	}
	return el
}

// tweened is keyframe ki of l at layer time t before modifiers: its strokes, each tweened toward the next keyframe's when the layer interpolates and their point counts match.
func tweened(l *Layer, ki int, t float64, r *rig) []estroke {
	key := l.Frames[ki]
	ss := make([]estroke, len(key.Strokes))
	for i := range key.Strokes {
		ss[i] = newStroke(&key.Strokes[i], r)
	}
	if l.Interpolate && ki+1 < len(l.Frames) {
		next := l.Frames[ki+1]
		u := ease(l.Easing, (t-float64(key.Frame))/float64(next.Frame-key.Frame))
		for i := range min(len(key.Strokes), len(next.Strokes)) {
			if len(key.Strokes[i].Points) == len(next.Strokes[i].Points) {
				ss[i] = lerpStroke(ss[i], newStroke(&next.Strokes[i], r), u)
			}
		}
	}
	return ss
}

// newStroke is s ready to evaluate, its points weighted on r's bones when r is not nil.
func newStroke(s *Stroke, r *rig) estroke {
	e := estroke{thickness: s.Thickness, cyclic: s.Cyclic, flatCap: s.Cap == CapFlat}
	if e.thickness == 0 {
		e.thickness = DefaultThickness
	}
	e.color = mustColor(s.Color, "#ffffff")
	e.fill = mustColor(s.Fill, "")
	if s.Fill == "" {
		e.fill = e.color
	}
	switch s.Material {
	case MaterialFill:
		e.filled = true
	case MaterialBoth:
		e.filled, e.line = true, true
	default:
		e.line = true
	}
	e.pts = make([]vpoint, len(s.Points))
	for i, p := range s.Points {
		e.pts[i] = vpoint{x: p.X, y: p.Y, pressure: p.Pressure, strength: p.Strength}
		if p.Color != "" {
			e.pts[i].vc = mustColor(p.Color, "")
		}
		if r != nil {
			e.pts[i].w = r.weights(s, &s.Points[i])
		}
	}
	return e
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func lerpColor(a, b RGBA, t float64) RGBA {
	return RGBA{lerp(a.R, b.R, t), lerp(a.G, b.G, t), lerp(a.B, b.B, t), lerp(a.A, b.A, t)}
}

func lerpPoint(a, b vpoint, t float64) vpoint {
	return vpoint{x: lerp(a.x, b.x, t), y: lerp(a.y, b.y, t), pressure: lerp(a.pressure, b.pressure, t), strength: lerp(a.strength, b.strength, t), vc: lerpColor(a.vc, b.vc, t), w: lerpWeights(a.w, b.w, t)}
}

// lerpWeights blends two points' bone weights, keeping a's when b has none.
func lerpWeights(a, b []float64, t float64) []float64 {
	if a == nil || len(a) != len(b) {
		return a
	}
	out := make([]float64, len(a))
	for i := range a {
		out[i] = lerp(a[i], b[i], t)
	}
	return out
}

func lerpStroke(a, b estroke, t float64) estroke {
	out := a
	out.pts = make([]vpoint, len(a.pts))
	for i := range a.pts {
		out.pts[i] = lerpPoint(a.pts[i], b.pts[i], t)
	}
	out.thickness = lerp(a.thickness, b.thickness, t)
	out.color = lerpColor(a.color, b.color, t)
	out.fill = lerpColor(a.fill, b.fill, t)
	return out
}

func ease(kind string, t float64) float64 {
	t = math.Max(0, math.Min(1, t))
	switch kind {
	case "ease-in":
		return t * t
	case "ease-out":
		return 1 - (1-t)*(1-t)
	case "ease-in-out":
		return t * t * (3 - 2*t)
	}
	return t
}

// remap is the Time Offset modifier: the frame of the layer's own timeline shown at output frame t.
func (m *Modifier) remap(t float64, d *Doc) float64 {
	a, b := float64(d.Start), float64(d.End)
	if m.RangeTo > 0 {
		a, b = float64(m.RangeFrom), float64(m.RangeTo)
	}
	speed := m.Speed
	if speed == 0 {
		speed = 1
	}
	x := (t-float64(d.Start))*speed + m.Offset
	n := b - a + 1
	switch m.Mode {
	case "fixed":
		return m.Offset
	case "reverse":
		return b - fmod(x, n)
	case "loop":
		return a + fmod(x, n)
	case "pingpong":
		if n <= 1 {
			return a
		}
		p := 2 * (n - 1)
		y := fmod(x, p)
		if y > n-1 {
			y = p - y
		}
		return a + y
	}
	return float64(d.Start) + x
}

func fmod(x, n float64) float64 {
	r := math.Mod(x, n)
	if r < 0 {
		r += n
	}
	return r
}
