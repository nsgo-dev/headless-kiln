package strokes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/lottie"
)

// Lottie converts the document to a Lottie animation of shape layers (https://lottie.github.io/lottie-spec/1.0/) at the document's size and frame rate, frame Start becoming Lottie frame 0.
//
// Each keyframe of a layer becomes a shape layer shown until the layer's next keyframe, one group per stroke holding its path, the line as a stroke and the fill as a fill. Interpolated keyframes animate the paths' vertices, widths and colours with the layer's easing, which Lottie's bezier easing reproduces exactly; Build modifiers become trim paths (grow and shrink) and group opacity (fade) keyed at their ramps' ends. Lottie strokes have one width, so a stroke is as wide as its thickness at its mean pressure and as opaque as its mean strength, and vertex colours tint it by their mean. Layers with a changing Noise modifier or a Time Offset modifier, which Lottie cannot express, are written frame by frame as static shapes, each held while it does not change; the returned notes name them and the blends Lottie lacks.
func (d *Doc) Lottie(name string) (*lottie.Animation, []string) {
	a := &lottie.Animation{Name: name, FrameRate: float64(d.FPS), Out: float64(d.Frames()), Width: d.Width, Height: d.Height}
	var notes []string
	var drawn [][]lottie.Layer
	for li := range d.Layers {
		l := &d.Layers[li]
		if l.Hide {
			continue
		}
		label := l.Name
		if label == "" {
			label = fmt.Sprintf("layer %d", li+1)
		}
		switch l.Blend {
		case BlendSubtract:
			notes = append(notes, fmt.Sprintf("layer %q: Lottie has no subtract blend; written as difference", label))
		case BlendDivide:
			notes = append(notes, fmt.Sprintf("layer %q: Lottie has no divide blend; written as color dodge", label))
		}
		ls, why := d.lottieKeys(l, label)
		if why != "" {
			notes = append(notes, fmt.Sprintf("layer %q is written frame by frame: %s", label, why))
			ls = d.lottieFrames(l, label)
		}
		drawn = append(drawn, ls)
	}
	// Lottie lists layers top first; strokes files draw them bottom first.
	for i := len(drawn) - 1; i >= 0; i-- {
		a.Layers = append(a.Layers, drawn[i]...)
	}
	if d.Background != "" {
		bg := mustColor(d.Background, "")
		w, h := float64(d.Width), float64(d.Height)
		a.Layers = append(a.Layers, lottie.Layer{Name: "background", Transform: lottie.Identity(100), Out: a.Out, Shapes: []lottie.Shape{lottie.Group{
			Name:      "background",
			Items:     []lottie.Shape{lottie.Rect{Position: lottie.Vector(w/2, h/2), Size: lottie.Vector(w, h), Radius: lottie.Value(0)}, lottie.Fill{Color: lottie.Vector(rgb(bg)...), Opacity: lottie.Value(100 * bg.A)}},
			Transform: lottie.Identity(100),
		}}})
	}
	for i := range a.Layers {
		a.Layers[i].Index = i + 1
	}
	return a, notes
}

var lottieBlend = map[string]int{
	BlendRegular:   lottie.BlendNormal,
	BlendAdd:       lottie.BlendAdd,
	BlendSubtract:  lottie.BlendDifference,
	BlendMultiply:  lottie.BlendMultiply,
	BlendDivide:    lottie.BlendColorDodge,
	BlendHardLight: lottie.BlendHardLight,
}

// lottieEase holds each layer easing as Lottie's cubic bezier handles. ease-in (t²) and ease-out (2t - t²) are quadratics raised to cubics and ease-in-out is smoothstep (3t² - 2t³), whose Bernstein coefficients are 0, 0, 1, 1, so each curve is exact.
var lottieEase = map[string]lottie.Ease{
	"":            lottie.Linear,
	"linear":      lottie.Linear,
	"ease-in":     {OutX: 1.0 / 3, OutY: 0, InX: 2.0 / 3, InY: 1.0 / 3},
	"ease-out":    {OutX: 1.0 / 3, OutY: 2.0 / 3, InX: 2.0 / 3, InY: 1},
	"ease-in-out": {OutX: 1.0 / 3, OutY: 0, InX: 2.0 / 3, InY: 1},
}

