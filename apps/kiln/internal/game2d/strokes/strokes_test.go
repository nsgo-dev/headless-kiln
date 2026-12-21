package strokes

import (
	"bytes"
	"encoding/xml"
	"image"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

func parse(t *testing.T, src string) *Doc {
	t.Helper()
	d, ds := Parse("test.strokes.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	return d
}

// alphaSum is the summed coverage (alpha / 255) of column x, or of row y when col is false.
func alphaSum(img *image.RGBA, at int, col bool) float64 {
	s := 0.0
	n := img.Rect.Dy()
	if !col {
		n = img.Rect.Dx()
	}
	for k := range n {
		x, y := at, k
		if !col {
			x, y = k, at
		}
		s += float64(img.RGBAAt(x, y).A) / 255
	}
	return s
}

func TestStrokeWidthFollowsPressure(t *testing.T) {
	d := parse(t, `version: 1
width: 128
height: 64
layers:
  - frames:
      - frame: 1
        strokes:
          - {thickness: 20, points: [[10, 32, 0.2], [118, 32, 1]]}
`)
	img := Evaluate(d, 1).Render(1)
	for _, x := range []int{30, 64, 100} {
		p := 0.2 + 0.8*(float64(x)+0.5-10)/108
		want := 20 * p
		if got := alphaSum(img, x, true); math.Abs(got-want) > 0.6 {
			t.Errorf("column %d coverage %.2f, want width %.2f", x, got, want)
		}
	}
}

func TestCaps(t *testing.T) {
	src := `version: 1
width: 64
height: 32
layers:
  - frames:
      - frame: 1
        strokes:
          - {thickness: 16, cap: CAP, points: [[16, 16], [48, 16]]}
`
	round := Evaluate(parse(t, strings.Replace(src, "CAP", "round", 1)), 1).Render(1)
	flat := Evaluate(parse(t, strings.Replace(src, "CAP", "flat", 1)), 1).Render(1)
	if a := round.RGBAAt(53, 16).A; a != 255 {
		t.Errorf("round cap alpha 5 px past the end = %d, want 255", a)
	}
	if a := flat.RGBAAt(53, 16).A; a != 0 {
		t.Errorf("flat cap alpha 5 px past the end = %d, want 0", a)
	}
	// Each round cap adds a half disc of radius 8 to the 32x16 body.
	area := func(img *image.RGBA) float64 {
		s := 0.0
		for y := range 32 {
			s += alphaSum(img, y, false)
		}
		return s
	}
	if got, want := area(flat), 32.0*16; math.Abs(got-want) > 2 {
		t.Errorf("flat stroke area %.1f, want %.1f", got, want)
	}
	if got, want := area(round), 32.0*16+math.Pi*64; math.Abs(got-want) > 2 {
		t.Errorf("round stroke area %.1f, want %.1f", got, want)
	}
}

func TestClosedStrokeFill(t *testing.T) {
	d := parse(t, `version: 1
width: 40
height: 40
layers:
  - frames:
      - frame: 1
        strokes:
          - {material: fill, fill: '#ff0000', cyclic: true, points: [[10, 10], [30.5, 10], [30.5, 30.5], [10, 30.5]]}
`)
	img := Evaluate(d, 1).Render(1)
	if c := img.RGBAAt(20, 20); c.R != 255 || c.A != 255 || c.G != 0 {
		t.Errorf("inside = %v, want opaque red", c)
	}
	if a := img.RGBAAt(5, 5).A; a != 0 {
		t.Errorf("outside alpha %d", a)
	}
	if a := img.RGBAAt(30, 20).A; a < 120 || a > 135 {
		t.Errorf("half-covered edge pixel alpha %d, want about 128", a)
	}
	sum := 0.0
	for y := range 40 {
		sum += alphaSum(img, y, false)
	}
	if math.Abs(sum-20.5*20.5) > 1 {
		t.Errorf("filled area %.2f, want %.2f", sum, 20.5*20.5)
	}
}

func TestBuildRevealsFraction(t *testing.T) {
	src := `version: 1
width: 128
height: 32
end: 6
layers:
  - modifiers: [{type: build, length: 4, mode: MODE, transition: TRANS}]
    frames:
      - frame: 1
        strokes:
          - {thickness: 2, cap: flat, points: [[10, 8], [110, 8]]}
          - {thickness: 2, cap: flat, points: [[10, 24], [110, 24]]}
`
	lit := func(img *image.RGBA, y int) float64 { return alphaSum(img, y, false) / 2 }
	for _, tc := range []struct {
		mode, trans string
		want        func(p float64) (a, b float64)
	}{
		{"concurrent", "grow", func(p float64) (float64, float64) { return 100 * p, 100 * p }},
		{"sequential", "grow", func(p float64) (float64, float64) {
			return math.Min(100, 200*p), math.Max(0, 200*p-100)
		}},
		{"concurrent", "shrink", func(p float64) (float64, float64) { return 100 * (1 - p), 100 * (1 - p) }},
	} {
		d := parse(t, strings.NewReplacer("MODE", tc.mode, "TRANS", tc.trans).Replace(src))
		for f := 1; f <= 6; f++ {
			p := math.Min(1, float64(f-1)/4)
			img := Evaluate(d, f).Render(1)
			wa, wb := tc.want(p)
			// Rows 7-8 and 23-24 hold the two strokes.
			if a, b := lit(img, 7)+lit(img, 8), lit(img, 23)+lit(img, 24); math.Abs(a-wa) > 0.6 || math.Abs(b-wb) > 0.6 {
				t.Errorf("%s %s frame %d: lengths %.2f, %.2f, want %.2f, %.2f", tc.mode, tc.trans, f, a, b, wa, wb)
			}
		}
	}
}

func noiseDoc(t *testing.T, amp string, seed int) *Doc {
	return parse(t, strings.NewReplacer("AMP", amp, "SEED", string(rune('0'+seed))).Replace(`version: 1
width: 128
height: 64
end: 8
layers:
  - modifiers: [{type: noise, amplitude: AMP, seed: SEED, scale: 10, pressure: 0.5}]
    frames:
      - frame: 1
        strokes:
          - {points: [[10, 32], [30, 32], [50, 32], [70, 32], [90, 32], [110, 32]]}
`))
}

func TestNoise(t *testing.T) {
	pts := func(d *Doc, f int) []vpoint { return Evaluate(d, f).layers[0].strokes[0].pts }
	a, b := pts(noiseDoc(t, "4", 1), 1), pts(noiseDoc(t, "4", 1), 1)
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			t.Fatalf("same seed differs at point %d: %v vs %v", i, a[i], b[i])
		}
	}
	moved := false
	for i, p := range a {
		if p.x != float64(10+20*i) {
			t.Errorf("noise moved point %d along the stroke to x %v", i, p.x)
		}
		if math.Abs(p.y-32) > 4 {
			t.Errorf("point %d displaced %v, more than the amplitude", i, p.y-32)
		}
		moved = moved || p.y != 32
	}
	if !moved {
		t.Error("amplitude 4 moved no point")
	}
	if c := pts(noiseDoc(t, "4", 2), 1); reflect.DeepEqual(c[2:4], a[2:4]) {
		t.Error("another seed gave the same noise")
	}
	// The pattern holds for step (4) frames, then changes.
	if c := pts(noiseDoc(t, "4", 1), 4); !reflect.DeepEqual(c[2], a[2]) {
		t.Error("noise changed within its step")
	}
	if c := pts(noiseDoc(t, "4", 1), 5); reflect.DeepEqual(c[2:4], a[2:4]) {
		t.Error("noise held past its step")
	}
	for i, p := range pts(noiseDoc(t, "0", 1), 1) {
		if p.y != 32 || p.x != float64(10+20*i) {
			t.Errorf("amplitude 0 moved point %d to %v,%v", i, p.x, p.y)
		}
	}
}

