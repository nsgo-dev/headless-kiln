package clitests15

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func runBoolean(t *testing.T, args ...string) (int, cliassemble2.BooleanResult) {
	t.Helper()
	code, stdout, _ := clitest1.RunCapture(t, slices.Concat([]string{"boolean"}, args, []string{"-json"})...)
	var doc cliassemble2.BooleanResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc
}

// box is a closed box of the given size centred at c.
func box(t *testing.T, x, y, z float64, c cadcore.Vec3) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Box(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	m.Transform(cadcore.Mat4Translate(c))
	return m
}

// TestBooleanTouchingParts computes with models that are no single solid because their parts share an edge or a face: the volumes are those of the parts, and what is left out is said.
func TestBooleanTouchingParts(t *testing.T) {
	t.Chdir(t.TempDir())
	// Two unit boxes meeting at the edge x = z = 0.5, where four faces meet.
	edge := box(t, 1, 1, 1, cadcore.Vec3{})
	edge.Merge(box(t, 1, 1, 1, cadcore.Vec3{X: 1, Z: 1}))
	clitest1.WriteCADPolyGLB(t, "edge.glb", "edge", edge)
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 4, 0.5, 0.5, cadcore.Vec3{}))
	for _, tc := range []struct {
		op     string
		shells int
		volume float64
	}{
		// The bar runs through the first box only and touches the second at z = 0.5 not at all.
		{"difference", 2, 2 - 0.25},
		{"intersect", 1, 0.25},
	} {
		code, doc := runBoolean(t, "edge.glb", "bar.glb", "-op", tc.op, "-o", tc.op+".glb")
		if code != clicore.ExitOK || !doc.Watertight || doc.Shells != tc.shells || math.Abs(doc.ResultVolume-tc.volume) > 1e-4 {
			t.Errorf("%s: exit %d, %s, %+v; want %d shells of %v m3", tc.op, code, doc.Error, doc.MeshBooleanReport, tc.shells, tc.volume)
		}
	}
	code, doc := runBoolean(t, "edge.glb", "bar.glb", "-repair=false", "-o", "whole.glb")
	if code != clicore.ExitFailed || !strings.Contains(doc.Error, "leave out -repair=false") {
		t.Errorf("-repair=false: exit %d, %q; want an error that says what to do", code, doc.Error)
	}
}

// TestBooleanGeneratedProps cuts the props kiln makes itself, whose planks, hoops and panels touch or overlap: each gives a result, and a surface that is left out is a warning.
func TestBooleanGeneratedProps(t *testing.T) {
	t.Chdir(t.TempDir())
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 0.2, 0.2, 4, cadcore.Vec3{}))
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-o", "kit"); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d, %s", code, stderr)
	}
	props := map[string]string{"wall": "kit/wall.glb"}
	for _, kind := range []string{"crate", "chest", "door", "barrel"} {
		props[kind] = kind + ".glb"
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-o", props[kind]); code != clicore.ExitOK {
			t.Fatalf("gen mesh %s: exit %d, %s", kind, code, stderr)
		}
	}
	for kind, path := range props {
		code, doc := runBoolean(t, path, "bar.glb", "-offset", "0,0.4,0", "-o", "cut-"+kind+".glb")
		if code != clicore.ExitOK || doc.CutFaceTriangles == 0 {
			t.Errorf("%s: exit %d, %s, %+v; want a hole through it", kind, code, doc.Error, doc.MeshBooleanReport)
			continue
		}
		if doc.PartsOverlap != 0 {
			t.Errorf("%s: %d pairs of parts still overlap", kind, doc.PartsOverlap)
		}
		warned := slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeBooleanSurfaceDropped })
		if warned != (doc.OpenSurfacesLost > 0) {
			t.Errorf("%s: %d surfaces lost, diagnostics %+v", kind, doc.OpenSurfacesLost, doc.Diagnostics)
		}
	}
}

// TestBooleanLosesFlatCard cuts a box with a flat card on it: the card has no volume, so the cutter that meets it leaves it out with a warning, and one that does not keeps it.
func TestBooleanLosesFlatCard(t *testing.T) {
	t.Chdir(t.TempDir())
	m := box(t, 1, 1, 1, cadcore.Vec3{})
	card := cadcore.NewPolyMesh()
	var ids []int
	for _, v := range []cadcore.Vec3{{X: 0.6, Y: -0.2, Z: -0.2}, {X: 0.6, Y: 0.2, Z: -0.2}, {X: 0.6, Y: 0.2, Z: 0.2}, {X: 0.6, Y: -0.2, Z: 0.2}} {
		ids = append(ids, card.AddVert(v))
	}
	card.AddFace(ids, "", false)
	m.Merge(card)
	clitest1.WriteCADPolyGLB(t, "carded.glb", "carded", m)
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 4, 0.1, 0.1, cadcore.Vec3{}))
	for offset, lost := range map[string]int{"0,0,0": 1, "0,0.4,0": 0} {
		code, doc := runBoolean(t, "carded.glb", "bar.glb", "-offset", offset, "-o", "cut.glb")
		if code != clicore.ExitOK || doc.OpenSurfacesLost != lost || len(doc.Diagnostics) != lost {
			t.Errorf("bar at %s: exit %d, %s, %+v, %+v; want %d surface left out", offset, code, doc.Error, doc.MeshBooleanReport, doc.Diagnostics, lost)
		}
	}
}