// lt is the Lottie frame of document frame f.
func (d *Doc) lt(f float64) float64 { return f - float64(d.Start) }

func (l *Layer) shell(label string, from, to float64) lottie.Layer {
	op := 1.0
	if l.Opacity != nil {
		op = *l.Opacity
	}
	return lottie.Layer{Name: label, Transform: lottie.Identity(100 * op), Blend: lottieBlend[l.Blend], In: from, Out: to}
}

// keyStrokes is a keyframe's strokes after the modifiers that do not change with time; Build is left to trim paths.
func (d *Doc) keyStrokes(l *Layer, k *Keyframe) []estroke {
	ss := make([]estroke, len(k.Strokes))
	for i := range k.Strokes {
		ss[i] = newStroke(&k.Strokes[i])
	}
	ctx := modCtx{doc: d, frame: k.Frame, t: float64(k.Frame), key: k.Frame}
	for _, m := range l.Modifiers {
		if m.Type != ModTime && m.Type != ModBuild {
			ss = m.apply(ss, ctx)
		}
	}
	return ss
}

// lottieKeys writes each keyframe of l as a shape layer, or returns why l must be written frame by frame.
func (d *Doc) lottieKeys(l *Layer, label string) ([]lottie.Layer, string) {
	var builds []Modifier
	for _, m := range l.Modifiers {
		switch {
		case m.Type == ModTime:
			return nil, "Lottie cannot remap a shape layer's time as the time modifier does"
		case m.Type == ModNoise && (m.Step == nil || *m.Step > 0):
			return nil, "its noise modifier changes the strokes every few frames"
		case m.Type == ModBuild:
			builds = append(builds, m)
		}
	}
	var out []lottie.Layer
	for ki := range l.Frames {
		key := &l.Frames[ki]
		end := d.End + 1
		if ki+1 < len(l.Frames) {
			end = l.Frames[ki+1].Frame
		}
		from, to := max(key.Frame, d.Start), min(end, d.End+1)
		if from >= to {
			continue
		}
		ss := d.keyStrokes(l, key)
		tw := tween{targets: make([]*estroke, len(ss))}
		if l.Interpolate && ki+1 < len(l.Frames) {
			next := &l.Frames[ki+1]
			ns := d.keyStrokes(l, next)
			tw.t0, tw.t1, tw.ease = d.lt(float64(key.Frame)), d.lt(float64(next.Frame)), lottieEase[l.Easing]
			for i := range min(len(key.Strokes), len(next.Strokes)) {
				if len(key.Strokes[i].Points) != len(next.Strokes[i].Points) {
					continue
				}
				if len(ss[i].pts) != len(ns[i].pts) {
					return nil, "its modifiers give a tweened stroke different point counts at the two keyframes"
				}
				tw.targets[i] = &ns[i]
			}
		}
		trims := d.buildTrims(builds, ss, key.Frame, from, to)
		layer := l.shell(fmt.Sprintf("%s@%d", label, key.Frame), d.lt(float64(from)), d.lt(float64(to)))
		for i := len(ss) - 1; i >= 0; i-- {
			if g, ok := strokeGroup(&ss[i], tw.at(i), trims[i]); ok {
				layer.Shapes = append(layer.Shapes, g)
			}
		}
		if len(layer.Shapes) > 0 {
			out = append(out, layer)
		}
	}
	return out, ""
}

// lottieFrames writes l evaluated at every frame, each frame's strokes as static shapes held for as long as they do not change.
func (d *Doc) lottieFrames(l *Layer, label string) []lottie.Layer {
	var out []lottie.Layer
	var last []byte
	for n := d.Start; n <= d.End; n++ {
		el := evalLayer(d, l, n)
		var shapes []lottie.Shape
		for i := len(el.strokes) - 1; i >= 0; i-- {
			if g, ok := strokeGroup(&el.strokes[i], nil, nil); ok {
				shapes = append(shapes, g)
			}
		}
		if len(shapes) == 0 {
			last = nil
			continue
		}
		key, err := json.Marshal(shapes)
		if err == nil && last != nil && bytes.Equal(key, last) {
			out[len(out)-1].Out++
			continue
		}
		last = key
		layer := l.shell(fmt.Sprintf("%s#%d", label, n), d.lt(float64(n)), d.lt(float64(n+1)))
		layer.Shapes = shapes
		out = append(out, layer)
	}
	return out
}