func TestHoldAndInterpolate(t *testing.T) {
	src := `version: 1
width: 64
height: 64
layers:
  - interpolate: INTERP
    frames:
      - frame: 1
        strokes:
          - {points: [[10, 10], [10, 20]]}
          - {points: [[40, 10], [40, 20]]}
      - frame: 5
        strokes:
          - {points: [[50, 10], [50, 20]]}
          - {points: [[0, 0], [0, 10], [0, 20]]}
`
	for _, tc := range []struct {
		interp      string
		frame       int
		first, next float64
	}{
		{"false", 1, 10, 40}, {"false", 3, 10, 40}, {"false", 4, 10, 40}, {"false", 5, 50, 0}, {"false", 9, 50, 0},
		{"true", 1, 10, 40}, {"true", 3, 30, 40}, {"true", 4, 40, 40}, {"true", 5, 50, 0},
	} {
		ss := Evaluate(parse(t, strings.Replace(src, "INTERP", tc.interp, 1)), tc.frame).layers[0].strokes
		if ss[0].pts[0].x != tc.first || ss[1].pts[0].x != tc.next {
			t.Errorf("interpolate %s frame %d: x %v and %v, want %v and %v (unmatched point counts hold)", tc.interp, tc.frame, ss[0].pts[0].x, ss[1].pts[0].x, tc.first, tc.next)
		}
	}
	// No keyframe yet shows nothing.
	d := parse(t, strings.Replace(strings.Replace(src, "frame: 1", "frame: 2", 1), "INTERP", "false", 1))
	if n := Evaluate(d, 1).Strokes(); n != 0 {
		t.Errorf("before the first keyframe %d strokes drawn", n)
	}
}

