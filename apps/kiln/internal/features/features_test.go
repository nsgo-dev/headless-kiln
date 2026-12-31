package features

import (
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"slices"
	"testing"
)

// holedPlate is an 80 x 8 x 50 plate with four through bores of diameter 10 at (+-30, +-17.5), faceted with 32 sides.
func holedPlate(t *testing.T) *cadcore.PolyMesh {
	t.Helper()
	plate, err := cadcore.Box(80, 8, 50)
	if err != nil {
		t.Fatal(err)
	}
	var holes []*cadcore.PolyMesh
	for _, x := range []float64{-30, 30} {
		for _, z := range []float64{-17.5, 17.5} {
			c, err := cadcore.Cylinder(5, 20, 32)
			if err != nil {
				t.Fatal(err)
			}
			c.Translate(cadcore.Vec3{X: x, Z: z})
			holes = append(holes, c)
		}
	}
	m, err := cadcore.BooleanBatch(plate, holes, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSlotArcs reads the half-round ends of a slot and the corner radii of a plate, and leaves them out of the cylinders.
func TestSlotArcs(t *testing.T) {
	var outline []cadcore.Vec2
	for q, c := range []cadcore.Vec2{{X: 34, Y: 19}, {X: -34, Y: 19}, {X: -34, Y: -19}, {X: 34, Y: -19}} {
		for i := range 9 {
			sin, cos := math.Sincos(math.Pi / 2 * (float64(q) + float64(i)/8))
			outline = append(outline, cadcore.Vec2{X: c.X + 6*cos, Y: c.Y + 6*sin})
		}
	}
	var slot []cadcore.Vec2
	for _, end := range []float64{1, -1} {
		for i := range 17 {
			sin, cos := math.Sincos(math.Pi * (float64(i)/16 - 0.5))
			slot = append(slot, cadcore.Vec2{X: end * (15 + 5*cos), Y: end * 5 * sin})
		}
	}
	slices.Reverse(slot)
	m, err := cadcore.Extrude2D(outline, [][]cadcore.Vec2{slot}, 8)
	if err != nil {
		t.Fatal(err)
	}
	p := Analyze("mm", []Input{{Name: "plate", Tris: m.Triangles()}}).Parts[0]
	if len(p.Cylinders) != 0 {
		t.Errorf("cylinders %+v, want none", p.Cylinders)
	}
	got := map[string]int{}
	for _, a := range p.Arcs {
		got[a.Kind]++
		want := 6.0
		if a.Kind == Bore {
			want = 5
		}
		if math.Abs(a.Radius-want) > 0.02 || a.Depth != 8 {
			t.Errorf("arc %+v, want radius %v and depth 8", a, want)
		}
		var d float64
		for k := range 3 {
			d += (a.Middle[k] - a.Center[k]) * (a.Middle[k] - a.Center[k])
		}
		if math.Abs(math.Sqrt(d)-want) > 0.05 {
			t.Errorf("the middle of %+v is %v from its axis, want %v", a, math.Sqrt(d), want)
		}
	}
	if got[Boss] != 4 || got[Bore] != 2 {
		t.Errorf("arcs %v, want 4 corners and 2 slot ends", got)
	}
}

func TestPlateWithFourHoles(t *testing.T) {
	rep := Analyze("mm", []Input{{Name: "plate", Tris: holedPlate(t).Triangles()}})
	if len(rep.Parts) != 1 {
		t.Fatalf("got %d parts, want 1", len(rep.Parts))
	}
	p := rep.Parts[0]
	if p.Topology.Genus != 4 || p.Topology.EulerChar != -6 || !p.Topology.Watertight {
		t.Errorf("topology = %+v, want genus 4, Euler characteristic -6, watertight", p.Topology)
	}
	if p.Bounds.Size != (Vec{80, 8, 50}) || p.PrincipalDimensions != (Vec{80, 50, 8}) {
		t.Errorf("bounds %+v, principal dimensions %v", p.Bounds, p.PrincipalDimensions)
	}
	if len(p.Cylinders) != 4 {
		t.Fatalf("got %d cylinders, want 4 bores: %+v", len(p.Cylinders), p.Cylinders)
	}
	for _, c := range p.Cylinders {
		if c.Kind != Bore || c.Diameter != 10 || c.Depth != 8 || c.Through == nil || !*c.Through || c.Axis != (Vec{0, 1, 0}) || c.Facets != 32 {
			t.Errorf("bore %+v, want a through bore of diameter 10 and depth 8 along +Y with 32 facets", c)
		}
		if math.Abs(c.Center[0]) != 30 || math.Abs(c.Center[2]) != 17.5 || c.Center[1] != 0 {
			t.Errorf("bore centre %v, want (+-30, 0, +-17.5)", c.Center)
		}
	}
	got := map[string]bool{}
	for _, s := range p.Symmetry {
		got[s.Axis] = true
		if s.Offset != 0 {
			t.Errorf("symmetry %+v, want offset 0", s)
		}
	}
	if !got["x"] || !got["z"] || !got["y"] || len(p.Symmetry) != 3 {
		t.Errorf("symmetry = %+v, want x, y and z", p.Symmetry)
	}
	if len(p.Planes) != 6 {
		t.Fatalf("got %d planes, want 6: %+v", len(p.Planes), p.Planes)
	}
	top := p.Planes[0]
	wantArea := 80*50 - 4*holeArea(5, 32)
	if math.Abs(top.Area-wantArea) > 1e-3 || math.Abs(math.Abs(top.Offset)-4) > 1e-9 || math.Abs(top.Normal[1]) != 1 {
		t.Errorf("largest plane %+v, want a face of area %g at |y| = 4", top, wantArea)
	}
}

// holeArea is the area of a regular polygon with n sides inscribed in a circle of radius r.
func holeArea(r float64, n int) float64 {
	return 0.5 * float64(n) * r * r * math.Sin(2*math.Pi/float64(n))
}

func TestBlindBoreAndSteppedShaft(t *testing.T) {
	block, _ := cadcore.Box(40, 20, 40)
	drill, _ := cadcore.Cylinder(4, 24, 24)
	drill.Translate(cadcore.Vec3{Y: 10})
	blind, err := cadcore.Boolean(block, drill, cadcore.BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	// A stepped shaft revolved about Y: diameter 30 for 20, then diameter 16 for 40.
	shaft, err := cadcore.Revolve([]cadcore.Vec2{{X: 0, Y: 0}, {X: 15, Y: 0}, {X: 15, Y: 20}, {X: 8, Y: 20}, {X: 8, Y: 60}, {X: 0, Y: 60}}, 48, 2*math.Pi)
	if err != nil {
		t.Fatal(err)
	}
	rep := Analyze("mm", []Input{{Name: "block", Tris: blind.Triangles()}, {Name: "shaft", Tris: shaft.Triangles()}})
	if len(rep.Parts) != 2 {
		t.Fatalf("got %d parts", len(rep.Parts))
	}
	b := rep.Parts[0]
	if len(b.Cylinders) != 1 {
		t.Fatalf("block cylinders = %+v, want one blind bore", b.Cylinders)
	}
	if c := b.Cylinders[0]; c.Kind != Bore || c.Diameter != 8 || c.Depth != 12 || c.Through == nil || *c.Through {
		t.Errorf("blind bore %+v, want diameter 8, depth 12, not through", c)
	}
	if b.Topology.Genus != 0 {
		t.Errorf("block genus %d, want 0", b.Topology.Genus)
	}
	s := rep.Parts[1]
	if len(s.Cylinders) != 2 {
		t.Fatalf("shaft cylinders = %+v, want two bosses", s.Cylinders)
	}
	want := []struct{ d, depth, y float64 }{{30, 20, 10}, {16, 40, 40}}
	for i, c := range s.Cylinders {
		if c.Kind != Boss || c.Through != nil || c.Diameter != want[i].d || c.Depth != want[i].depth || c.Center != (Vec{0, want[i].y, 0}) {
			t.Errorf("boss %d = %+v, want diameter %g, depth %g at y %g", i, c, want[i].d, want[i].depth, want[i].y)
		}
	}
	if len(s.Symmetry) != 2 || s.Symmetry[0].Axis != "x" || s.Symmetry[1].Axis != "z" {
		t.Errorf("shaft symmetry %+v, want x and z", s.Symmetry)
	}
}

func TestAnalyzeIsDeterministic(t *testing.T) {
	tris := holedPlate(t).Triangles()
	a, _ := json.Marshal(Analyze("mm", []Input{{Name: "p", Tris: tris}}))
	b, _ := json.Marshal(Analyze("mm", []Input{{Name: "p", Tris: tris}}))
	if string(a) != string(b) {
		t.Fatal("two analyses of one mesh differ")
	}
}