// tween is a keyframe's interpolation toward the next: each stroke's target, nil when it holds, from Lottie frame t0 to t1.
type tween struct {
	targets []*estroke
	t0, t1  float64
	ease    lottie.Ease
}

type strokeTween struct {
	to     *estroke
	t0, t1 float64
	ease   lottie.Ease
}

func (t tween) at(i int) *strokeTween {
	if t.targets[i] == nil {
		return nil
	}
	return &strokeTween{t.targets[i], t.t0, t.t1, t.ease}
}

// vec is a static vector, or with tw the vector tweened from a to b.
func (tw *strokeTween) vec(a, b []float64) lottie.Prop {
	if tw == nil || slices.Equal(a, b) {
		return lottie.Vector(a...)
	}
	return lottie.Prop{Keys: []lottie.Keyframe{{Time: tw.t0, Values: a, Ease: tw.ease}, {Time: tw.t1, Values: b}}}
}

func (tw *strokeTween) scalar(a, b float64) lottie.Prop {
	if tw == nil || a == b {
		return lottie.Value(a)
	}
	return lottie.Prop{Keys: []lottie.Keyframe{{Time: tw.t0, Values: []float64{a}, Ease: tw.ease}, {Time: tw.t1, Values: []float64{b}}}}
}

func (tw *strokeTween) path(a, b lottie.Bezier) lottie.Prop {
	if tw == nil {
		return lottie.ShapeValue(a)
	}
	return lottie.Prop{Keys: []lottie.Keyframe{{Time: tw.t0, Shape: &a, Ease: tw.ease}, {Time: tw.t1, Shape: &b}}}
}

// rgb is a colour as Lottie's [r, g, b, a] from 0 to 1, opaque: Lottie players take alpha from the style's opacity.
func rgb(c RGBA) []float64 {
	q := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }
	return []float64{q(c.R), q(c.G), q(c.B), 1}
}

// style is what one Lottie stroke and fill carry of a stroke: its width and line colour and opacity at their means over the points, and its fill.
type style struct {
	width, opacity float64
	color          []float64
	fill           []float64
	fillOpacity    float64
	dot            float64
}

func styleOf(e *estroke) style {
	var p, s float64
	var col RGBA
	for _, v := range e.pts {
		p += v.pressure
		s += v.strength
		c := RGBA{lerp(e.color.R, v.vc.R, v.vc.A), lerp(e.color.G, v.vc.G, v.vc.A), lerp(e.color.B, v.vc.B, v.vc.A), 0}
		col.R, col.G, col.B = col.R+c.R, col.G+c.G, col.B+c.B
	}
	n := float64(len(e.pts))
	col = RGBA{col.R / n, col.G / n, col.B / n, 1}
	return style{
		width: math.Max(0, e.thickness*p/n), opacity: 100 * math.Max(0, math.Min(1, e.color.A*s/n)), color: rgb(col),
		fill: rgb(e.fill), fillOpacity: 100 * math.Max(0, math.Min(1, e.fill.A)),
		dot: math.Max(0, e.thickness*e.pts[0].pressure),
	}
}

func points(e *estroke) [][2]float64 {
	out := make([][2]float64, len(e.pts))
	for i, p := range e.pts {
		out[i] = [2]float64{p.x, p.y}
	}
	return out
}