func TestTimeOffset(t *testing.T) {
	src := `version: 1
width: 64
height: 64
end: 8
layers:
  - modifiers: [{type: time, mode: MODE, offset: OFF, rangeFrom: 1, rangeTo: 4}]
    frames:
      - {frame: 1, strokes: [{points: [[1, 1]]}]}
      - {frame: 2, strokes: [{points: [[2, 2]]}]}
      - {frame: 3, strokes: [{points: [[3, 3]]}]}
      - {frame: 4, strokes: [{points: [[4, 4]]}]}
`
	for _, tc := range []struct {
		mode, off string
		want      []float64
	}{
		{"loop", "0", []float64{1, 2, 3, 4, 1, 2, 3, 4}},
		{"loop", "1", []float64{2, 3, 4, 1, 2, 3, 4, 1}},
		{"pingpong", "0", []float64{1, 2, 3, 4, 3, 2, 1, 2}},
		{"reverse", "0", []float64{4, 3, 2, 1, 4, 3, 2, 1}},
		{"fixed", "3", []float64{3, 3, 3, 3, 3, 3, 3, 3}},
	} {
		d := parse(t, strings.NewReplacer("MODE", tc.mode, "OFF", tc.off).Replace(src))
		for f := 1; f <= 8; f++ {
			if got := Evaluate(d, f).layers[0].strokes[0].pts[0].x; got != tc.want[f-1] {
				t.Errorf("%s offset %s frame %d shows key %v, want %v", tc.mode, tc.off, f, got, tc.want[f-1])
			}
		}
	}
}

func TestModifiersGeometry(t *testing.T) {
	d := parse(t, `version: 1
width: 64
height: 64
layers:
  - modifiers:
      - {type: subdivide, level: 2}
      - {type: simplify, distance: 0.01}
      - {type: offset, location: [5, 0], rotation: 90, pivot: [0, 0]}
      - {type: thickness, factor: 2}
      - {type: tint, color: '#000000', factor: 1}
    frames:
      - frame: 1
        strokes:
          - {thickness: 4, points: [[10, 0], [20, 0]]}
`)
	s := Evaluate(d, 1).layers[0].strokes[0]
	// Subdivision of a straight line adds collinear points that simplify removes again.
	if len(s.pts) != 2 {
		t.Fatalf("%d points after subdivide and simplify, want 2", len(s.pts))
	}
	if math.Abs(s.pts[1].x-5) > 1e-9 || math.Abs(s.pts[1].y-20) > 1e-9 {
		t.Errorf("rotated and moved end at %v,%v, want 5,20", s.pts[1].x, s.pts[1].y)
	}
	if s.thickness != 8 || s.color != (RGBA{0, 0, 0, 1}) {
		t.Errorf("thickness %v colour %v", s.thickness, s.color)
	}
}

