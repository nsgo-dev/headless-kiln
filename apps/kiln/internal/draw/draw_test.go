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
	for _, want := range []string{"80", "8", "50", "4X Ø10 THRU", "10", "70", "7.5", "42.5"} {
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