// strokeGroup is a stroke as a Lottie group, tweened by tw and trimmed by tr when they are not nil; ok is false when it draws nothing.
func strokeGroup(e *estroke, tw *strokeTween, tr *trimAnim) (lottie.Group, bool) {
	if len(e.pts) == 0 {
		return lottie.Group{}, false
	}
	to := e
	if tw != nil {
		to = tw.to
	}
	a, b := styleOf(e), styleOf(to)
	_, length := arcLengths(e.pts, e.cyclic)
	var items []lottie.Shape
	if length == 0 {
		// A dot: the raster draws a round point as wide as the stroke there.
		if !e.line || max(a.dot, b.dot) == 0 {
			return lottie.Group{}, false
		}
		p, q := e.pts[0], to.pts[0]
		items = append(items, lottie.Ellipse{Position: tw.vec([]float64{p.x, p.y}, []float64{q.x, q.y}), Size: tw.vec([]float64{a.dot, a.dot}, []float64{b.dot, b.dot})})
		if tr != nil && tr.trims {
			items = append(items, tr.trim())
		}
		items = append(items, lottie.Fill{Color: tw.vec(a.color, b.color), Opacity: tw.scalar(a.opacity, b.opacity)})
	} else {
		line := e.line && max(a.width, b.width) > 0 && max(a.opacity, b.opacity) > 0
		fill := e.filled && len(e.pts) >= 3 && max(a.fillOpacity, b.fillOpacity) > 0
		if !line && !fill {
			return lottie.Group{}, false
		}
		items = append(items, lottie.Path{Shape: tw.path(lottie.Polyline(points(e), e.cyclic), lottie.Polyline(points(to), e.cyclic))})
		if tr != nil && tr.trims {
			items = append(items, tr.trim())
		}
		// Listed first is drawn on top: the line over the fill, as the raster draws them.
		if line {
			c := lottie.CapRound
			if e.flatCap && !e.cyclic {
				c = lottie.CapButt
			}
			items = append(items, lottie.Stroke{Color: tw.vec(a.color, b.color), Opacity: tw.scalar(a.opacity, b.opacity), Width: tw.scalar(a.width, b.width), Cap: c})
		}
		if fill {
			items = append(items, lottie.Fill{Color: tw.vec(a.fill, b.fill), Opacity: tw.scalar(a.fillOpacity, b.fillOpacity)})
		}
	}
	g := lottie.Group{Items: items, Transform: lottie.Identity(100)}
	if tr != nil {
		g.Transform.Opacity = tr.alpha
	}
	return g, true
}

// trimAnim is one stroke's Build animation: the trim's start and end in percent and the group's opacity.
type trimAnim struct {
	trims      bool
	start, end lottie.Prop
	alpha      lottie.Prop
}

func (t *trimAnim) trim() lottie.Trim {
	return lottie.Trim{Start: t.start, End: t.end, Offset: lottie.Value(0)}
}

// buildState is how much of a stroke the Build modifiers leave at a moment: the part from a to b of its length and its opacity.
type buildState struct {
	a, b, alpha float64
	gone        bool
}

// buildAt runs the Build modifiers at layer time t as build does, tracking each stroke's visible part as a fraction of its length lens[i] instead of cutting its points.
func buildAt(builds []Modifier, lens []float64, key int, t float64) []buildState {
	st := make([]buildState, len(lens))
	for i := range st {
		st[i] = buildState{b: 1, alpha: 1}
	}
	for _, m := range builds {
		length := m.Length
		if length == 0 {
			length = 8
		}
		from := key
		if m.StartFrame > 0 {
			from = m.StartFrame
		}
		p := math.Max(0, math.Min(1, (t-float64(from)-m.Delay)/length))
		total := 0.0
		for i := range st {
			if !st[i].gone {
				total += (st[i].b - st[i].a) * lens[i]
			}
		}
		cum := 0.0
		for i := range st {
			s := &st[i]
			if s.gone {
				continue
			}
			l := (s.b - s.a) * lens[i]
			var q float64
			switch {
			case m.Mode == "concurrent":
				q = p
			case l == 0 || total == 0:
				if p*total >= cum && p > 0 {
					q = 1
				}
			default:
				q = math.Max(0, math.Min(1, (p*total-cum)/l))
			}
			cum += l
			switch m.Transition {
			case "shrink":
				if q >= 1 {
					s.a, s.gone = s.b, true
				} else {
					s.a += q * (s.b - s.a)
				}
			case "fade":
				s.alpha *= 1 - q
				if q >= 1 {
					s.alpha, s.gone = 0, true
				}
			default:
				if q <= 0 {
					s.b, s.gone = s.a, true
				} else {
					s.b = s.a + q*(s.b-s.a)
				}
			}
		}
	}
	return st
}

