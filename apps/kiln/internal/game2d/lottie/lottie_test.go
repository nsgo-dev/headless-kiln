package lottie_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/lottie"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/strokes"
)

var update = flag.Bool("update", false, "rewrite the JSON goldens")

// validator checks a Lottie document's structure against the specification's schema (https://github.com/lottie/lottie-spec/tree/main/schema): the required keys of the animation, layers, shapes, properties, keyframes and bezier values, their types and the enums' ranges. It covers the objects these writers emit and rejects any other shape or layer type.
type validator struct{ errs []string }

func (v *validator) fail(at, format string, args ...any) {
	v.errs = append(v.errs, at+": "+fmt.Sprintf(format, args...))
}

func (v *validator) obj(at string, x any, keys ...string) map[string]any {
	m, ok := x.(map[string]any)
	if !ok {
		v.fail(at, "want an object, got %T", x)
		return nil
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			v.fail(at, "missing required %q", k)
		}
	}
	return m
}

func (v *validator) num(at string, x any) (float64, bool) {
	f, ok := x.(float64)
	if !ok {
		v.fail(at, "want a number, got %T", x)
	}
	return f, ok
}

func (v *validator) integer(at string, x any, lo, hi int) {
	if f, ok := v.num(at, x); ok && (f != math.Trunc(f) || f < float64(lo) || f > float64(hi)) {
		v.fail(at, "want an integer from %d to %d, got %v", lo, hi, f)
	}
}

func (v *validator) nums(at string, x any, n int) []float64 {
	a, ok := x.([]any)
	if !ok {
		v.fail(at, "want an array, got %T", x)
		return nil
	}
	if n > 0 && len(a) != n {
		v.fail(at, "want %d numbers, got %d", n, len(a))
	}
	out := make([]float64, 0, len(a))
	for i, e := range a {
		if f, ok := v.num(fmt.Sprintf("%s[%d]", at, i), e); ok {
			out = append(out, f)
		}
	}
	return out
}

// value checks a property value of kind "scalar", "vector", "color" or "bezier".
func (v *validator) value(at, kind string, x any) {
	switch kind {
	case "scalar":
		v.num(at, x)
	case "vector":
		if len(v.nums(at, x, 0)) < 2 {
			v.fail(at, "a vector has at least two components")
		}
	case "color":
		c := v.nums(at, x, 0)
		if len(c) < 3 || len(c) > 4 {
			v.fail(at, "a colour has 3 or 4 components, got %d", len(c))
		}
		for _, f := range c {
			if f < 0 || f > 1 {
				v.fail(at, "colour component %v is outside [0, 1]", f)
			}
		}
	case "bezier":
		m := v.obj(at, x, "i", "o", "v")
		if m == nil {
			return
		}
		n := -1
		for _, k := range []string{"i", "o", "v"} {
			a, ok := m[k].([]any)
			if !ok {
				v.fail(at+"."+k, "want an array")
				continue
			}
			if n >= 0 && len(a) != n {
				v.fail(at+"."+k, "has %d points, the others %d", len(a), n)
			}
			n = len(a)
			for i, p := range a {
				v.nums(fmt.Sprintf("%s.%s[%d]", at, k, i), p, 2)
			}
		}
		if c, ok := m["c"]; ok {
			if _, ok := c.(bool); !ok {
				v.fail(at+".c", "want a boolean")
			}
		}
	}
}

func (v *validator) handle(at string, x any) {
	m := v.obj(at, x, "x", "y")
	if m == nil {
		return
	}
	for _, k := range []string{"x", "y"} {
		var vals []float64
		if a, ok := m[k].([]any); ok {
			for _, e := range a {
				f, _ := v.num(at+"."+k, e)
				vals = append(vals, f)
			}
		} else if f, ok := v.num(at+"."+k, m[k]); ok {
			vals = []float64{f}
		}
		for _, f := range vals {
			if k == "x" && (f < 0 || f > 1) {
				v.fail(at+".x", "time handle %v is outside [0, 1]", f)
			}
		}
	}
}

