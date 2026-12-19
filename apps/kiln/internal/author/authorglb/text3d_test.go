package authorglb

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"golang.org/x/image/font/sfnt"
)

func text3dTestBuild(t *testing.T, mut func(*Text3DOptions)) (map[string]render3d.Mesh, Text3DReport) {
	t.Helper()
	o := DefaultText3DOptions()
	o.Resolution = 4
	o.FontName = "regular"
	mut(&o)
	b, rep, err := BuildText3D(o)
	if err != nil {
		t.Fatalf("BuildText3D: %v", err)
	}
	parts := map[string]render3d.Mesh{}
	for _, p := range b.Drawables[0].Parts {
		parts[p.Material.Name] = p.Mesh
	}
	return parts, rep
}

func text3dTriArea(m render3d.Mesh, i int) (float64, float64) {
	p := func(k int) [3]float64 {
		v := m.Positions[m.Indices[3*i+k]]
		return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	a, b, c := p(0), p(1), p(2)
	// Signed area in the XY plane, and the cap's Z.
	return ((b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])) / 2, a[2]
}

// text3dGlyphAreas flattens a glyph of Go Regular the way text3d does and returns the areas of its outer and inner loops in square metres at size 1.
func text3dGlyphAreas(t *testing.T, r rune, res int) (outer, inner float64, holes int) {
	t.Helper()
	ttf, _ := cadcore.TextFont("")
	f, err := sfnt.Parse(ttf)
	if err != nil {
		t.Fatal(err)
	}
	o := DefaultText3DOptions()
	o.Text, o.Resolution = string(r), res
	shapes, _, err := text3dLayout(f, o)
	if err != nil {
		t.Fatal(err)
	}
	s := 1 / float64(f.UnitsPerEm())
	for _, sh := range shapes {
		outer += text3dArea(sh.loops[0].Pts) * s * s
		for _, h := range sh.loops[1:] {
			inner += -text3dArea(h.Pts) * s * s
			holes++
		}
	}
	return outer, inner, holes
}

func TestText3DCapAreaMatchesHoles(t *testing.T) {
	for _, tc := range []struct {
		r     rune
		holes int
	}{{'O', 1}, {'8', 2}, {'B', 2}, {'l', 0}} {
		outer, inner, holes := text3dGlyphAreas(t, tc.r, 4)
		if holes != tc.holes {
			t.Fatalf("%q: %d holes, want %d", tc.r, holes, tc.holes)
		}
		parts, rep := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = string(tc.r) })
		if rep.Glyphs != 1 {
			t.Fatalf("%q: %d glyphs", tc.r, rep.Glyphs)
		}
		face := parts[Text3DFaceMaterial]
		front := 0.0
		for i := range len(face.Indices) / 3 {
			if a, z := text3dTriArea(face, i); z > 0 {
				if a <= 0 {
					t.Fatalf("%q: front cap triangle %d faces away (area %g)", tc.r, i, a)
				}
				front += a
			}
		}
		want := outer - inner
		if math.Abs(front-want) > 1e-4*want {
			t.Fatalf("%q: front cap area %g, want outer %g - inner %g = %g", tc.r, front, outer, inner, want)
		}
	}
}

// text3dCheckClosed welds the positions of all parts and fails unless every directed edge is used once each way, as on a closed, consistently wound manifold.
func text3dCheckClosed(t *testing.T, parts map[string]render3d.Mesh) {
	t.Helper()
	type key [3]int64
	ids := map[key]int{}
	weld := func(m render3d.Mesh, i uint32) int {
		p := m.Positions[i]
		k := key{int64(math.Round(float64(p.X) * 1e5)), int64(math.Round(float64(p.Y) * 1e5)), int64(math.Round(float64(p.Z) * 1e5))}
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		return id
	}
	edges := map[[2]int]int{}
	for _, name := range []string{Text3DFaceMaterial, Text3DSideMaterial} {
		m := parts[name]
		for i := 0; i < len(m.Indices); i += 3 {
			v := [3]int{weld(m, m.Indices[i]), weld(m, m.Indices[i+1]), weld(m, m.Indices[i+2])}
			if v[0] == v[1] || v[1] == v[2] || v[2] == v[0] {
				continue
			}
			for k := range 3 {
				edges[[2]int{v[k], v[(k+1)%3]}]++
			}
		}
	}
	if len(edges) == 0 {
		t.Fatal("no edges")
	}
	for e, n := range edges {
		if n != 1 || edges[[2]int{e[1], e[0]}] != 1 {
			t.Fatalf("edge %v used %d times, reverse %d: not a closed manifold", e, n, edges[[2]int{e[1], e[0]}])
		}
	}
}

