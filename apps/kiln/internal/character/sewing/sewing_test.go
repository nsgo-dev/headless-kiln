package sewing

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func loadExample(t *testing.T, name string) *Pattern {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", "garments", name+".pattern.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// testOptions mesh coarsely, so a drape takes a moment; the contract tests drape at the default edge length, since coarser triangles cut chords through the body's curves deeper than the clearance.
var testOptions = Options{EdgeLength: 4}

func drape(t *testing.T, name string) (*Pattern, *Result) {
	t.Helper()
	p := loadExample(t, name)
	r, err := Build(p, templateBody(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %+v", name, r.Report)
	return p, r
}

// checkDrape holds a drape to its contract: the seams closed, nothing inside the body deeper than the clearance, the cloth barely stretched, and UVs exactly the pattern scaled.
func checkDrape(t *testing.T, p *Pattern, r *Result, maxStretch float64) {
	t.Helper()
	rep := r.Report
	if rep.Panels != len(p.Panels) || rep.Seams != len(p.Seams) || len(r.Panels) != len(p.Panels) {
		t.Fatalf("report counts %+v for %d panels and %d seams", rep, len(p.Panels), len(p.Seams))
	}
	if rep.MaxSeamGap >= 1e-3 {
		t.Errorf("a seam is %.4f m open after welding", rep.MaxSeamGap)
	}
	if rep.SewGap >= 0.02 {
		t.Errorf("a seam was still %.4f m open when it welded", rep.SewGap)
	}
	if rep.MaxPenetration >= DefaultThickness {
		t.Errorf("the cloth is %.4f m inside the body, more than its %.4f m thickness", rep.MaxPenetration, DefaultThickness)
	}
	if rep.MaxStretch > maxStretch || rep.MaxStretch < 1 {
		t.Errorf("max stretch %.3f, want in [1, %.2f]", rep.MaxStretch, maxStretch)
	}
	s := rep.UVScale
	if want := DefaultTexelDensity / float64(DefaultTextureSize); s != want {
		t.Errorf("uv scale %v, want %v", s, want)
	}
	for _, pr := range r.Panels {
		for v, q := range pr.Pattern {
			uv := pr.UVs[v]
			want := [2]float64{pr.UVOrigin[0] + s*(q[0]-pr.MinX), pr.UVOrigin[1] + s*(pr.MaxY-q[1])}
			if math.Abs(uv[0]-want[0]) > 1e-12 || math.Abs(uv[1]-want[1]) > 1e-12 {
				t.Fatalf("panel %s vertex %d: uv %v, want %v from pattern %v", pr.Name, v, uv, want, q)
			}
		}
		for _, n := range pr.Normals {
			if l := len3(n); math.Abs(l-1) > 1e-9 {
				t.Fatalf("panel %s has a normal of length %v", pr.Name, l)
			}
		}
	}
	// A seam's two sides share their particles, so they cannot part.
	parts := map[int]v3{}
	for _, pr := range r.Panels {
		for v, id := range pr.Particle {
			if q, ok := parts[id]; ok && q != pr.Positions[v] {
				t.Fatalf("particle %d at %v and %v", id, q, pr.Positions[v])
			}
			parts[id] = pr.Positions[v]
		}
	}
}

func TestTShirtDrape(t *testing.T) {
	p, r := drape(t, "tshirt")
	checkDrape(t, p, r, 1.25)
	// The shirt hangs from the shoulders: its highest point is near the shoulder line, its hem above the hips' joint.
	top, bottom := math.Inf(-1), math.Inf(1)
	for _, pr := range r.Panels {
		for _, q := range pr.Positions {
			top, bottom = max(top, q[1]), min(bottom, q[1])
		}
	}
	if top < 1.18 || top > 1.32 || bottom < 0.7 || bottom > 0.95 {
		t.Errorf("the shirt spans heights %.3f to %.3f", bottom, top)
	}
}

func TestSkirtDrape(t *testing.T) {
	p, r := drape(t, "skirt")
	checkDrape(t, p, r, 1.25)
	// The waistband rests between the waist and the hips, not on the floor.
	for _, pr := range r.Panels {
		if pr.Name != "waistband" {
			continue
		}
		for _, q := range pr.Positions {
			if q[1] < 0.8 || q[1] > 1.1 {
				t.Fatalf("a waistband vertex is at height %.3f", q[1])
			}
		}
	}
}

func TestDrapeIsDeterministic(t *testing.T) {
	p := loadExample(t, "skirt")
	a, err := Build(p, templateBody(t), testOptions)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(p, templateBody(t), testOptions)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("two drapes of one pattern differ")
	}
}

func TestFoldIsAnEdge(t *testing.T) {
	pn := &Panel{Name: "sheet", Outline: []Point{{At: v2{0, 0}}, {At: v2{20, 0}}, {At: v2{20, 20}}, {At: v2{0, 20}}}, Folds: []Fold{{From: v2{0, 10}, To: v2{20, 10}, Angle: 90}}}
	paths, err := edgePaths(pn)
	if err != nil {
		t.Fatal(err)
	}
	m, err := triangulatePanel(pn, paths, []int{5, 5, 5, 5}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.folds) != 5 {
		t.Errorf("%d fold edges, want 5", len(m.folds))
	}
	for e, a := range m.folds {
		if math.Abs(m.pts[e[0]][1]-10) > 1e-9 || math.Abs(m.pts[e[1]][1]-10) > 1e-9 || math.Abs(a-math.Pi/2) > 1e-12 {
			t.Errorf("fold edge %v at %v, %v, angle %v", e, m.pts[e[0]], m.pts[e[1]], a)
		}
	}
	// a hinge bent 90 degrees brings points 1 either side to sqrt(2) apart
	if d := hingeRest(v2{0, 0}, v2{1, 0}, v2{0.5, 1}, v2{0.5, -1}, math.Pi/2); math.Abs(d-math.Sqrt2) > 1e-12 {
		t.Errorf("hinge rest %v", d)
	}
}

func TestParseRejects(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{"version: 2\npanels: []\n", "version must be 1"},
		{"version: 1\npanels:\n  - {name: a, placement: {surface: head}, outline: [{at: [0, 0]}, {at: [1, 0]}, {at: [0, 1]}]}\n", "surface \"head\""},
		{"version: 1\npanels:\n  - {name: a, fabric: wool, placement: {surface: front}, outline: [{at: [0, 0]}, {at: [1, 0]}, {at: [0, 1]}]}\n", "fabric \"wool\""},
		{"version: 1\npanels:\n  - {name: a, placement: {surface: front}, outline: [{at: [0, 0]}, {at: [1, 0]}, {at: [0, 1]}]}\nseams:\n  - {a: {panel: a, edges: [0, 2]}, b: {panel: a, edges: [1]}}\n", "outline order"},
		{"version: 1\npanels:\n  - {name: a, placement: {surface: front}, outline: [{at: [0, 0]}, {at: [1, 0]}, {at: [0, 1]}]}\nseams:\n  - {a: {panel: a, edges: [0]}, b: {panel: a, edges: [0]}}\n", "already in seams"},
		{"version: 1\npanels:\n  - {name: a, placement: {surface: front, sideways: 1}, outline: []}\n", "sideways"},
	} {
		if _, err := Parse([]byte(c.yaml)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q) = %v, want an error with %q", c.yaml, err, c.want)
		}
	}
}
