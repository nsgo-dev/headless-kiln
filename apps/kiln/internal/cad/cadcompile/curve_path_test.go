package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// compileSweep compiles one sweep of radius 0.1 with the given further keys and returns its part.
func compileSweep(t *testing.T, keys string) *CompiledPart {
	t.Helper()
	doc, ds := cadcore.Parse("curve.cad.yaml", []byte("version: 1\nunits: m\nparts:\n  - name: hose\n    primitive: sweep\n    radius: 0.1\n    segments: 8\n"+keys))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	genus := 0
	if strings.Contains(keys, "closed: true") {
		genus = 1
	}
	assertWatertight(t, "hose", asm.Parts[0].Mesh, genus)
	return &asm.Parts[0]
}

// TestSweepSmoothPath checks that a smooth path runs through its points without a sharp bend, open and closed, and spreads pathScales over the curve.
func TestSweepSmoothPath(t *testing.T) {
	for _, closed := range []bool{false, true} {
		ctrl := []cadcore.Vec3{{}, {X: 2}, {X: 2.2, Y: 1}, {X: 5, Y: 3, Z: 1}}
		if closed {
			ctrl = []cadcore.Vec3{{}, {X: 2}, {X: 3, Y: 1.5, Z: 0.5}, {X: 1, Y: 3, Z: 1}, {X: -1, Y: 1.5, Z: 0.5}}
		}
		pts := make([]cadcore.Vec3, 0, 64)
		for i := range smoothSpans(len(ctrl), closed) {
			p0, p1, p2, p3 := smoothNeighbours(ctrl, i, closed)
			if got := catmullRom(p0, p1, p2, p3, 0); got.Sub(ctrl[i]).Len() > 1e-9 {
				t.Fatalf("closed %v: span %d starts at %+v, want %+v", closed, i, got, ctrl[i])
			}
			for k := range 32 {
				pts = append(pts, catmullRom(p0, p1, p2, p3, float64(k)/32))
			}
		}
		for i := 1; i+1 < len(pts); i++ {
			a, b := pts[i].Sub(pts[i-1]).Norm(), pts[i+1].Sub(pts[i]).Norm()
			if deg := math.Acos(min(a.X*b.X+a.Y*b.Y+a.Z*b.Z, 1)) * 180 / math.Pi; !(deg < 20) {
				t.Errorf("closed %v: a bend of %.1f degrees at sample %d", closed, deg, i)
			}
		}
	}
	const path = "    path: {smooth: [[0,0,0],[2,0,0],[2.2,1,0],[5,3,1]]}\n"
	open := compileSweep(t, path)
	if n := len(open.Mesh.Verts); n != 8*(3*smoothSegments+1) {
		t.Errorf("an open smooth hose has %d vertices, want one ring of 8 at each of %d points", n, 3*smoothSegments+1)
	}
	compileSweep(t, "    path: {smooth: [[0,0,0],[2,0,0],[3,1.5,0.5],[1,3,1],[-1,1.5,0.5]]}\n    closed: true\n")
	if b := compileSweep(t, path+"    pathScales: [[1,1],[3,3],[1,1],[1,1]]\n").Bounds; !(b.Min.Z < -0.27 && b.Min.Z > -0.31) {
		t.Errorf("the hose is %.3f deep where it is scaled by 3, want 0.3", -b.Min.Z)
	}
}

// TestMonotone checks that a width between two points stays between theirs, and that an even taper stays even.
func TestMonotone(t *testing.T) {
	for i := range 11 {
		s := float64(i) / 10
		if v := monotone(9, 1, 2, 0, s); !(v >= 1 && v <= 2) {
			t.Errorf("monotone at %.1f = %g, outside 1 to 2", s, v)
		}
		if v := monotone(4, 3, 2, 1, s); !(math.Abs(v-(3-s)) < 1e-12) {
			t.Errorf("an even taper is %g at %.1f, want %g", v, s, 3-s)
		}
	}
}

// TestSweepHelixPath checks the size of a spring and the plane it stands on.
func TestSweepHelixPath(t *testing.T) {
	b := compileSweep(t, "    path: {helix: 1, turns: 4.5, height: 3, plane: xz, center: [0, 2, 0]}\n").Bounds
	for name, v := range map[string][2]float64{"left": {b.Min.X, -1.1}, "right": {b.Max.X, 1.1}, "bottom": {b.Min.Y, 1.9}, "top": {b.Max.Y, 5.1}} {
		if !(math.Abs(v[0]-v[1]) < 0.02) {
			t.Errorf("the spring's %s is at %.3f, want %.3f", name, v[0], v[1])
		}
	}
}

// TestCurvePathErrors checks that a curve mixing kinds, or missing what its kind needs, says so.
func TestCurvePathErrors(t *testing.T) {
	for path, want := range map[string]string{
		"{helix: 1, turns: 3}":                      "needs turns and height",
		"{arc: 1, turns: 3}":                        "only a helix takes them",
		"{arc: 1, smooth: [[0,0,0],[1,0,0]]}":       "exactly one of",
		"{smooth: [[0,0,0]]}":                       "at least two",
		"{smooth: [[0,0,0],[1,0,0]], startDeg: 3}":  "a smooth path none of them",
		"{smooth: [[0,0,0],[1,0,0],[1,0,0]]}":       "points 1 and 2 of a smooth path are the same",
		"{smooth: [[0,0,0],[1,0,0]], segments: 0}":  "at least 1 segment",
		"{helix: 1, turns: 0, height: 1}":           "non-zero",
		"{helix: 1, turns: 3, height: 1, angle: 3}": "a helix takes center and start",
		"{plane: xz}":                               "exactly one of",
	} {
		doc, ds := cadcore.Parse("bad.cad.yaml", []byte("version: 1\nparts:\n  - {name: p, primitive: sweep, radius: 0.1, path: "+path+"}\n"))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if len(ds) == 0 || !strings.Contains(ds[0].Message, want) {
			t.Errorf("%s: %v, want an error with %q", path, ds, want)
		}
	}
}

// TestPatternKindNames checks that the other usual names of a radial pattern work.
func TestPatternKindNames(t *testing.T) {
	for _, kind := range []string{"radial", "circular", "Polar"} {
		doc, ds := cadcore.Parse("ring.cad.yaml", []byte("version: 1\nparts:\n  - {name: bolt, primitive: box, size: [1, 1, 1], pattern: {kind: "+kind+", count: 6, radius: 5}}\n"))
		if len(ds) > 0 {
			t.Fatal(kind, ds)
		}
		if asm, ds := Compile(doc); len(ds) > 0 || !(asm.Parts[0].Bounds.Max.X > 5) {
			t.Errorf("%s: %v", kind, ds)
		}
	}
}