func TestText3DClosedManifold(t *testing.T) {
	for _, mut := range []func(*Text3DOptions){
		func(o *Text3DOptions) { o.Text = "O8Bg" },
		func(o *Text3DOptions) { o.Text, o.BevelDepth, o.BevelResolution = "O8", 0.01, 2 },
		func(o *Text3DOptions) { o.Text, o.BevelDepth, o.BevelResolution = "H", 0.02, 0 },
	} {
		parts, _ := text3dTestBuild(t, mut)
		text3dCheckClosed(t, parts)
	}
}

func text3dSize(b scenecore4.Box) [3]float64 {
	return [3]float64{b.Max[0] - b.Min[0], b.Max[1] - b.Min[1], b.Max[2] - b.Min[2]}
}

func TestText3DBevelGrowsBounds(t *testing.T) {
	const bevel = 0.03
	_, plain := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = "H" })
	_, bev := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.BevelDepth = "H", bevel })
	p, b := text3dSize(plain.Bounds), text3dSize(bev.Bounds)
	for k := range 3 {
		if d := b[k] - p[k]; math.Abs(d-2*bevel) > 1e-5 {
			t.Fatalf("axis %d grows by %g, want %g (plain %v, bevelled %v)", k, d, 2*bevel, p, b)
		}
	}
	if math.Abs(p[2]-0.2) > 1e-6 {
		t.Fatalf("extrude 0.1 gives depth %g, want 0.2", p[2])
	}
}

func TestText3DAlignment(t *testing.T) {
	_, c := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.Align, o.VAlign = "OHO", "center", "center" })
	if mid := (c.Bounds.Min[0] + c.Bounds.Max[0]) / 2; math.Abs(mid) > 0.01 {
		t.Fatalf("center alignment leaves the bounds centred on x = %g: %+v", mid, c.Bounds)
	}
	_, l := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = "OHO" })
	_, r := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.Align = "OHO", "right" })
	if l.Bounds.Min[0] < 0 || l.Bounds.Min[0] > 0.1 || r.Bounds.Max[0] > 0 || r.Bounds.Max[0] < -0.1 {
		t.Fatalf("left %+v or right %+v alignment off the origin", l.Bounds, r.Bounds)
	}
	if l.Bounds.Min[1] < -0.05 || l.Bounds.Min[1] > 0.05 {
		t.Fatalf("baseline alignment puts the bottom of OHO at y = %g", l.Bounds.Min[1])
	}
	_, top := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.VAlign = "OHO", "top" })
	if top.Bounds.Max[1] > 0 {
		t.Fatalf("top alignment leaves the text above y = 0: %+v", top.Bounds)
	}
}

func TestText3DLineSpacing(t *testing.T) {
	height := func(spacing float64) float64 {
		_, rep := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.LineSpacing = "H\nH\nH", spacing })
		if rep.Lines != 3 || rep.Glyphs != 3 {
			t.Fatalf("%d lines, %d glyphs", rep.Lines, rep.Glyphs)
		}
		return text3dSize(rep.Bounds)[1]
	}
	_, one := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = "H" })
	h1, h2 := height(1), height(2)
	capH := text3dSize(one.Bounds)[1]
	// Two line gaps of the font's line height, doubled by -line-spacing 2.
	gap1, gap2 := (h1-capH)/2, (h2-capH)/2
	if gap1 < 1 || gap1 > 1.5 || math.Abs(gap2-2*gap1) > 1e-4 {
		t.Fatalf("line gaps %g at spacing 1 and %g at spacing 2", gap1, gap2)
	}
	_, ws := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.WordSpacing = "H H", 3 })
	_, w1 := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = "H H" })
	_, cs := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.CharSpacing = "H H", 2 })
	if a, b, c := text3dSize(w1.Bounds)[0], text3dSize(ws.Bounds)[0], text3dSize(cs.Bounds)[0]; !(b > a && c > a) {
		t.Fatalf("word spacing width %g or char spacing width %g not above %g", b, c, a)
	}
}

