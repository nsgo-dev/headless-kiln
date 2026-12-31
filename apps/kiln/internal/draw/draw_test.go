package draw

import (
	"encoding/xml"
	"flag"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
)

var update = flag.Bool("update", false, "rewrite the golden SVG")

// plate is an 80 x 8 x 50 mm plate with four through bores of diameter 10 at (+-30, +-17.5).
func plate(t *testing.T, segs int) *cadcore.PolyMesh {
	t.Helper()
	p, err := cadcore.Box(80, 8, 50)
	if err != nil {
		t.Fatal(err)
	}
	var holes []*cadcore.PolyMesh
	for _, x := range []float64{-30, 30} {
		for _, z := range []float64{-17.5, 17.5} {
			c, err := cadcore.Cylinder(5, 20, segs)
			if err != nil {
				t.Fatal(err)
			}
			c.Translate(cadcore.Vec3{X: x, Z: z})
			holes = append(holes, c)
		}
	}
	m, err := cadcore.BooleanBatch(p, holes, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func drawMesh(t *testing.T, name string, pm *cadcore.PolyMesh, iso bool) Result {
	t.Helper()
	m := features.Weld(pm.Triangles())
	part := features.AnalyzeMesh(name, "mm", m)
	return Drawing(m, []features.Part{part}, Options{Name: name, Units: "mm", Iso: iso})
}

// lineCounts counts the <line> elements under each class of group.
func lineCounts(t *testing.T, svg []byte) map[string]int {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(string(svg)))
	var stack []string
	counts := map[string]int{}
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			class := ""
			for _, a := range e.Attr {
				if a.Name.Local == "class" {
					class = a.Value
				}
			}
			if class == "" && len(stack) > 0 {
				class = stack[len(stack)-1]
			}
			if e.Name.Local == "line" {
				counts[class]++
			}
			stack = append(stack, class)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	return counts
}

func TestPlateDrawing(t *testing.T) {
	res := drawMesh(t, "plate", plate(t, 32), true)
	if res.Scale != "2:1" {
		t.Errorf("scale %q, want 2:1", res.Scale)
	}
	for _, want := range []string{"80", "8", "50", "4X Ø10 THRU", "10", "60", "7.5", "35"} {
		if !slices.Contains(res.Dimensions, want) {
			t.Errorf("dimensions %q lack %q", res.Dimensions, want)
		}
	}
	// Each pair of bores in line projects to one pair of hidden silhouette lines in the front and right views; the top view sees them end-on.
	hidden := map[string]int{}
	for _, v := range res.Views {
		hidden[v.Name] = v.Hidden
	}
	if hidden["front"] != 4 || hidden["right"] != 4 || hidden["top"] != 0 || hidden["iso"] != 0 {
		t.Errorf("hidden lines per view %v, want front 4, right 4, top 0, iso 0", hidden)
	}
	if c := lineCounts(t, res.SVG); c["hidden"] != 8 {
		t.Errorf("the SVG has %d dashed lines, want 8", c["hidden"])
	}
	for _, s := range []string{">plate<", ">mm<", ">2:1<", ">THIRD ANGLE<"} {
		if !strings.Contains(string(res.SVG), s) {
			t.Errorf("the title block lacks %s", s)
		}
	}
	again := drawMesh(t, "plate", plate(t, 32), true)
	if string(again.SVG) != string(res.SVG) {
		t.Error("two drawings of one mesh differ")
	}
}

// bracket is an L of 40 x 30 x 60 mm and 10 mm thick, with a counterbored and a countersunk hole through its foot.
func bracket(t *testing.T) *cadcore.PolyMesh {
	t.Helper()
	must := func(m *cadcore.PolyMesh, err error) *cadcore.PolyMesh {
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	at := func(m *cadcore.PolyMesh, x, y, z float64) *cadcore.PolyMesh {
		m.Translate(cadcore.Vec3{X: x, Y: y, Z: z})
		return m
	}
	// The box spans y from -15 to 15; the cut leaves the base 10 thick and the wall 10.
	base := must(cadcore.BooleanBatch(must(cadcore.Box(40, 30, 60)), []*cadcore.PolyMesh{at(must(cadcore.Box(40, 30, 80)), 10, 10, 0)}, cadcore.BoolSubtract))
	return must(cadcore.BooleanBatch(base, []*cadcore.PolyMesh{
		at(must(cadcore.Cylinder(3, 40, 32)), 5, 0, -15),
		at(must(cadcore.Cylinder(5.5, 12, 32)), 5, -5, -15),
		at(must(cadcore.Cylinder(3, 40, 32)), 5, 0, 15),
		at(must(cadcore.Cone(3-0.5, 6+0.5, 4, 32)), 5, -6.5, 15),
	}, cadcore.BoolSubtract))
}

func TestBracketDrawing(t *testing.T) {
	res := drawMesh(t, "bracket", bracket(t), false)
	for _, want := range []string{"Ø6 THRU, CBORE Ø11 DEEP 6", "Ø6 THRU, CSK Ø12 X 90°", "30", "10", "25", "15"} {
		if !slices.Contains(res.Dimensions, want) {
			t.Errorf("dimensions %q lack %q", res.Dimensions, want)
		}
	}
	img, err := Image(res.SVG)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1800 || b.Dy() != 1350 {
		t.Fatalf("the picture is %v, want 1800 x 1350", b)
	}
	// The border is drawn and the sheet is white beside it.
	if c := img.RGBAAt(900, 30); c.R > 100 {
		t.Errorf("the border is %v, want near black", c)
	}
	if c := img.RGBAAt(900, 15); c.R != 255 || c.A != 255 {
		t.Errorf("the margin is %v, want white", c)
	}
}

func TestBoltCircleAndPitches(t *testing.T) {
	ring := func(c int) (out [][2]float64) {
		for i := range c {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(c))
			out = append(out, [2]float64{5 + 20*cos, 3 + 20*sin})
		}
		return out
	}
	if r, mid, ok := boltCircle(ring(6), ring(6)); !ok || math.Abs(r-20) > 1e-9 || math.Abs(mid[0]-5) > 1e-9 {
		t.Errorf("six holes on a circle: %v %v %v", r, mid, ok)
	}
	if _, _, ok := boltCircle(ring(4), ring(4)); ok {
		t.Error("four holes on a square are dimensioned by their pitches")
	}
	if _, _, ok := boltCircle(ring(4), append(ring(4), [2]float64{5, 3})); !ok {
		t.Error("four holes about a fifth are on a bolt circle")
	}
	if step, ok := pitch([]float64{1, 4, 7, 10}); !ok || step != 3 {
		t.Errorf("pitch = %v %v, want 3", step, ok)
	}
	if _, ok := pitch([]float64{1, 4, 8}); ok {
		t.Error("uneven holes have no pitch")
	}
}

// TestDrawingGolden keeps a small drawing, an octagonal bore through a block, against a golden whose numbers may differ by 0.05 across architectures.
func TestDrawingGolden(t *testing.T) {
	block, _ := cadcore.Box(30, 20, 20)
	bore, _ := cadcore.Cylinder(4, 30, 8)
	m, err := cadcore.Boolean(block, bore, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	res := drawMesh(t, "block", m, false)
	path := filepath.Join("testdata", "block.svg")
	if *update {
		if err := os.WriteFile(path, res.SVG, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !sameUpToNumbers(string(want), string(res.SVG), 0.05) {
		t.Errorf("block drawing differs from %s; rerun with -update and review it\n%s", path, res.SVG)
	}
}

var numRE = regexp.MustCompile(`-?[0-9]+(\.[0-9]+)?`)

// sameUpToNumbers reports whether a and b are the same text with every number within tol.
func sameUpToNumbers(a, b string, tol float64) bool {
	if numRE.ReplaceAllString(a, "#") != numRE.ReplaceAllString(b, "#") {
		return false
	}
	na, nb := numRE.FindAllString(a, -1), numRE.FindAllString(b, -1)
	for i := range na {
		x, _ := strconv.ParseFloat(na[i], 64)
		y, _ := strconv.ParseFloat(nb[i], 64)
		if math.Abs(x-y) > tol {
			return false
		}
	}
	return true
}

// A flat face whose two halves meet at a corner on one side only, as a boolean leaves it, has no line across it, and keeps its outline.
func TestSeamInFlatFaceIsNotDrawn(t *testing.T) {
	p := func(x, y float64) cadcore.Vec3 { return cadcore.Vec3{X: x, Y: y} }
	m := features.Weld([][3]cadcore.Vec3{
		{p(0, 0), p(4, 0), p(2, 3)},
		{p(0, 0), p(2, -3), p(2, 0)},
		{p(2, 0), p(2, -3), p(4, 0)},
	})
	bvh := m.BVH()
	seams, outline := 0, 0
	for _, e := range m.Edges {
		if len(e.Tris) != 1 {
			continue
		}
		if inFace(m, bvh, e) {
			seams++
		} else {
			outline++
		}
	}
	if seams != 3 || outline != 4 {
		t.Errorf("%d seams and %d edges of the outline, want 3 and 4", seams, outline)
	}
}

// A narrow triangle that a bevel folded back over its flat face draws no lines, and the face keeps its outline.
func TestFoldInFlatFaceIsNotDrawn(t *testing.T) {
	p := func(x, y float64) cadcore.Vec3 { return cadcore.Vec3{X: x, Y: y} }
	a, b, c, d, over := p(0, 0), p(4, 0), p(4, 4), p(0, 4), p(1.95, 2.05)
	m := features.Weld([][3]cadcore.Vec3{{a, b, over}, {b, c, over}, {a, c, d}, {a, over, c}})
	bvh := m.BVH()
	folds, outline := 0, 0
	for _, e := range m.Edges {
		switch {
		case !drawnEdge(m, e, frontBasis):
		case inFace(m, bvh, e):
			folds++
		default:
			outline++
		}
	}
	if folds != 3 || outline != 4 {
		t.Errorf("%d folds and %d edges of the outline, want 3 and 4", folds, outline)
	}
}