// joined is one mesh of the given parts, each a shell of its own.
func joined(parts ...*cadcore.PolyMesh) *cadcore.PolyMesh {
	m := cadcore.NewPolyMesh()
	for _, p := range parts {
		m.Merge(p)
	}
	return m
}

// TestBooleanOverlappingParts computes with models pushed together from closed parts that share volume: no shared volume counts twice and no wall is left inside the result.
func TestBooleanOverlappingParts(t *testing.T) {
	t.Chdir(t.TempDir())
	one, two := cadcore.Vec3{X: 1, Y: 1, Z: 1}, cadcore.Vec3{X: 2, Y: 2, Z: 2}
	corner := box(t, 0.5, 0.5, 0.5, cadcore.Vec3{X: -0.75, Y: -0.75, Z: -0.75})
	pushed := joined(box(t, 2, 2, 2, cadcore.Vec3{}), box(t, 2, 2, 2, one))
	insideOut := func(m *cadcore.PolyMesh) *cadcore.PolyMesh {
		m = m.Clone()
		m.FlipWinding()
		return m
	}
	hollow := joined(box(t, 2, 2, 2, cadcore.Vec3{}), insideOut(box(t, 1, 1, 1, cadcore.Vec3{})))
	nested := joined(box(t, 2, 2, 2, cadcore.Vec3{}), box(t, 1, 1, 1, cadcore.Vec3{X: 0.2}))
	// Two boxes meet along an edge that the slab under both leaves bare above it, so one solid of the three would meet itself there.
	pinched := joined(box(t, 1, 1, 1, cadcore.Vec3{X: 0.5, Y: 0.5, Z: 0.5}), box(t, 1, 1, 1, cadcore.Vec3{X: 1.5, Y: 1.5, Z: 0.5}), box(t, 2, 2, 1, cadcore.Vec3{X: 1, Y: 1}))
	var rods []*cadcore.PolyMesh
	for i := range 6 {
		rods = append(rods, box(t, 0.3, 4, 0.2, cadcore.Vec3{X: -0.5 + 0.2*float64(i)}))
	}
	for name, tc := range map[string]struct {
		base, cutter                  *cadcore.PolyMesh
		difference, intersect, joined float64
	}{
		"corner":      {pushed, corner, 14.875, 0.125, 15},
		"middle":      {pushed, box(t, 0.5, 0.5, 0.5, cadcore.Vec3{X: 0.5, Y: 0.5, Z: 0.5}), 14.875, 0.125, 15},
		"apart":       {joined(pushed, box(t, 1, 1, 1, cadcore.Vec3{X: 5})), corner, 15.875, 0.125, 16},
		"flush":       {joined(box(t, 2, 2, 2, cadcore.Vec3{}), box(t, 2, 2, 2, cadcore.Vec3{X: 1})), corner, 11.875, 0.125, 12},
		"same corner": {joined(box(t, 2, 2, 2, cadcore.Vec3{}), box(t, 1, 1, 1, cadcore.Vec3{X: -0.5, Y: -0.5, Z: -0.5})), corner, 7.875, 0.125, 8},
		"nested":      {nested, corner, 7.875, 0.125, 8},
		"hollow":      {hollow, corner, 6.875, 0.125, 7},
		// Inside out, a model is the same solid, and so is one with a single part turned round.
		"hollow, inside out": {insideOut(hollow), corner, 6.875, 0.125, 7},
		"nested, inside out": {insideOut(nested), corner, 7.875, 0.125, 8},
		"pushed, inside out": {insideOut(pushed), corner, 14.875, 0.125, 15},
		"part inside out":    {joined(box(t, 2, 2, 2, cadcore.Vec3{}), insideOut(box(t, 2, 2, 2, one))), corner, 14.875, 0.125, 15},
		"bar in a hollow":    {joined(hollow, box(t, 3, 0.6, 0.6, cadcore.Vec3{X: 1.5})), corner, 7.775, 0.125, 7.9},
		"pinched":            {pinched, box(t, 0.5, 0.5, 0.5, cadcore.Vec3{X: 0.25, Y: 0.25, Z: -0.25}), 4.875, 0.125, 5},
		"cutter":             {box(t, 2, 2, 2, cadcore.Vec3{}), joined(rods...), 8 - 1.3*2*0.2, 1.3 * 2 * 0.2, 8 + 1.3*2*0.2},
		"both":               {pushed, joined(box(t, 1, 1, 1, two), box(t, 1, 1, 1, cadcore.Vec3{X: 1.75, Y: 2, Z: 2})), 15 - 0.25*0.5*0.5*3, 0.25 * 0.5 * 0.5 * 3, 15 + 1.25 - 0.25*0.5*0.5*3},
	} {
		clitest1.WriteCADPolyGLB(t, "base.glb", "base", tc.base)
		clitest1.WriteCADPolyGLB(t, "cutter.glb", "cutter", tc.cutter)
		for op, volume := range map[string]float64{"difference": tc.difference, "intersect": tc.intersect, "union": tc.joined} {
			code, doc := runBoolean(t, "base.glb", "cutter.glb", "-op", op, "-o", "out.glb")
			if code != clicore.ExitOK || !doc.Watertight || doc.PartsOverlap != 0 || len(doc.Diagnostics) != 0 || math.Abs(doc.ResultVolume-volume) > 1e-4 {
				t.Errorf("%s, %s: exit %d, %s, %+v, %+v; want a closed solid of %v m3", name, op, code, doc.Error, doc.MeshBooleanReport, doc.Diagnostics, volume)
			}
			// What joining the base's own parts cut is no face of the cutter, whose corner leaves three squares.
			if op == "difference" && tc.cutter == corner && doc.CutFaceTriangles != 6 {
				t.Errorf("%s, %s: %d triangles are the cutter's, want 6", name, op, doc.CutFaceTriangles)
			}
		}
	}

	// A cutter whose parts overlap is joined as it is placed, shrunk and mirrored.
	clitest1.WriteCADPolyGLB(t, "base.glb", "base", box(t, 2, 2, 2, cadcore.Vec3{}))
	clitest1.WriteCADPolyGLB(t, "cutter.glb", "cutter", pushed)
	for op, volume := range map[string]float64{"difference": 8 - 15*0.064, "intersect": 15 * 0.064, "union": 8} {
		if code, doc := runBoolean(t, "base.glb", "cutter.glb", "-op", op, "-scale", "-0.4,0.4,0.4", "-o", "out.glb"); code != clicore.ExitOK || !doc.Watertight || math.Abs(doc.ResultVolume-volume) > 1e-4 {
			t.Errorf("mirrored cutter, %s: exit %d, %s, %+v; want a closed solid of %v m3", op, code, doc.Error, doc.MeshBooleanReport, volume)
		}
	}

	clitest1.WriteCADPolyGLB(t, "base.glb", "base", pushed)
	clitest1.WriteCADPolyGLB(t, "cutter.glb", "cutter", corner)
	if code, doc := runBoolean(t, "base.glb", "cutter.glb", "-repair=false", "-o", "out.glb"); code != clicore.ExitFailed || !strings.Contains(doc.Error, "parts of the base overlap") {
		t.Errorf("-repair=false: exit %d, %q, %+v; want an error that says the parts overlap", code, doc.Error, doc.MeshBooleanReport)
	}
}