// buildTrims keys each stroke's Build animation over document frames from up to to: at every frame and at the ends of each modifier's ramp and of each stroke's share of a sequential build, the keys between which it is linear then dropped.
func (d *Doc) buildTrims(builds []Modifier, ss []estroke, key, from, to int) []*trimAnim {
	out := make([]*trimAnim, len(ss))
	if len(builds) == 0 {
		return out
	}
	lens := make([]float64, len(ss))
	total := 0.0
	for i := range ss {
		_, lens[i] = arcLengths(ss[i].pts, ss[i].cyclic)
		total += lens[i]
	}
	var ts []float64
	for f := from; f <= to; f++ {
		ts = append(ts, float64(f))
	}
	trims := false
	for _, m := range builds {
		trims = trims || m.Transition != "fade"
		length := m.Length
		if length == 0 {
			length = 8
		}
		start := float64(key)
		if m.StartFrame > 0 {
			start = float64(m.StartFrame)
		}
		r0 := start + m.Delay
		ts = append(ts, r0, r0+length)
		if m.Mode != "concurrent" && total > 0 {
			cum := 0.0
			for _, l := range lens {
				ts = append(ts, r0+length*cum/total, r0+length*(cum+l)/total)
				cum += l
			}
		}
	}
	slices.Sort(ts)
	var times []float64
	for _, t := range ts {
		if t >= float64(from) && t <= float64(to) && (len(times) == 0 || t-times[len(times)-1] > 1e-3) {
			times = append(times, t)
		}
	}
	states := make([][]buildState, len(times))
	for k, t := range times {
		states[k] = buildAt(builds, lens, key, t)
	}
	for i := range ss {
		series := func(v func(buildState) float64) lottie.Prop {
			vals := make([]float64, len(times))
			for k := range times {
				vals[k] = v(states[k][i])
			}
			return linearKeys(d, times, vals)
		}
		out[i] = &trimAnim{
			trims: trims,
			start: series(func(s buildState) float64 { return 100 * s.a }),
			end:   series(func(s buildState) float64 { return 100 * s.b }),
			alpha: series(func(s buildState) float64 { return 100 * s.alpha }),
		}
	}
	return out
}

// linearKeys keys vals at document frames times with linear easing, dropping each key the line between its neighbours already passes through, or is a static value when they are all equal.
func linearKeys(d *Doc, times, vals []float64) lottie.Prop {
	const eps = 1e-4
	keep := []int{0}
	for k := 1; k < len(times)-1; k++ {
		i, j := keep[len(keep)-1], k+1
		u := (times[k] - times[i]) / (times[j] - times[i])
		if math.Abs(vals[i]+(vals[j]-vals[i])*u-vals[k]) > eps {
			keep = append(keep, k)
		}
	}
	if len(times) > 1 {
		keep = append(keep, len(times)-1)
	}
	// Lottie holds the first and last keys' values beyond them, so a run of equal keys at either end needs only its inner key.
	for len(keep) > 1 && math.Abs(vals[keep[0]]-vals[keep[1]]) <= eps {
		keep = keep[1:]
	}
	for len(keep) > 1 && math.Abs(vals[keep[len(keep)-1]]-vals[keep[len(keep)-2]]) <= eps {
		keep = keep[:len(keep)-1]
	}
	flat := true
	for _, k := range keep {
		flat = flat && math.Abs(vals[k]-vals[0]) <= eps
	}
	if flat {
		return lottie.Value(vals[0])
	}
	keys := make([]lottie.Keyframe, len(keep))
	for n, k := range keep {
		keys[n] = lottie.Keyframe{Time: d.lt(times[k]), Values: []float64{vals[k]}, Ease: lottie.Linear}
	}
	return lottie.Prop{Keys: keys}
}