// prop checks an animatable property: "a" 0 with a static "k", or "a" 1 with keyframes in increasing time, each with its value and, unless held or last, its easing handles.
func (v *validator) prop(at, kind string, x any) {
	m := v.obj(at, x, "a", "k")
	if m == nil {
		return
	}
	switch m["a"] {
	case 0.0:
		v.value(at+".k", kind, m["k"])
	case 1.0:
		keys, ok := m["k"].([]any)
		if !ok || len(keys) == 0 {
			v.fail(at+".k", "an animated property needs keyframes")
			return
		}
		last := math.Inf(-1)
		for i, kx := range keys {
			kat := fmt.Sprintf("%s.k[%d]", at, i)
			k := v.obj(kat, kx, "t", "s")
			if k == nil {
				continue
			}
			if t, ok := v.num(kat+".t", k["t"]); ok {
				if !(t > last) {
					v.fail(kat+".t", "keyframe times must increase, got %v after %v", t, last)
				}
				last = t
			}
			switch kind {
			case "scalar":
				v.nums(kat+".s", k["s"], 1)
			case "bezier":
				if a, ok := k["s"].([]any); !ok || len(a) != 1 {
					v.fail(kat+".s", "a path keyframe holds one bezier")
				} else {
					v.value(kat+".s[0]", kind, a[0])
				}
			default:
				v.value(kat+".s", kind, k["s"])
			}
			if h, ok := k["h"]; ok {
				v.integer(kat+".h", h, 0, 1)
			}
			if i < len(keys)-1 && k["h"] != 1.0 {
				v.handle(kat+".o", k["o"])
				v.handle(kat+".i", k["i"])
			}
		}
	default:
		v.fail(at+".a", "want 0 or 1, got %v", m["a"])
	}
}

func (v *validator) transform(at string, x any) {
	m := v.obj(at, x)
	for k, kind := range map[string]string{"a": "vector", "p": "vector", "s": "vector", "r": "scalar", "o": "scalar"} {
		if p, ok := m[k]; ok {
			v.prop(at+"."+k, kind, p)
		}
	}
}

func (v *validator) shape(at string, x any) {
	m := v.obj(at, x, "ty")
	if m == nil {
		return
	}
	switch m["ty"] {
	case "gr":
		items, ok := m["it"].([]any)
		if !ok {
			v.fail(at+".it", "a group needs items")
			return
		}
		for i, it := range items {
			v.shape(fmt.Sprintf("%s.it[%d]", at, i), it)
		}
		if len(items) == 0 || items[len(items)-1].(map[string]any)["ty"] != "tr" {
			v.fail(at+".it", "a group's last item is its transform")
		}
	case "tr":
		v.transform(at, m)
	case "sh":
		v.obj(at, m, "ks")
		v.prop(at+".ks", "bezier", m["ks"])
	case "el":
		v.obj(at, m, "p", "s")
		v.prop(at+".p", "vector", m["p"])
		v.prop(at+".s", "vector", m["s"])
	case "rc":
		v.obj(at, m, "p", "s")
		v.prop(at+".p", "vector", m["p"])
		v.prop(at+".s", "vector", m["s"])
		if r, ok := m["r"]; ok {
			v.prop(at+".r", "scalar", r)
		}
	case "fl":
		v.obj(at, m, "c", "o")
		v.prop(at+".c", "color", m["c"])
		v.prop(at+".o", "scalar", m["o"])
		if r, ok := m["r"]; ok {
			v.integer(at+".r", r, 1, 2)
		}
	case "st":
		v.obj(at, m, "c", "o", "w")
		v.prop(at+".c", "color", m["c"])
		v.prop(at+".o", "scalar", m["o"])
		v.prop(at+".w", "scalar", m["w"])
		for _, k := range []string{"lc", "lj"} {
			if c, ok := m[k]; ok {
				v.integer(at+"."+k, c, 1, 3)
			}
		}
	case "tm":
		v.obj(at, m, "s", "e", "o")
		for _, k := range []string{"s", "e", "o"} {
			v.prop(at+"."+k, "scalar", m[k])
		}
		if mm, ok := m["m"]; ok {
			v.integer(at+".m", mm, 1, 2)
		}
	default:
		v.fail(at+".ty", "shape type %v is not one these writers emit", m["ty"])
	}
}