// TestBooleanOverlappingCylinders drills a plate with rows of cylinders in one mesh that reach into each other, whose caps lie in one plane and whose walls meet at every angle.
func TestBooleanOverlappingCylinders(t *testing.T) {
	t.Chdir(t.TempDir())
	var rods []*cadcore.PolyMesh
	for i := range 25 {
		m, err := cadcore.Cylinder(0.15, 1, 32)
		if err != nil {
			t.Fatal(err)
		}
		m.Transform(cadcore.Mat4Translate(cadcore.Vec3{X: 0.25*float64(i%5) - 0.4, Z: 0.25*float64(i/5) - 0.4}))
		rods = append(rods, m)
	}
	clitest1.WriteCADPolyGLB(t, "plate.glb", "plate", box(t, 4, 0.5, 4, cadcore.Vec3{}))
	clitest1.WriteCADPolyGLB(t, "rods.glb", "rods", joined(rods...))
	// The rods are prisms on a regular 32-gon, neighbours along the grid share a lens, and no three share a point.
	shared := func(apart float64) float64 {
		ring := func(k int) (x, y float64) {
			s, c := math.Sincos(2 * math.Pi * float64(k) / 32)
			return 0.15 * c, 0.15 * s
		}
		var lens float64
		for k := range 32 {
			x0, y0 := ring(k)
			x1, y1 := ring(k + 1)
			// The part of the 32-gon beyond x = apart/2 is half the lens, the other half its mirror image.
			if x0, x1 = x0-apart/2, x1-apart/2; x0 < 0 && x1 < 0 {
				continue
			} else if x0 < 0 {
				x0, y0 = 0, y0+(y1-y0)*x0/(x0-x1)
			} else if x1 < 0 {
				x1, y1 = 0, y0+(y1-y0)*x0/(x0-x1)
			}
			lens += x0*y1 - x1*y0
		}
		return lens
	}
	area := 25*16*0.15*0.15*math.Sin(2*math.Pi/32) - 40*shared(0.25)
	for op, volume := range map[string]float64{"difference": 8 - area*0.5, "intersect": area * 0.5} {
		code, doc := runBoolean(t, "plate.glb", "rods.glb", "-op", op, "-o", "out.glb")
		if code != clicore.ExitOK || !doc.Watertight || math.Abs(doc.ResultVolume-volume) > 1e-4 {
			t.Errorf("%s: exit %d, %s, %+v; want a closed solid of %v m3", op, code, doc.Error, doc.MeshBooleanReport, volume)
		}
	}
}