func TestSVGParsesBack(t *testing.T) {
	for _, name := range Presets {
		d, err := Preset(name, 1)
		if err != nil {
			t.Fatal(err)
		}
		svg := Evaluate(d, 2).SVG(1)
		dec := xml.NewDecoder(bytes.NewReader(svg))
		counts := map[string]int{}
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: SVG does not parse: %v", name, err)
			}
			if se, ok := tok.(xml.StartElement); ok {
				counts[se.Name.Local]++
			}
		}
		if counts["svg"] != 1 || counts["g"] < len(d.Layers) || counts["path"]+counts["circle"] == 0 {
			t.Errorf("%s: SVG elements %v", name, counts)
		}
	}
}

func TestPresetsRoundTripAndDeterminism(t *testing.T) {
	for _, name := range Presets {
		d, err := Preset(name, 7)
		if err != nil {
			t.Fatal(err)
		}
		y, err := d.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		back, ds := Parse(name, y)
		if len(ds) > 0 {
			t.Fatalf("%s: emitted YAML does not parse: %v\n%s", name, ds, y)
		}
		y2, _ := back.Marshal()
		if !bytes.Equal(y, y2) {
			t.Errorf("%s: YAML changes on a round trip", name)
		}
		_, a := Bake(back, 0.25)
		_, b := Bake(back, 0.25)
		drawn := false
		for i := range a {
			if !bytes.Equal(a[i].Pix, b[i].Pix) {
				t.Fatalf("%s: frame %d differs between runs", name, i+1)
			}
			for k := 3; k < len(a[i].Pix); k += 4 {
				drawn = drawn || a[i].Pix[k] > 0
			}
		}
		if !drawn {
			t.Errorf("%s draws nothing", name)
		}
		if _, err := OnionSheet(a, back.Start, 2, back.Loop); err != nil {
			t.Errorf("%s onion sheet: %v", name, err)
		}
	}
}

func TestBlendModes(t *testing.T) {
	src := `version: 1
width: 8
height: 8
background: '#808080'
layers:
  - blend: BLEND
    frames:
      - frame: 1
        strokes:
          - {material: fill, fill: '#808080', points: [[0, 0], [8, 0], [8, 8], [0, 8]]}
`
	for _, tc := range []struct {
		blend string
		want  uint8
	}{{"regular", 128}, {"add", 255}, {"subtract", 0}, {"multiply", 64}} {
		img := Evaluate(parse(t, strings.Replace(src, "BLEND", tc.blend, 1)), 1).Render(1)
		if c := img.RGBAAt(4, 4); math.Abs(float64(c.R)-float64(tc.want)) > 1 || c.A != 255 {
			t.Errorf("%s: %v, want R %d", tc.blend, c, tc.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	_, ds := Parse("x.strokes.yaml", []byte("version: 1\nwidth: 8\nheight: 8\nlayers:\n  - frames:\n      - frame: 1\n        strokse: []\n"))
	if len(ds) == 0 || ds[0].Line != 7 {
		t.Errorf("unknown key diagnostics %v, want one on line 7", ds)
	}
	_, ds = Parse("x.strokes.yaml", []byte("version: 1\nwidth: 8\nheight: 8\nlayers:\n  - modifiers: [{type: wobble}]\n    frames: [{frame: 1}]\n"))
	if len(ds) != 1 || ds[0].Field != "layers[0].modifiers[0].type" {
		t.Errorf("unknown modifier diagnostics %v", ds)
	}
	_, ds = Parse("x.strokes.yaml", []byte("version: 1\nwidth: 8\nheight: 8\nlayers:\n  - frames: [{frame: 1, strokes: [{points: [[1, 2, 3, 4, 5]]}]}]\n"))
	if len(ds) == 0 {
		t.Error("a five-number point parsed")
	}
}

func TestFormatSpec(t *testing.T) {
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	spec := formspec.Spec(f)
	for _, want := range []string{"strokes", "pressure", "interpolate", "rangeFrom"} {
		if !strings.Contains(spec, want) {
			t.Errorf("spec lacks %q:\n%s", want, spec)
		}
	}
	if _, ds := Parse("example", []byte(f.Example)); len(ds) > 0 {
		t.Errorf("the spec's example does not parse: %v", ds)
	}
}