func TestText3DJustify(t *testing.T) {
	ttf, _ := cadcore.TextFont("")
	f, err := sfnt.Parse(ttf)
	if err != nil {
		t.Fatal(err)
	}
	right := func(align string) (first, second float64) {
		o := DefaultText3DOptions()
		o.Text, o.Align = "I I\nWWWWWW\nI I", align
		shapes, _, err := text3dLayout(f, o)
		if err != nil {
			t.Fatal(err)
		}
		em := float64(f.UnitsPerEm())
		first, second = math.Inf(-1), math.Inf(-1)
		for _, s := range shapes {
			for _, p := range s.loops[0].Pts {
				if p.Y > -0.2*em {
					first = max(first, p.X/em)
				} else if p.Y > -1.5*em {
					second = max(second, p.X/em)
				}
			}
		}
		return first, second
	}
	lf, ls := right("left")
	jf, js := right("justify")
	if lf > ls/2 || math.Abs(jf-js) > 0.15 || js != ls {
		t.Fatalf("first line ends at %g (left) and %g (justify); widest line at %g and %g", lf, jf, ls, js)
	}
}

func TestText3DMissingGlyphs(t *testing.T) {
	_, rep := text3dTestBuild(t, func(o *Text3DOptions) { o.Text = "A漢B漢字" })
	if !slices.Equal(rep.MissingGlyphs, []string{"漢", "字"}) || rep.Glyphs != 2 {
		t.Fatalf("missing %q, glyphs %d", rep.MissingGlyphs, rep.Glyphs)
	}
	o := DefaultText3DOptions()
	o.Text = "漢"
	if _, _, err := BuildText3D(o); err == nil {
		t.Fatal("text with only missing glyphs builds")
	}
}

func TestText3DFillAndMaterials(t *testing.T) {
	parts, rep := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.Fill = "O", "front" })
	if !slices.Equal(rep.Materials, []string{Text3DFaceMaterial, Text3DSideMaterial}) || rep.FaceTriangles == 0 || rep.SideTriangles == 0 {
		t.Fatalf("report %+v", rep)
	}
	for i := range len(parts[Text3DFaceMaterial].Indices) / 3 {
		if _, z := text3dTriArea(parts[Text3DFaceMaterial], i); z < 0 {
			t.Fatal("-fill front builds a back cap")
		}
	}
	_, none := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.Fill = "O", "none" })
	if none.FaceTriangles != 0 || !slices.Equal(none.Materials, []string{Text3DSideMaterial}) {
		t.Fatalf("-fill none report %+v", none)
	}
	_, flat := text3dTestBuild(t, func(o *Text3DOptions) { o.Text, o.Extrude = "O", 0 })
	if flat.SideTriangles != 0 || flat.Bounds.Min[2] != 0 || flat.Bounds.Max[2] != 0 {
		t.Fatalf("flat text report %+v", flat)
	}
}

func TestText3DDeterministic(t *testing.T) {
	build := func() []byte {
		o := DefaultText3DOptions()
		o.Text, o.BevelDepth, o.Resolution = "Kiln 8\nOg", 0.02, 3
		b, _, err := BuildText3D(o)
		if err != nil {
			t.Fatal(err)
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		return glb
	}
	if a, b := build(), build(); !bytes.Equal(a, b) {
		t.Fatal("two builds differ")
	}
}

func TestUnescapeText3D(t *testing.T) {
	if got := UnescapeText3D(`a\nb\\nc\x`); got != "a\nb\\nc\\x" {
		t.Fatalf("got %q", got)
	}
}
