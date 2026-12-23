package hairgen

import (
	"errors"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"
)

// A synthetic bob: a head of cool blue hair over a skin face on a red-shirted body, drawn a millimetre a pixel, with a sphere for the scalp and a cylinder and box for the body.
const (
	testW, testH = 400, 800
	headCX       = 200.0
)

var (
	testHair  = color.RGBA{110, 170, 205, 255}
	testSkin  = color.RGBA{245, 210, 190, 255}
	testShirt = color.RGBA{200, 40, 50, 255}
	testFrame = Frame{A: [6]float64{0.001, 0, -0.2, 0, -0.001, 1.6}}
)

func inEllipse(x, y, cx, cy, rx, ry float64) bool {
	dx, dy := (x-cx)/rx, (y-cy)/ry
	return dx*dx+dy*dy <= 1
}

// testView draws the figure from in front, with its face showing, or from behind.
func testView(front bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, testW, testH))
	for y := range testH {
		for x := range testW {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := color.RGBA{255, 255, 255, 255}
			switch {
			case fy > 260 && fx > 110 && fx < 290:
				c = testShirt
			case fy > 200 && fx > 165 && fx < 235:
				c = testSkin
			}
			if inEllipse(fx, fy, headCX, 160, 62, 82) {
				c = testSkin
			}
			// Hair over the head, hanging to scalloped tips a few centimetres apart.
			hem := 215 + 18*math.Sin(2*math.Pi*(fx-100)/45)
			if inEllipse(fx, fy, headCX, 140, 100, 112) && fy < hem {
				face := front && fy > 100 && inEllipse(fx, fy, headCX, 165, 60, 80)
				if !face {
					c = testHair
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func world(px, py, z float64) V3 {
	x, y := testFrame.World(px, py)
	return V3{x, y, z}
}

// ellipsoidTris is a UV ellipsoid's triangles, its radii r.
func ellipsoidTris(c, r V3) []Tri {
	const nu, nv = 32, 16
	p := func(i, j int) V3 {
		th, ph := 2*math.Pi*float64(i)/nu, math.Pi*float64(j)/nv
		return V3{c[0] + r[0]*math.Sin(ph)*math.Sin(th), c[1] + r[1]*math.Cos(ph), c[2] + r[2]*math.Sin(ph)*math.Cos(th)}
	}
	var out []Tri
	for i := range nu {
		for j := range nv {
			out = append(out, Tri{p(i, j), p(i, j+1), p(i+1, j+1)}, Tri{p(i, j), p(i+1, j+1), p(i+1, j)})
		}
	}
	return out
}

// cylinderTris is an upright cylinder's side.
func cylinderTris(c V3, r, y0, y1 float64) []Tri {
	const n = 32
	p := func(i int, y float64) V3 {
		th := 2 * math.Pi * float64(i) / n
		return V3{c[0] + r*math.Sin(th), y, c[2] + r*math.Cos(th)}
	}
	var out []Tri
	for i := range n {
		out = append(out, Tri{p(i, y0), p(i+1, y1), p(i, y1)}, Tri{p(i, y0), p(i+1, y0), p(i+1, y1)})
	}
	return out
}

// boxTris is an axis-aligned box's faces.
func boxTris(lo, hi V3) []Tri {
	v := func(i int) V3 {
		return V3{[2]float64{lo[0], hi[0]}[i&1], [2]float64{lo[1], hi[1]}[i>>1&1], [2]float64{lo[2], hi[2]}[i>>2&1]}
	}
	var out []Tri
	for _, f := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		out = append(out, Tri{v(f[0]), v(f[1]), v(f[2])}, Tri{v(f[0]), v(f[2]), v(f[3])})
	}
	return out
}

func testSpec() Spec {
	head := world(headCX, 150, 0)
	var body []Tri
	body = append(body, cylinderTris(world(headCX, 0, 0), 0.035, 1.30, 1.40)...)
	body = append(body, boxTris(V3{-0.09, 0.9, -0.06}, V3{0.09, 1.34, 0.06})...)
	return Spec{
		Front: testView(true), Back: testView(false),
		Frame: testFrame, Chin: 1.6 - 0.245,
		// The scalp's crown a centimetre under the hair's top, as a head template's lies under drawn hair.
		Scalp: ellipsoidTris(head, V3{0.082, 0.11, 0.095}), Body: body,
		MaxChains: 30,
		Joints: map[string]V3{
			"Head": {0, 1.42, 0}, "Neck": {0, 1.36, 0}, "Chest": {0, 1.2, 0}, "UpperChest": {0, 1.27, 0},
			"LeftUpperArm": {0.08, 1.32, 0}, "RightUpperArm": {-0.08, 1.32, 0},
		},
	}
}

func TestBuildFitsTheViews(t *testing.T) {
	sp := testSpec()
	h, err := Build(sp)
	if err != nil {
		t.Fatal(err)
	}
	h.Score(sp)
	r := h.Report
	if r.Tips < 4 {
		t.Errorf("tips = %d, want the scalloped hem's several", r.Tips)
	}
	if r.Hung > r.Tips || r.Hung < r.Tips-2 {
		t.Errorf("hung clumps = %d for %d tips, want one for each tip outside the fringe", r.Hung, r.Tips)
	}
	if r.Kinds["back"] == 0 || r.Kinds["side"] == 0 {
		t.Errorf("kinds = %v, want back layers and side locks", r.Kinds)
	}
	if r.Chains == 0 || r.Chains > sp.MaxChains || r.Chains != len(h.Chains) || r.Joints != 3*r.Chains {
		t.Errorf("chains = %d, joints = %d, want 1..%d chains of three", r.Chains, r.Joints, sp.MaxChains)
	}
	if r.FrontIoU < 0.8 || r.BackIoU < 0.85 {
		t.Errorf("IoU front %.3f back %.3f, want the hair to fill the views' hair", r.FrontIoU, r.BackIoU)
	}
	bones := map[string]bool{}
	for _, c := range h.Colliders {
		bones[c.Bone] = true
		if !(c.Radius > 0) {
			t.Errorf("collider %+v has no radius", c)
		}
	}
	if !bones["Head"] || !bones["Neck"] {
		t.Errorf("colliders on %v, want the head and neck", bones)
	}
	for i, c := range h.Clumps {
		m := &c.Mesh
		if len(m.Tris) == 0 || len(m.Pos) != len(m.UV) || len(m.Pos) != len(m.Bones) || len(m.Pos) != len(m.Weights) {
			t.Fatalf("clump %d's mesh is malformed: %d tris, %d positions, %d UVs, %d bones", i, len(m.Tris), len(m.Pos), len(m.UV), len(m.Bones))
		}
		for _, p := range m.Pos {
			if math.IsNaN(p[0]+p[1]+p[2]) || math.IsInf(p[0]+p[1]+p[2], 0) {
				t.Fatalf("clump %d has a vertex at %v", i, p)
			}
		}
		for _, tr := range m.Tris {
			for _, v := range tr {
				if v < 0 || v >= len(m.Pos) {
					t.Fatalf("clump %d indexes vertex %d of %d", i, v, len(m.Pos))
				}
			}
		}
	}
	// What pokes out of the scalp under the hair is the model's own hair the clumps replace; what lies inside is the head.
	if !h.Hides(V3{0.077, 1.5, 0}) {
		t.Error("a point just off the scalp under the hair is not hidden by the hair")
	}
	if h.Hides(V3{0.06, 1.5, 0}) {
		t.Error("a point inside the scalp is hidden by the hair")
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	a, err := Build(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Report, b.Report) || len(a.Clumps) != len(b.Clumps) {
		t.Fatalf("reports differ: %+v and %+v", a.Report, b.Report)
	}
	for i := range a.Clumps {
		if !reflect.DeepEqual(a.Clumps[i].Mesh.Pos, b.Clumps[i].Mesh.Pos) {
			t.Fatalf("clump %d differs between builds", i)
		}
	}
}

func TestBuildKeepsOnlyTheKindsAsked(t *testing.T) {
	sp := testSpec()
	sp.Kinds = []Kind{KindBack}
	h, err := Build(sp)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range h.Clumps {
		if c.Kind != KindBack {
			t.Fatalf("clump of kind %v built when only back was asked", c.Kind)
		}
	}
	if len(h.Clumps) == 0 {
		t.Fatal("no back clumps")
	}
}

func TestBuildRejectsAViewWithoutHair(t *testing.T) {
	sp := testSpec()
	blank := image.NewRGBA(image.Rect(0, 0, testW, testH))
	for i := range blank.Pix {
		blank.Pix[i] = 255
	}
	sp.Back = blank
	if _, err := Build(sp); err == nil {
		t.Fatal("built hair from a blank back view")
	}
}

// shifted is ts moved up by dy.
func shifted(ts []Tri, dy float64) []Tri {
	out := make([]Tri, len(ts))
	for i, t := range ts {
		for k, p := range t {
			out[i][k] = V3{p[0], p[1] + dy, p[2]}
		}
	}
	return out
}

// Views that do not match the model place their hair off its head, wholly above or below the scalp; Build used to index the shell's row -1 then and panic (#3080).
func TestBuildRejectsHairOffTheScalp(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dy    float64
		below bool
	}{
		{"hair above the scalp", -0.2, false},
		{"hair below the scalp", 0.3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sp := testSpec()
			sp.Scalp, sp.Body = shifted(sp.Scalp, tc.dy), shifted(sp.Body, tc.dy)
			_, err := Build(sp)
			var mm *MismatchError
			if !errors.As(err, &mm) {
				t.Fatalf("err = %v, want a MismatchError", err)
			}
			if mm.Thin || mm.Below() != tc.below || !(mm.HairLo < mm.HairHi) || !(mm.ScalpLo < mm.ScalpHi) {
				t.Errorf("mismatch = %+v, want the hair's and scalp's extents, below %v", mm, tc.below)
			}
		})
	}
}