func validate(data []byte) []string {
	v := &validator{}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return []string{err.Error()}
	}
	m := v.obj("animation", root, "v", "fr", "ip", "op", "w", "h", "layers")
	if m == nil {
		return v.errs
	}
	if _, ok := m["v"].(string); !ok {
		v.fail("v", "want a version string")
	}
	if fr, ok := v.num("fr", m["fr"]); ok && !(fr > 0) {
		v.fail("fr", "must be > 0")
	}
	ip, _ := v.num("ip", m["ip"])
	if op, ok := v.num("op", m["op"]); ok && !(op > ip) {
		v.fail("op", "must be after ip")
	}
	v.integer("w", m["w"], 0, math.MaxInt32)
	v.integer("h", m["h"], 0, math.MaxInt32)
	layers, ok := m["layers"].([]any)
	if !ok {
		v.fail("layers", "want an array")
		return v.errs
	}
	inds := map[float64]bool{}
	for i, lx := range layers {
		at := fmt.Sprintf("layers[%d]", i)
		l := v.obj(at, lx, "ty", "ip", "op", "ks", "ind")
		if l == nil {
			continue
		}
		if ind, ok := v.num(at+".ind", l["ind"]); ok {
			if inds[ind] {
				v.fail(at+".ind", "index %v is used twice", ind)
			}
			inds[ind] = true
		}
		lip, _ := v.num(at+".ip", l["ip"])
		if lop, ok := v.num(at+".op", l["op"]); ok && !(lop > lip) {
			v.fail(at+".op", "must be after ip")
		}
		if bm, ok := l["bm"]; ok {
			v.integer(at+".bm", bm, 0, 16)
		}
		v.transform(at+".ks", l["ks"])
		if l["ty"] != float64(lottie.LayerShape) {
			v.fail(at+".ty", "layer type %v is not one these writers emit", l["ty"])
			continue
		}
		shapes, ok := l["shapes"].([]any)
		if !ok {
			v.fail(at+".shapes", "a shape layer needs shapes")
		}
		for j, s := range shapes {
			v.shape(fmt.Sprintf("%s.shapes[%d]", at, j), s)
		}
	}
	return v.errs
}

func mustValid(t *testing.T, data []byte) {
	t.Helper()
	for _, e := range validate(data) {
		t.Error(e)
	}
}

func TestTopLevelFields(t *testing.T) {
	a := &lottie.Animation{FrameRate: 30, Out: 12, Width: 64, Height: 32, Layers: []lottie.Layer{{Index: 1, Name: "dot", Transform: lottie.Identity(100), Out: 12, Shapes: []lottie.Shape{
		lottie.Group{Items: []lottie.Shape{lottie.Ellipse{Position: lottie.Vector(32, 16), Size: lottie.Vector(8, 8)}, lottie.Fill{Color: lottie.Vector(1, 0, 0, 1), Opacity: lottie.Value(100)}}, Transform: lottie.Identity(100)},
	}}}}
	data, err := a.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	mustValid(t, data)
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"v": lottie.Version, "fr": 30.0, "ip": 0.0, "op": 12.0, "w": 64.0, "h": 32.0}
	for k, w := range want {
		if root[k] != w {
			t.Errorf("%s = %v, want %v", k, root[k], w)
		}
	}
	if l, ok := root["layers"].([]any); !ok || len(l) != 1 {
		t.Errorf("layers = %v", root["layers"])
	}
	// The validator catches what a player would reject.
	broken := bytes.Replace(data, []byte(`"fr":30,`), nil, 1)
	broken = bytes.Replace(broken, []byte(`"ty":"el"`), []byte(`"ty":"zz"`), 1)
	errs := strings.Join(validate(broken), "\n")
	if !strings.Contains(errs, `missing required "fr"`) || !strings.Contains(errs, "shape type zz") {
		t.Errorf("validating a file without fr and with an unknown shape: %s", errs)
	}
}

