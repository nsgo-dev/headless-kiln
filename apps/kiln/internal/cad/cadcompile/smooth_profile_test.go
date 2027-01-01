package cadcompile

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// ringPoints lists n points of the unit circle from angle a to b, as a profile writes them.
func ringPoints(n int, a, b float64) string {
	pts := make([]string, n)
	for i := range pts {
		s, c := math.Sincos(a + (b-a)*float64(i)/float64(n-1))
		if math.Abs(c) < 1e-9 {
			c = 0
		}
		pts[i] = fmt.Sprintf("[%.12g, %.12g]", c, s)
	}
	return strings.Join(pts, ", ")
}

// TestSmoothProfilesFollowTheirPoints draws round shapes from a few points and compares them with the shapes the points lie on.
func TestSmoothProfilesFollowTheirPoints(t *testing.T) {
	disc := solid(t, "{primitive: extrude2d, height: 1, profile: {smooth: ["+ringPoints(9, 0, 2*math.Pi)+"]}}")
	within(t, "disc through 8 points", disc.Volume, math.Pi, 0.02)
	half := solid(t, "{primitive: extrude2d, height: 1, profile: [{smooth: ["+ringPoints(7, 0, math.Pi)+"]}]}")
	within(t, "half disc with two corners", half.Volume, math.Pi/2, 0.03)
	ball := solid(t, "{primitive: revolve, segments: 96, profile: {smooth: ["+ringPoints(9, -math.Pi/2, math.Pi/2)+"]}}")
	within(t, "ball", ball.Volume, 4*math.Pi/3, 0.02)
	arch := solid(t, "{primitive: extrude2d, height: 1, profile: [[1, -2], {smooth: ["+ringPoints(7, 0, math.Pi)+"]}, [-1, -2]]}")
	within(t, "arch", arch.Volume, 4+math.Pi/2, 0.02)
	holed := solid(t, "{primitive: extrude2d, height: 1, profile: {rect: [4, 4]}, holes: [{smooth: ["+ringPoints(9, 0, 2*math.Pi)+"]}]}")
	if holed.Genus != 1 {
		t.Errorf("a smooth hole gives genus %d, want 1", holed.Genus)
	}
}

// TestSmoothRevolveShadesWithoutFacets turns a vase and reads its normals: along the smooth stretch they follow the curve, at its corners they break.
func TestSmoothRevolveShadesWithoutFacets(t *testing.T) {
	asm := mustCompile(t, `version: 1
parts:
  - primitive: revolve
    segments: 64
    profile: [[0, 0], {smooth: [[0.4, 0], [0.9, 0.8], [0.35, 1.8], [0.5, 2.1]]}, [0, 2.1]]
`)
	flat := asm.Parts[0].Mesh.Triangulate("")[0].Mesh
	for i := 0; i+2 < len(flat.Indices); i += 3 {
		var ns [3][3]float64
		wall := true
		for k := range 3 {
			v := flat.Indices[i+k]
			y := float64(flat.Positions[v].Y)
			wall = wall && y > 0.02 && y < 2.08
			n := flat.Normals[v]
			ns[k] = [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		}
		if !wall {
			continue
		}
		for k := range 3 {
			a, b := ns[k], ns[(k+1)%3]
			if dot := a[0]*b[0] + a[1]*b[1] + a[2]*b[2]; dot < math.Cos(16*math.Pi/180) {
				t.Fatalf("the normals across triangle %d of the wall turn by %.1f degrees", i/3, math.Acos(dot)*180/math.Pi)
			}
		}
	}
}

func TestSmoothProfileErrors(t *testing.T) {
	for _, tc := range []struct{ profile, want string }{
		{"[[0, 0], {smooth: [[1, 0]]}]", "at least two"},
		{"[[0, 0], {smooth: [[1, 0], [1, 0], [0, 1]]}]", "are the same"},
		{"[[0, 0], {smooth: [[1, 0], [2, 1], [0, 1]], segments: 0}]", "must be 1 to 64"},
		{"[[0, 0], {smooth: [[1, 0], [2, 1], [1, 2]]}, {fillet: 0.1}, [0, 2]]", "smooth stretch"},
		{"[[0, 0], {smooth: [[1, 0], [2, 1], [0, 1]], radius: 1}]", "smooth takes only"},
		{"{smooth: [[1, 0], [2, 1], [0, 1]], center: [0, 1]}", "smooth takes only"},
		{"{smooth: [[1, 0], [2, 1], [0, 1]], circle: 1}", "one of rect, circle, slot, oval, arch, polygon, spiral, smooth"},
	} {
		src := "version: 1\nparts:\n  - {primitive: extrude2d, profile: " + tc.profile + "}\n"
		_, ds := cadcore.Parse("test.cad.yaml", []byte(src))
		if !diag.HasErrors(ds) {
			_, ds = compileSrc(t, src)
		}
		var msgs []string
		for _, d := range ds {
			msgs = append(msgs, d.Message)
		}
		if !diag.HasErrors(ds) || !strings.Contains(strings.Join(msgs, "\n"), tc.want) {
			t.Errorf("%s: got %q, want an error containing %q", tc.profile, msgs, tc.want)
		}
	}
}
