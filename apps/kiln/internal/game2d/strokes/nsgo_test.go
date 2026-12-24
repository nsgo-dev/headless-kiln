package strokes

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
)

// nsgoStrokes has every kind of stroke the scene maps: a tapering round-capped line, a flat-capped one, a closed one, a filled shape with an outline, a dot, a line whose vertex colours and strength change, and a second layer.
const nsgoStrokes = `version: 1
width: 64
height: 36
background: "#202030"
layers:
  - name: ink
    frames:
      - frame: 1
        strokes:
          - {thickness: 6, color: "#ff5a1f", points: [[4, 6, 0.3], [20, 4, 1], [36, 8, 0.6], [44, 4, 0.2]]}
          - {thickness: 4, color: "#3aa0ff", cap: flat, points: [[6, 30], [26, 22]]}
          - {thickness: 2, color: "#7cff6b", cyclic: true, points: [[48, 6], [60, 12], [50, 18]]}
          - {thickness: 1, color: "#ffffff", fill: "#a040ff", material: both, points: [[30, 18], [42, 16], [44, 30], [32, 32]]}
          - {thickness: 6, color: "#ffe04a", points: [[56, 28]]}
          - thickness: 5
            color: "#ff3060"
            points:
              - [6, 14, 1, 1]
              - {co: [16, 18], color: "#30ff90"}
              - [24, 14, 1, 0.5]
  - name: top
    frames:
      - frame: 1
        strokes:
          - {thickness: 3, color: "#ffffff", points: [[46, 34, 1], [62, 22, 0.4]]}
`

// buildNSGo writes d's frame n as an NSGo Game scene and builds it with NSGo Game.
func buildNSGo(t *testing.T, d *Doc, n int) (*sceneformat.SceneDoc, *sceneformat.BuiltScene, []string) {
	t.Helper()
	data, notes, err := Evaluate(d, n).NSGo("test")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "test.scene.yaml"})
	if err != nil {
		t.Fatalf("parse scene: %v\n%s", err, data)
	}
	built, err := sceneformat.Build(doc, nil)
	if err != nil {
		t.Fatalf("build scene: %v\n%s", err, data)
	}
	return doc, built, notes
}

