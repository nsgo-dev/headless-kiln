package strokes

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/lottie"
)

// groupItems returns the items of every stroke group of the layer.
func groupItems(t *testing.T, l lottie.Layer) [][]lottie.Shape {
	t.Helper()
	var out [][]lottie.Shape
	for _, s := range l.Shapes {
		g, ok := s.(lottie.Group)
		if !ok {
			t.Fatalf("layer %s holds a %T, want groups", l.Name, s)
		}
		out = append(out, g.Items)
	}
	return out
}

func find[T lottie.Shape](items []lottie.Shape) (T, bool) {
	for _, it := range items {
		if v, ok := it.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func keyValues(p lottie.Prop) (ts, vs []float64) {
	for _, k := range p.Keys {
		ts = append(ts, k.Time)
		vs = append(vs, k.Values[0])
	}
	return ts, vs
}

func near(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-9 {
			return false
		}
	}
	return true
}

func TestLottieStraightLineDrawsOnWithTrim(t *testing.T) {
	d := parse(t, `version: 1
width: 128
height: 64
fps: 30
end: 12
layers:
  - name: ink
    modifiers:
      - {type: build, length: 6, delay: 2}
    frames:
      - frame: 1
        strokes:
          - {thickness: 8, points: [[10, 32], [118, 32]]}
`)
	a, notes := d.Lottie("line")
	if len(notes) > 0 || len(a.Layers) != 1 || a.FrameRate != 30 || a.In != 0 || a.Out != 12 || a.Width != 128 || a.Height != 64 {
		t.Fatalf("animation %+v, notes %v", a, notes)
	}
	l := a.Layers[0]
	if l.In != 0 || l.Out != 12 {
		t.Errorf("layer spans %v..%v, want 0..12", l.In, l.Out)
	}
	items := groupItems(t, l)
	if len(items) != 1 {
		t.Fatalf("%d groups", len(items))
	}
	tm, ok := find[lottie.Trim](items[0])
	if !ok {
		t.Fatal("no trim path")
	}
	if tm.Start.Keys != nil || tm.Start.Static != 0.0 {
		t.Errorf("trim start %+v, want 0", tm.Start)
	}
	// Frame 1 is Lottie frame 0; the build starts 2 frames later and draws over 6.
	ts, vs := keyValues(tm.End)
	if !near(ts, []float64{2, 8}) || !near(vs, []float64{0, 100}) {
		t.Errorf("trim end keys at %v = %v, want 0%% at 2 and 100%% at 8", ts, vs)
	}
	for _, k := range tm.End.Keys[:1] {
		if k.Ease != lottie.Linear || k.Hold {
			t.Errorf("trim key easing %+v", k)
		}
	}
	st, ok := find[lottie.Stroke](items[0])
	if !ok || st.Width.Static != 8.0 || st.Cap != lottie.CapRound {
		t.Errorf("stroke %+v", st)
	}
	path, _ := find[lottie.Path](items[0])
	b := path.Shape.Static.(lottie.Bezier)
	if b.Closed || len(b.Vertices) != 2 || b.Vertices[0] != [2]float64{10, 32} || b.Vertices[1] != [2]float64{118, 32} {
		t.Errorf("path %+v", b)
	}
}

func TestLottieSequentialBuildSharesTheDrawTime(t *testing.T) {
	d := parse(t, `version: 1
width: 64
height: 64
end: 10
layers:
  - modifiers:
      - {type: build, length: 8}
      - {type: build, transition: fade, mode: concurrent, length: 2, delay: 8}
    frames:
      - frame: 1
        strokes:
          - {points: [[0, 0], [30, 0]]}
          - {points: [[0, 10], [10, 10]]}
`)
	a, _ := d.Lottie("seq")
	items := groupItems(t, a.Layers[0])
	// Groups are listed top first: the second stroke, then the first.
	second, _ := find[lottie.Trim](items[0])
	first, _ := find[lottie.Trim](items[1])
	if ts, vs := keyValues(first.End); !near(ts, []float64{0, 6}) || !near(vs, []float64{0, 100}) {
		t.Errorf("first stroke's trim end at %v = %v, want 0..100 over frames 0..6", ts, vs)
	}
	if ts, vs := keyValues(second.End); !near(ts, []float64{6, 8}) || !near(vs, []float64{0, 100}) {
		t.Errorf("second stroke's trim end at %v = %v, want 0..100 over frames 6..8", ts, vs)
	}
	g := a.Layers[0].Shapes[1].(lottie.Group)
	if ts, vs := keyValues(g.Transform.Opacity); !near(ts, []float64{8, 10}) || !near(vs, []float64{100, 0}) {
		t.Errorf("fade at %v = %v, want 100 to 0 over frames 8..10", ts, vs)
	}
}

func TestLottieColoursAreZeroToOne(t *testing.T) {
	d := parse(t, `version: 1
width: 32
height: 32
background: '#00000040'
layers:
  - frames:
      - frame: 1
        strokes:
          - {material: both, color: '#ff800080', fill: '#3366ff', points: [[4, 4], [28, 4], [16, 28]]}
`)
	a, _ := d.Lottie("c")
	if len(a.Layers) != 2 || a.Layers[1].Name != "background" {
		t.Fatalf("layers %+v", a.Layers)
	}
	items := groupItems(t, a.Layers[0])[0]
	st, _ := find[lottie.Stroke](items)
	fl, _ := find[lottie.Fill](items)
	if got := st.Color.Static.([]float64); !near(got, []float64{1, 128.0 / 255, 0, 1}) || math.Abs(st.Opacity.Static.(float64)-100*128.0/255) > 1e-9 {
		t.Errorf("stroke colour %v opacity %v", got, st.Opacity.Static)
	}
	if got := fl.Color.Static.([]float64); !near(got, []float64{0.2, 0.4, 1, 1}) || fl.Opacity.Static != 100.0 {
		t.Errorf("fill colour %v opacity %v", got, fl.Opacity.Static)
	}
	bg, _ := find[lottie.Fill](groupItems(t, a.Layers[1])[0])
	if got := bg.Color.Static.([]float64); !near(got, []float64{0, 0, 0, 1}) || math.Abs(bg.Opacity.Static.(float64)-100*64.0/255) > 1e-9 {
		t.Errorf("background %v opacity %v", got, bg.Opacity.Static)
	}
	// The line draws over the fill: Lottie draws a group's earlier styles on top.
	if _, ok := items[1].(lottie.Stroke); !ok {
		t.Errorf("group items %T, want the path, then the stroke, then the fill", items)
	}
}

// cubic evaluates Lottie's timing curve at time fraction x by bisecting for the curve parameter.
func cubic(e lottie.Ease, x float64) float64 {
	b := func(p1, p2, s float64) float64 { return 3*(1-s)*(1-s)*s*p1 + 3*(1-s)*s*s*p2 + s*s*s }
	lo, hi := 0.0, 1.0
	for range 60 {
		mid := (lo + hi) / 2
		if b(e.OutX, e.InX, mid) < x {
			lo = mid
		} else {
			hi = mid
		}
	}
	return b(e.OutY, e.InY, (lo+hi)/2)
}

func TestLottieEasingMatchesTheTween(t *testing.T) {
	for _, kind := range easings {
		e := lottieEase[kind]
		for i := range 21 {
			x := float64(i) / 20
			if got, want := cubic(e, x), ease(kind, x); math.Abs(got-want) > 1e-9 {
				t.Errorf("%s at %v: bezier %v, tween %v", kind, x, got, want)
			}
		}
	}
}

func TestLottieTweenKeysThePath(t *testing.T) {
	d := parse(t, `version: 1
width: 64
height: 64
end: 8
layers:
  - interpolate: true
    easing: ease-out
    frames:
      - frame: 2
        strokes:
          - {thickness: 4, color: '#000000', points: [[0, 0], [10, 0]]}
      - frame: 6
        strokes:
          - {thickness: 8, color: '#ffffff', points: [[0, 20], [10, 30]]}
`)
	a, _ := d.Lottie("tw")
	if len(a.Layers) != 2 {
		t.Fatalf("%d layers, want one per keyframe", len(a.Layers))
	}
	first := a.Layers[0]
	if first.In != 1 || first.Out != 5 || a.Layers[1].In != 5 || a.Layers[1].Out != 8 {
		t.Errorf("keyframe layers span %v..%v and %v..%v", first.In, first.Out, a.Layers[1].In, a.Layers[1].Out)
	}
	items := groupItems(t, first)[0]
	path, _ := find[lottie.Path](items)
	if len(path.Shape.Keys) != 2 {
		t.Fatalf("path keys %+v", path.Shape)
	}
	k0, k1 := path.Shape.Keys[0], path.Shape.Keys[1]
	if k0.Time != 1 || k1.Time != 5 || k0.Ease != lottieEase["ease-out"] || k0.Shape.Vertices[1] != [2]float64{10, 0} || k1.Shape.Vertices[1] != [2]float64{10, 30} {
		t.Errorf("path keys %+v %+v", k0, k1)
	}
	st, _ := find[lottie.Stroke](items)
	if ts, vs := keyValues(st.Width); !near(ts, []float64{1, 5}) || !near(vs, []float64{4, 8}) {
		t.Errorf("width keys at %v = %v", ts, vs)
	}
	if len(st.Color.Keys) != 2 || !near(st.Color.Keys[1].Values, []float64{1, 1, 1, 1}) {
		t.Errorf("colour keys %+v", st.Color)
	}
	// The last keyframe holds: nothing animates.
	last, _ := find[lottie.Path](groupItems(t, a.Layers[1])[0])
	if last.Shape.Keys != nil {
		t.Errorf("the held keyframe animates: %+v", last.Shape)
	}
}

func TestLottieNoiseIsWrittenFrameByFrame(t *testing.T) {
	d := parse(t, `version: 1
width: 64
height: 64
end: 8
layers:
  - name: wobble
    modifiers:
      - {type: noise, amplitude: 3, step: 4}
    frames:
      - frame: 1
        strokes:
          - {points: [[0, 32], [32, 20], [64, 32]]}
  - name: still
    modifiers:
      - {type: noise, amplitude: 3, step: 0}
    frames:
      - frame: 1
        strokes:
          - {points: [[0, 10], [64, 10]]}
`)
	a, notes := d.Lottie("n")
	if len(notes) != 1 || !strings.Contains(notes[0], `"wobble"`) {
		t.Fatalf("notes %v", notes)
	}
	// still is on top, one keyframe layer; wobble holds each noise pattern for its 4 frames.
	var spans [][2]float64
	for _, l := range a.Layers[1:] {
		spans = append(spans, [2]float64{l.In, l.Out})
	}
	if a.Layers[0].Name != "still@1" || len(spans) != 2 || spans[0] != [2]float64{0, 4} || spans[1] != [2]float64{4, 8} {
		t.Errorf("layers %s then %v", a.Layers[0].Name, spans)
	}
	// Each frame's shapes are the raster's: frame 5's middle point is where Evaluate puts it.
	f5 := Evaluate(d, 5).layers[0].strokes[0].pts[1]
	path, _ := find[lottie.Path](groupItems(t, a.Layers[2])[0])
	if got := path.Shape.Static.(lottie.Bezier).Vertices[1]; got != [2]float64{f5.x, f5.y} {
		t.Errorf("frame 5 vertex %v, want %v", got, [2]float64{f5.x, f5.y})
	}
}