func TestKeyframesRoundTrip(t *testing.T) {
	square := lottie.Polyline([][2]float64{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, true)
	moved := lottie.Polyline([][2]float64{{1, 1}, {11, 1}, {11, 11}, {1, 11}}, true)
	ease := lottie.Ease{OutX: 1.0 / 3, OutY: 0, InX: 2.0 / 3, InY: 1}
	opacity := lottie.Prop{Keys: []lottie.Keyframe{
		{Time: 0, Values: []float64{0}, Ease: ease},
		{Time: 2.5, Values: []float64{60}, Hold: true},
		{Time: 7, Values: []float64{100}},
	}}
	tr := lottie.Identity(100)
	tr.Opacity = opacity
	a := &lottie.Animation{FrameRate: 24, Out: 8, Width: 16, Height: 16, Layers: []lottie.Layer{{Index: 1, Name: "box", Transform: tr, Out: 8, Shapes: []lottie.Shape{
		lottie.Group{Items: []lottie.Shape{
			lottie.Path{Shape: lottie.Prop{Keys: []lottie.Keyframe{{Time: 0, Shape: &square, Ease: lottie.Linear}, {Time: 8, Shape: &moved}}}},
			lottie.Stroke{Color: lottie.Vector(0, 0, 1, 1), Opacity: lottie.Value(100), Width: lottie.Value(2), Cap: lottie.CapRound},
		}, Transform: lottie.Identity(100)},
	}}}}
	data, err := a.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	mustValid(t, data)
	var root struct {
		Layers []struct {
			KS struct {
				O struct {
					A int `json:"a"`
					K []struct {
						T float64   `json:"t"`
						S []float64 `json:"s"`
						H int       `json:"h"`
						O *struct{ X, Y []float64 }
						I *struct{ X, Y []float64 }
					} `json:"k"`
				} `json:"o"`
			} `json:"ks"`
			Shapes []struct {
				It []struct {
					Ty string `json:"ty"`
					KS struct {
						K []struct {
							T float64 `json:"t"`
							S []struct {
								V [][2]float64 `json:"v"`
								C bool         `json:"c"`
							} `json:"s"`
							O *struct{ X, Y float64 }
						} `json:"k"`
					} `json:"ks"`
				} `json:"it"`
			} `json:"shapes"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	ks := root.Layers[0].KS.O
	if ks.A != 1 || len(ks.K) != 3 {
		t.Fatalf("opacity %+v", ks)
	}
	for i, k := range opacity.Keys {
		got := ks.K[i]
		if got.T != k.Time || len(got.S) != 1 || got.S[0] != k.Values[0] || (got.H == 1) != (k.Hold && i < 2) {
			t.Errorf("key %d: t %v s %v h %d, want %+v", i, got.T, got.S, got.H, k)
		}
	}
	if o, in := ks.K[0].O, ks.K[0].I; o == nil || in == nil || o.X[0] != 0.3333 || o.Y[0] != 0 || in.X[0] != 0.6667 || in.Y[0] != 1 {
		t.Errorf("first key's easing %+v %+v", o, in)
	}
	if ks.K[1].O != nil || ks.K[2].O != nil {
		t.Error("a hold or last key carries easing")
	}
	path := root.Layers[0].Shapes[0].It[0]
	if path.Ty != "sh" || len(path.KS.K) != 2 || path.KS.K[1].T != 8 || path.KS.K[0].O == nil || path.KS.K[0].O.X != 0 {
		t.Fatalf("path keys %+v", path)
	}
	for i, k := range []lottie.Bezier{square, moved} {
		s := path.KS.K[i].S
		if len(s) != 1 || !s[0].C || len(s[0].V) != 4 || s[0].V[2] != k.Vertices[2] {
			t.Errorf("path key %d: %+v", i, s)
		}
	}
}

func TestNumbersAreRoundedAndStable(t *testing.T) {
	for v, want := range map[float64]string{1.0 / 3: "0.3333", -1e-9: "0", 2: "2", 123.45678: "123.4568"} {
		b, err := lottie.Num(v).MarshalJSON()
		if err != nil || string(b) != want {
			t.Errorf("Num(%v) = %s, %v; want %s", v, b, err, want)
		}
	}
	if _, err := lottie.Num(math.NaN()).MarshalJSON(); err == nil {
		t.Error("NaN was written")
	}
	if _, err := (lottie.Prop{Keys: []lottie.Keyframe{{Time: 1, Values: []float64{0}}, {Time: 1, Values: []float64{1}}}}).MarshalJSON(); err == nil {
		t.Error("keyframes at the same time were written")
	}
}

func strokesDoc(t *testing.T, src string) *strokes.Doc {
	t.Helper()
	d, ds := strokes.Parse("test.strokes.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	return d
}

// tweenDoc covers what the strokes writer emits besides Build: an eased tween of a line and a filled shape over a background, a held keyframe and a layer written frame by frame.
const tweenDoc = `version: 1
width: 96
height: 64
fps: 12
end: 9
background: '#10203080'
layers:
  - name: ink
    interpolate: true
    easing: ease-in-out
    blend: add
    opacity: 0.8
    frames:
      - frame: 1
        strokes:
          - {thickness: 6, color: '#ff8000', cap: flat, points: [[8, 48, 0.5], [48, 16], [88, 48, 0.5]]}
          - {material: both, color: '#ffffff', fill: '#2080ff80', cyclic: true, points: [[40, 40], [56, 40], [48, 56]]}
      - frame: 5
        strokes:
          - {thickness: 10, color: '#ffe000', cap: flat, points: [[8, 40, 0.5], [48, 8], [88, 40, 0.5]]}
          - {material: both, color: '#ffffff', fill: '#2080ff80', cyclic: true, points: [[40, 40], [56, 40], [48, 56]]}
      - frame: 8
        strokes:
          - {thickness: 4, points: [[48, 32]]}
  - name: jitter
    modifiers:
      - {type: noise, amplitude: 2, step: 3, seed: 5}
    frames:
      - frame: 1
        strokes:
          - {thickness: 3, color: '#80ff80', points: [[8, 8], [88, 8]]}
`

func checkGolden(t *testing.T, path string, data []byte) {
	t.Helper()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, data, "", " "); err != nil {
		t.Fatal(err)
	}
	got := pretty.Bytes()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden; run with -update after checking it", path)
	}
}

func TestStrokesGolden(t *testing.T) {
	slash, err := strokes.Preset("slash", 1)
	if err != nil {
		t.Fatal(err)
	}
	src, err := slash.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]*strokes.Doc{"strokes-slash": strokesDoc(t, string(src)), "strokes-tween": strokesDoc(t, tweenDoc)} {
		a, _ := d.Lottie(name)
		data, err := a.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		mustValid(t, data)
		checkGolden(t, filepath.Join("testdata", name+".json"), data)
		again, _ := d.Lottie(name)
		if data2, _ := again.Marshal(); !bytes.Equal(data, data2) {
			t.Errorf("%s: two exports differ", name)
		}
	}
}

func TestStrokesPresetsValidate(t *testing.T) {
	for _, name := range strokes.Presets {
		for seed := range int64(3) {
			p, err := strokes.Preset(name, seed)
			if err != nil {
				t.Fatal(err)
			}
			src, err := p.Marshal()
			if err != nil {
				t.Fatal(err)
			}
			d := strokesDoc(t, string(src))
			a, _ := d.Lottie(name)
			data, err := a.Marshal()
			if err != nil {
				t.Fatalf("%s %d: %v", name, seed, err)
			}
			if errs := validate(data); len(errs) > 0 {
				t.Errorf("%s seed %d: %v", name, seed, errs)
			}
			if len(a.Layers) == 0 || a.Out != float64(d.Frames()) || a.FrameRate != float64(d.FPS) || a.Width != d.Width || a.Height != d.Height {
				t.Errorf("%s seed %d: %d layers, op %v fr %v %dx%d", name, seed, len(a.Layers), a.Out, a.FrameRate, a.Width, a.Height)
			}
		}
	}
}