// TestNSGoScene builds the scene NSGo writes with NSGo Game, checks its layers, objects, points, width curves and gradients, and renders it with NSGo Game's software canvas rasterizer: it matches kiln's own raster of the same frame within antialiasing, and a golden.
func TestNSGoScene(t *testing.T) {
	d := parse(t, nsgoStrokes)
	doc, built, notes := buildNSGo(t, d, 1)
	if len(notes) != 0 {
		t.Errorf("notes %q, want none", notes)
	}
	if doc.VirtualWidth != 64 || doc.VirtualHeight != 36 || doc.BackgroundColor != "#202030ff" || len(built.Layers) != 2 {
		t.Fatalf("scene %vx%v background %q with %d layers", doc.VirtualWidth, doc.VirtualHeight, doc.BackgroundColor, len(built.Layers))
	}
	ink, top := built.Layers[0], built.Layers[1]
	if ink.Name != "ink" || top.Name != "top" || len(ink.Lines) != 5 || len(ink.Polygons) != 2 || len(top.Lines) != 1 || len(top.Polygons) != 0 {
		t.Fatalf("layers %q with %d lines and %d polygons, %q with %d and %d", ink.Name, len(ink.Lines), len(ink.Polygons), top.Name, len(top.Lines), len(top.Polygons))
	}
	var ids []string
	for _, o := range doc.Layers[0].Objects {
		ids = append(ids, o.ID)
	}
	if got, want := strings.Join(ids, " "), "l0-s0-line l0-s1-line l0-s2-line l0-s3-fill l0-s3-line l0-s4-line l0-s5-line"; got != want {
		t.Errorf("ink objects %s, want %s in drawing order", got, want)
	}
	lines := ink.Lines
	taper, flat, ring, outline, grad := lines[0].Line, lines[1].Line, lines[2].Line, lines[3].Line, lines[4].Line
	if len(taper.Points) != 4 || taper.Width != 6 || len(taper.WidthCurve) != 4 || taper.BeginCap != sprite.LineCapRound || taper.EndCap != sprite.LineCapRound || taper.Joint != sprite.LineJointRound || len(taper.Gradient) != 0 {
		t.Errorf("tapering line %+v", taper)
	}
	// The curve's stops sit at each point's fraction of the line's length.
	l1, l2, l3 := math.Hypot(16, 2), math.Hypot(16, 4), math.Hypot(8, 4)
	for i, want := range [][2]float64{{0, 0.3}, {l1 / (l1 + l2 + l3), 1}, {(l1 + l2) / (l1 + l2 + l3), 0.6}, {1, 0.2}} {
		if s := taper.WidthCurve[i]; math.Abs(float64(s.T)-want[0]) > 1e-4 || math.Abs(float64(s.Value)-want[1]) > 1e-6 {
			t.Errorf("width stop %d is %+v, want %v", i, s, want)
		}
	}
	if flat.BeginCap != sprite.LineCapNone || flat.EndCap != sprite.LineCapNone || flat.Width != 4 || len(flat.WidthCurve) != 0 {
		t.Errorf("flat line %+v", flat)
	}
	if !ring.Closed || len(ring.Points) != 3 {
		t.Errorf("cyclic line %+v", ring)
	}
	if outline.Width != 1 || len(ink.Polygons[0].Polygon.Points) != 4 {
		t.Errorf("filled outline %+v, fill %+v", outline, ink.Polygons[0].Polygon)
	}
	if dot := ink.Polygons[1].Polygon; len(dot.Points) != nsgoDotSides {
		t.Errorf("dot %+v", dot)
	}
	if len(grad.Gradient) != 3 || grad.Gradient[0].Color == grad.Gradient[1].Color || grad.Gradient[2].Color&0xff != 0x80 {
		t.Errorf("gradient %+v", grad.Gradient)
	}

	got, _ := rendercore.Frame2D(built, rendercore.Options2D{W: 64, H: 36, SS: 4})
	want := Evaluate(d, 1).Render(1)
	diff, bad := gametest.DiffImageTolerant(got, want, 32)
	t.Logf("%d of %d pixels differ from kiln's raster by more than 32", bad, 64*36)
	if r := float64(bad) / (64 * 36); r > 0.02 {
		path := filepath.Join(t.TempDir(), "diff.png")
		_ = gametest.WritePNG(path, diff)
		t.Errorf("%d pixels (%.1f%%) differ from kiln's raster by more than 32; diff %s", bad, 100*r, path)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "nsgo-strokes.png"), got, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

// TestNSGoSceneNotes checks what the scene cannot carry is named, a blend mode and a layer's opacity applied stroke by stroke, and that the opacity is the layer's.
func TestNSGoSceneNotes(t *testing.T) {
	d := parse(t, `version: 1
width: 32
height: 32
layers:
  - name: glow
    blend: add
    opacity: 0.5
    frames:
      - frame: 1
        strokes:
          - {points: [[2, 2], [30, 30]]}
          - {points: [[2, 30], [30, 2]]}
`)
	doc, _, notes := buildNSGo(t, d, 1)
	if len(notes) != 2 || !strings.Contains(notes[0], "add blend") || !strings.Contains(notes[1], "opacity 0.5") {
		t.Errorf("notes %q", notes)
	}
	if op := doc.Layers[0].Opacity; op == nil || *op != 0.5 {
		t.Errorf("layer opacity %v, want 0.5", op)
	}
	if c := doc.Layers[0].Objects[0].Components["line2d"].(map[string]any)["color"]; c != "#ffffffff" {
		t.Errorf("line colour %v, want the stroke's own alpha", c)
	}
}

// TestNSGoSceneLongStroke checks a stroke of 1500 points keeps a width stop per point and still draws.
func TestNSGoSceneLongStroke(t *testing.T) {
	var b strings.Builder
	for i := range 1500 {
		x := 2 + 60*float64(i)/1499
		fmt.Fprintf(&b, "[%g, %g, %g], ", x, 16+8*math.Sin(x/6), 0.5+0.5*math.Sin(x/3))
	}
	d := parse(t, "version: 1\nwidth: 64\nheight: 32\nlayers:\n  - frames:\n      - frame: 1\n        strokes:\n          - {thickness: 4, points: ["+strings.TrimSuffix(b.String(), ", ")+"]}\n")
	_, built, _ := buildNSGo(t, d, 1)
	l := built.Layers[0].Lines[0].Line
	if len(l.Points) != 1500 || len(l.WidthCurve) != 1500 || l.WidthCurve[0].T != 0 || l.WidthCurve[1499].T != 1 {
		t.Fatalf("line of %d points with %d width stops", len(l.Points), len(l.WidthCurve))
	}
	if len(l.Vertices()) == 0 {
		t.Error("the long line draws nothing")
	}
}

func TestNSGoColor(t *testing.T) {
	if got := nsgoColor(RGBA{}, 0); got != "#00000000" {
		t.Errorf("transparent black written as %s", got)
	}
	if got := nsgoColor(RGBA{1, 0.5, 0, 1}, 0.25); got != "#ff800040" {
		t.Errorf("colour %s", got)
	}
}
